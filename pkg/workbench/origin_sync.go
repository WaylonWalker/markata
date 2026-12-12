package workbench

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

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
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			syncCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
			changed, err := h.syncOriginOnce(syncCtx)
			cancel()
			if err != nil {
				log.Printf("hosted editor origin sync: %v", err)
			} else if changed {
				log.Printf("hosted editor origin sync: authoring checkout fast-forwarded")
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return nil
}

// syncOriginOnce refuses divergent history, overlapping drafts, and file
// collisions. Git's no-overwrite flags provide a final check under the write
// lock before the branch is moved.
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
	if overlap := intersectPaths(incoming, working); len(overlap) != 0 {
		return false, fmt.Errorf("origin changed %d authoring draft path(s); review them before syncing", len(overlap))
	}
	if collisions, err := publishIncomingCollisions(ctx, h.root, head, remote); err != nil {
		return false, errors.New("cannot inspect incoming file collisions")
	} else if len(collisions) != 0 {
		return false, fmt.Errorf("origin adds %d path(s) occupied in the authoring checkout", len(collisions))
	}
	if err := publishGitMutation(ctx, h.root, "merge", "--ff-only", "--no-overwrite-ignore", "--no-autostash", "--no-edit", remote); err != nil {
		return false, errors.New("git refused to fast-forward the authoring checkout; drafts remain saved")
	}
	return true, nil
}
