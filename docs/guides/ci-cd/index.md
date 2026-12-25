---
title: "CI/CD Deployment Guide"
description: "Automate building and deploying markata-go sites with continuous integration pipelines"
date: 2026-01-24
published: true
slug: /docs/guides/ci-cd/
tags:
  - documentation
  - ci-cd
  - deployment
---


Automate building and deploying your Markata-Go site with **CI/CD pipelines**—covering GitHub Actions, GitLab CI, multi-environment setups, preview builds, and troubleshooting.

!!! abstract "What you'll do & what you get"
    Use this guide to pick a CI/CD platform, copy a quick-start pipeline, map deployment targets, set up staging/preview environments, and resolve common CI failures.

## Jump to a Section

::: md-table

| Area | Topics covered | Jump to |
|---|---|---|
| Getting Started | Why CI/CD, platform guides, quick start, deployment targets | [Why CI/CD?](#why-ci-cd) · [Platform Guides](#platform-guides) · [Quick Start](#quick-start) · [Deployment Targets](#deployment-targets) |
| Workflows & Operations | Key concepts, multi-environment deployments, preview deployments, troubleshooting, next steps | [Key Concepts](#key-concepts) · [Multi-Environment Deployments](#multi-environment-deployments) · [Preview Deployments](#preview-deployments) · [Troubleshooting](#troubleshooting) · [Next Steps](#next-steps) |

:::

Automate your markata-go site builds and deployments using continuous integration (CI) and continuous deployment (CD) pipelines. This guide covers the most popular platforms and deployment patterns.

## Why CI/CD?

Setting up automated deployments provides several benefits:

- **Consistency** - Every deployment uses the same build process
- **Speed** - Sites deploy automatically on every push
- **Safety** - Preview deployments let you review changes before production
- **Collaboration** - Team members can contribute without manual deployment steps

## Platform Guides

Choose your CI/CD platform:

| Platform | Guide | Best For |
|----------|-------|----------|
| **GitHub Actions** | [[docs/guides/ci-cd/github-actions|GitHub Actions Guide]] | GitHub repositories, GitHub Pages |
| **GitLab CI** | [[docs/guides/ci-cd/gitlab-ci|GitLab CI Guide]] | GitLab repositories, GitLab Pages |

## Quick Start

The basic CI/CD workflow for markata-go is:

1. **Install markata-go** - Download the binary from GitHub releases
2. **Build the site** - Run `markata-go build --clean`
3. **Deploy** - Upload the `output/` directory to your hosting platform

### Installing markata-go in CI

For container-based CI pipelines, the easiest option is the builder image:

```bash
docker run --rm \
  -v "$PWD":/site \
  -w /site \
  ghcr.io/waylonwalker/markata-go-builder:latest \
  sh -c 'markata-go build --clean'
```

If you prefer installing a binary directly, use the install script. It picks
the right release archive for your OS and architecture and installs `markata`
(plus the `markata-go` alias):

```bash
# Pin a release for reproducible builds; omit MARKATA_VERSION for the latest
curl -fsSL https://markata.dev/install.sh | MARKATA_VERSION=v0.16.1 MARKATA_INSTALL_DIR="$HOME/.local/bin" bash

# Run the build
"$HOME/.local/bin/markata" build --clean
```

Alternatively, if Go is available in your CI environment:

```bash
go install github.com/WaylonWalker/markata/cmd/markata@latest
markata build --clean
```

### Setting the Site URL

For production deployments, always set the site URL via environment variable:

```bash
MARKATA_GO_URL=https://example.com markata-go build --clean
```

This ensures all absolute URLs in feeds, sitemaps, and canonical tags are correct.

## Deployment Targets

markata-go generates static files that can be deployed anywhere. Common targets include:

| Target | Description | Guide Section |
|--------|-------------|---------------|
| **GitHub Pages** | Free hosting from GitHub | [[docs/guides/ci-cd/github-actions#github-pages|GitHub Actions]] |
| **GitLab Pages** | Free hosting from GitLab | [[docs/guides/ci-cd/gitlab-ci#gitlab-pages|GitLab CI]] |
| **Netlify** | CDN with deploy previews | [[docs/guides/ci-cd/github-actions#netlify|GitHub Actions]] |
| **Cloudflare Pages** | Fast global CDN | [[docs/guides/ci-cd/github-actions#cloudflare-pages|GitHub Actions]] |
| **AWS S3** | Scalable object storage | [[docs/guides/ci-cd/github-actions#aws-s3|GitHub Actions]] |
| **Self-hosted** | Your own server | [Self-Hosting Guide](/docs/guides/self-hosting/) |

## Key Concepts

### Build Artifacts

After running `markata-go build`, the `output/` directory (the default `output_dir`) contains your complete static site. This directory should be:

- **Uploaded as an artifact** between CI jobs (if using separate build/deploy jobs)
- **Deployed to your hosting platform** (GitHub Pages, Netlify, etc.)

### Environment Variables

markata-go supports environment variable configuration with the `MARKATA_GO_` prefix:

| Variable | Purpose | Example |
|----------|---------|---------|
| `MARKATA_GO_URL` | Base URL for the site | `https://example.com` |
| `MARKATA_GO_OUTPUT_DIR` | Output directory | `dist` |
| `MARKATA_GO_TITLE` | Site title | `My Blog` |

### Caching

To speed up CI builds, cache the markata-go binary and any Go modules:

```yaml
# GitHub Actions example
- uses: actions/cache@v4
  with:
    path: |
      ~/go/bin/markata-go
      ~/go/pkg/mod
    key: markata-go-${{ runner.os }}-${{ hashFiles('go.sum') }}
```

See the platform-specific guides for detailed caching configurations.

## Multi-Environment Deployments

For projects with staging and production environments:

```yaml
# Simplified example
jobs:
  build:
    # Build once, deploy to multiple environments

  deploy-staging:
    needs: build
    if: github.ref == 'refs/heads/develop'
    environment: staging

  deploy-production:
    needs: build
    if: github.ref == 'refs/heads/main'
    environment: production
```

See [[docs/guides/ci-cd/github-actions#multi-environment-deployments|Multi-Environment Deployments]] for complete examples.

## Preview Deployments

Preview deployments create temporary sites for pull requests, allowing reviewers to see changes before merging:

- **Netlify** - Automatic deploy previews for PRs
- **Vercel** - Automatic preview deployments
- **GitHub Pages** - Custom workflow with PR-specific paths

See [[docs/guides/ci-cd/github-actions#preview-deployments|Preview Deployments]] for implementation details.

## Troubleshooting

### Common Issues

**Build fails with "command not found"**

Ensure markata-go is installed and in your PATH:

```bash
# Check if installed
which markata-go || echo "Not found"

# If using wget install, run from current directory
./markata-go build
```

**Assets have wrong URLs**

Set `MARKATA_GO_URL` to match your deployment URL:

```bash
MARKATA_GO_URL=https://username.github.io/repo-name markata-go build
```

**Build succeeds but site is empty**

Check that your content directory contains Markdown files:

```bash
# List markdown files
find . -name "*.md" -type f
```

**RSS feeds show localhost URLs**

The base URL must be set for feeds to work correctly:

```bash
MARKATA_GO_URL=https://example.com markata-go build
```

### Debug Mode

Enable verbose output to diagnose build issues:

```bash
markata-go build --clean -v
```

### Validating Configuration

Before deploying, validate your configuration:

```bash
markata-go config validate
markata-go config show --sources
```

## Next Steps

- [[docs/guides/ci-cd/github-actions|GitHub Actions Guide]] - Complete GitHub Actions workflows
- [[docs/guides/ci-cd/gitlab-ci|GitLab CI Guide]] - GitLab CI/CD pipelines
- [Deployment Guide](/docs/guides/deployment/) - Manual deployment options
- [[docs/troubleshooting|Troubleshooting]] - Common issues and solutions
