# Kubernetes labs (experimental)

Status: proposed; runtime validation is tracked in #2264, overall roadmap in #2263. No author-facing syntax is stabilized by this spike.

## Engine boundary

Pin `@ngrok/webernetes` 0.6.1 (Apache-2.0; preserve LICENSE and NOTICE on redistribution). The source reviewed on upstream main declares 0.6.1; verify against the installed tarball and lockfile before promoting. Keep the engine behind a Markata-owned adapter. No engine import on ordinary pages. No Node.js requirement for site authors or readers, no CDN, no real Kubernetes credentials.

The documented engine supports Deployment/ReplicaSet, Pod, Service (ClusterIP/NodePort), EndpointSlice, Namespace, Node, and Event resources; HTTP/DNS and container health behavior are modeled. OCI image execution, storage, resource limits, full TCP/UDP, external load balancers and Ingress are not part of the initial contract. Unsupported resources must be diagnosed rather than silently emulated.

## Initial spike

- Initialize isolated Cluster instances with registered built-in HTTP simulation image and explicit seed.
- Apply plain Kubernetes resource objects; initially use a fixed Deployment and NodePort Service fixture.
- Subscribe to pod changes using the upstream informer and to request/response events if needed. Emit plain serializable snapshots; expose no raw engine to article UI.
- Compare two independently instantiated fixtures with different Service selectors; the same simulated HTTP request should succeed on healthy and fail on broken. Do not infer real network performance.
- Close informers and clusters when disposed. Prevent concurrent UI operations; display failures.
- Future renderer wiring must use existing Markata locally bundled renderer assets; this first spike lives under tools/ and is not a supported site renderer.

## API evidence (source review, not execution)

Upstream `src/index.ts` exports Cluster/BaseImage. `src/cluster/cluster.ts` exposes init, apply, fetch, informer, close, pause/resume, network events and seed option. `examples/04-deployment-service-replicas.ts` and `examples/06-network-events-and-latency.ts` demonstrate actual response status/body and shutdown. Seeded randomness alone does not guarantee deterministic replay; test clock controls and scheduling separately.

## Gate before release

Install locked dependencies, verify exact package declarations, build a local browser bundle, run an offline browser smoke test for both clusters, verify informer cleanup and no leaked background tasks, verify deployment scaling and pod replacement; measure payload and startup. Integrate with Markdown renderer, feature-gated assets, editor and static fallbacks only after successful proof. Author-facing guides and bundled skill changes follow when syntax lands. Do not mark #2264 complete until its acceptance criteria are met.

Future issue scopes: #2265–#2274. Real kubectl/K9s and Helm/Kustomize are non-blocking.
