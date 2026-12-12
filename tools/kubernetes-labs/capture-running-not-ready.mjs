// Capture the running-not-ready scenes from a built article site.
// Usage: node capture-running-not-ready.mjs [output-dir] [--quick]
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { mkdir, mkdtemp, readFile, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { extname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const args = process.argv.slice(2);
const quick = args.includes("--quick");
const out = resolve(args.find(arg => !arg.startsWith("--")) || fileURLToPath(new URL("./article/screenshots/", import.meta.url)));
const root = fileURLToPath(new URL("./article/output/", import.meta.url));
await mkdir(out, { recursive: true });
const mime = { ".html": "text/html", ".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css", ".woff2": "font/woff2", ".svg": "image/svg+xml" };
const server = createServer(async (request, response) => {
  try {
    const path = resolve(root, `.${new URL(request.url, "http://localhost").pathname}`);
    const file = (await stat(path)).isDirectory() ? join(path, "index.html") : path;
    if (!file.startsWith(`${resolve(root)}/`)) throw new Error("invalid path");
    response.writeHead(200, { "content-type": mime[extname(file)] || "application/octet-stream" });
    response.end(await readFile(file));
  } catch { response.writeHead(404); response.end("Not found"); }
});
await new Promise(ok => server.listen(0, "127.0.0.1", ok));
const origin = `http://localhost:${server.address().port}`;
const profile = await mkdtemp(join(tmpdir(), "running-not-ready-"));
const browser = spawn(process.env.CHROMIUM_BIN || "chromium", [
  "--headless=new", "--no-sandbox", "--disable-gpu", "--no-proxy-server",
  "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE localhost", "--window-size=1440,1000",
  `--user-data-dir=${profile}`, "--remote-debugging-port=0", "about:blank",
], { stdio: "ignore" });
const sleep = ms => new Promise(ok => setTimeout(ok, ms));
let socket;
const requests = [];
const exceptions = [];
try {
  let port;
  for (let i = 0; i < 100 && !port; i++) { try { [port] = (await readFile(join(profile, "DevToolsActivePort"), "utf8")).trim().split("\n"); } catch { await sleep(100); } }
  const target = await (await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: "PUT" })).json();
  socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((ok, fail) => { socket.onopen = ok; socket.onerror = fail; });
  let id = 0;
  const pending = new Map();
  const listeners = new Map();
  socket.onmessage = event => {
    const message = JSON.parse(event.data);
    if (message.id && pending.has(message.id)) { pending.get(message.id)(message); pending.delete(message.id); }
    if (message.method === "Network.requestWillBeSent") requests.push(message.params.request.url);
    if (message.method === "Runtime.exceptionThrown") exceptions.push(message.params.exceptionDetails.text);
    if (message.method === "Runtime.consoleAPICalled" && message.params.type === "error") exceptions.push(message.params.args.map(arg => arg.description ?? arg.value).join(" "));
    listeners.get(message.method)?.(message.params);
  };
  const cmd = (method, params = {}) => new Promise((ok, fail) => {
    const n = ++id;
    pending.set(n, message => message.error ? fail(new Error(JSON.stringify(message.error))) : ok(message.result));
    socket.send(JSON.stringify({ id: n, method, params }));
  });
  const evaluate = async expression => {
    const result = await cmd("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
    if (result.exceptionDetails) throw new Error(`${result.exceptionDetails.text}: ${expression}`);
    return result.result.value;
  };
  const until = async (expression, timeout = 30000) => {
    const end = Date.now() + timeout;
    while (Date.now() < end) { if (await evaluate(expression)) return; await sleep(40); }
    throw new Error(`timeout: ${expression}`);
  };
  await cmd("Network.enable"); await cmd("Page.enable"); await cmd("Runtime.enable");

  const scene = moment => `document.querySelector('markata-k8s-scene[data-moment=${moment}]')`;
  const store = `${scene("lifecycle")}.store`;
  const setView = async (view, mode, reduce = false) => {
    await cmd("Emulation.setDeviceMetricsOverride", { width: view === "desktop" ? 1440 : 390, height: view === "desktop" ? 1000 : 844, deviceScaleFactor: view === "desktop" ? 1 : 2, mobile: view === "mobile" });
    await cmd("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: mode }, { name: "prefers-reduced-motion", value: reduce ? "reduce" : "no-preference" }] });
    await evaluate(`(()=>{const r=document.documentElement;const p=getComputedStyle(r).getPropertyValue(${JSON.stringify(mode === "light" ? "--palette-light" : "--palette-dark")}).replace(/["']/g,'').trim();if(window.markata?.paletteSwitcher?.setColorMode)window.markata.paletteSwitcher.setColorMode(${JSON.stringify(mode)});else{r.dataset.theme=${JSON.stringify(mode)};r.classList.toggle('dark',${JSON.stringify(mode === "dark")});r.dataset.palette=p}document.querySelectorAll('.article-progress').forEach(e=>e.style.display='none')})()`);
    await until(`document.documentElement.dataset.theme===${JSON.stringify(mode)}`);
    await sleep(120);
  };
  const shoot = async (moment, name, pad = 16) => {
    await evaluate(`${scene(moment)}.scrollIntoView({block:'center',behavior:'instant'})`);
    await sleep(60);
    const box = await evaluate(`(()=>{const r=${scene(moment)}.getBoundingClientRect();return {x:Math.max(0,r.left-${pad}),y:Math.max(0,r.top+scrollY-${pad}),width:Math.min(innerWidth,r.width+${pad * 2}),height:r.height+${pad * 2}}})()`);
    const shot = await cmd("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip: { ...box, scale: 1 } });
    await writeFile(join(out, `${name}.png`), Buffer.from(shot.data, "base64"));
    console.log("captured", name);
  };
  const click = (moment, operation) => evaluate(`${scene(moment)}.querySelector('button[data-operation="${operation}"]').click()`);
  const settledReady = `${store}.pods[0]?.ready && ${store}.lab.state().endpointCount===1 && !${store}.busy`;
  const freshStart = async () => {
    if (await evaluate(`Boolean(${store}.lab)`)) await click("lifecycle", "restart");
    else await click("lifecycle", "start");
  };

  // No-JavaScript fallback first.
  await cmd("Emulation.setScriptExecutionDisabled", { value: true });
  await cmd("Page.navigate", { url: `${origin}/running-not-ready/` });
  await sleep(800);
  // The site theme switcher needs JavaScript, so the static page has one theme.
  for (const mode of ["default"]) {
    await cmd("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
    await sleep(150);
    const shot = await cmd("Page.captureScreenshot", { format: "png", captureBeyondViewport: true, clip: await evaluate(`(()=>{const r=document.querySelector('markata-k8s-scene[data-moment=probe]').getBoundingClientRect();return {x:0,y:r.top+scrollY-12,width:innerWidth,height:r.height+24,scale:1}})()`) });
    await writeFile(join(out, `rnr-static-nojs-probe-mobile.png`), Buffer.from(shot.data, "base64"));
  }
  await cmd("Emulation.setScriptExecutionDisabled", { value: false });
  await cmd("Page.navigate", { url: `${origin}/running-not-ready/` });
  await until(`${scene("lifecycle")}?.querySelector('button[data-operation=start]')`);

  const combos = quick ? [["desktop", "dark"]] : [["desktop", "light"], ["desktop", "dark"], ["mobile", "light"], ["mobile", "dark"]];
  for (const [view, mode] of combos) {
    await setView(view, mode);
    const tag = `${view}-${mode}`;
    // Moment 1: catch the observed Running-but-not-Ready step, then Ready.
    await evaluate(`${scene("lifecycle")}.scrollIntoView({block:'center',behavior:'instant'})`);
    await freshStart();
    await until(`${scene("lifecycle")}.querySelector('[data-pod]').dataset.phase==='Running' && ${scene("lifecycle")}.querySelector('[data-pod]').dataset.ready==='false'`);
    await sleep(380);
    await shoot("lifecycle", `rnr-1-running-not-ready-${tag}`);
    await until(`${scene("lifecycle")}.querySelector('[data-pod]').dataset.ready==='true' && ${settledReady}`);
    await evaluate(`${scene("lifecycle")}.querySelector('[data-evidence]').open=true`);
    await sleep(1300);
    await shoot("lifecycle", `rnr-1-ready-${tag}`);
    await evaluate(`${scene("lifecycle")}.querySelector('[data-evidence]').open=false`);
    // Moment 2: requests travel to the answering Pod.
    await evaluate(`${scene("traffic")}.scrollIntoView({block:'center',behavior:'instant'})`);
    await click("traffic", "traffic");
    await until(`${store}.traffic.records.filter(r=>r.outcome?.servedBy).length>=6`);
    await sleep(170);
    await shoot("traffic", `rnr-2-traffic-${tag}`);
    // Moment 3: fail readiness while traffic keeps flowing.
    await evaluate(`${scene("probe")}.scrollIntoView({block:'center',behavior:'instant'})`);
    await until(`${scene("probe")}.querySelector('button[data-operation="fail-readiness"]').getAttribute('aria-disabled')==='false'`);
    await click("probe", "fail-readiness");
    await until(`${store}.pods[0]?.ready===false && ${store}.traffic.records.filter(r=>r.outcome&&!r.outcome.status).length>=3`);
    await sleep(240);
    await shoot("probe", `rnr-3-failing-${tag}`);
    await until(`!${store}.busy`);
    await click("probe", "restore-readiness");
    await until(`${settledReady} && ${store}.traffic.records.at(-1)?.outcome?.status===200 && ${store}.traffic.records.filter(r=>r.outcome?.status===200).length>=1`);
    await sleep(1100);
    await evaluate(`${scene("probe")}.querySelector('[data-evidence]').open=true`);
    await shoot("probe", `rnr-3-recovered-${tag}`);
    await evaluate(`${scene("probe")}.querySelector('[data-evidence]').open=false`);
    if (await evaluate(`${store}.traffic.running`)) await click("traffic", "traffic");
    const overflow = await evaluate("document.documentElement.scrollWidth > document.documentElement.clientWidth");
    if (overflow) throw new Error(`horizontal overflow at ${tag}`);
  }

  if (!quick) {
    // Reduced motion: no travel, static path marks and stepped tape.
    await setView("desktop", "light", true);
    await freshStart();
    await until(settledReady);
    await click("traffic", "traffic");
    await until(`${store}.traffic.records.filter(r=>r.outcome).length>=4`);
    await shoot("traffic", "rnr-2-traffic-reduced-motion-desktop-light");
    await click("traffic", "traffic");

    // Recording: a reader fails the probe while traffic flows, then restores it.
    await setView("desktop", "dark");
    await freshStart();
    await until(settledReady);
    await evaluate(`${scene("probe")}.scrollIntoView({block:'center',behavior:'instant'})`);
    await sleep(300);
    const frameDir = join(profile, "frames");
    await mkdir(frameDir);
    const frames = [];
    const box = await evaluate(`(()=>{const r=${scene("probe")}.getBoundingClientRect();return {x:Math.round(r.left-12),y:Math.round(r.top-12),w:Math.round(r.width+24),h:Math.round(r.height+24)}})()`);
    listeners.set("Page.screencastFrame", async params => {
      const file = join(frameDir, `f${String(frames.length).padStart(5, "0")}.jpg`);
      frames.push({ file, time: params.metadata.timestamp });
      await writeFile(file, Buffer.from(params.data, "base64"));
      void cmd("Page.screencastFrameAck", { sessionId: params.sessionId }).catch(() => {});
    });
    await cmd("Page.startScreencast", { format: "jpeg", quality: 88, everyNthFrame: 1 });
    const caption = text => evaluate(`(()=>{let b=document.querySelector('[data-capture-caption]');if(!b){b=document.createElement('div');b.dataset.captureCaption='';b.style='position:fixed;z-index:99999;left:${box.x + 14}px;top:${box.y + box.h - 44}px;padding:6px 10px;border-radius:5px;background:#000c;color:#fff;font:600 13px system-ui';document.body.append(b)}b.textContent=${JSON.stringify(text)}})()`).catch(() => {});
    await evaluate(`${scene("probe")}.querySelector('button[data-operation="traffic"]').focus()`);
    await caption("Reader sends traffic");
    await click("probe", "traffic");
    await sleep(2600);
    await evaluate(`${scene("probe")}.querySelector('button[data-operation="fail-readiness"]').focus()`);
    await caption("Reader fails the readiness probe");
    await click("probe", "fail-readiness");
    await sleep(3800);
    await until(`!${store}.busy`);
    await evaluate(`${scene("probe")}.querySelector('button[data-operation="restore-readiness"]').focus()`);
    await caption("Reader restores the probe");
    await click("probe", "restore-readiness");
    await sleep(4200);
    await cmd("Page.stopScreencast");
    listeners.delete("Page.screencastFrame");
    await sleep(200);
    const list = frames.map((frame, index) => `file '${frame.file}'\nduration ${Math.max(0.016, ((frames[index + 1]?.time ?? frame.time + 0.1) - frame.time)).toFixed(4)}`).join("\n");
    await writeFile(join(frameDir, "list.txt"), `${list}\nfile '${frames.at(-1).file}'\n`);
    const crop = `crop=${box.w}:${box.h}:${box.x}:${box.y},scale=trunc(iw/2)*2:trunc(ih/2)*2`;
    const ff = spawn("ffmpeg", ["-y", "-loglevel", "error", "-f", "concat", "-safe", "0", "-i", join(frameDir, "list.txt"), "-vf", `${crop},fps=30`, "-pix_fmt", "yuv420p", join(out, "rnr-probe-failure-recovery-desktop-dark.mp4")], { stdio: "inherit" });
    await new Promise((ok, fail) => ff.on("exit", code => code === 0 ? ok() : fail(new Error(`ffmpeg exited ${code}`))));
    console.log("recorded", frames.length, "frames");
  }
  const offsite = requests.filter(url => !url.startsWith(origin) && !url.startsWith("data:"));
  console.log(JSON.stringify({ offsiteRequests: offsite, exceptions }, null, 2));
  if (offsite.length || exceptions.length) process.exitCode = 1;
} finally {
  socket?.close();
  browser.kill("SIGTERM");
  server.close();
  await rm(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 }).catch(() => {});
}
