---
title: "Nested container fences"
description: "Closing fences close the nearest open container with the same colon count, in either nesting order"
slug: "nested-containers"
date: 2026-12-24
published: true
---

# Nested container fences

A bare closing fence closes the nearest open container opened with the same
number of colons. Every case below has an `id` so tests can check its shape.

## Outer fence longer, tight

:::: md-scrolly {#outer-longer-tight}
::: md-step
Question one.
:::
::: md-step
Question three.
:::
::::

## Outer fence longer, blank lines

:::: md-scrolly {#outer-longer-blank}

::: md-step

Question one.

:::

::: md-step

Question three.

:::

::::

## Outer fence shorter, blank lines

::: md-columns {#outer-shorter-blank}

:::: md-stat
First stat
::::

:::: md-stat
Second stat
::::

:::

## Outer fence shorter, tight

::: md-columns {#outer-shorter-tight}
:::: md-stat
First stat
::::
:::: md-stat
Second stat
::::
:::

## Scrolly with stage and steps

::: md-scrolly {#scrolly-stage}

:::: md-stage
The stage.
::::

:::: md-step
Step one.
::::

:::: md-step
Step two.
::::

:::

## Three levels, outer longer

:::::: md-layout {#three-longer}
::::: md-columns
:::: md-card
Card body.
::::
Columns note.
:::::
Layout note.
::::::

## Three levels, outer shorter

::: md-layout {#three-shorter}

:::: md-columns

::::: md-card

Card body.

:::::

Columns note.

::::

Layout note.

:::

## Code fences inside a container

:::: md-card {#code-fences}
```markdown
::: md-step
:::
::::
```
~~~text
:::
~~~
After the code.
::::

## Empty containers

::: md-chapters {#empty-tight}
:::

::: md-chapters {#empty-blank}

:::

:::: md-chapters {#empty-four}
::::

:::: md-layout {#empty-nested}
::: md-chapters
:::
After the rail.
::::

## A longer fence closes the open inner container

:::: md-scrolly {#outer-close-unwinds}
::: md-step
Unclosed step.
::::

After the scrolly.
