---
title: "Why Kubernetes readiness probes matter"
description: "See a running Pod leave and rejoin Service endpoints when its readiness probe fails and recovers."
date: 2026-12-08
published: true
slug: readiness
tags: [kubernetes, health-checks]
---

A Pod can be **Running** and still be **Not Ready**. A readiness probe tells
Kubernetes whether a workload should receive Service traffic. In this fixed
simulation, a failed probe removes the Pod from ready endpoints without
restarting it.

The two lanes below use identical one-Pod workloads in independent clusters.
Start each lane separately. Then fail the probe in the Probe lane and send the
same fixed simulated request independently in each lane. Restore readiness
and send it again independently. These controls do not dispatch as a
synchronized pair.
The Pod UIDs differ between clusters; compare each UID only with itself across
the probe change.

```k8s-readiness
baseline: healthy
probe: incident
title: Readiness probe experiment
```

## What changed when the probe failed?

The Probe lane Pod should remain in the `Running` phase while its Ready
condition changes to `False`. Its restart count should stay at zero. The
EndpointSlice should report zero ready endpoints for that cluster. These are
separate observations: the probe response is fixture input, Pod state comes
from the Pod informer, and endpoint count comes from the EndpointSlice
informer.

The compact rows here are read-only mirrors of the same two cluster stores.
They do not start a new cluster or repeat an action. The controls stay with
their cluster lane. Return to the Probe lane to change its response.

::: md-columns {data-gap="lg"}

:::: md-card

```k8s-view
cluster: healthy
title: Healthy reference · read-only mirror
```

::::

:::: md-card

```k8s-view
cluster: incident
title: Probe lane · read-only mirror
```

::::

:::

## Compare the same request

The **Send request** control uses the same fixed NodePort URL for each
cluster. When the probe lane has zero ready endpoints, the actual simulated
request should report **Connection refused (`ECONNREFUSED`)**. Its endpoint count remains a separate
reported value; a connection refusal does not by itself prove the cause.

After you restore the probe, send the same request again independently in each
lane. The
Probe lane Pod should become Ready, return to one reported ready endpoint, and
serve HTTP 200. Its UID should match the value from before the probe changed;
the lane labels that UID as unchanged within its cluster. The restart count
stays at zero. The healthy lane remains independent and unchanged.

## Reset the experiment

**Reset experiment** closes both current instances and returns the article to
its unstarted state. Start each lane again to create fresh clusters. Reset
does not replay the same Pod UID or claim a deterministic run.

The probe response and request outcomes here come from the pinned
Webernetes 0.6.1 fixed fixture. The page does not connect to a real cluster,
run real containers, or provide `kubectl` or K9s. It does not demonstrate
liveness restarts, rollout behavior, production telemetry, or real traffic.

```k8s-cluster
name: healthy
fixture: readiness-probe
```

```k8s-cluster
name: incident
fixture: readiness-probe
```
