---
title: Relative feed timestamps
description: Understand recent publication times in default feeds.
date: 2026-12-05
published: true
tags:
  - documentation
  - feeds
---

Recent posts with a clock in `date`, `publishdate`, or `pubdate` display elapsed time, for example `30s ago`, `30min ago`, or `2d ago`. Hover, focus or tap the timestamp for the exact local time. A date without a clock stays absolute, as do future posts and posts at least 30 days old. Use an RFC3339 timestamp such as `2026-12-05T10:22:30-06:00` for seconds precision. Without JavaScript the original absolute date remains available, and the exact authored timestamp appears as a native tooltip.
