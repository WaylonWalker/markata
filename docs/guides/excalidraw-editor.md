---
title: "Draw in the Markata editor with Excalidraw"
description: "Create and edit Excalidraw scenes inside Markdown in the Markata workbench."
date: 2026-11-16
published: true
tags:
  - documentation
  - editor
  - diagrams
---

Create and edit **Excalidraw** diagrams directly inside the Go or FastAPI Markata workbench—saved cleanly as JSON inside an `excalidraw` Markdown code fence and published as static SVG.

!!! abstract "What you'll do & what you get"
    Use this guide to create a new Excalidraw scene from the editor, reopen and edit existing scenes, and verify live preview and static SVG site output.

## Jump to a Section

::: md-table

| Section | What it covers | Jump to |
|---|---|---|
| Workflow | Creating a drawing, editing an existing drawing, preview and static SVG output | [Create a drawing](#create-a-drawing) · [Edit a drawing](#edit-a-drawing) · [Preview and site output](#preview-and-site-output) |

:::

The Go and FastAPI workbenches can open Excalidraw inside the Markdown editor.
The drawing is saved as JSON in an `excalidraw` code fence in the current page.

## Create a drawing

1. Open a site in the Go workbench:

   ```sh
   markata editor --workspace ./my-site
   ```

2. Place the cursor where the drawing should appear.
3. Select **Drawing** above the source, or open **Command Palette** and choose
   **Insert Excalidraw drawing**.
4. Draw on the canvas. Select **Apply drawing** to add it to the Markdown.

Cancel or press Escape to close the canvas without changing the Markdown.

## Edit a drawing

Complete Excalidraw fences start with the JSON folded to keep the source editor
compact. Select **Show JSON** to inspect or edit the scene source, then select
**Hide JSON** to fold it again. You can reach both controls and **Edit drawing**
with Tab, then activate them with Enter or Space.

Select **Edit drawing** on the scene controls to open that drawing, even when
the cursor is elsewhere. You can also place the cursor inside the fence and
select **Edit drawing** above the source, or choose **Edit Excalidraw drawing**
from the command palette. Select **Apply drawing** to save the scene. The
editor keeps the opening and closing Markdown fence and updates the JSON
between them. Read-only documents cannot open a drawing for editing.

````markdown
```excalidraw
{"type":"excalidraw","version":2,"source":"https://excalidraw.com","elements":[],"appState":{"viewBackgroundColor":"#ffffff","gridSize":null},"files":{}}
```
````

The scene stays in the Markdown file. Markata does not send it to Excalidraw's
service. The editor loads its drawing code and bundled fonts from local Markata
assets. The browser can use its normal font fallback for other characters.
Font files are available offline through the local asset path used by the
Excalidraw editor.

The workbench can store documents up to 200,000 bytes. If applying a drawing
would exceed this limit, Markata keeps the source unchanged and shows an error.

## Preview and site output

The Go workbench can attach a compressed SVG export to the same scene block
when you apply it. The export is optional: Markata still applies and saves the
editable JSON if SVG export fails or does not fit inside the document limit.
Published pages use a content-addressed SVG file. They do not load the
Excalidraw editor or its JavaScript.

The SVG follows the site's configured fallback mode when Markata builds the
page. Dark mode is the default when no site configuration is available. The
editor canvas UI follows the active Markata mode. New drawings use that mode's
canvas background; existing drawings keep their saved background while open
for editing.

The default `auto` mode reuses an editor-exported SVG only when its scene,
renderer assets, fonts, theme, and export settings still match. If an artifact
is missing or stale, `auto` renders the scene with Markata's native Go
renderer. Builds never need a browser for Excalidraw. This drawing has no
editor artifact, so the docs build renders it natively:

```excalidraw
{"type":"excalidraw","version":2,"source":"markata-docs","elements":[{"id":"draft","type":"rectangle","x":0,"y":0,"width":150,"height":70,"seed":301,"strokeColor":"#1e1e1e","backgroundColor":"#a5d8ff","fillStyle":"hachure","strokeWidth":2,"roughness":1,"roundness":{"type":3},"boundElements":[{"id":"draft-label","type":"text"}]},{"id":"draft-label","type":"text","x":38,"y":22.5,"width":74,"height":25,"text":"Draft","fontSize":20,"fontFamily":5,"textAlign":"center","verticalAlign":"middle","containerId":"draft","strokeColor":"#1e1e1e"},{"id":"flow","type":"arrow","x":160,"y":35,"width":110,"height":0,"seed":302,"points":[[0,0],[110,0]],"strokeColor":"#1e1e1e","strokeWidth":2,"roughness":1,"endArrowhead":"arrow"},{"id":"site","type":"ellipse","x":280,"y":-5,"width":160,"height":80,"seed":303,"strokeColor":"#2f9e44","backgroundColor":"#b2f2bb","fillStyle":"solid","strokeWidth":2,"roughness":1,"boundElements":[{"id":"site-label","type":"text"}]},{"id":"site-label","type":"text","x":315,"y":22.5,"width":90,"height":25,"text":"Static SVG","fontSize":20,"fontFamily":5,"textAlign":"center","verticalAlign":"middle","containerId":"site","strokeColor":"#1e1e1e"}],"appState":{"viewBackgroundColor":"#ffffff"},"files":{}}
```

To always use the official Excalidraw exporter instead, explicitly select
Chromium compatibility mode in `markata-go.toml` and build with the
`markata-browser-builder` image:

```toml
[markata-go.excalidraw]
enabled = true
mode = "chromium"

[markata-go.excalidraw.chromium]
browser_path = "/usr/bin/chromium"
timeout = 30
no_sandbox = false
```

`mode = "cached"` requires a matching editor artifact and reports an error
otherwise. `mode = "native"` always uses the Go renderer, even when an
artifact exists. See the
[renderer comparison report](/docs/reports/excalidraw-renderer-comparison/)
for measured fidelity and known differences.

Set `no_sandbox = true` only when the build runs in a container that requires
it. If Chromium mode cannot find a browser, or a scene contains an unsupported
feature, the build reports an error instead of publishing a code block as if it
were a rendered drawing. Static output supports rectangles, diamonds,
ellipses, lines, arrows and arrowheads, freehand strokes, text, and frames.
`auto` and `native` modes also publish embedded PNG, JPEG, GIF, and WebP
images; other image types, links, and web embeds are rejected.

The native renderer reproduces Excalidraw's hand-drawn strokes from each
element's `seed`, so shapes match the official export. It embeds the bundled
font files that the scene's text uses, so SVGs with text are larger than
editor-exported ones.

Set `enabled = false` to keep Excalidraw fences as highlighted JSON code. The
standalone renderer returns an inline SVG data URI and does not write an asset
file.
