# Kubernetes labs runtime spike (#2264)

This is an isolated maintainer experiment, not a Markata Markdown feature yet.
See [the proposed spec](../../spec/spec/KUBERNETES_LABS.md).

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

## Article acceptance lenses

These are content design constraints for later renderer work, not features
implemented by this spike:

1. A hands-on walkthrough may show simulated resource objects and requests.
   It must not claim kubectl/K9s command support; this engine has no real CLI.
2. Existing-cluster documentation must use sanitized, author-provided static
   examples. This spike has no credentials or real-cluster import path.
3. An SRE postmortem may compare the two fixed fixtures. Timing is simulated,
   and this spike does not promise deterministic replay or production metrics.
4. A prose-first overview may later let scroll state or buttons drive the
   cluster. This standalone page is button-driven and is not integrated with
   Markata articles. Prose must remain primary in any future author surface.

Any future renderer acceptance must also verify keyboard operation, screen
reader status updates, narrow mobile layout, lazy loading on unrelated pages,
and clear simulation labels before author-facing syntax is proposed.

## Render the experimental selector article

The standalone spike above remains available. The separate `article/` site
exercises the optional Markata hook. From this directory, rebuild its bundled
engine and fixture comparison data after changes to the adapter or lockfile.

```sh
npm ci
npm run build:article
go build -o /tmp/markata-lab ../../cmd/markata-go
(cd article && /tmp/markata-lab build)
npm run test:article
```

The article test opens the generated ordinary page before the selector article.
It checks lazy loading, removes both rollout views during repair, remounts
fresh copies, and checks the real request result and the independent control.
A normal site build uses the embedded assets without Node. Bundled runtime
licenses and upstream NOTICE text ship beside the module in `LICENSES.txt`.
Public author-configurable labs remain blocked on #2279.

The selector article is the first acceptance article. The generated postmortem
is an optional companion. The previous docs-only postmortem draft now points
to that canonical article and remains unpublished to prevent duplicate
content. The browser regression uses keyboard Enter and emulated touch input,
checks RSS and Atom static fallbacks, and captures desktop/mobile light/dark
screenshots from the generated article under screenshots/.
