---
title: "Prose Preferences and Accepted Words"
description: "Project preference and dictionary behavior for Markata prose checks."
date: 2026-12-11
published: true
tags:
  - specification
  - prose
---

# Prose Preferences and Accepted Words

## Preferences file

Project prose preferences live in `.markata-prose.json`. Its top-level
`accepted_words` field is an optional JSON array of strings:

```json
{
  "accepted_words": ["quicksync", "k3s"]
}
```

Words written by Markata are canonicalized to lowercase and deduplicated.
Entries are single tokens, at most 128 UTF-8 bytes, with at least one Unicode
letter or number. Letters, numbers, combining marks, and `-_'+.#` are
accepted. Whitespace, path separators, and control characters are not
accepted. Matching is case-insensitive. Accepted words suppress matching
spelling diagnostics from the optional Harper check only; they do not suppress
grammar diagnostics or Markata prose rules.

## Discovery and writes

For a Markdown path, Markata checks its containing directory for
`.markata-prose.json`, then walks up parent directories to the filesystem root.
The nearest existing file is used. If none exists, a write creates the file
beside the Markdown path. CLI commands without a Markdown path use
`untitled.md` in the current directory, so a new preferences file is created
in the current directory.

## Interfaces

The CLI provides:

- `markata prose dictionary add <word> [markdown-file]` to accept a word.
- `markata prose dictionary list [markdown-file]` to list accepted words.
- `markata prose dictionary remove <word> [markdown-file]` to revoke a word.

All three commands use the preferences file discovered from the optional
Markdown path (or the default `untitled.md`). Add and remove update only
`accepted_words`; list reads the discovered file.

The workbench exposes `POST /workspace/prose/dictionary/add`. It accepts a
same-origin JSON object containing only a `word` string, validates it using the
same word rules, and writes it at the server-selected workspace root. The
request cannot select a path or change other preferences. Invalid or
cross-origin writes are rejected; successful writes return `{"ok":true}`.
