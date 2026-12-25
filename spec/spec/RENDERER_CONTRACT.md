# Renderer interoperability contract

**Status:** incremental contract definition, tracked in [#1855](https://github.com/WaylonWalker/markata/issues/1855).
**Baseline:** the standalone renderer introduced by [#1835](https://github.com/WaylonWalker/markata/pull/1835).
**Related:** interoperability roadmap [#1856](https://github.com/WaylonWalker/markata/issues/1856) and configuration/offline policies [#1854](https://github.com/WaylonWalker/markata/issues/1854).

## Principles

1. There is **one Go Markdown renderer**. CLI, Python, HTTP, WASM, LSP, and MCP are adapters, not alternate Markdown implementations.
2. Preserve existing schema-v1 JSON and Python clients. Additive fields may appear only when older consumers can ignore them; incompatible changes require a new version.
3. Preserve ordering of generated assets and distinguish reusable libraries from per-document initializer scripts.
4. Never mistake "bundled libraries" for a complete offline/remote-dependency guarantee.
5. Report unavailable capabilities explicitly. Do not silently fall back from static Mermaid rendering to client-side JS if a caller requires static output.
6. Do not load the site build lifecycle implicitly as a side effect of rendering a fragment.

## Implemented: standalone result v1

`markata render --json` reads a single Markdown document from stdin and emits one JSON object. `schema_version` equals **1**. Existing fields remain:

| Field | Meaning |
| --- | --- |
| `schema_version` | Compatibility version for the render result |
| `html` | Article fragment, excluding renderer-generated scripts |
| `features` | Feature-name to boolean signal |
| `assets` | Ordered styles/scripts with `id`, `kind`, `placement`, optional `content`, `url`, and `module` |
| `external_urls` | External browser dependencies explicitly detected by the renderer; **not** an audit of authored remote images/links |
| `head_html` | Generated ordered head tags for styles |
| `body_end_html` | Generated ordered body-end tags for scripts |

`render` without `--json` emits the HTML fragment. `--inline-assets`, `--asset-base`, and `--unsafe` remain the existing options. The base standalone renderer does not load site configuration; the CLI can apply a selected workspace with `--workspace`. Unsafe HTML remains opt-in and the output is **not** a sanitizer for untrusted content.

**Security:** without raw HTML, authored `data-*` names and container attributes follow allowlists so authors cannot drive a host page's framework (htmx, Knockout, Angular); `--safe-data-attrs` extends the data list. For Markdown written by other people, `--safe-attrs` limits authored attributes to `id`, `class`, `role`, `title`, `aria-*` and allowlisted `data-*` and limits link and image URLs to safe schemes, `--safe-id-prefix` prefixes authored IDs, and `--video-hosts` limits which hosts may play as `<video>`. Both are opt-in, leave default output unchanged, and are specified in [PYTHON_RENDERER.md](PYTHON_RENDERER.md#multi-user-safety-options). `--safe-attrs` with `--unsafe` is an error. Every adapter (CLI, stdio, Python sync/async/pool) MUST forward both options with identical semantics; an empty video host list allows no host and differs from an omitted one.

## Implemented: capability discovery (first slice)

```shell
markata render --capabilities
```

This prints a JSON description without reading document stdin or rendering Markdown. The reference fixture is `pkg/plugins/testdata/renderer_contract/capabilities.json`.
`--capabilities` describes the base standalone renderer and cannot be combined with `--appearance` or `--workspace`.

- `schema_version`: version of the **render result** supported by this engine.
- `renderer`: identifies the standalone rendering implementation, not a transport.
- `formats`, `options`, `features`, `diagram_modes`, `asset_modes`: currently supported capabilities; values are conservative and deterministic.
- `loads_site_config`: false until configuration is explicitly supported in standalone rendering.
- `external_url_audit`: false until authored and generated resource references are fully audited.
- `site_only_features`: Markdown features that need other site posts or site configuration. Standalone output renders their syntax as plain text instead of raw Markdown (see [PYTHON_RENDERER.md](PYTHON_RENDERER.md#feature-parity-with-the-site-build)). This is an additive field.

The standalone renderer supports **native Go SVG Mermaid by default** (or explicit `client` mode) and client-mode Chart.js. Other Mermaid modes (`cli` and `chromium`) remain site-builder-only.

Clients should check capabilities rather than assuming all Markata site features are available. Unknown future fields should be ignored. New capability names may be added in compatible releases.

## Implemented next slice: transport-neutral request envelope

The JSON Lines stdio transport uses a request envelope resembling:

```json
{
  "id": "doc-42",
  "op": "render",
  "source": "# Heading",
  "options": {"inline_assets": false}
}
```

Responses include the echoed `id`, a typed success or error, and the existing render result. Implemented operations are `render`, `capabilities`, and `shutdown`. Error responses have stable machine-readable codes and readable messages. A rendering failure does not kill the persistent process. See [RENDERER_STDIO.md](RENDERER_STDIO.md) for exact framing, supported fields, size limits, and failure behavior. These operations are available through `markata render --stdio`; `markata render --json` remains a one-shot command.

## Future transports and security boundaries

The Go workbench may add workspace-aware authoring transforms around the
standalone renderer. These transforms are editor conveniences and MUST remain
separate from `markata render`'s site-independent contract. In particular,
resolved wikilinks in a workbench preview use the selected site's LSP index;
they do not imply that standalone rendering now loads a complete site.

The local Go workbench MUST save edits to an existing selected workspace file
automatically. Writes MUST stay inside the selected workspace, replace files
atomically, and reject oversized content. Unsaved scratch documents remain in
browser storage until the author uses an explicit export action. The browser
may retain a recovery copy, but it MUST report whether the site file was saved.
The workbench MUST provide a resizable editor/preview split and editor-only,
preview-only, and split layouts. Internal wikilinks in the preview MUST open
the matching workspace document in the editor.
The Go workbench MUST offer built-in Markdown starters and local Markdown
starters from the workspace `templates/` directory. Creating content MUST
require a new Markdown path inside an existing workspace directory and MUST
not overwrite an existing file.
The New Post command MUST open a fuzzy template picker before the details form.
After a template is selected, the details form MUST start with the template's
title and a default destination folder. The slug field MUST remain empty when
using the suggested slug; its placeholder and the displayed destination path
MUST update as the title changes. If the author enters a slug, that value MUST
take precedence over the title-derived suggestion.
For a title-derived Link filename, the New Post flow MUST show the generated
URL slug as `/link/<title-slug>[-<source-id>]/` and write that value to
frontmatter. When the source URL contains a recognized stable post identifier,
the preview MUST include it in the filename and URL slug. The file path MUST
keep the generated filename under the selected folder.
Feed navigation MUST use feed names as tree roots and paths relative to the
workspace root beneath them. Configured feed filters MUST evaluate `path`
against workspace-relative paths, including when the editor's workspace root
was supplied as a relative path. Absolute filesystem paths MUST NOT appear as
feed labels or member paths.
In split layout, source and preview scrolling MUST synchronize in both directions
by default. The active pane controls the position; editing or moving the source
cursor makes the editor the active pane. Users MUST be able to disable scrolling
sync in editor settings, and the setting MUST persist locally. Source line
anchors MUST refer to the original editor document, including any stripped
frontmatter, and MUST be strictly increasing before interpolation. Editor-to-
preview anchors remain in source order, so preview coordinates may decrease for
side-by-side content. Preview-to-editor anchors use visual order; equal pixel
positions select the source line nearest the last synchronized line, with the
greatest source line breaking ties. Without a prior source line, they select the
greatest source line at that position. Preview anchors
MUST use rendered article document coordinates and refresh after content,
viewport, or observed article geometry changes. Scroll synchronization MUST use
the same measured source position in either direction. The editor MUST keep its
native caret at the actual text cursor; a scroll-position marker MUST NOT be
rendered as an editor cursor or caret. Content-only preview updates MUST preserve
the iframe document and unchanged rendered block nodes, and MUST NOT dispatch
global navigation or theme-change events. New or changed feature blocks MUST be
initialized without rerendering unchanged diagrams or components. Preview
position updates MUST be deduplicated when the measured target has not changed.
Only explicit pane input (wheel, touch, scrollbar or pointer drag, and scroll
keys) may make a pane the scroll-sync driver. Scroll changes caused by rendering,
image or font layout, browser scroll anchoring, or synchronization itself MUST
not be treated as user scrolling. Text edits MUST NOT move the preview before
the corresponding content patch is ready. After the patch, a focused editor's
actual caret line MUST remain the synchronization target even when editing did
not change its logical line; the preview marker MUST be resolved again against
the updated source map.
The workbench MAY add start-line and end-line attributes to container openers in
the render input. This instrumentation MUST preserve authored editor text and
line count, ignore fenced code, and use the attributes as additional nested
preview anchors. When several nested containers contain the caret line, the
preview marker MUST select the narrowest source span, then the deepest element.
Preview-only and editor-only layouts do not synchronize hidden panes.
In split layout, the Markdown editor MUST provide cursor scroll-off space after
the final source line. The preview MUST provide matching scroll-off space after
the final rendered article content. Their terminal source anchors MUST include
the same scroll-off space so source and preview positions remain aligned.

The Go workbench MUST bind Ctrl/Cmd+P to a fuzzy workspace file finder that
searches Markdown paths, titles, slugs, and tags and opens the selected file in
the editor. The Markdown command palette MUST be labeled "Command Palette" and
MUST open from Ctrl/Cmd+Shift+P or Ctrl/Cmd+K. Its visible Commands button MUST
remain available.
Workspace previews MUST resolve internal post embeds written as `![[slug]]` or
`![embed](path/to/post.md)` into linked embed cards using indexed post metadata.
Embed syntax inside fenced code blocks MUST remain unchanged.

- **Persistent JSON Lines / stdio:** implemented with one request per line, one correlated response per line, bounded input, and per-request error recovery. Stdout is reserved for protocol data.
- **HTTP:** use identical render semantics with explicit resource limits, authentication/CORS strategy and safe defaults. #1851 is a *local trusted editor*, not a public rendering service.
- **LSP:** preserve existing editor features and translate rendering diagnostics to editor ranges where available. Generic LSP does not define an HTML-preview window.
- **MCP:** expose small render/validate/capabilities tools reusing the engine; reference or deduplicate large assets rather than returning megabytes repeatedly.
- **WASM:** report its runtime-specific capabilities rather than claiming native prerendering features it does not support.

A separate internal [static SVG foundation](STATIC_VISUALIZATIONS.md) defines backend SVG identities, validation, and publication, but is not yet integrated with this standalone result or capability discovery.

Config presets, strict offline verification, favicon controls, Mermaid SVG prerendering and static charts belong in [#1854](https://github.com/WaylonWalker/markata/issues/1854); this contract must be able to represent them without implying they already exist.

## Specified extension: embedded Kubernetes labs

The normative mode, markup, asset, CSP, ownership, teardown, and provisional
budget contract is
[KUBERNETES_LABS.md](KUBERNETES_LABS.md#standalone-and-embedded-rendering).
The standalone Go renderer implements this contract and advertises all three
modes. CLI, stdio, Python sync/async/pool, WASM worker options, and workbench
previews bind the same default-off option. Reusable appearance and WASM asset
exports include the separate lab filesystem without eagerly loading it.

- Add `kubernetes_labs: off|static|interactive`, default `off`, to every
  standalone adapter without loading the site lifecycle. Static means
  script-free read-only lab HTML, not disabled live custom elements.
- Retain schema v1; add capability option/feature `kubernetes_labs`, supported
  `kubernetes_labs_modes`, and result booleans `kubernetes_labs` /
  `kubernetes_labs_error`. Advertise only implemented runtime support.
- Validate the whole scope before lab emission. Fence errors produce safe
  inline diagnostics and successful surrounding Markdown, not partial live
  output. Invalid mode values remain render errors. Site builds still fail
  on invalid fences.
- Preserve `html` as script-free renderer markup. Assets include stable
  `assets/kubernetes-lab/` IDs, module scripts, and non-tagged `resource`
  dependencies. `resource` already exists in `RenderAsset.tag()` and the STL
  asset path (`pkg/plugins/standalone_render.go`); it is not a new schema kind.
  Linked mode serves under `asset_base`; inline mode promotes the engine to
  an inline module before the article module and resolves it through a
  shared global, with the full per-document size cost.
- Scope state and the two-cluster cap to the emitted
  `data-markata-k8s-scope` root. Hosts replacing content must await
  `markataKubernetesLabs.dispose(root)` and preserve draining ownership.
  Repeated initialization must guard custom-element registration and reuse
  the versioned registry.
- `unsafe=false` suppresses authored HTML, not validated lab output.
  Fixed-fixture interaction must work under `connect-src 'none'` without
  eval, Workers, or WebAssembly in the lab runtime; this does not assert the
  separate S7 ambient-network gate is implemented.

Conformance must cover all adapters, both asset modes, default-off/static
behavior, safe errors, CSP, and same-root preview replacement. This
specification does not change current capability fixtures or user docs;
those ship with the implementing slices.

## Specified extension: id prefix

Hosts that put several render results on one page pass `id_prefix`. The
normative behavior, validation and coverage are in
[RENDER_ID_PREFIX.md](RENDER_ID_PREFIX.md).

- The CLI (`--id-prefix`), stdio (`options.id_prefix`), Python sync, async and
  pool renders, and `StandaloneOptions.IDPrefix` bind the same option.
- Capabilities add `id_prefix` to `options`. Schema v1 and the result fields
  do not change.
- Without a prefix, output is byte-identical to a renderer without the option.
- With a prefix, every generated id and every reference to it, including the
  lookups in generated initialization scripts, carries the prefix.
- Asset queries validate `id_prefix` like renders, so a host can send one
  option set to both operations; it never changes assets.

## Implemented: asset query

```shell
markata render --assets-only --features chartjs,mermaid --mermaid-mode client [--inline-assets] [--asset-base URL]
```

`--assets-only` returns the reusable assets for a feature set without reading
stdin or rendering Markdown. Output is always one schema-v1 standalone result
(`--json` is accepted and has no further effect): `html` is empty,
`external_urls` is empty, `features` maps every capability feature to whether
it was requested, and `assets`, `head_html` and `body_end_html` have their
render meanings. The stdio transport exposes the same query as the `assets`
operation.

- `--features` is a comma-separated or repeated list. An empty list returns
  the core theme styles that every render includes. `--features` without
  `--assets-only` is an error.
- Valid names are exactly the capability `features`. An unknown name fails
  with a message that names it and lists every valid name, sorted.
- `--asset-base`, `--inline-assets`, `--mermaid-mode`, `--kubernetes-labs`
  and `--workspace` have their render meanings. `--appearance`,
  `--capabilities` and `--stdio` cannot be combined with `--assets-only`.
- Selection MUST use the same code as rendering. For every render result `r`
  with the same options, the query for the features that are true in `r`
  MUST equal `r.assets` without `generated-*` initializers, in the same order.
  Initializers stay per document; hosts get them from each render.

## Implemented: chart data disclosure option

`--chart-table auto|open|closed` (stdio and Python `chart_table`) controls
chart data fallbacks. The default is `auto`. A chart's own `data_display` key
overrides it.
`auto` (default) starts the table as the supplied site configuration's
`data_display` says, or open without one, and collapses it once Chart.js has
drawn the chart. `open` starts it open and keeps it open. `closed` starts it
closed; it hides the data whenever scripts don't run.
Invalid values fail the render before any output. Asset queries validate
`chart_table` the same way, although it never changes their assets, so a host
can send one option set to both operations. See
[PYTHON_RENDERER.md](PYTHON_RENDERER.md#implemented-chart-data-disclosure).

Capability discovery advertises `chart_table` in `options`, the supported
`chart_table_modes`, and the `tabs`, `stl_model` and `3mf_model` features,
which the base renderer already signalled but did not list. These are additive.
Model features select model assets by name: either one adds the shared
Three.js runtime (`three.min.js`, `OrbitControls.js`,
`BufferGeometryUtils.js`), then `STLLoader.js` for `stl_model`, then
`markata-3mf-package.js` before `3MFLoader.js` for `3mf_model`, then
`js/md-3d-model.js`. `stl_model` stays true for the legacy
`data-markata-stl-model` markup that older standalone consumers rely on; a
document with only 3MF models reports `3mf_model` alone.

## Compatibility and verification gates

- Run the capability fixture and standalone render tests when changing capabilities or the result schema.
- Add golden fixtures for successful Markdown, optional assets, malformed inputs and unsupported options when request envelopes are implemented.
- Compare normalized render output across native Go, Python, HTTP and WASM where supported. Document deliberate differences; don't normalize away asset order or security-sensitive output.
- Never increment `schema_version` merely for adding a capability option. Only change it for a genuine incompatible result structure.
