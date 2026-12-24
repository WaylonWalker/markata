# Rich Markdown Authoring

Use this topic when the user asks for modern article UI such as icon cards,
roadmap feature rows, responsive comparisons, diagrams, status metrics,
sortable tables, code copy, checklists, chart fallbacks, or source disclosures.

For broad requests to **visualize**, create a **visual post**, draw a
**diagram**, or build a **dashboard**, read
`topics/visual-authoring.md` to compose a responsive article layout.
When the content involves **bar charts, lines, trends, data comparisons,
distributions or scatter plots**, also read `topics/chart-authoring.md`
and author actual `chartjs` fenced JSON. Numerical charts complement
`md-stat`, cards, and prose rather than being replaced by them.
The skill is vendor-neutral: do not copy proprietary chat-chart syntax
into a Markata Markdown page.

For writing checks, use `markata prose check path/to/post.md`. To include local
Harper spelling and grammar suggestions, add `--harper` when Harper is
installed. For intentional technical vocabulary, `markata prose dictionary
add Word path/to/post.md` records a case-insensitive accepted word in the
project's `.markata-prose.json`; it does not suppress grammar findings or edit
the post.

**A visually designed article is neither Mermaid-plus-table nor
a wall of cards, but a balanced sequence of useful visual roles.** A workflow
may need a compact overview, a `road steps` sequence, a distinct
`md-columns` / `md-card` decision group, and occasional
`md-feature` rows. Keep these when they answer *different questions*;
remove repeated descriptions, not useful orientation. Place longer
instructions in quiet prose beneath meaningful H2 headings instead of
squeezing them into narrow cards. Keep prominent H2 headings outside
boxes so section hierarchy remains strongest; nested container headings
also retain their separate size and weight hierarchy. Use
`examples/editorial-visual-composition.md` as a generic reference for
purposeful visual variety, not a component quota. When authoring a single
Markdown file outside an existing Markata site, you can still write these
containers; only their styled rendering depends on Markata.

**During visual revisions**, compare the actual before/after pages:
reducing density by removing overview and side-route cards can make a page
less useful even if it has more whitespace. Prefer shorter card copy and
more separation between groups. If the site template already renders
frontmatter.title, avoid duplicating it as the first body H1.

## Prefer existing primitives before adding dependencies

1. Inspect the site's existing Markdown and theme; do not invent an icon
   library, client-side framework, or custom plugin for these patterns.
2. Use `:lucide-rocket:` (or `:lucide/rocket:`) for ordinary inline icons.
   The built-in `icons` plugin resolves project-local SVGs first, then
   optionally vendors the pinned Lucide pack on first use. It emits inline
   SVG without browser-time image requests or JavaScript.
3. For card layouts, use `md-columns`, `md-grid`, `md-card`, `md-box`.
   For editorial stories, use `content_width: wide` frontmatter and `md-section`
   containers. A leading H2 plus its next paragraph automatically become the
   sticky section head; `## 2026 · Title` gets a display kicker without changing
   its full-text anchor. Use `md-grid rail` for linked overview cards (four
   desktop columns by default, or `data-columns="2|3|4"`, stacked below 1000px)
   and `md-grid pending` for dashed unresolved-item cards. Rail ticks remain
   visible above cards; an immediately following `md-section` gets responsive
   spacing automatically. No local CSS or JS
   is necessary; see the Markdown Containers guide for complete examples.
4. For a centered icon in a card, use `md-icon`. For a left-hand icon tile
   with body text (as in visual reports and feature lists), use `md-feature` with
   `md-feature-icon` and `md-feature-body`.
5. For data, prefer semantic Markdown tables, `md-status`, `md-stat`,
   `md-meter`, `md-progress`, `md-sparkline` and `md-delta`.
6. For measured trends and category comparisons, use `chartjs` blocks rather
   than Mermaid or a static diagram. Read `topics/chart-authoring.md`
   for valid bar/line/stacked/doughnut examples, scales, and fallbacks.
7. For interactive behavior, use existing opt-ins: Chart.js fences with
   build-time table fallback, `md-checklist` with optional local persistence,
   `md-source` native details, or code blocks with optional Copy controls.
8. Validate render at mobile widths and with JavaScript disabled. Always
   show visible heading/label text when an icon communicates meaning.
9. If the site enables CSS purge, ensure its preserve patterns include
   `md-code-*` for the JS-injected Copy button. Built-in defaults now include
   it; custom `preserve` lists replace the defaults. Verify the *published*
   code.css still has `.md-code-copy` and `.md-code-enhanced` positioning.

## Kubernetes lab fences

For application-level persistence, the experimental site-only `k8s-volume`
fence takes a unique `name`, `moment: binding|persistence|fencing`, and optional
`title`. Keep one question per scene and one flat article scope; three declared
views still share two live engine slots, including finished/draining engines.
Use actual Pod image-run sequence/SHA-256 evidence for byte survival, not a
Bound claim or create acknowledgement. This is a Markata in-memory teaching
store, not native PVC/PV/StorageClass or filesystem mounts. Capacity limits
UTF-8 bytes; Retain lasts within the generation, not reload/Reset. A recreated
claim has a new identity and cannot recover old bytes without explicit compatible
rebind. The single-attached-Pod rule is stricter than real ReadWriteOnce's
same-node sharing. No authored workload data, images, paths or commands.
Reset awaits teardown; hosts dispose only the exact outer scope. Standalone
rendering still diagnoses this fence as unsupported. See the volume lab guide.

Site labs run on posts and every built-in layout (`docs`, `blog`, `landing`,
`bare`). A custom page template must copy the `post.html` host block: the
`data-markata-k8s-scope` attribute on the body wrapper when
`post.Extra.has_kubernetes_lab` is set, and the two `/assets/kubernetes-lab/`
assets in `meta` after `{{ block.Super() }}`. Otherwise controls stay inert.

The experimental site hook and standalone renderer are separate opt-ins.
Standalone Go rendering defaults to inert `k8s-*` code; Go hosts can choose
`StandaloneOptions.KubernetesLabs: "static"` for read-only fixture descriptions
and recorded evidence without lab scripts. Inspect `kubernetes_labs_modes`
before choosing a mode. Go also advertises experimental `"interactive"`:
preserve separate, non-nested `data-markata-k8s-scope` roots, install ordered
assets, and await `globalThis.markataKubernetesLabs.dispose(root)` before
replacing content. Each root owns its own two-cluster budget, including
starting and draining work. Inline engine delivery uses the version-1
`markataKubernetesEngine` global; linked delivery lazily imports the engine
beside the article module on explicit Start. Never add an authored engine URL
override. Cleanup failures must be handled and retried, not treated as success.
The S7 security gate remains pending. Do not assume CLI, Python,
stdio, or WASM option bindings are available merely because Go supports it.

Standalone rendering never resolves `source`, even with workspace config.
Use documented fixed fixtures or admitted inline fixture documents. Invalid
enabled lab groups produce safe diagnostics for every lab fence, not partial
live labs. See the Kubernetes selector lab guide and the embedding contract.

## Dropper-hosted STL models

Use Markdown image syntax for STL files on a trusted Dropper host:

```markdown
![Part name](https://dropper.waylonwalker.com/file/part.stl)
```

Markata renders a WebP poster from Dropper's preview API. Selecting the poster
loads the STL and an interactive browser viewer in the same page. Drag or use
arrow keys to rotate. Scroll or press **+**/**−** to zoom; press **0** to
reset to isometric. Use **Home** to restore the isometric view; the stage
overlay provides **Fit**, **Full screen**, and **Close**. Choose a mouse layout
below the viewer and expand **Help** to see its chords and the active chord.
Readers default to Auto, which detects mouse, trackpad, or touch; set an
author default with `model_navigation` frontmatter (`slicer`, `trackpad`,
`solidworks`, `fusion`, `onshape`, `blender`, `tinkercad`, `three`, or `auto`)
or `[markata-go.md_video] model_navigation`. The wheel scrolls the page until
the reader engages the viewer. When the alt text is a file name (Dropper UUID),
put a human name on the caption line directly below the image; the viewer uses
it as the label.
The site build and editor preview use the same rendering. Dropper must allow
the page origin through CORS. For published local models use
`![Part](/assets/models/part.stl)` with the file under the configured static
assets directory. Relative URLs follow browser URL resolution. Direct HTTP(S)
STL links use CORS without cross-origin credentials and do not request a
Dropper poster. Go workspace preview reads contained STL assets (up to 64 MiB)
through the authenticated parent editor. Root-relative URLs work without a
known page slug; page-relative URLs require an active post with a known slug.
STL and 3MF (`![Part](/assets/models/part.3mf)`, including Bambu/Orca
projects) are the enabled model formats; a local 3MF's embedded thumbnail
becomes the poster. Do not use or promise G-code, sliced `.gcode.3mf`, STEP,
OBJ, or glTF viewers until the viewer adapter registry enables them; those
images stay ordinary images.

## Native Markdown tabs

For install alternatives and code examples in different languages, prefer
native `md-tabs` (no Web Awesome runtime required):

````markdown
::: md-tabs {style="boxed" data-label="Installation methods"}

:::: md-tab {label="Shell"}
```bash
markata version
```
::::

:::: md-tab {label="Go"}
```bash
go version
```
::::

:::
````

Use direct child `md-tab` blocks and matching fence depths. Options:
`style="boxed|underline|pills"`, `data-label` on the group,
`label` on each tab. Native panels are server-rendered and readable
without JS; their enhancement script is page-scoped. Print expands
all panels. `wa-tabs` remains available for Web Awesome users.

## Icons alongside text

````markdown
::: md-feature

:::: md-feature-icon
:lucide-rocket:

::::

:::: md-feature-body
### Verify production

Check the deployed image and the live site.

::::

:::

::: md-feature

:::: md-feature-icon
:lucide-gauge:

::::

:::: md-feature-body
### Protect performance

Validate slow 3G and page-weight budgets.

::::

:::
````

The icon is decorative and aria-hidden; do not make the icon the sole carrier
of meaning. For truly interactive controls, use a readable button label too.

## Side-by-side cards with centered Lucide icons

````markdown
::: md-columns

:::: md-card {data-align="center"}

::::: md-icon {data-size="lg"}
:lucide-server:

:::::

### Falcon2
K3s node

::::

:::: md-card {data-align="center"}

::::: md-icon {data-size="lg"}
:lucide-database:

:::::

### Falcon3
NAS + ZFS

::::

:::
````

Other sizes are `data-size="sm"` and the default icon size. These CSS-only
containers retain readable content without JS, stack on narrow widths and
inherit the active theme. Markdown container closers must be bare colon lines
that match their corresponding opening length. A closer closes the nearest
open container with the same colon count; blank lines around fences are
optional, and a `:::` line inside a code fence never closes a container.

## Distinguish icon shortcodes from component libraries

- `:lucide-rocket:` is an existing built-in Markdown shortcode, **not** a
  Web Awesome component, JS dependency or new Markdown extension.
- If a shortcode stays literal in output, check that `icons` is enabled,
  that the name exists in the pinned/local pack, that offline builds have the
  pack cached, and that the shortcode is not inside inline/fenced code.
- `wa-*` components require Web Awesome configuration and must not be used
  just to show a simple line icon.
- Icons may use local overrides at `.icons/<pack>/<name>.svg` or
  `static/.icons/<pack>/<name>.svg`. They must pass the SVG safety checks.
- When composing metrics, prefer visible values and text labels. Never claim
  a chart, operational value or deployment is verified by the renderer.

## Verify and install this guidance

In a site repo, `markata agent doctor` checks whether its installed skill
matches the current binary bundle. After installing a build that contains
this guidance, use `markata agent update` then `markata agent doctor`.
Updating the source repository alone does not update older installed skill
copies or deployed sites.

Reference docs in the Markata repository:
- `docs/guides/icons.md`
- `docs/guides/markdown-containers.md`
- `docs/guides/markdown-metrics.md`
- `docs/guides/markdown-checklists.md`
- `docs/guides/markdown-chart-fallback.md`
- `docs/guides/markdown-source-disclosure.md`

Rail card grids stay connected when responsive: horizontal above 1000px, vertical
with ring ticks below 1000px. Use the rail modifier instead of custom connector CSS.

### Standalone rendering and Python applications

`markata render --json` reads Markdown from stdin and returns HTML, feature
signals, and ordered assets without building a site. `--inline-assets` includes
bundled CSS/JS (including Mermaid and Chart.js). The official Python wheels expose
`from markata import render, render_async`; use `render_async` in async FastAPI
handlers and `result.document()` for a complete HTML response. For existing
layouts, insert the fragment inside `.post-content` and include both asset tag
fields. See `docs/guides/python-renderer.md` for asset serving and API scope.
Run `markata render --capabilities` to inspect the versioned standalone renderer
contract before building an integration. This command returns JSON without reading
stdin. Its feature list does not describe the full site build or a workspace.
For repeated independent renders in an integration, use `markata render --stdio`
and send one JSON request per line. Provide a unique `id`, `op: "render"`, and
`source`; set `unsafe`, `inline_assets`, and `asset_base` inside per-request
`options`. Read one JSON response per nonempty request line and stop with
`op: "shutdown"`. This transport does not load a site workspace.

For application integrations, `markata.appearance()` provides the site's picker and
asset catalog. Use `result.document(appearance=...)` for site article layout instead
of copying templates or modifying rendered HTML. Standalone rendering includes
bundled Lucide icons. CodeMirror and application editing behavior stay application-side.

## Browser-local WASM rendering

For browser-only Markdown apps, build `scripts/wasm-workbench.py --output DIR`.
Use its persistent `worker.js` rather than a rendering server. Wait for `ready`,
then send `{source, revision}`. Accept only the newest result. Serve the generated
`appearance/` assets and the matching `wasm_exec.js` beside `markata.wasm`.
Raw HTML is disabled; site-dependent plugins still require a full site build.
Wait for the demo's **Ready offline** status before testing offline reload.
See `docs/guides/wasm-workbench.md` for hosting headers and browser checks.

For a server backed Go editor, run `go run ./cmd/markata-workbench` from the
Markata source repository. The default URL is `http://127.0.0.1:8766/`; use
`--listen 127.0.0.1:8767` when that port is occupied. Applications can embed
`workbench.New()` from `pkg/workbench` at an origin root. It renders in process,
serves local appearance assets, and preserves drafts in browser storage.
This trusted local editor enables authored HTML inside a sandboxed preview.
It does not load a site's configuration or run its full build lifecycle.
See `docs/guides/go-workbench.md` for the HTTP contract and embedding example.

The Go workbench follows the Python preview protocol: request the full document
once, then set `include_document: false` and update the existing sandboxed frame
with `html`, `feature_head_html`, and `body_end_html`. Keep shared appearance
styles loaded between edits. Do not replace the iframe document on each render.

For renderer integrations, reuse the benchmark site post and rendering fixtures.
Run `python python/benchmark_editor.py` with an installed wheel and FastAPI dependencies.
See `docs/guides/renderer-integration-benchmarks.md` for timing boundaries and host-specific results.

For Go HTTP benchmarks, build `cmd/markata-workbench` and run
`python python/benchmark_go_editor.py --binary /path/to/markata-workbench`.
Use the same fixture hashes as the Python report. Keep cache misses separate
from repeated cached renders, and distinguish linked assets from inline assets.
See the integration benchmark guide for timing boundaries and stacking order.

For comparable WASM fixture measurements, serve the browser workbench and run
`uv run --with playwright python scripts/benchmark-wasm.py --output /tmp/wasm-benchmark.json`.
The report measures worker rendering, excluding startup, transfer, layout, and paint.
Keep these timings separate from HTTP latency.

The Python, Go, and WASM workbenches share typography, import/export, draft save
feedback, keymaps, and a 200,000 UTF-8 byte limit. Keep their editor UI consistent.
Preserve separate runtime transports, offline support, and documented raw HTML
policies. Browser storage belongs to each origin, including its port; compare
fonts with matching appearance settings. See the integration benchmark guide's
shared editor feature table before treating runtime differences as defects.

Official renderer wheels include readable Lucide/Feather notices in dist-info/licenses.
Executable installed wheels can render from read-only site-packages. Preserve
the executable bit when packaging; prefer the persistent Go server for frequent
interactive renders. See the Python renderer guide for packaging and size details.

## Searchable tables

Wrap one GFM table in `::: md-table` to opt in to reader-side search and a column selector. Ordinary Markdown tables remain sortable without search controls. Keep all data in the Markdown body for static reading and print. Do not use the component for a two-row table when ordinary prose or a comparison is clearer.

## Experimental Kubernetes selector article

For a local fixed-fixture experiment, enable the optional
`experimental_kubernetes_labs` hook. Use a `k8s-cluster` fence with `name` and
`fixture: selector-mismatch` or `fixture: selector-match`. Reference that name
with `cluster` in separate `k8s-view` and `k8s-action` fences. Put the view near
the evidence it explains. Use `operation: request` or `operation: repair-selector`
beside the relevant prose. Views of one name share state for that page.
Use another name for an isolated comparison. Keep the expected outcome in prose.
`repair-selector` is valid only for `selector-mismatch`. `k8s-topology` is
limited to the two selector fixtures; the readiness fixture uses
`k8s-readiness` and `k8s-view` instead. The latest completed request attempt
and last successful request are shared historical values across views; they
do not replace the current Pod or EndpointSlice observations.
Every cluster used by an action needs a start control in a `k8s-view`,
`k8s-topology`, or `k8s-readiness` fence. Unused cluster definitions fail the
build. Reload the article to reset its clusters. This integration uses
root-relative assets with the default post
template at the site origin root; custom templates and URL subpaths are not
supported.
Public author-configurable labs await issue #2279. Use the fixed selector
article for the exact admitted YAML contract. See `docs/guides/kubernetes-selector-lab.md`.

The separate maintainer-only `tools/kubernetes-labs/teaching.mjs` experiment
includes the closed `marker-v1` test fixture and `job-v1` finite-work article
profile. Both require explicit experimental opt-in and version 1, keep Markata
models/status separate from native engine Pods, and enforces logical
creation/byte/work limits. Do not interpret Job/CronJob, PVC/PV, StatefulSet,
CNPG or Longhorn YAML as native support or widen article allowlists. See
`docs/guides/kubernetes-teaching-models.md` before changing that seam.

For a node-loss scene, use `moment: node-loss` on `readiness-pair`. Label the
server stop, Node API removal and explicit **Markata teaching eviction**
separately from native ReplicaSet replacement and observed new Pod UIDs.
This engine has no native node-lifecycle eviction; do not claim cordon,
NotReady, grace-period detection or uninterrupted traffic. Restore creates a
fresh Node/server without migrating existing Pods. Only node-2/node-3 are
targets, one lost worker at a time. See `docs/guides/kubernetes-readiness-lab.md`.

For build-time fixed selector sources, replace `fixture` with
`source: {path: manifests/selector.yaml}` (or a directory). The path is relative
to the Markdown post, not a public static asset or the site root. Directory
YAML files are combined recursively in lexical path order; put Deployment
before Service. Alternatively use `source` with `repository` (public GitHub
HTTPS), `commit` (full 40-character SHA), and `subdirectory` (non-root clean
repository-relative directory). Never use branches, tags, credentials,
traversal, symlinks, Secrets, arbitrary YAML or the readiness fixture as sources.
Only the exact selector fixtures are admitted. Downloads happen during builds,
never in readers' browsers; Unix builds reuse only owner-verified, non-writable
private cache paths. Root-owned system ancestor aliases are allowed only with
trusted containing directories and resolved targets; symlinked cache roots
and records remain forbidden. Raw ancestor-alias targets with `..` components
are rejected before normalization. Shared writable caches are ignored; Windows
builds refetch pins rather than trusting an unverified ACL. Offline builds
require a trusted cache.
Source/copy outputs may retain the original Markdown declaration, so do not
put secrets there. Manifest-only edits are not yet watch/editor/incremental
dependencies: use a clean build after source edits/additions/removals. This
does not claim broader network isolation or close #2279.

The experimental `k8s-workspace` fence requires both its `fixture` field and
the referenced `k8s-cluster` definition to use the fixed `selector-match`
fixture. A matching workspace declaration does not make a mismatching cluster
valid. Allow one field per Apply: Deployment replicas 1–5 or Service
selector app `web`/`missing`. It reads frozen resource snapshots and informer
events from its article-scoped adapter. Keep draft, submitted, last-applied,
desired, and observed values separate. Label the limited command panel as a
simulated subset; supported `get` and `describe pod` commands must read the
same observed resource snapshots shown by the inspector. Restrict output
formats and command grammar explicitly. Reject every unsupported YAML field,
command, verb, resource, and flag with a diagnostic. Never imply real kubectl
or a real cluster. Separate `k8s-topology` and `k8s-action` request fences may
share the workspace's cluster name. Requests remain disabled during Apply,
observed Pod deletion, and other cluster mutations. After a mutation settles,
admission checks the current workload, Service selector, EndpointSlice, and
adapter routing observations before sending. Label the result as an actual
simulated engine response.
Runtime scale, selector, and Pod delete/replace deadlines cover the API call
and observation; a timeout closes that adapter. Reset before another action.
`replacePod()` returns `{ removedUID, replacementUID }` only after a new Pod
UID is observed, not necessarily Ready. Keep that distinction in captions.
Lead the workspace with a compact observed resource map: Deployment →
ReplicaSet → Pod cards, then Service → EndpointSlice endpoints and request
result. Place deletion beside its observed Pod and the request beside Service.
Keep the YAML editor as the visible change surface, collapse Original YAML by
default, and put resource/command details in disclosures. Show draft,
submitted, last-applied, and observed state separately. Explain the Edit →
Apply → Observe → `kubectl` → Request order in the article, not in the
map-only fence. After a simulated command runs, keep
its observed output visible below its input. Show the horizontal scroll hint
only when output overflows. Keep editor status concise because the map already
shows observed counts and requests. Keep the request result visible beside
the Service.

The `k8s-yaml` and `k8s-kubectl` fences place the editor and simulated
read-only command panel independently of `k8s-workspace`, `k8s-topology`, and
`k8s-action`. Set the same `cluster` and `fixture: selector-match` on each
fence so every placement reads and updates the one article-scoped store. The
combined `k8s-workspace` fence remains available; `part: map` limits it to the
observed resource map. This remains a fixed-fixture experiment, not a general
manifest editor or the official kubectl binary.
The static HTML retains its JavaScript-required diagnostic. After hydration,
keep map status about observed resources and editor status about draft and
Apply state. Reset every shared placement to its stopped baseline and clear
output from the closed cluster. Keep the map fence scoped to observations; do
not show an editor workflow rail or input-envelope caption there. Start the
workspace editor with conventional block-style YAML; the previous compact flow-map form
is also accepted. Keep the exact fixed Deployment and Service documents, key
order, and nested indentation. Write replicas as unsigned base-10 digits from
1 through 5; fractions, exponents, signs, and alternate numeric notation are
rejected. Use spaces, not tabs. Blank lines and comments are allowed, while
extra fields, documents, aliases, and unsupported syntax are rejected.

For a prose-first readiness story, define a `fixture: readiness-pair` cluster
and place `k8s-scene` fences with `moment: lifecycle`, `traffic`, or `probe`
next to the paragraphs they illustrate. For a side-by-side comparison, add a
second `readiness-pair` cluster and use `moment: compare` with `baseline:` set
to that second cluster. Scenes share their clusters and animate only observed
engine evidence; do not describe them as real traffic.

For the fixed readiness lesson, define two clusters with
`fixture: readiness-probe`, then reference them once with a `k8s-readiness`
fence using `baseline` and `probe`. It exposes only the tested HTTP probe
transition, observed Pod phase/Ready/UID/restart count, EndpointSlice count,
and actual fixed-request result. The probe and restore controls change only
the probe cluster; reset closes both clusters. A `k8s-view` placement that
references either readiness cluster reads the same article-scoped state.
The comparison shows the configured readiness response as input separately
from observed Pod and EndpointSlice values. Start each lane independently; the
matching probe action stays visible before startup with a reason, then changes
between Fail and Restore as its response changes. Send
request acts on one lane, and Reset experiment acts on both clusters.
Without JavaScript, the article keeps a recorded sequence table; it does not
show functional-looking controls. See `docs/guides/kubernetes-readiness-lab.md`.

The optional `k8s-topology` fence accepts `cluster` and optional plain-text
`title`. It shows only the adapter's Pod snapshots, reported node names,
Service selector, endpoint count, and simulated request result. Its controls
appear below the title and share state with other views and actions that name
the same cluster. The phase describes routing observation, not whole-cluster
health. Node count is a summary; do not draw unnamed or apparently empty nodes.
Selector relationship text is derived from the fixed fixture, not observed Pod
labels. Endpoint counts do not identify target Pods. Do not describe probes,
Deployment ownership, events, logs, latency, production metrics, or real
cluster state unless a future adapter exposes and verifies those fields.
Topology Send and standalone `k8s-action` request controls use the same
evidence-based gate. Wait for the observed Service, EndpointSlice, and complete
Pod snapshot for the fixture. For a matching `app: web` selector, endpoint
count must equal Ready Pod count. For `app: missing`, zero reported endpoints
is a valid demonstration of connection refusal. An unready readiness fixture
can also send when its Pod is observed but not Ready and the endpoint count is
zero. Keep the visible block reason next to the control, and recheck admission
at dispatch. Never imply that a prior request result reports the cluster's
current routing state.
When the current selector matches `app=web`, Send waits until the endpoint count
equals the Ready Pod snapshot, including after repair. Keep repair failures
visible in the action's live status if endpoint convergence fails after the
selector changes.

For a bounded request transcript, add `k8s-traffic` beside a start-capable
view, using the same cluster name. One request appends its settled result;
**Send six sequential requests** awaits each result before sending the next,
stops on an error, and retains at most six entries. A new batch replaces the
history, and Reset clears it. Requests use the shared admission gate and stay
blocked during mutations or until observations converge. Show a responding
Pod only when the response UID and name match an observed Pod; otherwise say
unknown. EndpointSlice membership does not identify a responder. Static
examples must be labeled recorded and non-live. See
`docs/guides/kubernetes-traffic-lab.md`.

## Terminal and engineering reports

Use `md-terminal` around separate command and output fences, with optional `data-label`, `data-exit-code` and `data-duration-ms`. Include metadata only from actual observed evidence; if unknown, omit it. Never fabricate successful exits or present a recorded transcript as live. Strip control sequences and secrets before publishing. Compose multiple steps with existing Markdown headings, roads or collapsible admonitions.
For finite work, the experimental `k8s-job` fence is self-contained: use a
generic `name`, outcome success/failure, completions 1–4, parallelism 1–2
(up to completions), and backoffLimit 0–5. Completions plus backoffLimit cannot
exceed six. Do not add a cluster definition for that name. Start and Advance
250 ms show stable Attempt cards, solid phase/exit chips, observed-exit counters
and a shared timeline beside **Markata model** Job conditions. Keep full native
Pod names and UIDs in the evidence ledger. Timeline times are observation
step boundaries, not exact kubelet times; do not add an authored engine seed.
Use one short model label per demo and keep reduced-motion/static evidence;
never describe this as native Kubernetes Job or OCI execution. Reset owns
terminal history cleanup. See `docs/guides/kubernetes-job-lab.md`.

For scheduling, use the self-contained experimental `k8s-cronjob` fence:
generic name, schedule `* * * * *`, `*/N * * * *` (N 1–59), or ascending
unique minute list `0,15,30,45 * * * *`. Only Forbid is supported; no arbitrary
templates, timezones, ranges or authored seed. Start anchors the engine at the
next `:30` UTC before its 120-second generation. Advance to next minute crosses
the visible UTC marker; Advance 1 second awaits actual Pod progress. A large
step is not proof of completion. Label skipped boundaries honestly and retain
model/native provenance; never call this native Kubernetes CronJob status.
Successful/failed history limits are 0–5, maxRuns 1–5, and maxMissedRuns 1–2;
the deadline is 0–120 seconds. Slots are reserved before creation and not
refunded by trimming. Native Pods remain until Reset. All questions share one
article scope: up to three question views, but only two live engines shared
with native/Job labs. A completed Job keeps its slot until Reset confirms
cleanup. Never add nested scope roots or recursive disposal; dispose each
explicit host root separately. Keep one question per scene, observed Job cards, bounded evidence,
mobile/light/dark, reduced motion and predicted static fallback. See
`docs/guides/kubernetes-cronjob-lab.md`.
