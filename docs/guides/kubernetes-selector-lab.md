---
title: "Build a local Kubernetes selector lab"
description: "Place a simulated Service and its repair controls at different points in a Markata article."
date: 2026-12-08
published: true
slug: docs/guides/kubernetes-selector-lab
tags: [documentation, kubernetes, markdown]
---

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

## Place controls in Markdown

Enable the experimental hook in the local site's configuration.

```toml
[markata-go]
hooks = ["default", "experimental_kubernetes_labs"]
```

Place a view where readers first encounter the Service. Put its actions beside
the paragraphs that explain them. Each view includes a start button. A cluster
used by an action needs a start control in a `k8s-view`,
`k8s-topology`, or `k8s-readiness` fence. A cluster definition that no view,
topology, action, or readiness comparison uses is a build error. Definitions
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
| `k8s-cluster` | `name` and `fixture`. Use `selector-match` or `selector-mismatch`. |
| `k8s-view` | `cluster` and optional plain-text `title`. Shows the latest request state and last successful request. |
| `k8s-topology` | `cluster` and optional plain-text `title`. Includes Start and Send controls. |
| `k8s-action` | `cluster` and `operation`. Use `request` or `repair-selector`. |

Define up to two clusters per article. Start each name with a lowercase letter.
Use up to 32 lowercase ASCII letters, digits and hyphens. A definition can
appear after its views. Each name needs exactly one definition in the article.

For inline YAML, omit `fixture` and add two YAML documents to the definition.
Use the fixed Deployment and Service from the selector article, in that order.
The renderer compares their decoded content with the adapter fixtures.
It rejects other fields, images, ports and resource types. The simulator receives
only a fixture ID. Markata’s copy and source formats can include the original Markdown.
Keep credentials out of article source.

A fence error includes the article path and fence number. Correct the reference
or definition there and rebuild. The browser loads the local engine on the
first start. A request shows pending and error states separately from the last
successful request. Scrolling between views preserves the cluster and its
state. Reload the article to reset its clusters; an in-article reset control is
not part of this slice. The article's prose and initial configuration remain
readable with JavaScript off.

The initial templates use root-relative `/assets/kubernetes-lab/` URLs. This
integration supports the default post template at a site served from its origin
root. Custom theme templates and deployments under a URL subpath are not
verified or supported.

## Readiness probe fixture for adapter development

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

The local article also contains `workspace/`, which places `k8s-workspace`
twice against one cluster defined as `selector-match`. The workspace fence
must also declare `fixture: selector-match`; the renderer checks both values
and rejects a reference to a mismatch or readiness cluster. Edit only one
admitted field per Apply: Deployment replicas (1–5) or Service
`spec.selector.app` (`web` or
`missing`). The workspace leads with observed Deployment → ReplicaSet → Pod
cards and a Service → EndpointSlice view. Delete sits with each observed Pod;
the request sits beside the Service. The YAML editor shows whether its draft
matches the last applied values, and shows a submitted value while it differs
from the last applied state. Equal values appear once. Original YAML starts
collapsed. Apply is complete only after resource snapshots report the desired
Pods, Service selector, and EndpointSlice state. The simulated read-only
command subset supports `kubectl get pods|deployments|replicasets|services|
endpointslices`, optional `-o yaml|json`, and `kubectl describe pod NAME`.
Serialized list wrappers format the same observed resource snapshots; they are
not API-server responses. Unsupported YAML and command syntax receive explicit
diagnostics. The resource inspector and command panel are disclosures. The
static fallback remains readable without JavaScript and does not show inactive
controls. The workspace labels the order Edit → Apply → Observe → `kubectl` →
Request. Command output stays visible below its disclosure at that workspace
placement, with a horizontal-scroll hint only when content overflows. The
request result stays beside Service. A concise editor status avoids repeating
the resource map's observed values. After hydration, each placement replaces
its JavaScript-required fallback diagnostic with concise status from the shared
cluster.
Use `view: editor` or `view: commands` to place the admitted YAML editor and
simulated command runner at separate points in an article. Omit `view`, or
use `view: combined`, to keep the original combined workspace. Add separate
`k8s-topology` and `k8s-traffic` fences for resource and request observations.
Every fence with the same cluster name reads the same article-scoped store.
The editor rail shows Edit and Apply; the command rail shows only `kubectl`.
Keep the full workflow order in the surrounding prose when placements are split.
The editor view can delete one Pod from the current observed snapshot so the
article can explain and verify its replacement in the shared topology and
command views.
Use standalone `k8s-action` fences with `operation: start` and `operation:
reset` to control that store from the prose. Start before Apply or commands;
Reset closes the cluster and clears observations and request history. Static
HTML has no active controls and labels request examples as recorded.

The request action may run during Apply or Pod deletion
when current Pod and EndpointSlice snapshots are available. Its result comes
from the adapter request; it does not indicate that reconciliation is done.
The six-request batch remains unavailable during those mutations and announces
why. Use the single-request action to inspect a current route during
reconciliation.
