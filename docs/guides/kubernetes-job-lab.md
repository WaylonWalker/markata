---
title: "A finite Job teaching lab"
description: "Show observed Pod exits beside bounded Markata Job model status."
date: 2026-12-12
published: true
tags:
  - documentation
  - kubernetes
---

Author a self-contained **finite Kubernetes Job lab** (`k8s-job`) that pairs observed Pod exits with bounded Markata Job status (`completions`, `parallelism`, `backoffLimit`).

!!! abstract "What you'll do & what you get"
    Use this guide to enable `experimental_kubernetes_labs`, write a `k8s-job` fence without a conflicting `k8s-cluster` definition, and configure success/failure outcomes and retry limits.

Enable the `experimental_kubernetes_labs` hook and write a self-contained
fence; do not add a `k8s-cluster` definition for the same name:

```k8s-job
name: batch
outcome: success
completions: 1
parallelism: 1
backoffLimit: 2
```

Start allocates an isolated simulated engine. Advance moves its clock by
250 ms and awaits the teaching coordinator. Reset removes the engine and
its terminal Pods. The scene displays teaching-registry YAML, observed
UID-keyed native engine Pods as stable Attempt 1/2/3 cards, a shared timeline,
and the latest 16 distinct evidence changes. Identity hues persist through
phase changes; full Pod names and UIDs appear only in the evidence ledger.
Without JavaScript the YAML and explanation remain available.

The primary counter ticks only when an exit is observed. Each attempt has a
solid phase chip; terminal chips include the exit code. A retry appears as a
new card, never a relabeling of an earlier attempt. The timeline uses one row
per attempt and exit marker pills. Its timestamps are observed **clock-step
boundaries**, not exact kubelet start or exit instants. Reduced motion removes
entrance, running and counter effects while preserving all evidence.
Each demo engine gets a distinct trusted seed, so independent examples do not
display identical seeded Pod UIDs. The fence does not accept an authored seed.

`outcome: failure` selects a trusted image that exits 1 instead of 0.
It retries until failures exceed `backoffLimit`, then publishes a Markata
Failed condition. Success publishes Complete after `completions` observed
exit-0 Pods. The images wait 1000 simulated milliseconds after starting;
engine scheduling and status observation also take simulated time.

Optional `title` asks the scene's question. Defaults are success, one
completion, parallelism one and backoffLimit two. Completions accepts 1–4,
parallelism 1–2 up to completions, and backoffLimit 0–5. Completions plus
backoffLimit must not exceed six: each generation reserves all possible
attempts before creating Pods. Two named labs per scope are supported.
For four successful completions with at most two active Pods, set
`completions: 4`, `parallelism: 2`, `backoffLimit: 2`.

The model keeps every active Pod inside the retry budget, so it can run fewer
Pods at once than `parallelism` allows. With `backoffLimit: 0` it starts one Pod
at a time even if `parallelism` is 2, because a second active Pod could fail
after the first failure already ended the Job.

This is **Markata model status**, not native Kubernetes Job status.
Pods use `restartPolicy: Never`; no native Job object, synthetic owner
reference, OCI execution, arbitrary template, indexed Job, TTL or retry-delay
policy is supported. Model counters derive only from owned UID terminal
observations with matching exit codes. Terminal history is at most six Pods,
retained until reset; duplicate observations cannot consume new attempts.
Repeated Advance actions and watch storms count against the unchanged
64-unit work budget and 120-second simulated lifetime. Exhaustion closes
the generation explicitly; reset to begin again.

See [Teaching models](/docs/guides/kubernetes-teaching-models/) for the provenance and
budget contract and [Readiness scenes](/docs/guides/kubernetes-readiness-lab/) for
long-running workloads.
