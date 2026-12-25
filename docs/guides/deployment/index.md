---
title: "Deployment Guide"
description: "Choose the best platform to deploy your markata-go static site"
date: 2026-01-24
published: true
tags:
  - documentation
  - deployment
  - hosting
---


markata-go generates static sites that can be deployed anywhere that serves HTML files. This guide helps you choose the best platform for your needs.

## Platform Comparison

| Platform | Free Tier | Custom Domain | Build Time | Best For |
|----------|-----------|---------------|------------|----------|
| [GitHub Pages](./github-pages/) | Unlimited | Yes (HTTPS) | ~2 min | Open source projects |
| [Netlify](./netlify/) | 100 GB/mo | Yes (HTTPS) | ~1 min | Teams, forms, functions |
| [Vercel](./vercel/) | 100 GB/mo | Yes (HTTPS) | ~1 min | Performance, edge |
| [Cloudflare Pages](./cloudflare-pages/) | Unlimited | Yes (HTTPS) | ~2 min | Global CDN, Workers |
| [AWS S3](./aws-s3/) | 5 GB (12 mo) | Yes (via CF) | Manual | Enterprise, AWS stack |
| [Docker](./docker/) | N/A | Self-managed | ~30 sec | Self-hosted, control |
| Kubernetes Helm | N/A | Yes | Cluster-dependent | Homelabs, ArgoCD, in-cluster builds |

## Quick Decision Guide

**Choose GitHub Pages if:**
- Your code is on GitHub
- You want zero configuration
- You don't need server-side features

**Choose Netlify if:**
- You need forms, functions, or split testing
- You want automatic deploy previews
- You're working with a team

**Choose Vercel if:**
- Performance is your top priority
- You want edge functions
- You need analytics

**Choose Cloudflare Pages if:**
- You want unlimited bandwidth
- You need Workers integration
- Global performance matters

**Choose AWS S3 if:**
- You're already in the AWS ecosystem
- You need fine-grained access control
- Enterprise compliance is required

**Choose Docker if:**
- You want full control
- You're self-hosting other services
- You need offline capabilities

**Choose Kubernetes Helm if:**
- You already deploy with ArgoCD or Helm
- You want in-cluster builds from a source archive
- You want same-origin `/api/search` served with the site

## Building for Production

Before deploying to any platform, build your site:

```bash
# Standard production build
markata build --clean

# Build with custom URL
MARKATA_GO_URL=https://example.com markata build --clean

# Verbose build for debugging
markata build --clean -v

# Build into a different directory (for hosts that require one, such as GitLab Pages)
markata build --clean -o public
```

### Output Structure

The build writes the site to `output/` by default (the `output_dir` setting). Publish this directory:

```
output/
├── index.html              # Home page
├── blog/
│   ├── index.html          # Blog listing
│   ├── rss.xml             # RSS feed
│   └── atom.xml            # Atom feed
├── my-post/
│   └── index.html          # Individual post
├── static/                 # Assets (CSS, JS, images)
└── sitemap.xml
```

If your host expects another folder name, set `output_dir` in `markata-go.toml`, pass `-o <dir>`, or set `MARKATA_GO_OUTPUT_DIR`. The platform guides use `output/` unless the host requires a fixed name.

## Environment Variables

All platforms support these environment variables:

| Variable | Purpose | Example |
|----------|---------|---------|
| `MARKATA_GO_URL` | Base URL for links and feeds | `https://example.com` |
| `MARKATA_GO_OUTPUT_DIR` | Output directory (default `output`) | `public` |

## Troubleshooting

**Build fails with "command not found"**

Install the CLI in the build step and make sure the install directory is on `PATH`:

```bash
curl -fsSL https://markata.dev/install.sh | bash
# or, with Go 1.27+:
go install github.com/WaylonWalker/markata/cmd/markata@latest
export PATH="$PATH:$(go env GOPATH)/bin"
```

**The host shows a 404 or an empty site**

Check that the host publishes the directory the build wrote. The default is `output/`, not `public/`.

**Assets not loading**

Check that your `url` config matches your deployment URL:

```toml
[markata-go]
url = "https://example.com"  # Must match actual deployment URL
```

**RSS/Atom feeds show wrong URLs**

The base URL must be set correctly for feeds to work:

```bash
MARKATA_GO_URL=https://example.com markata build
```

**404 errors on page refresh**

Ensure your server is configured to serve `index.html` for directory requests. All hosting platforms in these guides handle this automatically.

**Debugging a deployment**

```bash
markata build --clean -v          # Verbose build
markata config show --sources     # Resolved configuration and where each value came from
markata config validate           # Validate before deploying
```

## Next Steps

Choose a platform guide to get started:

- [GitHub Pages](./github-pages/) - Free hosting for GitHub repos
- [Netlify](./netlify/) - Feature-rich with generous free tier
- [Vercel](./vercel/) - Performance-focused deployment
- [Cloudflare Pages](./cloudflare-pages/) - Unlimited bandwidth
- [AWS S3](./aws-s3/) - Enterprise-grade static hosting
- [Docker](./docker/) - Self-hosted containers

For Kubernetes and source-archive deployments, see the chart README under `helm-chart/README.md` in the markata-go repository.

For self-hosting on your own servers, see the [Self-Hosting Guide](../self-hosting/). For CI pipelines, see [CI/CD](../ci-cd/).
