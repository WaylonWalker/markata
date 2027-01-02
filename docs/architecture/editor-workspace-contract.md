# Editor workspace adapter contract

**Status:** Proposed decision; current Go workbench remains the only
implemented vertical slice. This record defines the seam for browser, native,
CLI and hosted callers without adding another sync service.

This decision complements [Hosted local-first editor architecture](hosted-local-first-editor.md),
which covers a possible multi-site hosted sync and publish service. It does not
approve exposing local workspace routes on public ingress or claim that the
hosted sync service exists.

## Decision

Keep Markata Go authoritative for Markdown interpretation, frontmatter,
configuration, workspace file access, preview and full site builds. Editor and
CLI surfaces keep operating on ordinary site files. Adapters translate their
storage and transport into the same document operations; they do not reimplement
rendering, publishing or synchronization.

The contract operations are `create`, `open`, `save` and `preview`. `save` is a
compare-and-swap against the exact revision returned by `open` or the prior
successful `save`. A stale save is a conflict and must preserve the caller's
unsaved bytes. `preview` is read-only and carries the revision of its input; a
late result for an older revision is discarded.

## Identity and revisions

An adapter request is scoped by this stable tuple:

```text
(server_id, subject_id, site_id, document_id)
```

* `server_id` names a stable authority namespace, not a mutable hostname.
* `subject_id` is an opaque, stable authenticated subject on a hosted service.
  Local mode uses the local principal `local`; it does not pretend to provide
  hosted account identity.
* `site_id` is an opaque, stable site identifier. A hosted registry assigns it;
  a local adapter needs a persisted site identity before it can promise identity
  across moved or cloned workspaces. It is not derived from a title or URL.
* `document_id` is immutable and opaque. The source path is a mutable document
  attribute, so a supported rename preserves the ID. Existing local APIs use
  relative paths; an identity registry is a migration seam, not a field added
  to Markdown frontmatter. Until that registry exists, adapters must treat an
  unrecognized path move as delete plus create.

`subject_id` scopes access and private-draft ownership; the resource key is
`(server_id, site_id, document_id)`. Usernames, email addresses, display titles,
absolute paths and repository URLs are not identity keys.

A `revision` is an opaque compare-and-swap token scoped to one document. Local
v1 uses the SHA-256 digest of the exact source bytes (`SourceVersion`), so
filesystem timestamps do not define freshness. Hosted adapters may use a
server-assigned per-document sequence or opaque token and include the source
digest for verification; clients never compare hosted tokens lexically. A
successful save returns the new revision. A conflict returns the current
revision only to an authorized caller and leaves the submitted source available
for recovery.

## Local and hosted semantics

| Concern | Local workspace | Hosted workspace |
| --- | --- | --- |
| Source | The Markdown/config files in the selected site directory. CLI and editor continue to share them. | The authorized service revision is the durable draft source; Git remains the publishable source history. |
| Save | Synchronous file create/replace. The response's `version` confirms source bytes; it is not a Git commit or publish receipt. | Idempotent mutation ID plus base revision. A receipt is returned only after the server has durably recorded the mutation and revision. |
| Offline storage | Files remain available through normal filesystem and Git tools. | Browser IndexedDB or native SQLite may hold authorized snapshots and an unsent outbox. Those stores are adapters, not independent sync engines. |
| Preview | Go workbench renderer. It may use an isolated standalone preview and does not promise a full site build. | Go server preview is authoritative. Cached WASM may provide a declared approximate/offline mode; site-dependent behavior requires the server or must report unsupported. |
| Publish | Existing CLI/workbench Git workflow. A local save alone does not publish. | Separate durable publish operation and receipt. `accepted`, `git_committed`, `building` and `verified_live` are distinct states. |

The current Go workbench may run with hosted authentication, but that does not
make its file-backed workspace a multi-device sync service. This slice defines
no hosted document database, sync feed, native database, media protocol or
publish endpoint. A later hosted adapter uses the single Go-owned service and
the same revision rules rather than introducing a second sync engine.

For hosted mutations, `operation_id` is a stable idempotency key. Repeating the
same ID and payload returns the original receipt; reusing it with different
payload is rejected. Save receipts identify the accepted document revision and
durability state. Publish receipts have their own operation ID and report the
Git/build/live state; a save receipt can never imply publication.

## Preview and version negotiation

The adapter-level contract identifier is `markata.editor.workspace` version
`1`. A future adapter advertises its supported contract version and explicit
capabilities (`read`, `write`, `preview`, `media`, `offline-preview`, `publish`)
before enabling an operation. Additive optional fields are compatible; an
unknown required capability or incompatible contract version fails closed.
Breaking semantic changes require a new major contract version. The existing
Go preview response's `schema_version: 1` remains a separate wire schema.

Every preview request is associated with a client-generated `preview_id`, the
input document revision/content digest, renderer fingerprint, and requested
capabilities. The response must echo those values and state whether the result
is `exact`, `approximate` or `unsupported`. Clients discard responses whose
preview ID or input revision is no longer current. The existing Go `/render`
response includes a schema version and renderer fingerprint but does not echo
the source revision; the current browser guards results with its editor
revision counter. Adding echoed revision metadata is a compatibility seam for a
future wire schema, not part of this PR.

## Security boundaries

* Keep local file operations loopback-only and same-origin. Confine paths to the
  selected workspace and reject symlinks that escape it. Do not expose the
  local file-writing or LSP routes through public ingress.
* Hosted authorization is checked for every operation, including document,
  media and stream access. Never accept an arbitrary filesystem path or repo
  URL from a client. Do not put builder operator credentials or user Git
  credentials in the browser.
* Local and hosted previews render untrusted author content in an isolated
  frame. A renderer fingerprint and parity status distinguish Go preview from
  an offline renderer; preview output is never a save or publish receipt.
* Local file changes made by CLI or other processes remain possible. The
  current editor checks the exact source version before replacing a file and
  writes through a temporary file, but that check is not a cross-process lock
  against a change racing between the check and rename. The fixture covers a
  change observed before save; stronger shared locking would require a separate
  storage decision.

## Executable evidence and migration seam

`go test ./pkg/workbench -run TestWorkbenchLocalWorkspaceContract` exercises
the existing Go HTTP adapter through create, open, version-checked save and Go
preview. It checks that retrying the same bytes returns the same version and
that a stale save conflicts. The fixture demonstrates the current local
vertical slice; it is not evidence of hosted sync, native SQLite parity or a
second storage adapter.

The migration path is to keep existing routes and file semantics working, add a
small adapter translation layer at each new client boundary, and run the same
contract fixture against each real adapter as it arrives. CLI commands continue
to use the filesystem and Go build pipeline. WASM remains an optional renderer;
the Go renderer/build owns canonical output and parity decisions.
