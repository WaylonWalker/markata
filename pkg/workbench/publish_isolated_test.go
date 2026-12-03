package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/editorworkspace"
)

func isolatedGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	value, err := commitGit(context.Background(), root, "", args...)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func requestIsolatedPublish(t *testing.T, handler *Handler, head, source string) (*httptest.ResponseRecorder, publishSyncResult) {
	t.Helper()
	body, err := json.Marshal(commitRequest{Path: "posts/one.md", Head: head, Version: editorworkspace.SourceVersion(source), Message: "Publish one"})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://localhost:8766/workspace/publish/isolated", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:55555"
	req.Host = "localhost:8766"
	req.Header.Set("Origin", "http://localhost:8766")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	var result publishSyncResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode publish result (%d): %s: %v", rec.Code, rec.Body.String(), err)
	}
	return rec, result
}

func TestIsolatedPublishExcludesUnrelatedLocalHistoryAndIndex(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	if err := os.WriteFile(filepath.Join(root, "local-only.md"), []byte("local commit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "local-only.md")
	gitForReviewTest(t, root, "commit", "-qm", "unrelated local commit")
	head, err := commitGit(context.Background(), root, "", "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "staged-only.md"), []byte("staged draft\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "staged-only.md")
	if err := os.WriteFile(filepath.Join(remoteWork, "remote-only.md"), []byte("remote change\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "remote-only.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "unrelated origin commit")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	remoteParent, err := commitGit(context.Background(), remoteWork, "", "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	source := "---\npublished: true\n---\n\n# Isolated post\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, result := requestIsolatedPublish(t, handler, head, source)
	if rec.Code != http.StatusOK || result.Status != "pushed-awaiting-deployment" {
		t.Fatalf("publish status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	if got := isolatedGit(t, root, "rev-parse", "HEAD"); got != head {
		t.Fatalf("editor branch changed from %s to %s", head, got)
	}
	if got := isolatedGit(t, root, "diff", "--cached", "--name-only"); got != "staged-only.md" {
		t.Fatalf("staged paths changed: %q", got)
	}
	if got, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(got) != source {
		t.Fatalf("saved source changed: %q %v", got, err)
	}
	gitForReviewTest(t, remoteWork, "pull", "--ff-only")
	if parent := isolatedGit(t, remoteWork, "rev-parse", "HEAD^"); parent != remoteParent {
		t.Fatalf("published parent %s, want origin %s", parent, remoteParent)
	}
	if got := isolatedGit(t, remoteWork, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"); got != "posts/one.md" {
		t.Fatalf("published paths = %q", got)
	}
	if got := isolatedGit(t, remoteWork, "show", "HEAD:posts/one.md"); got != strings.TrimSpace(source) {
		t.Fatalf("published source = %q", got)
	}
}

func TestIsolatedPublishPreservesSamePostConflict(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	head, err := commitGit(context.Background(), root, "", "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	remoteSource := "---\npublished: true\n---\n\n# Origin edit\n"
	if err := os.WriteFile(filepath.Join(remoteWork, "posts", "one.md"), []byte(remoteSource), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "posts/one.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "edit same post")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	source := "---\npublished: true\n---\n\n# My edit\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, result := requestIsolatedPublish(t, handler, head, source)
	if rec.Code != http.StatusConflict || result.Status != "review-required" || result.RemoteSource != remoteSource {
		t.Fatalf("conflict status=%d result=%+v", rec.Code, result)
	}
	if got := isolatedGit(t, root, "rev-parse", "HEAD"); got != head {
		t.Fatalf("editor branch changed to %s", got)
	}
	if got, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(got) != source {
		t.Fatalf("saved source changed: %q %v", got, err)
	}
}
