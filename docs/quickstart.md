---
title: "Quickstart"
description: "Build your first Markata site, install the agent skill, and write a post."
date: 2026-10-18
published: true
tags: [documentation, getting-started]
---


Go from an empty directory to a live local website in under five minutes. If you have not installed the CLI yet, start with [Installation](/docs/installation/).

!!! abstract "What you'll do & what you get"
    You will initialize `markata-go.toml`, generate your first Markdown post at `pages/post/hello-world.md`, preview it with live reload at `http://localhost:8000`, and build a deployable `output/` folder.

## 1. Create and preview your site

Run these four commands in a new folder:

```bash title="Terminal"
mkdir my-site && cd my-site
markata config init
markata new "Hello World"
markata serve
```

Open [http://localhost:8000](http://localhost:8000). The dev server watches your Markdown and config files and reloads your browser automatically when you save.

!!! note "Why `markata-go.toml`?"
    `config init` creates **`markata-go.toml`** with a `[markata-go]` section. That is the current config filename for the Go project, even when invoking the `markata` command.

## 2. Edit your post

Open `pages/post/hello-world.md`, edit the Markdown below the YAML frontmatter, and save. Your browser updates automatically.

Need a work-in-progress post that stays unpublished until you are ready?

```bash title="Terminal"
markata new "My draft" --draft
```

??? example "What starter frontmatter looks like"
    ```yaml
    ---
    title: "Hello World"
    description: "A short summary for feeds and search engines"
    date: 2026-10-18
    published: true
    tags: [hello, getting-started]
    ---
    ```

    See [Authoring](/docs/guides/authoring/) and [Frontmatter](/docs/guides/frontmatter/) for all supported fields.

## 3. Teach your coding agent (optional)

Markata bundles a version-matched authoring skill so coding agents understand your config, frontmatter, and rich Markdown containers:

```bash title="Terminal"
markata agent install
markata agent doctor
```

??? tip "Target a specific agent or list supported harnesses"
    By default, `markata agent install` detects your agent or installs into `.agents/skills/markata-go-site/`. To target a specific harness:

    ```bash title="Terminal"
    markata agent list-agents
    markata agent install --agent opencode
    # or: markata agent install --agent claude-code
    ```

    See the [agent skills guide](/docs/guides/agent-skills/) for Codex, Cursor, Claude Code, OpenCode, and global installs.

## 4. Build for production

When you are ready to publish, generate static HTML:

```bash title="Terminal"
markata build
```

Your finished site is written to `output/` by default. Upload that folder to any static host—no Markata server is needed in production. Start with the [deployment guide](/docs/guides/deployment/).

## Next steps

::: md-grid {data-columns="2" data-gap="lg"}

:::: md-card

### :lucide-book-open: Keep learning

- [Authoring guide](/docs/guides/authoring/) — posts, drafts, tags, links, images
- [Configuration](/docs/guides/configuration/) — site title, navigation, layout
- [Themes & palettes](/docs/guides/themes/) — switch colors and aesthetics

::::

:::: md-card

### :lucide-wrench: Quick health checks

- `markata --help` — list all commands
- `markata config validate` — check `markata-go.toml`
- `markata agent doctor` — verify your agent skill
- `markata triage` — gather diagnostics ([troubleshooting](/docs/troubleshooting/))

::::

:::
