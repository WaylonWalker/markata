# Editor publishing and review

Status: incrementally implementing on the Go workbench, stacked on #1905.

## User-facing contract

The writing interface MUST show a persistent **Review changes** action in the top bar
regardless of split/editor-only/preview-only layout. The command palette MUST
offer "Publishing: Review changes" with publish, go live, deploy, release,
and review aliases. Ctrl/Cmd+Shift+Enter and Ctrl/Cmd+S MUST invoke the same
review flow from all editor keymaps. In Vim mode, `:w` MUST invoke that flow;
Emacs mode's Ctrl-X Ctrl-S MUST do the same. Ctrl/Cmd+P and Ctrl/Cmd+Shift+P
retain file-finder and palette behavior. Opening the dialog MUST NOT commit,
push, build, or deploy.

A scratch file MUST NOT be treated as a site post. Its action MUST indicate that
it needs to be saved to the site first. The editor MUST distinguish autosaved
workspace content from content that has been deployed successfully.

The quick-publish action MUST remain available when the saved post matches a
local Git commit, since that commit may not be on origin. It MAY report that
the exact source is already on origin after a remote check. The status MUST
NOT imply live deployment without release verification. The existing publish
menu MUST retain access to detailed comparison.

The desktop review MUST support side-by-side rendered versions, while mobile
MUST show one version at a time with tap targets and optional horizontal swiping.
Keyboard and screen-reader access MUST not depend on swiping. The dialog MUST
restore focus when dismissed and MUST not lose editor source.
On desktop, the review dialog MUST use the available viewport height for its
comparison panes while keeping its header and actions visible. Optional full-diff
loading failures MUST replace the loading state with a readable error.
Rendered diff MUST be the initial view. Comparison modes MUST be presented as
keyboard-operable tabs. Side-by-side rendered panes MUST synchronize around
matching rendered blocks when possible and fall back to relative scroll position
when no block matches. Publication status summaries MUST look like informational
chips, not action buttons.

The review header MUST summarize publish metadata differences as textual chips
(not color alone). Especially show changes to draft/published flags, slug changes,
and contradictory publication flags. YAML boolean values MUST be recognized
case-insensitively. An already public, non-draft page MUST NOT offer Mark as
public. Content changes need a full source comparison.
The review MUST provide a Commit message tab showing the exact message used for
the selected publish action. The user MUST be able to edit it, and the server
MUST use the supplied message for that commit.

In a hosted editor, Review MUST offer the single-post Publish post action and
MUST hide the local Commit selected page action. Hosted requests to local
commit, push, and sync endpoints MUST be rejected, even from a stale browser
tab. Local editors MAY retain those advanced Git actions. Isolated publication
MUST NOT change the builder's checked-out branch.

The hosted editor and Git publisher MUST use a persistent authoring checkout
separate from Builder Admin's source checkout when isolated workspace mode is
enabled. The editor MAY leave unsent drafts and local Git history in its own
checkout. Builder Admin MUST build only from its source checkout. Publication
MUST create an origin commit for the reviewed post without changing either
checkout's branch or index. A new authoring volume MAY be bootstrapped from a
legacy shared checkout once. Bootstrap MUST retain a complete copy of its Git
history and working files, then start the active checkout at the configured
origin branch with any local-only posts and unsent drafts overlaid as workspace
changes. Repeated pod starts MUST use the already bootstrapped authoring
checkout instead of copying over it.
When enabled, hosted origin sync MUST fetch the configured branch through the
credential-isolated publisher, fast-forward the authoring branch only when its
HEAD is an ancestor of origin, and preserve working drafts. An overlapping
draft or divergent local history MUST leave the checkout unchanged and record
an error for the operator. Sync MUST NOT create a local publication commit or
push any content.

Isolated publication leaves the published post as a working change in the
authoring checkout, so origin's next commit for that path always overlaps the
draft. Such an overlap MUST NOT block sync when origin's copy of the path is
one the writer already has:

- the draft file has exactly the bytes of origin's blob, or
- origin's blob equals the blob in the post's publish receipt
  (`refs/markata/published/<sha256(path)>`), that receipt is an ancestor
  of the fetched origin head, and no origin commit after the receipt changed
  the path (`git rev-list -1 <receipt>..<origin> -- <path>` is empty). The
  draft was published from, or continues, that copy. Equal content is not
  enough: a revert on origin to the published copy is a change the writer
  has not seen, so it blocks.

A settled path MUST be a regular file in the worktree, a regular blob on
origin, and unstaged. Before the fast-forward, sync writes origin's blob for
each settled path into the index so Git keeps the worktree file untouched.
If the fast-forward fails, sync MUST restore those index entries to HEAD and
leave the worktree unchanged. If that restore fails (for example, a busy
`index.lock`), sync MUST report it as an `error` that names the paths and
says how to recover, and MUST retry the restore first on the next run,
before it inspects drafts again. After it succeeds, sync MUST confirm that each
settled draft still has the same bytes. A later edit to a published post
therefore stays as a working change against the new HEAD and remains
publishable without review. An overlap whose origin copy the writer has not
seen (another device or a CLI push edited the post) still blocks sync, so
the isolated publisher keeps its pre-edit baseline and asks for review.
Publishing with **Publish my version** or taking **Use origin version**
settles that path and lets the next sync continue.

A confirmed isolated publish, including an `already-at-origin` result, MUST
wake origin sync without waiting for the next interval. Wake-ups never queue
more than one extra run. Enabling origin sync again MUST keep the existing
wake channel and status.

The editor MUST show the last origin sync outcome to writers, not only in the
operator log. `GET /workspace/changes` includes `origin_sync` only when origin
sync is enabled:

| Field | Meaning |
|-------|---------|
| `state` | `pending` before the first check, `current` when the checkout matches origin, `blocked` when drafts or files stop the fast-forward, `error` for any other failure |
| `checked_at` | Time of the last completed check |
| `current_at` | Time of the last check that left the checkout at origin's head, including a fast-forward whose draft check then failed |
| `message` | The reason, for `blocked` and `error`. It MUST NOT contain Git output |
| `paths` | Up to 20 repository paths that block the fast-forward, still await an index restore, or failed the draft check, sorted |

The Changes panel MUST show this status as text. A `blocked` or `error`
state MUST name the reason and the blocking paths, and MUST mark the Changes
tab for attention even when no file needs review.

## Workspace-wide Changes review queue

The workbench MUST enumerate all Git worktree changes independently of which
files have ever been opened in the editor. A read-only, loopback-only
`GET /workspace/changes` endpoint returns staged, unstaged, and untracked
files; it preserves rename/copy source paths and reports changes outside the
current site rather than silently filtering them away. On failure the UI
shows an error, never an empty success state. The desktop Changes panel
remains available while writing; mobile uses a dismissible bottom sheet.
Known internal source readiness markers MUST NOT appear as writer changes.
The primary Changes badge MUST count files that still need writer review, not
saved post copies already confirmed sent to origin. The full Changes inventory
MUST retain those local Git differences and label confirmed-sent rows clearly:
their saved source matches a durable per-post origin receipt, while the local
checkout can still differ from its own HEAD. The raw Git totals and detailed
comparison against local HEAD MUST remain available. Editing a sent post again
MUST restore its review count. A staged, deleted, or conflicted path MUST NOT
be discounted solely because its working source matches a prior receipt.
The editor gutter MUST compare a post with its last confirmed sent source when
a receipt exists, so an already sent post has no change markers. New edits
after that send MUST show markers. Without a usable receipt, the gutter MUST
compare with local HEAD. This gutter baseline MUST NOT replace the local HEAD
baseline used by full Review.
If receipt inspection fails, the inventory MUST retain the raw Git count and
report the diagnostic server-side rather than hide a change.
The default Changes list and review queue MUST show only files that still need
review, so their visible row count agrees with the primary badge. A separate
Sent view MUST keep confirmed-sent posts inspectable. Raw Git status counts
MUST remain accessible in an advanced disclosure, rather than dominate the
writer's default view. Sent rows MUST NOT show disabled publish, reset, or
session-only Keep actions as if further action were required.

The Changes view MUST let writers filter a review queue by path and distinguish
posts from other files. Selecting a supported text file shows the current
saved source against the last committed Git baseline. The interface MUST show
Git status and staged/unstaged state and MUST clearly explain when it cannot
show a diff, such as for deleted, conflicted, binary, oversized, or out-of-site
files. Git HEAD is the last commit, not a verified deployment revision.

**Keep in workspace** is a session-only review decision. It leaves the file and
Git index unchanged and does not stage, commit, push, publish, or remove the
entry from the Git inventory. For a selected workspace Markdown post that still
needs review, **Publish post…** MUST open the existing single-document Review
flow with its explicit per-post publish action. Opening that flow MUST NOT
publish by itself. The user MUST review the selected post, even when a different
post was active before opening the queue; publication MUST retain the existing
source, origin, and stale-revision safeguards. A post already confirmed sent to
origin MUST show that publishing is unnecessary. Deleted, conflicted, out-of-site,
and non-Markdown files MUST NOT offer an active publish action, with a reason
available to the writer. **Review and reset** opens the same single-document
Review flow only for eligible workspace Markdown files. Reset
must retain its explicit confirmation, exact saved-source and Git-baseline
preconditions, and stale-draft refusal. It remains unavailable for staged
changes, deleted files, conflicts, and out-of-site or non-Markdown files, with
a reason shown to the writer. Reset MUST NOT change unrelated paths or Git
history.

The Changes queue MUST keep its quick source comparison readable without the
optional full-diff renderer. Its Markdown review action MUST expose the
existing rendered, side-by-side, source, and full-diff modes.

The review queue supports publication of one selected post through the
single-document flow; multi-file commit and publish remain separate workflows.
Closing review leaves all workspace changes untouched. Never equate an empty
worktree with a fully pushed or live site;
local commits may be ahead of the remote. See `GO_WORKBENCH.md` for the
keyboard, responsive layout, refresh, and session-progress requirements.
An editor tab left open across a deployment MUST detect that its versioned
browser script has changed. It MUST show a non-disruptive reload action rather
than silently mixing old client behavior with new server data. Reload MUST
save the active text first and refuse to reload if that save fails or the text
changes during the save. The notice MUST NOT reload while the writer is typing.

## Revision identity

At least three independently identified states exist:
- Unsaved editor text (in-memory CodeMirror)
- Saved workspace source (possibly not yet committed)
- The source revision included in the *currently deployed* site.

Git HEAD is only "last committed". It MUST NOT be labeled "live" unless a
deployed build record proves that the running site corresponds to that revision.
A browser recovery copy saved on the device MUST NOT be labeled an unpublished
draft solely because it is local; save location and publication state are
different statuses.

Before comparing, the client MUST wait for the exact editor snapshot to reach
workspace storage. It MUST refuse or retry if a newer edit or file switch occurs.
Mutating operations MUST verify source digest and expected Git ref again to
avoid a time-of-check/time-of-use publish.

## Version 1 foundation (read-only)

GET /workspace/publish/review?path=posts/example.md returns the last committed
Git blob and the current saved workspace file. Requests must use the existing
loopback-only workbench gate and workspace path restrictions.

It MUST NOT write Git or site files or claim deployment support. No Git checkout
means a useful "review unavailable" state, never a fabricated baseline. A new
untracked post MUST be identified as having no previous committed revision.
Markup renders in isolated iframe previews; source diff is shown via text nodes
and cannot execute user HTML.

## Review action and discard contract

**Review changes** is the only primary editor entry point. Review shows a frozen,
exact saved draft against its clearly labeled committed baseline. The review
must offer **Publish**, **Discard changes…**, and **Keep editing**. Keep editing
must never mutate any draft. Publish may guide the writer through explicit
commit, push, and verified deployment stages; it must not declare the page live
until deployment verification succeeds.

Discard is a separate destructive action, not a synonym for closing Review or
undoing a single edit. It MUST require confirmation naming the document and the
baseline being restored. An existing tracked document reverts its workspace
draft to the exact committed blob; a never-committed document removes only that
new draft from the active workspace. Discard MUST NOT mutate unrelated files,
the Git index, HEAD, staged work, external drafts, or builder deployments.

The backend MUST validate the authorized site and document, exact reviewed
source identity, expected committed baseline, and any newer editor/outbox edits
before applying a discard. Stale or concurrent changes MUST fail closed and
require re-review; an offline client MUST retain pending edits instead of
silently discarding them. The hosted sync backend MUST record a new durable
revision or tombstone, with idempotent retry semantics and change-feed updates,
rather than erasing history or conflict copies. A successful local-only discard
MUST NOT claim remote synchronization. The loopback-only workbench endpoint
MUST NOT be exposed on hosted ingress.

The local workbench now has an experimental, revision-checked restore for
Git-tracked files, with explicit confirmation and a server-side lock against
other writes made through the same handler. The editor must refresh recovery
state and verify the saved baseline before reporting local success. This is
not a hosted atomic discard transaction, and other filesystem writers are not
covered by the in-process lock. New/untracked-file deletion remains disabled
until it has its own safe workflow. Do not enable a hosted Discard action until
the durable journal and authorization contract above are implemented.

## Next steps: publishing back end

### One-click publication isolation

The primary Publish action MUST snapshot the exact saved Markdown source and
publish it from a temporary commit whose parent is the latest confirmed origin
revision. It MUST NOT advance, rebase, reset, or stage the editor checkout's
active branch, index, or worktree. Unrelated local commits and saved files MUST
neither block nor enter the selected-post commit. A normal fast-forward push
MUST be used; force pushes are forbidden.

Before creating the candidate, compare the selected path on origin with the
common base of the editor checkout and origin. If origin changed that path,
return both versions for review and retain the saved source. Changes to other
origin paths become part of the candidate's base without prompting the writer.
The local HEAD copy MUST NOT be used as the remote conflict baseline: a post
committed only locally can be safely added when both origin and the common base
lack that path. If the saved source already equals the origin copy, report it
as already sent even when local HEAD differs or lacks the path. Only a remote
change to the selected path since the common base requires conflict review.
After a confirmed push or an exact origin match, the publisher MUST remember
that origin commit in a private per-post Git ref outside the active branch.
For the next edit, it MAY use that commit as the comparison baseline only when
the current origin descends from it and no origin commit after it changed the
post. A change to the post on origin after that receipt still requires review,
even when it restores the receipt's content (a revert). Each publish request MUST freeze the receipt it
observed before fetching origin; a newer receipt written by a concurrent
request MUST NOT silently become that request's baseline during a retry.
The receipt MUST NOT alter the editor's active
branch, index, worktree, or the source file.

**Resolving a same-post review.** A review-required response MUST include
`remote_head`, the fetched origin commit whose copy of the post the writer is
shown, and two flags:

- `remote_readable` is true when origin's copy was inspected: it was loaded,
  or origin has no file at that path. When it is false, `remote_exists` and
  `remote_source` carry no information. The review MUST NOT present the post
  as missing on origin, MUST NOT show a comparison, and MUST show the message,
  which explains that the origin copy could not be loaded.
- `resolvable` is true only for a conflict over this post that a version
  choice settles: origin changed the post, or origin has a different history.
  It MUST be false when `remote_readable` is false, and for workspace problems
  (staged changes, overlapping or colliding files, unpublished commits, a
  failed fast-forward) and for rebase recovery reports. Those messages carry
  their own instructions and MUST be shown without version-choice text.

Only when both flags are true, the review screen MUST offer these actions next
to the comparison:

- **Publish my version** sends the saved draft again with `reviewed_origin`
  set to that `remote_head`. Use it to keep the saved draft, or after merging
  the origin changes into the draft by hand.
- **Use origin version** replaces the editor draft with the origin copy and
  saves it. It publishes nothing. The editor MAY keep that `remote_head` for
  the post in memory and send it as `reviewed_origin` with the next publish of
  that post, because the draft now derives from that origin copy. This action
  is unavailable when origin has no copy of the post.
- **Back to editing** closes the comparison without a baseline change. The
  next publish compares with origin again, so the writer can merge by hand and
  then choose Publish my version.

`reviewed_origin` is optional. A value that is not a full commit hash MUST be
rejected with HTTP 400. The publisher MUST use it as the comparison baseline, ahead of the receipt and
the merge base, only when it is the fetched origin head or one of its
ancestors and no later origin commit changed the post. Otherwise the publisher MUST ignore it. The same-path rule still
applies to that baseline: if origin changed the post after the reviewed
commit, the request MUST return review-required with the new `remote_head`. A
stale review can therefore never overwrite an origin edit that the writer has
not seen. A confirmed push then records the pushed commit as the post's
receipt, so later publishes proceed without another review until origin edits
the post again. `reviewed_origin` MUST NOT change the editor branch, index,
worktree, or source file.

If origin advances between candidate creation and push, fetch and retry with
the same source snapshot a bounded number of times. A same-path race becomes
review-required. A confirmed push reports awaiting deployment until the
deployed source revision is verified.

After a failed push, the publisher MUST read the remote branch again before
classifying the failure. It is a race only when the branch moved away from the
candidate's parent. When the branch still points to that parent, origin refused
the update (for example branch protection, a pre-receive hook, or a token
without write access). The request MUST then stop without retrying and return
HTTP 403 with a distinct message that names those likely causes and says the
saved draft is unchanged. The message MUST NOT include Git or hook output,
because that output can contain credentials. The hosted publisher reports the
same distinction as `origin rejected the push` or `remote branch changed`.

The detailed local Commit and Push controls remain Git-oriented tools. The
primary Publish path uses the isolated transaction described above.

Prepare should return an opaque review token bound to the selected path, saved
source digest, baseline commit, deployment revision, and publication settings.

The confirmation request MUST be scoped to explicitly selected paths, not
"git add .". It MUST preserve unrelated worktree changes, staged files,
branches, and index state. Reject conflicting HEAD/source versions. Publish
metadata should be validated before commit and include explicit, intelligible
redirect consequences for slug/path changes.

A Git commit is not deployment success. Push, build, deployment, verification,
and optional PR review are separately observable states. A failed deployment
MUST keep the revision recoverable and avoid showing "Published" prematurely.
The UI should support publishing a single post, a selected group, or an explicit
site-wide release, each displaying its scope.

After the remote confirms a push, the review dialog MUST close and the editor
MUST announce **Pushed to origin · live status not verified** outside the
dialog. The user MUST still be able to check the pushed commit's deployment
status from the editor. A lost or failed push response MUST NOT be reported as a
confirmed push.

If the remote branch moves before or after the local one-page commit, the editor
MUST keep the saved source and make one bounded sync attempt. It MUST fast-forward
when local HEAD is an ancestor of the fetched remote head and the reviewed path
is unchanged. If the local branch contains only the reviewed one-page commit
after a common base, it MAY rebase that commit onto the fetched remote head only
when committed and uncommitted changed-path sets do not overlap. It MUST preserve
unrelated unstaged drafts. Before rebasing, it MUST verify that Git's checkout
representation of the reviewed commit matches the exact saved source. When
checkout transformations cannot be verified, including custom filters or
changes to Git attributes, it MUST stop for review rather than rewrite the
saved post. After a successful sync, it MUST recheck the reviewed
source and remote head before committing or pushing.

If the reviewed path changed remotely, histories have no common base, the local
branch contains other unpublished commits, staged changes exist, or Git cannot
prove that unrelated edits are safe to carry forward, the editor MUST preserve
both copies and show a comparison with the remote copy. It MUST NOT offer an
identical blind retry. A forced remote update MUST never trigger a forced push
or a silent hard reset. Any reset that discards local work MUST be a separate
confirmed action with a recoverable backup.

`POST /workspace/publish/sync` MUST require the same-origin workspace mutation
guard and exact expected local HEAD. Hosted fetches MUST use the dedicated
publisher's configured branch and allowlisted origin; the browser MUST NOT
receive Git credentials or select a remote/refspec. Sync MUST update only the
current local branch and worktree. It MUST reject an in-progress Git operation
or staged changes. A successful response identifies the resulting local HEAD.

Each sync phase MUST have its own time budget: the local checks, the remote
fetch, the Git command that changes the checkout (fast-forward or rebase), and
recovery. A slow fetch MUST NOT shorten the rebase budget. Once Git starts
changing the checkout, a closed browser request MUST NOT stop it. When a
checkout budget expires, the server MUST first ask Git to stop cleanly so it
removes its lock files. Only if Git does not exit may the server kill it.
Windows supports only the kill, and there `git.exe` is often a launcher that
runs the real Git as a child. The server MUST stop the whole process tree,
because killing only the launcher leaves the real Git changing the checkout
while recovery runs.

Before a rebase, the server MUST record the tracked saved drafts as a stash
commit under `refs/markata/publish-sync/drafts/<commit>`. Git's autostash
alone is not enough: a killed Git process can leave the drafts reachable only
from interrupted rebase state. If the rebase fails or is stopped, recovery
MUST use a new budget, not the expired one. It MUST run `git rebase --abort`
and confirm that HEAD, the branch, the saved post, and every tracked draft
match the state before the sync. When it confirms this, it MUST delete the
backup ref and report that the sync was undone. When abort fails or the state
cannot be confirmed, it MUST keep the backup ref and return `review-required`
with a message that names the reviewed post's commit, the drafts commit and
its ref, any stale `index.lock` to delete, and the commands to finish:
`git rebase --abort`, then `git stash apply <commit>` if drafts are still
missing. A successful sync MUST also confirm the drafts before it deletes the
backup ref.

Power users MAY opt into Git details and a full Pierre source diff. The default
experience must be a rendered content review. A rich unified rendered diff must
respect paragraph, heading, list, table, code, image, container and frontmatter
semantics, with fallbacks for unrepresentable changes. Important link-target,
script, asset and metadata modifications MUST remain discoverable.

## Tests

Cover command-button-shortcut parity, all editor keymaps, interrupted autosave,
workspace change while reviewing, scratch files, new/untracked posts, missing Git,
large diffs, injected HTML, hidden metadata changes, mobile tap and swipe,
keyboard focus, exact source bytes, preview rendering failures, unrelated staged
files, Git conflicts, failed builds, stale deployments, and explicit confirmation.
The browser suite MUST include an isolated end-to-end path that edits boolean and
tag frontmatter through Page details, opens review with Rendered diff selected,
switches comparison tabs, edits the commit message, commits the selected page,
and pushes to a temporary bare Git remote. It MUST verify the exact remote commit
message and revision, and MUST NOT use a developer site or production remote.
Sync coverage MUST verify fast-forward with a saved draft on another path,
rebase of one reviewed page commit across an unrelated remote commit, and a
same-page conflict that shows both versions without changing local HEAD or
working source. Staged changes, multiple local commits, and overlapping saved
paths MUST remain unchanged and block automatic sync. Interrupted-rebase
coverage MUST stall a real rebase after the autostash and check three cases:
a stopped rebase that recovery fully undoes; a hard-killed rebase whose abort
fails, where the reported steps restore the drafts; and a fetch that spends
its whole budget without starving the rebase.


## Publishing implementation progress (experimental stack)

- The review surface can compare exact last-committed and saved versions, show
  semantic metadata warnings, render side-by-side, and show a source diff.
- Committing and pushing are **separate** explicit operations. The commit
  endpoint checks expected HEAD and source SHA-256 and stages the approved
  source in an isolated Git index. Publication flags must already indicate
  public content before a Git commit. The UI offers an explicit Mark as
  public action, then reopens review.
- A remote branch change permits one guarded sync attempt: fast-forward an
  unchanged reviewed path or rebase the single reviewed page commit when all
  remote changes are on separate paths. A same-page or uncertain overlap shows
  the origin copy beside the saved editor copy and makes no overwrite.
- A successful Git push is still **not** a verified public deployment. Live
  status needs a deployment-specific integration and content revision receipt.
- The rendered-diff comparison aligns structural blocks and annotates plain
  text word differences; tables, code, diagrams, and complex containers use
  whole-block comparisons. The side-by-side rendering remains authoritative.
- Full source review uses Pierre's vanilla FileDiff, compiled to a local,
  lazy-loaded optional asset. Never fetch third-party code at publish time.
  Initialize it only after the Full diff panel is visible so it can measure
  its container. The UI must report an initialization failure instead of
  leaving an empty viewer. Build the asset with tools/publish-diffs. The
  lightweight source diff must continue working without that asset.

The code is intentionally marked experimental until the exact Git workflow,
bundled asset, Playwright and deployment recovery paths are verified.

## Hosted Git credential isolation

Hosted deployments MUST mount the Git SSH Secret only into a short-lived init
container, which copies it to an ephemeral volume with owner-only permissions
for the dedicated Git publisher process. The publisher runtime UID MUST resolve
to a passwd entry for OpenSSH, and the private key MUST be owned by that UID.
The editor MUST NOT receive either key volume, `GIT_SSH_COMMAND`, or an SSH
agent socket. It may request remote readiness, fetch for guarded sync, and push
only through the publisher's local Unix socket.

The hosted Helm deployment MUST prepare the shared checkout so the non-root
publisher can write fetched Git objects and its sync refs. This preparation
MUST support existing root-owned checkouts and preserve the worktree, index,
and branch revisions. The init container that prepares the checkout MUST NOT
mount the publisher's SSH key.

The publisher MUST use an operator-configured HTTPS GitHub origin and branch,
and MUST reject any checkout whose configured fetch origin differs from those
values. Network commands MUST use the fixed allowlisted SSH URL, regardless of
mutable checkout push settings. Readiness MUST verify that the requested local
HEAD and branch still match the checkout before reading the remote branch. The
push source MUST be the reviewed commit hash, not a mutable local branch name.
A push MUST be a non-forced fast-forward of exactly one commit whose sole
changed path is a regular Markdown blob; the remote branch MUST equal that
commit's parent. The publisher MUST verify the remote points to the requested
commit after pushing. If a retry finds that the remote already points to that
exact reviewed commit, it MUST acknowledge the existing push as successful
without pushing again.

The editor can write the shared checkout's `.git/config`, so the publisher
MUST NOT let that file affect any command that holds the SSH key. Every
network command (`ls-remote`, `fetch`, `push`) MUST run in a throwaway Git
directory that the publisher creates and configures. That directory shares
only the checkout's object store and shallow boundary; it MUST NOT read the
checkout's config, so `url.*.insteadOf`, `url.*.pushInsteadOf`, `remote.*`,
`protocol.*`, `core.alternateRefsCommand`, and config includes have no effect.
It MUST disable automatic garbage collection and maintenance, because it holds
none of the checkout's refs. After a fetch, the publisher writes only its sync
ref back to the checkout. Every publisher Git command MUST set
`GIT_ALLOW_PROTOCOL` to the configured transport (`ssh`), its own
`GIT_SSH_COMMAND` and `GIT_SSH_VARIANT`, and command-line overrides for
`core.hooksPath` and `core.fsmonitor`. System and global Git config and
inherited `GIT_*` and `SSH_*` variables MUST be ignored.

Commit verification (`rev-list`, `diff-tree`, `ls-tree` on the candidate) MUST
run in the same throwaway directory as the push, so it inspects exactly the
objects the push transfers. The checkout's `refs/replace/*` and `info/grafts`
are editor-writable and could otherwise show verification a different commit
graph. Every publisher Git command MUST also set `GIT_NO_REPLACE_OBJECTS=1` and
`GIT_GRAFT_FILE=/dev/null`. Remaining local plumbing in the checkout
(`rev-parse`, `symbolic-ref`, `config --get`, `update-ref`) MUST NOT contact a
remote. The publisher MUST parse Git stdout independently of stderr diagnostics
and treat a nonzero exit status as a failed command.

The publisher MUST log each accepted or rejected push with the branch, short
commit ID, and outcome. Logs MUST NOT include document source, authentication
material, or request bodies.

The Unix socket MUST remain private to the pod and MUST NOT be exposed through
an HTTP or Kubernetes Service. Hlab Auth continues to authorize editor
requests. The publisher is a credential boundary, not an alternate browser
authentication path; a request to publish is accepted only through the editor's
existing authenticated review, commit, and push flow.

Hosted editor startup probes MUST allow at least ten minutes for initial
workspace discovery and filesystem watcher registration before restarting the
container. Readiness probes remain short after the HTTP listener starts.
