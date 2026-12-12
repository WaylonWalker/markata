# Kubernetes labs runtime and article experiment

This package contains the fixed-fixture Webernetes runtime and the experimental
Markata article hook. The hook is not enabled by default and is not a released
site-author feature. See [the specification](../../spec/spec/KUBERNETES_LABS.md).

From this directory, with Node 22+ and npm installed:

```sh
npm ci
npm run check
npm test
npm run build
npm run test:browser
```

The browser smoke test starts Chromium with external host resolution blocked,
attaches network observation to an `about:blank` page, then navigates to the
fixture. It checks the first page request and all later requests for off-site
traffic while exercising both clusters. It also checks healthy and broken
Service endpoint sets, actual simulated HTTP results, selector repair,
scaling, close/reset and restart. Set `CHROMIUM_BIN` if Chromium is not on
`PATH`.

To inspect the page manually, run `python3 -m http.server 8000` and open
http://localhost:8000/. Start both clusters and wait until the Service and
EndpointSlice informers report route state. The broken selector has zero ready
endpoints; Send stays available and the simulated request reports
`ECONNREFUSED`. Wait for two ready pods on the healthy side to see HTTP 200.
Repair the broken selector, then send again to see HTTP 200 there. Scale,
close/reset, and restart. The page labels all workload behavior as simulated.

Startup, request, and cleanup have 30 s, 15 s, and 5 s deadlines. One absolute
request deadline covers startup readiness, route convergence, and the engine
fetch. The adapter returns a close handle before startup finishes. In
Webernetes 0.6.1, public `Cluster.close()` cancels the context but does not
wait for `Cluster.init()`. The adapter cancels the package's runtime-private
`cancelContext`, waits for init to settle, then calls public `close()` to
release nodes and clear the clock. If init does not settle within the cleanup
deadline, `close()` rejects and cleanup continues in the background; it does
not report a successful close while init may still add clock tasks. Closed
guards stop kubelet loops at the runtime-probe boundary, later node boots, and
control-plane pod creation. This hook is tied to the pinned package version
and must be re-audited before upgrades. The UI
clears its busy state in `finally`, including after timeout.

No external browser scripts or services are requested by the fixture. The
runtime rejects caller-supplied URLs; `cluster.fetch` only receives the fixed
simulated NodePort target. Chromium tests verify zero off-site requests. The
package is pinned to 0.6.1 and `package-lock.json` records the resolved graph.
The upstream package is Apache-2.0 and its published tarball contains both
`LICENSE` and `NOTICE`; retain both if this dependency is redistributed.
The locked runtime transitive packages use MIT and BSD-3-Clause licenses.

The bundled output is a maintainer experiment, not a committed renderer asset.
It uses the repository's existing esbuild version. Do not present this as a
released feature, real kubectl/K9s access, real-cluster documentation import,
or Kubernetes conformance.

## Article acceptance and limits

The separate `teaching.mjs` seam is a maintainer-only experiment, requiring
`experimental: true`, `profile: "marker-v1"`, `"job-v1"` or `"cronjob-v1"`, and `version: 1`. It has its own
bounded, model-labeled registry/controller and does not change `runtime.mjs`
native fixture behavior. See
[teaching models](../../docs/guides/kubernetes-teaching-models.md) for typed
operations, enforced logical budgets, cancellation and provenance. No new
native Kubernetes kind support is included. The `jobs/` article exercises
finite image exits and Markata Job conditions through the self-contained
`k8s-job` fence. See [Job labs](../../docs/guides/kubernetes-job-lab.md).
Set `JOB_CAPTURE_DIR` on `npm run test:article` to retain desktop/mobile,
light/dark and static evidence captures outside the repository.
The `cronjobs/` article exercises UTC minute boundaries, Forbid overlap and
history trimming through three `k8s-cronjob` question views in one scope.
The existing two-live-engine cap applies across all lab kinds, including
completed and draining engines. Reset a finished scene before starting the
third. Components emit no nested roots; disposal remains non-recursive.
Its engine starts at the next `:30` UTC anchor before the teaching generation;
minute intervals are never accelerated. Set `CRONJOB_CAPTURE_DIR` to capture
desktop/mobile, light/dark, skipped and trimmed states outside the repository.
For focused iteration run `node browser-smoke.mjs --article --cronjobs`.
See [CronJob labs](../../docs/guides/kubernetes-cronjob-lab.md). Reservations,
clock math, missed-run/deadline handling, UID provenance, dedupe and teardown
are covered by `cronjobs.test.mjs` within the unchanged teaching budgets.

The article site now exercises fixed-fixture selector and topology views. Keep
these constraints visible as the authoring and runtime work expands:

1. A hands-on walkthrough may show simulated resource objects and requests.
   It must not claim kubectl/K9s command support; this engine has no real CLI.
2. Existing-cluster documentation must use sanitized, author-provided static
   examples. This spike has no credentials or real-cluster import path.
3. An SRE postmortem may compare the two fixed fixtures. Timing is simulated,
   and this spike does not promise deterministic replay or production metrics.
4. A prose-first article may use explicit buttons to start a cluster, send a
   request, or repair the fixed selector. Scroll and mount do not change state.
   Prose remains the primary interface; topology views are compact evidence
   placed where the explanation needs them.

The article browser check covers keyboard activation and focus retention,
polite live-status updates, narrow mobile layout, lazy loading on unrelated
pages, and clear simulation labels. A manual screen-reader review remains
open before broad public-authoring support.

## Render the experimental selector article

The standalone spike above remains available. The separate `article/` site
exercises the optional Markata hook. It includes a selector troubleshooting
lesson and a topology walkthrough. Rebuild its bundled engine and fixture
comparison data after changes to the adapter or lockfile.

```sh
npm ci
npm run build:article
go build -o /tmp/markata-lab ../../cmd/markata-go
(cd article && /tmp/markata-lab build)
npm run test:article
```

The article test opens the generated ordinary page before either lab article.
It checks lazy loading, removes both selector views during repair, remounts
fresh copies, compares healthy and broken topology fixtures, repairs the same
incident cluster from a separate action, and checks that topology and compact
views share the real request result. It also checks the mobile viewport and
zero off-site requests.
A normal site build uses the embedded assets without Node. Bundled runtime
licenses and upstream NOTICE text ship beside the module in `LICENSES.txt`.
Public author-configurable labs remain blocked on #2279.
