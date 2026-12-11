---
title: "Read simulated Service request outcomes"
description: "Add compact one-request and six-request traffic transcripts to a Kubernetes lab article."
date: 2026-12-10
published: true
tags: [documentation, kubernetes, markdown]
---

Use a start-capable cluster view and a traffic fence that references the same
cluster name:

````markdown
```k8s-cluster
name: web
fixture: selector-match
```

```k8s-view
cluster: web
title: The Service and its endpoints
```

```k8s-traffic
cluster: web
title: Request observations
```
````

The view and traffic transcript share article-scoped state. The traffic
controls send only after a reader selects **Send one** or **Send six**. The
six-request transcript runs one request at a time and retains at most six
settled results. If a request action exits without producing a new result, the
transcript does not repeat the previous result. A batch error ends the batch
and releases its controls so you can try another request. Reset clears the
transcript.

The transcript reports outcomes from the local simulation. It names an
answering Pod only when the adapter supplies both UID and name and both match
a current Pod snapshot. Otherwise it displays **Unknown**. EndpointSlice
members do not identify which Pod answered. Static examples without
JavaScript are labeled recorded and non-live.

Use `selector-mismatch` for an observed connection refusal with zero ready
endpoints. This lab does not claim a traffic path, round-robin behavior,
percentages, latency, node placement, production telemetry, or real
kube-proxy behavior.
