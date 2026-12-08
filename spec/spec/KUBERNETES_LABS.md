# Kubernetes labs (experimental)

Status: proposed; runtime validation is tracked in #2264, overall roadmap in #2263. No author-facing syntax is stabilized by this spike.

## Engine boundary

Pin `@ngrok/webernetes` 0.6.1 (Apache-2.0; preserve LICENSE and NOTICE on redistribution). The published tarball and installed package metadata were checked at 0.6.1; the tarball contains `LICENSE` and `NOTICE`, and the committed npm lockfile pins the resolved dependency graph. Keep the engine behind a Markata-owned adapter. No engine import on ordinary pages. No Node.js requirement for site authors or readers, no CDN, no real Kubernetes credentials.

The documented engine supports Deployment/ReplicaSet, Pod, Service (ClusterIP/NodePort), EndpointSlice, Namespace, Node, and Event resources; HTTP/DNS and container health behavior are modeled. OCI image execution, storage, resource limits, full TCP/UDP, external load balancers and Ingress are not part of the initial contract. Unsupported resources must be diagnosed rather than silently emulated.

## Initial spike

- Initialize isolated Cluster instances with registered built-in HTTP simulation image and explicit seed.
- Apply plain Kubernetes resource objects; initially use a fixed Deployment and NodePort Service fixture.
- Subscribe to pod, Service, and EndpointSlice changes using upstream informers. Emit copied, frozen snapshots and plain network event records; expose no raw engine to article UI.
- Compare two independently instantiated fixtures with different Service selectors; the same simulated HTTP request should succeed on healthy and fail on broken. Do not infer real network performance.
- Enable requests after the Service is known and the EndpointSlice informer has delivered route state. A delivered slice with an empty endpoint list is valid state: the broken selector must allow a request and show its actual routing failure. Do not require a positive endpoint count to enable Send. If no matching slice event arrives, keep route initialization pending until its bounded timeout. Repairing the selector in the same cluster must restore the request after endpoints update.
- Return a disposable lab handle before startup completes. Bound startup, requests, and cleanup to 30 s, 15 s, and 5 s. One absolute request deadline covers initialization readiness, route convergence, and the engine fetch. Dispose during init must cancel the engine context before startup can install informers or apply resources. Guard each awaited node boot and control-plane pod boundary so late init stops before beginning more startup work.
- In Webernetes 0.6.1, `Cluster.init()` has no `AbortSignal` parameter. `Cluster.close()` cancels its context synchronously, then awaits node shutdown before closing etcd and clearing the clock. Its implementation does not await an in-flight `init()`, so calling public close while a node boot is delayed can let init create work after the clock is cleared. With this exact locked version, the adapter invokes the package's runtime-private `cancelContext` method first and waits for init to settle before calling public `close()`. The bounded adapter close rejects if init has not settled by its deadline; deferred cleanup continues, and a successful close only resolves after nodes, informers, and the clock are stopped. Re-audit this private lifecycle hook before any package upgrade. `Cluster.fetch()` passes the cluster context to the network layer; its fallback fetch listens for context cancellation and aborts its `AbortController`. Dispose during fetch must settle the adapter request promptly.
- Close clusters and informers when disposed. Await both sides of paired UI operations before restoring controls. Cleanup errors must not replace the primary startup/request error. No subscriber updates may occur after close resolves, and UI busy state must clear in a `finally` path.
- Reject caller-supplied and external request targets at the adapter boundary. The spike sends only its fixed simulated NodePort request; its offline Chromium test must record no off-site requests.
- Future renderer wiring must use existing Markata locally bundled renderer assets; this first spike lives under tools/ and is not a supported site renderer.

## API and runtime evidence

The installed 0.6.1 package exports `Cluster` and `BaseImage`. Its `Cluster` exposes init, apply, fetch, informer, close, pause/resume, request/response events, and a seed option. Its informer delivers initial adds and later updates/deletes. `examples/04-deployment-service-replicas.ts` and `examples/06-network-events-and-latency.ts` show response status/body and shutdown. The exact installed package was exercised by Node integration tests and by an offline Chromium run against the esbuild browser bundle.

The runtime fixture starts two clusters with three default nodes each. It confirmed two ready healthy endpoints, zero broken endpoints, HTTP 200 on the healthy NodePort, and `ECONNREFUSED` on the broken selector, including with zero matching Pods. The empty-endpoint slice enables Send once its informer event arrives; absence of a route event remains pending. Updating the selector restored HTTP 200 without replacing the cluster. Scaling, Pod deletion/replacement, frozen snapshots, paired operation settlement, dispose during actual init, delayed real node boot teardown, startup timeout, a single-deadline route-plus-fetch timeout, dispose during a delayed actual fetch, pending-work teardown, and post-close subscriber silence are covered by tests. Chromium network observation starts before the first app navigation; the run also exercised scale, close/reset, restart, and recorded zero external requests from the first navigation onward. These results apply to the fixed fixture only. Seeded randomness alone does not guarantee deterministic replay; test clock controls and scheduling separately.

## Gate before release

`tools/kubernetes-labs` now has a lockfile, focused tests, a local browser bundle, and an offline Chromium smoke script. Continue to run these checks in CI. The measured bundle is about 1.1 MiB before further optimization; this is not yet a production payload budget. Integrate with Markdown renderer, feature-gated assets, editor, and static fallbacks only after broader article acceptance is designed and tested. Article scenarios must not claim kubectl/K9s access, real-cluster import, or production metrics. Future prose-first interactions must preserve article reading flow and pass keyboard, screen-reader, and mobile checks. Author-facing guides and bundled skill changes follow when syntax lands. Do not mark #2264 complete until its renderer-level acceptance criteria are met.

Future issue scopes: #2265–#2274. Real kubectl/K9s and Helm/Kustomize are non-blocking.
