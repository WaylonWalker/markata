---
title: "CronJobs: a schedule is not a completion"
description: "Observe UTC engine-clock scheduling, Forbid overlap and bounded Markata Job history."
date: 2026-12-12
published: true
tags:
  - documentation
  - kubernetes
  - teaching
---

Explore how **CronJobs schedule work** independently of Job completion—observing UTC engine-clock firing, `Forbid` overlap handling, and bounded Job history in Markata's teaching model.

!!! abstract "What you'll do & what you get"
    Use this lab guide to observe clock-driven Job firing, see what happens when an earlier Job is still active, check bounded history retention, and review the small schedule contract.

## Jump to a Section

::: md-table

| Section | What it covers | Jump to |
|---|---|---|
| Interactive Questions | Clock firing, active-Job overlap (`Forbid`), bounded Job history, schedule contract | [When does the clock fire a Job?](#when-does-the-clock-fire-a-job) · [What if the earlier Job is still active?](#what-if-the-earlier-job-is-still-active) · [Which Jobs stay in history?](#which-jobs-stay-in-history) · [The deliberately small schedule contract](#the-deliberately-small-schedule-contract) |

:::

A CronJob decides **when to start work**. A Job decides whether that work
finished. These scenes use a **Markata teaching model**, not native Kubernetes
CronJobs. The Jobs reuse the [finite Job model](/docs/guides/kubernetes-job-lab/);
their Pods and exit codes come from the simulated engine.
All three questions share one article scope with room for **two live engines**.
A completed Job still occupies its engine slot. If Start reports that two
cluster instances already exist, Reset a finished scene and wait for cleanup
before starting another.

## When does the clock fire a Job?

Start, then **Advance to next minute**. The visible UTC engine clock reaches
the dashed next-run marker and a registry Job appears. It is not successful
yet: **Advance 1 second** until a native Pod exit is observed. Two or three
seconds may be needed for engine scheduling and observation.

```k8s-cronjob
name: schedule
title: "When does the schedule create a Job?"
schedule: "* * * * *"
maxRuns: 2
```

The next marker moves to the following minute. Clock labels describe the
engine's simulated time, never a wall-clock countdown. Start aligns that
engine to the next `:30` UTC before the teaching generation begins, leaving
time to observe two runs inside its 120-second lifetime. It does not shorten
Kubernetes minute intervals. Independent scenes have distinct trusted seeds.

## What if the earlier Job is still active?

Start this separate scene. Advance to the first minute, then immediately to
the next minute **without the one-second observation steps**. The Job is
still active in the model's observed state: Forbid records a skipped boundary.
A large clock jump is not an asynchronous Pod-completion barrier.

```k8s-cronjob
name: overlap
title: "Does Forbid start another active Job?"
schedule: "* * * * *"
maxRuns: 2
```

The dashed **Skipped · Forbid** marker is not a queued run or a failed Job.
Advance one second to let the first Job finish; the skipped identity is not
replayed. Suspend consumes due boundaries without creating Jobs, and Resume
does not catch them up. Allow and Replace are deliberately unsupported.

## Which Jobs stay in history?

Start and advance to the first minute. Advance one second until the first
Job is Complete. Advance to the next minute, then observe the second exit.
With a successful history limit of one, the oldest terminal Job disappears
from the retained model view and **trimmed** increases to one.

```k8s-cronjob
name: history
title: "Which completed Job does the history limit keep?"
schedule: "* * * * *"
maxRuns: 2
successfulJobsHistoryLimit: 1
failedJobsHistoryLimit: 1
```

Active Jobs are never trimmed. Success and failure limits are independent;
set `outcome: failure` to observe exit 1 and failed history. A limit of zero
retains no terminal Jobs. Trimming does not refund a run or Pod slot, and
native engine Pods remain until Reset. This is explicit model retention, not
native garbage collection. The latest 16 evidence changes keep names and UIDs
out of the primary cards. Reduced motion preserves every state without effects;
without JavaScript, the YAML and predicted explanation remain.

## The deliberately small schedule contract

Accepted schedules are `* * * * *`, `*/N * * * *` for N from 1–59,
or an ascending unique minute list such as `0,15,30,45 * * * *`.
No leading zeros, aliases, ranges, hour/day filters, timezones or seconds.
Every boundary is a UTC minute on the engine clock. Every-N schedules reset
at each hour, just as their minute field says; `*/17` means minutes 0,17,34,51.

Defaults are `suspend: false`, `startingDeadlineSeconds: 120`,
`maxMissedRuns: 1`, `maxRuns: 2`, both history limits 1, and success.
The deadline accepts 0–120 seconds, including the exact age boundary.
On a jump only the newest one or two eligible boundaries are considered;
older eligible boundaries increase **missed**, expired ones increase
**expired**. Open the evidence ledger for both counts. A schedule identity
can never create twice, even after history trimming or repeated clock steps.

`maxRuns` accepts 1–5; each reserves one single-attempt Job and Pod before
starting. The CronJob plus all its possible Jobs must fit six model objects;
all native attempts must fit six creations. Both history limits accept 0–5.
At most three CronJob question views may be declared per article, but they
share its single scope and the same two-live-engine cap as native/Job labs.
Starting, running and draining engines all consume slots; declarations alone
do not allocate an engine. No fence creates a nested scope. Dispose the one
article root to retire all its scenes, without recursive disposal. Hosts with
multiple independent roots must dispose each explicitly and may impose a
stricter aggregate limit; this is not a page-wide CPU or memory guarantee.

The 64-unit work, eight-unit step and 120-second generation budgets remain
unchanged. Too many tiny steps or repeated events explicitly close the
generation; Reset is the only way to begin again. No arbitrary template,
image, command, namespace or authored seed is accepted. For ordinary
Kubernetes use, write a real `batch/v1` CronJob separately; this lesson never
submits one. See [Teaching models](/docs/guides/kubernetes-teaching-models/) for provenance
and safety limits.
