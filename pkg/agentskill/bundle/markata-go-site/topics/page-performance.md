# Investigating heavy generated pages

Run `markata-go build --clean`, then inspect
`output/.markata/page-weight.json` (honor a configured `output_dir`).
The array `pages` is sorted largest first. Focus on `kind: post`,
`findings`, and the byte breakdown rather than guessing from source CSS sizes.
Use the stable finding `code`, measured `bytes`, `budget_bytes`, and
`advice` to pick actionable work. Examples include duplicated post copies,
sidebar feed JSON, and optional inline application scripts.

The JSON measures **uncompressed emitted HTML source**, not actual network
transfer, render time, total asset bytes, or Lighthouse score. Verify
network/LCP/TBT/CLS separately. Prefer fixes in the static generator over
browser runtime work. Do not cut useful content to meet the budget.

Excalidraw scenes publish as content-addressed external SVG files under
`assets/visualizations/` with explicit `width`/`height`, so their bytes are
not in the HTML page-weight report. Measure SVG transfer bytes (including
embedded fonts), the SVG element/paint cost, and browser CLS separately. Do
not claim that image dimensions alone certify zero CLS on a responsive layout.

Regular builds warn without failing. The console collapses
`INLINE_JS_OVER_BUDGET` findings into one `info:` line because default-theme
scripts cause most of them; read the JSON report for per-page inline JS. Use
`--page-weight=false` only to skip the scan; `--page-weight-html-kb=96` changes the post-size warning threshold.
Run a clean site rebuild after shared template changes because incremental
output may retain earlier HTML.

## Alternative feed sidebar hydration

When a post is in several feeds, the generator includes the current feed's
navigation list as normal HTML. Other feeds with verified static
`/<feed>/_sidebar/NNNN.json` sidecars contribute only metadata until someone
selects them. The browser fetches the relevant window on selection, and leaves
existing links intact if a sidecar request fails. Synthetic feeds without a
verified sidecar continue to embed their first window. This avoids trimming
the content a reader can explore and reduces duplicated article HTML.

## Plain post CSS loading

On stock `post.html`, card-free, feed-free articles can avoid an initial
request for feed-card CSS. Generator-side detection protects embedded cards,
feeds, and custom templates. Do not optimize by hiding or limiting posts.

Use a clean build and compare generated stylesheet links in article vs feed
pages; verify transition navigation both ways, mobile LCP and layout shifts.
The narrow optimization is not a universal critical CSS extractor.

## Render-blocking defaults

Check the `<head>` of a built page before adding new blocking assets:

- Fonts: `css/fonts.css` holds only the packs pages use. Picker-only packs
  load from `css/fonts-all.css` on demand. With the `system` pack the font
  variables are inline and no font stylesheet is linked.
- `[[markata-go.head.script]]` entries block parsing unless they set
  `defer = true` (or `async = true`). Prefer `defer` for enhancement scripts.
- `link_avatars` defaults to `mode = "local"`: the build downloads icons and
  pages load them from the site, so readers' browsers never contact the
  favicon service and no avatar script runs. `mode = "js"` uses a deferred
  script that does not block parsing, but each reader's browser contacts the
  favicon service; use it only when builds have no network access.

## Native navigation experiment

The site can opt into full-document navigation with
`[markata-go.view_transitions] native = true`, leaving the default SPA
behavior unchanged. In this lane, the custom DOM-swap script is absent;
CSS `@view-transition` and conservative Speculation Rules enhance normal
links only in browsers that support them.

Before changing a site's default, test LCP, CLS, transfer, keyboard shortcuts,
search, theme persistence, back/forward history and reduced motion in major
browsers. This is an experiment, not a guarantee of Lighthouse 100.
