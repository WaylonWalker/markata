# Kubernetes labs security and isolation contract

**Status: proposed security gate; not an implemented security boundary.** This
spec records the current fixed-fixture behavior and proposes the additional
evidence and enforcement required before widening Kubernetes lab inputs. It
does not claim that the current browser runtime is isolated from ambient
network access or that the proposed resource budgets are enforced.

The reference implementation is main commit `9ea07343`, including the
workspace merge of #2349 at `e8ae66ec`, the manifest-source merge of #2364,
and subsequent runtime fixes.
`#2279` tracks the proposed security work. Enforcement and adversarial
Chromium evidence belong to a later implementation slice (S7). The narrower
fixed-fixture contract is in [KUBERNETES_LABS.md](KUBERNETES_LABS.md).

## Current main: observed behavior, not a release guarantee

### Bounded node-loss extension

The node-loss slice admits only observed node-2/node-3 of the fixed
three-node cluster, one lost node and one active node mutation, with 64 node
actions per generation and a single 15 s action deadline. It stops the
server, removes the Node registry entry, and UID-safely deletes only observed
`app: web` workload Pods in default. It creates no extra workload Pods itself:
the native ReplicaSet replaces them within the fixed fixture. Restore replaces
one stopped server, not an additional node. Node snapshots are independently
observed; teaching action phases are not native Node conditions. Any partial
failure closes the generation, and teardown owns all restore continuations.
No marker-v1 registry/byte/creation/work budget is widened by this action.
These logical limits are not a claim that the broader S7 CPU/memory/network
gate has passed.

The following describes the code at the reference commit; these observations
are not a claim that the broader security gate has passed.

| Area | Behavior at the reference commit | Evidence |
| --- | --- | --- |
| Fence input | The optional article hook parses `k8s-cluster`, `k8s-view`, `k8s-topology`, `k8s-action`, `k8s-readiness`, `k8s-workspace`, `k8s-yaml`, and `k8s-kubectl`. It rejects a fence body over 8 KiB (`8192` bytes, measured after HTML entity decoding). Cluster definitions accept a fixture identifier, exact inline fixture documents, or `source` for local YAML files/directories or a pinned GitHub HTTPS codeload archive resolved at build time. Inline and source resources must match the fixed selector fixtures; sources do not admit arbitrary manifests or readiness fixtures. | `pkg/plugins/kubernetes_labs.go` (`labBlockPattern`, `parseLabFence`, `parseLabCluster`, `matchInlineFixture`), `pkg/plugins/kubernetes_lab_sources.go` (`resolveLabSource`, `matchLabSourceBytes`, `fetchLabGitSource`) |
| Names and count | Cluster names match `^[a-z][a-z0-9-]{0,31}$`. At most two cluster definitions are accepted per article page. | `pkg/plugins/kubernetes_labs.go` |
| Reader controls | Fixed-fixture views expose Start, Send, selector repair, readiness fail/restore, and reset. The workspace exposes an admitted YAML editor with explicit Apply, replicas 1–5, selector changes, observed-Pod deletion, and a simulated read-only command panel. These are not arbitrary manifests or a kubectl binary. | `pkg/plugins/kubernetes_labs.go` (`workspaceComponent`, `readinessComponent`), `pkg/plugins/kubernetes_lab_assets/article.mjs` (`WorkspaceComponent`, `ReadinessComponent`) |
| Activation and fallback | The article dynamically imports the engine on explicit Start. Static placeholders are replaced with controls after component hydration; ordinary views do not start a cluster by mounting or scrolling. The writer copies the engine assets when a post has live components, so this is lazy loading, not proof the bundle is absent from output. | `pkg/plugins/kubernetes_labs.go`, `pkg/plugins/kubernetes_lab_assets/article.mjs` |
| Runtime shape | An adapter starts three simulated nodes. Selector fixtures default to two replicas; readiness has one. Initial replicas accept 0–5 for selector fixtures and `scale` accepts 1–5; workspace Apply exposes the admitted 1–5 range. Unknown options, invalid booleans/seeds, and incompatible readiness options are rejected before construction. | `tools/kubernetes-labs/runtime.mjs` (`fixture`, `validateDefinition`, `openLab`), `pkg/plugins/kubernetes_lab_assets/article.mjs` (`parseWorkspaceYAML`) |
| Request target | Article requests call the adapter with its fixed simulated NodePort URL; the adapter rejects a different caller-supplied target. The current offline browser test observed no off-site requests for its fixed fixture. This does not prove that every engine networking path, redirect, or future input is blocked before browser networking. | `pkg/plugins/kubernetes_lab_assets/article.mjs`, `tools/kubernetes-labs/runtime.mjs`, `tools/kubernetes-labs/article-smoke.mjs`, `tools/kubernetes-labs/browser-smoke.mjs` |
| Deadlines | Startup uses 30 s, convergence 15 s, requests 15 s including startup/readiness and routing, and cleanup 5 s. Scale, selector changes, and Pod deletion/replacement use one convergence deadline across API and observation waits; their timeout closes the lab. Readiness transitions have a bounded observation wait. Waits are event-driven and individually removable. These do not establish hard CPU, memory, or all-engine-work quotas. | `tools/kubernetes-labs/runtime.mjs` (`withDeadline`, `raceBounded`, `waitForObserved`, `scale`, `setBroken`, `deletePod`, `replacePod`, `setProbeFailed`) |
| Ownership and teardown | Stores are keyed by nearest article (or document) and cluster name; views share state. Removing a view removes only its subscription. Removing an article or a non-persisted page exit starts close; a back-forward-cache pagehide keeps it alive. Starting/running/draining adapters share a document-wide two-lab cap. Timed-out cleanup retains the slot until the adapter confirms eventual cleanup. Page removal does not await or prove completed disposal. | `pkg/plugins/kubernetes_lab_assets/article.mjs` (`articleStoreFor`, `ownedLabs`, `drainingStores`, `closeArticle`, module footer), `tools/kubernetes-labs/runtime.mjs` |
| Error text | Runtime request failures include a stringified error in the adapter result, and the article may show that value. Sanitized bounded diagnostics are a proposed requirement below, not current behavior. | `tools/kubernetes-labs/runtime.mjs`, `pkg/plugins/kubernetes_lab_assets/article.mjs` |
| Resource and output quotas | The code has no page-wide CPU, memory, object-count, action-count, or retained-output quota corresponding to the proposals below. | `tools/kubernetes-labs/runtime.mjs`, `pkg/plugins/kubernetes_lab_assets/article.mjs` |

The 8 KiB fence parser limit is current behavior. It is not a limit on all
future editor submissions, expanded inputs, engine objects, or retained output.
The fixed UI remains narrower than general Kubernetes APIs.

## Merged workspace coverage (#2349)

PR [#2349](https://github.com/WaylonWalker/markata/pull/2349) merged as
`e8ae66ec` and is included in the reference commit. The current workspace
behavior is implemented in `pkg/plugins/kubernetes_labs.go` and
`pkg/plugins/kubernetes_lab_assets/article.mjs`; it is not evidence that the
broader S7 isolation/resource gate has passed.

The workspace provides editable YAML and a simulated read-only command
panel. Its editor admits a fixed two-document Deployment/Service stream and
permits only Deployment replicas 1–5 and Service selector `app: web|missing`
to change. It supports canonical block YAML and one compact flow-map form, and
rejects extra documents, fields, aliases, tags, and unsupported syntax. Its
command panel accepts a fixed simulated subset of `kubectl get` for
Pods/Deployments/ReplicaSets/Services/EndpointSlices, with optional YAML or
JSON formatting, and `kubectl describe pod NAME`. It reads observed snapshots;
it is not a kubectl binary or API server.

**Proposed MUST** requirements in this spec apply to the
editor's submitted YAML, original and edited text, simulated command input,
command output, and any copy or serialization of those values. The supported
grammar remains a narrow allowlist, not permission to accept arbitrary
Kubernetes manifests, commands, URLs, image names, shell input, or patches.
The editor and terminal do not alter the current status of the S7 proposals:
the merged workspace is not evidence that the broader isolation, output,
resource, or disposal budgets below are enforced.

## Embedded host boundary

The specified standalone `kubernetes_labs` option and host protocol are in
[KUBERNETES_LABS.md](KUBERNETES_LABS.md#standalone-and-embedded-rendering).
They are future implementation requirements, not existing standalone
capabilities (`pkg/plugins/standalone_render.go`,
`pkg/plugins/standalone_capabilities.go`). Default `off` preserves code
fences; `static` produces no scripts or custom elements; `interactive` is
an explicit experimental opt-in. No standalone mode resolves or fetches
`source`: off leaves it as unparsed inert code; enabled modes emit
`source-not-supported`. Site builds retain their separate admitted source
resolver. The host selecting interactive output
redistributes the engine and takes responsibility for the declared elements,
assets, CSP, and scope lifecycle. It does not thereby gain a proven network
boundary: the pinned bundle still contains a `fetchDefault` path using
`globalThis.fetch` (`pkg/plugins/kubernetes_lab_assets/engine.mjs`).

For the embedding contract, every reference below to a page/article budget
means **one explicit `data-markata-k8s-scope` root**, including its retiring
generations. The two-cluster/six-node cap is per root, not across the entire
host document. Hosts may impose a tighter aggregate cap; unlimited roots do
not imply bounded aggregate CPU or memory. This is a specified ownership
change from the reference article module's document-wide `ownedLabs` set,
not a description of current enforcement.

Hosts MUST preserve one root per rendered document and call
`markataKubernetesLabs.dispose(root)` before replacing its children. The
explicit API must invalidate old generations synchronously and retain
draining slots until confirmed cleanup, including on failure. Neither
`<article>` ancestry nor `pagehide` is sufficient. Code already running in
the embedding document remains outside the lab trust boundary.
Raw-HTML-off rendering does not disable validated renderer-generated labs
or authorize authored scripts. Fence diagnostics MUST NOT echo rejected
input, and failed lab validation MUST emit no executable lab payload.
Authored HTML MUST NOT select an engine URL: resolution uses only a compatible
trusted global or `./engine.mjs` relative to the linked article module.
`data-engine-url` is not a supported runtime input or sanitizer allowlist
attribute, even when authored raw HTML is enabled.

`connect-src 'none'` MUST remain compatible with fixed-fixture operation.
It is recommended defense in depth, not a substitute for S7 transport
enforcement; local linked module loading needs `script-src` permission.
Inline engine delivery needs CSP hashes/nonces and duplicates the full
payload per document; payload sizes and provisional budgets are recorded
in the embedding section. Neither mode may require eval or a lab Worker.
The Go/WASM rendering worker is a separate host facility, not isolation of
the simulation running in the preview document.

S7 release evidence MUST exercise standalone emission in both asset modes,
as well as site output, with default-off/static/raw-HTML-off cases and repeated
same-root replacement during pending work. Engine transport evidence may be
shared only when the exact adapter and engine bundle hashes match; host CSP,
emission, import resolution, and teardown still need their own evidence.
Do not promote interactive embedding beyond experimental or widen admitted
inputs before that gate passes.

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

#### Enforced teaching-model budgets (version 1)

The separate experimental `marker-v1`, `job-v1`, `cronjob-v1` and `volume-v1` teaching adapters enforce these logical
limits per lab generation, independently of the provisional native/page targets
below. Admission counts failed creation attempts and never refunds successful
creation slots after deletion. The volume-v1 profile admits no authored data:
its fixed generic value is held only in a generation-local teaching byte store.

Volume-v1 adds no budget ceiling. Classes, claims and volumes jointly count
toward six registry objects; at most two lifetime volumes of 2048 UTF-8 bytes
each can be provisioned. Serialized admission includes contents, evidence,
attachment epochs, ownership ledgers and pending native payloads. Native
creation slots are never refunded. Only the registered finite volume image
can access the store through its private closure. There are no mounts, CSI,
network calls, storage credentials, persistent browser storage or arbitrary
image/command/path/value inputs. Retain is within one generation, not a
durability or restart guarantee. Claim identity is distinct from its reusable
name; Released volumes require explicit compatible rebind. Deletion and
teardown fence old image epochs before awaiting engine work.

Node 22.23.3 / Webernetes 0.6.1 volume integration measured a two-Pod
write/delete/read sequence at 31 work units, a 2201-byte snapshot and
2827 retained logical bytes. The actual 30-byte content has SHA-256
`38e1d765cb16091edd7e2cd9453a9bfd09fbd6738ffc2f9ee659c0a7533dcc8d`.
Chromium measured 27 units and 2837 retained bytes for the same sequence;
the second-writer refusal used one creation, five work units and 1396 retained
bytes. A six-lifetime-attempt fake-engine boundary retained 4652 bytes
and a 2823-byte snapshot at 47 work units; deletion did not refund slots.
Tests exercise stale epochs, no resurrection, provenance/exit mismatches,
quota rejection, work exhaustion and teardown. These are logical serialized
measurements, not heap/RSS or browser CPU guarantees. No ceiling increased.

| Budget | Enforced ceiling |
| --- | --- |
| Model resources | 6 registry objects |
| Generated native creations | 6 Pod creation attempts over the whole generation |
| Retained model and native projections plus pending apply payload | 32 KiB serialized UTF-8 JSON, checked before mutation and observation retention |
| View snapshot | 16 KiB serialized UTF-8 JSON; no unbounded raw metadata/history |
| Controller work | 64 work units per generation; 8 per explicit clock step. Each reconciliation (including no-op turns) and each tracked-name or tracked-UID Pod observation consumes one unit before checking labels/provenance |
| Pending work | One coalescing engine-clock timer, one active reconciliation; no retry queue |
| Simulated time | At most 120000 ms per generation; each step is an integer within the remaining budget |

Boundary regression tests measure actual serialized byte sizes rather than
assuming object counts imply memory bounds. Exhaustion of controller work or
observation bytes invalidates and disposes the generation; invalid input and
pre-mutation creation/byte admission reject without publishing partial state.
The six-marker boundary fixture measures a 2711-byte frozen snapshot,
2519-byte retained projection, 1309-byte native apply batch and seven work
units (one reconciliation plus six observations), using Node 22.23.3 and
Webernetes 0.6.1. Exact boundary probes accept 32768 JSON bytes and reject
32769; separate observation probes exercise the 16384-byte snapshot ceiling.
These are serialized logical-byte measurements, not heap/RSS benchmarks.
Cancellation stops the owned timer and informer synchronously and awaits
in-flight apply before returning successful cleanup. Existing `openLab`
startup/cleanup deadlines still apply to the owned native fixture.
Teaching native creation has a 15 s wall deadline and teardown calls have a 5 s wall
deadline. Teardown starts native cancellation while awaiting outstanding apply;
a timeout reports failure and retains cleanup ownership, never successful
settlement. Cancellation clears the owned apply deadline timer.

These limits do not enforce page-wide allocation, native-controller descendants,
CPU-seconds, resident memory, active-wall lifetime, or an all-path network
boundary. The fixture cannot make requests and has no external data inputs.
Future storage/retry profiles MUST budget copies, backups and retained terminal
objects separately before joining the closed profile set.
The job-v1 subset reserves completions + backoffLimit attempts within the same
six-creation ceiling. Its ownership/name associations and sticky terminal UID
ledger are included in byte admission; no more than six terminal native Pod
projections are retained. There is no retry timer or queue: a terminal informer
event coalesces into the existing reconciliation timer. Whole-engine teardown
removes every retained Pod. Node 22.23.3 / Webernetes 0.6.1 integration measurements
at 250 ms steps: three failed attempts (backoffLimit 2) used 55 work units,
a 1200-byte snapshot and 1010-byte retained projection; four successful
completions with parallelism 2 used 49 units, a 1401-byte snapshot and 1211-byte
retained projection. Active maxima were one and two respectively. No budget
ceiling is increased; smaller repeated steps or event storms may exhaust work
and explicitly invalidate the generation. These are logical JSON measurements,
not heap or wall-lifetime guarantees.
CronJob admission reserves one CronJob plus maxRuns Job objects and
maxRuns times the job-v1 attempt reservation before mutation. History trimming
does not refund slots or remove owned native Pods from the engine. At most two
recent schedule decisions and six lifetime UID associations are retained.
Only the latest one or two eligible missed boundaries are considered per
reconciliation, within the unchanged 120-second lifetime. There are no
wall-clock schedule timers, polling loops or extra watches; the same coalescing
engine timer and Job informer are used. No budget ceiling is increased.
Node 22.23.3 / Webernetes 0.6.1 integration: two successful CronJob runs with
one retained terminal Job used 20 work units, a 1929-byte snapshot and
1680-byte retained projection. Chromium three-scene captures measured
10 units / 1550 retained bytes for completion, 4 / 1596 for the immediate
Forbid skip, and 17 / 1687 for trimmed two-run history; each scene retained
two model objects and one projected native Pod. These are per-generation
logical JSON measurements, not page-wide heap/RSS or CPU guarantees.
All scenes fit the same six-model/six-creation, 16 KiB snapshot and 32 KiB
retention ceilings. Desktop/mobile light/dark and static captures are exercised
by the article smoke test. The three question views now share one scope:
at most two engines can be live, including completed Jobs whose engines have
not been Reset. The third Start shows the capacity reason until confirmed
cleanup releases a slot. Non-recursive disposal of that one root retires all
three views and the at-most-two owned engines. No nested scope roots or
unmeasured five-live-lab article are admitted.

The broader S7 gate
and all targets below remain provisional.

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

**Specified exception: scene traffic during a readiness change (#2306).**
Owner-approved and limited to `k8s-scene` traffic. While a readiness change
(`fail-readiness` or `restore-readiness`) is in progress on a scene cluster,
that scene may still dispatch the fixed simulated request. At most one scene
request may be in flight, and dispatches must be at least 350 ms apart. The
window exists to show the real interval in which a failing Pod has not yet left
the EndpointSlice. Outside a readiness change, scene traffic uses the strict
request admission predicate. The exception never applies to other cluster
operations or to non-scene components: `k8s-traffic`, `k8s-action`,
`k8s-view`, `k8s-topology`, `k8s-readiness`, and `k8s-workspace` keep strict
admission and stay blocked while a scene stream runs. Streams stop after 40
requests, and a cluster generation stops at 240. The adapter's own route
evidence check still runs before every dispatch. See
[Motion scenes](KUBERNETES_LABS.md#motion-scenes-2306).

Browsers do not provide portable hard per-cluster CPU or heap quotas. Bound
input, live objects, operation counts, retained bytes, and time independently;
use a terminable execution context with a watchdog outside it. A blocked or
suspended page cannot guarantee a real-time deadline. On resumption, check
elapsed time before accepting work. Report browser and operating-system
measurement limits, including memory sampling interval.

### Ownership and cleanup

- **Proposed MUST:** Give each scope root its own cluster store and each cluster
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
- **Proposed MUST:** Ordinary pages, feeds, static mode, and failure views
  contain no executable lab payload, preload, or prefetch. Linked interactive
  output may load the small article module before activation but MUST defer
  the engine until explicit Start. Self-contained inline interactive output
  necessarily includes and evaluates the engine module before Start; that
  exception permits code delivery/registration only, not cluster construction.
  Feed, print, and no-JavaScript reading retain a labeled static summary
  without active controls. Inline output MUST NOT claim lazy engine transfer.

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
