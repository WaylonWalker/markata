# Kubernetes labs (experimental)

Status: experimental. Issue #2264 tracks the runtime and #2265 tracks the local fixed-fixture article. The syntax is provisional. See #2263 for the roadmap.

The current security baseline and the proposed isolation, input, resource, and
disposal gate are documented in
[KUBERNETES_LABS_SECURITY.md](KUBERNETES_LABS_SECURITY.md). That spec
distinguishes behavior present on main from proposed S7 requirements; it does
not claim the proposed security gate is implemented.

## Engine boundary

### Node-loss teaching action

`k8s-scene` additionally admits `moment: node-loss` on a `readiness-pair`
cluster. It reuses the two-Pod Deployment/Service, node lanes, observed
UID-keyed cards, traffic and bounded evidence ledger. Existing moments and
adapter callers remain unchanged.

The typed adapter operations are `loseNode(name)` and `restoreNode(name)`,
where name is an observed `node-2` or `node-3`; node-1 hosts the control plane
and MUST be rejected. One node may be lost at a time. Node snapshots MUST come
from a cluster-scoped Node informer, independently of Pod-derived placement
and the configured lane names. A missing Node and a stopped server are
different evidence.

Loss MUST stop the selected simulated server, delete its Node API object to
exclude it from this engine's scheduler, await observed Node absence, then
explicitly delete only the currently observed fixed-workload Pods on that
node with UID preconditions and explicit zero-grace deletion (the stopped
kubelet cannot finalize graceful deletion). This is **Markata teaching eviction**:
Webernetes 0.6.1 has no native node-lifecycle eviction and ignores cordon and
NotReady for scheduling. Do not invent heartbeat/grace-period timers or claim
kubelet/node-controller eviction. The native Deployment/ReplicaSet creates
replacement Pods; completion requires the old UIDs absent, new UIDs Ready on
remaining observed Nodes, and matching ready EndpointSlice entries.

Restore MUST boot a fresh server at the same fixed node address and recreate
the Node, awaiting Node observation. It does not move existing Pods back.
The adapter owns restored server cleanup, rejects concurrent node actions,
and permits at most 64 node actions per generation. Each action has one 15 s
deadline across engine calls and observation; failure invalidates/closes the
generation. Close cancels observation waits and guards restore continuations,
with no subscriber emissions or engine timers after confirmed teardown.
No model registry, new workload documents, autonomous coordinator, arbitrary
targets, images or traffic URLs are added; marker-v1 budgets remain unchanged.
The scene labels server stop, Node removal and teaching eviction separately
from native Pod/endpoint evidence and shows the lost lane until restore.

### Experimental teaching-controller seam, version 1

The separate `tools/kubernetes-labs/teaching.mjs` adapter MAY interpret a closed,
versioned teaching profile with explicit `experimental: true`. Version 1 admits
`marker-v1`, a maintainer test fixture, `job-v1`, a finite-work article profile,
`cronjob-v1`, a UTC minute scheduling profile, and `volume-v1`, an application-level
persistence profile. Unknown
profiles, versions, fields, and arbitrary manifests MUST be rejected before
constructing an engine. Existing articles and `openLab` remain unchanged.

`teaching.markata.dev/v1alpha1` resources live in a separate Markata registry,
never in the native Kubernetes API. Every model and its derived status MUST
carry `provenance: "markata-model"` and `label: "Markata teaching model"`.
Observed engine objects MUST carry `provenance: "native-engine"` in views:
model-generated Pods remain native engine Pods, not native Jobs or operators.
This seam supplies no native Job, CronJob, PVC/PV, StatefulSet, CRD, CNPG,
Longhorn, persistent mount, or headless-Service support.

The fixture admits only typed `createMarkers([{name, delayMs}])` operations.
Names are generic DNS labels of at most 32 ASCII characters; delays are integer
engine milliseconds from 1 through 120000. Duplicate identities, unknown fields
and unsupported operations MUST reject the entire batch before registry or
engine mutation. A trusted controller reconstructs fixed Pods; authors cannot
supply images, commands, Secrets, URLs, namespaces, patches, or callbacks.

The generation-scoped coordinator watches native Pods through the engine
informer API and applies reconstructed objects through typed native API creation. It uses
the engine clock for due times and one coalescing timer, not UI timers or polling.
`step(ms)` pauses and advances the engine clock, then awaits the coordinator's
async reconciliation barrier; clock stepping alone is not an API barrier.
Repeated observations MUST NOT duplicate successful creates. Model status
becomes `Observed` only from a native informer observation, not an apply return.
Observations during creation MUST be staged privately until the entire native
batch succeeds; concurrent snapshots and listeners cannot see partial status.
Native ownership MUST come from UIDs returned by successful typed Pod creation,
not mutable labels, names, or adoption through `Cluster.apply`. The coordinator creates
the admitted Pods through `createNamespacedPod`; name conflicts invalidate
the generation. Early informer observations during creation remain private
until their UID matches the create result. Events for any tracked name or UID
consume work before provenance checks, including label-stripped events.
Label loss, UID/name/namespace mismatch, or an uncreated UID for a tracked name
MUST invalidate the generation and clear stale native/model status.

All generated objects in a reconciliation batch MUST pass identity, creation,
serialized-byte and work admission before any native mutation. Since `Cluster.apply` and sequential typed creation
can mutate earlier objects before rejecting a later one, any native batch rejection
MUST synchronously invalidate the generation, clear view state, cancel owned
work and initiate engine teardown. It MUST NOT publish successful-looking
partial state or retry that generation. Cancellation likewise invalidates
handles before awaiting teardown; pending timers, informers, subscriptions and
late continuations MUST be removed or ignored. Cleanup errors MUST propagate.

Snapshots MUST be deeply frozen, projected (no raw engine objects), byte-bounded,
and include explicit model/status/native provenance and budget usage. The
enforced logical budgets and their measured boundary tests are specified in
`KUBERNETES_LABS_SECURITY.md`. These are not an S7/browser CPU-isolation pass.

### Volume teaching subset (slices 3a and 3b)

`volume-v1` is application-level Markata teaching persistence, not native
PVC/PV/StorageClass support or a filesystem mount in Webernetes 0.6.1.
Typed operations create a class `{name, capacity, accessMode, reclaimPolicy}`
and claim `{name, className, capacity, accessMode}`. Capacity is an integer
1–2048 UTF-8 bytes, not Kubernetes storage quantity syntax. The provisioner
supports only ReadWriteOnce and reclaim policy Retain. Claims may request
ReadWriteOnce or ReadWriteMany; the latter stays Pending with AccessModeMismatch,
not an invented multi-writer volume. A missing class,
insufficient capacity or incompatible access mode leaves the claim Pending
with a labeled binder reason. Provisioning atomically creates a bounded
in-memory volume and binds the claim. Classes, claims and retained volumes
together fit six registry objects; at most two volumes are provisioned over
the generation. Deleting a claim releases its volume without deleting bytes.
Recreating the same claim name gives a new claim identity and never selects a
Released volume implicitly. Only explicit `rebind(claimName, volumeName)` can
bind a compatible Released volume and recover its retained bytes.

`run({claimName, operation})` admits only write/read and a fixed generic value.
It creates a native Pod using the trusted finite `markata/volume-task:1.0`
image. That image actually reads or writes the generation's volume store via
a reviewed closure; no authored commands, image names, paths or data are
accepted. Evidence records the actual run's monotonically increasing sequence,
SHA-256 content hash, UTF-8 byte count, claim identity, volume identity and
create-return Pod UID. Evidence is published only after matching owned native
terminal phase/exit observations. A write acknowledgement or visual card is
not persistence evidence. Data is keyed by volume, never by Pod UID.
An unaccepted writer UID MUST NOT expose the store's byte count, content or
hash in volume projections or scenes. Project `bytes: null` and show a writing
label until `publish` accepts that UID's successful terminal observation.
Physical contents and private run results still count toward byte admission;
aggregate retained-budget usage is not a published write measurement.

An attachment epoch fences every image-side operation. ReadWriteOnce admits
only one attached Pod (including readers) until explicit deletion; this is
stricter than real ReadWriteOnce's same-node sharing. Another
run returns a labeled refusal and creates no Pod. Deletion fences the epoch
before native deletion, waits for observed disappearance, then permits a new
UID. A late old image cannot write. The teaching store survives Pod replacement,
not reload/browser restart. Reset/disposal clears bytes, attachments and all
evidence and awaits native teardown. Unsupported input rejects before mutation;
engine/provenance/budget failures invalidate the whole generation.

The self-contained `k8s-volume` fence admits `name`, optional `title`, and
`moment: binding|persistence|fencing`. Three questions show Pending then Bound,
Pod A write followed by deletion and Pod B read, and a refused second writer.
They share the article's one flat scope and two-live-lab cap, including
starting/draining engines; no nested scope roots. Distinct trusted seeds,
observation-gated controls, shared responsive light/dark scene styling,
reduced motion and static predicted explanations are required. YAML stays
beside each scene. Every new element and attribute is in the sanitizer table.
Volume contents, operation records, identity/epoch ledgers and native payloads
count against the unchanged teaching byte, creation, work and time budgets.

### CronJob teaching subset (slice 2b)

`cronjob-v1` admits typed `createCronJobs([{name, schedule, suspend,
concurrencyPolicy, startingDeadlineSeconds, maxMissedRuns, maxRuns,
successfulJobsHistoryLimit, failedJobsHistoryLimit, job}])` and
`setSuspended(name, boolean)`. All fields are required. The nested `job` has
the job-v1 fields except name. No arbitrary templates or native CronJob API
submission is supported. Every CronJob, schedule decision and status is a
**Markata teaching model**, never native Kubernetes evidence.

The strict five-field schedule subset is `* * * * *`, `*/N * * * *`
(N = 1–59), or a comma-separated ascending unique list of minutes 0–59
followed by `* * * *`. No aliases, ranges, seconds, timezones, day/hour
filters or leading zeros are accepted. Boundaries are UTC minute timestamps
on `cluster.clock.nowMs()`, not elapsed time since Start and not Date.now().
Admission starts strictly after the current clock timestamp; there is no
initial historical catch-up. `step(ms)` uses the existing engine barrier,
not wall-clock timers. A next-run marker is the next strictly future boundary.

Only `Forbid` is supported. At reconciliation, a retained Job whose derived
phase is neither Complete nor Failed blocks a due run; it is recorded as
SkippedForbid, not queued or reported successful. Suspended boundaries are
recorded as Suspended and are not replayed on resume. Deadline is an integer
0–120 seconds (inclusive age boundary). On a jump, only the newest
`maxMissedRuns` (1–2) eligible boundaries are considered. Older boundaries
are counted as missed, not silently created; expired boundaries are counted
separately. Each considered boundary has identity `<cron-name>-<UTC minute
index>` and can create at most one registry Job. A monotonic processed-through
watermark prevents duplicate events, zero steps and history eviction from
recreating it. Work on a jump is bounded by the 120-second generation lifetime.

`maxRuns` is 1–5 total created Jobs per generation. Admission reserves
`maxRuns` registry Job slots plus the CronJob itself, and
`maxRuns * (job.completions + job.backoffLimit)` native attempt slots.
Reservations across CronJobs must fit the existing six-model/six-creation
ceilings. Slots are never refunded by history trimming. Runs after the cap
are recorded as RunLimit, not successful. Successful/failed history limits
are independent integers 0–5. Only terminal Jobs are trimmed, oldest scheduled
timestamp first. Trimming removes registry Job and native projections, not
engine Pods or sticky ownership/terminal UID evidence: native Pods remain
until whole-engine teardown. Late events for trimmed owned Pods still pass
provenance checks and cannot restore trimmed Jobs. Status derives active,
successful and failed retained counts from registry Jobs and exposes total
created, trimmed, missed, expired and skipped counters plus at most two recent
schedule decisions. Byte admission includes reservations and all ledgers.

The self-contained `k8s-cronjob` fence supports name, title, schedule, suspend,
startingDeadlineSeconds, maxMissedRuns, maxRuns, both history limits, and
outcome. Defaults are every minute, false, 120, 1, 2, 1, 1 and success;
Forbid and the single-attempt job-v1 template are fixed. Three separate scenes
ask one question each: firing, Forbid overlap, terminal history trimming.
All three CronJob questions share the article's single explicit scope and its
existing two-live-lab maximum, including starting, running and draining engines.
Up to three CronJob scenes may be declared; declarations do not allocate engines.
A third Start MUST remain blocked with the existing honest capacity message
until a previously started scene is Reset and cleanup is confirmed. Completing
a Job does not free its engine slot. Native and Job scenes share the same cap.
No fence emits a child scope root, and disposal MUST remain non-recursive:
dispose the article's one root to retire every view and owned engine in it.
Independent host roots still have independent caps; page-wide CPU and memory
targets remain provisional, not enforced guarantees.
Start allocates a distinct seeded engine and advances its clock to the next
`:30` UTC anchor before starting the teaching generation; this leaves room
to observe two runs within 120 seconds without rewriting minute schedules.
Advance to next minute crosses exactly the displayed UTC boundary;
Advance 1 second awaits Pod progress without crossing an invented schedule.
The visible clock and next-run marker are model clock data. Job cards and
completion counts require registry/owned native evidence. Static fallback
retains YAML and the predicted explanation, with no live-looking empty chart.
Mobile/light/dark and reduced-motion behavior uses the shared scene surface.

### Job teaching subset (slice 2a)

`job-v1` admits only `createJobs([{name, completions, parallelism, backoffLimit,
outcome}])`. Required integers are completions 1–4, parallelism 1–2 (not above
completions), and backoffLimit 0–5; outcome is `success` or `failure`.
Each Job reserves completions + backoffLimit creation slots before mutation;
the sum of all reservations cannot exceed the existing six lifetime attempts.
Unsupported fields, indexed Jobs, arbitrary Pod templates and native Job API
submission are rejected. Profiles cannot mix Marker and Job operations.

Each attempt has a unique deterministic name and an ownership association
established by its typed create-return UID. The controller reconstructs a Pod
with restartPolicy Never and a trusted registered finite simulation image.
The image waits 1000 engine milliseconds and returns 0 or 1; it does not execute
OCI, shell commands or author-supplied code. Only informer-observed terminal
Pod phases with a matching terminated container exit code count as success or
failure. A UID contributes once; terminal evidence remains sticky through
duplicate, stale nonterminal and deletion events. Early observations stay
private until their UID matches the create result.

The coordinator creates no more than parallelism active attempts and no more
than the remaining completions. Failure slots also reserve active attempts:
failed + active never exceeds backoffLimit + 1. A Job becomes Complete after
completions successes, or Failed after failures exceed backoffLimit. Conditions,
counters and Job status always carry Markata model provenance. Native Pods keep
native-engine provenance. No synthetic Job ownerReferences or native GC are used.
Terminal history is at most six UID records/native projections per generation;
reset/close tears down the whole isolated engine, including terminal Pods.
There is no TTL, retry delay or unbounded timer/queue; observed terminal events
coalesce into the existing async reconciliation barrier.

The `k8s-job` fence is a self-contained, start-capable lesson (no cluster fence):
`name`, `outcome`, `completions`, `parallelism`, `backoffLimit`, and optional
`title`. Defaults are success/1/1/2. It counts toward the same two named labs
per scope and rejects other fields. YAML is displayed beside UID-keyed Pod
cards and a bounded observation ledger. Start allocates the engine; Advance
steps 250 simulated milliseconds and awaits reconciliation. Reset owns cleanup.
Static output shows the YAML and honest model explanation without controls.
Motion enhances observed transitions only, honors reduced motion, and never
manufactures Pending, Running or terminal evidence.

The Job scene uses the shared scene surface, YAML drawer and single control
bar. One tinted stage contains solid Pod cards, labeled Attempt 1 through 6
in first-observation order; each UID keeps its attempt label and identity hue
until reset. Cards show solid Pending/Running/Succeeded/Failed chips, with
observed exit codes on terminal chips. Names and full UIDs belong only in the
evidence ledger. The main success/failure counter updates in the same observed
snapshot as the terminal chip; only those changes trigger a brief counter tick
and exit reaction. New UID cards settle in; existing cards are not replaced.

One shared timeline has a 24 px row per attempt, the same identity hues,
observed phase marks and Running intervals, with terminal marker pills above
the rows. Times are **observation clock-step boundaries**, not exact kubelet
start/exit instants: the article records the 250 ms step in force when each
informer-derived snapshot arrives. No live animation invents an exit or
advances the model. At most six attempt records, four recent phase changes per
attempt, six terminal markers and sixteen evidence entries are retained.
Reset clears all of them. Reduced motion preserves every state and count
without running/entrance/exit effects; disconnect cancels owned animations.

Each article Job allocation uses a distinct trusted seed, including different
demos in the same scope, so their observed Pod UIDs are not identical seeded
copies. There is no authored seed or widened fence schema. Labels and chart
text have a 12 px floor; the single per-demo honesty line is
"Markata Job model · observed Pod exits." Static output retains a clearly
recorded phase sequence and YAML, never live-looking controls or fabricated
current cards/counters.

Pin `@ngrok/webernetes` 0.6.1 (Apache-2.0; preserve LICENSE and NOTICE on redistribution). The published tarball and installed package metadata were checked at 0.6.1; the tarball contains `LICENSE` and `NOTICE`, and the committed npm lockfile pins the resolved dependency graph. Keep the engine behind a Markata-owned adapter. No engine import on ordinary pages. No Node.js requirement for site authors or readers, no CDN, no real Kubernetes credentials.

The documented engine supports Deployment/ReplicaSet, Pod, Service (ClusterIP/NodePort), EndpointSlice, Namespace, Node, and Event resources; HTTP/DNS and container health behavior are modeled. OCI image execution, storage, resource limits, full TCP/UDP, external load balancers and Ingress are not part of the initial contract. Unsupported resources must be diagnosed rather than silently emulated.

## Initial spike

- Initialize isolated Cluster instances with registered built-in HTTP simulation image and explicit seed.
- Apply plain Kubernetes resource objects; initially use a fixed Deployment and NodePort Service fixture.
- Subscribe to pod, Service, and EndpointSlice changes using upstream informers. Emit copied, frozen snapshots and plain network event records; expose no raw engine to article UI.
- Compare two independently instantiated fixtures with different Service selectors; the same simulated HTTP request should succeed on healthy and fail on broken. Do not infer real network performance.
- Enable requests after the Service is known and the EndpointSlice informer has delivered route state. A delivered slice with an empty endpoint list is valid state: the broken selector must allow a request and show its actual routing failure. Do not require a positive endpoint count to enable Send. If no matching slice event arrives, keep route initialization pending until its bounded timeout. Repairing the selector in the same cluster must restore the request after endpoints update.
- Return a disposable lab handle before startup completes. Bound startup, requests, and cleanup to 30 s, 15 s, and 5 s. One absolute request deadline covers initialization readiness, route convergence, and the engine fetch. Dispose during init must cancel the engine context before startup can install informers or apply resources. Guard each awaited node boot and control-plane pod boundary so late init stops before beginning more startup work.
- In Webernetes 0.6.1, `Cluster.init()` has no `AbortSignal` parameter. `Cluster.close()` cancels its context synchronously, then awaits node shutdown before closing etcd and clearing the clock. Its implementation does not await an in-flight `init()`, so calling public close while a node boot is delayed can let init create work after the clock is cleared. With this exact locked version, the adapter invokes the package's runtime-private `cancelContext` method first and waits for init to settle before calling public `close()`. The bounded adapter close rejects if init has not settled by its deadline; deferred cleanup continues, and a successful close only resolves after nodes, informers, and the clock are stopped. Re-audit this private lifecycle hook before any package upgrade. `Cluster.fetch()` passes the cluster context to the network layer; its fallback fetch listens for context cancellation and aborts its `AbortController`. Dispose during fetch must settle the adapter request promptly.
- Close clusters and informers when disposed. Await both sides of paired UI operations before restoring controls. Cleanup errors must not replace the primary startup/request error. No subscriber updates may occur after close resolves, and UI busy state must clear in a `finally` path.
- The cleanup deadline bounds each caller's wait. The adapter exposes a
  separate task that confirms success only after the cluster and all
  informers stop. Reading the task does not start another attempt. A
  timeout does not cancel an underlying stop or start a duplicate.
- The adapter signals the start of close before it waits for cleanup. The
  article uses this signal to remove current workload observations during
  cleanup, including when a request times out.
- Reject caller-supplied and external request targets at the adapter boundary. The spike sends only its fixed simulated NodePort request; its offline Chromium test must record no off-site requests.
- Future renderer wiring must use existing Markata locally bundled renderer assets; this first spike lives under tools/ and is not a supported site renderer.

## API and runtime evidence

The installed 0.6.1 package exports `Cluster` and `BaseImage`. Its `Cluster` exposes init, apply, fetch, informer, close, pause/resume, request/response events, and a seed option. Its informer delivers initial adds and later updates/deletes. `examples/04-deployment-service-replicas.ts` and `examples/06-network-events-and-latency.ts` show response status/body and shutdown. The exact installed package was exercised by Node integration tests and by an offline Chromium run against the esbuild browser bundle.

The adapter exposes an immutable resource evidence contract for the fixed
`default/web` workload. `resourceSnapshot(kind)` accepts `pods`,
`deployments`, `replicasets`, `services`, or `endpointslices` and returns a
name-sorted frozen array of deep-copied, frozen resource objects currently
observed by that kind's informer. Other resource kinds are rejected. These
objects are observations, not desired state or API write acknowledgements.

`subscribeResourceChanges(listener)` receives one frozen event for each
informer add, update, or delete of a supported fixture resource. Events have
`{ type, kind, resource }`, where `type` is `add`, `update`, or `delete`, and
`resource` is the frozen resource snapshot delivered by the informer. The
method returns an idempotent unsubscribe function. No controller or
reconciliation events are synthesized. Unsubscribed listeners receive no
more events; close detaches all listeners and stops all five informers before
it confirms cleanup. The existing `onChange(pods)` callback remains
compatible: it receives the compact frozen Pod list whenever any supported
informer reports a fixture change, so article views can refresh from shared
observed state.

Service and EndpointSlice observations belong to a Service lifecycle. A
Service delete may clear the current Service snapshot and invalidate routing
only when its UID matches the currently observed Service. A delayed delete for
an older UID must not remove a replacement Service with the same name. A
Service add or update that reports a different UID also starts a new lifecycle:
it invalidates EndpointSlice observations from the previous UID immediately,
even if that UID's delete event has not arrived yet. After any Service
lifecycle change, requests remain unavailable until a fresh EndpointSlice
observation establishes the current route. An EndpointSlice is current only
when its Service owner reference UID matches the currently observed Service
UID; a delayed slice callback from an older owner cannot restore routing even
if its resource version is newer. A slice for a replacement Service may be
observed before that Service event. When the Service transition arrives, the
adapter reevaluates cached slices against the new owner UID and accepts an
eligible newer revision, so informer delivery order does not strand a valid
route. Immediately before dispatching a request, the adapter rechecks that the
Service and EndpointSlice evidence is still current in the same synchronous
turn as the engine fetch. If routing changed while the request was waiting, it
waits again under the original request deadline instead of dispatching against
stale state.

### Correlated answering-Pod identity (#2304, #2267, #2298)

Every completed `request()` result includes `servedBy`, either a frozen
`{ uid, name }` record or `null` (unknown). The result itself is frozen and
JSON-serializable. The readiness fixture's `state().lastRequest` retains the
same event-time result; later Pod, Service, or probe changes must not relabel it.

Only the real fixed NodePort request's `X-Webernetes-Request-Id` header may
correlate a response. The response must have the same target and request ID,
and its response chain must identify exactly one Pod whose UID and name match
the observed fixed-workload Pod snapshot. Header names are case-insensitive.
Never infer the answering Pod from endpoint membership, replica count, or
selection order. Missing or conflicting IDs, multiple same-target requests or
matching responses, ambiguous Pod chains, and unrecognized UID/name pairs
yield `servedBy: null`; routing failures also retain unknown identity.

The adapter rejects a second user request while the first owns its request
correlation state, including while waiting for startup or route convergence.
Readiness probes may overlap a user fetch: their different URLs and request
IDs cannot supply or overwrite user-response evidence. Correlation state is
cleared after every attempt, including timeout, error, and close. These rules
do not bypass shared article mutation-generation admission or the current
Service-owner routing guard, and use the existing absolute request deadline.

The typed `deletePod(name)` operation only accepts a Pod name in the current
observed fixed workload. It waits for the informer delete before resolving;
one convergence deadline covers both the API delete request and the observed
delete wait. `replacePod()` selects a ready Pod and resolves with
`{ removedUID, replacementUID }` only after its deletion and a new Pod UID
absent from the pre-delete snapshot have both been observed. The replacement
need not yet be ready. One absolute convergence deadline covers the API call
and all observations for deletion, replacement, scaling, and selector changes.
A timeout closes the lab to cancel engine work; cleanup failures remain
visible alongside the primary timeout. Closing rejects every pending wait.
Each wait owns one timer and one removable pending entry, checks observations
on informer events, and never polls or subscribes to a lab-lifetime promise.
These operations are bounded to the fixed
fixture and do not accept arbitrary manifests, images, or commands.

Before constructing a cluster, reject unknown lab options, non-boolean
`broken`/`readinessProbe`, non-safe-integer seeds, and replicas outside 0–5.
The readiness fixture rejects explicit replicas and `broken: true`.
Default readiness seeds remain distinct. Test-only cluster construction and
timeout hooks remain supported; this does not widen author-facing inputs.

The runtime fixture starts two clusters with three default nodes each. It confirmed two ready healthy endpoints, zero broken endpoints, HTTP 200 on the healthy NodePort, and `ECONNREFUSED` on the broken selector, including with zero matching Pods. The empty-endpoint slice enables Send once its informer event arrives; absence of a route event remains pending. Updating the selector restored HTTP 200 without replacing the cluster. Scaling, Pod deletion/replacement, frozen snapshots, paired operation settlement, dispose during actual init, delayed real node boot teardown, startup timeout, a single-deadline route-plus-fetch timeout, dispose during a delayed actual fetch, pending-work teardown, and post-close subscriber silence are covered by tests. Chromium network observation starts before the first app navigation; the run also exercised scale, close/reset, restart, and recorded zero external requests from the first navigation onward. These results apply to the fixed fixture only. Seeded randomness alone does not guarantee deterministic replay; test clock controls and scheduling separately.

## Gate before release

`tools/kubernetes-labs` now has a lockfile, focused tests, a local browser bundle, and an offline Chromium smoke script. Continue to run these checks in CI. The measured bundle is about 1.1 MiB before further optimization; this is not yet a production payload budget. Integrate with Markdown renderer, feature-gated assets, editor, and static fallbacks only after broader article acceptance is designed and tested. Article scenarios must not claim kubectl/K9s access, real-cluster import, or production metrics. Future prose-first interactions must preserve article reading flow and pass keyboard, screen-reader, and mobile checks. The experimental selector hook and author guide below cover only the two fixed fixtures. Do not mark #2264 complete until its renderer-level acceptance criteria are met.

Future issue scopes: #2265–#2274. Real kubectl/K9s and Helm/Kustomize are non-blocking.

## Experimental selector article (#2265)

### Fixed manifest sources (#2266)

During a post build, `k8s-cluster` may use `name` and `source` instead of
`fixture` or inline resource documents. `source` accepts exactly one of:

- `path`: a `.yaml`/`.yml` file or recursive directory relative to the
  Markdown post's directory, not a public static-asset URL or output path.
  Absolute paths, traversal, symlinks and special files are rejected.
  Directory YAML files are combined in slash-normalized lexical path order.
- `repository`, `commit`, `subdirectory`: a public GitHub HTTPS repository
  without credentials, port, query or fragment; a full 40-hex-character SHA;
  and a clean non-root repository-relative directory. Only that SHA's
  compressed codeload archive is fetched, at build time. Redirects may not
  change the HTTPS host or pinned archive path.

Both forms must decode to exactly the fixed selector Deployment followed by
the fixed selector Service, producing `selector-match` or `selector-mismatch`.
Readiness and arbitrary manifests are not new source profiles. Reject Secrets,
credential fields, unknown fields, duplicate keys, aliases, merge keys and
custom tags. Existing readiness/workspace fence admission remains unchanged.
No source YAML, repository URL or SHA is passed to the reader's simulator.
Source declarations remain in original Markdown when source/copy formats are
enabled; authors must not put credentials in that Markdown.

Local source bytes, compressed downloads and expanded archives are each
bounded to 1 MiB; Git requests have a 30-second deadline. Archives have one
root and at most 256 entries. Reject unsafe paths, selected-path non-directory
ancestors, selected symlinks/special files and duplicate selected YAML paths.
Do not extract the archive onto disk.

Cache only the admitted fixture ID and source identity/digest with a versioned
fixture contract, under `<content_dir>/.markata-cache/kubernetes-labs/`.
Create cache directories/files privately (0700/0600) before first use. On Unix,
reuse requires build-user ownership and no group/world write permission on
the cache root, source-cache directory and opened record. Their ancestor path
must contain directories owned by the build user or root, without group/world
write permission except sticky directories that protect owned children (such
as `/tmp`). An ancestor symlink is allowed only when root owns the link, its
containing directory is trusted, and both its target path and resolved
canonical path satisfy the same ancestor rules. This admits system aliases
such as macOS `/var` to `/private/var`. Reject any raw symlink target with a
`..` path component before joining or resolving it, even if its canonical
target is trusted, so normalization cannot hide an untrusted traversed
directory. Cache roots, source-cache directories and records themselves still
must not be symlinks. Reject other symlinks and
invalid/oversized/stale records.
Do not tighten an untrusted directory's permissions and then trust its old
records: ignore them and fetch the pinned archive. Skip cache writes when no
trusted cache location is available. On Windows and other non-Unix platforms,
offline reuse is disabled until an equivalent ownership/ACL check exists;
build-time pinned fetching still works. An exact valid trusted pin may be reused
offline; a missing pin without a trusted cache fails. Diagnostics must not echo
untrusted source values. Failed post renders clear unvalidated Markdown/HTML
and return a critical build error rather than publishing a partial live lab.

No configuration option is added beyond the experimental hook. Source files
are not registered as watch/editor/incremental dependencies in this slice;
authors must do a clean build after manifest-only changes. This does not claim
the broader isolation gate in #2279 is implemented.

### Fence admission

The optional `experimental_kubernetes_labs` hook resolves fences within one
post during render. The default hook set leaves the fences as code. Definitions
are invisible and can follow references. Each fence starts with one YAML
mapping. Unknown fields, duplicate definitions, invalid names, unsupported
operations and unresolved references produce build diagnostics with the post
path and fence number. Every definition must be referenced by a view, topology,
action, or readiness comparison. A standalone action cannot start a cluster;
each action's cluster must also have a start-capable `k8s-view`,
`k8s-topology`, or `k8s-readiness` fence. A failed article must not produce a
partial live lab.

| Fence | Fields |
| --- | --- |
| `k8s-cluster` | `name` and `fixture` (`selector-match`, `selector-mismatch`, or `readiness-probe`). Alternatively, use `name` followed by YAML documents for the exact fixture Deployment and Service, in that order, or `name` and a fixed selector `source` as described above. |
| `k8s-view` | `cluster` and optional plain-text `title`. Shows the Service's ready endpoint count and last request result. For `readiness-probe`, it also shows the captured Pod name, phase, UID, restart count, probe response, and Ready condition. |
| `k8s-topology` | `cluster` and optional plain-text `title`. Supports the `selector-match` and `selector-mismatch` fixtures. Shows the observed Service, Pod snapshots, scheduling names, selector expectation, and endpoint count. Includes Start and Send simulated request controls. |
| `k8s-readiness` | `baseline` and `probe` cluster names plus optional plain-text `title`. Compares the two fixed readiness-probe clusters and provides Start, Send, fail/restore, and reset controls. Both referenced clusters must use `readiness-probe`. |
| `k8s-action` | `cluster` and `operation` (`request` or `repair-selector`). `repair-selector` requires `selector-mismatch`; request works with all supported fixtures. |
| `k8s-workspace` | `cluster`, `fixture: selector-match`, optional `title`, and `part: all|map`. `all` is the combined compatibility view; `map` renders only the observed resource map. |
| `k8s-yaml` | `cluster` and `fixture: selector-match`. Renders the admitted editor and explicit Apply control independently of the resource map and terminal. |
| `k8s-kubectl` | `cluster` and `fixture: selector-match`. Renders the supported simulated read-only command panel independently of the editor and resource map. |

Fixture compatibility is fixed as follows. A readiness `k8s-view` is only a
read-only mirror of a cluster already owned by a `k8s-readiness` comparison;
readiness request actions likewise require that comparison. A workspace's
declared fixture and referenced cluster definition must both be
`selector-match`.

| Fixture | `k8s-view` | `k8s-topology` | `k8s-readiness` | `k8s-workspace` | `k8s-yaml` / `k8s-kubectl` | `k8s-action: request` | `k8s-action: repair-selector` |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `selector-match` | Yes | Yes | No | Yes | Yes | Yes | No |
| `selector-mismatch` | Yes | Yes | No | No | No | Yes | Yes |
| `readiness-probe` | Mirror only | No | Yes | No | No | Comparison only | No |

Cluster names start with a lowercase ASCII letter and contain at most 32
lowercase letters, digits and hyphens. A post supports up to two clusters.
The renderer compares decoded manifests with the pinned fixture and sends only
a fixture identifier to the simulation. Article copy and source formats can
retain the original Markdown. All author text in rendered labels is
HTML-escaped. General manifests, images, request targets, and executable
commands are outside the contract.

Views offer an explicit start button. Before activation, the article shows a
static description and requests no engine. A page owns one adapter per started
cluster. A mounted view reads the current store and subscribes until removed.
A request records the real adapter result. Repair updates the existing
Service and waits for convergence. The last completed request attempt and last
successful request remain visible as historical results until Reset; current
selector, Pod and EndpointSlice observations remain separate.
Each action requires a click. Scrolling and remounting never apply actions.
Page teardown or same-document article replacement starts closing the old
adapters and immediately detaches their subscribers. A replacement article
gets fresh stores. Count all instances that are starting, running, or awaiting
confirmed teardown toward a limit of two per page, across all article
generations. Check this limit again immediately before opening an adapter.
Retain each detached adapter in a draining registry until its cleanup
succeeds. A close rejection or timeout leaves the slot reserved. When the
adapter confirms that deferred cleanup succeeded, free the slot and refresh
the controls in the current article. Replacement controls show when cleanup
holds the budget and direct the reader to reload if cleanup fails or stalls.
Other pages and feeds require no lab module.

This is a local, fixed-fixture experiment. Public author-configurable labs
remain blocked on the network boundary and validation gates in #2279.

## Standalone and embedded rendering

**Status: specified for implementation, not a current standalone capability.**
The requirements in this section apply to CLI `render`, stdio, Python, WASM,
and editor preview through the shared `plugins.NewStandaloneRenderer` path.
They do not load the site lifecycle or enable the site hook implicitly.
The fixed-fixture grammar and validation remain the input envelope, except
that build-only `source` declarations are not supported by standalone
rendering. This is not general manifest, shell, or real-cluster support.

### Current implementation evidence

These are baseline observations at main commit `9ea07343`, not claims that the
embedding requirements below are implemented:

The E1/E2 implementation supersedes the standalone and article-runtime
observations below: Go now emits default-off/static/interactive modes,
atomic diagnostics and ordered linked/inline assets; the article module uses
global-first engine resolution, explicit scope ownership, guarded shared
registration and confirmed `dispose(root)`. The site templates mark their
existing content container as the explicit scope without changing site fence
validation, source resolution or publication behavior. Transport bindings,
reusable asset exports and the S7 security gate remain separate work.

| Observation | Source |
| --- | --- |
| Standalone options and rendering do not invoke the lab fence pipeline; lab fences remain code and capabilities do not advertise labs. | `pkg/plugins/standalone_render.go` (`StandaloneOptions`, `Render`), `pkg/plugins/standalone_capabilities.go` |
| CLI, stdio, the Python one-shot and pool adapters, native editor preview, and WASM converge on the standalone renderer. | `cmd/markata-go/cmd/render.go`, `pkg/renderprotocol/protocol.go`, `python/markata/rendering.py`, `python/markata/pool.py`, `pkg/workbench/handler.go`, `cmd/markata-wasm/main.go` |
| Only cluster, view, topology, and action fences bypass code-block chrome; readiness, workspace, YAML, and kubectl do not. | `pkg/plugins/code_fence.go` (`pluginFenceLanguages`) |
| The site hook validates the complete lab fence group before emitting components, fails the build on errors, and copies assets from a separate embedded filesystem. | `pkg/plugins/kubernetes_labs.go` (`renderLabFences`, `CriticalStageErrors`, `Write`) |
| The site hook accepts `k8s-cluster source: {path}` or `{repository, commit, subdirectory}` and resolves local YAML or a pinned HTTPS codeload archive at build time. Resolved resources must match the fixed selector fixtures. The lab helper rejects a source without a post build context. | `pkg/plugins/kubernetes_labs.go` (`Render`, `parseLabCluster`), `pkg/plugins/kubernetes_lab_sources.go` (`resolveLabSource`, `fetchLabGitSource`, `matchLabSourceBytes`) |
| The article module imports `./engine.mjs` on Start, keys stores by the nearest article or document, enforces two owned labs document-wide, and registers five custom elements without guards. Removal observation and non-persisted `pagehide` start cleanup; there is no public scope-disposal API. | `pkg/plugins/kubernetes_lab_assets/article.mjs` (`perform`, `articleStoreFor`, `ownedLabs`, `closeArticle`, module footer) |
| Resource assets already produce no tag. Bundled URL resolution recognizes only `css/`, `js/`, and `assets/vendor/`; Mermaid substitutes its inline library global. Native appearance export, including the workbench's served `appearance.Assets`, and the WASM asset exporter do not export the lab filesystem. | `pkg/plugins/standalone_render.go` (`tag`, `renderDiagrams`), `pkg/plugins/standalone_appearance.go`, `pkg/workbench/handler.go`, `scripts/wasm-assets/main.go` |

### Option and result semantics

`kubernetes_labs` MUST accept exactly `off`, `static`, or `interactive`.
Omission (and the zero-value Go option) means `off`. Other values MUST return
an option error, not silently select a mode. The shared Go option is
`StandaloneOptions.KubernetesLabs`; the CLI flag is
`--kubernetes-labs off|static|interactive`. Transport bindings MUST preserve
the same default and semantics.

The CLI, stdio, Python sync/async/pool, and WASM worker bindings implement these
modes. Go, Python, and static WASM workbench previews provide an explicit
default-off selector and dispose scopes before replacement. Native appearance
exports, the WASM static export, and workbench appearance serving include all
four lab assets without adding them to eagerly loaded appearance scripts.

| Mode | Required output |
| --- | --- |
| `off` (default) | Keep fences as escaped code blocks, emit no lab markup or lab assets, and do not validate or run their YAML. Existing hosts remain opted out. |
| `static` | Validate and resolve the complete fence group, hide definitions, and emit read-only semantic HTML diagrams, fixture descriptions, and recorded fallback evidence. No custom elements, scripts, module imports, activation controls, editable fields, or executable lab payload. |
| `interactive` | Emit validated components, the same readable fallback, and the ordered local asset dependencies. Start remains an explicit reader action. Until the security gate passes, this is experimental, explicit opt-in only. |

Standalone rendering MUST NOT resolve `source` in any mode, even when a host
supplies workspace configuration. In `off`, source declarations stay inert
escaped code: do not parse them, emit diagnostics, read source files, inspect
the source cache, or fetch repositories. In `static` and `interactive`, a
parseable `k8s-cluster` mapping containing the `source` key (including a null
value) MUST receive `source-not-supported` without any resolution or fetching.
Authors must use `fixture` or admitted inline fixture documents instead.
This intentionally differs from the site hook's build-time source support.

All `k8s-*` fences MUST receive the same code-block chrome policy: bypass
Chroma and `.code-block` headers/copy controls, including unsupported future
`k8s-*` names. In `off`, they remain plain escaped `<pre><code
class="language-k8s-NAME">` blocks; otherwise recognized fences become lab
markup without an enclosing code-block header. This intentionally normalizes
the current inconsistent wrappers, without enabling labs for existing hosts.
Unknown `k8s-*` names in an enabled mode MUST be diagnosed, not upgraded into
unvalidated components.

Static rendering MUST NOT run the engine at render time. Recorded outcomes
MUST be labeled as recorded, and diagram relationships derived from fixture
configuration MUST NOT be presented as live observations. Lab fallback tables
or YAML MUST NOT accidentally trigger sortable-table or code-chrome scripts.
This script-free guarantee concerns the lab output; unrelated authored
features retain their own asset requirements. Static styling MAY use
`article.css` but MUST remain readable if styles are removed.

The result remains schema v1. Once a runtime supports an enabled lab mode,
capabilities MUST add `kubernetes_labs` to `options` and `features` and expose
an additive `kubernetes_labs_modes` array. List only implemented modes, in
`off`, `static`, `interactive` order; full support yields
`["off", "static", "interactive"]`. An off-only runtime MUST NOT advertise
lab support. No runtime may advertise a mode before it is implemented.
A runtime without lab support rejects a `kubernetes_labs` option as an unknown
field, including `"off"`; hosts MUST read `kubernetes_labs_modes` from
capabilities before sending the option, and omit it when the runtime does not
advertise lab support.
Results MUST include boolean `features.kubernetes_labs` (valid lab output in
either enabled mode) and `features.kubernetes_labs_error` (lab diagnostics).
Both are false when off or when no lab fences occur. Static output emits no
engine, article script, or license resource dependency.

### Fence diagnostics and atomicity

In enabled modes, standalone rendering MUST preserve surrounding Markdown on
fence errors. Validate the entire scope's fence group before emitting any live
component.
Every fence whose language starts with `k8s-` in a scope belongs to that
scope's lab group, including one whose name is unsupported; an unsupported
name fails the group with `unsupported-fence` and counts toward fence
ordinals like any other lab fence.
If any fence fails, replace **every** lab fence in that scope, including
definitions and otherwise valid fences, with exactly one bounded inline
diagnostic at that fence's original position. A failing fence receives its
specific code; an otherwise valid fence receives `lab-group-rejected`, with
fixed text explaining that another fence invalidated the group. Emit no
static lab diagram, live component, or lab asset for the failed group. Set
`features.kubernetes_labs_error=true` and `features.kubernetes_labs=false`,
and keep the render itself successful. Do not publish a valid-looking partial
lab or echo the rejected source as a fallback code block. Non-lab rendering
failures and invalid option values remain render errors.

The diagnostic shape is `<section class="k8s-diagnostic" role="note"
data-k8s-diagnostic="CODE" data-k8s-fence="N"><p>SAFE MESSAGE</p></section>`,
where `N` is the one-based lab fence ordinal, not an authored identifier.
The following code list is closed. When a fence has multiple applicable
failures, use the first applicable row; source-key detection requires a
parseable YAML mapping, otherwise use `invalid-manifest`.

| Code | Meaning |
| --- | --- |
| `limit-exceeded` | Fence input exceeds its byte limit, or this definition exceeds the scope's cluster limit. |
| `unsupported-fence` | The `k8s-*` language is not a supported lab fence name. |
| `source-not-supported` | A parsed cluster mapping declares the build-only `source` key. |
| `unsupported-kind` | An unsupported resource kind or fixture is requested. |
| `invalid-action` | An unsupported operation or an operation incompatible with its fixture. |
| `unresolved-reference` | A named cluster reference has no valid definition. |
| `invalid-manifest` | Invalid YAML, other schema errors, invalid names, duplicate definitions, or incompatible fixture/reference roles not classified above. |
| `lab-group-rejected` | This fence is valid but another fence invalidated its scope's group. |

Messages MUST use fixed safe text, a safe location and corrective action;
never include rejected keys, values, YAML decoder excerpts, paths,
credentials, or raw engine errors. Escape all
text for HTML. No new diagnostic result object is required in schema v1.
The site hook MUST retain its fail-the-build policy rather than adopting
standalone partial-document success.

### Asset delivery and engine resolution

Both linked and self-contained inline delivery MUST be supported.
Lab asset IDs are stable and independent of the host's route prefix:

| ID | Linked kind / placement | Purpose |
| --- | --- | --- |
| `assets/kubernetes-lab/article.css` | `style` / `head` | Component and fallback styling |
| `assets/kubernetes-lab/article.mjs` | `script`, `module: true` / `body_end` | Component registration and lifecycle |
| `assets/kubernetes-lab/engine.mjs` | `resource` / `body_end` | Lazy engine module; no generated tag in linked mode |
| `assets/kubernetes-lab/LICENSES.txt` | `resource` / `body_end` | Redistributable notices; never an executable tag |

In linked mode every URL MUST resolve under `asset_base` plus the exact asset
ID, using `/markata-assets` when the base is omitted. Serve the engine next to
the article module, with a JavaScript module MIME type. Return content for
hosts that serve/cache assets; `OmitAssetContent` MAY omit bundled bytes only
when the host can supply the same native-exported assets. Python's reusable
asset export, the native workbench's served `appearance.Assets`, and the WASM
build export MUST include these IDs from the lab filesystem, not assume
they live in the theme filesystem. A linked render MUST NOT preload or import
the engine before Start.

In inline mode, the engine entry MUST instead be `kind: script`,
`module: true`, `placement: body_end`, before the inline article module.
Its self-contained module content MUST register
`globalThis.markataKubernetesEngine = { version: 1, openLab }` with the
adapter's `openLab` export, without relative imports or a network request.
This is the same delivery principle as the Mermaid global substitution,
not an instruction to put
authored scripts into the fragment. The full `LICENSES.txt` text MUST appear
as leading JavaScript line comments in the inline engine's `content`, prefixing
each notice line with `// `. Inline results MUST omit the `LICENSES.txt`
resource entry, not rely on a non-rendered resource to carry document notices.
The reusable asset exports MUST still contain `LICENSES.txt` for linked
redistribution. Do not duplicate the engine as a second resource body in that
result. Resource entries themselves never generate tags; engine promotion to
a module script is specific to inline mode.
`OmitAssetContent` takes precedence over inline delivery and requires linked
assets instead; it MUST NOT produce an empty inline engine.

Engine resolution on Start MUST use, in order:

1. A compatible `globalThis.markataKubernetesEngine` (`version: 1` and a callable `openLab`).
2. `new URL("./engine.mjs", import.meta.url)` relative to the linked article module, never the document URL or an HTML attribute.

Resolve once and share the import promise, not cluster instances. An invalid
global or a failed relative import MUST produce a safe visible initialization
error, not silently try another network origin. Inline delivery MUST satisfy
the first branch. The runtime MUST NOT read `data-engine-url` or any other
authored-HTML URL override. Hosts serving the engine elsewhere MUST supply
the inline global rather than redirect module resolution through markup.
Hosts MUST NOT derive engine URLs from fence input.

### Host contract: markup, scripts, and CSP

Each enabled render containing lab fences MUST emit one outer
`<div data-markata-k8s-scope>` around its fragment. Scope identity is the
DOM element, not the attribute value. A host inserting several documents MUST
preserve a separate root for each and MUST NOT nest scope roots. No `<article>`
wrapper or page-navigation event is required for correctness.

In site builds, `post.html` and every built-in layout template (`docs`,
`blog`, `landing` and `bare`, in both template trees) are hosts. Each marks
its content container as the scope root and loads `article.css` and
`article.mjs` only when the post sets `has_kubernetes_lab`.

Hosts sanitizing interactive renderer output MUST preserve this contract:

| Surface | Elements / attributes |
| --- | --- |
| Components | `markata-k8s-view`, `markata-k8s-topology`, `markata-k8s-action`, `markata-k8s-readiness`, `markata-k8s-workspace`, `markata-k8s-scene`, `markata-k8s-job`, `markata-k8s-cronjob`, `markata-k8s-volume`. YAML and kubectl fences use workspace components with `data-part="editor"` / `"terminal"`; map/all use `"map"` / `"all"`. Reserve `markata-k8s-traffic` with `data-cluster` / `data-fixture` for the planned `k8s-traffic` fence; this reservation does not advertise traffic support at the reference commit. Preserving a component is not a claim that every renderer adapter supports its fence; unsupported adapters retain their diagnostic behavior. |
| Component configuration | `data-cluster`, `data-fixture`, `data-operation`; readiness uses `data-baseline`, `data-probe`; workspace uses `data-part`; scene uses `data-moment`, `data-baseline`. Job uses `data-outcome`, `data-completions`, `data-parallelism`, `data-backoff-limit`. CronJob uses `data-schedule`, `data-suspend`, `data-deadline`, `data-missed`, `data-runs`, `data-success-history`, `data-failure-history`, `data-outcome`. Preserve `data-markata-k8s-scope` only on the one outer root, not child components or URL-override attributes. Definitions are resolved by Go, not embedded as raw YAML/JSON configuration scripts. |
| Fallback and hydrated content | `div`, `figure`, `figcaption`, `section`, `header`, `article`, `details`, `summary`, `dl`, `dt`, `dd`, `ol`, `ul`, `li`, `table`, `caption`, `thead`, `tbody`, `tr`, `th`, `td`, `output`, `textarea`, `input` (text only), `button`, `pre`, `code`, `label`, `small`, `strong`, `span`, `p`, `h3`, `h4` |
| Runtime and accessibility attributes | Renderer-owned state/configuration/control/observation `data-*` attributes, never URL overrides; `aria-*`, `role`, `tabindex`, `hidden`, `inert`, `disabled`, `open`, `class`, `id`, `type`, `for`, `value`, `rows`, `cols`, `readonly`, `spellcheck`, `scope`, `colspan`. Preserve text and labels; do not allow authored event-handler attributes. |
| Volume scene additions | `markata-k8s-volume` uses existing `data-cluster`, `data-fixture`, `data-moment`; its existing semantic `figure`, `div`, `figcaption`, `h3`, `p`, `output`, `span`, `details`, `summary`, `ol`, `li`, `pre`, `code`, `strong`, and upgraded `button` elements introduce no nested root. Preserve `data-volume-cards`, `data-volume-evidence`, `data-volume-history`, runtime `data-volume-key`, `data-volume-sequence`, `data-phase`, and existing `data-control`, `data-operation`, `data-reason`, `aria-label`, `aria-describedby`, `aria-disabled`, `aria-live`, `role`, `tabindex`, `hidden`, `disabled`, `open`, `class`, `id`, `type`. No authored seed, URL, event-handler or raw configuration attributes. |

Sanitizers MUST NOT preserve `data-engine-url` as a supported lab attribute,
even when they otherwise allow renderer-owned `data-*` markers.

Static mode MUST use only the following lab markup, which is a separate
sanitizer contract from the interactive table:

| Surface | Elements / attributes |
| --- | --- |
| Root and fallback blocks | One outer `div[data-markata-k8s-scope]`; each visible non-definition fence becomes `figure.k8s-static` with `figcaption`, optional `section`, and read-only content. Cluster definitions emit no visible block. |
| Read-only content | `div`, `p`, `strong`, `small`, `span`, `h3`, `h4`, `dl`, `dt`, `dd`, `ol`, `ul`, `li`, `table`, `caption`, `thead`, `tbody`, `tr`, `th`, `td`, `pre`, `code`, `details`, `summary` |
| Attributes | `class`, `id`, `role`, `aria-label`, `aria-labelledby`, `aria-describedby`, `aria-hidden`, `open`, `scope`, `colspan`, and the root's `data-markata-k8s-scope`. Diagnostics additionally allow `section.k8s-diagnostic[role="note"]`, `data-k8s-diagnostic`, and `data-k8s-fence`. |

Static output MUST NOT contain custom elements, `data-control`, operation or
fixture attributes, URL-override attributes, event handlers, `script`, `style`,
`button`, `input`, `textarea`, or `output` elements. The optional stylesheet is
an asset, not a style block in the fragment. Recorded evidence and fixture
relationships MUST remain labeled in readable text after sanitization.

`span[data-control]` placeholders become buttons only at hydration. Fallback
copy MUST say "Interactive lab unavailable in this view", not assume
JavaScript is disabled. A host that strips custom elements, cannot execute
modules, or prohibits controls MUST request `static` rather than flatten a
live component and imply it is functional.

Renderer-generated executable scripts belong only in `body_end_html` and
the asset manifest, never in `html`. Lab scripts use `type="module"`;
there are no lab classic scripts or authored script execution. A host MUST
install dependencies in manifest order and deduplicate by ID and content
version. Assigning `innerHTML` alone does not execute script tags; hosts must
load the declared modules explicitly. Every registration MUST use
`customElements.get(name)` before `customElements.define(name, ...)`.
Repeated inline initialization MUST reuse one versioned
`globalThis.markataKubernetesLabs` registry, not create isolated registries
whose classes and stores disagree. Conflicting runtime versions MUST be
reported rather than silently overwrite the registry.

Linked delivery needs `script-src` permission for the local article and
engine module URLs and `style-src` permission for the stylesheet; a same-origin
host can use `'self'`. Inline delivery needs a matching nonce or hash for
each inline module and style block; hosts may attach nonces to generated tags.
For every inline script or style emitted for a lab asset, manifest `content`
MUST be byte-identical UTF-8 to the emitted tag body, including notices and
newlines. This rule does not change how other bundled assets, such as Mermaid
or Chart.js, are emitted today.
Apply context-safe escaping (including any `</script` or `</style` rewriting)
before assigning `content`; tag generation MUST NOT rewrite it afterward.
Hosts compute CSP hashes from that exact content after JSON decoding, not
from JSON-escaped transport bytes. Adding a nonce changes only tag attributes.
It MUST NOT require `'unsafe-inline'`, `'unsafe-eval'`, `blob:`, or `data:`.
The fixed simulation MUST work with `connect-src 'none'`; static module loads
are governed by `script-src`, not `connect-src`. Module CORS rules still apply
when a host chooses a different asset origin or an opaque-origin iframe.
Sandboxed interactive previews require `allow-scripts`. Do not require
COOP/COEP, storage APIs, `eval`, `Function`, a lab Worker, or lab WebAssembly.
These are lab requirements, not restrictions on the host's own Go/WASM worker.
CSP is defense in depth, not proof of the unimplemented S7 transport boundary.

`unsafe=false` MUST still allow generated labs: fences are validated renderer
output, not authored raw HTML. It MUST NOT enable raw HTML globally. Hosts
remain responsible for their output policy; the renderer is not a sanitizer.
Standalone rendering never resolves authored manifest sources, and the
reader's fixed simulation never fetches them or accepts credentials. This
does not describe the site hook, which resolves admitted local or pinned
remote sources at build time as documented above. Other authored images/links
are not audited by this contract.

### Shared state, admission, and teardown

All views with the same cluster name within one explicit scope MUST share
one store, observations, request history, mutation admission, and reset
ownership. Different roots MUST remain isolated even when names match.
Removing one view only unsubscribes that view; remounting reads current state
and never starts or replays work.

The two-cluster cap MUST apply **per scope root**, including starting,
running, and draining generations, not per host document. Existing references
to page/article budgets in this spec and the security spec mean one scope
under this contract. A comparison consumes two slots; multiple views of one
cluster consume one. Reserve a slot again immediately before construction,
including after asynchronous engine import. A failed or timed-out close
retains its slot until confirmed disposal. Replacing children of the same
root MUST NOT evade that accounting. Independent roots have independent
caps; a host MAY impose a stricter aggregate limit or choose static output.
The library does not claim a bounded total when hosts mount unlimited roots.

The public registry MUST expose `version: 1` (host API version) and
`dispose(root): Promise<void>`. Its argument MUST be an Element carrying
`data-markata-k8s-scope`, including a valid root already detached from the DOM.
Any other argument, including a non-root ancestor containing several roots,
MUST return a rejected promise with `TypeError` and cause no teardown.
The API MUST NOT recurse into descendants; hosts dispose each root explicitly.
Passing the emitted scope element MUST synchronously invalidate its generation
and detach all subscriptions before
returning the promise. It MUST cancel pending initialization and operations,
close owned adapters, and settle only after cleanup is confirmed. Repeated
calls for the same retiring generation MUST share its pending cleanup;
disposing an unused root is harmless. Reject with a safe visible cleanup
failure on timeout/error, retain draining ownership, and permit retry; do not
report a timeout as successful disposal or free its slot prematurely.
Late imports, completions, and observations MUST NOT mutate a retired root.

Hosts MUST call and handle `dispose(root)` before replacing that root's
children, or before removing it; disconnect observation is a defensive backup.
After successful disposal, new children in the retained root start a fresh,
stopped generation with no old history. If cleanup is pending/failed, new
controls MUST show that reason and remain subject to the retained slots.
No reliance on `pagehide`, a nearest `<article>`, or detachment of the root is
allowed for the replacement path. Browser exit cleanup remains a backup and
does not substitute for confirmed teardown. Editor patches MUST preserve
unchanged feature blocks and stores; changed lab definitions/references
retire the affected scope rather than silently retain an incompatible
running cluster.

### WASM and performance acceptance

The WASM worker MUST only parse/render Markdown and return HTML, feature
signals, diagnostics, and asset references. It MUST NOT start the simulation,
register DOM custom elements, or import the lab engine in the rendering worker.
The host preview document loads the article/engine modules and owns each
scope's lifecycle. Worker option changes MUST select an appropriately
configured standalone renderer, not leak mode between requests. Native
asset export MUST support content-omitting worker results. Offline hosts
MUST cache both modules and notices; blocking new network access after Start
does not make uncached linked assets available.

Asset measurements at `9ea07343` (decimal bytes; `gzip -9n`, measured per file):

| Asset | Raw bytes | Gzip bytes |
| --- | --- | --- |
| `article.css` | 36,685 | 5,645 |
| `article.mjs` | 94,306 | 19,006 |
| `engine.mjs` | 544,730 | 146,528 |

Source: `pkg/plugins/kubernetes_lab_assets/{article.css,article.mjs,engine.mjs}`.
The engine alone costs about 545 KB raw / 147 KB gzip. The three files total
675,721 raw bytes / 171,179 independently gzipped bytes, about 676 KB / 171 KB.
`LICENSES.txt` adds 16,569 raw bytes (`pkg/plugins/kubernetes_lab_assets/LICENSES.txt`),
so the redistribution set is 692,290 raw bytes. Inline documents carry the
whole engine on every render, including before activation: budget roughly
692 KB raw per document including notices, plus generated wrappers, article
markup, base theme assets, and other features. Actual combined-document gzip
size MUST be measured; the sum above is not a compressed-document guarantee.
Linked delivery initially loads about 25 KB gzip of lab CSS/article code,
with the engine deferred until Start and shared from the host's asset cache.

Provisional payload targets are at most 30 KB gzip initial lab CSS/module,
160 KB gzip lazy engine, and 720 KB raw inline lab payload including notices
and bootstrap, excluding base styles and source-dependent markup. These are
review budgets, not enforced release limits. Provisional latency targets for
an admitted two-cluster document are at most 100 ms p95 additional render time
over `off`, and 500 ms p95 edit-to-visible after the host's debounce expires,
excluding first worker startup or uncached asset transfer. Measure linked and
inline modes separately, including serialization. Record render-only,
worker-transfer, edit-to-visible, first-Start-to-ready, and disposal latency
separately on named hardware/browser versions; these targets are unmeasured
and MUST NOT be advertised as guarantees. The runtime baseline uses 30 s
startup, 15 s convergence/request, and
5 s cleanup deadlines (`tools/kubernetes-labs/runtime.mjs`); those deadlines
are not CPU or responsiveness guarantees. The S7 5 CPU-second / 96 MiB and
stricter time/disposal targets remain provisional and unmeasured, as detailed
in [KUBERNETES_LABS_SECURITY.md](KUBERNETES_LABS_SECURITY.md).

Implementation acceptance MUST compare normalized native/CLI/stdio/Python/WASM
output, both asset modes, default-off fences, static/no-script output,
raw-HTML-off labs, safe invalid-fence diagnostics, duplicate initialization,
same-named clusters in separate roots, per-root draining caps, CSP with
`connect-src 'none'`, and repeated same-root preview replacement during pending
work. Include source declarations in all modes (inert in off; safe rejection
without resolution in enabled modes), an unknown fence name, every valid
fence suppressed by a failed group, static allowlist preservation, inline
notice placement and CSP hash/content identity, non-root disposal rejection,
and authored URL-override markup that cannot redirect the engine import.
This spec-only change does not ship the option or alter site-author
workflows; user docs and bundled skill guidance belong with implementation.

## Shared request admission (#2292)

Every request control, whether it appears in `k8s-topology`, `k8s-action`, or
`k8s-readiness`, uses the same article-scoped admission predicate. The
predicate runs when a control renders and again immediately before
`ClusterStore` dispatches a request. A disabled or stale control therefore
cannot bypass current evidence.

Admission requires a started cluster with ready routing, an observed
EndpointSlice, and a complete Pod informer snapshot for the fixed workload.
The selector fixtures contain two Pods; the readiness fixture contains one.
This count check prevents the first add event from making a partial Pod list
look settled. The fixed `app=web` selector fixture is ready for a request only
when the EndpointSlice ready endpoint count equals the number of Ready Pods in
that complete snapshot. A stale count of zero or one endpoint for two Ready
Pods remains blocked until it catches up. The fixed `app=missing` selector
fixture may send when zero endpoints are observed; that request demonstrates
the connection refusal. The readiness fixture also may send with its one Pod
observed but not Ready and zero endpoints because its selector still matches
`app=web`; that is the intended probe-failure case. Unknown selectors or
unsupported state are blocked with an explicit reason.

The current admission reason is visible next to each request control and
connected through `aria-describedby`. Every cluster-scoped view shares the
request lifecycle: pending state, the latest completed attempt, and the last
successful request. These remain separate from the current selector, Pod
snapshot, and EndpointSlice evidence. Reset clears request history only after
the cluster closes successfully.
Browser regression coverage exercises missing and partial Pod evidence, stale
endpoint counts, settled matching and mismatching fixtures, a modeled unready
Pod with zero endpoints, in-progress requests, dispatch rejection, and failure,
retry, and selector reversal. It verifies that the last successful request
stays separate from the current route state. The pinned-engine readiness test
separately verifies the real probe failure and recovery behavior.

## First topology view (#2267)

`k8s-topology` is the first reusable topology component. It reads the same
article-scoped cluster store as `k8s-view` and `k8s-action`; mounting or
scrolling a view never creates or changes a cluster. Start and Send require
explicit reader activation. Send and every standalone `k8s-action` request use
the shared admission predicate in #2292. For the fixed `app=web` workload, the
EndpointSlice count must equal the Ready Pod count in the snapshot. This
includes the incident cluster after selector repair and prevents a transient
request during endpoint convergence. A selector that does not match the
workload may report zero endpoints; Send remains available after the Pod and
EndpointSlice snapshots arrive so readers can observe the resulting request
failure. A readiness fixture with no Ready Pods and zero endpoints may also
send to demonstrate probe failure.

The view renders only values exposed by the adapter:

- Service selector and EndpointSlice observation/count from `state()`.
- `nodeCount` as a count. A node heading appears only when an observed Pod
  reports that node name. The summary reports the count of node names present
  in the Pod snapshots; it does not draw unnamed or apparently empty nodes.
- Pod name, node name (or unscheduled), phase, and Ready condition from the
  frozen Pod snapshot. The snapshot is limited to Pods in `default` with
  `app=web`.
- An expected selector relationship derived from the fixed fixture rule and
  current Service selector. The component updates this explanation when the
  selector changes, including after repair. The adapter does not expose Pod
  labels to the component, so this is not presented as observed routing.
- A ready endpoint count, explicitly labelled as a count. The adapter does not
  expose EndpointSlice target references, so the view never draws a route to a
  particular Pod.
- The result of the fixed simulated NodePort request.

The fixture supplies the displayed Service and port mapping; it is identified
as fixture configuration, not discovered traffic. The view does not display
Deployment or ReplicaSet ownership, node capacity or health, pod labels,
restart counts, probes, events, logs, IP addresses, latency, historical state,
or real traffic. It does not animate requests. Those behaviors need additional
adapter fields and engine-backed tests before they can be described as live.

The static HTML keeps the title, fixture name, and operation summary readable
without JavaScript. Start and Send are plain labels until component
initialization replaces them with buttons and attaches handlers. The visible
reason says JavaScript is required. A no-JavaScript test checks this fallback
and confirms the engine is not loaded directly. When JavaScript starts the
component, controls appear below the title, followed by the live status, a
Service section, an expected selector explanation, and observed Pod lists.
Phase labels include `Waiting for routing`, `Waiting on Pods`, `No ready
endpoints`, and `Routing reported`; they describe current observations and do
not imply overall cluster health. The layout reflows to one column at 320 CSS
pixels, supports the site's light and dark color tokens, and disables optional
motion under `prefers-reduced-motion`. Status text remains visible without
color; dynamic values are inserted as text, never as HTML. Start and operation
controls stay focusable while work is in progress and use
`aria-disabled="true"` to block repeat activation. When a focused Start control
is hidden after startup, focus moves to that view's live status. Request and
selector-repair failures take precedence over success summaries and are
announced in the operation's polite live region, including when the Service
selector changed before endpoint convergence failed. A connection refusal is
reported separately from the observed EndpointSlice count.

This is a partial issue #2267 implementation. Deployment ownership, resource
filters, workload lifecycle controls, request-flow animation, rollout status,
and broader scale/deletion/rollout visualization remain out of scope until the
adapter exposes and verifies the required state. Keep #2267 open for those
capabilities.

## Readiness probe adapter fixture

Issue #2269 adds the adapter option `readinessProbe: true`. This fixture
starts one simulated HTTP Pod behind the existing NodePort Service.
The Pod probes `/readyz` on port 8080 once per second.
The simulated application returns HTTP 200 on the Service request path.

The adapter operation `setProbeFailed(boolean)` sets the probe response
to HTTP 503 for true or HTTP 200 for false. It waits up to 15 seconds
for the Pod and its EndpointSlice endpoint to report the requested readiness.
The kubelet and Service controllers determine the effect on routing.
The Pod UID and container restart count stay the same across probe transitions.
The fixture rejects selector changes, scaling, and Pod replacement.
To reset, close the lab and open a new instance of the fixture.
The fixed article renderer exposes this fixture only through the
`k8s-readiness` component described below.

For this fixture, `state()` includes `probeResponseStatus` and `lastRequest`.
The probe status is fixture input. The request result comes from the most
recent completed NodePort request and starts as null. Both the state and
the captured result are frozen. The Pod snapshot reports the UID, Ready
condition, and container restart count from the Pod informer. The state
reports the ready endpoint count from the EndpointSlice informer.

Default readiness instances use different engine seeds. If callers supply
explicit seeds, use different seeds for independent lanes. Compare a Pod
UID across transitions only inside its own cluster.

### Two-Pod readiness fixture and per-Pod probes (#2306)

These additions are backward compatible. Callers that pass only
`readinessProbe: true` keep one Pod and the all-Pods probe behavior.

- `readinessReplicas` accepts `1` (default) or `2`, only with
  `readinessProbe: true`. Other values, and use without `readinessProbe`, are
  rejected before construction. `readinessProbe` with `replicas` stays
  rejected. With `2`, the fixture is the same Deployment and Service with
  `replicas: 2` and `initialDelaySeconds: 3` on the readiness probe, so the
  Running but not Ready interval lasts about three seconds. The article
  renderer calls it `readiness-pair`.
- `setProbeFailed(failed, podName)` takes an optional Pod name. Without one,
  every Pod's readiness response changes, as before. With one, only that
  observed fixed-workload Pod's `/readyz` response changes; a name that is not
  observed is rejected. Each container learns its Pod from the sandbox
  metadata that the engine passes to the image, not from addresses. The wait
  covers that Pod only: Running, the requested Ready value, and a matching
  EndpointSlice endpoint condition, under one convergence deadline.
- `state()` for readiness fixtures adds `failingProbePods`, a sorted, frozen
  list of Pod names with a per-Pod failure. `probeResponseStatus` reports 503
  when any Pod's readiness response is failing.
- `subscribeProbeResults(listener)` delivers one frozen
  `{ pod: { uid, name }, status, code }` record for each kubelet `/readyz`
  response. The Pod is read from the response chain and must match the Pod
  informer by UID and name; other responses are not delivered. The method
  returns an unsubscribe function. Close clears all listeners. For
  non-readiness fixtures it returns a no-op unsubscribe.
- `nodeNames()` returns the cluster's simulated node names as a sorted,
  frozen list.

## Readiness article component (#2269)

The optional `k8s-readiness` fence accepts `baseline`, `probe`, and optional
plain-text `title`. It resolves both names to separate `readiness-probe`
fixture definitions. The component presents one healthy reference lane and
one probe-control lane. Each lane starts only after an explicit click. The
probe lane can fail or restore its HTTP readiness response; both lanes can
send the same fixed simulated GET request independently. The buttons do not
dispatch a synchronized pair. Each lane shows the configured probe response
as an input, then the observed Ready condition, EndpointSlice count, latest
request, and restart count above collapsed Pod details. The comparison status
and each lane heading name the current Ready or Not Ready state; the comparison
summary includes the observed configured probe response and endpoint count so
it remains accurate after recovery.
The comparison header explains that each lane starts independently, and that
the same request is sent separately from each lane. Give the lanes distinct
role labels and clear boundaries without adding nested dashboard cards. Align
the Pod Ready, EndpointSlice, latest request, and restart rows across lanes.
Keep Start, probe, and Send actions in corresponding rows; the unchanged lane
uses a short explanation in the probe-action slot. At mobile widths, stack the
lanes in reading order and keep each control reason beside the control it
describes. Keep the action matching the configured response visible before
startup and while observations settle, with an unavailable reason; show Fail
while the response is HTTP 200 and Restore while it is HTTP 503. Keep the
active control visible during its operation so keyboard focus is preserved;
transfer focus to the lane status only if the settled state hides that control.
Reserve the shared Reset experiment slot before startup, but keep it visually
hidden and inert until at least one cluster has started. When available, keep
any unavailable reason inside the shared reset group. The polite lane status
remains available to assistive technology without repeating the visible metric
summary. Identify observed Pod and EndpointSlice fields in the lane summaries
and use "Not observed" before a snapshot exists. Keep the Ready lane status at
4.5:1 text contrast in light themes, and retain each lane's state border on
mobile.
A reset closes both clusters and clears their observations. Starting again
opens new instances after both closes succeed. Reset also clears errors and
history from a lane whose earlier startup failed and released its adapter.
Reset progress and failure
belong to the article so repeated or remounted controls share them. If either
close fails, retain that adapter and report a cleanup failure on its lane.
Keep both lanes unavailable for other actions until the reader retries Reset
experiment successfully or reloads the page. A retry closes only adapters
still owned by the article. A cluster pending cleanup does not present its
prior Pod or routing observations as current state. If startup fails after
snapshots arrive, discard those observations and the initial UID before
retrying. Repeated readiness fences may reuse the same two clusters only in
the same baseline/probe roles. The renderer rejects swapped roles because
these controls mutate shared article state. Scrolling or remounting a view
does not trigger a lab action.

The component reports only the adapter's captured evidence: Pod name and
phase, full UID, restart count, fixture probe response status, Pod Ready
condition, EndpointSlice ready endpoint count, and the last simulated request
result. Keep the full UID readable and wrapping so the lesson can compare the
same Pod before and after the probe change. Keeping Pod phase separate from
Ready makes the running-but-not-ready state visible. The UID comparison is
scoped to one lane. It does not claim that the independent Pods share identity.
A request refusal and endpoint count are reported separately. The probe
control waits for Pod and EndpointSlice convergence before announcing a settled
result. Restart count is reported from the Pod informer; it is not inferred
from probe status. Temporarily unavailable controls remain keyboard-focusable
with `aria-disabled`, keep at least 4.5:1 label contrast, and must have a
visible solid-border disabled treatment distinct from available controls in
light and dark themes. Each unavailable action has its own visible reason that
names the action beside the control and an `aria-describedby` reference to that
reason. An
attempt to activate an unavailable action has no effect while its explanation
remains visible. In forced-colors mode, disabled and available actions use
distinct dashed and solid borders. The request result spells out
`ECONNREFUSED` as "Connection refused" while retaining the engine error code.
All views of a cluster share separate pending, latest-completed-attempt, and
last-success values. A thrown request is shown as the latest failed attempt
without replacing the engine's previous request snapshot or last success.
Request failures remain separate from observed workload readiness. If a
transport error leaves the cluster open, keep its Pod and EndpointSlice
observations. If a request timeout closes the cluster, clear its current
workload observations and retain the failed attempt and last success as
request history. If cleanup fails or times out, show incomplete cleanup on
that lane and preserve the primary request error. A later success clears the
cleanup error. Reset clears the request history. A failed close retains the
cluster handle for retry.
When a lane's observed Pod UID remains the same as its initial UID, the view
states this visibly; it must not rely on a tooltip to explain continuity.

The existing `k8s-view` may reference a readiness fixture. In that case it
shows the same captured Pod, probe, endpoint, and request fields as a compact
read-only view. All placements of one cluster name share the article-scoped
store; mounting another view never starts a cluster or replays an action.

Without JavaScript, the article retains its explanatory copy and a table of
the tested 200 → 503 → 200 fixture sequence, labelled as recorded evidence.
Static output does not contain functional-looking controls. Feed output stays
readable text. The article bundle is loaded only on pages with a live lab.
This implementation does not expose author-supplied probes or manifests and
does not claim liveness behavior, restart behavior, rollout behavior,
production telemetry, real traffic, or real-cluster access. Editor preview,
mobile, keyboard, accessibility, and security acceptance remain part of the
experimental release gate in #2274.

## Workspace component (#2270/#2301)

The `k8s-workspace` fence must reference an article-scoped cluster whose
definition uses `selector-match`; its own `fixture` field must also be
`selector-match`. Validate the referenced definition as well as the fence
field, so the fixed matching YAML and initial workspace state cannot be paired
with a mismatching or readiness fixture. The adapter exposes frozen real
informer snapshots through `resourceSnapshot(kind)` and
`subscribeResourceChanges(listener)`. Workspace
integration must use this contract and typed adapter operations, never a
second simulated resource store.

The admitted edit surface is limited to a fixed two-document YAML stream: a
Deployment named `web` and a Service named `web`. Accept the canonical block
form and the original compact flow-map form for these exact documents. Blank
lines and YAML comments may appear between or after admitted entries. Only
Deployment
`spec.replicas` (1–5) and Service `spec.selector.app` (`web` or `missing`) may
change. Replica values must use unsigned base-10 digits only; fractions,
exponents, signs, separators, and alternate numeric notation are rejected. The
block form requires two-space indentation increments and key order;
tabs are rejected. Extra fields, documents, aliases, tags, and unsupported
syntax remain rejected; this is a narrow admission parser, not general YAML
support. Original YAML, edited YAML, last applied configuration, desired
configuration, and observed engine state are separate values. Apply acceptance
records intent only; the workspace is settled only after the observed
Deployment reports the desired ready replica count, every desired Pod reports
Ready, and the Service selector and EndpointSlice state match the desired
configuration. Request admission follows current observed state, not the last
command or Apply result.

Lead the map fence with a compact resource map built from actual snapshots:
Deployment → ReplicaSet → Pod cards, then Service → observed EndpointSlice
endpoints and request result. Place observed-Pod deletion with its Pod card
and the bounded simulated request with the Service. Use one concise status
line for draft, submitted, and last-applied values; do not repeat equal
configurations. Keep Original YAML collapsed initially beside the YAML editor
and resource/command details in disclosures. In the combined `part: all` view,
place the simulated kubectl transcript after the editor and before Original
YAML. In composed articles, place map, editor, terminal, topology, and actions
independently while preserving article-scoped sharing. The `part: map` view
must not show editor or terminal controls, their workflow rail, or an editor
input-envelope caption. Keep input labels visually subordinate to the section
heading. Show the horizontal scroll hint only when command output overflows its
viewport, and recalculate it when the viewport changes. Keep editor status
about draft and Apply state; keep map status about observed resources. After
reset, every placement returns to its stopped baseline and clears results and
command output from the closed cluster.

The command view is a fixed simulated subset and reads the same observed
resource snapshots. Its read-only grammar is `kubectl get pods|deployments|
replicasets|services|endpointslices`, with optional `-o yaml` or `-o json`, and
`kubectl describe pod NAME`. Table output and serialized resource objects must
use observed fields only; do not synthesize age, event history, cluster
telemetry, or values absent from the snapshots. The YAML/JSON list envelope is
formatting around the observed items, not a claim that a Kubernetes API server
returned that list object. Unsupported verbs, resources, flags, and malformed
commands require explicit diagnostics. This is not the kubectl binary. The
Pod list output uses compact NAME, READY, and STATUS columns so the primary
result stays readable on narrow screens. `kubectl describe pod NAME` includes
the observed node and UID for detailed inspection. The
article sequence applies replicas 2→3, runs `kubectl get pods`, deletes an
observed Pod and waits for a replacement UID, applies a selector mismatch and
observes zero endpoints and request refusal, repairs the selector, verifies
HTTP 200, then resets the same store. The article places the resource map,
YAML editor, simulated terminal, topology, and request action independently;
all resolve the same article store. Requests are unavailable while Apply,
observed Pod deletion, or another store mutation is in progress. Once a
mutation settles, admission checks the latest observed Deployment replica
count, complete Pod snapshot, current Service selector, EndpointSlice snapshot,
ready endpoint count, and adapter routing state against the current applied
configuration. A prior observation or non-empty snapshot alone cannot enable a
request. This prevents requests from using stale routing during reconciliation.
Other operations remain serialized. When a focused Pod-delete control is replaced during rendering,
move focus to the workspace's live status and keep it there through replacement
observation. The static fallback contains prose and YAML descriptions but no
inactive controls.
Its JavaScript-required diagnostics remain in the no-JavaScript HTML. After
hydration, every workspace placement replaces that copy with a status derived
from the shared cluster's current observations, applied config, and latest
request result.
`k8s-yaml` and `k8s-kubectl` are independently placeable. They resolve the same
article-scoped store as the named `k8s-workspace`, `k8s-topology`, and
`k8s-action` fences. A page may use the combined `k8s-workspace` compatibility
view or compose its map, YAML editor, and simulated terminal in separate
positions. Each separate fence still carries the fixed fixture identifier and
cannot select an arbitrary cluster fixture.

## Self-healing Pod article (#2303)

The self-healing article composes two independent `selector-match` clusters:
the experiment uses `k8s-workspace part: map`, and the read-only reference uses
`k8s-topology`. The map's observed-Pod Delete control invokes the typed
`deletePod(name)` operation. Report deletion only after the old Pod UID is
absent from informer snapshots, and replacement only after an observed Pod
snapshot has a different UID. The reference cluster must receive no mutation;
its original observed Pod UID remains unchanged. This demonstrates a new Pod,
not a container restart. Do not infer traffic continuity, desired replica
counts, owner references, or request outcomes. Static output retains the
rendered disabled Start and Reset labels and JavaScript-required explanation;
these are not functional controls. Reset in the workspace map closes only its
named experiment cluster and returns it to the stopped baseline. Reloading the
page closes and resets both article clusters, including the read-only
reference.

## Bounded request traffic transcript (#2304/#2267/#2298)

The `k8s-traffic` fence requires a `cluster` name that is also referenced by a
start-capable `k8s-view`, `k8s-topology`, `k8s-workspace`, or `k8s-readiness` component. It uses
the same article-scoped cluster store and request-admission predicate as every
other request control. A single request appends one newly completed attempt.
The six-request action sends requests sequentially, awaiting each result before
dispatching the next, and stops when the store closes, the article resets, the
request fails, or an attempt produces no new result. It never uses an admission
bypass. The history is capped at six rows; a new batch starts a new transcript
and reset clears it.

Each row retains the attempt's result and response `servedBy` evidence. Display
an answering Pod only when both UID and name from that evidence match an
observed Pod snapshot. If either value is absent or the match is ambiguous or
stale, display unknown rather than guessing from EndpointSlice membership.
Errors are retained as outcomes, do not erase the last success, and permit a
later retry. Reset closes the article's clusters and clears their transcript.
The static fallback contains only labeled, non-live examples and no active
controls. The article must not claim round-robin behavior, percentages,
latency, production telemetry, or a real traffic path.

## Motion scenes (#2306)

Status: prototype. The `k8s-scene` fence renders one focused, animated
experiment for the prose-first readiness essay. It accepts `cluster`,
`moment`, optional plain-text `title`, and, only for `moment: compare`, a
`baseline` cluster. Unknown fields are rejected. Every scene cluster must use
the `readiness-pair` fixture, and `readiness-pair` clusters may be referenced
only by `k8s-scene` fences. A scene cluster cannot also be a `k8s-readiness`
lane. Scenes for one cluster share its article-scoped store.

| Moment | Question | Reader controls |
| --- | --- | --- |
| `lifecycle` | What happens between Running and Ready? | Start, Start over |
| `traffic` | Which Pod answers each request? | Start, Send/Pause traffic, Start over |
| `probe` | What happens to traffic when one probe fails? | Start, Send/Pause traffic, Fail/Restore probe on each Pod, Scrub recording, Start over |
| `compare` | Same traffic, two clusters: what changes? | Start both, Send/Pause the same traffic to both, Fail/Restore Pod B's probe (right), Start over |
| `node-loss` | Where do new Pods land when a node is lost? | Start, Send/Pause traffic, Take node-2/node-3 down, Restore lost node, Start over |

Each scene shows an excerpt of the adapter fixture beside the stage: the
Deployment's replica count and probe, the Service selector and ports, the
container's `readinessProbe` block, or (compare) the replica count and probe.
A **Full manifest** disclosure shows the whole document. Tests check that each
excerpt is an exact subset of its manifest and each manifest equals the
fixture. The YAML pane is a drawer the reader can close. The build writes the readiness
fixtures to `kubernetes_lab_fixtures.json` for this comparison only; inline
`k8s-cluster` manifests still match only the selector fixtures.

### Evidence rules

- **Observations.** The store records each distinct tuple of observed Pods
  (name, UID, phase, Ready, node, restart count), the current EndpointSlice
  ready count, and the ready endpoint `targetRef` UIDs, with time since Start.
  Each probe input change is recorded as an input, with its Pod, not as an
  observation. At most 64 entries are kept per generation; older entries are
  counted as omitted.
- **Identity.** Pods are labelled A and B, in order of first observation
  (by name within one observation), and keep that label for the cluster
  generation. Each label has one hue, used for the badge, card edge, wire,
  chart row, packet trail, and tally. Generated names appear only in the card
  title and the evidence ledger.
- **Topology.** Node lanes are the names from `nodeNames()`. A Pod card moves
  from the unscheduled lane into a node lane only after its `spec.nodeName`
  is observed, and only into the lane with that name. A node without Pods
  collapses to a one-line marker; the unscheduled lane shows only while a
  Pod waits there.
- **Not Ready timer.** A Pod that is Running without Ready shows how long it
  has been in that state, from the observation time of the first such sample
  in the current run.
- **Pacing.** The lifecycle scene steps through recorded observations in
  order. It holds each visible change (node, phase, Ready, endpoint count) for
  at least 480 ms while motion is allowed and the scene is visible; changes a
  reader cannot see do not consume a hold. Route scenes show each observation
  300 ms after it arrives. Neither shows a step before its observation.
  Reduced motion, or an offscreen scene, shows the latest observation.
- **Probe pulses.** Each kubelet result from `subscribeProbeResults` travels
  from that node's kubelet marker to the Pod's Ready lamp. It lands 300 ms
  after it was observed, so it lands before the Ready change it caused is
  shown. It is green for HTTP 200 and red otherwise. At most 48 results are
  kept per generation. No pulse is drawn from a timer. Anchors are measured on
  every drawn frame, so a pulse lands on the lamp even while a card glides or
  the lamp text changes width.
- **Endpoints.** Each solid Service-to-Pod wire is drawn only while the shown
  EndpointSlice lists that Pod's UID as ready, and it draws on or retracts
  from the shown change. A dashed line means the observed Service selector
  matches that Pod's observed labels. Wires are a pure function of view time.
- **Requests.** Each packet is one adapter request. Its travel is presentational
  pacing of a recorded result. A packet holds at the Service until its result
  is known. It continues to a Pod only when `servedBy` matches an observed Pod
  UID. It stops at the Service as **Pod unknown** for an unattributed answer,
  and drops below the Service when refused. A landing bows that Pod's wire
  briefly.
- **Reveal at landing.** A result is shown only when its packet lands: at the
  Pod for an attributed answer, at the Service otherwise. Chart ticks fill in,
  tallies count, and the last-served mark move at that time, never before.
  With reduced motion, results show when they resolve, and the last-served
  Pod keeps a highlighted card and a thick wire.
- **Chart.** The tape gives each observed Pod a 24 px row, plus a refused row.
  Each request sits at its dispatch time. Labelled markers sit in a band above
  the rows: probe inputs, Ready changes, and endpoint counts after traffic
  began. Compare draws both clusters on one shared chart, with markers from
  the right cluster.
- **Compare.** Both lanes start their streams in the same tick and use the
  same interval, so the two tapes share a schedule. The tally counts only
  results recorded in the current stream.
- **Scrub recording.** Scrubbing freezes view time and renders the
  stage, tape, readouts, and packets from recorded evidence at the scrubbed
  time. The slider covers only evidence still retained. The engine and any
  traffic keep running, and the status says so. Back to live resumes the
  clock. Start over returns the view to live.
- **Scrub fidelity.** Everything shown at a view time comes from the
  recording at that time. That includes Pod state, lamps, the probe input
  (each recorded input keeps the state before and after it), wires, the
  endpoint count, the stream in progress for tallies, chart ticks, and the
  **Observed evidence** ledger. The ledger lists an entry only once the stage
  has shown it. A request outcome appears when its packet lands and is
  stamped with the engine time the result was returned.
- **Scrub range.** The histories are bounded: timeline, request records,
  probe results, and traffic stream starts. Once any of them has evicted
  entries, the scrub range starts at that history's oldest kept entry. A
  scrubbed view never falls back to live state.

### Bounded traffic and the scene admission exception

Send traffic starts a stream of sequential adapter requests, one at a time,
at least 350 ms apart. A stream stops after 40 requests; a cluster generation
stops at 240 traffic requests. At most 64 request records are kept. Pause
stops dispatching new requests; it does not pause the engine clock. Each
record keeps the endpoint count, the Ready Pod UIDs, and the failing probe
Pods observed at dispatch.

Scene traffic uses the strict request admission predicate (#2292) with one
specified, owner-approved exception. While a readiness change is in progress
(`fail-readiness` or `restore-readiness` is the active store operation), a
scene may still dispatch: at most one scene request in flight, at least 350 ms
after the previous dispatch, and only with a started, converged cluster and
current adapter routing state. This shows the real window in which a failing
Pod has not yet left the EndpointSlice. Requests sent this way are marked
`exception: true`, and the ledger labels them "during a readiness change".
The exception never covers start, reset, selector, or other operations, and
never applies to non-scene components. Single requests and `k8s-traffic`
transcripts stay blocked with `traffic-running` while a scene stream runs, and
with `busy` during any operation. While strict admission is temporarily
blocked (for example, by convergence), the stream waits for the next tick.
After 15 s blocked, it stops. Each readiness change's in-progress interval is
recorded so tests can verify that every exception request falls inside one.

### Lifecycle, accessibility, and fallback

Mounting or scrolling never starts a cluster. The engine loads on explicit
Start. Start over closes only the clusters that scene uses, clears their
evidence and traffic, and starts new generations; other clusters keep running.
Animation frames run only while the scene is visible, the view is live, and
something moves. With `prefers-reduced-motion: reduce`, packets and pulses do
not travel, wires change without drawing, and the tape advances only when
evidence arrives.

Pod cards, the Service's endpoint count, tallies, a polite status caption
under each heading, and the collapsed **Observed evidence** ledger carry the
same evidence as the canvas. Stage text is at least 12 px. State text keeps at
least 4.5:1 contrast on the scene surface in both themes, and Ready and Not
Ready are solid fills with dark text.
The canvas is hidden from assistive technology. Per-Pod probe buttons name
their Pod. The scrubber is a native range input with a text value. Buttons
keep focus within the scene when a control hides. Without JavaScript, the
scene keeps its diagram, YAML, and a recorded sequence list, and hides its
controls and chart. On article pages the scene removes the fenced-code frame
around it and stays inside the prose column.
