---
title: "Author a Kubernetes readiness lab"
description: "Use the fixed readiness fixture to show how Pod readiness changes Service endpoints."
date: 2026-12-11
published: true
slug: docs/guides/kubernetes-readiness-lab
tags: [documentation, kubernetes, markdown]
---

Show how **Pod readiness probes** add and remove Service endpoints using Markata's `experimental_kubernetes_labs` hook—with read-only mirrors, motion scenes, and static fallbacks.

!!! abstract "What you'll do & what you get"
    Use this guide to enable the experimental hook, define a readiness comparison, explain evidence and controls, embed a read-only mirror, build motion scenes, and check scope and fallback behavior.

## Jump to a Section

::: md-table

| Area | Topics covered | Jump to |
|---|---|---|
| Setup & Controls | Enabling the hook, defining readiness comparisons, evidence & controls, read-only mirror | [Enable the experimental hook](#enable-the-experimental-hook) · [Define the readiness comparison](#define-the-readiness-comparison) · [Explain the evidence and controls](#explain-the-evidence-and-controls) · [Place a read-only mirror](#place-a-read-only-mirror) |
| Scenes & Scope | Motion scenes, scope and fallback rules | [Tell the story with motion scenes](#tell-the-story-with-motion-scenes) · [Scope and fallback](#scope-and-fallback) |

:::

The optional `experimental_kubernetes_labs` hook can show how a readiness
probe affects a Pod and its Service endpoints. It uses a fixed Webernetes
0.6.1 fixture; it does not run real containers or connect to a Kubernetes
cluster.

## Enable the experimental hook

Add the hook to your site configuration:

```toml
[markata-go]
hooks = ["default", "experimental_kubernetes_labs"]
```

The hook is opt-in. The default hook set leaves Kubernetes lab fences as code.
Readers do not need Node.js, a backend service, or a CDN.

## Define the readiness comparison

Use two distinct cluster names, assign them to the `baseline` and `probe`
roles, and define both with the `readiness-probe` fixture:

````markdown
```k8s-readiness
baseline: healthy
probe: incident
title: Readiness probe experiment
```

```k8s-cluster
name: healthy
fixture: readiness-probe
```

```k8s-cluster
name: incident
fixture: readiness-probe
```
````

The `k8s-readiness` fence accepts `baseline`, `probe`, and an optional
plain-text `title`. Cluster names start with a lowercase letter and use up to
32 lowercase letters, digits, or hyphens. The two lane names must differ.
Definitions may appear after the comparison. If you repeat a comparison in the
same article, keep each name in its original lane; swapping the roles is a
build error.

## Explain the evidence and controls

Each lane starts only when its **Start cluster** control is activated. The
lanes are independent: starting, changing readiness, and sending a request in
one does not operate on the other. The healthy reference lane remains at HTTP
200. In the Probe lane, **Fail readiness probe** changes the fixture response
from HTTP 200 to HTTP 503; **Restore readiness probe** changes it back. Fail is
shown while the configured response is HTTP 200, and Restore while it is HTTP
503. The active control remains visible while its operation runs, and
unavailable actions show a reason beside the control.

The configured probe response is input, not a Pod observation. After the
change settles, the lane reports the Pod phase and Ready condition, the
EndpointSlice ready endpoint count, the latest request, and the restart count.
Expand **Pod details** for the Pod name and UID. The fixed Pod stays Running
with the same UID and restart count across the probe transition; compare UIDs
only within their own lane because the two independent clusters have different
Pods.

Each **Send request** control sends the same fixed simulated request in that
lane only. It is unavailable until Pod and EndpointSlice observations settle,
and while a cluster mutation is in progress. With the probe failed, the Pod
should be Not Ready, the EndpointSlice should have zero ready endpoints, and
the request should report **Connection refused (`ECONNREFUSED`)**. After
restoring readiness, the Pod should become Ready, one ready endpoint should be
reported, and a request should return HTTP 200. Endpoint count and request
result are separate observations: neither alone proves the cause of the
other.

Request history is separate from current Pod and endpoint state. The lane
shows the latest completed attempt and last successful request separately; a
failed attempt does not erase the previous success. A `k8s-view` fence for
either readiness cluster is a read-only mirror of that lane's state. It does
not start a second cluster or provide another readiness control.

**Reset experiment** closes both clusters and clears their observations and
request history. The reset control is hidden until at least one lane has
started. Start each lane again to create fresh cluster instances; reset does
not replay a Pod UID. If cleanup fails, retry Reset experiment or reload the
page.

## Place a read-only mirror

You can place a mirror near the prose that discusses its evidence:

````markdown
```k8s-view
cluster: incident
title: Probe lane - read-only mirror
```
````

The cluster must also be referenced by a `k8s-readiness` or `k8s-scene`
fence. Multiple `k8s-view` placements for that name share the same state and
remain read-only.

## Tell the story with motion scenes

For node-loss self-healing, use `moment: node-loss` on a `readiness-pair`
cluster:

```k8s-scene
cluster: recovery
moment: node-loss
```

```k8s-cluster
name: recovery
fixture: readiness-pair
```

**Take node-2 down** (or node-3) stops the simulated worker, removes
its Node API object, then explicitly deletes affected workload Pods with UID
preconditions and zero grace. This is labeled **Markata teaching eviction**,
not native node-controller behavior: Webernetes 0.6.1 does not implement that
controller and its scheduler ignores NotReady and cordon.

The native ReplicaSet creates replacements; the scene shows new UIDs on
remaining observed Nodes and traffic after ready EndpointSlice convergence.
**Restore lost node** boots a fresh server and observes a new Node object,
without moving existing Pods back. Node-1 hosts the control plane and cannot
be targeted. Only one worker can be lost at a time; node actions are bounded
to 15 seconds and 64 per generation. Traffic waits during node mutations.
See the local `tools/kubernetes-labs/article/pages/node-loss.md` lesson.

A `k8s-scene` fence places one small animated experiment next to the
paragraph that explains it. Scenes use the two-Pod `readiness-pair` fixture.
Use one cluster for the whole story, plus a second one for the comparison:

````markdown
```k8s-scene
cluster: opening
moment: lifecycle
```

```k8s-scene
cluster: opening
moment: traffic
```

```k8s-scene
cluster: opening
moment: probe
```

```k8s-scene
cluster: opening
baseline: steady
moment: compare
```

```k8s-cluster
name: opening
fixture: readiness-pair
```

```k8s-cluster
name: steady
fixture: readiness-pair
```
````

Each `moment` answers one question:

| Moment | Shows | Controls |
| --- | --- | --- |
| `lifecycle` | Pod A and Pod B move to the node lanes the scheduler chose, through `Pending` and `Running`. An amber chip counts the three seconds before the first probe passes, then the Ready lamp turns green | Start the cluster, Start over |
| `traffic` | Request packets travel from the client to the Service and on to the Pod that answered. The chart gives each Pod its own row | Send traffic, Pause traffic |
| `probe` | Fail one Pod's probe: its endpoint wire unplugs and traffic shifts to the other Pod while requests keep flowing | Fail probe or Restore probe on each Pod, Send traffic, Scrub recording |
| `compare` | The same traffic schedule runs in two clusters, drawn on one chart. Fail Pod B's probe on the right and compare who answered | Start both clusters, Send the same traffic to both, Fail Pod B's probe (right) |

Add an optional plain-text `title` to replace the default question. Only
`compare` accepts `baseline`, and that cluster must be a different
`readiness-pair` cluster. Each scene shows the matching excerpt of the fixture
YAML beside it. `readiness-pair` clusters work only with `k8s-scene`.

Every animated step comes from the engine:

- Pod steps appear only after the Pod informer reports them.
- Node lanes are the simulated cluster's own nodes.
- Each probe pulse is a real kubelet readiness result.
- A packet reaches a Pod only when the response names that Pod. Otherwise it
  stops at the Service, labeled **Pod unknown**.
- A result is counted, and its chart tick fills in, only when its packet
  lands.
- Refused requests drop below the Service.

**Send traffic** sends up to 40 requests, about three each second, then
pauses. A cluster sends at most 240 traffic requests before you start over.
Pausing traffic stops new requests; it does not pause the simulated cluster.
Failing or restoring a probe starts traffic if it is not running, so you can
watch the change. While a probe change is in progress, the scene keeps
sending: one request at a time, at least 350 ms apart. Other lab components
keep their stricter rules.

In the probe scene, **Scrub recording** freezes the picture. You can then drag the
slider back through the recorded evidence, for example to the moment the
probe failed but the Pod was still listed. The cluster keeps running while
you look. **Back to live** returns to the present.

The Pods are shown as Pod A and Pod B, with one colour each. Their generated
names are in **Observed evidence**. Each scene shows a short YAML excerpt
beside it; **Full manifest** shows the whole document, and the reader can
close the YAML drawer.

All scenes that name a cluster share it. **Start over** restarts only the
clusters that scene uses. With reduced motion, packets and probe pulses do
not travel; the Pod that answered last stays highlighted instead.

## Scope and fallback

With JavaScript disabled, the article retains its prose and a recorded
fixed-fixture sequence table. The table is not a live run, and its controls are
not interactive. Motion scenes keep their diagram, YAML, and a recorded
sequence list, and hide their controls.

This fixture supports only the fixed HTTP readiness transition. It does not
provide arbitrary probes, manifests, images, commands, liveness restarts,
rollouts, node failures, production metrics, real traffic, `kubectl`, or K9s.
The article remains an experimental local demonstration, not Kubernetes
conformance or real-cluster guidance.

See the [readiness probe article source](https://github.com/WaylonWalker/markata/blob/main/tools/kubernetes-labs/article/pages/readiness.md), the
[selector lab author guide](/docs/guides/kubernetes-selector-lab/), and the
[Kubernetes labs specification](https://github.com/WaylonWalker/markata/blob/main/spec/spec/KUBERNETES_LABS.md).
