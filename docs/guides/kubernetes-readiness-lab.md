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
title: Running is not Ready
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

Start each cluster. Use **Fail readiness probe** and **Restore readiness
probe** on the probe lane. **Send same request** uses the same fixed request
inside each independent cluster. **Reset both clusters** closes both and
returns the experiment to its unstarted state.

The comparison shows captured Pod name and phase, the full wrapping UID, a
visible note when that UID stays unchanged, container restart count, fixture
probe response, Pod Ready condition, EndpointSlice ready endpoint count, and
the latest simulated request. Unavailable controls explain why they cannot
run; their accessible description points to the same visible reason. Each view
placement that references the same cluster name shares its live state. A
different placement does not start or reset a cluster.
Repeated readiness comparisons must keep each cluster in the same lane. The
renderer rejects a later comparison that swaps the baseline and probe names.
If startup fails, retrying discards any Pod snapshot from the failed instance.

## Scope and limits

The probe response is fixture input. Pod and EndpointSlice fields come from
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
