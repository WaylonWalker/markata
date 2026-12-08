# Kubernetes lab isolation, limits, and disposal

**Status — proposed release gate, evidence pending.** The fixed-fixture experiment can proceed under [#2264](https://github.com/WaylonWalker/markata/issues/2264). It has a narrower [runtime contract](./KUBERNETES_LABS.md).

Public author-configurable labs in [#2265](https://github.com/WaylonWalker/markata/issues/2265) stay disabled until automated adversarial Chromium checks pass on the shipping bundle. This includes manifests, workload parameters, edits and actions from later roadmap items. A passing fixed-fixture smoke test cannot close [#2279](https://github.com/WaylonWalker/markata/issues/2279). See the [owner’s sequencing decision](https://github.com/WaylonWalker/markata/issues/2263#issuecomment-7522644868).

## Evidence from the pin

The reviewed npm archive for `@ngrok/webernetes@0.6.1` matches the validation head’s SHA-512 integrity value. Both TypeScript and distributed JavaScript contain the fallback described below. [Published archive](https://registry.npmjs.org/@ngrok/webernetes/-/webernetes-0.6.1.tgz) · [Lockfile at 40fda7f5](https://github.com/WaylonWalker/markata/blob/40fda7f5223261bb54670e7986a7602208c7522d/tools/kubernetes-labs/package-lock.json)

| File in the archive | Finding from source inspection |
| --- | --- |
| `src/cluster/cni/network.ts`, `dist/cluster/cni/network.js` | `resolveDns` queries simulated DNS. In `fetch`, an unresolved hostname or an unmatched external IP can take the `fetchDefault` branch. It calls `globalThis.fetch` with method, headers, body and abort signal. It leaves redirect handling to the browser. |
| `src/cluster/cluster.ts` | `Cluster.fetch` delegates to the cluster network. The constructor creates that network internally. The public `ClusterOptions` interface exposes no fallback transport. The default is three nodes, and initialization also creates system workloads. |
| `src/cluster/images/{busybox,agnhost}.ts` | Bundled workload handlers include outbound simulated fetch and a redirect response. Registering a safe image alone does not restrict the other images that manifests can select. |

At `40fda7f5`, the owner reported HTTP 200, simulated `ECONNREFUSED`, then HTTP 200 after selector repair, with zero off-site requests. The two fixed clusters used six nodes total. The bundle measured 1,144,197 bytes raw and 221,149 bytes gzip. Those measurements cover the maintainer fixture. The following requirements need separate evidence. [Fixed-fixture results](https://github.com/WaylonWalker/markata/issues/2263#issuecomment-7522881524)

## Simulation network

Treat all lab data as untrusted, including post-build payloads, preview messages, and edits in the reader. Trust the reviewed adapter, pinned engine bundle, and host site code. Code already executing elsewhere on the host page is outside this boundary.

- Dispatch typed operations through a transport owned by one cluster generation. Resolve names and addresses only against that cluster’s live simulated registry. An address range or a matching DNS suffix does not establish ownership.
- Restrict public requests to the Service operation below. Reject raw URLs, invalid or ambiguous targets, unknown names, and other clusters’ handles. Deny external hosts and unregistered addresses or ports before dispatch. Never resolve against the article URL.
- Apply the same rule inside the engine to HTTP, DNS, workload handlers, probes and simulated exec paths. Missing DNS entries return a local lookup error. An existing Service with zero ready endpoints returns simulated connection refusal. Neither outcome retries through browser networking.
- Deny redirects, including relative and same-origin locations. Treat the response as a failed simulation operation. Never follow, navigate to, render as a link, or fetch its location.
- Require an audited transport hook or a pinned, reviewed adapter build that removes host fallback at its source. An isolated worker must also deny ambient network access and expose only typed messages. A worker alone still has browser networking. Document how the shipped static deployment enforces these properties. If enforcement is unavailable, show the static article.
- Keep page networking intact. Never replace page-wide `fetch` or install a page-wide request interceptor. The page loader can retrieve its known local assets. The simulator cannot use the loader as a proxy.

## Accepted input

The initial public profile below is a proposed closed schema. Validate the complete batch before allocating a cluster or applying an edit. At build, preview and reader dispatch, require the same version and semantics. Unknown keys at any depth, wrong types, duplicate keys or identities, YAML aliases, merges, custom tags and extra documents produce an error. Decode bounded data into new plain records. Never pass raw parsed objects to the engine.

| Input | Accepted fields and values |
| --- | --- |
| Cluster | One page-local name per definition. Names match `[a-z][a-z0-9-]{0,30}[a-z0-9]` or one lowercase letter, with a full-string match. The adapter supplies a fixed seed and three nodes. Views and actions must resolve to a declared name. |
| Both manifests | Require `apiVersion`, `kind`, `metadata.name: web`, and `spec`. Optional `metadata.namespace` can only be `default`. Each cluster takes one Deployment and one Service. Document order is immaterial. |
| `apps/v1 Deployment` | Require integer `spec.replicas` from 1 to 5. Require exactly `{app: web}` for both `spec.selector.matchLabels` and `spec.template.metadata.labels`. Require one entry in `spec.template.spec.containers` with only `name: web` and `image: markata/http:1.0`. |
| `v1 Service` | Require `spec.type: NodePort`, `spec.selector.app` equal to `web` or `missing`, and one entry in `spec.ports`. Require integer `port: 80`, `targetPort: 8080`, `nodePort: 31003`. Only optional port field is `protocol: TCP`. |
| Workload | Use the reviewed local HTTP preset. Never pull OCI images, register author code, or accept image aliases, commands, arguments, probes, environment variables, volumes or hooks. Reject author-created Pods, Nodes, Namespaces, ReplicaSets, EndpointSlices, Events and all other kinds. Engine-owned resources can contribute to read-only snapshots. |
| Operations | Start, cancel and reset a named cluster. Read its bounded snapshot. Send one simulated GET to its declared Service through the fixed NodePort. Scale to an integer from 1 to 5. Set the Service selector to one of the two allowed values. Replace one ready workload Pod selected by the adapter. |
| Parameters | Accept only the named cluster, operation and its listed argument. Reject URLs, custom headers, bodies, shell strings, raw exec, arbitrary patches and callbacks. Pair operations reserve both clusters before dispatch and settle both sides before releasing controls. |

Edits must produce a complete valid profile. If validation fails, keep the last valid state and apply zero mutations. If engine application fails partway, dispose of the affected generation and require an explicit restart. Report each side of a paired operation independently.

## Publication and diagnostics

1. Resolve approved manifest sources at build time under the source resolver’s policy. Apply byte limits during reads and after decoding. Never fetch a source from the reader. Future local, pinned Git or generated inputs must pass the same schema.
2. Reject Secret objects, kubeconfigs, credential references and credential-bearing fields before any public serializer or cache receives input. This includes tokens, certificate or key data, registry credentials and authorization headers. A mixed batch fails as a unit.
3. Serialize only reconstructed allowlisted fields. For snapshots and transcripts, project bounded identifiers, counts, simulated status codes and known messages. Escape by output context. Never copy source bytes, unknown values, raw responses or engine errors into output.
4. Apply this rule to HTML, embedded JSON, bundles, maps, feeds, search indexes, public source downloads and build artifacts. Reject publication on invalid input. Preview can retain the edit in its input buffer and show a safe error. Keep rejected text out of logs, storage, telemetry and fallback markup.
5. Emit a stable code, source location or document index, known schema path and corrective action. Use `invalid-manifest`, `busy`, `unsupported-kind`, `unsupported-field`, `unsupported-image`, `invalid-action`, `credential-input`, `network-denied`, `limit-exceeded`, `timeout` or `cancelled` as applicable. Never echo an unknown key or its value. Keep operational failures such as zero endpoints distinct from rejected input.

A public article is readable source material. Schema validation cannot identify every credential in arbitrary prose, filenames, labels or other author-managed assets. Authors must supply public-safe examples. An independent raw-source export path that includes rejected lab material blocks release.

## Budgets

These are proposed acceptance ceilings. Measure the full candidate at the limits before adopting them. KiB means 1,024 bytes. Count UTF-8 bytes before parsing and before copying across the worker boundary. Apply the same cap to the source stream and its expanded form.

| Scope | Ceiling and enforcement |
| --- | --- |
| Page and cluster | Two named clusters, including starting and closing generations. Three nodes per cluster, six per page. Reserve capacity before construction. Release it only after disposal. |
| Manifests | 16 KiB of decoded manifest text per cluster, 32 KiB per page, two resource documents per cluster. Limit parser nesting to 12 levels. Limit each input scalar to 256 bytes. Enforce during parsing, including rejected documents. |
| Workloads | Five desired replicas per cluster. Cap all live workload Pods, including replacements and terminating Pods, at six per cluster. Cap total Pods, including system Pods, at 24 per cluster. Enforce at object creation or reject the feature until that bound is available. |
| Actions and requests | At most one active mutation or request per cluster, two per page, and zero queued. Reject excess with a busy diagnostic. Permit at most 64 dispatched actions per generation, counting failed sends. Cancel and reset remain available at the limit. |
| Retained output | Per cluster, keep at most 64 network/event records and 32 transcript entries, 16 KiB combined. Cap each record at 512 bytes of serialized UTF-8 JSON. Evict oldest first across both streams, show omitted counts, and bound snapshot and DOM history by the same policy. |
| Time | 15 s wall time per startup or operation, 120 s simulated time and 120 s active wall time per generation, whichever expires first. Measure wall deadlines outside the engine with a monotonic clock. On expiry terminate the generation. |
| CPU and memory | For the maximum two-cluster workload, target at most 5 CPU-seconds and 96 MiB peak additional resident memory over a 30 s foreground run. Measure the isolated Chromium process tree against the same idle article. Run five fresh pairs and report the worst delta. |
| Disposal | In foreground Chromium, all owned work must settle or terminate within 1 s of cancellation. Release subscriptions and invalidate handles synchronously. Reject late messages by generation identifier. |

CPU time and resident memory are benchmark gates. Browsers provide no portable hard per-cluster CPU or heap quota. Bound input, live objects, operations, retained bytes and time independently. Use a terminable execution context with a watchdog outside it. A blocked or suspended page cannot guarantee a real-time deadline. On resumption, check elapsed time before accepting work. Report browser and operating-system limits on measurement, including the memory sampling interval.

## Ownership, teardown and static behavior

The page owns the cluster store. Views subscribe by name. Unmounting a view removes its subscription. Remounting reads current state. Scrolling must never start a cluster or replay an action. The second cluster has its own handles, requests, counters and transcript.

Register a cancellation handle before asynchronous import or initialization. Cancel, reset, page exit (including back-forward cache entry), editor preview replacement and startup failure all invalidate the generation. Abort pending work, stop timers and informers, close engine instances, terminate workers, remove listeners and settle pending promises. Cleanup must be idempotent through partial initialization. If graceful close stalls, terminate within the disposal budget. Keep cancellation available while other operations are busy.

Reset clears the selected cluster’s history and counters. Explicit restart uses its validated initial definition and a new generation. A restored page or replacement preview starts static. One view can return to recorded mode without mutating a cluster still used by another live view. A page-wide exit from live mode disposes of all its clusters.

Ordinary pages, feed entries, recorded views and initial article render load zero engine, worker or lab runtime assets, including preload and prefetch. Only explicit activation on a live-capable page loads the pinned same-site bundle. Independent views reuse it. Feed, print, no-JavaScript and failure views retain a labeled static summary and article link where appropriate. They contain no executable lab payload or active controls. A reader can still use ordinary site links and assets after a lab failure.

## Required evidence on the release candidate

Run these cases against built article and preview output. Use the production adapter and bundle. Record each case separately.

### Network and routing

1. Instrument page and worker targets before navigation. Record attempted, blocked and failed requests, including same-origin traffic. Cross-check against a local test server’s access log.
2. Allowlist exact static assets. After local bundle load, require zero browser network attempts from the simulation. Repeat offline. Even a blocked attempt fails the case.
3. Start two independent clusters. Require two ready endpoints and HTTP 200 on one. Require a settled Service, zero endpoints and simulated `ECONNREFUSED` on the other. Repair its selector in place and require HTTP 200.
4. Exercise malformed, unresolved, cross-cluster, unregistered IP, same-origin and external targets at admission and transport boundaries. Include a failed workload-originated lookup. Require the specified local error and zero host attempts in each case.
5. Feed synthetic 3xx responses with internal and external locations through the production response path. Require zero follow-up dispatches, including browser navigation.

Use independent browser observations and simulator counters. Prove the observer detects an intentional local request from each execution context in a separate control run. A silent observer, an unavailable worker trace, or a skipped case leaves the gate open.

### Inputs and outputs

- Exercise every allowed action and rejected input class. Include an unsupported kind, field, image, command and action parameter. Require the expected diagnostic and zero engine calls on rejection.
- Place unique synthetic markers in a Secret, kubeconfig, credential field and invalid second document. Build clean, then replace a previously valid input and rebuild incrementally. Require whole-batch rejection. Search publication candidates, feeds, indexes, source exports, caches, diagnostics and preview output for literal, escaped and base64 markers. Require zero matches.
- Capture cold-cache network logs for ordinary, recorded, live-before-click and live-after-click pages. Count imports and worker starts. Exercise a normal asset and link separately. Read the article with scripting disabled. Inspect generated feed entries for the summary and article link. Require zero active feed payloads and zero engine downloads before activation.

### Limits and disposal

- Exercise each input or counter at its cap and one over, where reachable. Include replacement overlap, concurrent requests, repeated errors, full buffers and expired deadlines. Record counts before and after rejection or eviction. Use a controlled clock for deadline boundaries and a real foreground clock for watchdog and disposal checks.
- For each benchmark pair, use separate fresh browser processes on the same runner. Start measurement at activation. Compare against the same static article over the same 30 seconds. Start two five-replica clusters. Send paired requests, scale both to four and back to five, then replace one Pod per cluster. Await convergence between operations. If work finishes early, measure the remaining idle time. Incomplete work fails the run.
- Record total user and system CPU time for the process tree, including exited workers’ processes. Report active minus idle CPU time and any process-accounting caveats.
- Divide each 30 s trace into 300 consecutive 100 ms intervals from the same start marker. Sample aggregate process-tree resident memory on the same schedule in both runs. For each interval, subtract its idle sample from its active sample. If sampling more frequently, use the largest sample in each interval for each run. Report the largest interval difference for each pair and the worst across all five pairs. Compare that worst value with 96 MiB.
- Report the idle range across the five runs for each interval. Repeat the calculation using the lowest idle value from each corresponding interval. If baseline variation changes a pass to an overrun, mark the memory gate **unverified**. Keep all traces, including spikes. If either trace lacks a complete process-tree sample in any interval, record the gap and repeat the entire pair without interpolation. The gate requires five complete pairs.
- Cancel during import, init, convergence and an in-flight request. Inject a stalled close. Reset twice, navigate away and back, and replace the preview 25 times during pending work. Require settled promises, zero live resources owned by retired generations, and zero late deliveries. Count workers, informers, timers, listeners and pending requests. Check fresh counters on restart, preserved state across view remount and unchanged peer state on single-cluster reset.

### Report

Attach one report to #2279 for the exact candidate. Include Git SHA, package integrity, bundle hash and raw/gzip sizes, Chromium/OS versions, machine resources, commands, fixture identifiers and artifact links. Record observation windows and sample intervals. Use one row per test and per resource metric.

| Case / scope | Input or workload | Expected limit or diagnostic | Measured result and units | Enforcement or observation point | Evidence | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| Example blank row | — | — | — | — | — | Pending |

Report attempted and completed network requests separately, with static assets accounted for. Include startup and cancellation durations, peak counts, transcript bytes, CPU time, peak memory and post-disposal counts. Record all five benchmark pairs. Mark missing measurements **unverified**, record the reason, and keep public input disabled. A changed engine, adapter, schema or deployment boundary requires new evidence.
