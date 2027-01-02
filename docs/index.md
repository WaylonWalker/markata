---
title: "Your words. On your web."
description: "A fast static site generator for people and their agents. Write Markdown and publish a website you own."
slug: ""
date: 2026-11-02
published: true
tags: [documentation, getting-started]
hero:
  title: "Write anywhere."
  title_lines:
    - "Write anywhere."
  eyebrow: "Markdown to website"
  subtitle: "Keep your Markdown. Publish everywhere. Own everything."
  cta_primary:
    text: "Install Markata"
    href: "#install"
---

## Install Markata {#install}

```bash title="Linux and macOS"
curl -fsSL https://markata.dev/install.sh | bash
markata version
markata --skill
```

Need a place to start? Follow the [local quickstart](/docs/quickstart/) to create and preview a site. The [installer source](https://github.com/WaylonWalker/markata/blob/main/install.sh) is available to inspect.

Choose another install method:

::: md-tabs {data-label="Installation methods" style="boxed"}

:::: md-tab {label="curl"}

For Linux and macOS, read [the installer source](https://github.com/WaylonWalker/markata/blob/main/install.sh) first if you want to inspect it.

```bash title="Terminal"
curl -fsSL https://markata.dev/install.sh | bash
markata version
```

::::

:::: md-tab {label="Bash"}

Download and inspect the installer before you run it:

```bash title="Terminal"
curl -fsSLo install-markata.sh https://markata.dev/install.sh
less install-markata.sh
bash install-markata.sh
markata version
```

::::

:::: md-tab {label="mise"}

Install a release globally, or omit `-g` to pin Markata to this project:

```bash title="Terminal"
mise use -g github:WaylonWalker/markata
markata version
```

::::

:::: md-tab {label="Go"}

Install from source with Go 1.27 or newer:

```bash title="Terminal"
go install github.com/WaylonWalker/markata/cmd/markata@latest
markata version
```

::::

:::: md-tab {label="GitHub"}

Choose the archive for your operating system and architecture from [GitHub Releases](https://github.com/WaylonWalker/markata/releases). Verify its checksum, extract it, and put the executable on your `PATH`.

::::

:::: md-tab {label="PyPI"}

The current `markata` package installs the Go CLI. Older pinned package versions are the original Python project. Check the selected version and platform support before installing.

```bash title="Terminal"
uv tool install markata
uvx markata --help
```

See [installation details](/docs/installation/) for pip, pipx, and the version transition.

::::

:::

The installer provides both `markata` and the compatible `markata-go` command. See [all installation options](/docs/installation/).

## Make something small

::: md-grid {data-columns="2" data-gap="lg"}

:::: md-card

### :lucide-bot: Give your agent the manual

Markata ships a site-authoring skill for Codex, Claude Code, OpenCode, Cursor, and other coding agents.

```bash title="Terminal"
markata agent install
markata agent doctor
```

See the [agent setup guide](/docs/guides/agent-skills/) for project and global installs.

::::

:::: md-card

### :lucide-rocket: Write Markdown. Publish HTML.

Start a site and preview your first page with live reload:

```bash title="Terminal"
mkdir my-site && cd my-site
markata config init
markata new "Hello World"
markata serve
```

Open [localhost:8000](http://localhost:8000). Run `markata build` when you are ready to publish.

::::

:::

## Where to go next

::: md-grid {data-columns="2" data-gap="lg"}

:::: md-card

### 5-minute quickstart

Walk through site creation, live preview, drafts, and your first production build.

[Read the quickstart](/docs/quickstart/)

::::

:::: md-card

### Author rich Markdown

Use frontmatter, wikilinks, admonitions, cards, tabs, roads, Mermaid, and Chart.js without raw HTML.

[Learn authoring](/docs/guides/authoring/)

::::

:::: md-card

### Configure & customize

Tune `markata-go.toml`, switch themes and palettes, build custom feeds, and override templates.

[Browse all docs](/docs/guides/)

::::


:::: md-card

### Live examples

See every component rendered for real, scrollytelling, data stories, diagrams, 3D models and Kubernetes labs, with the Markdown that made it.

[Browse the examples](/docs/examples/)

::::

:::
