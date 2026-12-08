# Kubernetes labs article drafts

These files are authoring examples and content designs for the experimental labs
initiative tracked by [#2263](https://github.com/WaylonWalker/markata/issues/2263)
and [#2264](https://github.com/WaylonWalker/markata/issues/2264). They are not
published posts and do not define stable Markdown syntax.

The current spike code in `../` is written around one simulated HTTP image,
Deployments, Pods, and NodePort Services. Its npm dependency is not installed
in this checkout, so runtime behavior is unverified. It does not load the sample
application manifests below, run their containers, or provide a Markata article
renderer. The teaching and postmortem drafts describe future lab panels as
design intent; they do not use pretend fences or claim those panels work today.
Any result attributed to the spike must be identified as an engine simulation.
It is not a live cluster, container execution, or production measurement.

## Drafts

1. **First acceptance article:** [The Service That Couldn’t Find the Store](01-service-selectors.md)
   is a technical walkthrough of Deployment labels and Service selectors with
   an intended engine-backed HTTP simulation. It uses Online Boutique only as
   familiar context; it does not run Online Boutique. The runtime does not
   support a kubectl/K9s terminal, so the example does not imitate one. Its
   fixture source is shared with the adapter rather than duplicated as YAML.
2. [A Safe Map of a Sample Storefront](02-static-cluster-map.md) maps a static,
   sanitized snapshot of two Online Boutique services. No cluster connection,
   credentials, or live discovery is used.
3. [The Empty Endpoint Incident](03-empty-endpoint-postmortem.md) is a
   constructed SRE exercise about selector drift and diagnosis. Its timeline
   is illustrative and its recovery step remains proposed work.
4. [A Store in Three Clicks](04-guided-overview.md) is a prose-first guided
   overview where future scroll steps and buttons would change a shared lab
   state. Those controls are a design, not implemented functionality.

`fixtures/online-boutique-topology.yaml` contains the static resource excerpts
used by draft 2. `sources.md` records upstream provenance, license, immutable
revision, selection rationale, and limitations.

Draft 1 is the critical acceptance article. Drafts 2–4 are optional companion
designs; they are not release gates for the selector walkthrough.

## Editorial implementation plan

- Keep the first release centered on one observable question: does the Service
  selector match the Deployment's pod labels?
- Use request outcomes only after exercising the validated runtime. Label
  fixed response bodies as simulated.
- Keep manifest-topology snapshots read-only and reproducible. Never collect
  cluster credentials or imply that a static map reflects current state.
- Make scenario events, synthetic request counts, and illustrative timing
  visibly different from engine snapshots and real runtime telemetry.
- Keep prose primary; guided buttons and scroll steps should share one lab
  state, be keyboard accessible, and remain usable on a narrow screen.
- Do not emulate kubectl or K9s until the runtime can support honest command
  semantics. The current spike exposes neither a shell nor arbitrary commands.

## Article suitability matrix

| Example/source | Manifest fidelity | Runtime fidelity today | Reader value | Decision |
| --- | --- | --- | --- | --- |
| Selector walkthrough / Markata HTTP fixture | High for the small Deployment/Service contract; it is Markata's fixture, not an upstream app manifest. | Medium in design, unverified in this checkout; engine models the selector and request, but cannot edit a running manifest or run the named application. | High for one focused concept: Pod labels, Service selection, request success/failure. | Use as the hands-on teaching article with an explicit simulation label. Compare healthy and broken fixture instances; do not imply live edits. |
| Online Boutique static map | High for the two selected upstream resource relationships; sanitized and pinned, with image and runtime details removed. | None: this is not passed to the runtime and the real app uses unsupported gRPC services. | High for topology and manifest-reading; low for demonstrating application behavior. | Use as a documentation snapshot only. Never call it a live cluster map. |
| Guestbook source candidate | High for its pinned upstream web/Redis manifest, but it is not vendored here. | Low: Redis and application behavior are outside the adapter. | High for introductory web/Redis concepts; moderate for service/replica comparisons. | Keep as a cited teaching reference; don't make it an interactive fixture yet. |
| Sock Shop source candidate | High for its pinned upstream sample, but its repository is archived. | Low: larger graph and storage are unsupported by the adapter. | Medium for service topology comparison; lower than Online Boutique for a maintained, versioned article source. | Do not select for this article set. |
| Guided overview / shared lab state | Concept design only; no extra manifest source. | The spike page code has separate healthy/broken panes plus start, request, scale, and reset controls; runtime behavior is unverified. Scroll steps and prose-synchronized controls are not implemented. | High for a less technical first explanation if keyboard and mobile behavior are preserved. | Describe the existing comparison accurately and mark the guided controls as proposed design. |
| SRE selector incident | Uses the same small Markata fixture; incident timeline is authored exercise data. | Medium in design, unverified; separate healthy/broken runs can be started, but the current adapter has no in-place manifest editor or event timeline. | High for diagnosis and recovery if exercise events are separated from engine observations. | Keep as a constructed postmortem exercise; don't label timeline fields as telemetry. |
- Add author-facing fences only after the adapter and renderer agree on a
  tested syntax. Until then these are article drafts, not copy-paste runnable
  Markdown examples.

## Additional article ideas

- Compare a single-replica and three-replica Deployment while keeping one shared
  Service, then trace how endpoint membership changes.
- Show a rollout as a sequence of desired replicas, ready pods, and available
  endpoints, with explicit boundaries around the engine's controller model.
- Compare two namespaces with identical names and labels to teach that Service
  discovery is namespace-scoped.
- Replay a readiness-probe failure and recovery as a timeline, distinguishing
  Pod readiness from process health and from a successful request.
- Compare ClusterIP and NodePort exposure paths using the same workload and
  show which hops are inside the simulation boundary.
- Map a static before-and-after manifest pair to explain configuration drift
  and review exactly which labels, selectors, or ports changed.
- Trace a dependency graph from frontend to catalog and checkout services using
  a pinned sample-app manifest snapshot, then mark unsupported protocols.
- Turn a simulated pod replacement into an event timeline that lets readers
  compare desired state, observed state, and recovery time without inventing
  production telemetry.
