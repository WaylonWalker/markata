# Feed media inventory

Expose a quiet, optional media inventory in default cards. Count distinct source assets from canonical rendered content and relevant frontmatter; do not count resize variants or video posters as extra media. The disclosure must be accessible on hover, keyboard and touch, with no per-card requests. Gallery count is separate from its member assets. Text-only posts have no indicator. Refs #2251.

External embed cards (`data-markata-embed="true"`) belong to the linked page: their preview images are not counted as images. Each card counts once as an embed, unless its own iframe or video was already counted.

The icon is followed by the total of the displayed categories (including each gallery as a collection alongside its distinct member images). A post with six images, one video, two models and one gallery shows 10. The details use a stable category order, right-aligned counts, pointer hover and native keyboard/touch disclosure.
