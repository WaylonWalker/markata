---
title: "A Safe Map of a Sample Storefront"
description: "Explore a sanitized, version-pinned Kubernetes manifest snapshot without connecting to a cluster."
date: 2026-12-08
published: false
tags:
  - kubernetes
  - documentation
  - labs
---

# A Safe Map of a Sample Storefront

This page maps two services from a static snapshot of Google’s Online Boutique
sample application. It uses checked-in manifests from the pinned
[`v0.10.7` release](sources.md), with cluster-specific details removed.

> **This is not live cluster discovery.** Markata does not connect to a
> Kubernetes API, read kubeconfig, or inspect a running cluster. The diagram
> and manifest excerpt describe the sanitized files in this repository. They
> can be reviewed offline and do not change when a cluster changes.

## The slice we are mapping

```text
Conceptual in-cluster caller ──▶ frontend Service (ClusterIP)
                                  └── selects app=frontend ──▶ frontend Pods
frontend Deployment ──controls──▶ frontend ReplicaSet
frontend ReplicaSet ──manages──▶ frontend Pods

frontend Pods ──declared address──▶ productcatalogservice Service (ClusterIP)
                                      └── selects app=productcatalogservice
                                          ──▶ productcatalogservice Pods
productcatalogservice Deployment ──controls──▶ productcatalogservice ReplicaSet
productcatalogservice ReplicaSet ──manages──▶ productcatalogservice Pods
```

The first caller is conceptual and in-cluster; it is not a browser request.
The snapshot has no Ingress or LoadBalancer resource, so this map does not show
how an external user would enter the application. Both Services shown are
ClusterIP Services.

The pinned frontend Deployment declares
`PRODUCT_CATALOG_SERVICE_ADDR=productcatalogservice:3550`. That configuration
names the catalog Service; it is not evidence of observed network traffic.
This map keeps the frontend and product catalog path because it makes two
Deployment-to-Service relationships visible without copying the entire
application. The snapshot at
[`fixtures/online-boutique-topology.yaml`](fixtures/online-boutique-topology.yaml)
omits the environment variable, so the dependency label in the diagram comes
from the [pinned upstream release manifest](https://github.com/GoogleCloudPlatform/microservices-demo/blob/5b608cb1dfe317d05e4f1bb8c99b7618452fde87/release/kubernetes-manifests.yaml),
not from the sanitized fixture or runtime traffic.

## Read the labels before the arrows

For each Service, compare `spec.selector` with the Pod template labels under
the corresponding Deployment. In the selected resources, `app: frontend`
matches `app: frontend`, and `app: productcatalogservice` matches
`app: productcatalogservice`. That agreement is what makes each Service
eligible to select the Pods created by its Deployment.

This static map can show declared relationships. It cannot prove that any Pod
is scheduled, ready, reachable, or serving requests now. Those are runtime
observations and require a separate, authorized source of current data.

## Safety and scope

- The fixture comes from an immutable upstream revision recorded in
  [`sources.md`](sources.md).
- Image references are replaced with `example.invalid` placeholders.
- Environment values, service accounts, probes, annotations, and cluster
  identity details are omitted.
- The YAML has valid Kubernetes resource structure, so a cluster could accept
  it. Do not apply it: placeholder images will fail to pull, and omitted
  configuration means the sample app cannot run as shipped.
- It is not a copy of anyone’s live cluster state, and it contains no credentials.

The current browser engine does not execute Online Boutique images or its gRPC
calls. This article is a documentation map only. For an engine-backed request
experiment, use the separate, explicitly simulated selector example.
