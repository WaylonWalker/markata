---
title: "When a Service selects no Pods"
description: "A Service with zero matching endpoints refuses the request. Matching its selector to the Pod labels restores HTTP 200 in the simulation."
date: 2026-12-08
published: true
slug: selector
tags: [kubernetes]
---

Two Pods serve HTTP with the label `app: web`. Their Service looks for
`app: missing`. A request can reach the Service port and still find no
backend. Start the rollout cluster to inspect that gap.

```k8s-view
cluster: rollout
title: Where does the Service send traffic?
```

```k8s-action
cluster: rollout
operation: request
```

## Follow the selector

The Deployment puts `app: web` on each Pod. The Service applies its own
selector when Kubernetes builds the list of endpoints. With zero matching
endpoints, the simulated NodePort request returns `ECONNREFUSED`.

Compare a second cluster with the same mismatch. Start it before the repair
and leave it running. Its endpoint count gives you a control for the change.

```k8s-cluster
name: control
fixture: selector-mismatch
```

```k8s-view
cluster: control
title: Unchanged comparison Service
```

## Repair the rollout

Change the rollout Service selector to `app: web`. The two existing Pods
now match. Watch the ready endpoint count below, then send another request.

```k8s-action
cluster: rollout
operation: repair-selector
```

```k8s-view
cluster: rollout
title: Check the request path again
```

```k8s-action
cluster: rollout
operation: request
```

The repaired Service returns HTTP 200. Scroll back to the first view to see
the same result. The control Service still has zero endpoints.

```k8s-cluster
name: rollout
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: web}
spec:
  replicas: 2
  selector: {matchLabels: {app: web}}
  template:
    metadata: {labels: {app: web}}
    spec:
      containers: [{name: web, image: "markata/http:1.0"}]
---
apiVersion: v1
kind: Service
metadata: {name: web}
spec:
  type: NodePort
  selector: {app: missing}
  ports: [{port: 80, targetPort: 8080, nodePort: 31003}]
```
