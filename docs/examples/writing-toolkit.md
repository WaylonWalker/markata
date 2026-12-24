---
title: "Field notes on sourdough: footnotes, terms, and quotes"
description: "An example article that uses footnotes, definition lists, highlights, keyboard keys, wikilinks, inline Lucide icons, quote attribution, and task lists."
date: 2026-12-24
published: true
slug: /docs/examples/writing-toolkit/
tags:
  - documentation
  - examples
  - markdown
  - writing
---

This is an example post: a baker's notes after a year of sourdough. It uses
the small inline features of Markata's Markdown, the ones that make a long
article easier to read and to trust. Each section ends with its source.

Guides: [Markdown features](/docs/guides/markdown/),
[Wikilinks](/docs/guides/markdown/#wikilinks), and
[Icons](/docs/guides/icons/).

## The one rule

The single most useful change was to ==weigh everything, including the
water==. Cups lie; scales do not.[^scale] A starter fed at 1:1:1 by weight
peaks in four to six hours at 24 °C.[^temp]

[^scale]: A cup of flour weighs between 120 g and 150 g, depending on how it is scooped.
[^temp]: Every 5 °C cooler roughly doubles the time to peak.

??? example "Markdown source"

    ```markdown
    The single most useful change was to ==weigh everything, including the
    water==. Cups lie; scales do not.[^scale]

    [^scale]: A cup of flour weighs between 120 g and 150 g.
    ```

## Words a baker uses

Starter
:   A live culture of flour and water that leavens the bread.

Levain
:   A portion of starter, built the night before, for one bake.

Hydration
:   Water as a percentage of flour weight. 500 g flour and 375 g water is
    75% hydration.
:   Higher hydration gives a more open crumb and a stickier dough.

??? example "Markdown source"

    ```markdown
    Starter
    :   A live culture of flour and water that leavens the bread.

    Hydration
    :   Water as a percentage of flour weight.
    :   Higher hydration gives a more open crumb and a stickier dough.
    ```

## What the old books say

> The best bread is made by a baker who watches the dough, not the clock.
Elizabeth David

A line directly under a quote, with no blank line, becomes its attribution.

??? example "Markdown source"

    ```markdown
    > The best bread is made by a baker who watches the dough, not the clock.
    Elizabeth David
    ```

## Bake-day checklist

:lucide-thermometer: Oven at 250 °C for 45 minutes. :lucide-timer: Timer on
your phone, not in your head.

- [x] Feed the starter the night before
- [x] Mix and rest 30 minutes
- [ ] Four sets of stretch and folds
- [ ] Shape, then cold proof overnight
- [ ] Bake covered 20 minutes, uncovered 25

A plain task list is static: the boxes show the author's state. For boxes a
reader can tick, wrap the list in `md-checklist`, as in the
[runbook example](/docs/examples/interactive/#2-work-through-the-checklist).

??? example "Markdown source"

    ```markdown
    :lucide-thermometer: Oven at 250 °C for 45 minutes.

    - [x] Feed the starter the night before
    - [ ] Four sets of stretch and folds
    ```

## Notes kept in the editor

I keep these notes in the Markata editor. ++Ctrl+S++ saves, and
++Ctrl+Shift+P++ opens the command palette. ~~I used to keep them in a
spreadsheet.~~

Wikilinks link to other posts by slug. This note links to
[[docs/examples/interactive]] and to the
[[docs/examples/layout-cards|layout example]] with custom text.

??? example "Markdown source"

    ```markdown
    ++Ctrl+S++ saves. ~~I used to keep them in a spreadsheet.~~

    This note links to [[docs/examples/interactive]] and to the
    [[docs/examples/layout-cards|layout example]] with custom text.
    ```

A wikilink to a missing post stays as plain `[[text]]` in the page, so check
the rendered page after you rename a post.
