# Go render workbench

The standalone Go workbench provides an embeddable `http.Handler` and a loopback
HTTP demo. Rendering calls `plugins.RenderStandalone` directly in process;
there is no Python subprocess, WASM runtime, site build, or rendering network call.

`GET /`, `GET /edit` and `GET /edit/<path>` serve the editor (see
"Routes"). `GET /cms` serves the server-rendered CMS content list from the
same handler; see [EDITOR_CMS.md](./EDITOR_CMS.md). `POST /render` accepts JSON containing `markdown` and
optional appearance attributes. Source is limited to 200,000 UTF-8 bytes; the
whole request is limited to 1 MiB. Invalid JSON and appearance options return
400; oversized requests return 413. Render failures return 422. Only one render
runs at a time per handler; queue admission observes request cancellation.

Responses contain `document`, `html`, `feature_head_html`, `body_end_html`,
`source_lines`, `source_anchors`, `render_ms`, `input_bytes`, `html_bytes`,
`document_bytes`, `cached`, and `renderer_fingerprint`. `source_lines` maps top-level rendered blocks;
`source_anchors` maps nested container starts and ends to editor lines.
`renderer_fingerprint` identifies a Go/WASM-compatible default renderer only
when no site configuration is active and the matching WASM bundle is present.
Otherwise it is empty, and the hosted editor MUST keep preview rendering on Go.
The optional `include_document` boolean defaults to true for API compatibility.
With false, `document` is null and `document_bytes` is zero. Fragment responses
contain no shared appearance CSS or document shell.

The editor loads its sandboxed preview document once, then sends fragment updates
to the same frame. Shared styles and loaded script dependencies persist across
edits. Conditional styles are reconciled without duplicates, old Chart.js
instances are destroyed, and generated initialization scripts run in order.
The initial preview MUST report content-ready after the article and bridge are
available, without waiting for deferred feature initialization. It MUST accept
latest-wins fragment updates after blocking preview scripts are parsed, without
waiting for deferred module initialization or the iframe load event. Diagnostics
MUST distinguish initial frame content readiness, script readiness, and the
iframe load event from later iframe patch timing.
The initial document includes each shared stylesheet once. Feature styles are
marked for replacement and removal. The bridge accepts updates only from its
parent; it does not grant same-origin access or replay DOMContentLoaded.
Asset URLs are normalized against the document base before deduplication.
Sortable tables and other features initialize new elements after updates.
Authored HTML and styles persist in fragments; only generated scripts rerun.
Reloading the editor applies changes to authored scripts.
The preview uses the shared standalone appearance assets and ordered renderer
assets. The handler permits raw authored HTML for local trusted editing. The
browser isolates preview scripts in an opaque-origin iframe sandbox. All assets
are served locally. In local mode, the preview's font stylesheet MUST reference
the versioned font files (`/appearance/assets/fonts/<file>?v=<hash>`) instead
of inlining them; those responses allow any origin so the opaque-origin frame
can load them, and they are cached as immutable. In hosted mode, the initial
document MUST carry its appearance styles and the selected font files into the
opaque-origin frame;
preview rendering MUST NOT rely on authenticated subresource requests from that
frame. Later font-pack changes MUST use an authenticated request from the parent
workbench and update the isolated frame without granting it same-origin access.
The workbench MUST NOT make workspace-derived appearance assets public to avoid
the authentication boundary. Authored images and links may access external
networks.
`GET /favicon.ico` serves the bundled Markata favicon so browsers do not report
a missing icon for the workbench origin.

## Transport

- **Compression.** Text responses (HTML, CSS, JavaScript, JSON, SVG, plain
  text) MUST be gzip-encoded when the request's `Accept-Encoding` accepts gzip,
  and MUST carry `Vary: Accept-Encoding` whether or not they are compressed.
  Binary responses (fonts, images, WASM, models) and `/lsp` are not
  re-encoded; the precompressed WASM bundle keeps its own encoding. Static
  assets are compressed once per content hash. Range requests, `HEAD`, and
  bodies under 1 KiB are served without content coding. Brotli is not offered:
  the Go standard library has no encoder and the workbench takes no new
  dependency for it.
- **Caching.** The editor page references `/editor/` and `/appearance/`
  assets with a `?v=<first 16 hex of SHA-256>` content version. A request
  whose `v` matches the served bytes MUST return
  `Cache-Control: public, max-age=31536000, immutable`. Unversioned requests
  and mismatched versions MUST return `Cache-Control: no-cache` with an ETag.
  The editor page is `no-store`; render, workspace and preview-font responses
  stay `no-store`. Hosted mode keeps `private, no-store` on every response.
- **Embedded files.** Only assets the workbench serves are embedded: editor
  JavaScript and CSS, `index.html`, the CMS page template, stylesheet and script
  (`cms/`), the favicon, licenses, the command palette
  example, CodeMirror, the diff bundle and `wasm/`. Node tests (`*.test.*`),
  browser test harnesses, READMEs and the unmounted offline proof-of-concept
  modules (`offline-*.mjs`) stay in the source tree for their own CI and MUST
  return 404.
- **Non-blocking load.** Scripts in the editor `<head>` MUST be `defer` (the
  inline configuration script excepted). Deferred scripts keep document order,
  so CodeMirror and its addons still run before the deferred editor scripts.
- **One request per purpose on load.** Opening the editor MUST issue at most
  one `POST /render` with `include_document: true`, at most one
  `GET /workspace/publish/review` for the opened post, and no
  `GET /preview-fonts.css` unless the font pack changes after the initial
  document was requested. The site index becoming ready re-renders the preview
  only when the source contains wikilinks (`[[`) or embeds (`![embed](`).

## Routes

The handler MUST be mounted at the root of an origin. Hosted mode has no path
prefix: `--public-origin` is a bare HTTPS origin, and every route below is an
absolute path on it. Page routes accept only `GET` and `HEAD`.

| Route | Result |
|-------|--------|
| `/` | Returns the browser to its last view (see "Views"). For the editor view it serves the editor, which opens the file remembered for this workspace (else the first-run file) and replaces the address with `/edit/<path>`. |
| `/edit` | Serves the editor, which opens the most recently modified Markdown source (the first-run rule) and replaces the address with `/edit/<path>`. `?draft=1` opens the unsaved browser draft instead. |
| `/edit/<path>` | Serves the editor with `<path>` open. `<path>` is a workspace-relative, slash-separated source path with each segment URL-escaped. |

- **Path safety.** The server checks the decoded `<path>` before it serves the
  editor. A path with an empty, `.` or `..` segment, a backslash, a control
  character, a leading `/` or a drive-letter prefix, or a path that is not a
  local path for the host OS, MUST return `404` and MUST NOT touch the
  workspace. `/edit/` redirects to `/edit`.
- **Unknown paths.** Every safe path MUST get the same editor page: same
  status (`200`), headers and bytes, whether or not the file exists. The route
  MUST NOT read the file or consult the workspace index, so a cross-site
  request (for example `fetch` in `no-cors` mode) cannot learn which files
  exist. The editor loads the source through `GET /workspace/file` and its
  containment checks. When the path is not a workspace source, the editor
  opens the first-run file and replaces the address with that file's route.
- **Responses.** Page responses are `no-store` (hosted: `private, no-store`)
  with `Content-Security-Policy: frame-ancestors 'self'`. Hosted mode
  authenticates the request before routing, so an unauthenticated
  `/edit/<path>` gets `401` and learns nothing about the path.
- **Views.** Each view owns one top-level route and a value of the
  `markata_editor_view` cookie (`Path=/`, `SameSite=Lax`, `HttpOnly`, one
  year, `Secure` in hosted mode and on any TLS request). Serving the editor sets the value `edit`.
  Views are listed in one table in the handler. `/` without a query string
  MUST redirect (`302`) to the route of the remembered view only when that
  view is listed; otherwise, and whenever `/` has a query string (share
  hand-offs, PWA shortcuts, `?wasm-preview=1`), it serves the editor. The
  listed views are `edit` (`/edit`) and `cms` (`/cms`, see
  [EDITOR_CMS.md](./EDITOR_CMS.md)). Serving `/cms` sets the value `cms`.
- **Default view.** Without a listed remembered view, `/` (no query string)
  serves the editor with a small inline script at the start of `<head>`: when
  the address is exactly `/` with no query or hash and the screen is phone
  sized (`screen.width` under 760 px, or a `(pointer: coarse)` screen whose
  shorter side is under 760 px), it replaces the location with `/cms`. It
  reads the screen, not the viewport, because it runs before the viewport
  meta tag. Phones therefore
  start in the CMS list and desktops in the editor. The server MUST NOT use
  the user agent for this. `/edit`, `/edit/<path>`, `/` with a query string
  and `/` with a remembered view never carry the script.
- **History.** Opening a file in the editor (tree, feeds, tags, file picker,
  command palette, preview link, Changes panel, new post) MUST push
  `/edit/<path>` (the unsaved draft pushes `/edit?draft=1`) when it opens a
  different file. The first open of a page load MUST replace the address
  instead, keeping its query and hash. A pushed entry keeps only editor-wide
  query parameters (`wasm-preview`); share hand-offs and shortcuts
  (`share_id`, `share_*`, `flow`, `example`) stay on the entry that received
  them, so Back and reload do not replay them. Back and Forward MUST reopen
  the file of the entry without adding entries; the current buffer is kept as
  a browser draft, as for any file switch. If that file can no longer be
  opened, the editor keeps the current file and replaces the address with it,
  unless a newer open started meanwhile (for example a click while Back was
  loading), which then owns the address. When the workspace cannot be loaded,
  the editor MUST NOT change the address.
- **Files the server cannot route.** The editor MUST NOT put an address in
  history that `/edit/<path>` rejects. It applies the same path rules as the
  server (except the host-OS local-path check) to the decoded path. A real
  file whose name breaks them (on Linux, a name with a backslash, a control
  character or a drive-letter prefix such as `c:notes.md`) gets the entry
  `/edit`, with the path kept in the entry's `history.state`. Back, Forward
  and reload of that entry reopen the file from the state; a fresh visit to
  `/edit` applies the first-run rule.
- **Reload.** Reloading `/edit/<path>` reopens `<path>`. Flows that reload
  after creating a post (Quick Note) MUST first replace the address with the
  new post's route.
- **Remembered file.** The editor remembers the last opened file per workspace
  in this browser (`localStorage`). Only `/` uses it; `/edit` always applies
  the first-run rule.
- **Feature detection.** The editor page carries
  `<meta name="markata-editor-routes">`. Other hosts of the same scripts (for
  example the FastAPI example) omit it, and the editor then keeps the address
  unchanged.

## First run and status

- **First file.** At `/` without a remembered file for the workspace, and
  always at `/edit`, the editor
  opens the most recently modified Markdown source. `GET /workspace` file
  entries include `modified` (RFC 3339, UTC) for this. Without modification
  times it opens `index.md` or `README.md`, then the first Markdown path.
- **Preview header.** The header above the preview shows the frontmatter
  title, date, `Draft` or `Public` (from `draft` and `published`) and tags. It
  MUST parse frontmatter with the server's YAML parser
  (`POST /workspace/frontmatter/inspect`) so flow lists such as `tags: [a, b]`
  read as values. Body edits do not re-request it; frontmatter edits are
  debounced. In the preview-only layout the header MUST NOT cover the
  preview's first heading.
- **Status line.** `#saved` reports where the text is saved: `Saving to site…`
  and `Saved to site` for site files, `Draft saved on this device` only for
  scratch drafts and browser-only editors. The publish status beside it
  reports Git state for the opened post: a publish outcome (for example
  `Sent to site`) until the text or post changes, then `Unpublished changes`
  or `No unpublished changes` from the review snapshot (a hosted post whose
  last sent source matches counts as published), or `Origin sync paused` when
  hosted origin sync lists the post among its blocked paths.

The Go workbench serves its Excalidraw editor and fonts from the embedded local
asset set. The upstream editor requests font files below an additional `fonts/`
URL segment; `/editor/excalidraw-fonts/fonts/<path>` MUST resolve to the same
bundled asset as `/editor/excalidraw-fonts/<path>`. Split editor JavaScript
chunks MUST also be served below `/editor/excalidraw-editor-chunks/`. These
paths MUST remain contained in the embedded asset filesystem. This keeps text
editing and SVG export offline.

The Go workbench MUST keep YAML frontmatter out of the rendered Markdown while
using valid frontmatter to preview the post title and description. Link and
bookmark templates MUST preview their `link` or `url`, title, description,
image, site/provider, media type, and author metadata as an external link card
when those fields are available. Photo and shot templates MUST preview their
frontmatter image above the body. Absolute HTTP(S) image URLs MAY load directly;
root-relative `/images/` paths MUST resolve only to regular files under the
workspace `static/` directory. Preview rendering MUST NOT fetch page metadata
or modify source. Invalid YAML MUST leave the Markdown body preview available
and show that frontmatter metadata could not be rendered.

## Site template companions

For Markdown posts with nonempty valid frontmatter, Go preview MUST resolve
the HTML template using production precedence: `templates.html`, a
`template`/legacy `templateKey` preset, an explicit template, site layout rules,
`default_templates.html`, then `post.html`. The optional `source_path` is a
selection hint, never a source-file read. An absent hint or unsafe Markdown
path uses `draft.md`. A supplied non-post path MUST NOT render metadata or companions;
supported post extensions are `.md`, `.markdown`, `.mdown`, and `.mkd`
(case-insensitive). Empty frontmatter MUST produce no metadata prefix or
companion.

The companion for a resolved `project.html` is
`<templates_dir>/editor/project.html`; nested names retain their directories
(for example `editor/layouts/docs.html`). `templates_dir` defaults to
`templates` and MUST remain within the selected workspace. Preview MUST NOT
use external themes or the unrestricted build loader. Template and include
names MUST be local slash-separated `.html` paths without traversal or
backslashes. Includes first resolve relative to the including template, then
relative to the configured template root. All reads, including symlinks, MUST
remain inside that root.

Each template read MUST be a regular file of at most 200,000 bytes. A render
MUST perform at most 64 template reads, including the entry fragment and
repeated includes. Invalid paths, nonregular files, read/parse/execute errors,
recursive includes, and exceeded limits MUST fall back safely. The `ssi` tag
MUST be unavailable.

Companions receive an uncached production `post` projection of unsaved
frontmatter, including `post.Extra`, generated slug/href, escaped `title_html`,
and raw Markdown `content`. Production template filters and top-level post
aliases (`title`, `date`, `tags`, `slug`, `href`, `published`, `draft`, `private`,
`description`, `article_html`) are available. Custom post fields MAY also be
exposed at top level without replacing existing context keys. Public `config`
contains only `title`, `url`, `description`, `author`, and `theme`; arbitrary
configuration extras, lifecycle/build helpers, and the site post collection
MUST NOT be exposed.

A successful companion replaces the basic metadata prefix inside
`workbench-template-preview`. It MUST be a fragment, not a full-page layout,
and SHOULD NOT contain scripts, navigation, or the Markdown body. The
standalone renderer renders the body exactly once beneath it; generated
metadata/companion markup MUST NOT create source-line mappings.

Missing template directories or optional companions normally fall back to
the basic metadata preview without a notice. A missing companion MUST show
the accessible "Site template preview unavailable" notice only when
frontmatter explicitly selects an HTML template (including a preset or legacy
key) and that resolved template has a local full-page override. Inferred site
layouts/defaults MUST NOT warn solely because their companion is absent.
An existing companion that cannot be read or rendered, an unsafe resolved
template, or another template-root access failure MUST show the notice with
the fallback. Invalid frontmatter retains its separate YAML warning.
Preview MUST NOT save, publish, build, fetch metadata, or cache draft posts in
the global build template cache.

Pasting a PNG, JPEG, GIF, or WebP image into the Markdown editor MUST upload it
through the workbench's Dropper integration and insert an image Markdown link at
the selection. The editor MUST accept image files exposed through either
`clipboardData.items` or `clipboardData.files`. If the clipboard identifies image
data but does not expose readable image bytes, the editor MUST show an accessible
error instead of silently ignoring the paste. The editor MUST replace the
selection immediately with a unique, accessible upload status placeholder. On
success, it MUST replace only that placeholder with the image Markdown. On
failure, it MUST restore the selected text when the placeholder remains. If the
author changes documents while the upload is pending, completion MUST NOT insert
Markdown into the newly active document; the originating placeholder MUST be
resolved if that document is opened again. If the author removes the placeholder,
the editor MUST preserve the current source and report the uploaded Markdown so
it can be recovered.

By default Vim yank, delete and change MUST synchronize the unnamed register to the system clipboard; plain `p` and `P` MUST accept clipboard text and images, falling back to the local register if clipboard access is denied. Named private registers MUST remain available. A persisted Writing setting MUST allow opting out of system clipboard synchronization. Native browser image paste MUST remain available in either mode. `Ctrl+V` MUST retain Vim blockwise visual selection. The source toolbar and command palette MUST offer an Insert Image via Dropper action opening the native file picker, uploading through the existing guarded endpoint and inserting Markdown at the saved selection.

`POST /workspace/dropper-upload` MUST accept one multipart `image` file only
for same-origin loopback workspace requests. It MUST enforce the existing
15 MiB limit and verify that the declared MIME type matches PNG, JPEG, GIF, or
WebP image data before contacting Dropper. Dropper credentials MUST remain
outside the browser and the hosted workbench process. A hosted workbench MAY
delegate uploads to a credential-bearing broker over a Unix domain socket; the
broker MUST accept only validated image uploads and MUST use one configured
Dropper upload endpoint. Local workbenches MAY use a server-side
`DROPPER_TOKEN`. Uploads MUST be disabled when the effective
`content_templates.image_upload` provider is `local`. A successful response
MUST return the validated Dropper image URL. It MUST NOT write a workspace file.


Workspace reads require a loopback client and a localhost or loopback Host.
`PUT` and `POST /workspace/file` also require an exact same-origin `Origin`;
when `Sec-Fetch-Site` is present, it must be `same-origin`. Missing, malformed,
or foreign origins are rejected with HTTP 403 before the workspace is changed.

Workspace metadata indexing MUST parse large uncached file sets with the
loader's bounded worker pool. Small file sets MAY load sequentially to avoid
worker overhead. Index construction remains asynchronous to editor startup,
and one workspace store MUST reuse parsed entries for unchanged files for the
life of its server process.

The Git Changes view MUST request a fresh working-tree inventory from
`GET /workspace/changes` when the editor attaches, so its badge is ready before
the view opens. The browser MUST retain the last inventory in memory, render it
immediately when opening the view, and refresh it in the background. Successful
workspace saves, window focus, manual refresh, and the open-view polling interval
MUST trigger revalidation. The server MUST report current Git status rather than
serving a long-lived cached snapshot. The active-post Review action MUST be
located in the Changes panel header.

The Changes view MUST provide a review queue that distinguishes Markdown posts
from other files, supports filtering by path, and exposes each entry's Git
status, staged/unstaged state, and workspace scope. Selecting a supported text
file MUST show its saved workspace source compared with the last committed Git
baseline in a readable diff. The UI MUST label Git HEAD as the last commit and
MUST NOT imply that it is deployed or live. Deleted files, conflicts, binary or
oversized files, and files outside the selected site MUST keep a clear status
and explanation when a source diff is unavailable.

For an eligible Markdown post, the review queue MUST provide a clear path to
the existing rendered, side-by-side, source, and full-diff review modes. The
quick source view MUST remain readable without the optional full-diff renderer.

The review queue's **Keep in workspace** action MUST leave the file, Git index,
and history unchanged. It only marks the entry reviewed for the current queue
session and MUST be described as such. It MUST NOT stage, commit, push, publish,
or hide the change from the Git inventory. **Review and reset** MUST open the
existing single-document review for an eligible workspace Markdown file. Reset
MUST remain unavailable for staged changes, deleted files, conflicts, and
out-of-site or non-Markdown files; the UI MUST explain why. The existing
confirmation, exact revision checks, and stale-draft refusal MUST remain in
force. Reset MUST NOT affect unrelated paths or Git history.

The review queue MUST keep navigation usable with keyboard and screen readers.
On narrow screens, the file list and selected diff MUST stack without hiding the
selected path, status, or decision actions. Closing the queue MUST preserve all
workspace changes. Progress is session-only and MUST reset when the user
requests a refresh or Git status changes. Background revalidation with the same
inventory MUST preserve the current session's decisions.
Workspace navigation MUST use stable tabs for Recent, Files, Feeds, Tags, and
Changes. Recent files MUST occupy their own panel rather than appearing inside
Files. The tablist MUST support arrow-key navigation and expose the selected tab
and panel accessibly. Switching tabs MUST NOT resize or move the sidebar shell.
Unavailable Feeds and Tags tabs MUST remain disabled until their data is ready,
or when the site has no matching entries.

The Preview speed setting MUST support Auto, Fast, Normal, and Slow, and MUST
persist in browser storage. Normal is the default and waits 50 ms after the
latest edit, with a 250 ms maximum delay during continuous typing. Slow waits
300 ms and starts a preview within 1,000 ms during continuous typing. Fast starts
on each editor change without a debounce. At most one render request may be
active at a time, and the client MUST keep at most one pending revision. Newer
edits MUST replace pending work, and stale revisions MUST NOT be mounted in the
preview. The iframe MUST keep at most one active update and one replaceable latest
update, and MUST discard stale queued revisions. Auto MUST use Normal by default.
It MUST select Slow when the browser reports data saver, a 2G connection, four
or fewer logical CPU cores, 4 GiB or less device memory, or a discharging battery
at or below 20%, when those signals are available. Auto MUST NOT select Fast.
Performance Diagnostics MUST show the latest preview as a four-stage timeline:
waiting (including debounce), server queue plus Go rendering, HTTP/response
overhead, and preview display. HTTP/response overhead is the browser-measured
request duration minus server queue and render timings; it includes server
response encoding and browser JSON decoding, and MUST NOT be described as pure
network time. The display stage MUST include iframe patch timing when available,
including HTML parsing, DOM reconciliation, feature setup, scroll-map collection,
scroll-map ordering, and caret-marker synchronization. Nested scroll anchors MUST
map to their top-level preview block in linear time. The copied local diagnostics
report MUST include the latest stage values and iframe details without source
content or paths.
Content patches preserve unchanged preview blocks. When the editor has focus,
the actual caret line remains the synchronization target through the completed
patch, including edits that leave the caret on the same source line. Its preview
marker is refreshed against the new source map. Draft and keymap persistence are
best effort; storage failure is visible and does not prevent editing or
downloading Markdown. Workbench-only source-line attributes on Markdown
containers provide additional scroll anchors without changing the editor text
or its line count. For nested content, the preview marker selects the narrowest
container span containing the caret. Source ordered mapping handles side-by-side
content; preview scrolling uses visual order and preserves the previously active
source branch when several blocks share one pixel row. Appearance updates do not
re-render Markdown. The server
does not store drafts.

Automatic LSP completion waits for a short typing pause instead of requesting a
completion after every character. Ctrl+Space requests completion immediately.

Workspace autosave compares each write against the exact source version the
browser last read or successfully wrote. A stale version MUST return HTTP 409
without changing the file, unless the current file already contains the exact
requested bytes; that idempotent retry MUST return success with the current
version and MUST NOT write the file again. After a 409, the browser MUST retain
its recovery draft and stop automatic writes for that file until the user
resolves the conflict. **Compare copies…** shows the browser draft and the
current disk copy. Keeping the browser draft requires an explicit confirmation
and writes against the reviewed disk version; using the disk copy replaces the
editor buffer. Either choice updates the expected version before autosave
resumes.

A save that fails for a transient reason MUST be retried without another
keystroke. Transient failures are a network error (offline, server
restarting) and HTTP 408, 429 and 5xx. The browser retries only the newest
edit, with capped exponential backoff (2, 4, 8, 16, 32 seconds, then 60
seconds), at most eight times per edit. A new edit starts a new retry
budget. The browser retries all pending saves at once when it receives an
`online` event; that retry continues the current budget. While a retry is pending, the save status MUST say that the
text is not saved to the site yet, give the reason and delay, and say that
the draft is kept on this device. Other 4xx responses are not retried.
Discard, **Use disk copy**, and restore actions MUST cancel a pending retry,
so a retry never writes a source that those actions replaced. A 409 is a
conflict, never a retry.

Only the editor's JSON reply confirms a save: a 2xx response MUST NOT be
redirected and MUST carry a `version` of 64 lowercase hex digits. Anything
else, such as a proxy sign-in page returned with status 200, is a transient
failure: the browser keeps the device draft and the expected version, and
says that the writer may need to sign in again.

A save whose reply was lost (network error, 408, 429 or 5xx) may still have
written the file. The browser remembers those sources. If a later save of the
same file gets 409 while such sources exist, the browser MUST read the file
before reporting a conflict. When the disk holds the source being saved, the
save succeeded: adopt the disk version. When the disk holds one of the
remembered sources, adopt its version and send the newer source once more.
Otherwise it is a real conflict. Discard and conflict choices forget the
remembered sources.

When the browser opens a site file whose recovery draft differs from disk
but was based on the current disk version, it MUST resume saving that draft
at once. A draft based on an older disk version remains a conflict, as
above.

The demo binds to 127.0.0.1 by default. It rejects cross-origin render requests
and non-JSON content types. It has HTTP timeouts and graceful shutdown.
The handler is reusable by a future builder; it does not depend on CLI globals.
On desktop, the editor shell fills the viewport without document-level scrolling;
the workspace panes own their scroll areas. Narrow mobile layouts may scroll the
stacked editor and preview vertically.
In split layout, the preview marks the rendered block for the active source
cursor and shows a compact labeled caret. When source text matches rendered
text, the preview caret SHOULD map the editor's character offset to a rendered
text range. For transformed or replaced content, it MUST fall back to the
nearest source-mapped position. In Vim mode, the presence caret MUST reflect
normal, insert, replace, and visual cursor shapes. Presence markers use
participant IDs, labels, and colors so additional editor cursors can be added
without changing the marker rendering model. Clicking rendered text in the
preview MUST move the source cursor to the matching source position when a
source match exists; links MUST retain their normal navigation behavior.
When the local cursor follows trailing spaces that Markdown collapses, the
preview SHOULD show subtle whitespace markers across the collapsed spaces and
place the caret after the spaces before the source cursor. This cue MUST NOT
change rendered Markdown or apply to non-trailing spaces.


## Installable PWA and Android share target

`GET /manifest.webmanifest` MUST return an installable manifest with `id`,
`start_url` and `scope` of `/`, `display: standalone`, 192 and 512 pixel PNG
icons (the 512 icon also as `maskable`) and an SVG icon. The page MUST link the
manifest with `crossorigin="use-credentials"` so a hosted editor behind an
authenticating proxy can fetch it.

The manifest `share_target` MUST use `action: /share-target`, `method: POST`
and `enctype: multipart/form-data`. Its `params` MUST map `title`, `text` and
`url` to `share_title`, `share_text` and `share_url`. The `files` list MUST be
nested in `params`; a top-level `files` key is invalid, and Android Chrome then
does not offer the app for files. `params.files` MUST contain, in order:

1. `images`, accepting `image/png`, `image/jpeg`, `image/gif` and `image/webp`
   and their file extensions;
2. `documents`, accepting `text/markdown`, `text/x-markdown`, `text/plain`,
   `.md`, `.markdown` and `.txt`.

The service worker (`/sw.js`, scope `/`) MUST handle `POST /share-target`
without contacting the server. It MUST accept at most 8 files: images of at
most 15 MiB each and 48 MiB total, and at most one document of at most
200,000 bytes, decoded as UTF-8 text. It MUST reject any other file type.
A valid share MUST be stored in this origin's IndexedDB
(`markata-share-captures-v1`) with a random ID and creation time. A navigation
MUST receive a 303 redirect to `/?share_id=<id>`; a script request MUST
receive `201 {"share_id": ...}`. A rejected navigation MUST redirect to
`/?share_error=<message>`. The service worker MUST NOT intercept other
requests, with one exception: when a navigation to `/` carries `share_id` and
the network is unavailable, it MUST return a small offline page that says the
share is kept on this device until the editor is reachable.

Staged shares MUST expire after 24 hours. Opening `/` without share, flow or
error parameters MUST reopen the newest unexpired staged share that the author
has not closed. A share made offline, before sign-in, or while the editor was
closed is then not lost when the redirect loses its query string. Closing the
dialog without Save or Discard MUST mark the share as dismissed: a plain start
MUST NOT reopen it, but its `?share_id=` URL MUST still open it until it
expires.

When no service worker controls the request, the server MUST handle
`POST /share-target`. It MUST read the multipart body as a stream of at most
50 MiB and keep only `share_title` (2,048 bytes), `share_text` (8,192 bytes)
and `share_url` (4,096 bytes), truncated on a UTF-8 character boundary. It MUST
discard file content without storing it. Shared values MUST NOT be put in a
response header or redirect URL: percent-encoding can exceed proxy header
limits (often 8 KiB), and URLs are written to access logs.

The server MUST respond `200` with a small `no-store`, `no-referrer` HTML page.
The page carries the values as a JSON data block
(`<script type="application/json" id="markata-share">`, with `<`, `>` and `&`
escaped) and loads the same-origin script `/share-target-handoff.js`. Its CSP
MUST be `default-src 'none'; script-src 'self'; base-uri 'none';
form-action 'none'; frame-ancestors 'none'`, so the page has no inline script.
The script MUST store the values as a staged share in the service worker's
IndexedDB store and replace the location with `/?share_id=<id>`. If the browser
cannot store the share, it MUST go to `/?share_error=` with a fixed message
that contains no shared text. When file parts were present or the body could
not be read, the staged share MUST carry a `notice` that asks the author to open
the editor once and share again; the editor shows it when it opens the share.
Other methods MUST receive 405 with `Allow: POST`. In hosted mode, the existing
hosted authentication MUST apply before this handler.

`/share-target` MUST NOT change the workspace. Both handlers only stage data or
forward it to the Quick Note dialog. Only an explicit Save writes a file, through
the existing same-origin workspace routes. A cross-site form that posts to
`/share-target` can prefill the dialog, but it cannot create, change or publish
content. The dialog MUST NOT preselect publishing. When the dialog shows a share
error and also has shared text or a URL, it MUST show the error and still open
the dialog with that text.

The Quick Note dialog MUST map shared content as follows:

- One or more images: a draft photo post with `template: photo`, tag `photo`
  and `draft: true`, saved through `POST /workspace/new-post`. The first image
  becomes the cover, and all images are added to the body.
- A URL, from `share_url` or from a `share_text` that is only an `http(s)` URL:
  a draft link post with `template: link`, `link: <url>` and tag `link`. The
  editor MAY fetch the page title and description.
- Text without a URL: a draft quick note.
- A Markdown or text document: its body without YAML frontmatter becomes the
  note text. When no title was shared, the title is the document's frontmatter
  `title`, else its first `#` heading, else its file name without extension.

Saving or discarding a staged share MUST delete it from IndexedDB.


## Integration benchmark

The benchmark reuses the seven Python-reference fixture files without changing
source bytes. It records fixture and binary hashes, raw samples, environment,
and source revisions. Initial and fragment cache misses are separate from
repeated cached fragments. A separate unmeasured render invalidates the one-entry
cache before each miss sample; every measured response validates its cache flag.
Each mode excludes two warm-up calls and measures fifteen calls by default.
HTTP timing excludes JSON encoding/decoding, binary startup, and asset requests.
Reports identify linked Go assets and inline Python assets as different transport
policies. Comparisons against the stored Python report require matching fixture
hashes and identify the measurements as separate runs on a shared workstation.
