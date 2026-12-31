---
title: "Maintainer CI Specification"
description: "Validation and publishing policy for the markata-go product repository."
date: 2026-10-01
published: true
tags:
  - specification
  - ci
---

# Maintainer CI

Tracking issue: #1487. This policy applies to the markata-go product repository,
not to site-author build or deployment workflows.

## Required validation

- CI MUST run for pull requests and pushes targeting `main` and `master`, and
  on the existing daily schedule and manual dispatch.
- Path selection MUST happen at job level, not by skipping the PR workflow;
  unrelated changes must still produce the ordinary lint and test checks.
- All three Linux race/coverage shards, their `test-linux` aggregate check, and
  macOS/Windows test jobs MUST remain. One existing Linux shard MUST smoke-test
  its already-built CLI with `version` and `--help`; no extra build job is needed.
- The Linux shards MUST run with `-race` on every event. They MUST collect and
  upload coverage only on pushes, the schedule and manual dispatch, not on
  pull requests.
- The required checks `Lint`, `Test (ubuntu-latest, 1.27)` and `PR Gate` MUST
  report on every PR. Their workflows MUST NOT use workflow-level `paths`
  filters. `Test (ubuntu-latest, 1.27)` MUST depend only on the Linux shards,
  never on macOS or Windows runner availability.
- PRs MUST keep the existing required Windows check identity. Ordinary PRs
  MUST run a Windows CLI build, version/help smoke checks, and focused portable
  tests; PRs touching Windows-specific files, platform-sensitive filesystem
  or process code, installer/package inputs, or platform CI workflows MUST
  run the existing full Windows short suite. Change detection MUST fail closed.
- macOS tests MUST run in a separate workflow (`ci-macos.yml`) with no
  required check. Main-branch pushes MUST run the macOS short suite, and
  scheduled and manually dispatched runs MUST run the full macOS suite. A PR
  MUST run the macOS short suite when it carries the `ci:macos` label, or when
  it changes Darwin-sensitive inputs: `*_darwin*.go`, `*_ios.go`, `*_bsd.go`,
  `*_unix.go` or `*_other.go` files; Go files (PR or base version) whose
  build constraint names an OS or `unix`, or that contain a `"darwin"` GOOS
  check; macOS packaging inputs (`.goreleaser.yml`, install scripts); or the
  macOS workflow. If classification fails, the macOS job MUST run. Other PRs
  MUST NOT wait for a macOS runner. A label event MUST make the same decision
  as a push to the PR, so that it never replaces a macOS result with a
  skipped one. Push and scheduled runs MUST NOT share a concurrency group.
- Main-branch pushes, scheduled and manually dispatched CI MUST run the full
  Windows suite.
- Tag-driven releases MUST gate publication on full Linux race tests AND full
  native macOS and Windows test suites from the exact tagged source revision,
  not merely the previous main-branch CI run.
- PR CLI tests MUST retain focused Build Lab regressions but skip the expensive
  observational `TestBuildLab_LinkedAndFixtureMutationsCharacterizeProduct`.
  Main pushes and daily/manual CI MUST continue to include that observation.
- The separate Build Lab characterization workflow MUST be manual-only: daily
  CI already covers the same observation. It MUST retain `-race` for the harness
  without generating unused coverage data. Logged product failures remain
  observational, not evidence that focused regressions passed.

## Specialized checks

Font completeness/determinism, rendering-contract generation, Helm validation,
GoReleaser configuration validation and packed release assets MUST run when
relevant inputs change on PRs or pushes, and unconditionally on scheduled/manual
CI. Packed release assets MUST also run when change detection does not succeed.

Because PR image builds are path-filtered, the `Lint` job MUST compile
`./cmd/markata-wasm` with `GOOS=js GOARCH=wasm CGO_ENABLED=0` on every PR.

Change detection MUST use the PR base diff (including fork PRs) and the previous
push commit for pushes, not compare a pushed default branch with itself.
Detection failure MUST prevent a successful validation run. Read access to
contents and PR files is sufficient; no write permission is needed.

Filters MUST cover:

- fonts: the manifest generator, source catalog/lock, bundled font assets,
  manifests and licenses;
- rendering: generator source, contract specification/fixtures, generated Go
  targets, imported rendering/palette Go packages and embedded palettes, and
  `go.mod`/`go.sum`;
- Helm: the entire chart, dependencies and chained chart test scripts;
- GoReleaser: `.goreleaser.yml` and Go module metadata;
- packed release assets: `internal/assetpack/**`, every package with a packed
  asset tree, `.goreleaser.yml`, Go module metadata, and any changed Go file
  with a `markata_packedassets` build constraint.

Any workflow change MUST select all specialized checks. Keep filter outputs
explicit and preserve the existing check names and commands.

## Containers and benchmarks

- Docker MUST publish minimal, builder, site-builder, and browser-builder images
  on `main` pushes and `v*` tags, retaining Trivy and tagged amd64/arm64 builds.
  Scan each platform of each candidate digest before promoting distribution tags;
  high/critical findings or end-of-life operating systems MUST block promotion.
  PR builds scan all four local image variants without publishing.
- Feature branch pushes MUST NOT publish automatically. Manual dispatch MAY
  publish from the selected workflow ref; branch/SHA tags allow explicit
  previews. PR validation MUST build and scan images without publishing them.
- PR image builds MUST run only for Docker-specific inputs: `Dockerfile*`,
  `.dockerignore`, the Docker workflow, Go module metadata, the WASM renderer
  command, the asset packer, the `assets download` command and package, and
  the license files copied into images. PR builds MUST read the main BuildKit
  cache and MUST NOT write PR-scoped cache entries. The source-test and
  embedded-revision job MUST gate publication and MUST NOT run on PRs.
- PR image validation MUST fail on HIGH or CRITICAL Trivy findings for minimal,
  builder, site-builder, and browser-builder images. The site-builder image
  MUST omit the AWS CLI and remain below 350 MiB. Docker base image updates
  MUST be kept current with weekly Dependabot updates.
- Superseded PR runs of the Docker, WASM workbench and builder smoke workflows
  MUST be cancelled. Push, tag and dispatch runs MUST NOT be cancelled.
- Non-PR publishing jobs MUST NOT request unreachable PR metadata tags.
  Unrelated action versions MUST remain unchanged; security tooling is pinned to
  a reviewed immutable action revision and an explicit scanner version.
- The initial performance sample MUST select exactly `BenchmarkBuild_EndToEnd`
  and `BenchmarkBuild_Incremental`; concurrency keeps its separate sample set.
  The comparison job MUST generate only the comparison fixture, retaining the
  current checkout/module metadata and downloaded current benchmark artifact.
  Comparison fixture/benchmark failures MUST NOT be silently treated as
  successful measurements.
- Release signing, SBOM generation, release tests, and unrelated workflows
  MUST remain unchanged.

See [Maintainer CI](../../docs/guides/maintainer-ci.md) for operational guidance.

## Agent preflight and failure triage

- Run a fail-closed local merge preflight before agent PR readiness, including Go formatting, short tests, new lint and selected generated docs/contract/editor checks.
- Fast PR validation MUST share executable Go formatting and short-test logic with the local preflight.
- On pull requests, Fast PR validation MUST NOT repeat the Go short suite: the CI Linux race shards run the same tests. Pushes, merge groups and manual runs MUST keep it.
- Read-only diagnostics on completed failed workflows MUST NOT execute PR code, alter conclusions, or retry jobs.
- Required-check migration remains separate and MUST be supported by shadow fast-gate evidence.

## Go toolchain

Every workflow that builds or tests the root module, including Release, MUST
read the Go toolchain from `go.mod` (`go-version-file: go.mod`), so that
required checks and release binaries use one toolchain and share one module
cache. Only workflows that build a separate Go module MAY pin a version. The `toolchain`
directive in `go.mod` MUST name that patch release, and the Dockerfile builder
image MUST use the same patch release.

## Pinned lint installation

Use Go 1.27 and golangci-lint v2.15.0. New findings are gated using `--new-from-rev` on PRs/pushes. A scheduled nonblocking full-tree lint audit tracks legacy debt (issue #1902), with configured linters retained.

## Wheel packaging and editor parity

- PR and release wheel builds MUST verify the generated wheel artifact before editor parity consumes it.
- Editor browser/parity validation MUST report under a distinct job from wheel packaging, using the same verified wheel artifact without rebuilding the matrix.
- Publishing MUST require successful wheel, supported-platform installation and editor parity checks.
- Browser parity SHOULD preserve screenshots/traces on failure without suppressing test errors.

## Dependency security

- Dependency security MUST run on pull requests, protected branch pushes, merge groups, daily, and manually; the exact release tag MUST pass it before GoReleaser publishes, and Docker publication MUST pass the same dependency check on the source ref before candidates are built and promoted.
- The check MUST use govulncheck for reachable Go vulnerabilities and query OSV for exact versions in all tracked npm lockfiles and the default asset registry. Advisory matches or incomplete scanner responses MUST fail the gate.
- Default CDN assets MUST use exact, identifiable package versions. Unpinned or unidentifiable registry entries MUST fail the inventory check. The gate does not claim coverage of dynamically configured assets, untracked/unlocked dependencies, or transitive code inside standalone CDN bundles.
- Dependabot MUST monitor Go, GitHub Actions, Docker and the tracked npm project directories. Its auto-merge verification MUST require the Go and npm vulnerability check in branch protection.
