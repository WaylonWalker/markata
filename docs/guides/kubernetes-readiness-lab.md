---
title: "Author a Kubernetes readiness lab"
description: "Use the experimental fixed-fixture readiness component to teach how Pod readiness changes Service routing."
date: 2026-12-08
published: true
slug: docs/guides/kubernetes-readiness-lab
tags: [documentation, kubernetes, plugins]
---

The experimental Kubernetes lab hook can show how an HTTP readiness probe
changes Pod readiness and Service endpoints in the browser. It uses a fixed
Webernetes 0.6.1 fixture. It does not execute real containers or connect to a
Kubernetes cluster.

## Enable the experimental hook

Add the hook to the site configuration:

```toml
[markata-go]
hooks = ["default", "experimental_kubernetes_labs"]
```

The hook is opt-in. Ordinary pages do not load the lab runtime. The published
reader does not need Node.js, a backend service, or a CDN.

## Define two independent readiness clusters

Use the fixed `readiness-probe` fixture for both clusters, then reference them
from one `k8s-readiness` fence:

````markdown
```k8s-readiness
baseline: healthy
probe: incident
title: Readiness probe experiment
```

```k8s-cluster
name: healthy
fixture: readiness-probe
```

```k8s-cluster
name: incident
fixture: readiness-probe
```
````

Start each cluster from its own lane. The Probe lane shows **Fail readiness
probe** while its configured response is HTTP 200 and **Restore readiness
probe** while it is HTTP 503. The matching action stays visible before startup
with a short explanation of why it is unavailable. **Send request** sends the same fixed request
independently in either lane; the buttons do not dispatch together. Each lane
shows its configured probe input, observed Pod Ready and EndpointSlice values,
latest request, and restart count in aligned rows. The comparison and lane
headings update when the observed state changes. **Reset experiment** closes
both clusters and returns the experiment to its unstarted state. This shared
control becomes visible after at least one cluster starts.

Expanded Pod details show the captured Pod name and phase, the full wrapping
UID, a visible note when that UID stays unchanged, container restart count,
Pod Ready condition, and EndpointSlice ready endpoint count. The configured
probe response is shown separately as input. All views of one cluster share the pending
request, latest completed attempt, and last successful request. A thrown
request appears as the latest failed attempt without replacing the previous
success or changing the observed Ready status. If a request timeout closes the
cluster, its views clear the Pod and EndpointSlice observations and keep both
request results. If cleanup fails or times out, the lane shows **Cleanup
incomplete**. If a reset fails, both lanes pause until cleanup succeeds.
Unavailable controls
explain why they cannot run beside the specific action; their accessible
description points to the same visible reason. Activating an unavailable
control has no effect. Each
compact view labels itself as a read-only mirror. Each view placement that
references the same cluster name shares its live state. A different placement
does not start or reset a cluster.
Repeated readiness comparisons must keep each cluster in the same lane. The
renderer rejects a later comparison that swaps the baseline and probe names.
If startup fails, retrying discards any Pod snapshot from the failed instance.

If reset fails, select **Reset experiment** again. If cleanup still fails or
stalls, reload the page. If a previous preview blocks **Start cluster** while
it closes, wait for the control to become available. If the previous preview
fails to close, reload the page.

## Scope and limits

The configured probe response is fixture input. Pod and EndpointSlice fields come from
the adapter's snapshots. The two Pods have separate UIDs; compare a UID only
within its own cluster. A connection refusal and endpoint count are shown as
separate evidence.

The fixture supports only the fixed HTTP readiness transition. It does not
expose arbitrary probes, manifests, images, commands, liveness restarts,
rollouts, node failures, production metrics, real traffic, `kubectl`, or K9s.
Without JavaScript, the page retains explanatory copy and a recorded result
table. The interactive article remains experimental until editor preview,
accessibility, security, performance, and release checks pass.

For the rendered example, see [Why Kubernetes readiness probes
matter](/readiness/). The current fence contract is in the Kubernetes labs
specification.
