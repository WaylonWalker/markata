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

type isolatedPublishTestResult struct {
	Status       string `json:"status"`
	Commit       string `json:"commit"`
	RemoteSource string `json:"remote_source"`
	RemoteHead   string `json:"remote_head"`
	Error        string `json:"error"`
}

type racingCandidatePublisher struct {
	fetch func() string
}

func (p racingCandidatePublisher) RemoteHead(context.Context, string, string) (string, error) {
	return "", nil
}
func (p racingCandidatePublisher) FetchRemote(context.Context, string, string) (string, error) {
	return "", nil
}
func (p racingCandidatePublisher) FetchCandidate(context.Context, string) (string, error) {
	return p.fetch(), nil
}
func (p racingCandidatePublisher) Push(context.Context, string, string) error { return nil }
func (p racingCandidatePublisher) PushCandidate(context.Context, string, string, string, string) error {
	return nil
}

func requestIsolatedPublish(t *testing.T, handler *Handler, head, source string) (*httptest.ResponseRecorder, isolatedPublishTestResult) {
	return requestIsolatedPublishPath(t, handler, "posts/one.md", head, source)
}

func requestIsolatedPublishPath(t *testing.T, handler *Handler, path, head, source string) (*httptest.ResponseRecorder, isolatedPublishTestResult) {
	t.Helper()
	return requestIsolatedPublishReviewed(t, handler, path, head, source, "")
}

func requestIsolatedPublishReviewed(t *testing.T, handler *Handler, path, head, source, reviewedOrigin string) (*httptest.ResponseRecorder, isolatedPublishTestResult) {
	t.Helper()
	body, err := json.Marshal(isolatedPublishRequest{
		commitRequest:  commitRequest{Path: path, Head: head, Version: editorworkspace.SourceVersion(source), Message: "Publish one"},
		ReviewedOrigin: reviewedOrigin,
	})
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
	var result isolatedPublishTestResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode publish result (%d): %s: %v", rec.Code, rec.Body.String(), err)
	}
	return rec, result
}

func TestIsolatedPublishLocalOnlyPostWithDivergedOrigin(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	source := "---\npublished: true\n---\n\n# New local post\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "new.md"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "posts/new.md")
	gitForReviewTest(t, root, "commit", "-qm", "local post not on origin")
	head := isolatedGit(t, root, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(remoteWork, "unrelated.md"), []byte("# Remote change\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "unrelated.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "unrelated origin change")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	remoteParent := isolatedGit(t, remoteWork, "rev-parse", "HEAD")

	rec, result := requestIsolatedPublishPath(t, handler, "posts/new.md", head, source)
	if rec.Code != http.StatusOK || result.Status != "pushed-awaiting-deployment" {
		t.Fatalf("publish status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	if got := isolatedGit(t, root, "rev-parse", "HEAD"); got != head {
		t.Fatalf("editor branch changed from %s to %s", head, got)
	}
	gitForReviewTest(t, remoteWork, "pull", "--ff-only")
	if parent := isolatedGit(t, remoteWork, "rev-parse", "HEAD^"); parent != remoteParent {
		t.Fatalf("published parent %s, want origin %s", parent, remoteParent)
	}
	if got := isolatedGit(t, remoteWork, "diff-tree", "--no-commit-id", "--name-only", "-r", "HEAD"); got != "posts/new.md" {
		t.Fatalf("published paths = %q", got)
	}
	updated := "---\npublished: true\n---\n\n# Edited local post\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "new.md"), []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, result = requestIsolatedPublishPath(t, handler, "posts/new.md", head, updated)
	if rec.Code != http.StatusOK || result.Status != "pushed-awaiting-deployment" {
		t.Fatalf("repeat publish status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	gitForReviewTest(t, remoteWork, "pull", "--ff-only")
	if got := isolatedGit(t, remoteWork, "show", "HEAD:posts/new.md"); got != strings.TrimSpace(updated) {
		t.Fatalf("repeat published source = %q", got)
	}
}

func TestIsolatedPublishAlreadyMatchesOriginDespiteLocalHead(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	source := "---\npublished: true\n---\n\n# Published on origin\n"
	if err := os.WriteFile(filepath.Join(remoteWork, "posts", "one.md"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "posts/one.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "publish origin copy")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	remoteHead := isolatedGit(t, remoteWork, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(root, "local-only.md"), []byte("local history\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "local-only.md")
	gitForReviewTest(t, root, "commit", "-qm", "unrelated local history")
	head := isolatedGit(t, root, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}

	rec, result := requestIsolatedPublish(t, handler, head, source)
	if rec.Code != http.StatusOK || result.Status != "already-at-origin" || result.Commit != remoteHead {
		t.Fatalf("publish status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	if got := isolatedGit(t, root, "rev-parse", "HEAD"); got != head {
		t.Fatalf("editor branch changed from %s to %s", head, got)
	}
	if got := isolatedGit(t, remoteWork, "rev-parse", "HEAD"); got != remoteHead {
		t.Fatalf("origin changed from %s to %s", remoteHead, got)
	}
	updated := "---\npublished: true\n---\n\n# Edited after origin match\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, result = requestIsolatedPublish(t, handler, head, updated)
	if rec.Code != http.StatusOK || result.Status != "pushed-awaiting-deployment" {
		t.Fatalf("publish after origin match status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	gitForReviewTest(t, remoteWork, "pull", "--ff-only")
	thirdParty := "---\npublished: true\n---\n\n# Someone else edited it\n"
	if err := os.WriteFile(filepath.Join(remoteWork, "posts", "one.md"), []byte(thirdParty), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "posts/one.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "third-party post edit")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	draft := "---\npublished: true\n---\n\n# My next edit\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(draft), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, result = requestIsolatedPublish(t, handler, head, draft)
	if rec.Code != http.StatusConflict || result.Status != "review-required" || result.RemoteSource != thirdParty {
		t.Fatalf("third-party conflict status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
}

func TestIsolatedPublishDoesNotAdoptNewReceiptDuringRace(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	head := isolatedGit(t, root, "rev-parse", "HEAD")
	first := "---\npublished: true\n---\n\n# First publish\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(first), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, result := requestIsolatedPublish(t, handler, head, first)
	if rec.Code != http.StatusOK || result.Status != "pushed-awaiting-deployment" {
		t.Fatalf("first publish status=%d result=%+v", rec.Code, result)
	}
	gitForReviewTest(t, remoteWork, "pull", "--ff-only")
	second := "---\npublished: true\n---\n\n# My next edit\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(second), 0o600); err != nil {
		t.Fatal(err)
	}
	other := "---\npublished: true\n---\n\n# Concurrent edit\n"
	handler.gitPublisher = racingCandidatePublisher{fetch: func() string {
		if err := os.WriteFile(filepath.Join(remoteWork, "posts", "one.md"), []byte(other), 0o600); err != nil {
			t.Fatal(err)
		}
		gitForReviewTest(t, remoteWork, "add", "posts/one.md")
		gitForReviewTest(t, remoteWork, "commit", "-qm", "concurrent origin edit")
		gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
		gitForReviewTest(t, root, "fetch", "origin", strings.TrimPrefix(branch, "refs/heads/"))
		remote := isolatedGit(t, root, "rev-parse", "FETCH_HEAD")
		// Simulate another request recording a newer receipt after this
		// request began. It must not become this request's baseline.
		gitForReviewTest(t, root, "update-ref", isolatedPublishRef("posts/one.md"), remote)
		return remote
	}}
	rec, result = requestIsolatedPublish(t, handler, head, second)
	if rec.Code != http.StatusConflict || result.Status != "review-required" || result.RemoteSource != other {
		t.Fatalf("concurrent edit status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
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

func TestIsolatedPublishReportsOriginRejectionWithoutRaceRetry(t *testing.T) {
	root, handler := initPublishRepository(t)
	_, _ = setupPublishSyncRemote(t, root)
	bare := isolatedGit(t, root, "remote", "get-url", "origin")
	attempts := filepath.Join(t.TempDir(), "attempts")
	hook := "#!/bin/sh\necho attempt >> '" + attempts + "'\n" +
		"echo 'protected branch; token ghp_secretvalue rejected' >&2\nexit 1\n"
	//nolint:gosec // Git runs the pre-receive hook only when it is executable.
	if err := os.WriteFile(filepath.Join(bare, "hooks", "pre-receive"), []byte(hook), 0o700); err != nil {
		t.Fatal(err)
	}
	head := isolatedGit(t, root, "rev-parse", "HEAD")
	source := "---\npublished: true\n---\n\n# Rejected edit\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	rec, result := requestIsolatedPublish(t, handler, head, source)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("rejected push status=%d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(result.Error, "kept changing") || strings.Contains(result.Error, "branch changed") {
		t.Fatalf("rejected push reported as an origin race: %q", result.Error)
	}
	if !strings.Contains(result.Error, "rejected") || strings.Contains(result.Error, "ghp_") || strings.Contains(result.Error, "protected branch") {
		t.Fatalf("rejected push error is not actionable and secret-free: %q", result.Error)
	}
	if got, err := os.ReadFile(attempts); err != nil || strings.Count(string(got), "attempt") != 1 {
		t.Fatalf("origin push attempts = %q %v, want exactly one", got, err)
	}
	if got := isolatedGit(t, root, "rev-parse", "HEAD"); got != head {
		t.Fatalf("editor branch changed to %s", got)
	}
}

// samePostConflict is a checkout whose saved source was written after origin
// edited the same post, so a plain publish must ask for review.
type samePostConflict struct {
	root, remoteWork, branch, head, source string
	handler                                *Handler
}

func newSamePostConflict(t *testing.T) samePostConflict {
	t.Helper()
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	head := isolatedGit(t, root, "rev-parse", "HEAD")
	pushOriginPost(t, remoteWork, branch, "---\npublished: true\n---\n\n# Origin edit\n")
	source := "---\npublished: true\n---\n\n# Origin edit\n\nMy merged paragraph.\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return samePostConflict{root: root, remoteWork: remoteWork, branch: branch, head: head, source: source, handler: handler}
}

func pushOriginPost(t *testing.T, remoteWork, branch, content string) {
	t.Helper()
	gitForReviewTest(t, remoteWork, "pull", "-q", "--ff-only")
	if err := os.WriteFile(filepath.Join(remoteWork, "posts", "one.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "commit", "-qam", "origin edits post")
	gitForReviewTest(t, remoteWork, "push", "-q", "origin", strings.TrimPrefix(branch, "refs/heads/"))
}

func originPost(t *testing.T, root, branch string) string {
	t.Helper()
	gitForReviewTest(t, root, "fetch", "-q", "origin")
	return isolatedGit(t, root, "show", "origin/"+strings.TrimPrefix(branch, "refs/heads/")+":posts/one.md")
}

func TestIsolatedPublishReviewedOriginResolvesSamePostConflict(t *testing.T) {
	c := newSamePostConflict(t)
	root, handler, remoteWork, branch, head, source := c.root, c.handler, c.remoteWork, c.branch, c.head, c.source
	rec, review := requestIsolatedPublish(t, handler, head, source)
	if rec.Code != http.StatusConflict || review.Status != "review-required" || !gitHashPattern.MatchString(review.RemoteHead) {
		t.Fatalf("first publish status=%d result=%+v", rec.Code, review)
	}
	// Without a resolution, every retry keeps asking for review.
	if rec, again := requestIsolatedPublish(t, handler, head, source); rec.Code != http.StatusConflict || again.Status != "review-required" {
		t.Fatalf("unresolved retry status=%d result=%+v", rec.Code, again)
	}

	rec, published := requestIsolatedPublishReviewed(t, handler, "posts/one.md", head, source, review.RemoteHead)
	if rec.Code != http.StatusOK || published.Status != "pushed-awaiting-deployment" {
		t.Fatalf("reviewed publish status=%d result=%+v", rec.Code, published)
	}
	if got := originPost(t, root, branch); got+"\n" != source {
		t.Fatalf("origin post = %q, want merged draft", got)
	}
	if got := isolatedGit(t, root, "rev-parse", "HEAD"); got != head {
		t.Fatalf("editor branch changed to %s", got)
	}

	// The confirmed push is the new baseline: a later edit needs no review.
	next := source + "\nA later edit.\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(next), 0o600); err != nil {
		t.Fatal(err)
	}
	if rec, later := requestIsolatedPublish(t, handler, head, next); rec.Code != http.StatusOK || later.Status != "pushed-awaiting-deployment" {
		t.Fatalf("later publish status=%d result=%+v", rec.Code, later)
	}

	// A new origin edit to the post requires review again.
	pushOriginPost(t, remoteWork, branch, "---\npublished: true\n---\n\n# Origin again\n")
	final := next + "\nOne more.\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(final), 0o600); err != nil {
		t.Fatal(err)
	}
	if rec, again := requestIsolatedPublish(t, handler, head, final); rec.Code != http.StatusConflict || again.Status != "review-required" {
		t.Fatalf("publish after new origin edit status=%d result=%+v", rec.Code, again)
	}
}

func TestIsolatedPublishStaleReviewedOriginRequiresReviewAgain(t *testing.T) {
	c := newSamePostConflict(t)
	root, handler, remoteWork, branch, head, source := c.root, c.handler, c.remoteWork, c.branch, c.head, c.source
	_, review := requestIsolatedPublish(t, handler, head, source)
	if review.Status != "review-required" {
		t.Fatalf("first publish result=%+v", review)
	}
	newer := "---\npublished: true\n---\n\n# Origin edit after review\n"
	pushOriginPost(t, remoteWork, branch, newer)
	rec, stale := requestIsolatedPublishReviewed(t, handler, "posts/one.md", head, source, review.RemoteHead)
	if rec.Code != http.StatusConflict || stale.Status != "review-required" || stale.RemoteSource != newer || stale.RemoteHead == review.RemoteHead {
		t.Fatalf("stale reviewed publish status=%d result=%+v", rec.Code, stale)
	}
	if got := originPost(t, root, branch); got+"\n" != newer {
		t.Fatalf("stale review overwrote origin: %q", got)
	}
}

func TestIsolatedPublishIgnoresReviewedOriginOutsideOriginHistory(t *testing.T) {
	c := newSamePostConflict(t)
	root, handler, branch, head, source := c.root, c.handler, c.branch, c.head, c.source
	// A local-only commit containing the draft is not origin history.
	gitForReviewTest(t, root, "commit", "-qam", "local only draft")
	local := isolatedGit(t, root, "rev-parse", "HEAD")
	gitForReviewTest(t, root, "reset", "-q", "--soft", head)
	rec, result := requestIsolatedPublishReviewed(t, handler, "posts/one.md", head, source, local)
	if rec.Code != http.StatusConflict || result.Status != "review-required" {
		t.Fatalf("non-origin reviewed commit status=%d result=%+v", rec.Code, result)
	}
	if got := originPost(t, root, branch); strings.Contains(got, "My merged paragraph") {
		t.Fatalf("non-origin reviewed commit published the draft: %q", got)
	}
	if rec, _ := requestIsolatedPublishReviewed(t, handler, "posts/one.md", head, source, "not-a-hash"); rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed reviewed_origin status=%d", rec.Code)
	}
}

// TestIsolatedPublishRefusesForeignRevertToReceipt: origin reverts the post to
// the copy this editor last published. The receipt's content matches origin,
// but the writer drafted on the newer copy and never saw the revert.
func TestIsolatedPublishRefusesForeignRevertToReceipt(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	first := "---\npublished: true\n---\n\n# First published copy\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(first), 0o600); err != nil {
		t.Fatal(err)
	}
	if rec, result := requestIsolatedPublish(t, handler, isolatedGit(t, root, "rev-parse", "HEAD"), first); rec.Code != http.StatusOK {
		t.Fatalf("first publish status=%d result=%+v", rec.Code, result)
	}
	second := "---\npublished: true\n---\n\n# Second copy from another device\n"
	pushOriginPost(t, remoteWork, branch, second)
	// The checkout catches up to the second copy, and the writer edits it.
	gitForReviewTest(t, root, "checkout", "-q", "--", "posts/one.md")
	gitForReviewTest(t, root, "pull", "-q", "--ff-only", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	draft := second + "\nMy edit of the second copy.\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(draft), 0o600); err != nil {
		t.Fatal(err)
	}
	pushOriginPost(t, remoteWork, branch, first) // A maintainer reverts.
	rec, result := requestIsolatedPublish(t, handler, isolatedGit(t, root, "rev-parse", "HEAD"), draft)
	if rec.Code != http.StatusConflict || result.Status != "review-required" || result.RemoteSource != first {
		t.Fatalf("publish over a revert status=%d result=%+v", rec.Code, result)
	}
	if got := originPost(t, root, branch); got+"\n" != first {
		t.Fatalf("revert was overwritten: %q", got)
	}
}
