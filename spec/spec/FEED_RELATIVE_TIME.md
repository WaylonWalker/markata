# Feed relative publication time

Refs #2250.

Default and article feed cards and simple lists keep semantic absolute dates without JavaScript. When source publication frontmatter (`publishdate`, `date`, `pubdate`, in that order) has a clock, posts younger than 30 elapsed days show compact seconds, minutes, hours or days. Minute-only input never shows seconds; date-only and unknown precision, future posts, and posts at least 30 days old retain absolute dates. Explicit midnight is a timestamp, not date-only. Each such `<time>` carries a native `title` with the exact authored timestamp for readers without JavaScript. When the script attaches the shared hover card (pointer, focus, touch) with the reader-local exact date and time, it moves that `title` to `data-hover-native-title` so tooltips do not stack. Private posts in `include_private` feeds keep their clock precision (see FEED_DAILY_ACTIVITY.md, Private posts). One visibility-aware timer schedules label boundaries and refreshes on HTMX swaps and view transitions.

## Layout stability

Swapping an absolute date for a shorter relative label MUST NOT move the rest
of the meta line. The script keeps the server text as an `aria-hidden`
`<span>` sizer and writes the label into a second `<span>`. `main.css` makes
`time[data-feed-time-precision]` an inline grid with both spans in one cell
and the sizer `visibility: hidden`, so the box keeps the absolute date's width
from the server render onward and screen readers hear only the label.
