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

```k8s-cluster
name: workspace
fixture: selector-match
```

```k8s-workspace
cluster: workspace
fixture: selector-match
```

The same cluster can be placed again beside a later explanation. Both workspaces
read and update one article-scoped store.

```k8s-workspace
cluster: workspace
fixture: selector-match
title: Inspect the same cluster here
```

The static version above is intentional. JavaScript is required for the
simulation. The live editor will admit Deployment replicas from 1 through 5
and the Service selector `app` value `web` or `missing`. Other YAML fields,
resources, verbs, flags, and command forms are unsupported and must be
reported explicitly.
