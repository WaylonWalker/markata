---
title: "Render Markdown in Python and FastAPI"
description: "Use Markata's renderer with feature signals and bundled CSS and JavaScript"
date: 2026-10-27
published: true
tags:
  - documentation
  - python
  - markdown
---

Render Markata Markdown directly from **Python and FastAPI** using the bundled Go renderer—complete with feature signals, conditional CSS/JS assets, and appearance controls.

!!! abstract "What you'll do & what you get"
    Use this guide to install the `markata` wheel, render complete or fragment HTML with feature signals, serve bundled assets separately, reuse appearance controls, and understand the CLI protocol and offline icon size.

## Jump to a Section

::: md-table

| Area | Topics covered | Jump to |
|---|---|---|
| Python & FastAPI API | Fragments and signals, serving assets separately, several renders on one page, assets without rendering, chart data tables, scope and trusted content, site-only features, Markdown from many authors | [Fragments and signals](#fragments-and-signals) · [Serve assets separately](#serve-assets-separately) · [Several renders on one page](#several-renders-on-one-page) · [Get assets without rendering](#get-assets-without-rendering) · [Chart data tables](#chart-data-tables) · [Scope and trusted content](#scope-and-trusted-content) · [Site-only features](#site-only-features) · [Render Markdown from many authors](#render-markdown-from-many-authors) |
| Protocol & Assets | CLI protocol, appearance controls, installation size and offline icons | [CLI protocol](#cli-protocol) · [Reuse the site's appearance controls](#reuse-the-site-s-appearance-controls) · [Installation size and offline icons](#installation-size-and-offline-icons) |

:::

Install the official Go-based `markata` wheel containing this API (available with
the release that includes this feature):

```bash
uv add markata fastapi uvicorn
```

Render a complete response with conditional CSS and JavaScript inlined:

```python
from fastapi import FastAPI
from fastapi.responses import HTMLResponse
from markata import render_async

app = FastAPI()

@app.get("/", response_class=HTMLResponse)
async def index():
    result = await render_async("# Hello\n\n!!! note\n    Rendered by Markata.", inline_assets=True)
    return HTMLResponse(result.document(title="My app"))
```

`render()` offers the same options for synchronous applications. Both use the
existing Go Markdown renderer shipped inside the Python wheel. Each call launches
one process, so cache repeated content in your application. `render_async()` uses
async subprocess I/O, terminates the process on timeout or cancellation, and does
not block the ASGI event loop. `timeout` defaults to 30 seconds. Failures raise
`markata.RenderError`.

## Fragments and signals

```python
from markata import render

result = render("```go\nfmt.Println(42)\n```", inline_assets=True)
print(result.html)              # Article markup
print(result.features)          # code, admonitions, roads, mermaid, chartjs, ...
print(result.head_html)         # Ordered style tags
print(result.feature_head_html) # Only styles specific to this fragment
print(result.body_end_html)     # Ordered scripts
```

In an existing layout, insert `head_html` into the head, `html` inside an
`<article class="post-content">`, and `body_end_html` after the article. These
strings contain generated HTML; use the appropriate trusted-markup mechanism in
your template engine. `document(title="...", lang="en")` creates that layout for
you and escapes the title and language.

`feature_head_html` returns only conditional styles, without the shared variables,
main, and component styles. The renderer returns core theme CSS plus only the optional assets the content
requires. Mermaid and Chart.js use Markata's vendored browser libraries; inline
mode includes them too, without CDN requests. Inlining diagrams can make a
response considerably larger. `external_urls` identifies any external browser
dependencies; for the currently supported bundled features it is empty. Authored
images and links still refer to their authored URLs.

Core theme CSS includes global styles. For an application with its own design,
select the assets you want from `result.assets` and supply compatible CSS variables
and `.post-content` styling. This API does not configure a site's theme palette.

## Serve assets separately

The default `inline_assets=False` emits links under `/markata-assets`, or your
`asset_base`. Each asset is a dictionary containing `id`, `kind`, `placement`,
and `content` (or `url` for external assets). Asset IDs are suitable for caching
and deduplication; scripts must keep their manifest order.

A small app can precompute its content and serve the bundled assets directly:

```python
from fastapi import FastAPI, HTTPException
from fastapi.responses import HTMLResponse, Response
from markata import render

app = FastAPI()
page = render("# Example\n\n```python\nprint('hello')\n```", asset_base="/md-assets")
assets = {asset["id"]: asset for asset in page.assets if "content" in asset}

@app.get("/md-assets/{asset_id:path}")
def asset(asset_id: str):
    item = assets.get(asset_id)
    if item is None:
        raise HTTPException(status_code=404)
    media_type = "text/css" if item["kind"] == "style" else "text/javascript"
    return Response(item["content"], media_type=media_type)

@app.get("/", response_class=HTMLResponse)
def index():
    return page.document(title="Example")
```

For multiple pages, combine their bundled assets by ID and retain each page's
ordered generated initialization scripts. Without `id_prefix`, generated IDs
are local to one render result, so either render all Markdown for a page
together or give each result its own prefix (see
[Several renders on one page](#several-renders-on-one-page)). Do not
deduplicate generated scripts across unrelated results. If browser content is
replaced after page load, the application must execute its initialization
scripts; simply assigning `innerHTML` does not execute them.

## Several renders on one page

Use `id_prefix` when one page shows several separately rendered documents, such
as a list of notes or comments. Each render numbers its own IDs, so two notes on
one page would otherwise both contain `setup`, `fn:1`, `md-tab-1-0`, or the same
chart ID, and the second chart would not draw.

```python
from markata import render

notes = {41: "## Setup\n\nA footnote[^1].\n\n[^1]: Details.",
         42: "## Setup\n\nAnother note[^1].\n\n[^1]: More details."}
results = [render(source, id_prefix=f"note-{note_id}-") for note_id, source in notes.items()]

html = "".join(result.html for result in results)
# <h2 id="note-41-setup">, <a href="#note-41-fn:1">, <h2 id="note-42-setup">, ...
```

The prefix is added to every ID the renderer generates and to every reference
to those IDs:

- heading IDs, `{#id}` attributes, and container IDs such as `md-scrolly`
  stages, and Markdown links such as `[Setup](#setup)` that point at them;
- footnote IDs and their back-references;
- `md-tabs` tab and panel IDs with their `aria-controls` and `aria-labelledby`;
- chart canvas, data, and caption IDs, including the lookups in each chart's
  generated initialization script;
- the marker, title and description IDs inside server-rendered Mermaid
  diagrams;
- the title ID of a contribution graph and its `aria-labelledby`.

A prefix must start with an ASCII letter and contain only ASCII letters, digits,
`-`, and `_`. Include your own separator, as in `note-42-`. Any other value
raises `ValueError` before the renderer starts. `id_prefix=None` (the default)
leaves the output exactly as it was.

A link to a fragment that the document does not define, such as
`[Comments](#comments)`, keeps its authored target so it can still reach an
element of your page. Raw HTML written with `unsafe=True` is not changed.

`render_async()` and `RendererPool.render()` take the same `id_prefix`
keyword. The pool sends it with each request, so one warm worker serves every
prefix. From the command line, use `markata-go render --id-prefix note-42-`.

## Get assets without rendering

`markata.assets()` returns the CSS and JavaScript that a list of features needs,
without rendering a document. Use it to serve or cache the bundled libraries
(Chart.js, Mermaid, the `md-*` runtimes, admonition and code styles) once, at
startup:

```python
from fastapi import FastAPI, HTTPException
from fastapi.responses import Response
from markata import assets

app = FastAPI()
bundle = assets(["admonitions", "chartjs", "code", "mermaid", "tabs", "scrolly"],
                asset_base="/md-assets", mermaid_mode="client")
files = {asset["id"]: asset for asset in bundle.assets if "content" in asset}

@app.get("/md-assets/{asset_id:path}")
def asset(asset_id: str):
    item = files.get(asset_id)
    if item is None:
        raise HTTPException(status_code=404)
    media_type = "text/css" if item["kind"] == "style" else "text/javascript"
    return Response(item["content"], media_type=media_type)
```

The result is a `RenderResult` with an empty `html`:

- `bundle.assets` has the same ordered dictionaries as `result.assets` from
  `render()`. Each has `content`.
- `bundle.head_html` and `bundle.body_end_html` are the matching tags. Pass
  `inline=True` to get `<style>` and `<script>` tags with the content inside,
  for a self-contained page. Otherwise the tags link below `asset_base`.
- `bundle.features` shows which features you asked for.

For a single library, look it up by ID:

```python
from markata import assets

bundle = assets(["chartjs"], inline=True)
chart_js = next(a["content"] for a in bundle.assets
                if a["id"] == "assets/vendor/chartjs/chart.min.js")
```

The assets for a feature list are the same as the assets of a `render()` that
uses those features, with the same `mermaid_mode`, `kubernetes_labs`,
`asset_base` and inline setting. The only difference is that `assets()` leaves
out the `generated-*` scripts. Those scripts start the charts and diagrams of
one document, so get them from each `render()` result.

Valid feature names are the `features` listed by `markata render --capabilities`:
`admonitions`, `anchors`, `chartjs`, `checklists`, `code`, `contribution_graph`,
`csv`, `details`, `embed_cards`, `figures`, `github_alerts`, `kubernetes_labs`,
`mermaid`, `qr`, `roads`, `scrolly`, `site_only_fallbacks`, `stl_model`,
`3mf_model`, `tables`, `tabs`, `video`, `youtube`, and `excalidraw` when the
build supports it. The [feature parity](#what-renders-the-same-as-a-site-build)
features need no extra assets beyond the base styles. An unknown name raises
`markata.RenderError`, and its message lists the valid names. A single string
such as `assets("chartjs")` raises `TypeError`; pass a list.

### Self-host Mermaid and Chart.js

The default standalone Mermaid mode is `go`: the renderer draws each diagram as
SVG on the server, so pages need no Mermaid library, only `css/mermaid.css`.
`assets(["mermaid"])` in the default mode therefore returns no library.

To self-host Mermaid for client-side rendering, call
`markata.assets(["mermaid"], mermaid_mode="client")`. Render the pages with
`mermaid_mode="client"` too:

```python
from markata import assets

bundle = assets(["chartjs", "mermaid"], inline=True, mermaid_mode="client")
libraries = {a["id"]: a["content"] for a in bundle.assets if a["id"].startswith("assets/vendor/")}
mermaid_js = libraries["assets/vendor/mermaid/mermaid.min.js"]  # about 3.3 MB
chart_js = libraries["assets/vendor/chartjs/chart.min.js"]      # about 205 KB
```

Each `content` is the complete vendored file. With `inline=True`,
`bundle.body_end_html` embeds both libraries in `<script>` tags. Without it, the
tags link to `{asset_base}/assets/vendor/mermaid/mermaid.min.js` and
`{asset_base}/assets/vendor/chartjs/chart.min.js`, and you serve the `content`
at those paths. These asset IDs are stable. Release wheels return the same
bytes as source builds.

`RendererPool.assets()` takes the same arguments and uses a warm worker.

## Chart data tables

Every chart has a data table in a `<details class="chartjs-data">` element, so
readers without JavaScript still get the numbers. `chart_table` controls that
table:

````python
from markata import render

chart = """```chartjs
{"type": "bar", "data": {"labels": ["Q1", "Q2"], "datasets": [{"label": "Units", "data": [12, 19]}]}}
```"""

page = render(chart)                          # "auto": open until the chart draws
always = render(chart, chart_table="open")    # table stays open
folded = render(chart, chart_table="closed")  # <details class="chartjs-data">
````

| `chart_table` | Table in the HTML | After the chart draws |
| --- | --- | --- |
| `"auto"` (default) | Open. With `workspace=`, as the site's `[markata-go.chartjs] data_display` says (open unless set). | Collapsed |
| `"open"` | Open | Stays open |
| `"closed"` | Closed | Closed |

The default keeps the data readable wherever scripts don't run: email, RSS
readers, a strict Content Security Policy, or a host that drops the
`generated-*` scripts. When JavaScript works, the chart's script collapses the
table after the chart draws, so readers see the chart first.

`"closed"` hides the data when scripts don't run. Use it only where the
scripts always run, such as slides or a dashboard that shows the charts. The
"Chart data" summary stays visible, and readers can open it with the keyboard
or a screen reader.

A chart's own `"data_display"` key in its JSON wins over `chart_table`.
`render_async()` and `RendererPool.render()` take the same option. An invalid
value raises `ValueError`.

## Scope and trusted content

### Embed an experimental Kubernetes lab

`render()`, `render_async()`, and `RendererPool.render()` accept
`kubernetes_labs="off"|"static"|"interactive"`; omission means `off`, and
invalid values raise `ValueError`. Static mode produces read-only, script-free
lab output. Interactive mode requires explicit reader activation; it is a fixed
simulation, not access to a real cluster. Neither enabled mode resolves authored
`source` declarations. Invalid fences return safe diagnostics and
`features["kubernetes_labs_error"]`, not a partially live lab.

This complete embedding host renders a linked lab and serves the reusable
appearance export under the same `asset_base`. Save it as `app.py` and run
`uvicorn app:app`. No site build or CDN is needed:

````python
import base64
import hashlib
import mimetypes
import re

from fastapi import FastAPI, HTTPException
from fastapi.responses import HTMLResponse, Response
from markata import appearance, render

app = FastAPI()
asset_base = "/markata-assets"
presentation = appearance(asset_base=asset_base)
source = """```k8s-cluster
name: demo
fixture: selector-match
```

```k8s-view
cluster: demo
```
"""
page = render(source, kubernetes_labs="interactive", asset_base=asset_base)
document = page.document(title="Fixed simulation", appearance=presentation)

def hashes(tag):
    contents = re.findall(r"<" + tag + r"\b[^>]*>(.*?)</" + tag + ">",
                          document, flags=re.DOTALL)
    return " ".join("'sha256-" + base64.b64encode(
        hashlib.sha256(content.encode("utf-8")).digest()).decode("ascii") + "'"
        for content in contents if content)

csp = ("default-src 'none'; base-uri 'none'; connect-src 'none'; "
       "script-src 'self' " + hashes("script") + "; "
       "style-src 'self' " + hashes("style") + "; "
       "font-src 'self'; img-src 'self'")

@app.get(asset_base + "/{asset_id:path}")
def asset(asset_id: str):
    content = presentation.assets.get(asset_id)
    if content is None:
        raise HTTPException(status_code=404)
    media_type = mimetypes.guess_type(asset_id)[0] or "application/octet-stream"
    return Response(content, media_type=media_type)

@app.get("/", response_class=HTMLResponse)
def index():
    return HTMLResponse(document, headers={"Content-Security-Policy": csp})
````

The result preserves `<div data-markata-k8s-scope>` around the lab; keep this
explicit scope root when mounting `page.html`. `page.head_html` and
`page.body_end_html` supply ordered styles and module scripts. The appearance
export contains `assets/kubernetes-lab/article.css`, `article.mjs`, `engine.mjs`,
and `LICENSES.txt`, but does not eagerly load them. Serve `.mjs` with a JavaScript
MIME type and preserve notices. Manifest `kind: "resource"` entries are files
to serve, **not** script tags.

Before removing a scope or replacing its children, await disposal and surface
cleanup errors; do not replace the content after a failed disposal:

```javascript
async function replaceMarkdown(container, nextHTML) {
  for (const root of container.querySelectorAll('[data-markata-k8s-scope]')) {
    if (globalThis.markataKubernetesLabs) {
      await globalThis.markataKubernetesLabs.dispose(root);
    }
  }
  container.innerHTML = nextHTML;
}
```

Also load the new result's ordered asset tags; `innerHTML` alone does not
execute scripts. Handle a rejected replacement promise with the host's visible
error UI. `appearance_bridge=True` performs disposal before its own replacements.

Keep scope roots flat: never wrap one renderer scope inside another or add a
scope marker to an individual scene. `dispose(root)` retires only that exact
root; it never recurses into descendants. Starting, running and draining labs
share the two-live-engine limit in a root. Three question views can share that
root, but the third Start reports capacity until Reset confirms cleanup of
another engine; a completed Job alone does not release its slot.

Sanitizers used with published interactive article fragments must preserve
`markata-k8s-job` and `markata-k8s-cronjob` alongside the other lab components.
Both need `data-cluster`, `data-fixture`, `data-operation`, renderer-owned
control/evidence markers, classes, text and accessibility attributes. Job also
uses `data-outcome`, `data-completions`, `data-parallelism`, `data-backoff-limit`.
CronJob uses `data-schedule`, `data-suspend`, `data-deadline`, `data-missed`,
`data-runs`, `data-success-history`, `data-failure-history`, `data-outcome`.
Preserve `data-markata-k8s-scope` on the one outer root only. This allowlist
does not enable a fence that an adapter does not support; its unsupported-fence
diagnostic remains authoritative. Never allow authored event handlers or
`data-engine-url`. See the [host contract](https://github.com/WaylonWalker/markata/blob/main/spec/spec/KUBERNETES_LABS.md)
for the complete interactive and separate static sanitizer surfaces.

The linked example uses `script-src 'self'` for module/engine loads and
`connect-src 'none'` for the simulation. For `inline_assets=True`, hash each
lab asset's **exact decoded `content` bytes**, or apply a nonce to every emitted
style/module tag; keep the engine before the article module. Neither mode needs
`'unsafe-inline'`, `'unsafe-eval'`, blob URLs, COOP/COEP, or lab WebAssembly.
An iframe needs `sandbox="allow-scripts"`; opaque-origin linked modules need
CORS, so inline modules may be simpler. The host's own Go/WASM worker needs its
separate worker/WASM CSP policy. These are lab requirements, not a guarantee
about unrelated authored links, images, or other rendering features.

### What renders the same as a site build

Supported: Markata's Markdown extensions, syntax highlighting, containers,
admonitions and [GitHub-style alerts](/docs/guides/markdown/#github-style-alerts) (`github_alerts`), Mermaid,
Chart.js, roads, [scrollytelling](/docs/guides/scrollytelling/), sortable tables, and opt-in checklists. These site-build
transforms also render the same way, with no extra CSS or JavaScript assets:

::: md-table

| Markdown | `features` key | Standalone output |
|---|---|---|
| ` ```csv ` fence | `csv` | A styled `csv-table` table |
| ` ```contribution-graph ` fence | `contribution_graph` | Native SVG heatmap. You must supply `data`. |
| `![Demo](clip.mp4)` | `video` | `<video controls preload="none">`. It loads only when the reader presses play. |
| `![[images/diagram.png]]` | (image) | An image with the path as written, with no `/static/` prefix |
| `::: wa-qr {value="https://…"}` | `qr` | An inline SVG QR code, with no Web Awesome runtime. A value that is too long shows a visible error. |
| `::: wa-details {summary="…"}` | `details` | A native `<details>` element |
| `https://youtu.be/…` alone in a paragraph | `youtube` | An offline link card, with no iframe |
| `![embed](https://…)` | `embed_cards` | An offline link card that shows the domain. Inside other text, an inline link. |

:::

Standalone rendering never uses the network. Link cards show the domain, not
the page title, because the renderer does not fetch Open Graph or oEmbed
metadata. YouTube links show the same kind of card, so the page makes no
request to YouTube until the reader follows the link.

### Site-only features

These features need other posts or the site configuration, so they work only
in `markata-go build`. Standalone output shows them as readable text, never as
raw syntax. `markata render --capabilities` lists them in `site_only_features`.

::: md-table

| Feature | Standalone output |
|---|---|
| Wikilinks `[[slug\|Label]]` | The label as plain text in `<span class="md-site-only" data-site-only="wikilink">` |
| Post embeds `![[slug]]` | The label as plain text in `<span class="md-site-only" data-site-only="internal_embed">` |
| Hashtags, `@mentions`, glossary terms | Plain text |
| Hover cards, link avatars, image zoom | Ordinary links and images |
| Jinja Markdown and the template table of contents | Not processed |

:::

`features["site_only_fallbacks"]` is true when a wikilink or post embed was
shown as text. Use it to warn authors that links will not resolve. Syntax
inside code is never changed. A site plugin that is disabled in a workspace
configuration (for example `[markata-go.csv_fence] enabled = false`) is also
skipped in standalone output. Rendering does not run a site build; image
transforms and other lifecycle plugins are outside this API.

Raw authored HTML is disabled by default. In that mode, container attribute
blocks also drop event handlers, `style`, and script URLs (see
[Markdown containers](/docs/guides/markdown-containers/#classes-and-attributes)). Set
`unsafe=True` only for trusted content. Rich Markdown output is **not an HTML
sanitizer**; sanitize untrusted
content using your application's policy. Inline styles and scripts also require
a compatible Content Security Policy. Applications with strict CSP should serve
assets themselves and apply their own nonce/hash policy to initialization scripts.

## Render Markdown from many authors

When one person's Markdown is shown to other people (team notes, reports,
feedback), turn on two options:

- `safe_attrs=True` keeps only safe attributes from `{...}` attribute blocks.
  Add `safe_id_prefix="user-content-"` so author IDs cannot replace yours.
- `video_hosts=[...]` plays videos only from the hosts you trust.

```python
from contextlib import asynccontextmanager

from fastapi import FastAPI, Request
from fastapi.responses import HTMLResponse
from markata import RendererPool

# Your video server, its CDN subdomains, and files on this app's own origin.
VIDEO_HOSTS = ["videos.example.com", ".cdn.example.org", "'self'"]


@asynccontextmanager
async def lifespan(app: FastAPI):
    async with RendererPool(workers=2) as pool:
        app.state.renderer_pool = pool
        yield

app = FastAPI(lifespan=lifespan)


@app.get("/notes/{note_id}", response_class=HTMLResponse)
async def show_note(note_id: int, request: Request):
    note = load_note(note_id)  # Markdown that any signed-in user can write
    result = await request.app.state.renderer_pool.render(
        note.markdown,
        inline_assets=True,
        safe_attrs=True,
        safe_id_prefix="user-content-",
        video_hosts=VIDEO_HOSTS,
    )
    return HTMLResponse(result.document(title=note.title))
```

The same options work with `render()` and `render_async()`, and on the command
line as `--safe-attrs`, `--safe-id-prefix user-content-` and
`--video-hosts videos.example.com,.cdn.example.org`.

### What `safe_attrs=True` keeps

Attribute blocks on containers, headings, paragraphs, images, links, list items
and table cells keep only these attributes. Everything else is removed.

| Attribute | Kept when |
|---|---|
| `id` | it is one plain token: letters, digits, `_`, `-`, `:` or `.` |
| `class` | each class is a plain token; other classes are removed |
| `role`, `title` | always (the value is escaped) |
| `aria-*` | the name is lowercase words joined by `-` |
| `data-*` | the name is a [component data attribute](#data-attributes-in-standalone-renders), or you listed it in `safe_data_attrs` |

For example, this note:

```markdown
::: md-card {#plan .wide data-tone="info" onclick="steal()" style="position:fixed;inset:0"}
[Open](javascript:steal()) the plan.
:::
```

renders as:

```html
<div id="plan" class="md-card wide" data-tone="info">
<p><a href="">Open</a> the plan.</p>
</div>
```

Links can use `http`, `https`, `mailto`, `tel` or a relative URL. Images can
use `http`, `https`, a relative URL or a `data:image/png`, `gif`, `jpeg` or
`webp` URL. Other URLs, such as `javascript:` written as `JaVaScRiPt:`,
`java&#9;script:` or `&#106;avascript:`, become an empty link or image.

Markata components keep working: `md-tabs` labels, `md-scrolly` steps, grids,
gauges, sparklines, roads and charts render the same as without the option.
These attributes are removed, so do not rely on them in shared notes: `style`,
image `width` and `height`, link `target`, `tabindex`, and Web Awesome
attributes such as `label` or `variant` on `wa-*` containers.

`safe_attrs=True` together with `unsafe=True` raises `ValueError`.

### Data attributes in standalone renders

Many front-end libraries run code from HTML attributes: htmx reads
`data-hx-*` (`data-hx-on-click` runs script, and `data-hx-post` with
`data-hx-trigger="load"` sends a signed-in request as soon as the note
shows), Knockout reads `data-bind`, Angular reads `data-ng-*`, and Rails reads
`data-method`. So standalone renders keep only the `data-*` attributes that
Markata components read, with or without `safe_attrs`:

`data-align`, `data-caption`, `data-columns`, `data-direction`,
`data-duration-ms`, `data-exit-code`, `data-gap`, `data-highlight`,
`data-hover-description`, `data-hover-title`, `data-id`, `data-label`,
`data-mark`, `data-max`, `data-road`, `data-road-current`,
`data-road-progress`, `data-road-progress-mode`, `data-road-spacing`,
`data-show`, `data-size`, `data-style`, `data-title`, `data-tone`,
`data-value`, `data-values`.

If your theme reads other step data from `md-scrolly`, or your CSS styles
another `data-*` name, list it:

```python
result = render(note, safe_attrs=True, safe_data_attrs=["data-step-color"])
```

Never list a library's own attributes, such as `data-hx-get` or `data-bind`.
Names must be lowercase `data-*` names and cannot start with `data-markata-`.

### Keep author IDs apart from page IDs

A note can set an ID, and a heading gets an ID from its text. Without a
prefix, `## Chart 1 {#chartjs-1}` takes the ID of Markata's first chart, and
an ID such as `config` can hide a global variable that your page's script
reads. Add a prefix to every ID the author controls:

```python
result = render(note, safe_attrs=True, safe_id_prefix="user-content-")
```

`# Intro` then renders as `<h1 id="user-content-intro">`, and links in the
note such as `[back](#intro)` follow it. Links to IDs that the note does not
define, such as `#comments` on your page, do not change.

`safe_id_prefix` and [`id_prefix`](#several-renders-on-one-page) work
together. With both, `id_prefix` stays outside, so every ID of one note still
starts with it: `render(note, id_prefix="note-42-", safe_attrs=True,
safe_id_prefix="user-content-")` renders `# Intro` as
`<h1 id="note-42-user-content-intro">`.

!!! warning "Rendered notes still share your page"
    These options stop authors from running script or sending requests through
    attributes, but a note still lives inside your page:

    - Your page's JavaScript must not act on attributes or IDs inside a
      rendered note. Attach handlers to your own markup only, and do not add a
      library's attributes to `safe_data_attrs`.
    - Authors can use any class. If your page loads utility CSS, such as
      Tailwind's `fixed inset-0 z-50`, an author can cover the page with
      their note. Scope that CSS to your own markup, or remove classes you do
      not want before you insert the note.
    - Use `safe_id_prefix` so author IDs cannot replace yours.

### Choose the video hosts

A Markdown image of a video file, such as `![Demo](https://videos.example.com/demo.mp4)`,
becomes a `<video>` only when its host is in `video_hosts`. Any other video
becomes a plain link to the file:

```html
<a class="md-video-link" href="https://other.example/demo.mp4">Demo</a>
```

| Entry | Plays videos from |
|---|---|
| `videos.example.com` | `https://videos.example.com/...` |
| `videos.example.com:8443` | that host on port 8443 only |
| `.cdn.example.org` | any subdomain, such as `https://eu.cdn.example.org/...` (not `cdn.example.org` itself) |
| `'self'` | relative URLs on your own site, such as `/media/demo.mp4` |

Only `https` URLs match a host. Markata compares hosts in lowercase after
international domain names are converted, and it never plays a URL that hides
another host, such as `https://videos.example.com@other.example/x.mp4`,
`https://videos.example.com.other.example/x.mp4` or `//videos.example.com/x.mp4`.
`video_hosts=[]` plays no video. Without `video_hosts`, video handling does not
change. An entry with a scheme, path or wildcard is an error.

YouTube links and embed cards render as plain link cards in standalone renders,
so they never load a player and `video_hosts` does not change them.

Neither option makes the output a full HTML sanitizer. Images and links can
still point to any `http` or `https` host; use a Content Security Policy if you
must stop readers' browsers from loading them.

## CLI protocol

The Python API uses the same machine-readable interface available to other languages:

```bash
printf '# Hello\n' | markata render --json --inline-assets
```

Without `--json`, `markata render` emits just the HTML fragment. `--unsafe` enables
raw HTML; `--asset-base /static/markdown` changes linked bundled asset URLs.
`--chart-table auto|open|closed` matches `chart_table`. `--safe-attrs` and
`--video-hosts HOST,HOST` match the Python options in
[Render Markdown from many authors](#render-markdown-from-many-authors). This
command reads stdin without discovering a site configuration or writing files.

`markata.assets()` uses the asset query, which does not read stdin:

```bash
markata render --assets-only --features chartjs,mermaid --mermaid-mode client --inline-assets
```

## Reuse the site's appearance controls

Load the catalog once when the application starts:

```python
from markata import appearance, render_async

presentation = appearance(asset_base="/markata-assets")
result = await render_async("# Hello", inline_assets=True)
html = result.document(appearance=presentation, palette="ayu-dark", mode="dark")
```

`presentation.picker_html` contains the site's appearance controls. Insert
`presentation.controls_head_html` in the host page's head and `presentation.body_end_html`
after its content. Serve `presentation.assets` through exact path lookup.
`controls_head_html` omits site page-layout styles. Complete preview documents
use `head_html` internally. Each asset value is bytes. Use CSS, JavaScript, or WOFF2 response types as appropriate.
The asset base also applies to font URLs. No site build or filesystem writes occur.

The controls reuse the site's palette, aesthetic, font, size, and loading catalogs.
`document()` now uses site article wrappers. Set `mode`, `palette`, `aesthetic`,
`fontpack`, and `text_size` to select appearance. Unknown catalog values raise
`ValueError`. Lucide shortcodes render through Markata's existing icon implementation.

For an isolated preview iframe, set `appearance_bridge=True`. The parent can send
`{type: "appearance", attributes: {...}}` with `data-theme`, `data-palette`,
`data-aesthetic`, `data-fontpack`, and `data-text-size` choices. The bridge accepts
messages from its parent and validates values against the catalogs. Keep the
iframe sandboxed with `allow-scripts` and without `allow-same-origin`.

For live edits, the parent can also send `{"type": "markdown-render", "html":
"...", "feature_head_html": "...", "body_end_html": "..."}`. The bridge replaces
`.post-content`, updates render-specific styles, loads new feature scripts once,
runs generated scripts, and dispatches `view-transition-complete`. It does not
replay `DOMContentLoaded`. The host can therefore keep shared preview stylesheets
loaded between renders.

The [single-file editor example](https://github.com/WaylonWalker/markata/blob/main/examples/fastapi_editor.py)
contains CodeMirror and application behavior. Markata supplies its preview document,
icons, appearance picker, and assets. Applications must explicitly enable
`unsafe=True` to render authored HTML and style blocks.

## Installation size and offline icons

The renderer retains the full pinned `lucide-static` 1.48.0 catalog for offline icon shortcodes.
This provides consistent icon availability without downloads or a configurable subset.

`render()`, `render_async()`, `RendererPool.render()` and `markata render` expand
`:lucide-name:` shortcodes themselves, so applications do not need their own
icon pass or icon data. `Launch :lucide-rocket: now` renders as inline SVG:

```html
<p>Launch <span class="icon" data-icon="lucide/rocket" aria-hidden="true" …><svg class="lucide lucide-rocket" …>…</svg></span> now</p>
```

Unknown icon names are left as written.
The catalog contains 2,118 SVG files: 1,026,506 source bytes, or approximately 0.98 MiB.
Compressing their concatenated bytes with gzip produces approximately 97 KiB.
These asset measurements do not measure the catalog's exact contribution to a compiled binary or wheel.
A stripped Linux amd64 CLI built with Go 1.26.3 measured approximately 66 MiB before wheel compression.
The complete CLI also contains themes, fonts, browser libraries, and build features.
Wheel sizes vary by operating system and architecture.

Lucide's ISC and derived Feather MIT notices remain embedded in the binary.
Wheels also provide readable notices in `markata-<version>.dist-info/licenses/lucide.txt`.

An installed POSIX binary with its executable bit preserved can render from read-only site-packages.
Rendering does not require permission changes in that installation.
If another installer removes the executable bit, reinstall the official wheel with executable permissions.
The permission-repair fallback needs permission to change the binary's mode.

Each Python render call starts a subprocess. The measured benchmark post took approximately 137 ms through the Python API.
For frequent live edits, use the persistent Go workbench instead of starting a subprocess for every request.
See [integration benchmarks](/docs/guides/renderer-integration-benchmarks/) for timing boundaries and reproduction commands.
