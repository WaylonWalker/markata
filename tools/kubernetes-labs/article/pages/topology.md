---
title: "Read a Service path in a live simulation"
description: "Explore Pod snapshots, Service selectors, endpoint counts, and simulated requests in two isolated browser clusters."
date: 2026-12-08
published: true
slug: topology
tags: [kubernetes, networking]
---

A Kubernetes Service does not route to every Pod in a cluster. It selects Pods
by label, then publishes the matching endpoints. The compact view below shows
the two sides of that relationship as the adapter can observe them.

The healthy cluster's fixture Service selector uses `app: web`. The incident
cluster uses the same web workload, but its Service selector uses `app: missing`.
Start both clusters to compare their Service and Pod snapshots.

```k8s-topology
cluster: healthy
title: Healthy Service
```

```k8s-topology
cluster: incident
title: Selector mismatch
```

## Send the same simulated request

Each Send button makes the same fixed NodePort request against its own
independent cluster. The view records the engine's result. A ready endpoint
count is a count only: the adapter does not expose which Pod each endpoint
references.

The healthy fixture should return HTTP 200. The incident fixture can return
`ECONNREFUSED` after the EndpointSlice reports zero ready endpoints. That result
does not tell us why a production cluster failed, and this exercise does not
model probes or incident telemetry.

## Repair the incident Service

Change the incident Service selector to `app: web`, then inspect that same
cluster again. All mounted views named `incident` share one live state store.
The later topology is another view of the running cluster, not a new instance.

```k8s-action
cluster: incident
operation: repair-selector
```

```k8s-topology
cluster: incident
title: Recheck the repaired Service
```

The compact view below reads the same cluster store. It should show the same
endpoint count and the result of a request sent from either topology above.

```k8s-view
cluster: incident
title: Shared incident-cluster state
```

Send another simulated request from either incident view. The Service should
report two ready endpoints and the request should return HTTP 200. Reloading
the page starts both independent fixtures from their initial configuration.

The displayed Pod names, phases, reported node names, selector value, endpoint
count, and HTTP result come from the fixed Webernetes fixtures. Pod labels and
per-Pod routes are not exposed, so this view does not claim which Pods the
Service selected. This is a simulated lab, not a connection to a real
Kubernetes cluster.

```k8s-cluster
name: healthy
fixture: selector-match
```

```k8s-cluster
name: incident
fixture: selector-mismatch
```
