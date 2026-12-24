---
title: "A release-day runbook: tabs, checklists, and terminals"
description: "An example runbook that uses native md-tabs, a persistent md-checklist, recorded md-terminal transcripts, keyboard keys, collapsible details, and md-source."
date: 2026-12-24
published: true
slug: /docs/examples/interactive/
tags:
  - documentation
  - examples
  - containers
  - interactive
---

This is an example post: the runbook a small team follows when it releases
its docs site. Readers can switch install methods, tick off steps, and read
what each command printed last time. Everything works without JavaScript; the
script only adds the interactive parts.

Guides: [Native tabs](/docs/guides/markdown-containers/#native-tabs-no-web-awesome-required),
[Checklists](/docs/guides/markdown-checklists/),
[Terminal transcripts](/docs/guides/markdown/#recorded-terminal-transcripts),
[Source disclosure](/docs/guides/markdown-source-disclosure/).

## 1. Install the release tools

Pick your platform. The choice is per page and does not change the others.

::: md-tabs {style="pills" data-label="Install the release tools"}

:::: md-tab {label="mise"}
```bash title="Terminal"
mise use github:WaylonWalker/markata
markata version
```
::::

:::: md-tab {label="Go"}
```bash title="Terminal"
go install github.com/WaylonWalker/markata/cmd/markata@main
markata version
```
::::

:::: md-tab {label="uv"}
```bash title="Terminal"
uv tool install markata
markata version
```
::::

:::

Each code block has a **Copy** button when JavaScript is on.

## 2. Work through the checklist

Your ticks are saved in this browser, so you can close the tab and come back.
Nothing is sent to a server.

::: md-checklist {data-id="release-day"}

- [ ] Pull `main` and confirm CI is green
- [ ] Run a clean build
- [ ] Open three pages in the preview and check the header
- [ ] Tag the release
- [ ] Post the changelog link in the team channel

:::

To open the command palette in the preview, press ++Ctrl+K++. Press
++Esc++ to close it.

## 3. Compare with last release

These transcripts were recorded during the November release. They are not
live: Markata does not run commands.

::: md-terminal {data-label="Clean build" data-exit-code="0" data-duration-ms="18240"}

```bash title="Command"
rm -rf output .markata-cache && markata build
```

```text title="Output"
    Warnings: 0  Errors: 0
```

:::

::: md-terminal {data-label="Lint" data-exit-code="1" data-duration-ms="2310"}

```bash title="Command"
markata lint posts/feeds.md
```

```text title="Output"
posts/feeds.md:
  warning [line 6, col 1]: image link missing alt text
  warning [line 8, col 12]: Markdown link destination "markata.dev" looks like a bare domain; use an explicit https:// URL if external

FAIL 1 file(s) linted, 2 issue(s) in 1 file(s)
```

:::

The second step failed with exit code 1. The header shows the code and the
duration, so a reader can spot the failure without reading the log.

??? danger "If the build fails on the release branch"

    1. Do not tag.
    2. Copy the first error into the release thread.
    3. Re-run the build with `markata build -v` and attach the log.

## Copy the Markdown

:::: md-source {data-label="Source: native tabs"}

````markdown
::: md-tabs {style="pills" data-label="Install the release tools"}

:::: md-tab {label="mise"}
```bash title="Terminal"
mise use github:WaylonWalker/markata
```
::::

:::: md-tab {label="Go"}
```bash title="Terminal"
go install github.com/WaylonWalker/markata/cmd/markata@main
```
::::

:::
````

The `style` option accepts `boxed`, `underline`, or `pills`.

::::

:::: md-source {data-label="Source: checklist and keys"}

```markdown
::: md-checklist {data-id="release-day"}

- [ ] Pull `main` and confirm CI is green
- [ ] Run a clean build
- [ ] Tag the release

:::

To open the command palette, press ++Ctrl+K++.
```

Give each checklist on a page its own `data-id` to save progress. Without
`data-id` the boxes still work, but reset on reload.

::::

:::: md-source {data-label="Source: recorded terminal"}

````markdown
::: md-terminal {data-label="Lint" data-exit-code="1" data-duration-ms="2310"}

```bash title="Command"
markata lint posts/feeds.md
```

```text title="Output"
posts/feeds.md:
  warning [line 6, col 1]: image link missing alt text
  warning [line 8, col 12]: Markdown link destination "markata.dev" looks like a bare domain; use an explicit https:// URL if external

FAIL 1 file(s) linted, 2 issue(s) in 1 file(s)
```

:::
````

Only add `data-exit-code` and `data-duration-ms` when you recorded them.

::::
