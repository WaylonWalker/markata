---
title: "A printable phone stand: an interactive STL model"
description: "An example maker post that embeds a small STL model with Markata's click-to-load 3D viewer, plus glossary terms with hover cards."
date: 2026-12-24
published: true
slug: /docs/examples/3d-models/
tags:
  - documentation
  - examples
  - media
  - 3d
---

This is an example post: a small phone stand to print at home. The model
below is a real STL file published with this site. Select it to load the 3D
viewer, then drag to turn it.

Guides: [STL models](/docs/guides/markdown/#dropper-hosted-stl-models) and the
[glossary plugin reference](/docs/reference/plugins/).

## The model

![Phone stand, 90 × 70 mm footprint](/assets/models/phone-stand.stl)

The viewer loads only when you select the model, so the page stays light
until then. Drag or use the arrow keys to rotate. Scroll or press **+** and
**−** to zoom, **0** for the isometric view, and **F** to frame the model.
Readers without JavaScript get a link to the file.

??? example "Markdown source"

    ```markdown
    ![Phone stand, 90 × 70 mm footprint](/assets/models/phone-stand.stl)
    ```

    The file lives at `static/assets/models/phone-stand.stl`. Anything in the
    site's `assets_dir` is published at the same path from the site root.

## Print settings

This stand prints on any FDM printer in about 50 minutes. Use PLA unless the
stand will sit in a hot car.

| Setting | Value |
| --- | --- |
| Layer height | 0.2 mm |
| Walls | 3 |
| Infill | 15% gyrid |
| Supports | none |
| Orientation | on its side, as modeled |

The profile is extruded 70 mm, so the part has no overhangs when it lies on
its side. The lip at the front is 16 mm tall: enough to hold a phone in a
thin case.

## Terms on this page

"FDM" and "PLA" above are glossary links. Hover or focus one to see its
definition. The definitions are ordinary posts with `templateKey: glossary`,
in [`docs/examples/glossary/`](/docs/examples/glossary/fdm/).

??? example "Glossary post source"

    ```markdown
    ---
    title: "FDM"
    description: "Fused deposition modeling: a 3D printer melts plastic filament and lays it down one layer at a time."
    templateKey: glossary
    aliases:
      - "fused deposition modeling"
    ---

    **FDM** (fused deposition modeling) is the most common kind of home 3D
    printing.
    ```

    Markata links the first use of each term on every page of the site.
    Pick terms that mean one thing on your site.

## Hosted models

For a model on a trusted Dropper host, use its URL. Markata then shows a
rendered preview image before the viewer loads:

```markdown
![Bracket](https://dropper.waylonwalker.com/file/bracket.stl)
```

STL is the only model format the viewer opens. Links to other formats stay
ordinary images.
