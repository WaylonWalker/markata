---
name: markata-go-site
description: Markata (markata-go) static sites and Markata-flavored Markdown. Use in repos with markata-go.toml for config, frontmatter, feeds, themes, templates, builds, deploys, performance, and plugins, and to author Markata visual posts (md-* cards, roads, chartjs charts), including "visualize this session", "visualize this", or "make a visual post". Not for generic charts or diagrams outside Markata.
---

# Markata site skill

This skill helps an agent work in a Markata site repository (one with
`markata-go.toml`) without the Markata source tree. It also covers authoring a
**single Markata-flavored Markdown document** in an unrelated repository, such
as a Python project's `WORKFLOW.md`: writing the containers needs no site;
only rendering them needs the Markata binary.

Commands are written as `markata-go`. Current releases install the same CLI
under the canonical name `markata` too (`topics/first-setup.md` uses that
name). Use whichever is on `PATH`; the subcommands and flags are identical.

## Start here

Before making changes:

- locate the active config file, usually `markata-go.toml`
- inspect content directories such as `posts/`, `pages/`, `docs/`, and `static/`
- inspect `templates/` and `palettes/` before inventing new structure
- inspect existing `wa-*` usage, `webawesome` config, analytics pages, and chart blocks before adding new patterns
- check built-in `:lucide-name:` shortcodes and `md-*` containers before adding an icon library or custom UI
- prefer current command output and files over older examples or assumptions
- when the site is minimal or brand new, use this skill's topics as the default playbook

## Core workflow

1. Inspect the site config with `markata-go config show` and `markata-go config get <key>`.
2. Inspect content with `markata-go list posts`, `markata-go list feeds`, and `markata-go list tags`.
3. Search content with `markata-go search <query>`.
4. Use `markata-go explain content` for the agent content workflow, or `markata-go explain <topic>` for other built-in CLI context.
5. For Markdown wikilink IDE features, run `markata-go lsp doctor` (it can load editor startup/plugin code); use `--no-verify-editor` to skip that check. Use `markata-go lsp setup` to print snippets for installed editors, then inspect existing editor configuration before changing it.
6. Use `markata-go build --fast` or `markata-go serve --fast` while iterating; use `markata-go serve --incremental` when you need production-style output processing.
7. Only reach for Go plugin work after checking whether the change belongs in config, frontmatter, templates, CSS, or feeds.

## Read the file for the task

Read only the files the task needs. Paths are relative to this skill.

| Read | When |
| --- | --- |
| `topics/visualize-session.md` | "visualize this session", "visualize this", or "make a visual post": create, serve, and open. A source-only or single-file request skips the preview. |
| `topics/visual-authoring.md` | Any visual, diagram, dashboard, scorecard, roadmap, or "make it scannable" request. Read it **before** `topics/rich-markdown.md`: it says which primitives to compose and how to pace them. |
| `topics/rich-markdown.md` | Syntax for icons, cards, feature rows, tabs, metrics, searchable tables, checklists, callouts (`!!!` admonitions and `> [!NOTE]` alerts), published diffs, terminal transcripts, and display math. |
| `topics/chart-authoring.md` | Numbers to plot: bar, line, area, stacked, doughnut, scatter, or time series. Author real `chartjs` JSON with the no-JS table fallback. |
| `topics/roads.md` | Timelines, roadmaps, step paths, or branch histories in a post. |
| `topics/analytics-storytelling.md` | Analytics pages and data stories built from the site's own content. |
| `examples/editorial-visual-composition.md` | A model of balanced visual pacing (orientation cards, road, choices, prose). |
| `examples/chart-composition.md` | A complete chart-driven article with bar, line, and doughnut blocks. |
| `examples/evidence-led-history.md` | A sourced, multi-period project history that separates verified outcomes from ongoing work. |
| `topics/kubernetes-labs.md` | Experimental `k8s-*` teaching-lab fences only. |
| `topics/stl-models.md` | Embedding a 3D STL model from a Dropper host. |
| `topics/scrollytelling.md` | Scrollytelling: a sticky chart or number beside scrolling `md-step`s, or sticky section titles. |
| `topics/standalone-rendering.md` | Rendering Markata Markdown outside a site build: `markata-go render`, Python wheels, the Go workbench, WASM, and which features are site-only. |
| `topics/writing-frontmatter.md` | Creating posts or editing frontmatter. |
| `topics/first-setup.md` | A new site or a first-time, bring-your-own-agent setup. `markata-go --skill` prints the same guide. |
| `topics/configuration.md` | Reading, changing, or debugging config. |
| `reference/feed-patterns.md` | Exact TOML for feeds, feed defaults, auto tag/category/archive feeds, and pagination. |
| `topics/cli-usage.md` | CLI reference: list, search, explain, new, editor, workspace, LSP. |
| `topics/triage-and-fixes.md` | The user is stuck, you received a `markata-go triage` prompt, or you are fixing diagnostics in the local Control Center. |
| `topics/build-deployment.md` | Builds, CI, deployment, and local preview. |
| `topics/faster-builds.md` | Slow builds, `--fast`, caching, and benchmarks. Compare warm builds before claiming a change. |
| `topics/page-performance.md` | Heavy pages and `<output_dir>/.markata/page-weight.json`, CSS loading, and native navigation. |
| `examples/fast.toml`, `examples/markata-go.local.toml` | Starter dev-override configs merged with `-m`. |
| `topics/theme-creation.md` | Themes, palettes, fonts, and CSS. |
| `reference/palette-reference.md`, `examples/palettes/my-brand.toml` | Exact palette file shape and a starter palette. |
| `topics/template-management.md` | Template overrides and layouts. |
| `reference/template-context.md` | Variables available inside templates. |
| `examples/templates/base.html`, `examples/templates/post.html`, `examples/templates/feed.html` | Starter templates when the site has none. |
| `reference/webawesome.md` | `wa-*` Web Awesome components and their config. |
| `topics/plugin-creation.md` | The task cannot be done with frontmatter, config, templates, CSS, feeds, or existing commands. Decide between a custom plugin and a change to Markata itself. |
| `evals/evals.json` | Only when reviewing or improving this skill. |

## First-site defaults

If the site is new and has no clear patterns yet:

- use `markata-go.toml` as the main config file
- assume `templates/` holds template overrides and `static/` holds static assets
- write content as Markdown files with YAML frontmatter; prefer `markata-go new` so starter frontmatter matches current CLI behavior
- use `post.html` for single posts and `feed.html` for listing pages
- prefer palette and CSS overrides before deeper template rewrites

## Working rules

- Prefer the smallest correct change.
- Preserve the site's layout, content model, and template style unless the task changes them.
- When something is ambiguous, inspect the actual repo files before changing behavior.
- Prefer CLI inspection over hand-parsing when `markata-go` already exposes the data.
- When working outside the site repository, select it with `markata-go --site-dir <path> ...`; list and search then return absolute Markdown paths that can be edited directly.
- For analytics storytelling, separate computed facts from human narrative: gather metrics, scaffold charts, and suggest story angles, but leave first-person timeline details to the author unless asked for full prose.
- The build cache lives in `.markata-cache/`. After shared template or global CSS changes, do a clean rebuild before judging output.

## Keep the installed skill current

`markata-go agent doctor` reports drift between this installed skill and the
running binary's bundle. After upgrading Markata, run `markata-go agent update`
and then `markata-go agent doctor`. Do not overwrite customized files without
consent.
