---
title: "Markdown Features"
description: "Guide to supported Markdown syntax including GFM, admonitions, wikilinks, and table of contents"
date: 2024-01-15
published: true
slug: /docs/guides/markdown/
css_class: shadow bordered
tags:
  - documentation
  - markdown
  - content
---


markata-go supports standard Markdown (CommonMark), GitHub Flavored Markdown (GFM) extensions, and rich authoring additions including admonitions, wikilinks, hover cards, attribute syntax, automatic table of contents, footnotes, and image zoom.

!!! abstract "What you'll do & what you get"
    Use this complete reference to write rich Markdown with CommonMark, GFM tables/task lists, syntax-highlighted code blocks, `{.class #id}` attributes, `!!!` / `???` admonitions, `[[wikilinks]]`, hover cards, automatic TOCs, footnotes, and GLightbox image zoom.

## Quick Start

Combine standard Markdown with markata-go extensions in any `.md` file:

```markdown
## Release Notes {#releases}

Read the [[configuration|Configuration Guide]] before upgrading.

!!! tip "Fast builds"
    Run `markata-go build --fast` during local authoring.

![Architecture overview {data-zoomable}](/images/arch.png)
```

::: md-grid {data-columns="3" data-gap="lg"}

:::: md-card

### :lucide-sparkles: Lucide icons

Inline SVG icons, centered icon cards, and feature rows.

[Lucide icons guide](/docs/guides/icons/)

::::

:::: md-card

### :lucide-layout-grid: Containers & tabs

Native Markdown tabs, responsive grids, cards, stats, and diagrams.

[Native tabs](/docs/guides/markdown-containers/#native-tabs-no-web-awesome-required) · [Rich layouts](/docs/guides/markdown-containers/)

::::

:::: md-card

### :lucide-milestone: Roads & timelines

Scroll-drawn timelines and roadmaps in plain Markdown.

[Roads guide](/docs/guides/roads/)

::::

:::

## Table of Contents

Filter this table to jump to any Markdown feature:

::: md-table

| Feature | What it covers | Jump to |
|---|---|---|
| Core & GFM | Headings, lists, links, images, tables, searchable tables, task lists, autolinks | [Basic Markdown](#basic-markdown) · [Extended Markdown (GFM)](#extended-markdown-gfm) |
| Typography & Blocks | Smart quotes, definition lists, CJK line breaks, figures, blockquote attribution | [Smart Quotes](#smart-quotes-typographer) · [Definition Lists](#definition-lists) · [Figures](#figures) · [Blockquote Attribution](#blockquote-attribution) |
| Code & Attributes | Syntax highlighting, copy controls, unified diffs, terminal transcripts, display math, `{.class #id}` syntax | [Code Blocks](#code-blocks) · [Unified Diffs](#published-unified-diffs) · [Display Math](#native-display-mathematics) · [Attribute Syntax](#attribute-syntax) |
| Callouts & Links | `!!!`/`???` admonitions, `> [!NOTE]` alerts, marginal asides, `[[wikilinks]]`, hover cards | [Admonitions](#admonitions) · [Wikilinks](#wikilinks) · [Hover Cards](#hover-cards) |
| Navigation & Notes | Automatic TOC, heading anchor IDs, footnotes & inline footnotes | [Table of Contents](#table-of-contents-1) · [Heading Anchors](#heading-anchors) · [Footnotes](#footnotes) |
| Media | GLightbox zoom, per-image/post/site toggles, galleries, keyboard & touch | [Image Zoom / Lightbox](#image-zoom-lightbox) |

:::

---

video

![kickflip down the 3 stair - fingerboarding](https://dropper.waylonwalker.com/file/6f042a91-1e90-445d-b91d-8d4ee187af2c.mp4)

image

![](https://dropper.waylonwalker.com/file/1b7f257c-5193-4b74-b768-2fa4a7ccdec8.webp)

## Basic Markdown

markata-go supports all standard Markdown syntax as defined by CommonMark.

### Headings

Use `#` characters to create headings (levels 1-6):

**Input:**

```markdown
# Heading 1
## Heading 2
### Heading 3
#### Heading 4
##### Heading 5
###### Heading 6
```

**Output:**

```html
<h1>Heading 1</h1>
<h2>Heading 2</h2>
<h3>Heading 3</h3>
<h4>Heading 4</h4>
<h5>Heading 5</h5>
<h6>Heading 6</h6>
```

!!! warning "Avoid H1 in Content"

    **Don't use H1 (`#`) headings in your markdown content.** Templates automatically generate an H1 from your frontmatter `title`, so using H1 in content creates duplicate H1 tags.

    This harms:
    - **SEO** - Search engines expect one H1 per page
    - **Accessibility** - Screen readers use H1 for page identification

    **Start your content with H2 (`##`) or deeper:**

    ```markdown
    ---
    title: My Page Title  # This becomes the H1
    ---

    ## First Section       # Start with H2

    Content here...
    ```

    The linter will warn you if H1 headings are detected in content.

#### Expressive headings

Headings and frontmatter titles use ordinary semantic Markdown inline elements.
The active theme and font pack choose how strongly they are presented in H1 and
H2 headings:

```yaml
---
title: "Good themes make **good places** to ==think.=="
---
```

```markdown
## A **good theme** makes _quiet words_, `technical words`, and ==loud words== work together.

## Make a ~~perfect~~ memorable site.
```

This supports strong, emphasis, mark, code, links, superscript, subscript, and GFM strikethrough,
including nested forms such as `==**strange little ideas.**==`. These are
semantic elements rather than a separate heading syntax. Visible headings keep
their rich semantics, while browser titles, feeds, search, and social metadata
use the readable plain-text title. This behavior is intended to match
[Plaindown](https://git.waylonwalker.com/waylon/md.waylonwalker.com).

Highlighted headings keep the same markup on cold and warm builds, including
after adding an unrelated post. Cached Markdown output is reused without
adding another highlight wrapper. Upgrading from the duplicate-wrapper bug
refreshes affected pages and their dependent output automatically, without
forcing unrelated posts to rebuild. Later builds reuse the refreshed pages.
You do not need to delete caches or refetch external assets.

### Paragraphs

Paragraphs are separated by blank lines:

**Input:**

```markdown
This is the first paragraph. It can span
multiple lines in the source.

This is the second paragraph.
```

**Live example:**

This is the first paragraph. It can span
multiple lines in the source.

This is the second paragraph.

**Output:**

```html
<p>This is the first paragraph. It can span
multiple lines in the source.</p>

<p>This is the second paragraph.</p>
```

### Emphasis and Strong

**Input:**

```markdown
*Italic text* or _italic text_

**Bold text** or __bold text__

***Bold and italic*** or ___bold and italic___
```

**Live example:**

*Italic text* or _italic text_

**Bold text** or __bold text__

***Bold and italic*** or ___bold and italic___

**Output:**

```html
<p><em>Italic text</em> or <em>italic text</em></p>

<p><strong>Bold text</strong> or <strong>bold text</strong></p>

<p><strong><em>Bold and italic</em></strong> or <strong><em>bold and italic</em></strong></p>
```

### Links

**Input:**

```markdown
[Link text](https://example.com)

[Link with title](https://example.com "Example Site")

<https://example.com>

[Reference link][ref]

[ref]: https://example.com
```

**Live example:**

[Link text](https://example.com)

[Link with title](https://example.com "Example Site")

<https://example.com>

[Reference link][ref]

[ref]: https://example.com

**Output:**

```html
<p><a href="https://example.com">Link text</a></p>

<p><a href="https://example.com" title="Example Site">Link with title</a></p>

<p><a href="https://example.com">https://example.com</a></p>

<p><a href="https://example.com">Reference link</a></p>
```

### Images

**Input:**

```markdown
![Alt text](/images/photo.jpg)

![Alt text](/images/photo.jpg "Image title")

[![Clickable image](/images/photo.jpg)](https://example.com)
```

**Output:**

```html
<p><img src="/images/photo.jpg" alt="Alt text"></p>

<p><img src="/images/photo.jpg" alt="Alt text" title="Image title"></p>

<p><a href="https://example.com"><img src="/images/photo.jpg" alt="Clickable image"></a></p>
```

#### Dropper-hosted STL models

Use Markdown image syntax for an STL file hosted by a trusted Dropper domain:

```markdown
![Bracket](https://dropper.waylonwalker.com/file/bracket.stl)
```

Markata renders a WebP poster from Dropper's 3D preview API. Select the poster
to load an interactive browser viewer in the page. Drag to tumble freely
without pole locking, or use the arrow keys to rotate. The view cube snaps to
six faces and eight isometric corners. Dragging the cursor down tilts the
camera upward; dragging up tilts it downward, following CAD conventions. Choose
a navigation layout below the viewer, then expand **Help** (or press **?**) to
see its mouse chords and the active chord. Use
**Home** to restore the isometric view. The stage overlay provides **Fit**,
**Full screen**, and **Close**; press **F** to frame the model.
Scroll or press **+**/**−** to zoom; press **0** for isometric, **1** for front,
**2** for top, **3** for right, **4** for back, **5** for left, or **6** for
bottom. Dropper must allow the page origin through CORS so
the browser can fetch the model. The
site build and editor preview use the same rendering for Dropper models.

For ordinary site assets, use the published URL, for example
`![Bracket](/assets/models/bracket.stl)` for a file in
`static/assets/models/bracket.stl` (or the configured `assets_dir`). Relative
URLs such as `./bracket.stl` resolve relative to the published page. Direct
HTTP(S) model URLs also work when the remote server permits CORS. These
sources load on click without a Dropper poster or cross-origin credentials.
The file must be available at the published URL. In the Go workspace editor,
root-relative model URLs read from the configured asset directory through an
authenticated, sandbox-preserving bridge (64 MiB maximum per model).
Page-relative model URLs use the active post's known published slug; use a
root-relative URL for an unsaved draft with no known slug. Readers without
JavaScript see a link to the original model file.

##### Viewer navigation and scrolling

The viewer starts in **Auto (detect)**: drag or middle-drag orbits, right-drag
or Shift+middle-drag pans, and the wheel zooms. When it sees a trackpad, it
switches Auto to trackpad gestures: drag orbits, two-finger scroll pans, and
pinch zooms. On a phone, one finger orbits and two fingers pinch and pan. The
menu also offers **Slicer** (Prusa, Bambu, Orca), **Trackpad / Touch**,
**SolidWorks**, **Fusion**, **Onshape**, **Blender**, **Tinkercad**, and
**Web / Three.js**. The browser remembers the reader's choice. Set an author
default for one post with `model_navigation` frontmatter, or for the site with
`[markata-go.md_video] model_navigation`:

```yaml
---
title: Flip panel hanger
model_navigation: slicer
---
```

The wheel scrolls the page until the reader clicks or taps the
viewer (keyboard focus enables keys only); Ctrl+scroll zooms at any time. **Esc**, moving the pointer away for a
second, or scrolling past releases the viewer again. Shift+arrow keys pan.
A short tip may appear once per visit when the chosen layout does not match
the reader's mouse or trackpad.

Use the figure caption to name a model. When the image alt text is a file
name, such as a Dropper UUID, the viewer labels the model from the caption on
the next line:

```markdown
![b21e74c9-c4ed-45f2-878d-61d752d28863.stl](https://dropper.waylonwalker.com/file/b21e74c9-c4ed-45f2-878d-61d752d28863.stl)
wall hanger
```

Add `edges=0` to the model URL to hide feature edges, or `grid=1` to show a
10 mm grid. Restyle the viewer with the `--md-model-bg`, `--md-model-color`,
`--md-model-edge`, `--md-model-grid`, `--md-model-shadow`, and
`--md-model-aspect` CSS custom properties; the viewer re-reads them when the
theme or palette changes.

STL (`.stl`) and 3MF (`.3mf`) are the enabled model formats. Images of other
model formats, such as `.obj`, `.step`, or `.glb`, stay ordinary images until a
bundled viewer adapter supports them. The viewer downloads its Three.js files
from your own site only when a reader opens a model, so pages without models
load no 3D code, and only pages with a 3MF model load the 3MF reader.

#### 3MF models and slicer projects

3MF files use the same syntax and the same viewer:

```markdown
![Bracket](/assets/models/bracket.3mf)
![Project](https://dropper.waylonwalker.com/file/project.3mf)
```

- **Colours:** parts with 3MF base materials, colour groups, or per-triangle
  colours show those colours. Uncoloured parts use `--md-model-color`.
- **Assemblies:** every object and build item appears with its own transform.
  Bambu Studio and OrcaSlicer projects (which keep objects in
  `3D/Objects/*.model`) work as saved.
- **Poster:** for a 3MF in your `assets_dir`, the build uses the file's
  embedded thumbnail (`Metadata/thumbnail.png`, or Bambu's
  `Metadata/plate_1.png`) as the poster and publishes it under
  `/assets/model-posters/`. Without a thumbnail the alt text shows instead.
- **Sliced files:** a sliced print job (`.gcode.3mf`, or a 3MF that contains
  plate G-code) is not a model. It stays an ordinary image or link.

### Unordered Lists

**Input:**

```markdown
- Item one
- Item two
  - Nested item
  - Another nested item
- Item three

* Also works with asterisks
* Like this
```

**Live example:**

- Item one
- Item two
  - Nested item
  - Another nested item
- Item three

* Also works with asterisks
* Like this

**Output:**

```html
<ul>
  <li>Item one</li>
  <li>Item two
    <ul>
      <li>Nested item</li>
      <li>Another nested item</li>
    </ul>
  </li>
  <li>Item three</li>
</ul>
```

### Ordered Lists

**Input:**

```markdown
1. First item
2. Second item
   1. Nested numbered item
   2. Another nested item
3. Third item

1. Numbers don't have to be sequential
1. Markdown will number them correctly
1. This becomes 3
```

**Live example:**

1. First item
2. Second item
   1. Nested numbered item
   2. Another nested item
3. Third item

1. Numbers don't have to be sequential
1. Markdown will number them correctly
1. This becomes 3

**Output:**

```html
<ol>
  <li>First item</li>
  <li>Second item
    <ol>
      <li>Nested numbered item</li>
      <li>Another nested item</li>
    </ol>
  </li>
  <li>Third item</li>
</ol>
```

### Blockquotes

**Input:**

```markdown
> This is a blockquote.
> It can span multiple lines.

> Blockquotes can be nested.
>
> > Like this inner quote.

> Blockquotes can contain **other** *Markdown* elements.
>
> - Including lists
> - Like this
```

**Live examples:**

> This is a blockquote.
> It can span multiple lines.

> Blockquotes can be nested.
>
> > Like this inner quote.

> Blockquotes can contain **other** *Markdown* elements.
>
> - Including lists
> - Like this

**Output:**

```html
<blockquote>
  <p>This is a blockquote.
  It can span multiple lines.</p>
</blockquote>

<blockquote>
  <p>Blockquotes can be nested.</p>
  <blockquote>
    <p>Like this inner quote.</p>
  </blockquote>
</blockquote>
```

### Inline Code

**Input:**

```markdown
Use `backticks` for inline code.

Use `` `backticks` `` to show literal backticks.

The `fmt.Println()` function prints to stdout.
```

**Live example:**

Use `backticks` for inline code.

Use `` `backticks` `` to show literal backticks.

The `fmt.Println()` function prints to stdout.

**Output:**

```html
<p>Use <code>backticks</code> for inline code.</p>

<p>Use <code>`backticks`</code> to show literal backticks.</p>

<p>The <code>fmt.Println()</code> function prints to stdout.</p>
```

### Horizontal Rules

**Input:**

```markdown
Content above

---

Content below

***

Also works with asterisks

___

And underscores
```

**Live example:**

Content above

---

Content below

***

Also works with asterisks

___

And underscores

**Output:**

```html
<p>Content above</p>
<hr>
<p>Content below</p>
<hr>
<p>Also works with asterisks</p>
<hr>
<p>And underscores</p>
```

---

## Extended Markdown (GFM)

markata-go supports GitHub Flavored Markdown extensions.

### Tables

Tables use pipes (`|`) and hyphens (`-`) to define structure. Use colons (`:`) for alignment.

Tables with a header row are sortable in rendered posts. Activate a column by
selecting its header; select it again to reverse the order. Text sorts naturally,
numeric values sort numerically, and empty cells stay at the end. The sorting
controls are keyboard accessible. The small sorting script is loaded only on
pages that contain a header table.

On pages without a sidebar, tables grow wider than the text column, up to
1200px or the window width. On wide screens with a docs sidebar or table of
contents, tables stay inside the text column so they never cover the
navigation. There, headers wrap between words. A table that still does not
fit scrolls sideways inside the column, not the whole page.

**Input:**

```markdown
| Feature      | Status      | Notes                    |
|--------------|:-----------:|-------------------------:|
| Tables       | Supported   | Left-aligned by default  |
| Alignment    | Supported   | Center with `:`          |
| Right align  | Supported   | Colon on right           |
```

**Live example:**

| Feature      | Status      | Notes                    |
|--------------|:-----------:|-------------------------:|
| Tables       | Supported   | Left-aligned by default  |
| Alignment    | Supported   | Center with `:`          |
| Right align  | Supported   | Colon on right           |

**Output:**

```html
<table>
  <thead>
    <tr>
      <th>Feature</th>
      <th style="text-align: center">Status</th>
      <th style="text-align: right">Notes</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td>Tables</td>
      <td style="text-align: center">Supported</td>
      <td style="text-align: right">Left-aligned by default</td>
    </tr>
    <tr>
      <td>Alignment</td>
      <td style="text-align: center">Supported</td>
      <td style="text-align: right">Center with <code>:</code></td>
    </tr>
    <tr>
      <td>Right align</td>
      <td style="text-align: center">Supported</td>
      <td style="text-align: right">Colon on right</td>
    </tr>
  </tbody>
</table>
```

**Alignment reference:**

| Syntax | Alignment |
|--------|-----------|
| `\|---\|` | Left (default) |
| `\|:---\|` | Left (explicit) |
| `\|:---:\|` | Center |
| `\|---:\|` | Right |

#### Searchable tables

Wrap one regular Markdown table in `md-table` to add a search field,
column selector, clear button, and visible row count. Search is case-insensitive
substring matching within cells, optionally limited to a column. Existing sorting
works on all rows and does not clear the search. With no JavaScript all rows remain
visible, and printing includes all rows. Use one direct table per container;
merged cells and multiple tables are not supported by the enhancement.
Sites with custom CSS purge attribute allowlists should retain
`data-markata-table-search` and `data-markata-search-hidden`.
This is local reader-side state, not a change to the article or live data.

````markdown
::: md-table

| Service | Latency | Status |
| --- | ---: | --- |
| API | 24 ms | Passing |
| Database | 12 ms | Passing |
| Worker | 250 ms | Failing |

:::
````

### Strikethrough

**Input:**

```markdown
~~This text is struck through~~

Use strikethrough for ~~old information~~ corrections.
```

**Live example:**

~~This text is struck through~~

Use strikethrough for ~~old information~~ corrections.

**Output:**

```html
<p><del>This text is struck through</del></p>

<p>Use strikethrough for <del>old information</del> corrections.</p>
```

### Task Lists

**Input:**

```markdown
- [x] Completed task
- [x] Another completed task
- [ ] Incomplete task
- [ ] Another incomplete task
  - [x] Nested completed
  - [ ] Nested incomplete
```

**Live example:**

- [x] Completed task
- [x] Another completed task
- [ ] Incomplete task
- [ ] Another incomplete task
  - [x] Nested completed
  - [ ] Nested incomplete

**Output:**

```html
<ul class="task-list">
  <li class="task-list-item">
    <input type="checkbox" checked disabled> Completed task
  </li>
  <li class="task-list-item">
    <input type="checkbox" checked disabled> Another completed task
  </li>
  <li class="task-list-item">
    <input type="checkbox" disabled> Incomplete task
  </li>
  <li class="task-list-item">
    <input type="checkbox" disabled> Another incomplete task
    <ul class="task-list">
      <li class="task-list-item">
        <input type="checkbox" checked disabled> Nested completed
      </li>
      <li class="task-list-item">
        <input type="checkbox" disabled> Nested incomplete
      </li>
    </ul>
  </li>
</ul>
```

### Autolinks

URLs and email addresses are automatically converted to links:

**Input:**

```markdown
Visit https://example.com for more info.

Contact us at support@example.com.

www.example.com also works.
```

**Live example:**

Visit https://example.com for more info.

Contact us at support@example.com.

www.example.com also works.

**Output:**

```html
<p>Visit <a href="https://example.com">https://example.com</a> for more info.</p>

<p>Contact us at <a href="mailto:support@example.com">support@example.com</a>.</p>

<p><a href="http://www.example.com">www.example.com</a> also works.</p>
```

---

## Smart Quotes (Typographer)

markata-go automatically converts straight quotes and punctuation to their typographic (curly) equivalents:

| Input | Output | Description |
|-------|--------|-------------|
| `"Hello"` | `"Hello"` | Double curly quotes |
| `'Hello'` | `'Hello'` | Single curly quotes |
| `It's` | `It's` | Apostrophe |
| `9--5` | `9–5` | En dash |
| `hello---world` | `hello—world` | Em dash |
| `wait...` | `wait…` | Ellipsis |

**Live example:**

"This sentence uses smart quotes." It's automatic—you don't need to do anything special. Just write normally and markata-go handles the conversion.

Use en dashes for ranges like 9–5, and em dashes for breaks in thought—like this. Ellipses work too…

**Disabling:**

To disable smart quotes (use straight quotes instead):

<!-- config-check: skip (markdown.extensions table does not load yet, #2442) -->
```toml
[markata-go.markdown.extensions]
typographer = false
```

---

## Definition Lists

Create definition lists (glossary-style terms and definitions) using PHP Markdown Extra syntax:

**Input:**

```markdown
Term 1
:   Definition of the first term.

Term 2
:   First definition of the second term.
:   Second definition of the second term.
```

**Live example:**

HTML
:   HyperText Markup Language - the standard markup language for documents designed to be displayed in a web browser.

CSS
:   Cascading Style Sheets - a style sheet language used for describing the presentation of a document.
:   Can also refer to Content Scramble System (in different contexts).

**Output:**

```html
<dl>
  <dt>Term 1</dt>
  <dd>Definition of the first term.</dd>

  <dt>Term 2</dt>
  <dd>First definition of the second term.</dd>
  <dd>Second definition of the second term.</dd>
</dl>
```

**Use cases:**
- Glossaries and terminology lists
- FAQ sections (question as term, answer as definition)
- Key-value documentation
- API parameter descriptions

**Disabling:**

<!-- config-check: skip (markdown.extensions table does not load yet, #2442) -->
```toml
[markata-go.markdown.extensions]
definition_list = false
```

---

## Footnotes

Add footnotes to your content using PHP Markdown Extra syntax:

**Input:**

```markdown
Here's a sentence that needs a citation.[^1]

[^1]: This is the footnote content that appears at the bottom of the document.
```

**Live example:**

markata-go supports footnotes for academic writing and citations.[^footnote-demo]

[^footnote-demo]: Footnotes are automatically collected and placed at the end of the document with backlinks for easy navigation.

**Output:**

```html
<p>Here's a sentence that needs a citation.<sup><a href="#fn:1">1</a></sup></p>

<!-- Later in the document -->
<section class="footnotes">
  <ol>
    <li id="fn:1">
      <p>This is the footnote content. <a href="#fnref:1">↩</a></p>
    </li>
  </ol>
</section>
```

**Multiple footnotes:**

```markdown
First citation.[^1] Second citation.[^2] Reuse first.[^1]

[^1]: First footnote content.
[^2]: Second footnote content.
```

**Best practices:**
- Keep footnotes brief and focused
- Use descriptive reference labels (e.g., `[^smith-2020]` instead of `[^1]`) for maintainability
- Place all footnote definitions at the end of your document

**Disabling:**

<!-- config-check: skip (markdown.extensions table does not load yet, #2442) -->
```toml
[markata-go.markdown.extensions]
footnote = false
```

---

## CJK Line Breaks

Enable proper line breaking for Chinese, Japanese, and Korean (CJK) text. Without this extension, CJK characters may wrap awkwardly in the middle of words.

**Input:**

```markdown
これはテストです。これはテストです。
这是一段中文测试文本。
```

**Output:**

```html
<p>これはテストです。<br>これはテストです。</p>
<p>这是一段中文测试文本。</p>
```

**Configuration:**

<!-- config-check: skip (markdown.extensions table does not load yet, #2442) -->
```toml
[markata-go.markdown.extensions]
cjk = true  # default: true
```

---

## Figures

Automatically convert images with following paragraphs into HTML `<figure>` elements with `<figcaption>`. A single-paragraph blockquote immediately after an image is also treated as caption content, which is useful when the caption should read as quoted text.

**Input:**

```markdown
![Alt text](image.jpg)
This is the caption for the figure.
```

```markdown
![Alt text](image.jpg)
> This quoted line also becomes the figure caption.
```

**Output:**

```html
<figure>
  <img src="image.jpg" alt="Alt text">
  <figcaption>This is the caption for the figure.</figcaption>
</figure>
```

**Use cases:**
- Image galleries with captions
- Charts and diagrams with descriptions
- Photos with credits or descriptions

**Configuration:**

<!-- config-check: skip (markdown.extensions table does not load yet, #2442) -->
```toml
[markata-go.markdown.extensions]
figure = true  # default: true
```

---

## Blockquote Attribution

Automatically convert blockquotes followed by attribution text into HTML `<figure class="quote">` elements with `<figcaption>`. The attribution text must directly follow the blockquote with no blank line between them.

**Input:**

```markdown
> Design is not just what it looks like and feels like.
> Design is how it works.
Steve Jobs
```

```markdown
> The only way to do great work is to love what you do.
@stevejobs
```

```markdown
> Stay hungry, stay foolish.
[[Steve Jobs]]
```

```markdown
> Innovation distinguishes between a leader and a follower.
[Steve Jobs](/authors/steve-jobs)
```

**Output:**

```html
<figure class="quote">
  <blockquote>
    <p>Design is not just what it looks like and feels like.
       Design is how it works.</p>
  </blockquote>
  <figcaption>&mdash; Steve Jobs</figcaption>
</figure>
```

**Use cases:**
- Quotations with named attributions
- Pull quotes with sources
- Testimonials with author credits
- Blockquotes with citation links

---

## Heading Anchors

Add clickable permalink anchors to all headings for easy deep-linking.

**Input:**

```markdown
## My Heading
```

**Output:**

```html
<h2 id="my-heading">My Heading <a class="anchor" href="#my-heading">¶</a></h2>
```

The anchor appears on hover and uses your theme's color scheme.

Heading IDs are generated from the heading's **visible text**, so link
destinations, emphasis markers and inline code never leak into the slug:

```markdown
## Recent [TIL](/til/)        → id="recent-til"
## Use `git stash`            → id="use-git-stash"
```

Explicit IDs (`## Title {#custom-id}`) are always kept as written. Headings
that belong to embedded cards (for example from `render_feed`) are left alone.

**Use cases:**
- Documentation sites needing deep links
- Easy sharing of specific sections
- Table of contents linking

**Configuration:**

<!-- config-check: skip (markdown.extensions table does not load yet, #2442) -->
```toml
[markata-go.markdown.extensions]
anchor = false  # default: false (use heading_anchors plugin instead)
```

---

## Code Blocks

### Code copy controls (progressive enhancement)

On pages containing code blocks, the default theme can add a compact **Copy**
button, a language label, and an optional filename. The controls reuse the
palette-aware Chroma styling and don't require another highlighter. Mermaid,
Chart.js, and CSV fences keep their plugin-specific rendering.

Add a title after the language to show a filename or terminal label:

````markdown
```bash title="Terminal"
markata build
```

```go title="main.go"
package main
```
````

The title is optional. Shell fences use **Terminal** by default. The code stays
readable without JavaScript; the copy control appears when the enhancement
script loads. If clipboard access is unavailable, the control selects the code
so readers can copy it manually.

Fenced code blocks support syntax highlighting for many languages.

### Basic Code Block

**Input:**

````markdown
```
Plain code block without language
No syntax highlighting applied
```
````

**Output:**

```html
<pre><code>Plain code block without language
No syntax highlighting applied
</code></pre>
```

### Published unified diffs

Use a normal `diff` code fence for a patch. Wrap a single-file unified patch
in `md-diff` to show a static addition/deletion summary, calculated from
validated hunk lengths. File headers are not counted. The original patch
remains available through the usual code copy controls. Malformed or
unsupported patches remain visible without a misleading summary. This
component never applies patches or reads a Git repository.

Blank lines inside a hunk count as unchanged context, as with `git apply`, so
a patch survives an editor that strips trailing spaces. CRLF line endings are
accepted. A patch gets no summary when it is longer than 10,000 lines, covers
more than one file, or carries rename, copy or mode headers such as
`rename from`, `similarity index` or `old mode`; it still renders as a normal
diff.

~~~~markdown
::: md-diff

```diff title="deployment.yaml"
@@ -1,2 +1,3 @@
 spec:
-  replicas: 1
+  replicas: 3
+  minReadySeconds: 10
```

:::
~~~~

### Recorded terminal transcripts

Wrap separate command and output fences in `md-terminal` for an authored
execution report with a compact header. The optional `data-label` names the
step; `data-exit-code` accepts decimal integers from 0 to 255 and
`data-duration-ms` accepts decimal milliseconds from 0 to 4294967295.
Missing or invalid values are omitted, not replaced with zero.
The renderer does not execute, verify or replay the command. Include only
actual recorded metadata; strip terminal control sequences and secrets from
the pasted output before publishing. Normal code-copy controls remain separate
for each fence; existing collapsible admonitions can group longer logs.

~~~~markdown
::: md-terminal {data-label="Unit tests" data-exit-code="1" data-duration-ms="1234"}

```bash title="Command"
go test ./...
```

```text title="Output"
FAIL  example/pkg
exit status 1
```

:::
~~~~

### Native display mathematics

Use a `math` fence for a display equation written in the supported LaTeX math subset. Markata converts it to native MathML during Markdown rendering, with no math JavaScript or external service. The subset includes fractions, roots, scripts, matrices, `cases`, `align`, `aligned`, `split`, `alignat`, `array` rules, `\boxed`, `\overline`, `\cancel`, negative spaces such as `\!`, and `\color`/`\textcolor` with standard xcolor names. Ordinary dollar amounts, inline code and other code languages are unchanged. Inline delimiters and equation references are not yet supported.

Unsupported commands, oversized formulas (over 4096 bytes of source) and invalid input stay visible as an escaped code block. The build prints one warning for each such fence, naming the post and the reason, for example `[math] warning: posts/calculus.md: math fence shown as source (unsupported or invalid LaTeX: unknown-command)`. Readers can focus a wide equation with the keyboard and scroll it sideways.

Existing posts that already contained `math` fences keep their cached plain code block until the post is edited or the build cache is cleared, because the article cache is keyed on the post's content.

~~~~markdown
```math
\frac{-b\pm\sqrt{b^2-4ac}}{2a}
```
~~~~

### Syntax Highlighting

Specify the language after the opening fence for syntax highlighting:

**Input:**

````markdown
```go
package main

import "fmt"

func main() {
    fmt.Println("Hello, World!")
}
```
````

**Output:**

```html
<pre><code class="language-go">package main

import "fmt"

func main() {
    fmt.Println("Hello, World!")
}
</code></pre>
```

With syntax highlighting enabled, the output includes highlight spans:

```html
<pre><code class="language-go hljs">
<span class="hljs-keyword">package</span> main

<span class="hljs-keyword">import</span> <span class="hljs-string">"fmt"</span>

<span class="hljs-function"><span class="hljs-keyword">func</span> <span class="hljs-title">main</span><span class="hljs-params">()</span></span> {
    fmt.<span class="hljs-title function_">Println</span>(<span class="hljs-string">"Hello, World!"</span>)
}
</code></pre>
```

### Supported Languages

markata-go supports syntax highlighting for many languages including:

| Category | Languages |
|----------|-----------|
| **Web** | html, css, javascript, typescript, jsx, tsx, json, xml |
| **Backend** | go, python, ruby, java, c, cpp, rust, php |
| **Shell** | bash, sh, zsh, powershell, shell |
| **Data** | yaml, toml, ini, sql |
| **Markup** | markdown, latex, tex |
| **Config** | dockerfile, nginx, apache |
| **Other** | diff, plaintext, text |

### Configuration

Configure syntax highlighting in `markata-go.toml`:

```toml
[markata-go.markdown.highlight]
enabled = true
theme = "github-dark"    # Chroma theme (optional)
line_numbers = false     # Line numbers (if supported)
```

#### Automatic Theme from Palette

By default, syntax highlighting is **driven by your site's palette code colors**. This ensures code blocks match your site's overall look even when there is no exact Chroma theme match:

```toml
[markata-go.theme]
palette = "catppuccin-mocha"
```

The palette's `code-*` component roles control the generated CSS variables used by Chroma token classes:

- `code-bg`
- `code-text`
- `code-comment`
- `code-keyword`
- `code-string`
- `code-number`
- `code-function`
- `code-type`
- `code-operator`

If you want a specific Chroma theme instead of palette-native colors, set `markdown.highlight.theme` explicitly.

#### Explicit Override

To use a different code theme than your palette suggests:

```toml
[markata-go.theme]
palette = "catppuccin-mocha"

[markata-go.markdown.highlight]
theme = "dracula"  # Override: use Dracula instead of Catppuccin
```

#### Available Themes

Popular themes include:

| Theme | Description |
|-------|-------------|
| `github` / `github-dark` | Clean, neutral (default) |
| `monokai` | Classic dark theme |
| `dracula` | Vibrant dark theme |
| `nord` | Arctic, blue-tinted |
| `catppuccin-mocha` | Soothing pastel (dark) |
| `catppuccin-latte` | Soothing pastel (light) |
| `rose-pine` | Soho vibes |
| `gruvbox` / `gruvbox-light` | Retro groove |
| `tokyonight-night` | Tokyo city lights |
| `solarized-dark` / `solarized-light` | Scientifically designed |

See the [Chroma Style Gallery](https://xyproto.github.io/splash/docs/) for all available themes.

### Language Aliases

Common aliases are supported:

| Alias | Language |
|-------|----------|
| `js` | javascript |
| `ts` | typescript |
| `py` | python |
| `rb` | ruby |
| `sh` | bash |
| `yml` | yaml |
| `md` | markdown |

---

## Attribute Syntax

markata-go supports adding CSS classes, IDs, and other attributes to elements using the brace syntax `{...}`. This works for block-level elements (headings, paragraphs, blockquotes, lists, tables) and inline elements (images, links, emphasis, code, strikethrough).

### Adding Classes to Images

The most common use case is adding CSS classes to images for styling:

**Input:**

```markdown
![Beautiful sunset](sunset.webp){.more-cinematic}

![Product photo](product.jpg){.shadow .rounded}
```

**Output:**

```html
<img src="sunset.webp" alt="Beautiful sunset" class="more-cinematic">
<img src="product.jpg" alt="Product photo" class="shadow rounded">
```

### Adding IDs to Images

You can also add IDs for JavaScript targeting or anchor links:

**Input:**

```markdown
![Hero banner](hero.png){#hero-image}

![Main product](product.webp){#featured-product .highlight}
```

**Output:**

```html
<img src="hero.png" alt="Hero banner" id="hero-image">
<img src="product.webp" alt="Main product" id="featured-product" class="highlight">
```

### Styling Links

Apply classes to links for custom styling:

**Input:**

```markdown
[Read the documentation](https://example.com/docs){.button .primary}

[External link](https://github.com){.external-link}
```

**Live example:**

[Read the documentation](https://example.com/docs){.button .primary}

[External link](https://github.com){.external-link}

**Output:**

```html
<a href="https://example.com/docs" class="button primary">Read the documentation</a>
<a href="https://github.com" class="external-link">External link</a>
```

### Styling Headings

Add classes or custom IDs to headings:

**Input:**

```markdown
## Featured Section {.highlighted}

## Installation {#install}

## Important Notice {#notice .warning-header}
```

**Live example:**

## Example Heading {.example-class}

**Output:**

```html
<h2 class="highlighted" id="featured-section">Featured Section</h2>
<h2 id="install">Installation</h2>
<h2 id="notice" class="warning-header">Important Notice</h2>
```

### Styling Paragraphs and Block Elements

**Input:**

```markdown
A short paragraph
{.lead}

> A callout blockquote
{.callout}

- A list item
  {.item}

| Col |
|---|
| Cell {.cell} |
```

**Output:**

```html
<p class="lead">A short paragraph</p>
<blockquote class="callout">
  <p>A callout blockquote</p>
</blockquote>
<ul>
  <li class="item">A list item</li>
</ul>
<table>
  <tbody>
    <tr>
      <td class="cell">Cell</td>
    </tr>
  </tbody>
</table>
```

### Styling Inline Text

**Input:**

```markdown
*note*{.accent}

`code`{.inline-code}

~~deprecated~~{.deprecated}

[[hello-world]]{.wikilink-pill}
```

**Output:**

```html
<em class="accent">note</em>
<code class="inline-code">code</code>
<del class="deprecated">deprecated</del>
<a href="/hello-world/" class="wikilink wikilink-pill">Hello World</a>
```

### Syntax Reference

| Syntax | Description | Result |
|--------|-------------|--------|
| `{.classname}` | Single CSS class | `class="classname"` |
| `{.class1 .class2}` | Multiple classes | `class="class1 class2"` |
| `{#idname}` | ID attribute | `id="idname"` |
| `{#id .class}` | ID and class | `id="id" class="class"` |
| `{data-attr=value}` | Custom attribute | `data-attr="value"` |

Site builds keep every custom attribute. Standalone renders (`markata render`,
the Python renderer and the browser editor) keep only the `data-*` names that
Markata components read; see
[data attributes in standalone renders](/docs/guides/python-renderer/#data-attributes-in-standalone-renders).

When raw HTML is off (standalone rendering, `markata-go render` and Python
`markata.render()`), attribute blocks cannot set `href`, `src`, `srcset`,
`ping` or `formaction`. Markata drops those names; the rest of the block
follows the rules above. Give a link or image its URL in the Markdown itself.
Site builds allow raw HTML, so they keep these attributes.

### Common Use Cases

**Image galleries:**
```markdown
![Photo 1](photo1.jpg){.gallery-item .zoomable}
![Photo 2](photo2.jpg){.gallery-item .zoomable}
```

**Call-to-action buttons:**
```markdown
[Get Started](signup){.cta-button .large}
[Learn More](docs){.text-link .subtle}
```

**Responsive images:**
```markdown
![Hero image](hero.webp){.full-width .lazy-load}
```

**Navigation links:**
```markdown
[Home](/){.nav-link .active}
[About](/about){.nav-link}
```

### CSS Examples

Here are some CSS rules you might use with attribute-styled elements:

```css
/* Cinematic image style */
.more-cinematic {
  filter: contrast(1.1) saturate(1.2);
  border-radius: 8px;
}

/* Shadow and border */
.shadow {
  box-shadow: 0 4px 6px rgba(0, 0, 0, 0.1);
}

.bordered {
  border: 2px solid var(--border-color);
}

/* Button-style links */
.button {
  display: inline-block;
  padding: 0.5em 1em;
  background: var(--primary-color);
  color: white;
  text-decoration: none;
  border-radius: 4px;
}

.button.primary {
  background: var(--accent-color);
}

/* External link indicator */
.external-link::after {
  content: " ↗";
  font-size: 0.8em;
}
```

---

## Admonitions

Admonitions (also called callouts) are visually distinct blocks for notes, warnings, tips, and other highlighted content.

### Basic Syntax

Use `!!!` followed by the type and optional title:

**Input:**

```markdown
!!! note "Optional Title"
    Admonition content here.
    Can span multiple lines.

    Supports **Markdown** formatting.

!!! warning
    Warning without custom title uses type as title.
```

**Live examples:**

!!! note "Optional Title"

    Admonition content here.
    Can span multiple lines.

    Supports **Markdown** formatting.

!!! warning

    Warning without custom title uses type as title.

**Output:**

```html
<div class="admonition note">
  <p class="admonition-title">Optional Title</p>
  <p>Admonition content here.
  Can span multiple lines.</p>
  <p>Supports <strong>Markdown</strong> formatting.</p>
</div>

<div class="admonition warning">
  <p class="admonition-title">Warning</p>
  <p>Warning without custom title uses type as title.</p>
</div>
```

A title is plain text when raw HTML is off (standalone rendering,
`markata-go render` and Python `markata.render()`). Characters such as `<`
and `&` show as written. Site builds allow raw HTML, so inline HTML in a title
still renders there.

### Admonition Types

| Type | Default Title | Typical Color | Use Case |
|------|---------------|---------------|----------|
| `note` | Note | Blue | Additional information |
| `info` | Info | Blue | Background context |
| `tip` | Tip | Green | Helpful suggestions |
| `hint` | Hint | Green | Subtle guidance |
| `success` | Success | Green | Positive outcomes |
| `warning` | Warning | Yellow/Orange | Potential issues |
| `caution` | Caution | Yellow/Orange | Proceed carefully |
| `danger` | Danger | Red | Critical warnings |
| `error` | Error | Red | Error conditions |
| `bug` | Bug | Red | Known issues |
| `example` | Example | Purple | Code examples |
| `quote` | Quote | Gray | Quotations |
| `abstract` | Abstract | Cyan | Summaries |
| `aside` | (none) | Gray | Sidebar/marginal notes |

### Examples of Each Type

Each example below shows the markdown syntax followed by how it renders.

**Note:**

```markdown
!!! note
    This is a general note providing additional context or information
    that might be helpful but isn't critical.
```

!!! note

    This is a general note providing additional context or information
    that might be helpful but isn't critical.

**Tip:**

```markdown
!!! tip "Pro Tip"
    Use keyboard shortcuts to speed up your workflow.
    Press `Ctrl+Shift+P` to open the command palette.
```

!!! tip "Pro Tip"

    Use keyboard shortcuts to speed up your workflow.
    Press `Ctrl+Shift+P` to open the command palette.

**Warning:**

```markdown
!!! warning "Deprecation Notice"
    This API will be removed in version 3.0.
    Please migrate to the new API before upgrading.
```

!!! warning "Deprecation Notice"

    This API will be removed in version 3.0.
    Please migrate to the new API before upgrading.

**Danger:**

```markdown
!!! danger "Data Loss Warning"
    This operation cannot be undone. Make sure you have
    a backup before proceeding.
```

!!! danger "Data Loss Warning"

    This operation cannot be undone. Make sure you have
    a backup before proceeding.

**Info:**

```markdown
!!! info
    This feature was introduced in version 2.5 and requires
    Go 1.21 or later.
```

!!! info

    This feature was introduced in version 2.5 and requires
    Go 1.21 or later.

**Example:**

```markdown
!!! example "Usage Example"
    ```go
    result := myFunction(input)
    fmt.Println(result)
    ```
```

!!! example "Usage Example"

    ```go
    result := myFunction(input)
    fmt.Println(result)
    ```

**Success:**

```markdown
!!! success "Build Complete"
    Your site has been successfully built and deployed.
```

!!! success "Build Complete"

    Your site has been successfully built and deployed.

**Bug:**

```markdown
!!! bug "Known Issue"
    There is a known issue with Safari where animations may flicker.
    A fix is planned for the next release.
```

!!! bug "Known Issue"

    There is a known issue with Safari where animations may flicker.
    A fix is planned for the next release.

**Quote:**

```markdown
!!! quote "Albert Einstein"
    Imagination is more important than knowledge. Knowledge is limited.
    Imagination encircles the world.
```

!!! quote "Albert Einstein"

    Imagination is more important than knowledge. Knowledge is limited.
    Imagination encircles the world.

**Abstract:**

```markdown
!!! abstract "Summary"
    This article covers the basics of static site generation,
    including configuration, templating, and deployment strategies.
```

!!! abstract "Summary"

    This article covers the basics of static site generation,
    including configuration, templating, and deployment strategies.

### Collapsible Admonitions

Use `???` for collapsed (closed by default) or `???+` for expanded (open by default):

**Input:**

```markdown
??? note "Click to expand"
    This content is hidden by default.
    Click the title to reveal it.

???+ tip "Expanded by default"
    This content is visible initially.
    Click to collapse.
```

**Live examples:**

??? note "Click to expand"

    This content is hidden by default.
    Click the title to reveal it.

???+ tip "Expanded by default"

    This content is visible initially.
    Click to collapse.

**Output:**

```html
<details class="admonition note">
  <summary class="admonition-title">Click to expand</summary>
  <p>This content is hidden by default.
  Click the title to reveal it.</p>
</details>

<details class="admonition tip" open>
  <summary class="admonition-title">Expanded by default</summary>
  <p>This content is visible initially.
  Click to collapse.</p>
</details>
```

### GitHub-style Alerts

You can also write admonitions with the alert syntax that GitHub and most
chat interfaces render. Markata turns them into the matching admonition, with
the same styling:

**Input:**

```markdown
> [!NOTE]
> Useful information that users should know.

> [!TIP]
> Helpful advice for doing things better.

> [!IMPORTANT]
> Key information users need to know.

> [!WARNING] Back up first
> Urgent info that needs immediate attention.

> [!CAUTION]
> Advises about risks or negative outcomes.
```

**Live examples:**

> [!NOTE]
> Useful information that users should know.

> [!WARNING] Back up first
> Urgent info that needs immediate attention.

**Output:**

```html
<div class="admonition note" data-alert="note">
  <p class="admonition-title">Note</p>
  <p>Useful information that users should know.</p>
</div>
```

Rules:

- The five types are `NOTE`, `TIP`, `IMPORTANT`, `WARNING`, and `CAUTION`.
  Upper or lower case both work.
- The marker must be the first line of the quote. The default title is the
  type name, for example `Note`.
- Text after the marker replaces the title, as in Obsidian
  (`> [!WARNING] Back up first`). GitHub ignores this text, so do not use it
  if the file must also look correct on GitHub.
- Lists, code blocks, and nested quotes inside the alert work as usual.
- Other markers such as `> [!FOO]` stay normal blockquotes.
- The `data-alert` attribute marks alerts if you want to style them apart from
  `!!!` admonitions.
- Alerts render the same way in `markata-go build`, `markata-go render`, and
  the [Python renderer](/docs/guides/python-renderer/).

Use `!!!` admonitions when you need other types, collapsible blocks, or asides.

### Nested Content in Admonitions

Admonitions can contain any Markdown content:

```markdown
!!! example "Complete Example"
    Here's a full working example:

    ```python
    def greet(name):
        return f"Hello, {name}!"

    print(greet("World"))
    ```

    **Output:**

    ```
    Hello, World!
    ```

    - Works with Python 3.6+
    - Requires no dependencies

!!! note

    A blank line after the admonition header is allowed.
    Content must still be indented.

!!! tip
    - The first body line can be a list, heading or quote too;
    - it is parsed as Markdown, never as an indented code block.
```

**Live example:**

!!! example "Complete Example"

    Here's a full working example:

    ```python
    def greet(name):
        return f"Hello, {name}!"

    print(greet("World"))
    ```

    **Output:**

    ```
    Hello, World!
    ```

    - Works with Python 3.6+
    - Requires no dependencies

### Aside (Marginal Notes)

The `aside` type creates sidebar or marginal notes:

```markdown
!!! aside
    This is a marginal note that floats to the side.

!!! aside "Definition"
    A **static site generator** converts source files into static HTML.
```

!!! aside

    This is a marginal note that floats to the side.

!!! aside "Definition"

    A **static site generator** converts source files into static HTML.

Control positioning with inline modifiers:

```markdown
!!! aside inline
    Floats to the left of content.

!!! aside inline end
    Floats to the right of content (default).
```

See [Advanced Usage](/docs/advanced-usage/#admonitions-and-callouts) for styling and customization options.

---

## Wikilinks

Wikilinks provide an easy way to link between posts using `[[slug]]` syntax.
The target is the post's slug. This site uses `slug_mode = "path"`, so its
slugs include the directory, such as `docs/getting-started`. A site with flat
slugs writes `[[getting-started]]` instead.

### Basic Syntax

**Input:**

```markdown
Check out [[docs/getting-started]] for installation instructions.

See also: [[docs/quickstart]], [[docs/advanced-usage]]
```

**Live example:**

Check out [[docs/getting-started]] for installation instructions.

See also: [[docs/quickstart]], [[docs/advanced-usage]]

**Output (when posts exist):**

```html
<p>Check out <a href="/docs/getting-started/" class="wikilink">Getting Started</a> for installation instructions.</p>

<p>See also: <a href="/docs/quickstart/" class="wikilink">Quickstart</a>, <a href="/docs/advanced-usage/" class="wikilink">Advanced Usage</a></p>
```

### Custom Link Text

Use the pipe (`|`) to specify custom link text:

**Input:**

```markdown
Read the [[docs/getting-started|installation guide]] first.

For more details, see [[docs/advanced-usage|the advanced guide]].
```

**Live example:**

Read the [[docs/getting-started|installation guide]] first.

For more details, see [[docs/advanced-usage|the advanced guide]].

**Output:**

```html
<p>Read the <a href="/docs/getting-started/" class="wikilink">installation guide</a> first.</p>

<p>For more details, see <a href="/docs/advanced-usage/" class="wikilink">the advanced guide</a>.</p>
```

### Linking to Sections

Link to specific headings within posts:

```markdown
See [[docs/guides/feeds#basic-feed-configuration]] for feed setup.

Check the [[docs/guides/templates#available-variables|template variables section]].
```

**Live example:**

See [[docs/guides/feeds#basic-feed-configuration]] for feed setup.

Check the [[docs/guides/templates#available-variables|template variables section]].

### Wikilink Resolution

markata-go resolves wikilinks by:

1. Finding a post where `slug == link_target` (case-insensitive)
2. If no slug match, checking for posts with matching `aliases` in frontmatter
3. If found: renders as `<a href="{post.href}">{text}</a>`
4. If not found: leaves the literal `[[link]]` text and prints a
   `broken-wikilink` content warning with the file and line in the build
   summary. Wikilink syntax inside code never warns.

### Using Aliases

You can define aliases in your post's frontmatter to create alternative names for linking:

**Target post (`ecmascript.md`):**

```yaml
---
title: "ECMAScript Language Specification"
slug: "ecmascript"
aliases:
  - js
  - javascript
  - JavaScript
---
```

**Source post:**

```markdown
Learn about [[js]] and [[javascript]] - both link to the ECMAScript post!
```

**Output:**

```html
<p>Learn about <a href="/ecmascript/" class="wikilink">ECMAScript Language Specification</a> and <a href="/ecmascript/" class="wikilink">ECMAScript Language Specification</a> - both link to the ECMAScript post!</p>
```

!!! note "Slug Precedence"

    If a slug and an alias have the same name, the slug always takes precedence.
    For example, if post A has `slug: "javascript"` and post B has
    `aliases: ["javascript"]`, then `[[javascript]]` will link to post A.

### Broken Link Handling

When a wikilink target doesn't exist:

**Input:**

```markdown
See [[nonexistent-post]] for more.
```

**Live example:**

See [[nonexistent-post]] for more.

**Output:**

```html
<p>See [[nonexistent-post]] for more.</p>
```

**Build warning:**

```
Content warning: posts/my-post.md:3 broken-wikilink: wikilink target "nonexistent-post" was not found; the link stays as literal text
```

The warning is counted in the build summary's `Warnings` total. It does not
fail the build. Set `wikilinks_warn_broken = false` under `[markata-go]` to
silence it.

### Syntax Reference

| Syntax | Description | Output |
|--------|-------------|--------|
| `[[slug]]` | Basic link (auto-title) | Link with post title |
| `[[slug\|Text]]` | Custom text | Link with "Text" |
| `[[slug#section]]` | Section link | Link to heading anchor |
| `[[slug#section\|Text]]` | Section with text | Custom text to section |

---

## Hover Cards

The default theme shows a small preview card when a reader hovers or
keyboard-focuses certain links. One component (`js/tooltips.js`) draws every
card, so they share the same look, placement, and keyboard behavior.

| Source | What the card shows |
|--------|---------------------|
| Wikilinks (`[[slug]]`) | Target title, description, date, and path |
| Glossary terms | Term name, definition, and path (replaces the browser's native `title` tooltip) |
| `data-hover-title` / `data-hover-description` | Your own title and text |
| `data-hover-card="#id"` | Rich HTML copied from a `<template>` |
| External links (opt-in) | Page title, description, preview image, site icon, and path |

Wikilinks and glossary terms get cards automatically. External links get cards
when you enable the [`external_link_hover`](/docs/reference/plugins/#external_link_hover)
plugin. For anything else, add attributes to inline HTML in your Markdown.

### Simple Text Card

```html
Markata supports <span data-hover-title="Static Site Generator"
  data-hover-description="Builds plain HTML files ahead of time.">SSGs</span>.
```

**Live example:**

Markata supports <span data-hover-title="Static Site Generator" data-hover-description="Builds plain HTML files ahead of time.">SSGs</span>.

### Rich Card From a Template

Point `data-hover-card` at a `<template>` (or any element) by CSS selector.
The template can hold links and markup, and the reader can move the pointer
into the card to click them.

```html
Try <span data-hover-card="#vibe-card">vibe coding</span> today.

<template id="vibe-card">
  <strong><a href="/vibe-coding/">Vibe Coding</a></strong>
  <p>Describe intent to an AI assistant and iterate on the result.</p>
</template>
```

**Live example:**

Try <span data-hover-card="#vibe-card-example">vibe coding</span> today.

<template id="vibe-card-example">
  <strong>Vibe Coding</strong>
  <p>Describe intent to an AI assistant and iterate on the result.</p>
</template>

### External Link Cards

Turn on the `external_link_hover` plugin and ordinary Markdown links to other
sites get preview cards:

```toml
[markata-go.external_link_hover]
enabled = true
fetch = true                 # look up pages that aren't cached yet
favicon_service = "https://icons.duckduckgo.com/ip3/{host}.ico"
```

```markdown
See the [markata-go repo](https://github.com/WaylonWalker/markata-go).
```

The card uses metadata markata-go already has: Open Graph and oEmbed data from
the embeds cache, your blogroll feed entries, and the link's Markdown title.
With `fetch = false` (the default) the build makes no network requests, and
links without metadata still get a small card with the host and path.

To skip one link, add `data-no-preview` with inline HTML:

```html
<a href="https://example.com/" data-no-preview>no card here</a>
```

### Behavior

- Cards open after a short delay, stay open while the pointer is over the
  target or the card, and close on pointer leave, scroll, click elsewhere, or
  <kbd>Escape</kbd>.
- Cards open on keyboard focus. Custom targets get `tabindex="0"`
  automatically, so plain `<span>` elements are reachable with <kbd>Tab</kbd>.
- Cards open on the side your pointer is on. For a link that wraps across
  lines, hovering the first line opens the card above the link, and hovering
  the last line opens it below. The card never covers the link, and it flips
  sides when there isn't room. Single-line links and keyboard focus open below.
- Mention cards use the same placement rules.
- Touch devices don't get hover cards; tapping a link follows it.

### Styling Hover Cards

Every card has the `hover-card` class, plus a modifier for its source:
`wikilink-tooltip`, `hover-card--glossary`, `hover-card--external`, or
`hover-card--rich`. Override them in your own CSS:

```css
.hover-card {
  max-width: 28rem;
  border-color: var(--color-accent);
}

.hover-card--rich {
  max-height: 16rem;
}
```

### Adding Your Own Hover Source

Theme and plugin scripts can register more sources. The build function gets
the hovered element and returns a DOM node (or `null` to skip):

```javascript
window.MarkataHoverCards.register('abbr[title]', function (el) {
  var node = document.createElement('div');
  node.className = 'tooltip-desc';
  node.textContent = el.getAttribute('title');
  return node;
});
```

Built-in sources take precedence over sources you register.

If a script draws its own popup, reuse the placement rules so it opens on the
same side as every other card:

```javascript
var pos = window.MarkataHoverCards.placement(link, popup.offsetWidth, popup.offsetHeight);
popup.style.position = 'fixed';
popup.style.top = pos.top + 'px';
popup.style.left = pos.left + 'px';
```

!!! tip "Prefer this over ad-hoc tooltips"

    Use hover cards instead of hand-written `wa-tooltip` + script combinations
    for link and term previews. They follow the active palette, handle
    keyboard focus, and stay inside the viewport.

---

## Table of Contents

markata-go can automatically generate a table of contents from your headings.

### Enabling TOC

There are three ways to control TOC display, in order of priority:

1. **`[[toc]]` placeholder** - Insert TOC inline in your content
2. **Frontmatter** - `toc: true` or `toc: false` per-post override
3. **Global config** - Auto-enable based on content length

### TOC Placeholder

Insert `[[toc]]` anywhere in your markdown to render the TOC at that position:

```markdown
---
title: "My Article"
---

# Table of Contents
[[toc]]

## Introduction

Content starts here...
```

### Frontmatter Override

Control TOC per-post in frontmatter:

```yaml
---
title: "My Long Article"
toc: true        # Force enable TOC
---

# Introduction

## Getting Started
```

Or disable TOC for a specific post:

```yaml
---
title: "Short Post"
toc: false       # Disable TOC even if global config enables it
---

# Introduction
```

### Global Auto-Enable

Configure automatic TOC display based on content thresholds:

```toml
[markata-go.toc]
enabled = true
auto_enable = true
min_toc_links = 3     # Show if 3+ headings
min_word_count = 500  # Show if 500+ words
```

### Priority Order

TOC display is determined by the following priority:

1. **`[[toc]]` placeholder** → Always shows TOC at placeholder position
2. **Frontmatter `toc: false`** → Disables TOC for this post
3. **Frontmatter `toc: true`** → Forces TOC for this post
4. **Global `auto_enable: true`** → Auto-shows if thresholds met
5. **Global `enabled: true`** → Default TOC behavior

### TOC Options

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `toc` | bool | `false` | Enable TOC generation |
| `toc_depth` | int | `2` | Maximum heading level (1-6) |
| `toc_min_items` | int | `2` | Minimum headings to show TOC |

```yaml
---
title: "Deep Dive Article"
toc: true
toc_depth: 3       # Include h1, h2, h3
toc_min_items: 3   # Only show if 3+ headings
---
```

### Generated TOC Structure

The TOC is available as `post.Extra.toc_html`:

**Example output:**

```html
<nav class="toc">
  <ul>
    <li><a href="#introduction">Introduction</a></li>
    <li>
      <a href="#getting-started">Getting Started</a>
      <ul>
        <li><a href="#prerequisites">Prerequisites</a></li>
        <li><a href="#installation">Installation</a></li>
      </ul>
    </li>
    <li><a href="#core-concepts">Core Concepts</a></li>
    <li><a href="#advanced-topics">Advanced Topics</a></li>
  </ul>
</nav>
```

### Using TOC in Templates

Include the TOC in your post template:

```django
{% if post.Extra.toc_html %}
<aside class="toc-sidebar">
    {{ post.Extra.toc_html|safe }}
</aside>
{% endif %}

<div class="post-content">
    {{ body|safe }}
</div>
```

See [[docs/guides/templates|Templates]] for more template examples.

### Configuration

Configure TOC defaults in `markata-go.toml`:

```toml
[markata-go.toc]
enabled = true
default_depth = 2
min_items = 2
```

---

## Heading Anchors

markata-go automatically generates anchor IDs for all headings, enabling direct linking to sections.

### Auto-Generated IDs

Headings are automatically assigned IDs based on their text:

**Input:**

```markdown
## Hello World
## What's New?
## 2024 Updates
## FAQ
```

**Output:**

```html
<h2 id="hello-world">Hello World</h2>
<h2 id="whats-new">What's New?</h2>
<h2 id="2024-updates">2024 Updates</h2>
<h2 id="faq">FAQ</h2>
```

!!! tip "Try it"

    Every heading on this page has an auto-generated ID. Hover over any heading to see the anchor link, or try linking to [#auto-generated-ids](#auto-generated-ids).

### ID Generation Rules

| Heading | Generated ID |
|---------|--------------|
| `## Hello World` | `hello-world` |
| `## What's New?` | `whats-new` |
| `## C++ Tutorial` | `c-tutorial` |
| `## 100% Complete` | `100-complete` |
| `## Leading Space` | `leading-space` |

### Duplicate Handling

When multiple headings have the same text, numbers are appended:

**Input:**

```markdown
## FAQ
## FAQ
## FAQ
```

**Output:**

```html
<h2 id="faq">FAQ</h2>
<h2 id="faq-1">FAQ</h2>
<h2 id="faq-2">FAQ</h2>
```

### Custom IDs

Override the auto-generated ID with custom syntax:

**Input:**

```markdown
## My Section {#custom-id}

## Installation Guide {#install}

## Frequently Asked Questions {#faq-section}
```

**Output:**

```html
<h2 id="custom-id">My Section</h2>
<h2 id="install">Installation Guide</h2>
<h2 id="faq-section">Frequently Asked Questions</h2>
```

### Anchor Links

markata-go can add clickable anchor links to headings:

```html
<h2 id="my-section">
  My Section
  <a href="#my-section" class="heading-anchor">#</a>
</h2>
```

Configure anchor link appearance:

```toml
[markata-go.markdown.anchors]
enabled = true
position = "end"    # "start" or "end"
symbol = "#"        # or "link", "paragraph", etc.
```

### Linking to Headings

Link to headings using their IDs:

```markdown
See [the installation section](#installation) for setup instructions.

Jump to [FAQ](#faq) for common questions.
```

Or use wikilinks with section anchors:

```markdown
See [[getting-started#installation]] for setup.
```

---

## Footnotes

Footnotes let you add references without interrupting the flow of your content.

### Basic Syntax

**Input:**

```markdown
Here's a sentence with a footnote.[^1]

Another sentence with a named footnote.[^note]

[^1]: This is the first footnote content.

[^note]: This is a named footnote. It can be referenced
    multiple times and span multiple lines.

    It can even contain multiple paragraphs.
```

**Live example:**

Here's a sentence with a footnote.[^example-1]

Another sentence with a named footnote.[^example-note]

[^example-1]: This is the first footnote content.

[^example-note]: This is a named footnote. It can be referenced
    multiple times and span multiple lines.

    It can even contain multiple paragraphs.

**Output:**

```html
<p>Here's a sentence with a footnote.<sup id="fnref:1"><a href="#fn:1">1</a></sup></p>

<p>Another sentence with a named footnote.<sup id="fnref:note"><a href="#fn:note">2</a></sup></p>

<div class="footnotes">
  <hr>
  <ol>
    <li id="fn:1">
      <p>This is the first footnote content. <a href="#fnref:1">&#8617;</a></p>
    </li>
    <li id="fn:note">
      <p>This is a named footnote. It can be referenced
      multiple times and span multiple lines.</p>
      <p>It can even contain multiple paragraphs. <a href="#fnref:note">&#8617;</a></p>
    </li>
  </ol>
</div>
```

### Inline Footnotes

For short notes, use inline syntax:

```markdown
Here's an inline footnote.^[This is the footnote content inline.]
```

**Live example:**

Here's an inline footnote.^[This is the footnote content inline.]

### Footnote Best Practices

1. **Placement**: Footnote definitions can be anywhere in the document, but are typically placed at the end.

2. **Naming**: Use descriptive names for complex documents:
   ```markdown
   [^citation-smith-2024]: Smith, J. (2024). *The Article*. Journal.
   [^definition-ssr]: Server-Side Rendering: Generating HTML on the server.
   ```

3. **Multi-paragraph footnotes**: Indent continuation lines with 4 spaces:
   ```markdown
   [^long-note]: First paragraph of the footnote.

       Second paragraph must be indented.

       Third paragraph too.
   ```

---

## Image Zoom / Lightbox

markata-go supports optional image zoom functionality using GLightbox. When enabled, users can click/tap images to view them in a full-screen lightbox with support for mobile gestures, keyboard navigation, and gallery mode.

### Enabling Image Zoom

Image zoom is disabled by default. Enable it in your `markata-go.toml`:

```toml
[markata-go.image_zoom]
enabled = true
```

### Marking Individual Images

Use the `{data-zoomable}` attribute marker to make specific images zoomable:

**Input:**

```markdown
![Beautiful sunset {data-zoomable}](/images/sunset.jpg)

![Regular image without zoom](/images/icon.png)
```

**Output:**

```html
<a href="/images/sunset.jpg" class="glightbox-link">
  <img src="/images/sunset.jpg" alt="Beautiful sunset" class="glightbox" width="1200" height="675" data-glightbox="description: Beautiful sunset">
</a>

<img src="/images/icon.png" alt="Regular image without zoom">
```

The first image will open in a lightbox when clicked. The second remains a regular image.

### Alternative: Class Marker

You can also use the `{.zoomable}` class marker:

```markdown
![Photo {.zoomable}](/images/photo.jpg)
```

### Enable for All Images in a Post

Add `image_zoom: true` to your frontmatter to enable zoom for all images in that post:

```yaml
---
title: "Photo Gallery"
image_zoom: true
---

![First photo](/images/photo1.jpg)
![Second photo](/images/photo2.jpg)
![Third photo](/images/photo3.jpg)
```

All three images will be zoomable without needing individual markers.

### Enable for All Images Site-Wide

To make all images zoomable by default across your entire site:

```toml
[markata-go.image_zoom]
enabled = true
auto_all_images = true
```

### Configuration Options

```toml
[markata-go.image_zoom]
enabled = false           # Enable the plugin (default: false)
library = "glightbox"     # Lightbox library (currently only glightbox supported)
selector = ".glightbox"   # CSS selector for zoomable images
cdn = true                # Use CDN for library files (default: true)
auto_all_images = false   # Make all images zoomable (default: false)

# GLightbox-specific options
open_effect = "zoom"      # Effect when opening: "zoom", "fade", "none"
close_effect = "zoom"     # Effect when closing: "zoom", "fade", "none"
slide_effect = "slide"    # Effect when sliding: "slide", "fade", "zoom", "none"
touch_navigation = true   # Enable touch/swipe gestures
loop = false              # Loop through images in gallery
draggable = true          # Enable dragging images to navigate
```

### Keyboard Navigation

When the lightbox is open:

| Key | Action |
|-----|--------|
| `Escape` | Close the lightbox |
| `→` / `Right Arrow` | Next image (in gallery) |
| `←` / `Left Arrow` | Previous image (in gallery) |

### Mobile Gestures

On touch devices:

| Gesture | Action |
|---------|--------|
| Swipe left/right | Navigate between images |
| Pinch | Zoom in/out |
| Drag | Pan zoomed image |
| Tap outside | Close lightbox |

### Image Galleries

Images marked as zoomable within the same post automatically form a gallery. Users can navigate between them using arrow keys or swipe gestures.

### CSS Customization

Style the lightbox links with CSS:

```css
/* Style the zoomable image wrapper */
.glightbox-link {
  display: inline-block;
  cursor: zoom-in;
}

/* Add hover effect */
.glightbox-link:hover img {
  opacity: 0.9;
  transform: scale(1.02);
  transition: all 0.2s ease;
}

/* Style for zoomable images */
img.glightbox {
  cursor: zoom-in;
}
```

### Performance Notes

- JavaScript and CSS for GLightbox are only loaded on pages that have zoomable images
- When using CDN (default), files are loaded from jsDelivr
- The library is ~11KB gzipped, loaded asynchronously

---

## See Also

::: md-grid {data-columns="2" data-gap="lg"}

:::: md-card

### :lucide-file-code: Templates & dynamic content

Use TOC and rendered content in templates, or evaluate Jinja in Markdown.

[[docs/guides/templates|Templates]] · [[docs/guides/dynamic-content|Dynamic Content]] · [[docs/advanced-usage|Advanced Usage]]

::::

:::: md-card

### :lucide-settings: Metadata & configuration

Configure Markdown extensions, frontmatter metadata, and site-wide defaults.

[[docs/guides/frontmatter|Frontmatter]] · [[docs/guides/configuration|Configuration]]

::::

:::
