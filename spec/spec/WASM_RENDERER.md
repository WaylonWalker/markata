# Browser WASM rendering

A js/wasm entrypoint exposes `markataRender(source)` as a JSON-string API using
RenderStandalone schema version 1. Raw HTML is disabled. Invalid inputs and
renderer panics return error envelopes without terminating the runtime.
The renderer accepts at most 200,000 UTF-8 bytes per document.

The static workbench initializes one persistent Go runtime in a dedicated worker.
Edits are debounced; only one render runs at a time and pending edits coalesce.
Revision checks prevent stale previews. Assets are transferred once per worker
and reused between renders. Drafts and editor preferences stay in localStorage.
Storage failures remain visible without preventing editing or export.

The preview uses a script-enabled, opaque-origin sandbox. No Markdown is sent
to a server. Authored external images/links can still access the network.
A versioned service worker caches the complete generated app for offline reload,
only reports readiness after installation, and preserves unrelated caches.
The build emits static files including the matching Go wasm_exec.js runtime;
no CDN or rendering server is required. WASM supports client Mermaid only.

The persistent native StandaloneRenderer has the same output as independent
RenderStandalone calls. Instances support sequential use only. The optional
OmitAssetContent flag links bundled dependencies without reading embedded
asset bytes. Generated scripts retain their contents. WASM embeds only font
metadata and a minimal theme root; native builds retain complete embedded assets.

The build script exports the native appearance catalog and all linked assets.
Font URLs remain relative to the app. The parent embeds preview font data and reads script/style assets through its
controlled origin, because opaque-origin sandbox requests bypass service workers.
The server supports gzip negotiation, loopback binding, and explicit port/output
options. It does not serve a render API or receive document contents.

## Specified extension: Kubernetes labs in worker results

The shared
[standalone embedding contract](KUBERNETES_LABS.md#standalone-and-embedded-rendering)
applies to WASM through `plugins.NewStandaloneRenderer`, not a second
JavaScript Markdown implementation. The entrypoint accepts one source string
and an optional options object with `kubernetes_labs`, rejecting unknown keys
and invalid modes (`cmd/markata-wasm/main.go`).

The source-only call MUST remain compatible and default to `off`. An additive
options argument and worker render-message option `kubernetes_labs` MUST
select `off|static|interactive`, with the same validation, diagnostics,
feature flags, and per-request isolation as native rendering. A host-provided
mode MUST NOT be silently ignored. Static mode MUST work without scripts or
custom elements in the preview.

The Go rendering worker MUST NOT execute the lab engine, create clusters, or
access DOM custom-element APIs. Interactive results describe components and
asset dependencies for the preview document to initialize. That document,
not the rendering worker, owns scopes, the per-root cap, and
`markataKubernetesLabs.dispose(root)` on replacement. Terminating the
rendering worker is not disposal of live preview clusters.

The native export (`scripts/wasm-assets/main.go`) MUST include
`appearance/assets/kubernetes-lab/{article.css,article.mjs,engine.mjs,LICENSES.txt}`
for linked content-omitting results, via the native appearance asset map.
The workbench render request also accepts `kubernetes_labs`, defaults to off,
and keys its render cache by mode. Its opaque-origin preview uses inline lab
modules with the engine before the article. An opaque-origin preview
may use host-supplied inline asset bytes and CSP hashes/nonces instead of
direct module URLs. In that case it MUST inline the engine before the article
module, preserve notices, and avoid relative imports, blob URLs, or eval.
The fixed simulation's `connect-src 'none'` requirement is independent of
the host worker's own Worker/WebAssembly/CSP requirements. Offline acceptance
must cache the engine as well as the initial article module.

## Hosted editor preview pilot

The hosted Go editor may offer an opt-in worker preview after its first
authoritative Go preview. The worker must not delay that first preview. It may
run only when the server and worker advertise the same WASM asset fingerprint,
the workspace has no active site configuration, the worker is ready, and a
Go render of the selected Markdown has certified matching HTML and source
lines. Unsupported Markdown, a missing fingerprint, a worker error, or a
fingerprint mismatch keeps the Go renderer active.

The browser must not download or initialize the WASM worker when the browser
does not report device memory greater than 4 GiB or more than four logical
processors, requests reduced data use, reports a 2G or slow-2G connection, or
lacks Worker or WebAssembly support. A WASM response must carry the fingerprint
of the exact uncompressed module; the worker must compare it with the fingerprint
in its URL before starting Go. Hosted worker, runtime, and module responses stay
authenticated, private, and no-store. The first preview remains Go-rendered,
and WASM remains opt-in until hosted compatibility, memory, and edit-to-visible
measurements justify a wider rollout.
When the worker reports readiness or a render result, it MUST include the
current WebAssembly linear-memory size. Local diagnostics MUST retain the
largest value observed in the session without recording source text, paths, or
credentials.

## Reproducible worker benchmarks

The worker benchmark uses the seven renderer integration fixtures without changing their bytes.
Each fixture uses a fresh worker, two excluded warmups, and fifteen measured renders.
The report records fixture hashes, browser version, host, raw timings, median, and p95.
Worker timings exclude startup, message transfer, layout, and paint. They are not HTTP latency measurements.
