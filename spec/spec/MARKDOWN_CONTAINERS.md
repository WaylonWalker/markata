# Markdown Container Specification

This document specifies fenced Markdown containers using `:::` delimiters.

## Native tabs

`::: md-tabs` with direct `:::: md-tab {label="..."}` children MUST render
server-side content and an accessible tablist. Groups MUST have one or more
tabs and no other direct content blocks; invalid groups remain ordinary
Markdown containers. Labels MUST be escaped plain text; missing labels use
"Tab N". IDs MUST be unique and stable within a document. The default style
is `boxed`; `underline` and `pills` are supported. Group
`data-label` names the tablist.

The tablist MUST remain hidden and every panel with its label MUST remain
readable without JavaScript. When enhanced, tabs MUST support click, Left/
Right/Home/End keyboard navigation, correct focus, `aria-selected` and
panel visibility. Printing MUST show every panel and its label regardless
of active tab. Assets load only for pages using native tabs. This is
independent of Web Awesome `wa-tabs`.

## Opening syntax

A container opener MUST:

- begin with at least three colons
- contain non-whitespace content after the colon marker
- use the number of leading colons as the container depth

Examples:

```markdown
::: card
:::: nested-card
::: card {#intro .featured data-kind="note"}
```

Text after the marker MAY provide classes and an attribute block. A named or attributed marker is always an opener, never a closer.

## Closing syntax

A documented closing marker MUST be a bare line containing only three or more colons.

```markdown
:::
::::
```

These are not documented closing forms:

```markdown
::: card
::: {.card}
:::: nested
```

Authors SHOULD use exact, undecorated colon-only lines as closers rather than depending on whitespace or indentation normalization.

## Nesting semantics

Each container records the number of colons used by its opener (its depth).

A colon-only line is resolved against the stack of open containers:

1. It closes the nearest (innermost) open container whose depth equals the
   line's colon count, and consumes the line.
2. Closing a container also closes every container still open inside it
   (implicit unwind). For example, `::::` while `:::: outer` holds an open
   `::: inner` closes both.
3. When no open container has that depth, the line closes the innermost open
   container.
4. Outside any open container, a colon-only line is ordinary paragraph text.

Further requirements:

- Both nesting orders MUST work: an outer container MAY use fewer colons than
  its children (`::: md-columns` around `:::: md-stat`) or more colons
  (`:::: md-scrolly` around `::: md-step`, the Pandoc/MyST convention).
- Fences MUST resolve the same way with or without blank lines around them. A
  closing line MUST close an open paragraph, list or other block inside the
  container, so it never becomes paragraph text (the tight form).
- An empty container, whose opener is followed directly by its closing line,
  MUST close there and render an empty element, at every depth and with
  attributes (`::: md-chapters {#rail}` then `:::`).
- Content after a matching inner close MUST remain inside the still-open parent container.
- Lines inside a fenced code block (backtick or tilde) nested in a container
  are code. A colon-only line there MUST NOT close any container. Lines that
  belong to an indented code block are also code.
- Leading and trailing whitespace around a closing line is ignored.
- A container still open at the end of the document closes there.
- Authors SHOULD give each nesting level its own colon count and close
  containers from the inside out. Siblings at the same level use the same count.

Recommended example:

```markdown
::: outer
Outer before.

:::: inner
Inner content.
::::

Outer after.
:::
```

Expected structure:

```html
<div class="outer">
<p>Outer before.</p>
<div class="inner">
<p>Inner content.</p>
</div>
<p>Outer after.</p>
</div>
```

## Attributes

Opening markers MAY contain:

- one or more whitespace-separated classes
- an ID using `#id` inside an attribute block
- extra classes using `.class` inside an attribute block
- key/value attributes such as `data-kind="note"`

Example:

```markdown
:::: panel wide {#example .accent data-state="ready"}
Content
::::
```

The rendered container MUST retain the declared classes, ID, and valid custom attributes.
Attribute values MUST be HTML-escaped, and attributes MUST be written in a
stable order (sorted by name) so the same source renders the same bytes.

### Attributes when raw HTML is disabled

Site builds allow raw HTML, so container attributes are written as authored.
When raw HTML is disabled (the standalone renderer, the Python and WASM
renderers, and the editor preview without `--unsafe`), an attribute block MUST
NOT be able to add script or page behavior that raw HTML would have provided,
including attributes that a host page's own framework acts on (htmx, Alpine,
Knockout, Angular). In that mode the renderer MUST write a container attribute
only when its name, compared case-insensitively and written in lowercase, is:

- `role`, `title` or an `aria-*` name;
- a `data-*` name in the component data allowlist, or in the host's
  `safe_data_attrs` (see
  [PYTHON_RENDERER.md](PYTHON_RENDERER.md#component-data-attributes));
- a documented component setting: `caption`, `content`, `label`,
  `navigation`, `pagination`, `position`, `summary`, `text`, `value` or
  `variant`;
- on `wa-qr` only, a bounded QR setting: `size` (32 to 1024), `fill` or
  `background` (a `#hex` or named color), or `error-correction` (`L`, `M`,
  `Q` or `H`); on `wa-details` only, `open`. Out-of-bounds values are dropped.

Every other attribute is dropped, including event handlers, `style`, URL
attributes such as `href`, `src` and `cite`, `popover`, `is`, `tabindex`,
`hx-*`, `x-*`, `:class` and arbitrary `data-*` such as `data-state`. Markata
reads its own component attributes before filtering, so a dropped attribute
never changes how a component such as `md-tabs` is built. This filter is not
an HTML sanitizer: hosts that render untrusted Markdown still sanitize the
output.

### Safe attribute mode

Standalone renders MAY opt into safe attribute mode (`--safe-attrs`,
`safe_attrs=True`), defined in
[PYTHON_RENDERER.md](PYTHON_RENDERER.md#safe-attribute-mode). It applies a
stricter allowlist than the filter above, even to container attributes: only
`id`, `class`, `role`, `title`, `aria-*` and allowlisted `data-*` are written
(no component settings); `id` and class tokens MUST be plain tokens (no
quotes, spaces, `<`, `>`, `&`, `=`, `/`, `\` or controls), and invalid ones
are dropped. Attribute names are written in lowercase, and `id` and `class`
keys in an attribute block never add a second `id` or `class`. Components
still read their settings (for example `label` on `md-tab`) before the filter.

The default theme gives some container classes extra behavior. For example,
`::: road STYLE` creates a scroll-drawn road, as defined in [ROADS.md](ROADS.md).
Editorial roads accept independent `story` (heavier typography) and `reveal`
(motion-safe scroll entrance) modifiers: `::: road editorial story reveal`.
Leading Lucide icons and emphasis-only label paragraphs enhance all editorial
roads by default.

### Card heading permalinks

In the default theme, heading anchors anywhere inside an article's `md-card`
MUST remain within the heading's normal text flow, wrapping when needed.
They MUST remain available on hover and keyboard focus without causing
horizontal card scrolling. Headings outside cards retain their existing anchors.
Wide code blocks retain their own scrolling, and wide comparison tables MAY
scroll within the card rather than widening the page.

## Story layout primitives

`::: md-section` MUST render a `section` retaining its classes, ID and attributes.
When its first block is an H2, that heading and the immediately following
paragraph (if present) MUST become `.md-section-head`; remaining blocks become
`.md-section-body`. Without a leading H2, all blocks belong to the body and no
empty head is emitted.

A leading plain-text token of 1–16 non-whitespace characters followed by the
literal separator ` · ` and a nonempty title MUST become a
`span.md-section-kicker` inside the H2. Inline formatting in the title MUST
survive. Heading IDs and anchor URLs MUST still derive from the original full
heading text, before splitting. Other headings MUST remain unchanged.

The default theme MUST provide a ruled, generously spaced section, with a
sticky 16rem head column at viewport widths of at least 1100px, a single column
below that, and static heads in print. A section without a head uses one column.

Frontmatter `content_width: wide` opts a default-theme post into `.post--wide`:
a maximum reading frame of `min(70rem, 100% - 2 * --space-10)`, balanced larger
title, opening lead paragraph and roughly 64ch prose within sections. Mobile
uses the available width. Unset or unknown values MUST preserve normal styling.

`::: md-grid rail` uses the existing modifier-class and attribute syntax.
At least 1000px wide, it defaults to four columns, respects `data-columns`
(2, 3 or 4), connects card tops with a two-pixel gradient rail and ring ticks,
and disables hover lift. Ring ticks MUST sit at `top: -6px` within each card.
Rail cards MUST use visible overflow so the ticks remain visible.
An immediately following `md-section` MUST use
`margin-top: clamp(4.5rem, 8vw, 7.5rem)` to separate the overview from the story.
Below 1000px it stacks along a vertical rail with ring ticks. Stacked cards
use a straight left edge and retain the same hover/focus tick feedback.
Heading links (excluding generated permalinks) stretch across the card, with
visible keyboard focus on the card. Emphasis-only paragraphs are muted uppercase
monospace kickers. `::: md-grid pending` gives cards dashed borders, transparent
backgrounds and muted icons. These features MUST work without JavaScript and
respect reduced-motion preferences.

## Scrollytelling

`::: md-scrolly` with `md-stage` and `md-step` children, and the sticky
section modifier `::: md-section {.sticky}`, are specified in
[SCROLLYTELLING.md](SCROLLYTELLING.md). `md-scrolly` MUST render as a
`section`; its output contract, theme tokens and `md:step` event are defined
there.

## Gauges

`::: md-meter` and `::: md-progress` with finite `data-value` and `data-max`
(0 ≤ value ≤ max, max > 0) and a nonempty `data-label` MUST render a native
`<meter>` or `<progress>` element as the first child of the container. The
element MUST carry the canonical numbers as `value` and `max` and the escaped
`data-label` as `aria-label`. `data-label` MUST NOT be rendered as visible
text: the visible caption is the container body, which MUST render unchanged.
Authors who want the label or the value shown MUST write it in the body. With
invalid or missing data, no element is emitted and the body renders unchanged.

## Sparklines

`::: md-sparkline` with a `data-values` attribute of 2–500 finite numbers
(separated by whitespace or commas) and a nonempty `data-label` MUST render,
as the first child of its `div`, an inline
`svg.md-sparkline-chart` with `viewBox="0 0 100 24"`,
`preserveAspectRatio="none"`, `role="img"` and `focusable="false"`. It MUST
contain a `polyline.md-sparkline-line` with
`vector-effect="non-scaling-stroke"`. Only with the `area` modifier class
(`::: md-sparkline area`) MUST it also contain a `polygon.md-sparkline-area`
before the line, closing the line down to y=24. Points MUST be evenly spaced from x=0 to
x=100. Values MUST map linearly from the series high (y=2) to the series low
(y=22). A flat series MUST draw at y=12. Coordinates MUST be rounded to two
decimals. Finite input values MUST produce finite coordinates even when the
series range exceeds the largest representable float.

The SVG `aria-label` MUST be `<label>: <n> points from <first> to <last>, low
<low>, high <high>`, HTML-escaped. As with gauges, `data-label` MUST NOT be
rendered as visible text. With invalid, missing or unlabeled data, no
SVG is emitted and the container body MUST render unchanged. Other containers
MUST NOT emit a sparkline, even with the same attributes. The default theme
colors the line with `data-tone` like the other reporting components. It MUST
render without JavaScript.

## Conformance tests

Implementations SHOULD test at minimum:

1. a basic three-colon container
2. nested three/four-colon containers with matching closing markers
3. content after an inner close remains inside the outer container
4. named and attributed `:::` lines are treated as openers
5. bare colon-only markers are the documented closing form
6. with raw HTML disabled, only allowlisted attributes are written: `aria-*`,
   component `data-*` and documented component settings are kept, and event
   handlers, `style`, URL attributes and framework directives are dropped;
   in safe attribute mode only the safe attribute allowlist is written
7. both nesting orders (outer longer and outer shorter) at two and three
   levels, tight and blank-line separated, with siblings at one level
8. colon-only lines inside backtick and tilde code fences in a container
9. a closing line with trailing whitespace, an unclosed container at the end
   of the document, and a fence that matches an outer container (unwind)
10. empty containers, tight and blank-line, with attributes, and nested

The rendering fixture `rendering-fixtures/nested-containers.md` holds these
nesting cases and is checked by `TestNestedContainersFixture`.

## Searchable tables

A `md-table` container with one direct simple table (one body, rectangular cells) opts in to client-side case-insensitive substring search across all cells or a selected column. It MUST preserve the source table, sorting, authored hidden rows, and complete no-JS/print output. Controls MUST be keyboard accessible, report the visible row count, and initialize idempotently during partial navigation and preview updates. Unsupported shapes remain readable ordinary tables. Search MUST NOT execute code, persist reader input, or make network requests.

## Interactive checklists

A `md-checklist` container wraps ordinary GFM task lists. Goldmark renders each
task as a plain `<li>` whose first child is a disabled
`<input type="checkbox">`; there is no `task-list-item` class. Without
JavaScript the checkboxes MUST stay disabled and readable.

Every task checkbox, inside or outside `md-checklist`, MUST have an accessible
name. `render_markdown` renders it with `aria-label` set to the item's plain
text after the checkbox (inline markup flattened, raw HTML dropped, whitespace
collapsed, at most 160 characters). Entities in the source text are decoded
once before the label is attribute-escaped, so `&amp;` never becomes
`&amp;amp;`. The rest of the markup matches Goldmark's. The article HTML cache
key includes a renderer revision (`articleHTMLRendererRevision`), bumped for
this change, so warm builds re-render cached posts once instead of keeping
unlabeled checkboxes until each post is edited.

Detection MUST match this rendered markup, not a class the renderer does not
emit. `render_markdown` sets `needs_md_checklists` when the article HTML has an
element whose `class` contains the `md-checklist` token, and `base.html` then
loads `js/markdown-checklists.js` in every layout. After a view-transition
body swap, `conditional-css.js` MUST detect `.post-content .md-checklist li >
input[type="checkbox"]` and load the script, or re-run
`window.markataInitChecklists` when it is already loaded. The enhancer enables
only checkboxes inside `md-checklist` containers. Running it again MUST NOT
bind a second change handler.

## Published unified diffs

An `md-diff` container with exactly one direct `diff` fence MAY render a static addition/deletion summary only when all unified hunk lengths validate. Metadata headers MUST NOT count as edits. Only `diff --git`, `index`, `---`, `+++`, `new file mode` and `deleted file mode` headers are recognized; rename, copy, similarity and mode headers make the patch unsupported. An empty line inside a hunk that still expects lines on both sides MUST count as context (matching `git apply` and GNU patch); empty lines after a complete hunk are ignored. CR before LF is ignored. The summary text MUST use singular and plural forms ("1 addition", "2 deletions"), MUST separate the two counts with text that survives without CSS, and MUST meet WCAG AA contrast (accent color, if any, on a decorative marker). The original fence MUST remain unchanged, readable and copyable. Malformed/unsupported or oversized (over 10,000 lines) patches MUST NOT get a misleading summary. No repository access, patch application or executable behavior is implied.

## Recorded terminal transcripts

An `md-terminal` container MUST render a static summary with an escaped `data-label` or the default "Terminal transcript". When explicitly present and valid, `data-exit-code` (unsigned 8-bit decimal) and `data-duration-ms` (unsigned 32-bit decimal) MUST display canonical numeric text. Missing/invalid values MUST be omitted. The original Markdown body and code fences MUST remain unchanged, readable without JavaScript, and independently copyable. This is authored evidence, not verified execution; rendering MUST NOT execute commands or invoke a shell.

## Native display mathematics

An explicit `math` fence MAY render a single display MathML expression using a strict, bounded LaTeX math subset (source at most 4096 bytes, output at most 256 KiB). The output MUST be generated by a pinned converter and validated against an allowlist of presentation MathML elements and attributes. A `style` attribute is accepted only with one of the converter's fixed values on the element that carries it (`mtd` cell alignment and array rules, `mrow` for `\boxed`, `\overline` and `\cancel`, `mspace` for negative spaces), and `mathcolor` only on `mstyle` with a value from the converter's closed color-name table; any other value MUST be rejected. Links, foreign markup, executable content and arbitrary styling MUST NOT be emitted. Rendered math MUST be wrapped in a keyboard-focusable, labeled region (`role="region"`, `aria-label`, `tabindex="0"`) so overflowing equations can be scrolled. Invalid or unsupported input, a converter failure or a converter panic MUST remain readable as escaped source, carry a fixed reason code (never author input) in `data-md-math-fallback`, and produce one build warning naming the post and the reason, including when the article is restored from the build cache. Other fences, dollar amounts and inline code MUST remain unchanged. No browser runtime, shell, or external requests are required. Inline math and equation references are deferred.
