---
title: "Volumes: the bytes outlive the Pod"
description: "Three questions about teaching claim binding, retained bytes and one attached writer."
date: 2026-12-12
published: true
tags:
  - kubernetes
  - teaching
---

The Pod is temporary; the teaching volume keeps its bytes. These are
**Markata models**, not native PVCs or filesystem mounts. Only actual finite
image runs in engine Pods produce write/read evidence. Retention lasts within
this generation, never across reload or Reset.

## Why is the claim still Pending?

Start, then Provision class. Missing class becomes an atomic Bound decision.
Capacity is a byte-store limit, not disk size.

```k8s-volume
name: binding
moment: binding
```

## Do the bytes survive a new Pod UID?

Start, Write with Pod A, then Advance 1 second until its actual run and exit
are observed. Replace with Pod B, then advance until B reads. Compare the
sequence numbers, full SHA-256, contents and different Pod UIDs.

```k8s-volume
name: persistence
moment: persistence
```

## Can a second Pod attach to ReadWriteOnce?

Reset one scene before starting the third: these three questions share one
article scope with **two live engines**, including finished and draining ones.
Start, Write with Pod A, then Try second writer. Refusal creates no Pod.
The teaching rule permits one attached Pod, stricter than real ReadWriteOnce's
same-node sharing. A terminal Pod holds its attachment until deleted.

```k8s-volume
name: fencing
moment: fencing
```

Retain keeps Released volumes within this generation. Recreating a claim name
creates a new identity and never automatically recovers old bytes; only an
explicit compatible runtime rebind does. The fixed image writes
`hello from the teaching volume`. No authored images, commands, paths, values,
credentials or native mounts are admitted. Reset clears every byte.
Without JavaScript, only predicted explanations and YAML remain.
