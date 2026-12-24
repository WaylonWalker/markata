# Kubernetes Lab Fences (Experimental)

Use this topic only when a post asks for the experimental, site-only
Kubernetes teaching labs (`k8s-*` fences). These fences are fixed-fixture
simulations, not a real cluster or `kubectl`. For ordinary diagrams or
architecture explainers, use `topics/visual-authoring.md` instead.

For application-level persistence, the experimental site-only `k8s-volume`
fence takes a unique `name`, `moment: binding|persistence|fencing`, and optional
`title`. Keep one question per scene and one flat article scope; three declared
views still share two live engine slots, including finished/draining engines.
Use actual Pod image-run sequence/SHA-256 evidence for byte survival, not a
Bound claim or create acknowledgement. This is a Markata in-memory teaching
store, not native PVC/PV/StorageClass or filesystem mounts. Capacity limits
UTF-8 bytes; Retain lasts within the generation, not reload/Reset. A recreated
claim has a new identity and cannot recover old bytes without explicit compatible
rebind. The single-attached-Pod rule is stricter than real ReadWriteOnce's
same-node sharing. No authored workload data, images, paths or commands.
Reset awaits teardown; hosts dispose only the exact outer scope. Standalone
rendering still diagnoses this fence as unsupported. See
<https://markata.dev/docs/guides/kubernetes-volume-lab/>.

Site labs run on posts and every built-in layout (`docs`, `blog`, `landing`,
`bare`). A custom page template must copy the `post.html` host block: the
`data-markata-k8s-scope` attribute on the body wrapper when
`post.Extra.has_kubernetes_lab` is set, and the two `/assets/kubernetes-lab/`
assets in `meta` after `{{ block.Super() }}`. Otherwise controls stay inert.

The experimental site hook and standalone renderer are separate opt-ins.
Standalone Go rendering defaults to inert `k8s-*` code; Go hosts can choose
`StandaloneOptions.KubernetesLabs: "static"` for read-only fixture descriptions
and recorded evidence without lab scripts. Inspect `kubernetes_labs_modes`
before choosing a mode. Go also advertises experimental `"interactive"`:
preserve separate, non-nested `data-markata-k8s-scope` roots, install ordered
assets, and await `globalThis.markataKubernetesLabs.dispose(root)` before
replacing content. Each root owns its own two-cluster budget, including
starting and draining work. Inline engine delivery uses the version-1
`markataKubernetesEngine` global; linked delivery lazily imports the engine
beside the article module on explicit Start. Never add an authored engine URL
override. Cleanup failures must be handled and retried, not treated as success.
The S7 security gate remains pending. Do not assume CLI, Python,
stdio, or WASM option bindings are available merely because Go supports it.

Standalone rendering never resolves `source`, even with workspace config.
Use documented fixed fixtures or admitted inline fixture documents. Invalid
enabled lab groups produce safe diagnostics for every lab fence, not partial
live labs. See <https://markata.dev/docs/guides/kubernetes-selector-lab/>.

## Selector, workspace, readiness, and traffic labs

For a local fixed-fixture experiment, enable the optional
`experimental_kubernetes_labs` hook. Use a `k8s-cluster` fence with `name` and
`fixture: selector-mismatch` or `fixture: selector-match`. Reference that name
with `cluster` in separate `k8s-view` and `k8s-action` fences. Put the view near
the evidence it explains. Use `operation: request` or `operation: repair-selector`
beside the relevant prose. Views of one name share state for that page.
Use another name for an isolated comparison. Keep the expected outcome in prose.
`repair-selector` is valid only for `selector-mismatch`. `k8s-topology` is
limited to the two selector fixtures; the readiness fixture uses
`k8s-readiness` and `k8s-view` instead. The latest completed request attempt
and last successful request are shared historical values across views; they
do not replace the current Pod or EndpointSlice observations.
Every cluster used by an action needs a start control in a `k8s-view`,
`k8s-topology`, or `k8s-readiness` fence. Unused cluster definitions fail the
build. Reload the article to reset its clusters. This integration uses
root-relative assets with the default post
template at the site origin root; custom templates and URL subpaths are not
supported.
Public author-configurable labs await issue #2279. Use the fixed selector
article for the exact admitted YAML contract. See <https://markata.dev/docs/guides/kubernetes-selector-lab/>.

The separate maintainer-only `tools/kubernetes-labs/teaching.mjs` experiment
includes the closed `marker-v1` test fixture and `job-v1` finite-work article
profile. Both require explicit experimental opt-in and version 1, keep Markata
models/status separate from native engine Pods, and enforces logical
creation/byte/work limits. Do not interpret Job/CronJob, PVC/PV, StatefulSet,
CNPG or Longhorn YAML as native support or widen article allowlists. See
<https://markata.dev/docs/guides/kubernetes-teaching-models/> before changing that seam.

For a node-loss scene, use `moment: node-loss` on `readiness-pair`. Label the
server stop, Node API removal and explicit **Markata teaching eviction**
separately from native ReplicaSet replacement and observed new Pod UIDs.
This engine has no native node-lifecycle eviction; do not claim cordon,
NotReady, grace-period detection or uninterrupted traffic. Restore creates a
fresh Node/server without migrating existing Pods. Only node-2/node-3 are
targets, one lost worker at a time. See <https://markata.dev/docs/guides/kubernetes-readiness-lab/>.

For build-time fixed selector sources, replace `fixture` with
`source: {path: manifests/selector.yaml}` (or a directory). The path is relative
to the Markdown post, not a public static asset or the site root. Directory
YAML files are combined recursively in lexical path order; put Deployment
before Service. Alternatively use `source` with `repository` (public GitHub
HTTPS), `commit` (full 40-character SHA), and `subdirectory` (non-root clean
repository-relative directory). Never use branches, tags, credentials,
traversal, symlinks, Secrets, arbitrary YAML or the readiness fixture as sources.
Only the exact selector fixtures are admitted. Downloads happen during builds,
never in readers' browsers; Unix builds reuse only owner-verified, non-writable
private cache paths. Root-owned system ancestor aliases are allowed only with
trusted containing directories and resolved targets; symlinked cache roots
and records remain forbidden. Raw ancestor-alias targets with `..` components
are rejected before normalization. Shared writable caches are ignored; Windows
builds refetch pins rather than trusting an unverified ACL. Offline builds
require a trusted cache.
Source/copy outputs may retain the original Markdown declaration, so do not
put secrets there. Manifest-only edits are not yet watch/editor/incremental
dependencies: use a clean build after source edits/additions/removals. This
does not claim broader network isolation or close #2279.

The experimental `k8s-workspace` fence requires both its `fixture` field and
the referenced `k8s-cluster` definition to use the fixed `selector-match`
fixture. A matching workspace declaration does not make a mismatching cluster
valid. Allow one field per Apply: Deployment replicas 1–5 or Service
selector app `web`/`missing`. It reads frozen resource snapshots and informer
events from its article-scoped adapter. Keep draft, submitted, last-applied,
desired, and observed values separate. Label the limited command panel as a
simulated subset; supported `get` and `describe pod` commands must read the
same observed resource snapshots shown by the inspector. Restrict output
formats and command grammar explicitly. Reject every unsupported YAML field,
command, verb, resource, and flag with a diagnostic. Never imply real kubectl
or a real cluster. Separate `k8s-topology` and `k8s-action` request fences may
share the workspace's cluster name. Requests remain disabled during Apply,
observed Pod deletion, and other cluster mutations. After a mutation settles,
admission checks the current workload, Service selector, EndpointSlice, and
adapter routing observations before sending. Label the result as an actual
simulated engine response.
Runtime scale, selector, and Pod delete/replace deadlines cover the API call
and observation; a timeout closes that adapter. Reset before another action.
`replacePod()` returns `{ removedUID, replacementUID }` only after a new Pod
UID is observed, not necessarily Ready. Keep that distinction in captions.
Lead the workspace with a compact observed resource map: Deployment →
ReplicaSet → Pod cards, then Service → EndpointSlice endpoints and request
result. Place deletion beside its observed Pod and the request beside Service.
Keep the YAML editor as the visible change surface, collapse Original YAML by
default, and put resource/command details in disclosures. Show draft,
submitted, last-applied, and observed state separately. Explain the Edit →
Apply → Observe → `kubectl` → Request order in the article, not in the
map-only fence. After a simulated command runs, keep
its observed output visible below its input. Show the horizontal scroll hint
only when output overflows. Keep editor status concise because the map already
shows observed counts and requests. Keep the request result visible beside
the Service.

The `k8s-yaml` and `k8s-kubectl` fences place the editor and simulated
read-only command panel independently of `k8s-workspace`, `k8s-topology`, and
`k8s-action`. Set the same `cluster` and `fixture: selector-match` on each
fence so every placement reads and updates the one article-scoped store. The
combined `k8s-workspace` fence remains available; `part: map` limits it to the
observed resource map. This remains a fixed-fixture experiment, not a general
manifest editor or the official kubectl binary.
The static HTML retains its JavaScript-required diagnostic. After hydration,
keep map status about observed resources and editor status about draft and
Apply state. Reset every shared placement to its stopped baseline and clear
output from the closed cluster. Keep the map fence scoped to observations; do
not show an editor workflow rail or input-envelope caption there. Start the
workspace editor with conventional block-style YAML; the previous compact flow-map form
is also accepted. Keep the exact fixed Deployment and Service documents, key
order, and nested indentation. Write replicas as unsigned base-10 digits from
1 through 5; fractions, exponents, signs, and alternate numeric notation are
rejected. Use spaces, not tabs. Blank lines and comments are allowed, while
extra fields, documents, aliases, and unsupported syntax are rejected.

For a prose-first readiness story, define a `fixture: readiness-pair` cluster
and place `k8s-scene` fences with `moment: lifecycle`, `traffic`, or `probe`
next to the paragraphs they illustrate. For a side-by-side comparison, add a
second `readiness-pair` cluster and use `moment: compare` with `baseline:` set
to that second cluster. Scenes share their clusters and animate only observed
engine evidence; do not describe them as real traffic.

For the fixed readiness lesson, define two clusters with
`fixture: readiness-probe`, then reference them once with a `k8s-readiness`
fence using `baseline` and `probe`. It exposes only the tested HTTP probe
transition, observed Pod phase/Ready/UID/restart count, EndpointSlice count,
and actual fixed-request result. The probe and restore controls change only
the probe cluster; reset closes both clusters. A `k8s-view` placement that
references either readiness cluster reads the same article-scoped state.
The comparison shows the configured readiness response as input separately
from observed Pod and EndpointSlice values. Start each lane independently; the
matching probe action stays visible before startup with a reason, then changes
between Fail and Restore as its response changes. Send
request acts on one lane, and Reset experiment acts on both clusters.
Without JavaScript, the article keeps a recorded sequence table; it does not
show functional-looking controls. See <https://markata.dev/docs/guides/kubernetes-readiness-lab/>.

The optional `k8s-topology` fence accepts `cluster` and optional plain-text
`title`. It shows only the adapter's Pod snapshots, reported node names,
Service selector, endpoint count, and simulated request result. Its controls
appear below the title and share state with other views and actions that name
the same cluster. The phase describes routing observation, not whole-cluster
health. Node count is a summary; do not draw unnamed or apparently empty nodes.
Selector relationship text is derived from the fixed fixture, not observed Pod
labels. Endpoint counts do not identify target Pods. Do not describe probes,
Deployment ownership, events, logs, latency, production metrics, or real
cluster state unless a future adapter exposes and verifies those fields.
Topology Send and standalone `k8s-action` request controls use the same
evidence-based gate. Wait for the observed Service, EndpointSlice, and complete
Pod snapshot for the fixture. For a matching `app: web` selector, endpoint
count must equal Ready Pod count. For `app: missing`, zero reported endpoints
is a valid demonstration of connection refusal. An unready readiness fixture
can also send when its Pod is observed but not Ready and the endpoint count is
zero. Keep the visible block reason next to the control, and recheck admission
at dispatch. Never imply that a prior request result reports the cluster's
current routing state.
When the current selector matches `app=web`, Send waits until the endpoint count
equals the Ready Pod snapshot, including after repair. Keep repair failures
visible in the action's live status if endpoint convergence fails after the
selector changes.

For a bounded request transcript, add `k8s-traffic` beside a start-capable
view, using the same cluster name. One request appends its settled result;
**Send six sequential requests** awaits each result before sending the next,
stops on an error, and retains at most six entries. A new batch replaces the
history, and Reset clears it. Requests use the shared admission gate and stay
blocked during mutations or until observations converge. Show a responding
Pod only when the response UID and name match an observed Pod; otherwise say
unknown. EndpointSlice membership does not identify a responder. Static
examples must be labeled recorded and non-live. See
<https://markata.dev/docs/guides/kubernetes-traffic-lab/>.

## Job and CronJob labs

For finite work, the experimental `k8s-job` fence is self-contained: use a
generic `name`, outcome success/failure, completions 1–4, parallelism 1–2
(up to completions), and backoffLimit 0–5. Completions plus backoffLimit cannot
exceed six. Do not add a cluster definition for that name. Start and Advance
250 ms show stable Attempt cards, solid phase/exit chips, observed-exit counters
and a shared timeline beside **Markata model** Job conditions. Keep full native
Pod names and UIDs in the evidence ledger. Timeline times are observation
step boundaries, not exact kubelet times; do not add an authored engine seed.
Use one short model label per demo and keep reduced-motion/static evidence;
never describe this as native Kubernetes Job or OCI execution. Reset owns
terminal history cleanup. See <https://markata.dev/docs/guides/kubernetes-job-lab/>.

For scheduling, use the self-contained experimental `k8s-cronjob` fence:
generic name, schedule `* * * * *`, `*/N * * * *` (N 1–59), or ascending
unique minute list `0,15,30,45 * * * *`. Only Forbid is supported; no arbitrary
templates, timezones, ranges or authored seed. Start anchors the engine at the
next `:30` UTC before its 120-second generation. Advance to next minute crosses
the visible UTC marker; Advance 1 second awaits actual Pod progress. A large
step is not proof of completion. Label skipped boundaries honestly and retain
model/native provenance; never call this native Kubernetes CronJob status.
Successful/failed history limits are 0–5, maxRuns 1–5, and maxMissedRuns 1–2;
the deadline is 0–120 seconds. Slots are reserved before creation and not
refunded by trimming. Native Pods remain until Reset. All questions share one
article scope: up to three question views, but only two live engines shared
with native/Job labs. A completed Job keeps its slot until Reset confirms
cleanup. Never add nested scope roots or recursive disposal; dispose each
explicit host root separately. Keep one question per scene, observed Job cards, bounded evidence,
mobile/light/dark, reduced motion and predicted static fallback. See
<https://markata.dev/docs/guides/kubernetes-cronjob-lab/>.
