---
title: "Build a local Kubernetes selector lab"
description: "Place a simulated Service and its repair controls at different points in a Markata article."
date: 2026-12-08
published: true
slug: docs/guides/kubernetes-selector-lab
tags: [documentation, kubernetes, markdown]
---

Embed an interactive **Kubernetes Service selector lab** in a Markata article—placing simulated cluster views, repair controls, and pinned YAML fixtures at different points in your Markdown prose.

!!! abstract "What you'll do & what you get"
    Use this guide to render lab fences via standalone Go or site builds, explore Pod placement and Service selection, place controls across Markdown, load fixed YAML fixtures, and try the workspace example.

## Jump to a Section

::: md-table

| Area | Topics covered | Jump to |
|---|---|---|
| Authoring & Rendering | Standalone Go rendering, trying the selector article, Pod placement & Service selection, placing controls | [Standalone Go rendering](#standalone-go-rendering) · [Try the selector article](#try-the-selector-article) · [Explore Pod placement and Service selection](#explore-pod-placement-and-service-selection) · [Place controls in Markdown](#place-controls-in-markdown) |
| Fixtures & Examples | Loading fixed YAML, readiness probe fixture for adapter development, workspace example | [Load fixed YAML from a file or pinned repository](#load-fixed-yaml-from-a-file-or-pinned-repository) · [Readiness probe fixture for adapter development](#readiness-probe-fixture-for-adapter-development) · [Workspace example](#workspace-example) |

:::

## Standalone Go rendering

Go hosts can render fixed-fixture lab fences without a site build:

```go
result, err := plugins.RenderStandalone(markdown, plugins.StandaloneOptions{
    KubernetesLabs: "static",
})
```

The zero value (or `"off"`) keeps lab fences as inert escaped code, including
invalid YAML and `source` declarations. All `k8s-*` fences bypass highlighting
and code headers. `"static"` hides definitions and emits read-only
`figure.k8s-static` descriptions and explicitly recorded evidence. It does not
start a simulator, emit custom elements, or request lab scripts. Unrelated
Markdown features retain their own assets.

Enabled modes validate the complete document's lab group. If any fence fails,
every lab fence becomes a safe inline diagnostic at its original position,
while surrounding prose renders normally. `features.kubernetes_labs_error`
signals rejection; `features.kubernetes_labs` signals valid lab output.
Standalone rendering never resolves local or repository `source` declarations:
use `fixture` or the admitted inline fixture documents instead. Invalid mode
values return a render error.

The Go core also provides experimental `"interactive"` markup and ordered
`assets/kubernetes-lab/` dependencies, advertised in `kubernetes_labs_modes`.
The runtime shares state and a two-cluster starting/running/draining budget
within each emitted `div[data-markata-k8s-scope]`, not across the host page.
Start is always an explicit reader action. The broader S7 security gate is
not yet implemented; interactive output remains experimental opt-in.
CLI, stdio, Python, and WASM option
bindings are a separate integration slice; do not assume they accept the Go
option yet.

Linked interactive assets resolve under `AssetBase` (default
`/markata-assets`). Hosts must serve all returned assets, including the engine
and `LICENSES.txt`. Inline integration puts the engine module, with full
leading license comments and `globalThis.markataKubernetesEngine`, before the
article module. For lab assets, CSP hashes use exactly the manifest's decoded
`content` bytes. `OmitAssetContent` overrides inline delivery and requires the
host to serve the linked bundle.

Preserve each emitted scope root when inserting multiple fragments; do not
nest them. Install asset modules in manifest order rather than expecting
`innerHTML` to execute scripts. Repeated article-module initialization reuses
`globalThis.markataKubernetesLabs` with `version: 1` and guarded element
registration. A conflicting registry version produces a visible error.
On Start the runtime uses a compatible `globalThis.markataKubernetesEngine`
(`version: 1`, callable `openLab`) or imports `./engine.mjs` relative to the
article module. Invalid globals and failed imports produce safe visible errors.
HTML engine URL overrides such as `data-engine-url` are never supported.

Before replacing a root's children or removing it, await disposal:

```js
await globalThis.markataKubernetesLabs.dispose(scopeRoot);
scopeRoot.replaceChildren(...nextScopeRoot.childNodes);
```

For a retained scope, insert only the new fragment's children, not a nested
scope wrapper. Disposal also accepts an already detached root. It synchronously
retires its stores and detaches controls/subscribers, then waits for confirmed
adapter cleanup. Repeated pending calls share the same promise; passing a
non-root rejects with `TypeError` and never disposes descendant roots. Handle
cleanup rejection and retry disposal; a failed/timed-out close retains its
cluster slot. After success, replacement components start stopped with fresh
history. DOM removal observation and browser exit are defensive backups, not
substitutes for explicit host disposal.

## Try the selector article

In the source checkout, build this branch and serve the example site.

```sh
go build -o /tmp/markata-lab ./cmd/markata-go
cd tools/kubernetes-labs/article
/tmp/markata-lab serve --port 8235
```

Open `http://localhost:8235/selector/`. Start the target cluster and send a
request. The Service selects `app: missing`, has zero endpoints, and returns
`ECONNREFUSED`. Start the control cluster, then repair the target selector.
Send another target request. Both target views now show two endpoints and HTTP
200. The control stays at zero. Reload the page to start over.

The experiment uses two fixed Webernetes fixtures. Public author-configurable
labs remain blocked on network isolation and manifest and resource validation.
[Release gate #2279](https://github.com/WaylonWalker/markata/issues/2279)

Runtime scale, selector, and Pod delete/replace operations use one deadline
for the engine API call and its informer observations. A timeout closes the
cluster instead of leaving work running; reset or reload to start a fresh
instance. Observations wake pending operations immediately without polling.
For adapter callers, `deletePod(name)` returns the removed UID after its
delete event. `replacePod()` returns `{ removedUID, replacementUID }` only
after a new UID absent from the original Pod snapshot is observed; readiness
may follow later. Unknown adapter options and conflicting readiness-fixture
settings are rejected before cluster construction.

## Explore Pod placement and Service selection

The local article site also includes a two-cluster topology walkthrough at
`/topology/`. The `k8s-topology` fence shows the Pods listed by the adapter,
their observed node names and readiness, the Service selector, and the ready
EndpointSlice count. The healthy and incident views each include a Start
button and a Send simulated request button. Whenever the current Service
selector matches `app: web`, including after repair, Send waits until the
EndpointSlice count equals the Ready Pod snapshot. The unmatched selector can
settle at zero endpoints, so Send stays available and readers can observe the
failure. While a cluster starts, focus moves to its live status when the Start
control disappears. During a request, its control stays in the tab order but
blocks repeat activation. The operation's live status announces request and
selector repair failures even when the selector changed before endpoint
convergence failed. A connection refusal does not imply that the observed
endpoint count is zero.

Topology Send controls and standalone `k8s-action` request controls share one
request gate for the named cluster. Both wait for a Service, an EndpointSlice,
and the full Pod snapshot for the selected fixture. If the Service selector
matches `app: web`, the endpoint count must match the Ready Pod count. If it
does not match, the observed count must be zero; Send then stays available so
readers can see the failure. An unready probe fixture can also send when its
Pod is observed but not Ready and the endpoint count is zero. A short reason
appears beside a blocked action and is announced to assistive technology. The
request is checked again when it is dispatched, so an old or directly
triggered control cannot skip the evidence checks.

Use this fence to place the live topology at the point where the prose explains
it:

````markdown
```k8s-topology
cluster: incident
title: Service selector and Pod placement
```
````

The optional `title` is plain text and is HTML-escaped. A cluster definition
with `fixture: selector-match` or `fixture: selector-mismatch` is still
required. Topology views that reference the same cluster name share state with
each other and with `k8s-view` and `k8s-action` fences in that article.

The topology is intentionally evidence-limited. It shows an endpoint count but
does not connect the Service to an individual Pod because the adapter does not
expose endpoint targets. Selector relationship text is derived from the
fixed-fixture rule and marked expected; Pod snapshots show only reported Pod
names, phases, and readiness. Node names appear only when a Pod snapshot
reports them; the component summarizes how many node names appear in snapshots.
It does not report Deployment ownership, probes, events, logs, latency, production
metrics, or real cluster state.

For one-request and six-sequential-request histories with correlated responder
identity, see the [Kubernetes traffic transcript guide](/docs/guides/kubernetes-traffic-lab/).

## Place controls in Markdown

Enable the experimental hook in the local site's configuration.

```toml
[markata-go]
hooks = ["default", "experimental_kubernetes_labs"]
```

Labs run on posts and on every built-in layout: `docs`, `blog`, `landing` and
`bare`. A custom page template must do what `post.html` does. Put
`data-markata-k8s-scope` on the element that wraps `{{ body }}` when
`post.Extra.has_kubernetes_lab` is set, and add
`{% include "partials/content-assets.html" %}` to its `meta` block after
`{{ block.Super() }}`. That partial loads `/assets/kubernetes-lab/article.css`
and `/assets/kubernetes-lab/article.mjs`, plus the table and 3D model scripts.
Without both, lab controls stay inert.

Place a view where readers first encounter the Service. Put its actions beside
the paragraphs that explain them. Each view includes a start button. A cluster
used by an action needs a start control in a `k8s-view`, `k8s-topology`,
`k8s-workspace`, or `k8s-readiness` fence. A cluster definition that no view,
topology, action, traffic transcript, workspace, or readiness comparison uses is a build error. Definitions
can appear after their references.

````markdown
```k8s-view
cluster: target
title: Target Service
```

Send a request to the Service.

```k8s-action
cluster: target
operation: request
```

Change the Service selector to match the Pods.

```k8s-action
cluster: target
operation: repair-selector
```

```k8s-view
cluster: target
title: Recheck the same Service
```

```k8s-cluster
name: target
fixture: selector-mismatch
```
````

| Fence | Accepted fields |
| --- | --- |
| `k8s-cluster` | `name` and `fixture`. Use `selector-match` or `selector-mismatch`, or use a fixed `source` as shown below. |
| `k8s-view` | `cluster` and optional plain-text `title`. Shows the latest request state and last successful request. |
| `k8s-topology` | `cluster` and optional plain-text `title`. Includes Start and Send controls. |
| `k8s-action` | `cluster` and `operation`. Use `request` or `repair-selector`. |
| `k8s-traffic` | `cluster` and optional plain-text `title`. Requires a start-capable view, topology, workspace, or readiness component and records bounded request history. |

Define up to two clusters per article. Start each name with a lowercase letter.
Use up to 32 lowercase ASCII letters, digits and hyphens. A definition can
appear after its views. Each name needs exactly one definition in the article.

For inline YAML, omit `fixture` and add two YAML documents to the definition.
Use the fixed Deployment and Service from the selector article, in that order.
The renderer compares their decoded content with the adapter fixtures.
It rejects other fields, images, ports and resource types. The simulator receives
only a fixture ID. Markata’s copy and source formats can include the original Markdown.
Keep credentials out of article source.

## Load fixed YAML from a file or pinned repository

The checkout's example site includes `/local-source/`, built from
`pages/manifests/selector.yaml`.

For a post at `pages/selector.md`, place the exact selector fixture Deployment
and Service in `pages/manifests/selector.yaml`, in that order. Replace the
cluster definition with:

````markdown
```k8s-cluster
name: target
source:
  path: manifests/selector.yaml
```
````

Keep the same views and actions. You can also use `path: manifests` to combine
all `.yaml` and `.yml` files recursively, in lexical path order. Name the
Deployment file `01-deployment.yaml` and the Service file `02-service.yaml`.
Paths are relative to the Markdown file, not the site root or a public static
asset. Absolute paths, `..`, symlinks, special files and empty directories fail
the build. Other regular files in a directory are ignored.

For a public GitHub repository, use a full immutable commit SHA and a directory
containing the same two fixed resources:

````markdown
```k8s-cluster
name: target
source:
  repository: https://github.com/OWNER/REPOSITORY
  commit: "0123456789abcdef0123456789abcdef01234567"
  subdirectory: examples/selector
```
````

Replace the example URL and SHA with a real public repository and exact commit.
Branches, tags, credentials, URL query strings and root/traversing directories
are not accepted. Markata downloads only the pinned compressed GitHub archive
at build time; the reader's browser never resolves a manifest source.
Downloads, expanded archives and source YAML are limited to 1 MiB, with a
30-second download deadline and at most 256 archive entries. Unsafe archive
paths, symlinks, special files and duplicate selected YAML paths fail closed.

Both forms admit only `selector-match` or `selector-mismatch`, not general
Kubernetes YAML or the readiness fixture. Do not combine `source` with
`fixture` or inline documents. Secrets, credential fields, aliases, custom tags
and extra fields/documents are rejected. The browser receives only a fixture
ID, while source/copy formats can still include the original Markdown
declaration. Never include credentials there.

An admitted Git pin can be cached privately in
`<content_dir>/.markata-cache/kubernetes-labs/` for offline reuse on Unix.
Markata checks build-user ownership and write permissions before trusting
cache records, including the directories above them. Shared writable paths
and symlinked cache roots/records are not trusted. A root-owned system ancestor
alias such as macOS `/var` is allowed only with a trusted containing directory
and trusted target path. Alias targets containing `..` are rejected before path
normalization, even when the final directory is trusted. A sticky system
temporary directory is allowed when it protects owned children. Existing
untrusted records are ignored, not
made trustworthy by changing permissions; Markata refetches the exact pin and
skips caching if the location remains untrusted. Windows builds also refetch
each pin because an equivalent ACL trust check is not yet implemented.
A missing pin without a trusted cache is a build error. Local files are read on
every render,
but manifest-only edits are not yet tracked by watch/editor/incremental builds:
use a clean build after changing, adding or removing source files. This fixed
source capability does not complete the broader security release gate.

A fence error includes the article path and fence number. Correct the reference
or definition there and rebuild. The browser loads the local engine on the
first start. A request shows pending and error states separately from the last
successful request. Scrolling between views preserves the cluster and its
state. The traffic transcript offers a reset that closes the article's cluster
instances; reloading also clears the article state. The article's prose and
initial configuration remain readable with JavaScript off.

The initial templates use root-relative `/assets/kubernetes-lab/` URLs. This
integration supports the default post template at a site served from its origin
root. Custom theme templates and deployments under a URL subpath are not
verified or supported.

## Readiness probe fixture for adapter development

For an article-authoring walkthrough of the readiness comparison and its
controls, see the [readiness lab guide](/docs/guides/kubernetes-readiness-lab/).

The readiness fixture is available in the repository adapter. The article
fences listed in this guide still select the two selector fixtures.

```js
import { openLab } from "./tools/kubernetes-labs/runtime.mjs";

const lab = openLab({ readinessProbe: true });
try {
  await lab.setProbeFailed(false);
  console.log((await lab.request()).status); // 200
  await lab.setProbeFailed(true);
  console.log((await lab.request()).code); // ECONNREFUSED
  await lab.setProbeFailed(false);
  console.log((await lab.request()).status); // 200
} finally {
  await lab.close();
}
```

The built-in HTTP server returns 503 on the probe path during failure.
Webernetes marks the Pod and its Service endpoint unready. The Pod stays
Running with the same UID and restart count. Open a new lab after teardown
to reset the fixture to its healthy state. This fixture covers readiness
in the simulation. It uses a fixed simulated image and workload.

Use `snapshot()` to read Pod identity and readiness. Use `state()` to read
`endpointCount`, `probeResponseStatus`, and `lastRequest`. The probe status
is a fixture setting. The request result records the latest completed
NodePort request. Compare Pod UIDs across transitions within each cluster.
Use distinct seeds if you explicitly set seeds for independent clusters.

## Workspace example

The local article also contains `workspace/`. It defines one cluster with
`fixture: selector-match`, then places its observed resource map, YAML editor,
simulated terminal, topology, and request action separately. The `k8s-yaml`
and `k8s-kubectl` fences each require the same cluster name and
`fixture: selector-match`. All placements resolve one article-scoped store; a
fence does not start a second cluster.

Edit only one admitted field per Apply: Deployment replicas (1–5) or Service
`spec.selector.app` (`web` or `missing`). Apply is complete only after resource
snapshots report the desired Pods, Service selector, and EndpointSlice state.
The `k8s-yaml` fence contains the editor and explicit Apply control. The
separate `k8s-kubectl` fence supports only `kubectl get
pods|deployments|replicasets|services|endpointslices`, optional `-o
yaml|json`, and `kubectl describe pod NAME`. Its output comes from the same
observed resource snapshots as the resource map; list wrappers only format
those items and are not API-server responses. Unsupported YAML and command
syntax receive explicit diagnostics. This is a simulated command subset, not
the official kubectl binary.

The resource map shows observed Deployment → ReplicaSet → Pod cards and a
Service → EndpointSlice view. Delete sits with each observed Pod; the simulated
request sits beside the Service. The YAML editor shows draft, submitted, and
last applied values without merging them with observed state. Original YAML
starts collapsed beside the editor. Pod list output keeps name, Ready, and
status visible on narrow screens; `kubectl describe pod NAME` includes the
observed UID and node. Reset restores every shared placement to its stopped
baseline and clears command output from the closed cluster.

The editor starts with conventional block-style YAML and also accepts the
original compact flow-map form. Keep the fixed Deployment and Service documents
in their declared key order and indentation. Write replicas as unsigned
base-10 digits (`1` through `5`); fractions, exponents, signs, and alternate
numeric notation are rejected. Use spaces, not tabs. Blank lines and YAML
comments are allowed; extra fields, documents, aliases, and unsupported syntax
are rejected.
This is a fixed-fixture editor, not a general manifest editor. The map,
`k8s-yaml` editor, and `k8s-kubectl` terminal can each be placed separately;
all use the same named article-scoped cluster store.
The article also places a separate `k8s-topology` and `k8s-action` request
against that cluster. Requests stay disabled during Apply, Pod deletion, and
other cluster mutations. After the mutation settles, the action checks the
current workload, Service selector, EndpointSlice, and adapter routing
observations before it sends a request. Its result comes from the adapter
request.
