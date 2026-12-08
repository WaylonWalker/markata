# Kubernetes labs visual design (readiness-probe article)

Status: proposed design. Companion to [KUBERNETES_LABS.md](./KUBERNETES_LABS.md) (PR #2275, issues #2264 and #2263).

Scope: the first reader-facing article, a readiness-probe lab. This spec covers visual design, component states, responsive and accessibility rules, prose integration, static and feed fallbacks, and acceptance criteria. It does not stabilize author-facing syntax, change the runtime, or change product code.

Base: `origin/feat/kubernetes-labs-2264` at `105abdce`. Branch: `design/kubernetes-labs-visual-system`.

Contrast values in this document were computed with the WCAG 2.x relative-luminance formula from the hex values listed here. They must be rechecked after any palette change (see section 8).

## 1. Decisions

1. **One lab, two lanes.** The reader sees a Reference lane (readiness probe passes) and a Rollout lane (probe path is wrong, so pods never become Ready). The Rollout lane has a **Fix probe** action that changes it to Corrected on the same cluster. *Why:* the article's point is a before/after comparison. Two independent clusters, as in the spike, match the spike's isolation rule and make the difference visible without a separate page.
2. **Status is never color alone.** Every state is a shape, a text label, and a color. *Why:* the spike's status is text-only, and the reader must still understand the state in grayscale, with reduced color perception, or in forced colors.
3. **Lab-specific status tones.** Lab states use `--lab-*` tokens from section 8, not the existing `--color-success`, `--color-warning`, and `--color-error`. *Why:* in light mode those existing values fail 3:1 for graphics: success `#10b981` is 2.54:1 on white and warning `#f59e0b` is 2.15:1.
4. **No timing or performance numbers.** Comparison metrics are structural only: ready pods, selected pods, HTTP result, probe path. *Why:* the spec says "Do not infer real network performance" and the engine's timing is unverified.
5. **Prose carries the explanation.** The article must make the same point without the lab. The lab demonstrates; it does not hold the only copy of the outcome. *Why:* readers on feeds, with JavaScript disabled, or with a blocked bundle still get the lesson.
6. **No engine download until the reader asks.** The overview (decision 8) plays recorded fixtures inline in the page and loads no engine. The engine loads only after a reader presses **Load technical mode**, following the existing 3D-model embed pattern in `pkg/plugins/md_video.go`. Scroll position, visibility, and the adaptive-loading preference never trigger engine loading, and no engine request (bundle, module import, preload, or data) is made before the click. *Why:* the spec forbids engine imports on ordinary pages, and the bundle size is not yet measured (section 12).
7. **Feeds get text, a static image, and a link.** No script, no iframe, no live state. *Why:* feed readers strip or block script, and the spec requires that private content stay out of feeds.
8. **Two depths, one story.** The default is a *guided overview*: prose is the main interface, and a stage shows the state each step describes, driven by scroll position and Previous/Next buttons. The opt-in *technical walkthrough* adds inspection views backed by the live engine. Both depths read one step model (section 19). *Why:* teaching readers need the concept before the tooling, and a live engine should not be a prerequisite for understanding the article.
9. **Technical depth is simulated and allowlisted.** Inspection offers only read-only commands the runtime can truthfully produce, each a button, with no free-text input. The output is labelled "Simulated, not kubectl". A K9s-style multi-pane console is not offered in version 1. *Why:* the spike cannot yet supply endpoints, events, logs, or describe data, and a real-looking console would imply conformance the project has not verified (section 18.3).

## 2. Evidence reviewed

- **PR #2275 spike:** `tools/kubernetes-labs/runtime.mjs` (fixture, pod snapshot shape, request result shape), `browser.mjs` (busy guard, close and reset flow), `index.html` (raw spike UI; not a design reference), `README.md` and `spec/spec/KUBERNETES_LABS.md` (release gates and unsupported-resource rule).
- **Theme tokens:** `pkg/themes/default/static/css/variables.css`. Semantic colors, dark mode through `prefers-color-scheme`, spacing and radius scales, and motion curves (`--ease-out`, `--ease-in-out`, `--duration-press`).
- **Existing patterns:**
  - `main.css`: global `:focus-visible` outline, `(pointer: coarse)` target rule, `(prefers-contrast: more)` border rule, `(prefers-reduced-motion)` blocks, and `.post-content` rules including `> figure` margins.
  - `components.css`: additional reduced-motion blocks.
  - `code.css`: `pre` surface, border, and scrollbar treatment.
  - `admonitions.css`: callout pattern.
  - `pkg/plugins/md_video.go`: static poster, explicit load button, live status region, text help.
  - `layouts.css`: `--layout-content-max-width: 800px`.
  - `partials/adaptive-loading.html`: Auto, Save Data, Full Quality preference.
- **Specs:** `spec/spec/STATIC_VISUALIZATIONS.md` (SVG trust rules), `spec/spec/FEEDS.md` (private content in feeds).
- **Guided-progress precedents:** `spec/spec/ROADS.md` and `pkg/themes/default/static/css/roads.css` (scroll-mode progress, `steps` and `timeline` styles, reduced-motion behavior, readable without JavaScript); `pkg/themes/default/static/js/scroll-spy.js` (active section highlight; a clicked target stays active until the reader scrolls; reduced motion jumps instantly).
- **Other conventions:** `pkg/themes/default/static/js/adaptive-loading.js` (IntersectionObserver gating for media, with a user override); the theme's keyboard-shortcuts modal (single-key shortcuts are already taken site-wide).
- **Reference genres (judged, not fetched):** teaching articles, sanitized cluster documentation, and SRE postmortem demos. Section 16 records the conventions used.

## 3. Data contract audit

The design may show only what the runtime exposes. Current state:

| Need | Available now | Gap and design fallback |
|---|---|---|
| Pod name, node, phase, ready | Yes, from `snapshot()` | Node can be `null`. Show "node unknown". |
| Pod removed | Delete event removes the pod | No Terminating state exists. Do not design a termination animation until one is exposed. |
| Pending vs. probe failing | `phase` is available (`Pending`, `Running`, `Unknown`, or missing). `ready` is a boolean | `Pending` pods show as **Pending**. A `Running` pod with `ready: false` shows as **Not ready**. The snapshot cannot tell a starting container from a failing probe, so the UI claims neither. The inspector explains the probe path, gated by section 14 item 1. |
| Ready counts | Only the boolean `ready` per pod | Every count, such as "2 of 2", is computed by the UI and labelled **derived**. The engine reports no ready count. |
| Service endpoints | No. EndpointSlice is not in the snapshot | Until it is exposed, show "Service selects: yes or no" from the lane's fixture selector and mark the count as derived. Do not invent endpoint IPs. |
| HTTP result | `status`, `body`, `error` | Failure shape is unverified (`status: null` with `error`, or a non-2xx status). Treat both as **Failed**. Show the error text in the terminal. |
| Readiness probes | Not in the fixture. Engine support is unverified | **Blocking** for this article. See section 14. |
| Fix in place | No API | `scale()` already re-applies the Deployment on a live cluster. Add `fix()` the same way. Do not reopen the cluster. |
| Timing | Not measured | Show no milliseconds. |

## 4. Article structure and lab anatomy

This section describes the lab's shared anatomy. The overview (section 17) and the technical walkthrough (section 18) define how readers reach it. The reading order below is the technical depth's full lane walkthrough.

Reading order:

1. **Prose:** what a readiness probe does, and what a Service does with a pod that is not ready.
2. **Lab, initial state:** Reference is Ready, Rollout is Not ready. The reader starts both, waits, sends one request, and sees 200 on Reference and failure on Rollout.
3. **Prose:** why the rollout fails (the probe path is wrong, so the pod never becomes Ready).
4. **Lab, after Fix probe:** Rollout becomes Corrected. The reader sends again. Both lanes now return the same result.
5. **Prose and comparison table:** the outcome, with the table as the summary.

Anatomy:

```
+- Kubernetes lab: readiness probe -------------------------------------+
| Status line (polite, changes only on state transitions)              |
| [Send request to both]  [Reset both]                                 |
| +- Reference -------------------+  +- Rollout ----------------------+ |
| | Heading   Ready  pill         |  | Heading   Not ready  pill      | |
| | Topology (compact)            |  | Topology (compact)             | |
| | [YAML | Terminal] inspector   |  | [YAML | Terminal] inspector    | |
| | [Start] [Send] [- 2 +]        |  | [Start] [Send] [- 2 +] [Fix]   | |
| +-------------------------------+  +--------------------------------+ |
| Comparison table (structural metrics only)                           |
+----------------------------------------------------------------------+
```

Topology, compact:

```
Client --> node-1:31003 --> Service web --+--> pod A  [ok] Ready
 (NodePort)                              +--> pod B  [!]  Not ready
```

Broken-selection variant, which the spike actually models:

```
Client --> node-1:31003 --> Service web --x  (no ready endpoint)
                                             pod A  [ok] Ready, not selected
```

The second variant is the spike's selector-mismatch case. It differs from the readiness case, and the design must show both. Section 5.3 covers this.

## 5. Components and states

### 5.1 Status pill

| State | Icon (inline SVG, `aria-hidden`) | Label | Tone |
|---|---|---|---|
| Stopped | Empty dashed circle | Stopped | Muted |
| Starting | Half-filled circle | Starting | Info |
| Ready | Filled circle with check | Ready | OK |
| Not ready | Circle with horizontal bar | Not ready | Warn |
| Failed | Circle with cross | Failed | Error |
| Corrected | Filled circle with check, outlined | Corrected | OK |

Pill fill is a 12% tint of the tone in light mode and 16% in dark mode, with the tone as text. Contrast in section 8.

### 5.2 Lane

- **Anatomy:** heading (`h3`), one-line purpose, status pill, topology, inspector tabs, action row, lane summary sentence.
- **Summary sentence templates** (the only lane text that is announced):
  - "2 of 2 pods are ready. The Service can send requests to them."
  - "0 of 2 pods are ready. The Service has no ready pods to send to."
  - "Request 1 returned 200 OK."
  - "Request 1 failed. No ready endpoint answered."
  - "Probe path changed to /ready. Pods become ready on the next probe."
- **States:** Stopped, Starting, Rolling (some pods not ready), Ready, Request in flight, Request succeeded, Request failed, Corrected, Busy (another action is running), Error (cluster failed to start).

### 5.3 Topology and pods

Nodes: **Client**, **Node port** (`node-1:31003`), **Service** (`web`, NodePort), **Pods** (1 to 5 cards).

| Element | State | Visual | Text |
|---|---|---|---|
| Edge Service to pods | Pod selected and ready | Solid, 1px `--lab-outline` | none |
| Edge Service to pods | No ready endpoint | Dashed, `--lab-outline`, with a stop marker at the Service | "No ready endpoint" |
| Pod card | Ready, selected | Solid outline, OK icon | "Ready" |
| Pod card | Not ready (phase `Running`, `ready: false`) | Dashed outline, Warn icon | "Not ready" |
| Pod card | Pending (phase `Pending`) | Half icon, Info tone | "Pending" |
| Pod card | Ready, not selected (selector mismatch; derived from the fixture selector, since snapshots carry no labels) | Dashed outline, OK icon | "Ready, not selected by Service" |
| Pod card | Unknown phase | Question icon, muted | "Unknown" |
| Pod card | Newly added | Fades in (section 9) | none |

Rationale: "Ready, not selected" and "Not ready" are different failures that look alike at a glance. Showing them with different text and edge styles lets a reader tell the readiness case from the selector case.

Pod names come from the engine. Truncate them in the middle, keep the full name in the list and in `title`, and never rely on name length for layout.

Pod list: the pod list (`<ul>`) is the accessible equivalent of the topology. The topology is `aria-hidden`, and the lane summary sentence gives the same state.

### 5.4 Request (synchronized traffic)

See section 7. States: Idle, In flight, Succeeded, Failed. Results are text: "200 OK" or "Failed".

### 5.5 Buttons

| Control | Shown when | Unavailable reason (always visible as text, linked with `aria-describedby`) |
|---|---|---|
| Start | Lane stopped | "Lab is closed" if the page is unloading |
| Send request | At least one pod ready | "Wait for a ready pod" |
| Send request to both | Both lanes started | "Start both lanes first" |
| Replicas − / + | Lane started | "Minimum 1" or "Maximum 5" at the bounds |
| Fix probe | Rollout lane, Not ready, before Corrected | Hidden once Corrected |
| Reset | Lane started or failed | "Another action is running" while busy |

Button states: default, hover (border to `--color-border-strong`), focus-visible (existing 2px `--color-primary` outline, 2px offset), pressed (existing `--press-scale: 0.97`, `--duration-press` 160ms; no scale under reduced motion), unavailable (rule below the table), busy (label changes to "Starting…" and the lane gets `aria-busy="true"`).

**Unavailable controls.** Lab controls never use the native `disabled` attribute. A disabled element leaves the focus order and hides its reason from keyboard and screen-reader users. An unavailable control instead:

- keeps focus and sets `aria-disabled="true"`;
- shows its reason as visible text beside the control group, always rendered, never only on hover or focus;
- links the reason with `aria-describedby`;
- ignores activation: a click or key press does nothing, the reason stays visible, and no request, command, or fix runs;
- uses muted text plus the visible reason, never opacity alone.

Touch targets: at `(pointer: coarse)`, minimum 44×44 CSS px, matching the existing coarse-pointer rule.

### 5.6 Replica stepper

Label "Replicas", a minus button, a read-only value (`<output>`), a plus button. Range 1 to 5, default 2. At a bound, the relevant button is unavailable under the rule in section 5.5: `aria-disabled`, the visible reason, and guarded activation.

### 5.7 Inspector tabs

WAI-ARIA tabs: **YAML** and **Terminal**. Selected tab has a 2px `--color-primary` underline and `--color-text`. Unselected uses `--color-text-muted`. Arrow keys move selection, Home and End go to the first and last tab, and Tab moves focus into the panel.

### 5.8 YAML inspector

- Two documents, Deployment then Service, separated by `---`.
- `<pre><code>` with horizontal scroll inside the `pre`. Do not wrap YAML lines (`white-space: pre`). The spike's `pre-wrap` is for prose-like output only.
- Corrected state: the readiness path line carries a visible text marker, `# changed`. Do not rely on a colored bar alone.
- Syntax coloring is optional. If used, token colors must meet 4.5:1 on `--color-background`. Default is plain text with keys in weight 600.
- Label the block "Simulated manifest view: fixture echo, not observed cluster state". It shows the fixture as applied, so it cannot reveal engine-side defaults or drift.

### 5.9 Terminal inspector

- **Depth:** technical depth only (section 18). The overview never shows a terminal. The rules below apply to the technical depth.
- Heading line: **"Simulated output. Not kubectl."** This stays visible in every state.
- Transcript shows each command run, with its result beneath it. Column headings use the runtime's own field names (`NAME`, `NODE`, `PHASE`, `READY`) and do not imitate `kubectl` columns. `READY` is the engine's boolean, not a count.
- Example (illustrative; actual output depends on the engine). The request lines show one of the two unverified failure shapes (section 14 item 3). Derived lines are prefixed with `# derived:`.

```
Simulated output. Not kubectl.
$ get pods -l app=web
NAME   NODE    PHASE    READY
web-a  node-1  Running  true
web-b  node-1  Running  false
# derived: 1 of 2 pods ready (counted from READY)
$ request http://node-1:31003/
status: null
error: <engine error text, shown verbatim>
```

- Font `--font-mono` at `--text-sm`. Background `--color-background` with `--color-border`. Max height 14rem with internal scroll.
- Container `role="log"` with `aria-live="off"`. The reader reads the transcript; the status line announces results.
- Empty state: "No output yet. Run a supported command to see output."

### 5.10 Comparison table

| Row | Reference | Rollout (or Corrected) |
|---|---|---|
| Probe path | `/ready` | `/readiness` (Rollout) or `/ready` (Corrected) |
| Pods ready (derived from `ready`) | "2 of 2" | "0 of 2" |
| Selected by Service (derived from the fixture selector) | "2 of 2" | "0 of 2" |
| Last HTTP result | "200 OK" | "Failed" |
| Replicas | 2 | 2 |

Caption: "Simulated results from this page. Not a performance measurement." Empty cells read "—" with an accessible name "not run yet". The Rollout column header changes to "Corrected" after Fix.

The probe-path row uses fixture values that have not been verified against engine support. See section 14.

### 5.11 Static snapshot (no JS, before load, feeds)

Contents: a static topology figure (two pictures: Rollout before fix, Corrected after fix), the static comparison table, the YAML as static text, the terminal transcript as static text, and the **Load technical mode** button. Details in section 12.

### 5.12 Error and notice states

| Situation | Presentation | Role |
|---|---|---|
| Bundle fails to load | Inline notice: "Technical mode could not load. The overview and the recorded snapshot are unaffected." | `role="alert"` |
| Cluster start fails | Lane error: "Start failed: {message}. Reset and try again." | `role="alert"` |
| Another action is running | Unavailable reason shown as visible text (section 5.5) | none |
| Expected failed request | Lane status "Failed" and summary sentence | `role="status"` (summary only) |
| Page unloaded | Lab shows "Closed" if it is reopened from history | none |

Rationale: a failed request is the expected result on the Rollout lane, so it is not an alert. Cluster and bundle failures are real errors, so they are.

## 6. Layout and responsive behavior

Use **container queries** on `.k8s-lab` (`container-type: inline-size`), not viewport breakpoints. The lab can sit in the article column, in a sidebar layout, or in a narrower feed preview.

| Container width | Lanes | Topology | Table |
|---|---|---|---|
| 42rem and up | Side by side, each at least 20rem | Horizontal flow, about 12 to 14rem tall | Full table |
| 30rem to 42rem | Stacked | Horizontal flow | Full table |
| Under 30rem | Stacked | Vertical flow, pods as a 2-column grid | Stacked rows with labels |

- Minimum supported viewport: 320px. At 400% zoom, the lab reflows to one column. Only code blocks scroll horizontally.
- Pods use `grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr))`.
- Action rows wrap. Buttons do not shrink below their labels.
- The article prose width is unchanged. The lab fills the article column (`--layout-content-max-width`, 800px). No full-bleed in version 1.
- Vertical rhythm uses the existing `--space-*` scale. The lab's outer margin follows the `.post-content > figure` rule (`margin-block: 0 1.25em`).

## 7. Synchronized traffic

Sequence for "Send request to both":

1. The button is pressed. Both lanes enter **Request in flight** in the same frame, with a shared label "Request 1" above both lanes.
2. In each lane, a packet dot (`--lab-packet`) travels Client, then Node port, then Service. Each hop is about 240ms with `--ease-in-out`. The durations are visual; they do not claim network timing.
3. **Reference:** the packet continues to a selected ready pod. The pod gets one brief highlight, then the pill changes to "200 OK".
4. **Rollout:** the packet reaches the Service and stops at the stop marker, labelled "No ready endpoint". The pill changes to "Failed".
5. The status line announces once: "Request 1: Reference returned 200 OK. Rollout failed: no ready endpoint."

Rules:

- The cluster's simulated clock is not synchronized with UI animation. The design claims "dispatched together", not "simultaneous in cluster time".
- If one lane's request throws, the other lane still shows its result. The failed lane shows the error text.
- There is no autoplay. Motion runs only after the reader presses a button.

Reduced motion: no packet travel and no pod highlight. The final state is shown immediately: edges solid or dashed, the stop marker visible, and the trace written as a line in the terminal tab and in the lane caption ("Client, node-1, Service web, pod web-a, 200" or "Client, node-1, Service web, no ready endpoint"). The results are the same as in full motion.

## 8. Color, light and dark mode

### 8.1 Use existing tokens for surfaces

| Surface | Token | Light | Dark |
|---|---|---|---|
| Lab background | `--color-background` | `#ffffff` | `#111827` |
| Lane | `--color-surface` | `#f9fafb` | `#1f2937` |
| Lane and canvas border | `--color-border` (decorative only) | `#e5e7eb` (1.24:1) | `#374151` (1.72:1) |
| Node and edge outlines | `--color-text-muted` | `#6b7280` (4.83:1) | `#9ca3af` (6.99:1) |
| Body text | `--color-text` | `#1f2937` | `#f9fafb` |
| Muted text | `--color-text-muted` | `#6b7280` (4.83:1 on background) | `#9ca3af` (6.99:1 on background) |
| Focus | `:focus-visible` (existing), `--color-primary` | `#3b82f6`: 3.68:1 on white, 3.52:1 on `#f9fafb` | `#3b82f6`: 4.82:1 on `#111827`, 3.99:1 on `#1f2937` |

### 8.2 New lab tokens (add to the `tokens` layer in `variables.css`)

Light values are for `:root`. Dark values are for the `prefers-color-scheme: dark` block.

| Token | Light | Dark | Use | Contrast (light / dark) |
|---|---|---|---|---|
| `--lab-ok` | `#047857` | `#34d399` | Ready and Corrected icons and text | 5.48 on white; 9.23 on `#111827` |
| `--lab-warn` | `#92400e` | `#fbbf24` | Not ready icon and text | 7.09 on white; 8.79 on `#1f2937` |
| `--lab-error` | `#b91c1c` | `#fca5a5` | Failed icon and text | 6.47 on white; 9.35 on `#111827` |
| `--lab-info` | `#1d4ed8` | `#93c5fd` | Starting, info, and links inside the lab | 6.70 on white; 9.84 on `#111827` |
| `--lab-packet` | `#3b82f6` | `#60a5fa` | Packet dots and the tab underline (graphics only) | 3.68 on white; 5.77 on `#1f2937` |
| `--lab-outline` | `var(--color-text-muted)` | same | Node and edge outlines | 4.83 / 6.99 |

Pill fills (text on a tint of the tone):

| Pill | Light (12% tint, on white) | Dark (16% tint, on `#111827`) |
|---|---|---|
| OK | 4.63 | 6.73 |
| Warn | 5.88 | 7.58 |
| Error | 5.29 | 6.78 |
| Info | 5.57 | not measured. Use an outline pill (no fill) instead. |

### 8.3 Do not use for lab states

- `--color-success` (`#10b981`): 2.54:1 on white. Fails 3:1 for graphics in light mode.
- `--color-warning` (`#f59e0b`): 2.15:1 on white. Fails 3:1.
- `--color-error` (`#ef4444`): 3.76:1 on white. Passes for graphics only; fails 4.5:1 for text.

These values are fine for non-lab UI where they already pass. The lab uses `--lab-*`.

### 8.4 Mode rules

- Light and dark come from `prefers-color-scheme`, as the theme already does. Do not add a lab-only toggle.
- Do not use pure black or pure white inside the lab. Use the tokens.
- No box shadows inside the lab. It stays flat so the palette does not add extra contrast needs.
- Palette switching (`palette-switcher.css`, `palettes/`) changes text and surface tokens. Each palette must pass the table in 8.2 before the lab ships. Add a test that checks each palette's `--color-text`, `--color-surface`, and `--color-background` against the lab tokens.

## 9. Motion

| Element | Motion | Duration and curve | Reduced motion |
|---|---|---|---|
| Pod added | Fade in, scale from 0.96 | 200ms `--ease-out` | Instant |
| Packet hop | Move along edge | 240ms per hop, `--ease-in-out` | Not shown |
| Pod highlight on success | Opacity pulse, once | 160ms `--ease-out` | Not shown |
| Pill change | Color and text, no motion | Instant | Instant |
| Tab underline | Slide | 160ms `--ease-out` | Instant |
| Starting indicator | Half-circle icon. No spinner | Static | Static |

Rules:

- Animate only `transform` and `opacity`.
- Honor `prefers-reduced-motion: reduce` on the lab's root. Add the lab's rules next to the existing reduced-motion blocks, following the pattern in `main.css`.
- No animation runs without a reader action. Nothing auto-advances.
- Under reduced motion, the lab must still show every state. Motion carries no information on its own.

## 10. Accessibility

Structure:

- The lab is a `<section>` (or `<figure>` in the article) with an `aria-labelledby` pointing at its title. Lanes are `<section>` elements with their own headings.
- Topology is `aria-hidden`. The pod list (`<ul>`) and the lane summary sentence carry the same content.
- The comparison table is a real `<table>` with a `<caption>`.

Live regions:

- One `role="status"` per lane, containing only the summary sentence. It changes only on state transitions, not on each pod event.
- Pod events are coalesced to at most one update per 500ms.
- Request results are announced once, from one shared status line.
- Cluster and bundle errors use `role="alert"`.

Keyboard and focus:

- Tab order: lane heading, lane actions, inspector tabs, then the comparison table.
- Tabs follow the WAI-ARIA tabs pattern (section 5.7).
- After **Fix probe**, the button disappears. Move focus to the Rollout lane heading (`tabindex="-1"`) so focus is not lost.
- Unavailable controls keep focus and use `aria-disabled="true"`, never the native `disabled` attribute (section 5.5). Their reason is visible text, linked with `aria-describedby`. Activation is guarded, so nothing runs.

Color, contrast, and forced colors:

- Text meets 4.5:1 on its surface. Non-text indicators meet 3:1 (section 8).
- Forced colors: `@media (forced-colors: active)` uses `CanvasText` for borders, `currentColor` for icons, and `Highlight` for the packet and tab underline.
- `(prefers-contrast: more)`: borders become 2px, matching the existing rule in `main.css`.

Text size and zoom:

- Essential text is at least `--text-sm` (0.875rem). `--text-xs` is only for non-essential captions.
- The lab reflows at 320px and 400% zoom (section 6).

Reading without the lab:

- The prose states the outcome before the lab. A screen-reader user can read the article and the static snapshot without loading technical mode.

## 11. Prose integration

- **Writing:** a short paragraph before each lab states the expected outcome. Example: "When the probe fails, the pod stays out of the Service. Watch the Rollout lane." Body copy stays in `.post-content` at the article's default size. Lab text is `--text-sm` to `--text-base` because the controls are dense.
- **Placement:** the lab follows the explanation it demonstrates. It is not placed at the top of the article.
- **Headings:** the lab title is an `h3` under the article's `h2`. The article must not have a second `h1` from the lab.
- **Callouts:** instructions such as "Try this" use the existing `.admonition` pattern from `admonitions.css`.
- **Code duplication:** the YAML in the lab is the applied state. It is not a copy of the article's code blocks. Reference the code blocks in prose instead of repeating them.
- **Links:** no links inside buttons. Inline links in the lab, if any, use the existing link colors.
- **Authoring syntax:** not stabilized. This spec assumes the renderer provides a wrapper with `data-` attributes for the live island and the static fallback. The exact markup is decided by the renderer work in #2264, not here.

## 12. Static, no-JS, and feed fallbacks

Three delivery tiers:

| Tier | Who | What the reader gets |
|---|---|---|
| 1. Overview | JavaScript enabled | Stage changes from recorded fixtures. No engine download (section 17) |
| 1b. Technical | JavaScript enabled, reader pressed **Load technical mode** | Live simulated cluster with inspection views (section 18) |
| 2. Static | Default markup, no JS, Save Data, or bundle failed | Static figures, static table, static YAML and transcript, and the load button (hidden if JS is off) |
| 3. Feed | RSS, Atom, JSON | Summary text, the outcome table as text, a static image, and a link to the canonical article |

Rules:

- **Static is the default markup.** It is in the HTML at build time. Technical mode loads only when the reader asks for it. This follows the 3D-model embed pattern.
- **Build-time output is committed, not generated.** The static figures and transcripts come from recorded runs of the spike, saved as fixtures in the repository. Site authors must not need Node.js at build time. This follows the spec's "No Node.js requirement for site authors or readers".
- **Static SVG follows the trust rules** in `STATIC_VISUALIZATIONS.md`: no scripts, no external references, no event handlers, and only fragment `href` values. Feed readers often block SVG, so feeds use a PNG with alt text. The article may use SVG.
- **Feeds exclude the lab.** They include the summary text, the table as text, the static image, and a link. No script, no iframe, no live state.
- **Feed content must not include private or encrypted content** (`FEEDS.md`).
- **Alt text** for the static figure states the outcome, not the layout. Example: "Rollout lane before fix: 0 of 2 pods ready; the Service has no ready endpoint. After fix: 2 of 2 ready; request returns 200 OK."
- **Adaptive loading** (Auto, Save Data, Full Quality) changes no engine load in this design. Technical mode is never loaded by scroll, visibility, or any preference. It needs the explicit **Load technical mode** click, and no engine request is made before it. The overview's fixtures are inline in the page, so the overview makes no request at all. If the fixtures move to separate files later, a scroll-triggered fetch is allowed only for those fixture files. It is never allowed for engine code or data.
- **Payload:** the bundle size is not known. Measure it before committing to a budget. Do not write a size on the button until it is measured.

## 13. Copy deck

- Lab title: "Kubernetes lab: a readiness probe"
- Lane names: "Reference" and "Rollout". After fix, the Rollout lane shows "Corrected".
- Depth switch: "Overview", "Technical", "Depth"
- Buttons: "Start", "Send request", "Send request to both", "Fix probe", "Reset", "Reset both", "Load technical mode", "Previous step", "Next step", "Clear transcript", "Copy transcript"
- Unavailable reasons: "Start first", "Wait for a ready pod", "Another action is running", "Minimum 1", "Maximum 5"
- Status pills: "Stopped", "Starting", "Ready", "Not ready", "Failed", "Corrected"
- Summary sentences: see section 5.2
- Caption: "Simulated results from this page. Not a performance measurement."
- Terminal banner: "Simulated output. Not kubectl."
- Static-state notice: "Technical mode not loaded. The results below are a recorded snapshot."
- Overview footer: "Recorded simulated run. Not a live cluster. Not Kubernetes."
- Technical banner: "Simulated cluster, running in your browser. Not Kubernetes, not kubectl, and not connected to any cluster."

## 14. Blockers and open questions

These decide whether the article can ship as described.

1. **Readiness probe support (blocking).** The spike's fixture has no readiness probe. The engine's probe modeling is unverified. `KUBERNETES_LABS.md` says unsupported resources "must be diagnosed rather than silently emulated". **Gate:** no readiness-probe claim, probe-path manifest line, or "Not ready" Rollout state may ship until probe support is verified. Overview steps 2 to 4 and the probe-path rows depend on it. **Fallback if unsupported:** show the diagnostic "Readiness probes are not simulated by this engine" in place of those steps, re-scope the article to the selector case (the spike's current scenario, where pods are ready but not selected), and retitle the article. Do not fake probes with a flag.
2. **Endpoints in the snapshot.** The lab needs EndpointSlice data to show real "selected" counts. Until then, the counts are derived and labelled as such.
3. **Failure response shape.** Confirm whether a failed request returns `status: null` or a non-2xx status, and make the UI handle both.
4. **`fix()` on a live cluster.** Confirm that re-applying the corrected Deployment updates pod readiness without reopening the cluster.
5. **Terminating state.** Decide whether the snapshot should expose deletion. Without it, pod replacement cannot be shown honestly.
6. **Pod naming and node names.** Engine names are unverified. Layout must not depend on them.
7. **Bundle size and startup time.** Measure before the button or budget copy is final.
8. **Logo and trademark.** Use text and neutral glyphs. Do not use the Kubernetes wheel as a graphic in the lab without confirming CNCF logo guidelines.
9. **Recorded fixtures (blocking for the overview).** The overview's five states must come from committed runs of the spike. Those runs are unverified until the install and test gates in `KUBERNETES_LABS.md` pass. A drift test must fail when the live model and a fixture disagree (section 19).
10. **Post layout width.** The desktop sticky stage (section 17.5) needs about 1100px of article container. `layouts.css` gives the article column 800px. Confirm the width, or ship the inline stage at all widths.
11. **Site header and bottom bar.** The mobile control bar (section 17.5) must not collide with a sticky site header or the browser's bottom UI. Verify both on a real mobile viewport.

## 15. Verification plan and acceptance criteria

### Manual

- Screenshots at 320px, 390px, 768px, and 1200px, in light and dark mode.
- Reduced motion emulated: no packets, no pod fade, and all states still shown.
- Forced colors and `prefers-contrast: more` emulated.
- 200% and 400% zoom: no two-dimensional scroll outside code blocks.
- Keyboard-only run through start, send, fix, tabs, and reset.
- Screen reader spot check: status announcements happen once per transition.

### Automated

- Browser accessibility scan (axe or equivalent) on the lab, both light and dark, at two widths. The repo's `just pr-check --browser` path is the expected runner for editor changes; use the closest equivalent for this lab.
- Contrast test for `--lab-*` tokens and each palette in section 8.
- Snapshot tests for the static fallback: the static figures and table match the committed fixtures.
- Feed test: the feed item contains no `<script>`, no `<iframe>`, and no live-state markup.

### Screenshot acceptance (deferred)

No screenshots are made from the spike, from mockups, or from this document. Screenshots are taken only from a built lab, after the renderer wiring exists (#2264, #2267). Each capture set records the commit SHA, viewport width, color scheme, reduced-motion setting, depth (overview or technical), step, and palette.

Required captures when the UI exists:

- Overview steps 1 to 5 at desktop width and at 375px, in light and dark mode.
- Technical lanes at 320px, 390px, 768px, and 1200px, in light and dark mode.
- Forced colors and `prefers-contrast: more`, for at least one step per depth.
- Reduced motion on the request-flow state. It must show the static form (section 7).
- 400% zoom on technical lanes.

Pass criteria for each capture:

- No clipped text, and no horizontal page scroll outside code blocks.
- Status is readable in grayscale. Check by converting the capture.
- No overlap between the overview control bar and the last visible paragraph.
- Every state has a visible text label.
- The technical banner (section 18.1) is visible in every technical capture.

### Design-agent critique acceptance (deferred)

A design-agent critique reviews the screenshot set, the built page's DOM snapshot, and this spec. It does not replace the automated accessibility scan.

- **Inputs:** the screenshot set, the DOM snapshot, the commit SHA, and this spec.
- **Output:** findings classified as blocking, major, or minor. Each finding cites a spec section and at least one capture.
- **Blocking findings** include:
  - any claim that the capability matrix (section 18.2) does not support;
  - any timing, latency, IP address, or hostname that is not from the fixture;
  - color-only status;
  - the overview loading the engine;
  - K9s-style chrome, a typed shell, or a `kubectl` prompt;
  - a stage that repeats content for screen readers.
- **Usefulness:** the overview must pass the prose-only check in section 17.9.
- A critique without capture references is rejected.
- A critique must be reproducible from the same inputs. It does not mark a build as passing.

### Acceptance criteria

1. Every lab state in sections 5.1 to 5.12 has a visible text label and an icon, and the state is readable in grayscale.
2. All lab text meets 4.5:1 and all non-text indicators meet 3:1 in light and dark mode.
3. No lab state uses `--color-success`, `--color-warning`, or `--color-error` (section 8.3).
4. The reader can complete the full article sequence (start, send, fix, compare) on a 320px viewport using only the keyboard or touch.
5. Reduced motion removes all packet and pod motion and shows the same results.
6. Without JavaScript, the article shows the outcome, the table, and the static figure.
7. The feed item has no script, no iframe, and no live state.
8. The comparison table has no timing or latency values.
9. The terminal banner "Simulated output. Not kubectl." is visible in every terminal state.
10. The prose states each lab's expected outcome before the lab.
11. Blockers in section 14 items 1 to 4 are resolved or the article is re-scoped in writing before the lab is wired into the renderer.
12. Before **Load technical mode** is pressed, the network log shows no request for any engine asset: no bundle, module import, preload, or data file. Scroll, visibility, and adaptive-loading settings cause no engine request. The overview makes no lab-data request at all.
13. Overview steps change from scroll position alone and from Previous/Next. Each step's stage matches its fixture, and the rail and stage agree after any change.
14. Scroll-driven changes are not announced. Button-driven changes are announced once, through one polite status line.
15. The technical depth shows only the commands in section 18.2 marked "Supported" or "Simulated manifest view". Every other command is absent, and a note says why.
16. The technical depth's banner ("Simulated, not Kubernetes or kubectl") is visible in every state, and no output contains timestamps, IP addresses, or hostnames other than the fixture's own names.
17. At 320px, Overview and Technical both reflow to one column. Technical lanes switch by a segmented control. Neither depth needs two-dimensional scrolling outside code blocks.

## 16. Reference genres and component judgments

The owner asked for judgments against three reference genres. These judgments use each genre's conventions. No specific published pages were fetched. Exemplar links can refine them later.

| Genre | Readers come for | It teaches through | Failure to avoid here |
|---|---|---|---|
| Teaching article | One idea, then one action | Prose, one action per step, expected result before the action | A dashboard before the concept; several competing controls |
| Sanitized cluster documentation | Mapping real-shaped output to its meaning | Manifests and command output with stable columns and a visible "sanitized" or "simulated" label | Output that looks real but is invented: fake addresses, hostnames, times, or a `kubectl` prompt |
| SRE postmortem demo | How the incident unfolded and what changed | An ordered timeline, impact, contributing factor, change, and verification | Timestamps, percentiles, and latency graphs. This lab measures none of them |

Component judgments:

| Component | Teaching | Sanitized docs | Postmortem | Decision |
|---|---|---|---|---|
| Step sequence with an expected result | Strong fit | Neutral | Matches the timeline | Keep. This is the overview's spine |
| Timeline rail (`steps` road) | Good for progress | Not used | Core genre | Keep in scroll mode. No times |
| Topology diagram | Helps once; overwhelms if shown first | Useful as a compact path | Too much architecture | Overview: an ordered path list. Technical: compact topology |
| Manifest excerpt with `# changed` | Strong at the diagnosis step | Core genre | Evidence excerpt | Keep. Overview shows an excerpt; technical shows the full manifests |
| Terminal transcript | Late and optional | Core genre, if labelled | Evidence snippet | Technical only. The overview shows one evidence line |
| Comparison table (structural) | Good summary | Good | Matches "impact" | Keep in both depths |
| Latency or throughput graphs | Misleading | Misleading | Common, but unsupported here | Reject |
| Multi-pane K9s-style console | Overwhelming | Not a documentation pattern | Not a postmortem pattern | Reject for version 1 (section 18.3) |
| Packet animation | Decorative after first use | Not used | Not used | Technical only, with a static reduced-motion form |
| Sticky stage (desktop) | Helps track state | Not used | Not used | Keep only if the layout grants width. Otherwise inline |
| "What to notice" callout | Strong fit | Fits notes | Fits lessons learned | Keep. Use the existing admonition pattern |

## 17. Experience depth A: guided overview (default)

Rule: the reader learns the concept from prose. The stage shows the state that the prose describes. The article must still make sense with the stage hidden, broken, or absent.

### 17.1 Steps

The steps follow a postmortem shape, with no times. Each step is an `h2` in the article.

| # | Step heading | Stage state | Prose job | Stage summary |
|---|---|---|---|---|
| 1 | Baseline: both pods are ready | `baseline` | Define readiness | 2 of 2 ready. Request: 200 OK |
| 2 | The rollout breaks | `rollout-broken` | Show the impact | 0 of 2 ready. Request: failed, no ready pod |
| 3 | Find the cause | `evidence` | Explain the probe path | Manifest excerpt with the `readinessProbe` path line marked `# changed` |
| 4 | Fix and verify | `corrected` | Show that the fix works | 2 of 2 ready. Request: 200 OK |
| 5 | What changed | `compare` | Summarize | Structural comparison table (section 5.10) |

Each state is a recorded fixture: committed data generated from a spike run, not a live cluster. Each fixture carries the line "Recorded simulated run." The fixtures are inline in the page markup, so the overview adds no network traffic. Steps 2 to 4 depend on probe support (section 14 item 1). If probes are unsupported, use that item's fallback instead of these steps.

### 17.2 Stage anatomy

The stage is HTML, not a canvas, so it keeps text, theme tokens, and screen-reader access.

- Header: "Lab state · Step n of 5", with the status pill (section 5.1).
- Summary sentence (section 5.2 wording).
- Pod list: name, status icon with text, and node name (`node-1`). Snapshot fields only. Counts such as "2 of 2 ready" are derived from the boolean `ready` and are marked derived, as in section 5.10.
- Request line: "Request: 200 OK" or "Request: failed, no ready pod".
- Footer: "Recorded simulated run. Not a live cluster. Not Kubernetes."

### 17.3 Scroll state

- **Active step:** the step whose heading crosses a reading line at about 40% of the viewport height. Implement this as an `IntersectionObserver` band on the five step sections.
- **Debounce:** change the stage only after a new step has stayed in the band for 120ms. Update at most once every 150ms during fast scrolling.
- **Pinning:** a Previous, Next, or rail click pins the stage to that step. The pin releases when the reader scrolls out of the pinned section. This matches the clicked-heading rule in `scroll-spy.js`.
- **Native scrolling only:** no scroll snapping and no scroll hijacking.
- **No JavaScript:** all five stages render inline inside their steps, and the rail is a plain linked list.

### 17.4 Controls

- **Rail:** a ROADS `steps` road in scroll mode, with the five step anchors as entries. Its active marking follows `ROADS.md`. Without JavaScript, the rail is a linked list. ROADS already requires this.
- **Control bar:** Previous and Next buttons, each named for its target step ("Next step: The rollout breaks"). At the ends, the relevant button is unavailable under the section 5.5 rule: `aria-disabled`, the visible reason "First step" or "Last step", and guarded activation.
- **Button or rail action:** scrolls to the target step heading, sets the stage, and pins it (section 17.3). Focus moves to that step's heading (`tabindex="-1"`) so keyboard users continue from the right place.

### 17.5 Responsive behavior

- **Wide** (container at least 1100px, to be confirmed against `layouts.css`, section 14 item 10): two columns. Prose stays at about 66ch on the left. A sticky stage sits on the right, below the site header.
- **Narrower:** the stage renders inline above step 1. A compact control bar is sticky at the bottom of the viewport, at most 3.5rem tall, with `env(safe-area-inset-bottom)` padding. It shows "Step n of 5 · status", Previous, and Next. The bar appears only while the lab section is in view. The article reserves bottom padding so the bar never covers the last paragraph.
- **Narrow rail:** when a `steps` entry column is narrower than 110px, ROADS already draws the rail as a `timeline`. The overview relies on that rule rather than a separate breakpoint.

Rationale: a sticky stage on a phone takes space from the prose the reader came for. The bottom bar keeps the controls in thumb reach without covering the content above it.

### 17.6 Theme

- Prose uses existing tokens. The stage uses the `--lab-*` tokens (section 8).
- The stage surface is `--color-surface` with a `--color-border` edge. It has no shadow.
- The stage has no images, so light and dark mode need no separate assets.
- The feed image (section 12) is the only static raster. It is a neutral light version that reads in feed readers.

### 17.7 Motion

- A stage change crossfades in 200ms with `--ease-out`, on opacity only.
- The rail's active marker slides in 160ms with `--ease-out`.
- An optional scroll-linked progress bar may use `animation-timeline: view()`, but only inside `@supports (animation-timeline: view())` and `prefers-reduced-motion: no-preference`. Otherwise, use the ROADS scroll progress.
- Reduced motion: stage changes are instant, Next and Previous jump instantly, and progress is static.
- Nothing autoplays. Nothing moves without a reader action or scroll.

### 17.8 Accessibility

- The step sections are `h2` headings in reading order. The stage is a `role="region"` labelled "Lab state: step n of 5".
- Scroll-driven changes are not announced. Button-driven changes are announced once, through one polite status line.
- The active rail item has `aria-current="step"`.
- The control bar is a `role="navigation"` labelled "Lab steps". Its buttons carry their target step names.
- Keyboard access: normal Tab order. No single-key shortcuts, because the site's shortcuts modal already owns keys.
- Arrow keys work only when focus is inside the lab's rail or control bar.

### 17.9 Usefulness check

The overview succeeds when a reader can answer three questions without the stage: what a readiness probe controls, why traffic failed during the rollout, and what changed to fix it. Review the prose alone against these questions before accepting the overview.

## 18. Experience depth B: technical walkthrough (opt-in)

### 18.1 Gate and honest labels

- The depth switch (section 19) reveals a **Load technical mode** button. The engine loads only after that press.
- A banner sits at the top of the technical view in every state: "Simulated cluster, running in your browser. Not Kubernetes, not kubectl, and not connected to any cluster."
- The header carries the same text as a badge.

### 18.2 Capability matrix

| Surface | Command or view | Status | Basis |
|---|---|---|---|
| Pod list | `get pods -l app=web` | **Supported** | Output is the snapshot's own fields: `name`, `node` (may be null), `phase` (defaults to `Unknown`), and `ready` (boolean). A count such as "1 of 2 ready" is derived and labelled as such |
| Pod detail | Select a pod: name, node, phase, ready | **Partial** | Only the snapshot fields. No probe configuration, conditions, or restart counts |
| Service manifest | `get service web` | **Simulated manifest view** | Fixture echo of the applied object. Not observed cluster state |
| Deployment manifest | `get deployment web` | **Simulated manifest view** | Fixture echo of the applied object. Not observed cluster state |
| Request | `request http://node-1:31003/` | **Supported** | Prints the runtime's own `status`, `body`, and `error` fields, verbatim. The failure shape is unverified (section 14 item 3) |
| Endpoints | `get endpoints web` | Not offered | EndpointSlice is not exposed |
| Events | `get events` | Not offered | The Event informer is not subscribed |
| Describe | `describe pod ...` | Not offered | Conditions, probe configuration, and restarts are not in the snapshot |
| Logs | `logs ...` | Not offered | No log API |
| Free text, `:` command mode, `/` filter | Typed input | Not offered | Implies command conformance and needs a parser and UX scope |

Each "Not offered" row is listed in a small note inside the technical view, with its reason. Readers learn the boundary from the lab, and nothing is quietly missing.

### 18.3 Verdict on K9s-style inspection

- A K9s-style multi-pane console is **not supportable honestly** in version 1. Its panes, keys, and log and event views depend on data the runtime does not expose.
- A **reduced inspector is supportable**: four read-only commands from the table above, plus a pod detail view limited to snapshot fields. Its output is labelled "Simulated, not kubectl".
- Do not add a typed shell. A typed shell would be a parser and a conformance claim.

### 18.4 Layout and interactions

- **Lanes:** the Reference and Rollout lanes from section 5.2, each with a topology and a status pill.
- **Pods:** a listbox pattern (section 18.8). Arrow keys move the selection, Enter opens the pod detail beneath the list, and Escape returns focus to the list.
- **Inspector tabs:** **Commands** and **Manifests** replace the YAML and Terminal labels in section 5.7.
- **Commands:** one button per allowlisted command, labelled with the exact command text. Each button runs only when its lane is started. Unavailable commands follow section 5.5: `aria-disabled`, a visible reason, and guarded activation.
- **Transcript:** each command line is echoed, followed by its output. There are no timestamps, and the newest output is at the bottom. A **Clear transcript** button and a **Copy transcript** button sit above it. Copy writes plain text with the simulated banner included.
- **Manifests:** the YAML from section 5.8, with `# changed` after a fix.

### 18.5 Responsive behavior

- **Wide:** both lanes side by side, as in section 6.
- **Narrow:** a segmented control (Reference | Rollout) replaces the side-by-side lanes under 30rem.
- Command buttons wrap. Each has a 44px minimum target at `(pointer: coarse)`.
- The transcript limits its height to 12rem on narrow screens and scrolls inside itself.
- The YAML `pre` is focusable (`tabindex="0"`) so keyboard users can scroll it, as axe requires for scrollable regions.

### 18.6 Theme

- The transcript uses `--color-background` with a `--color-border` edge. It is never a black terminal panel, in light or dark mode.
- The prompt marker `$` uses `--color-text-muted`.
- Errors use `--lab-error` and always begin with the text "error:".
- Code syntax coloring is off by default, as section 5.8 allows.
- No blinking cursor.

### 18.7 Motion

- Transcript lines appear with no animation. The text is written in full, with no typewriter effect.
- Command buttons use the existing press scale from section 5.5.
- Packet motion runs only on a request, as section 7 describes. Reduced motion shows the static form.
- Nothing blinks, scrolls, or types by itself.

### 18.8 Accessibility

- The pod list is a `role="listbox"` with roving `tabindex`. The selected option has `aria-selected="true"`. Arrow keys move between pods, and Home and End go to the first and last pod.
- The transcript is `role="log"` with `aria-live="off"`. Readers move through it. Status changes are announced by the lane's status line.
- **Copy transcript** and **Clear transcript** report their result through one polite status line ("Transcript copied" or "Transcript cleared").
- Command buttons are real buttons with exact command names. Unavailable commands follow section 5.5: `aria-disabled`, a visible reason linked with `aria-describedby`, and guarded activation.
- Forced colors and `prefers-contrast: more` follow section 10.

## 19. Depth switch and shared state contract

### 19.1 Switch

- A segmented radio group labelled "Depth" with two options: **Overview** and **Technical**. Overview is the default.
- Arrow keys move the selection inside the group. Selecting a depth moves focus to that view's first heading.
- Switching to Technical does not load the engine. The engine loads only when **Load technical mode** is pressed. A later switch back to Technical reuses the loaded engine for the rest of the page session.
- The depth switch does not use single-key shortcuts.

### 19.2 Shared step model

One model drives both depths:

```text
step: 1..5                                             // the active step
lanes.<name>.pods: [{ name, node, phase, ready }]      // snapshot fields only; node may be null
lanes.<name>.derived: { readyCount, selectedCount }    // computed by the UI and labelled derived
lanes.<name>.fixture: { probePath, selector, replicas } // from the applied fixture, not engine state; probe fields gated by section 14 item 1
lanes.<name>.request: null | { status, body, error }   // the runtime's request() result, unchanged
```

- **Overview:** reads the recorded fixtures for steps 1 to 5 (section 17.1), inlined in the page.
- **Technical:** produces the same model from the live engine.
- **Drift test:** for each scripted step, the live model must equal the recorded fixture, field for field. A failing test means the overview's story no longer matches what the engine produces. Regenerate the fixture or fix the runtime before release (section 14 item 9).

### 19.3 Switching state

- Overview to Technical opens on the same step, showing the live lanes in the matching state.
- Technical to Overview returns the reader to the prose heading for the current step.

### 19.4 Failure behavior

- If the engine fails to load, Technical shows the error (section 5.12). Overview is unaffected.
- If the fixtures fail to load, Overview shows the static text for that step. The page still reads in order.

## 20. Out of scope

- Any change to `tools/kubernetes-labs/`, to the runtime, or to the renderer.
- Author-facing syntax for the lab.
- A new palette, theme, or site-wide redesign.
- Latency, throughput, or performance visualization.
- Real `kubectl`, K9s, or Helm surfaces (non-blocking per the spec).
- Multi-cluster layouts beyond the two lanes.
- A K9s-style multi-pane console, `:` command mode, `/` filters, or a typed shell (section 18.3).
