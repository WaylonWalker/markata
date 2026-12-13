package workbench

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func originSyncFixture(t *testing.T) (root, initial string) {
	t.Helper()
	root = t.TempDir()
	gitForReviewTest(t, root, "init", "-q", "-b", "main")
	gitForReviewTest(t, root, "config", "user.name", "Origin Sync Test")
	gitForReviewTest(t, root, "config", "user.email", "sync@example.com")
	if err := os.WriteFile(filepath.Join(root, "post.md"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "post.md")
	gitForReviewTest(t, root, "commit", "-qm", "initial")
	return root, isolatedGit(t, root, "rev-parse", "HEAD")
}

func TestHostedOriginSyncKeepsUnrelatedDraft(t *testing.T) {
	root, initial := originSyncFixture(t)
	if err := os.WriteFile(filepath.Join(root, "incoming.md"), []byte("from origin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "incoming.md")
	gitForReviewTest(t, root, "commit", "-qm", "origin update")
	remote := isolatedGit(t, root, "rev-parse", "HEAD")
	gitForReviewTest(t, root, "reset", "--hard", initial)
	if err := os.WriteFile(filepath.Join(root, "draft.md"), []byte("saved draft\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := &Handler{root: root, gitPublisher: racingCandidatePublisher{fetch: func() string { return remote }}}
	changed, err := h.syncOriginOnce(context.Background())
	if err != nil || !changed {
		t.Fatalf("sync changed=%v, err=%v", changed, err)
	}
	if head := isolatedGit(t, root, "rev-parse", "HEAD"); head != remote {
		t.Fatalf("HEAD = %s, want %s", head, remote)
	}
	if body, err := os.ReadFile(filepath.Join(root, "draft.md")); err != nil || string(body) != "saved draft\n" {
		t.Fatalf("draft changed: %q, %v", body, err)
	}
}

func TestHostedOriginSyncRefusesOverlappingDraft(t *testing.T) {
	root, initial := originSyncFixture(t)
	if err := os.WriteFile(filepath.Join(root, "post.md"), []byte("from origin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "commit", "-qam", "origin update")
	remote := isolatedGit(t, root, "rev-parse", "HEAD")
	gitForReviewTest(t, root, "reset", "--hard", initial)
	if err := os.WriteFile(filepath.Join(root, "post.md"), []byte("my draft\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := &Handler{root: root, gitPublisher: racingCandidatePublisher{fetch: func() string { return remote }}}
	changed, err := h.syncOriginOnce(context.Background())
	if changed || err == nil || !strings.Contains(err.Error(), "draft") {
		t.Fatalf("overlapping sync changed=%v, err=%v", changed, err)
	}
	if head := isolatedGit(t, root, "rev-parse", "HEAD"); head != initial {
		t.Fatalf("HEAD moved to %s", head)
	}
	if body, readErr := os.ReadFile(filepath.Join(root, "post.md")); readErr != nil || string(body) != "my draft\n" {
		t.Fatalf("draft changed: %q, %v", body, readErr)
	}
}
