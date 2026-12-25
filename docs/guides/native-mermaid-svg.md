---
title: "Native Mermaid SVG renderer"
description: "Default browser-free Mermaid diagrams with Go, Markata palettes and warm Python rendering"
published: true
tags:
  - mermaid
  - performance
  - diagrams
---

Render **Mermaid diagrams** natively inside the Go build process as static SVGs—no Chromium, no `mmdc`, and no client-side `mermaid.js` required—with automatic Markata palette integration.

!!! abstract "What you'll do & what you get"
    Use this guide to understand the default native SVG mode vs `client`/`cli`/`chromium` modes, customize Mermaid rendering in your site config, configure the Python/FastAPI render pool, and check CI compatibility and performance.

## Jump to a Section

::: md-table

| Section | What it covers | Jump to |
|---|---|---|
| Defaults & Config | Native SVG default behavior, customizing Mermaid mode and palettes | [Native Mermaid SVG renderer (default)](#native-mermaid-svg-renderer-default) · [Customize in a site](#customize-in-a-site) |
| Pool & CI | Python/FastAPI warm pool, compatibility, performance, and CI notes | [Python/FastAPI pool](#python-fastapi-pool) · [Compatibility, performance and CI](#compatibility-performance-and-ci) |

:::

## Native Mermaid SVG renderer (default)

Markata can render Mermaid diagrams entirely inside its Go process, without
starting Chromium, launching mmdc or shipping Mermaid.js to the browser.

Native SVG is the default on native Go builds. Existing `client`, `cli` and
`chromium` modes remain available as explicit choices. WASM workers continue to
use `client` because native Go Mermaid is unavailable in their target.

The native renderer never falls back to a build-time browser. When it does
not support a diagram type, or cannot lay out a diagram, only that diagram
falls back, with a build warning that names the post and diagram type. If the
bundled Mermaid.js 10.9.5 supports the type, Mermaid renders that diagram in
the reader's browser, and the warning suggests `mode = "chromium"` for
build-time SVG. Otherwise the diagram stays a code block.

A diagram with a syntax error does not fall back: the build fails with an
error that names the post, so a broken diagram is never published. The same
applies to output the native sanitizer rejects. If a diagram uses syntax that
Mermaid.js parses but go-mermaid does not yet (for example sequence
`critical`/`option` blocks), set `mode = "client"` or `mode = "chromium"`.
The Python API, CLI `render`, and site builder select `go` by default.

Server-rendered diagrams carry `data-markata-mermaid-static`, so the client
script of a fallback diagram never redraws them, even on a feed page that
shows several posts.

## Diagram type coverage

Measured with go-mermaid v0.1.6 on small fixtures of each type
(`TestNativeMermaid_DiagramTypeCoverage`):

| Diagram type | Native `go` mode | Bundled Mermaid.js 10.9.5 (`client`, `chromium`) |
|---|---|---|
| flowchart / graph, sequence, class, state, ER, pie, mindmap, timeline, quadrant, requirement, journey | Native SVG | Supported |
| gantt, gitGraph, sankey, xychart, block | Native SVG, simplified (fewer axis, label, and section details) | Supported |
| C4 | Native SVG; the diagram title is not drawn | Supported |
| kanban, packet, radar | Native SVG | Not supported |
| architecture | Not supported: stays a code block | Not supported |
| Type keywords go-mermaid does not know (for example `info`, `classDiagram-v2`) | Falls back to client-side Mermaid | Supported |
| Syntax go-mermaid cannot parse (for example sequence `critical`/`option`) | Build error; use `mode = "client"` or `"chromium"` | Supported |

In a site build, a diagram that fails to render counts as a content error in
the build summary and names the file and line, for example
`Content error: posts/flow.md:12 mermaid.render_error: Mermaid diagram could
not be rendered: ...`. The page is still built, with the diagram source shown
as a code block, so fix the diagram or switch that site to `client` mode.

Quoted labels may contain brackets and parentheses, as in Mermaid.js:

```mermaid
flowchart LR
    A["[[markata-go.feeds]]"] --> B("render(page)")
```

## Customize in a site

```toml
[markata-go.mermaid]
enabled = true
mode = "go"
use_css_variables = true
lightbox = true

[markata-go.mermaid.go]
font_family = "sans-serif"
font_size = 16
node_spacing = 50
rank_spacing = 50
padding = 16
curved_edges = false
transparent_background = false
```

The `go` backend reads semantic palette colors from the same site palette as
the other pre-rendering backends, when `use_css_variables = true`. The SVG
contains colors resolved at **build time**. Switching dark/light themes in
the browser does **not** recolor an already generated SVG; build separately
per palette or use client-mode Mermaid for live recoloring.

Font family and size are passed to the native renderer. The generated SVG may
request any CSS font family, but this library currently estimates glyph widths
using its built-in metrics; it does not read Markata's bundled WOFF2 font faces
for exact layout. Test decorative font packs for clipped or overlapping labels
before relying on them. `sans-serif` is the conservative baseline.

## Accessible diagrams

Each rendered diagram is an image inside `<figure class="mermaid">`. Screen
readers announce it by name, so give important diagrams a title:

````markdown
```mermaid title="Build pipeline"
flowchart LR
  Write --> Build --> Deploy
```
````

The name comes from the first of these that is present:

1. `accTitle: ...` inside the diagram (use `accDescr: ...` for a longer
   description)
2. The fence `title` (`title="..."` or `{title="..."}`)
3. A Mermaid frontmatter `title:`
4. The diagram type, such as "Flowchart" or "Sequence diagram"

Without `accDescr`, Markata also adds a short description that lists the first
labels in the diagram, such as "Includes Write, Build, Deploy." Markata gives
the ids inside each SVG a per-diagram prefix, so several diagrams on one page
do not share arrow-marker ids.

## Python/FastAPI pool

```python
async with RendererPool(workers=2) as pool:
    response = await pool.render(
        "```mermaid
flowchart LR
  A[Load] --> B[Serve]
```",
        # mermaid_mode="go" is now the default
    )
    assert "<svg" in response.html
```

The one-shot `render(...)` and `render_async(...)` APIs also use the native
mode by default. Explicitly pass `mermaid_mode="client"` to use browser mode.

Native mode returns SVG immediately and does not require the Mermaid.js asset.
The existing presentation CSS still applies. No extra subprocess is created
per diagram; the warm pool's Go process renders each request.

### Upgrading an application from 0.15

In 0.15 the Python `render(...)` and `render_async(...)` APIs had no
`mermaid_mode` option and always produced browser Mermaid. Native SVG is now the
default, which changes two things an application may rely on:

- Rendered diagrams are `<svg>` elements (in site builds, inside
  `<figure class="mermaid">`), not `<pre class="mermaid">` blocks,
  so code that finds those blocks and runs `mermaid.initialize()` or
  `mermaid.run()` on them finds nothing.
- No Mermaid.js asset is listed in `result.assets`. An application that renders
  a sample diagram to obtain the Mermaid.js file, or serves it at a fixed URL,
  no longer gets it.

To keep browser Mermaid, pass `mermaid_mode="client"` to `render`,
`render_async` and `RendererPool.render`. Otherwise remove the application's
own Mermaid start-up code and serve the SVG as is. Native SVG colors are fixed
when rendered; use client mode if diagrams must follow a live theme switch.

## Compatibility, performance and CI

Native SVG supports many common Mermaid families, but not every upstream
Mermaid.js diagram type. Unsupported syntax returns an explicit error rather
than silently turning into a wrong diagram or falling back to browser work.

- Native renderer version: pinned `go-mermaid` v0.1.6.
- Basic SVG validity and syntax are checked in Go tests and a wider fixture
  comparison suite.
- Dedicated fast tests check concurrent palette isolation, unsafe input,
  native SVG protocol output, and no bundled Mermaid browser JS.
- The render-pool benchmark measures the *same* Markdown + Mermaid source
  with client and native modes through identical Python APIs.
- The concurrency-1 latency bar chart includes both real full-request medians
  and separate, clearly labeled source-to-SVG microbenchmarks.

The full cross-browser/font-pack visual comparison is not complete.

### Security

Markata never puts go-mermaid's SVG on the page as written. It removes unsafe
values from `style`, `classDef` and `linkStyle` lines, then rebuilds the SVG
from a short list of allowed SVG elements and attributes, and escapes every
value and label. Scripts, event attributes, `style` attributes and elements,
`foreignObject`, comments and remote `url(...)` references are removed.
Mermaid `click` links keep only `http`, `https`, `mailto` and relative URLs.

Versions v0.16.0 to v0.17.0 had an XSS issue here: a `style` or `classDef`
value could add HTML or script to the page. Upgrade to v0.17.1 or later. If you
cannot upgrade, set `mode = "client"` under `[markata-go.mermaid]`, or pass
`mermaid_mode="client"` in Python. The first build after the upgrade rebuilds
every page, because the build cache format changed.

Refer to [Native Mermaid research comparison](https://github.com/WaylonWalker/markata/pull/1891)
and [Native renderer integration](https://github.com/WaylonWalker/markata/pull/1893).
