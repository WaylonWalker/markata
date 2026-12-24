# Rich Markdown Authoring

Use this topic for the syntax of Markata's article primitives: icons, cards,
feature rows, tabs, metrics, searchable tables, checklists, published diffs,
terminal transcripts, display math, and source disclosures. Read
`topics/visual-authoring.md` first for *which* primitives to compose and how to
pace them, and
`topics/chart-authoring.md` for `chartjs` data charts. The skill is
vendor-neutral: do not copy proprietary chat-chart syntax into a Markata
Markdown page. These containers can be authored in any repository; only their
styled rendering depends on Markata.

For writing checks, use `markata-go prose check path/to/post.md`. To include local
Harper spelling and grammar suggestions, add `--harper` when Harper is
installed. For intentional technical vocabulary, `markata-go prose dictionary
add Word path/to/post.md` records a case-insensitive accepted word in the
project's `.markata-prose.json`; it does not suppress grammar findings or edit
the post.

## Prefer existing primitives before adding dependencies

1. Inspect the site's existing Markdown and theme; do not invent an icon
   library, client-side framework, or custom plugin for these patterns.
2. Use `:lucide-rocket:` (or `:lucide/rocket:`) for ordinary inline icons.
   The built-in `icons` plugin resolves project-local SVGs first, then
   optionally vendors the pinned Lucide pack on first use. It emits inline
   SVG without browser-time image requests or JavaScript.
3. For card layouts, use `md-columns`, `md-grid`, `md-card`, `md-box`.
   For editorial stories, use `content_width: wide` frontmatter and `md-section`
   containers. A leading H2 plus its next paragraph automatically become the
   sticky section head; `## 2026 · Title` gets a display kicker without changing
   its full-text anchor. Use `md-grid rail` for linked overview cards (four
   desktop columns by default, or `data-columns="2|3|4"`, stacked below 1000px)
   and `md-grid pending` for dashed unresolved-item cards. Rail ticks remain
   visible above cards; an immediately following `md-section` gets responsive
   spacing automatically.
   Rail card grids stay connected when responsive: horizontal above 1000px,
   vertical with ring ticks below 1000px. Use the rail modifier instead of
   custom connector CSS. No local CSS or JS is necessary; see
   <https://markata.dev/docs/guides/markdown-containers/> for complete examples.
4. For a centered icon in a card, use `md-icon`. For a left-hand icon tile
   with body text (as in visual reports and feature lists), use `md-feature` with
   `md-feature-icon` and `md-feature-body`.
5. For data, prefer semantic Markdown tables, `md-status`, `md-stat`,
   `md-meter`, `md-progress`, `md-sparkline` and `md-delta`.
6. For measured trends and category comparisons, use `chartjs` blocks rather
   than Mermaid or a static diagram. Read `topics/chart-authoring.md`
   for valid bar/line/stacked/doughnut examples, scales, and fallbacks.
7. For interactive behavior, use existing opt-ins: Chart.js fences with
   build-time table fallback, `md-checklist` with optional local persistence,
   `md-source` native details, or code blocks with optional Copy controls.
8. Validate render at mobile widths and with JavaScript disabled. Always
   show visible heading/label text when an icon communicates meaning.
9. If the site enables CSS purge, ensure its preserve patterns include
   `md-code-*` for the JS-injected Copy button. Built-in defaults now include
   it; custom `preserve` lists replace the defaults. Verify the *published*
   code.css still has `.md-code-copy` and `.md-code-enhanced` positioning.

## Callouts and alerts

For a note, tip, or warning, either syntax renders the same styled admonition:

```markdown
> [!WARNING]
> Back up the database first.

!!! warning "Back up first"
    Back up the database first.
```

The GitHub alert form (`NOTE`, `TIP`, `IMPORTANT`, `WARNING`, `CAUTION`) also
reads correctly on GitHub and in chat interfaces, so prefer it in files that
are read outside Markata. Use `!!!` for other types (`danger`, `example`,
`abstract`, ...), `???` for collapsible blocks, and `!!! aside` for margin notes.
Text after the alert marker (`> [!TIP] Title`) sets a custom title in Markata,
but GitHub does not show it.

## Native Markdown tabs

For install alternatives and code examples in different languages, prefer
native `md-tabs` (no Web Awesome runtime required):

````markdown
::: md-tabs {style="boxed" data-label="Installation methods"}

:::: md-tab {label="Shell"}
```bash
markata-go version
```
::::

:::: md-tab {label="Go"}
```bash
go version
```
::::

:::
````

Use direct child `md-tab` blocks and matching fence depths. Options:
`style="boxed|underline|pills"`, `data-label` on the group,
`label` on each tab. Native panels are server-rendered and readable
without JS; their enhancement script is page-scoped. Print expands
all panels. `wa-tabs` remains available for Web Awesome users.

## Icons alongside text

````markdown
::: md-feature

:::: md-feature-icon
:lucide-rocket:

::::

:::: md-feature-body
### Verify production

Check the deployed image and the live site.

::::

:::

::: md-feature

:::: md-feature-icon
:lucide-gauge:

::::

:::: md-feature-body
### Protect performance

Validate slow 3G and page-weight budgets.

::::

:::
````

The icon is decorative and aria-hidden; do not make the icon the sole carrier
of meaning. For truly interactive controls, use a readable button label too.

## Side-by-side cards with centered Lucide icons

````markdown
::: md-columns

:::: md-card {data-align="center"}

::::: md-icon {data-size="lg"}
:lucide-server:

:::::

### Falcon2
K3s node

::::

:::: md-card {data-align="center"}

::::: md-icon {data-size="lg"}
:lucide-database:

:::::

### Falcon3
NAS + ZFS

::::

:::
````

Other sizes are `data-size="sm"` and the default icon size. These CSS-only
containers retain readable content without JS, stack on narrow widths and
inherit the active theme. Markdown container closers must be bare colon lines
that match their corresponding opening length. A closer closes the nearest
open container with the same colon count; blank lines around fences are
optional, and a `:::` line inside a code fence never closes a container.

## Distinguish icon shortcodes from component libraries

- `:lucide-rocket:` is an existing built-in Markdown shortcode, **not** a
  Web Awesome component, JS dependency or new Markdown extension.
- If a shortcode stays literal in output, check that `icons` is enabled,
  that the name exists in the pinned/local pack, that offline builds have the
  pack cached, and that the shortcode is not inside inline/fenced code.
- `wa-*` components require Web Awesome configuration and must not be used
  just to show a simple line icon.
- Icons may use local overrides at `.icons/<pack>/<name>.svg` or
  `static/.icons/<pack>/<name>.svg`. They must pass the SVG safety checks.
- When composing metrics, prefer visible values and text labels. Never claim
  a chart, operational value or deployment is verified by the renderer.

## Searchable tables

Wrap one GFM table in `::: md-table` to opt in to reader-side search and a column selector. Ordinary Markdown tables remain sortable without search controls. Keep all data in the Markdown body for static reading and print. Do not use the component for a two-row table when ordinary prose or a comparison is clearer.

## Published code diffs

Use a `diff` fence inside `md-diff` for a single-file unified patch with computed addition/deletion counts. Provide actual hunk headers and original patch lines; do not fabricate counts. Use the existing fence title syntax for filenames. Rename, copy or mode headers, multiple files, or more than 10,000 lines leave the patch without a summary. This is a static report, not an editor or apply action.

## Terminal and engineering reports

Use `md-terminal` around separate command and output fences, with optional `data-label`, `data-exit-code` and `data-duration-ms`. Include metadata only from actual observed evidence; if unknown, omit it. Never fabricate successful exits or present a recorded transcript as live. Strip control sequences and secrets before publishing. Compose multiple steps with existing Markdown headings, roads or collapsible admonitions.

## Display mathematics

Use an explicit `math` fence containing supported LaTeX math syntax, including `cases`, `align`, `aligned`, `split`, `\boxed`, `\overline` and `\color{red}`. Native MathML is generated at render time. Do not use dollar delimiters yet. Unsupported or oversized input remains escaped source, and the build prints a `[math] warning` naming the post and reason; fix those warnings before publishing. No remote service or executable commands are needed.

## Reference docs

- Icons: <https://markata.dev/docs/guides/icons/>
- Markdown containers: <https://markata.dev/docs/guides/markdown-containers/>
- Metrics (`md-stat`, `md-meter`, `md-progress`, `md-sparkline`): <https://markata.dev/docs/guides/markdown-metrics/>
- Checklists: <https://markata.dev/docs/guides/markdown-checklists/>
- Chart fallback tables: <https://markata.dev/docs/guides/markdown-chart-fallback/>
- Source disclosure: <https://markata.dev/docs/guides/markdown-source-disclosure/>
- Kubernetes labs, STL models, and standalone rendering have their own topics:
  `topics/kubernetes-labs.md`, `topics/stl-models.md`, and
  `topics/standalone-rendering.md`.
