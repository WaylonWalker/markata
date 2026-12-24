---
title: "A fixed selector lab from a local manifest"
description: "Build-time YAML resolution produces the same simulated selector fixture."
date: 2026-12-11
published: true
slug: local-source
tags: [kubernetes]
---

This cluster loads its two fixed resource documents from
`manifests/selector.yaml`, relative to this article. Markata validates the
file during the build. The reader receives only the admitted fixture ID,
not the file or a URL to fetch it.

```k8s-cluster
name: local
source:
  path: manifests/selector.yaml
```

```k8s-view
cluster: local
title: Fixed selector fixture from local YAML
```

Start the simulated cluster and send a request. The Service selects `app: web`;
the fixed fixture should report ready endpoints and HTTP 200.

```k8s-action
cluster: local
operation: request
```

This is a fixed simulation, not a real Kubernetes cluster or general manifest
import. After manifest-only edits, use a clean build; source watch/editor
dependencies are not part of this slice.
