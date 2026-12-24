---
title: "Diagrams: Mermaid, Excalidraw, and roads"
description: "An example post that explains a docs publishing pipeline with a Mermaid flowchart and sequence diagram, a hand-drawn Excalidraw scene, and three road styles."
date: 2026-12-24
published: true
slug: /docs/examples/diagrams/
tags:
  - documentation
  - examples
  - diagrams
  - mermaid
---

This is an example post about how a docs change gets published. It uses three
kinds of diagram, each for the job it is best at:

- **Mermaid** when the exact graph matters: who calls whom, in what order.
- **Excalidraw** for a friendly, hand-drawn overview.
- **Roads** when the reader walks through steps or history and each step is a
  link.

Guides: [Mermaid](/docs/guides/native-mermaid-svg/),
[Excalidraw](/docs/guides/excalidraw-editor/),
[Roads](/docs/guides/roads/).

## The pipeline at a glance

Excalidraw scenes are drawn in the editor and saved as JSON in an
`excalidraw` fence. The build publishes them as static SVG.

```excalidraw
{"_markata":{"excalidraw_svg":{"format":"markata-excalidraw-svg-v1","source_sha256":"ca42b35e35a22313b9437013b569517a34e3d3cf11d8474dbc1ab151d898d025","renderer_version":"excalidraw-0.18.1-static-svg-v2:925408d669d524630dd2f4e9f63c507cbb49d66ae8786b119deec7b3f2260ab0","theme":"dark","options":"padding=20;fonts=inline-local-woff2;svg=1","encoding":"gzip+base64","svg_sha256":"eaa6bc79591e2e86b32e1cafafa4c5510719b97c979fbfacdc4a83919dd408f9","svg":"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"}},"appState":{"viewBackgroundColor":"#ffffff","gridSize":null},"elements":[{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"md","type":"rectangle","x":0,"y":40,"width":170,"height":90,"backgroundColor":"#ffec99","fillStyle":"hachure","strokeColor":"#1e1e1e","seed":107,"boundElements":[{"id":"md-label","type":"text"}],"roundness":{"type":3}},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"md-label","type":"text","x":46.5,"y":72.5,"width":77.0,"height":25.0,"text":"post.md","originalText":"post.md","fontSize":20,"fontFamily":5,"textAlign":"center","verticalAlign":"middle","baseline":18,"lineHeight":1.25,"containerId":"md","autoResize":false,"backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":114},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"build","type":"rectangle","x":250,"y":40,"width":190,"height":90,"backgroundColor":"#a5d8ff","fillStyle":"hachure","strokeColor":"#1e1e1e","seed":121,"boundElements":[{"id":"build-label","type":"text"}],"roundness":{"type":3}},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"build-label","type":"text","x":273.5,"y":72.5,"width":143.0,"height":25.0,"text":"markata build","originalText":"markata build","fontSize":20,"fontFamily":5,"textAlign":"center","verticalAlign":"middle","baseline":18,"lineHeight":1.25,"containerId":"build","autoResize":false,"backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":128},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"html","type":"rectangle","x":520,"y":40,"width":170,"height":90,"backgroundColor":"#b2f2bb","fillStyle":"hachure","strokeColor":"#1e1e1e","seed":135,"boundElements":[{"id":"html-label","type":"text"}],"roundness":{"type":3}},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"html-label","type":"text","x":572.0,"y":60.0,"width":66.0,"height":50.0,"text":"static\nHTML","originalText":"static\nHTML","fontSize":20,"fontFamily":5,"textAlign":"center","verticalAlign":"middle","baseline":18,"lineHeight":1.25,"containerId":"html","autoResize":false,"backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":142},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"cdn","type":"ellipse","x":520,"y":220,"width":170,"height":90,"backgroundColor":"#d0bfff","fillStyle":"hachure","strokeColor":"#1e1e1e","seed":149,"boundElements":[{"id":"cdn-label","type":"text"}]},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"cdn-label","type":"text","x":561.0,"y":252.5,"width":88.0,"height":25.0,"text":"CDN edge","originalText":"CDN edge","fontSize":20,"fontFamily":5,"textAlign":"center","verticalAlign":"middle","baseline":18,"lineHeight":1.25,"containerId":"cdn","autoResize":false,"backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":156},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"reader","type":"rectangle","x":250,"y":220,"width":190,"height":90,"backgroundColor":"#ffc9c9","fillStyle":"hachure","strokeColor":"#1e1e1e","seed":163,"boundElements":[{"id":"reader-label","type":"text"}],"roundness":{"type":3}},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"reader-label","type":"text","x":312.0,"y":252.5,"width":66.0,"height":25.0,"text":"reader","originalText":"reader","fontSize":20,"fontFamily":5,"textAlign":"center","verticalAlign":"middle","baseline":18,"lineHeight":1.25,"containerId":"reader","autoResize":false,"backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":170},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"a1","type":"arrow","x":175,"y":85,"width":70,"height":0,"points":[[0,0],[70,0]],"startArrowhead":null,"endArrowhead":"arrow","backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":177},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"a2","type":"arrow","x":445,"y":85,"width":70,"height":0,"points":[[0,0],[70,0]],"startArrowhead":null,"endArrowhead":"arrow","backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":184},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"a3","type":"arrow","x":605,"y":135,"width":0,"height":80,"points":[[0,0],[0,80]],"startArrowhead":null,"endArrowhead":"arrow","backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":191},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"a4","type":"arrow","x":515,"y":265,"width":70,"height":0,"points":[[0,0],[-70,0]],"startArrowhead":null,"endArrowhead":"arrow","backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":198},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"dashed","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"a5","type":"arrow","x":340,"y":215,"width":200,"height":80,"points":[[0,0],[-200,-80]],"startArrowhead":null,"endArrowhead":"arrow","backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":205},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"t1","type":"text","x":60,"y":175,"width":79.2,"height":20.0,"text":"next edit","originalText":"next edit","fontSize":16,"fontFamily":5,"textAlign":"left","verticalAlign":"top","baseline":14,"lineHeight":1.25,"containerId":null,"autoResize":true,"backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1971c2","seed":212},{"angle":0,"groupIds":[],"isDeleted":false,"locked":false,"opacity":100,"roughness":1,"strokeStyle":"solid","strokeWidth":2,"updated":1,"version":1,"versionNonce":11,"id":"cap","type":"text","x":0,"y":0,"width":386.1,"height":22.5,"text":"From Markdown to a reader, in one build","originalText":"From Markdown to a reader, in one build","fontSize":18,"fontFamily":5,"textAlign":"left","verticalAlign":"top","baseline":14,"lineHeight":1.25,"containerId":null,"autoResize":true,"backgroundColor":"transparent","fillStyle":"solid","strokeColor":"#1e1e1e","seed":219}],"files":{},"source":"https://excalidraw.com","type":"excalidraw","version":2}
```

??? example "Markdown source"

    The editor writes the fence for you. It also stores the exported SVG in a
    `_markata` key, so the site build does not need a browser. A minimal
    scene looks like this:

    ````markdown
    ```excalidraw
    {
      "type": "excalidraw",
      "version": 2,
      "source": "https://excalidraw.com",
      "elements": [
        {"id": "md", "type": "rectangle", "x": 0, "y": 40, "width": 170, "height": 90,
         "backgroundColor": "#ffec99", "fillStyle": "hachure", "strokeColor": "#1e1e1e"}
      ],
      "appState": {"viewBackgroundColor": "#ffffff"},
      "files": {}
    }
    ```
    ````

    Draw and apply it in the [Go workbench](/docs/guides/excalidraw-editor/)
    instead of typing it by hand.

## The build, step by step

A flowchart shows the decision the build makes for every page.

```mermaid
flowchart TD
    A[post.md changed] --> B{Content hash<br/>in cache?}
    B -- yes --> C[Reuse cached HTML]
    B -- no --> D[Render Markdown]
    D --> E[Run render plugins]
    E --> F[Store in cache]
    C --> G[Write output/]
    F --> G
    G --> H[Deploy to CDN]
```

## Who talks to whom

A sequence diagram is better when the order of messages matters.

```mermaid
sequenceDiagram
    participant Author
    participant CI
    participant Markata
    participant CDN
    Author->>CI: git push
    CI->>Markata: markata build
    Markata-->>CI: output/ (static HTML)
    CI->>CDN: upload changed files
    CDN-->>Author: new page is live
```

:::: md-source {data-label="Markdown source for both Mermaid diagrams"}

````markdown
```mermaid
flowchart TD
    A[post.md changed] --> B{Content hash<br/>in cache?}
    B -- yes --> C[Reuse cached HTML]
    B -- no --> D[Render Markdown]
    D --> E[Run render plugins]
    E --> F[Store in cache]
    C --> G[Write output/]
    F --> G
    G --> H[Deploy to CDN]
```

```mermaid
sequenceDiagram
    participant Author
    participant CI
    participant Markata
    participant CDN
    Author->>CI: git push
    CI->>Markata: markata build
    Markata-->>CI: output/ (static HTML)
    CI->>CDN: upload changed files
    CDN-->>Author: new page is live
```
````

::::

## Roads: the same story as links

A road is a list of links that draws itself as the reader scrolls. Use it when
each step has its own page.

### Steps

::: road steps

- [Write](/docs/guides/authoring/) draft
- [Preview](/docs/guides/cli-output/) serve
- [Build](/docs/guides/performance/) build
- [Deploy](/docs/guides/deployment/) ship
:::

### Cycle

The release train repeats every two weeks, so a cycle fits better than a line.

::: road cycle

- [Plan](/docs/guides/roads/#cycle) week 1
- [Build](/docs/guides/roads/#cycle) week 1
- [Review](/docs/guides/roads/#cycle) week 2
- [Release](/docs/guides/roads/#cycle) week 2
:::

### Git history

The git style draws branches and merges from the text after each link.

::: road git

- [Initial docs site](/docs/quickstart/) main
- [Add examples section](/docs/examples/) docs/examples
- [Fix sidebar order](/docs/guides/) main
- [Scrollytelling example](/docs/examples/scrollytelling/) docs/examples
- [Data story example](/docs/examples/data-storytelling/) docs/examples
- [Merge examples](/docs/examples/) main <- docs/examples
:::

:::: md-source {data-label="Markdown source for the three roads"}

```markdown
::: road steps

- [Write](/docs/guides/authoring/) draft
- [Preview](/docs/guides/cli-output/) serve
- [Build](/docs/guides/performance/) build
- [Deploy](/docs/guides/deployment/) ship
:::

::: road cycle

- [Plan](/handbook/plan/) week 1
- [Build](/handbook/build/) week 1
- [Review](/handbook/review/) week 2
- [Release](/handbook/release/) week 2
:::

::: road git

- [Initial docs site](/docs/quickstart/) main
- [Add examples section](/docs/examples/) docs/examples
- [Fix sidebar order](/docs/guides/) main
- [Scrollytelling example](/docs/examples/scrollytelling/) docs/examples
- [Merge examples](/docs/examples/) main <- docs/examples
:::
```

::::

For a timeline with dates and fixed progress, see the
[data storytelling example](/docs/examples/data-storytelling/#plan-for-q1).
