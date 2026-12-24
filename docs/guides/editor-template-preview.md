---
title: "Template-aware draft preview"
description: "Preview unsaved post metadata with safe, site-specific editor template fragments."
date: 2026-12-11
published: true
tags:
  - documentation
  - editor
  - templates
---

Preview unsaved Markdown and frontmatter metadata with **template-aware draft previews**—including shot/photo/link metadata and optional site-specific companion templates under `<templates_dir>/editor/`.

!!! abstract "What you'll do & what you get"
    Use this guide to understand how the Go editor resolves production HTML templates for unsaved drafts and how to add safe companion fragments for custom layouts.

The Go editor renders unsaved Markdown and frontmatter. The production HTML
template selector resolves per-format overrides, presets, explicit templates,
layout rules and global defaults. Shot/photo and link metadata are displayed
even with an empty Markdown body. Local frontmatter images use the workspace
image route rather than synthetic Markdown source lines.

For a site-specific layout, add a companion template in
`<templates_dir>/editor/<resolved-html-template>`. For example, a post with
`template: project` selects `project.html`; its companion is
`templates/editor/project.html`:

```html
<header class="project-header">
  <h1>{{ post.title }}</h1>
  <p>Status: {{ post.Extra.status }}</p>
</header>
```

The companion replaces the basic metadata prefix, not the Markdown body. The
editor renders the body once beneath it and keeps cursor and scroll mapping.
Use the same partials in your published and editor templates where appropriate.
Includes resolve beside the including fragment first, then from the configured
template directory. All reads stay in that directory, including symlinks.
Only regular `.html` files are allowed, with a 200,000-byte limit per file and
at most 64 template reads per render. Traversal paths and the `ssi` tag are
not supported.

The companion receives the production post projection (including custom
frontmatter and `post.Extra`), template filters, and public site title, URL,
description, author and theme. Build-only functions and arbitrary configuration
extras are not available. Do not add scripts or full-page navigation to a
companion.

An absent companion normally falls back to the basic draft preview quietly.
If you explicitly select a template in frontmatter and the site overrides its
full-page layout, a missing companion shows a notice. Inferred site layouts
and defaults do not show that notice just because their companion is absent.
An existing companion that fails to load or render also shows the notice and
the basic preview. Notes with no frontmatter have no companion or metadata
prefix; non-post files such as TOML never use companions.

Preview does not save, publish or build the site. Changes to unsaved metadata
are reflected on each Go render; site-dependent frontmatter does not use the
plain-text WASM fast path.

See the [Templates Guide](/docs/guides/templates/) for published layouts and template
selection.
