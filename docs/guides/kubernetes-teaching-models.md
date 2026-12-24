---
title: "Experimental Kubernetes teaching models"
description: "Maintainer-only bounded teaching controllers, separate from native engine support"
date: 2026-12-12
published: true
tags:
  - documentation
  - kubernetes
---

Maintainer reference for Markata's bounded **experimental Kubernetes teaching models** (`job-v1`, `cronjob-v1`, `volume-v1`, and the marker profile), kept separate from native engine support.

!!! abstract "What you'll do & what you get"
    Use this guide to understand which teaching profiles back the Job, CronJob, and Volume lessons, how the marker fixture works, and why ordinary Kubernetes lab fences do not activate this seam.

# Experimental teaching models

This experimental seam is not a released site-author feature. The marker
profile is a maintainer fixture; the closed `job-v1` profile additionally backs
the [finite Job lesson](/docs/guides/kubernetes-job-lab/). The `cronjob-v1` profile backs
the [UTC schedule lesson](/docs/guides/kubernetes-cronjob-lab/); `volume-v1` backs
the [volume persistence lesson](/docs/guides/kubernetes-volume-lab/), with actual Pod
image runs reading/writing a generation-local teaching store. Ordinary existing Kubernetes
fences do not activate it. The marker fixture works as follows:

```javascript
import { openTeachingLab } from "./teaching.mjs";

const lab = openTeachingLab({
  experimental: true, profile: "marker-v1", version: 1,
});
try {
  await lab.ready;
  lab.createMarkers([{ name: "sample", delayMs: 1000 }]);
  await lab.step(1000);
  console.log(lab.snapshot());
} finally {
  await lab.close();
}
```

Run this from `tools/kubernetes-labs`. A marker is a **Markata teaching model**,
stored outside the engine API. At its due time the trusted controller creates
a fixed native engine Pod. Its model status changes to `Observed` only when
the Pod informer reports it; this does not mean the Pod is Ready or that a
real Kubernetes controller ran. Additional clock steps may be needed for
native observations. `step` awaits model reconciliation, not all native
controllers.

Snapshots are deeply frozen and distinguish model resources, model status,
and native engine Pods with explicit provenance labels. They contain projected
state and usage counters, not arbitrary manifests or full native metadata.
`subscribe(listener)` returns an unsubscribe function. Listener errors
invalidate the generation rather than being silently ignored.

The lab admits six model resources and six native creation attempts per
generation, 32 KiB combined retained/projected state and pending apply payload,
16 KiB snapshots, 64 work units (each reconciliation, including no-op steps,
and each matching Pod observation), at most eight units in one step,
and 120 seconds of simulated time. Only one
coalescing timer and one reconciliation can be active. Names are generic DNS
labels up to 32 characters; delays are positive integer milliseconds within
the remaining simulated lifetime.

Native Pod ownership is established by the UID returned by typed engine
creation, never by a profile label or name. A pre-existing Pod is not adopted.
Early watch observations remain private until their UID matches the create
result. Events for tracked names or UIDs consume work even without a profile
label; label loss or UID/name/namespace mismatch invalidates the generation
and clears stale native status.

Unknown fields, duplicate identities, excessive batches, and unsupported
profiles reject before mutation. Native creation failures may have partially changed
the native engine: the entire generation is invalidated and disposed, with
no successful partial model result. Cancel/close removes subscriptions and
pending controller timers, fences late work, and awaits teardown; cleanup
failures remain errors. Restart requires a new lab handle.

No arbitrary images, commands, URLs, namespaces, manifests, or credentials
are accepted. There is no native Job/CronJob, PVC/PV, StatefulSet, CNPG,
Longhorn, persistent-volume mount, or headless-Service implementation.
Future profiles require separate specifications, typed admission and measured
limits; do not expand article allowlists beyond the specified closed profiles.

See the [lab specification](https://github.com/WaylonWalker/markata/blob/main/spec/spec/KUBERNETES_LABS.md) and
[selector guide](/docs/guides/kubernetes-selector-lab/). Logical model budgets are
not a browser CPU/memory quota or a pass of the broader S7 security gate.
