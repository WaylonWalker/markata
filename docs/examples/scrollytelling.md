---
title: "Fourteen minutes to three: a scrollytelling story"
description: "A three-chapter scroll-driven story about a CI pipeline, built with md-scrolly stages, Chart.js, md-stat, and sticky md-section heads."
date: 2026-12-24
published: true
slug: /docs/examples/scrollytelling/
content_width: wide
tags:
  - documentation
  - examples
  - scrollytelling
  - charts
---

This is an example post. It tells one story in three chapters. Each chapter
keeps its title on screen, and each chart or number stays in view while short
steps scroll past. Everything below is plain Markdown. Scroll slowly, then
open the source at the end of each chapter to copy it.

The guide for these components is [Scrollytelling](/docs/guides/scrollytelling/).

::: md-section {.sticky}
## 01 · The slow year

Our docs site build crept from six minutes to fourteen in twelve months.

:::: md-scrolly {#slow-year}
::::: md-stage
```chartjs
{
  "title": "Median CI build time, 2026",
  "caption": "Minutes per build on the main branch. Lower is better.",
  "type": "line",
  "data": {
    "labels": ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"],
    "datasets": [{
      "label": "Minutes per build",
      "data": [6.1, 6.4, 7.0, 7.8, 8.2, 9.5, 10.1, 11.0, 11.8, 12.6, 13.4, 14.2],
      "borderColor": "#4f8cc9",
      "backgroundColor": "rgba(79, 140, 201, 0.18)",
      "fill": true,
      "tension": 0.3
    }]
  },
  "options": {
    "plugins": {"legend": {"display": false}},
    "scales": {
      "x": {"ticks": {"color": "#8a94a6"}, "grid": {"color": "rgba(138, 148, 166, 0.2)"}},
      "y": {"beginAtZero": true, "ticks": {"color": "#8a94a6"}, "grid": {"color": "rgba(138, 148, 166, 0.2)"}}
    }
  }
}
```
:::::
::::: md-step {data-highlight="Jan"}
**January.** A clean build took about six minutes. Nobody complained.
:::::
::::: md-step {data-highlight="Jun"}
**June.** We passed 2,000 pages. Builds reached nine and a half minutes,
and people started to batch their pushes to avoid the wait.
:::::
::::: md-step {data-highlight="Dec"}
**December.** Fourteen minutes. Every pull request waited longer for CI than
for review.
:::::
::::

???+ example "Markdown source for chapter 1"

    ````markdown
    ::: md-section {.sticky}
    ## 01 · The slow year

    Our docs site build crept from six minutes to fourteen in twelve months.

    :::: md-scrolly {#slow-year}
    ::::: md-stage
    ```chartjs
    {
      "title": "Median CI build time, 2026",
      "caption": "Minutes per build on the main branch. Lower is better.",
      "type": "line",
      "data": {
        "labels": ["Jan", "Feb", "Mar", "Apr", "May", "Jun",
                   "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"],
        "datasets": [{
          "label": "Minutes per build",
          "data": [6.1, 6.4, 7.0, 7.8, 8.2, 9.5, 10.1, 11.0, 11.8, 12.6, 13.4, 14.2],
          "borderColor": "#4f8cc9",
          "backgroundColor": "rgba(79, 140, 201, 0.18)",
          "fill": true
        }]
      }
    }
    ```
    :::::
    ::::: md-step {data-highlight="Jan"}
    **January.** A clean build took about six minutes. Nobody complained.
    :::::
    ::::: md-step {data-highlight="Dec"}
    **December.** Fourteen minutes.
    :::::
    ::::
    :::
    ````

:::

::: md-section {.sticky}
## 02 · Where the time went

A profile showed that most of the build repeated work it had already done.

:::: md-scrolly {#where-time-went}
::::: md-stage
```chartjs
{
  "title": "Time per build stage, December",
  "caption": "Minutes spent in each stage of one fourteen-minute build.",
  "type": "bar",
  "data": {
    "labels": ["Render Markdown", "Minify CSS and JS", "Image resize", "Feeds", "Write"],
    "datasets": [{
      "label": "Minutes",
      "data": [6.2, 3.1, 2.6, 1.4, 0.9],
      "backgroundColor": ["#e8a33d", "#e8a33d", "#e8a33d", "#4f8cc9", "#4f8cc9"]
    }]
  },
  "options": {
    "indexAxis": "y",
    "aspectRatio": 1.3,
    "plugins": {"legend": {"display": false}},
    "scales": {
      "x": {"beginAtZero": true, "ticks": {"color": "#8a94a6"}, "grid": {"color": "rgba(138, 148, 166, 0.2)"}},
      "y": {"ticks": {"color": "#8a94a6"}, "grid": {"display": false}}
    }
  }
}
```
:::::
::::: md-step {data-highlight="render"}
**Render Markdown: 6.2 minutes.** Every build rendered all 2,400 pages, even
when one page changed.
:::::
::::: md-step {data-highlight="minify"}
**Minify: 3.1 minutes.** The same 68 stylesheets were minified on every run.
:::::
::::: md-step {data-highlight="images"}
**Images: 2.6 minutes.** Thumbnails were resized again although the source
images had not changed in months.
:::::
::::: md-step {data-highlight="rest"}
The three orange stages are **repeat work**. Together they are 11.9 of the 14.2
minutes.
:::::
::::

??? example "Markdown source for chapter 2"

    ````markdown
    :::: md-scrolly {#where-time-went}
    ::::: md-stage
    ```chartjs
    {
      "title": "Time per build stage, December",
      "caption": "Minutes spent in each stage of one fourteen-minute build.",
      "type": "bar",
      "data": {
        "labels": ["Render Markdown", "Minify CSS and JS", "Image resize", "Feeds", "Write"],
        "datasets": [{"label": "Minutes", "data": [6.2, 3.1, 2.6, 1.4, 0.9]}]
      },
      "options": {"indexAxis": "y"}
    }
    ```
    :::::
    ::::: md-step {data-highlight="render"}
    **Render Markdown: 6.2 minutes.** Every build rendered all 2,400 pages.
    :::::
    ::::: md-step {data-highlight="minify"}
    **Minify: 3.1 minutes.** The same 68 stylesheets, every run.
    :::::
    ::::
    ````

:::

::: md-section {.sticky}
## 03 · Three minutes

We cached each stage by content hash. A typical pull request now rebuilds only
what it changed.

:::: md-scrolly {#three-minutes}
::::: md-stage {.decorative}
:::::: md-stat {data-tone="success"}
Median build, January 2027

**3.1 min**

down from 14.2 minutes

::::::: md-sparkline area {data-values="14.2 12.9 8.4 5.0 3.6 3.1" data-label="Median build minutes, six weeks after caching" data-tone="success"}

Six weeks after the change

:::::::

::::::
:::::
::::: md-step
**Week one.** Markdown rendering is cached by the hash of each page. The
median build drops from 14.2 to 8.4 minutes.
:::::
::::: md-step
**Week three.** Minified CSS and JavaScript are cached too. Builds reach five
minutes.
:::::
::::: md-step
**Week six.** Thumbnails are reused when the source image is unchanged. The
median build is **3.1 minutes**, 78% faster than in December.
:::::
::::

The stage above is marked `{.decorative}` because every step states its own
number. Screen readers skip the repeated stat and read the steps.

??? example "Markdown source for chapter 3"

    ````markdown
    :::: md-scrolly {#three-minutes}
    ::::: md-stage {.decorative}
    :::::: md-stat {data-tone="success"}
    Median build, January 2027

    **3.1 min**

    down from 14.2 minutes

    ::::::: md-sparkline area {data-values="14.2 12.9 8.4 5.0 3.6 3.1" data-label="Median build minutes, six weeks after caching" data-tone="success"}

    Six weeks after the change

    :::::::

    ::::::
    :::::
    ::::: md-step
    **Week one.** Markdown rendering is cached. 8.4 minutes.
    :::::
    ::::: md-step
    **Week six.** The median build is **3.1 minutes**.
    :::::
    ::::
    ````

:::

## How this page is built

- Each chapter is an `md-section {.sticky}`. The leading `## 01 · Title`
  heading becomes a sticky band with a large kicker.
- Each scrolly has **one** `md-stage` and two to four `md-step` children.
  The scrolly uses `::::` and its children use `:::::`, so the steps can
  never nest by accident.
- Chart stages have a `title`, so their data table folds away when the chart
  draws. Without JavaScript the table stays open and the steps stack under it.
- The chart colors are mid tones, and the axes use a grey (`#8a94a6`) that
  reads on light and dark palettes. Chart.js canvases do not follow the site
  theme on their own.

Related: [Data storytelling example](/docs/examples/data-storytelling/),
[Charts with fallback tables](/docs/guides/markdown-chart-fallback/),
[Markdown containers](/docs/guides/markdown-containers/).
