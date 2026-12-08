# Kubernetes labs visual design

Status: proposed design, revision 3. Companion to [KUBERNETES_LABS.md](./KUBERNETES_LABS.md) (PR #2275, issues #2264, #2263, #2267).

Scope: reusable lab views (the architecture) and the first readiness-related article's showcase. This spec is design only. It changes no product code, runtime, renderer, or `tools/kubernetes-labs/` file, and it makes no screenshots.

Base: `origin/feat/kubernetes-labs-2264`. Branch: `design/kubernetes-labs-visual-system`.

## 0. Revision 3 (owner review of PR #2276)

This revision supersedes the earlier depth-based structure. Owner points and their sections:

| Owner point | Where it is addressed |
|---|---|
| Architecture is reusable, independently placed views bound to named, page-scoped clusters. The five-step recorded overview is an optional showcase, not the architecture | Sections 1, 4, 8 |
| Shared state across distant views, cluster isolation, unmount and remount, sync actions | Section 4 |
| Send is available once Service routing and the pod informer have converged, even with zero ready pods or zero route evidence. Gate on convergence, not success or readiness. Reset needs cancel and bounded recovery | Sections 5.2 and 5.5 |
| Routes appear only from Service or EndpointSlice evidence. Selector matches are expected only. Do not infer probe failure from running and unready | Section 6 |
| Switching recorded and live preserves live state. Scroll never re-runs mutations. Show divergence. Specify cancellation, timeouts, and concurrency | Sections 5, 8 |
| Compare normalized semantic fixtures with provenance. No byte equivalence of raw pod, node, or error output | Section 15 |
| Radio groups keep native keyboard behavior. Touch and selection never move focus to other content. Moving focus to content needs an explicit control | Sections 8.3, 13.3 |
| Showcase is scoped to the verified selector case until probes are verified | Sections 1, 8.2, 19 |

## 1. Decisions

1. **Views, not a lab page.** A lab is a set of views (pods, routes, request, topology, manifest, transcript, compare, controls). Each view is placed anywhere in the article and bound to one named cluster. *Why:* the same cluster can be shown as a diagram, a list, and a comparison in different places, and each view can be reused in other articles.
2. **One store per page.** Cluster state lives in a page-scoped store keyed by cluster name. Views read from the store and never own cluster state. *Why:* views placed far apart stay in sync without sharing DOM, and remounting a view cannot lose or re-run state.
3. **Clusters are isolated by name.** Each named cluster has its own engine instance, seed, informers, operation queue, and fixture. *Why:* one lab's failure or reset must not change another lab's state.
4. **Evidence before claims.** A route is shown as routed only when Service or EndpointSlice evidence says so. A selector match is labelled expected. A running pod that is not ready is labelled "not ready, cause not reported." *Why:* the runtime does not expose endpoints or probe causes, and the spike's own rule is to diagnose unsupported data rather than emulate it.
5. **Convergence gates actions, not success.** Send becomes available when the cluster has settled, meaning its state is known. It does not wait for pods to be ready or for a request to succeed. *Why:* a broken lane with zero ready pods must still be testable, and its failure is the lesson.
6. **No silent swap; scroll is read-only.** Switching between recorded and live sources never re-runs a mutation. Scroll changes which recorded step is described. It never sends an operation. *Why:* a reader scrolling past a step must not change a live cluster.
7. **Normalized comparison.** Compare views read normalized semantic records with provenance, never raw pod names, node names, error text, or bytes. *Why:* engine output is not stable across runs, and equality of raw output would be a false test.
8. **No engine request before explicit activation.** Scroll, visibility, and adaptive-loading preferences never load engine code or data. The recorded showcase fixtures are inline in the page. *Why:* the spec forbids engine imports on ordinary pages, and the bundle size is not yet measured (section 12).
9. **Simulated, allowlisted inspection.** Inspection shows only read-only views the runtime can supply, labelled "Simulated". No typed shell and no K9s-style console in version 1 (section 18).
10. **Showcase scope: selector case only.** The showcase covers the verified selector mismatch. Readiness-probe steps are excluded until probe support is verified (section 19 item 1).
11. **Focus stability.** Changing a selection, switching a source, loading a view, or completing an operation never moves focus or scrolls the page, except when the control that had focus is removed by the reader's own action (section 13).
12. **Prose carries the explanation.** The article states each expected outcome in text before the views show it. Feeds and no-JavaScript readers get the same outcome. *Why:* a lab demonstrates; it does not hold the only copy of the lesson.
13. **Unavailable controls stay focusable.** Lab controls never use the native `disabled` attribute. Unavailable controls use `aria-disabled`, a visible reason, and guarded activation (section 7.5).
14. **Status is never color alone.** Every state is a shape, a text label, and a color (section 11).
15. **Lab-specific tones; no timing numbers.** Lab states use `--lab-*` tokens. The views show structural facts only, never measured latency or throughput.

## 2. Evidence reviewed

- **PR #2275 spike:** `tools/kubernetes-labs/runtime.mjs` (fixture, pod snapshot fields, request result, `scale()`, `close()`, the `app=web` informer filter), `browser.mjs` (single busy flag, start, send, close and reset, `pagehide` cleanup), `index.html` (raw spike UI, not a design reference), `README.md` and `spec/spec/KUBERNETES_LABS.md` (release gates and the unsupported-resources rule).
- **Theme tokens:** `pkg/themes/default/static/css/variables.css`. Semantic colors, dark mode through `prefers-color-scheme`, spacing and radius scales, and motion curves (`--ease-out`, `--ease-in-out`, `--duration-press`).
- **Existing patterns:**
  - `main.css`: global `:focus-visible` outline, `(pointer: coarse)` target rule, `(prefers-contrast: more)` border rule, `(prefers-reduced-motion)` blocks, and `.post-content` rules including `> figure` margins.
  - `components.css`: additional reduced-motion blocks.
  - `code.css`: `pre` surface, border, and scrollbar treatment.
  - `admonitions.css`: callout pattern.
  - `pkg/plugins/md_video.go`: static poster, explicit load button, live status region, text help.
  - `layouts.css`: `--layout-content-max-width: 800px`.
  - `partials/adaptive-loading.html`: Auto, Save Data, Full Quality preference.
  - `spec/spec/ROADS.md` and `roads.css`: scroll-mode progress, `steps` and `timeline` styles, reduced-motion behavior, readable without JavaScript.
  - `scroll-spy.js`: active section highlight. A clicked target stays active until the reader scrolls. Reduced motion jumps instantly.
  - `adaptive-loading.js`: IntersectionObserver gating with a user override.
  - The theme's keyboard-shortcuts modal: single-key shortcuts are already taken site-wide.
- **Reference genres (judged, not fetched):** teaching articles, sanitized cluster documentation, and SRE postmortem demos. Section 16 records the conventions used.

## 3. Runtime contract audit

The design shows only what the runtime exposes. Current state:

| Need | Available now | Gap and rule |
|---|---|---|
| Pod fields | `name`, `node` (`nodeName` or `null`), `phase` (defaults to `Unknown`), `ready` (boolean) | No labels, conditions, restart counts, or probe configuration in the snapshot |
| Pod scope | The runtime's informer lists pods labelled `app=web` in `default` | Other pods are invisible. The views say so |
| Initial sync signal | None exposed | The Send gate cannot be built yet (section 19 item 2) |
| Service object | Applied from the fixture. Not read back | Shown as a simulated manifest view, labelled as fixture echo |
| Route evidence | EndpointSlice is not exposed | No route is ever shown as routed (section 19 item 3) |
| Request | `status`, `body`, `error` | Failure shape unverified (section 19 item 4). The `node-1` in the request URL is a constant, not evidence of a pod's node |
| Change a Service on a live cluster | None. `scale()` re-applies only the Deployment | A Service apply or fix method is needed (section 19 item 5) |
| Cancellation | `close()` only | Start, apply, and request cancellation are undocumented. The UI bounds them (section 5.4) (section 19 item 6) |
| Probes | Not in the fixture | Blocking. Probe claims are forbidden until the gate passes (section 6.3) |
| Timing | Not measured | No milliseconds, percentiles, or throughput anywhere |
| Seed | `seed` option; determinism not guaranteed | Recorded as provenance. Comparison uses normalized fields only (section 15) |

## 4. Architecture

### 4.1 Binding

The generic markup contract below is a design description. Author syntax is not stabilized.

- `data-lab-cluster="<name>"`: the named, page-scoped cluster this view reads and operates on.
- `data-lab-view="<type>"`: one of the view types in 4.2.
- `data-lab-source="live|recorded"`: only on a showcase (section 8).

A cluster is declared once per page, with its name, fixture set, and seed. Views reference names. A view never creates a cluster. A view naming an undeclared cluster shows the notice "No cluster named <name> on this page" and no other content.

### 4.2 View catalogue

| View | Purpose | Reads | Operates | Notes |
|---|---|---|---|---|
| `controls` | Start, Scale, Fix selector, Reset, Cancel | cluster phase, queue | yes, explicit presses only | Unavailable reasons in visible text (section 7.5) |
| `pods` | Pod list as a listbox | `pods`, `derived` | no | Snapshot fields only |
| `routes` | Service selector and route state | `routes`, `derived` | no | Route states in section 6.1 |
| `request` | Send request and result | `lastRequest`, phase | yes, one request per press | Gated on settled (section 5.2) |
| `topology` | Compact diagram with a text equivalent | all of the above | no | Edges follow section 6.1 |
| `manifest` | Simulated manifest view | `fixture` | no | Fixture echo, not observed state |
| `transcript` | Simulated command output (technical) | commands run in this view | read-only commands only, plus `request` | Section 18 |
| `compare` | Normalized comparison | normalized snapshots of two or more clusters or fixtures | no | Section 15 |
| `showcase` | Optional guided composition | recorded fixtures or one live cluster | explicit only, never scroll | Section 8 |

### 4.3 Cluster store

The store holds plain, serializable state. Views subscribe to the fields they render.

```text
cluster: {
  name,
  phase: idle | starting | settling | settled | degraded | resetting | closed | closed-unconfirmed | error,
  generation,                          // increments once per committed batch of changes
  fixture: { id, hash, selectorApp, replicas },
  pods: [{ name, node, phase, ready }],
  derived: { podCount, readyCount, selectorMatchCount },   // computed by the UI; labelled derived
  routes: { serviceName, selectorApp, evidence: unknown | not-exposed | evidenced },
  lastRequest: null | { id, status, body, error, outcome, generation },
  queue: { current: opKind | null, pending: [opKind], depth },
  provenance: { engine, engineVersion, seed }
}
```

- Informer events are coalesced into one committed batch per animation frame. A batch increments `generation` once.
- Views render the `generation` they show, so a reader can compare views (section 4.7).

### 4.4 Shared state across distant views

- The store is the only shared state. A view never reads another view's DOM, attributes, or private state.
- Two views in different parts of the page (for example, `topology` in the introduction and `request` in a later section) show the same state because they subscribe to the same cluster.
- The registry is scoped to the page. A reload starts a new store. Persistence across navigation is out of scope for version 1.
- View-local state is presentation only: the selected tab, the focused pod, and the step the showcase describes. View-local state never holds an operation or a cluster value.

### 4.5 Isolation

- One engine instance, seed, set of informers, and queue per cluster name.
- A view binds to exactly one cluster. The only exception is `compare`, which reads normalized snapshots and holds no engine handle.
- Cap: two live clusters per page (proposed). A third reports "Cluster limit reached for this page" and does not start.
- A failure or reset in one cluster changes only its own phase and generation.

### 4.6 Unmount and remount

- **Unmount** removes subscriptions. It does not stop the cluster and does not cancel operations. The cluster's lifecycle belongs to the store.
- **Remount** receives the current snapshot immediately and renders its generation. Remounting never dispatches an operation.
- **Page unload:** the cluster closes on `pagehide` (not for `persisted` restores), matching the spike. After a back-forward cache restore, views show "Closed. Start creates a new cluster."
- **Stale view:** a view whose subscription stalls shows "Out of date" and offers "Reconnect view", which resubscribes. It does not re-run operations.

### 4.7 Sync actions

- An action (Start, Scale, Fix, Send, Replay, Reset) is dispatched once, to the named cluster's queue, by the control pressed.
- Every bound view shows the result through the store. No view issues a second operation to mirror another view.
- While a view renders a generation older than the store, it shows "Updating" for at most one frame.

## 5. Lifecycle, convergence, and operations

### 5.1 Operation kinds

`start`, `apply` (initial fixture, Fix selector, Scale), `send` (request), `replay` (recorded steps on live), and `reset`.

### 5.2 Convergence (settled)

The cluster is **settled** when all of these hold:

- `start` has resolved: the cluster exists and the initial fixture was applied without error;
- routing is initialized: the Deployment and the Service have each been applied without error (the Service apply is a requirement for section 19 item 5);
- the pod informer has delivered its initial list (signal required; section 19 item 2);
- the route state is known: `evidence` is `not-exposed` or `evidenced`. Until then it is `unknown`. Once EndpointSlice is exposed, the EndpointSlice informer must also have delivered its initial list before `evidenced` or `not-exposed` is set;
- the queue is empty.

Send is enabled when the cluster is settled. The gate reads convergence only. It never reads `readyCount`, `selectorMatchCount`, any route's `evidence` value other than "is known", or the outcome of a request. These cases all allow Send:

- zero ready pods;
- zero route evidence, including `not-exposed`;
- a Service selector that matches no pods.

A broken lane with zero ready pods is settled once the conditions above hold, and its Send returns the observed failure. That failure is the lesson the lane exists to show.

Settled never means "the workload is ready." Views keep those two words apart.

### 5.3 Operation bounds

These are UI guards, not engine timings. Tune them against measurements before release.

| Operation | Bound | On timeout |
|---|---|---|
| `start` | 20 s | Phase `degraded`. Only Reset is available |
| `apply` (Fix, Scale) | 10 s | Phase `degraded`. Only Reset is available |
| `send` | 5 s | Outcome `timed-out`. The engine request may still finish. The UI records it as abandoned. The cluster stays settled if no mutation is pending |
| `replay` | 60 s overall. Each step uses its own bound | Stops after the current step. Phase `degraded` |
| `reset` close | 10 s | Recovery path in 5.5 |

Outcomes are data, not errors. `failed`, `timed-out`, and `succeeded` appear in the status line, not in an alert. Errors are reserved for the cluster that cannot start, and for close failures.

### 5.4 Cancellation and concurrency

- **One mutation at a time per cluster.** `start`, `apply`, `replay`, and `reset` run one at a time. `send` queues behind them in first-in, first-out order.
- **Maximum queue depth 4 per cluster** (proposed). A fifth action is unavailable with the reason "Too many actions queued".
- **Cancel** is available for queued operations and for in-flight `start`, `apply`, and `replay`.
  - Queued operations are removed at once.
  - An in-flight `start` or `apply` is marked cancelled. The engine may still finish it, so the cluster moves to `degraded` until a Reset completes.
  - `replay` stops after its current step.
  - An in-flight `send` cannot be cancelled inside the engine. The UI stops waiting and records the request as abandoned.
- **Unmount does not cancel.**
- **Reads are not queued.** Views read the store at any time.

### 5.5 Reset and bounded recovery

1. Reset cancels queued operations and marks in-flight ones cancelled.
2. The cluster closes within 10 s.
3. On success, the phase becomes `closed` and the generation increments. Start then creates a new instance.
4. On a close timeout, the old instance is abandoned: no view or operation may reference it again. The phase becomes `closed-unconfirmed`. The notice reads "Reset did not confirm within 10 s. The old instance is abandoned. Start creates a new one (attempt 2 of 2)."
5. After two unconfirmed closes, Start is unavailable with the reason "Reload this page to recover". No third instance is created.

No automatic retry loops exist. Every retry is a press.

### 5.6 Errors and outcomes

| Situation | Presentation | Role |
|---|---|---|
| Cluster cannot start | Lane error: "Start failed: {message}. Reset and try again." | `role="alert"` |
| Close unconfirmed | Notice in the controls view (5.5) | `role="alert"` |
| Request failed | Request result "Failed" and the status line | `role="status"` |
| Request timed out | Request result "No answer within 5 s" | `role="status"` |
| Bundle failed | "Technical views could not load. Recorded views are unaffected." | `role="alert"` |

## 6. Routes, evidence, and pod status

### 6.1 Route states

A route is the path from the Service to a pod. The Service's selector and the pods' fixture labels are known from the fixture. The runtime does not report which endpoints the Service actually uses.

| State | Shown when | Visual | Text | Claim allowed |
|---|---|---|---|---|
| `unknown` | Informers not yet converged | Dotted, muted | "Route unknown until pods are listed" | None |
| `expected-match` | The fixture's selector matches the fixture's pod labels | Dotted outline | "Selector matches 2 pods (expected from fixture)" | Expected only |
| `expected-no-match` | The fixture's selector matches no pod | Dotted, muted, with a no-match icon | "Selector matches no pods (expected from fixture)" | Expected only |
| `not-exposed` | Settled, and this runtime reports no EndpointSlice | Same as expected, plus a notice | "This runtime does not report routes" | Expected only |
| `evidenced` | An EndpointSlice lists a ready endpoint for the Service (future) | Solid | "Routed to {pod} (EndpointSlice)" | Routed |

Rules:

- A solid edge appears only in `evidenced`. In every other state, edges are dotted.
- The packet (section 10) travels to the Service in every state. It travels past the Service only when `evidenced`. Otherwise it stops at the Service and shows the request result with the note "Pod routing not reported".
- The selector match count is derived from the fixture. It is labelled derived, and it is not endpoint evidence.

### 6.2 Pod status

| Status | Rule | Label |
|---|---|---|
| Pending | `phase` is `Pending` | "Pending" |
| Ready | `ready` is `true` | "Ready" |
| Not ready | `ready` is `false` and `phase` is not `Pending` | "Not ready, cause not reported" |
| Unknown | `phase` is `Unknown` or missing | "Unknown" |

- "Selected" is derived from the fixture's selector and labels, and it is labelled derived.
- "Ready, not selected" is a derived combination, not an observed one.

### 6.3 Probe rule

- Do not infer probe failure from `phase: Running` with `ready: false`. The runtime exposes no cause, so the label is "Not ready, cause not reported".
- Probe claims are allowed only after the probe gate passes (section 19 item 1). Until then, no view, step, manifest line, or copy may mention a probe path, a probe failure, or a readiness-probe cause.

## 7. Components and states

### 7.1 Status pill

A pill shows cluster phase at the view level, and pod status at the pod level.

| Pill | Icon (inline SVG, `aria-hidden`) | Label | Tone |
|---|---|---|---|
| Idle | Empty dashed circle | Idle | Muted |
| Starting | Half-filled circle | Starting | Info |
| Settling | Half-filled circle | Settling | Info |
| Settled | Filled circle with check | Settled | OK |
| Degraded | Circle with bar | Degraded | Warn |
| Resetting | Half-filled circle | Resetting | Info |
| Closed | Empty circle | Closed | Muted |
| Unconfirmed close | Circle with cross | Close unconfirmed | Error |
| Error | Circle with cross | Error | Error |

Pod pills use the pod statuses in section 6.2 with their own icons: Pending (half circle, Info), Ready (filled check, OK), Not ready (circle with bar, Warn), Unknown (question mark, muted).

"Settled" describes cluster state. It does not describe workload readiness, which the Ready and Not ready pills show.

Pill fills are a 12% tint of the tone in light mode and 16% in dark mode, with the tone as text (section 11).

### 7.2 Pod card

- Anatomy: name (middle-truncated, full name in `title` and in the list), node (or "node unknown" when `null`), status pill, derived selection line.
- Name and node come from the engine. Layout must not depend on name length.
- A new pod fades in (section 12).

### 7.3 Route node

Shown in the `routes` and `topology` views. States follow section 6.1. The node names the Service and its selector. It never names an endpoint unless the state is `evidenced`.

### 7.4 Request control

| State | Presentation | Enabled |
|---|---|---|
| Not settled | "Waiting for routing to initialize" | No (reason visible) |
| Settled | "Send request" | Yes |
| In flight | "Sending…", `aria-busy="true"` | No (reason: "Request in progress") |
| Succeeded | "Succeeded: status 200" with the normalized outcome | Yes |
| Failed | "Failed" with the normalized failure class (section 15) | Yes |
| Timed out | "No answer within 5 s. The request may still finish in the engine." | Yes |
| Abandoned | "Abandoned after cancel" | Yes |

The request control never describes a route as followed. It reports the request outcome only.

### 7.5 Buttons and unavailable controls

| Control | Shown when | Unavailable reason (visible text) |
|---|---|---|
| Start | Cluster idle or closed | "Closed. Start creates a new cluster." (after a close) or "Reload this page to recover" |
| Send request | Always shown | "Waiting for routing to initialize" or "Another action is running" |
| Fix selector | Mismatch scenario, after settled | "Settled first" or "Another action is running" |
| Scale − / + | Cluster settled | "Minimum 1" or "Maximum 5" at the bounds |
| Replay recorded steps | Live source, settled | "Another action is running" or "Start the live cluster first" |
| Cancel | Queued or cancellable in-flight operation | Not shown when nothing can be cancelled |
| Reset | Any phase except idle | Not shown when idle |

**Unavailable controls.** Lab controls never use the native `disabled` attribute. A disabled element leaves the focus order and hides its reason from keyboard and screen-reader users. An unavailable control instead:

- keeps focus and sets `aria-disabled="true"`;
- shows its reason as visible text beside the control group, always rendered, never only on hover or focus;
- links the reason with `aria-describedby`;
- ignores activation: a click or key press does nothing, the reason stays visible, and no operation is queued;
- uses muted text plus the visible reason, never opacity alone.

Button states: default, hover (border to `--color-border-strong`), focus-visible (existing 2px `--color-primary` outline with 2px offset), pressed (existing `--press-scale: 0.97` and `--duration-press` 160ms; no scale under reduced motion), unavailable (rule above), busy (label changes, `aria-busy="true"` on the view).

Touch targets: at `(pointer: coarse)`, minimum 44×44 CSS px, matching the existing coarse-pointer rule.

### 7.6 Replica stepper

Label "Replicas", a minus button, a read-only `<output>`, and a plus button. Range 1 to 5, default 2. At a bound, the relevant button follows the unavailable rule in 7.5. A scale change is one `apply` operation.

### 7.7 Inspector tabs

Used where a view offers more than one inspector (for example, manifest and transcript). WAI-ARIA tabs. The selected tab has a 2px `--color-primary` underline and `--color-text`. Unselected tabs use `--color-text-muted`. Arrow keys move the selection, Home and End go to the first and last tab, and Tab moves focus into the panel. Changing a tab never moves focus outside the tab list.

### 7.8 Manifest view

- The fixture as applied, in YAML, labelled "Simulated manifest view: fixture echo, not observed cluster state".
- Two documents, Service then Deployment, separated by `---`. The Service document is the one a Fix changes.
- The changed line carries the visible marker `# changed` after a fix. Color is never the only signal.
- `<pre><code>` with horizontal scroll inside the `pre`. Lines do not wrap (`white-space: pre`). The `pre` is focusable (`tabindex="0"`) so keyboard users can scroll it.
- Syntax coloring is optional. If used, token colors must meet 4.5:1 on `--color-background`.

### 7.9 Transcript view

Technical depth only (section 18). It shows allowlisted command output and is described in section 18.

### 7.10 Compare view

A normalized table with provenance. Section 15 defines the records. Rows marked derived are computed by the UI.

### 7.11 Notices

| Situation | Presentation | Role |
|---|---|---|
| No cluster named X on this page | "No cluster named <name> on this page." | `role="alert"` |
| Cluster limit reached | "Cluster limit reached for this page." | `role="status"` |
| Route notice | "This runtime does not report routes." | Static text |
| Divergence (section 8.5) | Notice with explicit actions | `role="status"` |

## 8. Showcase (optional, author-selected)

### 8.1 Role

A showcase is one optional composition of views. It is a teaching fallback: an author chooses it for a fixed sequence, and it can run from recorded fixtures when the engine is unavailable. It is never the architecture that every lab must use. Other articles place individual views directly.

### 8.2 Scope and steps

The showcase covers the selector mismatch only. Probe steps are excluded until the probe gate passes (section 19 item 1).

| # | Step heading | Recorded state | Prose job | Stage summary |
|---|---|---|---|---|
| 1 | Baseline: the Service selects the pods | `baseline` | Define the selector | Selector `app=web` matches 2 pods (expected). Request: succeeded (200) |
| 2 | A selector change breaks the route | `mismatch` | Show the impact | Selector `app=missing` matches no pods (expected). Both pods Ready and not selected (derived). Request: failed |
| 3 | Find the cause | `evidence` | Explain the selector | Manifest excerpt with the `selector.app` line marked `# changed` |
| 4 | Fix and verify | `corrected` | Show the fix | Selector `app=web` again. Request: succeeded (200) |
| 5 | What changed | `compare` | Summarize | Normalized comparison (section 15) |

Each step's stage carries "Recorded simulated run" in its footer, and "Not a live cluster. Not Kubernetes."

### 8.3 Source switch

A radio group labelled "Source" with two options: **Recorded run** and **Live cluster**. Default: Recorded run. The group uses native radio semantics and keyboard behavior (section 13.3). Selecting an option changes presentation only.

- **Recorded run:** shows the recorded state for the current step. The live cluster, if one exists, keeps its state. Its queue accepts no new operations while recorded is selected. An operation already in flight completes or times out under section 5.3.
- **Live cluster:** shows the store's state for the named cluster. If that cluster has not started, the view shows "Start the live cluster" as an explicit action. Nothing starts on selection.
- Selecting either option never dispatches an operation.

### 8.4 Scroll and presentation

- Scroll updates only the **presented step**. It is read-only.
- Scroll never dispatches an operation in either source. In live mode, each step has an explicit "Apply this step" control, and the reader must press it.
- The active step is the step whose heading crosses a reading line at about 40% of the viewport height. Implement it as an `IntersectionObserver` band on the step sections.
- Debounce: change the presented step only after a new step has stayed in the band for 120ms. Update at most once every 150ms during fast scrolling.
- Pinning: a Previous, Next, or rail action pins the presented step until the reader scrolls out of that step's section. This matches the clicked-heading rule in `scroll-spy.js`. Pinning changes presentation only.
- Native scrolling only: no snapping and no scroll hijacking.

### 8.5 Divergence

When the live cluster's normalized state for the presented step differs from that step's recorded state, the showcase shows a notice:

"Live cluster is at generation {n}. This step is recorded as {recorded summary}. The live state is {live summary}."

Actions, each explicit: "Show live state", "Apply this step to the live cluster", and "Reset the live cluster". The notice never changes state by itself.

### 8.6 Replay

"Replay recorded steps on the live cluster" queues one `replay` operation. It runs the steps in order, each as an operation under its own bound, and shows progress "Step 3 of 5 applied". It can be cancelled (section 5.4). If it stops early, the phase is `degraded` and the notice reads "Partially replayed. Reset to recover."

### 8.7 Focus and selection

- Changing the source or the presented step does not move focus. It does not scroll the page, except for the explicit Previous, Next, and rail actions, which scroll to the target step heading and keep focus on the control that was pressed.
- Focus moves only when the control that had focus is removed by the reader's own action. Then focus moves to the view's status line, not to a heading (section 13).

### 8.8 Controls and placement

- **Rail:** a ROADS `steps` road in scroll mode, with the five step anchors as entries. Its active marking follows `ROADS.md`. Without JavaScript, the rail is a linked list.
- **Control bar:** Previous and Next buttons, each named for its target step ("Next step: A selector change breaks the route"). At the ends, the relevant button is unavailable under section 7.5 with the visible reason "First step" or "Last step".
- **Wide** (container at least 1100px, to be confirmed against `layouts.css`, section 19 item 10): two columns. Prose stays at about 66ch on the left. A sticky stage sits on the right, below the site header.
- **Narrower:** the stage renders inline above step 1. A compact control bar is sticky at the bottom of the viewport, at most 3.5rem tall, with `env(safe-area-inset-bottom)` padding. It shows "Step n of 5 · status", Previous, and Next. It appears only while the showcase is in view. The article reserves bottom padding so it never covers the last paragraph.

## 9. Layout and responsive behavior

Views use **container queries** (`container-type: inline-size`), not viewport breakpoints, so they fit an article column, a sidebar, or a feed preview.

| Container width | Views |
|---|---|
| 42rem and up | Pair views side by side, each at least 20rem |
| 30rem to 42rem | Stack views |
| Under 30rem | Stack views. Topology becomes vertical. Pods form a two-column grid. Compare rows become labelled stacks |

- Minimum supported viewport: 320px. At 400% zoom, views reflow to one column. Only code blocks scroll horizontally.
- Pods use `grid-template-columns: repeat(auto-fit, minmax(9rem, 1fr))`.
- Action rows wrap. Buttons do not shrink below their labels.
- The article prose width is unchanged. A view fills its container. No full-bleed in version 1.
- Spacing uses the existing `--space-*` scale. A view's outer margin follows the `.post-content > figure` rule (`margin-block: 0 1.25em`).

## 10. Synchronized traffic

A "Send request" in any view bound to a cluster dispatches one `send` to that cluster. A "Send to all" action in a compare or showcase context dispatches one `send` to each bound cluster, with a shared request identifier.

- The shared identifier is one label, "Request 1", above the bound views.
- Each cluster's outcome arrives independently, in its own queue. A slow or timed-out cluster does not delay another cluster's result.
- The status line announces once, after every bound cluster has settled or timed out: "Request 1: Reference succeeded (200). Mismatch failed."
- "Dispatched together" means the same user action queued the sends in order. It does not claim simultaneous execution in cluster time.
- If one cluster throws, the others still show their results. The failing cluster shows its error text.
- The packet animation follows section 6.1. It never travels past the Service unless the route is evidenced.
- There is no autoplay. Motion runs only after a press.

Reduced motion: no packet travel and no pod highlight. The final state is shown at once: dotted edges, the request result at the Service, and a text trace in the transcript (for example, "client, node-1, Service web, request succeeded, 200" or "client, node-1, Service web, request failed, pod routing not reported").

## 11. Color, light and dark mode

### 11.1 Use existing tokens for surfaces

| Surface | Token | Light | Dark |
|---|---|---|---|
| Lab background | `--color-background` | `#ffffff` | `#111827` |
| Lane or view surface | `--color-surface` | `#f9fafb` | `#1f2937` |
| View and canvas border | `--color-border` (decorative only) | `#e5e7eb` (1.24:1) | `#374151` (1.72:1) |
| Node and edge outlines | `--color-text-muted` | `#6b7280` (4.83:1) | `#9ca3af` (6.99:1) |
| Body text | `--color-text` | `#1f2937` | `#f9fafb` |
| Muted text | `--color-text-muted` | `#6b7280` (4.83:1 on background) | `#9ca3af` (6.99:1 on background) |
| Focus | `:focus-visible` (existing), `--color-primary` | `#3b82f6`: 3.68:1 on white, 3.52:1 on `#f9fafb` | `#3b82f6`: 4.82:1 on `#111827`, 3.99:1 on `#1f2937` |

### 11.2 New lab tokens (add to the `tokens` layer in `variables.css`)

Light values are for `:root`. Dark values are for the `prefers-color-scheme: dark` block.

| Token | Light | Dark | Use | Contrast (light / dark) |
|---|---|---|---|---|
| `--lab-ok` | `#047857` | `#34d399` | Settled and Ready icons and text | 5.48 on white; 9.23 on `#111827` |
| `--lab-warn` | `#92400e` | `#fbbf24` | Degraded and Not ready icons and text | 7.09 on white; 8.79 on `#1f2937` |
| `--lab-error` | `#b91c1c` | `#fca5a5` | Error and Failed icons and text | 6.47 on white; 9.35 on `#111827` |
| `--lab-info` | `#1d4ed8` | `#93c5fd` | Starting, Settling, Pending, and links inside the lab | 6.70 on white; 9.84 on `#111827` |
| `--lab-packet` | `#3b82f6` | `#60a5fa` | Packet dots and the tab underline (graphics only) | 3.68 on white; 5.77 on `#1f2937` |
| `--lab-outline` | `var(--color-text-muted)` | same | Node and edge outlines | 4.83 / 6.99 |

Pill fills (text on a tint of the tone):

| Pill | Light (12% tint, on white) | Dark (16% tint, on `#111827`) |
|---|---|---|
| OK | 4.63 | 6.73 |
| Warn | 5.88 | 7.58 |
| Error | 5.29 | 6.78 |
| Info | 5.57 | not measured. Use an outline pill (no fill) instead |

### 11.3 Do not use for lab states

- `--color-success` (`#10b981`): 2.54:1 on white. Fails 3:1 for graphics in light mode.
- `--color-warning` (`#f59e0b`): 2.15:1 on white. Fails 3:1.
- `--color-error` (`#ef4444`): 3.76:1 on white. Passes for graphics only; fails 4.5:1 for text.

These values are fine for non-lab UI where they already pass. The lab uses `--lab-*`.

### 11.4 Mode rules

- Light and dark come from `prefers-color-scheme`, as the theme already does. Do not add a lab-only toggle.
- Do not use pure black or pure white inside the lab. Use the tokens.
- No box shadows inside the lab.
- Palette switching (`palette-switcher.css`, `palettes/`) changes text and surface tokens. Each palette must pass the table in 11.2 before the lab ships. Add a test that checks each palette's `--color-text`, `--color-surface`, and `--color-background` against the lab tokens.
- The transcript uses `--color-background` with a `--color-border` edge, never a black terminal panel. The prompt marker uses `--color-text-muted`. Errors use `--lab-error` and begin with the text "error:". No blinking cursor.

## 12. Motion

| Element | Motion | Duration and curve | Reduced motion |
|---|---|---|---|
| Pod added | Fade in, scale from 0.96 | 200ms `--ease-out` | Instant |
| Packet hop | Move along the edge | 240ms per hop, `--ease-in-out` | Not shown |
| Pod highlight on success | Opacity pulse, once | 160ms `--ease-out` | Not shown |
| Pill change | Color and text, no motion | Instant | Instant |
| Tab underline | Slide | 160ms `--ease-out` | Instant |
| Showcase stage change | Crossfade, opacity only | 200ms `--ease-out` | Instant |
| Rail active marker | Slide | 160ms `--ease-out` | Instant |
| Pending indicator | Half-circle icon. No spinner | Static | Static |

Rules:

- Animate only `transform` and `opacity`.
- Honor `prefers-reduced-motion: reduce` on each view's root. Add the rules next to the existing reduced-motion blocks, following the pattern in `main.css`.
- An optional scroll-linked progress bar may use `animation-timeline: view()`, but only inside `@supports (animation-timeline: view())` and `prefers-reduced-motion: no-preference`. Otherwise use the ROADS scroll progress.
- No animation runs without a reader action or scroll. Nothing autoplays, blinks, types, or auto-advances.
- Under reduced motion, every state is still shown. Motion never carries information on its own.

## 13. Accessibility

### 13.1 Structure

- Each view is a `<section>` (or a `role="group"` inside an article figure) with `aria-labelledby` pointing at its heading.
- The topology is `aria-hidden`. The pod listbox, the routes text, and the view status line carry the same content.
- The comparison is a real `<table>` with a `<caption>`.
- Showcase step headings are `h2` in reading order. A view never adds an `h1`.

### 13.2 Live regions

- One `role="status"` per cluster, containing only the phase sentence. It changes only on phase transitions, not on each pod event.
- Pod events are coalesced to at most one committed batch per animation frame (section 4.3).
- Operation outcomes (succeeded, failed, timed out, abandoned) are announced once, in the shared status line.
- Operation errors and close failures use `role="alert"`.
- Scroll-driven presentation changes are not announced.
- Button-driven presentation changes are announced once, in the showcase status line.

### 13.3 Keyboard, focus, and touch

- **Radio groups** (Source, and any other radio group) keep native keyboard behavior. Arrow keys move focus among the group's radios and select the radio that receives focus, as the platform does. Tab leaves the group. Space selects the focused radio. Arrow keys never move focus to a heading, to another view, or to the status line. Selecting a radio never scrolls the page.
- **Moving focus to content** is never a side effect of a radio. If a reader needs to reach content, use a separate control, such as a "Go to live cluster" button, and activation of that control performs the move.
- **Touch:** tapping a radio selects it. It does not scroll the page and does not move focus. Hover-only effects are not used for information.
- **Remount, load, and source changes:** no focus movement.
- **Operations:** pressing a control keeps focus on that control while its operation runs. The control's label changes in place.
- **Focus removed by the reader's own action:** when the focused control disappears because of the press that just happened (for example, Fix hides itself once the fix is applied), focus moves to the view's status line. It does not move to a heading or another view.
- **Showcase Previous and Next:** focus stays on the pressed control. Scrolling to the target heading does not move focus.
- **Tabs:** WAI-ARIA tabs pattern (section 7.7).
- **Cancel:** focusable, with the visible label "Cancel" and an announced result "Cancelled".
- **Unavailable controls:** section 7.5 rule.
- **Tab order:** views in document order. Within a view: heading, controls, status, inspectors, table.

### 13.4 Color, contrast, and forced colors

- Text meets 4.5:1 on its surface. Non-text indicators meet 3:1 (section 11).
- Forced colors: `@media (forced-colors: active)` uses `CanvasText` for borders, `currentColor` for icons, and `Highlight` for the packet and tab underline.
- `(prefers-contrast: more)`: borders become 2px, matching the existing rule in `main.css`.

### 13.5 Text size and zoom

- Essential text is at least `--text-sm` (0.875rem). `--text-xs` is only for non-essential captions.
- Views reflow at 320px and 400% zoom (section 9).

## 14. Prose integration

- **Writing:** a short paragraph before each view or showcase states the expected outcome. Example: "When the selector no longer matches, the Service has no pods to send to. Watch the Mismatch lane." Body copy stays in `.post-content` at the article's default size. View text is `--text-sm` to `--text-base` because controls are dense.
- **Placement:** a view follows the explanation it demonstrates. It is not placed above the explanation.
- **Headings:** a view's heading is an `h3` under the article's `h2`. A view never adds an `h1`.
- **Callouts:** instructions such as "Try this" use the existing `.admonition` pattern from `admonitions.css`.
- **Code duplication:** the manifest view is the applied state. Reference the article's code blocks in prose instead of repeating them.
- **Probe wording:** no prose, view, or step may mention readiness probes until the probe gate passes (section 6.3).
- **Authoring syntax:** not stabilized. This spec assumes the renderer provides the `data-lab-*` contract (section 4.1). The exact markup is decided by the renderer work in #2264 and #2267.

## 15. Normalized fixtures, provenance, and comparison

### 15.1 Why normalize

Engine output is not stable across runs or across engine versions. Pod names, node names, error text, and response bodies can differ while the behavior is the same. The compare view and the drift test therefore compare normalized semantic records only, never raw output.

### 15.2 Record shape

```json
{
  "schema": "lab-fixture/v1",
  "scenario": "selector-mismatch",
  "provenance": {
    "engine": "@ngrok/webernetes",
    "engineVersion": "0.6.1",
    "seed": 42,
    "fixtureId": "selector-mismatch-v1",
    "fixtureHash": "<sha256 of the applied fixture>",
    "runtimeCommit": "<commit that produced the record>",
    "normalizerVersion": 1,
    "recordedOn": "<date only>"
  },
  "steps": [
    {
      "id": "mismatch",
      "cluster": {
        "service": { "selectorApp": "missing", "replicas": 2 },
        "pods": [
          { "role": "pod-1", "ready": true, "selected": "derived-no" },
          { "role": "pod-2", "ready": true, "selected": "derived-no" }
        ],
        "routes": { "evidence": "not-exposed", "expected": "no-match" }
      },
      "request": { "outcome": "failed", "failureClass": "no-answer" }
    }
  ]
}
```

### 15.3 Normalization rules

- **Pods:** mapped to roles `pod-1`, `pod-2`, … in sorted order of their original names. Original names are not stored in the normalized record.
- **Nodes:** mapped to roles (`node-a`, `node-b`, …). The `node-1` in the request URL is not a pod node and is not stored as one.
- **Errors:** mapped to classes: `no-answer`, `refused`, `other-failure`, `unknown`. Raw error text is not stored in the normalized record.
- **Bodies:** only presence and status are kept. Byte content is never compared.
- **Ready:** the boolean as reported. **Selected:** derived from the fixture, and marked derived.
- **Provenance:** engine name and version, seed, fixture identifier and hash, runtime commit, normalizer version, and a date. The date is for provenance only and is never shown as a timestamp in a view.

### 15.4 Comparison rules

- A compare view and the drift test deep-compare the normalized schema only.
- A record whose `engineVersion` differs from the current engine is flagged stale. It is shown with "Recorded with engine {v}. Current engine {w}." and is not used as a passing comparison.
- A record whose `normalizerVersion` differs from the current normalizer is regenerated, not compared.
- Byte-for-byte equality of raw output is never a test. No test may assert raw pod names, node names, error strings, or response bodies.

### 15.5 Drift test

A regeneration script runs the spike's scenario and writes new records. A drift test compares the live normalized records for each scripted step with the committed records and fails on any difference. Regeneration is an explicit action. The test never regenerates a fixture on its own.

### 15.6 Static fallback and feeds

- Each placed view has a no-JavaScript static form. It renders the recorded normalized step for its cluster, labelled "Recorded simulated run". No live cluster is implied.
- The no-JavaScript showcase shows the five recorded steps inline with a linked rail.
- Feed items carry the summary text, the normalized table as text, a static image of the mismatch and corrected steps (PNG with alt text, since feed readers often block SVG), and a link to the canonical article. No script, no iframe, no live state.
- Feed content must not include private or encrypted content (`FEEDS.md`).
- Build-time output is committed, not generated. Site authors must not need Node.js at build time.
- Alt text states the outcome, not the layout. Example: "Mismatch step: the selector matches no pods. The request failed. Corrected step: the selector matches 2 pods and the request succeeded."

## 16. Reference genres and component judgments

The owner asked for judgments against three reference genres. These judgments use each genre's conventions. No specific published pages were fetched. Exemplar links can refine them later.

| Genre | Readers come for | It teaches through | Failure to avoid here |
|---|---|---|---|
| Teaching article | One idea, then one action | Prose, one action per step, expected result before the action | A dashboard before the concept; several competing controls |
| Sanitized cluster documentation | Mapping real-shaped output to its meaning | Manifests and command output with stable columns and a visible "sanitized" or "simulated" label | Output that looks real but is invented: fake addresses, hostnames, times, or a `kubectl` prompt |
| SRE postmortem demo | How the incident unfolded and what changed | An ordered timeline, impact, contributing factor, change, and verification | Timestamps, percentiles, and latency graphs. This lab measures none of them |

| Component | Teaching | Sanitized docs | Postmortem | Decision |
|---|---|---|---|---|
| Step sequence with an expected result | Strong fit | Neutral | Matches the timeline | Keep as the showcase's spine |
| Timeline rail (`steps` road) | Good for progress | Not used | Core genre | Keep in scroll mode. No times |
| Topology diagram | Helps once; overwhelms if shown first | Useful as a compact path | Too much architecture | Compact view. Edges follow evidence (section 6.1) |
| Manifest excerpt with `# changed` | Strong at the diagnosis step | Core genre | Evidence excerpt | Keep. Labelled simulated manifest |
| Terminal transcript | Late and optional | Core genre, if labelled | Evidence snippet | Technical depth only |
| Comparison table (normalized) | Good summary | Good | Matches "impact" | Keep, normalized (section 15) |
| Latency or throughput graphs | Misleading | Misleading | Common, but unsupported here | Reject |
| Multi-pane K9s-style console | Overwhelming | Not a documentation pattern | Not a postmortem pattern | Reject for version 1 (section 18) |
| Packet animation | Decorative after first use | Not used | Not used | Motion only after a press. Reduced-motion static form. Never past an unevidenced Service |
| Sticky stage (desktop) | Helps track state | Not used | Not used | Keep only if the layout grants width. Otherwise inline |
| "What to notice" callout | Strong fit | Fits notes | Fits lessons learned | Keep. Use the existing admonition pattern |

## 17. Copy deck

- Showcase title: "A Service selector and its route" (until the probe gate passes; the readiness title is not used)
- Lane names: "Reference" (selector `app=web`) and "Mismatch" (selector `app=missing`). After Fix, the Mismatch lane shows "Corrected"
- Buttons: "Start", "Send request", "Send to all", "Fix selector", "Scale", "Reset", "Cancel", "Replay recorded steps", "Start the live cluster", "Apply this step to the live cluster", "Show live state", "Reset the live cluster", "Previous step", "Next step", "Reconnect view", "Clear transcript", "Copy transcript"
- Source radio: "Source", "Recorded run", "Live cluster"
- Unavailable reasons: "Waiting for routing to initialize", "Settled first", "Another action is running", "Too many actions queued", "Minimum 1", "Maximum 5", "First step", "Last step", "Reload this page to recover", "Start the live cluster first"
- Phase pills: Idle, Starting, Settling, Settled, Degraded, Resetting, Closed, Close unconfirmed, Error
- Pod pills: Pending, Ready, Not ready (cause not reported), Unknown
- Route notes: "Selector matches 2 pods (expected from fixture)", "Selector matches no pods (expected from fixture)", "This runtime does not report routes", "Pod routing not reported"
- Derived labels: "derived", as in "Selected by Service (derived)"
- Caption: "Simulated results from this page. Not a performance measurement."
- Transcript banner: "Simulated output. Not kubectl."
- Showcase footer: "Recorded simulated run. Not a live cluster. Not Kubernetes."
- Technical banner: "Simulated cluster, running in your browser. Not Kubernetes, not kubectl, and not connected to any cluster."
- Divergence notice: "Live cluster is at generation {n}. This step is recorded as {recorded summary}. The live state is {live summary}."
- Reset recovery notice: "Reset did not confirm within 10 s. The old instance is abandoned. Start creates a new one (attempt 2 of 2)."
- Empty states: "No output yet. Run a supported command to see output." and "No cluster named <name> on this page."

## 18. Technical inspection

### 18.1 Gate and honest labels

- Technical inspection is an author-selected composition of the `transcript`, `manifest`, `pods`, and `routes` views. It loads the engine only after an explicit **Load technical views** press.
- A banner sits at the top of every technical composition in every state: "Simulated cluster, running in your browser. Not Kubernetes, not kubectl, and not connected to any cluster."

### 18.2 Capability matrix

| Surface | Command or view | Status | Basis |
|---|---|---|---|
| Pod list | `get pods -l app=web` | **Supported** | Output is the snapshot's own fields: `name`, `node` (may be null), `phase` (defaults to `Unknown`), and `ready` (boolean). The runtime lists only `app=web` pods |
| Pod detail | Select a pod: name, node, phase, ready | **Partial** | Only snapshot fields. No labels, conditions, probe configuration, or restart counts |
| Service manifest | `get service web` | **Simulated manifest view** | Fixture echo of the applied object. Not observed cluster state |
| Deployment manifest | `get deployment web` | **Simulated manifest view** | Fixture echo of the applied object. Not observed cluster state |
| Request | `request http://node-1:31003/` | **Supported** | Prints the runtime's own `status`, `body`, and `error` fields. The failure shape is unverified (section 19 item 4) |
| Route evidence | `get endpoints web`, `get endpointslices` | Not offered | EndpointSlice is not exposed |
| Events | `get events` | Not offered | The Event informer is not subscribed |
| Describe | `describe pod ...` | Not offered | Conditions, probe configuration, and restarts are not in the snapshot |
| Logs | `logs ...` | Not offered | No log API |
| Free text, `:` command mode, `/` filter | Typed input | Not offered | Implies command conformance and needs a parser and UX scope |

Each "Not offered" row appears as a short note in the technical composition, with its reason.

### 18.3 Verdict on K9s-style inspection

- A K9s-style multi-pane console is **not supportable honestly** in version 1. Its panes, keys, logs, and events depend on data the runtime does not expose.
- A **reduced inspector is supportable**: the read-only commands in 18.2, plus a pod detail view limited to snapshot fields, labelled "Simulated, not kubectl".
- Do not add a typed shell. It would be a parser and a conformance claim.

### 18.4 Transcript

- Each command line is echoed, followed by its output. No timestamps. The newest output is at the bottom. A **Clear transcript** and a **Copy transcript** control sit above it. Copy writes plain text with the simulated banner included.
- Column headings use the runtime's own field names (`NAME`, `NODE`, `PHASE`, `READY`). They do not imitate `kubectl` columns. `READY` is the engine's boolean, not a count.
- Example (illustrative; actual output depends on the engine). The request lines show one of the unverified failure shapes (section 19 item 4). Derived lines are prefixed with `# derived:`.

```
Simulated output. Not kubectl.
$ get pods -l app=web
NAME   NODE    PHASE    READY
pod-1  node-a  Running  true
pod-2  node-a  Running  true
# derived: selector app=missing matches 0 pods (expected from fixture)
$ request http://node-1:31003/
status: null
error: <engine error text, shown verbatim>
```

- Command buttons are real buttons with exact command names. Unavailable commands follow section 7.5.
- The transcript is `role="log"` with `aria-live="off"`. Readers move through it. The status line announces results.
- Empty state: "No output yet. Run a supported command to see output."

### 18.5 Pods and responsive behavior

- The pod list is a `role="listbox"` with roving `tabindex`. The selected option has `aria-selected="true"`. Arrow keys move between pods, Home and End go to the first and last pod, and Enter opens the detail beneath the list. Escape returns focus to the list.
- Under 30rem, a segmented control (Reference | Mismatch) replaces side-by-side views.
- Command buttons wrap. Each has a 44px minimum target at `(pointer: coarse)`.
- The transcript limits its height to 12rem on narrow screens and scrolls inside itself.

## 19. Blockers and open questions

These decide what can ship and in what order.

1. **Readiness probe support (blocking gate).** The spike's fixture has no readiness probe, and the engine's probe modeling is unverified. Until verified, no probe claim, probe-path manifest line, or probe-based step may ship. **Fallback:** the showcase covers the selector mismatch only (section 8.2). If probes are later supported, add probe steps through the same gate. The `KUBERNETES_LABS.md` rule applies: unsupported resources "must be diagnosed rather than silently emulated". Do not fake probes with a flag. The article title must match the verified scope.
2. **Convergence signal (blocks the Send gate).** The runtime exposes no initial-list or reconcile-complete event. Section 5.2 cannot be implemented until one is exposed.
3. **Route evidence (blocks any routed claim).** EndpointSlice is not exposed. Until it is, no route may be shown as routed. Section 6.1 keeps every route at `expected` or `not-exposed`.
4. **Request failure shape.** Confirm whether a failed request returns `status: null` with an `error`, or a non-2xx status, and make the UI handle both. Each failure is normalized (section 15.3).
5. **Service change on a live cluster.** `scale()` re-applies only the Deployment. A method that applies a changed Service (the Fix) must exist and must be verified to change routing and to leave other objects alone.
6. **Cancellation semantics.** Only `close()` is documented. Start, apply, and request cancellation are unknown, so section 5.4 uses UI bounds and abandonment.
7. **Two clusters on one page.** Verify that two engine instances run concurrently in one page, that their seeds stay independent, and that each closes cleanly.
8. **Pod and node names.** Engine naming is unverified. Views must not depend on it. Node names in the request URL are constants.
9. **Normalized fixtures and drift test.** The regeneration script and the drift test (section 15.5) must exist before the showcase ships.
10. **Post layout width.** The sticky showcase stage (section 8.8) needs about 1100px of article container. `layouts.css` gives the article column 800px. Confirm the width, or use the inline stage at all widths.
11. **Site header and bottom bar.** The mobile control bar must not collide with a sticky site header or the browser's bottom UI. Verify both on a real mobile viewport.
12. **Logo and trademark.** Use text and neutral glyphs. Do not use the Kubernetes wheel as a graphic in the lab without confirming CNCF logo guidelines.

## 20. Verification and acceptance

### 20.1 Manual

- Screenshots at 320px, 390px, 768px, and 1200px, in light and dark mode. These are deferred until the built UI exists (section 20.3).
- Reduced motion emulated: no packets, no pod fade, and all states still shown.
- Forced colors and `prefers-contrast: more` emulated.
- 200% and 400% zoom: no two-dimensional scroll outside code blocks.
- Keyboard-only run through start, send, fix, source switch, tabs, cancel, and reset. Confirm no unexpected focus moves.
- Touch run on a coarse-pointer device: tapping a radio does not scroll or move focus.
- Screen reader spot check: status announcements happen once per outcome.

### 20.2 Automated

- Browser accessibility scan (axe or equivalent) on each view, in light and dark, at two widths.
- Contrast test for `--lab-*` tokens and each palette (section 11.4).
- Unit tests with fake timers for every bound in section 5.3, for cancel, and for the close-unconfirmed path.
- Unmount and remount test: remounting a view does not dispatch an operation and shows the current generation.
- Isolation test: an operation on one named cluster changes no state in another.
- Send-gate test: with zero ready pods, zero route evidence, and a selector that matches no pods, Send is enabled once the cluster is settled. Send is disabled only while routing is initializing, and no test reads ready counts or request success in the gate.
- Routing test: no route is rendered as routed unless the store's `evidence` is `evidenced`.
- No-request test: before **Load technical views** is pressed, the network log shows no request for engine code, modules, or data, even after scrolling and after changing the source.
- Source-switch test: switching source dispatches no operation, and switching back shows live state with the generation.
- Radio test: arrow keys move focus only among the group's radios, Tab leaves the group, and click and tap never move focus to any other element or scroll the page.
- Normalized compare test: the comparison compares normalized records only. The test fails if a raw name, node, error string, or body is compared.
- Drift test (section 15.5), run on regeneration, not on every build.
- Static fallback test: the no-JavaScript output matches the committed recorded records.
- Feed test: the feed item contains no `<script>`, no `<iframe>`, and no live-state markup.

### 20.3 Screenshot and design-critique acceptance (deferred)

No screenshots are made from the spike, from mockups, or from this document. Screenshots are taken only from a built lab, after the renderer wiring exists.

Each capture set records the commit SHA, viewport width, color scheme, reduced-motion setting, showcase source (recorded or live), step, cluster generation, and palette.

Required captures when the UI exists:

- Showcase steps 1 to 5 at desktop width and at 375px, in light and dark mode.
- Views at 320px, 390px, 768px, and 1200px, in light and dark mode.
- Forced colors and `prefers-contrast: more`, for at least one step per source.
- Reduced motion on a request state (static form).
- 400% zoom on technical views.
- A divergence notice.
- A settled Mismatch lane with zero ready pods and no route evidence, with Send enabled.

Pass criteria for each capture:

- No clipped text, and no horizontal page scroll outside code blocks.
- Status is readable in grayscale. Check by converting the capture.
- No overlap between the showcase control bar and the last visible paragraph.
- Every state has a visible text label.
- Every technical capture shows the simulated banner (section 18.1).

Design-agent critique reviews the capture set, the built page's DOM snapshot, and this spec. It does not replace the automated accessibility scan.

- **Inputs:** the capture set, the DOM snapshot, the commit SHA, and this spec.
- **Output:** findings classified as blocking, major, or minor. Each finding cites a spec section and at least one capture.
- **Blocking findings** include:
  - any route shown as routed without evidence (section 6.1);
  - any probe claim before the gate passes (section 6.3);
  - any timing, latency, IP address, or hostname that is not from the fixture;
  - color-only status;
  - a showcase that loads the engine, or a scroll that dispatches an operation;
  - a Send gate that waits for ready pods or for success;
  - focus that moves on selection, load, or remount;
  - K9s-style chrome, a typed shell, or a `kubectl` prompt;
  - a stage that repeats content for screen readers.
- A critique without capture references is rejected. A critique must be reproducible from the same inputs. It does not mark a build as passing.

### 20.4 Acceptance criteria

1. Every view in section 4.2 renders standalone, bound to a named cluster, and shows a text label for every state in section 7.
2. Views placed in different parts of one page show the same generation for the same cluster.
3. Unmounting and remounting a view changes no cluster state and dispatches no operation.
4. Operations on one named cluster change no state in any other cluster.
5. No route is rendered as routed unless its evidence is `evidenced` (section 6.1).
6. Send becomes available once the cluster is settled. Zero ready pods, zero route evidence, and a selector that matches no pods all allow Send. The gate never reads ready counts, route matches, or request success.
7. Every bound in section 5.3 has a visible outcome. Reset follows section 5.5 and never creates a third instance.
8. Scroll never dispatches an operation. Switching source never dispatches an operation.
9. Switching from live to recorded and back preserves live state. A divergence is shown, and no replay or reset runs without an explicit press.
10. Before **Load technical views** is pressed, the network log shows no engine request, even after scrolling or changing the source.
11. Radio groups keep native keyboard behavior: arrow keys move focus only among the group's radios, and Tab leaves the group. Touch, remount, load, and source changes move focus to no other element and scroll no page.
12. The comparison compares normalized records with provenance only. No test compares raw names, node names, error strings, or bodies.
13. The showcase covers the selector mismatch only. No probe step, claim, or copy appears before the probe gate passes.
14. Unavailable controls keep focus, use `aria-disabled`, show a visible reason, and ignore activation.
15. Status is never color alone. The simulated banner shows in every technical state.
16. The no-JavaScript output shows each view's recorded step, the outcome, and the comparison, with no engine implied.
17. At 320px, every view reflows to one column, and no two-dimensional scroll occurs outside code blocks.
18. Blockers in section 19 items 1 to 6 are resolved, or the affected features are removed from the showcase and views in writing before release.

## 21. Out of scope

- Any change to `tools/kubernetes-labs/`, to the runtime, or to the renderer.
- Author-facing syntax for the lab.
- A new palette, theme, or site-wide redesign.
- Latency, throughput, or performance visualization.
- Real `kubectl`, K9s, or Helm surfaces (non-blocking per the spec).
- A K9s-style multi-pane console, `:` command mode, `/` filters, or a typed shell (section 18.3).
- Probe steps, probe claims, and probe-path manifests until the gate passes.
- Multi-cluster layouts beyond the two-cluster page cap.
- Persistence of cluster state across page navigation.
