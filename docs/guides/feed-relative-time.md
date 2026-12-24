---
title: Relative feed timestamps
description: Understand recent publication times in default feeds.
date: 2026-12-05
published: true
tags:
  - documentation
  - feeds
---

Display human-friendly elapsed timestamps (`30s ago`, `30min ago`, `2d ago`) for recent posts in default feeds, with exact local time on hover/focus/tap and a zero-JavaScript absolute fallback.

!!! abstract "What you'll do & what you get"
    Use this guide to learn which frontmatter date fields trigger relative timestamps, how to get seconds precision with RFC3339, and when dates stay absolute.

Recent posts with a clock in `date`, `publishdate`, or `pubdate` display elapsed time, for example `30s ago`, `30min ago`, or `2d ago`. Hover, focus or tap the timestamp for the exact local time. A date without a clock stays absolute, as do future posts and posts at least 30 days old. Use an RFC3339 timestamp such as `2026-12-05T10:22:30-06:00` for seconds precision. Without JavaScript the original absolute date remains available, and the exact authored timestamp appears as a native tooltip.
