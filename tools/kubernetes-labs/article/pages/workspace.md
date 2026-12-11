---
title: "Change one Kubernetes field and inspect what the engine observes"
description: "A fixed-fixture Kubernetes lab with an admitted manifest editor and same-cluster command output."
date: 2026-12-09
published: true
slug: workspace
tags: [kubernetes]
---

A manifest describes desired state. The cluster controllers reconcile that
state over time. In this example, the article will let you edit only two
admitted fields and compare the applied value with observations from the
simulated engine.

The workspace uses the same article-scoped cluster store as the other
Kubernetes views. Its command panel is a clearly labelled simulated subset;
it does not run the `kubectl` binary or contact a real cluster.
The YAML change surface and simulated command input live in each
`k8s-workspace` placement; they are not separate fences in this slice.

```k8s-cluster
name: workspace
fixture: selector-match
```

```k8s-workspace
cluster: workspace
fixture: selector-match
```

Watch the same workload and routing evidence later in the explanation:

```k8s-topology
cluster: workspace
title: Pods observed by the same cluster
```

The same cluster can be placed again beside a later explanation. Both workspaces
read and update one article-scoped store.

```k8s-workspace
cluster: workspace
fixture: selector-match
title: Inspect the same cluster here
```

The separate request control also reads this cluster's current state:

```k8s-action
cluster: workspace
operation: request
```

The static version above is intentional. JavaScript is required for the
simulation. The live editor will admit Deployment replicas from 1 through 5
and the Service selector `app` value `web` or `missing`. Other YAML fields,
resources, verbs, flags, and command forms are unsupported and must be
reported explicitly.

The workspace map follows Edit, Apply, Observe, `kubectl`, and Request. Apply
controls the visible YAML draft; it does not report success until snapshots
confirm the desired resources. Run `kubectl get pods` from the simulated
command disclosure directly after the editor. Its observed Pod output appears
there, before the collapsed Original YAML disclosure, so you can compare the
edited manifest with the Pods reported by the same cluster. The Service
request result stays visible beside the Service.
