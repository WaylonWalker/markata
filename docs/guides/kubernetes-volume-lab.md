---
title: "Volumes: the bytes outlive the Pod"
description: "Observe claim binding, a new Pod UID reading retained bytes, and a refused second writer."
date: 2026-12-12
published: true
tags:
  - documentation
  - kubernetes
  - teaching
---

Observe how **Markata teaching volumes** bind claims, retain bytes across Pod UID replacement, and refuse a second concurrent writer on `ReadWriteOnce` claims.

!!! abstract "What you'll do & what you get"
    Use this lab guide to walk through Pending claims (`ClassMissing`), Pod replacement retaining written bytes, `ReadWriteOnce` contention, and embedding limits.

## Jump to a Section

::: md-table

| Section | What it covers | Jump to |
|---|---|---|
| Interactive Questions | Pending claims, byte survival across Pod UIDs, `ReadWriteOnce` contention, limits & embedding | [Why is the claim still Pending?](#why-is-the-claim-still-pending) · [Do the bytes survive a new Pod UID?](#do-the-bytes-survive-a-new-pod-uid) · [Can a second Pod attach to ReadWriteOnce?](#can-a-second-pod-attach-to-readwriteonce) · [Limits and embedding](#limits-and-embedding) |

:::

These are **Markata teaching volumes**, not native PVCs, disks or filesystem
mounts. Webernetes 0.6.1 has none of those. A trusted finite image running in
an actual engine Pod reads and writes a bounded in-memory teaching store.
The bytes survive Pod replacement **within this lab**, not page reload,
browser restart or Reset.

## Why is the claim still Pending?

Start with no StorageClass. The claim is Pending with **ClassMissing**.
Choose **Provision class**: the teaching binder provisions a volume and
atomically marks the claim Bound. The status is model evidence, not Kubernetes
API evidence. YAML beside the scene shows the intentionally small contract.

```k8s-volume
name: binding
moment: binding
```

Capacity is a UTF-8 byte-store limit. The fixed class offers 128 bytes and
the claim asks for 64. The runtime admits capacities 1–2048 bytes, requires
class/capacity/access-mode compatibility, and leaves mismatches Pending.
It does not parse `Gi`, `Mi`, quantities, selectors or arbitrary manifests.
The provisioner supports only ReadWriteOnce and reclaimPolicy Retain.
A runtime claim requesting ReadWriteMany stays Pending with AccessModeMismatch;
it does not provision a multi-writer store. Other access modes are rejected.

## Do the bytes survive a new Pod UID?

Start, then **Write with Pod A**. Creation is not proof: **Advance 1 second**
until A's actual image run and successful exit are observed. The evidence
shows the committed sequence, content, byte count, full SHA-256 and Pod UID.
While the writer is Running, the volume card says **Awaiting run evidence**:
no stored-byte count, content or hash is published before that UID's successful
terminal observation. Internal contents still count toward the byte budget.
Then **Replace with Pod B** deletes A, waits for observed disappearance and
creates a new Pod. Advance until B's read is observed.

```k8s-volume
name: persistence
moment: persistence
```

B has a **new UID**, but reads the same volume and hash. The data is keyed by
volume, never by Pod UID. There are no mounts or copies from ephemeral
container filesystems. The image has no authored command, path or value:
it writes the generic string `hello from the teaching volume`.

Retain keeps a Released volume's bytes when its claim is deleted, within
the same generation. Recreating a claim name gives a new claim identity and
does **not** resurrect its old data. Runtime-only `rebind(claimName, volumeName)`
explicitly binds a compatible Pending claim to a Released volume; no automatic
recovery is implied by a matching name. Delete the attached Pod before deleting
its claim. This lesson is not a CSI, backup or durability simulation.

## Can a second Pod attach to ReadWriteOnce?

Start, write with A, then **Try second writer**. The model refuses another
attachment and creates no second Pod. A terminal Pod still holds its attachment
until deletion. The teaching rule allows only one attached Pod, even readers;
it is stricter than real Kubernetes ReadWriteOnce, which permits multiple Pods
on one node. It is not a ReadWriteOncePod implementation.

```k8s-volume
name: fencing
moment: fencing
```

Every image operation checks a claim identity and attachment epoch. Deletion
fences old image work before releasing the attachment; stale writers cannot
modify retained bytes.

## Limits and embedding

All three questions share **one flat article scope and two live engine slots**.
Start creates an engine; mounting a scene does not. Reset a finished scene
before starting the third and wait for cleanup. Independent scenes receive
distinct trusted seeds. Hosts dispose the exact outer scope, not child views.
The standalone renderer retains its existing unsupported-fence diagnostic for
this site-only experimental fence; preserving its element in a sanitizer does
not itself enable that adapter.

The runtime admits six registry objects (classes, claims and volumes together),
two lifetime volumes, six lifetime native Pod creations, 32 KiB retained logical
JSON including volume contents, a 16 KiB snapshot, 64 work units, eight units
per step and 120 seconds simulated time. Quota rejects before writing or creating
a Pod. Too many steps/events invalidate the generation, never fabricate success.
Reset clears the store, evidence and attachments and awaits engine teardown.

Without JavaScript, the predicted explanation and YAML remain; no current
claim, Pod or hash is invented. Light/dark, narrow screens and reduced motion
use the shared scene system. Optional fence `title` changes only the question;
all other fields are rejected. See [Teaching models](/docs/guides/kubernetes-teaching-models/).
