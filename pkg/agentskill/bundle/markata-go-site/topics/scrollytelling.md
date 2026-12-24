# Scrollytelling

Use this topic when a user wants a scroll-driven story: a chart, number or
image that stays in view while short steps scroll past, or section titles
that stay on screen. It is built in to the default theme and the standalone
renderer (`markata.render(md, inline_assets=True)`). Write Markdown only. Do
not add raw HTML, templates or JavaScript for it.

## Sticky stage with steps

~~~~markdown
:::: md-scrolly {#failures}
::: md-stage
```chartjs
{"title": "Failures per 1,000 runs", "type": "line", "data": {"labels": ["Q1", "Q2", "Q3", "Q4"],
 "datasets": [{"label": "Failures per 1,000 runs", "data": [1.4, 1.2, 1.0, 0.9]}]}}
```
:::
::: md-step {data-highlight="Q1"}
**Q1 2027.** 1.4 failures per 1,000 runs.
:::
::: md-step {data-highlight="Q3" data-value="1.0"}
**Q3.** The ceiling drops to 1.0.
:::
::::
~~~~

Rules:

- One `md-stage` first, then two to about eight `md-step` children. Each step
  is one short idea (one to three sentences).
- Give the scrolly a different colon count from its children (`::::` around
  `:::`, or `:::` around `::::`). Close every step before the next.
- Step `data-*` attributes are copied onto the stage when the step is active
  (`data-md-active="N"` too). Today no chart reacts to them by itself, so do
  not promise highlighting; the step text must carry the meaning.
- Use `::: md-stage {.decorative}` only when the stage repeats the steps
  exactly (adds `aria-hidden="true"`). Never for charts, links or data tables.
- A chart stage keeps the normal Chart.js rules from `topics/chart-authoring.md`
  (real JSON, a no-JS data table fallback). Give it a `title` so the data
  table folds away once the chart draws and the stage stays compact.

## Sticky section titles

`::: md-section {.sticky}` with a leading `## 01 · Title` keeps the kicker and
title at the top while that section is on screen. Use it for long chapters,
not for every section.

## Behaviour to rely on

- Without JavaScript and in print, everything is one readable stacked column.
- Phones (820px or less) stick the stage on top at 45vh.
- The `md:step` event (`detail: {index, step, data}`) is the hook for custom
  site scripts. Themes recolour with `--md-accent`, `--md-step-*`,
  `--md-stage-*` and `--md-sticky-*` tokens; see the docs guide
  `/docs/guides/scrollytelling/`.

## Verify

Build or serve the site, then scroll the page at a wide width and at a phone
width: one step is highlighted at a time and the stage stays in view.
