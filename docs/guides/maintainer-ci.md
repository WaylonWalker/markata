---
title: "Maintainer CI"
description: "Run focused product-repository checks, Docker previews, and performance comparisons."
date: 2026-10-01
published: true
tags:
  - documentation
  - ci
  - maintenance
---


Run focused **product-repository CI checks**, Docker previews, Build Lab observations, and performance comparisons for `markata-go` itself (for site deployments, see the [[docs/guides/ci-cd|CI/CD guide]]).

!!! abstract "What you'll do & what you get"
    Use this guide to run agent merge preflight (`just pr-check`), routine validation, spec conformance checks, Docker preview publishing, timing baselines, and golangci-lint v2 / editor parity checks.

## Jump to a Section

::: md-table

| Area | Topics covered | Jump to |
|---|---|---|
| Preflight & Validation | Agent merge preflight, routine validation, spec conformance, Build Lab | [Agent merge preflight](#agent-merge-preflight) · [Routine validation](#routine-validation) · [Spec conformance manifest](#spec-conformance-manifest) · [Build Lab observation](#build-lab-observation) |
| Publishing & Baselines | Docker previews, timing baselines, performance comparisons, scope, linting & wheel packaging | [Docker preview publishing](#docker-preview-publishing) · [CI timing baselines and optimization results](#ci-timing-baselines-and-optimization-results) · [Performance comparisons](#performance-comparisons) · [Scope](#scope) · [Golangci-lint v2 on Go 1.27](#golangci-lint-v2-on-go-1-27) · [Editor parity and wheel packaging](#editor-parity-and-wheel-packaging) |

:::

This guide describes CI for the **markata-go product repository** (issue #1487).
For site-author deployments, use the [[docs/guides/ci-cd|CI/CD guide]] instead.
The policy is specified in [CI.md](https://github.com/WaylonWalker/markata/blob/main/spec/spec/CI.md).

## Agent merge preflight

Run `git fetch origin main`, then `just pr-check` before pushing. This shares Go formatting and short-suite execution with the fast PR gate, and selects generated docs, rendering-contract and editor checks. For editor changes, also run `just pr-check --browser`. Full platform and release gates still apply.

On pull requests, the `PR Gate` check runs patch whitespace, gofmt and the CI helper contract tests, but not the Go short suite: the three CI Linux race shards run the same tests and more. Pushes to `main`, merge groups and manual runs of **Fast PR validation** still run the short suite. Python changes still build their own CLI for the Go editor browser test.

Use `just ci-diagnose RUN_ID` for read-only failed-job log classification; completed failing workflows also receive a separate diagnostic job summary. Neither tool retries jobs or changes their results.

## Routine validation

CI runs on pushes and pull requests targeting `main`/`master`, daily at 08:23 UTC,
and through **Actions → CI → Run workflow**. Lint, all three Linux race/coverage
shards, their aggregate `Test (ubuntu-latest, 1.27)` check, and the Windows
test job remain active. The CLI/search shard smoke-tests its existing binary
with `version` and `--help`; there is no separate duplicate build.
Pull requests run the shards with `-race` but without coverage; pushes to
`main`, the nightly run and manual runs also collect and upload coverage.

The required checks are `Lint`, `Test (ubuntu-latest, 1.27)` and `PR Gate`.
Their workflows have no workflow-level `paths` filter, so they report on every
PR. `Test (ubuntu-latest, 1.27)` depends only on the three Linux shards, never
on a macOS or Windows runner.

### macOS tests and the `ci:macos` label

macOS tests run in the separate **CI (macOS)** workflow (`ci-macos.yml`). macOS
runners are scarce, and PRs often waited for one that never started. Ordinary
PRs do not run macOS. A PR runs the macOS short suite when:

- it has the `ci:macos` label. Add the label to an open PR to start a run;
  later pushes to the PR also run macOS while the label stays.
- it changes Darwin-sensitive inputs: `*_darwin*.go`, `*_ios.go`, `*_bsd.go`,
  `*_unix.go` or `*_other.go` files; Go files whose build constraint names an
  OS or `unix` (for example `darwin`, `unix`, `!linux` or `windows`), or that
  contain a `"darwin"` GOOS check, in the PR or the base version (so deleted
  files count); `.goreleaser.yml`; `install.sh`; or `ci-macos.yml`.
- change classification fails. The job then runs, so failure does not skip
  macOS.

Adding any label starts a new **CI (macOS)** run that makes the same decision
as a push to the PR. If the PR has the `ci:macos` label or Darwin-sensitive
changes, macOS runs again; otherwise the job is skipped, as it was before.
A skipped result therefore never replaces a real macOS result. One exception:
if you remove `ci:macos` from a PR without Darwin-sensitive changes and then
add another label, the last macOS result shows as skipped. GitHub cannot
filter `labeled` events by label name before it creates the job.

Create the label once with
`gh label create ci:macos --description "Run macOS tests on this PR"`.

### Native platform cadence

| Trigger | macOS | Windows |
| --- | --- | --- |
| Ordinary PR | Not run | Build both CLI binaries; version/help smoke; focused `testbinary`, config and source-git Go tests |
| Darwin-sensitive or `ci:macos` PR | Full Go short suite | As for an ordinary or Windows-sensitive PR |
| Windows-sensitive PR | Not run unless Darwin-sensitive or labelled | Full Go short suite |
| Push to `main`/`master` | Full Go short suite | Full Go suite |
| Scheduled/manual CI | Full Go suite | Full Go suite |
| Version-tag release | Full Go suite on exact tag | Full Go suite on exact tag |

Windows-sensitive PRs include Windows implementation/test files, PowerShell,
installation/release workflows, Go dependencies and platform-sensitive process
or filesystem packages. The Windows job uses the PR changed-files API (including
forks) and **fails closed** if detection fails. It keeps the required check name
`Test (windows-latest, 1.27)`, preserving branch rules and Dependabot auto-merge.

The `Release` workflow must wait for its Linux race suite **and** full native
macOS/Windows suites on the tagged revision before publishing. A successful
nightly or main-branch run alone is not release approval. No Windows job or
check is removed from branch protection.

These changes affect product maintainer CI, not the `markata-go-site`
authoring skill. Track actual end-to-end PR duration, not only individual job
durations, before claiming a latency improvement.

Specialized checks use job-level changed-file filters on PRs and pushes:

| Checks | Inputs |
|--------|--------|
| Font completeness and determinism | `scripts/generate_font_manifests.py`, `internal/fontcatalog/**` (catalog, lock, manifests, licenses, font assets), `vendor/google-fonts/**` |
| Rendering contract | `scripts/rendering-contract/**`, `spec/rendering-contract/**`, `pkg/renderingcontract/**`, `pkg/palettes/**`, `palettes/**`, `go.mod`, `go.sum` |
| Helm | `helm-chart/**`, including chart dependencies and chained test scripts |
| GoReleaser config | `.goreleaser.yml`, `go.mod`, `go.sum` |
| Packed Release Assets | `internal/assetpack/**`, the packages with packed asset trees (`pkg/themes`, `pkg/visualizations`, `pkg/workbench`, `pkg/servecontrol`, `pkg/plugins`, `pkg/agentskill`, `pkg/palettes`), `.goreleaser.yml`, `go.mod`, `go.sum`, and any changed Go file with a `markata_packedassets` build constraint |

Changes under `.github/workflows/**` select every specialized check. If change
detection fails, Packed Release Assets runs anyway. Scheduled
and manual CI runs execute all specialized checks regardless of paths.
Docs-only PRs still receive ordinary checks rather than skipping the entire
workflow and potentially leaving required checks pending.

The detection job uses `dorny/paths-filter@v4`: PRs use the changed-files API,
including fork PRs, while pushes compare against the previous push commit.
Only this job gets `pull-requests: read`, alongside `contents: read`.
If detection fails, do not interpret skipped specialized jobs as validation.
When adding a generator dependency, update its filter in `ci.yml`.

## Spec conformance manifest

When adding a normative requirement, assign it a stable `DOMAIN-NNN` ID in
`spec/conformance/requirements.yaml`. Record its specification file, scope,
conformance status, and the implementation and test files that support it. Mark
incomplete or intentionally different behavior as `partial` and explain it in
`notes`.

Run `go test ./pkg/specconformance` to check IDs, allowed values, referenced
files, and the evidence required for `implemented` status. The normal CI test
suite runs the same check. See [the conformance manifest guide](https://github.com/WaylonWalker/markata/blob/main/spec/conformance/README.md)
for the field definitions and rollout plan.

## Build Lab observation

The expensive `TestBuildLab_LinkedAndFixtureMutationsCharacterizeProduct` logs
product failures as observations. PR CLI validation skips that test while
retaining focused regression tests. Main push and daily/manual CI include it.

For a focused rerun, select **Actions → Build Lab characterization → Run
workflow** and the desired ref. This separate workflow is manual-only because
daily CI already runs the observation; a second daily run would duplicate work.
It retains harness race detection, but no longer writes unused coverage data.
Its success does not mean that every logged product observation passed.

## Docker preview publishing

Docker publication builds run-scoped scan candidates. The candidate digest is
scanned on every targeted architecture before the ordinary branch, release,
SHA, and compatibility tags are promoted. HIGH or CRITICAL findings or an
end-of-life base OS fail the gate. Scan tags are diagnostic candidates, not
promoted releases. PRs build and scan all four variants without publishing.

Minimal, builder, site-builder, and browser-builder images publish automatically
only on `main` pushes and `v*` tags. Relevant PR changes still build and
validate these images without publishing. The site-builder image omits the AWS
CLI and has a 350 MiB size gate. Docker base image tags are checked weekly by
Dependabot. Tagged builds retain amd64/arm64 images and Trivy scanning.

PR image builds run only for Docker-specific inputs: `Dockerfile*`,
`.dockerignore`, `docker.yml`, `go.mod`, `go.sum`, `cmd/markata-wasm/**`,
`internal/assetpack/**`, the `assets download` command and `pkg/assets/**`,
`LICENSE` and `third_party/**`. CI compiles and tests other Go changes (the
`Lint` job also compiles the `GOOS=js` WASM renderer that the image embeds), and
every `main` push still builds and publishes the images. PR builds read the
main BuildKit cache but do not write PR-scoped cache entries, which would fill
the Actions cache and evict the Go caches. A newer push to a PR cancels its
older Docker, WASM workbench and builder smoke runs; push, tag and dispatch
runs are never cancelled. The source-test and embedded-revision job runs only
before publication, not on PRs.

To publish a feature preview explicitly, select **Actions → Docker → Run
workflow** and choose the feature branch in **Use workflow from**. Both images
publish to GHCR with branch and `sha-` tags; feature previews do not receive
`latest`. Use the SHA tag when a stable preview reference is needed. Manual
dispatch on `main` follows the existing default-branch tagging policy, and
dispatch on a version tag follows the existing semver/multiarch policy.

## CI timing baselines and optimization results

The Go test timing wrapper introduced in [PR #1995](https://github.com/WaylonWalker/markata/pull/1995)
records per-package and test timing in job summaries and downloadable JSON
artifacts. Use these measurements to prioritize bottlenecks before removing
test coverage or modifying required checks.

The first bounded-parallel Build Lab test change
([PR #2007](https://github.com/WaylonWalker/markata/pull/2007)) produced these
**single-run** measurements on GitHub Actions:

| Measurement | Before (#1995) | After (#2007) | Change |
| --- | ---: | ---: | ---: |
| Fast PR Go short test command | 212.91 s | 122.25 s | 42.6% lower |
| CLI Go test package | 188.92 s | 106.28 s | 43.7% lower |
| Entire Fast PR Gate job (log timestamps) | ~245 s | ~180 s | ~27% lower |

The first two values are emitted by the timing wrapper. Job duration includes
checkout, Go setup, dependency restore, reporting and artifact upload. **These
are not p50/p90 or an end-to-end cross-workflow PR latency claim.** Cache state,
runner load, and concurrent changes can affect single samples.

For follow-up PRs, compare multiple successful, non-cancelled runs of the
**same job/check and trigger**. Record p50/p90 of job wall time separately from
individual Go package and test durations; record failures/cancellations instead
of discarding them as slow successful samples. For the Windows policy
([PR #2008](https://github.com/WaylonWalker/markata/pull/2008)), confirm
ordinary PRs run the version/help and focused-test smoke step rather than the
full Windows short suite. Track main/nightly/release Windows full-suite results
independently so faster PRs do not hide cross-platform regressions.

## Performance comparisons

The initial benchmark sample selects only `BenchmarkBuild_EndToEnd` and
`BenchmarkBuild_Incremental`. Concurrency keeps its separate three-sample run.
Profiling and stage-specific sampling remain unchanged.

For a comparison, manually run **Performance Benchmarks** with `compare_branch`.
The current checkout remains available for Go version/module setup; its
benchmark measurements come from the downloaded current-results artifact.
Only the comparison checkout generates a fixture and executes comparison
benchmarks. Fixture or benchmark failures fail the job instead of being hidden
as a successful comparison.

## Scope

Release tests, signing, SBOM generation, action versions, and repository settings
are unchanged. Required-check or remote workflow registry changes are separate
maintainer operations, not part of these repository workflows.

The bundled `markata-go-site` skill was reviewed (entrypoint, build/deployment,
and faster-build guidance). No update is needed: these changes govern product
maintainer CI, not site-author commands, build behavior, deployment workflows,
or benchmarking guidance.

## Go toolchain

`go.mod` has a `toolchain` line (for example `toolchain go1.27.5`). Every
workflow that builds the root module uses `go-version-file: go.mod`, so CI,
CI (macOS), Fast PR validation, Release, the PyPI wheels and the docs site all
install that release. The required checks test one toolchain and share one
module cache, and release binaries use the pinned toolchain. Only the D2 and
Mermaid spike workflows, which build their own Go modules, pin a version. The Dockerfile builder image
uses the same patch release. To move to a new Go patch release, change the
`toolchain` line and the Dockerfile `golang:` tag in the same PR; the workflow
contract tests fail if they disagree.

## Golangci-lint v2 on Go 1.27

Go 1.27 uses `golangci-lint` **v2.15.0**, rather than the older v1.64.8
tool which cannot decode the Go 1.27 compiler export format. The migrated
`.golangci.yml` retains all existing configured linters.

The new v2 analyzers also surfaced hundreds of historical findings in
untouched files. To keep meaningful merge protection while progressively
resolving that debt (tracked in
[issue #1902](https://github.com/WaylonWalker/markata/issues/1902)),
PR and push CI now rejects **new findings relative to the PR base or previous
main commit**. Scheduled CI runs the same new-issue gate plus a
**full-tree lint audit** that reports failures without blocking the daily
build. The full audit is deliberately visible, not suppressed.

For local work, run `just lint` after fetching `origin/main` to enforce
new findings, or `just lint-full` to inspect all existing diagnostics.
`just lint-fast` uses the supported v2 `--fast-only` mode. Once issue
#1902 is resolved, restoring blocking full-tree lint is the exit criterion.

## Editor parity and wheel packaging

The PyPI workflow now has distinct **Build and verify eight Go wheels** and **Editor parity (Python, Go, WASM)** jobs. The editor job downloads and installs the exact wheel artifact from the build job, validates live editor behavior, browser parity, and LSP integration, and uploads Playwright screenshots/traces on failure. This isolates editor regressions from wheel packaging and avoids building eight wheels twice.

Explicit releases require passing wheel packaging, macOS/Windows installs and editor parity. Browser evidence is retained for seven days. This is not a change to the shadow fast PR gate or existing required-check policy.

### Dependency security

The Dependency security workflow scans reachable Go vulnerabilities with govulncheck and all tracked npm lockfiles plus exact default CDN package versions against OSV on pull requests, main/master pushes and daily. Release calls the same workflow on the tag and waits for success before GoReleaser. Docker publication checks the source ref with the same workflow in addition to scanning candidate images with Trivy. Findings and scanner errors block the gate; update the relevant dependency and regenerate bundled output before retrying. All default registry packages are pinned, including D3, Reveal.js and the versioned Tailwind v3 Play CDN bundle. Untracked/unlocked dependency versions, transitive code inside standalone CDN bundles, and custom asset configuration are not covered. Dependabot tracks Go, npm, Actions and Docker dependencies.

Configure the standalone **Go and npm vulnerabilities** check as required in the main branch ruleset after these remediations, including the merge queue. Dependabot auto-merge fails closed until that check is required. For npm changes that affect embedded frontend code, rebuild and review the generated assets.
