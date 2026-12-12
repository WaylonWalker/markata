---
title: "Running is not Ready"
description: "Watch two Pods start, share traffic, and see one fail its readiness probe while the other carries the load, all simulated in your browser."
date: 2026-12-12
published: true
slug: running-not-ready
tags: [kubernetes, health-checks]
---

`kubectl get pods` can say **Running** while your Service sends that Pod
nothing. That is not a bug. Kubernetes tracks two separate facts: whether the
container process started, and whether the application inside it says it can
take traffic. This article separates the two with one small workload of two
Pods.

## Two Pods, two questions

The Deployment below asks for two Pods. The scheduler picks a node for each.
The kubelet on that node starts the container, and the Pod's phase moves from
`Pending` to `Running`. That only means the process is up.

Each Pod also has a readiness probe. Once a second, the kubelet sends
`GET /readyz` to port 8080. The Pod's `Ready` condition becomes `True` only
after a probe passes. Start the cluster and watch for the gap: each kubelet's
probe flies to its Pod, and only then does the lamp light.

```k8s-scene
cluster: opening
moment: lifecycle
```

Each step appears only after the engine reports it. The node lanes are the
cluster's real nodes, and each Pod lands on the node the scheduler chose. The
times in **Observed evidence** are measured from the moment you pressed Start.
Once a Pod is `Ready`, its address is published in the Service's
EndpointSlice. That is the step everything else depends on.

## A Service only sends traffic to Ready Pods

A Service selects Pods by label. Here, the selector is `app: web`, which both
Pods always match. Matching is not enough. The Service routes only to
endpoints marked ready, and the readiness probe decides that mark.

Send traffic below. Each packet is one real simulated request to the node's
port 31003. It ends at the Pod that the response says answered it. The tape
underneath gives each Pod its own row, so you can see the two Pods take turns.
If you send traffic before both Pods are Ready, the early requests are refused
or all go to the one Pod that is ready.

```k8s-scene
cluster: opening
moment: traffic
```

A faint dashed line means the selector matches. A solid wire is a published
endpoint. Requests follow only the solid wires.

## When one probe fails, traffic moves

Now make one Pod's `/readyz` return HTTP 503. Use the **Fail probe** button on
either Pod. Traffic keeps flowing while this happens, so you can watch the
order of events. The probe input changes first. A request can still reach that
Pod for a moment, until its kubelet runs the next probe. Then the probe comes
back red, the `Ready` condition becomes `False`, the endpoint wire unplugs, and
every new request goes to the other Pod.

```k8s-scene
cluster: opening
moment: probe
```

Look at what did not change. The failing Pod stays `Running`, its restart count
stays at zero, and its UID is the same before and after. Kubernetes did not
kill or replace anything. It stopped sending that Pod traffic until a probe
passed again. Nothing was refused, because the other Pod was Ready the whole
time.

## The same traffic, side by side

To see the effect cleanly, run two identical clusters with the same request
schedule. The left cluster is left alone. In the right cluster, fail one Pod's
probe. The counters underneath each cluster show who answered.

```k8s-scene
cluster: opening
baseline: steady
moment: compare
```

On the left, both Pods keep answering in turn. On the right, the answers move
to one Pod and the error count stays at zero. Readiness did not make the
failing Pod better. It kept clients away from it.

The first three views share the cluster named `opening`, which is also the
right side of this comparison. **Start over** restarts only the clusters that
view uses. The workload is a fixed fixture; you cannot edit it here.

```k8s-cluster
name: opening
fixture: readiness-pair
```

```k8s-cluster
name: steady
fixture: readiness-pair
```
