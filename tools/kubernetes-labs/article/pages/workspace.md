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
The YAML editor, simulated command runner, topology, and request transcript
are placed beside the explanation they support. Every placement below uses
the same `workspace` cluster and shares its observations.

```k8s-cluster
name: workspace
fixture: selector-match
```

Start the named cluster once. The editor and command placements below do not
create independent clusters:

```k8s-action
cluster: workspace
operation: start
```

```k8s-workspace
cluster: workspace
fixture: selector-match
view: editor
title: Edit and apply one admitted field
```

Edit only the replica count (1–5) or Service selector (`web` or `missing`).
Apply submits the editor draft; the cluster view and later command output show
what the simulation actually observed.

```k8s-workspace
cluster: workspace
fixture: selector-match
view: commands
title: Query observed resources
```

Watch the same workload and routing evidence between edits:

```k8s-topology
cluster: workspace
title: Pods observed by the same cluster
```

The editor placement can delete one Pod from the current observed snapshot.
The engine then creates a replacement, which appears in the command and
topology views with a new observed identity.

The editor can also stand alone when a page does not need the combined
resource view:

```k8s-workspace
cluster: workspace
fixture: selector-match
view: editor
title: Apply the next change
```

The editor and command runner are independent Markdown placements. Their
editor draft, applied configuration, and observed resources remain distinct
states in one article-scoped store. The combined workspace fence remains
available for articles that prefer a single placement.

The traffic transcript also reads and updates this cluster's same store.
After changing the selector to `missing`, send a request to observe the real
engine refusal; then restore `web` and send again.

```k8s-traffic
cluster: workspace
title: Send one request or six in sequence
```

Reset after the walkthrough to close this same cluster and clear its observed
state:

```k8s-action
cluster: workspace
operation: reset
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

The workspace map follows Edit, Apply, Observe, `kubectl`, and Request. Apply
controls the visible YAML draft; it does not report success until snapshots
confirm the desired resources. Run the simulated read-only commands from the
disclosure directly after the editor. Their output comes from the same
observed snapshots shown in the resource map; it appears before the collapsed
Original YAML disclosure. The horizontal scroll hint appears only when the
output is wider than its viewport. The Service request result stays visible
beside the Service, so the concise editor status does not repeat it.
