# Scrollytelling Specification

This document specifies scroll-driven Markdown components: `md-scrolly` (a
sticky stage beside scrolling steps) and `md-section {.sticky}` (a section head
that sticks while its section is on screen). Authors write Markdown only. The
components are built from ordinary [Markdown containers](MARKDOWN_CONTAINERS.md)
and their attribute syntax; raw HTML is never required.

The class names, attributes, theme tokens and the `md:step` event in this
document are a **stable public contract**. Downstream themes (for example
hosts that render with the Python wheel) style against them, and future
components such as stage reactions and `md-flow` build on the event. Renaming
or removing any of them is a breaking change.

## Authoring

~~~~markdown
:::: md-scrolly {#failures}
::: md-stage
```chartjs
{ "title": "Failures per 1,000 runs", "type": "line", "data": { "labels": ["Q1", "Q2", "Q3", "Q4"],
  "datasets": [{ "label": "Failures per 1,000 runs", "data": [1.4, 1.2, 1.0, 0.9] }] } }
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

- `md-scrolly` holds at most one `md-stage` and one or more `md-step`
  children. Both nesting orders of the container fences work (outer `::::`
  with inner `:::`, or outer `:::` with inner `::::`), as defined in
  MARKDOWN_CONTAINERS.md.
- Steps may carry any `data-*` attribute with the existing attribute block
  syntax. Site builds pass them through unchanged. When raw HTML is disabled
  (standalone, Python and WASM renders), only names in the component data
  allowlist (`data-highlight`, `data-show`, `data-mark`, `data-caption`,
  `data-value` and the others in
  [PYTHON_RENDERER.md](PYTHON_RENDERER.md#component-data-attributes)) or in the
  host's `safe_data_attrs` pass, so the stage mirrors only those.
- The stage is optional. A scrolly without a stage is a column of steps that
  still activate and fire events.
- Only direct children count: `md-stage` and `md-step` containers nested
  deeper are ordinary containers.

## Rendered HTML (server side)

```html
<section id="failures" class="md-scrolly">
<div class="md-stage">…</div>
<div class="md-step" data-highlight="Q1">…</div>
<div class="md-step" data-highlight="Q3" data-value="1.0">…</div>
</section>
```

- `md-scrolly` MUST render as a `section` that keeps its classes, ID and
  attributes. `md-stage` and `md-step` render as `div` elements in source
  order. Steps MUST stay in document order.
- The server MUST NOT emit `data-md-active`, `is-active` or `aria-current`.
  These are runtime state. Their absence is what keeps the no-JS page a
  plain, fully readable column (see "Live marker").

## Runtime contract

When `js/md-scrolly.js` runs:

| Element | State | Meaning |
|---------|-------|---------|
| `section.md-scrolly` | `data-md-active="N"` | 0-based index of the active step |
| active `.md-step` | class `is-active`, `aria-current="step"` | exactly one step per scrolly |
| other `.md-step` | neither | |
| `.md-stage` | `data-md-active="N"` plus every `data-*` of the active step | generic fallback so CSS can react |

- **Live marker.** `data-md-active` on `.md-scrolly` is set only by the
  runtime. Themes MUST scope any styling that dims, hides or moves steps to
  `.md-scrolly[data-md-active]`, so the page stays readable without
  JavaScript.
- **First and last.** The first step is active as soon as the runtime
  initializes. When the page is scrolled to the bottom and the scrolly's
  bottom edge is in view, the last step is active.
- **Active step selection (line rule).** A step becomes active when its top
  edge reaches a reading line, so the active step is always the one the
  reader can see and read. The active step is the last step whose
  `getBoundingClientRect().top` is at or above the line; before the first
  step reaches it, the first step is active. The line is:
  - wide screens (viewport wider than 820px): 45% down the viewport
    (`0.45 * innerHeight`);
  - phones (viewport 820px or narrower) with a stage: 35% of the way into the
    free space below the stage, `under + 0.35 * (innerHeight - under)`, where
    `under` is the stage's current `getBoundingClientRect().bottom` measured
    in each frame. It therefore includes `--md-sticky-top`, the stage's own
    sticky `top` and the `--md-scrolly-head` band offset, and follows the
    stage while it scrolls in or out. When the stage bottom is not inside the
    viewport the wide-screen line applies.
  - Consequence: on a phone, a step activates while it is visible below the
    stage, never while it is still below the viewport or hidden under the
    stage.
- **Stage mirroring.** On each change the stage loses the `data-*` copied from
  the previous step (restoring any value the author set on the stage itself)
  and gains the new step's `data-*`. Stage attributes the author set that the
  step does not override are kept.
- **`md:step` event.** On every change of active step, including the first
  activation, the `section.md-scrolly` dispatches
  `new CustomEvent('md:step', {bubbles: true, detail: {index, step, data}})`:
  - `index`: 0-based step index (number);
  - `step`: the active `.md-step` element;
  - `data`: a plain object copy of the step's `dataset` (keys as in
    `element.dataset`, for example `data-highlight` becomes `highlight`).
  The event MUST NOT fire when the active step does not change. Listeners
  that register after initialization read the current state from
  `data-md-active`. Future stage reactions and `md-flow` MUST build on this
  event rather than adding their own scroll handlers.
- **One handler per page.** A single passive `scroll` listener and a single
  `resize` listener, throttled with `requestAnimationFrame`, serve every
  scrolly on the page. All layout reads for a frame (band heights, scrolly,
  step and stage rects) happen before any writes (step state, stage
  mirroring, internal custom properties); when a write moves a stage, the
  runtime measures again in the next frame. Scrollies removed from the
  document are dropped at the start of every frame and never fire `md:step`.
- **Idempotent.** The script MUST be safe to load more than once
  (`window.MarkataScrolly.scan()` re-scans). It MUST pick up new scrollies on
  `view-transition-complete` and `pageshow` and forget ones removed from the
  document.
- **Focus.** The runtime MUST NOT move, trap or steal focus, and MUST NOT
  add `tabindex`. When focus enters a step (a `focusin` inside a
  `.md-step`), that step is preferred: while it is in view (its top above the
  viewport bottom and its bottom below the top edge, or below the stage on
  phones) it is the active step, whatever the line rule says, so tabbing to a
  link in a step makes that step active even when the browser scrolls it just
  under the line. The preference ends on `focusout` or once the step leaves
  view; then the line rule applies again.

## Layout and behaviour (default theme)

- **Wide screens** (live, viewport > 820px): two columns. The stage is sticky
  in the first column at `top: var(--md-stage-top)` (plus the height of a
  sticky section band, see below), about one viewport tall with its content
  centred when it fits. Content taller than the stage scrolls inside it from
  its first child (auto margins, never `justify-content: center`, so nothing
  overflows above the scroll origin). The stage spans one grid row per step
  (the runtime sets the internal custom property `--md-scrolly-steps`), so it
  stays stuck for any number of steps. The steps scroll past in the second
  column, spaced so about one step is near the reading line at a time. A
  scrolly without a stage keeps one full-width column (the second column is
  an implicit grid track that only exists when steps are placed in it).
  Steps after the stage take the second column without `:has()`; browsers
  with `:has()` also handle a stage written after some steps.
- **Phone** (live, viewport ≤ 820px): one column. The stage sticks flush at
  `top: var(--md-sticky-top)` (plus a sticky section band), so no step shows
  above it, at `height: var(--md-stage-height-phone)` (default `45vh`) with an opaque
  `--md-stage-bg`, above the steps (z-index), and scrolls internally when its
  content is taller. Steps scroll beneath it.
- **No JavaScript**: one stacked column, the stage first and static, then
  every step at its natural height. Nothing is hidden, dimmed or sticky.
- **`prefers-reduced-motion: reduce`**: steps still activate, but state
  changes apply at once. Transitions are only declared under
  `prefers-reduced-motion: no-preference`; the runtime never tweens.
- **Print**: one column, the stage once at the top (static, not repeated),
  then every step fully visible at its natural height with no dimming.
- Inactive steps in live mode use `--color-text-muted` text (never opacity),
  so text contrast is kept.

## Charts on a stage

A Chart.js figure on a stage keeps its usual markup. Compact horizontal bar
charts (`figure.chartjs-figure-compact`, capped at 130px with a 3:1 ratio in
articles) MUST fill the stage instead: the stage lifts the canvas
`max-height` cap and gives the canvas box a height (wide screens
`min(24rem, 50vh)`, phones `max(7rem, var(--md-stage-height-phone) - 8rem)`),
and the runtime turns off that chart's fixed aspect ratio
(`maintainAspectRatio = false`, then `resize()`) so it fills the box. The
runtime re-checks stage charts on its forced frames (init, `load`, `resize`),
so charts created after the runtime are fitted too.

## Accessibility

- Steps are normal document content in source order.
- **Decorative stage rule.** The stage is exposed to assistive technology by
  default, because it usually carries real content (for example a chart with
  its data table fallback). When the stage only repeats what the steps
  already say, the author marks it decorative:
  `::: md-stage {.decorative}` (or `::: md-stage decorative`). The renderer
  MUST then emit `aria-hidden="true"` on the stage. Authors MUST NOT mark a
  stage decorative when it contains links, form controls or other
  interactive content, or information that is not in the steps. An authored
  `aria-hidden` attribute is passed through as usual.
- Focus is never trapped (see runtime contract).
- With the default tokens, text and active-border contrast MUST pass WCAG AA
  in the default light and dark palettes: step text and active step text at
  4.5:1 against their backgrounds; the active border at 3:1 against the
  active step background.

## Sticky section heads

`::: md-section {.sticky}` (or `::: md-section sticky`) keeps the
[story section](MARKDOWN_CONTAINERS.md#story-layout-primitives) structure and
makes its head title sticky:

- The section MUST render as a single column at every width (the 16rem head
  column does not apply).
- The H2 (kicker plus title) MUST stick at `top: var(--md-sticky-top)` while
  its section is on screen, and stop at the end of its section. It MUST have
  an opaque `--md-sticky-bg` background so content scrolls beneath it. The
  lede paragraph scrolls normally. The kicker is shown inline before the
  title, at the title size, in the sticky band.
- A section without a leading H2 has nothing to stick and renders unchanged.
- No JavaScript is required (the runtime only adds a really sticky site
  header's height in site builds). Print shows a static heading.
- A live `md-scrolly` inside a sticky section offsets its sticky stage by the
  band's measured height (the runtime sets the internal custom property
  `--md-scrolly-head` on the scrolly; it is not part of the theme contract,
  nor is `--md-scrolly-steps`).

## Theme tokens

The default theme defines these custom properties on `:root` in the `tokens`
cascade layer (`css/variables.css`). Hosts override them with their own
`:root` rules. Unlayered host rules always win.

| Token | Default | Used for |
|-------|---------|----------|
| `--md-accent` | `var(--color-primary)` | component accent |
| `--md-accent-ink` | `var(--color-background)` | text or icons drawn on an `--md-accent` fill |
| `--md-step-bg` | `var(--color-background)` | step background |
| `--md-step-active-bg` | `var(--color-surface)` | active step background |
| `--md-step-active-ink` | `var(--color-text)` | active step text |
| `--md-step-active-border` | `var(--md-accent)` | active step left border |
| `--md-stage-bg` | `var(--color-background)` | stage background (opaque on phones) |
| `--md-sticky-bg` | `var(--color-background)` | sticky section band background (opaque) |
| `--md-sticky-top` | `var(--md-header-offset, 0px)` | top offset for sticky section bands (a really sticky site header's height, else `0px`) |
| `--md-stage-top` | `calc(var(--md-sticky-top) + 1rem)` | top offset of the sticky stage on wide screens |
| `--md-stage-height-phone` | `45vh` | stage height on phones |

Bands and stages sit under the site header only while it really sticks.
The `.site-header--sticky` class (from `header.sticky = true`) is NOT a
reliable signal: a later stylesheet can override its position (in the default
theme `search.css` sets `.site-header { position: relative }`, so the docs
layout header scrolls away). Instead, in site builds the runtime reads the
computed `position` of `.site-header`. Only when it is `sticky` or `fixed`
does it set the internal custom property `--md-header-offset` on the root
element to the header's sticky `top` plus its height; otherwise it sets
`0px`. It re-measures on its forced frames (init, `load`, `resize`).
Without JavaScript `--md-sticky-top` is `0px`, so bands stick flush at the
top. A host's own `:root` value for `--md-sticky-top` always wins.

Token names are part of the contract. Themes MUST NOT need to override
component selectors to recolour the components.

## Asset loading

- `render_markdown` MUST set `post.Extra["needs_md_scrolly"]` when the
  rendered HTML has a class attribute with the `md-scrolly` token. When it is
  true, both `base.html` trees MUST load `css/md-scrolly.css` and
  `js/md-scrolly.js` (deferred, in `<head>` so view transitions run it).
  Pages without a scrolly MUST NOT load the CSS. `render_markdown` MUST also
  set `post.Extra["needs_md_sticky_section"]` for a class attribute with both
  the `md-section` and `sticky` tokens; site pages with it load only
  `js/md-scrolly.js`, to measure the header (see "Theme tokens"). Pages with
  neither MUST NOT load the script. `conditional-css.js` MUST load the CSS
  after a view transition to a page with `.md-scrolly`, and the script for
  `.md-scrolly` or `.md-section.sticky`.
- Sticky section heads and the theme tokens live in the always-loaded
  `components.css` and `variables.css`; they work without JavaScript. The
  standalone renderer does not load the runtime for sticky sections alone.
- The standalone renderer (`markata-go render`, the Python wheel
  `markata.render()`, WASM) MUST report the boolean feature `scrolly` and add
  `css/md-scrolly.css` (head) and `js/md-scrolly.js` (body end) only when the
  fragment contains a scrolly. With `inline_assets` the CSS and JS MUST be
  inline `<style>` and `<script>` content with no external URL. The renderer
  capabilities MUST list `scrolly`.
- CSS purge MUST keep the runtime-only `is-active` class and the
  `data-md-active` attribute selectors.
- The runtime MUST stay small (about 150 lines, no vendored library) and make
  no network requests.

## Conformance tests

1. `md-scrolly` renders a `section`; stage and steps keep source order and
   step `data-*`, in both fence nesting orders.
2. `md-stage {.decorative}` renders `aria-hidden="true"`; a plain stage does not.
3. `needs_md_scrolly` is set only for pages with an `md-scrolly` class token,
   and the standalone renderer emits the CSS and JS inline only then.
4. Browser: first step active on load, activation follows scroll at a wide
   width and at a 390px phone width, each step activates when its top reaches
   the documented line (checked at 1440x900 and 390x844: the step is in the
   viewport, below the phone stage, and its top is at or just above the
   line), a compact bar chart fills the stage, the last step is active at the page
   bottom, `md:step` fires once per change with the correct detail, stage
   mirroring works, no-JS output is stacked with every step visible,
   reduced motion declares no transitions, print shows every step and the
   stage once at the top, default-token contrast passes in light and dark, a
   stage taller than the viewport is readable from its first child, a
   stage-less scrolly uses the full width, the stage spans every step's row
   (more than 99 steps), tabbing to a link activates its step at 1280x800 and
   390x844, and a removed scrolly fires no events.
5. `md-section {.sticky}` sticks its H2 inside the section only.
