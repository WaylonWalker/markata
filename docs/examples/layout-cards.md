---
title: "Rebuilding a home lab: cards, grids, and callouts"
description: "An example post that plans a home lab rebuild with md-grid rails, md-columns cards with icons, md-feature rows, an md-layout architecture box, md-section, admonitions, and collapsible details."
date: 2026-12-24
published: true
slug: /docs/examples/layout-cards/
content_width: wide
tags:
  - documentation
  - examples
  - containers
  - layout
---

This is an example post: a plan to rebuild a two-node home lab over one
winter. It uses Markata's layout containers to give each kind of
information its own shape: an overview rail, side-by-side cards, a small
architecture diagram, and callouts for the risks.

Guides: [Markdown containers](/docs/guides/markdown-containers/),
[Icons](/docs/guides/icons/), and
[Admonitions](/docs/guides/markdown/#admonitions).

## The plan in four phases

::: md-grid rail {data-columns="4"}

:::: md-card
::::: md-icon
:lucide-hard-drive:
:::::

_December_

### [Storage](#storage-first)

Move the NAS to ZFS mirrors.

::::

:::: md-card
::::: md-icon
:lucide-server:
:::::

_January_

### [Compute](#two-nodes-one-job-each)

One node runs K3s, one runs storage.

::::

:::: md-card
::::: md-icon
:lucide-network:
:::::

_February_

### [Network](#how-the-pieces-connect)

VLANs for lab and home traffic.

::::

:::: md-card
::::: md-icon
:lucide-shield-check:
:::::

_March_

### [Backups](#what-could-go-wrong)

Off-site copies, tested monthly.

::::

:::

Each card links to its section. On narrow screens the rail turns vertical.

::: md-section
## Storage first

Everything else depends on the disks, so storage moves first.

The old NAS has one 4 TB disk and no redundancy. The new layout uses two
mirrored pairs. Capacity drops from what four single disks would give, but
any one disk can fail without data loss.

:::: md-feature

::::: md-feature-icon
:lucide-layers:

:::::

::::: md-feature-body
#### Two mirrored pairs

2 × 8 TB and 2 × 4 TB disks give 12 TB usable.

:::::

::::

:::: md-feature

::::: md-feature-icon
:lucide-camera:

:::::

::::: md-feature-body
#### Hourly snapshots

Keep 24 hourly, 14 daily, and 6 monthly snapshots.

:::::

::::

:::

## Two nodes, one job each

::: md-columns {data-gap="lg"}

:::: md-card {data-align="center"}

::::: md-icon {data-size="lg"}
:lucide-server:

:::::

### Falcon2

K3s node: the website, the builder, and a small Postgres.

::::

:::: md-card {data-align="center"}

::::: md-icon {data-size="lg"}
:lucide-database:

:::::

### Falcon3

NAS: ZFS pools, NFS exports, and snapshot jobs.

::::

:::

## How the pieces connect

::: md-layout

:::: md-box {data-align="center"}
### Home router
Two VLANs: `lab` and `home`.

::::

:::: md-connector {data-direction="forward"}

::::

:::: md-columns {data-gap="sm"}

::::: md-card {data-align="center"}
### Falcon2 · K3s
Serves the site on the `lab` VLAN.

:::::

::::: md-card {data-align="center"}
### Falcon3 · NAS
NFS for K3s volumes and home backups.

:::::

::::

:::

The arrow is decorative. The text in each box says what connects to what.

## What could go wrong

!!! warning "Single power circuit"

    Both nodes and the switch are on one circuit. A tripped breaker takes the
    whole lab down. A small UPS is on the shopping list.

!!! tip "Test a restore, not a backup"

    A backup you have never restored is a guess. Pick one random file each
    month and restore it to a scratch directory.

!!! aside "Why not three nodes?"

    A third node would give K3s a real quorum. It would also double the power
    bill for a lab that serves one person.

### Still open

::: md-grid pending {data-columns="2"}

:::: md-card
### Off-site target

A friend's NAS or a cloud bucket. Not decided.

::::

:::: md-card
### Monitoring

Grafana on the cluster, or a hosted uptime check.

::::

:::

??? note "Hardware list"

    | Part | Node | Cost |
    | --- | --- | ---: |
    | 2 × 8 TB HDD | Falcon3 | $310 |
    | 2 × 4 TB HDD (reused) | Falcon3 | $0 |
    | 32 GB RAM | Falcon2 | $85 |
    | Managed switch | network | $60 |

## Copy the Markdown

:::: md-source {data-label="Source: rail of linked cards"}

```markdown
::: md-grid rail {data-columns="4"}

:::: md-card
::::: md-icon
:lucide-hard-drive:
:::::

_December_

### [Storage](#storage-first)

Move the NAS to ZFS mirrors.

::::

:::: md-card
_January_

### [Compute](#two-nodes-one-job-each)

One node runs K3s, one runs storage.

::::

:::
```

::::

:::: md-source {data-label="Source: md-section with feature rows"}

```markdown
::: md-section
## Storage first

Everything else depends on the disks, so storage moves first.

The body of the section goes here.

:::: md-feature

::::: md-feature-icon
:lucide-layers:

:::::

::::: md-feature-body
#### Two mirrored pairs

2 × 8 TB and 2 × 4 TB disks give 12 TB usable.

:::::

::::

:::
```

Containers nested in a section need more colons than the section.

::::

:::: md-source {data-label="Source: icon cards, architecture box, pending grid"}

```markdown
::: md-columns {data-gap="lg"}

:::: md-card {data-align="center"}

::::: md-icon {data-size="lg"}
:lucide-server:

:::::

### Falcon2

K3s node: the website, the builder, and a small Postgres.

::::

:::

::: md-layout

:::: md-box {data-align="center"}
### Home router
Two VLANs: `lab` and `home`.

::::

:::: md-connector {data-direction="forward"}

::::

:::: md-columns {data-gap="sm"}

::::: md-card {data-align="center"}
### Falcon2 · K3s
Serves the site on the `lab` VLAN.

:::::

::::

:::

::: md-grid pending {data-columns="2"}

:::: md-card
### Off-site target

A friend's NAS or a cloud bucket. Not decided.

::::

:::
```

::::

:::: md-source {data-label="Source: admonitions and collapsible details"}

```markdown
!!! warning "Single power circuit"

    Both nodes and the switch are on one circuit.

!!! aside "Why not three nodes?"

    A third node would give K3s a real quorum.

??? note "Hardware list"

    | Part | Node | Cost |
    | --- | --- | ---: |
    | 2 × 8 TB HDD | Falcon3 | $310 |
```

Use `???+` instead of `???` to start the details open.

::::
