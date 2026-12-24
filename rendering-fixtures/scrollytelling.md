---
title: "Scrollytelling"
description: "md-scrolly sticky stage with steps in both fence nesting orders, a decorative stage, and a sticky section head"
slug: "scrollytelling"
date: 2026-12-24
published: true
---

# Scrollytelling

Every case has an `id` so tests can check its shape. The output contract is
in `spec/spec/SCROLLYTELLING.md`.

## Chart stage, outer fence longer

:::: md-scrolly {#chart-stage}
::: md-stage
```chartjs
{
  "title": "Failures per 1,000 runs, 2027",
  "type": "line",
  "data": {
    "labels": ["Q1", "Q2", "Q3", "Q4"],
    "datasets": [{ "label": "Failures per 1,000 runs", "data": [1.4, 1.2, 1.0, 0.9] }]
  }
}
```
:::
::: md-step {data-highlight="Q1"}
**Q1 2027.** 1.4 failures per 1,000 runs.
:::
::: md-step {data-highlight="Q3" data-value="1.0"}
**Q3.** The ceiling drops to 1.0.
:::
::::

## Decorative stage, outer fence shorter

::: md-scrolly {#decorative-stage}

:::: md-stage {.decorative}

**1.0**

::::

:::: md-step {data-value="1.4"}

We start at 1.4 failures per 1,000 runs.

::::

:::: md-step {data-value="1.0"}

We end the year at 1.0.

::::

:::

## Sticky section

::: md-section {#sticky-section .sticky}
## 02 · The ceiling drops

The head title sticks while this section is on screen.

:::: md-scrolly {#nested-scrolly}
::: md-step
Steps without a stage still activate.
:::
::: md-step
The last step is active at the bottom of the page.
:::
::::
:::
