---
title: "CronJobs: a schedule is not a completion"
description: "Observe a Markata UTC schedule, Forbid overlap and bounded terminal history."
date: 2026-12-12
published: true
tags:
  - kubernetes
  - teaching
---

A schedule starts work; an observed exit completes it. These are **Markata
teaching models**, not native Kubernetes CronJobs. Each scene owns its engine.
The three questions share one scope with at most **two live engines**.
Completing a Job does not free a slot. Reset a finished scene before starting
the third; Start explains when capacity is full and waits for confirmed cleanup.

## When does the clock fire a Job?

Start, then Advance to next minute. The UTC clock reaches the next-run marker
and a registry Job appears. Advance 1 second until its native Pod exit is
observed. The marker is simulated engine time, not a wall-clock countdown.

```k8s-cronjob
name: schedule
title: "When does the schedule create a Job?"
schedule: "* * * * *"
maxRuns: 2
```

## What if the earlier Job is still active?

Start and advance to two consecutive minute boundaries without the one-second
observation steps. Forbid records the second boundary as skipped: no new Job,
no hidden queue, and no fabricated success. Then advance one second to let
the first run finish. Suspend consumes boundaries; Resume never replays them.

```k8s-cronjob
name: overlap
title: "Does Forbid start another active Job?"
schedule: "* * * * *"
maxRuns: 2
```

## Which Jobs stay in history?

Start, advance to the first minute, then advance one second until Complete.
Repeat for the second minute. Only the latest successful Job remains; trimmed
increases to one. Active Jobs are never trimmed. Native Pods remain inside
their reserved lifetime budget until Reset, not native garbage collection.

```k8s-cronjob
name: history
title: "Which completed Job does the history limit keep?"
schedule: "* * * * *"
maxRuns: 2
successfulJobsHistoryLimit: 1
failedJobsHistoryLimit: 1
```

Only minute-based UTC schedules are supported: every minute, `*/N` (1–59),
or an ascending unique list of minutes. No timezone or full-cron claim.
Each scene reserves all possible Jobs and Pod attempts before starting, and
has a 120-second lifetime. Start anchors the engine at the next `:30` UTC
before that lifetime begins. Only the newest eligible missed boundary is
considered by default; older or expired boundaries are counted in evidence.
Without JavaScript, the predicted sequence and YAML remain. Reduced motion
keeps all evidence. Reset removes the isolated engine and its histories.
