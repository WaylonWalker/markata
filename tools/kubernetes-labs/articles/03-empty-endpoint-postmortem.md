---
title: "Postmortem: The Empty Endpoint Incident"
description: "Practice diagnosing and recovering from a Service selector mismatch in a controlled Kubernetes lab."
date: 2026-12-08
published: false
tags:
  - kubernetes
  - sre
  - postmortem
  - labs
---

# Postmortem: The Empty Endpoint Incident

> **Exercise, not a historical incident.** This scenario is constructed for
> training. Its times, request counts, and customer impact are illustrative,
> not observed telemetry. The current lab can model a selector mismatch and a
> request failure, but does not generate production traffic or incident
> metrics.

## Summary

A storefront release changed the Service selector from `app: frontend` to
`app: missing`. The Deployment still created Pods labeled
`app: frontend`. Pods remained ready, but the Service selected none of them.
Requests to the service failed until the selector was restored.

This failure is useful because it separates three signals that are often
collapsed during an incident: the Deployment has ready Pods, the Service has
no matching backends, and the request path fails.

## Illustrative timeline

| Time | Exercise event | Evidence to inspect |
| --- | --- | --- |
| 09:00 | A manifest change updates the Service selector. | Compare the Service selector with Pod template labels. |
| 09:02 | The rollout reports two ready Pods. | Deployment and Pod state; readiness alone does not prove Service routing. |
| 09:04 | The synthetic request fails. | Engine request result and Service selector. |
| 09:07 | The responder finds no matching backend labels. | Selector-to-label comparison. |
| 09:10 | The responder restores `app: frontend`. | Updated Service manifest. |
| 09:11 | The synthetic request succeeds again. | Engine request result after recovery. |

The clock values illustrate the exercise sequence. They are not deterministic
runtime measurements, and the displayed times must never be plotted as
collected incident data.

## Root cause

The Service selector and Deployment template labels were edited independently.
A selector value that matched no Pod label was syntactically valid, so the
Deployment could remain healthy while the Service had no endpoints. The
exercise models this mismatch by changing only the selector. It does not model
a full rollout pipeline, EndpointSlice controller, or real application
behavior.

## Recovery experiment

1. Start the healthy fixture with two ready simulated Pods labeled
   `app: frontend`.
2. Start a separate broken fixture whose Service selector is
   `app: missing`, as in the current spike fixture.
3. Send a simulated request to each fixture and compare the results.
4. Inspect the selector and Pod labels in the broken fixture.
5. Close the broken fixture and reopen the healthy fixture to model recovery.
   The current adapter cannot edit or roll back a running manifest.
6. Reset and repeat. Verify the request outcomes before describing the
   exercise as repeatable; do not claim deterministic timing or scheduling.

The current spike code defines Pod snapshots, Deployment scaling, and a
simulated request result from its fixed HTTP image. Its package dependency is
not installed in this checkout, so those behaviors have not been executed
here. The spike does not expose a historical event stream or realistic traffic
generator. A future article UI may show the steps above as a replay timeline,
but it must label the timeline as exercise data and avoid fabricated latency,
availability, or customer impact metrics. A future runtime with manifest edits
could make the rollback an in-session action; that feature does not exist in
this spike.

## Follow-up actions

- Add a review check that compares Service selectors with the intended Pod
  template labels.
- Keep a manifest diff in the change review so label and selector changes are
  visible together.
- Alert on a Service with no ready matching backends in a real cluster; this
  article does not produce that alert.
- Add a regression case for the mismatch and recovery once the article runtime
  accepts author-provided manifests.

For the corresponding resource map, see [A Safe Map of a Sample Storefront](02-static-cluster-map.md).
