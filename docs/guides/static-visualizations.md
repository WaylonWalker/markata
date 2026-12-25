---
title: "Static SVG visualization pipeline"
description: "Render Excalidraw scenes to static SVG with Markata's shared publishing pipeline."
date: 2026-10-31
published: true
tags: [documentation, rendering, performance, development]
---


Publish **finished static SVG assets** from Excalidraw scenes at build time via Markata's shared backend rendering pipeline—shipping zero visualization engines to the reader's browser.

!!! abstract "What you'll do & what you get"
    Use this guide to understand what the shared SVG foundation provides, integrate a custom backend renderer in Go, review safety and size constraints, and see what comes next.

## Jump to a Section

::: md-table

| Section | What it covers | Jump to |
|---|---|---|
| Foundation & Go API | Bounded SVG checks, hashing, intrinsic dimensions, integrating a Go backend | [What the foundation provides](#what-the-foundation-provides) · [Integrate a backend in Go](#integrate-a-backend-in-go) |
| Design & Roadmap | Why the constraints matter, upcoming backends | [Why the constraints matter](#why-the-constraints-matter) · [What comes next](#what-comes-next) |

:::

Markata's shared backend rendering pipeline publishes **finished SVG assets**,
with no visualization engine running in the reader's browser.

> **Availability:** `excalidraw` fences render to static SVG in every build,
> without a browser. D2 and Vega-Lite fences are not supported. Mermaid and
> Chart.js keep their existing syntax and behavior.

## What the foundation provides

A backend renderer produces SVG bytes from a request. The common package then
checks bounded SVG output, derives intrinsic dimensions, assigns a SHA-256-based
filename, publishes the asset and emits normal HTML for a `figure`:

```text
source + palette + font + renderer/version + options
       |
       v
backend Renderer.RenderSVG(ctx, request)
       |
       v
Pipeline (in-process cache and concurrent coalescing)
       |
       v
NewSVGAsset -> Publish(outputDir, asset)
       |
       v
<figure><img src="/assets/visualizations/<sha256>.svg"
             width="960" height="540" alt="..."></figure>
```

The filename depends on the exact SVG bytes; renderer cache identity also
includes the renderer version, theme content hash, and effective options.
Repeated assets can be reused by the browser or a CDN.

## Integrate a backend in Go

An adapter implements this interface (shown here for reference, not as a
working D2 integration):

```go
type Renderer interface {
    ID() string
    Version() string
    RenderSVG(context.Context, visualizations.Request) ([]byte, error)
}
```

Use `visualizations.Pipeline.Compile(ctx, backend, request)` for a rendered
`Asset`. `visualizations.Publish(outputDir, asset)` writes a final static
asset; `visualizations.FigureHTML(asset, alt, caption, aboveFold)` returns
escaped markup with an explicit image width and height. A site hosted at a path
prefix can use `FigureHTMLWithBasePath` to project the asset URL below that
prefix. Markata derives the prefix from the path in the configured site URL.

The request must include all layout-affecting inputs, especially theme and
font contents. Renderers must obey context cancellation and return actionable
errors for unsupported syntax, oversized SVG output, or unavailable layout
dependencies.

```bash
go test ./pkg/visualizations/...
go test -race ./pkg/visualizations/...
go vet ./pkg/visualizations/...
```

## Why the constraints matter

- **No layout shift from unknown image dimensions:** the figure includes
  intrinsic `width` and `height`. Responsive site CSS still has to preserve
  the intended image aspect ratio.
- **No visualization JavaScript on the published page:** the output is a
  normal external SVG image, not a browser chart/canvas library.
- **Smaller repeat views:** a fingerprinted path enables stable cache
  identities, but Brotli/gzip and appropriate response headers remain
  hosting responsibilities.
- **Bounded processing:** one SVG has a 4 MiB uncompressed size limit, and
  the in-process cache holds up to 128 assets or 32 MiB.
- **Clear trust boundary:** the XML checks reject many active/remote
  constructs but are not a complete SVG sanitizer, and do **not** guarantee
  a fully offline page. Author-supplied images and linked resources still
  need a separate output audit.

The current restrictions also reject some legitimate SVG features such
as hyperlinks, embedded images, animation, and `foreignObject`. The native
Excalidraw renderer is the one exception for images: it may embed bounded
PNG, JPEG, GIF, or WebP data whose bytes match their type, under an explicit
validation policy. Excalidraw reports linked elements as unsupported. Large
embedded fonts and complex SVG paths can still increase network and
browser-paint cost.

Excalidraw SVGs follow the site's configured light or dark fallback mode at
build time. Standalone rendering defaults to dark when no site configuration
is supplied.

Rendering is browser-free by default. The Excalidraw `auto` mode uses a
matching SVG artifact generated by the Go workbench when the author applies a
scene. When no artifact matches, it renders the scene with Markata's native Go
renderer, a port of Excalidraw's exporter and rough.js. Select
`mode = "chromium"` explicitly, with the `markata-browser-builder` image, to
use the official exporter in a browser. Both renderers embed only font files
listed in Markata's local Excalidraw font manifest. Other external CSS
resources remain blocked by SVG validation. See the
[renderer comparison report](/docs/reports/excalidraw-renderer-comparison/)
for measured fidelity.

The native renderer accepts the values the Excalidraw editor writes. It
rejects a scene, with an error that names the element and field, when a value
is far outside that range: `roughness` above 4 or below 0, a negative
`roundness.value`, a negative or huge `fontSize` or `lineHeight`, or a
freehand pressure outside 0 to 1. A frame name longer than 4,096 characters is
shortened, with a warning. A scene that would generate more geometry than its
4 MiB SVG limit allows (for example a closed zigzag line with thousands of
points and a hachure fill) stops early with a "work budget" size error.

## What comes next

D2 is the next intended backend adapter, followed by Vega-Lite through
`vl-convert`, once each meets compatibility and performance checks. The shared
standalone renderer keeps schema v1 and returns Excalidraw SVG as a data URI;
it does not add an asset kind to the manifest.

Mermaid and Chart.js remain available alongside Excalidraw. See the
[Excalidraw guide](/docs/guides/excalidraw-editor/), [Markdown guide](/docs/guides/markdown/),
[accessible Chart.js figures](/docs/guides/markdown-chart-fallback/),
and [renderer interoperability contract](/docs/guides/python-renderer/).

For exact technical invariants, see
[`spec/spec/STATIC_VISUALIZATIONS.md`](https://github.com/WaylonWalker/markata/blob/main/spec/spec/STATIC_VISUALIZATIONS.md)
(after this PR merges).
