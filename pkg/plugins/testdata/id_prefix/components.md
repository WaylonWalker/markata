# Every id generator

Links: [setup](#setup), [repeat](#setup-1), [custom](#custom-id),
[stage](#story), [paragraph](#para-id), and [host page](#host-anchor).
A note[^1] and a named note[^named].

## Setup

## Setup

## Custom heading {#custom-id}

Paragraph with an id.
{#para-id}

[^1]: First footnote.
[^named]: Named footnote.

:::: md-tabs {data-label="Languages"}
::: md-tab {data-label="Python"}
Python tab.
:::
::: md-tab {data-label="Go"}
Go tab.
:::
::::

:::: md-tabs
::: md-tab
Second group, first tab.
:::
::: md-tab
Second group, second tab.
:::
::::

::: note {#described aria-describedby="para-id" aria-labelledby="custom-id host-label"}
A container that references ids by attribute.
:::

::: md-checklist
- [ ] Unchecked
- [x] Checked
:::

??? tip "Collapsed details"
    Hidden body.

:::: md-scrolly {#story}
::: md-stage
**1.0**
:::
::: md-step {data-value="1.4"}
First step.
:::
::: md-step {data-value="1.0"}
Second step.
:::
::::

```chartjs
{
  "title": "Titled chart",
  "caption": "With a caption that the canvas describes.",
  "type": "bar",
  "data": {"labels": ["a", "b"], "datasets": [{"label": "x", "data": [1, 2]}]}
}
```

```chartjs
{"type": "line", "data": {"labels": ["a", "b"], "datasets": [{"label": "y", "data": [3, 4]}]}}
```

```mermaid
graph TD
  A --> B
```

```mermaid
graph LR
  C --> D
```

```mermaid
sequenceDiagram
  A->>B: hello
```

| Column | Value |
|--------|-------|
| a      | 1     |
