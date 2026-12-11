# Browser Kubernetes CLI research

Research for [#2271](https://github.com/WaylonWalker/markata/issues/2271), 2026-12-08. This is an evidence review, not a runtime proof. No product code was changed.

## Recommendation

The strongest path to a genuine command-line client is **official Linux arm64 `kubectl` inside Unkernel**: Unkernel runs a real Linux kernel compiled to WebAssembly and executes unmodified aarch64 Linux programs. A short Gate A test against a disposable API can de-risk its binary/terminal/transport path, but the required experiment is Gate B against the browser-local bridge. This is distinct from compiling kubectl to Go `js/wasm`, emulating a kubectl command surface, or calling the Kubernetes API from browser JavaScript.

**Decision today: no-go for adopting this as the lab runtime; go for bounded, optional PoCs.** A real client against a separate API is only **Gate A**, a transport/client baseline. It does not meet #2271. Required **Gate B** is actual kubectl/K9s against a browser-local API bridge backed by the same Webernetes cluster state that drives the article views. Gate B must pass for a same-state CLI track; if it cannot, record a no-go for that track and do not mark #2271 complete from Gate A. At initial write no live client/bridge test had been run. A later bounded browser-local transport PoC is recorded below; it proves only the listed discovery, Pod list, and initial watch behavior. Keep this work non-blocking for fixed-fixture labs.

## What upstream evidence supports

- **Unkernel path:** At upstream commit [`e33fa0c`](https://github.com/pithings/unkernel/tree/e33fa0cd7c874eda0f3d586eb58832b14ccea7b1), Unkernel says it runs unmodified aarch64 Linux binaries on a Linux kernel compiled to WebAssembly, with guest shell, terminal sessions/PTYs, persistent browser disks, and internet access through host sockets or Wisp. Its browser network lacks IPv6, general UDP, and inbound connections. With its Wisp backend, TCP half-close (`shutdown(SHUT_WR)`) does not reach the server, which can hang protocols that wait for EOF. Ordinary outbound HTTPS is plausible, but Kubernetes watch/log/exec streaming remains unproven. The project reports an approximately 10 MB page download and sub-second boot claims; those are upstream figures, not measurements of this lab, target browser, or full distro payload. [Pinned Unkernel README](https://github.com/pithings/unkernel/blob/e33fa0cd7c874eda0f3d586eb58832b14ccea7b1/README.md)
- **Real `kubectl`:** Kubernetes defines kubectl as a client of the Kubernetes control-plane API. The official Linux arm64 v1.37.3 binary exists, was 57,868,450 bytes, and has published SHA-256 `da160b41491cc5c5e575d78bb665810fb900f70fad666d834094b24ec56d304f`. [kubectl docs](https://kubernetes.io/docs/reference/kubectl/) · [official binary](https://dl.k8s.io/release/v1.37.3/bin/linux/arm64/kubectl) · [official checksum](https://dl.k8s.io/release/v1.37.3/bin/linux/arm64/kubectl.sha256)
- **K9s:** Upstream describes K9s as a terminal UI that watches Kubernetes changes. Its v0.60.0 Linux arm64 release archive is 40,023,931 bytes compressed, with SHA-256 `02f77292730706f30448a7ed30024558505b889a8d04d0a33fbb89ee9a1d3acc`. Its GoReleaser config includes arm64. [K9s README at pinned commit](https://github.com/derailed/k9s/blob/82c9dd5e42a75497ec12f1063294946470d6c0b3/README.md) · [v0.60.0 release](https://github.com/derailed/k9s/releases/tag/v0.60.0) · [checksums](https://github.com/derailed/k9s/releases/download/v0.60.0/checksums.sha256)
- **Go `js/wasm` path:** Go supports compiling Go programs to browser WebAssembly, but this environment is a browser runtime, not a Linux guest. Go's Wasm `os/exec` implementation says Wasm cannot execute processes; client-go exec credential plugins require launching an external command. Go's browser `net/http` transport uses Fetch on its default path, so it inherits CORS restrictions and notes Firefox may lack streaming response bodies. Whether client-go's actual transport setup works in that target still needs a build/runtime test; these constraints make exec auth and long-running watches/log streams doubtful without adaptation, not proven impossible. kube-apiserver leaves CORS disabled when `--cors-allowed-origins` is empty. [Go WebAssembly](https://go.dev/wiki/WebAssembly) · [Go Wasm `os/exec`](https://go.dev/src/os/exec/lp_wasm.go) · [Go browser HTTP transport](https://go.dev/src/net/http/roundtrip_js.go) · [client-go credential plugins](https://kubernetes.io/docs/reference/access-authn-authz/authentication/) · [API server CORS flag](https://kubernetes.io/docs/reference/command-line-tools-reference/kube-apiserver/)
- **Licensing:** kubectl and K9s are Apache-2.0. Unkernel's TypeScript SDK/page is MIT, but its kernel and some shipped guest assets are GPL-2.0-or-later/only; distro packages retain their own licenses. Tabernetes is MIT. Shipping the Unkernel kernel/distro assets therefore needs a separate notice/source and package review. [kubectl license at pinned commit](https://github.com/kubernetes/kubectl/blob/247d732a1c99295b3ad334285b58a92d88f3e0d9/LICENSE) · [K9s license at pinned commit](https://github.com/derailed/k9s/blob/82c9dd5e42a75497ec12f1063294946470d6c0b3/LICENSE) · [Unkernel license notes](https://github.com/pithings/unkernel/blob/e33fa0cd7c874eda0f3d586eb58832b14ccea7b1/README.md#-license) · [Tabernetes license](https://github.com/fzakaria/tabernetes/blob/cada77f59c699a97254c080e430f5787c60bb881/LICENSE)

The upstream `fzakaria/tabernetes` project at commit [`cada77f`](https://github.com/fzakaria/tabernetes/tree/cada77f59c699a97254c080e430f5787c60bb881) is a possible **backend/demo platform**, not a browser-local API simulator: its control plane is ordinary Kubernetes/k3s and browser tabs join as worker nodes. Its README says `kubectl logs` works, while `kubectl exec`, init containers, ConfigMaps, and Secrets are not supported by its tab runtime yet. It also warns that a tab can inspect its pod memory. [Pinned Tabernetes README](https://github.com/fzakaria/tabernetes/blob/cada77f59c699a97254c080e430f5787c60bb881/README.md)

For comparison, running kubectl inside Unkernel makes API calls from a Linux guest TCP stack; that path would not depend on browser CORS if the network bridge reaches the API endpoint. The endpoint must be reachable from the guest's configured network backend; do not assume a developer's localhost or private cluster route is reachable. A browser JavaScript or Go `js/wasm` client uses browser Fetch and is subject to CORS. A same-origin API proxy can address browser CORS, but it is a proxy-connected client, not kubectl running in the browser, and it creates a separate server-side credential/security boundary.

## Two demo depths

- **Technical walkthrough:** The goal is authentic CLI syntax, independent kubeconfig contexts, API discovery, and real kubectl/K9s mutations reflected by the article's existing visualizations. That goal requires Gate B, not merely Unkernel talking to an external cluster. A remote terminal/API is a separate architecture and does not satisfy the static-site, browser-local same-state requirement. Keep the track optional. If Gate B fails, defer same-state CLI rather than fake kubectl output.
- **Prose-led overview:** Keep this track independent of the real-client experiment. The current runtime source contains fixture/action paths for changing replica counts and healthy/broken Service routing, but this research did not execute or validate them. Once the separate fixed-fixture validation provides evidence, buttons, narrative choices, and scroll checkpoints can apply those explicit modeled changes and show topology, events, and request outcomes. Label this a guided simulation and do not imply full Kubernetes conformance. Gate A or B must not block the core fixed-fixture labs.

The simulator and technical track can teach the same concept at different depths, but should not share claims: one demonstrates a bounded model; the other must demonstrate real client/server behavior. A future real backend can be an enhancement behind an optional boundary, not a prerequisite for shipping the core guided labs.

## PoC gates

## Real-kubectl investigation status (2026-12-09)

This first status is the setup-only checkpoint for #2302. It did not establish a hard
technical no-go: at that point no guest was booted and no kubectl API request was observed.
Its Gate A and Gate B status is superseded by the follow-ups below.

### Inputs and package identity

- Research branch: `research/kubectl-same-cluster-2302-luna`, HEAD
  `35e6a936850fb610517db373730cd8bdcd3970aa`; working tree was clean before
  this record. The existing track's `package.json` pins
  `@ngrok/webernetes` to exactly `0.6.1`.
- `npm pack @ngrok/webernetes@0.6.1 --json` returned version `0.6.1`,
  tarball `ngrok-webernetes-0.6.1.tgz`, 777,543 packed bytes, 3,996,473
  unpacked bytes, SHA-512 integrity
  `sha512-mcM7zRkKg6uRDNGeDQ5ISigKbiBsWqiKDWbewtwYSKi26C8qQZI2Xa07ApFbN76XVm9JechAY9dlF0FNBHFvmg==`.
- In the published package, `Cluster` exposes in-process `apply`, `informer`,
  `api`, and `close` methods. Its package exports `Cluster` and `KubeClient`;
  the inspected package does not export an HTTP API server. This means an
  HTTP-to-Cluster adapter is additional work, not evidence that one is
  impossible.
- Downloaded the official Linux arm64 kubectl v1.37.3 to an isolated `/tmp`
  directory. `sha256sum` matched the official published checksum:
  `da160b41491cc5c5e575d78bb665810fb900f70fad666d834094b24ec56d304f`.
  Size was 57,868,450 bytes (55.18 MiB as reported by curl).
- Host: Linux x86_64, Node v26.13.0, npm 11.20.0, Chromium at
  `/usr/bin/chromium`. The official artifact is aarch64 ELF and cannot run
  directly on this host.
- The Unkernel upstream checkout inspected was commit
  `0de96fdaf0eb216e63bee9013f7e59dd2b897eb8`. Its README documents an
  embedded base shell, in-memory host mounts, worker mode, and networking
  disabled by default. The checkout is source, not a prebuilt local SDK: its
  `setup.sh` requires Zig and builds the kernel bundle; `zig` is absent here.
  `npm view unkernel@0.3.0` returned E404, so the documented version is not
  available from npm for a quick browser bundle.

### Gate findings

| Requirement | Evidence and result |
| --- | --- |
| Actual binary execution | Not run. The checksum-verified binary was downloaded, but this x86_64 host cannot execute aarch64 ELF and the browser guest could not be started without the Unkernel build prerequisite. No kubectl output is claimed. |
| Discovery and list/watch | Not run. No browser API endpoint or kubectl request was live. |
| Local-only transport | Not run. Unkernel documents custom network backends and offline default, but no guest-to-bridge backend was implemented. Wisp was not used. |
| Offline loading | Not measured. No page was built, so transfer size, boot time, and browser requests are unknown. The binary and Webernetes package were fetched by the host for experiment setup, outside any guest. |
| Bounded teardown | Not measured. No guest or bridge resources were created. |

This is an environment/setup blocker, not a reproducible Gate B failure and not
a hard no-go. To distinguish a hard no-go from remaining implementation work,
the next run must first supply a browser-buildable Unkernel kernel/runtime (or
complete its documented Zig toolchain build), then boot the checksum-pinned
binary offline through an in-memory mount and record its output and teardown.
Only after that baseline should a no-egress, worker-local transport be tried
against an HTTP adapter that calls the same `Cluster.apply`/watch state used by
the page. A hard no-go would need a reproduced limitation or failed acceptance
case after that implementation path is available; lack of an installed build
prerequisite alone does not establish one.

### Follow-up: Gate A proved; Gate B remains open (2026-12-09)

This follow-up supersedes the setup-only result above for Gate A. It does not
claim that discovery, list/watch, or same-state bridge behavior passed. All
build inputs and browser harness files stayed under `/tmp/kubectl-2302`; no
product code or user-facing lab implementation was changed.

#### Pinned inputs and build

- Built the Unkernel source at `0de96fdaf0eb216e63bee9013f7e59dd2b897eb8`.
  Its release workflow pins Zig `0.16.0`, Linux kernel base
  `5c986616994475d0e5f56f22dfddd2fadcd2c07b`, LLVM `llvmorg-22.1.8`
  (`ca7933e47d3a3451d81e72ac174dcb5aa28b59d1`), and Binaryen `133`.
- Downloaded the x86_64 Zig 0.16.0 tarball to `/tmp` without installing it
  system-wide. SHA-256:
  `70e49664a74374b48b51e6f3fdfbf437f6395d42509050588bd49abe52ba3d00`.
- Extracted temporary host prerequisites (LLD 23.1.5, Ninja 1.13.2, BC
  1.08.2) under `/tmp/kubectl-2302/host-tools`. Their package archive hashes
  were respectively `48f8e5b8c14b30bfb8a22a67303b1fa4204535f0793a386432a57227d3d2ecb2`,
  `19e12c1a169d27e427c3fa678ed3573825ac2a1043c6d47dd96e76ec3d34236c`, and
  `b9e5f0d61a674c9be1a0608f3fcab766d989d9a002c37e55a74ccfc8e87027ab`.
- `setup.sh --check` passed with those temporary tools. The first documented
  Alpine CDN URL for pinned BusyBox returned HTTP 404. The same source-pinned
  APK from `mirrors.edge.kernel.org` matched expected SHA-256
  `965777e06b94bf11981d5f4ecdfcd577879f4b0dda544294d1dd3f72b217bc75`.
- The one kernel build step run was `kernel/build.sh kernel` with
  `JOBS=8 KW_SMP=0` (single-CPU kernel), `ZIG` pointing to the temporary
  Zig, and temporary LLD/Ninja/BC on `PATH`. It completed LLD's 1,929 build
  steps, applied the pinned Linux patches, compiled the UP kernel, and lowered
  it with Binaryen 133. The outputs were `vmlinux` (SHA-256
  `978bd4d8ea5007d5e499a63e753a881db54c8b66721630769120d17cdb8738ae`)
  and `vmlinux32.wasm` (SHA-256
  `98e7376c686bab8d980539044931e8f80033ce020c10a40aed9a1030e7169d22`).
  The LLD binary SHA-256 was
  `114cb992331da29932eb5d1a78ac1e3d44a737b14ef522811a2f71b417769049`.

  ```sh
  PATH=/tmp/kubectl-2302/host-tools/usr/bin:$PATH \
  LD_LIBRARY_PATH=/tmp/kubectl-2302/host-tools/usr/lib:/usr/lib \
  ZIG=/tmp/kubectl-2302/zig-x86_64-linux-0.16.0/zig \
  JOBS=8 KW_SMP=0 \
  ./kernel/build.sh kernel
  ```

- Built only the base initramfs and UP bundle with `kernel/build.sh base`,
  `KW_SMP=0`, `KW_VK=0`, `KW_VA=0`, and `KW_RELEASE=1`; no full distro or SMP
  build was run. Base id was `base-d660f53762bfdec4`; initramfs was 1,367 KiB
  (761 KiB gzipped). `unkernel.wasm` was 10,846,364 bytes (reported upstream
  build output: 10.3 MiB, kernel 9.0 MiB plus initramfs 1.3 MiB), SHA-256
  `18c9b33b836fc3fcb7debda6dabbe5dba75691904fd607ca7378248b4b044c12`.
  Peak host RAM and per-step wall time were not captured, so this record does
  not claim those resource measurements. The sole long build was allowed to
  finish; no second kernel build was started.

  ```sh
  PATH=/tmp/kubectl-2302/host-tools/usr/bin:$PATH \
  LD_LIBRARY_PATH=/tmp/kubectl-2302/host-tools/usr/lib:/usr/lib \
  ZIG=/tmp/kubectl-2302/zig-x86_64-linux-0.16.0/zig \
  KW_SMP=0 KW_VK=0 KW_VA=0 KW_RELEASE=1 \
  ./kernel/build.sh base
  ```

- The official kubectl v1.37.3 Linux arm64 artifact was unchanged and
  checksum-verified at SHA-256
  `da160b41491cc5c5e575d78bb665810fb900f70fad666d834094b24ec56d304f`
  (57,868,450 bytes). Browser was headless Chrome `158.0.8127.107` on Linux
  x86_64. npm package `@ngrok/webernetes` remains pinned to exactly `0.6.1`;
  no API bridge was implemented in this run.

#### Browser result

An isolated Vite harness loaded the local kubectl and bundle, mounted the
binary from Unkernel `MemoryFs` at `/mnt/host`, and ran the exact command
`/mnt/host/kubectl version --client --output=yaml` in a worker guest with
`memoryMiB: 1024` and no network backend configured. It exited 0 and reported
`gitVersion: v1.37.3`, `platform: linux/arm64`, commit
`f81a9c5f95912fd97b7c8aa4966301aeae84a253`, and Go `1.26.11`. This is actual
execution of the unmodified, verified official binary inside the Linux guest.

The guest's `/proc/net/dev` listed only `lo`. Chromium had external DNS blocked
with `MAP * ~NOTFOUND` (localhost and 127.0.0.1 excluded), and CDP recorded 97
requests, all to `127.0.0.1:4174`; external request count was zero. The local
assets included the 57,868,450-byte kubectl and 10,846,364-byte bundle. This
demonstrates offline loading for this harness run, not deployment caching or
all-browser support. Guest uptime through the probes was 3,503.3 ms; stopping
the VM completed in 1.3 ms with `{kind: stopped, code: 0}`. Total measured page
experiment time was 3,832.4 ms.

Three bounded API probes targeted `http://127.0.0.1:8080` from inside the
guest: `get --raw=/api`, `get pods`, and `get pods --watch`, each with a 1s
request timeout. All exited 1 with `connect: connection refused`. No server
was listening, and guest loopback is not a route to the browser host. Therefore
these results do **not** demonstrate discovery, list, or watch, and do not
indicate an API compatibility failure. They confirm that a guest-to-host
transport bridge is the next prerequisite.

The inspected Unkernel `fetchRoutes` helper has a narrower contract: its
minimal local HTTP handler accepts GET/HEAD on port 80, and without an inner
network backend other ports are refused. That helper alone cannot provide the
write verbs needed for apply/delete or a complete API watch contract. This is
a limitation of that helper, not a hard no-go for a custom local transport.
The next concrete Gate B is to implement an isolated guest-visible TCP/HTTP
bridge to the **same** Webernetes 0.6.1 `Cluster` instance, then rerun API
discovery, pod list, and watch with zero external requests; only after those
pass should mutation/view reflection be attempted. Until such a bridge exists,
Gate B remains unproven and this is not a hard no-go. Keep it optional and
non-blocking for #2270/#2301.

### Follow-up: browser-local route reaches the same Cluster (2026-12-09)

This bounded follow-up proves browser-local transport plus official kubectl API discovery, Pod list output, and initial watch events. It does not prove broad Kubernetes API compatibility or any mutation flow. The PoC source is in `tools/kubernetes-labs/research/kubectl-api-bridge-poc/`; its dependencies and exact launch commands are in that directory's README.

#### Setup and hashes

- Research worktree: `/home/waylon/.t3/worktrees/markata/research-kubectl-same-c-2346d98db89c472e`, branch `research/kubectl-same-cluster-2302-luna`; input HEAD before this follow-up was `b9e8aa4cafef379a14bf9f990879276352f2fd78`.
- Official kubectl v1.37.3 Linux/arm64: 57,868,450 bytes, SHA-256 `da160b41491cc5c5e575d78bb665810fb900f70fad666d834094b24ec56d304f` (same checksum as Gate A).
- Unkernel UP bundle: 10,846,364 bytes, SHA-256 `18c9b33b836fc3fcb7debda6dabbe5dba75691904fd607ca7378248b4b044c12` (same as Gate A).
- Webernetes is the previously pinned 0.6.1 package: SHA-512 integrity `sha512-mcM7zRkKg6uRDNGeDQ5ISigKbiBsWqiKDWbewtwYSKi26C8qQZI2Xa07ApFbN76XVm9JechAY9dlF0FNBHFvmg==`.
- Browser: headless Chrome `158.0.8127.107`, Linux x86_64; kubectl reports `linux/arm64` from inside the Linux/WASM guest.

#### Local bridge shape and commands

The harness creates one `Cluster({seed: 42, nodes: 1})`, registers the local HTTP fixture image, applies its Deployment and Service fixture, and reads its Pod view using `cluster.api.corev1.listNamespacedPod`. It then creates an Unkernel `NetStack` with `fetchRoutes(undefined, {"kube.local": handler})`: there is no inner backend, no host-loopback routing, and only the literal `kube.local` DNS route. The route handler runs beside the Cluster in one browser worker and directly calls that same `cluster.api` / `cluster.informer` state. The guest kubeconfig selects the explicit `webernetes-local` context at `http://kube.local`.

From the research worktree, the exact launch commands were:

```sh
node /tmp/kubectl-2302/harness/node_modules/vite/bin/vite.js \
  --config tools/kubernetes-labs/research/kubectl-api-bridge-poc/vite.config.mjs
node /tmp/kubectl-2302/run-api-bridge.mjs
```

The guest ran these official binary commands through that context:

```sh
kubectl --kubeconfig=/mnt/host/kubeconfig --context=webernetes-local --request-timeout=5s get --raw=/api
kubectl --kubeconfig=/mnt/host/kubeconfig --context=webernetes-local --request-timeout=5s get pods
kubectl --kubeconfig=/mnt/host/kubeconfig --context=webernetes-local --request-timeout=5s get pods --watch --request-timeout=2s
```

The first observation exposed a response-shape gap: Webernetes' generated Pod-list response omits top-level `kind` and `apiVersion`, so official kubectl rejected it with `Object 'Kind' is missing`. The local adapter then added `kind: PodList` and `apiVersion: v1` to list responses and reran the same commands.

#### Observed output and network evidence

The normalized run returned `ok: true`, Cluster id `w8s-cluster-1`, and these kubectl results:

```text
get --raw=/api (exit 0):
{"kind":"APIVersions","versions":["v1"],"serverAddressByClientCIDRs":[]}

get pods (exit 0):
NAME                  AGE
web-fb6d9c44f-81czt   2s
web-fb6d9c44f-cmywe   2s

get pods --watch (exit 0, bounded by --request-timeout=2s):
NAME                  AGE
web-fb6d9c44f-81czt   2s
web-fb6d9c44f-cmywe   2s
web-fb6d9c44f-81czt   2s
web-fb6d9c44f-cmywe   2s
```

The same Cluster API list recorded `web-fb6d9c44f-81czt` and `web-fb6d9c44f-cmywe`. The route log showed actual discovery/list calls and a watch request: `/api`, `/apis`, `/api/v1`, `/api/v1/namespaces/default/pods?limit=500&timeout=5s`, then `/api/v1/namespaces/default/pods?resourceVersion=109&timeout=2s&watch=true`. The informer stream delivered two `ADDED` objects for those same names, which kubectl printed after the initial list. This establishes initial list/watch framing for this single Pod collection; no post-start change event was generated.

Chromium CDP observed 6 page requests, all to `127.0.0.1:4174` for the local harness assets, and zero external requests. Chromium's resolver was configured `MAP * ~NOTFOUND, EXCLUDE localhost, EXCLUDE 127.0.0.1`. The guest's `/proc/net/dev` showed `lo` and `eth0`; its route backend had only `kube.local`, and the NetStack had no inner backend. NetStack recorded 3 TCP connections and 6 DNS queries. The guest ran for about 4.61 seconds; harness elapsed time was about 4.90 seconds.

The PoC now includes `browser.test.mjs`, a repeatable headless Chromium/CDP
integration check. It verifies the official kubectl and Unkernel bundle sizes
and SHA-256 values before launch; asserts discovery, successful Pod list and
watch commands, same-Cluster Pod-name equality, initial `ADDED` events, and no
off-origin browser requests; and records guest uptime, configured memory, and
informer/VM/Cluster teardown times. Each cleanup operation has a 2 second
budget. The test output also reports the local asset hashes and request count.
This test instrumentation was added after the recorded successful run. The
temporary `/tmp/kubectl-2302` build, package, and browser inputs are absent in
the checkout at the time of that commit, so the new test could not be rerun
then. The next follow-up below recreates the inputs and runs this test.

#### Limits and next step

This is a successful narrow Gate B proof for actual kubectl discovery, Pod list output, and the initial Pod watch event stream against the same Cluster state in the browser worker. It is not an API server: discovery and OpenAPI are minimal, only a few read-only GET paths are implemented, and dynamic updates, watch reconnection/cancellation, resource-version correctness, auth/TLS, other resources, and mutation reflection remain unproved. No mutation was attempted; arbitrary/public lab mutations remain gated by #2279. The next bounded step is mutation/view reflection after the separate #2279 gate permits that work; do not infer it from the initial watch events.

### Follow-up: pinned reconstruction and browser test rerun (2026-12-10)

The preparation script and harness lockfile in
`tools/kubernetes-labs/research/kubectl-api-bridge-poc/` now recreate the
inputs under `/tmp/kubectl-2302`; the browser runner starts and stops Vite and
headless Chromium. `prepare-inputs.sh` checks artifact hashes and uses `npm
ci` from the committed 52-package lockfile (SHA-256
`94544e9d47c9ec6b48bd8da10ee3ae736d45b7d23f61b326c9f8c19441b3bfea`). The
installed top-level browser packages were Vite 8.3.8, events 3.3.0, and
buffer 6.0.3.

Pinned build inputs for this reconstruction:

- Unkernel source commit `0de96fdaf0eb216e63bee9013f7e59dd2b897eb8`; kernel
  base `5c986616994475d0e5f56f22dfddd2fadcd2c07b`; LLVM source
  `llvmorg-22.1.8`, commit
  `ca7933e47d3a3451d81e72ac174dcb5aa28b59d1`; Binaryen 133.
- Zig 0.16.0 x86_64 tarball SHA-256
  `70e49664a74374b48b51e6f3fdfbf437f6395d42509050588bd49abe52ba3d00`.
- Temporary host tool package archives: LLD 23.1.5 SHA-256
  `48f8e5b8c14b30bfb8a22a67303b1fa4204535f0793a386432a57227d3d2ecb2`,
  Ninja 1.13.2 SHA-256
  `9a729f9bfb39b5b662630bf0a3712d97daee6ee62ce37b0011056a637ce51aba`, and
  BC 1.08.2 SHA-256
  `b9e5f0d61a674c9be1a0608f3fcab766d989d9a002c37e55a74ccfc8e87027ab`.
  The Ninja archive hash differs from the earlier downloaded 1.13.2 package;
  the currently pinned archive reports package version `1.13.2-1` in `.PKGINFO`.
- The host Clang used for this reconstruction was 23.1.5, binary SHA-256
  `ff89ab5fa1c49c203cd4eb4fd61acab7672fd34cd8d33762542c1e1218b4f298`.
  The earlier run did not record this host compiler hash.
- Pinned BusyBox APK SHA-256
  `965777e06b94bf11981d5f4ecdfcd577879f4b0dda544294d1dd3f72b217bc75`;
  kubectl v1.37.3 remains SHA-256
  `da160b41491cc5c5e575d78bb665810fb900f70fad666d834094b24ec56d304f`;
  Webernetes 0.6.1 tarball retains the SHA-512 integrity recorded above.

The preparation script completed its single-CPU `kernel/build.sh kernel`
step in 1,329 seconds and `kernel/build.sh base` in 4 seconds. It built no
SMP kernel or distro image. This run produced `vmlinux` SHA-256
`b19178c6e27360507f1150c2e73e5e853ad055c01040002a53be4eceaac8ef5f`,
`vmlinux32.wasm` SHA-256
`35443b38dc4a7dbf99ab298c774be326b726d2f944b7a7bf766adb3ccf743f61`,
and an 10,846,364-byte bundle SHA-256
`bb349514daa91fd08ab878e4af8684331ee417fe202514269d04436b43cfae46`.
The first run's bundle hash was `18c9b33b836fc3fcb7debda6dabbe5dba75691904fd607ca7378248b4b044c12` despite matching source pins and size. The cause of the byte difference is not isolated; that earlier run did not capture the host compiler hash. The current script pins the Clang binary and expected bundle digest, and stops if they do not match. Peak host RAM is not measured.

The committed browser test passed against this reconstruction in headless
Chrome 158.0.8127.107. CDP recorded six browser requests, all to loopback, and
zero external requests. The guest had `lo` and `eth0`; its network counters
were 3 TCP opens, 0 UDP opens, and 6 DNS queries, with no inner network
backend and only the `kube.local` route. The verified local assets were
kubectl (57,868,450 bytes, SHA-256 above) and the 10,846,364-byte Unkernel
bundle above. The guest was configured for 1,024 MiB, ran for 4,802.9 ms, and
the harness completed in 5,098.4 ms.

The test observed API discovery (`/api`, `/apis`, `/api/v1`), the Pod list,
and the watch query with `watch=true`. `kubectl get --raw=/api`, `kubectl get
pods`, and bounded `kubectl get pods --watch` all exited 0. The initial watch
delivered two `ADDED` events matching the two Pod names returned by the
Cluster API list. Teardown measured 0.3 ms for informer stop, 1.3 ms for VM
stop, and 3.1 ms for Cluster close; all reported no cleanup errors and stayed
below the 2 second per-operation limit. No post-start watch update, mutation,
article-view reflection, or K9s operation was tested.

### Follow-up: post-start watch event and cancellation (2026-12-11)

On branch `research/kubectl-watch-updates-2302-luna` from the pinned research
commit, I extended the README contract and browser harness, then ran the
documented browser test with the checksummed official binary and rebuilt
Unkernel bundle. This run used headless Chrome `158.0.8127.107` and the same
Webernetes 0.6.1 Cluster, `w8s-cluster-1`.

The initial Pod list contained `web-fb6d9c44f-825kf` and
`web-fb6d9c44f-zlyc7`. The watch opened at guest-relative 3497.8 ms. At
3750.1 ms the harness called `cluster.apply` to add `default/watch-proof`;
the watch observed an `ADDED` event at 3750.5 ms. Its identity was
`v1/Pod default/watch-proof`, UID `xtvsvjvw5n03uso4txampo`. The later official
`kubectl get pods` list contained that same object with the same UID, alongside
the original Pods. The official kubectl watch output included `watch-proof`;
the stream also emitted subsequent `MODIFIED` events for the new Pod while
the watch remained open. This proves a post-start add event and same-Cluster
identity match for this Pod collection.

To bound cancellation, the test sent SIGTERM to the official kubectl watch
process after one second, then closed the local guest `NetStack`. The bridge
observed the resulting request abort and stopped the informer before VM
shutdown. This specifically proves cleanup when the local bridge closes; it
does not show that kubectl process termination alone closes the local request.
Measured cleanup was: bridge close 0.3 ms, watch/informer cancellation 0.0 ms,
VM stop 0.6 ms, and Cluster close 2.1 ms. There were no cleanup errors. Guest
uptime was 3657.0 ms; total harness time was 3955.9 ms. Guest memory remained
configured at 1,024 MiB (not measured peak memory).

The verified assets remained kubectl v1.37.3 Linux/arm64 (57,868,450 bytes,
SHA-256 `da160b41491cc5c5e575d78bb665810fb900f70fad666d834094b24ec56d304f`)
and Unkernel bundle (10,846,364 bytes, SHA-256
`bb349514daa91fd08ab878e4af8684331ee417fe202514269d04436b43cfae46`). CDP
observed 6 browser requests and 0 external requests. The guest had `lo` and
`eth0`; NetStack recorded 4 TCP opens, 0 UDP opens, and 8 DNS queries, with no
inner network backend and only the `kube.local` route. The observed API calls
included discovery, three Pod list/bootstrap calls, and one watch request.

The test stimulus is a harness-side `cluster.apply` Pod add, not a kubectl
mutation. No delete event, scale event, resource-version/reconnect behavior,
article-view reflection, auth/TLS, other resource paths, K9s, or general
Kubernetes compatibility is established. Mutations remain gated by #2279.

### Gate A: client and transport baseline

1. Start Unkernel in a worker-backed browser terminal. Use a separate disposable Kubernetes API with a short-lived, namespace-scoped credential; test DNS/TCP/TLS and the pinned official arm64 kubectl. No cluster-admin kubeconfig, long-lived token, or published real-cluster credentials.
2. Verify kubectl `version`, discovery, get/apply/delete and K9s list/watch against that disposable API. This only tests client binaries, terminal behavior, and transport. It is not evidence for the same-state browser-local goal and cannot complete #2271.

### Gate B: required same-state browser-local bridge

1. Route actual kubectl and K9s requests to a browser-local API bridge backed by the **same Webernetes cluster instance/state** consumed by article visualizations. No remote API, server-side backend, or network fallback. Define separate named kubeconfig contexts (for example, `transport-baseline` and `webernetes-local`) and use explicit `--context` values so tests cannot silently cross clusters.
2. Document and test the bridge contract: API group/version/resource-path translation; `/api`, `/apis`, version and OpenAPI discovery needed by kubectl/K9s; supported verbs and query parameters; get/list and patch/apply/delete translation to the existing cluster; and how resource versions, watch events/framing, reconnect, cancellation, errors, and stream backpressure map to that engine. Identify unsupported APIs and auth/TLS behavior. Test only commands whose semantics are implemented; do not imply broad API compatibility.
3. Acceptance: discovery and list/watch work; kubectl get/apply/delete mutations change the shared Webernetes state and appear in existing article views; K9s lists resources and reflects concurrent view/CLI updates. Prove local fixture behavior still works, the bridge is isolated to the selected context/cluster, and there is no backend, remote API, or real-network escape. For Gate B, disable the guest internet backend after assets are loaded and instrument browser requests; successful CLI/view traffic must stay on the local bridge with zero external requests. If the bridge cannot satisfy these same-state checks, record **no-go for same-state kubectl/K9s**. Gate A passing does not change this decision or close #2271.

### Gate C: separate cross-cutting public-release hardening (#2279)

Issue [#2279](https://github.com/WaylonWalker/markata/issues/2279) is a broader release gate for author-configurable labs, separate from both this optional CLI experiment and fixed-fixture runtime validation in #2264. It covers fail-closed simulation networking (including unknown/external targets, redirects, and malformed URLs without a global fetch monkeypatch), manifest/action validation, secret-bearing data, resource budgets, cancellation/teardown, and browser evidence of no external requests. Do not treat Gate B's fixed bridge test as satisfying all of #2279; public author-configurable labs remain gated on #2279.

### Measurements and lifecycle

- Measure total browser transfer and unpacked bytes for kernel, distro, kubectl, K9s, and bridge assets; cold boot, first discovery/get, first reflected view update, watch-update latency, memory, and teardown/reset behavior by supported browser. Separate upstream size/startup claims from these measurements.
- Pin binaries and verify checksums. Review redistribution obligations for kubectl/K9s Apache-2.0, Unkernel SDK MIT plus GPL kernel/guest assets, distro package licenses, and any bridge/runtime dependencies before shipping. Keep assets lazy and page-scoped; do not add engine requests to normal or recorded-only pages.
- No credentials or real-cluster connection in published labs. Clear guest storage, cap resource/time budgets, and surface cancellation/errors.
