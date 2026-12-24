---
title: "Support queue, one quarter later: a data story"
description: "An example report that combines md-stat, md-sparkline, md-delta, md-meter, md-progress, md-status, a Chart.js chart, and a road."
date: 2026-12-24
published: true
slug: /docs/examples/data-storytelling/
content_width: wide
tags:
  - documentation
  - examples
  - metrics
  - charts
---

This is an example post: a quarterly report from a small support team. It
leads with three numbers, shows the trend behind them, compares before and
after, and ends with the plan as a road. Every component is static HTML at
build time except the Chart.js canvas, which has a data table fallback.

The guides are [Markdown metrics](/docs/guides/markdown-metrics/),
[Charts with fallback tables](/docs/guides/markdown-chart-fallback/), and
[Roads](/docs/guides/roads/).

::: md-status {data-tone="success"}

Q4 target met: first reply under 4 hours

:::

## The quarter in three numbers

::: md-grid {data-columns="3" data-gap="lg"}

:::: md-stat {data-tone="success"}
Median first reply

**3 h 10 min**

down from 9 h 40 min in Q3

::::: md-sparkline {data-values="9.7 8.9 7.2 6.0 4.8 4.1 3.5 3.2" data-label="Median first reply in hours, last eight weeks" data-tone="success"}

Last eight weeks

:::::

::::

:::: md-stat
Tickets closed

**1,284**

12% more than Q3

::::: md-sparkline area {data-values="88 92 101 97 110 104 118 121 115 126 129 133" data-label="Tickets closed per week, Q4"}

Per week, Q4

:::::

::::

:::: md-stat {data-tone="caution"}
Reopened

**6.8%**

target is 5%

::::: md-sparkline {data-values="5.1 5.4 6.2 7.0 7.4 7.1 6.9 6.8" data-label="Reopen rate in percent, last eight weeks" data-tone="caution"}

Last eight weeks

:::::

::::

:::

The fast replies are real, but more tickets come back. The rest of this
report explains both.

## Where the replies got faster

```chartjs
{
  "title": "Median first reply by channel",
  "caption": "Hours from ticket creation to the first human reply. Lower is better.",
  "type": "bar",
  "data": {
    "labels": ["Email", "Chat", "Forum", "Phone callback"],
    "datasets": [
      {"label": "Q3", "data": [11.2, 4.1, 18.5, 6.0], "backgroundColor": "#8a94a6"},
      {"label": "Q4", "data": [3.4, 0.6, 7.9, 2.5], "backgroundColor": "#4f8cc9"}
    ]
  },
  "options": {
    "plugins": {"legend": {"labels": {"color": "#8a94a6"}}},
    "scales": {
      "x": {"ticks": {"color": "#8a94a6"}, "grid": {"display": false}},
      "y": {"beginAtZero": true, "title": {"display": true, "text": "Hours", "color": "#8a94a6"}, "ticks": {"color": "#8a94a6"}, "grid": {"color": "rgba(138, 148, 166, 0.2)"}}
    }
  }
}
```

Chat improved most because we moved one person to it full time. The forum is
still slow: nobody owns it.

## Before and after the triage rota

::: md-layout

Ticket backlog on Monday mornings

:::: md-columns

::::: md-stat {data-tone="caution"}
Before, September

**412 open**

61% older than two days

:::::: md-meter {data-value="61" data-max="100" data-label="September: 61 percent of open tickets older than two days" data-tone="caution"}

::::::

:::::

::::: md-stat {data-tone="success"}
After, December

**138 open**

14% older than two days

:::::: md-meter {data-value="14" data-max="100" data-label="December: 14 percent of open tickets older than two days" data-tone="success"}

::::::

:::::

::::

:::: md-delta {data-tone="success"}
Backlog removed

**−274 tickets**

::::

:::

## Plan for Q1

::: md-progress {data-value="3" data-max="5" data-label="Q1 plan items started"}

3 of 5 plan items started.

:::

::: road timeline {data-road-progress-mode="milestones" data-road-current="2"}

- [Triage rota for every channel](/docs/examples/data-storytelling/#before-and-after-the-triage-rota) done
- [Forum owner named](/docs/examples/data-storytelling/#where-the-replies-got-faster) done
- [Reopen review every Friday](/docs/examples/data-storytelling/#the-quarter-in-three-numbers) January
- [Macros for the top ten questions](/docs/examples/tables-and-data/) February
- [Reopen rate under 5%](/docs/examples/data-storytelling/#the-quarter-in-three-numbers) March
:::

The road uses `data-road-progress-mode="milestones"` so the first two entries
stay filled no matter where the reader scrolls.

## Copy the Markdown

:::: md-source {data-label="Source: three stats with sparklines"}

````markdown
::: md-grid {data-columns="3" data-gap="lg"}

:::: md-stat {data-tone="success"}
Median first reply

**3 h 10 min**

down from 9 h 40 min in Q3

::::: md-sparkline {data-values="9.7 8.9 7.2 6.0 4.8 4.1 3.5 3.2" data-label="Median first reply in hours, last eight weeks" data-tone="success"}

Last eight weeks

:::::

::::

:::: md-stat
Tickets closed

**1,284**

12% more than Q3

::::: md-sparkline area {data-values="88 92 101 97 110 104 118 121" data-label="Tickets closed per week"}

Per week, Q4

:::::

::::

:::
````

::::

:::: md-source {data-label="Source: before and after with meters and a delta"}

````markdown
::: md-layout

Ticket backlog on Monday mornings

:::: md-columns

::::: md-stat {data-tone="caution"}
Before, September

**412 open**

61% older than two days

:::::: md-meter {data-value="61" data-max="100" data-label="September: 61 percent older than two days" data-tone="caution"}

::::::

:::::

::::: md-stat {data-tone="success"}
After, December

**138 open**

14% older than two days

:::::: md-meter {data-value="14" data-max="100" data-label="December: 14 percent older than two days" data-tone="success"}

::::::

:::::

::::

:::: md-delta {data-tone="success"}
Backlog removed

**−274 tickets**

::::

:::
````

::::

:::: md-source {data-label="Source: status, progress, chart, and road"}

````markdown
::: md-status {data-tone="success"}

Q4 target met: first reply under 4 hours

:::

```chartjs
{
  "title": "Median first reply by channel",
  "caption": "Hours from ticket creation to the first human reply.",
  "type": "bar",
  "data": {
    "labels": ["Email", "Chat", "Forum", "Phone callback"],
    "datasets": [
      {"label": "Q3", "data": [11.2, 4.1, 18.5, 6.0], "backgroundColor": "#8a94a6"},
      {"label": "Q4", "data": [3.4, 0.6, 7.9, 2.5], "backgroundColor": "#4f8cc9"}
    ]
  }
}
```

::: md-progress {data-value="3" data-max="5" data-label="Q1 plan items started"}

3 of 5 plan items started.

:::

::: road timeline {data-road-progress-mode="milestones" data-road-current="2"}

- [Triage rota for every channel](/support/rota/) done
- [Forum owner named](/support/forum/) done
- [Reopen review every Friday](/support/reopens/) January
:::
````

::::

## Notes for authors

- `md-stat` reads its paragraphs in order: label, **value**, secondary text.
  Put a sparkline or meter after them.
- `data-label` on a meter, progress bar, or sparkline is read by screen
  readers but not shown. Write the visible number in the content as well.
- Tones (`success`, `caution`, `danger`) use the palette's semantic colors, so
  they follow light and dark mode. Always say the status in words too.
- The Chart.js colors are set in the JSON. Grey axes (`#8a94a6`) keep the
  chart readable on light and dark backgrounds.
