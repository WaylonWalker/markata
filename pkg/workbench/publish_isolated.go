package workbench

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/WaylonWalker/markata/pkg/editorworkspace"
)

var (
	errIsolatedOriginMoved  = errors.New("remote branch changed")
	errIsolatedPushRejected = errors.New("origin rejected the push")
)

const isolatedPushRejectedMessage = "origin rejected this publication; branch protection, a server hook, or missing write access " +
	"can block it. Your saved draft is unchanged. Ask a repository maintainer to check push access for this branch"

// isolatedPublishRequest is a publish of one saved post. ReviewedOrigin is the
// origin commit whose copy of the post the writer last compared in review.
type isolatedPublishRequest struct {
	commitRequest
	ReviewedOrigin string `json:"reviewed_origin,omitempty"`
}

type isolatedPublishResult struct {
	Status string `json:"status"`
	Commit string `json:"commit,omitempty"`
	Branch string `json:"branch,omitempty"`
}

// servePublishIsolated publishes one frozen source revision on top of origin.
// The editor checkout's branch, worktree, and index are never modified.
//
//nolint:gocyclo // Each explicit safety gate prevents an unsafe Git mutation.
func (h *Handler) servePublishIsolated(w http.ResponseWriter, r *http.Request) {
	var req isolatedPublishRequest
	if !h.readPublishInput(w, r, &req) {
		return
	}
	if !gitHashPattern.MatchString(req.Head) || !gitHashPattern.MatchString(req.Version) ||
		(req.ReviewedOrigin != "" && !gitHashPattern.MatchString(req.ReviewedOrigin)) {
		fail(w, http.StatusBadRequest, "expected revision hashes are required")
		return
	}
	root, relative, err := h.publishPath(req.Path)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "select a publishable site Markdown post")
		return
	}
	source, err := h.workspace.Read(req.Path)
	if err != nil || editorworkspace.SourceVersion(source) != req.Version {
		fail(w, http.StatusConflict, "saved post changed; review its latest version")
		return
	}
	if err := validatePublicationMetadata(source); err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	head, err := commitGit(ctx, root, "", "rev-parse", "HEAD")
	if err != nil || head != req.Head {
		fail(w, http.StatusConflict, "repository changed since review; reopen review")
		return
	}
	branch, err := commitGit(ctx, root, "", "symbolic-ref", "-q", "HEAD")
	if err != nil || !branchPattern.MatchString(branch) {
		fail(w, http.StatusConflict, "a named publication branch is required")
		return
	}
	if _, err := commitGit(ctx, root, "", "remote", "get-url", "--push", "origin"); err != nil {
		fail(w, http.StatusUnprocessableEntity, "a Git origin remote is required for publishing")
		return
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		message = "Publish: " + relative
	}
	if len(message) > 4000 || strings.ContainsRune(message, 0) {
		fail(w, http.StatusBadRequest, "commit message must be at most 4000 bytes and contain no NUL characters")
		return
	}
	receipt, receiptErr := isolatedPublishReceipt(ctx, root, relative)
	if receiptErr != nil {
		fail(w, http.StatusServiceUnavailable, "cannot read the last confirmed post revision")
		return
	}
	for attempt := 0; attempt < 3; attempt++ {
		var remote string
		var fetchErr error
		if h.gitPublisher != nil {
			remote, fetchErr = h.gitPublisher.FetchCandidate(ctx, branch)
		} else {
			remote, fetchErr = h.fetchPublishRemote(ctx, root, branch, req.Head)
		}
		if fetchErr != nil {
			fail(w, http.StatusServiceUnavailable, "cannot fetch origin; your saved post is unchanged")
			return
		}
		remoteSource, remoteExists, readErr := publishSourceAtRevision(ctx, root, remote, relative)
		if readErr != nil {
			fail(w, http.StatusServiceUnavailable, "cannot read the origin post")
			return
		}
		if remoteExists && remoteSource == source {
			rememberIsolatedPublish(ctx, root, relative, remote)
			h.requestOriginSync()
			writeIsolatedPublishResult(w, isolatedPublishResult{Status: "already-at-origin", Commit: remote, Branch: branch})
			return
		}
		base, baseErr := isolatedPublishBase(ctx, root, relative, req.Head, remote, req.ReviewedOrigin, receipt)
		if baseErr != nil || !gitHashPattern.MatchString(base) {
			h.writePublishPostConflict(ctx, w, root, relative, req.Head, remote, "Origin has a different history. Compare it with your saved draft.")
			return
		}
		baseSource, baseExists, baseErr := publishSourceAtRevision(ctx, root, base, relative)
		if baseErr != nil {
			fail(w, http.StatusServiceUnavailable, "cannot read the shared post history")
			return
		}
		if baseExists != remoteExists || baseSource != remoteSource {
			h.writePublishPostConflict(ctx, w, root, relative, req.Head, remote, "The published post changed. Compare it with your saved draft.")
			return
		}
		commit, blob, prepareErr := prepareIsolatedPublishCommit(ctx, root, remote, relative, source, message)
		if prepareErr != nil {
			fail(w, http.StatusServiceUnavailable, "cannot prepare this post for publication")
			return
		}
		if h.gitPublisher != nil {
			err = h.gitPublisher.PushCandidate(ctx, branch, commit, relative, blob)
		} else {
			err = pushIsolatedCandidate(ctx, root, branch, commit, remote)
		}
		switch {
		case err == nil:
			rememberIsolatedPublish(ctx, root, relative, commit)
			// Bring the authoring checkout up to the new origin head soon,
			// instead of waiting for the next sync interval.
			h.requestOriginSync()
			writeIsolatedPublishResult(w, isolatedPublishResult{Status: "pushed-awaiting-deployment", Commit: commit, Branch: branch})
			return
		case isolatedPushRejected(err):
			// Git output can carry credentials or hook text, so it is never relayed.
			fail(w, http.StatusForbidden, isolatedPushRejectedMessage)
			return
		case !isolatedPushRaced(err):
			fail(w, http.StatusServiceUnavailable, "could not push this post; your saved draft is unchanged")
			return
		}
	}
	fail(w, http.StatusConflict, "origin kept changing; your saved draft is unchanged. Try publishing again")
}

func isolatedPublishRef(relative string) string {
	return fmt.Sprintf("refs/markata/published/%x", sha256.Sum256([]byte(relative)))
}

func isolatedPublishReceipt(ctx context.Context, root, relative string) (string, error) {
	ref, err := commitGit(ctx, root, "", "for-each-ref", "--format=%(objectname)", isolatedPublishRef(relative))
	if err != nil {
		return "", err
	}
	if ref != "" && !gitHashPattern.MatchString(ref) {
		return "", errors.New("invalid post publication receipt")
	}
	return ref, nil
}

// isolatedPublishBase picks the post baseline: the origin commit the writer
// reviewed, then the last confirmed receipt, then the merge base. A reviewed
// or receipt commit counts only when it is origin history and no later origin
// commit changed the post. A revert to an older copy is such a change: its
// content matches the old baseline, so only history can reveal it.
func isolatedPublishBase(ctx context.Context, root, relative, head, remote, reviewed, receipt string) (string, error) {
	for _, candidate := range []string{reviewed, receipt} {
		if candidate == "" {
			continue
		}
		if originBaselineFor(ctx, root, candidate, remote, relative) {
			return candidate, nil
		}
	}
	return commitGit(ctx, root, "", "merge-base", head, remote)
}

func rememberIsolatedPublish(ctx context.Context, root, relative, commit string) {
	receiptCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := commitGit(receiptCtx, root, "", "update-ref", isolatedPublishRef(relative), commit); err != nil {
		// The remote result is already confirmed. Keep its successful result and
		// report this local receipt failure for investigation.
		log.Printf("editor publish: cannot retain origin receipt for %s: %v", relative, err)
	}
}

func prepareIsolatedPublishCommit(ctx context.Context, root, parent, relative, source, message string) (commit, blob string, err error) {
	temp, err := os.MkdirTemp("", "markata-publish-index-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(temp)
	index := filepath.Join(temp, "index")
	if _, err = commitGit(ctx, root, index, "read-tree", parent); err != nil {
		return "", "", err
	}
	blob, err = hashApprovedSource(ctx, root, source)
	if err != nil {
		return "", "", err
	}
	if _, err = commitGit(ctx, root, index, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+relative); err != nil {
		return "", "", err
	}
	tree, err := commitGit(ctx, root, index, "write-tree")
	if err != nil {
		return "", "", err
	}
	commit, err = commitGit(ctx, root, "", "commit-tree", tree, "-p", parent, "-m", message)
	return commit, blob, err
}

// pushIsolatedCandidate pushes commit, whose parent is the fetched origin
// head. A failed push is a race only when origin moved away from that parent;
// an unchanged origin means the remote refused the update.
func pushIsolatedCandidate(ctx context.Context, root, branch, commit, parent string) error {
	_, pushErr := commitGit(ctx, root, "", "push", "--porcelain", "origin", commit+":"+branch)
	remote, err := commitGit(ctx, root, "", "ls-remote", "--heads", "origin", branch)
	fields := strings.Fields(remote)
	if err != nil || len(fields) != 2 || fields[1] != branch {
		return errors.New("cannot confirm remote branch")
	}
	switch {
	case fields[0] == commit:
		return nil
	case pushErr == nil:
		return errors.New("push completed but the remote revision could not be confirmed")
	case fields[0] != parent:
		return errIsolatedOriginMoved
	default:
		return errIsolatedPushRejected
	}
}

// The hosted publisher reports these conditions across its socket as text,
// so classification matches the stable message prefixes on both paths.
func isolatedPushRaced(err error) bool {
	return errors.Is(err, errIsolatedOriginMoved) || strings.Contains(err.Error(), errIsolatedOriginMoved.Error())
}

func isolatedPushRejected(err error) bool {
	return errors.Is(err, errIsolatedPushRejected) || strings.Contains(err.Error(), errIsolatedPushRejected.Error())
}

func writeIsolatedPublishResult(w http.ResponseWriter, result isolatedPublishResult) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(result); err != nil {
		return
	}
}
