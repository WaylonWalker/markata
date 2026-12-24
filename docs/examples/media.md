---
title: "A maker's weekend: figures, video, YouTube, and embeds"
description: "An example weekend log that uses captioned figures, a two-up image grid, an inline video, a YouTube embed, and an internal post embed."
date: 2026-12-24
published: true
slug: /docs/examples/media/
tags:
  - documentation
  - examples
  - media
---

This is an example post: a weekend log with pictures, a clip, and a talk
worth watching. It shows the media features you get from plain Markdown
image and link syntax. Markata decides what to render from the file type
or the URL.

Guides: [Figures](/docs/guides/markdown/#figures),
[Image syntax](/docs/guides/markdown/),
[YouTube](/docs/guides/youtube/), [Embeds](/docs/guides/embeds/), and
[Photo galleries](/docs/guides/galleries/) for whole gallery feeds.

## Saturday: a gallery page

I built a small portfolio page for eight color studies. The gallery template
lays out portraits and landscapes without cropping.

![The gallery page: eight color studies in a four-column grid](/assets/examples/gallery.png)
The gallery template with eight studies. Captions sit under each image.

An image with a line of text directly under it becomes a `<figure>` with a
caption.

??? example "Markdown source"

    ```markdown
    ![The gallery page: eight color studies in a four-column grid](/assets/examples/gallery.png)
    The gallery template with eight studies. Captions sit under each image.
    ```

### Two pictures side by side

Put figures in `md-columns` for a small in-post gallery. The columns stack on
phones.

::: md-columns

:::: md-card
![The gallery grid with all eight studies](/assets/examples/gallery.png)
> Grid view
::::

:::: md-card
![The image viewer showing the blue study, 1 of 8](/assets/examples/viewer.png)
> Viewer: arrow keys move between studies
::::

:::

A one-paragraph quote directly under an image is also a caption.

??? example "Markdown source"

    ```markdown
    ::: md-columns

    :::: md-card
    ![The gallery grid with all eight studies](/assets/examples/gallery.png)
    > Grid view
    ::::

    :::: md-card
    ![The image viewer showing the blue study, 1 of 8](/assets/examples/viewer.png)
    > Viewer: arrow keys move between studies
    ::::

    :::
    ```

## Sunday morning: one clip

![kickflip down the 3 stair - fingerboarding](https://dropper.waylonwalker.com/file/6f042a91-1e90-445d-b91d-8d4ee187af2c.mp4)

An image link to an `.mp4` or `.webm` file becomes a muted, looping
`<video>` with controls. Nothing downloads until the reader presses play.

??? example "Markdown source"

    ```markdown
    ![kickflip down the 3 stair - fingerboarding](https://dropper.waylonwalker.com/file/6f042a91-1e90-445d-b91d-8d4ee187af2c.mp4)
    ```

## Sunday evening: a talk

I listened to this interview about mise while I cleaned up.

https://www.youtube.com/watch?v=aEkpFeJoKvk

A YouTube link alone on its line becomes a responsive player that uses the
privacy-enhanced `youtube-nocookie.com` domain. Write the link as a bare URL
on its own line. A link inside a sentence stays a link.

## Next weekend: the phone stand

The next project already has its own post. An embed pulls in its title,
description, and link:

![[docs/examples/3d-models]]

An internal embed uses the other post's slug. It is resolved at build time
and needs no network.

??? example "Markdown source"

    ```markdown
    ![[docs/examples/3d-models]]
    ```

    For a YouTube player, put the URL alone on its own line, for example
    `https://www.youtube.com/watch?v=VIDEO_ID`.
