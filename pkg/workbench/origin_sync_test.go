package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// TestHostedOriginSyncRefusesForeignRevertToPublishedCopy covers a revert on
// origin back to the copy this editor once published. The writer drafted on
// top of the newer copy and has never seen the revert, so sync must block and
// publishing must ask for review instead of silently undoing the revert.
func TestHostedOriginSyncRefusesForeignRevertToPublishedCopy(t *testing.T) {
	root, remoteWork, branch, handler := publishedOriginSync(t)
	if changed, err := handler.syncOriginOnce(context.Background()); err != nil || !changed {
		t.Fatalf("first sync changed=%v, err=%v", changed, err)
	}
	second := "---\npublished: true\n---\n\n# Second copy from another device\n"
	pushOriginPost(t, remoteWork, branch, second)
	if changed, err := handler.syncOriginOnce(context.Background()); err != nil || !changed {
		t.Fatalf("sync to the second copy changed=%v, err=%v", changed, err)
	}
	draft := second + "\nMy draft on the second copy.\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(draft), 0o600); err != nil {
		t.Fatal(err)
	}
	pushOriginPost(t, remoteWork, branch, publishedFromEditor) // A maintainer reverts.
	head := isolatedGit(t, root, "rev-parse", "HEAD")

	changed, err := handler.syncOriginOnce(context.Background())
	if changed || err == nil || !strings.Contains(err.Error(), "posts/one.md") {
		t.Fatalf("sync over a foreign revert changed=%v, err=%v", changed, err)
	}
	if got := isolatedGit(t, root, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD moved to %s", got)
	}

	handler.gitPublisher = nil // Publish through the real test origin.
	rec, result := requestIsolatedPublish(t, handler, head, draft)
	if rec.Code != http.StatusConflict || result.Status != "review-required" || result.RemoteSource != publishedFromEditor {
		t.Fatalf("publish over a foreign revert status=%d result=%+v", rec.Code, result)
	}
	if got := originPost(t, root, branch); got+"\n" != publishedFromEditor {
		t.Fatalf("origin revert was overwritten: %q", got)
	}
}

// failOriginSyncFastForward replaces the fast-forward for one test. When lock
// is true it also leaves a stale index.lock, so the index restore fails too.
func failOriginSyncFastForward(t *testing.T, root string, lock bool) {
	t.Helper()
	previous := originSyncFastForward
	t.Cleanup(func() { originSyncFastForward = previous })
	originSyncFastForward = func(context.Context, string, string) error {
		if lock {
			if err := os.WriteFile(filepath.Join(root, ".git", "index.lock"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return errors.New("simulated fast-forward failure")
	}
}

func TestHostedOriginSyncRestoresIndexAfterFailedFastForward(t *testing.T) {
	root, _, _, handler := publishedOriginSync(t)
	head := isolatedGit(t, root, "rev-parse", "HEAD")
	failOriginSyncFastForward(t, root, false)
	if changed, err := handler.syncOriginOnce(context.Background()); changed || err == nil {
		t.Fatalf("failed fast-forward changed=%v, err=%v", changed, err)
	}
	if got := isolatedGit(t, root, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD moved to %s", got)
	}
	if staged := isolatedGit(t, root, "diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("index not restored after a failed fast-forward: %q", staged)
	}
	if body, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(body) != publishedFromEditor {
		t.Fatalf("draft changed: %q, %v", body, err)
	}
}

func TestHostedOriginSyncRetriesFailedIndexRestoreFirst(t *testing.T) {
	root, _, branch, handler := publishedOriginSync(t)
	handler.enableOriginSync()
	failOriginSyncFastForward(t, root, true)
	handler.runOriginSync(context.Background())
	status := handler.originSyncSnapshot()
	if status.State != originSyncFailed || !strings.Contains(status.Message, "index") ||
		len(status.Paths) != 1 || status.Paths[0] != "posts/one.md" {
		t.Fatalf("restore failure status = %+v", status)
	}

	// The lock is still there: the next run retries the restore first and
	// keeps reporting it rather than a misleading draft overlap.
	originSyncFastForward = defaultOriginSyncFastForward
	handler.runOriginSync(context.Background())
	if status := handler.originSyncSnapshot(); status.State != originSyncFailed || !strings.Contains(status.Message, "index") {
		t.Fatalf("status while the lock remains = %+v", status)
	}

	if err := os.Remove(filepath.Join(root, ".git", "index.lock")); err != nil {
		t.Fatal(err)
	}
	handler.runOriginSync(context.Background())
	if status := handler.originSyncSnapshot(); status.State != originSyncCurrent {
		t.Fatalf("status after the lock is gone = %+v", status)
	}
	if head, origin := isolatedGit(t, root, "rev-parse", "HEAD"), isolatedGit(t, root, "rev-parse", gitPublisherSyncRef(branch)); head != origin {
		t.Fatalf("HEAD = %s, want origin %s", head, origin)
	}
	if body, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(body) != publishedFromEditor {
		t.Fatalf("draft changed: %q, %v", body, err)
	}
}

func TestHostedOriginSyncUnconfirmedDraftStillMarksCheckoutCurrent(t *testing.T) {
	root, _, _, handler := publishedOriginSync(t)
	handler.enableOriginSync()
	previous := originSyncFastForward
	t.Cleanup(func() { originSyncFastForward = previous })
	originSyncFastForward = func(ctx context.Context, checkout, remote string) error {
		if err := defaultOriginSyncFastForward(ctx, checkout, remote); err != nil {
			return err
		}
		// Something rewrites the draft while Git moves HEAD.
		return os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte("changed underneath\n"), 0o600)
	}
	handler.runOriginSync(context.Background())
	status := handler.originSyncSnapshot()
	if status.State != originSyncFailed || status.CurrentAt.IsZero() || !strings.Contains(status.Message, "posts/one.md") {
		t.Fatalf("unconfirmed draft status = %+v", status)
	}
}

func TestEnableOriginSyncIsIdempotent(t *testing.T) {
	handler := &Handler{}
	first := handler.enableOriginSync()
	handler.recordOriginSync(time.Now(), nil)
	second := handler.enableOriginSync()
	if first != second {
		t.Fatal("a second enable replaced the wake channel")
	}
	if status := handler.originSyncSnapshot(); status.State != originSyncCurrent {
		t.Fatalf("a second enable reset the status to %+v", status)
	}
}

// foreignOriginEdit is a checkout whose post was changed on origin by someone
// else; the editor never published it.
func foreignOriginEdit(t *testing.T, content string) (root, remoteWork, branch string, handler *Handler) {
	t.Helper()
	root, handler = initPublishRepository(t)
	remoteWork, branch = setupPublishSyncRemote(t, root)
	pushOriginPost(t, remoteWork, branch, content)
	handler.gitPublisher = originFetchPublisher{t: t, root: root}
	return root, remoteWork, branch, handler
}

func writeDraft(t *testing.T, root, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHostedOriginSyncSettlesByteIdenticalDraftWithoutReceipt(t *testing.T) {
	foreign := "---\npublished: true\n---\n\n# Same text typed on two devices\n"
	root, _, _, handler := foreignOriginEdit(t, foreign)
	writeDraft(t, root, foreign)
	if changed, err := handler.syncOriginOnce(context.Background()); err != nil || !changed {
		t.Fatalf("identical draft changed=%v, err=%v", changed, err)
	}
	if status := isolatedGit(t, root, "status", "--porcelain"); status != "" {
		t.Fatalf("identical draft should be clean, status:\n%s", status)
	}
}

func TestHostedOriginSyncBlocksUnsafeOverlaps(t *testing.T) {
	foreign := "---\npublished: true\n---\n\n# Foreign edit\n"
	tests := []struct {
		name  string
		setup func(t *testing.T, root, remoteWork, branch string)
	}{
		{"staged draft equal to origin", func(t *testing.T, root, _, _ string) {
			writeDraft(t, root, foreign)
			gitForReviewTest(t, root, "add", "posts/one.md")
		}},
		{"symlink to a copy of origin", func(t *testing.T, root, _, _ string) {
			if err := os.WriteFile(filepath.Join(root, "copy.txt"), []byte(foreign), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(root, "posts", "one.md")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join("..", "copy.txt"), filepath.Join(root, "posts", "one.md")); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
		}},
		{"origin deleted a published post", func(t *testing.T, root, remoteWork, branch string) {
			gitForReviewTest(t, remoteWork, "rm", "-q", "posts/one.md")
			gitForReviewTest(t, remoteWork, "commit", "-qm", "delete post")
			gitForReviewTest(t, remoteWork, "push", "-q", "origin", strings.TrimPrefix(branch, "refs/heads/"))
			writeDraft(t, root, foreign+"\nMore.\n")
			updatePublishReceipt(t, root, isolatedGit(t, root, "rev-parse", "HEAD"))
		}},
		{"receipt outside origin history", func(t *testing.T, root, _, _ string) {
			// A local-only commit holding origin's exact blob is not proof
			// that this editor published it.
			head := isolatedGit(t, root, "rev-parse", "HEAD")
			writeDraft(t, root, foreign)
			gitForReviewTest(t, root, "commit", "-qam", "local only copy")
			updatePublishReceipt(t, root, isolatedGit(t, root, "rev-parse", "HEAD"))
			gitForReviewTest(t, root, "reset", "-q", "--mixed", head)
			writeDraft(t, root, foreign+"\nMy later paragraph.\n")
		}},
		{"draft differs only by line endings", func(t *testing.T, root, _, _ string) {
			writeDraft(t, root, strings.ReplaceAll(foreign, "\n", "\r\n"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, remoteWork, branch, handler := foreignOriginEdit(t, foreign)
			tt.setup(t, root, remoteWork, branch)
			head := isolatedGit(t, root, "rev-parse", "HEAD")
			before, err := os.ReadFile(filepath.Join(root, "posts", "one.md"))
			if err != nil {
				t.Fatal(err)
			}
			staged := isolatedGit(t, root, "diff", "--cached", "--name-only")
			changed, err := handler.syncOriginOnce(context.Background())
			var blocked *originSyncBlockedError
			if changed || !errors.As(err, &blocked) {
				t.Fatalf("unsafe overlap changed=%v, err=%v", changed, err)
			}
			if got := isolatedGit(t, root, "rev-parse", "HEAD"); got != head {
				t.Fatalf("HEAD moved to %s", got)
			}
			if after, readErr := os.ReadFile(filepath.Join(root, "posts", "one.md")); readErr != nil || !bytes.Equal(after, before) {
				t.Fatalf("draft changed: %q, %v", after, readErr)
			}
			if got := isolatedGit(t, root, "diff", "--cached", "--name-only"); got != staged {
				t.Fatalf("staged paths changed from %q to %q", staged, got)
			}
		})
	}
}

func TestHostedOriginSyncSettlesCRLFDraftPublishedAsIs(t *testing.T) {
	root, handler := initPublishRepository(t)
	_, branch := setupPublishSyncRemote(t, root)
	head := isolatedGit(t, root, "rev-parse", "HEAD")
	crlf := "---\r\npublished: true\r\n---\r\n\r\n# Written on Windows\r\n"
	writeDraft(t, root, crlf)
	if rec, result := requestIsolatedPublish(t, handler, head, crlf); rec.Code != http.StatusOK || result.Status != "pushed-awaiting-deployment" {
		t.Fatalf("publish status=%d result=%+v", rec.Code, result)
	}
	handler.gitPublisher = originFetchPublisher{t: t, root: root}
	if changed, err := handler.syncOriginOnce(context.Background()); err != nil || !changed {
		t.Fatalf("CRLF sync changed=%v, err=%v", changed, err)
	}
	if head, origin := isolatedGit(t, root, "rev-parse", "HEAD"), isolatedGit(t, root, "rev-parse", gitPublisherSyncRef(branch)); head != origin {
		t.Fatalf("HEAD = %s, want origin %s", head, origin)
	}
	if body, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(body) != crlf {
		t.Fatalf("CRLF draft changed: %q, %v", body, err)
	}
}

func updatePublishReceipt(t *testing.T, root, commit string) {
	t.Helper()
	gitForReviewTest(t, root, "update-ref", isolatedPublishRef("posts/one.md"), commit)
}
