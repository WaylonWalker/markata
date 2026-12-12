---
title: "Read a bounded Service request transcript"
description: "Compare six sequential simulated requests without guessing from endpoint membership."
date: 2026-12-11
published: true
slug: traffic
tags: [kubernetes]
---

A Service can expose several ready endpoints without telling us which Pod
answered a particular request. This lab keeps those claims separate: each
transcript row records one request result, while the view reports the current
endpoint count. Pod identity appears only when the response's UID and name
match an observed Pod; otherwise the transcript says **unknown**.

```k8s-cluster
name: traffic
fixture: selector-match
```

```k8s-view
cluster: traffic
title: Service and ready endpoints
```

Start the cluster in the view, then send one request or six requests in
sequence. The transcript is shared with this cluster's other views. A six
request batch waits for each request to finish before sending the next, stops
on its first error, and retains no more than six results. A single request
appends to the history; a new batch starts a fresh transcript.

```k8s-traffic
cluster: traffic
title: One request, then a bounded sequence
```

Errors are recorded as results and do not erase an earlier success. After an
error, use **Retry one request** to try again. **Reset cluster** closes the
article's cluster instances and clears their request history. Requests remain
unavailable while a cluster operation is in progress or its latest mutation
has not converged.

## Zero matching endpoints

The second fixture keeps the same workload but changes the Service selector.
After the empty EndpointSlice is observed, a request demonstrates the resulting
connection refusal. No Pod is attributed to that failed response.

```k8s-cluster
name: traffic-mismatch
fixture: selector-mismatch
```

```k8s-view
cluster: traffic-mismatch
title: Service with no matching endpoints
```

```k8s-traffic
cluster: traffic-mismatch
title: Record the refusal
```

Without JavaScript, the article retains clearly labeled recorded examples;
they are not live cluster results. EndpointSlice membership does not identify
the Pod that answered. This experiment makes no claims about traffic paths,
round-robin behavior, percentages, latency, production telemetry, or real
`kube-proxy` behavior.

For authoring details and the exact `k8s-traffic` fence fields, see the
[Kubernetes traffic transcript guide](/docs/guides/kubernetes-traffic-lab/).
