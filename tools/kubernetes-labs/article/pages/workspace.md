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
and the Service selector `app` value `web` or `missing`. The simulated
read-only command subset supports `kubectl get` for Pods, Deployments,
ReplicaSets, Services, and EndpointSlices, including `-o yaml` and `-o json`,
plus `kubectl describe pod NAME`. List wrappers in YAML or JSON are formatting
envelopes; their items come from the observed cluster snapshots. Other
resources, verbs, flags, and command forms are unsupported and reported
explicitly. This is not the official kubectl binary.

The editor starts with standard block-style YAML and also accepts the earlier
compact flow-map form. Keep the fixed Deployment and Service documents in the
shown order and indentation. Write replicas as unsigned base-10 digits from 1
through 5; fractions, exponents, signs, and alternate numeric notation are
rejected. Use spaces, not tabs. Blank lines and comments are allowed; extra
documents, fields, aliases, and unsupported syntax are rejected.

The workspace map follows Edit, Apply, Observe, `kubectl`, and Request. Apply
controls the visible YAML draft; it does not report success until snapshots
confirm the desired resources. Run the simulated read-only commands from the
disclosure directly after the editor. Their output comes from the same
observed snapshots shown in the resource map; it appears before the collapsed
Original YAML disclosure. The horizontal scroll hint appears only when the
output is wider than its viewport. The Service request result stays visible
beside the Service, so the concise editor status does not repeat it.
