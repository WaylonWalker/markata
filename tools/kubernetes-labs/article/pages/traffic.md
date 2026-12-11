---
title: "What a simulated Service request can tell you"
description: "Read request outcomes and endpoint counts without guessing which Pod answered."
date: 2026-12-10
published: true
slug: traffic
tags: [kubernetes]
---

A Service can have several ready endpoints and still give us very little
evidence about an individual request. This lab keeps those facts separate:
the result belongs to a request; the endpoint count describes the Service.
Recorded outcomes in the fallback are examples, not live values.

```k8s-cluster
name: traffic
fixture: selector-match
```

```k8s-view
cluster: traffic
title: Service and ready endpoints
```

Start the cluster in the view above. The compact transcript shares that
article-scoped cluster: **Send one** records one outcome, and **Send six**
records six sequential outcomes. The latest request remains visible in every
view of the same cluster. A destination appears only when the adapter reports
a Pod UID and name that both match a current Pod snapshot; otherwise it is
**Unknown**. Endpoint membership does not identify the Pod that answered.

```k8s-traffic
cluster: traffic
title: A request, then a bounded transcript
```

The renderer includes recorded, non-live examples when JavaScript is
unavailable. They are labeled in the static fallback.

## A selector with no ready endpoint

Here the Service selector does not match the fixture's Pods. The engine's
connection refusal is the observed result; it does not name a destination.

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
title: Observe the refusal
```

This page describes a browser simulation, not production traffic. It does not
show a traffic path, round-robin behavior, percentages, latency, node
placement, or real kube-proxy behavior. Without JavaScript, the recorded
examples above are explanatory only; they are not live values.
