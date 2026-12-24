# Build-time page weight diagnostics

This feature measures **uncompressed generated HTML source bytes**, not network
transfer, Brotli/gzip savings, render-blocking time, Core Web Vitals, or
Lighthouse scores. It is a deterministic, fast signal for agents and authors.

- An ordinary `markata-go build` scans emitted HTML after a successful build.
  `--dry-run` does not scan or write a report.
- The report is written to `<output_dir>/.markata/page-weight.json`, with
  schema version, measurement name, budgets, summary and an array of pages.
  Pages are sorted by descending HTML bytes, then stable relative path.
- Each page includes raw HTML bytes, inline JS/CSS bytes, embedded JSON bytes,
  separately identified copy/sidebar JSON, graph attribute bytes, declared
  stylesheet/script counts, image/iframe counts, and actionable findings.
- Stable codes: `HTML_OVER_BUDGET`, `EMBEDDED_JSON_OVER_BUDGET`,
  `INLINE_JS_OVER_BUDGET`, `SIDEBAR_JSON_OVER_BUDGET`.
  Finding fields include bytes, budget bytes, and advice.
- Default budgets are 160 KiB for post HTML, 320 KiB for other HTML,
  32 KiB embedded JSON, 24 KiB inline JS, and 16 KiB sidebar JSON.
- Regular builds do **not** fail when a page exceeds its budget. Console output
  caps example warnings but the JSON report includes every detected page.
- Inline JS on a default site comes mostly from built-in theme scripts that the
  author cannot act on. The console therefore does not print one line per
  `INLINE_JS_OVER_BUDGET` finding. It prints one informational line with the
  number of pages over the inline JS budget, and the "over budget" count in the
  console headline excludes pages whose only finding is inline JS. The JSON
  report still lists every `INLINE_JS_OVER_BUDGET` finding.
  `--page-weight=false` disables scanning; `--page-weight-html-kb` overrides
  the post-HTML warning threshold.
- Missing/unreadable output or report paths surface actionable build errors when
  diagnostics are enabled.
- The analysis does not request external resources and must not treat HTML
  markup counts as actual network requests.
- Generated HTML files are read and analyzed with a bounded worker pool. The
  concurrency limit must remain finite on large hosts and use at least one
  worker on low-core hosts. Scanning must preserve the report contents,
  descending-size/path ordering, and deterministic actionable errors when a
  generated page cannot be read.
- Generated HTML is matched with byte scanners that give the same matches as
  these case-insensitive regular expressions in Go's `regexp` package
  (Unicode simple case folding, ASCII `\b`, `\s` = `[\t\n\f\r ]`):
  `<script\b([^>]*)>(.*?)</script\s*>`, `<style\b[^>]*>(.*?)</style\s*>`,
  `<link\b[^>]*>`, `<img\b`, `<iframe\b`, `\bdata-graph="([^"]*)"`, and
  `(?:^|\s)src\s*=` on a script's lower-cased attributes. A differential test
  keeps the scanners equal to the expressions.
- `markata-go build` keeps per-page measurements in
  `<cache_dir>/page-weight-cache.gob` (default `.markata/` beside the output
  directory). A page is measured again unless the cache has an entry for its
  path and either (a) its file identity (device, inode, size, mode, mtime and
  ctime) is unchanged and both timestamps are more than two seconds older than
  the scan that recorded it (the 2-second FAT/exFAT timestamp resolution), or
  (b) the SHA-256 of its bytes is unchanged. Identity reuse (a) is Linux-only,
  because only Linux supplies the inode and change time; on other platforms
  every page is read and hashed on each build, and (b) still skips analysis of
  unchanged pages.
  Cached entries hold only limit-independent measurements; findings are always
  computed from the current budgets. A missing, unreadable, or older-schema
  cache causes a full scan. The report is identical with and without the
  cache.
- A page can exceed a raw HTML budget because of shared template markup or
  unique page content. Use representative compressed responses and browser
  resource timing to estimate transfer costs; do not infer network weight from
  the raw report alone. Repeated, cacheable assets and page-specific content
  should be measured separately before changing defaults or removing content.
- All page data is generated locally; no remote telemetry or uploads occur.
