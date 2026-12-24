# Standalone Markdown rendering

`markata render --json` reads UTF-8 Markdown from stdin, without loading site
configuration or writing output files. The version 1 JSON result contains:
`html`, `features` (boolean signals), ordered `assets`, `external_urls`, and
`head_html` / `body_end_html`. Each asset has a stable `id`, `kind` (style,
script), `content` or `url`, `placement` (head, body_end), and optional `module`.
The fragment contains article markup only; renderer-generated scripts are assets.
Authored raw HTML is disabled unless `--unsafe` is supplied. This does not make
the rich output an HTML sanitizer; applications must sanitize untrusted content.

Core theme styles are included, with conditional code/Chroma, admonition,
Mermaid, road, sortable-table, and interactive-checklist assets. Mermaid and Chart.js use the existing render plugins.
Only rendering plugins run: site-dependent wikilinks, embeds, image processing,
and other build lifecycle features are outside this API. Any external browser dependencies must be explicitly listed in `external_urls`;
rendering never downloads assets. `--inline-assets` embeds bundled styles/scripts into the returned tag
strings. Otherwise `--asset-base` supplies their serving prefix; content is still
returned so applications can serve or cache assets. Generated script ordering
preserves dependency order. Vendored Mermaid and Chart.js libraries are bundled assets too, allowing fully
inline output without third-party script requests.

Official PyPI wheels expose `markata.render` and `markata.render_async`, returning
a result object with the JSON fields as attributes and a `document()`
helper. Python calls the bundled binary over stdin with argv, never a shell.
One process is launched per call; timeouts and cancellation terminate and reap it.
The async interface does not block the ASGI event loop. Protocol mismatch,
missing executables, and renderer errors raise `RenderError`.

## Specified extension: Kubernetes labs

The shared
[standalone embedding contract](KUBERNETES_LABS.md#standalone-and-embedded-rendering)
defines the `kubernetes_labs="off"|"static"|"interactive"` keyword for
`markata.render`, `markata.render_async`, and persistent pool renders.
Omission MUST select `off`; invalid values MUST raise an explicit option
error. The synchronous/async subprocess argv and pool JSON options MUST
forward identical values without a shell or cross-request mode leakage.
The signatures and forwarding in `python/markata/rendering.py` and
`python/markata/pool.py` implement this option.

Python results MUST preserve schema-v1 lab feature/error booleans and ordered
style, module-script, and resource dependencies. `document()` MUST support
both linked assets under `asset_base` and the complete inline engine before
the article module. Inline lab payload costs roughly 692 KB raw per document
including notices, before base styles and source-dependent markup; actual
document gzip and latency remain to be measured. Reusable Python asset export
MUST include the stable `assets/kubernetes-lab/` IDs, engine, and notices;
hosts MUST NOT have to extract them from another installation or CDN.

Static mode MUST contain no custom elements or lab scripts. Invalid fences
return surrounding HTML plus safe inline diagnostics, not `RenderError`
unless a non-fence rendering/transport failure occurs. Interactive hosts
MUST preserve explicit roots and call `dispose(root)` before replacement,
using the markup/CSP contract above even with authored raw HTML disabled.
The appearance bridge disposes every emitted scope before replacing content.

## Specified extension: id prefix

`markata.render`, `markata.render_async`, and `RendererPool.render` accept
`id_prefix: str | None = None`, defined in
[RENDER_ID_PREFIX.md](RENDER_ID_PREFIX.md). `None` adds no prefix and leaves
the argv and pool options unchanged. Python validates the prefix
(`^[A-Za-z][A-Za-z0-9_-]*$`) and raises `ValueError` before it starts a
process. Subprocess renders forward it as `--id-prefix`; pool renders send it
as the per-request `options.id_prefix`, so one warm worker serves every prefix.

## Editor feature parity

The Python, Go, and WASM demos share the Go workbench's system typography,
editor keymaps, appearance controls, Markdown import/export, and visible draft
save feedback. Drafts remain recoverable after reload; storage failures must
leave editing and export available. Each origin owns its own draft/preferences.

All editors reject documents above 200,000 UTF-8 bytes before rendering or
import replacement. Rejected imports preserve the current draft. Successful
imports use the normal edit/save/render path. Errors clear after a valid render.
HTTP endpoints enforce the same byte limit independently of browser validation.
Edits use a 250 ms debounce and coalesce behind one active render; stale results
must not replace newer previews. Shared CSS must not load full site layout
styles into the editor shell. Preview article styles remain available.

Runtime-specific differences remain: Python subprocess versus native Go versus
browser WASM, inline versus linked/cached assets, browser offline support, and
raw HTML policy. Documentation distinguishes those from shared editor features.

## Wheel distribution contract

Official wheels preserve executable permissions for POSIX binaries. Rendering
from an executable, read-only installation must not require chmod or writes to
site-packages. Permission repair is only a fallback for installations that lost
the executable bit; such installations need writable permissions or reinstall.

The full pinned Lucide catalog remains bundled for deterministic offline icon
shortcodes. Its original Lucide ISC and derived Feather MIT notices remain
embedded in the binary and are also distributed in wheel dist-info/licenses.
Wheel RECORD entries cover the readable notice file.
