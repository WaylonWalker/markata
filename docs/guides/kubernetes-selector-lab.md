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

Open `http://localhost:8235/selector/`. Start the rollout cluster and send a
request. The Service selects `app: missing`, has zero endpoints, and returns
`ECONNREFUSED`. Start the control cluster, then repair the rollout selector.
Send another rollout request. Both rollout views now show two endpoints and HTTP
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
the paragraphs that explain them. Each view includes a start button.

````markdown
```k8s-view
cluster: rollout
title: Rollout Service
```

Send a request to the Service.

```k8s-action
cluster: rollout
operation: request
```

Change the Service selector to match the Pods.

```k8s-action
cluster: rollout
operation: repair-selector
```

```k8s-view
cluster: rollout
title: Recheck the same Service
```

```k8s-cluster
name: rollout
fixture: selector-mismatch
```
````

| Fence | Accepted fields |
| --- | --- |
| `k8s-cluster` | `name` and `fixture`. Use `selector-match` or `selector-mismatch`. |
| `k8s-view` | `cluster` and optional plain-text `title`. |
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

A fence error includes the article path and fence number. Correct the reference
or definition there and rebuild. The browser loads the local engine on the
first start. Scrolling between views preserves the cluster and the last request.
The article's prose and initial configuration remain readable with JavaScript off.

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
