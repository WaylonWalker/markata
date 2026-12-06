---
title: Daily activity feeds
description: Browse busy feeds one publishing day at a time.
date: 2026-12-05
published: true
tags:
  - documentation
  - feeds
---

Enable the optional daily view in a feed configuration:

```toml
[[markata-go.feeds]]
slug = "activity"
views = ["default", "simple", "calendar", "daily"]
```

Daily opens the latest populated day at `/activity/daily/`. Use Newer, Older or Jump to day to browse populated dates. Each day contains at most 100 posts per page, with a total count and the compact media disclosure. The date-specific URL is shareable. The daily view requires HTML output and does not replace the primary feed.
