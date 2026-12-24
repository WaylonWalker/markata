---
title: "Explore Kubernetes Pod self-healing"
description: "Use the fixed Kubernetes lab to observe Pod deletion and replacement."
date: 2026-12-11
published: true
tags:
  - kubernetes
  - labs
---

Walk through **Kubernetes Pod self-healing** in a fixed side-by-side lab—deleting an observed Pod, watching informer evidence of replacement, and comparing UIDs against a read-only reference cluster.

!!! abstract "What you'll do & what you get"
    Use this guide to run the self-healing experiment, inspect full Pod UIDs in the Observed resource inspector, and compare `kubectl get pods` / `kubectl describe pod` output before and after deletion.

The [self-healing article source](https://github.com/WaylonWalker/markata/blob/main/tools/kubernetes-labs/article/pages/self-healing.md) shows a fixed Kubernetes engine
replace an observed Pod after deletion. Start the experiment and reference
clusters independently. In the experiment map, select **Delete** on an
observed Pod. The map waits for informer evidence that the old UID disappeared
and a Pod with a new UID appeared.

Expand **Observed resource inspector** to read the full Pod UIDs in the
snapshots. For the read-only reference lane, run the simulated `kubectl get
pods`, then `kubectl describe pod NAME` using the displayed Pod name. Compare
the UID in the describe output before and after the experiment. Compare each
UID only within its own cluster. Its Pod UID should remain unchanged.
A replacement Pod has a new identity. This is different from a container
restart inside the same Pod.

The map's **Reset** returns only the experiment cluster to its stopped
baseline. Reload the page to close and reset both article clusters. Without
JavaScript, the page retains its explanation and shows disabled Start and
Reset labels with a JavaScript-required message.

This fixed simulation does not measure traffic or promise uninterrupted
service. It does not expose desired replica counts or owner references, and it
does not connect to a real Kubernetes cluster.
