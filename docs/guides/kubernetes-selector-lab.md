---
title: "Build a local Kubernetes selector lab"
description: "Place a simulated Service and its repair controls at different points in a Markata article."
date: 2026-12-08
published: true
slug: docs/guides/kubernetes-selector-lab
tags: [documentation, kubernetes, markdown]
---

## Try the selector article

In the source checkout, build this branch and serve the example site.

```sh
go build -o /tmp/markata-lab ./cmd/markata-go
cd tools/kubernetes-labs/article
/tmp/markata-lab serve --port 8235
```

Open `http://localhost:8235/selector/`. Start the target cluster and send a
request. The Service selects `app: missing`, has zero endpoints, and returns
`ECONNREFUSED`. Start the control cluster, then repair the target selector.
Send another target request. Both target views now show two endpoints and HTTP
200. The control stays at zero. Reload the page to start over.

The experiment uses two fixed Webernetes fixtures. Public author-configurable
labs remain blocked on network isolation and manifest and resource validation.
[Release gate #2279](https://github.com/WaylonWalker/markata/issues/2279)

## Place controls in Markdown

Enable the experimental hook in the local site's configuration.

```toml
[markata-go]
hooks = ["default", "experimental_kubernetes_labs"]
```

Place a view where readers first encounter the Service. Put its actions beside
the paragraphs that explain them. Each view includes a start button. Every
cluster used by an action needs at least one view so readers can start it. A
cluster definition that no view or action uses is a build error. Definitions
can appear after their references.

````markdown
```k8s-view
cluster: target
title: Target Service
```

Send a request to the Service.

```k8s-action
cluster: target
operation: request
```

Change the Service selector to match the Pods.

```k8s-action
cluster: target
operation: repair-selector
```

```k8s-view
cluster: target
title: Recheck the same Service
```

```k8s-cluster
name: target
fixture: selector-mismatch
```
````

| Fence | Accepted fields |
| --- | --- |
| `k8s-cluster` | `name` and `fixture`. Use `selector-match` or `selector-mismatch`. |
| `k8s-view` | `cluster` and optional plain-text `title`. Shows the latest request state and last successful request. |
| `k8s-action` | `cluster` and `operation`. Use `request` or `repair-selector`. |

Define up to two clusters per article. Start each name with a lowercase letter.
Use up to 32 lowercase ASCII letters, digits and hyphens. A definition can
appear after its views. Each name needs exactly one definition in the article.

For inline YAML, omit `fixture` and add two YAML documents to the definition.
Use the fixed Deployment and Service from the selector article, in that order.
The renderer compares their decoded content with the adapter fixtures.
It rejects other fields, images, ports and resource types. The simulator receives
only a fixture ID. Markata’s copy and source formats can include the original Markdown.
Keep credentials out of article source.

## Resolve local or pinned Git sources at build time

A cluster can point to one local YAML file or to a directory containing YAML
files. Paths are relative to the Markdown file. Directory files are sorted by
their relative path before parsing.

```yaml
name: rollout
source:
  path: manifests/
```

For a Git source, use a public GitHub HTTPS repository and a full immutable
commit ID:

```yaml
name: rollout
source:
  repository: https://github.com/example/kubernetes-lab-fixtures.git
  commit: 0123456789abcdef0123456789abcdef01234567
  subdirectory: selector
```

The selected files must still decode to exactly one of the two fixed selector
fixtures. Branch names, tags, credentials in repository URLs, Secret resources,
and general manifests are rejected. Source resolution happens during the
build. The generated page contains only the fixture ID and makes no source
request at reader runtime. The compressed and expanded Git archive are each
limited to 1 MiB, and Git resolution is limited to 30 seconds. Missing files
or pins fail the build with the article path and fence number; diagnostics do
not include source contents or Git output.

The private `.markata-cache/kubernetes-labs` cache stores only the validated
fixture ID and content digest. It can reuse an unchanged pinned Git source
offline. It does not store raw Git
repository contents or credentials. Keep the public author-configurable lab
release blocked until the [#2279 isolation and validation gate](https://github.com/WaylonWalker/markata/issues/2279) is complete.

A fence error includes the article path and fence number. Correct the reference
or definition there and rebuild. The browser loads the local engine on the
first start. A request shows pending and error states separately from the last
successful request. Scrolling between views preserves the cluster and its
state. Reload the article to reset its clusters; an in-article reset control is
not part of this slice. The article's prose and initial configuration remain
readable with JavaScript off.

The initial templates use root-relative `/assets/kubernetes-lab/` URLs. This
integration supports the default post template at a site served from its origin
root. Custom theme templates and deployments under a URL subpath are not
verified or supported.

## Readiness probe fixture for adapter development

The readiness fixture is available in the repository adapter. The article
fences listed in this guide still select the two selector fixtures.

```js
import { openLab } from "./tools/kubernetes-labs/runtime.mjs";

const lab = openLab({ readinessProbe: true });
try {
  await lab.setProbeFailed(false);
  console.log((await lab.request()).status); // 200
  await lab.setProbeFailed(true);
  console.log((await lab.request()).code); // ECONNREFUSED
  await lab.setProbeFailed(false);
  console.log((await lab.request()).status); // 200
} finally {
  await lab.close();
}
```

The built-in HTTP server returns 503 on the probe path during failure.
Webernetes marks the Pod and its Service endpoint unready. The Pod stays
Running with the same UID and restart count. Open a new lab after teardown
to reset the fixture to its healthy state. This fixture covers readiness
in the simulation. It uses a fixed simulated image and workload.

Use `snapshot()` to read Pod identity and readiness. Use `state()` to read
`endpointCount`, `probeResponseStatus`, and `lastRequest`. The probe status
is a fixture setting. The request result records the latest completed
NodePort request. Compare Pod UIDs across transitions within each cluster.
Use distinct seeds if you explicitly set seeds for independent clusters.
