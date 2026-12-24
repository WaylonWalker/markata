---
title: Daily activity feeds
description: Browse busy feeds one publishing day at a time.
date: 2026-12-05
published: true
tags:
  - documentation
  - feeds
---

Browse high-volume feeds one publishing day at a time at `/<slug>/daily/`, with shareable date URLs, compact hourly headings, and zero-JavaScript pagination.

!!! abstract "What you'll do & what you get"
    Use this guide to enable `"daily"` in a feed's `views` list and understand hourly grouping, timezone offset labels, and pagination behavior.

Enable the optional daily view in a feed configuration:

```toml
[[markata-go.feeds]]
slug = "activity"
views = ["default", "simple", "calendar", "daily"]
```

Daily opens the latest populated day at `/activity/daily/`. Use Newer, Older or Jump to day to browse populated dates. Each day contains at most 100 posts per page, with a total count and the compact media disclosure. The date-specific URL is shareable. The daily view requires HTML output and does not replace the primary feed.

### Hourly activity

Daily groups consecutive posts under compact hourly headings (for example, 20:00 and 19:00), with counts for the rows on the current page. If a busy hour continues onto the next page, its heading repeats there. Posts without an authored clock appear under Time not specified; an explicitly authored midnight appears under 00:00. When a day mixes UTC offsets, every heading for that day shows its offset (for example, 10:00 -06:00), on every page of the day. Private posts in `include_private` feeds keep their authored clock. The timeline preserves newest-first order and works without JavaScript.
