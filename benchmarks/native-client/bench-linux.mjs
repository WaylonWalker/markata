import { spawn, execFileSync } from 'node:child_process';
import { mkdtemp, mkdir, readdir, rm, stat, writeFile } from 'node:fs/promises';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(here, '../..');
const binPath = process.env.MARKATA_BIN;
const resultPath = process.env.RESULT_PATH || path.join(here, 'results/linux-x86_64.json');
const chromePath = process.env.CHROMIUM_BIN || 'chromium';
const runCount = Number(process.env.RUNS || 10);
const siteFileCount = Number(process.env.SITE_FILES || 3000);
const idleCPUWindowMS = Number(process.env.IDLE_CPU_MS || 10000);
const timeoutMS = Number(process.env.TIMEOUT_MS || 90000);
const liveChildren = new Set();

class CDP {
  constructor(socket) {
    this.socket = socket;
    this.nextId = 1;
    this.pending = new Map();
    socket.addEventListener('message', event => {
      let message;
      try { message = JSON.parse(event.data); } catch { return; }
      if (!message.id) return;
      const pending = this.pending.get(message.id);
      if (!pending) return;
      this.pending.delete(message.id);
      if (message.error) pending.reject(new Error(message.error.message));
      else pending.resolve(message.result || {});
    });
    socket.addEventListener('close', () => {
      for (const pending of this.pending.values()) pending.reject(new Error('CDP connection closed.'));
      this.pending.clear();
    });
  }
  static async connect(url) {
    const socket = new WebSocket(url);
    await new Promise((resolve, reject) => {
      socket.addEventListener('open', resolve, { once: true });
      socket.addEventListener('error', () => reject(new Error(`Could not connect to CDP: ${url}`)), { once: true });
    });
    return new CDP(socket);
  }
  send(method, params = {}) {
    const id = this.nextId++;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.socket.send(JSON.stringify({ id, method, params }));
    });
  }
  close() { this.socket.close(); }
}

if (!binPath || !existsSync(binPath)) throw new Error('Set MARKATA_BIN to a built markata-go executable.');
if (!Number.isInteger(runCount) || runCount < 3) throw new Error('RUNS must be an integer of at least 3.');
if (!Number.isInteger(siteFileCount) || siteFileCount < 100) throw new Error('SITE_FILES must be an integer of at least 100.');

const tempRoot = await mkdtemp(path.join(os.tmpdir(), 'markata-native-client-2511-'));
const workspace = path.join(tempRoot, 'site');
const profileRoot = path.join(tempRoot, 'profiles');
await mkdir(path.join(workspace, 'posts', 'generated'), { recursive: true });
await mkdir(profileRoot, { recursive: true });

const fixtureText = i => `---\ntitle: Generated benchmark note ${i}\npublished: true\ntags: [benchmark]\n---\n\n# Generated note ${i}\n\nThis deterministic page belongs to the ${siteFileCount}-document startup fixture.\n\n- same local workspace\n- same Go workbench and renderer\n- no remote assets\n`;
await writeFile(path.join(workspace, 'markata-go.toml'), '[markata-go]\ntitle = "Native client benchmark"\nurl = "https://example.invalid"\noutput_dir = "output"\n\n[markata-go.glob]\npatterns = ["posts/**/*.md"]\n');
await writeFile(path.join(workspace, 'posts', 'benchmark.md'), '---\ntitle: Benchmark editor page\npublished: true\ntags: [benchmark]\n---\n\n# Benchmark editor page\n\nThis document is the common input for edit-to-preview measurements.\n');
for (let i = 0; i < siteFileCount; i++) {
  const name = `note-${String(i).padStart(5, '0')}.md`;
  await writeFile(path.join(workspace, 'posts', 'generated', name), fixtureText(i));
}
const host = hostInfo(chromePath);
const fixtureBytes = await treeBytes(workspace);

const serverPort = await reservePort();
const serverAddress = `127.0.0.1:${serverPort}`;
const baseURL = `http://${serverAddress}`;
const editorURL = `${baseURL}/edit/posts/benchmark.md`;
const serverSpawnAt = performance.now();
const server = spawn(binPath, ['editor', '--workspace', workspace, '--listen', serverAddress], {
  stdio: ['ignore', 'ignore', 'pipe'],
});
liveChildren.add(server);
let serverLog = '';
server.stderr.setEncoding('utf8');
server.stderr.on('data', chunk => { serverLog += chunk; });

const results = {
  schema_version: 1,
  repository_revision: execFileSync('git', ['-C', repoRoot, 'rev-parse', 'HEAD'], {encoding: 'utf8'}).trim(),
  test_kind: 'chromium-headless-workbench-baseline',
  note: 'This is a standalone Chromium app-window baseline, not an installed OS PWA. The app and Workbench use the existing CodeMirror and Go renderer.',
  host,
  fixture: { markdown_files: siteFileCount + 1, generated_markdown_files: siteFileCount, generated_content_bytes: fixtureBytes },
  server: { command: [binPath, 'editor', '--workspace', '<temp-site>', '--listen', serverAddress], executable_bytes: (await stat(binPath)).size },
  chromium: { executable: chromePath, version: commandVersion(chromePath, '--version') },
  measurements: [],
  offline_restart: null,
};
results.fixture.generated_content_bytes = await treeBytes(workspace);

const liveBrowsers = new Set();
try {
  await waitForHTTP(`${baseURL}/manifest.webmanifest`, timeoutMS, () => serverLog);
  results.server.spawn_to_ready_ms = performance.now() - serverSpawnAt;

  for (let index = 0; index < runCount; index++) {
    const profile = path.join(profileRoot, `run-${index + 1}`);
    const browser = await launchChromium(editorURL, profile, chromePath, timeoutMS);
    liveBrowsers.add(browser);
    await browser.until(`(() => {
      const editor = document.querySelector('.CodeMirror')?.CodeMirror;
      return Boolean(editor && Number.isFinite(window.MarkataStartupStatus?.snapshot().editor_ready_ms));
    })()`);
    const browserSpawnToEditorReadyMS = performance.now() - browser.spawnAt;
    await browser.until('Number.isFinite(window.MarkataStartupStatus?.snapshot().first_preview_ms)');
    const editReady = await browser.evaluate(`(async () => ({
      startup: window.MarkataStartupStatus.snapshot(),
      navigation: performance.getEntriesByType('navigation')[0]?.toJSON() ?? null,
      resources: performance.getEntriesByType('resource').map(entry => ({name: new URL(entry.name).pathname, transfer_size: entry.transferSize, duration_ms: entry.duration})),
      storage: navigator.storage?.estimate ? await navigator.storage.estimate() : null,
      sw: {supported: 'serviceWorker' in navigator, registrations: (await navigator.serviceWorker?.getRegistrations?.() ?? []).length, controlled: Boolean(navigator.serviceWorker?.controller)},
      editor: Boolean(document.querySelector('.CodeMirror')?.CodeMirror),
      status: document.querySelector('#status')?.textContent ?? null,
    }))()`);
    const tree = processTree([server.pid, browser.process.pid]);
    const previewSamples = [];
    for (let sample = 0; sample < 2; sample++) {
      const marker = `native-client-bench-${index + 1}-${sample + 1}`;
      const inserted = JSON.stringify(`\n\n## ${marker}\n`);
      const previousCount = await browser.evaluate('window.MarkataDiagnostics.snapshot().measurements.edit_to_preview?.count ?? 0');
      await browser.evaluate(`(() => {
        const editor = document.querySelector('.CodeMirror')?.CodeMirror;
        if (!editor) throw new Error('CodeMirror is not ready');
        editor.replaceRange(${inserted}, editor.getCursor('end'), null, '+benchmark');
        return true;
      })()`);
      await browser.until(`(window.MarkataDiagnostics.snapshot().measurements.edit_to_preview?.count ?? 0) > ${previousCount}`, timeoutMS);
      const preview = await browser.evaluate('window.MarkataDiagnostics.snapshot().preview_pipeline');
      previewSamples.push({
        edit_to_preview_ms: preview?.stages ? Object.values(preview.stages).reduce((sum, value) => sum + value, 0) : null,
        stages: preview?.stages ?? null,
        renderer: preview?.details?.engine ?? null,
        go_render_ms: preview?.details?.go_render_ms ?? null,
        server_queue_ms: preview?.details?.queue_ms ?? null,
        input_bytes: preview?.details?.input_bytes ?? null,
        html_bytes: preview?.details?.html_bytes ?? null,
      });
    }
    results.measurements.push({
      run: index + 1,
      browser_spawn_to_edit_ready_ms: browserSpawnToEditorReadyMS,
      editor_ready_to_first_preview_ms: editReady.startup.first_preview_ms === null || editReady.startup.editor_ready_ms === null
        ? null : editReady.startup.first_preview_ms - editReady.startup.editor_ready_ms,
      workbench_startup: editReady.startup,
      process_tree_at_edit_ready: tree,
      resources: editReady.resources,
      navigation_transfer_bytes: editReady.navigation?.transferSize ?? null,
      resource_transfer_bytes: editReady.resources.reduce((sum, entry) => sum + entry.transfer_size, 0),
      transfer_bytes: (editReady.navigation?.transferSize ?? 0) + editReady.resources.reduce((sum, entry) => sum + entry.transfer_size, 0),
      storage_estimate: editReady.storage,
      service_worker: editReady.sw,
      site_index_ready_at_snapshot: editReady.startup.site_index?.ready ?? false,
      preview_samples: previewSamples,
    });
    if (index === 0) {
      try {
        await browser.until('window.MarkataStartupStatus.snapshot().site_index?.ready === true', timeoutMS);
        results.measurements[index].site_index_completed_in_page = await browser.evaluate('window.MarkataStartupStatus.snapshot().site_index');
      } catch (error) {
        results.measurements[index].site_index_completed_in_page = {ready: false, error: String(error)};
      }
    }
    if (index < runCount - 1) {
      await browser.close();
      liveBrowsers.delete(browser);
    }
  }

  const lastBrowser = [...liveBrowsers].at(-1);
  const cpuSample = await measureIdleCPU([server.pid, lastBrowser.process.pid], idleCPUWindowMS);
  results.idle_cpu = cpuSample;
  const share = await lastBrowser.evaluate(`(async () => {
    await navigator.serviceWorker.ready;
    const form = new FormData();
    form.set('share_title', 'Native benchmark offline restart');
    form.set('share_text', 'offline-capture-2511');
    form.set('share_url', '');
    const response = await fetch('/share-target', {method: 'POST', body: form});
    return {status: response.status, body: await response.json(), controller: Boolean(navigator.serviceWorker.controller)};
  })()`);
  await lastBrowser.close();
  liveBrowsers.delete(lastBrowser);
  await stopProcess(server);

  if (share.status === 201 && share.body.share_id) {
    const offlineURL = `${baseURL}/?share_id=${encodeURIComponent(share.body.share_id)}`;
    const offlineBrowser = await launchChromium(offlineURL, path.join(profileRoot, `run-${runCount}`), chromePath, timeoutMS);
    liveBrowsers.add(offlineBrowser);
    let fallback = null;
    try {
      await offlineBrowser.until(`document.body?.innerText?.includes('Share saved on this device') === true`, 20000);
      fallback = await offlineBrowser.evaluate(`({url: location.href, text: document.body.innerText, share_id: ${JSON.stringify(share.body.share_id)}})`);
    } catch (error) {
      fallback = {error: String(error), url: await offlineBrowser.evaluate('location.href').catch(() => null)};
    }
    results.offline_restart = {
      outcome: fallback?.text?.includes('Share saved on this device') ? 'PASS_CAPTURE_RECOVERED' : 'FAIL_CAPTURE_NOT_RECOVERED',
      service_worker_staged_share_status: share.status,
      restarted_without_editor_server: true,
      recovery_page: fallback,
      scope: 'The PWA service worker preserves share payloads and shows an offline receipt. It does not cache or reopen the workbench editor itself.',
    };
    await offlineBrowser.close();
    liveBrowsers.delete(offlineBrowser);
  } else {
    results.offline_restart = {
      outcome: 'HOLD',
      service_worker_staged_share_status: share.status,
      reason: 'The service worker did not stage the synthetic share request.',
    };
  }
} finally {
  for (const browser of liveBrowsers) await browser.close().catch(() => {});
  for (const child of liveChildren) await stopProcess(child).catch(() => {});
  await stopProcess(server).catch(() => {});
  await rm(tempRoot, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
}

results.summary = summarize(results);
await mkdir(path.dirname(resultPath), { recursive: true });
await writeFile(resultPath, `${JSON.stringify(results, null, 2)}\n`);
console.log(JSON.stringify({result_path: resultPath, summary: results.summary, offline_restart: results.offline_restart}, null, 2));

async function reservePort() {
  const { createServer } = await import('node:net');
  const listener = createServer();
  await new Promise((resolve, reject) => listener.once('error', reject).listen(0, '127.0.0.1', resolve));
  const port = listener.address().port;
  await new Promise(resolve => listener.close(resolve));
  return port;
}

async function waitForHTTP(url, limit, logs) {
  const until = Date.now() + limit;
  let failure = '';
  while (Date.now() < until) {
    try {
      const response = await fetch(url, { signal: AbortSignal.timeout(1000) });
      if (response.ok) return;
      failure = `HTTP ${response.status}`;
    } catch (error) { failure = String(error); }
    if (server.exitCode !== null) throw new Error(`Editor exited before ready (${server.exitCode}): ${logs()}`);
    await delay(100);
  }
  throw new Error(`Editor did not become ready: ${failure}\n${logs()}`);
}

async function launchChromium(url, profile, executable, limit) {
  await mkdir(profile, { recursive: true });
  const spawnAt = performance.now();
  const child = spawn(executable, [
    '--headless=new', '--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage',
    '--no-first-run', '--disable-extensions', '--no-default-browser-check',
    '--remote-debugging-port=0', `--user-data-dir=${profile}`, `--app=${url}`,
  ], { stdio: ['ignore', 'ignore', 'pipe'], detached: true });
  liveChildren.add(child);
  child.stderr.setEncoding('utf8');
  let stderr = '';
  let cdpPort = null;
  child.stderr.on('data', chunk => {
    stderr += chunk;
    const match = stderr.match(/DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//);
    if (match) cdpPort = Number(match[1]);
  });
  const until = Date.now() + limit;
  while (!cdpPort && Date.now() < until && child.exitCode === null) await delay(25);
  if (!cdpPort) throw new Error(`Chromium DevTools did not start: ${stderr}`);
  let target;
  while (Date.now() < until) {
    try {
      const targets = await (await fetch(`http://127.0.0.1:${cdpPort}/json/list`)).json();
      target = targets.find(entry => entry.type === 'page' && entry.webSocketDebuggerUrl && entry.url.startsWith(url));
      if (target) break;
    } catch {}
    await delay(50);
  }
  if (!target) throw new Error(`Chromium did not expose a page target: ${stderr}`);
  const cdp = await CDP.connect(target.webSocketDebuggerUrl);
  return {
    process: child,
    cdp,
    spawnAt,
    async evaluate(expression) {
      const reply = await cdp.send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
      if (reply.exceptionDetails) throw new Error(reply.exceptionDetails.text || 'Page evaluation failed.');
      return reply.result?.value;
    },
    async until(expression, waitLimit = limit) {
      const deadline = Date.now() + waitLimit;
      let lastError = '';
      while (Date.now() < deadline) {
        if (child.exitCode !== null) throw new Error(`Chromium exited early (${child.exitCode}): ${stderr}`);
        try { if (await this.evaluate(expression)) return; }
        catch (error) { lastError = String(error); }
        await delay(50);
      }
      throw new Error(`Browser condition timed out: ${expression}\n${lastError}\n${stderr}`);
    },
    async close() {
      await stopProcess(child);
      cdp.close();
    },
  };
}

function readProc(pid) {
  try {
    const line = readFileSync(`/proc/${pid}/stat`, 'utf8');
    const rest = line.slice(line.lastIndexOf(')') + 2).trim().split(/\s+/);
    const ppid = Number(rest[1]);
    const ticks = Number(rest[11]) + Number(rest[12]);
    const name = readFileSync(`/proc/${pid}/comm`, 'utf8').trim();
    return { pid, ppid, ticks, name, pss_kb: 0 };
  } catch { return null; }
}

function processTree(rootPIDs) {
  const all = [];
  for (const name of readdirSync('/proc')) if (/^\d+$/.test(name)) {
    const entry = readProc(Number(name));
    if (entry) all.push(entry);
  }
  const children = new Map();
  for (const process of all) {
    const list = children.get(process.ppid) || [];
    list.push(process.pid);
    children.set(process.ppid, list);
  }
  const wanted = new Set();
  const queue = rootPIDs.filter(Boolean);
  while (queue.length) {
    const pid = queue.shift();
    if (wanted.has(pid)) continue;
    wanted.add(pid);
    queue.push(...(children.get(pid) || []));
  }
  const processList = all.filter(entry => wanted.has(entry.pid)).map(entry => {
    try {
      const rollup = readFileSync(`/proc/${entry.pid}/smaps_rollup`, 'utf8');
      return {...entry, pss_kb: Number(rollup.match(/^Pss:\s+(\d+) kB/m)?.[1] || 0)};
    } catch { return entry; }
  });
  const byProcess = {};
  for (const entry of processList) {
    const aggregate = byProcess[entry.name] || {count: 0, pss_kb: 0};
    aggregate.count++;
    aggregate.pss_kb += entry.pss_kb;
    byProcess[entry.name] = aggregate;
  }
  return {
    process_count: processList.length,
    pss_kb: processList.reduce((sum, entry) => sum + entry.pss_kb, 0),
    by_process: byProcess,
  };
}

async function measureIdleCPU(rootPIDs, windowMS) {
  const ticksPerSecond = Number(execFileSync('getconf', ['CLK_TCK'], { encoding: 'utf8' }).trim());
  const sample = () => {
    const processes = rootPIDs.filter(Boolean).flatMap(pid => descendantsOf(pid));
    const unique = new Map(processes.map(entry => [entry.pid, entry]));
    const ticks = [...unique.values()].reduce((sum, entry) => sum + entry.ticks, 0);
    return { at_ms: performance.now(), ticks };
  };
  const before = sample();
  await delay(windowMS);
  const after = sample();
  const elapsedSeconds = (after.at_ms - before.at_ms) / 1000;
  const cpuSeconds = (after.ticks - before.ticks) / ticksPerSecond;
  return {
    window_ms: Math.round(elapsedSeconds * 1000),
    ticks_per_second: ticksPerSecond,
    cpu_seconds: Number(cpuSeconds.toFixed(4)),
    percent_of_one_core: Number((cpuSeconds / elapsedSeconds * 100).toFixed(2)),
    process_tree: processTree(rootPIDs),
  };
}

function descendantsOf(rootPID) {
  const entries = [];
  for (const name of readdirSync('/proc')) if (/^\d+$/.test(name)) {
    const entry = readProc(Number(name));
    if (entry) entries.push(entry);
  }
  const children = new Map();
  for (const entry of entries) {
    const list = children.get(entry.ppid) || [];
    list.push(entry.pid);
    children.set(entry.ppid, list);
  }
  const found = [];
  const queue = [rootPID];
  const seen = new Set();
  while (queue.length) {
    const pid = queue.shift();
    if (seen.has(pid)) continue;
    seen.add(pid);
    const entry = entries.find(item => item.pid === pid);
    if (entry) found.push(entry);
    queue.push(...(children.get(pid) || []));
  }
  return found;
}

async function stopProcess(child) {
  if (!child || !liveChildren.has(child)) return;
  signalTree(child.pid, 'SIGTERM');
  if (child.exitCode === null) {
    await Promise.race([
      new Promise(resolve => child.once('close', resolve)),
      delay(1500),
    ]);
  } else {
    await delay(100);
  }
  signalTree(child.pid, 'SIGKILL');
  liveChildren.delete(child);
  await delay(100);
}

function signalTree(rootPID, signal) {
  for (const entry of descendantsOf(rootPID).reverse()) {
    try { process.kill(entry.pid, signal); } catch {}
  }
}

async function treeBytes(root) {
  let bytes = 0;
  for (const item of await readdir(root, { withFileTypes: true })) {
    const target = path.join(root, item.name);
    bytes += item.isDirectory() ? await treeBytes(target) : (await stat(target)).size;
  }
  return bytes;
}

function commandVersion(command, flag) {
  try { return execFileSync(command, [flag], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim(); }
  catch (error) { return String(error); }
}

function hostInfo(chrome) {
  let webkit = null;
  try { webkit = execFileSync('pkg-config', ['--modversion', 'webkit2gtk-4.1'], { encoding: 'utf8' }).trim(); }
  catch {}
  let gtk = null;
  try { gtk = execFileSync('pkg-config', ['--modversion', 'gtk+-3.0'], { encoding: 'utf8' }).trim(); }
  catch {}
  let libsoup = null;
  try { libsoup = execFileSync('pkg-config', ['--modversion', 'libsoup-3.0'], { encoding: 'utf8' }).trim(); }
  catch {}
  return {
    kernel: os.release(),
    platform: `${os.platform()}-${os.arch()}`,
    cpu_model: os.cpus()[0]?.model || null,
    logical_cpus: os.cpus().length,
    memory_bytes: os.totalmem(),
    node: process.version,
    go: commandVersion('go', 'version'),
    rustc: commandVersion('rustc', '--version'),
    chromium: commandVersion(chrome, '--version'),
    webkitgtk_4_1: webkit,
    gtk3: gtk,
    libsoup3: libsoup,
    display: Boolean(process.env.DISPLAY || process.env.WAYLAND_DISPLAY),
    battery_devices: (() => { try { return readdirSync('/sys/class/power_supply').length; } catch { return 0; } })(),
    perf_available: (() => { try { execFileSync('perf', ['--version'], {stdio:'ignore'}); return true; } catch { return false; } })(),
    platform_tools: Object.fromEntries(['adb', 'emulator', 'sdkmanager', 'java', 'xcrun', 'codesign', 'Xvfb', 'xvfb-run', 'wails', 'tauri'].map(tool => [tool, commandPath(tool)])),
  };
}

function commandPath(command) {
  try { return execFileSync('sh', ['-c', `command -v ${command}`], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim() || null; }
  catch { return null; }
}

function summarize(data) {
  const launches = data.measurements.map(item => item.browser_spawn_to_edit_ready_ms).sort((a,b) => a-b);
  const preview = data.measurements.flatMap(item => item.preview_samples.map(sample => sample.edit_to_preview_ms)).filter(Number.isFinite).sort((a,b) => a-b);
  const percentile = (values, quantile) => values.length ? values[Math.min(values.length - 1, Math.ceil(values.length * quantile) - 1)] : null;
  return {
    launch_n: launches.length,
    browser_spawn_to_edit_ready_ms: { min: launches[0] ?? null, median: percentile(launches, .5), p95: percentile(launches, .95), max: launches.at(-1) ?? null },
    input_to_preview_n: preview.length,
    input_to_preview_ms: { median: percentile(preview, .5), p95: percentile(preview, .95), max: preview.at(-1) ?? null },
    max_edit_ready_process_tree_pss_kb: Math.max(...data.measurements.map(item => item.process_tree_at_edit_ready.pss_kb)),
    idle_cpu_percent_of_one_core: data.idle_cpu?.percent_of_one_core ?? null,
  };
}

function delay(milliseconds) { return new Promise(resolve => setTimeout(resolve, milliseconds)); }
