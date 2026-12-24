package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/WaylonWalker/markata/pkg/editorworkspace"
)

const publishSyncStatus = "synced"

// publishSyncDraftRefPrefix holds backups of tracked drafts taken before a
// sync rebase. A ref is removed once the drafts are confirmed back in place.
const publishSyncDraftRefPrefix = "refs/markata/publish-sync/drafts/"

// publishSyncTimeouts bounds each sync phase on its own, so a slow fetch can
// never cut short the local rebase or the recovery after it. Zero fields use
// defaultPublishSyncTimeouts.
type publishSyncTimeouts struct {
	fetch    time.Duration
	inspect  time.Duration
	apply    time.Duration
	recovery time.Duration
}

var defaultPublishSyncTimeouts = publishSyncTimeouts{
	fetch:    30 * time.Second,
	inspect:  15 * time.Second,
	apply:    30 * time.Second,
	recovery: 15 * time.Second,
}

func (h *Handler) syncTimeouts() publishSyncTimeouts {
	limits := h.publishSyncTimeouts
	for _, limit := range []struct {
		value    *time.Duration
		fallback time.Duration
	}{
		{&limits.fetch, defaultPublishSyncTimeouts.fetch},
		{&limits.inspect, defaultPublishSyncTimeouts.inspect},
		{&limits.apply, defaultPublishSyncTimeouts.apply},
		{&limits.recovery, defaultPublishSyncTimeouts.recovery},
	} {
		if *limit.value <= 0 {
			*limit.value = limit.fallback
		}
	}
	return limits
}

// detachedSyncContext starts a fresh budget that a closed browser request
// cannot cancel. Git must not be stopped halfway through changing the
// checkout just because the writer navigated away.
func detachedSyncContext(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), limit)
}

type publishSyncRequest struct {
	Path    string `json:"path"`
	Head    string `json:"head"`
	Version string `json:"version"`
}

type publishSyncResult struct {
	Status       string `json:"status"`
	Head         string `json:"head"`
	RemoteHead   string `json:"remote_head,omitempty"`
	Message      string `json:"message,omitempty"`
	RemoteSource string `json:"remote_source,omitempty"`
	RemoteExists bool   `json:"remote_exists"`
	// RemoteReadable is true when the origin copy was inspected: it was read,
	// or origin has no file there. False means RemoteExists says nothing.
	RemoteReadable bool `json:"remote_readable"`
	// Resolvable marks a same-post conflict the writer can settle by keeping
	// their draft or taking origin's. Workspace problems and rebase recovery
	// instructions are not resolvable that way.
	Resolvable bool `json:"resolvable"`
}

// errPublishOriginChangedPost reports that origin edited the post being
// synced, which the writer resolves by choosing a version.
var errPublishOriginChangedPost = errors.New("origin changed this post; compare both copies before choosing what to keep")

// servePublishSync makes one guarded attempt to align the editor checkout with
// origin. It only fast-forwards or rebases one reviewed, single-file commit.
//
//nolint:gocyclo // The explicit Git safety gates make the sync transaction auditable.
func (h *Handler) servePublishSync(w http.ResponseWriter, r *http.Request) {
	var req publishSyncRequest
	if !h.readPublishInput(w, r, &req) {
		return
	}
	if !gitHashPattern.MatchString(req.Head) || !gitHashPattern.MatchString(req.Version) {
		fail(w, http.StatusBadRequest, "expected revision and source hashes are required")
		return
	}
	root, relative, err := h.publishPath(req.Path)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "select a publishable site Markdown post")
		return
	}
	source, err := h.workspace.Read(req.Path)
	if err != nil || editorworkspace.SourceVersion(source) != req.Version {
		fail(w, http.StatusConflict, "saved post changed; review the current version before syncing")
		return
	}
	limits := h.syncTimeouts()
	checkCtx, cancelCheck := context.WithTimeout(r.Context(), limits.inspect)
	defer cancelCheck()
	head, err := commitGit(checkCtx, root, "", "rev-parse", "HEAD")
	if err != nil || head != req.Head {
		fail(w, http.StatusConflict, "repository changed; refresh the review before syncing")
		return
	}
	branch, err := commitGit(checkCtx, root, "", "symbolic-ref", "-q", "HEAD")
	if err != nil || !branchPattern.MatchString(branch) {
		fail(w, http.StatusConflict, "publishing requires a named local branch")
		return
	}
	if err := rejectActiveGitOperation(checkCtx, root); err != nil {
		fail(w, http.StatusConflict, "finish the active Git operation before syncing")
		return
	}
	if _, err := commitGit(checkCtx, root, "", "remote", "get-url", "--push", "origin"); err != nil {
		fail(w, http.StatusUnprocessableEntity, "a Git origin remote is required for publishing")
		return
	}
	cancelCheck()

	fetchCtx, cancelFetch := context.WithTimeout(r.Context(), limits.fetch)
	remoteHead, err := h.fetchPublishRemote(fetchCtx, root, branch, head)
	cancelFetch()
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "cannot fetch origin; no local changes were changed")
		return
	}
	// Comparing and applying get budgets the fetch did not spend.
	ctx, cancel := context.WithTimeout(r.Context(), limits.inspect)
	defer cancel()
	staged, err := publishGitOutput(ctx, root, "diff", "--cached", "--name-only", "-z")
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "cannot inspect staged Git changes")
		return
	}
	if len(staged) != 0 {
		h.writePublishSyncReview(ctx, w, root, relative, head, remoteHead,
			"Staged changes are present. Your saved files are safe; review them before syncing.")
		return
	}
	if remoteHead == head {
		writePublishSyncResult(w, http.StatusOK, publishSyncResult{Status: publishSyncStatus, Head: head, RemoteHead: remoteHead})
		return
	}

	base, err := commitGit(ctx, root, "", "merge-base", head, remoteHead)
	if err != nil || !gitHashPattern.MatchString(base) {
		h.writePublishPostConflict(ctx, w, root, relative, head, remoteHead,
			"Origin has a different Git history. Your saved version is safe; compare it with the origin copy before choosing what to keep.")
		return
	}

	if base == head {
		if changed, checkErr := publishGitPathChanged(ctx, root, head, remoteHead, relative); checkErr != nil {
			fail(w, http.StatusServiceUnavailable, "cannot compare the post with origin")
			return
		} else if changed {
			h.writePublishPostConflict(ctx, w, root, relative, head, remoteHead,
				"Origin changed this post. Your saved version is safe; compare both copies before choosing what to keep.")
			return
		}
		incoming, err := publishChangedPaths(ctx, root, head, remoteHead)
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "cannot inspect files changed on origin")
			return
		}
		working, err := publishWorkingPaths(ctx, root, head)
		if err != nil {
			fail(w, http.StatusServiceUnavailable, "cannot inspect saved workspace changes")
			return
		}
		if overlap := intersectPaths(incoming, working); len(overlap) != 0 {
			h.writePublishSyncReview(ctx, w, root, relative, head, remoteHead,
				"Origin and this workspace both changed at least one file. Your saved files are safe; review the overlap before syncing.")
			return
		}
		if collisions, err := publishIncomingCollisions(ctx, root, head, remoteHead); err != nil {
			fail(w, http.StatusServiceUnavailable, "cannot inspect saved workspace changes")
			return
		} else if len(collisions) != 0 {
			h.writePublishSyncReview(ctx, w, root, relative, head, remoteHead,
				"Origin adds a file where this workspace already has an untracked or ignored file. Your saved files are safe; review them before syncing.")
			return
		}
		if current, err := commitGit(ctx, root, "", "rev-parse", "HEAD"); err != nil || current != head {
			fail(w, http.StatusConflict, "repository changed during sync; refresh the review")
			return
		}
		applyCtx, cancelApply := detachedSyncContext(ctx, limits.apply)
		defer cancelApply()
		if err := publishGitMutation(applyCtx, root, "merge", "--ff-only", "--no-overwrite-ignore", "--no-autostash", "--no-edit", remoteHead); err != nil {
			h.writePublishSyncReview(ctx, w, root, relative, head, remoteHead,
				"Git could not safely fast-forward this workspace. Your saved version is safe; compare it with origin.")
			return
		}
		newHead, err := commitGit(applyCtx, root, "", "rev-parse", "HEAD")
		if err != nil || newHead != remoteHead {
			fail(w, http.StatusServiceUnavailable, "sync result could not be confirmed; inspect the local Git state")
			return
		}
		writePublishSyncResult(w, http.StatusOK, publishSyncResult{Status: publishSyncStatus, Head: newHead, RemoteHead: remoteHead})
		return
	}

	if base == remoteHead {
		h.writePublishSyncReview(ctx, w, root, relative, head, remoteHead,
			"This workspace has unpublished commits. Review them before publishing this post.")
		return
	}
	if err := h.rebaseReviewedPublishCommit(ctx, limits, root, relative, branch, head, base, remoteHead, source); err != nil {
		if errors.Is(err, errPublishOriginChangedPost) {
			h.writePublishPostConflict(ctx, w, root, relative, head, remoteHead, err.Error())
			return
		}
		h.writePublishSyncReview(ctx, w, root, relative, head, remoteHead, err.Error())
		return
	}
	confirmCtx, cancelConfirm := detachedSyncContext(ctx, limits.recovery)
	defer cancelConfirm()
	newHead, err := commitGit(confirmCtx, root, "", "rev-parse", "HEAD")
	if err != nil || !gitHashPattern.MatchString(newHead) {
		fail(w, http.StatusServiceUnavailable, "sync result could not be confirmed; inspect the local Git state")
		return
	}
	writePublishSyncResult(w, http.StatusOK, publishSyncResult{Status: publishSyncStatus, Head: newHead, RemoteHead: remoteHead})
}

func (h *Handler) fetchPublishRemote(ctx context.Context, root, branch, head string) (string, error) {
	var remote string
	var err error
	if h.gitPublisher != nil {
		remote, err = h.gitPublisher.FetchRemote(ctx, branch, head)
	} else {
		ref := gitPublisherSyncRef(branch)
		_, err = commitGit(ctx, root, "", "fetch", "--no-tags", "origin", "+"+branch+":"+ref)
		if err == nil {
			remote, err = commitGit(ctx, root, "", "rev-parse", "--verify", ref)
		}
	}
	if err != nil || !gitHashPattern.MatchString(remote) {
		return "", errors.New("remote fetch failed")
	}
	return remote, nil
}

func (h *Handler) rebaseReviewedPublishCommit(ctx context.Context, limits publishSyncTimeouts, root, relative, branch, head, base, remoteHead, source string) error {
	count, err := commitGit(ctx, root, "", "rev-list", "--count", base+".."+head)
	if err != nil || count != "1" {
		return errors.New("only this post's single unpublished commit can be synced automatically; review other local commits before publishing")
	}
	changed, err := publishChangedPaths(ctx, root, base, head)
	if err != nil || len(changed) != 1 || !changed[relative] {
		return errors.New("the unpublished commit contains other files; review local commits before publishing")
	}
	if changedOnOrigin, err := publishGitPathChanged(ctx, root, base, remoteHead, relative); err != nil {
		return errors.New("cannot compare this post with origin")
	} else if changedOnOrigin {
		return errPublishOriginChangedPost
	}
	remoteChanges, err := publishChangedPaths(ctx, root, base, remoteHead)
	if err != nil {
		return errors.New("cannot inspect files changed on origin")
	}
	working, err := publishWorkingPaths(ctx, root, head)
	if err != nil {
		return errors.New("cannot inspect saved workspace changes")
	}
	if err := verifyPublishRebaseWorkspace(ctx, root, relative, head, remoteHead, remoteChanges, working); err != nil {
		return err
	}
	if err := verifyPublishRebaseCheckout(ctx, root, relative, head, source, remoteChanges, working); err != nil {
		return err
	}
	tracked, err := publishGitOutput(ctx, root, "diff", "--no-renames", "--name-only", "-z", head)
	if err != nil {
		return errors.New("cannot inspect saved workspace changes")
	}
	// These paths must hold the same bytes after the sync, whatever happens.
	keep := gitNULPaths(tracked)
	keep[filepath.ToSlash(relative)] = true
	if current, err := commitGit(ctx, root, "", "rev-parse", "HEAD"); err != nil || current != head {
		return errors.New("repository changed during sync; refresh the review")
	}
	drafts, err := backupPublishDrafts(ctx, root)
	if err != nil {
		return errors.New("cannot back up saved workspace changes; review them before syncing")
	}

	applyCtx, cancelApply := detachedSyncContext(ctx, limits.apply)
	rebaseErr := publishGitMutation(applyCtx, root, "rebase", "--autostash", "--onto", remoteHead, base)
	cancelApply()
	// The rebase may have spent its whole budget, so recovery gets a new one.
	recoverCtx, cancelRecover := detachedSyncContext(ctx, limits.recovery)
	defer cancelRecover()
	if rebaseErr != nil {
		return recoverPublishRebase(recoverCtx, root, branch, head, drafts, keep)
	}
	if current, err := commitGit(recoverCtx, root, "", "rev-parse", "HEAD"); err != nil || current == head {
		return publishDraftsKeptError("Git did not create an updated commit.", drafts)
	}
	if !publishPathsMatch(recoverCtx, root, publishDraftsBase(drafts, head), keep) {
		return publishDraftsKeptError("Git replayed this post, but your saved files could not be confirmed.", drafts)
	}
	releasePublishDrafts(recoverCtx, root, drafts)
	return nil
}

// backupPublishDrafts records tracked workspace changes as a stash commit
// under a private ref before Git's autostash removes them from the worktree.
// They stay reachable even if Git is killed and its rebase state is lost. It
// returns "" when there are no tracked changes; untracked files are not
// touched by the rebase.
func backupPublishDrafts(ctx context.Context, root string) (string, error) {
	output, err := publishGitOutput(ctx, root, "stash", "create", "markata-go publish sync: saved drafts")
	if err != nil {
		return "", err
	}
	drafts := strings.TrimSpace(string(output))
	if drafts == "" {
		return "", nil
	}
	if !gitHashPattern.MatchString(drafts) {
		return "", errors.New("unexpected git stash output")
	}
	if _, err := commitGit(ctx, root, "", "update-ref", "-m", "markata-go publish sync: saved drafts", publishSyncDraftRefPrefix+drafts, drafts, ""); err != nil {
		return "", err
	}
	return drafts, nil
}

// releasePublishDrafts drops a backup ref once its drafts are confirmed in
// the worktree. A failure only leaves a harmless extra ref.
func releasePublishDrafts(ctx context.Context, root, drafts string) {
	if drafts == "" {
		return
	}
	if _, err := commitGit(ctx, root, "", "update-ref", "-d", publishSyncDraftRefPrefix+drafts, drafts); err != nil {
		return
	}
}

// publishDraftsBase is the commit whose tree holds the expected saved files.
func publishDraftsBase(drafts, head string) string {
	if drafts != "" {
		return drafts
	}
	return head
}

// publishPathsMatch reports whether every path in keep has the same content in
// the worktree as in revision.
func publishPathsMatch(ctx context.Context, root, revision string, keep map[string]bool) bool {
	output, err := publishGitOutput(ctx, root, "diff", "--no-renames", "--no-ext-diff", "--name-only", "-z", revision)
	if err != nil {
		return false
	}
	return len(intersectPaths(gitNULPaths(output), keep)) == 0
}

// recoverPublishRebase undoes a failed or interrupted rebase. It returns an
// error that says exactly where the writer's work is when Git cannot be
// returned to the reviewed state.
func recoverPublishRebase(ctx context.Context, root, branch, head, drafts string, keep map[string]bool) error {
	if rejectActiveGitOperation(ctx, root) != nil {
		if err := publishGitMutation(ctx, root, "rebase", "--abort"); err != nil {
			return publishRebaseStuckError(ctx, root, head, drafts)
		}
	}
	current, headErr := commitGit(ctx, root, "", "rev-parse", "HEAD")
	ref, refErr := commitGit(ctx, root, "", "symbolic-ref", "-q", "HEAD")
	if rejectActiveGitOperation(ctx, root) != nil || headErr != nil || refErr != nil || current != head || ref != branch {
		return publishRebaseStuckError(ctx, root, head, drafts)
	}
	if !publishPathsMatch(ctx, root, publishDraftsBase(drafts, head), keep) {
		return publishDraftsKeptError("Git stopped before it could replay this post and the sync was undone, but your saved files could not be confirmed.", drafts)
	}
	releasePublishDrafts(ctx, root, drafts)
	return errors.New("git could not finish replaying this post, so the sync was undone. Nothing was pushed and your saved files are unchanged; compare with origin before trying again")
}

func publishDraftsKeptError(problem, drafts string) error {
	if drafts == "" {
		return errors.New(problem + " Nothing was pushed; inspect the repository before trying again.")
	}
	return fmt.Errorf("%s Nothing was pushed. Your saved drafts are kept in Git commit %s (ref %s%s); run `git stash apply %s` if any are missing",
		problem, drafts, publishSyncDraftRefPrefix, drafts, drafts)
}

// publishRebaseStuckError explains how to finish a rebase Git could not abort,
// typically because a killed Git process left a lock file behind.
func publishRebaseStuckError(ctx context.Context, root, head, drafts string) error {
	var message strings.Builder
	message.WriteString("Sync stopped partway through a Git rebase and could not undo it. Nothing was pushed. ")
	fmt.Fprintf(&message, "Your reviewed post is in commit %s. ", head)
	if drafts != "" {
		fmt.Fprintf(&message, "Your other saved drafts are kept in Git commit %s (ref %s%s). ", drafts, publishSyncDraftRefPrefix, drafts)
	}
	message.WriteString("Make sure no other Git command is running in this repository")
	if lock, err := commitGit(ctx, root, "", "rev-parse", "--git-path", "index.lock"); err == nil {
		if !filepath.IsAbs(lock) {
			lock = filepath.Join(root, lock)
		}
		if _, err := os.Lstat(lock); err == nil {
			fmt.Fprintf(&message, ", delete the stale lock file %s", lock)
		}
	}
	message.WriteString(", then run `git rebase --abort`.")
	if drafts != "" {
		fmt.Fprintf(&message, " If any drafts are still missing after that, run `git stash apply %s`.", drafts)
	}
	return errors.New(message.String())
}

// terminatePublishGit stops a Git command whose budget expired. A graceful
// signal lets Git remove its lock files, so `rebase --abort` can recover.
// Windows supports only a kill, applied to the whole process tree. Tests
// replace it to reproduce a hard kill.
var terminatePublishGit = func(process *os.Process) error {
	if runtime.GOOS == "windows" {
		return killPublishGitTree(process)
	}
	if err := process.Signal(syscall.SIGTERM); err != nil {
		return killPublishGitTree(process)
	}
	return nil
}

// publishGitMutation runs a Git command that changes the checkout. When ctx
// ends, it asks Git to stop cleanly before forcing it.
func publishGitMutation(ctx context.Context, root string, args ...string) error {
	// #nosec G204 G702 -- arguments are fixed Git commands assembled from validated revisions.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	cmd.Cancel = func() error { return terminatePublishGit(cmd.Process) }
	// Force the kill, and stop waiting on pipes held by orphaned Git
	// helpers, if Git does not exit soon after the signal.
	cmd.WaitDelay = 5 * time.Second
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s failed: %w: %s", args[0], err, strings.TrimSpace(string(output)))
	}
	return nil
}

// verifyPublishRebaseWorkspace refuses a rebase that would carry or overwrite
// saved workspace files.
func verifyPublishRebaseWorkspace(ctx context.Context, root, relative, head, remoteHead string, remoteChanges, working map[string]bool) error {
	if working[relative] {
		return errors.New("this post has additional unsaved edits; review it before syncing the committed copy")
	}
	if overlap := intersectPaths(remoteChanges, working); len(overlap) != 0 {
		return errors.New("origin and this workspace changed at least one file; review the overlap before syncing")
	}
	// Rebase has no --no-overwrite-ignore, so this check is its only guard.
	if collisions, err := publishIncomingCollisions(ctx, root, head, remoteHead); err != nil {
		return errors.New("cannot inspect saved workspace changes")
	} else if len(collisions) != 0 {
		return errors.New("origin adds a file where this workspace already has an untracked or ignored file; review it before syncing")
	}
	return nil
}

// verifyPublishRebaseCheckout refuses a rebase when checkout conversion could
// rewrite the reviewed bytes, even if Git considers the worktree clean.
func verifyPublishRebaseCheckout(ctx context.Context, root, relative, head, source string, remoteChanges, working map[string]bool) error {
	for _, paths := range []map[string]bool{remoteChanges, working} {
		for path := range paths {
			if filepath.Base(path) == ".gitattributes" {
				return errors.New("git attributes changed; review the workspace before syncing this post")
			}
		}
	}
	relative = filepath.ToSlash(relative)
	attrs, err := publishGitOutput(ctx, root, "check-attr", "-z", "filter", "--", relative)
	// A custom filter may be stateful or execute external programs. Do not
	// invoke it just to predict whether a subsequent checkout is safe.
	if err != nil || (string(attrs) != relative+"\x00filter\x00unspecified\x00" && string(attrs) != relative+"\x00filter\x00unset\x00") {
		return errors.New("cannot verify Git checkout filters; review the saved post before syncing")
	}
	checkout, err := publishGitOutput(ctx, root, "cat-file", "--filters", "--path="+relative, head+":"+relative)
	if err != nil || string(checkout) != source {
		return errors.New("git checkout conversion could change the saved source; review the post before syncing")
	}
	return nil
}

// writePublishSyncReview asks the writer to review a workspace or recovery
// problem. It shows origin's copy for comparison but offers no version choice.
func (h *Handler) writePublishSyncReview(ctx context.Context, w http.ResponseWriter, root, relative, head, remoteHead, message string) {
	writePublishReview(ctx, w, root, relative, head, remoteHead, message, false)
}

// writePublishPostConflict reports that origin and the draft disagree about
// this post. It is resolvable only when origin's copy could be inspected.
func (h *Handler) writePublishPostConflict(ctx context.Context, w http.ResponseWriter, root, relative, head, remoteHead, message string) {
	writePublishReview(ctx, w, root, relative, head, remoteHead, message, true)
}

func writePublishReview(ctx context.Context, w http.ResponseWriter, root, relative, head, remoteHead, message string, resolvable bool) {
	// The caller's budget may already be spent by a timed-out Git command.
	ctx, cancel := detachedSyncContext(ctx, defaultPublishSyncTimeouts.inspect)
	defer cancel()
	result := publishSyncResult{
		Status: "review-required", Head: head, RemoteHead: remoteHead,
		Message: message,
	}
	remoteSource, exists, err := publishSourceAtRevision(ctx, root, remoteHead, relative)
	switch {
	case err == nil && exists:
		result.RemoteSource = remoteSource
		result.RemoteExists = true
		result.RemoteReadable, result.Resolvable = true, resolvable
	case err == nil:
		result.RemoteExists = false
		result.RemoteReadable, result.Resolvable = true, resolvable
	default:
		result.Message += " The origin copy could not be loaded here; keep the local file and review origin in Git."
	}
	writePublishSyncResult(w, http.StatusConflict, result)
}

func writePublishSyncResult(w http.ResponseWriter, status int, result publishSyncResult) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(result); err != nil {
		return
	}
}

func rejectActiveGitOperation(ctx context.Context, root string) error {
	for _, marker := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "BISECT_LOG"} {
		path, err := commitGit(ctx, root, "", "rev-parse", "--git-path", marker)
		if err != nil {
			return err
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("git operation %s is active", marker)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func publishGitOutput(ctx context.Context, root string, args ...string) ([]byte, error) {
	// #nosec G204 G702 -- arguments are fixed Git commands assembled from validated revisions and paths.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	if len(output) > 2<<20 {
		return nil, errors.New("git response exceeds limit")
	}
	return output, nil
}

func publishGitPathChanged(ctx context.Context, root, left, right, path string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "diff", "--quiet", "--no-ext-diff", left, right, "--", filepath.ToSlash(path))
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	err := cmd.Run()
	if err == nil {
		return false, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return true, nil
	}
	return false, err
}

func publishChangedPaths(ctx context.Context, root, left, right string) (map[string]bool, error) {
	output, err := publishGitOutput(ctx, root, "diff", "--no-renames", "--name-only", "-z", left, right)
	if err != nil {
		return nil, err
	}
	return gitNULPaths(output), nil
}

func publishWorkingPaths(ctx context.Context, root, head string) (map[string]bool, error) {
	tracked, err := publishGitOutput(ctx, root, "diff", "--no-renames", "--name-only", "-z", head)
	if err != nil {
		return nil, err
	}
	untracked, err := publishGitOutput(ctx, root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	paths := gitNULPaths(tracked)
	for path := range gitNULPaths(untracked) {
		paths[path] = true
	}
	return paths, nil
}

// publishIncomingCollisions lists paths origin adds that would land on an
// existing untracked or ignored file. publishWorkingPaths omits ignored files,
// and Git checkout treats them as expendable, so check the filesystem for each
// added path and each parent directory Git would need to create.
func publishIncomingCollisions(ctx context.Context, root, head, target string) ([]string, error) {
	output, err := publishGitOutput(ctx, root, "diff", "--no-renames", "--name-status", "-z", head, target)
	if err != nil {
		return nil, err
	}
	// Identical trees (an empty origin commit, say) produce no output at all.
	if len(output) == 0 {
		return nil, nil
	}
	fields := strings.Split(strings.TrimSuffix(string(output), "\x00"), "\x00")
	if len(fields)%2 != 0 {
		return nil, errors.New("unexpected Git name-status output")
	}
	var collisions []string
	for i := 0; i+1 < len(fields); i += 2 {
		if fields[i] != "A" {
			continue
		}
		collides, err := publishPathOccupied(root, fields[i+1])
		if err != nil {
			return nil, err
		}
		if collides {
			collisions = append(collisions, filepath.ToSlash(fields[i+1]))
		}
	}
	return collisions, nil
}

// publishPathOccupied reports whether anything exists at a path Git would add,
// or whether a parent of that path is a non-directory.
func publishPathOccupied(root, path string) (bool, error) {
	parts := strings.Split(path, "/")
	current := root
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if i == len(parts)-1 || !info.IsDir() {
			return true, nil
		}
	}
	return false, nil
}

func gitNULPaths(output []byte) map[string]bool {
	paths := make(map[string]bool)
	for _, path := range strings.Split(string(output), "\x00") {
		if path != "" {
			paths[filepath.ToSlash(path)] = true
		}
	}
	return paths
}

func intersectPaths(left, right map[string]bool) []string {
	var overlap []string
	for path := range left {
		if right[path] {
			overlap = append(overlap, path)
		}
	}
	return overlap
}

func publishSourceAtRevision(ctx context.Context, root, revision, path string) (source string, exists bool, err error) {
	output, err := publishGitOutput(ctx, root, "ls-tree", "-z", "--full-tree", revision, "--", filepath.ToSlash(path))
	if err != nil {
		return "", false, err
	}
	if len(output) == 0 {
		return "", false, nil
	}
	entry := strings.SplitN(strings.TrimSuffix(string(output), "\x00"), "\t", 2)
	if len(entry) != 2 || entry[1] != filepath.ToSlash(path) {
		return "", false, errors.New("cannot identify origin file")
	}
	fields := strings.Fields(entry[0])
	if len(fields) != 3 || fields[1] != "blob" || !gitHashPattern.MatchString(fields[2]) || fields[0] != "100644" && fields[0] != "100755" {
		return "", false, errors.New("origin file is not a regular Markdown document")
	}
	content, err := publishGitOutput(ctx, root, "cat-file", "blob", fields[2])
	if err != nil {
		return "", false, err
	}
	if len(content) > maxSource || strings.ContainsRune(string(content), '\x00') {
		return "", false, errors.New("origin file exceeds the review limit")
	}
	return string(content), true, nil
}
