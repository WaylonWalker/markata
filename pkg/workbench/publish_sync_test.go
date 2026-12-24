package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/editorworkspace"
)

func publishSyncRequestForTest(t *testing.T, handler *Handler, head, source string) (*httptest.ResponseRecorder, publishSyncResult) {
	t.Helper()
	body, err := json.Marshal(publishSyncRequest{Path: "posts/one.md", Head: head, Version: editorworkspace.SourceVersion(source)})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://localhost:8766/workspace/publish/sync", bytes.NewReader(body))
	r.RemoteAddr = "127.0.0.1:55555"
	r.Host = "localhost:8766"
	r.Header.Set("Origin", "http://localhost:8766")
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	var result publishSyncResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode sync result (%d): %s: %v", rec.Code, rec.Body.String(), err)
	}
	return rec, result
}

func setupPublishSyncRemote(t *testing.T, root string) (remoteWork, branch string) {
	t.Helper()
	// These fixtures assert exact LF source bytes; do not inherit the runner's
	// platform-specific checkout conversion settings. A test that deliberately
	// configures conversion on the local repository keeps its setting.
	if _, err := gitOutputForTest(root, "config", "--local", "--get", "core.autocrlf"); err != nil {
		gitForReviewTest(t, root, "config", "core.autocrlf", "false")
	}
	bare := filepath.Join(t.TempDir(), "origin.git")
	remoteWork = filepath.Join(t.TempDir(), "remote-work")
	gitForReviewTest(t, root, "init", "--bare", bare)
	gitForReviewTest(t, root, "remote", "add", "origin", bare)
	branchOutput, err := gitOutputForTest(root, "symbolic-ref", "-q", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	branch = strings.TrimSpace(branchOutput)
	shortBranch := strings.TrimPrefix(branch, "refs/heads/")
	gitForReviewTest(t, root, "push", "--set-upstream", "origin", shortBranch)
	gitForReviewTest(t, filepath.Dir(remoteWork), "clone", "--config", "core.autocrlf=false", "--branch", shortBranch, bare, remoteWork)
	gitForReviewTest(t, remoteWork, "config", "user.name", "Remote Review")
	gitForReviewTest(t, remoteWork, "config", "user.email", "remote@example.com")
	return remoteWork, branch
}

func TestPublishSyncFastForwardsAndPreservesUnrelatedDraft(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	initial, err := gitOutputForTest(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	initial = strings.TrimSpace(initial)
	remoteText := "# Remote unrelated change\n"
	if err := os.WriteFile(filepath.Join(remoteWork, "unrelated.md"), []byte(remoteText), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "unrelated.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "remote unrelated change")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	localText := "---\npublished: true\n---\n\n# Local post draft\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(localText), 0o600); err != nil {
		t.Fatal(err)
	}

	rec, result := publishSyncRequestForTest(t, handler, initial, localText)
	if rec.Code != http.StatusOK || result.Status != "synced" {
		t.Fatalf("sync status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	if result.Head != result.RemoteHead {
		t.Fatalf("synced head %s differs from origin %s", result.Head, result.RemoteHead)
	}
	if got, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(got) != localText {
		t.Fatalf("local draft changed: %q %v", got, err)
	}
	if got, err := gitOutputForTest(root, "show", "HEAD:unrelated.md"); err != nil || got != remoteText {
		t.Fatalf("origin change missing after fast-forward: %q %v", got, err)
	}
}

func TestPublishSyncFastForwardsAcrossEmptyOriginCommit(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	initial, err := gitOutputForTest(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	initial = strings.TrimSpace(initial)
	// An empty commit leaves the tree unchanged, so Git's name-status diff
	// prints nothing at all.
	gitForReviewTest(t, remoteWork, "commit", "-q", "--allow-empty", "-m", "remote empty commit")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	remote, err := gitOutputForTest(remoteWork, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(root, "posts", "one.md"))
	if err != nil {
		t.Fatal(err)
	}

	rec, result := publishSyncRequestForTest(t, handler, initial, string(source))
	if rec.Code != http.StatusOK || result.Status != "synced" {
		t.Fatalf("sync status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	if result.Head != strings.TrimSpace(remote) {
		t.Fatalf("synced head = %s, want origin %s", result.Head, strings.TrimSpace(remote))
	}
}

func TestPublishSyncShowsBothVersionsWhenOriginChangedPost(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	initial, err := gitOutputForTest(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	initial = strings.TrimSpace(initial)
	remoteText := "---\npublished: true\n---\n\n# Remote version\n"
	if err := os.WriteFile(filepath.Join(remoteWork, "posts", "one.md"), []byte(remoteText), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "posts/one.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "remote post edit")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	localText := "---\npublished: true\n---\n\n# Local version\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(localText), 0o600); err != nil {
		t.Fatal(err)
	}

	rec, result := publishSyncRequestForTest(t, handler, initial, localText)
	if rec.Code != http.StatusConflict || result.Status != "review-required" {
		t.Fatalf("sync status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	if !result.RemoteExists || result.RemoteSource != remoteText {
		t.Fatalf("missing origin copy: %+v", result)
	}
	if !result.RemoteReadable || !result.Resolvable {
		t.Fatalf("same-post conflict must be resolvable with a readable origin copy: %+v", result)
	}
	if got, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(got) != localText {
		t.Fatalf("local copy changed: %q %v", got, err)
	}
	if got, err := gitOutputForTest(root, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(got) != initial {
		t.Fatalf("local HEAD changed during conflict: %q %v", got, err)
	}
}

func TestPublishSyncDoesNotOfferChoicesWhenOriginCopyIsUnreadable(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	initial, err := gitOutputForTest(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	initial = strings.TrimSpace(initial)
	// The review cannot load a source containing NUL, so origin's copy exists
	// but is unreadable here. That must not look like a deleted post.
	if err := os.WriteFile(filepath.Join(remoteWork, "posts", "one.md"), []byte("# Remote\x00binary\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "posts/one.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "remote unreadable edit")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
	localText := "---\npublished: true\n---\n\n# Local version\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(localText), 0o600); err != nil {
		t.Fatal(err)
	}

	rec, result := publishSyncRequestForTest(t, handler, initial, localText)
	if rec.Code != http.StatusConflict || result.Status != "review-required" {
		t.Fatalf("sync status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	if result.RemoteReadable || result.Resolvable || result.RemoteExists || result.RemoteSource != "" {
		t.Fatalf("unreadable origin copy reported as inspected or resolvable: %+v", result)
	}
	if !strings.Contains(result.Message, "could not be loaded") {
		t.Fatalf("message does not explain the unreadable origin copy: %s", result.Message)
	}
}

func TestPublishSyncRebasesOnePageCommitAcrossUnrelatedOriginChange(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	localText := "---\npublished: true\n---\n\n# Reviewed local post\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(localText), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "posts/one.md")
	gitForReviewTest(t, root, "commit", "-qm", "publish reviewed post")
	localHead, err := gitOutputForTest(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	localHead = strings.TrimSpace(localHead)
	remoteText := "# Remote unrelated change\n"
	if err := os.WriteFile(filepath.Join(remoteWork, "unrelated.md"), []byte(remoteText), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "unrelated.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "remote unrelated change")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))

	rec, result := publishSyncRequestForTest(t, handler, localHead, localText)
	if rec.Code != http.StatusOK || result.Status != "synced" {
		t.Fatalf("sync status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	if result.Head == localHead || result.Head == result.RemoteHead {
		t.Fatalf("sync did not replay the reviewed commit: %+v", result)
	}
	if got, err := gitOutputForTest(root, "rev-parse", "HEAD^"); err != nil || strings.TrimSpace(got) != result.RemoteHead {
		t.Fatalf("rebased parent does not match origin: %q %v", got, err)
	}
	if got, err := gitOutputForTest(root, "show", "HEAD:posts/one.md"); err != nil || got != localText {
		t.Fatalf("reviewed post was lost: %q %v", got, err)
	}
	if got, err := gitOutputForTest(root, "show", "HEAD:unrelated.md"); err != nil || got != remoteText {
		t.Fatalf("origin change was lost: %q %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(got) != localText {
		t.Fatalf("saved source changed: %q %v", got, err)
	}
}

func TestPublishSyncRejectsRebaseThatWouldConvertSavedSource(t *testing.T) {
	root, handler := initPublishRepository(t)
	gitForReviewTest(t, root, "config", "core.autocrlf", "true")
	remoteWork, branch := setupPublishSyncRemote(t, root)
	localText := "---\npublished: true\n---\n\n# Reviewed local post\n"
	path := filepath.Join(root, "posts", "one.md")
	if err := os.WriteFile(path, []byte(localText), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "posts/one.md")
	gitForReviewTest(t, root, "commit", "-qm", "publish reviewed post")
	localHead, err := gitOutputForTest(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	localHead = strings.TrimSpace(localHead)
	if err := os.WriteFile(filepath.Join(remoteWork, "unrelated.md"), []byte("# Remote unrelated change\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "unrelated.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "remote unrelated change")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))

	rec, result := publishSyncRequestForTest(t, handler, localHead, localText)
	if rec.Code != http.StatusConflict || result.Status != "review-required" || !strings.Contains(result.Message, "checkout conversion") {
		t.Fatalf("unsafe checkout not rejected: HTTP %d %+v", rec.Code, result)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != localText {
		t.Fatalf("saved source changed: %q %v", got, err)
	}
	if got, err := gitOutputForTest(root, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(got) != localHead {
		t.Fatalf("local commit changed: %q %v", got, err)
	}
}

func TestPublishSyncRejectsOverlappingDivergedCommit(t *testing.T) {
	root, handler := initPublishRepository(t)
	remoteWork, branch := setupPublishSyncRemote(t, root)
	localText := "---\npublished: true\n---\n\n# Local version\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(localText), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "posts/one.md")
	gitForReviewTest(t, root, "commit", "-qm", "local post edit")
	localHead, err := gitOutputForTest(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	localHead = strings.TrimSpace(localHead)
	remoteText := "---\npublished: true\n---\n\n# Remote version\n"
	if err := os.WriteFile(filepath.Join(remoteWork, "posts", "one.md"), []byte(remoteText), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "posts/one.md")
	gitForReviewTest(t, remoteWork, "commit", "-qm", "remote post edit")
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))

	rec, result := publishSyncRequestForTest(t, handler, localHead, localText)
	if rec.Code != http.StatusConflict || result.Status != "review-required" || result.RemoteSource != remoteText {
		t.Fatalf("sync status=%d result=%+v body=%s", rec.Code, result, rec.Body.String())
	}
	if got, err := gitOutputForTest(root, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(got) != localHead {
		t.Fatalf("local commit changed during conflict: %q %v", got, err)
	}
}

func TestPublishSyncRejectsStagedChanges(t *testing.T) {
	root, handler := initPublishRepository(t)
	setupPublishSyncRemote(t, root)
	head, err := gitOutputForTest(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	head = strings.TrimSpace(head)
	if err := os.WriteFile(filepath.Join(root, "unrelated.md"), []byte("# Staged\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "unrelated.md")
	source, err := os.ReadFile(filepath.Join(root, "posts", "one.md"))
	if err != nil {
		t.Fatal(err)
	}
	rec, result := publishSyncRequestForTest(t, handler, head, string(source))
	if rec.Code != http.StatusConflict || result.Status != "review-required" || !strings.Contains(result.Message, "Staged changes") {
		t.Fatalf("staged changes were not rejected: HTTP %d %s", rec.Code, rec.Body.String())
	}
}

func TestPublishSyncRequiresSameOrigin(t *testing.T) {
	_, handler := initPublishRepository(t)
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/workspace/publish/sync", strings.NewReader(`{"path":"posts/one.md"}`))
	r.RemoteAddr = "127.0.0.1:55555"
	r.Host = "localhost:8766"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing Origin was accepted: HTTP %d %s", rec.Code, rec.Body.String())
	}
}

// pushRemoteFileForTest force-adds path on origin so it bypasses any ignore
// rules a writer may have locally.
func pushRemoteFileForTest(t *testing.T, remoteWork, branch, path, text string) {
	t.Helper()
	full := filepath.Join(remoteWork, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, remoteWork, "add", "-f", path)
	gitForReviewTest(t, remoteWork, "commit", "-qm", "remote adds "+path)
	gitForReviewTest(t, remoteWork, "push", "origin", strings.TrimPrefix(branch, "refs/heads/"))
}

func excludeLocallyForTest(t *testing.T, root, pattern string) {
	t.Helper()
	exclude, err := gitOutputForTest(root, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		t.Fatal(err)
	}
	exclude = strings.TrimSpace(exclude)
	if !filepath.IsAbs(exclude) {
		exclude = filepath.Join(root, exclude)
	}
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exclude, []byte(pattern+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPublishSyncPreservesIgnoredFileThatOriginAdds(t *testing.T) {
	localDraft := "# Unsaved ignored draft\n"
	tests := []struct {
		name       string
		ignore     string
		localPath  string
		remotePath string
		commit     bool
	}{
		{"fast-forward same path", "drafts/", "drafts/x.md", "drafts/x.md", false},
		{"fast-forward file where origin needs a directory", "notes", "notes", "notes/x.md", false},
		{"fast-forward ignored directory where origin adds a file", "cache/", "cache/keep.md", "cache", false},
		{"rebase same path", "drafts/", "drafts/x.md", "drafts/x.md", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, handler := initPublishRepository(t)
			remoteWork, branch := setupPublishSyncRemote(t, root)
			source := "---\npublished: true\n---\n\n# Original\n"
			if tt.commit {
				source = "---\npublished: true\n---\n\n# Reviewed local post\n"
				if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
				gitForReviewTest(t, root, "commit", "-qam", "publish reviewed post")
			}
			head, err := gitOutputForTest(root, "rev-parse", "HEAD")
			if err != nil {
				t.Fatal(err)
			}
			head = strings.TrimSpace(head)
			pushRemoteFileForTest(t, remoteWork, branch, tt.remotePath, "# Origin copy\n")
			excludeLocallyForTest(t, root, tt.ignore)
			local := filepath.Join(root, filepath.FromSlash(tt.localPath))
			if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(local, []byte(localDraft), 0o600); err != nil {
				t.Fatal(err)
			}
			if untracked, err := gitOutputForTest(root, "ls-files", "--others", "--exclude-standard"); err != nil || untracked != "" {
				t.Fatalf("fixture draft is not ignored: %q %v", untracked, err)
			}

			rec, result := publishSyncRequestForTest(t, handler, head, source)
			if rec.Code != http.StatusConflict || result.Status != "review-required" {
				t.Fatalf("ignored draft did not block sync: HTTP %d %s", rec.Code, rec.Body.String())
			}
			if got, err := os.ReadFile(local); err != nil || string(got) != localDraft {
				t.Fatalf("ignored draft changed: %q %v", got, err)
			}
			if got, err := gitOutputForTest(root, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(got) != head {
				t.Fatalf("local HEAD changed: %q %v", got, err)
			}
		})
	}
}

// divergedDraftFixture commits a reviewed post, leaves a tracked draft on
// another path, and has origin add incoming.md.
func divergedDraftFixture(t *testing.T, root string) (head, branch, source, draft string) {
	t.Helper()
	remoteWork, branch := setupPublishSyncRemote(t, root)
	source = "---\npublished: true\n---\n\n# Reviewed local post\n"
	if err := os.WriteFile(filepath.Join(root, "posts", "one.md"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "commit", "-qam", "publish reviewed post")
	head, err := gitOutputForTest(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	pushRemoteFileForTest(t, remoteWork, branch, "incoming.md", "# Origin copy\n")
	draft = "# Tracked draft that must survive\n"
	if err := os.WriteFile(filepath.Join(root, "unrelated.md"), []byte(draft), 0o600); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(head), branch, source, draft
}

// blockCheckoutForTest makes Git stall while it checks out path until test
// cleanup, so a sync budget expires partway through a rebase. It returns the
// file the filter creates once Git is inside the checkout.
// blockCheckoutForTest makes checking out path block until released. It
// returns the file the filter creates once it starts, and a release function
// that lets an orphaned filter exit and waits for it; cleanup also calls it.
func blockCheckoutForTest(t *testing.T, root, path string) (started string, release func()) {
	t.Helper()
	gate := filepath.ToSlash(t.TempDir())
	command := fmt.Sprintf("exec 2>/dev/null; : > '%[1]s/started'; while [ ! -f '%[1]s/release' ]; do sleep 0.05; done; : > '%[1]s/exited'; cat", gate)
	gitForReviewTest(t, root, "config", "filter.slow.smudge", command)
	attributes, err := gitOutputForTest(root, "rev-parse", "--git-path", "info/attributes")
	if err != nil {
		t.Fatal(err)
	}
	attributes = strings.TrimSpace(attributes)
	if !filepath.IsAbs(attributes) {
		attributes = filepath.Join(root, attributes)
	}
	if err := os.MkdirAll(filepath.Dir(attributes), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(attributes, []byte(path+" filter=slow\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release = func() {
		once.Do(func() {
			if err := os.WriteFile(filepath.Join(gate, "release"), nil, 0o600); err != nil {
				t.Error(err)
			}
			for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
				if _, err := os.Stat(filepath.Join(gate, "exited")); err == nil {
					return
				}
			}
			// A process-tree kill (Windows) stops the filter too, so it never
			// marks its exit.
			t.Log("checkout filter did not report exiting; it was likely killed with Git")
		})
	}
	// Let the orphaned filter exit before its directories are removed.
	t.Cleanup(release)
	return filepath.Join(gate, "started"), release
}

func publishDraftRefsForTest(t *testing.T, root string) []string {
	t.Helper()
	refs, err := gitOutputForTest(root, "for-each-ref", "--format=%(objectname)", publishSyncDraftRefPrefix)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(refs)
}

func TestPublishSyncAbortsTimedOutRebaseAndRestoresDrafts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows can only hard-kill Git; TestPublishSyncReportsDraftsWhenKilledRebaseCannotAbort covers it")
	}
	root, handler := initPublishRepository(t)
	head, _, source, draft := divergedDraftFixture(t, root)
	started, _ := blockCheckoutForTest(t, root, "incoming.md")
	handler.publishSyncTimeouts = publishSyncTimeouts{apply: 2 * time.Second}

	rec, result := publishSyncRequestForTest(t, handler, head, source)
	if _, err := os.Stat(started); err != nil {
		t.Fatalf("rebase never reached the blocked checkout: %v", err)
	}
	if rec.Code != http.StatusConflict || result.Status != "review-required" || !strings.Contains(result.Message, "undone") {
		t.Fatalf("timed-out rebase not reported: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if err := rejectActiveGitOperation(context.Background(), root); err != nil {
		t.Fatalf("rebase left in progress: %v", err)
	}
	if got, err := gitOutputForTest(root, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(got) != head {
		t.Fatalf("local HEAD changed: %q %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "unrelated.md")); err != nil || string(got) != draft {
		t.Fatalf("draft not restored: %q %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(got) != source {
		t.Fatalf("saved post changed: %q %v", got, err)
	}
	if refs := publishDraftRefsForTest(t, root); len(refs) != 0 {
		t.Fatalf("draft backup ref kept after full recovery: %v", refs)
	}
}

func TestPublishSyncReportsDraftsWhenKilledRebaseCannotAbort(t *testing.T) {
	root, handler := initPublishRepository(t)
	head, branch, source, draft := divergedDraftFixture(t, root)
	started, release := blockCheckoutForTest(t, root, "incoming.md")
	handler.publishSyncTimeouts = publishSyncTimeouts{apply: 2 * time.Second}
	// A hard kill leaves Git's index.lock behind, so `rebase --abort` fails.
	// This is the only way to stop Git on Windows, where it must stop the whole
	// process tree: git.exe is often a launcher for the real Git.
	terminate := terminatePublishGit
	terminatePublishGit = killPublishGitTree
	t.Cleanup(func() { terminatePublishGit = terminate })

	rec, result := publishSyncRequestForTest(t, handler, head, source)
	if _, err := os.Stat(started); err != nil {
		t.Fatalf("rebase never reached the blocked checkout: %v", err)
	}
	if rec.Code != http.StatusConflict || result.Status != "review-required" {
		t.Fatalf("killed rebase not reported: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if result.Resolvable {
		t.Fatalf("recovery instructions offered as a version choice: %+v", result)
	}
	refs := publishDraftRefsForTest(t, root)
	if len(refs) != 1 {
		t.Fatalf("draft backup refs = %v, want one", refs)
	}
	backup := refs[0]
	for _, want := range []string{backup, "git stash apply " + backup, head, "git rebase --abort", "index.lock"} {
		if !strings.Contains(result.Message, want) {
			t.Fatalf("message does not say %q: %s", want, result.Message)
		}
	}
	if got, err := gitOutputForTest(root, "show", backup+":unrelated.md"); err != nil || got != draft {
		t.Fatalf("draft backup does not hold the draft: %q %v", got, err)
	}
	if got, err := gitOutputForTest(root, "rev-parse", branch); err != nil || strings.TrimSpace(got) != head {
		t.Fatalf("local branch moved: %q %v", got, err)
	}

	// Following the reported steps must bring the drafts back. They apply once
	// no Git work is running, so let any orphaned filter (Unix) exit first.
	release()
	lock, err := gitOutputForTest(root, "rev-parse", "--git-path", "index.lock")
	if err != nil {
		t.Fatal(err)
	}
	lock = strings.TrimSpace(lock)
	if !filepath.IsAbs(lock) {
		lock = filepath.Join(root, lock)
	}
	// Windows can report the lock in use until the killed processes' handles
	// close, so retry the removal briefly.
	err = os.Remove(lock)
	for deadline := time.Now().Add(5 * time.Second); err != nil && !errors.Is(err, fs.ErrNotExist) && time.Now().Before(deadline); err = os.Remove(lock) {
		time.Sleep(50 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("expected a stale index.lock after a hard kill: %v", err)
	}
	gitForReviewTest(t, root, "config", "--unset", "filter.slow.smudge")
	gitForReviewTest(t, root, "rebase", "--abort")
	if got, err := os.ReadFile(filepath.Join(root, "unrelated.md")); err != nil || string(got) != draft {
		t.Fatalf("draft not restored by the reported steps: %q %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "posts", "one.md")); err != nil || string(got) != source {
		t.Fatalf("saved post not restored by the reported steps: %q %v", got, err)
	}
}

// budgetSpendingPublisher fetches origin, then holds the call until the
// fetch budget expires, as a slow network would.
type budgetSpendingPublisher struct {
	racingCandidatePublisher
	root string
}

func (p budgetSpendingPublisher) FetchRemote(ctx context.Context, branch, _ string) (string, error) {
	ref := gitPublisherSyncRef(branch)
	if _, err := commitGit(context.Background(), p.root, "", "fetch", "--no-tags", "origin", "+"+branch+":"+ref); err != nil {
		return "", err
	}
	<-ctx.Done()
	return commitGit(context.Background(), p.root, "", "rev-parse", "--verify", ref)
}

func TestPublishSyncRebaseHasItsOwnBudgetAfterSlowFetch(t *testing.T) {
	root, handler := initPublishRepository(t)
	head, _, source, draft := divergedDraftFixture(t, root)
	handler.gitPublisher = budgetSpendingPublisher{root: root}
	handler.publishSyncTimeouts = publishSyncTimeouts{fetch: 200 * time.Millisecond}

	rec, result := publishSyncRequestForTest(t, handler, head, source)
	if rec.Code != http.StatusOK || result.Status != "synced" {
		t.Fatalf("slow fetch starved the rebase: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if got, err := gitOutputForTest(root, "rev-parse", "HEAD^"); err != nil || strings.TrimSpace(got) != result.RemoteHead {
		t.Fatalf("rebased parent does not match origin: %q %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "unrelated.md")); err != nil || string(got) != draft {
		t.Fatalf("draft changed: %q %v", got, err)
	}
	if refs := publishDraftRefsForTest(t, root); len(refs) != 0 {
		t.Fatalf("draft backup ref kept after a clean sync: %v", refs)
	}
}
