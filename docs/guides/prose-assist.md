---
title: "Prose Assist"
description: "Run deterministic editorial phrase checks, optional Harper grammar checks, and LSP prose diagnostics in Markata"
date: 2026-10-25
published: true
tags:
  - documentation
  - authoring
  - prose
---

Run deterministic, non-blocking **editorial phrase checks** and optional local **Harper** grammar/spelling checks across your Markdown posts via the CLI, Neovim/LSP, or the Markata editor.

!!! abstract "What you'll do & what you get"
    Use this guide to run `markata prose check`, manage project-level `.markata-prose.json` ignores and spelling dictionaries, enable optional Harper checks, integrate Neovim/LSP and the web editor, and inspect the v1 diagnostic contract.

## Jump to a Section

::: md-table

| Area | Topics covered | Jump to |
|---|---|---|
| CLI & Spelling | `markata prose` CLI commands, optional local Harper grammar/spelling, project dictionary | [CLI](#cli) · [Optional local Harper grammar and spelling (CLI)](#optional-local-harper-grammar-and-spelling-cli) · [Project spelling dictionary](#project-spelling-dictionary) |
| Integrations & Schema | Neovim/LSP setup, web editor integration, roadmap, v1 diagnostic contract | [Neovim / LSP](#neovim--lsp) · [Editor](#editor) · [Diagnostic contract (v1)](#diagnostic-contract-v1) |

:::

# Prose Assist (initial foundation)

Prose Assist is an optional, non-blocking writing-analysis feature. This
first increment contains a small, deterministic Go rule engine for editorial
phrases. It is **not** an AI-authorship detector, grammar checker, or spell
checker.

## CLI

```sh
markata prose check posts/example.md
markata prose check posts/example.md --json
markata prose check posts/example.md --ignore-rule prose/cliche
markata prose ignore prose/cliche posts/example.md
markata prose ignore-phrase prose/intensifier "very unique" posts/example.md
```

Reports use stable rule IDs and source locations. JSON results use zero-based
lines and UTF-8 byte columns. Human-readable output uses one-based positions.
The `ignore` command writes a project-level `.markata-prose.json` file in the nearest existing preferences directory (or next to the specified Markdown file). A CLI check and the LSP both discover the nearest such file by walking upward from the document. For example:

```json
{
  "ignored_rules": ["prose/cliche"],
  "ignored_phrases": [{"rule": "prose/intensifier", "phrase": "very unique"}]
}
```

Use `ignore-phrase` to accept one pattern without suppressing all the other patterns in the same rule. `ignore` remains available for disabling the entire rule. These are project preferences, not personal dictionary entries. The command does not edit source text and exits successfully when it finds
editorial suggestions. File I/O failures still return errors.

## Optional local Harper grammar and spelling (CLI)

If [Harper](https://github.com/Automattic/harper) is installed on the machine,
enable it explicitly:

```sh
markata prose check posts/example.md --harper
markata prose check posts/example.md --harper --json
markata prose check posts/example.md --harper --harper-bin /path/to/harper-cli
```

The native CLI adapter invokes `harper-cli lint --format json --quiet` against
a temporary local copy of the document, with a default eight-second deadline.
It requires **no network service, npm or Rust toolchain at runtime**; Harper
is an optional installed executable. Its reported Unicode character spans
are converted to Markata's exact UTF-8 byte offsets and cross-interface
diagnostic schema. Harper's nonzero exit status when it finds lints is treated
as expected, not as a Markata publishing/build failure. A missing executable
or malformed result produces a clear error *only when* `--harper` is requested.

Harper JSON contains human-readable suggestions. For safety, this initial
adapter offers automatic edits only for unambiguous `Replace with: ...`
suggestions. Insert/remove actions remain observations until explicitly
modeled as safe edits. Shared rule suppression applies to identifiers such
as `harper/Spelling`; personal dictionaries and Harper-backed Editor/LSP
runtime checks are **not implemented yet**. This is the first native adapter
in issue #2153, not the final cross-platform grammar integration.

## Project spelling dictionary

Accepted technical words can live in the same Git-trackable project preferences,
without disabling grammar rules or the entire spelling checker:

```sh
markata prose dictionary add QuickSync posts/example.md
markata prose dictionary list posts/example.md
markata prose dictionary remove QuickSync posts/example.md
```

These commands update the project's nearest `.markata-prose.json` file, adding
`"accepted_words": ["quicksync"]` in normalized form. Words are case-insensitive,
deduplicated and validated as bounded single tokens. They suppress matching
**Harper spelling** observations, not unrelated grammar findings.
The dictionary is project-scoped; a private cross-device personal dictionary
and browser Add to Dictionary control are still tracked in #2154 and #2155.

## Neovim / LSP

Set `MARKATA_PROSE_ENABLED=1` when starting `markata lsp` to opt in.
The existing LSP server then emits the same findings as *hint* severity
with `markata-prose` as source. Standard Neovim diagnostics can display them.
No extra plugin is necessary. Rule-level project ignores are shared with the CLI. With `MARKATA_PROSE_ENABLED=1`, native LSP sessions also expose standard `textDocument/codeAction` fixes: Replace (when a deterministic suggestion exists), Ignore this occurrence (until the document closes or position changes), and Always ignore this phrase (saved to project preferences), and Disable rule (for all matches). For example, `very unique` can be replaced with `unique` as a single undoable text edit. Personal dictionaries are not implemented yet.

## Editor

When the editor server starts with `MARKATA_PROSE_ENABLED=1`, the browser
workbench shows quiet amber squiggles for style hints rather than mixing them
with structural error diagnostics. Click or tap a squiggle, or press
`Alt+Enter` with the cursor on a hint, to review it in a small popover.

- **Accept** uses a versioned LSP text edit when the rule provides an explicit
  safe replacement. The edit is a single CodeMirror operation, preserving undo.
- **Ignore once** hides the current observation in the browser session.
- **Always ignore phrase** persists the selected rule and exact phrase to
  the workspace-root `.markata-prose.json` using a same-origin route. The route
  accepts known phrases only and cannot select a filesystem path.

This is an initial editor UI, **not** Harper spelling/grammar or a personal
word dictionary. Always ignore accepts one *phrase*, not the entire rule. The browser LSP remains read-only; persistence happens
through the workbench's separately authorized route.

## Next increments

1. Add personal dictionaries and richer per-occurrence ignore semantics to existing project rule/phrase preferences.
2. Add spelling and grammar via an evaluated Harper adapter.
3. Expand LSP code actions beyond the first deterministic replacement and rule-level ignores.
4. Expand the initial Editor popover to support spelling dictionaries,
   phrase-level ignores, keyboard navigation and reliable mobile behavior.
5. Evaluate Vale style packs and document-level repetition metrics, with
   false-positive tests and browser/runtime parity checks.

Editorial checks must never block builds or publishing by default. Prose
analysis must also preserve Markdown and code source locations. The initial
lightweight masks intentionally prefer omitting possible findings in protected
regions to reporting inside syntax; richer Markdown parsing will follow.

## Diagnostic contract (v1)

CLI JSON includes the legacy line and byte-column fields plus new
`contract_version`, `provider`, `severity`, `start_byte`, `end_byte`,
and optional `edits` fields. Offsets describe half-open UTF-8 byte ranges
in the **original Markdown source**, never the masked prose copy. A safe
replacement uses a single edit with matching byte offsets and must be
applied only to the same document version.

The LSP converts those authoritative byte offsets into UTF-16 line/character
coordinates for Neovim and CodeMirror. Invalid UTF-8 boundaries are rejected;
they are not silently rounded to the nearest character. Frontmatter,
fences, inline code, and link destinations remain protected from the initial
editorial rules. Full Markdown AST parity, embedded HTML and nested syntax
coverage remain in issue #2156.

The stable contract deliberately distinguishes issue severity from authorship:
a style hint is an observation to consider, **not** a prediction about
whether an AI wrote the text.
