---
title: "Postmortem: One workload, zero Service endpoints"
description: "A constructed SRE exercise compares an empty-endpoint failure with the same request after a Service selector repair."
date: 2026-12-08
published: true
slug: postmortem
tags: [kubernetes, sre, labs]
content_width: wide
---

> **Training exercise, not a historical incident.** No production impact,
> timestamps, request counts, or availability measurements are asserted here.
> The clusters and requests below run in a local simulation.

A Service can exist while selecting no Pods. In this exercise, the workload
Pods carry `app: web`, while the incident Service selects `app: missing`.
The lab shows the Service selector, ready endpoint count, and simulated
request result. It does not show a real Deployment rollout, readiness probe,
or production telemetry.

## Incident summary

The constructed change is a selector mismatch. The Service remains present,
but its ready endpoint count is zero. A request to the simulated Service
fails. The control cluster uses the same workload and request with a matching
selector.

::: md-columns

:::: md-card
### Incident path

`app: missing` selects no `app: web` Pods. Expected lab result: **0 ready
endpoints** and `ECONNREFUSED`.
::::

:::: md-card
### Control path

`app: web` matches the workload labels. Expected lab result: **2 ready
endpoints** and HTTP 200.
::::

:::

Start the incident cluster and inspect its endpoint count before sending the
first request.

```k8s-view
cluster: incident
title: Incident Service · live cluster state
```

```k8s-action
cluster: incident
operation: request
```

## Triage: compare the same request

The two clusters are independent. Start the control cluster, then trigger a
separate simulated request in each one. Compare the returned result and
endpoint count. The actions are manual and sequential; the article does not
run a synchronized replay or shared timeline. These are engine results from
this fixed fixture, not customer requests or sampled service-level metrics.

```k8s-view
cluster: control
title: Control Service · matching selector
```

```k8s-action
cluster: control
operation: request
```

The relevant configuration difference is small:

| Object | Label or selector |
| --- | --- |
| Workload Pod template | `app: web` |
| Incident Service | `app: missing` |
| Control Service | `app: web` |

Checking that a Deployment has ready replicas is not enough to prove a
Service has usable backends. Check the Service selector and its ready
endpoints as separate signals. This lab does not expose a Deployment status
or readiness-probe view.

## Recovery: restore the matching selector

Use the repair action on the incident cluster. It changes the simulated
Service selector to `app: web`; the cluster's other resources remain in place.
The earlier incident view and the view below share that cluster state.

```k8s-action
cluster: incident
operation: repair-selector
```

```k8s-view
cluster: incident
title: Incident Service · same live cluster state
```

Send the same request again. The endpoint count and response should now match
the control cluster.

```k8s-action
cluster: incident
operation: request
```

## Follow-up actions

- Review Service selectors beside the Pod template labels they are intended
  to select.
- Alert on Services with zero ready endpoints, using real cluster telemetry.
- Include a backend check in the incident runbook; a healthy rollout alone
  does not confirm that Service routing works.

Reset by reloading this article. The incident timeline is the exercise
sequence above; the lab does not record Kubernetes Events, wall-clock
durations, or historical traffic.

```k8s-cluster
name: control
fixture: selector-match
```

```k8s-cluster
name: incident
fixture: selector-mismatch
```
