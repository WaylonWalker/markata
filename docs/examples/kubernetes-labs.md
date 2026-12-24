---
title: "Kubernetes teaching labs: a two-lab gallery"
description: "An example lesson that embeds two experimental Kubernetes teaching labs: a Service selector repair and a parallel Job, with links to every lab guide."
date: 2026-12-24
published: true
slug: /docs/examples/kubernetes-labs/
tags:
  - documentation
  - examples
  - kubernetes
---

This is an example lesson page. It places two of Markata's experimental
Kubernetes teaching labs next to the prose that explains them. Each lab runs
a small simulated engine in your browser when you press **Start**. Nothing
connects to a real cluster, and nothing here is `kubectl`.

The labs need the `experimental_kubernetes_labs` hook, which this docs site
enables. Each guide below covers one lab in depth; this page shows how two of
them sit together in one article.

## Lab 1: why does the Service refuse connections?

A Deployment runs Pods labeled `app: web`. The Service selects `app: missing`,
so it has no endpoints. Start the cluster, then send a request.

```k8s-topology
cluster: shop
title: Service selector and Pod placement
```

The request fails because the EndpointSlice is empty. Now repair the selector
so it matches the Pods:

```k8s-action
cluster: shop
operation: repair-selector
```

Send another request. It succeeds after the endpoint count matches the number
of Ready Pods.

```k8s-action
cluster: shop
operation: request
```

```k8s-cluster
name: shop
fixture: selector-mismatch
```

:::: md-source {data-label="Markdown source for lab 1"}

````markdown
```k8s-topology
cluster: shop
title: Service selector and Pod placement
```

```k8s-action
cluster: shop
operation: repair-selector
```

```k8s-action
cluster: shop
operation: request
```

```k8s-cluster
name: shop
fixture: selector-mismatch
```
````

The topology, both actions, and the cluster share one store because they
use the same `cluster` name. The definition can come after its views.

::::

## Lab 2: four thumbnails, two at a time

A Job resizes four images. It may run two Pods at once and retry twice.
Start the lab, then **Advance 250 ms** until four exits are observed.

```k8s-job
name: thumbnails
title: "How many Pods run at once?"
outcome: success
completions: 4
parallelism: 2
backoffLimit: 2
```

The counter moves only when an exit is observed. The Job conditions come from
the Markata teaching model, not from a native Kubernetes Job.

:::: md-source {data-label="Markdown source for lab 2"}

````markdown
```k8s-job
name: thumbnails
title: "How many Pods run at once?"
outcome: success
completions: 4
parallelism: 2
backoffLimit: 2
```
````

A Job lab is self-contained: do not add a `k8s-cluster` for it. Change
`outcome` to `failure` to watch the retries run out.

::::

## Every lab

A page can run at most two lab engines at a time, so each lab has its own
guide.

::: md-grid {data-columns="3" data-gap="lg"}

:::: md-card
### [Selector lab](/docs/guides/kubernetes-selector-lab/)

Services, selectors, and endpoints. The lab used above.

::::

:::: md-card
### [Traffic lab](/docs/guides/kubernetes-traffic-lab/)

A transcript of six requests and which Pod answered.

::::

:::: md-card
### [Readiness lab](/docs/guides/kubernetes-readiness-lab/)

Probes, Ready Pods, and node loss.

::::

:::: md-card
### [Self-healing](/docs/guides/kubernetes-self-healing/)

Delete a Pod and watch a new UID replace it.

::::

:::: md-card
### [Job lab](/docs/guides/kubernetes-job-lab/)

Finite work, retries, and parallelism. The lab used above.

::::

:::: md-card
### [CronJob lab](/docs/guides/kubernetes-cronjob-lab/)

Schedules, skipped runs, and history limits.

::::

:::: md-card
### [Volume lab](/docs/guides/kubernetes-volume-lab/)

Claims, binding, and bytes that outlive a Pod.

::::

:::: md-card
### [Teaching models](/docs/guides/kubernetes-teaching-models/)

What the simulator models, and what it does not.

::::

:::
