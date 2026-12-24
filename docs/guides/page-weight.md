---
title: "Find heavy posts during builds"
description: "Use markata-go page-weight warnings and JSON reports to prioritize post performance work."
published: true
tags:
  - performance
  - build
---


Spot unusually heavy HTML pages and inline scripts automatically during builds via **page-weight warnings** and the sorted `.markata/page-weight.json` report.

!!! abstract "What you'll do & what you get"
    Use this guide to run a clean build, read `.markata/page-weight.json` warning codes and byte breakdowns, and work through a page-weight warning systematically.

Run a normal build:

```sh
markata-go build --clean
```

After a successful build, markata-go reports unusually large HTML and writes
`output/.markata/page-weight.json` (or under your configured `output_dir`).
The report is intended for agents, scripts and humans. It sorts the heaviest
pages first and includes each page's path, byte breakdown, stable warning codes,
budgets, and suggested improvements.

```sh
# Disable diagnostics for a build.
markata-go build --page-weight=false

# Warn on posts larger than 96 KiB of uncompressed HTML source.
markata-go build --page-weight-html-kb=96
```

Later builds only measure pages whose HTML changed. markata-go keeps each
page's measurements in `.markata/page-weight-cache.gob` (beside your output
directory, or in your `cache_dir`) and reuses them for unchanged pages. The
report is the same as a full scan, and a changed budget flag applies to every
page at once. `markata-go build --clean` removes the cache with the rest of
`.markata/`.

The default post warning is 160 KiB of uncompressed HTML; other page types get
320 KiB. Embedded JSON over 32 KiB, inline JS over 24 KiB, and sidebar JSON
over 16 KiB each produce additional warnings.

Inline JS on a default site comes mostly from the built-in theme's scripts,
which you cannot change from your content. The console therefore collapses
inline JS findings into one informational line instead of one warning per
page:

```text
Page weight: 28 HTML pages, 0 over budget; report: output/.markata/page-weight.json
  info: 22 pages are over the 24 KiB inline JS budget, mostly from built-in theme scripts; per-page details in the report.
```

The JSON report still lists every `INLINE_JS_OVER_BUDGET` finding, so check it
when you add your own inline scripts.

## Working through a warning

Give your coding agent the affected `path`, `findings[].code`,
`findings[].bytes`, and `findings[].advice` from the JSON. Compare clean
builds before and after changing templates; do not hide warnings by trimming
useful article or sidebar content. Prefer loading supplementary features on
interaction, using static files for shared logic, and removing duplicated data
from HTML.

**Important:** These are source-size checks, not measured compressed transfer
or Lighthouse metrics. Validate consequential optimizations with cold-browser
Lighthouse and browser network traces before claiming a performance win.
The report is local and does not upload visitor or site data.
