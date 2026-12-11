# Bounded kubectl-to-Webernetes browser PoC

This PoC tests one narrow Gate B path: the checksum-pinned official Linux/arm64
kubectl binary runs in Unkernel, while a custom local-only `NetStack` route in
the same browser worker answers discovery and Pod list/watch requests by
calling the same in-memory Webernetes `Cluster` used by the harness view. It
does not implement a Kubernetes API server or general resource compatibility.

## Prepare pinned inputs

From the research worktree, run:

```sh
bash tools/kubernetes-labs/research/kubectl-api-bridge-poc/prepare-inputs.sh
```

The script prepares everything under `/tmp/kubectl-2302` without system-wide
installs. It checks out Unkernel commit
`0de96fdaf0eb216e63bee9013f7e59dd2b897eb8`, downloads checksum-verified Zig
0.16.0, official kubectl v1.37.3, pinned LLD/Ninja/BC packages, the
source-pinned BusyBox package, and Webernetes 0.6.1. It builds only the UP
kernel and base bundle, not SMP or full distro images. It installs browser
dependencies with `npm ci` from this directory's committed lockfile. Build
logs and whole-second wall times are kept under `/tmp/kubectl-2302`; peak host
memory is not measured by this script.

The test checks kubectl's exact size and SHA-256
(`57,868,450` bytes,
`da160b41491cc5c5e575d78bb665810fb900f70fad666d834094b24ec56d304f`) and the
Unkernel bundle's exact size and SHA-256 (`10,846,364` bytes,
`bb349514daa91fd08ab878e4af8684331ee417fe202514269d04436b43cfae46`) before
starting the guest. `package-lock.json` pins transitive harness package
versions and registry integrity fields. The preparation script verifies its
SHA-256 and prints installed top-level versions.

## Post-start watch proof contract

The browser test starts a watch after the initial Pod list. While kubectl keeps
that watch open, the harness adds one named Pod through the same in-memory
Webernetes `Cluster` with `cluster.apply`. The test must observe a post-start
`ADDED` watch event for that Pod, then make a second Pod list request and match
the event object's Kubernetes identity (API version, kind, namespace, name,
and UID when present) to the listed object. The harness-side `cluster.apply`
is a fixture stimulus; this does not test kubectl mutation commands.

After the post-start event, the test sends SIGTERM to the official kubectl
watch process, then closes the guest `NetStack` to force the open local
request to abort. The bridge must observe that request abort and stop its
informer before VM teardown. The test reports bounded bridge-close,
watch-cancel, VM-stop, and Cluster-close durations. Each cleanup step has a
2-second limit. Browser CDP must still show zero off-origin requests.
The test fails if the watch does not receive the post-start event, cancellation
is not observed, the subsequent list does not contain the same resource, or
cleanup exceeds its limit.

The detailed upstream pins and earlier measured run are in
[`wasm-cli-research.md`](../../wasm-cli-research.md).

## Run the browser test

```sh
bash tools/kubernetes-labs/research/kubectl-api-bridge-poc/run-browser-test.sh
```

The runner starts Vite, launches headless Chromium with external DNS mapped to
`NOTFOUND` except loopback, captures browser requests through CDP, then stops
Vite. It asserts API discovery, successful Pod list and initial watch events,
Pod names matching the same Cluster's list, zero off-origin requests, guest
network devices, configured memory, bounded guest uptime, and teardown times.
It reports hashes, request count, uptime, memory setting, and cleanup timings
as JSON. It removes the temporary Chromium profile when it exits. Watch
cancellation/informer stop, bridge close, VM stop, and Cluster cleanup each
have a 2-second timeout. The configured guest
memory is 1 GiB; this is a cap/configuration, not peak resident-memory data.

## Scope

The adapter handles only `/api`, `/apis`, `/api/v1`, `/version`, `/openapi/v2`,
and namespaced Pod GET/list/watch requests. Discovery and OpenAPI responses
are minimal. Watch framing is newline-delimited JSON. The test stimulates one
post-start Pod add directly through the same Cluster and checks cancellation
and teardown. It does not establish reconnect or resource-version correctness,
kubectl mutation support, auth, TLS, or other resource paths.
