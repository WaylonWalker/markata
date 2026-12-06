# Daily activity feed view

Refs #2252.

Add an optional daily view alongside Posts, Simple and Calendar. Keep the primary feed unchanged. Group visibility-filtered feed posts by the same civil publication date used by the calendar. Display a complete day count and at most 100 compact rows per page, newest first, preserving feed order for equal timestamps. Undated posts remain in the normal feed. Daily routes should be stable and shareable, with a lightweight populated-day index, date jump, previous/next populated day, and pagination within busy days. Do not fetch the entire archive of posts to render a single day. Use server-rendered links and semantic times; enhance with relative time and media inventory when available. Provide responsive light/dark output, keyboard access, empty state, privacy/cache/output cleanup coverage and browser screenshots before merge.
