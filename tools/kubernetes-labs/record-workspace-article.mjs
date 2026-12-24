import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { mkdir, readFile, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { extname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = process.env.ARTICLE_OUTPUT_DIR
  ? resolve(process.env.ARTICLE_OUTPUT_DIR)
  : fileURLToPath(new URL("./article/output/", import.meta.url));
const destination = process.env.RECORDING_OUTPUT
  ? resolve(process.env.RECORDING_OUTPUT)
  : fileURLToPath(new URL("./article/screenshots/workspace-milestone-split-final5-20261212.mp4", import.meta.url));
const mime = { ".html": "text/html", ".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css", ".woff2": "font/woff2" };
const server = createServer(async (request, response) => {
  try {
    const requestedPath = resolve(root, `.${new URL(request.url, "http://localhost").pathname}`);
    const path = (await stat(requestedPath)).isDirectory() ? join(requestedPath, "index.html") : requestedPath;
    if (!path.startsWith(`${resolve(root)}/`)) throw new Error("Invalid path");
    response.writeHead(200, { "content-type": mime[extname(path)] || "application/octet-stream" });
    response.end(await readFile(path));
  } catch {
    response.writeHead(404);
    response.end("Not found");
  }
});
await new Promise(resolveListen => server.listen(0, "127.0.0.1", resolveListen));
const { port } = server.address();
const profile = await import("node:fs/promises").then(fs => fs.mkdtemp(join(tmpdir(), "markata-workspace-record-")));
const browser = spawn(process.env.CHROMIUM_BIN || "chromium", [
  "--headless=new", "--no-sandbox", "--disable-gpu", "--no-proxy-server",
  "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE localhost",
  "--window-size=1440,1100", `--user-data-dir=${profile}`, "--remote-debugging-port=0", "about:blank",
], { stdio: "ignore" });
let socket;
const frameDir = join(profile, "frames");
await mkdir(frameDir);
const frames = [];
const sleep = ms => new Promise(resolveDelay => setTimeout(resolveDelay, ms));
try {
  const endpointFile = join(profile, "DevToolsActivePort");
  let debugPort;
  for (let attempt = 0; attempt < 100; attempt++) {
    try {
      [debugPort] = (await readFile(endpointFile, "utf8")).trim().split("\n");
      break;
    } catch {
      if (browser.exitCode !== null) throw new Error(`Chromium exited with ${browser.exitCode}`);
      await sleep(100);
    }
  }
  if (!debugPort) throw new Error("Timed out waiting for Chromium DevTools");
  const target = await (await fetch(`http://127.0.0.1:${debugPort}/json/new?about:blank`, { method: "PUT" })).json();
  socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolveOpen, rejectOpen) => { socket.onopen = resolveOpen; socket.onerror = rejectOpen; });
  let id = 0;
  const pending = new Map();
  socket.onmessage = event => {
    const message = JSON.parse(event.data);
    if (message.id && pending.has(message.id)) {
      pending.get(message.id)(message);
      pending.delete(message.id);
      return;
    }
  };
  function command(method, params = {}) {
    return new Promise((resolveCommand, rejectCommand) => {
      const commandID = ++id;
      pending.set(commandID, message => message.error ? rejectCommand(new Error(JSON.stringify(message.error))) : resolveCommand(message.result));
      socket.send(JSON.stringify({ id: commandID, method, params }));
    });
  }
  async function evaluate(expression) {
    const result = await command("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
    if (result.exceptionDetails) throw new Error(result.result?.description || result.exceptionDetails.text);
    return result.result.value;
  }
  async function until(expression, timeoutMs = 30000) {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      if (await evaluate(expression)) return;
      await sleep(100);
    }
    throw new Error(`Timed out waiting for ${expression}`);
  }
  await command("Page.enable");
  await command("Runtime.enable");
  await command("Network.enable");
  await command("Emulation.setDeviceMetricsOverride", { width: 1440, height: 1100, deviceScaleFactor: 1, mobile: false });
  await command("Page.navigate", { url: `http://localhost:${port}/workspace/` });
  await until('document.querySelector("markata-k8s-workspace button[data-op=start]")?.disabled === false');
  await evaluate('document.querySelector("markata-k8s-workspace").scrollIntoView({behavior:"instant",block:"start"})');
  let capture = true;
  const capturePromise = (async () => {
    while (capture) {
      const screenshot = await command("Page.captureScreenshot", { format: "jpeg", quality: 82, captureBeyondViewport: false });
      const filename = join(frameDir, `frame-${String(frames.length).padStart(6, "0")}.jpg`);
      frames.push(filename);
      await writeFile(filename, Buffer.from(screenshot.data, "base64"));
      await sleep(85);
    }
  })();
  const workspace = 'document.querySelector("markata-k8s-workspace[data-part=map]")';
  const editor = 'document.querySelector("markata-k8s-workspace[data-part=editor]")';
  const terminal = 'document.querySelector("markata-k8s-workspace[data-part=terminal]")';
  const requestAction = 'document.querySelector("markata-k8s-action[data-operation=request]")';
  const showEditor = () => evaluate(`${editor}.querySelector("[data-editor]").scrollIntoView({behavior:"smooth",block:"center"})`);
  const showMap = () => evaluate(`${workspace}.querySelector("[data-observed-summary]").scrollIntoView({behavior:"smooth",block:"center"})`);
  const settleScroll = () => sleep(900);
  const setYAML = async (selector, replicas = 3) => {
    const yaml = `apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  replicas: ${replicas}\n---\napiVersion: v1\nkind: Service\nmetadata:\n  name: web\nspec:\n  selector:\n    app: ${selector}`;
    await evaluate(`${editor}.editor.value=${JSON.stringify(yaml)};${editor}.editor.dispatchEvent(new Event("input",{bubbles:true}))`);
  };
  const pause = sleep;
  await pause(1000);
  await evaluate(`${workspace}.querySelector('[data-op="start"]').click()`);
  await until(`${workspace}.store.requestAdmission().allowed && ${workspace}.store.lab?.state().ready === true`);
  await pause(1800);
  await showEditor();
  await settleScroll();
  await setYAML("web", 3);
  await pause(1100);
  await evaluate(`${editor}.querySelector('[data-op="apply"]').click()`);
  await until(`${workspace}.store.workspaceApplied?.replicas === 3 && !${workspace}.store.busy`);
  await until(`${workspace}.store.lab.resourceSnapshot("pods").filter(p=>p.status?.conditions?.some(c=>c.type==="Ready"&&c.status==="True")).length === 3`);
  await showMap();
  await settleScroll();
  await pause(2200);
  await evaluate(`${terminal}.querySelector(".k8s-workspace__tools summary").click()`);
  await evaluate(`${terminal}.querySelector("[data-command-input]").scrollIntoView({behavior:"smooth",block:"center"})`);
  await settleScroll();
  await evaluate(`${terminal}.querySelector('[data-command-input]').value="kubectl get pods";${terminal}.querySelector('[data-command-run]').click()`);
  await until(`${terminal}.querySelector('[data-command-output]').textContent.includes("NAME") && ${terminal}.querySelector('[data-command-output]').textContent.includes("web")`);
  await pause(2200);
  await showMap();
  await settleScroll();
  const deletedUID = await evaluate(`${workspace}.store.lab.resourceSnapshot("pods")[0].metadata.uid`);
  await evaluate(`${workspace}.querySelector('[data-observed-pods] button[data-op="delete"]').click()`);
  await until(`${workspace}.store.lab.resourceSnapshot("pods").length === 3 && !${workspace}.store.busy && !${workspace}.store.lab.resourceSnapshot("pods").some(p=>p.metadata?.uid===${JSON.stringify(deletedUID)}) && ${workspace}.store.lab.resourceSnapshot("pods").every(p=>p.status?.conditions?.some(c=>c.type==="Ready"&&c.status==="True"))`);
  const replacementUID = await evaluate(`${workspace}.store.lab.resourceSnapshot("pods").find(p=>p.metadata?.uid!==${JSON.stringify(deletedUID)} && p.status?.conditions?.some(c=>c.type==="Ready"&&c.status==="True"))?.metadata?.uid`);
  if (!replacementUID) throw new Error("A new Ready Pod UID was not observed after deletion");
  await showMap();
  await settleScroll();
  await evaluate(`(()=>{const evidence=document.createElement("output");evidence.id="workspace-recording-pod-replacement";evidence.style.cssText="position:fixed;z-index:99999;left:24px;bottom:24px;max-width:min(720px,calc(100vw - 48px));padding:12px 16px;border:1px solid #70d39b;border-radius:8px;background:#10151d;color:#e8f2ec;font:14px/1.5 ui-monospace,monospace;box-shadow:0 4px 24px #0008";evidence.textContent=${JSON.stringify(`Pod replacement observed · 3/3 Ready\nDeleted UID: ${deletedUID}\nNew Ready UID: ${replacementUID}`)};document.body.append(evidence)})()`);
  await pause(1900);
  await evaluate('document.querySelector("#workspace-recording-pod-replacement")?.remove()');
  await showEditor();
  await settleScroll();
  await setYAML("missing", 3);
  await pause(1000);
  await evaluate(`${editor}.querySelector('[data-op="apply"]').click()`);
  await until(`${workspace}.store.workspaceApplied?.selector === "missing" && !${workspace}.store.busy`);
  await until(`${workspace}.store.lab.resourceSnapshot("endpointslices").flatMap(s=>s.endpoints||[]).filter(e=>e.conditions?.ready!==false).length === 0`);
  await showMap();
  await settleScroll();
  await pause(1700);
  await evaluate(`${requestAction}.querySelector("button[data-operation=request]").click()`);
  await until(`${workspace}.store.lastAttempt?.result.includes("ECONNREFUSED")`);
  await until(`${requestAction}.querySelector("output").textContent.includes("ECONNREFUSED")`);
  await pause(2300);
  await showEditor();
  await settleScroll();
  await setYAML("web", 3);
  await pause(1000);
  await evaluate(`${editor}.querySelector('[data-op="apply"]').click()`);
  await until(`${workspace}.store.workspaceApplied?.selector === "web" && !${workspace}.store.busy`);
  await until(`${workspace}.store.lab.state().endpointCount === 3`);
  await until(`${workspace}.store.lab.resourceSnapshot("services").find(s=>s.metadata?.name==="web")?.spec?.selector?.app === "web"`);
  await showMap();
  await settleScroll();
  await pause(1700);
  await evaluate(`${requestAction}.querySelector("button[data-operation=request]").click()`);
  await until(`${workspace}.store.lastAttempt?.result === "HTTP 200" && ${workspace}.store.lastAttempt?.state === "success"`);
  await until(`${requestAction}.querySelector("output").textContent.includes("HTTP 200")`);
  await until(`${workspace}.querySelector('[data-request-result]').textContent === "HTTP 200"`);
  await pause(2300);
  await showMap();
  await settleScroll();
  await pause(3000);
  await evaluate(`${workspace}.scrollIntoView({behavior:"smooth",block:"start"})`);
  await settleScroll();
  await evaluate(`${workspace}.querySelector('[data-op="reset"]').click()`);
  await until(`!${workspace}.store.lab && !${workspace}.store.busy`);
  await until(`${editor}.querySelector('[data-config-state]').textContent === "Applied · 2 replicas, selector app web." && ${terminal}.querySelector('[data-command-output]').hidden && document.querySelector('markata-k8s-topology [data-topology-status]')?.textContent === "Cluster reset. Start this cluster again to begin."`);
  await pause(2400);
  capture = false;
  await capturePromise;
  if (frames.length < 60) throw new Error(`Recording has only ${frames.length} frames`);
  await mkdir(new URL("./article/screenshots/", import.meta.url), { recursive: true });
  const ffmpeg = spawn("ffmpeg", ["-y", "-hide_banner", "-loglevel", "error", "-framerate", "12", "-i", join(frameDir, "frame-%06d.jpg"), "-vf", "scale=1440:-2", "-c:v", "libx264", "-preset", "slow", "-crf", "20", "-pix_fmt", "yuv420p", "-movflags", "+faststart", destination], { stdio: "inherit" });
  const code = await new Promise((resolveExit, rejectExit) => { ffmpeg.once("error", rejectExit); ffmpeg.once("exit", resolveExit); });
  if (code !== 0) throw new Error(`ffmpeg exited with ${code}`);
  console.log(`Recorded ${frames.length} frames from ${join(root, "workspace", "index.html")} to ${destination}`);
} finally {
  try { socket?.close(); } catch {}
  browser.kill("SIGTERM");
  server.close();
}
