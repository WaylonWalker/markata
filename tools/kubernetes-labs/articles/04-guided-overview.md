---
title: "A Store in Three Clicks"
description: "A calm, guided introduction to how Kubernetes connects a storefront request to Pods."
date: 2026-12-08
published: false
tags:
  - kubernetes
  - introduction
  - labs
---

# A Store in Three Clicks

You do not need to know Kubernetes commands to follow a request through a
cluster. Start with one question: when someone opens the storefront, which Pods
can answer?

> **Guide status:** The spike page code lays out a side-by-side comparison of
> independent healthy and broken fixtures. Its controls start both, send the
> same request, scale both, and close/reset them; separate panes show Pod
> snapshots and responses. Runtime behavior was not verified in this checkout.
> Scroll-state authoring and prose-synchronized controls are proposed work, not
> implemented features.

The comparison starts with identical Deployments and Pods labeled `app: web`.
The healthy Service selector is `app: web`; the broken Service selector is
`app: missing`. The broken fixture is a second cluster, not an edit to the
healthy cluster.

## 1. The storefront asks for copies

A Deployment describes the number of copies it wants and the labels to place
on each Pod. In this guide, imagine two copies of the frontend. Each copy has
the label `app: web`.

**Current control:** `Start clusters` creates both fixtures. Each pane shows
the simulated Pod snapshot. The prose explains the two replicas and their
labels.

## 2. The Service looks for a label

A Service does not know that a Pod is “the frontend” because of its name. It
selects Pods by labels. When its selector is `app: web`, it can choose the two
Pods from step one.

**Current control:** `Send request to both` makes the same simulated request
to each fixture. The response panes let readers compare the result while the
Pod snapshots remain visible. Those snapshots include Pod names, nodes, phase,
and readiness, but they do not include labels. The prose explains the fixture's
`app: web` selector; a label inspector is proposed work that needs adapter
support. The spike does not render a topology or edit manifests.

## 3. Change the selector

The broken fixture has Service selector `app: missing`, while its Pods still
carry `app: web`. The Service no longer finds them, so the simulated HTTP
request fails. Compare it with the healthy fixture, whose Service selector is
`app: web`.

The current spike creates those fixtures separately; it cannot change a
selector in place. `Close / reset` shuts down both fixtures. Starting again
recreates the same healthy/broken comparison; a recovery experiment can use the
healthy response as its control.

**Proposed future interaction:** `Break the match` and `Restore the match`
could edit the selector in one shared lab state if the runtime adds manifest
editing. A reset button could return that state to its starting value. These
controls are not available today.

## What this guide can and cannot show

The intended interaction is a teaching model for labels, Services, and one
request path. It is not a live Online Boutique site. It does not run app
containers, emulate `kubectl` or K9s, or produce real latency, request volume,
or cluster health data. The prose is the primary explanation; controls should
add context, remain keyboard operable, and work on narrow screens without
requiring animation or hover.

This guide is less detailed than the [hands-on selector walkthrough](01-service-selectors.md).
It is meant to make the first mental model clear before a reader opens manifests.
