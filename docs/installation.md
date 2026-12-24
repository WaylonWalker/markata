---
title: "Install Markata"
description: "Install the Go static site generator with curl, mise, uv, pip, GitHub Releases, or Go."
date: 2026-10-18
published: true
tags: [documentation, installation]
---


Install Markata as a single Go binary—no Python runtime required. By the end of this page, you will have the `markata` CLI (plus the compatible `markata-go` alias) verified on your `PATH`.

!!! abstract "What you'll do"
    Pick one installation method below, verify with `markata version`, and optionally scaffold your first site.

## Choose an installation method

::: md-tabs {data-label="Installation methods" style="boxed"}

:::: md-tab {label="curl"}

Recommended for Linux and macOS. Read [the installer source](https://github.com/WaylonWalker/markata/blob/main/install.sh) first if you are on a managed machine.

```bash
curl -fsSL https://markata.dev/install.sh | bash
markata version
```

The script checks GitHub Releases, detects your OS and architecture, verifies the SHA-256 checksum, and installs into a writable bin directory (usually `~/.local/bin`). Add that directory to your `PATH` if needed.

::::

:::: md-tab {label="Bash (inspect first)"}

Download and inspect the installer before running it:

```bash
curl -fsSLo install-markata.sh https://markata.dev/install.sh
less install-markata.sh
bash install-markata.sh
markata version
```

The static installer matches the repository root and refuses to overwrite an unrelated `markata` executable, including one belonging to Python Markata.

::::

:::: md-tab {label="mise"}

Install globally from GitHub Releases, or omit `-g` to pin Markata in your project's `mise` config:

```bash
mise use -g github:WaylonWalker/markata
markata version
```

Historical release archives may contain `markata-go` rather than `markata`—check the installed command name if you pin an older tag.

::::

:::: md-tab {label="PyPI (uv / pip)"}

The current `markata` PyPI package installs the Go CLI binary:

```bash
uv tool install markata
uvx markata --help
```

You can also use `pip install markata` or `pipx install markata`. Stick to one installation method. On platforms without a matching Go binary wheel, verify the selected package version and executable.

::::

:::: md-tab {label="Go (source)"}

Build from source using **Go 1.27 or newer**:

```bash
go install github.com/WaylonWalker/markata/cmd/markata@main
markata version
```

Use `@main` for the `markata` entry point until a release tag ships it, and ensure `$(go env GOPATH)/bin` is on your `PATH`.

::::

:::: md-tab {label="GitHub Releases"}

Download the archive for your OS and architecture from [GitHub Releases](https://github.com/WaylonWalker/markata/releases), verify its checksum against `checksums.txt`, extract it, and place the binary on your `PATH`.

Do not guess archive filenames—select directly from the release assets (historical v0.13.0 archives use `markata-go_<version>_<os>_<arch>.tar.gz` or `.zip` on Windows; newer releases may use `markata_...`).

::::

:::

??? note "Custom install directory, pinned versions, and Python Markata"
    **Custom location or version (Bash installer):** pass environment variables directly to `bash`:

    ```bash
    MARKATA_INSTALL_DIR="$HOME/.local/bin" MARKATA_VERSION="v0.13.0" bash install-markata.sh
    ```

    **Python Markata transition:** Current PyPI releases install the Go CLI following a version break from the original Python implementation (now at [WaylonWalker/markata-py](https://github.com/WaylonWalker/markata-py)). Older Python-era versions remain available when explicitly pinned. This is a CLI transition, not Python API compatibility.

## Verify and start a site

Confirm the CLI works, then initialize a starter site:

```bash
markata version
markata --help

mkdir my-site && cd my-site
markata config init
markata new "Hello World"
markata serve
```

!!! note "About `markata-go` and `markata-go.toml`"
    If you already use `markata-go`, that command remains supported. Keep your `markata-go.toml` filename and `[markata-go]` config section—the Go config file has **not** been renamed. See [Naming migration](/docs/guides/name-migration/).

## Next steps

::: md-grid {data-columns="2" data-gap="lg"}

:::: md-card

### :lucide-rocket: Follow the quickstart

Build your first post, preview live reload, and install the bundled agent skill in 5 minutes.

[Open the quickstart](/docs/quickstart/)

::::

:::: md-card

### :lucide-stethoscope: Stuck? Run `markata triage`

Generate a bounded diagnostic prompt and send it to your coding agent, clipboard, or stdout.

[Read the triage guide](/docs/guides/triage/) or [troubleshooting](/docs/troubleshooting/).

::::

:::
