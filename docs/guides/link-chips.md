---
title: "Link Chips"
description: "Add compact labels to links on selected canonical services."
date: 2026-12-29
published: true
tags:
  - links
  - configuration
---

# Link Chips

Use media link chips when a site links to a small set of known apps and the
destination should be clear in posts and feed excerpts.

```toml
[markata-go.media_link_chips]
enabled = true

[markata-go.media_link_chips.providers.listen]
host = "listen.waylonwalker.com"
label = "Listen"
routes = ["/articles/{hex16-32}"]

[markata-go.media_link_chips.providers.brainrot]
host = "brainrot.waylonwalker.com"
label = "Brainrot"
routes = ["/video/{hex16}", "/boring"]
```

After a build, a matching link keeps its original destination and link text,
with `data-media-link-chip` and `data-media-link-chip-label` attributes for CSS
to style as a compact pill. Feed cards that render post excerpts carry the same
attributes.

`host` must be an exact hostname. Add only the public routes you want to mark.
A path ending in `/` matches that route prefix; a path without the final slash
matches the route and its child routes. Markata matches HTTPS links with no
credentials and no non-default port. Other URLs keep their existing HTML.

For exact public routes, use `routes` instead. A route without a placeholder
must match exactly. `{hex16}` matches exactly 16 hexadecimal characters and
`{hex16-32}` matches 16 through 32 hexadecimal characters in one path segment.
This keeps IDs canonical and prevents chips on child paths such as
`/video/<id>/extra`.

Markata does not fetch metadata or favicons for link chips. Their labels come
from your config, so the build is deterministic and works offline.

Style the generated attributes in your site CSS:

```css
a[data-media-link-chip] {
  display: inline-flex;
  align-items: center;
  gap: 0.4em;
  border: 1px solid currentColor;
  border-radius: 999px;
  padding: 0.1em 0.5em;
}

a[data-media-link-chip]::before {
  content: attr(data-media-link-chip-label);
  font-size: 0.7em;
  font-weight: 700;
  text-transform: uppercase;
}
```
