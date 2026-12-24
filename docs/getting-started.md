---
title: "Getting started with Markata"
description: "A beginner-friendly path from installation to publishing a website."
date: 2026-10-18
published: true
tags: [documentation, getting-started]
---

You do not need to learn the entire plugin system before publishing your first website. This guide maps out the shortest path from an empty folder to a live static site.

!!! abstract "What you'll do in your first hour"
    Install the CLI, create a starter site, write one Markdown post, preview it locally, and deploy static HTML.

## Your first hour

::: road steps

- [Install Markata](/docs/installation/) Step 1 · Pick an installer
- [Run the quickstart](/docs/quickstart/) Step 2 · Init, new post, serve
- [Install the agent skill](/docs/guides/agent-skills/) Step 3 · Teach your coding agent
- [Write your first posts](/docs/guides/authoring/) Step 4 · Drafts, tags, links, images
- [Deploy static output](/docs/guides/deployment/) Step 5 · Publish HTML anywhere

:::

Each step is self-contained. If you already have `markata` installed, jump straight to the [5-minute quickstart](/docs/quickstart/).

## Where to go after your first site

Once your first page is live, pick the guide that matches what you want to customize next:

::: md-grid {data-columns="2" data-gap="lg"}

:::: md-card

### :lucide-settings: Configuration & Frontmatter

Tune site settings in `markata-go.toml` and control post metadata, drafts, slugs, and dates.

- [Configuration guide](/docs/guides/configuration/)
- [Frontmatter reference](/docs/guides/frontmatter/)

::::

:::: md-card

### :lucide-file-text: Rich Markdown

Go beyond basic prose with admonitions, wikilinks, cards, tabs, roads, Mermaid diagrams, and Chart.js.

- [Markdown features](/docs/guides/markdown/)
- [Markdown containers](/docs/guides/markdown-containers/)

::::

:::: md-card

### :lucide-palette: Themes & Templates

Swap palettes and aesthetics in config, or override Jinja-like Pongo2 templates when you need custom HTML.

- [Themes & palettes](/docs/guides/themes/)
- [Template customization](/docs/guides/templates/)

::::

:::: md-card

### :lucide-rss: Feeds & Plugins

Build filtered post collections, RSS/Atom/JSON feeds, and explore Markata's 9-stage plugin lifecycle.

- [Feeds guide](/docs/guides/feeds/)
- [Plugin reference](/docs/reference/plugins/)

::::

:::

!!! note "About Markata (Go 0.x vs Python)"
    Markata is the **Go** static site generator at [WaylonWalker/markata](https://github.com/WaylonWalker/markata) (currently **0.x**). The original Python project lives at [WaylonWalker/markata-py](https://github.com/WaylonWalker/markata-py). Current PyPI releases install the Go CLI; older Python versions remain available when pinned. See [Installation](/docs/installation/) for details.
