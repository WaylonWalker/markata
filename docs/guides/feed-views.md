---
title: "Feed Views"
description: "Choose default, simple, calendar, shorts, and daily presentations globally or per feed"
date: 2026-10-02
published: true
tags:
  - documentation
  - feeds
---


Choose how each feed presents its posts—built-in **`default`**, **`simple`**, and **`calendar`** views plus opt-in **`shorts`** and **`daily`** views—globally via `[markata-go.feed_defaults]` or per feed.

!!! abstract "What you'll do & what you get"
    Use this complete reference to enable or disable alternate feed views globally or per feed, configure full-screen `shorts` players, and pick adaptive HTML layouts for feeds.

## Jump to a Section

::: md-table

| Section | What it covers | Jump to |
|---|---|---|
| Global & Per-Feed Views | Configuring `views` in `[markata-go.feed_defaults]` and `[[markata-go.feeds]]` | [Shorts view](#shorts-view) |
| Adaptive Layouts | Responsive card/grid layout options for HTML feeds | [Adaptive HTML layouts](#adaptive-html-layouts) |

:::

Built-in feeds expose three presentation views by default: `default`, `simple`, and `calendar`. Two views are opt-in: `shorts` adds a full-screen photo/video player, and `daily` publishes one page per publishing day under `/<feed>/daily/` (see [Daily activity feeds](/docs/guides/feed-daily-activity/)).
`default` is the feed's normal card/grid page and is always required. `simple` is the compact
`/simple/` page, and `calendar` is the interactive `?view=calendar` peer view.

To disable an alternate view for every feed, set site-wide feed defaults:

```toml
[markata-go.feed_defaults]
views = ["default", "calendar"]
```

A feed can override that set:

```toml
[[markata-go.feeds]]
slug = "notes"
views = ["default", "simple"]
```

Omitting `views` inherits the site defaults. Unknown view names are configuration errors, and an
explicit list must include `default`. Disabling `simple` also stops Markata from generating that
feed's `/simple/` HTML output even when `formats.simple_html` is enabled. Disabling `calendar`
removes Calendar controls and avoids loading its CSS, JavaScript, and hidden calendar source data.
Output-format settings for RSS, Atom, JSON, Markdown, text, and sitemaps are independent of views.

An empty list is invalid. Config overlays replace the view list rather than
adding to it. Keep `default` in every explicit list. Rebuilding after disabling
Simple removes its stale generated `/simple/` pages.

See [feed configuration](/docs/guides/configuration/) and [the feed guide](/docs/guides/feeds/)
for pagination and output-format options.

## Shorts view

The Shorts presentation uses the existing feed's selected posts and sort order, without copying the filter. To enable it for a Shots gallery:

```toml
[[markata-go.feeds]]
slug = "shots"
views = ["default", "simple", "calendar", "shorts"]
shorts_path = "/shorts/"

[markata-go.feeds.templates]
html = "feed-photo-grid.html"
```

The grid remains at `/shots/`, and the full-screen player is available at
`/shorts/`. A URL fragment such as `#id=shots%2Fdog` identifies an individual
post. The reader traverses the complete feed using static JSON chunks,
independent of normal feed pagination. Only one video plays at a time;
surrounding posts are loaded as previews. The previous and next buttons stay
fixed at the right center of the screen, separate from the video controls. Use
`j`/`k` or the up/down arrows to move, Escape to return to the grid, Space to
play or pause a video, left/right arrows to seek five seconds, and `m` to mute
or unmute.

If not configured, the Shorts route defaults to `/<feed-slug>/shorts/`. Only enable Shorts on a feed that should expose a full-screen player.

## Adaptive HTML layouts

The main HTML feed can use `classic`, `editorial`, `gallery`, `reading`,
`timeline`, or `resources`. Select `auto` to choose from the feed's post
types. The default is **classic** to preserve existing sites.

```toml
[[markata-go.feeds]]
slug = "archive"
presentation = "editorial"

[[markata-go.feeds]]
slug = "ping"
presentation = "timeline"

[[markata-go.feeds]]
slug = "stars"
presentation = "resources"
```

Site-wide defaults may be set in `[markata-go.feed_defaults]` with
`presentation = "classic"` (or a different layout). A feed's own
`presentation` overrides that default.

`auto` chooses a specialized layout when at least 80% of eight or more
posts are photos, notes, links, or articles. Feeds with at least twelve
posts and three content types represented by two posts each use editorial
grouping. Smaller or unclassified feeds retain the classic view.
Custom HTML templates, such as `feed-photo-grid.html`, take precedence
over automatic layout detection.

### Opt-in CSS grid, masonry, and subgrid

The default theme also ships **CSS layout classes** for custom feed templates.
These are not `presentation` values: setting `presentation = "masonry"` or
`presentation = "grid"` is not supported. Use a feed template override when you
want these layouts instead of the built-in classic/editorial/etc. presentation.

In a customized `feed.html`, apply the same class to the outer `.feed.h-feed`
element **and** its inner `.posts.posts-list` element (keep the existing
pagination, calendar attributes, and card loop):

```html
<div class="feed h-feed feed-layout-grid">
  <!-- Keep the existing feed header and controls here. -->
  <div class="posts posts-list feed-layout-grid" id="posts-list">
    <!-- Render the existing card-router output here. -->
  </div>
</div>
```

Use `feed-layout-masonry` in both places to opt into native masonry instead.
The outer class disables the default single-column `.feed.h-feed` selector in
`feeds.css`; the inner class activates the layout rules in `cards.css`.
Applying the class to only one element does **not** reliably enable the layout.

Both classes also set the layout display on the element itself. Keep the outer
feed in normal block flow so its header, controls, posts list and pagination do
not become competing grid or masonry items. Add this rule to your custom theme
stylesheet, leaving the inner posts list to own the grid or masonry layout:

```css
.feed.h-feed.feed-layout-grid,
.feed.h-feed.feed-layout-masonry {
  display: block;
}
```

| Class | When supported | Progressive fallback |
| --- | --- | --- |
| `feed-layout-grid` | Responsive CSS grid columns | Grid still works without subgrid; cards use their normal internal layout |
| `feed-layout-masonry` | Native CSS masonry via `@supports (grid-template-rows: masonry)` | Cards remain in normal document flow when native masonry is unavailable |

On grid feeds, browsers supporting CSS subgrid align card headers, body/excerpts,
and metadata/footer into three shared row tracks. Subgrid is deliberately **not**
applied to masonry, because masonry packs items by height instead of aligning
rows. Both modes are CSS-only: no JavaScript masonry library or external asset
is required. Keep the original card markup and test the template at mobile and
desktop widths, including a browser without native masonry.

Editorial grouping uses Monday-start publishing weeks. Weekly headings show relative
calendar time (This week, Last week, 2 weeks ago, 2 months ago, 2 years ago)
with the exact week range as a smaller caption. Relative labels are rendered
at build time and refreshed in the browser so long-cached static pages remain
accurate without a rebuild. Dates and weekly grouping remain unchanged.
Articles are
emphasized, substantial links and video follow, and all photos from a
publishing week appear together in a single responsive gallery. One-photo
weeks also use the gallery layout rather than stretching a photo into a
full-width card. Each photograph retains its own publication date, caption,
and permalink, even when photos come from different days. Brief notes are
visually quieter. `featured: true` on a post explicitly elevates it
within its week. Each post retains its original HTML card and metadata.

Presentation never modifies RSS, Atom, JSON, Simple, Calendar, source
ordering, or the existing pagination boundaries. Weeks that span two
HTML pagination pages continue on the next page. JS-pagination feeds
keep classic markup because the JS paginator requires direct child cards.
