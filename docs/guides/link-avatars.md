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

This will add a 16x16 pixel favicon icon before each external link using DuckDuckGo's icon service. Link avatars are on by default, so this block is only needed to change options.

## How It Works

The plugin supports three modes:

- **local** (default): the build downloads each icon once, keeps it in `.cache/link-avatars/`, and serves it from your site
- **hosted**: like local, but HTML points to a hosted base URL (CDN)
- **js**: a deferred script; the reader's browser asks the favicon service for each icon at runtime

### Why local is the default

In `js` mode every reader's browser sends the host of every external link on the page to the favicon service (DuckDuckGo by default). That tells a third party which pages your readers view and which links they see. In `local` mode only the build contacts the service, once per linked site, and readers load icons from your own site.

Local mode is built for slow or missing networks:

- Icons are cached in `.cache/link-avatars/` (`cache_dir`) and reused for 30 days, even after `output/` is deleted.
- A failed download is remembered, so a dead site does not cost a timeout on every build: 1 hour after a timeout or server error (`transient_negative_cache_ttl`), 1 day when the service has no icon (`negative_cache_ttl`).
- Only real ICO, PNG, GIF, JPEG, or WebP images up to 1 MiB are kept. SVG icons and pages such as a captive portal login are rejected.
- Downloads only connect to public addresses. This keeps a `service = "custom"` template such as `https://{host}/favicon.ico` from reaching hosts on your own network. Set `allow_private_hosts = true` to allow it.
- When the favicon service is unreachable, the build stops trying after a few failures and finishes quickly. Pages render without the missing icons and get them on a later build.

### Opting out

If your builds run without network access and you want avatars anyway, or you prefer the old behavior, set the browser mode:

```toml
[markata-go.link_avatars]
mode = "js"
```

To turn avatars off completely, set `enabled = false`.

### Upgrading from browser mode

- Rendered pages now point icons at your own site (`/assets/markata/link-avatars/<host>.<ext>`) instead of the favicon service. Deploy the `assets/markata/link-avatars/` directory with the rest of `output/`.
- In CI, cache `.cache/link-avatars/` (or all of `.cache/`) between builds. Without it, every CI build downloads every icon again. If your CI has no network access, set `mode = "js"`.

In all modes, the plugin applies the same ignore rules and uses the same CSS for sizing and positioning.

!!! note "Privacy: consider `local`"
    In `js` mode, every visitor's browser asks the icon service (for example `icons.duckduckgo.com`) for each linked site. That request tells the service which page the visitor is reading. In `local` mode the build fetches each icon once and your site serves it, so readers make no third-party request and the page loads no extra script. A future release plans to make `local` the default, after build-time icon fetches cache failures. Set `mode = "local"` now if your build machine has network access.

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

# Mode: "local", "hosted", or "js" (default: "local")
mode = "local"

# Hosted base URL for mode = "hosted"
# hosted_base_url = "https://cdn.example.com/markata/link-avatars"

# Icon cache and download limits (local/hosted modes)
cache_dir = ".cache/link-avatars"  # Kept between builds, outside output/
cache_ttl = 2592000                # Re-download icons after 30 days
negative_cache_ttl = 86400         # Retry "no icon" answers after 1 day
fetch_concurrency = 16             # Downloads in flight
fetch_per_host = 8                 # Downloads in flight against the favicon service (also caps fetch_concurrency)
transient_negative_cache_ttl = 3600 # Retry timeouts and server errors after 1 hour
allow_private_hosts = false        # Refuse loopback and private-network addresses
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

- **js mode**: a deferred script (it never blocks page parsing) with lazy favicon loading via Intersection Observer
- **local/hosted modes**: build-time caching, no runtime JS or external requests from the reader's browser
- **Icon cache** - local and hosted modes keep downloaded icons in `.cache/link-avatars/` (`cache_dir`), outside `output/`. A clean build copies them instead of downloading them again. Icons are refreshed after `cache_ttl` (30 days). A failed download is remembered for `negative_cache_ttl` (1 day); if a refresh fails, the old icon is kept
- **Bounded downloads** - each host's icon is downloaded once per build, with at most `fetch_concurrency` (16) downloads at a time and at most `fetch_per_host` (8) against the favicon service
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
        └── link-avatars/     # Icons used by pages (local/hosted modes)
            └── example.com.ico

.cache/
└── link-avatars/             # Downloaded icons kept between builds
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
