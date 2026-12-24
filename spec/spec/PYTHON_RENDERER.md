# Standalone Markdown rendering

`markata render --json` reads UTF-8 Markdown from stdin, without loading site
configuration or writing output files. The version 1 JSON result contains:
`html`, `features` (boolean signals), ordered `assets`, `external_urls`, and
`head_html` / `body_end_html`. Each asset has a stable `id`, `kind` (style,
script), `content` or `url`, `placement` (head, body_end), and optional `module`.
The fragment contains article markup only; renderer-generated scripts are assets.
Authored raw HTML is disabled unless `--unsafe` is supplied. This does not make
the rich output an HTML sanitizer; applications must sanitize untrusted content.
Hosts that render Markdown written by other people SHOULD also enable
[safe attribute mode and a video host allowlist](#multi-user-safety-options).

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

## Multi-user safety options

Two opt-in options serve hosts where one person's Markdown is shown to others
(for example Camp notes, Reports and Feedback). They and their companions
`safe_data_attrs` and `safe_id_prefix` are available on every standalone
adapter: the CLI (`--safe-attrs`, `--video-hosts`, `--safe-data-attrs`,
`--safe-id-prefix`), the stdio protocol (same names as request options),
`markata.render`, `markata.render_async` and `RendererPool.render`, and
`StandaloneOptions` in Go. Omitting them MUST leave output as in default
mode. `--capabilities` lists all four names in `options`.

### Component data attributes

Without raw HTML (every standalone render without `unsafe`, with or without
safe attribute mode), an authored `data-*` attribute MUST be written only if
its name is in the component data allowlist or in the host's
`safe_data_attrs` list. A blanket `data-*` rule would let authors drive the
host page's own framework: htmx reads `data-hx-*` (`data-hx-on-click` runs
script, `data-hx-post` with `data-hx-trigger="load"` sends an authenticated
request), Knockout reads `data-bind`, Angular reads `data-ng-*`, Rails UJS and
Turbo read `data-method`.

The component data allowlist holds the names that Markata components, bundled
styles and bundled scripts read: `data-align`, `data-caption`, `data-columns`,
`data-direction`, `data-duration-ms`, `data-exit-code`, `data-gap`,
`data-highlight`, `data-hover-description`, `data-hover-title`, `data-id`,
`data-label`, `data-mark`, `data-max`, `data-road`, `data-road-current`,
`data-road-progress`, `data-road-progress-mode`, `data-road-spacing`,
`data-show`, `data-size`, `data-style`, `data-title`, `data-tone`,
`data-value` and `data-values`. Changes to components that read a new
authored `data-*` name MUST add it here.

`safe_data_attrs=[...]` (`--safe-data-attrs`, stdio `safe_data_attrs`)
extends the list for one render. Each name MUST be a lowercase `data-*` name
of ASCII words joined by `-` or `_`, outside the reserved `data-markata-*`
prefix; anything else is a render error. `md-scrolly` copies every `data-*`
of the active step onto its stage for themes to read, so without raw HTML only
allowlisted step data reaches a theme; hosts list their theme's step names in
`safe_data_attrs`.

Without raw HTML and without safe attribute mode, container attributes MUST
follow an allowlist too: `role`, `title`, `aria-*`, allowed `data-*`, and the
documented component settings `caption`, `content`, `label`, `navigation`,
`pagination`, `position`, `summary`, `text`, `value` and `variant`. IDs and
classes come from the container's `#id` and class syntax. Goldmark's own
filters already limit other nodes to a fixed list plus `data-*`, so on those
nodes only `data-*` names are filtered. Site builds allow raw HTML and keep
attributes as authored.

### Safe attribute mode

`safe_attrs=True` MUST limit every attribute that Markdown attribute syntax can
write to this allowlist:

| Attribute | Rule |
|---|---|
| `id` | one token of 1–1024 letters, digits, combining marks, `_`, `-`, `:` or `.` |
| `class` | a space-separated list of such tokens; invalid tokens are dropped |
| `role`, `title` | any value, HTML-escaped |
| `aria-*` | name `aria-` plus lowercase ASCII words joined by `-` or `_`; any value |
| `data-*` | a name in the [component data allowlist](#component-data-attributes) or `safe_data_attrs`; any value |

Names are compared case-insensitively and written in lowercase. Every other
name is dropped: `on*` event handlers, `style`, `href`, `src`, `srcset`,
`action`, `formaction`, `xlink:href` and any other namespaced name, `tabindex`,
`autofocus`, `contenteditable`, `hidden`, `target`, `ping`, `width`, `height`,
and component attributes such as `label` or `variant`. The rule applies to all
author-controlled attribute paths:

- `::: container {#id .class key=value}` blocks, including classes written
  before the block, and IDs and classes inside it;
- `{...}` attribute blocks on headings, paragraphs, images, links, autolinks,
  emphasis, code spans, strikethrough, list items, table cells and block quotes.

Components read their own settings before the filter, so `md-tabs` labels,
`md-meter`/`md-progress` values, `md-sparkline` data and `md-terminal` metadata
render as in default mode; the allowlist decides only which authored attributes
appear in HTML. For every rendering fixture and user guide that uses only
allowlisted attributes, safe output MUST equal default output byte for byte.
Fenced code attributes (`title`, `hl_lines`, `linenos`) are highlighter
parameters and are never written as HTML attributes, so they are unchanged.

Safe attribute mode MUST also check every Markdown link, autolink and image
destination. Browsers ignore tabs and newlines in a URL and strip leading and
trailing control characters and spaces, so the scheme is read after the same
normalization; HTML character references are already decoded by Markdown
parsing. Links MAY use `http`, `https`, `mailto`, `tel` or no scheme (relative
paths, fragments, queries). Images MAY use `http`, `https`, no scheme, or
`data:image/png`, `gif`, `jpeg` or `webp`. A disallowed link or image keeps its
text but gets an empty `href` or `src`; a disallowed autolink becomes its
escaped text.

`safe_attrs` with `unsafe` MUST be rejected (`RenderError` in Python,
`render_failed` over stdio): raw HTML could write any attribute.

`safe_id_prefix="user-content-"` (`--safe-id-prefix`, stdio
`safe_id_prefix`) needs safe attribute mode. It MUST be a letter followed by
at most 63 letters, digits, `_` or `-`. Every ID the author controls (`{#id}`,
`id=`, container IDs and automatic heading IDs, which come from heading text)
gets the prefix, so `{#chartjs-1}` or a heading named "chartjs 1" cannot take
the ID of a Markata chart canvas or a host page element. In-document links
(`#id`) and ARIA ID references (`aria-labelledby`, `aria-describedby`,
`aria-controls` and the other IDREF attributes) to those IDs are rewritten;
references to IDs the document does not define, such as the host page's
`#comments`, stay as written. Renderer-generated IDs (charts, tabs,
footnotes) are not prefixed. A per-render ID prefix that separates several
renders on one page is a different control: it prefixes authored and
generated IDs alike, so it does not separate an author's IDs from the
renderer's within one render. Both can apply; the per-render prefix goes
outside.

### Video host allowlist

`video_hosts=[...]` limits which video URLs become `<video>` elements. A
Markdown image whose URL has a video file extension becomes an `md-video`
element (unless the workspace disables `md_video`) only if its URL is allowed;
otherwise it becomes `<a class="md-video-link" href="URL">alt text</a>`, or a
`<span class="md-video-link">` when it is already inside a link or the URL
fails the safe link check. A `<video>` element (from `md_video` or trusted raw
HTML) is kept only if its `src` and every `<source>` and `<track>` `src` are
allowed; otherwise the whole element becomes such a link to its first source.
`[]` allows no host. `None` (omitted) keeps the default behaviour.

Entries are matched as follows:

| Entry | Allows |
|---|---|
| `videos.example.com` | `https://videos.example.com/...` on the default port |
| `videos.example.com:8443` | that host on exactly port 8443 |
| `.example.com` | `https://` on any subdomain of `example.com` (not `example.com` itself), default port only |
| `'self'` | relative URLs such as `/media/clip.mp4` (same origin as the page) |

Entries are lowercased and IDNA-encoded (UTS #46 lookup, as browsers do) and
MAY have one trailing dot. IPv4 addresses are exact entries. Schemes, paths,
user info, wildcards, IPv6 literals, underscores and bare `self` are invalid
and MUST fail the render with an error naming the entry.

A URL MUST be allowed only when all of these hold after browser normalization:
the scheme is `https`; there is no user info (`https://good@evil/`); there is
no backslash, control character, opaque form (`https:host/x`) or
scheme-relative form (`//host/x`), all of which browsers and Go parse
differently; the port is absent, `443`, or equal to the entry's port; and the
lowercased, IDNA-encoded host equals an exact entry or ends with a `.suffix`
entry. Relative URLs need `'self'`.

YouTube links and `![embed](...)` cards are offline link cards in standalone
renders: they never load an iframe or player, so the video host allowlist does
not change them. A future change that embeds a player MUST apply the same
allowlist.

### Security notes

- Default standalone mode (raw HTML off) removes event handlers and script
  URLs, escapes admonition titles, and limits authored `data-*` and container
  attributes to allowlists. Safe attribute mode additionally removes inline
  `style` (overlays and UI redress), focus and editing attributes, link
  `target`/`ping`, and checks link and image URL schemes.
- Allowlisted `data-*` names are still data that the host page can read.
  Frameworks that act on attributes outside `data-*` (`hx-*`, Alpine `x-*`,
  `:attr` and `@event`, Vue `v-*`, Angular `ng-*`) cannot be reached from
  attribute syntax without raw HTML. A host MUST NOT add a framework's own
  `data-*` names (for example `data-hx-get`) to `safe_data_attrs`, and its
  scripts MUST NOT treat allowlisted names inside rendered content as commands.
- Classes are any plain tokens. A host that loads utility CSS (for example
  Tailwind's `fixed inset-0 z-50`) lets authors use it to cover the page or
  restyle the host's own components. Such hosts SHOULD scope that CSS away
  from rendered content or filter classes.
- Without `safe_id_prefix`, authored IDs can clobber DOM IDs and named
  properties (`window.config`) that the host's or Markata's scripts look up.
  Multi-user hosts SHOULD set a prefix.
- Neither option is a general HTML sanitizer. They do not restrict where images
  and links point (remote images can track readers); use a Content Security
  Policy for that.
- Safe attribute mode is opt-in. Making it the standalone default would drop
  `style`, image `width`/`height` and other attributes that single-author
  integrations use today, so it is a breaking change reserved for a major
  release.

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
