---
title: "CLI Output"
description: "Understand Markata's terminal colors, themed help, and plain output behavior."
date: 2026-07-29
published: true
tags:
  - documentation
  - cli
  - themes
---


Understand how Markata renders **palette-themed terminal output**, Unicode help rules, and plain non-TTY output across interactive shells and CI logs.

!!! abstract "What you'll do & what you get"
    Use this guide to see how Markata picks terminal colors from your site palette and automatically switches to plain output when piped or when `NO_COLOR` is set.

Markata uses your configured site palette for interactive help, status output,
and section headings. Help sections use Unicode box-drawing rules sized to your
terminal, up to 80 columns.

```bash
markata-go --help
markata-go lsp --help
```

When output is redirected, or when you pass `--no-color`, Markata keeps the
same text and separators but removes ANSI color codes. Structured output such
as JSON, YAML, and TOML remains suitable for scripts.
