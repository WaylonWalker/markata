---
title: "A year of field notes, in tables and charts"
description: "An example year-in-review post with sortable tables, a searchable md-table, a csv fence, a Chart.js chart with its data table open, and a contribution graph."
date: 2026-12-24
published: true
slug: /docs/examples/tables-and-data/
tags:
  - documentation
  - examples
  - charts
---

This is an example post: one writer's year in review for a small notes
site. It shows the four ways Markata turns data into something readers can
scan: a plain table that sorts, a table with search, a CSV block, and a
chart with its numbers beside it. A contribution graph opens the post.

Guides: [Markdown tables](/docs/guides/markdown/#tables),
[Searchable tables](/docs/guides/markdown/#searchable-tables),
[Charts with fallback tables](/docs/guides/markdown-chart-fallback/),
[Contribution graphs](/docs/guides/analytics/#contribution-graph), and the
[`csv_fence` plugin](/docs/reference/plugins/#csv_fence).

## Writing days in 2026

```contribution-graph
{
  "data": [
    {"date":"2026-01-01","value":1}, {"date":"2026-01-02","value":1}, {"date":"2026-01-03","value":2}, {"date":"2026-01-04","value":2},
    {"date":"2026-01-05","value":2}, {"date":"2026-01-06","value":1}, {"date":"2026-01-07","value":1}, {"date":"2026-01-08","value":2},
    {"date":"2026-01-09","value":4}, {"date":"2026-01-14","value":2}, {"date":"2026-01-15","value":1}, {"date":"2026-01-16","value":4},
    {"date":"2026-01-17","value":2}, {"date":"2026-01-18","value":1}, {"date":"2026-01-22","value":2}, {"date":"2026-01-26","value":1},
    {"date":"2026-01-28","value":2}, {"date":"2026-01-29","value":1}, {"date":"2026-01-30","value":2}, {"date":"2026-02-01","value":1},
    {"date":"2026-02-03","value":2}, {"date":"2026-02-04","value":2}, {"date":"2026-02-09","value":2}, {"date":"2026-02-10","value":1},
    {"date":"2026-02-11","value":2}, {"date":"2026-02-12","value":3}, {"date":"2026-02-13","value":2}, {"date":"2026-02-16","value":3},
    {"date":"2026-02-17","value":2}, {"date":"2026-02-19","value":4}, {"date":"2026-02-20","value":1}, {"date":"2026-02-23","value":3},
    {"date":"2026-02-24","value":2}, {"date":"2026-02-27","value":2}, {"date":"2026-03-03","value":2}, {"date":"2026-03-04","value":1},
    {"date":"2026-03-05","value":1}, {"date":"2026-03-06","value":1}, {"date":"2026-03-09","value":1}, {"date":"2026-03-10","value":2},
    {"date":"2026-03-11","value":1}, {"date":"2026-03-16","value":2}, {"date":"2026-03-18","value":1}, {"date":"2026-03-19","value":3},
    {"date":"2026-03-20","value":2}, {"date":"2026-03-22","value":1}, {"date":"2026-03-23","value":2}, {"date":"2026-03-24","value":2},
    {"date":"2026-03-31","value":4}, {"date":"2026-04-06","value":3}, {"date":"2026-04-07","value":1}, {"date":"2026-04-08","value":1},
    {"date":"2026-04-09","value":1}, {"date":"2026-04-10","value":1}, {"date":"2026-04-11","value":2}, {"date":"2026-04-12","value":1},
    {"date":"2026-04-15","value":1}, {"date":"2026-04-17","value":1}, {"date":"2026-04-20","value":1}, {"date":"2026-04-23","value":2},
    {"date":"2026-04-24","value":1}, {"date":"2026-04-25","value":1}, {"date":"2026-04-27","value":3}, {"date":"2026-04-28","value":1},
    {"date":"2026-04-29","value":2}, {"date":"2026-04-30","value":3}, {"date":"2026-05-01","value":1}, {"date":"2026-05-05","value":4},
    {"date":"2026-05-06","value":1}, {"date":"2026-05-08","value":1}, {"date":"2026-05-11","value":1}, {"date":"2026-05-15","value":1},
    {"date":"2026-05-18","value":2}, {"date":"2026-05-19","value":3}, {"date":"2026-05-20","value":1}, {"date":"2026-05-22","value":1},
    {"date":"2026-05-25","value":3}, {"date":"2026-05-28","value":1}, {"date":"2026-05-29","value":2}, {"date":"2026-05-30","value":1},
    {"date":"2026-06-03","value":3}, {"date":"2026-06-04","value":3}, {"date":"2026-06-05","value":3}, {"date":"2026-06-06","value":2},
    {"date":"2026-06-09","value":1}, {"date":"2026-06-10","value":3}, {"date":"2026-06-11","value":4}, {"date":"2026-06-16","value":1},
    {"date":"2026-06-17","value":1}, {"date":"2026-06-18","value":2}, {"date":"2026-06-21","value":4}, {"date":"2026-06-23","value":1},
    {"date":"2026-06-24","value":2}, {"date":"2026-06-25","value":1}, {"date":"2026-06-28","value":3}, {"date":"2026-06-30","value":4},
    {"date":"2026-07-01","value":4}, {"date":"2026-07-02","value":1}, {"date":"2026-07-03","value":2}, {"date":"2026-07-06","value":2},
    {"date":"2026-07-08","value":3}, {"date":"2026-07-18","value":2}, {"date":"2026-07-22","value":1}, {"date":"2026-07-30","value":2},
    {"date":"2026-07-31","value":1}, {"date":"2026-08-19","value":2}, {"date":"2026-08-21","value":2}, {"date":"2026-08-23","value":2},
    {"date":"2026-08-27","value":1}, {"date":"2026-09-02","value":1}, {"date":"2026-09-04","value":1}, {"date":"2026-09-09","value":2},
    {"date":"2026-09-11","value":2}, {"date":"2026-09-12","value":1}, {"date":"2026-09-13","value":1}, {"date":"2026-09-14","value":2},
    {"date":"2026-09-15","value":3}, {"date":"2026-09-16","value":1}, {"date":"2026-09-17","value":1}, {"date":"2026-09-18","value":1},
    {"date":"2026-09-19","value":4}, {"date":"2026-09-20","value":1}, {"date":"2026-09-21","value":1}, {"date":"2026-09-22","value":4},
    {"date":"2026-09-23","value":4}, {"date":"2026-09-24","value":2}, {"date":"2026-09-28","value":2}, {"date":"2026-10-02","value":1},
    {"date":"2026-10-04","value":1}, {"date":"2026-10-05","value":1}, {"date":"2026-10-08","value":4}, {"date":"2026-10-09","value":1},
    {"date":"2026-10-12","value":2}, {"date":"2026-10-13","value":1}, {"date":"2026-10-15","value":3}, {"date":"2026-10-16","value":1},
    {"date":"2026-10-19","value":1}, {"date":"2026-10-21","value":1}, {"date":"2026-10-22","value":2}, {"date":"2026-10-27","value":1},
    {"date":"2026-10-30","value":2}, {"date":"2026-10-31","value":2}, {"date":"2026-11-01","value":4}, {"date":"2026-11-02","value":2},
    {"date":"2026-11-03","value":4}, {"date":"2026-11-04","value":3}, {"date":"2026-11-05","value":3}, {"date":"2026-11-06","value":1},
    {"date":"2026-11-08","value":3}, {"date":"2026-11-09","value":3}, {"date":"2026-11-10","value":2}, {"date":"2026-11-11","value":1},
    {"date":"2026-11-12","value":1}, {"date":"2026-11-13","value":4}, {"date":"2026-11-14","value":1}, {"date":"2026-11-16","value":3},
    {"date":"2026-11-17","value":3}, {"date":"2026-11-18","value":2}, {"date":"2026-11-19","value":6}, {"date":"2026-11-20","value":3},
    {"date":"2026-11-22","value":3}, {"date":"2026-11-23","value":2}, {"date":"2026-11-24","value":1}, {"date":"2026-11-25","value":4},
    {"date":"2026-11-26","value":4}, {"date":"2026-11-27","value":5}, {"date":"2026-11-30","value":2}, {"date":"2026-12-02","value":2},
    {"date":"2026-12-06","value":3}, {"date":"2026-12-11","value":1}, {"date":"2026-12-12","value":3}, {"date":"2026-12-14","value":4},
    {"date":"2026-12-15","value":1}, {"date":"2026-12-20","value":4}, {"date":"2026-12-21","value":2}, {"date":"2026-12-23","value":2},
    {"date":"2026-12-24","value":3}, {"date":"2026-12-25","value":4}, {"date":"2026-12-26","value":1}, {"date":"2026-12-27","value":4},
    {"date":"2026-12-28","value":3}, {"date":"2026-12-30","value":4}, {"date":"2026-12-31","value":2}
  ],
  "options": {
    "domain": "year",
    "subDomain": "day",
    "range": 1
  }
}
```

183 days with at least one published note. July and August were quiet.
November was busy because of a 30-day writing challenge.

??? example "Markdown source"

    ````markdown
    ```contribution-graph
    {
      "data": [
        {"date": "2026-01-01", "value": 1},
        {"date": "2026-01-02", "value": 1},
        {"date": "2026-01-03", "value": 2}
      ],
      "options": {"domain": "year", "subDomain": "day", "range": 1}
    }
    ```
    ````

## Notes by topic

Select a column heading to sort. Numbers sort as numbers, so 9 comes before
41.

| Topic | Notes | Words | Most read note |
| --- | ---: | ---: | --- |
| Home lab | 41 | 38,200 | Replacing the NAS fans |
| Python | 33 | 29,850 | Typing a decorator |
| Gardening | 27 | 16,400 | Raised beds on clay |
| Kubernetes | 19 | 24,100 | A readiness probe that lies |
| Writing | 14 | 9,300 | Notes I never published |
| Bikes | 9 | 5,600 | Truing a wheel at home |

Every GFM table on a page is sortable. You do not need a container.

## Find a note

Wrap one table in `md-table` to add a search box and a column picker. Try
"probe" or "draft".

::: md-table

| Date | Title | Topic | Status |
| --- | --- | --- | --- |
| 2026-01-09 | Replacing the NAS fans | Home lab | Published |
| 2026-02-14 | Typing a decorator | Python | Published |
| 2026-03-02 | Raised beds on clay | Gardening | Published |
| 2026-04-21 | A readiness probe that lies | Kubernetes | Published |
| 2026-05-30 | Truing a wheel at home | Bikes | Published |
| 2026-06-18 | uv workspaces for a monorepo | Python | Published |
| 2026-08-03 | Notes I never published | Writing | Published |
| 2026-09-12 | Backups I actually tested | Home lab | Published |
| 2026-10-07 | Garlic in October | Gardening | Draft |
| 2026-11-30 | Thirty days of notes | Writing | Published |
| 2026-12-19 | Probe timeouts, again | Kubernetes | Draft |

:::

:::: md-source {data-label="Markdown source"}

```markdown
::: md-table

| Date | Title | Topic | Status |
| --- | --- | --- | --- |
| 2026-01-09 | Replacing the NAS fans | Home lab | Published |
| 2026-04-21 | A readiness probe that lies | Kubernetes | Published |
| 2026-10-07 | Garlic in October | Gardening | Draft |

:::
```

::::

## Paste a CSV

A `csv` fence becomes a table at build time. This is useful when the data
comes from a spreadsheet export.

```csv
Month,Notes,Words,Newsletter subscribers
January,18,14100,212
April,16,12900,241
July,6,4200,250
October,15,13800,266
November,31,21900,301
December,12,9700,318
```

??? example "Markdown source"

    ````markdown
    ```csv
    Month,Notes,Words,Newsletter subscribers
    January,18,14100,212
    April,16,12900,241
    July,6,4200,250
    ```
    ````

## A chart with its numbers

This chart sets `"data_display": "open"`, so its data table stays open under
the canvas. Readers who need exact values do not have to find them. Without
JavaScript, only the table shows.

```chartjs
{
  "title": "Newsletter subscribers, 2026",
  "caption": "Subscribers at the end of each month.",
  "data_display": "open",
  "type": "line",
  "data": {
    "labels": ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"],
    "datasets": [{
      "label": "Subscribers",
      "data": [212, 220, 233, 241, 245, 248, 250, 252, 259, 266, 301, 318],
      "borderColor": "#2f9e44",
      "backgroundColor": "#2f9e44",
      "tension": 0.25
    }]
  },
  "options": {
    "plugins": {"legend": {"display": false}},
    "scales": {
      "x": {"ticks": {"color": "#8a94a6"}, "grid": {"display": false}},
      "y": {"ticks": {"color": "#8a94a6"}, "grid": {"color": "rgba(138, 148, 166, 0.2)"}}
    }
  }
}
```

The November jump is the writing challenge: 35 new subscribers in one month.

### Variation: collapsed by default

Use `"data_display": "collapsed"` to keep the table closed until the reader
opens it. This is the better choice when the chart is the point and the
numbers are a reference.

```chartjs
{
  "title": "Notes per quarter",
  "data_display": "collapsed",
  "type": "bar",
  "data": {
    "labels": ["Q1", "Q2", "Q3", "Q4"],
    "datasets": [{"label": "Notes", "data": [44, 41, 20, 58], "backgroundColor": "#4f8cc9"}]
  },
  "options": {
    "indexAxis": "y",
    "plugins": {"legend": {"display": false}},
    "scales": {
      "x": {"beginAtZero": true, "ticks": {"color": "#8a94a6"}, "grid": {"color": "rgba(138, 148, 166, 0.2)"}},
      "y": {"ticks": {"color": "#8a94a6"}, "grid": {"display": false}}
    }
  }
}
```

:::: md-source {data-label="Markdown source for both charts"}

````markdown
```chartjs
{
  "title": "Newsletter subscribers, 2026",
  "caption": "Subscribers at the end of each month.",
  "data_display": "open",
  "type": "line",
  "data": {
    "labels": ["Jan", "Feb", "Mar", "Apr", "May", "Jun",
               "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"],
    "datasets": [{
      "label": "Subscribers",
      "data": [212, 220, 233, 241, 245, 248, 250, 252, 259, 266, 301, 318],
      "borderColor": "#2f9e44"
    }]
  }
}
```

```chartjs
{
  "title": "Notes per quarter",
  "data_display": "collapsed",
  "type": "bar",
  "data": {
    "labels": ["Q1", "Q2", "Q3", "Q4"],
    "datasets": [{"label": "Notes", "data": [44, 41, 20, 58]}]
  },
  "options": {"indexAxis": "y"}
}
```
````

::::

Related: [Data storytelling example](/docs/examples/data-storytelling/).
