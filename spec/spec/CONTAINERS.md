# Container Images

markata-go provides official container images for minimal runtime execution, browser-free build/publish workflows, and optional Chromium-based compatibility builds.

## Image Names

Each image has a canonical `markata-*` name and a `markata-go-*` compatibility alias. Both names MUST carry the same tags.

- Minimal image: `ghcr.io/waylonwalker/markata:<version>` (alias `ghcr.io/waylonwalker/markata-go:<version>`)
- Builder image: `ghcr.io/waylonwalker/markata-builder:<version>` (alias `ghcr.io/waylonwalker/markata-go-builder:<version>`)
- Site builder image: `ghcr.io/waylonwalker/markata-site-builder:<version>` (alias `ghcr.io/waylonwalker/markata-go-site-builder:<version>`)
- Browser-enabled builder: `ghcr.io/waylonwalker/markata-browser-builder:<version>` (alias `ghcr.io/waylonwalker/markata-go-browser-builder:<version>`)

All four images MUST publish a matching `:latest` tag for the most recent stable release.

When Chromium mode cannot find a browser, the error MUST name the browser-enabled builder image, because the standard builder image does not include Chromium.

## Minimal Image

The minimal image is intended for running a single `markata-go` command with the smallest footprint.

### Requirements

- Base image MUST be `scratch` or a distroless equivalent.
- Include the `markata-go` binary at `/usr/local/bin/markata-go`.
- Include TLS roots at `/etc/ssl/certs/ca-certificates.crt`.
- Default entrypoint MUST be `markata-go`.
- Default command SHOULD be `--help`.
- Working directory MUST be `/site`.
- Default user SHOULD be a non-root UID/GID (e.g., `65532:65532`).

## Builder Image

The builder image is intended for CI pipelines, sidecar builders, and scripts that need shell tooling.
Its runtime base MUST be a currently supported Alpine stable branch; weekly
Dependabot updates MUST keep the Dockerfile base tag current. The optional
site-builder and browser-builder images inherit the same supported base.

The builder base MUST be an Alpine release receiving regular security maintenance. Runtime OS packages MUST be upgraded from the supported Alpine package repositories during builder image builds; CI MUST refresh runtime package layers rather than reuse stale installations. All four image candidates MUST be scanned by immutable digest for every platform before their normal distribution tags and compatibility aliases are promoted. High or critical vulnerabilities and end-of-life operating systems MUST block promotion.

### Required Tools

The builder image MUST include:

- `markata-go` binary
- `aws` CLI
- POSIX shell at `/bin/sh`
- Filesystem utilities: `find`, `sort`, `xargs`, `sha256sum`, `awk`
- Core utilities: `date`, `ln`, `rm`, `mkdir`, `cp`, `mv`, `sleep`
- `openssl` for source archive decryption and related build workflows
- `rsync` for publish/sync workflows
- `ca-certificates` for HTTPS access

The site-builder image MUST include the builder image's required tools except
for the AWS CLI, and MUST include Git, image encoders, Pagefind and Tailwind.
It is intended for long-running static-site builders whose publish step does
not use `aws`.

### Optional Tools

The builder image MAY include:
- `git`
- `libavif-apps` (provides `avifenc`)
- `libwebp-tools` (provides `cwebp`)
- `pagefind` (standalone binary for search index generation)
- `tailwindcss` (standalone Tailwind CLI for CSS builds)
- `openssh-client` (for rsync over SSH)
- `tzdata`

Native Mermaid rendering uses an in-process Go SVG renderer and does not need Chromium, Node.js, npm, or mmdc. The standard builder MUST NOT install Chromium. The separate optional browser-enabled builder MUST install Chromium for explicit compatibility-mode rendering (Mermaid or Excalidraw `mode = "chromium"`), and MAY otherwise inherit all builder-runtime tools. Pagefind is installed as a standalone musl-static binary.

### Behavior

- The builder image MUST allow running shell scripts directly.
- `docker run --rm <builder-image> sh -c 'markata-go --help'` MUST succeed.
- `docker run --rm <builder-image> sh -c 'aws --version'` MUST succeed.
- `docker run --rm <builder-image> sh -c 'openssl version'` MUST succeed.
- `docker run --rm <builder-image> sh -c 'rsync --version'` MUST succeed.
- The site-builder image MUST pass the same checks except for `aws --version`,
  and MUST remain below 350 MiB.
- The site-builder image MUST NOT contain Chromium.

## Tagging and Versioning

- All container tags MUST follow semantic versioning.
- All four images MUST use the same tag for a given release.
- `:latest` MUST point to the most recent stable release.

## Helm Site Server

The Helm chart serves published site files through nginx.

- Public site responses MUST include `Access-Control-Allow-Origin: *` by default.
- Operators MUST be able to disable this header with `site.cors.enabled: false`.
- Protected release previews MUST NOT include the public CORS header.
- The chart MUST preserve cache headers when it adds the CORS header.
- Public HTML responses MUST remain `no-cache` by default. Operators MAY opt into
  `site.cacheHtmlAtEdge: true`, which sets browser `max-age=0` and a 60-second
  shared-cache TTL. Protected release previews MUST NOT receive this policy.
- The configured Content Index path MUST return `404` when its artifact is missing.
- The site PVC MAY specify `storage.site.volumeName` to bind an existing PV.
  The chart MUST omit this field unless configured. A bound PVC's storage class
  and volume name are immutable; operators MUST migrate data before changing
  either field.
