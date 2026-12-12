---
title: "A lost node does not take the Deployment with it"
description: "Stop a simulated worker, explicitly evict its Pods, and observe new identities landing on remaining nodes."
date: 2026-12-12
published: true
slug: node-loss
tags: [kubernetes, pods, controllers, self-healing]
---

Deleting [one Pod](/self-healing/) leaves its node available. Losing a node
changes the next question: **where can the replacement run?** This experiment
keeps the Deployment and Service alive while a worker disappears.

## Stop the worker, then watch the evidence

Start the cluster and wait for both Pods to become Ready. The lanes come from
the cluster's configured nodes; the evidence also observes actual **Node API
objects**, independently of Pod placement. Node-3 can be present even when it
has no workload Pods. Send traffic to see which current Pod UID answers.

Take **node-2 down**. The lesson performs three explicit steps:

1. Stop that simulated server, including its kubelet and workload listener.
2. Remove its Node API object so this engine's scheduler cannot select it.
3. Apply **Markata teaching eviction**: delete only the observed workload Pods
   on that node, with UID preconditions and zero grace.

```k8s-scene
cluster: recovery
moment: node-loss
```

```k8s-cluster
name: recovery
fixture: readiness-pair
```

**This is not native node-controller eviction.** Webernetes 0.6.1 has no
heartbeat-timeout or node-lifecycle eviction controller; its scheduler ignores
cordon and NotReady. Stopping a server or deleting a Node alone does not remove
the Pod objects. Markata explicitly performs the teaching deletion instead of
pretending to wait out a Kubernetes grace period.

## New identities, remaining nodes

After teaching eviction, the engine's native Deployment/ReplicaSet
reconciliation creates new Pods. The scheduler binds them to remaining Nodes.
The lost lane stays visible, the old UID disappears, and a replacement card
lands elsewhere with a **new UID**. Open **Observed evidence** to compare the
identities, Node absence, teaching steps and native readiness observations.
This is Pod replacement, not a container restart or migration of the old Pod.

When a replacement passes its readiness probe, its address enters the
Service's EndpointSlice. Send more traffic and compare the answering UID with
the current Pods. New traffic dispatches wait during node actions: the chart shows
observed requests before and after the change, not a promise of uninterrupted
service during failure.

## Restore without moving the Pods back

**Restore node-2** boots a fresh simulated server at the same fixed address
and recreates its Node object. Its Node UID changes; the already-running Pods
stay where they are. You can take node-3 down next to observe another
replacement. Taking an empty worker down evicts zero workload Pods, so it
should not manufacture a replacement.

Node-1 is deliberately not a failure target: this engine pins the control
plane there. At most one worker may be lost at a time. **Start over** tears
down this cluster and its listeners before starting a fresh generation.
Without JavaScript, the scene remains a labeled explanation; no buttons stop
anything. Nothing here contacts a real Kubernetes cluster.
