# Media Link Chips Specification

## Purpose

Allow a site to label links to selected canonical services as compact chips in
rendered post HTML. The feature is opt-in and uses only the configured host and
route list; it does not request remote metadata.

## Configuration

The feature is configured under `[markata-go.media_link_chips]`:

- `enabled` is a boolean and defaults to `false`.
- `providers` is a map of provider tables.
- Each provider has a canonical `host`, a visible `label`, and one or more
  `paths`.
- A path ending in `/` matches that path prefix. Other paths match that exact
  route and child routes.

Each provider host MUST be a hostname only: no scheme, user info, port, path,
query, fragment, trailing dot, or wildcard. Each configured path MUST start
with one `/` and MUST NOT include a query, fragment, or backslash.

## URL Matching

The plugin MUST annotate a link only when all of these conditions hold:

1. The URL parses as an absolute HTTPS URL.
2. The URL has no user info and has no explicit port other than `443`.
3. The parsed hostname exactly matches one configured provider host.
4. The escaped path matches one configured provider path.
5. The path has no encoded characters or `.`/`..` segment.

Matching MUST be case-insensitive for hostnames and case-sensitive for paths.
Queries and fragments do not affect the match. Redirects and subdomains do not
inherit a provider match.

## Render Behavior

- The render stage MUST annotate matching anchors in `Post.ArticleHTML` with
  `data-media-link-chip` (provider name) and
  `data-media-link-chip-label` (configured label).
- Existing anchor content and destination MUST remain unchanged.
- Links that do not match a configured provider MUST remain byte-for-byte
  unchanged.
- Private and skipped posts MUST not be annotated.
- Feed cards that render post excerpts MUST carry the same attributes because
  they use the rendered post HTML.
- The plugin MUST NOT fetch pages, favicons, or other network resources.
- The default theme MAY style these attributes; sites can also style them in
  their own CSS.

## Example

```toml
[markata-go.media_link_chips]
enabled = true

[markata-go.media_link_chips.providers.listen]
host = "listen.waylonwalker.com"
label = "Listen"
paths = ["/articles/"]
```
