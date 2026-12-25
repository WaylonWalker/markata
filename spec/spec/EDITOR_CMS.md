# Editor CMS view

The CMS view is a light, server-rendered content list served by the same
`markata editor` handler (`pkg/workbench`) as the editor. It is a separate
surface, not a mode of the editor shell: the editor loads about 1.8 MB of
JavaScript before its content list is usable, while the CMS list needs only
its HTML and one stylesheet. The CMS view is always on; it needs no flag.

This document specifies phase 5 of the editor plan (the list). The CMS post
page (phase 6), media library (phase 7), and the PWA start URL and retiring of
the `cms-shell` mobile tabs (phase 8) are out of scope here.

## Routes

| Route | Method | Purpose |
|---|---|---|
| `/cms` | `GET`, `HEAD` | The CMS page: filters, list and detail pane. |
| `/cms/` | `GET`, `HEAD` | Redirects (308) to `/cms` with a relative `Location` (`../cms`). |
| `/cms/new` | `POST` | Creates a draft from a content starter (a real form post). |

`/edit/<path>` (the editor) is specified in `GO_WORKBENCH.md`, "Routes".

Other methods on these routes return `405` with an `Allow` header. Other paths
below `/cms/` return `404`.

## Query parameters

`GET /cms` reads these parameters. Unknown or invalid values are ignored and
the page renders as if they were absent; the page never returns an error for a
bad filter.

| Parameter | Values | Filter |
|---|---|---|
| `feed` | a configured feed slug, or `/` for the feed whose slug is empty (the site root) | Posts the feed selects (the editor's `/workspace?metadata=true` feed membership). |
| `status` | `draft`, `published`, `scheduled` | Publication status, defined below. |
| `tag` | a tag | Posts with this tag (exact match). |
| `from`, `to` | `YYYY-MM-DD` | Posts dated on or after `from` and on or before `to`. Undated posts are excluded when either is set. |
| `q` | text, at most 200 bytes | Case-insensitive substring of the title, path or a tag. |
| `post` | a workspace path | The selected post for the detail pane. |
| `page` | integer ≥ 1 | Result page; 100 posts per page. |

Filters combine with AND. The list is sorted by date, newest first; undated
posts follow, sorted by modification time (newest first), then by path.

## Status

Status is derived per request from `editorworkspace.File`, so it follows the
clock without reloading metadata:

- **Scheduled**: `published: true` (and not `draft: true`) with a `date`
  after the end of today in the server's local time zone. This is the bound
  the feed filter evaluator uses for `today` (23:59:59.999999999 local), and
  the post's full date and time is compared, not only its calendar day.
  The build does not hide these posts: it still writes their pages. Only
  feeds whose filter includes a date condition such as `date <= today` leave
  them out until that date; see `docs/guides/frontmatter.md`, "Scheduled
  Publishing".
- **Published**: `published: true`, not a draft, dated up to the end of today
  or undated.
- **Draft**: everything else (`draft: true`, `published: false`, or no
  `published` field).
- **Invalid frontmatter**: a workspace source that the loader could not read
  (for example malformed YAML). It is listed under **All** with the file name
  as its title and an "Invalid frontmatter" badge, and its detail pane shows
  the YAML error. It has no other status and matches no feed, tag or date
  filter.

`editorworkspace.File.PublicationStatus(now)` implements the first three; it
uses `File.DateTime` (the RFC 3339 publication time, added to `GET /workspace`
file entries as `datetime`) and falls back to `date` read in `now`'s zone.
The `status` field of `GET /workspace` is unchanged.

## Page

The page is one `html/template` document:

- One stylesheet, `/editor/cms/cms.css?v=<hash>`, served by the existing
  `/editor/` route with the immutable cache policy of the transport section of
  `GO_WORKBENCH.md`.
- At most 10 KB of inline progressive JavaScript, allowed by a CSP hash. The
  page is fully usable without JavaScript.
- No other subresources on a cold load. The icon is `data:`. A cold load is
  2 requests (page and stylesheet), plus the browser's own manifest and
  service worker requests.
- PWA: the page links `manifest.webmanifest` (`crossorigin="use-credentials"`)
  and its script registers `/sw.js` with scope `/`, as the editor does, so a
  phone that starts at `/cms` can install the app and use its share target.

### Performance

`GET /cms` MUST NOT take the preview render gate and MUST NOT evaluate every
feed filter on every request. Feed membership is cached and rebuilt only when
the site configuration or the workspace site index changes (both are replaced,
never mutated, on change). The **+ New** type list is reused while the
configuration is unchanged, for at most 30 seconds, so new starter files
appear soon. Creating a draft always reads current starters. The site
configuration is read through the workspace store, never the presentation
fields that the editor refreshes under its gate. On a synthetic 3,000-post,
200-feed site a warm `GET /cms` takes about 11 ms (before caching: 82-113 ms).

### Content

- **Header**: site title, an `Editor | CMS` view switch (CMS current; Editor
  links `edit`) and
  **+ New**, a `<details>` disclosure with the new-draft form.
- **Feeds**: "All posts" plus one entry per configured feed, each a link that
  keeps the other filters. Each shows its post count. Exactly one entry is
  current. A feed with an empty slug uses the `feed` value `/`.
- **Status bar**: `All`, `Drafts`, `Published`, `Scheduled`, each a link that
  keeps the other filters, with counts for the current feed, tag, date and
  search filters. The current status has `aria-current="page"`.
- **Filter form** (`GET /cms`): search (`q`), feed select, tag select (the 200
  most-used tags, plus the selected one), `from` and `to` date inputs, a hidden
  `status`, an **Apply** button and a **Reset** link.
- **List**: one item per post with its title (the file name when untitled),
  status, date and tags. The title links to `/cms?…&post=<path>`; each item
  also links **Open in editor** (`edit/<path>`, each segment
  percent-encoded), the editor route of `GO_WORKBENCH.md`, "Routes".
- **Detail pane** (read only): title, path, status, date, tags, feeds and the
  complete frontmatter as name and value pairs, parsed with the same YAML code
  as `POST /workspace/frontmatter/inspect`. It links **Open in editor**. A
  `post` that is not a listed workspace file shows "Post not found". A cover
  image under `/images/` is shown inline; an HTTPS cover on another host is
  only a **View cover image** link, so opening the pane never contacts
  another site.
- Pagination links when there are more than 100 results.

### Layout

- Phone (below 760 px): one column. The filter bar and **+ New** stay at the
  top; the feeds column is replaced by the feed select. With `post` set, the
  detail pane replaces the list and shows a **Back to list** link.
- Tablet (760 px to 1099 px): list and detail pane.
- Desktop (1100 px and wider): feeds column, list and detail pane.

The page MUST NOT scroll horizontally at 390 px.

### Progressive JavaScript

With JavaScript, filter changes apply without pressing **Apply** (search after
a short pause), and filter and post links update the regions in place with
`fetch` and the History API. The page and its links are the same with and
without JavaScript.

### Links

All CMS links and form actions are relative (`cms`, `cms/new`, `edit`,
`edit/<path>`, `editor/cms/cms.css`), so the page also works when a proxy
mounts the handler below a path prefix. Path segments are percent-encoded.

## Creating a draft

`POST /cms/new` accepts `application/x-www-form-urlencoded` (at most 64 KiB)
with:

- `title` (required, one line, at most 200 characters after trimming, as the
  form's `maxlength` counts);
- `type`: a content starter ID from `GET /workspace/templates` (default
  `builtin:blog-post`, else the first starter);
- `folder`: optional, at most 200 bytes (default: the starter's directory).
  It MUST be relative, inside the site, without empty, `.`, `..` or hidden
  (`.git`) segments, and it MUST be one of: a folder that already holds a
  workspace source, the chosen starter's directory, or a folder whose new
  `<folder>/<slug>.md` matches one of the site's `glob.patterns`. Other
  folders (for example `output/` or `templates/`) are rejected with `400`.

The server expands the starter (`{{title}}`, `{{slug}}`, `{{date}}`,
`{{datetime}}`), sets `title` (YAML-encoded), `date` (today, when absent or
empty) and `published: false`, and creates `<folder>/<slug>.md`. A starter in
numbered filename mode uses `<prefix>-<next number>.md`. The slug is the
lowercase ASCII title with other runs replaced by `-`. A title without Latin
letters or digits (for example CJK) gets `post-YYYYMMDD-HHMMSS` (local time).
Creating never overwrites a file.

On success the response is `303 See Other` to
`../cms?status=draft&post=<path>` and sets a flash cookie
(`markata_cms_created`, the base64url path, `Path=/`, `HttpOnly`,
`SameSite=Lax`, two minutes, `Secure` on HTTPS). The next `GET /cms` whose
`post` equals that path shows "Draft created" (or, when the new file is
outside the site's content globs, a notice saying the list cannot show it)
and clears the cookie. No URL parameter can produce the notice. A validation or create error
re-renders the page with status `400` or `422`, the error and the form open
with the entered values.

`/workspace/new-post` stays the photo-post endpoint (it requires an image). A
plain HTML form cannot send the raw body that `POST /workspace/file` takes, so
`/cms/new` is the form equivalent. Both call the same workspace `Create`.

## Security

- **Authentication.** Every CMS route goes through the handler's hosted-auth
  check (trusted proxy peer, public host, `X-Hlab-User-Id`, required scope)
  before routing, and gets `Cache-Control: private, no-store` in hosted mode.
- **Local access.** Without hosted auth, `/cms` and `/cms/new` apply the same
  loopback peer and loopback `Host` checks as `/workspace` and return `403`
  otherwise.
- **Cross-site requests.** `GET /cms` renders workspace data only when
  `Sec-Fetch-Site` is `same-origin` or `none`, or is absent (older browsers).
  Any other value (`cross-site`, `same-site`) gets a constant gate page:
  status `200`, the CMS stylesheet, the text "This page was opened from
  another site" and a prominent **Open the CMS** link to `./cms?<query>`,
  where the query is rebuilt from the validated filters (never echoed raw). The gate MUST
  NOT read the workspace or set the view cookie, so its status, headers,
  timing and body (apart from the rebuilt query) are the same whether or not a
  requested post exists. A hostile page therefore cannot use no-cors `fetch`,
  `<img>`, `<link>`, `<script>` or frames to learn which files exist or what
  the list contains. Following the link is a same-origin navigation. In
  hosted mode the first page after a cross-origin sign-in redirect is this
  gate; one click continues. This is accepted.
- **CSRF.** `POST /cms/new` MUST pass the same check as the workbench's other
  POST endpoints (`sameOriginWorkspaceMutation`): exactly one `Origin` equal to
  the public origin in hosted mode, or the request's own origin locally, and a
  `Sec-Fetch-Site` that is absent or `same-origin`. Otherwise it returns `403`
  and writes nothing.
- **Escaping.** Everything is rendered with `html/template`. Titles, tags,
  paths, frontmatter names and values and site titles are always escaped as
  text, attribute or URL. Raw HTML is never inserted.
- **CSP.** The page sends `default-src 'none'; style-src 'self';
  script-src 'sha256-…'; img-src 'self' data:; connect-src 'self';
  manifest-src 'self'; worker-src 'self'; form-action 'self';
  base-uri 'none'; frame-ancestors 'self'`.
- The page is `no-store`.

## Editor handoff

The editor header has a two-item `Editor | CMS` view switch linking `/` and
`/cms`; on phones (768 px and narrower) it shows only the CMS link.

`cms` is a view of the editor routes (`GO_WORKBENCH.md`, "Routes", "Views").
A successful `GET /cms` sets the `markata_editor_view` cookie to `cms` (same
attributes as the editor's: `Path=/`, `HttpOnly`, `SameSite=Lax`, one year,
`Secure` on HTTPS) unless the request already carries that value. A refused
request (403, 401) sets nothing. `/` then redirects to `/cms` until the editor
is served again. A browser with no remembered view gets the phone default
described in "Default view" of `GO_WORKBENCH.md`: `/cms` on phone-sized
viewports, the editor otherwise.

## Tests

- Go handler tests: each filter, scheduled status, hostile titles and tags,
  the cross-site gate and its rebuilt link, the feed cache (reused, then
  rebuilt after a post and a config change), the root feed, invalid
  frontmatter, folder rules, the created flash, PWA headers, remote covers,
  concurrent requests during a config reload (run with `-race`),
  hosted auth, local access, CSRF on `/cms/new`, draft creation, editor links
  served by `/edit/<path>`, the `cms` view cookie and the phone default.
- Browser test (`python/test_go_editor_cms.py`): the page with JavaScript
  disabled, filters changing the list, **+ New** creating a draft, **Open in
  editor** opening the right file, `/` resuming the CMS view, the phone default
  view, a fresh phone (no view cookie) installing the service worker from
  `/cms` and sharing to the app, and a 390 px layout check with a screenshot
  in `MARKATA_BROWSER_ARTIFACTS` when that variable is set.
