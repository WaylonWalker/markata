---
title: "Scrollytelling"
description: "Build scroll-driven stories in Markdown: a sticky stage beside steps that activate as the reader scrolls, plus sticky section heads"
date: 2026-12-24
published: true
slug: /docs/guides/scrollytelling/
tags:
  - documentation
  - markdown
  - containers
  - charts
  - themes
---

Scrollytelling puts a **stage** (a chart, a big number, an image) next to a
column of **steps**. As the reader scrolls, one step at a time becomes active
and the stage stays in view. You write it in Markdown only, with
[Markdown containers](/docs/guides/markdown-containers/). No template, plugin,
config, or JavaScript of your own is needed.

## Quick start

`md-scrolly` holds one `md-stage` and any number of `md-step` children:

````markdown
:::: md-scrolly {#failures}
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
**Q1 2027.** We start the year at 1.4 failures per 1,000 runs.
:::
::: md-step {data-highlight="Q2"}
**Q2.** Retries on the flaky runners bring it to 1.2.
:::
::: md-step {data-highlight="Q3" data-value="1.0"}
**Q3.** The ceiling drops to 1.0.
:::
::: md-step {data-highlight="Q4"}
**Q4.** We finish the year at 0.9.
:::
::::
````

This renders as:

:::: md-scrolly {#failures}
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
**Q1 2027.** We start the year at 1.4 failures per 1,000 runs.
:::
::: md-step {data-highlight="Q2"}
**Q2.** Retries on the flaky runners bring it to 1.2.
:::
::: md-step {data-highlight="Q3" data-value="1.0"}
**Q3.** The ceiling drops to 1.0.
:::
::: md-step {data-highlight="Q4"}
**Q4.** We finish the year at 0.9.
:::
::::

Rules:

- Give the outer container more colons than its children (`::::` around
  `:::`), or fewer (`:::` around `::::`). Both work, with or without blank
  lines around the fences.
- Put the stage first. A scrolly without a stage is a column of steps.
- Use one stage per scrolly. Only direct `md-stage` and `md-step` children
  count.
- Give a stage chart a `title`. Its data table then folds away once the
  chart draws, so the stage stays compact. Without JavaScript the table stays
  open.
- Compact horizontal bar charts (up to four bars) grow to fill the stage
  instead of keeping their short in-article height.

## How it behaves

| Where | What the reader sees |
|-------|----------------------|
| Wide screens | The stage sticks in the left column. Steps scroll past on the right. A step becomes active when its top reaches a line 45% down the screen. |
| Phones (820px wide or less) | The stage sticks at the top at 45% of the screen height. Steps scroll beneath it. A step becomes active when its top reaches a line about a third of the way into the free space below the stage, so the active step is the one you can read. |
| No JavaScript | One stacked column: the stage, then every step. Nothing is hidden or dimmed. |
| Reduced motion | Steps still activate, but the change is instant. |
| Print | Every step is printed in order, with the stage once at the top. |

The first step is active when the page loads. The last step is active when
the reader reaches the bottom of the page.

## Step data and the stage

Any `data-*` attribute on a step is kept in the HTML of a site build. In
standalone renders (the Python renderer, `markata render`, the browser
editor), raw HTML is off and only the step attributes Markata knows pass:
`data-highlight`, `data-show`, `data-mark`, `data-caption`, `data-value` and
the other [component data attributes](/docs/guides/python-renderer/#data-attributes-in-standalone-renders).
Applications add their own names with `safe_data_attrs`. When a step becomes
active, the runtime:

- adds the class `is-active` and `aria-current="step"` to the step;
- sets `data-md-active="N"` (0-based) on the `md-scrolly` and on the stage;
- copies the step's `data-*` attributes onto the stage, so the stage above
  has `data-highlight="Q3" data-value="1.0"` while the third step is active.

Use this to change the stage with CSS only. For example, show a different
caption per step:

```css
.md-stage .caption { display: none; }
.md-stage[data-md-active="0"] .caption-start,
.md-stage[data-md-active="3"] .caption-end { display: block; }
```

Scope any rule that hides, dims or moves content to
`.md-scrolly[data-md-active]`. That attribute appears only when the script
runs, so pages stay readable without JavaScript.

Charts and stat counters that react to `data-highlight`, `data-show` or
`data-value` on their own are planned. Today the attributes are passed through
and mirrored, ready for your CSS or script.

## The `md:step` event

Each time the active step changes (including the first activation on load),
the `md-scrolly` element fires a bubbling `md:step` event:

```js
document.addEventListener('md:step', (event) => {
  const {index, step, data} = event.detail;
  // index: 0-based step number
  // step:  the active .md-step element
  // data:  a copy of step.dataset, for example {highlight: "Q3", value: "1.0"}
  console.log(event.target.id, index, data.highlight);
});
```

The event does not fire again while the same step stays active. The event
name and detail shape are a stable contract. If your script loads after the
page, read the current step from `data-md-active`.

## Accessibility

- Steps are ordinary content in reading order. The script never moves or
  traps keyboard focus. Tabbing to a link in a step scrolls it into view and
  makes it active.
- A stage is read by screen readers by default, because it often holds real
  information, such as a chart and its data table.
- When the stage only repeats what the steps say (for example a big number
  that each step also states), mark it decorative. The renderer then adds
  `aria-hidden="true"`:

````markdown
::: md-scrolly

:::: md-stage {.decorative}
**1.0**
::::

:::: md-step
We start at 1.4 failures per 1,000 runs.
::::

:::: md-step
We end the year at 1.0.
::::

:::
````

Do not mark a stage decorative when it holds links, controls, a chart's data
table, or anything the steps do not say.

## Sticky section heads

Add `.sticky` to a [story section](/docs/guides/markdown-containers/#markdown-story-pages)
to keep its title (kicker and heading) at the top of the screen while the
section is on screen. The next section's title replaces it.

````markdown
::: md-section {.sticky}
## 02 · The ceiling drops

A lede that scrolls normally.

The rest of the section, including any md-scrolly.
:::
````

The sticky title is a band with an opaque background, so content scrolls
beneath it. A scrolly inside a sticky section places its stage below the
band. Sticky sections need no JavaScript.

## Theming

Colours and offsets come from CSS custom properties. Each one defaults to the
site palette, so the components follow your theme and its light and dark
modes. The defaults pass WCAG AA contrast in the default light and dark
palettes.

| Token | Default | Controls |
|-------|---------|----------|
| `--md-accent` | `var(--color-primary)` | accent colour |
| `--md-accent-ink` | `var(--color-background)` | text drawn on an accent fill |
| `--md-step-bg` | `var(--color-background)` | step background |
| `--md-step-active-bg` | `var(--color-surface)` | active step background |
| `--md-step-active-ink` | `var(--color-text)` | active step text |
| `--md-step-active-border` | `var(--md-accent)` | active step left border |
| `--md-stage-bg` | `var(--color-background)` | stage background |
| `--md-sticky-bg` | `var(--color-background)` | sticky section band background |
| `--md-sticky-top` | header height if the site header sticks, else `0px` | distance of sticky bands from the top |
| `--md-stage-top` | `--md-sticky-top` + `1rem` | distance of the sticky stage from the top on wide screens |
| `--md-stage-height-phone` | `45vh` | stage height on phones |

Override them in your site CSS. For example, a yellow accent on a charcoal
page:

```css
:root {
  --md-accent: #ffcd11;
  --md-accent-ink: #1a1a1a;
  --md-step-bg: #1f2124;
  --md-step-active-bg: #2b2e33;
  --md-step-active-ink: #ffffff;
  --md-stage-bg: #17191b;
  --md-sticky-bg: #17191b;
  --md-stage-height-phone: 40vh;
}
```

When the site header really sticks to the top as you scroll, the default
theme places sticky bands and stages under it for you. When the header
scrolls away (as in the docs layout), they stick flush at the top. With a
fixed header of your own outside `.site-header`, set `--md-sticky-top` to its
height.

## Python and standalone rendering

`markata.render(md, inline_assets=True)` and `markata-go render --inline-assets`
include the scrolly CSS and script inline, and only when the document contains
an `md-scrolly`. The result's `features["scrolly"]` is `true` for those
documents. Nothing is loaded from a CDN. In a site build, only pages with a
scrolly load `css/md-scrolly.css` and `js/md-scrolly.js`.

## Common mistakes

- **Steps nest inside each other.** Close each `md-step` before the next one,
  and give the scrolly a different colon count from its steps.
- **Content hidden without JavaScript.** Scope custom dimming or hiding rules to
  `.md-scrolly[data-md-active]`.
- **Stage covered by the site header.** Set `--md-sticky-top` to the header
  height.
- **Stage too tall on phones.** Lower `--md-stage-height-phone`, or keep the
  stage content small. The stage scrolls inside itself when it is too tall.

## Related

- [Markdown containers](/docs/guides/markdown-containers/)
- [Charts with Chart.js fallbacks](/docs/guides/markdown-chart-fallback/)
- [Roads](/docs/guides/roads/) for scroll-drawn timelines
- [Python renderer](/docs/guides/python-renderer/)
