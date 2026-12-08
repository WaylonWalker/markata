---
title: "The Service That Couldn’t Find the Store"
description: "Learn how Deployment labels and Service selectors connect a Kubernetes request path."
date: 2026-12-08
published: false
tags:
  - kubernetes
  - tutorial
  - labs
---

# The Service That Couldn’t Find the Store

A storefront can have healthy Pods and still be unreachable. The missing link
is often a Service selector that no longer matches the labels on those Pods.
We’ll trace that link with a small HTTP simulation inspired by the frontend in
[Online Boutique](sources.md). The simulation teaches Kubernetes object
relationships; it does not run the Online Boutique application.

> **Lab status:** The Markata article renderer and authoring syntax are not
> implemented yet. The panel below describes the intended interaction. In the
> current runtime spike, Webernetes models a Deployment, Pods, a NodePort
> Service, and a fixed HTTP response from a registered simulated image. No
> application container executes. The spike's runtime test could not run in
> this checkout because `@ngrok/webernetes` is not installed, so this behavior
> still needs execution evidence before it is presented as a working lab.

## Start with the request path

The Deployment asks for two replicas. Each Pod template carries the label
`app: web`. The Service selects `app: web` and forwards port 80 to port 8080.
The controller creates Pods from the Deployment template; the Service finds
matching Pods through the selector.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  replicas: 2
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      labels:
        app: web
    spec:
      containers:
        - name: web
          image: markata/http:1.0 # Registered simulation image; no container is launched.
          ports:
            - containerPort: 8080
---
apiVersion: v1
kind: Service
metadata:
  name: web
spec:
  type: NodePort
  selector:
    app: web
  ports:
    - port: 80
      targetPort: 8080
      nodePort: 31003
```

The image name is registered by the lab fixture. It serves the same short
response for every request. It is a teaching stand-in, not a store frontend,
and the response does not come from an OCI image.

## Break one relationship

In a second fixture, change only the Service selector to `app: missing`. The
Pods keep their `app: web` labels. The Service has no matching backend, so the
lab request fails. Compare that result with the healthy fixture, where the
selector is `app: web`.

**Intended lab controls:** start the healthy or selector-mismatch fixture,
send one request, inspect the Pod labels and Service selector, then reset. The
current adapter chooses the mismatch when a cluster is created; it cannot edit
the Service in a running cluster. A later renderer may add safe manifest edits
if the runtime supports them. It should report only the engine's request result
and Pod snapshot, with a visible `simulated` label. It should not invent HTTP
latency, CPU, user traffic, or production health metrics.

## What this experiment teaches

- A Deployment selector connects a Deployment to its Pods.
- A Service selector independently chooses backend Pods by label.
- Healthy Pods do not guarantee a working request path.
- Scaling the Deployment changes the number of matching Pods, not the label
  rule used by the Service.

The experiment narrows Kubernetes to a small, observable contract. It does not
model every scheduler, network policy, proxy, or container behavior in a real
cluster. Use the pinned Online Boutique snapshot for a broader static service
map in [the next example](02-static-cluster-map.md).
