import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { mkdir, mkdtemp, readFile, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { extname, join, resolve } from "node:path";

const article = process.argv.includes("--article");
const root = resolve(article ? process.env.K8S_ARTICLE_OUTPUT_DIR || "./article/output" : ".");
const chromium = process.env.CHROMIUM_BIN || "chromium";
const mime = { ".html": "text/html", ".js": "text/javascript", ".mjs": "text/javascript", ".css": "text/css", ".woff2": "font/woff2" };
const server = createServer(async (request, response) => {
  try {
    const requestedPath = resolve(root, `.${new URL(request.url, "http://localhost").pathname}`);
    const path = (await stat(requestedPath)).isDirectory() ? join(requestedPath, "index.html") : requestedPath;
    if (!path.startsWith(`${resolve(root)}/`)) throw new Error("Invalid path");
    const contents = await readFile(path);
    response.writeHead(200, { "content-type": mime[extname(path)] || "application/octet-stream" });
    response.end(contents);
  } catch {
    response.writeHead(404);
    response.end("Not found");
  }
});
await new Promise(resolveListen => server.listen(0, "127.0.0.1", resolveListen));
const { port } = server.address();
const profile = await mkdtemp(join(tmpdir(), "markata-k8s-chromium-"));
const browser = spawn(chromium, [
  "--headless=new", "--no-sandbox", "--disable-gpu", "--no-proxy-server",
  "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE localhost",
  `--user-data-dir=${profile}`, "--remote-debugging-port=0", "about:blank",
], { stdio: "ignore" });
let socket;
const started = Date.now();
try {
  let debugPort;
  const endpointFile = join(profile, "DevToolsActivePort");
  for (let tries = 0; tries < 100; tries++) {
    try {
      [debugPort] = (await readFile(endpointFile, "utf8")).trim().split("\n");
      break;
    } catch {
      if (browser.exitCode !== null) throw new Error(`Chromium exited with ${browser.exitCode}`);
      await new Promise(resolveDelay => setTimeout(resolveDelay, 100));
    }
  }
  if (!debugPort) throw new Error("Timed out waiting for Chromium DevTools");
  const targetResponse = await fetch(`http://127.0.0.1:${debugPort}/json/new?about:blank`, { method: "PUT" });
  const target = await targetResponse.json();
  socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolveOpen, rejectOpen) => { socket.onopen = resolveOpen; socket.onerror = rejectOpen; });
  let id = 0;
  const pending = new Map();
  const requests = [];
  const exceptions = [];
  socket.onmessage = event => {
    const message = JSON.parse(event.data);
    if (message.id && pending.has(message.id)) {
      pending.get(message.id)(message);
      pending.delete(message.id);
    } else if (message.method === "Network.requestWillBeSent") {
      requests.push(message.params.request.url);
    } else if (message.method === "Runtime.exceptionThrown") {
      exceptions.push(message.params.exceptionDetails.text);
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
    if (result.exceptionDetails) throw new Error(result.exceptionDetails.text);
    return result.result.value;
  }
  async function until(expression, timeoutMs = 30000) {
    const deadline = Date.now() + timeoutMs;
    while (Date.now() < deadline) {
      if (await evaluate(expression)) return;
      await new Promise(resolveDelay => setTimeout(resolveDelay, 100));
    }
    throw new Error(`Timed out waiting for ${expression}`);
  }
  await command("Network.enable");
  await command("Runtime.enable");
  await command("Page.enable");
  if (article) {
    const { checkArticle } = await import("./article-smoke.mjs");
    const clickByKeyboard = async selector => {
      await command("Emulation.setDeviceMetricsOverride", { width: 1440, height: 1000, deviceScaleFactor: 1, mobile: false });
      await command("Emulation.setTouchEmulationEnabled", { enabled: false });
      const focused = await evaluate("(() => { const el = document.querySelector(" + JSON.stringify(selector) + "); el.focus(); return el === document.activeElement; })()");
      assert.equal(focused, true, "keyboard target must receive focus");
      await command("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", text: "\r", unmodifiedText: "\r", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
      await command("Input.dispatchKeyEvent", { type: "keyUp", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13 });
    };
    const clickByTouch = async selector => {
      await command("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true, screenWidth: 390, screenHeight: 844 });
      await command("Emulation.setTouchEmulationEnabled", { enabled: true, maxTouchPoints: 1 });
      const point = await evaluate("(() => { const el = document.querySelector(" + JSON.stringify(selector) + "); el.scrollIntoView({ block: 'center', behavior: 'instant' }); const r = el.getBoundingClientRect(); return { x: r.left + r.width / 2, y: r.top + r.height / 2, height: r.height }; })()");
      assert.ok(point.height >= 44, "touch target must be at least 44 CSS pixels high");
      await command("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ id: 1, x: point.x, y: point.y, radiusX: 1, radiusY: 1, force: 1 }] });
      await command("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
    };
    const screenshotDir = process.env.K8S_ARTICLE_SCREENSHOT_DIR;
    const captureScreenshot = screenshotDir ? async (name, { width, height, mobile, colorScheme }) => {
      await mkdir(screenshotDir, { recursive: true });
      await command("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile, screenWidth: width, screenHeight: height });
      await command("Emulation.setTouchEmulationEnabled", { enabled: mobile, maxTouchPoints: 1 });
      await command("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value: colorScheme }] });
      await evaluate("(() => { const mode = " + JSON.stringify(colorScheme) + "; const root = document.documentElement; if (root.dataset.theme !== mode) document.querySelector('.palette-mode-toggle').click(); return root.dataset.theme; })()");
      await evaluate('document.querySelector("markata-k8s-view")?.scrollIntoView({ block: "center", behavior: "instant" })');
      await evaluate('new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))');
      if (mobile) {
        const layout = await evaluate("({ width: window.innerWidth, scrollWidth: document.documentElement.scrollWidth })");
        assert.ok(layout.scrollWidth <= layout.width, "generated article must not overflow the mobile viewport");
      }
      const screenshot = await command("Page.captureScreenshot", { format: "png", captureBeyondViewport: false });
      await writeFile(join(screenshotDir, name), Buffer.from(screenshot.data, "base64"));
    } : undefined;
    await checkArticle({ command, evaluate, until, requests, exceptions, origin: `http://localhost:${port}`, captureScreenshot, clickByKeyboard, clickByTouch });
  } else {
    const appURL = `http://localhost:${port}/`;
    await command("Page.navigate", { url: appURL });
    await until('document.querySelector("#start")?.disabled === false');
    await evaluate('document.querySelector("#start").click()');
    await until('document.querySelector("#send")?.disabled === false');
    assert.match(await evaluate('document.querySelector("#status").textContent'), /routes are initialized/);
    await until('JSON.parse(document.querySelector("#healthy-pods").textContent).filter(pod=>pod.ready).length === 2');
    const initialStates = await evaluate('({healthy:JSON.parse(document.querySelector("#healthy-state").textContent),broken:JSON.parse(document.querySelector("#broken-state").textContent)})');
    assert.equal(initialStates.broken.ready, true, "an observed empty EndpointSlice must enable Send");
    assert.equal(initialStates.broken.endpointSliceObserved, true);
    assert.equal(initialStates.broken.endpointCount, 0, "the mismatched selector must have no ready endpoints");
    assert.equal(initialStates.broken.nodeCount, 3);
    const nodes = { healthy: initialStates.healthy.nodeCount, broken: initialStates.broken.nodeCount };
    assert.deepEqual(nodes, { healthy: 3, broken: 3 });
    await evaluate('document.querySelector("#send").click()');
    await until('document.querySelector("#broken-response").textContent.includes("ECONNREFUSED")');
    const initial = await evaluate('({healthy:JSON.parse(document.querySelector("#healthy-response").textContent),broken:JSON.parse(document.querySelector("#broken-response").textContent)})');
    assert.equal(initial.healthy.status, 200);
    assert.equal(initial.broken.code, "ECONNREFUSED");
    await evaluate('document.querySelector("#repair").click()');
    await until('document.querySelector("#status").textContent.includes("selector repaired")');
    await until('JSON.parse(document.querySelector("#broken-state").textContent).endpointCount === 2');
    const repairedStates = await evaluate('({healthy:JSON.parse(document.querySelector("#healthy-state").textContent),broken:JSON.parse(document.querySelector("#broken-state").textContent)})');
    assert.equal(repairedStates.healthy.endpointCount, 2);
    assert.equal(repairedStates.broken.endpointCount, 2);
    assert.equal(repairedStates.broken.nodeCount, 3, "selector repair must not replace cluster nodes");
    await evaluate('document.querySelector("#send").click()');
    await until('JSON.parse(document.querySelector("#broken-response").textContent).status === 200');
    const busyControls = await evaluate('(()=>{document.querySelector("#scale").click();return {send:document.querySelector("#send").disabled,scale:document.querySelector("#scale").disabled,repair:document.querySelector("#repair").disabled,reset:document.querySelector("#reset").disabled}})()');
    assert.deepEqual(busyControls, { send: true, scale: true, repair: true, reset: true });
    await until('JSON.parse(document.querySelector("#healthy-pods").textContent).filter(pod=>pod.ready).length === 3 && JSON.parse(document.querySelector("#broken-pods").textContent).filter(pod=>pod.ready).length === 3');
    await until('document.querySelector("#scale").disabled === false');
    await evaluate('document.querySelector("#reset").click()');
    await until('document.querySelector("#send").disabled === true && document.querySelector("#status").textContent.includes("Closed both")');
    await evaluate('document.querySelector("#start").click()');
    await until('document.querySelector("#send")?.disabled === false');
    await evaluate('document.querySelector("#reset").click()');
    await until('document.querySelector("#status").textContent.includes("Closed both")');
    const externalRequests = requests.filter(url => !url.startsWith(`http://localhost:${port}/`));
    assert.ok(requests.length > 0, "network observation must capture the first page request");
    assert.equal(requests[0], appURL, "the first observed request must be the initial app navigation");
    assert.deepEqual(externalRequests, [], "browser must not request external assets or services");
    assert.deepEqual(exceptions, [], "browser runtime must not throw uncaught exceptions");
    const bundleBytes = (await stat(join(root, "dist/browser.js"))).size;
    console.log(JSON.stringify({
      result: "passed", browser: chromium, offline: true, clusterCount: 2,
      initialHealthyStatus: initial.healthy.status, initialBrokenCode: initial.broken.code,
      repairedStatus: 200, defaultNodesPerCluster: nodes.healthy, totalDefaultNodes: nodes.healthy + nodes.broken,
      scaledReadyPodsPerCluster: 3, controlsBusyThroughPairedScale: true, restarted: true,
      externalRequests: externalRequests.length, uncaughtExceptions: exceptions.length,
      bundleBytes, startupAndRunMs: Date.now() - started,
    }, null, 2));
  }
} finally {
  socket?.close();
  server.close();
  browser.kill("SIGTERM");
  await new Promise(resolveClose => browser.once("exit", resolveClose));
  await rm(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
}
