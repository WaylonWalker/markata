---
title: "A deleted Pod returns with a new identity"
description: "Observe a fixed Kubernetes engine delete one Pod and its controller create a replacement."
date: 2026-12-11
published: true
slug: self-healing
tags: [kubernetes, pods, controllers]
---

A controller can replace a deleted Pod to bring its workload back to its
configured state. Follow one Pod through deletion, then compare the observed
Pod snapshots. The replacement is a new Pod with a different UID; it is not a
container restart.

The experiment and reference are separate fixed-fixture clusters. Start them
independently. Pod names can match across separate clusters; compare UIDs,
not names, and only within each cluster. Delete one observed Pod in the
experiment map. Expand **Observed resource inspector** before deletion to note
the selected Pod UID. After replacement settles, compare the snapshots: the
deleted UID is absent and a different UID is present. The map waits for the
replacement observation. The read-only reference lane should keep its Pod
UID, while its readiness and EndpointSlice observations may settle after
startup. Reset in the map closes the experiment
cluster only and returns that lane to its stopped baseline. Reload the page to
close and reset both article clusters.

```k8s-cluster
name: healing
fixture: selector-match
```

```k8s-cluster
name: reference
fixture: selector-match
```

```k8s-workspace
cluster: healing
fixture: selector-match
part: map
title: Pod deletion experiment
```

```k8s-topology
cluster: reference
title: Reference lane · readiness may settle
```

Start the reference lane, then use its simulated terminal to inspect the
observed Pod UID. Run `kubectl get pods`, then `kubectl describe pod NAME`
using the Pod name from the first command. Compare this read-only evidence
before and after deleting the experiment Pod.

```k8s-kubectl
cluster: reference
fixture: selector-match
title: Reference Pod evidence
```

The map and topology are backed by separate clusters. Compare UIDs only within
their own cluster. The reference Pod identity stays the same, while its
readiness and EndpointSlice observations can still settle after startup. The
evidence is the fixed engine's informer snapshots and the real Pod deletion
operation. This article does not measure traffic, promise uninterrupted
service, or report desired replica counts.

Without JavaScript, this page remains an explanation of the experiment. The
generated fence includes disabled Start and Reset labels with a JavaScript
required explanation; they do not perform actions. The lab does not contact a
real Kubernetes cluster. Map Reset returns the experiment lane to baseline.
Reload the page to reset both article clusters.

## When the node is lost too

Continue with [the node-loss lesson](/node-loss/) to take a non-control-plane
worker down, watch Markata's explicit teaching eviction remove affected
Pods, and compare new UIDs on remaining nodes. That scene distinguishes the
stopped server, observed Node absence, native replacement and restore;
it does not claim this engine implements native node-lifecycle eviction.
