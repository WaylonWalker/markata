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
- Wait for Service and EndpointSlice convergence before enabling requests. The healthy fixture must have two ready endpoints and the broken fixture zero. Repairing the selector in the same cluster must restore the request.
- Close clusters and informers when disposed. Await both sides of paired UI operations before restoring controls. A bounded pending operation must settle during teardown, with no subscriber updates after close.
- Reject caller-supplied and external request targets at the adapter boundary. The spike sends only its fixed simulated NodePort request; its offline Chromium test must record no off-site requests.
- Future renderer wiring must use existing Markata locally bundled renderer assets; this first spike lives under tools/ and is not a supported site renderer.

## API and runtime evidence

The installed 0.6.1 package exports `Cluster` and `BaseImage`. Its `Cluster` exposes init, apply, fetch, informer, close, pause/resume, request/response events, and a seed option. Its informer delivers initial adds and later updates/deletes. `examples/04-deployment-service-replicas.ts` and `examples/06-network-events-and-latency.ts` show response status/body and shutdown. The exact installed package was exercised by Node integration tests and by an offline Chromium run against the esbuild browser bundle.

The runtime fixture starts two clusters with three default nodes each. It confirmed two ready healthy endpoints, zero broken endpoints, HTTP 200 on the healthy NodePort, and `ECONNREFUSED` on the broken selector. Updating that selector restored HTTP 200 without replacing the cluster. Scaling, Pod deletion/replacement, frozen snapshots, paired operation settlement, pending-work teardown, and post-close informer silence are covered by tests. The Chromium run also exercised scale, close/reset, restart, and recorded zero external requests. These results apply to the fixed fixture only. Seeded randomness alone does not guarantee deterministic replay; test clock controls and scheduling separately.

## Gate before release

`tools/kubernetes-labs` now has a lockfile, focused tests, a local browser bundle, and an offline Chromium smoke script. Continue to run these checks in CI. The measured bundle is about 1.1 MiB before further optimization; this is not yet a production payload budget. Integrate with Markdown renderer, feature-gated assets, editor, and static fallbacks only after broader article acceptance is designed and tested. Article scenarios must not claim kubectl/K9s access, real-cluster import, or production metrics. Future prose-first interactions must preserve article reading flow and pass keyboard, screen-reader, and mobile checks. Author-facing guides and bundled skill changes follow when syntax lands. Do not mark #2264 complete until its renderer-level acceptance criteria are met.

Future issue scopes: #2265–#2274. Real kubectl/K9s and Helm/Kustomize are non-blocking.
