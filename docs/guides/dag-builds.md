---
title: "DAG builds (retired)"
description: "The experimental DAG executor was retired in v0.17.0. The --dag flag and MARKATA_GO_DAG are deprecated no-ops; remove them."
date: 2026-09-29
published: true
tags:
  - documentation
  - builds
  - performance
---

!!! warning "Retired in v0.17.0"

    The experimental DAG executor was retired in v0.17.0. `--dag` and
    `MARKATA_GO_DAG` are deprecated and have no effect.

Every build now uses the normal build executor. The old opt-ins still work, so
no build breaks, but each one prints one deprecation warning to stderr:

```text
Warning: --dag is deprecated and has no effect. The DAG build executor was retired in v0.17.0, so markata-go uses the normal build executor. Remove it; it will be removed in a future release.
```

## What to do

Remove the opt-in from wherever you set it. A future release removes the flag,
and then a command that still passes it fails.

| Where you set it | What to remove |
|------------------|----------------|
| `markata-go build`, `serve` or `builder-admin` | `--dag` or `--dag=false` |
| Shell, CI or container environment | `MARKATA_GO_DAG` |
| Helm values | `builderAdmin.dag` |

Builds with and without the old opt-ins write the same output. Benchmark JSON
and `<output>/.markata/diagnostics.json` report the executor as `legacy`.

## Why it was retired

The serial DAG executor ran at the same speed as a normal build, and its
parallel phase never landed. For faster builds, use `--fast` or
`serve --incremental`. See [[docs/reference/cli|CLI Reference]].
