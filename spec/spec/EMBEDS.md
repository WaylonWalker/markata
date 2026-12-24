# Embeds Plugin Specification

The embeds plugin enables rich embedding of both internal posts and external URLs within markdown content.

## Overview

The embeds plugin processes two types of embed syntax:

1. **Internal embeds** (`![[slug]]`) - Embed another post from the same site as a preview card
2. **External embeds** (`![embed](url)`, `[!embed](url)`, or `![[https://url]]`) - Embed external URLs with rich metadata (oEmbed + Open Graph)

## Automatic link-post destinations

Posts with `template: link`, `bookmark`, `stars`, or `til` and a valid
HTTP(S) `link` frontmatter field (or `url` alias) automatically render an
external preview before the authored body. This applies even when the body
is empty. When the body already contains an embed for that destination,
or a standalone URL handled by the render-stage URL plugins, no additional
preview is generated. The destination is included in the transform-cache
key so editing frontmatter invalidates stale previews.

The post page and feed link card must retain the site's own permalink,
and expose a separate, visible, accessible link to the original destination
with `u-bookmark-of` attribution. Do not fetch private destinations.
A missing/invalid URL or unavailable metadata must not break the build.

## Syntax

### Internal Embeds

```markdown
![[slug]]           # Basic internal embed
![[slug|Title]]     # Custom display title
```

### External Embeds

```markdown
![embed](https://example.com/article)         # External embed with OG metadata
![embed](https://example.com/article|card)    # External embed with mode/class options
[!embed](https://example.com/article)         # Bracket-style external embed
[!embed](https://example.com/article|hover)   # Bracket-style with options
![[https://example.com/article]]              # Obsidian-style external embed
![[https://example.com/article|Title]]        # Obsidian-style with custom title
![[https://example.com/article|Title|center]] # Obsidian-style with classes
```

Note: The alt text must be exactly `embed` to trigger external embedding. Regular images with other alt text are not affected.

Supported options (space-separated):
- `no_title`, `no_description`, `no_meta`
- `image_only`, `performance`, `hover`, `card`, `rich`
- `center`, `full_width`, `link`

## Configuration

```toml
[embeds]
enabled = true                                    # Enable/disable the plugin
internal_card_class = "embed-card"               # CSS class for internal cards
external_card_class = "embed-card embed-card-external"  # CSS class for external cards
fetch_external = true                            # Fetch OG metadata from external URLs
oembed_enabled = true                            # Enable oEmbed resolution
oembed_auto_discover = false                     # Discover oEmbed endpoints from HTML link tags
default_mode = "card"                            # Default embed mode
oembed_providers_url = "https://oembed.com/providers.json" # Providers list URL (empty disables)
resolution_strategy = "oembed_first"             # oembed_first | og_first | oembed_only
cache_dir = ".cache/embeds"                      # Cache directory for external metadata
cache_ttl = 604800                               # Cache TTL in seconds
negative_cache_ttl = 86400                       # Seconds a permanent failure (4xx) is remembered
transient_negative_cache_ttl = 3600              # Seconds a transient failure (timeout, 429, 5xx) is remembered
allow_private_hosts = false                      # Allow fetches to loopback/private/link-local addresses
providers_cache_ttl = 604800                     # Seconds providers.json stays fresh in cache_dir
fetch_concurrency = 32                           # Max metadata lookups in flight
fetch_per_host = 8                               # Max concurrent lookups for one host
timeout = 10                                     # HTTP timeout in seconds
fallback_title = "External Link"                 # Title when OG title is unavailable
show_image = true                                # Show OG images in external embeds

[embeds.providers]
giphy = { enabled = true, mode = "image_only" }
youtube = { enabled = true, mode = "rich" } # default
vimeo = { enabled = true }
tiktok = { enabled = true }
flickr = { enabled = true }
spotify = { enabled = true }
soundcloud = { enabled = true }
codepen = { enabled = true }
codesandbox = { enabled = true }
jsfiddle = { enabled = true }
observable = { enabled = true }
github = { enabled = true }
slideshare = { enabled = true }
prezi = { enabled = true }
speakerdeck = { enabled = true }
issuu = { enabled = true }
datawrapper = { enabled = true }
flourish = { enabled = true }
infogram = { enabled = true }
reddit = { enabled = true }
dailymotion = { enabled = true }
wistia = { enabled = true }
giphy = { enabled = true }
```

## Internal Embeds

### Behavior

1. The plugin looks up the target post by slug (case-insensitive)
2. If found, it generates an embed card with:
   - Linked title (from display text or post title)
   - Description (truncated to 200 characters)
   - Date (if available)
3. If not found, it adds a warning comment and preserves the original syntax

### Self-Reference Protection

A post cannot embed itself. Attempting to do so adds a warning comment:

```html
<!-- cannot embed self -->
![[self-slug]]
```

### Generated HTML

```html
<div class="embed-card">
  <a href="/target-post/" class="embed-card-link">
    <div class="embed-card-content">
      <div class="embed-card-title">Target Post Title</div>
      <div class="embed-card-description">Post description...</div>
      <div class="embed-card-meta">Jan 15, 2024</div>
    </div>
  </a>
</div>
```

## External Embeds

### Behavior

1. Validates the URL (must be http or https)
2. If the URL is a Hacker News discussion link, resolves the outbound article URL through the HN item API and uses that for metadata lookup and the main card target when available.
3. Resolves metadata using the configured strategy:
    - **oembed_first** (default): try oEmbed providers, fall back to OG
    - **og_first**: try OG, fall back to oEmbed providers
    - **oembed_only**: only use oEmbed (no OG fallback)
4. Caches metadata (configurable TTL)
5. Selects a mode (explicit option, provider override, oEmbed type default, or global default)
6. Generates an embed card with:
    - OG image (if available and enabled)
    - OG title (or fallback)
    - OG description (truncated)
    - Site name and domain

When HN normalization succeeds, the card should still show a secondary "Found on HN" link to the original discussion URL instead of hiding the source.

### Metadata Resolution

The plugin extracts:
- **oEmbed**: title, provider name, thumbnail URL (if available). `width` and
  `height` may be JSON numbers (as YouTube sends them) or strings; both are
  accepted
- **Open Graph**: `og:title`, `og:description`, `og:image`, `og:site_name`

For GitHub Gist, the oEmbed resolver fetches the gist JSON and renders the
first file as a code block using the site's code theme. The HTML includes
the gist filename and links back to the gist. Code content is escaped and
rendered as a plain code block (not a script embed).

### Modes

Embed modes control how external content is rendered:

- `card` (default): image + title + description + domain
- `rich`: full oEmbed HTML (iframes, scripts). For YouTube providers, rich uses Lite YouTube embeds by default.
- `performance`: image only, no text
- `hover`: image preview, loads embed HTML on hover
- `image_only`: image-only rendering (useful for photo providers)

### oEmbed Providers (Phase 2)

Supported providers include Phase 1 plus additional Phase 2 providers:

- YouTube (`https://www.youtube.com/oembed`)
- Vimeo (`https://vimeo.com/api/oembed.json`)
- TikTok (`https://www.tiktok.com/oembed`)
- Flickr (`https://www.flickr.com/services/oembed/`)
- Spotify (`https://open.spotify.com/oembed`)
- SoundCloud (`https://soundcloud.com/oembed`)
- CodePen (`https://codepen.io/api/oembed`)
- CodeSandbox (`https://codesandbox.io/oembed`)
- JSFiddle (`https://jsfiddle.net/services/oembed/`)
- Observable (`https://api.observablehq.com/oembed`)
- GitHub Gist (`https://github.com/services/oembed`)
- SlideShare (`https://www.slideshare.net/api/oembed/2`)
- Prezi (`https://prezi.com/services/oembed/`)
- Speaker Deck (`https://speakerdeck.com/oembed.json`)
- Issuu (`https://issuu.com/oembed`)
- Datawrapper (`https://api.datawrapper.de/v3/oembed/`)
- Flourish (`https://app.flourish.studio/api/v1/oembed`)
- Infogram (`https://infogram.com/oembed`)
- Reddit (`https://www.reddit.com/oembed`)
- Dailymotion (`https://www.dailymotion.com/services/oembed`)
- Wistia (`https://fast.wistia.com/oembed.json`)
- GIPHY (`https://giphy.com/services/oembed`)

Falls back to `<title>` and `<meta name="description">` if OG tags are missing.

### Caching

External metadata is cached as JSON files:
- Location: `.cache/embeds/` (configurable)
- File name: SHA-256 hash of URL (first 8 bytes) + source suffix (`-oembed` or `-og`)
- Expiration: configurable via `cache_ttl` (default 7 days)

The cache lives outside the build cache, so deleting `.markata-cache/` or
`output/` does not refetch metadata.

Each lookup follows these rules:

| Cache entry | Behavior |
|-------------|----------|
| Positive, younger than `cache_ttl` | Used, no request |
| Positive, older than `cache_ttl` | Refreshed. If the refresh fails, the expired entry is used (stale-if-error) and `retry_at` is recorded in it |
| Positive, older than `cache_ttl`, `retry_at` in the future | Expired entry used, no request |
| Failure, `retry_at` in the future | Fallback card, no request |
| None, or failure past `retry_at` | Fetched. A failure writes a failure entry (`"failed": true`) |

`retry_at` is the failure time plus `transient_negative_cache_ttl` (default
1 hour) for transient failures (transport errors, timeouts, HTTP 408, 429,
and 5xx), or plus `negative_cache_ttl` (default 1 day) for other failures
(4xx, malformed responses, refused private addresses). Cache files are
replaced atomically (write to a temporary file, then rename).

A failure is a transport error, a timeout, or a non-200 status after
retries. An oEmbed provider failure and an Open Graph failure are cached
separately. Entries written by older versions that hold only the fallback
title and no `source` are treated as failure entries.

#### providers.json

The list at `oembed_providers_url` is downloaded at most once per
`providers_cache_ttl` (default 7 days) and stored as
`{cache_dir}/oembed-providers.json` with the URL and fetch time. Behavior:

- A fresh cached copy is used without a request, including offline.
- When the copy is older than the TTL, it is downloaded again. If that
  fails, the expired copy is used and the download is not retried for
  `negative_cache_ttl`.
- Without any cached copy, a failed download is remembered for
  `negative_cache_ttl` in the running process; embeds fall back to the
  built-in providers.
- Concurrent lookups share one download. Wildcard schemes are compiled once
  when the list is loaded.

### Remote fetching

Before rewriting posts, the transform collects every external embed URL (and
link-post destination) outside code, removes duplicates, and resolves each
URL once:

- At most `fetch_concurrency` (default 32) lookups run at once.
- At most `fetch_per_host` (default 8) lookups run at once for URLs on one
  host (host name compared case-insensitively, without a leading `www.`).
  A busy host does not block lookups for other hosts.
- Each request has the `timeout` limit. HTTP 429, 502, 503, and 504 and
  dropped connections are retried up to two times with exponential backoff
  and jitter (250 ms base, 2 s cap, `Retry-After` honored up to the cap).
  Timeouts, refused connections, unknown hosts, and other statuses are not
  retried.
- Results are reused by every post in the same build.

`fetch_concurrency` and `fetch_per_host` do not change output and are not
part of the transform cache key.

#### Private addresses

Metadata requests connect only to public addresses. After DNS resolution,
every connection (including those opened for redirects) to a loopback,
private (RFC 1918), IPv6 unique-local, link-local, multicast, or
unspecified address is refused, so a hostname that resolves or rebinds to
an internal service cannot be reached. A refused URL gets the fallback card
and a failure entry with `negative_cache_ttl`. Connections to a proxy set in
`HTTP_PROXY`/`HTTPS_PROXY` are allowed; the proxy resolves the target.
`allow_private_hosts = true` turns the check off, for example for a site
that embeds an intranet page.

#### Placeholder hosts

No request is made for a URL whose host can never be a real server. These
URLs get the fallback card and no cache entry:

- an empty host or a single-label name other than `localhost` (for example
  `https://url/`)
- a malformed label
- `example.com`, `example.net`, `example.org` and their subdomains, and the
  `.example`, `.invalid`, and `.test` top-level domains (RFC 2606, RFC 6761)

IP addresses and `localhost` are fetched normally. A URL whose oEmbed
provider endpoint is a real host still resolves through that provider.

Example cache file:
```json
{
  "title": "Article Title",
  "description": "Article description",
  "image": "https://example.com/og-image.jpg",
  "site_name": "Example Site",
  "type": "article",
  "fetched_at": 1705350000,
  "source": "oembed"
}
```

### Generated HTML

```html
<div class="embed-card embed-card-external">
  <a href="https://example.com/article" class="embed-card-link" target="_blank" rel="noopener noreferrer">
    <div class="embed-card-image">
      <img src="https://example.com/og-image.jpg" alt="" loading="lazy">
    </div>
    <div class="embed-card-content">
      <div class="embed-card-title">Article Title</div>
      <div class="embed-card-description">Article description...</div>
      <div class="embed-card-meta">Example Site &middot; example.com</div>
    </div>
  </a>
</div>
```

### YouTube oEmbed (Lite YouTube)

When a YouTube oEmbed resolves in rich mode, markata-go renders a Lite YouTube embed by default:

```html
<lite-youtube videoid="VIDEO_ID" title="Video Title" playlabel="Play: Video Title"></lite-youtube>
```

The Lite YouTube CSS/JS assets are loaded only when needed and follow the vendor assets mode
(`assets.mode`) for CDN vs self-hosted paths.

## Code Block Protection

Embed syntax inside fenced code blocks and inline code spans is preserved,
is not processed, and never causes a request. This applies to internal,
attachment, and external embeds.

- **Fenced code blocks**: a line of three or more backticks or tildes,
  indented at most 3 spaces relative to its container: the document, the
  content column of the enclosing list item, or after blockquote markers
  (`>`). A fence may follow a list marker. A more indented fence-like line
  belongs to an indented code block or paragraph and does not open a fence.
  A backtick fence's info string cannot contain backticks. The block ends
  at a line with a run of the same character at least as long, indented at
  most 3 spaces relative to the container, with only whitespace after it.
  An unclosed fence ends where its container ends: at a non-blank line
  indented less than the list item's content column, or at a line with
  fewer blockquote markers. Only an unclosed fence at document level runs
  to the end of the post. Backticks inside the block do not end it.
- **Inline code spans**: a run of N backticks up to the next run of exactly
  N backticks. A span does not cross a blank line. A backslash-escaped
  backtick does not open a span. A backtick run without a match is text.

Code ranges are found once from the authored Markdown, before any embed is
replaced.

```markdown
Normal embed: ![[my-post]]

Inline example: `![[https://example.com/post]]`

` ` `
Code example: ![[my-post]]
` ` `
```

## Lifecycle Stage

The embeds plugin runs in the **Transform** stage with `PriorityEarly` (-100), ensuring it processes content before:
- Wikilinks plugin
- Table of Contents extraction
- Jinja-MD processing

## Error Handling

| Scenario | Behavior |
|----------|----------|
| Internal embed not found | Warning comment + original syntax preserved |
| Self-reference | Warning comment + original syntax preserved |
| External URL invalid | Original syntax preserved |
| Obsidian external URL invalid | Original syntax preserved |
| External fetch fails | Uses an expired cached entry if one exists, else fallback title, no image; failure cached for `negative_cache_ttl` |
| Placeholder host (`https://url/`, `example.com`) | Fallback title, no request, no cache entry |
| oEmbed provider disabled | Treat as matched, fall back if allowed |
| oEmbed discovery disabled | Treat as not matched |
| External timeout | Uses fallback title, no image |

## CSS Classes

| Class | Purpose |
|-------|---------|
| `.embed-card` | Base container |
| `.embed-card-external` | External embed modifier |
| `.embed-card-link` | Clickable anchor |
| `.embed-card-image` | Image container (external only) |
| `.embed-card-content` | Text content wrapper |
| `.embed-card-title` | Title element |
| `.embed-card-description` | Description element |
| `.embed-card-meta` | Metadata (date, domain) |

## Performance Considerations

1. **Caching** - External metadata is cached to avoid repeated HTTP requests; failures are cached for `negative_cache_ttl`
2. **Timeout** - Configurable HTTP timeout (default 10s) prevents slow builds; timeouts are not retried
3. **Concurrent Processing** - Unique URLs are resolved with bounded global and per-host concurrency before posts are processed concurrently
4. **Body Limit** - External pages are limited to 1MB to prevent memory issues
5. **Disable Fetching** - Set `fetch_external = false` to skip OG HTTP requests entirely
6. **Disable oEmbed** - Set `oembed_enabled = false` or use `oembed_only` to avoid OG fallback
7. **Auto-Discovery** - Set `oembed_auto_discover = true` to discover endpoints via HTML link tags

## Related Features

- **Wikilinks** (`[[slug]]`) - Simple internal links without preview cards
- **One-line Links** - Automatic link card for standalone URLs
- **Link Collector** - Tracks outlinks for backlink generation
