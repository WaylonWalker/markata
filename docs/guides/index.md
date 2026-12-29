---
title: "Guides Hub"
description: "Documentation hub with learning paths for different user types - from beginners to advanced developers"
date: 2026-01-24
published: true
slug: /docs/guides/
tags:
  - documentation
  - guides
  - learning
---


Welcome to the markata-go documentation! Pick a guided learning path for your goal, filter the quick-links table, or browse every guide by topic.

!!! abstract "What you'll do & what you get"
    Use this hub to follow a step-by-step learning path (Beginner, Blogger, Docs Site, or Developer) or jump directly to any markata-go guide for content, configuration, appearance, features, and deployment.

!!! tip "Rich Markdown & Coding Agents"
    The [Icon Shortcodes](/docs/guides/icons/) guide and [Markdown Containers](/docs/guides/markdown-containers/) show how to build responsive icon cards, feature rows and architecture diagrams entirely in Markdown. Coding agents can follow [the bundled Markata skill](/docs/guides/agent-skills/) for these patterns.

## Learning Paths

::: md-tabs {data-label="Learning path" style="boxed"}

:::: md-tab {label="Beginner (~30m)"}

### Beginner Path
**Time: ~30 minutes** | Get your first site running

Perfect if you're new to markata-go or static site generators in general.

| Step | Guide | Time | Description |
|------|-------|------|-------------|
| 1 | [Getting Started](/docs/getting-started/) | 10 min | Installation and first site |
| 2 | [Quickstart](/docs/quickstart/) | 5 min | Build and serve your site |
| 3 | [Frontmatter](/docs/guides/frontmatter/) | 10 min | Understanding post metadata |
| 4 | [Markdown Features](/docs/guides/markdown/) | 5 min | Writing content with Markdown |

**After completing:** You'll have a working site with your first posts.

::::

:::: md-tab {label="Blogger (~45m)"}

### Blogger Path
**Time: ~45 minutes** | Create a polished blog

For writers and content creators who want a beautiful, functional blog.

| Step | Guide | Time | Description |
|------|-------|------|-------------|
| 1 | [Getting Started](/docs/getting-started/) | 10 min | Installation and setup |
| 2 | [Themes and Styling](/docs/guides/themes/) | 10 min | Customize your site's look |
| 3 | [Feeds](/docs/guides/feeds/) | 10 min | RSS, archives, and tag pages |
| 4 | [Syndication Feeds](/docs/guides/syndication-feeds/) | 5 min | RSS/Atom configuration |
| 5 | [Deployment](/docs/guides/deployment/) | 10 min | Go live on GitHub Pages, Netlify, etc. |

**After completing:** You'll have a deployed blog with RSS feeds and custom styling.

::::

:::: md-tab {label="Docs Site (~1h)"}

### Documentation Site Path
**Time: ~1 hour** | Build a documentation site

For teams and projects that need structured documentation.

| Step | Guide | Time | Description |
|------|-------|------|-------------|
| 1 | [Getting Started](/docs/getting-started/) | 10 min | Installation and setup |
| 2 | [Configuration](/docs/guides/configuration/) | 15 min | Site-wide settings |
| 3 | [Sidebars](/docs/guides/sidebars/) | 10 min | Navigation sidebars |
| 4 | [Templates](/docs/guides/templates/) | 15 min | Custom layouts |
| 5 | [Search](/docs/guides/search/) | 10 min | Add site search |

**After completing:** You'll have a documentation site with navigation, search, and custom templates.

::::

:::: md-tab {label="Developer (~2h)"}

### Developer Path
**Time: ~2 hours** | Master markata-go

For developers who want full control and customization.

| Step | Guide | Time | Description |
|------|-------|------|-------------|
| 1 | [Getting Started](/docs/getting-started/) | 10 min | Installation and setup |
| 2 | [Configuration](/docs/guides/configuration/) | 15 min | Complete config reference |
| 3 | [Templates](/docs/guides/templates/) | 20 min | Template system and filters |
| 4 | [Feeds](/docs/guides/feeds/) | 15 min | Advanced feed configuration |
| 5 | [Plugin Development](/docs/guides/plugin-development/) | 30 min | Create custom plugins |
| 6 | [Dynamic Content](/docs/guides/dynamic-content/) | 15 min | Jinja expressions in content |
| 7 | [Deployment](/docs/guides/deployment/) | 15 min | CI/CD and self-hosting |

**After completing:** You'll understand the full architecture and can extend markata-go for any use case.

::::

:::

---

## All Guides by Topic

::: md-grid {data-columns="2" data-gap="lg"}

:::: md-card

### Getting Started
- [Getting Started](/docs/getting-started/) - Complete installation and first site tutorial
- [Quickstart](/docs/quickstart/) - 5-minute quick start
- [Quick Reference](/docs/guides/quick-reference/) - Common commands and snippets

::::

:::: md-card

### Content Creation
- [Frontmatter](/docs/guides/frontmatter/) - Post metadata and custom fields
- [Markdown Features](/docs/guides/markdown/) - Tables, code blocks, admonitions, wikilinks
- [Image Library](/docs/guides/image-library/) - Search and reuse site images
- [Web Awesome Components](/docs/guides/webawesome/) - Image comparisons and raw Web Awesome components
- [Post Formats](/docs/guides/post-formats/) - HTML, Markdown, and OG card outputs

::::

:::: md-card

### Configuration
- [Configuration](/docs/guides/configuration/) - Complete configuration reference
- [Feeds](/docs/guides/feeds/) - Creating filtered, sorted, paginated collections
- [Syndication Feeds](/docs/guides/syndication-feeds/) - RSS, Atom, and JSON feed setup

::::

:::: md-card

### Appearance
- [Themes and Styling](/docs/guides/themes/) - Color palettes, CSS variables, custom styles
- [Templates](/docs/guides/templates/) - Pongo2/Jinja2 template customization
- [Sidebars](/docs/guides/sidebars/) - Table of contents and feed navigation

::::

:::: md-card

### Features
- [Search](/docs/guides/search/) - Pagefind integration for site search
- [Content Diagnostics](/docs/guides/content-diagnostics/) - Inspect build dispositions and reason codes
- [View Transitions](/docs/guides/view-transitions/) - Smooth page navigation animations
- [Resource Hints](/docs/guides/resource-hints/) - Auto-generate dns-prefetch and preconnect
- [YouTube Embeds](/docs/guides/youtube/) - Embedding YouTube videos
- [Link Chips](/docs/guides/link-chips/) - Compact labels for configured canonical service links
- [Web Awesome Components](/docs/guides/webawesome/) - Image comparisons with CDN or vendored assets
- [Dynamic Content](/docs/guides/dynamic-content/) - Jinja expressions in Markdown
- [Structured Data](/docs/guides/structured-data/) - JSON-LD and SEO

::::

:::: md-card

### Deployment
- [Deployment](/docs/guides/deployment/) - GitHub Pages, Netlify, Vercel, Docker
- [Self-Hosting](/docs/guides/self-hosting/) - nginx, Caddy, and manual deployment
- [Nginx-native Redirects](/docs/guides/nginx-redirects/) - Generate and safely deploy `redirects.conf` with HTML fallbacks

::::

:::: md-card

### Advanced
- [Agent Skills](/docs/guides/agent-skills/) - Install the bundled markata-go site skill for coding agents
- [Plugin Development](/docs/guides/plugin-development/) - Creating custom plugins
- [Static SVG Foundation](/docs/guides/static-visualizations/) - Developer-only backend SVG contract and adapter roadmap
- [Migration](/docs/guides/migration/) - Migrating from other static site generators
- [Performance and Profiling](/docs/guides/performance/) - Benchmarking and profiling builds
- [Resource Hints Implementation](/docs/reference/resource-hints-implementation/) - Technical details

::::

:::

---

## Quick Links

::: md-table

| Task | Guide |
|------|-------|
| Install markata-go | [Installation](/docs/installation/) |
| Change site colors | [Themes](/docs/guides/themes/#available-palettes) |
| Add RSS feed | [Syndication Feeds](/docs/guides/syndication-feeds/) |
| Fix excessive dns-prefetch | [Resource Hints Quick Fix](/docs/guides/resource-hints-quick-fix/) |
| Deploy to GitHub Pages | [GitHub Pages](/docs/guides/deployment/github-pages/) |
| Configure nginx redirects | [Nginx-native Redirects](/docs/guides/nginx-redirects/) |
| Create a custom template | [Templates](/docs/guides/templates/#template-inheritance) |
| Install the agent skill | [Agent Skills](/docs/guides/agent-skills/) |
| Filter posts by tag | [Feeds](/docs/guides/feeds/#filtering-posts) |

:::

---

## Need Help?

::: md-grid {data-columns="3" data-gap="lg"}

:::: md-card

### :lucide-wrench: Troubleshooting

Common issues and solutions when building or serving sites.

[Troubleshooting](/docs/troubleshooting/)

::::

:::: md-card

### :lucide-zap: Quick Reference

Common commands, frontmatter fields, and config snippets.

[Quick Reference](/docs/guides/quick-reference/)

::::

:::: md-card

### :lucide-bug: GitHub Issues

Report bugs or request features directly on GitHub.

[GitHub Issues](https://github.com/WaylonWalker/markata-go/issues)

::::

:::
