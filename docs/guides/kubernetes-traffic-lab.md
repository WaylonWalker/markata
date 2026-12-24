---
title: "Kubernetes traffic transcript"
description: "Add a bounded, identity-aware request transcript to a fixed Kubernetes lab article."
date: 2026-12-11
published: true
tags:
  - documentation
  - kubernetes
  - markdown
---

Attach a bounded, **identity-aware request transcript** to any fixed Kubernetes lab article so readers can see which Pod UIDs answer simulated Service requests.

!!! abstract "What you'll do & what you get"
    Use this guide to pair a `k8s-cluster` definition and start-capable view with a traffic fence that logs request routing in real time.

Use the optional `experimental_kubernetes_labs` hook. Define a fixed cluster,
place a start-capable view, topology, workspace, or readiness comparison, and
reference the same cluster from a traffic fence:

````markdown
```k8s-cluster
name: web
fixture: selector-match
```

```k8s-view
cluster: web
title: Service and ready endpoints
```

```k8s-traffic
cluster: web
title: Request transcript
```
````

The view and transcript share the article-scoped cluster store. Readers start
the cluster from the view, then select **Send one request** or **Send six
sequential requests**. Each result is recorded only after a new attempt
settles. A six-request batch awaits each request before starting the next,
stops on an error, and retains at most six rows. A new batch clears the
previous transcript; a one-request attempt appends and trims the oldest row
when needed.

The transcript displays an answering Pod only when the response provides both
its UID and name and those values match an observed Pod snapshot. Otherwise it
shows **Answering Pod unknown** rather than inferring identity from EndpointSlice
membership. The request outcome is historical evidence; it does not replace
current routing observations.

Errors remain visible in the history and can be retried with **Retry one
request**. **Reset cluster** clears request history and closes the article's
cluster instances. Requests continue to use current admission: they are
blocked while another operation is active or until the latest mutation has
converged. The transcript does not bypass that gate.

Static HTML includes recorded examples marked as non-live and no working-looking
controls. Explain the fixed fixture and its limits in the article. The
simulation does not establish a real traffic path, round-robin policy,
percentages, latency, production telemetry, or actual `kube-proxy` behavior.
