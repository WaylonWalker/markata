---
title: "Editor CMS view"
description: "Browse, filter and create posts from a light, server-rendered content list in markata editor"
date: 2026-12-24
published: true
tags:
  - documentation
  - editor
  - cms
---

The **CMS view** is a light content list for your site. It is part of
`markata editor` and needs no flag. Use it to find a post by feed, status, tag,
date or text, read its frontmatter, start a new draft, and then open the post
in the editor.

```bash
markata editor --workspace .
```

Open `http://127.0.0.1:8766/cms`. In the editor, select **CMS** in the
`Editor | CMS` switch in the header.

`/` returns you to the view you used last. On a phone, the first visit to `/`
opens the CMS view; on a larger screen it opens the editor. Links such as
`/edit/posts/hello.md` and share links always open the editor.

The CMS view is also installable: on a phone, use your browser's **Install**
or **Add to Home screen**, then share links, text and photos to the app.

!!! tip "Why a separate page"
    The editor loads a code editor, a live preview and many tools. The CMS view
    is plain HTML and one stylesheet, about 13 KB on a cold load of the
    markata-go docs site in 2 requests. It also works with JavaScript disabled,
    so it is fast on a phone.

## What you see

| Area | Phone (narrow) | Desktop (1100 px and wider) |
|---|---|---|
| Header | Site, **Editor \| CMS**, **+ New** | Same |
| Feeds | A feed select in the filter bar | A feeds column on the left |
| Status | `All`, `Drafts`, `Published`, `Scheduled` with counts | Same |
| Filters | Search, tag, from and to dates | Same, in one row |
| Posts | One list | The list in the middle |
| Details | Replaces the list; **Back to list** returns | A pane on the right |

Each post shows its title, status, date and tags, and an **Open in editor**
link. Select a title to see the details pane: path, status, date, tags, the
feeds that include the post, and every frontmatter field. A cover image from
your site's `/images/` folder is shown; a cover hosted on another site is a
**View cover image** link, so the page does not load it until you ask. The
details pane is read only. To change the post, select **Open in editor**.

## Status

The CMS view uses three statuses:

| Status | Frontmatter |
|---|---|
| **Draft** | `draft: true`, `published: false`, or no `published` field |
| **Published** | `published: true` and a `date` up to the end of today (or no date) |
| **Scheduled** | `published: true` and a `date` after the end of today |

"Today" is the server's local date, and the full `date` (with its time and
time zone) is compared, the same way feed filters compare `date <= today`.

A scheduled post is still built: its page is written like any published post.
Only feeds whose `filter` has a date condition, such as
`published == True and date <= today`, leave it out until its date. See
[Scheduled Publishing](/docs/guides/frontmatter/#scheduled-publishing). Rebuild
the site on or after that date so those feeds include it.

A post whose frontmatter cannot be read (for example broken YAML) is listed
under **All** with its file name and an **Invalid frontmatter** badge. Select
it to see the error, then select **Open in editor** to fix it.

## Filter the list

Filters combine. Each filter is a URL parameter, so you can bookmark or share a
filtered list:

| Parameter | Example | Shows |
|---|---|---|
| `feed` | `/cms?feed=blog` | Posts in the `blog` feed (`feed=/` is the feed with an empty slug, the site root) |
| `status` | `/cms?status=scheduled` | Scheduled posts |
| `tag` | `/cms?tag=python` | Posts tagged `python` |
| `from`, `to` | `/cms?from=2026-01-01&to=2026-03-31` | Posts dated in that range |
| `q` | `/cms?q=release` | Text in the title, path or tags |
| `post` | `/cms?post=posts/hello.md` | Opens the details pane for that post |

The list shows the newest posts first, 100 per page. Undated posts come last.
With JavaScript, the list updates as you change a filter. Without JavaScript,
select **Apply**. Press <kbd>/</kbd> to go to the search box.

!!! note "Feeds contain published posts"
    A feed lists the posts its `filter` selects, as the build does. Drafts are
    not in feeds, so **Drafts** with a feed selected shows no posts.

## Create a draft

1. Select **+ New**.
2. Type a title.
3. Optional: select a type. The types are the editor's
   [content starters](/docs/guides/content-starters/). The default is
   **Blog post**.
4. Optional: type a folder, for example `posts`. Leave it blank to use the
   folder of the type. The folder must already hold posts, be the type's own
   folder, or be included by your `[markata-go.glob]` patterns. Hidden folders
   such as `.git` and folders outside the site are refused.
5. Select **Create draft**.

The CMS view writes `<folder>/<title-slug>.md` with the template, your title,
today's date and `published: false`. A title with no Latin letters or digits
(for example Japanese) gets a file name like `post-20261224-153000.md`. The
title can have up to 200 characters. The CMS view never replaces a file. Then
it shows the new draft with **Open in editor**.

## Open a post in the editor

**Open in editor** links to `/edit/<path>`, for example
`/edit/posts/hello.md`. The editor opens on that file. To go back, select
**CMS** in the editor header. **Editor** in the CMS header opens `/edit`, the
most recently changed post.

## Hosted editor

The CMS view uses the same protection as the editor. Behind Hlab Auth (see
[Run behind Hlab Auth](/docs/guides/go-workbench/#run-behind-hlab-auth)),
every CMS request needs the same identity and scope. **+ New** is a normal form
post and must come from the editor's own public origin. A local editor accepts
CMS requests only from loopback addresses.

A link to `/cms` from another site (or another subdomain) opens a short page
with **Open the CMS** instead of the list, so other sites cannot read your
content list. Select the button to continue. Bookmarks and typed addresses open
the list directly. Behind a sign-in proxy, the first page after you sign in
can be this short page, because the sign-in redirect came from another site.
One click continues.

All links on the page are relative, so the page also works when a proxy serves
the editor below a path.

## Not in this version

- Editing a post in the CMS view (frontmatter form and text area). Use **Open
  in editor**.
- A media library.
- The CMS view as the installed app's own start page. (The app opens `/`,
  which follows the rules above.)

## See also

- [Live Markdown editor with Go](/docs/guides/go-workbench/)
- [Editor frontmatter](/docs/guides/editor-frontmatter/)
- [Frontmatter reference](/docs/guides/frontmatter/)
- [Feeds](/docs/guides/feeds/)
