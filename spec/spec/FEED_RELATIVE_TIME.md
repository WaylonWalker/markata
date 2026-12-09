# Feed relative publication time

Refs #2250.

Default and article feed cards and simple lists keep semantic absolute dates without JavaScript. When source publication frontmatter (`publishdate`, `date`, `pubdate`, in that order) has a clock, posts younger than 30 elapsed days show compact seconds, minutes, hours or days. Minute-only input never shows seconds; date-only and unknown precision, future posts, and posts at least 30 days old retain absolute dates. Explicit midnight is a timestamp, not date-only. Reader-local exact date and time are accessible via native tooltip and the shared hover card (pointer, focus, touch). One visibility-aware timer schedules label boundaries and refreshes on HTMX swaps and view transitions.
