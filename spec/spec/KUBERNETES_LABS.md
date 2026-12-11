# Kubernetes labs (experimental)

Status: experimental. Issue #2264 tracks the runtime and #2265 tracks the local fixed-fixture article. The syntax is provisional. See #2263 for the roadmap.

## Engine boundary

### Request traffic transcript

The `k8s-traffic` fence attaches to an existing start-capable cluster and
shares its article-scoped store with other placements. Mounting, scrolling,
and replacing a view do not send requests. Readers explicitly select Send
one or Send six. Six requests run sequentially under a shared lock; each
settled result is retained in a maximum-six-entry history until reset/close.
Only a fresh attempt produced by the selected action may be appended; an
early return or rejected operation must not repeat the preceding result. A
rejected batch reports its error and releases the batch admission state so a
later request can be admitted.
The batch control is unavailable during an Apply or Pod-delete mutation and
exposes that reason to assistive technology; a single request may overlap only
when current Pod and EndpointSlice snapshots exist. Batch progress is local to
each batch, while transcript sequence numbers remain monotonic for the article
store across resets. Reset clears the history. A displayed answering Pod requires adapter
`servedBy` UID and name to match one current Pod snapshot exactly. Missing or
ambiguous identity is rendered as Unknown. Endpoint membership and ordering
are not request destination evidence. Static HTML uses visibly recorded,
non-live fallback examples and has no working controls.
The single-request action is the filled primary control, with the theme's
background color as its text. The available batch action uses a solid accent
outline. Unavailable controls keep a dashed border and their visible reason in
both light and dark themes. The latest result is the value beside its label,
and each transcript row keeps its sequence, actual result, and observed
answering identity on separate scan lines. A separate last-success value is
shown only when it adds historical information beyond the latest request.

Pin `@ngrok/webernetes` 0.6.1 (Apache-2.0; preserve LICENSE and NOTICE on redistribution). The published tarball and installed package metadata were checked at 0.6.1; the tarball contains `LICENSE` and `NOTICE`, and the committed npm lockfile pins the resolved dependency graph. Keep the engine behind a Markata-owned adapter. No engine import on ordinary pages. No Node.js requirement for site authors or readers, no CDN, no real Kubernetes credentials.

The documented engine supports Deployment/ReplicaSet, Pod, Service (ClusterIP/NodePort), EndpointSlice, Namespace, Node, and Event resources; HTTP/DNS and container health behavior are modeled. OCI image execution, storage, resource limits, full TCP/UDP, external load balancers and Ingress are not part of the initial contract. Unsupported resources must be diagnosed rather than silently emulated.

## Initial spike

- Initialize isolated Cluster instances with registered built-in HTTP simulation image and explicit seed.
- Apply plain Kubernetes resource objects; initially use a fixed Deployment and NodePort Service fixture.
- Subscribe to pod, Service, and EndpointSlice changes using upstream informers. Emit copied, frozen snapshots and plain network event records; expose no raw engine to article UI.
- Compare two independently instantiated fixtures with different Service selectors; the same simulated HTTP request should succeed on healthy and fail on broken. Do not infer real network performance.
- Enable requests after the Service is known and the EndpointSlice informer has delivered route state. A delivered slice with an empty endpoint list is valid state: the broken selector must allow a request and show its actual routing failure. Do not require a positive endpoint count to enable Send. If no matching slice event arrives, keep route initialization pending until its bounded timeout. Repairing the selector in the same cluster must restore the request after endpoints update.
- Service and EndpointSlice informer events may arrive in either order. Recompute route initialization whenever either informer adds, updates, or deletes its fixed resource. A Service event arriving after an EndpointSlice event must make the already-observed route usable without waiting for another slice event; deleting either resource makes the route unavailable until both are observed again. When a Service is deleted, EndpointSlice observations from its previous lifecycle do not count if the same Service is re-added before fresh slice evidence arrives. In the pinned engine, a slice observation after Service recreation must have a later numeric resource version than the recreated Service; when those versions are unavailable, require a changed slice observation after the Service add callback. Repeated callbacks with the same observed slice identity, resource version, and route data are not fresh evidence. Do not synthesize informer deletes for slices that have not been deleted by the engine.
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

The typed `deletePod(name)` operation only accepts a Pod name in the current
observed fixed workload. It waits for the informer delete before resolving;
one convergence deadline covers both the API delete request and the observed
delete wait. Closing the lab rejects a pending delete wait. Replica
replacement is reported only when the Pod informer later observes the new
Pod and UID. Scaling and Service selector changes continue to wait for their
corresponding observed state. These operations are bounded to the fixed
fixture and do not accept arbitrary manifests, images, or commands.

The runtime fixture starts two clusters with three default nodes each. It confirmed two ready healthy endpoints, zero broken endpoints, HTTP 200 on the healthy NodePort, and `ECONNREFUSED` on the broken selector, including with zero matching Pods. The empty-endpoint slice enables Send once its informer event arrives; absence of a route event remains pending. Updating the selector restored HTTP 200 without replacing the cluster. Scaling, Pod deletion/replacement, frozen snapshots, paired operation settlement, dispose during actual init, delayed real node boot teardown, startup timeout, a single-deadline route-plus-fetch timeout, dispose during a delayed actual fetch, pending-work teardown, and post-close subscriber silence are covered by tests. Chromium network observation starts before the first app navigation; the run also exercised scale, close/reset, restart, and recorded zero external requests from the first navigation onward. These results apply to the fixed fixture only. Seeded randomness alone does not guarantee deterministic replay; test clock controls and scheduling separately.

## Gate before release

`tools/kubernetes-labs` now has a lockfile, focused tests, a local browser bundle, and an offline Chromium smoke script. Continue to run these checks in CI. The measured bundle is about 1.1 MiB before further optimization; this is not yet a production payload budget. Integrate with Markdown renderer, feature-gated assets, editor, and static fallbacks only after broader article acceptance is designed and tested. Article scenarios must not claim kubectl/K9s access, real-cluster import, or production metrics. Future prose-first interactions must preserve article reading flow and pass keyboard, screen-reader, and mobile checks. The experimental selector hook and author guide below cover only the two fixed fixtures. Do not mark #2264 complete until its renderer-level acceptance criteria are met.

Future issue scopes: #2265–#2274. Real kubectl/K9s and Helm/Kustomize are non-blocking.

## Experimental selector article (#2265)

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
| `k8s-cluster` | `name` and `fixture` (`selector-match`, `selector-mismatch`, or `readiness-probe`). Alternatively, use `name` followed by YAML documents for the exact fixture Deployment and Service, in that order. |
| `k8s-view` | `cluster` and optional plain-text `title`. Shows the Service's ready endpoint count and last request result. For `readiness-probe`, it also shows the captured Pod name, phase, UID, restart count, probe response, and Ready condition. |
| `k8s-topology` | `cluster` and optional plain-text `title`. Supports the `selector-match` and `selector-mismatch` fixtures. Shows the observed Service, Pod snapshots, scheduling names, selector expectation, and endpoint count. Includes Start and Send simulated request controls. |
| `k8s-readiness` | `baseline` and `probe` cluster names plus optional plain-text `title`. Compares the two fixed readiness-probe clusters and provides Start, Send, fail/restore, and reset controls. Both referenced clusters must use `readiness-probe`. |
| `k8s-action` | `cluster` and `operation` (`request` or `repair-selector`). `repair-selector` requires `selector-mismatch`; request works with all supported fixtures. |

Fixture compatibility is fixed as follows. A readiness `k8s-view` is only a
read-only mirror of a cluster already owned by a `k8s-readiness` comparison;
readiness request actions likewise require that comparison. A workspace's
declared fixture and referenced cluster definition must both be
`selector-match`.

| Fixture | `k8s-view` | `k8s-topology` | `k8s-readiness` | `k8s-workspace` | `k8s-action: request` | `k8s-action: repair-selector` |
| --- | --- | --- | --- | --- | --- | --- |
| `selector-match` | Yes | Yes | No | Yes | Yes | No |
| `selector-mismatch` | Yes | Yes | No | No | Yes | Yes |
| `readiness-probe` | Mirror only | No | Yes | No | Comparison only | No |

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
selector, Pod and EndpointSlice observations remain separate. EndpointSlice
snapshots include endpoint `targetRef` membership; this identifies Pods in the
routing set, not the Pod that answered any individual request.
For the fixed traffic experiment, answering-Pod identity is accepted only when
the engine request and response events carry the same generated request ID and
the response Pod UID and name match the current Pod snapshot. Unrelated probe
events are ignored. If more than one same-target request is observed during a
user fetch, identity is unknown; event order alone is not attribution evidence.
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

The `view` field is optional and accepts `combined`, `editor`, or `commands`.
Omitting it preserves the combined workspace for existing articles. The
`editor` view contains the admitted YAML and Apply surface; `commands` contains
the simulated command runner and optional resource inspector. Neither view
duplicates the resource map. Place `k8s-topology` for that map and
`k8s-traffic` for request outcomes. All placements with the same cluster name
share one article-scoped store. Other `view` values fail fence validation.
The compact workflow rail on `editor` shows only Edit and Apply; the `commands`
rail shows only `kubectl`. The article prose carries the full cross-view
sequence so split placements do not repeat unrelated stages. The editor view
also exposes a single-Pod delete action that targets a Pod from the current
observed snapshot; its replacement must be verified in later shared views.

Standalone `k8s-action` fences accept `start` and `reset` as well as the
existing request and selector-repair operations. Start is required before
Apply, command execution, observation, or requests. Reset closes that cluster,
clears observed state and request history, and returns workspace draft/applied
values to their fixed baseline. Static output presents recorded explanation
and no functional-looking controls.

The admitted edit surface is limited to Deployment `spec.replicas` (1–5) and
Service `spec.selector.app` (`web` or `missing`). Original YAML, edited YAML,
last applied configuration, desired configuration, and observed engine state
are separate values. Apply acceptance records intent only; the workspace is
settled only after the observed Deployment reports the desired ready replica
count, every desired Pod reports Ready, and the Service selector and
EndpointSlice state match the desired configuration. Request admission follows
current observed state, not the last command or Apply result.

Lead the workspace with a compact resource map built from actual snapshots:
Deployment → ReplicaSet → Pod cards, then Service → observed EndpointSlice
endpoints and request result. Place observed-Pod deletion with its Pod card
and the bounded simulated request with the Service. Use one concise status
line for draft, submitted, and last-applied values; do not repeat equal
configurations. Keep Original YAML collapsed initially and resource/command
details in disclosures. Place the simulated kubectl transcript directly after
the editor, before the Original YAML disclosure, so the edited manifest and
its observed command output can be read together on a phone. Keep input labels
visually subordinate to the workspace section headings. Show the horizontal
scroll hint only when the rendered command output actually overflows its
viewport, and recalculate it when the viewport changes. Keep action status
concise: the resource map already displays observed counts and request results,
so the editor status must not repeat those values or the last-applied config.
Preserve article-scoped sharing across every fence.

The command view is a fixed simulated subset and reads the same observed
resource snapshots. Its read-only grammar is `kubectl get pods|deployments|
replicasets|services|endpointslices`, with optional `-o yaml` or `-o json`, and
`kubectl describe pod NAME`. Table output and serialized resource objects must
use observed fields only; do not synthesize age, event history, cluster
telemetry, or values absent from the snapshots. The YAML/JSON list envelope is
formatting around the observed items, not a claim that a Kubernetes API server
returned that list object. Unsupported verbs, resources, flags, and malformed
commands require explicit diagnostics. This is not the kubectl binary. The
article sequence applies replicas 2→3, runs `kubectl get pods`, deletes an
observed Pod and waits for a replacement UID, applies a selector mismatch and
observes zero endpoints and request refusal, repairs the selector, verifies
HTTP 200, then resets the same store. Multiple workspace placements share
the same article store. Request dispatch is unavailable while another store
operation is reconciling, except that the fixed simulated request may overlap
an Apply or observed Pod deletion only when current Pod and EndpointSlice
snapshots exist. The six-request batch remains unavailable during those
mutations and exposes its disabled reason. The single request requires current
Pod and EndpointSlice snapshots and reports the actual engine response while
those resources change. It does not claim a settled route. Other operations
remain serialized. When a focused Pod-delete control is replaced during
rendering, move focus to the workspace's live status and keep it there through
replacement observation. The article places `k8s-topology` and a separate
`k8s-action` request beside the two editor placements; all use the same cluster
store. The static fallback contains prose and YAML descriptions but no
inactive controls. Its JavaScript-required diagnostics remain in the
no-JavaScript HTML. After hydration, every workspace placement replaces that
copy with a status derived from the shared cluster's current observations,
applied config, and latest request result.

### Official kubectl browser research (#2302)

The separate Unkernel proof runs the checksum-pinned official Linux/arm64
`kubectl` binary against a research-only local API bridge backed by the same
in-memory Webernetes `Cluster` as its harness view. The verified subset is API
discovery, `kubectl get pods`, and a Pod watch that receives a post-start Pod
addition; a subsequent list contains the same Pod identity. The browser test
blocks external DNS and asserts zero off-origin requests and bounded watch,
VM, and Cluster cleanup. The exact reproduction, asset hashes, and measured
results live in `tools/kubernetes-labs/wasm-cli-research.md`.

This proof does not make the article workspace's fixed simulated command
subset a real kubectl integration. It does not establish kubectl mutations,
article-view reflection, watch reconnect or resource-version semantics,
support for other resources, K9s, or general Kubernetes API compatibility.
Do not claim those capabilities until separate tests prove them. The measured
1 GiB guest-memory setting is a configured limit, not a peak-memory result;
the roughly 58 MiB binary and 11 MiB Unkernel bundle also need a product-size
and startup review before this research can be considered for reader delivery.

Independent YAML-editor and terminal fences are not supported in this slice;
keep the change surface and simulated command input inside `k8s-workspace`.
Other existing views and request actions can be placed separately and share
the named article-scoped cluster.
