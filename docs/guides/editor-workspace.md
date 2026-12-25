---
title: Editor settings and quick navigation
description: Personalize the editor, find commands quickly, and inspect performance.
date: 2026-11-13
published: true
tags: [documentation, editor]
---

Personalize the Markata editor—appearance, keymaps, preview layout, and custom shortcuts—while navigating CMS files, commands, and diagnostics cleanly on desktop or mobile.

!!! abstract "What you'll do & what you get"
    Use this guide to open **Editor settings**, navigate CMS folders on desktop and mobile, find files and commands rapidly, and inspect diagnostics without cluttering the sidebar.

## Jump to a Section

::: md-table

| Section | What it covers | Jump to |
|---|---|---|
| Navigation & Diagnostics | CMS navigation & mobile workflow, finding files & commands, diagnostics | [CMS navigation and mobile workflow](#cms-navigation-and-mobile-workflow) · [Find files and commands](#find-files-and-commands) · [Diagnostics without sidebar clutter](#diagnostics-without-sidebar-clutter) |
| Android share | Install the editor on Android and share photos, links, text and Markdown into it | [Android share](#android-share) · [Install the editor on Android](#install-the-editor-on-android) · [Offline, signed out, or closed](#offline-signed-out-or-closed) |

:::

Open **Editor settings** from the header, command palette, or Ctrl/Cmd+, with the VS Code keymap.
The window fills the screen on phones. Search settings or choose Appearance, Writing,
Preview, Keyboard Shortcuts, or Advanced. Preferences are stored in this browser;
these controls do not change your published site's configuration.

Appearance includes source text size and the existing site palette controls when available.
Writing includes line wrapping and the editor keymap. Preview controls
layout and synchronized scrolling. Keyboard Shortcuts contains the application
preset, search, conflict-aware shortcut recorder, and reset controls.

## CMS navigation and mobile workflow

On desktop viewports, the top bar keeps the active page title, save status, a
sidebar toggle, a **Write / Split / Preview** layout switcher, **+ New**, and
**Publish post** within reach without opening settings.

On narrow screens (`<= 768px`), the editor switches to a full-height mobile CMS
shell with a bottom navigation bar (**Content**, **Write**, **Preview**, and
**New**):

- **Content** shows the full-screen browser for Recent, Files, Feeds, Tags, and
  Changes. Opening a file transitions directly to **Write**.
- **Write** gives the full viewport to Markdown editing, Page Properties, and
  Drawings, plus a mobile formatting bar (**Undo**, **Redo**, **Head**, **List**,
  **Code**, **Link**, **Cmd**, **Done**) that stays above the virtual keyboard.
- **Preview** renders the live site preview full-screen. Swipe left/right to
  move between **Write** and **Preview**, pull down at the top to open the
  Command Palette, or tap the **⌘** button in the top bar from any view.
- **New** opens the content template picker bottom sheet directly.

## Find files and commands

Each open file has its own address, `/edit/<path>`, so you can bookmark a post
or share a link to it. Opening a file adds a browser history entry, and
**Back** and **Forward** move between the files you opened. Reloading keeps the
same file open. `/edit` opens the most recently modified post, and `/` opens
the file you had open last. See
[Open a file by URL](/docs/guides/go-workbench/#open-a-file-by-url).

Ctrl/Cmd+P finds files; Ctrl/Cmd+Shift+P finds commands with the default application
keymap. Both support fuzzy matching. The file picker searches filename, path and
post title. Recent choices appear first on an empty query. With a query, history
breaks ties between similarly strong matches; exact matches always take priority.
Command history is local to this browser. File history is scoped to the workspace.
Neither stores your search terms or draft contents.

Advanced settings lets you disable remembering picks or clear command history and
recent files for the current workspace. Blocked browser storage does not prevent
opening files or executing commands; history then lasts only for the current tab.

## Diagnostics without sidebar clutter

Use **Diagnostics** in the footer or **Toggle Performance Diagnostics** in the
palette. Startup indexing details remain available in the drawer. **Copy full
report** includes startup status and up to 100 recent samples per measurement.
Agents can read `window.MarkataDiagnostics.snapshot()` directly. Missing samples
are not evidence of instant completion.

`file_open` ends when the editor receives the file; `save_acknowledgement`
ends when the server acknowledges a write, not when a deployment completes.
`edit_to_preview` measures the accepted preview update, including debounce and
render time. `file_request` and `publish_request` measure resource requests only:
they are not proof of a durable save, successful publication or deployment.
Search timing excludes result DOM rendering. Validate end-to-end latency on a real
site before making performance claims.

See the [Go workbench guide](/docs/guides/go-workbench/) for publishing, Changes review, and
comparing unsynced copies.


## Android share

Install the editor as an app on Android, then send photos, links and text to it
from any app's **Share** menu. Every share opens the **Quick Note** dialog as an
unsaved draft. Nothing is written to your site until you select **Save**, and
nothing is published unless you also check **Mark public & publish**.

### Install the editor on Android

1. Serve the editor from an HTTPS origin, for example a
   [hosted editor](go-workbench.md) behind your sign-in proxy. Android Chrome
   only installs apps from HTTPS (or from `localhost`).
2. Open the editor URL in Chrome on the phone and sign in.
3. Open the Chrome menu (**⋮**) and select **Add to Home screen → Install**.
4. Open the editor once from the new home-screen icon. This starts the share
   helper (a service worker) that receives shared files.

After the install, **Markata** (or your site title) is listed in Android's share
sheet. If you installed the editor before this feature, Chrome refreshes the app
within a day or two. To refresh it at once, uninstall the app and install it
again.

### Share to the editor

1. In Photos, Chrome, a notes app or a file manager, select **Share**.
2. Select the editor in the share sheet. The editor opens with **Quick Note**
   filled in.
3. Check the title, text and tags, then select **Save**.

| You share | The editor creates |
|---|---|
| 1 to 8 photos (PNG, JPEG, GIF or WebP) | A draft photo post with `template: photo` and tag `photo`. The first photo is the cover; all photos are in the body. |
| A web page or URL | A draft link post with `template: link`, `link:` set to the URL, and tag `link`, like `markata new link`. |
| Text without a URL | A draft quick note. |
| A Markdown (`.md`) or text (`.txt`) file | A draft quick note with the file's text. The file's `title`, first `#` heading or file name becomes the title. |

Drafts have `draft: true` and `published: false`. Photo posts go to the first
existing folder of `photo/`, `pages/photo/`, `photos/` or `pages/photos/`. Link
posts go to `thoughts/` or `link/` (or the same folders under `pages/`). When no
such folder exists, drafts use your notes, posts or pages folder, else `notes/`.

Limits: up to 8 photos, 15 MiB each and 48 MiB in total; one Markdown or text
file of up to 200,000 bytes. HEIC photos are not supported. Most gallery apps
convert to JPEG when they share. Photos use the site's
`content_templates.image_upload` provider: local storage, or Dropper for a
single photo. A photo share cannot be appended to the daily note.

To add a photo to a post you are already editing, select **Image** in the source
toolbar instead. Android opens its photo picker and the editor inserts the image
at the cursor.

### Offline, signed out, or closed

The share helper keeps each share in the phone's browser storage for 24 hours
before anything is sent to the editor server.

- **Offline:** the phone shows **Share saved on this device**. Open the editor
  when you are online again; it reopens the share.
- **Signed out:** sign in, then open the editor. If the sign-in page lost the
  share link, the editor still reopens the newest unsaved share.
- **Reloaded or closed by Android before Save:** the editor reopens the share
  the next time it starts.
- **Closed with ✕ or Cancel:** the editor does not reopen the share on its own.
  It stays on the phone for 24 hours, and its `?share_id=` link (for example,
  the browser's back history) still opens it. Select **Discard share** to delete
  it at once.

If the share helper is not running (for example, after you cleared Chrome's
site data), the editor still receives shared titles, text and URLs. It cannot
receive the files in that case and tells you to open the editor once and share
again.

### Troubleshooting

- **The editor is not in the share sheet:** make sure you installed it with
  **Install** (not only a bookmark), and that the editor URL uses HTTPS. The
  share sheet lists the app only for supported file types.
- **"Share failed: Only PNG, JPEG, GIF, and WebP photos…":** the shared file has
  another type, such as HEIC or a video.
- **Photos are missing after a share:** open the editor from its icon once, then
  share again so the share helper can receive files.
