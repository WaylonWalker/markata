package workbench

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Origin sync states reported to the editor.
const (
	originSyncPending = "pending"
	originSyncCurrent = "current"
	originSyncBlocked = "blocked"
	originSyncFailed  = "error"
)

// gitBlobType is the ls-tree object type of a file.
const gitBlobType = "blob"

// gitHeadRef names the checked-out commit.
const gitHeadRef = "HEAD"

// originSyncMaxPaths bounds the blocking paths reported to the browser.
const originSyncMaxPaths = 20

// originSyncStatus is the last hosted origin sync outcome. Writers see it in
// the Changes panel, so a stalled authoring checkout is never silent.
type originSyncStatus struct {
	State     string    `json:"state"`
	CheckedAt time.Time `json:"checked_at,omitzero"`
	// CurrentAt is the last check that left the checkout at origin's head.
	CurrentAt time.Time `json:"current_at,omitzero"`
	Message   string    `json:"message,omitempty"`
	// Paths lists drafts that block the update, when that is the cause.
	Paths []string `json:"paths,omitempty"`
}

type originSyncTracker struct {
	mu      sync.Mutex
	enabled bool
	status  originSyncStatus
	kick    chan struct{}
	// unrestored lists paths whose index entries still hold origin's blob
	// after a refused fast-forward. The next run restores them first.
	unrestored []string
}

// originSyncRestoreError reports index entries that could not be returned to
// HEAD after a refused fast-forward.
type originSyncRestoreError struct {
	paths []string
}

func (e *originSyncRestoreError) Error() string {
	return originSyncRestoreMessage + ": " + strings.Join(e.paths, ", ")
}

const originSyncRestoreMessage = "origin sync could not unstage drafts after a refused update and will retry; " +
	"if this persists, make sure no other Git command is running and remove a stale .git/index.lock"

// originSyncUnconfirmedError reports a completed fast-forward whose drafts
// could not be confirmed afterwards. The checkout is at origin's head.
type originSyncUnconfirmedError struct {
	path string
}

func (e *originSyncUnconfirmedError) Error() string {
	return "authoring checkout fast-forwarded, but draft " + e.path + " could not be confirmed"
}

// originSyncBlockedError reports drafts or files that stop a fast-forward.
type originSyncBlockedError struct {
	reason string
	paths  []string
}

func (e *originSyncBlockedError) Error() string {
	return e.reason + ": " + strings.Join(e.paths, ", ")
}

func newOriginSyncBlockedError(reason string, paths []string) *originSyncBlockedError {
	sorted := append([]string(nil), paths...)
	sort.Strings(sorted)
	return &originSyncBlockedError{reason: reason, paths: sorted}
}

// StartHostedOriginSync keeps an isolated authoring checkout current with
// origin. It never runs for a local editor or a hosted editor without an
// explicit interval, so older shared-checkout installations remain unchanged.
func (h *Handler) StartHostedOriginSync(ctx context.Context, interval time.Duration) error {
	if h.hostedAuth == nil || h.gitPublisher == nil {
		return errors.New("hosted origin sync requires hosted authentication and a Git publisher")
	}
	if interval < time.Minute {
		return errors.New("hosted origin sync interval must be at least one minute")
	}
	kick := h.enableOriginSync()
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			h.runOriginSync(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-kick:
			}
		}
	}()
	return nil
}

// enableOriginSync marks origin sync as active and returns its wake channel.
// A second call returns the same channel and keeps the recorded status.
func (h *Handler) enableOriginSync() <-chan struct{} {
	h.originSync.mu.Lock()
	defer h.originSync.mu.Unlock()
	if h.originSync.enabled {
		return h.originSync.kick
	}
	h.originSync.enabled = true
	h.originSync.status = originSyncStatus{State: originSyncPending}
	h.originSync.kick = make(chan struct{}, 1)
	return h.originSync.kick
}

// requestOriginSync asks the background sync to run soon, for example after
// a confirmed publish. It never blocks and is a no-op when sync is off.
func (h *Handler) requestOriginSync() {
	h.originSync.mu.Lock()
	kick := h.originSync.kick
	h.originSync.mu.Unlock()
	if kick == nil {
		return
	}
	select {
	case kick <- struct{}{}:
	default:
	}
}

// originSyncSnapshot returns the last outcome, or nil when sync is off.
func (h *Handler) originSyncSnapshot() *originSyncStatus {
	h.originSync.mu.Lock()
	defer h.originSync.mu.Unlock()
	if !h.originSync.enabled {
		return nil
	}
	status := h.originSync.status
	status.Paths = append([]string(nil), status.Paths...)
	return &status
}

func (h *Handler) runOriginSync(ctx context.Context) {
	syncCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	changed, err := h.syncOriginOnce(syncCtx)
	cancel()
	if ctx.Err() != nil {
		return
	}
	h.recordOriginSync(time.Now(), err)
	if err != nil {
		log.Printf("hosted editor origin sync: %v", err)
	} else if changed {
		log.Printf("hosted editor origin sync: authoring checkout fast-forwarded")
	}
}

func (h *Handler) recordOriginSync(now time.Time, err error) {
	h.originSync.mu.Lock()
	defer h.originSync.mu.Unlock()
	status := originSyncStatus{State: originSyncCurrent, CheckedAt: now, CurrentAt: now}
	if err != nil {
		status.CurrentAt = h.originSync.status.CurrentAt
		status.State = originSyncFailed
		status.Message = err.Error()
		var blocked *originSyncBlockedError
		var restore *originSyncRestoreError
		var unconfirmed *originSyncUnconfirmedError
		switch {
		case errors.As(err, &blocked):
			status.State = originSyncBlocked
			status.Message = blocked.reason
			status.Paths = blocked.paths
		case errors.As(err, &restore):
			status.Message = originSyncRestoreMessage
			status.Paths = restore.paths
		case errors.As(err, &unconfirmed):
			// HEAD reached origin; only the draft check failed.
			status.CurrentAt = now
			status.Paths = []string{unconfirmed.path}
		}
		if len(status.Paths) > originSyncMaxPaths {
			status.Paths = status.Paths[:originSyncMaxPaths]
		}
	}
	h.originSync.status = status
}

// syncOriginOnce refuses divergent history, overlapping drafts, and file
// collisions. Git's no-overwrite flags provide a final check under the write
// lock before the branch is moved.
//
// A draft that overlaps an origin change does not block the update when
// origin's copy is one the writer already has: the draft equals it, or it is
// the copy this editor last confirmed publishing for that path. Git keeps
// those drafts in place while HEAD moves to origin.
func (h *Handler) syncOriginOnce(ctx context.Context) (bool, error) {
	branch, err := gitOutput(ctx, h.root, "symbolic-ref", "-q", "HEAD")
	branch = strings.TrimSpace(branch)
	if err != nil || !branchPattern.MatchString(branch) {
		return false, errors.New("authoring checkout has no named branch")
	}
	remote, err := h.gitPublisher.FetchCandidate(ctx, branch)
	if err != nil || !gitHashPattern.MatchString(remote) {
		return false, errors.New("cannot fetch the configured origin branch")
	}
	h.workspaceWriteMu.Lock()
	defer h.workspaceWriteMu.Unlock()
	if err := h.retryOriginIndexRestore(ctx); err != nil {
		return false, err
	}
	head, err := gitOutput(ctx, h.root, "rev-parse", "HEAD")
	head = strings.TrimSpace(head)
	if err != nil || !gitHashPattern.MatchString(head) {
		return false, errors.New("cannot read authoring checkout HEAD")
	}
	if head == remote {
		return false, nil
	}
	if _, err := gitOutput(ctx, h.root, "merge-base", "--is-ancestor", head, remote); err != nil {
		return false, errors.New("authoring checkout has local commits; preserve and reconcile them before origin sync")
	}
	incoming, err := publishChangedPaths(ctx, h.root, head, remote)
	if err != nil {
		return false, errors.New("cannot inspect incoming origin changes")
	}
	working, err := publishWorkingPaths(ctx, h.root, head)
	if err != nil {
		return false, errors.New("cannot inspect authoring drafts")
	}
	settled, err := settledOriginPaths(ctx, h.root, head, remote, intersectPaths(incoming, working))
	if err != nil {
		return false, errors.New("cannot compare authoring drafts with origin")
	}
	if blocking := unsettledPaths(intersectPaths(incoming, working), settled); len(blocking) != 0 {
		return false, newOriginSyncBlockedError("origin changed these drafts since this editor last saw them; publish or review them to resume origin updates", blocking)
	}
	collisions, err := publishIncomingCollisions(ctx, h.root, head, remote)
	if err != nil {
		return false, errors.New("cannot inspect incoming file collisions")
	}
	if blocking := unsettledPaths(collisions, settled); len(blocking) != 0 {
		return false, newOriginSyncBlockedError("origin adds files where the authoring checkout already has untracked or ignored files", blocking)
	}
	if err := stageSettledOriginPaths(ctx, h.root, settled); err != nil {
		if restoreErr := h.restoreSettledOriginIndex(ctx, settled); restoreErr != nil {
			return false, restoreErr
		}
		return false, errors.New("cannot prepare published drafts for origin sync; drafts remain saved")
	}
	if err := originSyncFastForward(ctx, h.root, remote); err != nil {
		if restoreErr := h.restoreSettledOriginIndex(ctx, settled); restoreErr != nil {
			return false, restoreErr
		}
		return false, errors.New("git refused to fast-forward the authoring checkout; drafts remain saved")
	}
	for _, path := range sortedSettledPaths(settled) {
		if current, err := os.ReadFile(filepath.Join(h.root, filepath.FromSlash(path))); err != nil || !bytes.Equal(current, settled[path].draft) {
			return true, &originSyncUnconfirmedError{path: path}
		}
	}
	return true, nil
}

// defaultOriginSyncFastForward moves the authoring branch to origin. Git's
// no-overwrite flags are the final guard for drafts.
func defaultOriginSyncFastForward(ctx context.Context, root, remote string) error {
	return publishGitMutation(ctx, root, "merge", "--ff-only", "--no-overwrite-ignore", "--no-autostash", "--no-edit", remote)
}

// originSyncFastForward is replaced by tests to simulate a refused update.
var originSyncFastForward = defaultOriginSyncFastForward

// settledOriginEntry is origin's copy of a path whose draft may stay in place.
type settledOriginEntry struct {
	mode, blob string
	draft      []byte
}

// settledOriginPaths returns the overlapping paths whose origin copy the
// writer already has. Staged paths, symlinks, deletions on origin, and paths
// without a matching draft or publish receipt are never settled.
func settledOriginPaths(ctx context.Context, root, head, remote string, overlap []string) (map[string]settledOriginEntry, error) {
	settled := make(map[string]settledOriginEntry)
	if len(overlap) == 0 {
		return settled, nil
	}
	stagedOutput, err := publishGitOutput(ctx, root, "diff", "--cached", "--no-renames", "--name-only", "-z", head)
	if err != nil {
		return nil, err
	}
	staged := gitNULPaths(stagedOutput)
	for _, path := range overlap {
		if staged[path] {
			continue
		}
		mode, blob, ok, err := originRegularBlob(ctx, root, remote, path)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxSource {
			continue
		}
		draft, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			continue
		}
		origin, err := publishGitOutput(ctx, root, "cat-file", "blob", blob)
		if err != nil {
			return nil, err
		}
		if bytes.Equal(draft, origin) || publishedFromThisEditor(ctx, root, remote, path, blob) {
			settled[path] = settledOriginEntry{mode: mode, blob: blob, draft: draft}
		}
	}
	return settled, nil
}

// publishedFromThisEditor reports whether origin's blob for path is the one
// recorded by this editor's last confirmed publish of that path.
func publishedFromThisEditor(ctx context.Context, root, remote, path, blob string) bool {
	receipt, err := isolatedPublishReceipt(ctx, root, path)
	if err != nil || receipt == "" {
		return false
	}
	if !originBaselineFor(ctx, root, receipt, remote, path) {
		return false
	}
	_, published, ok, err := originRegularBlob(ctx, root, receipt, path)
	return err == nil && ok && published == blob
}

// originBaselineFor reports whether base is in origin's history and no origin
// commit after it changed path. Equal content alone is not enough: a revert
// to an older copy is still a change the writer has not seen.
func originBaselineFor(ctx context.Context, root, base, remote, path string) bool {
	if _, err := commitGit(ctx, root, "", "merge-base", "--is-ancestor", base, remote); err != nil {
		return false
	}
	touched, err := commitGit(ctx, root, "", "rev-list", "-1", base+".."+remote, "--", path)
	return err == nil && touched == ""
}

// originRegularBlob returns the mode and blob of a regular file at revision.
func originRegularBlob(ctx context.Context, root, revision, path string) (mode, blob string, ok bool, err error) {
	output, err := publishGitOutput(ctx, root, "ls-tree", "-z", "--full-tree", revision, "--", path)
	if err != nil {
		return "", "", false, err
	}
	entry := strings.SplitN(strings.TrimSuffix(string(output), "\x00"), "\t", 2)
	if len(entry) != 2 || entry[1] != path {
		return "", "", false, nil
	}
	fields := strings.Fields(entry[0])
	if len(fields) != 3 || fields[1] != gitBlobType || !gitHashPattern.MatchString(fields[2]) || fields[0] != "100644" && fields[0] != "100755" {
		return "", "", false, nil
	}
	return fields[0], fields[2], true, nil
}

func unsettledPaths(paths []string, settled map[string]settledOriginEntry) []string {
	var blocking []string
	for _, path := range paths {
		if _, ok := settled[path]; !ok {
			blocking = append(blocking, path)
		}
	}
	return blocking
}

// stageSettledOriginPaths records origin's blob in the index for each settled
// path. A fast-forward then keeps those index entries and leaves the drafts
// in the worktree untouched.
func stageSettledOriginPaths(ctx context.Context, root string, settled map[string]settledOriginEntry) error {
	for path, entry := range settled {
		if err := publishGitMutation(ctx, root, "update-index", "--add", "--cacheinfo", entry.mode+","+entry.blob+","+path); err != nil {
			return err
		}
	}
	return nil
}

func sortedSettledPaths(settled map[string]settledOriginEntry) []string {
	paths := make([]string, 0, len(settled))
	for path := range settled {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

// restoreSettledOriginIndex returns settled index entries to HEAD after a
// refused fast-forward. It never changes the worktree. On failure it records
// the paths so the next run restores them before anything else.
func (h *Handler) restoreSettledOriginIndex(ctx context.Context, settled map[string]settledOriginEntry) error {
	if len(settled) == 0 {
		return nil
	}
	return h.restoreOriginIndex(ctx, sortedSettledPaths(settled))
}

func (h *Handler) restoreOriginIndex(ctx context.Context, paths []string) error {
	restoreCtx, cancel := detachedSyncContext(ctx, defaultPublishSyncTimeouts.recovery)
	defer cancel()
	err := publishGitMutation(restoreCtx, h.root, append([]string{"reset", "-q", gitHeadRef, "--"}, paths...)...)
	h.originSync.mu.Lock()
	defer h.originSync.mu.Unlock()
	if err != nil {
		log.Printf("hosted editor origin sync: cannot restore index entries for %s: %v", strings.Join(paths, ", "), err)
		h.originSync.unrestored = append([]string(nil), paths...)
		return &originSyncRestoreError{paths: append([]string(nil), paths...)}
	}
	h.originSync.unrestored = nil
	return nil
}

// retryOriginIndexRestore finishes an index restore that failed on an
// earlier run. The caller holds the workspace write lock.
func (h *Handler) retryOriginIndexRestore(ctx context.Context) error {
	h.originSync.mu.Lock()
	paths := append([]string(nil), h.originSync.unrestored...)
	h.originSync.mu.Unlock()
	if len(paths) == 0 {
		return nil
	}
	return h.restoreOriginIndex(ctx, paths)
}
