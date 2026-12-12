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
Here, the Job is a Markata teaching model; its Pods run in the simulated
engine and actually exit. This is not a native Kubernetes Job controller.

## What makes a Job complete?

Start the Job, then advance the simulated clock in 250 ms steps.
Watch the same Pod UID move from Pending to Running to Succeeded.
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

The YAML beside the scene is the **teaching registry input**, not a manifest
to submit to Kubernetes. Markata creates each Pod with `restartPolicy: Never`
and a trusted finite simulation image. After one observed success, the model
publishes Complete and creates no more Pods.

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

Each exit is nonzero. Duplicate watch events do not add failures.
Once failures exceed `backoffLimit`, the **Markata model condition** is Failed.
The terminal Pods remain visible as evidence until Reset removes the isolated
engine. Open the evidence disclosure to compare names, UIDs and exit codes.

No JavaScript? The YAML and explanation remain the static lesson; no live
state is claimed. Reduced motion disables transition effects without hiding
evidence. These examples simulate finite work, not OCI execution, native Job
timing or production-cluster behavior.
