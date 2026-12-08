# Kubernetes labs runtime spike (#2264)

This is an isolated maintainer experiment, not a Markata Markdown feature yet.
See [the proposed spec](../../spec/spec/KUBERNETES_LABS.md).

From this directory, with Node/npm installed:

```sh
npm install
npm run check
npm test
npm run build
python3 -m http.server 8000
```

Open http://localhost:8000/ and start both clusters. Wait for the two ready pods
per cluster. Send a request; verify a 200 on the healthy side and failure on
the broken selector side. Scale to three, close/reset, restart. Repeat with
network disabled after initial local page load. Capture browser logs and size.

No external browser scripts are loaded by the fixture. The package is pinned
to 0.6.1; the dependency lockfile and upstream LICENSE/NOTICE redistribution
audit must be added after installation before shipping. Generated dist is not
a committed renderer asset yet. The spike uses the existing repo's esbuild
version. Do not present this as a released feature or claim real Kubernetes
conformance. The package registry was unreachable when the draft was authored;
the engine, bundler, and tests remain unverified until run.
