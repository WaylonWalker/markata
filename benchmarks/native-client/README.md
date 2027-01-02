# Native client benchmark for #2511

## Decision

**HOLD a native-client recommendation and implementation.** This runner can measure the existing Go workbench in a headless Chromium app window, but it has no graphical session, Android device or Apple toolchain. The PWA and Go workbench baseline is measured below; Tauri, Wails, installed-PWA window behavior and Android capture are not measured here. Do not read these numbers as evidence that one desktop shell is faster.

The benchmark follows the #2536 renderer finding: keep the existing `pkg/workbench.Handler`, CodeMirror assets and Go `plugins.StandaloneRenderer` as the shared path. A Tauri prototype should supervise the existing Go executable with a fixed argument list on a loopback port. A Wails prototype can host the existing Go workbench in its Go process. Neither needs a second Markdown renderer. Android capture should write to local durable storage and call the Go preview remotely; this runner cannot validate that path.

## Measured baseline

The harness created a disposable workspace with 3,000 generated notes plus the edited note (3,001 Markdown files, 745,094 fixture bytes). It started the existing Go editor once, then launched Chromium with a fresh profile for each of 10 runs. It made 20 CodeMirror edits and waited for the workbench's preview acknowledgement after each edit.

| Measurement | Result | What it measures |
| --- | ---: | --- |
| Go workbench process start to HTTP ready | 345 ms | Cold editor server process startup, one run |
| Chromium app-window process start to CodeMirror ready | 288 ms median, 321 ms p95 (10 runs) | Browser cold start against the already-ready local workbench |
| Editor ready to first visible preview | 188 ms median, 221 ms p95 (10 runs) | Startup timing reported by the existing workbench |
| Site index ready | 125 ms | First run loaded/indexed all 3,001 fixture Markdown files |
| CodeMirror edit to preview acknowledgement | 59.8 ms median, 66.8 ms p95 (20 edits) | Existing debounce, local HTTP request, Go render and iframe update |
| Go render portion | 0.46 ms median, 0.75 ms p95 | Small generated Markdown fixture only |
| Combined Go + Chromium process-tree PSS at edit-ready | 604.6 MiB maximum | Sum of `/proc/*/smaps_rollup` PSS for the editor and all Chromium descendants |
| Warm idle CPU | 3.68% of one logical core over 10.05 s | `/proc` user+system CPU ticks for the same process tree |
| Initial document and resource transfer | 808 KB median | Chromium resource timing for the fresh profile |
| Origin storage after load | 8,403 bytes | Browser storage estimate, including service-worker registration |
| Go executable | 107,644,288 bytes (102.6 MiB) | Local unstripped `go build` output used by this run |
| Offline restart of a staged share | PASS for share receipt | Service worker kept the capture and showed its offline receipt after browser and server restart |

The browser p95 with 10 samples is the maximum sample under nearest-rank calculation. The preview p95 uses 20 samples. The process-tree PSS included one Go editor process and 11 Chromium processes. The exact measurements and per-run startup details are in [linux-x86_64.json](results/linux-x86_64.json).

### Runner versions

| Component | Version |
| --- | --- |
| OS/kernel | Omarchy 4.6.3, Linux `7.3.11-2-omarchy`, x86_64 |
| CPU and memory | AMD Ryzen 5 3600, 12 logical CPUs, 46.98 GiB RAM |
| Go / Node | Go 1.27.5, Node 26.13.0 |
| Rust | rustc 1.92.0, Cargo 1.92.0 |
| Browser | Chromium 159.0.8154.112 |
| Linux WebView prerequisites | WebKitGTK 2.54.3, GTK 3.24.52, libsoup 3.8.1 |

The run used no `DISPLAY` or `WAYLAND_DISPLAY`, no `Xvfb`, no `adb`, Java, Android SDK, emulator or Apple toolchain. There were zero battery devices and no `perf` command. Chromium ran headless with `--no-sandbox` against the disposable local fixture.

The offline check is deliberately narrow. It staged a text share through the existing service worker, stopped Chromium and the editor server, and restarted the same profile at the share URL. The service worker recovered the saved-share receipt. It does **not** cache or reopen the editor workbench without the server, so this is not offline editing or offline preview evidence.

## HOLD matrix

| Candidate | Status here | Smallest candidate shape | Unmeasured evidence |
| --- | --- | --- | --- |
| Existing installed PWA | **HOLD as an installed-app result.** No Markata desktop PWA install was found. The measured baseline is Chromium headless `--app` mode using the existing PWA origin. | Existing PWA and Go workbench | Installed-window first launch, desktop integration, physical input latency and true package/install size |
| Tauri 2 + Go binary | **HOLD at runtime.** Rust 1.92 and WebKitGTK 4.1 are installed, but `DISPLAY` and `WAYLAND_DISPLAY` are empty and Xvfb is absent. | Rust shell launches the existing `markata-go editor` with a canonical workspace, fixed args and an ephemeral `127.0.0.1` port; no Tauri commands exposed to the page | Shell startup, process-tree memory/CPU, preview latency, package size, shutdown/restart and loopback lifecycle in a real window |
| Wails / Go-first | **HOLD at runtime.** Go, GTK 3 and WebKitGTK 4.1 are installed, but this runner has no graphical session. | Wails Go host starts the existing `pkg/workbench` handler in-process and serves the same web assets; retain `StandaloneRenderer` | Window startup, Go host memory/CPU, preview latency, package size and lifecycle in a real window |
| Android capture | **HOLD.** No Java, Android SDK, `adb`, emulator or connected Android hardware. | Kotlin share/file capture writes drafts to local files or SQLite; request preview from an existing Go service when online | First launch, capture time, offline restart, memory, CPU, battery, package size and actual share-provider behavior |
| macOS / iOS | **HOLD.** No Apple machine, SDK, `xcrun` or codesign tooling. | No recommendation from this runner | All runtime, battery, packaging and signing measurements; no paid signing attempted |

GTK 3.24.52, WebKitGTK 2.54.3 and libsoup 3.8.1 are present. Their presence does not establish that either desktop shell builds or behaves correctly. No native wrapper was built in this run; native installer sizes remain unavailable. The PWA storage and transfer figures are browser-origin measurements, not a packaged-app comparison.

The runner exposes no battery device and has no `perf` command, so battery drain, wakeups and context-switch counts are unavailable. CPU is a process-tree tick measurement, not a power result.

## Proposed gates for a future matched run

These are provisional comparison thresholds, not product guarantees:

| Gate | Pass threshold |
| --- | --- |
| Cold first edit-ready launch | p95 no more than 250 ms slower than the matched PWA app-window baseline, and under 1.5 s |
| Whole process-tree memory | no more than 10% above the matched PWA baseline at edit-ready |
| Warm idle CPU | no more than 0.5 percentage points above the matched PWA baseline over at least 60 s, after site indexing settles |
| Input-to-visible-preview | p95 under 150 ms and no more than 100 ms slower than the matched PWA |
| Local native install size | at most 120 MiB installed, including the Go payload and shell but excluding the system WebView |
| Offline restart | recover the last locally durable capture/draft and open the editor within 2 s; clearly report when server preview is unavailable |
| Platform integration | test file/share handoff on a real device; record wakeups and battery only on battery-powered hardware |

Use the same 3,001-file fixture and Go renderer for each candidate. Run 10 cold starts, at least 20 edits, and a 60-second idle window after indexing; report per-run raw data. Replace the provisional app-window baseline with a measured installed PWA baseline on a graphical host. A native candidate only advances if it clears the gates without replacing CodeMirror or adding a second renderer. Keep signing outside the benchmark and use unsigned local development packages.

## Reproduce the Linux baseline

Requirements: Go, Node with built-in `WebSocket`, Chromium, `pkg-config`, and Linux `/proc`. The command builds the existing CLI into `/tmp`, creates a disposable 3,000-note site, uses a temporary Chromium profile per run, and removes the fixture and profiles at exit.

```sh
RUNS=10 SITE_FILES=3000 IDLE_CPU_MS=10000 \
CHROMIUM_BIN=/usr/lib/chromium/chromium \
./benchmarks/native-client/run-linux.sh
```

The harness uses `CodeMirror.replaceRange` to apply edits, not hardware key events. The Go preview timing comes from the workbench's existing `MarkataDiagnostics` pipeline and ends after the iframe acknowledges the update. The app-window run uses a headless WebKit-independent Chromium baseline; it does not measure WebKitGTK, an installed desktop PWA, or a visible window. It makes no external requests.
