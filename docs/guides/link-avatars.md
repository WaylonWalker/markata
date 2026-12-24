---
title: "Link Avatars"
description: "Add favicon icons next to external links for better visual identification"
date: 2026-02-09
published: true
slug: /docs/guides/link-avatars/
tags:
  - plugins
  - links
  - customization
---


Automatically render crisp favicon icons next to external links in your Markdown content via the `link_avatars` plugin so readers can spot destinations at a glance.

!!! abstract "What you'll do & what you get"
    Use this complete reference to enable `[markata-go.link_avatars]`, choose an icon service or self-hosted mode, customize CSS and per-link opt-outs, check performance and generated files, and troubleshoot missing favicons.

## Jump to a Section

::: md-table

| Area | Topics covered | Jump to |
|---|---|---|
| Setup & Config | Quick start, how it works, `[markata-go.link_avatars]` options, full config example | [Quick Start](#quick-start) · [How It Works](#how-it-works) · [Configuration](#configuration) · [Full Configuration Example](#full-configuration-example) |
| Styling & Control | CSS customization, opting out per link, performance, generated files, troubleshooting | [CSS Customization](#css-customization) · [Opt-Out Per Link](#opt-out-per-link) · [Performance](#performance) · [Troubleshooting](#troubleshooting) |

:::

## Quick Start

Enable link avatars with minimal configuration:

```toml
[markata-go.link_avatars]
enabled = true
```

This will add a 16x16 pixel favicon icon before each external link. The build downloads each icon once from DuckDuckGo's icon service and serves it from your site.

## How It Works

The plugin supports three modes:

- **local** (default): build-time caching, HTML points to site-relative icon URLs
- **js**: client-side enhancement; each visitor's browser fetches favicons from the icon service
- **hosted**: build-time caching, HTML points to a hosted base URL (CDN)

In all modes, the plugin applies the same ignore rules and uses the same CSS for sizing and positioning.

!!! note "Why `local` is the default"
    In `js` mode, every visitor's browser asks the icon service (for example `icons.duckduckgo.com`) for each linked site. That request tells the service which page the visitor is reading. In `local` mode the build fetches each icon once and your site serves it, so readers make no third-party request and the page loads no extra script. Before markata-go switched the default, unset `mode` meant `js`. Set `mode = "js"` to keep the old behavior, for example when your build machine has no network access.

## Configuration

### Basic Options

```toml
[markata-go.link_avatars]
enabled = true

# CSS selector for links to enhance (default: "a[href^='http']")
selector = "a[href^='http']"

# Avatar size in pixels (default: 16)
size = 16

# Position: "before" or "after" the link text (default: "before")
position = "before"

# Mode: "local", "js", or "hosted" (default: "local")
mode = "local"

# Hosted base URL for mode = "hosted"
# hosted_base_url = "https://cdn.example.com/markata/link-avatars"
```

### Service Selection

Choose your favicon service provider:

```toml
[markata-go.link_avatars]
enabled = true

# Options: "duckduckgo", "google", "custom"
service = "duckduckgo"
```

| Service | URL Template | Notes |
|---------|--------------|-------|
| `duckduckgo` | `icons.duckduckgo.com/ip3/{host}.ico` | Default, privacy-focused |
| `google` | `google.com/s2/favicons?domain={host}` | Reliable, supports size param |
| `custom` | User-provided template | For self-hosted services |

### Custom Template

Use a custom favicon service:

```toml
[markata-go.link_avatars]
enabled = true
service = "custom"
template = "https://favicon.splitbee.io/?url={origin}"
```

Template placeholders:
- `{host}` - Domain name (e.g., `github.com`)
- `{origin}` - Full origin URL-encoded (e.g., `https%3A%2F%2Fgithub.com`)

### Ignore Rules

Exclude specific links from getting avatars. Links that wrap images are always skipped.

Links to your own machine are also always skipped, so you do not need to list them: `localhost` and its subdomains (such as `app.localhost`), loopback addresses (`127.0.0.1`, `::1`), and `0.0.0.0`. Favicon services cannot reach these hosts, so an icon request would always fail and show an error in the browser console. A link such as `[http://localhost:8000](http://localhost:8000)` in a tutorial renders without an avatar.

```toml
[markata-go.link_avatars]
enabled = true

# Skip links to these domains
ignore_domains = ["example.com"]

# Skip links to these exact origins
ignore_origins = ["https://internal.example.com"]

# Skip links matching these CSS selectors
ignore_selectors = ["nav a", ".footer a", "a.plain-link"]

# Skip links with these classes
ignore_classes = ["no-avatar", "internal"]

# Skip links inside elements with these IDs
ignore_ids = ["site-nav", "footer"]
```

## Full Configuration Example

```toml
[markata-go.link_avatars]
enabled = true
selector = "article a[href^='http']"  # Only article links
service = "google"
size = 14
position = "after"
ignore_domains = ["example.com"]
ignore_classes = ["no-avatar"]
ignore_selectors = ["nav a", ".sidebar a"]
```

## CSS Customization

The plugin adds these classes to enhanced links:

- `.has-avatar` - Applied to all links with avatars
- `.has-avatar-before` - Avatar appears before text
- `.has-avatar-after` - Avatar appears after text

### Override Default Styles

```css
/* Change avatar appearance */
a.has-avatar::before,
a.has-avatar::after {
  opacity: 0.7;
  border-radius: 2px;
  margin: 0 0.4em;
}

/* Add hover effect */
a.has-avatar:hover::before,
a.has-avatar:hover::after {
  opacity: 1;
  transform: scale(1.1);
}

/* Hide avatars in specific contexts */
.prose a.has-avatar::before,
.prose a.has-avatar::after {
  display: none;
}
```

### Dark Mode Considerations

The CSS handles both light and dark modes automatically. For custom styling:

```css
/* Dark mode avatar styling */
@media (prefers-color-scheme: dark) {
  a.has-avatar::before,
  a.has-avatar::after {
    filter: brightness(1.2);
  }
}
```

## Opt-Out Per Link

Add the `no-avatar` class (or your configured ignore class) to skip specific links:

```markdown
[Regular link](https://github.com) gets an avatar.

[No avatar link](https://github.com){.no-avatar} is excluded.
```

Or use inline HTML:

```html
<a href="https://example.com" class="no-avatar">Plain link</a>
```

## Performance

The plugin is designed for minimal performance impact:

- **local/hosted modes** (default): build-time caching, no runtime JS or external requests from the reader's browser
- **js mode**: a deferred script (it never blocks page rendering) with lazy favicon loading via Intersection Observer
- **Deterministic builds** - Generated assets are stable between builds

## Generated Files

When enabled, the plugin creates:

```
output/
├── css/
│   └── link-avatars.css  # Styling
├── js/
│   └── link-avatars.js   # Client-side JavaScript (js mode only)
└── assets/
    └── markata/
        └── link-avatars/     # Cached icons (local/hosted modes)
            └── example.com.ico
```

These are automatically included in your page's `<head>`.

## Troubleshooting

### Favicons Not Showing

1. **Check browser console** for errors
2. **Verify links match selector** - Default is `a[href^='http']`
3. **Check ignore rules** - Link might match an ignore pattern
4. **Test favicon service** - Try the URL directly in browser

### Favicon Service Blocked

Some ad blockers may block favicon services. Consider:
- Using a self-hosted favicon service
- Adding exceptions for trusted services
- Providing fallback styling

### Layout Shift

If avatars cause layout shift:

```css
/* Reserve space for avatar */
a.has-avatar {
  padding-left: 1.5em;
  position: relative;
}

a.has-avatar::before {
  position: absolute;
  left: 0;
}
```

## See Also

- [Configuration Reference](/docs/guides/configuration/)
- [Plugin Development](/docs/guides/plugin-development/)
- [Themes and Styling](/docs/guides/themes/)
### Build-Time Modes

Use build-time caching to avoid runtime JavaScript and third-party fetches:

```toml
[markata-go.link_avatars]
enabled = true
mode = "local"
```

Hosted mode uploads the cached icons to your CDN and points HTML to that base URL:

```toml
[markata-go.link_avatars]
enabled = true
mode = "hosted"
hosted_base_url = "https://cdn.example.com/markata/link-avatars"
```
