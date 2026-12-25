# Standalone render id prefix

Applications such as Camp render each Markdown note separately and then show
several notes on one page. Each render numbers its own ids, so two notes on one
page can both contain `setup`, `fn:1`, `md-tab-1-0` or a chart id. Two notes
with the same source get identical content-hash chart ids. Duplicate ids break
fragment links, ARIA relationships and the generated Chart.js initialization,
which looks up its canvas with `getElementById`.

The `id_prefix` render option puts every id that one standalone render generates
into a namespace chosen by the host.

## Interfaces

| Adapter | Option |
|---|---|
| CLI | `markata-go render --id-prefix note-42-` |
| stdio protocol | per-request `options.id_prefix` (see [RENDERER_STDIO.md](RENDERER_STDIO.md)) |
| Python | `render(md, id_prefix=...)`, `render_async(...)`, `RendererPool.render(...)` |
| Go | `plugins.StandaloneOptions.IDPrefix`, `(*StandaloneRenderer).RenderWithIDPrefix` |

Capability discovery lists `id_prefix` in `options`. The result stays at
`schema_version: 1`; no result field changes.

## Validation

- An absent or empty prefix (Go `""`, Python `None`) means no prefix.
- A prefix MUST start with an ASCII letter, followed by any number of ASCII
  letters, digits, `-` or `_` (`^[A-Za-z][A-Za-z0-9_-]*$`). The prefix is
  used verbatim, so a host that wants a separator includes it (`note-42-`).
  With this alphabet each prefixed id is a valid HTML id and needs no CSS
  escaping in `#id` selectors.
- Any other value is an error: the CLI exits non-zero, the stdio protocol
  returns `render_failed` for that request only, and Python raises
  `ValueError` before it starts a process. Go returns an error that wraps
  `plugins.ErrInvalidIDPrefix`.

## Behavior

With a prefix `P`, every `id` attribute the render generates becomes `P` + the
id it would have without a prefix, and every reference to such an id changes
with it:

| Generator | Ids | References updated |
|---|---|---|
| Headings (automatic and `{#id}`) | `P` + slug | Markdown links `[x](#slug)`; heading anchor `href` when the anchor extension is on |
| `{#id}` attributes on any element | `P` + id | Markdown links; authored id-reference attributes (below) |
| Containers `::: name {#id}`, `md-scrolly`, `md-section` | `P` + id | as above |
| `md-tabs` | `P` + `md-tab-G-I-tab` / `-panel` | `aria-controls`, `aria-labelledby` |
| Footnotes | `P` + `fn:N`, `P` + `fnref:N` | footnote link and back-reference `href` |
| Chart.js | `P` + `chartjs-<hash>-N`, plus `-data` and `-caption` | `aria-describedby`; `getElementById` / `querySelector` in the generated init script |
| Native Mermaid SVG | `P` + `mermaid-N-` + SVG id (marker, accessible title and description ids) | `url(#...)`, `href="#..."`, `xlink:href="#..."` and id-reference attributes such as `aria-labelledby` inside that SVG |
| Native contribution graph | `P` + `contribution-graph-<hash>-N-title` | the SVG's `aria-labelledby` |
| Kubernetes workspace (interactive) | `P` + `k8s-workspace-diagnostic-N` | none in static markup |

Authored id-reference attributes are `aria-activedescendant`, `aria-controls`,
`aria-describedby`, `aria-details`, `aria-errormessage`, `aria-flowto`,
`aria-labelledby`, `aria-owns`, `for` and `headers`. In those attributes, and in
Markdown link destinations of the form `#id`, an id is prefixed only when this
document defines it. Other fragments are left as written because they may name
an element of the host page.

With `safe_id_prefix` `S` as well (safe attribute mode, see
[PYTHON_RENDERER.md](PYTHON_RENDERER.md#safe-attribute-mode)), authored and
heading ids become `P` + `S` + id: the per-render prefix stays outermost, so
every id of one render still starts with `P`. References to them, including
heading permalinks, follow. Generated ids stay `P` + id.

Without a prefix the output MUST be byte-identical to a renderer without this
option. In particular, a native Mermaid SVG keeps its fixed marker ids.

### Design

One render-scoped id namespace (`elementIDs` in `pkg/plugins/id_prefix.go`)
mints generated ids:

- Goldmark receives the prefix in its parser context. A final AST
  transformer (`idPrefixTransformer`, priority 99) runs after the heading,
  attribute, section and tabs transformers and before the anchor extension.
  It prefixes node `id` attributes and container ids, gives tab containers
  the prefix, and rewrites link destinations and id-reference attributes that
  point at those ids. Goldmark's footnote renderer reads the prefix from the
  document through `WithFootnoteIDPrefixFunction`.
- The Chart.js, Mermaid and contribution graph plugins get the namespace
  from the standalone renderer. The chart id, its data and caption ids, and
  the init script all derive from one minted chart id.
- Native Mermaid SVG comes from a third-party renderer with fixed marker ids,
  so markata rewrites the ids and local references in each generated SVG's
  attribute values (`scopeSVGIDs`). This is the only post-processing step, and
  it never touches authored HTML or SVG text content.

A new generator MUST take its ids from this namespace. The combined-page test
(`TestRenderStandalone_IDPrefixCombinedDocuments`) renders a fixture that
contains every generator with several prefixes. It fails if any id on the page
lacks a prefix, repeats, or has an unresolved reference.

### Not covered

- Raw HTML that an author writes with `unsafe` is passed through unchanged,
  including its ids and `href="#..."` links.
- Ids created at runtime by bundled browser scripts are page-wide already:
  Mermaid.js in client mode, road clip paths (`road-clip-N`), Kubernetes lab
  runtime ids, and the `mermaid-lightbox-css` singleton style.
- Excalidraw diagrams are `data:` images, so their SVG ids are isolated.
- Site builds have no id prefix. Web Awesome tooltips and other build-only
  plugins are outside the standalone renderer. Standalone QR codes, details,
  CSV tables and video define no ids.
- The WASM worker does not accept `id_prefix` yet.
