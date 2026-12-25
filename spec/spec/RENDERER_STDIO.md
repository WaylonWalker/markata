# Persistent renderer stdio protocol (first implementation)

Tracking: [#1858](https://github.com/WaylonWalker/markata/issues/1858). Baseline renderer contract: [#1855](https://github.com/WaylonWalker/markata/issues/1855).

Use one long-running process to render multiple Markdown documents without
launching a new Go executable for each document:

```sh
markata render --stdio
```

The process reads one JSON object per line from stdin and writes one JSON object
per line to stdout. Embedded newlines in source must be escaped as `\\n` JSON
characters. **Stdout is reserved for protocol output**; stderr is available for
CLI errors. Without `--workspace`, no site config is loaded. With `markata render --stdio --workspace PATH`,
the site Markdown configuration is loaded once at process startup. No site
build or authored URL network audit runs as a side effect. Authored HTML and URLs still have the usual
security considerations.

## Request examples

```json
{"id":"doc-1","op":"render","source":"# Hello\n\nWorld","options":{"inline_assets":false}}
```

```json
{"id":"caps","op":"capabilities"}
```

```json
{"id":"bye","op":"shutdown"}
```

Every nonempty input line receives one JSON response. `id` is a caller-supplied,
nonempty string of at most 128 UTF-8 bytes, echoed back for valid envelopes.
A successful render response contains `{"id":"doc-1","ok":true,"result":{...}}`;
a capability response contains `{"id":"caps","ok":true,"capabilities":{...}}`.
Errors return `ok:false` and `error:{code,message}`. Malformed JSON or
oversized framing might not have a recoverable request ID, so `id` is omitted.

Supported operations:

| Operation | Behavior |
| --- | --- |
| `render` | Render one Markdown source via `RenderStandalone` |
| `capabilities` | Return the shared capability descriptor without rendering |
| `assets` | Return reusable assets for a `features` list without rendering (see below) |
| `shutdown` | Acknowledge, then exit normally without reading more input |

Supported per-request `options`: `unsafe` (default false),
`inline_assets` (default false), `asset_base` (default
`/markata-assets`), `mermaid_mode`, `kubernetes_labs`, `chart_table`,
`safe_attrs` (default false), `safe_data_attrs` (array of extra `data-*`
names), `safe_id_prefix` (string; needs `safe_attrs`) and `video_hosts` (array
of host entries; omitted or `null` keeps the default, `[]` allows no host). See
[PYTHON_RENDERER.md](PYTHON_RENDERER.md#multi-user-safety-options) for the last
four. Invalid `video_hosts` entries or `safe_data_attrs` names, an invalid or
unpaired `safe_id_prefix`, and `safe_attrs` with `unsafe` return
`render_failed`; a wrong JSON type returns `invalid_json`. All options are
isolated to their request.

## Failure behavior and safety

- A malformed JSON line or unknown top-level/option field receives
  `invalid_json`; the process continues.
- An unknown operation returns `unsupported_operation`, with the original ID.
- A missing or excessively long ID returns `invalid_id`.
- A `source` greater than 200,000 bytes returns `source_too_large`.
- An input frame greater than 1,048,576 bytes returns `frame_too_large`,
  and the frame is drained to its newline before accepting another request.
- Renderer errors return `render_failed`; later requests remain usable.
- Errors writing to stdout or reading from stdin terminate with a CLI error.

Responses are **sequential, not concurrent** within one process; a slow diagram
render blocks later requests in that process. Each process caches up to eight
configured parser variants across successive requests, keyed by safety and
asset options. Independent subprocesses can run in parallel. There is no
per-request cancellation yet. No shared site config
is loaded and no session-wide options or cache protocol is exposed. Feature
assets may be repeated in each result; optimized asset deduplication and a
Python persistent session wrapper are separate follow-ups.

The shared render result stays at `schema_version:1`. The stdio envelope
does not introduce a new Markdown renderer or change the legacy
`markata render --json` command.

## Specified extension: Kubernetes lab options

The per-request option `kubernetes_labs` MUST accept
`off|static|interactive`, defaulting to `off`, with the shared
[standalone embedding semantics](KUBERNETES_LABS.md#standalone-and-embedded-rendering).
`Options` in `pkg/renderprotocol/protocol.go` forwards this option while
`DecodeRequest` continues to reject unknown fields. Capability discovery
advertises the implemented modes without changing schema v1 or framing limits.

An implemented request has this form:

```json
{"id":"lab-1","op":"render","source":"# A fixed lab\n","options":{"kubernetes_labs":"static"}}
```

Mode selection MUST be part of the warm renderer cache key and remain isolated
between requests. The existing session caches eight option variants
(`pkg/renderprotocol/protocol.go`, `session.handle`); lab modes count within
that same bound, not eight variants per mode. Alternating three modes may
increase parser churn but MUST NOT increase the cache limit or mix semantics.
A valid envelope with an invalid mode MUST return
`render_failed` without killing the process. Invalid fence content in an
enabled mode MUST instead return `ok:true` with safe inline diagnostics and
`result.features.kubernetes_labs_error=true`, with no partial live lab.
Inline responses may exceed the input-frame size because they carry the
engine; the 1 MiB input limit MUST NOT be applied as a response truncation
rule. Hosts should prefer linked/cached assets for repeated renders.
No protocol operation starts or disposes browser clusters; `dispose(root)`
belongs to the consuming document's JavaScript lifecycle.

## Specified extension: id prefix option

The per-request option `id_prefix` namespaces one document's generated ids, as
defined in [RENDER_ID_PREFIX.md](RENDER_ID_PREFIX.md):

```json
{"id":"note-42","op":"render","source":"## Setup\n","options":{"id_prefix":"note-42-"}}
```

The prefix is applied per render and MUST NOT be part of the warm renderer
cache key, so requests with different prefixes share one configured parser
and a prefix never leaks into a later request. An invalid prefix returns
`render_failed` for that request; a non-string value returns `invalid_json`.

## Asset queries and chart data disclosure

The `assets` operation returns reusable assets without rendering Markdown. It
has the same semantics as `markata render --assets-only`
([RENDERER_CONTRACT.md](RENDERER_CONTRACT.md#implemented-asset-query)):

```json
{"id":"a-1","op":"assets","features":["chartjs","mermaid"],"options":{"inline_assets":true,"mermaid_mode":"client"}}
```

A success has the form `{"id":"a-1","ok":true,"result":{...}}` with an
empty `result.html`. `features` is valid only with `op: "assets"`; on any
other operation it returns `invalid_request`. An unknown
name returns `unknown_feature`, whose message lists the valid names; other
option errors return `render_failed`. The process continues in both cases.

Render requests accept `chart_table` (`auto`, `open`, or `closed`; default
`auto`: open until Chart.js draws, then collapsed). It is part of the
warm-renderer cache key, inside the same eight-variant bound. An invalid value
returns `render_failed`, for `render` and `assets` requests alike.

## Verification

```sh
go test ./pkg/renderprotocol -count=1
go test ./cmd/markata-go/cmd -run '^TestRenderCommand_' -count=1
```

Tests cover multiple render requests, capability discovery, malformed frames,
unknown options, size limits, shutdown, and one-shot output parity.
