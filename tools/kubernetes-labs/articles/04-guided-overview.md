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

> **Guide status:** This is an interaction design for a future article. The
> current spike has no scroll-state authoring, synchronized buttons, or shared
> article view. The spike code defines a fixed HTTP response behind an
> engine-modeled Deployment and Service, but its runtime dependency is not
> installed here, so that behavior has not been executed in this checkout.

## 1. The storefront asks for copies

A Deployment describes the number of copies it wants and the labels to place
on each Pod. In this guide, imagine two copies of the frontend. Each copy has
the label `app: web`.

**Future guided control:** `Show the two Pods` would focus the matching Pods in
the topology view. The prose stays in place and explains what changed. The view
would use simulated Pod state, with a visible label beside it.

## 2. The Service looks for a label

A Service does not know that a Pod is “the frontend” because of its name. It
selects Pods by labels. When its selector is `app: web`, it can choose the two
Pods from step one.

**Future guided control:** `Show the Service path` would highlight the Service
and its matching Pods. Readers could follow the path without operating a
terminal or reading generated metrics.

## 3. Change the selector

Now change the Service selector to `app: missing`. The Pods still exist. Their
labels have not changed. The Service no longer finds them, so the simulation's
fixed HTTP request fails. Restore `app: web` and try again.

**Future guided control:** `Break the match` and `Restore the match` would
change the same lab state that the topology and request view display. A reset
button would return the selector to its starting value.

## What this guide can and cannot show

The intended interaction is a teaching model for labels, Services, and one
request path. It is not a live Online Boutique site. It does not run app
containers, emulate `kubectl` or K9s, or produce real latency, request volume,
or cluster health data. The prose is the primary explanation; controls should
add context, remain keyboard operable, and work on narrow screens without
requiring animation or hover.

This guide is less detailed than the [hands-on selector walkthrough](01-service-selectors.md).
It is meant to make the first mental model clear before a reader opens manifests.
