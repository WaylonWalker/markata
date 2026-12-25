# Link Avatars Specification

This document specifies the built-in `link_avatars` plugin.

## Goal

Add small favicon/avatar icons next to external links to improve visual identification of link destinations. The feature supports both client-side and build-time modes.

## Lifecycle

- **Stage:** `configure` (reads config, injects head tags), `render` (build-time injection), `write` (generates assets)
- **Determinism:** Build output is deterministic; build-time modes cache icons and reuse them across builds.

## Configuration

Configuration is namespaced under the top-level `markata-go` section.

```toml
[markata-go.link_avatars]
enabled = true

# Mode: "local" (default), "hosted", or "js"
# js: client-side enhancement (deferred script); each visitor's browser fetches favicons
# local: build-time caching, HTML points to site-relative icons
# hosted: build-time caching, HTML points to hosted_base_url
mode = "local"

# CSS selector for links to enhance (default: "a[href^='http']")
selector = "a[href^='http']"

# Avatar service provider (default: "duckduckgo")
# Options: "duckduckgo", "google", "custom"
service = "duckduckgo"

# Custom template URL (only used when service = "custom")
# Supports placeholders: {origin}, {host}
# template = "https://my-service.com/favicon?domain={host}"

# Domains to exclude from avatar display
ignore_domains = ["example.com", "localhost"]

# Full origins to exclude (includes protocol)
ignore_origins = ["https://example.com"]

# CSS selectors to exclude from processing
ignore_selectors = [".no-avatars", "#nav", "a.no-avatar"]

# CSS classes to exclude (links with these classes are skipped)
ignore_classes = ["no-avatar", "internal-link"]

# Element IDs to exclude (links inside elements with these IDs are skipped)
ignore_ids = ["site-nav", "footer-links"]

# Avatar size in pixels (default: 16)
size = 16

# Position of the avatar relative to link text (default: "before")
# Options: "before", "after"
position = "before"

# Hosted base URL for mode = "hosted"
# hosted_base_url = "https://cdn.example.com/markata/link-avatars"

# Icon cache and download limits (local/hosted modes)
cache_dir = ".cache/link-avatars"   # Persistent icon cache, outside output
cache_ttl = 2592000                 # Seconds a downloaded icon is reused (30 days)
negative_cache_ttl = 86400          # Seconds a permanent failure (4xx, too large) is remembered (1 day)
transient_negative_cache_ttl = 3600 # Seconds a transient failure (timeout, 429, 5xx, non-image) is remembered (1 hour)
allow_private_hosts = false         # Allow downloads from loopback/private/link-local addresses
fetch_concurrency = 16              # Max icon downloads in flight
fetch_per_host = 8                  # Max concurrent downloads from one favicon service host
```

### Fields

| Field | Type | Default | Description |
|-------|------|---------|-------------|
| `enabled` | bool | `true` | Enable/disable the plugin |
| `mode` | string | `"local"` | Avatar mode: "local", "hosted", or "js" |
| `selector` | string | `"a[href^='http']"` | CSS selector for links to enhance |
| `service` | string | `"duckduckgo"` | Avatar service: "duckduckgo", "google", "custom" |
| `template` | string | `""` | Custom URL template (when service="custom") |
| `ignore_domains` | []string | `[]` | Domains to skip (e.g., `["example.com"]`) |
| `ignore_origins` | []string | `[]` | Full origins to skip (e.g., `["https://example.com"]`) |
| `ignore_selectors` | []string | `[]` | CSS selectors to skip |
| `ignore_classes` | []string | `[]` | Classes to skip |
| `ignore_ids` | []string | `[]` | Element IDs to skip |
| `size` | int | `16` | Avatar icon size in pixels |
| `position` | string | `"before"` | Position: "before" or "after" link text |
| `hosted_base_url` | string | `""` | Base URL for hosted mode assets |
| `cache_dir` | string | `".cache/link-avatars"` | Persistent icon cache (local/hosted modes) |
| `cache_ttl` | int | `2592000` | Seconds a downloaded icon is reused before it is downloaded again |
| `negative_cache_ttl` | int | `86400` | Seconds a permanent download failure is remembered |
| `transient_negative_cache_ttl` | int | `3600` | Seconds a transient download failure is remembered |
| `allow_private_hosts` | bool | `false` | Allow downloads from loopback, private, link-local, and unique-local addresses |
| `fetch_concurrency` | int | `16` | Maximum icon downloads in flight |
| `fetch_per_host` | int | `8` | Maximum concurrent downloads from one favicon service host. With one service host (the default), this also caps `fetch_concurrency` |

### Service Templates

| Service | URL Template |
|---------|--------------|
| `duckduckgo` | `https://icons.duckduckgo.com/ip3/{host}.ico` |
| `google` | `https://www.google.com/s2/favicons?domain={host}&sz={size}` |
| `custom` | User-provided template |

## Behavior

1. **Link Selection**: Links matching the `selector` (default: external links starting with `http`).

2. **Same-Origin Skip**: Links pointing to the same origin as the configured site URL are skipped. If no site URL is configured, only the explicit ignore rules apply.

3. **Local-Host Skip**: Links whose host is only reachable from the reader's own machine are always skipped, in every mode and without configuration. Public favicon services cannot resolve these hosts, so an avatar request would always fail (for example, `https://icons.duckduckgo.com/ip3/localhost.ico` returns 404 and logs a browser console error). Local-only hosts are:
   - `localhost` and any subdomain of `localhost` (for example, `app.localhost`), case-insensitive, with or without a trailing dot
   - IPv4 loopback addresses (`127.0.0.0/8`) and the IPv4 unspecified address `0.0.0.0`
   - IPv6 loopback (`::1`) and unspecified (`::`) addresses

   In js mode the skip runs in the browser before an avatar URL is assigned, so the reader's browser never requests the icon. In local/hosted mode the skip runs before the build downloads an icon.

4. **Ignore Rules Applied**: Links are filtered out based on:
   - Domain matches `ignore_domains`
   - Origin matches `ignore_origins`
   - Link matches any `ignore_selectors`
   - Link has any class in `ignore_classes`
   - Link is inside an element with ID in `ignore_ids`
   - Link contains an `img` or `picture` element

5. **Avatar Injection**:
   - **js mode**: client-side JavaScript sets `data-favicon`, `--favicon-url`, and `has-avatar` classes at runtime.
   - **local/hosted mode**: build-time HTML injection sets `data-favicon`, `--favicon-url`, and `has-avatar` classes.

6. **CSS Styling**: The generated CSS uses `::before` or `::after` pseudo-elements to display the favicon using `background-image`.

7. **Build-Time Caching** (local/hosted): Favicons are downloaded at most once per link host per build and stored in `cache_dir` (default `.cache/link-avatars/`), outside the output directory, so a build with an empty output directory does not download them again. Used icons are copied to `assets/markata/link-avatars/`; an output file that already holds the same bytes is not rewritten. Lookup order for each host:
   1. An icon in `cache_dir` younger than `cache_ttl` (by file modification time) is used.
   2. An icon already in the output from a build before `cache_dir` existed is copied into `cache_dir` with its modification time, and used.
   3. A failure marker (`{host}.missing` in `cache_dir`) skips the request while it is younger than `transient_negative_cache_ttl` (transient marker) or `negative_cache_ttl` (permanent marker). An expired icon from `cache_dir` is used if there is one; otherwise the link gets no avatar.
   4. Otherwise the icon is downloaded. On failure, a failure marker is written, and an expired icon from `cache_dir` is still used (stale-if-error). A successful download removes the marker.

   `{host}` is the file name stem: the host in ASCII (punycode) form, lower-cased, with characters other than letters, digits, dots, and hyphens replaced by hyphens. Lookups are keyed by this stem, so hosts that differ only in case share one download.

   **Accepted icons:** only a 2xx response of at most 1 MiB whose bytes are an ICO, PNG, GIF, JPEG, or WebP image (detected from the content, not the `Content-Type` header) is stored and published, with the extension of the detected type. SVG is never accepted, because an SVG served from the site origin can run script when its URL is opened. A larger body is a permanent failure. A body that is not a supported image (for example a captive portal page) is a transient failure. A cached or previously published file whose bytes do not match its extension is discarded and downloaded again.

   **Failure kinds:** transient failures are transport errors, timeouts, HTTP 408, 429, 5xx, and non-image bodies; they write a transient marker. Permanent failures are other 4xx responses, oversized bodies, and refused private addresses; they write a permanent marker.

   **Private addresses:** downloads connect only to public addresses. After DNS resolution, every connection (including redirects) to a loopback, private, unique-local, link-local, multicast, or unspecified address is refused. This matters for `service = "custom"` templates such as `https://{host}/favicon.ico`, which would otherwise request every authored host. Connections to an environment proxy are allowed. `allow_private_hosts = true` turns the check off.

   Failure markers are never written to the output directory.

8. **Download Scheduling** (local/hosted): Before HTML is rewritten, the plugin tokenizes the posts that need processing and collects the hosts of `<a>` links with absolute `http(s)` `href` values that are not already decorated, do not carry an `ignore_classes` class, and do not contain an `img` or `picture` element. It applies the host-level skip rules (same origin, local-only hosts, `ignore_domains`, `ignore_origins`) and downloads each host's icon once. Text that only looks like a link, such as escaped HTML in a code sample, is not collected. At most `fetch_concurrency` downloads run at once and at most `fetch_per_host` run at once against one favicon service host (for `duckduckgo`, all downloads go to `icons.duckduckgo.com`). HTTP 429, 502, 503, and 504 and dropped connections are retried up to two times with exponential backoff; timeouts are not retried. Hosts that only appear on links that the selector, `ignore_selectors`, or `ignore_ids` skip may be downloaded into `cache_dir`, but are not copied to the output. Links the rewrite decorates that this pass did not predict are downloaded during the rewrite, once per host.

9. **Default Mode and Privacy**: The default mode is `local`. In `js` mode each reader's browser sends every linked host to the favicon service; in `local` and `hosted` modes only the build contacts it. An empty `mode` also means `local`. `mode = "js"` remains available as an opt-out.

10. **Final HTML Caching** (local/hosted): A post's decorated HTML is stored in the build cache only when no icon lookup for it failed transiently. Transient failures are transport errors, timeouts, HTTP 408, 429, and 5xx, and downloads skipped by an open circuit. A 4xx response means the service has no icon; that HTML is final. A post that is not cached is decorated again on the next build.

11. **Restoring Icons** (local/hosted): Before reusing a post's cached HTML, the plugin checks that every icon it references (its `data-favicon` URLs under the icon base URL) exists in `assets/markata/link-avatars/`, copying missing files from `cache_dir`. If an icon is in neither place, the post is decorated again instead of restoring links to missing files.

12. **Offline Builds**: After 3 consecutive transient download failures from one favicon service host (no HTTP response, 408, 429, 5xx, or a non-image body), the remaining downloads from that host are skipped for the rest of the build. Skipped hosts get no failure marker and their posts are not cached as final, so the next build tries again. A build without network access therefore makes only a few requests and finishes without waiting for one timeout per link host.

## Generated Output

When enabled, the plugin generates:

- `{output_dir}/css/link-avatars.css` - Minimal CSS styles
- `{output_dir}/js/link-avatars.js` - Client-side JavaScript (js mode only)
- `{output_dir}/assets/markata/link-avatars/{host}.ico` - Cached icons (local/hosted modes)

And injects into the HTML `<head>` (js mode):

```html
<link rel="stylesheet" href="/css/link-avatars.css">
<script src="/js/link-avatars.js" defer></script>
```

The script MUST be deferred (`models.ScriptTag{Defer: true}`); it never blocks
HTML parsing. For local/hosted modes, only the CSS link is injected.

### Default mode and visitor privacy

The default mode is `js`, loaded with `defer` so it never blocks parsing. In
`js` mode every visitor's browser requests `icons.duckduckgo.com` (or the
configured service) for each linked host, which tells that service which
pages the visitor reads. Build-time modes (`local`, `hosted`) fetch each icon
once, at build time, and serve it from the site, so a page view makes no
third-party request.

Planned change: the default moves to `local` for this privacy reason once
build-time fetches cache failures (network errors, timeouts and 5xx
responses) and deduplicate concurrent requests per host. Until then an
unreachable favicon host would delay every build, so `local` stays opt-in.

### JavaScript Behavior (js mode)

The JavaScript:
- Runs on `DOMContentLoaded`
- Finds links matching the selector
- Filters based on ignore rules, same-origin links, and local-only hosts
- Sets `data-favicon` attribute and `--favicon-url` CSS variable
- Adds `has-avatar` class
- Handles lazy loading via Intersection Observer for performance

### CSS Styling

The CSS:
- Uses `::before` or `::after` pseudo-element
- Sets `background-image: var(--favicon-url)`
- Applies appropriate sizing and spacing
- Includes fallback for failed favicon loads (hide the pseudo-element)

## Error Handling

- If the plugin is disabled (`enabled = false`), it does nothing.
- Without network access, the build still succeeds: see Offline Builds.
- If output directories cannot be created or files cannot be written, the plugin returns an error.
- Invalid favicon URLs gracefully fail (favicon simply doesn't display).
- Network errors for favicon fetches do not stop the build; affected links render without avatars.

## Example Usage

### Minimal Configuration

```toml
[markata-go.link_avatars]
enabled = true
```

### Customized Configuration

```toml
[markata-go.link_avatars]
enabled = true
service = "google"
size = 14
position = "after"
ignore_domains = ["localhost", "127.0.0.1"]
ignore_classes = ["no-favicon", "plain-link"]
ignore_selectors = ["nav a", ".footer a"]
```

### Build-Time Local Mode

```toml
[markata-go.link_avatars]
enabled = true
mode = "local"
service = "duckduckgo"
```

### Build-Time Hosted Mode

```toml
[markata-go.link_avatars]
enabled = true
mode = "hosted"
hosted_base_url = "https://cdn.example.com/markata/link-avatars"
```

### Custom Service

```toml
[markata-go.link_avatars]
enabled = true
service = "custom"
template = "https://favicon.splitbee.io/?url={origin}"
```

## CSS Customization

Users can override the default styles:

```css
/* Custom avatar styling */
a.has-avatar::before {
  margin-right: 0.5em;
  opacity: 0.8;
  border-radius: 2px;
}

/* Hide avatars in specific contexts */
.prose a.has-avatar::before {
  display: none;
}
```
