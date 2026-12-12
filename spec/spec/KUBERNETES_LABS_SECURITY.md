# Kubernetes labs security and isolation contract

**Status: proposed security gate; not an implemented security boundary.** This
spec records the current fixed-fixture behavior and proposes the additional
evidence and enforcement required before widening Kubernetes lab inputs. It
does not claim that the current browser runtime is isolated from ambient
network access or that the proposed resource budgets are enforced.

The current implementation is the one at `origin/main` commit `0d14605f`.
`#2279` tracks the proposed security work. Enforcement and adversarial
Chromium evidence belong to a later implementation slice (S7). The narrower
fixed-fixture contract is in [KUBERNETES_LABS.md](KUBERNETES_LABS.md).

## Current main: observed behavior, not a release guarantee

The following describes the code at the reference commit; these observations
are not a claim that the broader security gate has passed.

| Area | Behavior at the reference commit | Evidence |
| --- | --- | --- |
| Fence input | The optional article hook parses `k8s-cluster`, `k8s-view`, `k8s-topology`, and `k8s-action` fences. It rejects a fence body over 8 KiB (`8192` bytes, measured after HTML entity decoding). Inline resource input is accepted only when it exactly matches a compiled selector fixture. | `pkg/plugins/kubernetes_labs.go` |
| Names and count | Cluster names match `^[a-z][a-z0-9-]{0,31}$`. At most two cluster definitions are accepted per article page. | `pkg/plugins/kubernetes_labs.go` |
| Reader controls | The article exposes explicit Start, Send simulated request, and (for the mismatch fixture) Repair Service selector controls. It does not expose a YAML editor, simulated kubectl terminal, replica scaler, Pod deletion control, or reset button. | `pkg/plugins/kubernetes_labs.go`, `pkg/plugins/kubernetes_lab_assets/article.mjs`, `spec/spec/KUBERNETES_LABS.md` |
| Activation and fallback | The article dynamically imports the engine on explicit Start. Static placeholders are replaced with controls after component hydration; ordinary views do not start a cluster by mounting or scrolling. The writer copies the engine assets when a post has live components, so this is lazy loading, not proof the bundle is absent from output. | `pkg/plugins/kubernetes_labs.go`, `pkg/plugins/kubernetes_lab_assets/article.mjs` |
| Runtime shape | An adapter instance starts three simulated nodes and defaults to two workload replicas. Its internal initial-replica option accepts 0–5; its `scale` method accepts 1–5. Those adapter methods are not reader controls and author fences cannot choose replica counts. | `tools/kubernetes-labs/runtime.mjs` |
| Request target | Article requests call the adapter with its fixed simulated NodePort URL; the adapter rejects a different caller-supplied target. The current offline browser test observed no off-site requests for its fixed fixture. This does not prove that every engine networking path, redirect, or future input is blocked before browser networking. | `pkg/plugins/kubernetes_lab_assets/article.mjs`, `tools/kubernetes-labs/runtime.mjs`, `tools/kubernetes-labs/article-smoke.mjs`, `tools/kubernetes-labs/browser-smoke.mjs` |
| Deadlines | Startup is bounded at 30 s, convergence waits at 15 s, adapter requests at 15 s including startup/readiness and routing, and adapter cleanup at 5 s. A timed-out request starts adapter cleanup. Scale, replacement, and all engine work do not thereby gain a shared hard deadline. | `tools/kubernetes-labs/runtime.mjs` |
| Ownership and teardown | Stores are keyed by article and cluster name; views of that cluster share the store. Removing a view removes its subscription, not the cluster. Removing an article or a non-persisted page exit calls store close. A back-forward-cache pagehide keeps the page alive. The store starts adapter close without awaiting it; adapter cleanup can reject at its deadline while cleanup continues. Therefore page removal is not proof of completed disposal. | `pkg/plugins/kubernetes_lab_assets/article.mjs`, `tools/kubernetes-labs/runtime.mjs` |
| Error text | Runtime request failures include a stringified error in the adapter result, and the article may show that value. Sanitized bounded diagnostics are a proposed requirement below, not current behavior. | `tools/kubernetes-labs/runtime.mjs`, `pkg/plugins/kubernetes_lab_assets/article.mjs` |
| Resource and output quotas | The code has no page-wide CPU, memory, object-count, action-count, or retained-output quota corresponding to the proposals below. | `tools/kubernetes-labs/runtime.mjs`, `pkg/plugins/kubernetes_lab_assets/article.mjs` |

The 8 KiB fence parser limit is current behavior. It is not a limit on all
future editor submissions, expanded inputs, engine objects, or retained output.
The current UI is intentionally narrower than the runtime methods available to
maintainers and tests.

## Conditional coverage for PR #2349

PR [#2349](https://github.com/WaylonWalker/markata/pull/2349) is not part of
the reference `origin/main` commit. The following describes the workspace
branch `feat/kubernetes-workspace-2301-luna`, and applies only if that work
lands. Security claims about these features must not be presented as current
main behavior before then.

The workspace branch adds editable YAML and a simulated read-only command
panel. Its editor admits a fixed two-document Deployment/Service stream and
permits only Deployment replicas 1–5 and Service selector `app: web|missing`
to change. It supports canonical block YAML and one compact flow-map form, and
rejects extra documents, fields, aliases, tags, and unsupported syntax. Its
command panel accepts a fixed simulated subset of `kubectl get` for
Pods/Deployments/ReplicaSets/Services/EndpointSlices, with optional YAML or
JSON formatting, and `kubectl describe pod NAME`. It reads observed snapshots;
it is not a kubectl binary or API server.

If #2349 lands, **Proposed MUST** requirements in this spec apply to the
editor's submitted YAML, original and edited text, simulated command input,
command output, and any copy or serialization of those values. The supported
grammar remains a narrow allowlist, not permission to accept arbitrary
Kubernetes manifests, commands, URLs, image names, shell input, or patches.
The editor and terminal do not alter the current status of the S7 proposals:
the workspace branch is not evidence that the broader isolation, output,
resource, or disposal budgets below are enforced.

## Proposed security contract — S7, not enforced on current main

Every **Proposed MUST** below is a target requirement, not a description of
current behavior. Do not mark the corresponding conformance requirement
implemented until it has evidence against the exact shipping engine,
adapter, generated bundle, and deployment boundary.

### Trust boundary and network

- **Proposed MUST:** Treat all fence, editor, preview-message, and reader input
  as untrusted. Trust only reviewed host code, the pinned engine artifact, and
  a Markata-owned adapter. Code already running elsewhere on the host page is
  outside this lab boundary.
- **Proposed MUST:** Dispatch only typed operations owned by one live cluster
  generation. Resolve names and simulated addresses against that cluster's
  live registry; a matching suffix or address range is not proof of ownership.
- **Proposed MUST:** Allow only the fixed simulated Service request operation.
  Reject raw URLs, caller-selected targets, unknown or ambiguous names,
  cross-cluster handles, unregistered addresses and ports before dispatch.
  Never resolve a lab target against the article URL.
- **Proposed MUST:** Deny ambient host networking from all simulation paths,
  including HTTP, DNS, workload handlers, probes, and simulated exec paths.
  Missing DNS entries return a local error; a known Service with no ready
  endpoints returns a simulated connection refusal. Neither may fall through
  to browser networking.
- **Proposed MUST:** Reject all redirects, including relative and same-origin
  locations. Do not follow, navigate to, render as a link, or fetch a redirect
  target.
- **Proposed MUST:** Enforce the network boundary at an audited transport
  hook or reviewed pinned adapter, not only in UI code. A worker alone is not
  sufficient because workers retain browser networking. Keep normal page
  assets and links working; do not replace page-wide `fetch` or use the page
  loader as a simulator proxy. If the boundary cannot be demonstrated, publish
  only the static article.

### Input schema and publication

- **Proposed MUST:** Validate the entire input batch before creating a cluster
  or applying any edit. Use the same versioned schema and semantics at build,
  preview, and reader dispatch. Decode bounded input into new plain records;
  never pass raw YAML parser objects to the engine.
- **Proposed MUST:** Reject unknown keys at any depth, wrong types, duplicate
  keys or identities, YAML aliases, merge keys, custom tags, unsupported
  syntax, and extra documents. A failed edit leaves the last valid state
  unchanged and applies zero mutations. If engine application fails partway,
  dispose of the affected generation and require explicit restart.
- **Proposed MUST:** Keep the input profile closed: at most two named clusters
  per page; a fixed seed and three simulated nodes per cluster; no more than
  two resource documents per cluster; and only the fixed Deployment and
  Service. For the workspace profile, the only editable values are replicas
  1–5 and selector `app: web|missing`. Workloads use the reviewed local HTTP
  preset; do not accept arbitrary images, aliases, commands, args, probes,
  environment variables, volumes, hooks, callbacks, shell strings, raw exec,
  arbitrary patches, or author-created Pods/Nodes/Namespaces/ReplicaSets/
  EndpointSlices/Events.
- **Proposed MUST:** Accept only named operations and their typed arguments:
  start, cancel, reset, bounded snapshot read, the single simulated GET,
  replica scale 1–5, selector change between the two admitted values, and
  replacement of one adapter-selected ready Pod. If the proposed operation is
  not implemented, reject it rather than implying it is supported.
- **Proposed MUST:** Reject Secret objects, kubeconfigs, credential
  references, and credential-bearing fields before any serializer, cache,
  preview output, or public artifact receives them. A mixed batch fails as a
  unit.
- **Proposed MUST:** Serialize reconstructed allowlisted fields only. Bound
  snapshots and output records; escape output for its context. Never publish
  original source bytes, unknown values, raw engine responses, or engine
  errors. Apply the rule to HTML, embedded JSON, bundles, maps, feeds, search
  indexes, source downloads, caches, diagnostics, and preview output. Do not
  echo unknown keys or values in diagnostics or logs.
- **Proposed MUST:** Return stable diagnostic codes and safe locations with a
  corrective action. Suitable codes include `invalid-manifest`, `busy`,
  `unsupported-kind`, `unsupported-field`, `unsupported-image`,
  `invalid-action`, `credential-input`, `network-denied`, `limit-exceeded`,
  `timeout`, and `cancelled`. Operational failures such as zero endpoints
  remain distinct from rejected input.
- **Proposed MUST:** Keep rejected input out of public output, logs, storage,
  telemetry, and fallback markup. An independent raw-source export path that
  includes rejected lab material blocks release. Schema validation cannot
  identify every credential embedded in arbitrary prose, labels, filenames,
  or other author-managed assets; examples must still be public-safe.

### Proposed budgets; provisional until measured and enforced

The values in this table are **provisional S7 acceptance targets**, not current
limits or production guarantees. KiB is 1,024 bytes. Validate them against the
current engine and deployment before adopting them as release ceilings. The
current 8 KiB fence-body parser limit remains a separate implemented limit.

| Scope | Provisional target (not enforced on current main) |
| --- | --- |
| Page and cluster | At most two named clusters per page, including starting and closing generations; three nodes per cluster, six per page. Reserve before construction and release only after disposal. |
| Input text | At most 16 KiB decoded manifest text per cluster and 32 KiB per page, two resource documents per cluster, parser nesting depth 12, and 256 UTF-8 bytes per scalar. Apply byte limits while reading and after decoding, including to rejected input and expanded forms. These are additional proposed budgets, not the current 8 KiB per-fence limit. |
| Workloads | At most five desired replicas per cluster; at most six live workload Pods per cluster including replacements and terminating Pods; at most 24 total Pods per cluster including system Pods. Enforce at object creation or do not expose the feature. |
| Actions and requests | At most one active mutation or request per cluster, two per page, and no queue. Reject excess with `busy`. At most 64 dispatched actions per generation, counting failed sends; cancel and reset remain available. |
| Retained output | At most 64 network/event records and 32 transcript entries per cluster, 16 KiB combined, and 512 serialized UTF-8 JSON bytes per record. Evict oldest first across both streams, report omitted counts, and apply the same bound to snapshots and DOM history. |
| Time | 15 s wall time per startup or operation, 120 s simulated time and 120 s active wall time per generation, whichever expires first. Use a monotonic wall clock outside the engine and terminate on expiry. |
| CPU and memory | Target at most 5 CPU-seconds and 96 MiB peak additional resident memory for the maximum two-cluster workload over a 30 s foreground run. These are benchmark gates, not portable hard quotas. |
| Disposal | Target settlement or termination of all owned work within 1 s of cancellation in foreground Chromium. Invalidate handles synchronously, reject late messages by generation, and release subscriptions and timers. This is a proposed target; current adapter cleanup has a 5 s deadline and page-store close is not awaited. |

Browsers do not provide portable hard per-cluster CPU or heap quotas. Bound
input, live objects, operation counts, retained bytes, and time independently;
use a terminable execution context with a watchdog outside it. A blocked or
suspended page cannot guarantee a real-time deadline. On resumption, check
elapsed time before accepting work. Report browser and operating-system
measurement limits, including memory sampling interval.

### Ownership and cleanup

- **Proposed MUST:** Give each article its own cluster store and each cluster
  its own handles, requests, counters, and output. Views may subscribe to that
  store; unmounting a view removes only that subscription. Remounting reads
  current state. Scrolling never starts a cluster or replays an action.
- **Proposed MUST:** Register cancellation ownership before asynchronous
  import or initialization. Cancel, reset, page exit (including back-forward
  cache entry), preview replacement, and startup failure invalidate the
  generation. Abort pending work, stop timers and informers, close engine
  instances, terminate workers, remove listeners, and settle pending promises.
  Cleanup is idempotent through partial initialization. Keep cancellation
  available while other operations are busy.
- **Proposed MUST:** If graceful close stalls, terminate within the adopted
  disposal budget. Reset clears the selected cluster's history and counters;
  restart uses its validated initial definition and a new generation. A view
  may return to recorded mode without mutating a cluster used by another live
  view. Page-wide exit disposes all of that page's clusters.
- **Proposed MUST:** Ordinary pages, feeds, recorded views, and initial article
  render load no engine, worker, or lab runtime assets, including preload and
  prefetch. Only explicit activation on a live-capable page loads the pinned
  same-site bundle. Feed, print, no-JavaScript, and failure views keep a
  labeled static summary without executable lab payload or active controls.

These are proposed requirements, not descriptions of the current lifecycle.
Current page ownership and cleanup are recorded in the table above.

### Required release evidence

Run the cases against built article and preview output with the production
adapter and exact shipping bundle. Record each result separately.

**Proposed MUST:** Observe page and worker network targets before navigation;
record attempted, blocked, and failed requests including same-origin traffic;
and cross-check a local test server's access log. Allowlist exact static
assets. After local bundle load, require zero simulation network attempts,
including offline runs. Prove the observer detects an intentional local
request from each execution context in a control run. A silent observer,
unavailable worker trace, or skipped case leaves the gate open.

**Proposed MUST:** Start two independent clusters and verify one settled
Service returns HTTP 200 while the other has zero endpoints and returns
simulated `ECONNREFUSED`; repair the selector in place and verify HTTP 200.
Exercise malformed, unresolved, cross-cluster, unregistered-IP, same-origin,
external, and workload-originated requests at admission and transport
boundaries. Feed synthetic internal and external redirects through the
production response path and require zero follow-up dispatches or navigation.

**Proposed MUST:** Exercise every admitted operation and rejected input class,
including unsupported kind, field, image, command, action parameter, and
credential markers. Require the expected safe diagnostic and zero engine calls
on rejected input. Place unique markers in a Secret, kubeconfig, credential
field, and invalid second document; perform clean and incremental builds; scan
publication candidates, feeds, indexes, source exports, caches, diagnostics,
and preview output for literal, escaped, and base64 markers.

**Proposed MUST:** Exercise each enforced cap at the boundary and one over it,
including replacement overlap, concurrent requests, repeated errors, full
buffers, and expired deadlines. Record counts before and after rejection or
eviction. Benchmark five fresh active/idle Chromium process pairs on the same
runner. Start two five-replica clusters, send paired requests, scale both to
four and back to five, then replace one Pod per cluster, awaiting convergence
between operations. Measure for the same 30 s interval; if work finishes early,
measure the remaining idle time.

**Proposed MUST:** Record total user and system CPU time for the process tree,
including exited workers. Sample aggregate process-tree resident memory at
matching offsets no more than 100 ms apart; subtract the paired idle sample
from the active sample at each offset and report the largest difference for
each pair. Report idle ranges and repeat using the lowest idle sample at each
offset. If baseline variation changes a pass to an overrun, mark memory
unverified. Missing or incomplete samples require repeating the whole pair;
never interpolate or substitute a different offset.

**Proposed MUST:** Cancel during import, initialization, convergence, and an
in-flight request; inject a stalled close; reset twice; navigate away and back;
and replace the preview 25 times during pending work. Require settled
promises, zero live resources owned by retired generations, and zero late
deliveries. Count workers, informers, timers, listeners, and pending requests.
Verify fresh counters on restart, preserved state across view remount, and
unchanged peer state on a single-cluster reset.

Attach a report for the exact candidate to #2279 with Git SHA, package
integrity, bundle hash and raw/gzip sizes, Chromium/OS versions, machine
resources, commands, fixture identifiers, and artifact links. Include
observation windows, sample intervals, startup/cancellation durations, peak
counts, transcript bytes, CPU, peak memory, and post-disposal counts. Mark
missing measurements **unverified** and keep public author-configurable input
disabled. A changed engine, adapter, schema, or deployment boundary requires
new evidence.
