---
title: "Running is not Ready"
description: "Watch one Pod start, take traffic, fail its readiness probe, and come back, all driven by a simulated cluster in your browser."
date: 2026-12-12
published: true
slug: running-not-ready
tags: [kubernetes, health-checks]
---

`kubectl get pods` can say **Running** while your Service still sends that
Pod nothing. That is not a bug. Kubernetes tracks two separate facts: whether
the container process started, and whether the application inside said it
can take traffic. This article separates the two with one small workload.

## One Pod, two questions

The Deployment below asks for a single Pod. The scheduler assigns it to a
node, the kubelet starts the container, and the Pod's phase moves from
`Pending` to `Running`. That only means the process is up.

The Pod also has a readiness probe: once a second, the kubelet sends
`GET /readyz` to port 8080. Only after a probe passes does the Pod's `Ready`
condition become `True`. Start the cluster and watch the gap between the two.

```k8s-scene
cluster: opening
moment: lifecycle
```

Each step appears only after the engine reports it. The times in **Observed
evidence** are measured from the moment you started the cluster. The last
step matters most for what comes next: once the Pod is `Ready`, its address
is published in the Service's EndpointSlice.

## A Service only sends traffic to Ready Pods

A Service selects Pods by label. Here, the selector is `app: web`, which this
Pod always matches. Matching is not enough. The Service routes only to
endpoints marked ready, and the readiness probe decides that mark.

Send traffic below. Each dot is one real simulated request to the node's
port 31003. The dot ends at the Pod that the response says answered it. If
the response does not name a Pod we can match, the dot stops at the Service
and says so. If you start traffic before the Pod is Ready, the first
requests are refused.

```k8s-scene
cluster: opening
moment: traffic
```

The faint dashed line shows that the selector matches. The solid line is the
endpoint. Requests follow only the solid line.

## When readiness fails, the Pod keeps running

Now make `/readyz` return HTTP 503. Traffic keeps flowing while this
happens, so you can see the order of events. The probe input changes first.
A request can still succeed for a moment, until the next probe runs. Then
the `Ready` condition becomes `False`, the endpoint is removed, and new
requests are refused at the Service.

```k8s-scene
cluster: opening
moment: probe
```

Look at what did not change. The Pod stays `Running`, its restart count stays
at zero, and its UID is the same before and after. Kubernetes did not kill or
replace anything. It stopped sending traffic until the probe passed again.
Restore the probe and the same Pod returns to the endpoint list.

All three views share one cluster named `opening`, so **Start over** in any
of them restarts all three. The workload is a fixed fixture; you cannot edit
it here.

```k8s-cluster
name: opening
fixture: readiness-probe
```
