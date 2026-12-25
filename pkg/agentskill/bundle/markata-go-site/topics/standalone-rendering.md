# Standalone Rendering and Embedding

Use this topic when Markata Markdown must render **outside a site build**:
the `markata-go render` CLI, the Python renderer wheels, the Go workbench, or
browser-local WASM. For a quick preview of one Markdown file, prefer
`markata-go serve FILE.md` (see `topics/visualize-session.md`); this topic is
for integrations. Items marked *source checkout* need a clone of the Markata
repository rather than an installed binary.

## Render CLI and Python applications

`markata-go render --json` reads Markdown from stdin and returns HTML, feature
signals, and ordered assets without building a site. `--inline-assets` includes
bundled CSS/JS (including Mermaid and Chart.js). The official Python wheels expose
`from markata import render, render_async`; use `render_async` in async FastAPI
handlers and `result.document()` for a complete HTML response. For existing
layouts, insert the fragment inside `.post-content` and include both asset tag
fields. See <https://markata.dev/docs/guides/python-renderer/> for asset serving and API scope.
Run `markata-go render --capabilities` to inspect the versioned standalone renderer
contract before building an integration. This command returns JSON without reading
stdin. Its feature list does not describe the full site build or a workspace.
For repeated independent renders in an integration, use `markata-go render --stdio`
and send one JSON request per line. Provide a unique `id`, `op: "render"`, and
`source`; set `unsafe`, `inline_assets`, `asset_base`, `safe_attrs`,
`safe_data_attrs`, `safe_id_prefix`, and `video_hosts` inside per-request
`options`. Read one JSON response per nonempty request line and stop with
`op: "shutdown"`. This transport does not load a site workspace.

When one page shows several separately rendered documents (notes, comments,
cards), pass a distinct `id_prefix` to each render: `render(md, id_prefix="note-42-")`,
`markata-go render --id-prefix note-42-`, or `"id_prefix"` in stdio `options`.
Every generated id and every reference to it, including chart init scripts,
gets the prefix, so do not rewrite ids in the HTML or scripts yourself. The
prefix must start with an ASCII letter followed by letters, digits, `-` or `_`.

To get the CSS and JavaScript for features without rendering, call
`markata.assets(features=["chartjs", "mermaid"], inline=True, mermaid_mode="client")`
(or `markata-go render --assets-only --features chartjs,mermaid`, or the stdio
`assets` operation, or `RendererPool.assets()`). It returns the render result
shape with empty `html`; its assets match a real render's, without the
per-document `generated-*` initializer scripts. Do not render a probe document
to fish vendor files out of `result.assets`. Unknown names fail and list the
valid names from `--capabilities`.

Chart data tables default to `chart_table="auto"`: open in the HTML, so email,
RSS and no-JS readers keep the data, and collapsed once the chart draws.
`"open"` keeps them open; `"closed"` starts them closed and hides data when
scripts don't run. Do not rewrite `<details class="chartjs-data">` in the
output. `auto` follows a workspace's `[markata-go.chartjs] data_display`.

### What renders outside a site build

Standalone output matches the site build for pure Markdown transforms:
`csv` and `contribution-graph` fences (the graph needs inline `data`),
`![](clip.mp4)` video, `![[file.png]]` attachments (path kept as written),
`::: wa-qr` (inline SVG) and `::: wa-details` (native `<details>`),
`> [!NOTE]` alerts, admonitions, Mermaid, Chart.js, roads, and `md-*`
containers. Rendering never uses the network: YouTube links and
`![embed](url)` become offline link cards with the domain only.

Wikilinks, `![[post]]` embeds, glossary terms, hashtags, mentions, hover
cards, link avatars, image zoom, Jinja Markdown, and the table of contents need
other posts or site configuration. They render as plain text, never raw syntax,
and appear in `site_only_features` from `--capabilities`. When a document must
also render through the Python wheel, prefer ordinary `[text](url)` links, and
check `features["site_only_fallbacks"]` to find unresolved wikilinks.

## Markdown from many authors

Standalone renders without raw HTML keep only the `data-*` names Markata
components read (`data-columns`, `data-gap`, `data-tone`, `data-label`,
`data-value`, `data-highlight`, `data-show`, `data-mark`, `data-caption`,
road and gauge attributes) and only documented component settings on
containers. Other attributes, such as `data-state`, `hx-*` or `data-bind`, are
removed; site builds keep them. Applications add names with
`safe_data_attrs=[...]` (`--safe-data-attrs`); never add a front-end library's
attributes.

When an app shows one person's Markdown to other people (team notes, reports,
feedback), render with `safe_attrs=True`, `safe_id_prefix="user-content-"`
and `video_hosts=[...]` (`--safe-attrs`, `--safe-id-prefix`, `--video-hosts`
on the CLI; same names as stdio options and on `RendererPool.render`).
`safe_attrs` keeps only `id`, `class`, `role`, `title`, `aria-*` and those
`data-*` names from attribute blocks, and only `http`, `https`, `mailto`,
`tel` and relative link URLs. Markata components render the same; `style`,
image `width`/`height`, link `target` and `wa-*` attributes are removed, so do
not use them in shared notes. `safe_id_prefix` prefixes author and heading IDs
and in-note links to them; with `id_prefix` too, `id_prefix` stays outside
(`note-42-user-content-intro`). `video_hosts` plays video files only from listed
`https` hosts (`host`, `host:port`, `.example.com` for subdomains, `'self'` for
relative URLs); other videos become `md-video-link` links, and `[]` plays
none. Do not combine `safe_attrs` with `unsafe`. Neither option is a full
sanitizer: host scripts must not act on attributes inside rendered notes, and
host utility CSS (for example Tailwind classes) still applies to author classes.
See <https://markata.dev/docs/guides/python-renderer/#render-markdown-from-many-authors>.

For application integrations, `markata.appearance()` provides the site's picker and
asset catalog. Use `result.document(appearance=...)` for site article layout instead
of copying templates or modifying rendered HTML. Standalone rendering includes
bundled Lucide icons. CodeMirror and application editing behavior stay application-side.

## Browser-local WASM and the Go workbench

For browser-only Markdown apps (*source checkout*), build `scripts/wasm-workbench.py --output DIR`.
Use its persistent `worker.js` rather than a rendering server. Wait for `ready`,
then send `{source, revision}`. Accept only the newest result. Serve the generated
`appearance/` assets and the matching `wasm_exec.js` beside `markata.wasm`.
Raw HTML is disabled; site-dependent plugins still require a full site build.
With raw HTML off, admonition titles render as text and attribute blocks cannot
set `href`, `src`, `srcset`, `ping` or `formaction`.
Wait for the demo's **Ready offline** status before testing offline reload.
See <https://markata.dev/docs/guides/wasm-workbench/> for hosting headers and browser checks.

For a server backed Go editor (*source checkout*), run
`go run ./cmd/markata-workbench` from the Markata repository. The default URL is `http://127.0.0.1:8766/`; use
`--listen 127.0.0.1:8767` when that port is occupied. To point the user at one
post, give `http://127.0.0.1:8766/edit/<path>` with the workspace-relative
source path URL-escaped per segment (for example `/edit/posts/My%20Post.md`);
`/edit` opens the most recently modified post. Applications can embed
`workbench.New()` from `pkg/workbench` at an origin root. It renders in process,
serves local appearance assets, and preserves drafts in browser storage.
This trusted local editor enables authored HTML inside a sandboxed preview.
It does not load a site's configuration or run its full build lifecycle.
See <https://markata.dev/docs/guides/go-workbench/> for the HTTP contract and embedding example.

`markata editor` also serves a light CMS list at `/cms` (no flag): filter posts
by feed, status (`draft`, `published`, `scheduled` = published with a `date`
after today; the page is still built, only `date <= today` feeds skip it), tag,
`from`/`to` date and `q` text as URL parameters, and create a draft
with **+ New**. **Open in editor** links `/edit/<path>`. `/` resumes the last
view (phones default to `/cms`). To show an author one
filtered list, give them a URL such as `/cms?status=scheduled`.
See <https://markata.dev/docs/guides/editor-cms/>.

The Go workbench follows the Python preview protocol: request the full document
once, then set `include_document: false` and update the existing sandboxed frame
with `html`, `feature_head_html`, and `body_end_html`. Keep shared appearance
styles loaded between edits. Do not replace the iframe document on each render.

For renderer integration benchmarks (*source checkout*), reuse the benchmark site post and rendering fixtures.
Run `python python/benchmark_editor.py` with an installed wheel and FastAPI dependencies.
See <https://markata.dev/docs/guides/renderer-integration-benchmarks/> for timing boundaries and host-specific results.

For Go HTTP benchmarks, build `cmd/markata-workbench` and run
`python python/benchmark_go_editor.py --binary /path/to/markata-workbench`.
Use the same fixture hashes as the Python report. Keep cache misses separate
from repeated cached renders, and distinguish linked assets from inline assets.
See the integration benchmark guide for timing boundaries and stacking order.

For comparable WASM fixture measurements, serve the browser workbench and run
`uv run --with playwright python scripts/benchmark-wasm.py --output /tmp/wasm-benchmark.json`.
The report measures worker rendering, excluding startup, transfer, layout, and paint.
Keep these timings separate from HTTP latency.

The Python, Go, and WASM workbenches share typography, import/export, draft save
feedback, keymaps, and a 200,000 UTF-8 byte limit. Keep their editor UI consistent.
Preserve separate runtime transports, offline support, and documented raw HTML
policies. Browser storage belongs to each origin, including its port; compare
fonts with matching appearance settings. See the integration benchmark guide's
shared editor feature table before treating runtime differences as defects.

Official renderer wheels include readable Lucide/Feather notices in dist-info/licenses.
Executable installed wheels can render from read-only site-packages. Preserve
the executable bit when packaging; prefer the persistent Go server for frequent
interactive renders. See the Python renderer guide for packaging and size details.
