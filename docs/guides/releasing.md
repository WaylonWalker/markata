---
title: "Releasing Markata and rolling out every site"
description: "Maintainer release gates, PyPI publication, GitOps pins, canaries and verified site builds."
date: 2026-10-20
published: true
tags: [release, operations, deployment]
---

End-to-end **maintainer release and site rollout runbook** covering source freezing, release artifact verification, automatic PyPI publication, immutable Argo CD deploys, and rollback closeout.

!!! abstract "What you'll do & what you get"
    Use this runbook to ship a verified Markata release from tested `main` SHA through GitHub Release, PyPI wheels, GitOps pins, live site verification, and rollback procedures.

## Jump to a Section

::: md-table

| Phase | Topics covered | Jump to |
|---|---|---|
| 1–3: Build & Publish | Runbook criteria, freezing a tested revision, verifying artifacts, PyPI publication | [Release and deployment runbook](#release-and-deployment-runbook) · [1. Freeze a tested source revision](#1-freeze-a-tested-source-revision) · [2. Verify artifacts and document the release](#2-verify-artifacts-and-document-the-release) · [3. Verify automatic PyPI publication](#3-verify-automatic-pypi-publication) |
| 4–5: Deploy & Closeout | Deploying an immutable release via Argo CD, rollback and closeout | [4. Deploy one immutable release through Argo CD](#4-deploy-one-immutable-release-through-argo-cd) · [5. Rollback and closeout](#5-rollback-and-closeout) |

:::

> **Version note:** Some command and deployment examples below intentionally use v0.14.0 as a historical reference. Use the current tested tag and immutable digests for new releases. Current PyPI Markata wheels install the Go CLI; older pinned versions are the Python implementation. See [installation](/docs/installation/).

## Release and deployment runbook

A release is complete only when **the tested tag, published artifacts, pinned workloads, completed content builds, and live sites agree**. Creating a GitHub Release or updating a container tag is not enough.

## 1. Freeze a tested source revision

- Choose the exact main-branch commit after CI passes; record the 40-character SHA and release version. Maintain Go on `0.x`; the next intended version after v0.13.0 is **v0.14.0**, not 1.0.
- Require green lint, Linux core/CLI/site integration shards, macOS and Windows tests, and the snapshot package check. No unresolved red CI jobs.
- In particular, `TestCacheDeterminism_ColdVsHot_WithFeedsAllFormats` must not depend on whether a public CDN happened to answer. If the test fails due to an intermittent download, investigate and rerun; record the diagnosis and a durable fix rather than treating a red run as pass.
- Check any open release-affecting PRs and verify the approved source contains the intended code and docs.
- Do not tag a moving `main` branch by accident: record the exact commit and compare it to the final release ref.

Local maintainer commands (Go 1.27 required):

```bash
git fetch origin --tags
git checkout main
git pull --ff-only
go test -race ./...
go vet ./...
goreleaser check
go run ./scripts/rendering-contract --check
# See the dedicated snapshot workflow and check-rc-artifacts.sh.
git rev-parse HEAD
```

Release binaries embed compressed asset archives. GoReleaser and the Docker
image run `go run ./internal/assetpack/cmd/assetpack` and then build with
`-trimpath -tags markata_packedassets`, which makes the binary about 20%
smaller with identical behavior. To build the same binary locally, run
`just build-release`. Plain `go build` and `go install` still work without the
generated `*.assetpack.zip` files. If you generate the archives and then edit
an embedded asset, rerun the packer: `go test ./internal/assetpack/...` fails
on stale archives.

After *all* checks pass, an authorized maintainer creates and pushes an **annotated** version tag:

```bash
git tag -a v0.14.0 <verified-full-commit-sha> -m "Markata v0.14.0"
git push origin v0.14.0
```

**Do not push that tag while the release CI is red.** This repository's tag-driven [Release workflow](https://github.com/WaylonWalker/markata/actions/workflows/release.yml) tests the tagged Go source, uses GoReleaser, and publishes signed binaries/checksums and SBOMs. The [Docker workflow](https://github.com/WaylonWalker/markata/actions/workflows/docker.yml) publishes tagged GHCR images including compatibility aliases.

## 2. Verify artifacts and document the release

- Check the canonical [GitHub Release](https://github.com/WaylonWalker/markata/releases), specifically that it is not draft or failed and points to the expected commit.
- Confirm `markata_0.14.0_*` and `markata-go_0.14.0_*` archives for Linux, macOS and Windows, checksums, Cosign signatures and SBOMs. Validate one installed binary of each name.
- Confirm `ghcr.io/waylonwalker/markata-builder:0.14.0` and its `markata-go-builder:0.14.0` compatibility alias, as well as applicable search image sources. Do **not** infer publication solely from a workflow that was queued.
- Include a curated summary, important compatibility notes, upgrade/rollback instructions and a link to [v0.14.0 release notes](/docs/releases/v0.14.0/) in the published GitHub release body; the autogenerated commit changelog is supplemental.
- Never replace a published tag with a different commit. Issue a subsequent patch release for corrections.

## 3. Verify automatic PyPI publication

A successful [Release workflow](https://github.com/WaylonWalker/markata/actions/workflows/release.yml)
automatically initiates [Go Markata PyPI wheels](https://github.com/WaylonWalker/markata/actions/workflows/pypi-go-wheels.yml)
via `workflow_run`. No separate `publish` switch or Python-to-Go
migration confirmation string is required.

- The PyPI workflow checks that the completed GitHub release is successful,
  public, stable and matches its immutable tag commit.
- It builds eight native wheels from that exact commit, verifies platform
  installation and editor parity (except the pre-parity v0.15.0 backfill).
- A protected `pypi` environment authorizes short-lived OIDC Trusted
  Publishing. The final verification confirms all eight wheel files on PyPI.
- If the automatic workflow was missed or failed, manually dispatch the
  PyPI workflow from `main` with the **existing GitHub release version** only.
  Re-running a complete upload verifies its files rather than attempting
  to replace immutable PyPI distributions.
- Confirm in a clean environment with
  `python -m pip install --only-binary=:all: markata==<release-version>`,
  `markata version`, and `python -m markata version`.

Keep GitHub Release and PyPI statuses separate until **both** pass. A tag
or GitHub release alone does not prove the package is installable from PyPI.

## 4. Deploy one immutable release through Argo CD

**Never change production GitOps to reference an unbuilt tag or a mutable `latest` image.** In each multi-source Helm Application pin the chart `targetRevision: v0.14.0` and align every Markata fetch, builder and search image `tag: "0.14.0"` with that source. Preserve other application settings, storage modes, secrets and feature flags. If search is intentionally independently pinned, verify the compatible search version first; record the exception explicitly.

Use a separate GitOps PR that can be held until all artifacts are verified. Progressive rollout:

| Order | Surface | GitOps source | Expected action |
| --- | --- | --- | --- |
| 1 | `go.waylonwalker.com` | `argo-apps/apps/go-waylonwalker-com.yaml` | Canary chart/builder/search pins; rebuild and smoke |
| 2 | `waylonwalker.com` | `argo-apps/apps/waylonwalker-com-prod.yaml` | Full site build; smoke archive/images/sidebar/navigation |
| 3 | `rhiannonwalker.com` | `argo-apps/apps/rhiannonwalker-com-prod.yaml` | Build via Builder Admin and confirm site |
| 4 | `wyattbubbylee.com` | `argo-apps/apps/wyattbubbylee-com-prod.yaml` | Build via Builder Admin and confirm site |
| 5 | `recipes.waylonwalker.com` | `k8s/recipes-waylonwalker-com/deployment.yaml` and `site-config.yaml` | Replace both mutable `latest` references with `0.14.0`; confirm recipe build |

The `markata-docs` Deployment uses a **separate Python-based documentation generator** and separately versioned docs images; it is **not** a Markata CLI runtime and should not be falsely counted as an old Markata deployment. `platgo` currently has an *example/commented* Markata builder setting, not an active runtime. A historical `rhiannonwalker` source-seed bootstrap Job has a pinned image; audit it only if bootstrap is still required.

For each Argo Application: compare desired manifests with running pod image **digests** and chart revision; confirm it synced successfully and is healthy. On Builder Admin, compare running binary revision with most recent **successfully published build**. If the feature's automatic build-on-new-revision does not run, invoke a full build through the authenticated builder. Verify site content before counting it complete.

Example read-only checks (use your configured `kubectl` context; do not assume remote cluster access from CI):

```bash
kubectl -n argocd get applications
kubectl -n waylonwalker-com-prod-notes get deployments,pods
kubectl -n go-waylonwalker-com-notes get deployments,pods
kubectl -n rhiannonwalker-com-prod-notes get deployments,pods
kubectl -n wyattbubbylee-com-prod-notes get deployments,pods
kubectl -n recipes-waylonwalker-com get deployments,pods
curl -fIsS https://waylonwalker.com/
curl -fIsS https://waylonwalker.com/archive/
curl -fIsS https://waylonwalker.com/images/
```

## 5. Rollback and closeout

Before each promotion, record old chart SHA, old image digests, the most recent good site release identifier and an application-specific rollback procedure. If the new build fails, pause further promotions, restore the old immutable chart/image pins in GitOps, reconcile, and activate the last known-good site release. A content rollback and a binary rollback are **different operations**; verify both.

Keep a deployment record with: release version, tag commit, binary artifacts, PyPI status, container digests, Argo commit, per-site desired/running image, build revision, site release ID, full-build result, public smoke results and timestamp. Mark each site **verified**, **blocked**, or **not applicable**; never call the release "deployed everywhere" with unknowns.
