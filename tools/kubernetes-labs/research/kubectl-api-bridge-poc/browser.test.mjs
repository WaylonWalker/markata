import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { spawn } from "node:child_process";
import { rm } from "node:fs/promises";
import { setTimeout as delay } from "node:timers/promises";

const host = "127.0.0.1";
const pageURL = `http://${host}:4174/api-bridge.html`;
const chromium = process.env.CHROMIUM ?? "/usr/bin/chromium";
const debugPort = 9325;
const profile = `/tmp/kubectl-2302/chrome-api-bridge-test-${process.pid}`;
const expectedAssets = [
  {
    path: "/kubectl",
    bytes: 57_868_450,
    sha256: "da160b41491cc5c5e575d78bb665810fb900f70fad666d834094b24ec56d304f",
  },
  {
    path: "/unkernel.wasm",
    bytes: 10_846_364,
    sha256: "bb349514daa91fd08ab878e4af8684331ee417fe202514269d04436b43cfae46",
  },
];

const assetEvidence = [];
for (const asset of expectedAssets) {
  let response;
  try {
    response = await fetch(`http://${host}:4174${asset.path}`);
  } catch (error) {
    throw new Error(`Vite must be serving ${asset.path} on ${host}:4174 before this test runs`, { cause: error });
  }
  assert.equal(response.status, 200, `missing local test asset ${asset.path}`);
  const bytes = Buffer.from(await response.arrayBuffer());
  const sha256 = createHash("sha256").update(bytes).digest("hex");
  assert.equal(bytes.length, asset.bytes, `unexpected asset size: ${asset.path}`);
  assert.equal(sha256, asset.sha256, `checksum mismatch: ${asset.path}`);
  assetEvidence.push({ path: asset.path, bytes: bytes.length, sha256 });
}

const browser = spawn(chromium, [
  "--headless=new",
  "--no-sandbox",
  "--disable-dev-shm-usage",
  "--disable-gpu",
  "--disable-background-networking",
  "--disable-component-update",
  "--disable-sync",
  "--disable-default-apps",
  "--disable-extensions",
  "--no-first-run",
  "--no-default-browser-check",
  "--remote-allow-origins=*",
  `--remote-debugging-port=${debugPort}`,
  `--user-data-dir=${profile}`,
  "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE localhost, EXCLUDE 127.0.0.1",
  "about:blank",
], { stdio: ["ignore", "ignore", "pipe"] });

let browserErrors = "";
browser.stderr.on("data", chunk => { browserErrors += chunk.toString(); });
let socket;

try {
  let version;
  for (let attempt = 0; attempt < 100; attempt++) {
    try {
      version = await (await fetch(`http://${host}:${debugPort}/json/version`)).json();
      break;
    } catch {
      await delay(100);
    }
  }
  assert.ok(version, `Chromium DevTools did not start: ${browserErrors}`);

  const target = await (await fetch(`http://${host}:${debugPort}/json/new?about:blank`, {
    method: "PUT",
  })).json();
  socket = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    socket.addEventListener("open", resolve, { once: true });
    socket.addEventListener("error", reject, { once: true });
  });

  let nextId = 0;
  const pending = new Map();
  const browserRequests = [];
  socket.addEventListener("message", event => {
    const message = JSON.parse(event.data);
    if (message.method === "Network.requestWillBeSent") {
      browserRequests.push(message.params.request.url);
    }
    if (message.id && pending.has(message.id)) {
      const waiter = pending.get(message.id);
      pending.delete(message.id);
      if (message.error) waiter.reject(message.error);
      else waiter.resolve(message.result);
    }
  });

  const cdp = (method, params = {}) => new Promise((resolve, reject) => {
    const id = ++nextId;
    pending.set(id, { resolve, reject });
    socket.send(JSON.stringify({ id, method, params }));
  });

  await cdp("Network.enable");
  await cdp("Page.enable");
  await cdp("Page.navigate", { url: pageURL });

  let pageText = "starting";
  const deadline = Date.now() + 60_000;
  while (Date.now() < deadline && pageText === "starting") {
    await delay(200);
    const value = await cdp("Runtime.evaluate", {
      expression: 'document.querySelector("#result")?.textContent || "missing result node"',
      returnByValue: true,
    });
    pageText = value.result?.value ?? "no page result";
  }

  assert.notEqual(pageText, "starting", "browser PoC did not finish within 60 seconds");
  const result = JSON.parse(pageText);
  assert.equal(result.kind, "result", JSON.stringify(result, null, 2));
  const data = result.data;

  assert.equal(data.ok, true, JSON.stringify(data.commands, null, 2));
  assert.deepEqual(data.teardown.errors, []);
  assert.equal(data.memoryMiB, 1024);
  assert.equal(data.clusterId, "w8s-cluster-1");
  assert.deepEqual(result.externalBrowserRequests, []);
  assert.ok(browserRequests.length > 0, "expected requests for local page assets");

  const externalRequests = browserRequests.filter(url => {
    const parsed = new URL(url);
    return !["127.0.0.1", "localhost", "[::1]"].includes(parsed.hostname);
  });
  assert.deepEqual(externalRequests, [], `unexpected browser egress: ${externalRequests.join(", ")}`);

  const commands = data.commands;
  assert.equal(commands.length, 4);
  assert.ok(commands.every(command => command.exitCode === 0));
  assert.ok(data.podSnapshots.length >= 3, `expected initial, watch-bootstrap, and post-watch lists: ${data.podSnapshots.length}`);
  const initialPods = data.podSnapshots[0];
  const postWatchPods = data.podSnapshots[data.podSnapshots.length - 1];
  assert.equal(initialPods.length, 2);
  assert.ok(initialPods.every(pod => pod.name.startsWith("web-")));
  for (const pod of initialPods) {
    assert.match(commands[1].stdout, new RegExp(pod.name));
    assert.match(commands[2].stdout, new RegExp(pod.name));
  }
  assert.match(commands[2].stdout, /watch-proof/, "official kubectl did not print the post-start watch event");
  assert.match(commands[3].stdout, /watch-proof/);

  const paths = data.requests.map(request => `${request.method} ${request.path}`);
  for (const endpoint of ["/api", "/apis", "/api/v1"]) {
    assert.ok(paths.some(path => path === `GET ${endpoint}` || path.startsWith(`GET ${endpoint}?`)),
      `missing discovery request ${endpoint}: ${JSON.stringify(paths)}`);
  }
  assert.ok(paths.some(path => path.includes("/pods?") && path.includes("watch=true")),
    "missing Pod watch request");
  const initialEvents = data.watchEvents.filter(event => initialPods.some(pod => pod.name === event.name));
  assert.equal(initialEvents.length, 2);
  assert.ok(initialEvents.every(event => event.type === "ADDED"));
  const update = data.watchUpdates.find(entry => entry.action === "cluster.apply Pod add");
  assert.ok(update, JSON.stringify(data.watchUpdates));
  assert.ok(update.applyRequestedAtMs > update.startedAtMs, "Pod add must be requested after watch start");
  const addedEvent = data.watchEvents.find(event => event.name === update.identity.name);
  assert.ok(addedEvent, `no watch event for post-start Pod: ${JSON.stringify(data.watchEvents)}`);
  assert.equal(addedEvent.type, "ADDED");
  assert.ok(addedEvent.observedAtMs >= update.applyRequestedAtMs, "watch event must follow the Cluster add request");
  const matchingPod = postWatchPods.find(pod => pod.name === addedEvent.name);
  assert.ok(matchingPod, `post-start event missing from subsequent list: ${JSON.stringify(postWatchPods)}`);
  for (const key of ["apiVersion", "kind", "namespace", "name", "uid"]) {
    if (addedEvent[key] !== undefined) assert.equal(matchingPod[key], addedEvent[key], `event/list ${key} mismatch`);
  }
  assert.equal(data.watchCancelObserved, true,
    `expected local bridge teardown to abort the watch request: ${JSON.stringify({ teardown: data.teardown, requests: data.requests })}`);
  assert.equal(data.watchCancelReason, "request-abort", `unexpected cancellation source: ${data.watchCancelReason}`);
  assert.match(data.networkDevices, /\blo:/);
  assert.match(data.networkDevices, /\beth0:/);

  assert.ok(data.uptimeMs > 0 && data.uptimeMs < 20_000, `unbounded guest uptime: ${data.uptimeMs}`);
  for (const [name, elapsedMs] of Object.entries(data.teardown)) {
    if (!name.endsWith("Ms")) continue;
    assert.ok(Number.isFinite(elapsedMs), `${name} did not report a duration`);
    assert.ok(elapsedMs < 2_000, `${name} exceeded the 2 second cleanup bound: ${elapsedMs}ms`);
  }
  assert.ok("vmStopMs" in data.teardown && "clusterCloseMs" in data.teardown);
  assert.ok(Object.keys(data.teardown).every(name => [
    "bridgeCloseMs", "watchCancelMs", "informerStopMs", "vmStopMs", "clusterCloseMs", "errors",
  ].includes(name)));
  assert.ok("watchCancelMs" in data.teardown, "watch response cancellation was not timed");
  assert.ok("bridgeCloseMs" in data.teardown, "bridge teardown was not timed");

  console.log(JSON.stringify({
    chromium: version.Browser,
    localAssets: assetEvidence,
    browserRequestCount: browserRequests.length,
    externalRequestCount: externalRequests.length,
    clusterId: data.clusterId,
    commands: data.commands.map(command => ({ args: command.args, exitCode: command.exitCode })),
    initialPodNames: initialPods.map(pod => pod.name),
    postWatchPodNames: postWatchPods.map(pod => pod.name),
    discoveryListWatchRequests: paths,
    watchEvents: data.watchEvents,
    watchUpdate: update,
    watchCancellation: { observed: data.watchCancelObserved, reason: data.watchCancelReason },
    networkDevices: data.networkDevices,
    netStats: data.netStats,
    memoryMiB: data.memoryMiB,
    guestUptimeMs: data.uptimeMs,
    teardown: data.teardown,
    harnessElapsedMs: data.elapsedMs,
  }, null, 2));
} finally {
  try { socket?.close(); } catch {}
  browser.kill("SIGTERM");
  await Promise.race([
    new Promise(resolve => browser.once("exit", resolve)),
    delay(3_000),
  ]);
  await rm(profile, { recursive: true, force: true, maxRetries: 8, retryDelay: 100 });
}
