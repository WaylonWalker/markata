package workbench

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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

// originFetchPublisher fetches the test origin into the checkout, as the
// hosted Git publisher does through its private sync ref.
type originFetchPublisher struct {
	racingCandidatePublisher
	t    *testing.T
	root string
}

func (p originFetchPublisher) FetchCandidate(_ context.Context, branch string) (string, error) {
	p.t.Helper()
	gitForReviewTest(p.t, p.root, "fetch", "-q", "origin", "+"+branch+":"+gitPublisherSyncRef(branch))
	return isolatedGit(p.t, p.root, "rev-parse", gitPublisherSyncRef(branch)), nil
}

const publishedFromEditor = "---\npublished: true\n---\n\n# Published from the editor\n"

// publishedOriginSync is a hosted authoring checkout that has published
// posts/one.md through the isolated publisher. Origin then gained an
// unrelated commit, so the authoring HEAD is behind origin.
func publishedOriginSync(t *testing.T) (root, remoteWork, branch string, handler *Handler) {
	t.Helper()
	published := publishedFromEditor
	root, handler = initPublishRepository(t)
	remoteWork, branch = setupPublishSyncRemote(t, root)
	head := isolatedGit(t, root, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(published), 0o600); err != nil {
		t.Fatal(err)
	}
	if rec, result := requestIsolatedPublish(t, handler, head, published); rec.Code != 200 || result.Status != "pushed-awaiting-deployment" {
		t.Fatalf("publish status=%d result=%+v", rec.Code, result)
	}
	gitForReviewTest(t, remoteWork, "pull", "-q", "--ff-only")
	if err := os.WriteFile(filepath.Join(remoteWork, "unrelated.md"), []byte("# From another device\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "commit", "-qam", "unrelated origin edit")
	gitForReviewTest(t, remoteWork, "push", "-q", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	handler.gitPublisher = originFetchPublisher{t: t, root: root}
	return root, remoteWork, branch, handler
}

func TestHostedOriginSyncAdvancesPastPublishedDraft(t *testing.T) {
	published := publishedFromEditor
	root, _, branch, handler := publishedOriginSync(t)
	changed, err := handler.syncOriginOnce(context.Background())
	if err != nil || !changed {
		t.Fatalf("sync after publish changed=%v, err=%v", changed, err)
	}
	if head, origin := isolatedGit(t, root, "rev-parse", "HEAD"), isolatedGit(t, root, "rev-parse", gitPublisherSyncRef(branch)); head != origin {
		t.Fatalf("HEAD = %s, want origin %s", head, origin)
	}
	if body, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(body) != published {
		t.Fatalf("published post changed: %q, %v", body, err)
	}
	if status := isolatedGit(t, root, "status", "--porcelain"); status != "" {
		t.Fatalf("published draft should be clean after sync, status:\n%s", status)
	}
}

func TestHostedOriginSyncKeepsEditsMadeAfterPublishing(t *testing.T) {
	published := publishedFromEditor
	root, _, branch, handler := publishedOriginSync(t)
	later := published + "\nA paragraph written after publishing.\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(later), 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := handler.syncOriginOnce(context.Background())
	if err != nil || !changed {
		t.Fatalf("sync with a later draft changed=%v, err=%v", changed, err)
	}
	if head, origin := isolatedGit(t, root, "rev-parse", "HEAD"), isolatedGit(t, root, "rev-parse", gitPublisherSyncRef(branch)); head != origin {
		t.Fatalf("HEAD = %s, want origin %s", head, origin)
	}
	if body, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(body) != later {
		t.Fatalf("later draft changed: %q, %v", body, err)
	}
	if diff := isolatedGit(t, root, "diff", "HEAD", "--", "posts/one.md"); !strings.Contains(diff, "+A paragraph written after publishing.") || strings.Contains(diff, "-# Published") {
		t.Fatalf("draft should differ from origin only by the later edit:\n%s", diff)
	}
}

func TestHostedOriginSyncAdvancesPastPublishedNewPost(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	head := isolatedGit(t, root, "rev-parse", "HEAD")
	created := "---\npublished: true\n---\n\n# A brand new post\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "new.md"), []byte(created), 0o600); err != nil {
		t.Fatal(err)
	}
	if rec, result := requestIsolatedPublishPath(t, handler, "posts/new.md", head, created); rec.Code != 200 || result.Status != "pushed-awaiting-deployment" {
		t.Fatalf("publish status=%d result=%+v", rec.Code, result)
	}
	_ = remoteWork
	handler.gitPublisher = originFetchPublisher{t: t, root: root}
	changed, err := handler.syncOriginOnce(context.Background())
	if err != nil || !changed {
		t.Fatalf("sync after publishing a new post changed=%v, err=%v", changed, err)
	}
	if head, origin := isolatedGit(t, root, "rev-parse", "HEAD"), isolatedGit(t, root, "rev-parse", gitPublisherSyncRef(branch)); head != origin {
		t.Fatalf("HEAD = %s, want origin %s", head, origin)
	}
	if body, err := os.ReadFile(filepath.Join(root, "posts", "new.md")); err != nil || string(body) != created {
		t.Fatalf("new post changed: %q, %v", body, err)
	}
}

func TestHostedOriginSyncRefusesForeignEditAfterPublishing(t *testing.T) {
	published := publishedFromEditor
	root, remoteWork, branch, handler := publishedOriginSync(t)
	later := published + "\nMy later paragraph.\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(later), 0o600); err != nil {
		t.Fatal(err)
	}
	pushOriginPost(t, remoteWork, branch, "---\npublished: true\n---\n\n# Someone else rewrote it\n")
	head := isolatedGit(t, root, "rev-parse", "HEAD")
	changed, err := handler.syncOriginOnce(context.Background())
	if changed || err == nil || !strings.Contains(err.Error(), "posts/one.md") {
		t.Fatalf("foreign edit sync changed=%v, err=%v", changed, err)
	}
	if got := isolatedGit(t, root, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD moved to %s", got)
	}
	if body, readErr := os.ReadFile(filepath.Join(root, "posts", "one.md")); readErr != nil || string(body) != later {
		t.Fatalf("draft changed: %q, %v", body, readErr)
	}
	if staged := isolatedGit(t, root, "diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("refused sync left staged paths: %q", staged)
	}
}

func originSyncChanges(t *testing.T, handler *Handler) workspaceChanges {
	t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://localhost:8766/workspace/changes", nil)
	request.RemoteAddr = "127.0.0.1:55555"
	reply := httptest.NewRecorder()
	handler.serveWorkspaceChanges(reply, request)
	if reply.Code != http.StatusOK {
		t.Fatalf("changes status %d: %s", reply.Code, reply.Body.String())
	}
	var changes workspaceChanges
	if err := json.Unmarshal(reply.Body.Bytes(), &changes); err != nil {
		t.Fatal(err)
	}
	return changes
}

func TestHostedOriginSyncReportsBlockedDraftsToWriters(t *testing.T) {
	published := publishedFromEditor
	root, remoteWork, branch, handler := publishedOriginSync(t)
	if changes := originSyncChanges(t, handler); changes.OriginSync != nil {
		t.Fatalf("origin sync status shown while sync is off: %+v", changes.OriginSync)
	}
	handler.enableOriginSync()
	if status := originSyncChanges(t, handler).OriginSync; status == nil || status.State != originSyncPending {
		t.Fatalf("status before the first check = %+v, want pending", status)
	}
	later := published + "\nMy later paragraph.\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(later), 0o600); err != nil {
		t.Fatal(err)
	}
	pushOriginPost(t, remoteWork, branch, "---\npublished: true\n---\n\n# Someone else rewrote it\n")

	handler.runOriginSync(context.Background())
	status := originSyncChanges(t, handler).OriginSync
	if status == nil || status.State != originSyncBlocked || len(status.Paths) != 1 || status.Paths[0] != "posts/one.md" ||
		!strings.Contains(status.Message, "publish or review") || status.CheckedAt.IsZero() || !status.CurrentAt.IsZero() {
		t.Fatalf("blocked status = %+v", status)
	}

	// Taking origin's copy settles the draft; the next check catches up.
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(originPost(t, root, branch)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler.runOriginSync(context.Background())
	status = originSyncChanges(t, handler).OriginSync
	if status == nil || status.State != originSyncCurrent || len(status.Paths) != 0 || status.Message != "" || status.CurrentAt.IsZero() {
		t.Fatalf("recovered status = %+v", status)
	}
}

func TestRequestOriginSyncNeverBlocks(t *testing.T) {
	handler := &Handler{}
	handler.requestOriginSync() // Sync off: a no-op.
	kick := handler.enableOriginSync()
	handler.requestOriginSync()
	handler.requestOriginSync() // A pending wake-up absorbs repeats.
	select {
	case <-kick:
	default:
		t.Fatal("publish did not wake origin sync")
	}
	select {
	case <-kick:
		t.Fatal("repeated wake-ups queued more than one sync")
	default:
	}
}
