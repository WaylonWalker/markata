---
title: "CLI Reference"
description: "Complete reference for all markata-go commands, flags, and options"
date: 2024-01-15
published: true
slug: /docs/reference/cli/
tags:
  - documentation
  - reference
  - cli
---


Complete command-line reference for **markata-go**—covering all 40 subcommands, global and per-command flags, environment variables, exit codes, and common workflows.

!!! abstract "What you'll do & what you get"
    Use this reference to look up any `markata-go` command or flag, check short aliases (`b`, `s`, `serv`, `a`, `ls`), configure `MARKATA_GO_*` environment overrides, and copy common build, serve, lint, and CI workflows.

## Jump to a Section

::: md-table

| Area | Topics covered | Jump to |
|---|---|---|
| Core CLI | Overview, `--skill`, `up`, `setup`, `triage`, global flags | [Overview](#overview) · [Agent-first setup: `--skill`](#agent-first-setup-skill) · [Local editor and preview: `up`](#local-editor-and-preview-up) · [Optional workspace bootstrap: `setup`](#optional-workspace-bootstrap-setup) · [Agent-assisted troubleshooting: `triage`](#agent-assisted-troubleshooting-triage) · [Global Flags](#global-flags) |
| Commands & Automation | All subcommands, environment variables, exit codes, common workflows, editorial & standalone render | [Commands](#commands) · [Environment Variables](#environment-variables) · [Exit Codes](#exit-codes) · [Common Workflows](#common-workflows) · [Editorial authoring](#editorial-authoring) · [Render Markdown without a site](#render-markdown-without-a-site) · [Go Markdown workbench demo](#go-markdown-workbench-demo) |

:::

markata-go provides a command-line interface for building, serving, and managing your static site.

## Overview

The markata-go CLI follows a subcommand pattern similar to tools like `git` and `docker`. Each command has its own set of flags, with some global flags available across all commands.

```bash
markata-go [global flags] <command> [command flags] [arguments]
```

The common short forms are `b` for `build`, `s` and `serv` for `serve`, `a` for
`admin`, and `ls` for `list`. For example, `markata-go s --bind 0.0.0.0` starts the development
server on every network interface. `--bind` and `--host` select the same
listening address; if both are set, their values must agree.
The semantic names `dev` and `preview` suggest `serve` but do not execute it.

If a command, flag, or config key is misspelled, markata-go suggests close
matches and shows the exact help command to run. A clear alias executes; a
semantic synonym or typo only suggests. Suggestions are advisory: the
CLI never executes or writes a guessed name. For example:

```text
Error: unknown flag: --hst
Did you mean:
  --host
Next: Run 'markata-go serve --help' to see valid flags.
```

Unknown command names exit with status `2`. The direct file shortcut accepts
Markdown paths such as `markata-go post.md`; other unknown names produce an
error. Errors use color when `stderr` is a terminal, and plain text when it is
redirected or `--no-color` is set.

For a one-file preview, pass a Markdown file directly. The file is rendered
with the default theme and published at the site root (`<output>/index.html`),
along with the theme's CSS, JS, and fonts. Site-wide output is skipped: feeds,
the archive, tag/feed listings, sitemaps, `.well-known` files, the image
library, 404 page, and the Pagefind search index (search UI is hidden). The
build cache is not used, so a single-file build never touches the full-site
cache:

```bash
markata-go pages/sample.md
# equivalent:
markata-go build pages/sample.md
# live preview of just that file, rebuilt on every change:
markata-go serve pages/sample.md
```

## Inspect the installed CLI

Generate a machine-readable inventory from the actual command tree of your
installed release. This requires no site configuration or network access.

```bash
markata cli inventory > commands.json
```

The JSON includes nested command paths, aliases, hidden and deprecated
commands, registered argument validators, examples and declared flags
(including inherited flags). It also lists the `--help` flag, and `--version`
on the root command, which the CLI adds when a command runs. Usage lines match
what `--help` prints. This is an inventory, not a certification
that every runtime behavior or error has been audited.

### Manage external subscriptions

The blogroll is a list of external subscriptions, distinct from the feeds
generated from your own posts.

| Command | Purpose |
| --- | --- |
| `markata blogroll add [url]` | Subscribe to a website or feed; prompts when omitted |
| `markata blogroll list --json` | Inspect configured subscriptions |
| `markata blogroll discover <url>` | Find advertised public feeds |
| `markata blogroll check <handle-or-url>` | Validate a public feed |
| `markata blogroll edit <handle-or-url> --title "Title"` | Change selected metadata |
| `markata blogroll enable <handle-or-url>` | Resume a subscription |
| `markata blogroll disable <handle-or-url>` | Pause a subscription |
| `markata blogroll remove <handle-or-url> --yes` | Confirm removal |
| `markata blogroll import subscriptions.opml --dry-run` | Preview an OPML import |
| `markata blogroll export subscriptions.opml` | Export OPML |
| `markata blogroll update` | Refresh feed metadata |

Use `markata blogroll <command> --help` for flags and
[the blogroll guide](/docs/guides/blogroll/) for examples and limitations.
Add, edit, pause/resume, remove and import support dry runs.

## Agent-first setup: `--skill`

`markata --skill` prints a self-contained setup guide **from the installed
binary**, suitable for pasting into the coding agent you already use. The output
is stable, plain Markdown, with no site setup, network access, or file writes.

```sh
markata --skill
markata --skill > /tmp/markata-first-setup.md
```

The guide asks the agent to inspect existing content and configuration, choose
simple themes/templates before custom plugins, verify production builds, and
seek approval before selecting a hosting provider or deploying. For the full
topic-based skill, use `markata agent install` followed by
`markata agent doctor`. See [Agent Skills](/docs/guides/agent-skills/).
This root-level flag does not take a Markdown filename argument.

## Local editor and preview: `up`

`markata up` supervises a local Markdown editor and static-site builder
using the existing Go services. It binds both components to loopback and
stops only processes started by this invocation. A builder failure does not
prevent editing; saving a draft never publishes your site.

```sh
markata up
markata up --editor-port 8767 --preview-port 8001
markata up --editor-only
markata up --builder-only
markata up --strict-ports        # fail rather than move default ports
```

By default, an occupied editor/preview port triggers a search for a free
loopback port, and Markata prints the actual URL. The command reuses any
existing same-workspace Markata editor/preview it recognizes through its
local-only identity endpoint. Explicit `--editor-port` and `--preview-port`
are never silently changed; `--strict-ports` also fixes defaults.
An unknown listener is never stopped or adopted.

The URLs shown at startup are expected addresses, not verified readiness.
Ctrl+C requests shutdown; Windows may require forcefully terminating owned
children. This optional foreground convenience does not configure hosting or
pairing. See [Workspace Up](/docs/guides/workspace-up/).

## Optional workspace bootstrap: `setup`

`markata setup [workspace]` creates a default site configuration in a new
workspace without overwriting an existing config. It works noninteractively
and preserves supported legacy configuration names.

```sh
markata setup my-site
cd my-site
markata up
```

Use `markata editor` and `markata serve` instead when independent services are
preferred. This optional command does not install an agent, choose a hosting
provider, start a background service, or publish. For primary agent-first
onboarding, use `markata --skill`.

## Agent-assisted troubleshooting: `triage`

`markata triage` collects a small, privacy-conscious diagnostic summary and passes a troubleshooting prompt to an interactive coding agent, clipboard, or stdout. The default is a fuzzy picker of **detected installed** coding agents plus clipboard and stdout. When either terminal stream is redirected or `--no-input` is used, it prints **only the Markdown prompt** to stdout.

```sh
markata triage
markata triage --to opencode
markata triage --agent claude
markata triage --issue "My posts aren't appearing" --to clipboard
markata triage --to stdout | codex exec -
markata triage --to stdout > triage-prompt.md
```

| Flag | Description | Default |
| --- | --- | --- |
| `--to` | `auto`, `stdout`, `clipboard`, `opencode`, `claude`, `codex`, `gemini`, or `cursor` | `auto` |
| `--agent` | Convenience alias for an installed agent name; cannot be combined with `--to` | none |
| `--issue` | Optional brief user-provided problem description (up to 4000 bytes) | none |

Task-specific subcommands and flags:

```sh
markata triage lint --scope site
markata triage lint --scope post --post posts/story.md
markata triage post --post posts/story.md --action debug --feature mermaid --issue "Parse error"
markata triage post --post posts/story.md --action enhance --feature road --goal "Add project milestones"
```

| Intake flag | Description |
| --- | --- |
| `--category` | `general`, `lint`, or `post`; usually implied by a subcommand |
| `--scope` | `site` or `post` for `triage lint` |
| `--post` | Relative Markdown post path; metadata only (512-byte limit) |
| `--action` | `debug`, `enhance`, or `review` for `triage post` |
| `--feature` | `chart`, `road`, `mermaid`, `markdown`, or `other` |
| `--goal` | Desired enhancement (4000-byte limit) |

Interactive missing values are asked **in a deterministic order** before the
destination picker. Category, scope, action, and feature use a searchable fuzzy
picker. Missing `--post` values show a fuzzy list of local Markdown paths from
common content folders, with manual entry as a fallback. Only filenames are
scanned; Markata does not parse the post contents. Escape cancels safely.
Noninteractive use never reads stdin for answers: missing
questions become an ordered section of the emitted prompt, with clean
prompt-only stdout preserved. Supplied answers are not asked again.

Only supported agent executables found on PATH are offered. An explicit agent launch needs a terminal so the agent can ask follow-up questions. For pipelines use stdout and the selected agent's own noninteractive mode. Clipboard uses local platform helpers and fails clearly if unavailable. No agent is launched automatically in a noninteractive session.

The prompt contains the **running CLI** version, not necessarily the version where the bug occurred, plus OS, architecture, runtime, executable/install hints, project path and **config filenames only**. It never reads config values, logs, full environment values or secrets. Review local paths before sharing a prompt. The agent should first clarify the user's issue, confirm the actual affected version/deployment and ask before applying changes.

For examples and privacy details, see [Triage a Markata problem](/docs/guides/triage/).

## Global Flags

These flags are available for all commands:

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--config` | `-c` | Path to configuration file | Auto-discovered |
| `--site-dir` | | Site directory for all site operations | `MARKATA_GO_SITE_DIR` or current directory |
| `--merge-config` | `-m` | Additional config file(s) to merge (can be used multiple times) | None |
| `--output` | `-o` | Output directory (overrides config) | From config (`output` built-in default) |
| `--quiet` | `-q` | Suppress non-essential progress and status output | `false` |
| `--verbose` | `-v` | Enable verbose output | `false` |
| `--color` | | Force ANSI color output | `false` |
| `--no-color` | | Disable ANSI color on all streams | `false` |
| `--log-format` | | Log formatting: `auto`, `plain`, or `rich` | `auto` |
| `--no-input` | | Disable prompts and interactive UI | `false` |
| `--cpuprofile` | | Write CPU profile to file | `""` |
| `--memprofile` | | Write memory profile to file | `""` |
| `--skill` | | Print the bundled, agent-first setup guide to stdout | `false` |
| `--version` | | Print version for `markata-go` | `false` |
| `--help` | `-h` | Show help for `markata-go` or a subcommand | `false` |

### Config File Discovery

When `--config` is not specified, markata-go searches for configuration files in the following order:

1. `markata-go.toml`
2. `markata-go.yaml`
3. `markata-go.yml`
4. `markata-go.json`
5. `~/.config/markata-go/config.toml`

If none is found, commands that load the full site configuration continue with
built-in defaults plus `MARKATA_GO_*` environment overrides. Commands that edit
or read a value directly from a config file, such as `config get` and
`config set`, require a config file.

See [[docs/guides/configuration|Configuration]] for details on configuration options.

### Site Directory

Use `--site-dir` to run a command against a site from any directory. Set
`MARKATA_GO_SITE_DIR` to use the same site in a shell alias or wrapper. The flag
takes precedence over the environment variable, which takes precedence over the
current directory.

```bash
alias blog='markata-go --site-dir "$HOME/sites/blog"'
alias work-notes='markata-go --site-dir "$HOME/notes/work"'

blog search "release process" --format path
work-notes new "Weekly review" --template note --no-input
```

The selected directory must exist. Configuration discovery, relative
`--config` and `--merge-config` paths, content templates, linting, and caches
all resolve from that directory. `list` and `search` print absolute Markdown
source paths when a site directory is explicit, so their results can be edited
directly.

### CLI UX Conventions

markata-go follows a few shared CLI rules:

- primary command results are written to `stdout`
- warnings, progress, prompts, and errors are written to `stderr`
- interactive terminal output uses color by default when the target stream is a TTY
- operational logs use centralized formatting; `--log-format auto` chooses rich logs for TTYs and plain logs otherwise
- `--color` and `FORCE_COLOR` force ANSI color output, while `--no-color` disables it everywhere
- rich logs can use structured metadata such as lifecycle phase, and builds/serve runs can tint log colors from the configured site palette
- color is enabled by default for interactive terminal streams and disabled for
  redirected streams; `NO_COLOR` (any non-empty value) and `TERM=dumb` disable
  automatic color
- `--color` or `FORCE_COLOR` overrides automatic detection; `--no-color` and
  `--log-format plain` always disable color
- terminal logs, help, prompts, and TUIs use the configured site palette when
  available, with one shared CLI theme as the fallback
- interactive commands such as `new` and `init` honor `--no-input`
- commands that expose structured data should prefer explicit machine-readable
  modes such as `--json` or `--format json`

Docs: https://github.com/WaylonWalker/markata-go/tree/main/docs

Issues: https://github.com/WaylonWalker/markata-go/issues

---

## Commands

### Additional Commands Quick Reference

Run `markata-go <command> --help` for full usage and flags on any subcommand.

::: md-table

| Command | Alias | Description | Key subcommands / flags |
|---|---|---|---|
| `admin` | `a` | Start the local Builder Admin control center (`/_markata/`) | `--fast`, `--port`, `--host` |
| `benchmark` | | Run performance benchmarks on generated test sites (`small`, `medium`, ...) | `markata-go benchmark --help` |
| `blogroll` | | Manage external RSS/Atom blogroll subscriptions | `add`, `check`, `disable`, `update` |
| `completion` | | Generate shell autocompletion scripts | `bash`, `fish`, `powershell`, `zsh` |
| `fonts` | | Inspect and maintain Markata font packs | `add`, `doctor`, `licenses`, `list` |
| `import` | | Import content from external sources (PESOS pattern) | `rss`, `jsonfeed` |
| `steam` | | Import Steam games and achievements as Markdown posts | `achievements` |
| `theme` | | Test and validate themes and palettes | `render-all`, `gallery`, `check-all` |
| `update` | | Check for and install the latest `markata-go` release | `--check`, `--force` |
| `webmentions` | | Manage incoming and outgoing webmentions | `fetch` |

:::

### version

Print the version, commit, build date, Go runtime, and platform for this CLI
binary. Release and container builds inject the version, commit, and build date
at compile time. Use `--short` when a script needs only the version string.

```bash
markata-go version
markata-go version --short
```

### prose

`markata-go prose` checks Markdown for non-blocking writing suggestions and
manages project-level exceptions and accepted spelling words. Checks do not
modify the source file.

```bash
markata-go prose check posts/example.md
markata-go prose check posts/example.md --json
markata-go prose check posts/example.md --ignore-rule prose/cliche
markata-go prose check posts/example.md --harper
markata-go prose ignore prose/cliche posts/example.md
markata-go prose ignore-phrase prose/intensifier "very unique" posts/example.md
markata-go prose dictionary add QuickSync posts/example.md
markata-go prose dictionary list posts/example.md
markata-go prose dictionary remove QuickSync posts/example.md
```

`check` reports Markata prose rules and can optionally include local Harper
spelling and grammar suggestions with `--harper`; `--harper-bin` selects the
executable. Use `--json` for machine-readable diagnostics and repeat
`--ignore-rule` to suppress selected rule IDs for that check. `ignore` saves a
rule-wide exception, while `ignore-phrase` saves an exception for one phrase
without disabling the rule.

Dictionary commands accept technical spelling terms that should not be flagged
by Harper's spelling check. They read or update the nearest
`.markata-prose.json` found by walking upward from the Markdown file. If no file
exists, writes create it beside the Markdown file. Omitting the optional
Markdown path uses `untitled.md` in the current directory, so the file is
created there when needed. The `accepted_words` field is a JSON string array;
words are stored lowercase and matched case-insensitively. For example:

```json
{
  "accepted_words": ["quicksync"]
}
```

Add, list, and remove affect only this dictionary and do not suppress unrelated
grammar findings or Markata prose rules. The workbench also supports
same-origin `POST /workspace/prose/dictionary/add` with
`{"word":"QuickSync"}`; it writes the word at the workspace root and does not
accept a client-supplied path.

### lsp

Start the Markdown language server, check its local prerequisites, or print
editor setup guidance.

```bash
markata-go lsp
markata-go lsp doctor
markata-go lsp doctor --no-verify-editor
markata-go lsp setup
markata-go lsp setup --editor neovim
```

`markata-go lsp` communicates using LSP over standard input and output. It
provides wikilink completion, broken-wikilink diagnostics, hover information,
and go-to-definition for Markdown files.

| Subcommand | Description |
| --- | --- |
| `doctor` | Read-only check of the LSP binary, active project configuration, and installed editors |
| `setup --editor <name>` | Print a copy-paste editor configuration snippet without editing files |

`setup` supports `generic`, `neovim`, `helix`, `emacs`, `zed`, and `vscode`.
Use `generic` for another client. Editor recipes are guidance for documented
client configuration surfaces, not a guarantee that every editor version can be
configured automatically. See [[docs/guides/quality-assurance/editor-integration|Editor Integration]] for
full instructions.

By default, `doctor` performs headless validation for installed Neovim, Helix,
and Emacs configurations. This can load user startup/plugin code. Pass
`--no-verify-editor` to only detect installed editors. VS Code, Cursor, and
Zed detection is advisory because their LSP clients do not expose stable
headless verification APIs.

When verification is skipped and a deeper check is available, `doctor` prints
the default follow-up command to stderr.

On an interactive terminal, the doctor report derives its status colors from
the configured site palette while retaining text labels for each status.

Interactive help and human-facing setup headings also use the configured site
palette. If a site palette cannot be resolved, Markata falls back to its default
CLI theme; structured command output remains uncolored for scripting.

When `--editor` is omitted, `setup` prints snippets for each supported editor
installed on `PATH`; it prints the generic integration contract if none are
found. Multiple snippets have editor headings and are syntax highlighted on an
interactive terminal; redirected output remains plain text.

The LSP server reads TOML and `.yaml` configuration for mention indexing. If
your valid site configuration is `.yml` or `.json`, `doctor` warns that those
LSP-specific mentions are unavailable.

### agent

Install bundled agent integrations for markata-go site repositories.

#### Usage

```bash
markata-go agent install [site-path] [flags]
markata-go agent setup [site-path] [flags]
```

#### Subcommands

##### list-agents

List the supported agent identifiers and their project/global skill directories.

##### install

Install the bundled `markata-go-site` skill into a repository.
`setup` is an alias for `install`.

| Flag | Description | Default |
|------|-------------|---------|
| `--agent` | Install for a specific agent such as `opencode`, `claude-code`, or `cursor` | auto-detected, else `universal` |
| `-g`, `--global` | Install into the selected agent's user-level skill directory | `false` |
| `--name` | Installed skill directory name | `markata-go-site` |
| `--force` | Overwrite bundled skill files if they already exist | `false` |
| `--dry-run` | Show what would be installed without writing files | `false` |
| `--all-installed-tools` | Install globally for each supported agent executable found on `PATH` | `false` |

On an interactive terminal with no explicit agent, the command detects installed
agents and offers to install for all of them. Declining opens the fuzzy picker.
Agents that share an installation directory are installed only once. EOF cancels
the confirmation. If one installation fails, prior successful installations
remain and the error names the failed agent.

With `--global` and no agent, an interactive terminal opens a fuzzy picker when
no detected agents are available.
The picker places the prompt below the results, like fzf, and colors the selection and matching characters.
`--no-color` and `NO_COLOR` disable the colors.
Type to filter, use Up/Down to navigate, and press Enter to select.
Escape or Ctrl+C cancels without an installation.
Non-interactive project installs keep the environment-detected agent or fall
back to `universal`. Non-interactive global installs require an explicit agent,
such as `--agent github-copilot`.
Unknown names show close matches without selecting one automatically.
For example, `--agent copilot` suggests `--agent github-copilot`.
`--all-installed-tools` is non-interactive and installs or refreshes the global
skill for supported agent executables found on `PATH`.

##### update

Update the installed `markata-go-site` skill in place.

This is the user-friendly equivalent of reinstalling with `--force`.

| Flag | Description | Default |
|------|-------------|---------|
| `--agent` | Update a specific agent install such as `opencode` or `claude-code` | auto-detected, else `universal` |
| `-g`, `--global` | Update global skill directories; all detected agents when `--agent` is omitted | `false` |
| `--name` | Installed skill directory name | `markata-go-site` |
| `--dry-run` | Show what would be updated without writing files | `false` |

With `--global` and no `--agent`, `update` updates all detected global agents
that already have this skill installed, and skips the others.

##### doctor

Check the installed skill for drift against the versions bundled in the current binary. Reports files that are modified, missing, or newly added since the skill was installed.

| Flag | Description | Default |
|------|-------------|---------|
| `--agent` | Check a specific agent install such as `opencode` or `claude-code` | auto-detected, else `universal` |
| `-g`, `--global` | Check global skill directories; all detected agents when `--agent` is omitted | `false` |
| `--name` | Installed skill directory name | `markata-go-site` |

With `--global` and no `--agent`, `doctor` checks all detected global agents
that already have this skill installed, and skips the others.

Exit codes:

| Code | Meaning |
|------|---------|
| `0` | Skill is up to date |
| `1` | Drift detected |
| `2` | Error (skill not installed, manifest unreadable) |

##### remove

Remove the installed `markata-go-site` skill directory.

`uninstall` is an alias for `remove`.

| Flag | Description | Default |
|------|-------------|---------|
| `--agent` | Remove a specific agent install such as `opencode` or `claude-code` | auto-detected, else `universal` |
| `-g`, `--global` | Remove from the selected agent's user-level skill directory | `false` |
| `--name` | Installed skill directory name | `markata-go-site` |

#### Examples

```bash
# Install into the detected agent's project layout
markata-go agent install

# List supported agent ids and paths
markata-go agent list-agents

# Install into Claude Code's .claude layout
markata-go agent install --agent claude-code

# Install into OpenCode's global skill directory
markata-go agent install --agent opencode -g

# Preview files without writing
markata-go agent install --dry-run

# Install into a different repository
markata-go agent install ../my-site

# Replace an existing installed skill
markata-go agent install --force

# Update an installed skill in place
markata-go agent update

# Preview an update without writing
markata-go agent update --dry-run

# Check for drift after upgrading the binary
markata-go agent doctor

# Check a Claude Code layout
markata-go agent doctor --agent claude-code

# Check a global OpenCode install
markata-go agent doctor --agent opencode -g

# Check a different repository
markata-go agent doctor ../my-site

# Remove an installed skill
markata-go agent remove

# Alias for remove
markata-go agent uninstall

# Remove a Claude Code install
markata-go agent remove --agent claude-code

# Remove a global OpenCode install
markata-go agent remove --agent opencode -g
```

#### Installed Layouts

- detected agent or `universal`: project install into that agent's project skill path
- `--agent claude-code`: `.claude/skills/markata-go-site/`
- `--agent opencode`: `.agents/skills/markata-go-site/`
- `--agent opencode -g`: `~/.config/opencode/skills/markata-go-site/`

The installed skill is split into `SKILL.md` plus focused topic files under `topics/`, reference material under `reference/`, starter files under `examples/`, and regression prompts under `evals/` so agents can read only the sections relevant to the current task while maintainers still have a starter eval set for bundled-skill reviews. A `.manifest.json` file is written alongside the skill for drift detection via `agent doctor`.

When `-g` is used, `--agent` is required and `site-path` is not accepted.

The `agent` command group is intentionally generic so future subcommands can add export or MCP-oriented integrations without changing the bundled skill format.

### assets

Manage external CDN assets used by self-hosted/vendor asset mode.

#### Usage

```bash
markata-go assets <subcommand>
```

#### Subcommands

##### download

Download all registered external assets into the configured asset cache, defaulting to `.markata/assets-cache`. This includes the Web Awesome npm archive so builder images can pre-seed the cache for offline site builds.

```bash
markata-go assets download
```

##### list

List registered assets and whether each one is available in the asset cache.

```bash
markata-go assets list
```

##### clean

Remove the asset cache so assets are fetched again on the next download/build.

```bash
markata-go assets clean
```

### build

Build the static site by processing all content files through the plugin lifecycle.

#### Usage

```bash
markata-go build [flags]
```

#### Flags

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--clean` | | Remove output directory and build cache before building | `false` |
| `--clean-all` | | Also remove external plugin caches before building | `false` |
| `--dry-run` | | Show what would be built without writing files | `false` |
| `--fast` | | Skip minification, CSS purge, Tailwind rebuilds, and Pagefind indexing | `false` |
| `--dag` | | Deprecated no-op; the DAG executor was retired in v0.17.0 | `false` |
| `--benchmark-json` | | Write benchmark details as JSON; use `-` for stdout | `""` |
| `--benchmark-summary-json` | | Write compact benchmark JSON without content entries; use `-` for stdout | `""` |
| `--benchmark-detailed` | | Print per-stage benchmark resource summaries | `false` |
| `--page-weight` | | Write per-page HTML weight telemetry and emit budget warnings | `true` |
| `--page-weight-html-kb` | | Warn when a post exceeds this many KiB of generated HTML | `160` |
| `--verbose` | `-v` | Enable verbose logging | `false` |
| `--output` | `-o` | Override output directory | from config |

#### Examples

```bash
# Standard build
markata-go build

# Clean build (replaces output after the new build succeeds)
markata-go build --clean

# Also clear external plugin caches
markata-go build --clean-all

# Preview what would be built
markata-go build --dry-run

# Fast dev build
markata-go build --fast

# Build with verbose output
markata-go build -v

# Build to a custom output directory
markata-go build -o dist

# Build with a specific config file
markata-go build -c production.toml

# Combine flags
markata-go build --clean -v -o dist
```

#### Content diagnostics

Every build prints a `Content:` summary. It counts discovered files, content
candidates, loaded sources, valid frontmatter, posts, eligible posts, rendered
posts, emitted outputs, exclusions, warnings, and errors.

Content diagnostics identify the source path, line, stable reason code, and a
short message. For example, a frontmatter opening of `----` reports
`frontmatter.suspicious_delimiter`; it does not silently discard the file.
Malformed author content is isolated to that source, but source stat, read, and
other filesystem errors still fail the build.

Broken frontmatter YAML reports the parser's own message at the line that
caused it:

```text
Content error: posts/broken.md:2 frontmatter.parse_error: frontmatter YAML could not be parsed at line 2: found unexpected end of stream (check for a quote that is opened but not closed)
```

A problem that removes a page from the site is an **error**, not a warning: a
`date` the loader cannot parse (`unable to parse date: 24/12/2026`), a
non-boolean `published` such as `published: yes please` (the page is treated
as unpublished), or a non-boolean `private`. Other type problems, such as a
list `title`, are warnings because the page is still built.

The first line of the summary states the outcome and agrees with the counts:

| Headline | When |
|----------|------|
| `Build completed successfully!` | No warnings or errors |
| `Build completed with N warnings` | Content or plugin warnings only |
| `Build completed with N content errors` | One or more content errors |

Content errors do not change the exit code: the build still completes and
exits `0`, so existing deploy pipelines keep working. To fail CI on content
errors, run `markata-go lint`, which exits `1` when it finds an error.

Use `-v` to show the final disposition and reason codes for every excluded or
shadow source:

```text
Content dispositions:
  posts/draft.md [excluded]: content.draft
  posts/review.md [shadow]: content.published_false
```

The JSON written by `--benchmark-json` includes the same sanitized content
snapshot under `content`. It does not include raw frontmatter, environment
values, secrets, or build logs.

A successful full build writes the sanitized
content diagnostics artifact to `<output_dir>/.markata/diagnostics.json`. It includes a versioned schema,
summary counts, per-source dispositions, stable reason codes, and feed-level
selection details. Inspect it with a JSON tool such as:

```bash
jq . output/.markata/diagnostics.json
```

Use the configured output directory instead of `output` when it differs. The
artifact is not written by `build --dry-run`, `build --fast`, fast or incremental
`serve`, or an incomplete or failed build. A normal `serve` build can write the
artifact after a successful full lifecycle. See [[docs/guides/content-diagnostics|Content Diagnostics]]
for the field and privacy contract.

### buildlab

Compare baseline and candidate builds in isolated workspaces.

#### Usage

```bash
markata-go buildlab run --fixture PATH [flags]
```

Build Lab runs ordinary `build` commands. It does not use a task graph or an
experimental scheduler. Each checkpoint compares clean baseline output with
clean candidate output, candidate incremental output when available, and a
second clean candidate build when determinism checks are enabled.

#### Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--fixture` | Site fixture directory | required |
| `--baseline` | Baseline markata-go binary | current executable |
| `--candidate` | Candidate markata-go binary | current executable |
| `--build-config` | Config path relative to the fixture | `markata-go.toml` |
| `--scenario` | Versioned scenario JSON file | clean/no-op scenario |
| `--result` | Write the JSON result to this path | none |
| `--seed` | Scenario seed | `1` |
| `--timeout` | Per-build timeout | `10m` |
| `--gomaxprocs` | GOMAXPROCS for child builds | `1` |
| `--check-determinism` | Compare two clean candidate builds | `true` |
| `--volatile` | Comma-separated volatile output paths | `.well-known/time` |
| `--fast` | Add `--fast` to both child builds | `false` |
| `--tool-version` | External tool metadata, such as `pagefind=1.5.2` | none |
| `--env` | Allowed entries: `PATH`, `MARKATA_GO_ENCRYPTION_ENABLED`, or `MARKATA_GO_OFFLINE` | none |

Build Lab copies the fixture, redirects cache and temporary paths, disables
fixture `.env` loading, and pins children to UTC, `C.UTF-8`, and
`SOURCE_DATE_EPOCH=0`. It rejects paths and environment entries that escape the
workspace. Setup failures emit a versioned harness result to stdout and a
concise diagnostic to stderr. See [[docs/guides/build-lab|Build Lab]] for scenario and
output-class details.

### builder-admin

Run the long-lived builder admin HTTP service for Kubernetes and authoring workflows.

#### Usage

```bash
markata-go builder-admin [flags]
```

#### Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--host` | Host to bind to | `127.0.0.1` |
| `--port` | Port to listen on | `8080` |
| `--source-dir` | Mounted source directory to watch and build from | `.` |
| `--release-dir` | Mounted release root that contains `releases/` and `current` | `public` |
| `--watch` | Enable recursive file watching and queued rebuilds | `true` |
| `--watch-debounce` | Debounce window for coalescing file changes | `2s` |
| `--fast` | Use `markata-go build --fast` for queued builds | `false` |
| `--page-weight` | Scan generated HTML and publish a page-weight report for queued builds | `true` |
| `--mermaid-mode` | Override `[markata-go.mermaid].mode` for queued builds | `""` |
| `--cache-mount` | Optional dedicated cache mount used for `.markata` and `.markata-cache` symlinks | `""` |
| `--history-dir` | Directory for persisted admin state and logs | `<release-dir>/.builder-admin` |
| `--releases-keep` | Number of rendered releases to keep on disk | `25` |
| `--refresh-task` | Repeatable task spec in the form `name|every|enqueue|arg1|arg2...` | none |
| `--trusted-proxy-cidr` | Repeatable CIDR allowed to supply trusted identity headers | none |
| `--auth-user-id-header` | Trusted header containing the durable operator ID | `X-Hlab-User-Id` |
| `--auth-username-header` | Trusted header containing the operator username | `X-Hlab-Username` |
| `--auth-display-name-header` | Trusted header containing the operator display name | `X-Hlab-Display-Name` |
| `--auth-email-header` | Trusted header containing the operator email | `X-Hlab-Email` |
| `--auth-groups-header` | Trusted header containing operator groups | `X-Hlab-Groups` |
| `--auth-roles-header` | Trusted header containing operator roles | `X-Hlab-Roles` |
| `--auth-scopes-header` | Trusted header containing operator scopes | `X-Hlab-Scopes` |
| `--auth-method-header` | Trusted ForwardAuth assertion for bearer-authenticated API requests | `X-Hlab-Auth-Method` |

Header mappings may also be set in `[markata-go.builder_admin.auth.headers]` or with
`MARKATA_GO_BUILDER_ADMIN_AUTH_HEADERS_*` environment variables. Explicit CLI flags override
environment and file configuration. See [Builder Admin](/docs/guides/deployment/builder-admin/)
for a complete ForwardAuth and Authentik example.

#### Examples

```bash
# Run locally against mounted source and site paths
markata-go builder-admin \
  --config /data/source/markata-go.toml \
  --source-dir /data/source \
  --release-dir /data/site \
  --cache-mount /data/cache \
  --fast \
  --watch

# Add a scheduled reader refresh that enqueues a build when complete
markata-go builder-admin \
  --refresh-task 'reader-update|30m|true|markata-go|--config|/data/source/markata-go.toml|reader|update'
```

#### Exit Codes

| Code | Description |
|------|-------------|
| `0` | Build completed, including builds that report content errors (see [Content diagnostics](#content-diagnostics)) |
| `1` | Build failed (configuration error, plugin error, etc.) |
| `2` | No content files found |

#### Build Process

The build command executes the full 9-stage lifecycle:

1. **Configure** - Load and merge configuration
2. **Validate** - Validate configuration settings
3. **Glob** - Discover content files
4. **Load** - Parse markdown files and frontmatter
5. **Transform** - Pre-render processing (wikilinks, jinja-md, etc.)
6. **Render** - Convert markdown to HTML
7. **Collect** - Build feeds and collections
8. **Write** - Output files to disk
9. **Cleanup** - Release resources

When `--verbose` is enabled, build output includes per-stage timing to highlight slow stages.
`--fast` keeps the same HTML output path but skips minification, CSS purge, Tailwind rebuilds,
and Pagefind indexing for a tighter dev loop.

Successful builds also print a compact benchmark summary with:

- estimated wall-time spent on CPU work, network wait, disk read wait, disk write wait, and idle time
- the slowest lifecycle hotspots so you can spot expensive plugins quickly
- the slowest outbound HTTP requests so network-bound plugins stop hiding in aggregate wait time

For deeper analysis:

- `markata-go build --benchmark-json=benchmark.json` writes machine-readable benchmark data to a file
- `markata-go build --benchmark-json=-` writes only the benchmark JSON to stdout
- `markata-go build --benchmark-summary-json=/tmp/benchmark.json` writes timing and aggregate content statistics without the large per-content entry matrix
- `markata-go build -v --benchmark-detailed` adds per-stage resource summaries to the build footer

When requests are present, the footer prints the 10 slowest network waits with stage, plugin, method, sanitized URL, duration, and either HTTP status or the request error.

The resource profile is approximate. It is intended for local hotspot hunting, not precise system profiling.

`--dag` on `build`, `serve`, and `builder-admin`, and the `MARKATA_GO_DAG`
environment variable, are deprecated no-ops: the DAG executor was retired in
v0.17.0. They print one warning to stderr and do not change the build. See
[[docs/guides/dag-builds|the deprecation notice]].

---

### reader

Refresh the cached external feed data used by the `/reader/` page without running a build.

#### Usage

```bash
markata-go reader update
```

##### Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--concurrency` | Override feed refresh concurrency for this run | config value, else `5` |

#### Subcommands

##### update

Fetch all configured blogroll feeds and rewrite the on-disk reader cache so the next build can reuse fresh reader data.

This command does not render pages or write site output. It only updates the external feed cache used by the blogroll and reader features.

#### Examples

```bash
# Refresh reader cache using the auto-discovered config
markata-go reader update

# Refresh reader cache with higher parallelism for this run
markata-go reader update --concurrency 12

# Refresh reader cache using a specific config file
markata-go reader update -c production.toml
```

#### Notes

- requires `[markata-go.blogroll] enabled = true`
- requires at least one `[[markata-go.blogroll.feeds]]` entry
- bypasses normal cache age checks so it can fetch fresh remote feed data immediately
- reuses stale cached feed data on fetch failures when available

---

### editor

The editor accepts `--port` (`-p`) to select its HTTP port. When a port is occupied,
`editor` and `serve` suggest a rerun command. In an interactive terminal, Enter
accepts an available port; `q` followed by Enter or Ctrl+C cancels.


Run the browser-based Go Markdown editor against a selected workspace.

#### Usage

```bash
markata editor [flags]
```

The editor uses Markata's Go renderer and LSP in the same process. It binds to
loopback by default and prints its local URL. The file tree opens discovered
workspace sources, which can be edited and saved from the browser. Each file
has its own address, `/edit/<path>` (for example
`http://127.0.0.1:8766/edit/posts/hello.md`), and Back and Forward move between
the files you opened. See
[Open a file by URL](/docs/guides/go-workbench/#open-a-file-by-url).

#### Flags

| Flag | Description | Default |
| --- | --- | --- |
| `--workspace` | Markdown workspace used for language assistance | `.` |
| `--listen` | HTTP listener address; non-loopback requires hosted auth | `127.0.0.1:8766` |
| `--public-origin` | Canonical HTTPS origin for hosted Hlab ForwardAuth | None |
| `--trusted-proxy-cidr` | Trusted reverse proxy source range; repeatable | None |
| `--required-scope` | App-specific Hlab writer scope required on every request | None |
| `--git-publisher-socket` | Unix socket for hosted Git readiness and push operations | None |
| `--port`, `-p` | HTTP port (overrides the port in `--listen`) | `8766` |

#### Examples

```bash
# Open the editor for the current workspace
markata editor

# Select a site workspace
markata editor --workspace ~/sites/blog

# Change the local port
markata editor --listen 127.0.0.1:8767
```

The listener accepts only `localhost` or a loopback IP address by default.
Non-loopback addresses require hosted Hlab ForwardAuth configuration with all
three settings: `--public-origin`, one or more `--trusted-proxy-cidr` values,
and `--required-scope`. The origin must be canonical HTTPS, and the scope must
be app-specific. Example:

```bash
markata editor --workspace /data/source --listen 0.0.0.0:8766 \
  --public-origin https://edit.example.com \
  --trusted-proxy-cidr 10.42.0.0/24 \
  --required-scope markata-editor:admin
```

The app checks every request against the configured proxy peer, Host, forwarded
Hlab user ID, and exact required scope. See the
[Go editor guide](/docs/guides/go-workbench/) for the Hlab Auth route contract,
browser behavior, and LSP completions.

---

### serve

Start a development server with live reload support.

#### Usage

```bash
markata-go serve [flags] [markdown-file]
```

Pass a Markdown file to serve only that page at `/`, using the same single-file mode as `build`. Every rebuild stays in single-file mode.

#### Flags

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--port` | `-p` | Port to listen on | `8000` |
| `--host` | | Host address to bind to | `localhost` |
| `--bind` | | Address to listen on (alias for `--host`) | `localhost` |
| `--dag` | | Use the experimental serial DAG executor for initial builds and rebuilds | `false` |
| `--admin` | | Explicitly enable the local Control Center on loopback | Loopback default |
| `--no-admin` | | Disable the local Control Center | `false` |
| `--no-tui` | | Use line-oriented output | `false` |
| `--watch` | | Enable file watching and auto-rebuild | `true` |
| `--no-watch` | | Disable file watching (legacy, overrides --watch) | `false` |
| `--fast` | | Skip minification/CSS purge, Tailwind rebuilds, Pagefind indexing, and disable blogroll/mentions | `false` |
| `--incremental` | | Reuse unchanged posts and dependencies while keeping normal output processing | `false` |
| `--verbose` | `-v` | Enable verbose logging | `false` |

#### Examples

```bash
# Serve on default port (localhost:8000)
markata-go serve

# Serve on a custom port
markata-go serve -p 3000
markata-go serve --port 3000

# Bind to all network interfaces (accessible from other devices)
markata-go serve --host 0.0.0.0

# Disable the local Control Center on a loopback listener
markata-go serve --no-admin

# Explicitly enable file watching (default behavior)
markata-go serve --watch

# Serve without file watching
markata-go serve --watch=false
markata-go serve --no-watch

# Serve with production-style incremental rebuilds
markata-go serve --incremental

# Serve with verbose logging
markata-go serve -v

# Combine options
markata-go serve -p 8080 --host 0.0.0.0 -v
```

#### Features

- **Automatic rebuild**: File changes trigger a rebuild automatically
- **Live reload**: Connected browsers refresh when content changes
- **Static file serving**: Serves the output directory
- **MIME type detection**: Correct content types for all file types
- **Immediate serve**: Server starts before the initial build completes
- **Local Control Center**: `http://localhost:8000/_markata/` is available by default on loopback. A non-loopback bind leaves it disabled. `--admin` is rejected there, and `--admin --no-admin` is invalid. The TUI shows `⚙ Admin`; press `a` to open it in a browser.
- **Build status banner**: Shows build progress and errors during serve
- **Early 404**: Minimal 404 is served until the generated 404.html exists
- **Incremental mode**: `serve --incremental` rebuilds only changed posts and dependents while retaining minification, CSS purging, Tailwind, redirects, and Pagefind processing
- **Fast mode**: `serve --fast` rebuilds only changed posts and dependents, but skips production output steps for iteration speed
- **Bake theme**: the theme picker gains a **Bake** button that writes your current palette, style, and font (and text size or color mode when you picked them) into `[markata-go.theme]`. It edits the config file (including `include`d files) that already holds the theme, keeping comments, then rebuilds. It never writes your global `~/.config/markata-go/config.toml`. Only `serve` offers it. See [Themes Guide](/docs/guides/themes/#baking-a-look-into-your-config).
- **Settings sidebar**: a gear button at the bottom left (or `Alt+,`) opens a sidebar with every config setting, its current value, and its description. Changes preview live on the site right away without touching your files; click **Bake** to review a diff and write them into the config file that owns each one, or **Reset** to discard them. **Reset to default** removes a setting from your config. Settings with fixed values are dropdowns, and invalid values are rejected. Previews build into `.markata/serve-preview/` so your main build cache is kept. Only `serve` shows it. See [Configuration Guide](/docs/guides/configuration/#edit-settings-while-serving).
- **Local only**: the settings and Bake endpoints accept requests only from the machine running `serve` (a loopback client address). With `--host 0.0.0.0`, other devices can browse the site but cannot change your config.

#### Development Workflow

```bash
# Terminal 1: Start the server
markata-go serve -v

# The server will:
# - Start serving at http://localhost:8000 immediately
# - Build your site in the background
# - Watch for file changes
# - Rebuild and reload on changes
```

---

### tui

Interactive terminal UI for browsing and managing your markata site. Inspired by [k9s](https://k9scli.io/).

#### Usage

```bash
markata-go tui [flags]
```

#### Description

The TUI provides a keyboard-driven interface for exploring your site's posts, tags, and feeds. It features a k9s-style table layout with filtering, sorting, and quick actions.

#### Views

The TUI has three main views, accessible via number keys:

| Key | View | Description |
|-----|------|-------------|
| `1` | Posts | Browse all posts in a table |
| `2` | Tags | View and filter by tags |
| `3` | Feeds | View configured feeds |

#### Global Keybindings

These keys work in all views:

| Key | Action |
|-----|--------|
| `1`, `2`, `3` | Switch between views |
| `/` | Enter filter mode |
| `Esc` | Clear filter / exit current mode |
| `?` | Show help |
| `q`, `Ctrl+C` | Quit |

#### Posts View

The posts view displays all posts in a table with columns for title, date, word count, tags, and path.

##### Posts Keybindings

| Key | Action |
|-----|--------|
| `↑`/`↓`, `j`/`k` | Navigate up/down |
| `Enter` | View post details |
| `e` | Edit post in $EDITOR |
| `s` | Open sort menu |
| `/` | Filter posts |

##### Post Detail View

Press `Enter` on any post to see its full details including:
- Title, path, and date
- Published status and tags
- Word count and description
- Content preview

Press `Esc` to return to the post list, or `e` to edit the post.

#### Sorting

Press `s` in the posts view to open the sort menu:

| Sort Option | Description |
|-------------|-------------|
| Date | Sort by post date (default) |
| Title | Sort alphabetically by title |
| Word Count | Sort by word count |
| Path | Sort by file path |

Use `a` for ascending order, `d` for descending order.

#### Filtering

Press `/` to enter filter mode. Type a filter expression and press `Enter` to apply.

##### Filter Expression Examples

```
published==true           # Only published posts
tags contains "go"        # Posts tagged with "go"  
date > "2024-01-01"       # Posts after a specific date
title startswith "How"    # Titles starting with "How"
```

See [Filter Expressions](/docs/guides/feeds/#filtering-posts) for the complete filter syntax.

#### Feeds View

The feeds view displays all configured feeds with:
- Feed name
- Number of posts in the feed
- Filter expression used
- Output path

#### Environment Variables

| Variable | Description |
|----------|-------------|
| `EDITOR` | Primary editor for `e` key (falls back to `vim`) |
| `VISUAL` | Secondary editor if `EDITOR` is not set |

#### Examples

```bash
# Launch the TUI
markata-go tui

# The TUI will display your posts in a table format
# Use j/k to navigate, Enter to view details, e to edit
```

---

### list

List posts, tags, or feeds in table, JSON, CSV, or path-only formats.

#### Usage

```bash
markata-go list posts [flags]
markata-go list tags [flags]
markata-go list feeds [flags]
markata-go list feeds posts <feed>
```

#### Shared Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--format` | Output format: `table`, `json`, `csv`, `path` | `table` |
| `--sort` | Sort field (varies by subcommand) | posts: `date`, tags: `count`, feeds: `name` |
| `--order` | Sort order: `asc` or `desc` | posts/tags: `desc`, feeds: `asc` |

#### Posts Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--filter` | Filter expression for posts | none |
| `--feed` | Limit posts to a feed by name | none |

#### Examples

```bash
# List posts as a table
markata-go list posts

# Path-only output for piping
markata-go list posts --format path

# List tags as JSON
markata-go list tags --format json

# List feeds as CSV
markata-go list feeds --format csv

# List posts for a feed
markata-go list posts --feed blog

# List posts for a feed
markata-go list feeds posts blog

# List post paths for a feed
markata-go list feeds posts blog --format path
```

#### Status column

`list posts` shows a `STATUS` column (`status` in JSON, the last column in
CSV): `published`, `future` (published with a date after now), `draft`,
`unpublished`, or `skipped`.

#### Files that cannot be listed

A file with broken frontmatter or an unparseable date does not stop the
listing. `list` prints the other posts and reports each skipped file on
stderr, in path order:

```text
Skipped posts/a-bad-date.md: invalid date: unable to parse date: 24/12/2026
Skipped posts/broken.md: invalid frontmatter: yaml: line 3: found unexpected end of stream
2 files could not be listed; run 'markata-go lint' for details.
```

#### Cache

`list` and `tui` use a persistent cache at `.markata/cache/list.json`. Delete this file to force a full refresh.

---

### search

Full-text search across post content, titles, descriptions, and tags. Uses a bleve full-text index for BM25-ranked results with optional fuzzy matching.

#### Usage

```bash
markata-go search <query> [flags]
```

`markata-go search query <query>` (alias `search run`) is the same command and
accepts the same flags. Use it when the query is also a subcommand name, such
as `build-index`.

#### Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--format` | Output format: `table`, `json`, `csv`, `path` | `table` |
| `--sort` | Sort field: `score`, `date`, `title`, `words`, `path`, `reading_time`, `tags` | `score` |
| `--order` | Sort order: `asc` or `desc` | `desc` |
| `--filter` | Additional filter expression to narrow results | none |
| `--fields` | Fields to search: `title,content,description,tags` (default: all) | all |
| `--fuzzy` | Enable fuzzy matching (tolerates typos) | `false` |
| `--limit` | Maximum number of results (0 = no limit) | `0` |

#### Examples

```bash
# Search for posts about golang (BM25-ranked)
markata-go search golang

# Search with JSON output for scripting
markata-go search "error handling" --format json

# Search with a filter and limit
markata-go search docker --filter "published == True" --limit 10

# Search only in titles and tags
markata-go search golang --fields title,tags

# Fuzzy search (tolerates typos like "tutoral" → "tutorial")
markata-go search tutoral --fuzzy

# Search and sort by date instead of relevance
markata-go search cli --sort date --order desc

# Get matching file paths for piping
markata-go search kubernetes --format path

# Combine filter expressions with search
markata-go search tutorial --filter '"go" in tags and date >= "2024-01-01"'
```

#### Search Behavior

- Uses bleve full-text index with BM25 ranking (results sorted by relevance by default)
- Falls back to substring matching if the bleve index cannot be built
- Index is cached at `.markata/cache/search.bleve` and rebuilt when content changes
- Combines with `--filter` to narrow results before searching (filter applied first)
- Table output shows relevance scores when using ranked search
- `--fuzzy` enables edit-distance matching for typo tolerance
- **Synonym expansion** is enabled by default — searching "land" also finds posts about "shore" (powered by a bundled WordNet thesaurus with 10,000+ synonym groups)
- **Privacy-safe** — private posts are searchable by public metadata, while their body content and media remain excluded from search

---

### search build-index

Build a reusable bleve index artifact without starting the search server.

#### Usage

```bash
markata-go search build-index [flags]
```

#### Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--index-dir` | Directory to write the bleve index | `.markata/cache/search.bleve` |
| `--hash-path` | Path for the content hash file | `.markata/cache/search.hash` |
| `--index-name` | Named index suffix inside the default cache directory | `""` |
| `--force` | Rebuild even if content hash is unchanged | `false` |

#### Examples

```bash
# Build the default cached index
markata-go search build-index

# Build a reusable artifact at a custom path
markata-go search build-index --index-dir /data/search.bleve --hash-path /data/search.hash

# Build a named index alongside other local indexes
markata-go search build-index --index-name server --force
```

#### Behavior

- Loads the site content the same way as `markata-go search`
- Writes or refreshes a bleve index on disk
- Intended for CI, builder jobs, and future read-only search server deployments

---

### search-server

Start a standalone bleve-backed search API server.

#### Usage

```bash
markata-go search-server [flags]
```

#### Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--port` | Port to listen on | `3001` |
| `--host` | Host to bind to | `localhost` |
| `--mode` | Server mode: `runtime-index`, `watch-content`, or `read-only-index` | `runtime-index` |
| `--index-dir` | Directory of the bleve index | runtime default |
| `--hash-path` | Path for the content hash file in runtime-index mode | runtime default |
| `--index-name` | Named index suffix inside the default cache directory | `server` |
| `--rebuild-index` | Force a rebuild in runtime-index mode | `false` |
| `--watch-debounce` | Debounce duration for watch-content reloads | `750ms` |

#### Examples

```bash
# Start the search API server
markata-go search-server

# Start on a custom port
markata-go search-server --port 8081

# Start in watch mode
markata-go search-server --mode watch-content

# Serve a prebuilt index artifact without loading content
markata-go search-server --mode read-only-index --index-dir /data/search.bleve

# Query the API
curl "http://localhost:3001/api/search?q=golang&fuzzy=true&limit=10"
curl "http://localhost:3001/api/search?q=docker&tags=devops&from=2024-01-01"
```

#### API Parameters

| Parameter | Description | Default |
|-----------|-------------|---------|
| `q` | Search query (required) | — |
| `fuzzy` | Enable fuzzy matching (`true`/`false`) | `false` |
| `limit` | Max results | `20` |
| `tags` | Comma-separated tag filter | none |
| `from` | Date range start (`YYYY-MM-DD`) | none |
| `to` | Date range end (`YYYY-MM-DD`) | none |

#### Search API Behavior

- Returns JSON with `query`, `total`, `results` fields
- Private post content is never searchable — only metadata (title, description, tags)
- CORS follows `search.bleve.cors_origins`
- Also available at the configured endpoint during `markata-go serve`
- Health check at `/health`

#### Modes

- `runtime-index` loads site content and builds or refreshes a local bleve index
- `watch-content` reloads content and refreshes the local index when source files change
- `read-only-index` opens an existing prebuilt index without loading or rebuilding site content

#### Configuration

```toml
[markata-go.search]
backend = "bleve"           # "pagefind" (default) or "bleve"
endpoint = "/api/search"    # API endpoint path

[markata-go.search.bleve]
endpoint = "https://search.example.com/api/search"  # Optional remote endpoint for navbar client
fuzzy = false               # Default fuzzy matching
limit = 20                  # Default result limit
max_limit = 100             # Maximum allowed limit
cors_origins = ["*"]        # Allowed CORS origins
```

---

### init

Initialize a new markata-go project with interactive setup.

#### Usage

```bash
markata-go init [flags]
```

#### Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--force` | Overwrite existing files | `false` |
| `--plain` | Use plain text prompts instead of the TUI wizard | `false` (auto-detected) |

#### Examples

```bash
# Start interactive project setup (uses TUI wizard when available)
markata-go init

# Overwrite existing configuration
markata-go init --force

# Use plain text prompts (for scripts or non-TTY environments)
markata-go init --plain
```

#### Interactive Flow

The `init` command provides a rich TUI (Text User Interface) wizard powered by [charmbracelet/huh](https://github.com/charmbracelet/huh) for an enhanced user experience. The wizard automatically falls back to plain text prompts when:

- The `--plain` flag is specified
- stdin is not a TTY (e.g., when piping input or running in CI)

**TUI Mode Features:**
- Searchable palette selection
- Multi-select for features
- Form validation
- Styled using your site's configured palette (for existing projects)
- Post format prompts include optional ANSI terminal output

**Plain mode example:**

```
$ markata-go init --plain

Welcome to markata-go!

Site title [My Site]: My Awesome Blog
Description [A site built with markata-go]: A blog about things
Author []: Your Name
URL [https://example.com]: https://myblog.com

Creating project structure...
  ✓ Created posts/
  ✓ Created static/
  ✓ Created markata-go.toml

Create your first post? (Y/n): y
Post title [Hello World]: My First Post

  Created posts/my-first-post.md

Done! Run 'markata-go serve' to start.
```

The final hint names the command you ran, so `markata init` ends with
`Run 'markata serve'`.

#### What Gets Created

The command creates:

1. **markata-go.toml** - Configuration file with your site settings
2. **posts/** - Directory for your blog posts
3. **static/** - Directory for static assets (images, CSS, etc.)
4. **(Optional) First post** - `posts/<slug>.md`, titled with your answer to the post-title prompt and published

---

### new

Create a new content file with frontmatter template.

#### Usage

```bash
markata-go new [title] [flags]
```

#### Arguments

| Argument | Description | Required |
|----------|-------------|----------|
| `title` | Content title, or an HTTP(S) destination URL for `link` and its aliases | No (prompted if not provided) |

#### Flags

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--template` | `-t` | Content template to use | `post` |
| `--list` | `-l` | List available templates | `false` |
| `--dir` | | Directory to create the content in (overrides template) | Template's default |
| `--draft` | | Create as a draft | `false` |
| `--tags` | | Comma-separated list of tags | `""` |
| `--plain` | | Use plain text prompts instead of TUI wizard | `false` |
| `--title` | | Explicit title override, including URL-first link posts | `""` |

The global `--no-input` flag disables prompts and the TUI.
Explicit flags take priority over metadata, inferred values, and wizard values.

Every template and creation mode writes a `date` and an explicit `published` value.
An absent, null, or blank date becomes the current local date as `YYYY-MM-DD`.
An explicit starter date remains unchanged.
Publication defaults to `true`, but starter drafts and unpublished settings remain in effect.
The `--draft` flag overrides those publication settings.

Every built-in template writes the title as a double-quoted YAML string, for
example `title: "Ben's \"Big\": Day #1"`. The `link` template creates an
unpublished post (`published: false`) so you can review its details first;
pass `--draft=false` to publish it immediately.

If the new file is outside the site's `glob.patterns`, the build would skip it,
so `new` prints a warning with the pattern to add:

```text
Warning: docs/getting-started.md is not matched by the configured glob patterns ["pages/**/*.md" "posts/**/*.md"], so builds will skip it.
  Add "docs/**/*.md" to [markata-go.glob] patterns, or create the file with --dir inside a matched directory.
```

`config init` includes `docs/**/*.md` in its default patterns, so the `docs`
template works on a new site.

#### Built-in Templates

| Template | Directory | Description |
|----------|-----------|-------------|
| `post` | `pages/post/` | Blog posts with standard frontmatter |
| `page` | `pages/` | Static pages |
| `docs` | `docs/` | Documentation pages |
| `article` (`blog-post`, `essay`, `tutorial`) | `pages/article/` | Long-form article content |
| `note` (`thought`, `status`, `tweet`) | `pages/note/` | Short note and micro-post content |
| `ping` | `pages/ping/` | Short ping posts |
| `photo` (`shot`, `shots`, `image`, `gallery`) | `pages/photo/` | Image-focused posts |
| `video` (`clip`, `cast`, `stream`) | `pages/video/` | Video posts |
| `link` (`bookmark`, `til`, `stars`) | `pages/link/` | Link and bookmark posts |
| `quote` (`quotation`) | `pages/quote/` | Quote posts with attribution |
| `guide` (`series`, `step`, `chapter`) | `pages/guide/` | Guides and multi-part content |
| `inline` (`gratitude`, `micro`) | `pages/inline/` | Inline feed-first content |
| `contact` (`character`, `person`) | `pages/contact/` | Profile/contact pages |
| `author` | `pages/author/` | Author profile pages |

#### Examples

```bash
# Create a new post (creates pages/post/my-first-post.md)
markata-go new "My First Post"

# Use a different template
markata-go new "About" --template page
# Creates: pages/about.md

markata-go new "Getting Started" -t docs
# Creates: docs/getting-started.md

# List available templates
markata-go new --list

# Override the template's directory
markata-go new "Hello World" --template post --dir blog
# Creates: blog/hello-world.md

# Create as a draft (opt-in, default is published)
markata-go new "Work in Progress" --draft
# Creates: pages/post/work-in-progress.md with draft: true

# Create as published (default behavior)
markata-go new "Ready to Publish"
# Creates: pages/post/ready-to-publish.md with draft: false, published: true

# Create with tags
markata-go new "Go Tutorial" --tags "go,tutorial,programming"
# Creates: pages/post/go-tutorial.md with tags: ["go", "tutorial", "programming"]

# Create content in another site from any directory
markata-go --site-dir ~/sites/blog new "Release notes" --no-input

# Interactive mode (no arguments) - launches TUI wizard
markata-go new
# TUI wizard prompts for: template, title, directory, tags, privacy, authors

# Interactive mode with plain text prompts (no TUI)
markata-go new --plain
```

#### URL-first Link Posts

```bash
# Fetch the title, description, and preview image
markata new --template link 'https://example.com/my-article'

# Supply an explicit title for noninteractive creation
markata new --template link 'https://example.com/my-article' --title 'My article' --tags 'reading' --draft --no-input
```

For `link` and its aliases (`bookmark`, `til`, `stars`), an HTTP(S) argument identifies the destination URL.
Existing non-URL title arguments still work.
Other templates keep their existing behavior.
The post preserves the entered URL, even after redirects or canonical metadata.
Invalid URLs produce an actionable error.

Metadata lookup has a bounded timeout and response size.
A usable `og:title` becomes the title automatically.
Empty, URL-only, and hostname-only titles are not trusted.
An explicit `--title` always wins.

YouTube video links use YouTube's official oEmbed endpoint before HTML metadata.
Watch, `youtu.be`, mobile, and Shorts URLs support this lookup.
A usable oEmbed title is trusted, and its thumbnail supplies the preview image.
The description remains optional because YouTube oEmbed does not supply one.
If oEmbed fails, the command warns and tries HTML metadata.
If both lookups fail, the suggested title includes the video ID instead of `watch`.
Both lookups share the timeout and keep the response-size limit.

Without a trusted title or `--title`, interactive creation asks you to confirm or replace a suggestion.
Suggestions use this order:

1. Twitter metadata
2. HTML title
3. Main heading
4. Decoded URL slug
5. Hostname

Every suggestion from these sources requires confirmation.
Relative preview images resolve against the fetched page URL.
A missing description or image does not prevent creation, and Markata does not invent either field.
Starter defaults remain intact unless metadata or explicit input replaces a field.

If metadata lookup fails, the command warns and continues with manual fields.
Without a terminal, or with `--no-input`, a missing trusted or explicit title causes an error before any file is written.
The error includes a copy-pastable command with a suggested `--title` override.
That command preserves the destination URL and your explicit flags.

#### Template System

Templates control the default frontmatter and output directory for new content.

**Template Discovery:**

1. **Built-in templates** - `post`, `page`, `docs`, `article`, `note`, `photo`, `video`, `link`, `quote`, `guide`, `inline`, `contact`, and `author` are always available
2. **Config templates** - Defined in `markata-go.toml` under `[content_templates]`
3. **File templates** - Markdown files in `content-templates/` directory

Built-in content types with aliases are shown in `markata-go new --list` as `type (aka: alias1, alias2)`. You can also pass those aliases directly to `--template`. Ping is a separate content type and defaults to `pages/ping/`; Note defaults to `pages/note/`.

**Configuration Example:**

```toml
[markata-go.content_templates]
directory = "content-templates"

[markata-go.content_templates.placement]
post = "blog"       # Override: posts go to blog/
page = "pages"
docs = "documentation"

[[markata-go.content_templates.templates]]
name = "tutorial"
directory = "tutorials"
body = "## Prerequisites\n\n## Steps\n\n## Summary"

[markata-go.content_templates.templates.frontmatter]
templateKey = "tutorial"
series = ""
```

**File Template Example:**

Create `content-templates/recipe.md`:

```markdown
---
templateKey: recipe
_directory: recipes
prep_time: ""
cook_time: ""
servings: 4
---

## Ingredients

-

## Instructions

1.
```

The `_directory` field in frontmatter sets the output directory (removed from generated content).

The same Markdown starter files are available to the interactive TUI and web
workbench. Starter metadata may include `starter.name`,
`starter.description`, and `starter.aliases`; this mapping is for discovery
and does not become page frontmatter. Use
`{{title}}`, `{{slug}}`, `{{date}}`, and `{{datetime}}` for shared substitutions
in frontmatter values and body text. See the [content starters guide](/docs/guides/content-starters/)
for an example and the [starter specification](https://github.com/WaylonWalker/markata/blob/main/spec/spec/CONTENT_TEMPLATES.md)
for compatibility and precedence rules.

#### Interactive Mode

When called without a title argument (or no arguments at all), the command launches an
interactive TUI wizard powered by [charmbracelet/huh](https://github.com/charmbracelet/huh).

The wizard selects the template first.
For links, it asks for the URL before the title, then fetches metadata.
Without a trusted title or `--title`, the wizard asks you to confirm or enter a title.
**Create** is the default action after lookup and any required title confirmation.
The optional **Edit details** action exposes the title, description, image, directory, tags, privacy, and authors.
Explicit flags take priority in the wizard.

For other templates, the wizard keeps the existing fields:

1. **Template selection** - Pick from built-in, config, and file-based templates
2. **Title** - Enter the post title
3. **Directory** - Choose from existing directories or enter a custom one, with config-driven defaults per template type
4. **Tags** - Select from existing site tags and/or type custom tags
5. **Privacy** - Mark the post as private
6. **Authors** - If multiple authors are configured, choose whether to use the default or select specific authors
7. **Summary** - Review all choices before creating the file

```
$ markata-go new

? Select a template
  > post - Blog post (pages/post/)
    page - Static page (pages/)
    docs - Documentation (docs/)

? Title: My New Post
? Select a directory: pages/post (default)
? Select tags: [go, tutorial]
? Make this post private? No
? Create my-new-post.md in pages/post/? Yes

Created: pages/post/my-new-post.md
```

**Plain text mode:** Use `--plain` or pipe input to get simple text prompts instead of the TUI.
Falls back automatically when stdin is not a TTY.
URL-first links use the same title-confidence rules in plain text mode.
Without a terminal, supply `--title` if no trusted title is available.

#### Generated File

`markata-go new "My First Post" --tags "go,tutorial"` creates
`pages/post/my-first-post.md` with template-specific frontmatter:

```markdown
---
date: "2024-01-15"
published: true
tags:
    - go
    - tutorial
template: post
title: "My First Post"
---

Write your content here...
```

`--draft` writes `published: false` and `draft: true`. Fields that a starter
defines, or that you set in the interactive wizard, are added as well.

The generated body does not include a starter H1. markata-go renders the page title from frontmatter, so content should start with regular body text or an `##` heading.

No `slug` field is written: the page URL comes from the file path. The file
name is generated from the title by:
- Converting to lowercase
- Replacing spaces with hyphens
- Removing special characters

---

### lint

Lint markdown files for common issues that can cause build failures.

#### Usage

```bash
markata-go lint [files...] [flags]
```

#### Arguments

| Argument | Description | Required |
|----------|-------------|----------|
| `files` | Glob patterns or file paths to lint | Yes |

#### Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--dry-run` | Show which files would be checked without linting | `false` |
| `--fix` | Automatically fix detected issues | `false` |

#### Detected Issues

The linter checks for these common problems:

| Issue | Severity | Auto-fixable | Description |
|-------|----------|--------------|-------------|
| `duplicate-key` | Error | Yes | Duplicate YAML keys in frontmatter |
| `invalid-date` | Error for the date or modified-date field the build reads; warning for shadowed aliases and other date fields | Yes | Dates the build cannot parse. An unparseable `date` excludes the page, so `lint` exits 1. |
| `missing-alt-text` | Warning | Yes | Image links without alt text `![]()` |
| `protocol-less-url` | Warning | Yes | URLs starting with `//` instead of `https://` |
| `encryption-key-policy` | Error | No | Missing or weak encryption keys that a private post needs. A site without private posts is not checked. |

#### Examples

```bash
# Lint all markdown files in posts directory
markata-go lint posts/*.md

# Lint with glob pattern (recursive)
markata-go lint 'posts/**/*.md'

# Lint multiple patterns
markata-go lint posts/*.md pages/*.md docs/**/*.md

# Lint and auto-fix issues
markata-go lint posts/*.md --fix

# Lint a specific file
markata-go lint posts/hello-world.md

# Lint with verbose output
markata-go lint posts/*.md -v
```

#### Output Format

```
posts/example.md:
  error [line 5]: duplicate key 'title' (first occurrence at line 2)
  error [line 3]: invalid date format for 'date': unable to parse date: 2020-1-15; the page is excluded from the build
  warning [line 12, col 1]: image link missing alt text

✗ 5 file(s) linted, 3 issue(s) in 1 file(s)
```

#### Auto-fix Behavior

When `--fix` is enabled:

| Issue | Fix Applied |
|-------|-------------|
| `duplicate-key` | Keeps last occurrence, removes earlier duplicates |
| `invalid-date` | Pads single-digit months/days (e.g., `2020-1-5` → `2020-01-05`) |
| `missing-alt-text` | Adds placeholder alt text: `![]()` → `![image]()` |
| `protocol-less-url` | Adds HTTPS protocol: `//example.com` → `https://example.com` |

#### Exit Codes

| Code | Description |
|------|-------------|
| `0` | No errors found (warnings are allowed) |
| `1` | Errors found (or file read errors) |

#### Use Cases

**Migration from Python markata:**
```bash
# Find and fix common issues when migrating content
markata-go lint content/**/*.md --fix
```

**CI/CD integration:**
```bash
# Fail CI if markdown has errors
markata-go lint posts/**/*.md || exit 1
```

**Pre-commit hook:**
```bash
#!/bin/bash
markata-go lint $(git diff --cached --name-only -- '*.md')
```

---

### config

Configuration management commands for viewing, validating, and initializing configuration.

#### Usage

```bash
markata-go config <subcommand> [flags]
```

Running `markata-go config` with no subcommand behaves like `markata-go config show`.

#### Subcommands

##### show

Display the resolved configuration after merging defaults, config file, and environment variables.

`config show` honors the root `--config` and `--merge-config` flags, so it reports the same effective configuration used by `build` and `serve`.

```bash
markata-go config show [flags]
```

| Flag | Description | Default |
|------|-------------|---------|
| `--format` | Output format: `yaml`, `json`, or `toml` | `yaml` |
| `--json` | Output as JSON | `false` |
| `--toml` | Output as TOML | `false` |
| (none) | Output as YAML | default |

**Examples:**

```bash
# Show config as YAML (default)
markata-go config show

# Show config as JSON
markata-go config show --json

# Show config as TOML
markata-go config show --toml

# Show config from specific file
markata-go config show -c production.toml

# Show config with merged overrides
markata-go config show -m fast.toml
```

Notes:

- `markata-go config` is equivalent to `markata-go config show`
- `--json` and `--toml` are shorthands for `--format json` and `--format toml`
- conflicting combinations such as `--json --toml` fail with usage error exit code `2`

##### get

Get a specific configuration value using dot notation for nested keys.

```bash
markata-go config get <key>
```

**Examples:**

```bash
# Get top-level value
markata-go config get output_dir
# Output: output

# Get nested value (list values print one item per line)
markata-go config get glob.patterns
# Output:
# pages/**/*.md
# posts/**/*.md

# Get deeply nested value
markata-go config get feed_defaults.items_per_page
# Output: 10

# Get from specific config file
markata-go config get url -c production.toml
# Output: https://example.com
```

Notes:

- Values are read directly from the config file; `config get` does not synthesize absent defaults.
- Keys are read from the `[markata-go]` table. If a key is only set at the top level of the file, `config get` prints it and warns that builds ignore it; move it under `[markata-go]`.
- Use an index for arrays of tables, for example `config get feeds[0].title`.
- Comments, including a trailing `# comment` after a value, do not affect the result.
- JSON values may be re-emitted for structured output.

##### set

Set a configuration value using dot notation for nested keys.

```bash
markata-go config set <key> <value>
```

**Examples:**

```bash
# Set a string value
markata-go config set url "https://example.com"

# Set an integer value
markata-go config set concurrency 4

# Set an array value (JSON syntax)
markata-go config set glob.patterns '["pages/**/*.md", "posts/**/*.md"]'
```

Notes:

- Values go under `[markata-go]`. Only a file with no `[markata-go]` table has a top-level key updated where it is, with a warning that builds ignore it. If the file has a `[markata-go]` table and a stray top-level copy of the key, the value goes into the table and the warning says the top-level line can be removed.
- `config set` refuses, and changes nothing, when a path would delete or retype existing settings: `feeds.title` when `feeds` is a list (use `feeds[0].title`), `title.sub` when `title` is a string, an index past the last entry, or a plain value over a table.
- Setting a string, boolean, number, or list of strings in TOML or YAML changes only that value: comments, blank lines, and key order stay. Other edits, such as `feeds[0].title`, also keep formatting in CGO-enabled builds.
- If a change can only be made by rewriting the whole file and the file has comments, the command stops. Rerun with `--reformat` (add `--backup` to keep a copy) to rewrite it without comments, or edit the file by hand.
- Floats keep full precision and stay floats; `'[1, 2]'` stays a list of integers.
- JSON is re-emitted with stable indentation.
- File permissions are preserved.

##### validate

Validate the configuration file and report any errors or warnings.

`config validate` honors the root `--config` and `--merge-config` flags.

```bash
markata-go config validate [flags]
```

| Flag | Short | Description |
|------|-------|-------------|
| `--config` | `-c` | Config file to validate |

**Examples:**

```bash
# Validate auto-discovered config, or built-in defaults if no config exists
markata-go config validate

# Validate specific config file
markata-go config validate -c production.toml
markata-go config validate -c custom.yaml

# Validate with merged overrides
markata-go config validate -m fast.toml
```

**Output:**

```
Configuration is valid: markata-go.toml

# Or with errors:
Errors:
  - output_dir: directory does not exist
  - glob.patterns: at least one pattern required
  - feeds[0].filter: invalid filter expression
```

##### init

Create a new configuration file with sensible defaults.

```bash
markata-go config init [filename] [flags]
```

| Flag | Description | Default |
|------|-------------|---------|
| `--force` | Overwrite existing config file | `false` |

**Examples:**

```bash
# Create markata-go.toml with defaults
markata-go config init

# Create YAML config
markata-go config init markata-go.yaml

# Create with specific name
markata-go config init site.toml

# Overwrite existing config
markata-go config init --force
```

The generated file puts every setting under the `[markata-go]` namespace
(`markata-go:` in YAML and JSON) and sets `glob.patterns` to
`["*.md", "pages/**/*.md", "posts/**/*.md", "docs/**/*.md"]`. Files written by older
versions used top-level tables such as `[glob]`, which the loader ignores; move
those settings under `[markata-go]` and `[markata-go.glob]`.

---

### aesthetic

Manage and inspect aesthetic presets for your site's visual styling.

#### Usage

```bash
markata-go aesthetic <subcommand>
```

#### Subcommands

##### list

List all available aesthetic presets.

```bash
markata-go aesthetic list
```

**Example Output:**

```
Available aesthetics:

  balanced    Default. Comfortable rounding, subtle shadows, normal spacing
  brutal      Sharp corners, thick borders, tight spacing, no shadows
  elevated    Generous rounding, layered shadows, generous spacing
  minimal     No rounding, maximum whitespace, no shadows, hairline borders
  precision   Subtle corners, compact spacing, hairline borders, minimal shadows
```

##### show

Display the details of a specific aesthetic preset.

```bash
markata-go aesthetic show <name>
```

**Arguments:**

| Argument | Description | Required |
|----------|-------------|----------|
| `name` | Name of the aesthetic to show | Yes |

**Examples:**

```bash
# Show details of the elevated aesthetic
markata-go aesthetic show elevated

# Show details of the brutal aesthetic
markata-go aesthetic show brutal
```

**Example Output:**

```
Aesthetic: elevated

Description: Generous rounding, layered shadows, generous spacing

Values:
  border_radius:    16px
  spacing_scale:    1.5
  border_width:     0px
  border_style:     none
  shadow_intensity: 0.6
  shadow_size:      lg
```

#### Available Aesthetics

| Aesthetic | Description |
|-----------|-------------|
| `balanced` | Default. Comfortable rounding, subtle shadows, normal spacing |
| `brutal` | Sharp corners, thick borders, tight spacing, no shadows |
| `elevated` | Generous rounding, layered shadows, generous spacing |
| `minimal` | No rounding, maximum whitespace, no shadows, hairline borders |
| `precision` | Subtle corners, compact spacing, hairline borders, minimal shadows |

See [[docs/guides/themes|Themes Guide]] for detailed aesthetic customization.

---

### palette

Manage, browse, and select color palettes for your site's theme.

#### Usage

```bash
markata-go palette <subcommand> [flags]
```

#### Subcommands

##### list

List all available palettes from built-in, user, and project sources.

```bash
markata-go palette list
markata-go palette list --variant dark
markata-go palette list --json
```

##### info

Show detailed information about a specific palette including colors, semantic mappings, and component colors.

```bash
markata-go palette info catppuccin-mocha
markata-go palette info catppuccin-mocha --json
```

##### pick

Open an interactive full-screen TUI to browse and select a palette with live color previews. Sets the chosen palette in your config by default.

```bash
# Pick and set in your config (default)
markata-go palette pick

# Only print the name without updating config
markata-go palette pick --no-set
```

**Flags:**

| Flag | Description |
|------|-------------|
| `--no-set` | Only print the palette name without updating the config file |

The picker shows a two-panel layout with a fuzzy-filterable palette list on the left and a live color swatch preview on the right. Type to filter, arrow keys to navigate, Enter to select, Esc to cancel.

**Composability:**

```bash
# View info for the palette you pick (without setting it)
markata-go palette info "$(markata-go palette pick --no-set)"
```

##### check

Check a palette for accessibility (WCAG contrast ratios).

```bash
markata-go palette check catppuccin-mocha
```

##### preview

Preview a palette's colors in the terminal.

```bash
markata-go palette preview catppuccin-mocha
```

##### new

Create a new custom palette interactively.

```bash
markata-go palette new my-brand
```

##### clone

Clone an existing palette as a starting point for customization.

```bash
markata-go palette clone catppuccin-mocha my-custom
```

##### export

Export a palette to different formats (CSS, SCSS, JSON).

```bash
markata-go palette export catppuccin-mocha --format css
```

##### fetch

Import a palette from [Lospec.com](https://lospec.com/palette-list).

```bash
markata-go palette fetch https://lospec.com/palette-list/sweetie-16.txt
```

See [[docs/guides/themes|Themes Guide]] for detailed palette customization.

---

## Environment Variables

markata-go configuration can be overridden using environment variables with the `MARKATA_GO_` prefix.

### Variable Naming Convention

Environment variables follow this pattern:
- Prefix: `MARKATA_GO_`
- Key names: UPPERCASE with underscores
- Nested keys: Use single underscore separation

### Common Variables

| Variable | Description | Example |
|----------|-------------|---------|
| `MARKATA_GO_OUTPUT_DIR` | Output directory | `dist` |
| `MARKATA_GO_URL` | Site base URL | `https://staging.example.com` |
| `MARKATA_GO_TITLE` | Site title | `My Staging Site` |
| `MARKATA_GO_CONCURRENCY` | Worker count (0=auto) | `4` |
| `MARKATA_GO_TEMPLATES_DIR` | Templates directory | `themes/custom/templates` |
| `MARKATA_GO_ASSETS_DIR` | Static assets directory | `assets` |

### Examples

```bash
# Build to a different directory
MARKATA_GO_OUTPUT_DIR=dist markata-go build

# Build for staging environment
MARKATA_GO_URL=https://staging.example.com markata-go build

# Limit concurrency for debugging
MARKATA_GO_CONCURRENCY=1 markata-go build -v

# Multiple overrides
MARKATA_GO_OUTPUT_DIR=dist \
MARKATA_GO_URL=https://prod.example.com \
markata-go build --clean

# In CI/CD pipelines
export MARKATA_GO_URL="${DEPLOY_URL}"
export MARKATA_GO_OUTPUT_DIR="build"
markata-go build --clean
```

### Override Precedence

Configuration values are resolved in this order (later sources override earlier):

1. Built-in defaults
2. Configuration file
3. Environment variables
4. Command-line flags

---

## Exit Codes

markata-go uses these common exit code patterns:

| Code | Name | Description |
|------|------|-------------|
| `0` | Success | Command completed successfully |
| `1` | Error | General error (configuration, plugin, I/O, etc.) |
| `2` | Usage / Command-specific | Invalid CLI usage such as unknown flags or missing args, or command-specific non-success states documented by that command |
| `130` | Interrupted | Command interrupted by user (Ctrl+C) |

### Using Exit Codes in Scripts

```bash
#!/bin/bash

# Build and check for success
if markata-go build --clean; then
    echo "Build successful!"
    rsync -av output/ user@server:/var/www/
else
    echo "Build failed with exit code $?"
    exit 1
fi
```

```bash
# Validate before deploying
markata-go config validate
if [ $? -eq 0 ]; then
    markata-go build --clean
fi
```

---

## Common Workflows

### Development

```bash
# Start development server
markata-go serve -v

# In another terminal, create new content
markata-go new "My New Post"
```

### Production Build

```bash
# Clean build for production
markata-go build --clean -v

# Or with environment-specific URL
MARKATA_GO_URL=https://example.com markata-go build --clean
```

### CI/CD Pipeline

```bash
#!/bin/bash
set -e

# Validate configuration
markata-go config validate

# Build with production settings
MARKATA_GO_URL="${DEPLOY_URL}" markata-go build --clean

# Deploy (example)
aws s3 sync output/ s3://my-bucket/ --delete
```

See [Deployment](/docs/guides/deployment/) for detailed deployment guides.

---

### migrate

Migrate from Python markata to markata-go. Analyzes configuration files, filter expressions, and templates for compatibility.

#### Usage

```bash
markata-go migrate [flags]
markata-go migrate config [flags]
markata-go migrate filter [expression]
markata-go migrate templates [path]
```

#### Flags

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--input` | `-i` | Input config file path | Auto-detect |
| `--output` | `-o` | Output config file path | None |
| `--dry-run` | `-n` | Show changes without writing | `false` |
| `--format` | `-f` | Output format (toml, yaml) | `toml` |
| `--json` | | Output results as JSON | `false` |
| `--report` | | Write migration report to file | `""` |

#### Subcommands

##### config

Migrate configuration file only.

```bash
markata-go migrate config -i markata.toml -o markata-go.toml
```

##### filter

Check and migrate filter expressions.

```bash
# Check a specific expression
markata-go migrate filter "published == 'True'"

# Check all filters in config
markata-go migrate filter
```

##### templates

Check template compatibility with pongo2.

```bash
markata-go migrate templates
markata-go migrate templates ./my-templates
```

#### Examples

```bash
# Full migration analysis
markata-go migrate

# Dry run to see what would change
markata-go migrate --dry-run

# Migrate and write output
markata-go migrate -o markata-go.toml

# Migrate from pyproject.toml
markata-go migrate -i pyproject.toml -o markata-go.toml

# Check a filter expression
markata-go migrate filter "templateKey in ['blog', 'til']"

# Check templates for compatibility
markata-go migrate templates
```

#### Exit Codes

| Code | Description |
|------|-------------|
| `0` | Migration successful, no issues |
| `1` | Migration completed with warnings |
| `2` | Migration has incompatibilities |
| `3` | Migration failed (invalid input) |

See [[docs/guides/migration|Migration Guide]] for detailed migration instructions.

---

### explain

Show detailed information about markata-go for AI agents and developers.

#### Usage

```bash
markata-go explain [topic]
```

#### Arguments

| Argument | Description | Required |
|----------|-------------|----------|
| `topic` | The topic to explain | No (shows overview if omitted) |

#### Available Topics

| Topic | Description |
|-------|-------------|
| (none) | General overview of markata-go |
| `build` | The build command and build process |
| `serve` | The development server |
| `new` | Creating new content |
| `content` | Finding, creating, and editing site content |
| `init` | Initializing projects |
| `config` | Configuration system |
| `agents` | Agent skill installation and usage |
| `plugins` | Plugin system and development |
| `lifecycle` | Build lifecycle stages |
| `templates` | Template system |
| `feeds` | Feed generation system |

#### Examples

```bash
# Show general overview
markata-go explain

# Get detailed info about the build process
markata-go explain build

# Learn about the plugin system
markata-go explain plugins

# Learn about the bundled agent skill
markata-go explain agents

# Follow the agent-oriented content workflow
markata-go explain content

# Understand the build lifecycle
markata-go explain lifecycle

# Learn about feeds and filtering
markata-go explain feeds
```

#### Use Cases

The `explain` command is particularly useful for:

- **AI coding agents**: Provides comprehensive context about markata-go's architecture and commands
- **Content work from any directory**: `explain content` documents how to select a site, search, edit returned source paths, create content, and validate changes
- **Site maintainers installing the bundled skill**: Shows how `markata-go agent install` fits into agent workflows
- **New developers**: Quick reference for understanding how different parts work together
- **Debugging**: Understanding the build process and configuration options
- **Writing plugins**: Learning the plugin interfaces and lifecycle stages

---

### encryption

Utilities for managing encryption passwords.

#### Subcommands

##### generate-password

Generate a password that satisfies the default encryption policy (≥ 14 characters, strong entropy).

```
markata-go encryption generate-password [--length <n>]
```

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--length` | | Desired password length (must be at least the configured minimum) | `14` |

The command prints only the generated password to stdout, making it easy to pipe into environment files or password managers. The optional `--length` flag requests a longer password; the minimum is always at least the configured `min_password_length`.

#### Examples

```
# Generate a default length password
markata-go encryption generate-password

# Generate a longer password for a stricter key
markata-go encryption generate-password --length 20
```

##### check

Check configured encryption keys against the active policy.

```
markata-go encryption check [--key <name>]
```

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--key` | | Check a specific key name instead of all configured keys | `""` |

By default this command checks all keys referenced by `encryption.default_key` and `encryption.private_tags`.
It fails with a non-zero exit code if any key is missing from environment variables or too weak for the configured policy.

##### encrypt-posts

Encrypt all private Markdown source bodies matched by the active content glob configuration.

```
markata-go encryption encrypt-posts [--dry-run]
```

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--dry-run` | | Report files that would be encrypted without modifying them | `false` |

The command rewrites matching private posts in place by default. It skips draft, skipped, public, and already source-encrypted posts. Missing or weak keys fail before any files are written.

##### decrypt-posts

Decrypt source-encrypted Markdown bodies back to plaintext. This is the inverse of `encrypt-posts`.

```
markata-go encryption decrypt-posts [path...] [--dry-run]
```

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--dry-run` | | Report files that would be decrypted without modifying them | `false` |

With no path arguments the command scans the active content glob configuration. Explicit paths may be files or
directories (directories are scanned recursively for `.md` files).

The key name is read from the `<!-- markata-encrypted-source:v1 key=... -->` marker, falling back to
`encryption.default_key`. The password is read from `MARKATA_GO_ENCRYPTION_KEY_<KEY>`. Files that are not
source-encrypted are skipped, and frontmatter is preserved exactly as written.

#### Examples

```
# Preview source encryption changes
markata-go encryption encrypt-posts --dry-run

# Encrypt private post source bodies in place
markata-go encryption encrypt-posts

# Decrypt a single file so you can edit it
export MARKATA_GO_ENCRYPTION_KEY_DEFAULT='your-password'
markata-go encryption decrypt-posts pages/ar-calibration.md

# Preview decrypting every encrypted post
markata-go encryption decrypt-posts --dry-run
```

---

## See Also

- [[docs/getting-started|Getting Started]] - Quick introduction to markata-go
- [[docs/guides/configuration|Configuration]] - Detailed configuration reference
- [Deployment](/docs/guides/deployment/) - Deployment guides for various platforms
---

## Editorial authoring

Commit selected post edits with transparent contributor credit and exact
revision links. These commands preserve unrelated staged and unstaged work.

```bash
markata-go editorial start posts/article.md --author editor-id --role copy-editor
markata-go editorial finish --session UUID --summary "Corrected grammar" --json
markata-go editorial commit posts/article.md --author human-id \
  --role internal-link-editor --summary "Added related links" --dry-run
```

`start` requires clean tracked posts; `commit` explicitly attributes existing
owned changes. `finish` appends revision records after the content SHA exists.
Use `--json` to obtain the full list of resulting commits. See
[Editorial authoring](../../guides/editorial-authoring/) and
[Editorial history](../../guides/editorial-history/) for ownership rules,
primary author configuration, and the built-site comparison view.

## Render Markdown without a site

```bash
printf '# Hello\n' | markata render
printf '# Hello\n' | markata render --json --inline-assets
```

`render` reads stdin. `--json` returns the HTML fragment, feature signals and
ordered CSS/JS assets. `--inline-assets` embeds all bundled assets, including
Mermaid and Chart.js libraries, into the returned asset tags. `--asset-base`
sets the linked asset URL prefix (default `/markata-assets`). `--unsafe` permits
raw authored HTML for trusted content. No site build or configuration is needed.
See [Python and FastAPI rendering](/docs/guides/python-renderer/).

For Markdown written by other people, add the safety options:

```bash
markata render --json --safe-attrs --safe-id-prefix user-content- \
  --video-hosts "videos.example.com,.cdn.example.org,'self'" < note.md
```

| Flag | Effect |
|---|---|
| `--safe-attrs` | Keeps only `id`, `class`, `role`, `title`, `aria-*` and component `data-*` attributes from attribute blocks, and only `http`, `https`, `mailto`, `tel`, relative and safe `data:image` URLs in links and images. Cannot be combined with `--unsafe`. |
| `--safe-data-attrs LIST` | Adds `data-*` names that authored attributes may use when raw HTML is off. Markata's component data attributes are always allowed; other `data-*` names are removed so authors cannot drive htmx, Knockout or Angular on your page. |
| `--safe-id-prefix PREFIX` | With `--safe-attrs`, adds `PREFIX` to every authored and heading ID and to in-note links to them, for example `user-content-`. |
| `--video-hosts LIST` | Plays video files only from these `https` hosts (`host`, `host:port`, `.example.com` for subdomains, `'self'` for relative URLs). Other videos become links. `--video-hosts=` plays none. |

See [Render Markdown from many authors](/docs/guides/python-renderer/#render-markdown-from-many-authors)
for the exact rules. With `--stdio`, pass `safe_attrs`, `safe_data_attrs`,
`safe_id_prefix` and `video_hosts` as per-request options instead.

Use `--id-prefix PREFIX` when several rendered fragments share one page. Every
generated ID (headings, footnotes, tabs, charts, Mermaid diagrams, contribution
graphs) and every reference to one, including chart initialization scripts,
starts with `PREFIX`. The prefix must start with an ASCII letter followed by ASCII letters,
digits, `-`, or `_`; other values fail. Without the flag, output is unchanged.

```bash
printf '## Setup\n' | markata-go render --id-prefix note-42-
# <h2 id="note-42-setup">Setup</h2>
```

Use `markata-go render --kubernetes-labs off|static|interactive` (also available
through `markata render`) to opt into experimental fixed Kubernetes labs.
The default is `off`; `static` emits read-only lab HTML without scripts, and
`interactive` emits components plus ordered local assets. For example:

```bash
markata-go render --json --kubernetes-labs interactive \
  --asset-base /markata-assets < lab.md
markata-go render --appearance > appearance.json
```

Serve the appearance export's base64-decoded asset bytes under `/markata-assets`,
including `assets/kubernetes-lab/{article.css,article.mjs,engine.mjs,LICENSES.txt}`.
Preserve the result's `data-markata-k8s-scope` root, include its ordered head/body
tags, and await `markataKubernetesLabs.dispose(root)` before replacing content.
`resource` assets are served files, not executable tags. JSON output includes
`features.kubernetes_labs` and `features.kubernetes_labs_error`; invalid modes
fail, while invalid fences produce safe diagnostics. Capabilities include
`kubernetes_labs_modes`. Labs do not resolve authored manifest sources.
See the [complete embedding host and CSP example](/docs/guides/python-renderer/#embed-an-experimental-kubernetes-lab):
linked modules need `script-src 'self'`, the simulation needs no network
connections (`connect-src 'none'`), and inline modules require exact-content
hashes or nonces, with engine before article. No eval or blob URLs are required.

`markata render --appearance` emits versioned JSON with reusable appearance picker
markup, ordered style/script paths, and base64 asset bytes. It does not read stdin.
Host applications serve these assets and insert the controls in their own layouts.

`markata render --capabilities` emits the standalone renderer's versioned JSON
contract without reading stdin. Check its `features`, `diagram_modes`, and
`asset_modes` before selecting an integration path. `site_only_features` lists
syntax, such as wikilinks, that renders as plain text outside a site build. The
report describes the standalone renderer, not site-build plugins or a selected
workspace. Do not
combine this flag with `--appearance` or `--workspace`.

### Chart data tables

`--chart-table auto|open|closed` controls each chart's data table. The default
`auto` leaves the table open in the HTML (or as the `--workspace`
configuration's `[markata-go.chartjs] data_display` says) and collapses it
after the chart draws. `open` keeps it open. `closed` starts it closed, which
hides the data when scripts don't run; its "Chart data" summary stays
keyboard-operable. A chart's own `data_display` JSON key always wins.
`--assets-only` validates `--chart-table` but its result does not depend on it.

```bash
markata-go render --chart-table open < report.md
```

### Asset query

`--assets-only` returns the CSS and JavaScript for a list of features without
reading stdin or rendering a document:

```bash
markata-go render --assets-only --features chartjs,mermaid --mermaid-mode client --inline-assets
```

The JSON has the `--json` result shape with an empty `html`. Its `assets`,
`head_html` and `body_end_html` equal those of a render that uses the same
features, without that render's per-document `generated-*` initializer
scripts. Valid names are the `features` from `--capabilities`; an unknown name
fails and lists the valid names. The Mermaid library is included only with
`--mermaid-mode client`. `--features` without `--assets-only` is an error.

Use `markata render --stdio` for a long-running JSON Lines session. Send one
JSON request per line with `id`, `op`, and, for rendering, `source`. Each
nonempty request receives one JSON response line. Use `op: "capabilities"` to
inspect support, `op: "assets"` with a `features` list for an asset query,
and `op: "shutdown"` to stop the process. Set render options
per request in `options`, including `"kubernetes_labs":"interactive"` and
`"id_prefix":"note-42-"`;
the command rejects other render mode flags with `--stdio` (a host may pin
site configuration using `--workspace`). The three lab modes share the existing
eight-variant renderer cache bound. See the [stdio protocol](https://github.com/WaylonWalker/markata/blob/main/spec/spec/RENDERER_STDIO.md)
for framing, limits, errors, and a working example.

## Go Markdown workbench demo

From a source checkout, run the separate demo command:

```bash
go run ./cmd/markata-workbench --listen 127.0.0.1:8767
```

The default listen address is `127.0.0.1:8766`. Use `--help` for command help.
The [Go workbench guide](/docs/guides/go-workbench/) covers editing, the render API,
and embedding its HTTP handler in a Go application.

### Browser LSP bridge

```bash
markata-go lsp --browser-workspace /absolute/path/to/site
```

This option keeps the stdio transport and confines a browser bridge to a server-selected workspace.
It accepts the synthetic `.markata/browser-draft.md` URI and ignores browser requests to read watched files.
The [FastAPI editor](/docs/guides/fastapi-editor/) uses this option behind its WebSocket endpoint.
Ordinary editor clients continue to use `markata-go lsp` without this option.

The [Go editor example](/docs/guides/go-workbench/) provides its own launch command:

```bash
go run ./cmd/markata-workbench --workspace /absolute/path/to/site
```

`--workspace` selects the Markdown directory for completion. It defaults to the current directory.

### workspace

List discovered source metadata as JSON with `markata workspace --workspace PATH`.
Read original source with `markata workspace --workspace PATH --file posts/hello.md`.
See the [workspace file tree guide](/docs/guides/renderer-site-tree/).

Use `markata workspace --paths --workspace PATH` to list discovered source paths
without loading document metadata. The editor uses this fast path on startup and
loads titles and tags in the background.
