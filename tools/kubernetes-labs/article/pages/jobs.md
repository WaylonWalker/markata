---
title: "Jobs: finish the work, then stop"
description: "Observe finite Pod exits and a bounded Markata Job teaching controller."
date: 2026-12-12
published: true
tags:
  - kubernetes
  - teaching
---

A Deployment keeps work running. A Job asks for work to **finish**.
These demos run finite Pods in the simulated engine and count observed exits.

## What makes a Job complete?

Start the Job, then advance the simulated clock in 250 ms steps.
Watch Attempt 1 move from Pending to Running to Succeeded.
An API create response is not a completion: only an observed terminal Pod
with exit code 0 increases the success count.

```k8s-job
name: finish
title: "When is the Job complete?"
outcome: success
completions: 1
parallelism: 1
backoffLimit: 2
```

The success counter ticks up only when exit 0 is observed. The timeline
keeps Attempt 1's Running interval and exit marker; after Complete, no new
card appears. The YAML drawer shows the teaching registry input.

## When does retrying stop?

A failed Pod does not restart its container. The model creates a new Pod
with a new UID. Start this example and advance until three failed attempts
have been observed: the first try plus two retries.

```k8s-job
name: retry
title: "When does the Job stop retrying?"
outcome: failure
completions: 1
parallelism: 1
backoffLimit: 2
```

Each nonzero exit ticks the failure count up. Attempt 2 appears as a **new
card**, not a restart of Attempt 1. Once failures exceed `backoffLimit`, the
Job model is Failed. Open the evidence ledger for real Pod names and UIDs.
Reset removes the isolated engine and its terminal history.

No JavaScript? The recorded sequence and YAML remain. Reduced motion keeps
the state chips, counters and timeline. This is a Markata Job model, not
native Kubernetes Job timing or OCI execution.
