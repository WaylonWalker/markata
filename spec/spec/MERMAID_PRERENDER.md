# Mermaid Pre-Rendering Specification

This document specifies the Mermaid diagram pre-rendering feature, which allows rendering Mermaid diagrams to static SVGs at build time instead of relying on client-side JavaScript.

## Overview

The Mermaid plugin supports three rendering modes:

| Mode | Rendering | Setup | Speed | Dependencies |
|------|-----------|-------|-------|--------------|
| **client** | Browser (Mermaid.js) | None | Fast | CDN (or offline) |
| **cli** | Build-time (mmdc CLI) | npm install | Moderate | Node.js + npm |
| **chromium** | Build-time (Chrome) | Install browser | Fast | Chrome/Chromium |

## Configuration

All three modes are configured under `[markata-go.mermaid]`:

```toml
[markata-go.mermaid]
enabled = true
mode = "go"                        # "go" (native default), "client", "cli", "chromium"
theme = "default"                  # default, dark, forest, neutral
use_css_variables = true           # Apply site palette to diagrams
lightbox = true                    # Enable click-to-zoom lightbox
lightbox_selector = ".glightbox-mermaid"

# CLI mode settings (npm mmdc)
[markata-go.mermaid.cli]
mmdc_path = ""                     # Auto-detect if empty

# Chromium mode settings (chromedp)
[markata-go.mermaid.chromium]
browser_path = ""                  # Auto-detect if empty
timeout = 30                       # Seconds per diagram
max_concurrent = 4                 # Parallel diagram renderers
no_sandbox = false                 # Disable Chromium sandbox (required in containers)
```

## Mode Details

### Client Mode (Explicit Compatibility)

**Rendering:** Browser-side via Mermaid.js CDN  
**Stage:** Render (post-processing)  
**Requirements:** None

Mermaid code blocks are converted to `<pre class="mermaid">` and Mermaid.js is loaded via CDN. Diagrams render in the browser.

```toml
[markata-go.mermaid]
mode = "client"
cdn_url = "/assets/vendor/mermaid/mermaid.min.js"
```

**Behavior:**
1. Find `<pre><code class="language-mermaid">` blocks
2. Replace with `<pre class="mermaid">{diagram code}</pre>`
3. Inject Mermaid.js module initialization script
4. Browser renders diagrams on load

**Pros:**
- No dependencies
- Simple setup
- Works offline after first load
- Can change themes dynamically

**Cons:**
- Requires JavaScript
- Not feed-friendly (RSS/Atom)
- Slower initial page load
- Browser CPU usage

---

The vendored Mermaid.js, CDN downloader, and Chromium source must use the same patched release. The download cache is keyed by version; publishing retains the stable vendor URL. An older unversioned download must never satisfy the current version.

### CLI Mode (npm mmdc)

**Rendering:** Build-time via mermaid-cli  
**Stage:** Render (post-processing)  
**Requirements:** Node.js, npm, @mermaid-js/mermaid-cli

The `mmdc` (Mermaid CLI) tool converts Mermaid diagrams to SVGs during the build process.

```toml
[markata-go.mermaid]
mode = "cli"

[markata-go.mermaid.cli]
# mmdc_path = "/usr/local/bin/mmdc"  # Optional: specify path
```

**Setup:**

```bash
# Install Node.js v14+
node --version  # Should be v14+

# Install mermaid-cli globally
npm install -g @mermaid-js/mermaid-cli

# Verify
mmdc --version
```

**Behavior:**
1. Find `<pre><code class="language-mermaid">` blocks
2. Write diagram code to temporary `.mmd` file
3. Call `mmdc -i diagram.mmd -o diagram.svg`
4. Read SVG output and embed in HTML
5. Remove temporary files

**Output:**
```html
<figure class="mermaid">
  <svg><!-- embedded SVG content --></svg>
</figure>
```

**Pros:**
- Pre-rendered to static SVGs
- No client-side JavaScript needed
- Works in feeds (RSS/Atom)
- Faster page load
- Deterministic rendering

**Cons:**
- Requires Node.js installation
- Slower builds (one process per diagram)
- Version locked to build time
- CLI tool maintenance dependency

---

### Native Go Mode (Default)

Native Mermaid generation runs inside the Go process without a browser, Node, or mmdc. It MUST NOT fall back to Chromium, mmdc, or any other build-time browser.

Only a gap in the native renderer falls back. When go-mermaid reports `ErrUnsupported` (a diagram type it does not implement) or `ErrLayout` (a layout it cannot compute) for one diagram, that diagram falls back on its own; other diagrams in the post stay server-rendered SVG:

- If the bundled Mermaid.js (10.9.8, shared by `client` and `chromium` modes) supports the diagram type, the block becomes `<pre class="mermaid" data-markata-mermaid-fallback="client">` with the HTML-escaped source, and the post gets the client Mermaid script. Mermaid then renders it in the reader's browser, not at build time.
- If Mermaid.js 10.9.8 cannot draw the type either (`architecture`, `kanban`, `packet`, `radar`, `treemap`, `zenuml`), the block stays a highlighted `language-mermaid` code block.

Every other native error is a problem with the diagram, not a gap, and MUST fail the build with a `MermaidRenderError` that names the post, as in `cli` and `chromium` modes. This covers syntax go-mermaid cannot parse (`ErrParse`), render errors (`ErrRender`), and SVG the native sanitizer or validator rejects. Such a diagram MUST NOT be published through the client fallback. An author whose diagram uses syntax that only Mermaid.js parses can select `mode = "client"` or `mode = "chromium"`.

In `go` mode every server-rendered SVG block is `<figure class="mermaid" data-markata-mermaid-static>`, whether or not the post used a fallback. (Before figures, it was a `<pre class="mermaid">` block with the same attribute; such cached blocks are still marked.) The client Mermaid script skips blocks with that attribute. Marking every block matters because feed and index pages inline the HTML of several posts, and the fallback script of one post scans the whole page.

Each fallback logs a build warning that names the post path, the diagram type, and the error. A client fallback warning also names `[markata-go.mermaid] mode = "chromium"` (with the `markata-browser-builder` image) as the opt-in build-time renderer. A code-block warning says that no bundled renderer supports the type instead, because Chromium mode would fail too.

`TestNativeMermaid_DiagramTypeCoverage` records which diagram types go-mermaid draws natively, so a dependency upgrade that adds or drops a type changes a test.

As in Mermaid.js, a double-quoted flowchart label may contain shape delimiters
(`[`, `]`, `(`, `)`, `{`, `}`), for example `A["[[markata-go.feeds]]"]` or
`B("f(x)")`. go-mermaid v0.1.6 ends a shape at the first closing delimiter,
so markata replaces delimiters inside quotes with private-use placeholders
before parsing and restores them in the SVG. Sources that already contain
those placeholder runes are passed through unchanged.

Pre-rendered diagrams (native, CLI, and Chromium modes) are images, so they
are wrapped in `<figure class="mermaid">`, never `<pre>`; native figures also
carry `data-markata-mermaid-static`. Client mode keeps
`<pre class="mermaid">` because Mermaid.js reads the source text from it.

#### Accessible native SVGs

Each native SVG has `role="img"`, a `<title>` referenced by
`aria-labelledby`, and, when it has visible labels, a `<desc>` referenced by
`aria-describedby`. The accessible name comes from the first available of
the list below. go-mermaid writes accTitle, or else the frontmatter title, as
`<title>`; when the diagram has no accTitle, a fence title replaces that
text (HTML-escaped):

1. `accTitle:` in the diagram (go-mermaid already emits it as `<title>`; the
   plugin only adds an id), with `accDescr:` as the existing `<desc>`
2. The fence title: ```` ```mermaid title="Build flow" ```` or
   ```` ```mermaid {title="Build flow"} ````. The Markdown renderer keeps it
   as `data-title` on `<pre><code class="language-mermaid">`.
3. The Mermaid frontmatter `title:`
4. The diagram kind, such as `Flowchart` or `Sequence diagram`
   (`Diagram` when unknown)

The generated description reads `Includes <label>, <label>, ... and N more.`
from at most six distinct visible labels, capped at 160 characters.

Every `id` in a native SVG is prefixed with `mmd-<8 hex of the source>-<n>`,
where `n` is the diagram's position in the post, and every local reference
(`url(#id)`, `href="#id"`) is rewritten to match. Two diagrams on one page
never share an arrow-marker id. The post-processing runs after the SVG cache,
so cache entries stay independent of page position; the SVG cache key prefix
is `mermaid-svg-v2`.

This accessibility pass runs only on SVG that has already passed the
sanitizer and output gate described below; it never sees raw go-mermaid
output. It adds only generated ids (`mmd-<hex>-<n>...`), `role="img"`,
`aria-labelledby` and `aria-describedby` that reference those ids, and
`<title>`/`<desc>` text that is HTML-escaped after decoding. It MUST NOT copy
any other attribute or unescaped text into the SVG.

#### Security: Native SVG Sanitizing

The diagram source is untrusted author input, and the SVG is embedded in an
HTML page. Browsers parse inline SVG with the HTML parser, not an XML parser.
go-mermaid v0.1.6 writes `style`, `classDef` and `linkStyle` colors, and
sequence `rect` colors, into attributes without escaping them. So native
output MUST NOT be emitted as go-mermaid wrote it.

The native renderer MUST:

1. Remove unsafe declarations from `style`, `classDef` and `linkStyle` lines
   before go-mermaid reads them. A declaration is kept only when its name and
   value match `[A-Za-z0-9#%.()\s_+-]*` and the value contains no `url(` and
   no `expression`. A directive with no kept declarations becomes a blank
   line. This is a second layer only.
2. Parse the SVG as XML tokens and write a new SVG (the trust boundary).
   - The root MUST be `svg`. It is written with
     `xmlns="http://www.w3.org/2000/svg"`. Content after the root is dropped.
   - Allowed elements: `svg` (root only), `g`, `defs`, `marker`, `title`,
     `desc`, `a`, `rect`, `circle`, `line`, `path`, `polygon`, `text`,
     `tspan`. Elements must be in the SVG namespace (or none). Any other
     element is dropped with all of its content (for example `script`,
     `style`, `foreignObject`, `image`, `use`, `animate`, `set`, and HTML
     elements such as `img`, `div` and `meta`).
   - Allowed attributes: `x`, `y`, `x1`, `y1`, `x2`, `y2`, `cx`, `cy`, `r`,
     `rx`, `width`, `height`, `dy`, `d`, `points`, `viewBox`, `refX`, `refY`,
     `markerWidth`, `markerHeight`, `orient`, `transform`, `fill`,
     `fill-opacity`, `stroke`, `stroke-width`, `stroke-dasharray`,
     `stroke-opacity`, `marker-end`, `text-anchor`, `font-size`,
     `font-weight`. Their values MUST match `[A-Za-z0-9#%.,()\s_+-]*`, MUST
     NOT contain `expression`, and MAY contain `url(` only as a local
     reference such as `url(#arrow)`.
   - Attributes with their own rules: `font-family` (letters, digits, spaces,
     `,`, quotes, `_`, `-`); `id` (`[A-Za-z][A-Za-z0-9_.-]*`); `role` (root
     only, value `img`); `href` and `target` on `a` only (`href` must be an
     http, https, mailto or relative URL, for Mermaid `click` links; `target`
     must be `_blank`).
   - There is no `style` attribute. go-mermaid writes colors as presentation
     attributes, so a `style` attribute can only come from injection.
   - Namespaced attributes (`xlink:href`, `xmlns:*`), `on*` attributes, and
     any attribute not listed are dropped. For a repeated attribute, only the
     first is kept, as browsers do.
   - Comments, CDATA markers, processing instructions and doctypes are
     dropped. Every attribute value and text node is HTML-escaped.
3. Check the result again with the output gate (`validateNativeMermaidSVG`).
   A sanitizer or gate failure is a render error; unsafe markup is never
   emitted.

Legitimate diagrams render the same. Only the markup changes (attribute
order on the root, `&#34;` for `&quot;`, whitespace after the root).

The rendered SVG cache key starts with `mermaid-svg-v2`. Changing SVG
post-processing MUST change this revision, so SVG cached by an earlier
version is rendered again. The build cache format version (`CacheVersion`
4) also changed in v0.17.1, so full pages cached with unsanitized SVG are
rebuilt once. `CacheVersion` 5 rebuilds pages once more so every
server-rendered block carries `data-markata-mermaid-static`. `CacheVersion` 6 rebuilds them once more because native SVG is now
wrapped in `<figure>` instead of `<pre>`.

Before v0.17.1 (v0.16.0 through v0.17.0), an author could break out of the
SVG through a `style` or `classDef` value, for example
`style A fill:#f00"/><!--><img src=x onerror=alert(1)>--><rect x="0`. The XML
output check did not see the `<img>` because XML reads `<!-->...-->` as one
comment, but HTML ends the comment at `<!-->`.

- Links that keep `target="_blank"` MUST also carry `rel="noopener noreferrer"`.
- The `cli` and `chromium` modes are opt-in and do not pass through this sanitizer. They render with Mermaid.js at `securityLevel: "strict"`, which applies Mermaid's own sanitizing. Treat them as trusted-author modes: a multi-user renderer SHOULD keep the default `go` mode or use `client` mode.

### Render Errors

A diagram that fails to pre-render in any pre-rendering mode MUST be recorded
as a `mermaid.render_error` content diagnostic with error severity, so the
build summary counts it (`Errors: N`) and prints its file and line. The post
is still emitted with the failed diagram left as a code block, and the build
does not fail.

### Chromium Mode (chromedp)

**Rendering:** Build-time via Chrome DevTools Protocol  
**Stage:** Render (post-processing)  
**Requirements:** Chrome/Chromium browser binary

Uses the project's chromedp renderer to render diagrams in a headless Chrome browser. It reuses one browser connection for all diagrams. The renderer applies configured palette colors when available and uses the configured Mermaid theme otherwise.

```toml
[markata-go.mermaid]
mode = "chromium"

[markata-go.mermaid.chromium]
# browser_path = "/usr/bin/chromium"  # Optional: specify path
timeout = 30
max_concurrent = 4
# no_sandbox = true                   # Required in containers (Docker, Distrobox, etc.)
```

**Container setup:**

When running inside Docker, Distrobox, or other containerized environments, you must
set `no_sandbox = true` because Chromium's sandbox requires kernel features
typically unavailable in containers.

```toml
[markata-go.mermaid.chromium]
no_sandbox = true
```

**Browser auto-detection:** The plugin searches for browser binaries in this order:
`headless-shell`, `headless_shell`, `google-chrome`, `chromium-browser`, `chromium`,
`google-chrome-stable`. It also verifies the binary is functional by running
`--version`, which catches Ubuntu snap stubs that are not real browsers.

**MermaidJS source caching:** The MermaidJS library (~3.3 MB) is downloaded once
and cached at `~/.cache/markata-go/mermaid/mermaid-v{version}.min.js` following
XDG conventions. Subsequent builds load from cache, eliminating the network
download. The cache persists across projects and `--clean` / `--clean-all`.

**Rendered SVG caching:** In `go`, `cli` and `chromium` modes, each rendered SVG is
cached in the build cache and keyed by the diagram source plus rendering inputs:
mode, theme, CSS-variable usage, lightbox setting, renderer configuration, and
resolved palette theme variables. Hot builds reuse matching SVGs without
invoking the external renderer. The cache MUST invalidate when any keyed input
changes, and cache failures MUST NOT fail the build after rendering succeeds.

**Setup:**

```bash
# Linux (Debian/Ubuntu)
sudo apt-get install chromium-browser

# Linux (Fedora/RHEL)
sudo dnf install chromium

# macOS
brew install chromium

# Windows
choco install chromium

# Or download from: https://www.chromium.org/getting-involved/download-chromium

# Lightweight alternative (no GUI dependencies):
# Download chrome-headless-shell from Chrome for Testing
# https://googlechromelabs.github.io/chrome-for-testing/
# Place the binary in your PATH as "headless-shell"
```

**Behavior:**
1. Start single Chrome instance (reused across all diagrams)
2. Find `<pre><code class="language-mermaid">` blocks
3. For each diagram (up to `max_concurrent` in parallel):
   - Reuse cached SVG output when the diagram and rendering inputs match
   - Otherwise render via Chrome DevTools Protocol
   - Extract SVG output and store it in the build cache
   - Embed the SVG in HTML
4. Close Chrome connection

**Output:**
```html
<figure class="mermaid">
  <svg><!-- embedded SVG content --></svg>
</figure>
```

**Pros:**
- Pre-rendered to static SVGs
- No JavaScript needed
- Fast builds (Chrome reused, parallel rendering)
- Pure Go integration
- Works in feeds (RSS/Atom)
- Best performance for large diagram counts

**Cons:**
- Requires Chrome/Chromium binary
- Only supports Mermaid syntax that Chrome supports
- More complex than CLI mode

---

## Error Handling

The plugin validates dependencies at configuration time and provides helpful error messages with installation instructions.

### Dependency Not Found

If the selected mode's dependencies are missing, the build fails with a detailed error:

```
error: mermaid render error in posts/example.md (cli mode): mmdc binary not found

Suggestion:
Missing dependency: @mermaid-js/mermaid-cli

Installation instructions:

1. Install Node.js v14+ from https://nodejs.org/
   (Check: node --version)

2. Install mermaid-cli globally:
   npm install -g @mermaid-js/mermaid-cli

3. Verify installation:
   mmdc --version

Or specify the path explicitly in your config:
  [markata-go.mermaid.cli]
  mmdc_path = "/path/to/mmdc"

To use client-side rendering instead, change your config:
  [markata-go.mermaid]
  mode = "client"
```

### Error Recovery

1. **Fix the dependency** - Install the required tool
2. **Specify the path** - If tool is installed at non-standard location
3. **Switch modes** - Change to `mode = "client"` for no-dependency fallback

The default `go` mode has no external dependency. It never fails a build because a diagram is unsupported; see [Native Go Mode](#native-go-mode-default) for the per-diagram fallback.

## Feature Behavior

### Common Behavior (All Modes)

**Detection:** Posts with `<pre><code class="language-mermaid">` or `class="mermaid"` blocks

**Theme Application:** When `use_css_variables = true`:
- Extract CSS custom properties: `--color-background`, `--color-text`, `--color-primary`, `--color-code-bg`, `--color-surface`
- Pass as Mermaid `themeVariables`
- Fallback to hardcoded defaults if CSS props missing

**Lightbox:** When `lightbox = true`:
- Wrap SVG in clickable container
- Load svg-pan-zoom on first click
- Enable pan/zoom interaction
- Show toolbar (Fit/+/- buttons)

### Mode-Specific Behavior

**Client mode:** CSS variables applied in browser via JavaScript

**CLI/Chromium modes:** CSS variables applied at build time; SVG is static

## Configuration Validation

The plugin validates configuration during the `Configure` stage:

1. Check `mode` is valid: "client", "cli", or "chromium"
2. Check dependencies exist:
   - **client** - No validation (CDN-based)
   - **cli** - Verify `mmdc` binary found or provide path
   - **chromium** - Verify Chrome/Chromium binary found or provide path
3. Check paths if explicitly specified
4. Fail fast with helpful error message if validation fails

## Performance Characteristics

### Build Time

| Mode | Time per Diagram | Parallel |
|------|------------------|----------|
| **client** | ~0ms (skipped) | N/A |
| **cli** | 100-500ms | Sequential |
| **chromium** | 50-200ms | Yes (max_concurrent) |

### Output Size

| Mode | HTML Size | Requires JS |
|------|-----------|-------------|
| **client** | Smaller (~1KB) | Yes |
| **cli/chromium** | Larger (~5-20KB per SVG) | No |

### Feed Compatibility

| Mode | Works in Feeds | Notes |
|------|----------------|-------|
| **client** | ❌ No | Feeds get raw code block |
| **cli** | ✅ Yes | SVG embedded directly |
| **chromium** | ✅ Yes | SVG embedded directly |

## Implementation Details

### Configuration Structure

```go
type MermaidConfig struct {
    Enabled            bool
    Mode               string                    // "client", "cli", "chromium"
    Theme              string
    UseCSSVariables    bool
    Lightbox           bool
    LightboxSelector   string
    CDNURL             string                    // client mode only
    CLIConfig          *CLIRendererConfig
    ChromiumConfig     *ChromiumRendererConfig
}

type CLIRendererConfig struct {
    MMDCPath  string
    ExtraArgs string
}

type ChromiumRendererConfig struct {
    BrowserPath   string
    Timeout       time.Duration
    MaxConcurrent int
    NoSandbox     bool
}
```

### Plugin Interface

The plugin must implement:
- `Plugin` - Basic interface with `Name()` method
- `ConfigurePlugin` - Read configuration and validate dependencies
- `RenderPlugin` - Process posts and render diagrams
- `PriorityPlugin` - Ensure execution after markdown rendering

### Error Types

New error type for mermaid-specific failures:

```go
type MermaidRenderError struct {
    Path       string  // Post file path
    DiagramID  string  // Optional diagram identifier
    Mode       string  // "client", "cli", "chromium"
    Message    string
    Err        error
    Suggestion string  // Installation instructions
}
```

## Backward Compatibility

The default mode is `"client"` (existing behavior). Users on older configs without the `mode` field will continue using client-side rendering without changes.

## Future Considerations

1. **Server-side rendering to static files** - Generate SVG files separate from HTML
2. **Mermaid theme library** - Pre-defined themes matching popular site designs
3. **Diagram caching** - Cache rendered SVGs to skip re-rendering unchanged diagrams
4. **Format support** - Output as PNG/PDF in addition to SVG
