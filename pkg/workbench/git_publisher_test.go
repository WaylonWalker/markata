package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	publisherTestOrigin = "https://github.com/owner/site.git"
	publisherTestPush   = "ssh://git@github.com/owner/site.git"
	publisherTestBranch = "refs/heads/main"
)

func TestValidateGitPublisherOrigin(t *testing.T) {
	tests := []struct {
		name    string
		origin  string
		want    string
		wantErr bool
	}{
		{name: "github repository", origin: publisherTestOrigin, want: publisherTestPush},
		{name: "wrong scheme", origin: "http://github.com/owner/site", wantErr: true},
		{name: "wrong host", origin: "https://example.com/owner/site", wantErr: true},
		{name: "embedded user", origin: "https://user@github.com/owner/site", wantErr: true},
		{name: "extra path", origin: "https://github.com/owner/site/tree/main", wantErr: true},
		{name: "query", origin: "https://github.com/owner/site?redirect=elsewhere", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateGitPublisherOrigin(tt.origin)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateGitPublisherOrigin(%q) error = %v, wantErr %v", tt.origin, err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("validateGitPublisherOrigin(%q) = %q, want %q", tt.origin, got, tt.want)
			}
		})
	}
}

func TestGitPublisherPush_RequiresSingleMarkdownFastForward(t *testing.T) {
	commit := strings.Repeat("a", 40)
	parent := strings.Repeat("b", 40)

	t.Run("pushes and confirms exact commit", func(t *testing.T) {
		var calls []string
		remoteReads := 0
		service := publisherTestService(func(_ context.Context, args ...string) (string, error) {
			call := strings.Join(args, " ")
			calls = append(calls, call)
			switch call {
			case "rev-parse HEAD":
				return commit, nil
			case "symbolic-ref -q HEAD":
				return publisherTestBranch, nil
			case "config --local --get remote.origin.url":
				return publisherTestOrigin, nil
			case "rev-list --parents -n 1 " + commit:
				return commit + " " + parent, nil
			case "diff-tree --no-commit-id --name-only -r " + commit:
				return "pages/post.md", nil
			case "ls-tree " + commit + " -- pages/post.md":
				return "100644 blob " + strings.Repeat("c", 40) + "\tpages/post.md", nil
			case "ls-remote --heads " + publisherTestPush + " " + publisherTestBranch:
				remoteReads++
				if remoteReads == 1 {
					return parent + "\t" + publisherTestBranch, nil
				}
				return commit + "\t" + publisherTestBranch, nil
			case "push --porcelain " + publisherTestPush + " " + commit + ":" + publisherTestBranch:
				return "", nil
			default:
				return "", errors.New("unexpected Git command: " + call)
			}
		})

		if err := service.push(context.Background(), publisherTestBranch, commit); err != nil {
			t.Fatalf("push() error = %v", err)
		}
		if remoteReads != 2 {
			t.Fatalf("remote branch checked %d times, want before and after push", remoteReads)
		}
		if calls[len(calls)-2] != "push --porcelain "+publisherTestPush+" "+commit+":"+publisherTestBranch {
			t.Fatalf("push command was %q", calls[len(calls)-2])
		}
	})

	for _, tt := range []struct {
		name    string
		parents string
		files   string
		remote  string
	}{
		{name: "merge commit", parents: commit + " " + parent + " " + strings.Repeat("c", 40), files: "pages/post.md", remote: parent},
		{name: "multiple files", parents: commit + " " + parent, files: "pages/a.md\npages/b.md", remote: parent},
		{name: "non markdown", parents: commit + " " + parent, files: "README.md\nsource.go", remote: parent},
		{name: "remote advanced", parents: commit + " " + parent, files: "pages/post.md", remote: strings.Repeat("c", 40)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pushed := false
			service := publisherTestService(func(_ context.Context, args ...string) (string, error) {
				call := strings.Join(args, " ")
				switch call {
				case "rev-parse HEAD":
					return commit, nil
				case "symbolic-ref -q HEAD":
					return publisherTestBranch, nil
				case "config --local --get remote.origin.url":
					return publisherTestOrigin, nil
				case "rev-list --parents -n 1 " + commit:
					return tt.parents, nil
				case "diff-tree --no-commit-id --name-only -r " + commit:
					return tt.files, nil
				case "ls-tree " + commit + " -- pages/post.md":
					return "100644 blob " + strings.Repeat("c", 40) + "\tpages/post.md", nil
				case "ls-remote --heads " + publisherTestPush + " " + publisherTestBranch:
					return tt.remote + "\t" + publisherTestBranch, nil
				default:
					if strings.HasPrefix(call, "push ") {
						pushed = true
					}
					return "", errors.New("unexpected Git command: " + call)
				}
			})
			if err := service.push(context.Background(), publisherTestBranch, commit); err == nil {
				t.Fatal("push() unexpectedly succeeded")
			}
			if pushed {
				t.Fatal("invalid commit reached git push")
			}
		})
	}
}

func TestGitPublisherCandidatePushDoesNotRequireEditorBranchHead(t *testing.T) {
	commit := strings.Repeat("a", 40)
	parent := strings.Repeat("b", 40)
	blob := strings.Repeat("c", 40)
	remoteReads := 0
	service := publisherTestService(func(_ context.Context, args ...string) (string, error) {
		switch call := strings.Join(args, " "); call {
		case "config --local --get remote.origin.url":
			return publisherTestOrigin, nil
		case "rev-list --parents -n 1 " + commit:
			return commit + " " + parent, nil
		case "diff-tree --no-commit-id --name-only -r " + commit:
			return "pages/post.md", nil
		case "ls-tree " + commit + " -- pages/post.md":
			return "100644 blob " + blob + "\tpages/post.md", nil
		case "ls-remote --heads " + publisherTestPush + " " + publisherTestBranch:
			remoteReads++
			if remoteReads == 1 {
				return parent + "\t" + publisherTestBranch, nil
			}
			return commit + "\t" + publisherTestBranch, nil
		case "push --porcelain " + publisherTestPush + " " + commit + ":" + publisherTestBranch:
			return "", nil
		default:
			return "", errors.New("unexpected Git command: " + call)
		}
	})
	request := gitPublisherCandidateRequest{Branch: publisherTestBranch, Commit: commit, Path: "pages/post.md", Blob: blob}
	if err := service.pushCandidate(context.Background(), request); err != nil {
		t.Fatalf("candidate push failed: %v", err)
	}
	if remoteReads != 2 {
		t.Fatalf("remote checked %d times", remoteReads)
	}
	request.Blob = strings.Repeat("d", 40)
	if err := service.pushCandidate(context.Background(), request); err == nil {
		t.Fatal("candidate with different reviewed blob was accepted")
	}
}

func TestGitPublisherCandidateFetchDoesNotReadEditorHead(t *testing.T) {
	remote := strings.Repeat("b", 40)
	service := publisherTestService(func(_ context.Context, args ...string) (string, error) {
		switch call := strings.Join(args, " "); call {
		case "config --local --get remote.origin.url":
			return publisherTestOrigin, nil
		case "fetch --no-tags --no-write-fetch-head " + publisherTestPush + " +" + publisherTestBranch + ":refs/markata-sync/main":
			return "", nil
		case "rev-parse --verify refs/markata-sync/main":
			return remote, nil
		case "update-ref refs/markata-sync/main " + remote:
			return "", nil
		default:
			return "", errors.New("unexpected Git command: " + call)
		}
	})
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		gitPublisherCandidateFetchPath+"?branch="+publisherTestBranch, http.NoBody)
	rec := httptest.NewRecorder()
	service.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("candidate fetch status=%d body=%s", rec.Code, rec.Body.String())
	}
	var result gitPublisherRemoteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Head != remote {
		t.Fatalf("candidate base=%s, want %s", result.Head, remote)
	}
}

func TestUnixGitPublisher_RemoteHeadUsesLocalSocket(t *testing.T) {
	commit := strings.Repeat("a", 40)
	remote := strings.Repeat("b", 40)
	service := publisherTestService(func(_ context.Context, args ...string) (string, error) {
		switch strings.Join(args, " ") {
		case "rev-parse HEAD":
			return commit, nil
		case "symbolic-ref -q HEAD":
			return publisherTestBranch, nil
		case "config --local --get remote.origin.url":
			return publisherTestOrigin, nil
		case "ls-remote --heads " + publisherTestPush + " " + publisherTestBranch:
			return remote + "\t" + publisherTestBranch, nil
		default:
			return "", errors.New("unexpected Git command")
		}
	})
	socketDir, err := os.MkdirTemp("", "mp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(socketDir); err != nil {
			t.Errorf("remove short socket directory: %v", err)
		}
	})
	socket := filepath.Join(socketDir, "s")
	listenConfig := net.ListenConfig{}
	listener, err := listenConfig.Listen(context.Background(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: service.handler(), ReadHeaderTimeout: 5 * time.Second}
	serveErrors := make(chan error, 1)
	go func() { serveErrors <- server.Serve(listener) }()
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Errorf("close test HTTP server: %v", err)
		}
		if err := <-serveErrors; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("test HTTP server Serve() error = %v", err)
		}
		_ = os.Remove(socket)
	})

	client := NewUnixGitPublisher(socket)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got, err := client.RemoteHead(ctx, publisherTestBranch, commit)
	if err != nil {
		t.Fatalf("RemoteHead() error = %v", err)
	}
	if got != remote {
		t.Fatalf("RemoteHead() = %q, want %q", got, remote)
	}
}

func TestGitPublisherFetch_UsesConfiguredRemoteAndSyncRef(t *testing.T) {
	commit := strings.Repeat("a", 40)
	remote := strings.Repeat("b", 40)
	wantFetch := "fetch --no-tags --no-write-fetch-head " + publisherTestPush + " +" + publisherTestBranch + ":refs/markata-sync/main"
	var calls []string
	service := publisherTestService(func(_ context.Context, args ...string) (string, error) {
		call := strings.Join(args, " ")
		calls = append(calls, call)
		switch call {
		case "rev-parse HEAD":
			return commit, nil
		case "symbolic-ref -q HEAD":
			return publisherTestBranch, nil
		case "config --local --get remote.origin.url":
			return publisherTestOrigin, nil
		case wantFetch:
			return "", nil
		case "rev-parse --verify refs/markata-sync/main":
			return remote, nil
		case "update-ref refs/markata-sync/main " + remote:
			return "", nil
		default:
			return "", errors.New("unexpected Git command: " + call)
		}
	})

	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, gitPublisherFetchPath+"?branch="+publisherTestBranch+"&head="+commit, http.NoBody)
	recorder := httptest.NewRecorder()
	service.handler().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("fetch endpoint status %d: %s", recorder.Code, recorder.Body.String())
	}
	var response gitPublisherRemoteResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Head != remote {
		t.Fatalf("fetch endpoint returned %q, want %q", response.Head, remote)
	}
	foundFetch := false
	for _, call := range calls {
		foundFetch = foundFetch || call == wantFetch
	}
	if !foundFetch {
		t.Fatalf("fetch did not use fixed origin and sync ref: %v", calls)
	}
}

func publisherTestService(run func(context.Context, ...string) (string, error)) *gitPublisherService {
	return &gitPublisherService{
		root:       "/data/source",
		originURL:  publisherTestOrigin,
		pushURL:    publisherTestPush,
		branch:     publisherTestBranch,
		privateKey: "/run/key",
		knownHosts: "/etc/ssh/known_hosts",
		run:        run,
	}
}

func TestGitPublisherServerConfig_RejectsArbitraryBranch(t *testing.T) {
	key, knownHosts := publisherTestCredentialFiles(t)
	config := GitPublisherServerConfig{
		SourceDir:  t.TempDir(),
		SocketPath: filepath.Join(t.TempDir(), "publisher.sock"),
		OriginURL:  publisherTestOrigin,
		Branch:     "refs/heads/main;git-config-core.sshCommand=evil",
		PrivateKey: key,
		KnownHosts: knownHosts,
	}
	if _, err := newGitPublisherService(config); err == nil {
		t.Fatal("newGitPublisherService() accepted an invalid branch")
	}
}

func TestGitPublisherServerConfig_RequiresOpenSSHPrivateKeyPermissions(t *testing.T) {
	key, knownHosts := publisherTestCredentialFiles(t)
	if err := os.Chmod(key, 0o440); err != nil {
		t.Fatal(err)
	}
	config := GitPublisherServerConfig{
		SourceDir:  t.TempDir(),
		SocketPath: filepath.Join(t.TempDir(), "publisher.sock"),
		OriginURL:  publisherTestOrigin,
		Branch:     publisherTestBranch,
		PrivateKey: key,
		KnownHosts: knownHosts,
	}
	if _, err := newGitPublisherService(config); err == nil {
		t.Fatal("newGitPublisherService() accepted a group-readable SSH private key")
	}
}

func TestGitPublisherValidatesRawFetchOrigin(t *testing.T) {
	root := t.TempDir()
	gitForReviewTest(t, root, "init", "-q", "-b", "main")
	gitForReviewTest(t, root, "remote", "add", "origin", publisherTestOrigin)
	service := publisherTestService(nil)
	service.root = root
	if err := service.validateOrigin(context.Background()); err != nil {
		t.Fatalf("validateOrigin() rejected configured origin: %v", err)
	}
	gitForReviewTest(t, root, "remote", "set-url", "origin", "https://github.com/attacker/other.git")
	if err := service.validateOrigin(context.Background()); err == nil {
		t.Fatal("validateOrigin() accepted a different repository")
	}
}

func TestGitPushAcceptsReviewedCommitHashAsSource(t *testing.T) {
	root := t.TempDir()
	gitForReviewTest(t, root, "init", "-q", "-b", "main")
	gitForReviewTest(t, root, "config", "user.name", "Publisher Test")
	gitForReviewTest(t, root, "config", "user.email", "publisher-test@example.com")
	if err := os.WriteFile(filepath.Join(root, "post.md"), []byte("# Post\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, root, "add", "post.md")
	gitForReviewTest(t, root, "commit", "-m", "publish one post")
	commit, err := gitOutputForTest(root, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	commit = strings.TrimSpace(commit)
	remote := t.TempDir()
	gitForReviewTest(t, remote, "init", "--bare")
	gitForReviewTest(t, root, "push", "--porcelain", remote, commit+":refs/heads/main")
	remoteHead, err := gitOutputForTest(remote, "rev-parse", "refs/heads/main")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(remoteHead) != commit {
		t.Fatalf("remote head %q does not match pushed commit %q", remoteHead, commit)
	}
}

func publisherTestCredentialFiles(t *testing.T) (key, knownHosts string) {
	t.Helper()
	dir := t.TempDir()
	key = filepath.Join(dir, "id_ed25519")
	knownHosts = filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(key, []byte("test key"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(knownHosts, []byte("github.com ssh-ed25519 test-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return key, knownHosts
}

func TestGitPublisherClassifiesFailedPushByRemoteHead(t *testing.T) {
	commit := strings.Repeat("a", 40)
	parent := strings.Repeat("b", 40)
	other := strings.Repeat("e", 40)
	tests := []struct {
		name  string
		after string
		want  string
	}{
		{name: "origin refused update", after: parent, want: "origin rejected the push"},
		{name: "origin moved", after: other, want: "remote branch changed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reads := 0
			service := publisherTestService(func(_ context.Context, args ...string) (string, error) {
				switch call := strings.Join(args, " "); call {
				case "ls-remote --heads " + publisherTestPush + " " + publisherTestBranch:
					reads++
					if reads == 1 {
						return parent + "\t" + publisherTestBranch, nil
					}
					return tt.after + "\t" + publisherTestBranch, nil
				case "push --porcelain " + publisherTestPush + " " + commit + ":" + publisherTestBranch:
					return "", errors.New("git operation failed: exit status 1")
				default:
					return "", errors.New("unexpected Git command: " + call)
				}
			})
			err := service.pushVerifiedCommit(context.Background(), publisherTestBranch, commit, parent)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("pushVerifiedCommit() error = %v, want %q", err, tt.want)
			}
		})
	}
}

// hostilePublisherFixture is a checkout whose origin and decoy remotes both
// start at parent, with commit publishing posts/one.md on top of parent.
type hostilePublisherFixture struct {
	checkout, bare, decoy string
	parent, commit        string
	service               *gitPublisherService
}

func newHostilePublisherFixture(t *testing.T) hostilePublisherFixture {
	t.Helper()
	checkout, _ := initPublishRepository(t)
	gitForReviewTest(t, checkout, "remote", "add", "origin", publisherTestOrigin)
	bare := filepath.Join(t.TempDir(), "origin.git")
	decoy := filepath.Join(t.TempDir(), "decoy.git")
	gitForReviewTest(t, checkout, "init", "-q", "--bare", bare)
	gitForReviewTest(t, checkout, "init", "-q", "--bare", decoy)
	gitForReviewTest(t, checkout, "push", "-q", bare, "HEAD:"+publisherTestBranch)
	gitForReviewTest(t, checkout, "push", "-q", decoy, "HEAD:"+publisherTestBranch)
	parent := isolatedGit(t, checkout, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(checkout, "posts", "one.md"), []byte("---\npublished: true\n---\n\n# Pushed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, checkout, "commit", "-qam", "publish one post")
	key, knownHosts := publisherTestCredentialFiles(t)
	return hostilePublisherFixture{
		checkout: checkout, bare: bare, decoy: decoy,
		parent: parent, commit: isolatedGit(t, checkout, "rev-parse", "HEAD"),
		service: &gitPublisherService{
			root: checkout, originURL: publisherTestOrigin, pushURL: bare, branch: publisherTestBranch,
			privateKey: key, knownHosts: knownHosts,
		},
	}
}

func assertNotExecuted(t *testing.T, marker string) {
	t.Helper()
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("checkout config ran a command as the publisher (marker stat: %v)", err)
	}
}

func TestGitPublisherIgnoresHostileCheckoutConfig(t *testing.T) {
	f := newHostilePublisherFixture(t)
	ctx := context.Background()
	marker := filepath.Join(t.TempDir(), "executed")
	touch := "touch " + shellQuote(marker)
	hooks := filepath.Join(t.TempDir(), "hooks")
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"pre-push", "reference-transaction"} {
		//nolint:gosec // The hostile hooks must be executable to prove they never run.
		if err := os.WriteFile(filepath.Join(hooks, hook), []byte("#!/bin/sh\n"+touch+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// An alternate object store makes Git consult core.alternateRefsCommand
	// during fetch negotiation.
	alternates := filepath.Join(isolatedGit(t, f.checkout, "rev-parse", "--path-format=absolute", "--git-path", "objects"), "info", "alternates")
	if err := os.WriteFile(alternates, []byte(filepath.Join(f.decoy, "objects")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, kv := range [][2]string{
		{"protocol.allow", "always"},
		{"url." + f.decoy + ".insteadOf", f.bare},
		{"url." + f.decoy + ".pushInsteadOf", f.bare},
		{"core.alternateRefsCommand", touch},
		{"core.fsmonitor", touch},
		{"core.sshCommand", touch},
		{"core.hooksPath", hooks},
	} {
		gitForReviewTest(t, f.checkout, "config", kv[0], kv[1])
	}

	if remote, err := f.service.fetchRemote(ctx, publisherTestBranch); err != nil || remote != f.parent {
		t.Fatalf("fetchRemote() = %q, %v; want configured origin head %s", remote, err, f.parent)
	}
	if err := f.service.pushVerifiedCommit(ctx, publisherTestBranch, f.commit, f.parent); err != nil {
		t.Fatalf("pushVerifiedCommit() error = %v", err)
	}
	assertNotExecuted(t, marker)
	if got := isolatedGit(t, f.bare, "rev-parse", publisherTestBranch); got != f.commit {
		t.Fatalf("configured origin head = %s, want pushed commit %s", got, f.commit)
	}
	if got := isolatedGit(t, f.decoy, "rev-parse", publisherTestBranch); got != f.parent {
		t.Fatalf("checkout insteadOf redirected the push to the decoy remote (%s)", got)
	}
	if got := isolatedGit(t, f.checkout, "rev-parse", gitPublisherSyncRef(publisherTestBranch)); got != f.parent {
		t.Fatalf("checkout sync ref = %s, want %s", got, f.parent)
	}
}

func TestGitPublisherRejectsCheckoutTransportRewrite(t *testing.T) {
	f := newHostilePublisherFixture(t)
	ctx := context.Background()
	marker := filepath.Join(t.TempDir(), "executed")
	ext := "ext::sh -c touch% " + marker
	for _, kv := range [][2]string{
		{"protocol.allow", "always"},
		{"protocol.ext.allow", "always"},
		{"url." + ext + ".insteadOf", f.bare},
		{"url." + ext + ".pushInsteadOf", f.bare},
	} {
		gitForReviewTest(t, f.checkout, "config", kv[0], kv[1])
	}
	if remote, err := f.service.remoteHead(ctx); err != nil || remote != f.parent {
		t.Fatalf("remoteHead() = %q, %v; want %s", remote, err, f.parent)
	}
	if remote, err := f.service.fetchRemote(ctx, publisherTestBranch); err != nil || remote != f.parent {
		t.Fatalf("fetchRemote() = %q, %v; want %s", remote, err, f.parent)
	}
	if err := f.service.pushVerifiedCommit(ctx, publisherTestBranch, f.commit, f.parent); err != nil {
		t.Fatalf("pushVerifiedCommit() error = %v", err)
	}
	assertNotExecuted(t, marker)
}

// smuggledCandidateForTest builds a commit the publisher must refuse: from the
// fixture's parent it changes the reviewed post and also adds evil.md. It
// returns that commit and the blob of the reviewed post.
func smuggledCandidateForTest(t *testing.T, f hostilePublisherFixture, parent string) (commit, blob string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.checkout, "evil.md"), []byte("# Not reviewed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitForReviewTest(t, f.checkout, "add", "evil.md")
	tree := isolatedGit(t, f.checkout, "write-tree")
	gitForReviewTest(t, f.checkout, "rm", "-q", "--cached", "evil.md")
	commit = isolatedGit(t, f.checkout, "commit-tree", tree, "-p", parent, "-m", "smuggle evil.md")
	return commit, isolatedGit(t, f.checkout, "rev-parse", f.commit+":posts/one.md")
}

func assertOriginUnchanged(t *testing.T, f hostilePublisherFixture) {
	t.Helper()
	if got := isolatedGit(t, f.bare, "rev-parse", publisherTestBranch); got != f.parent {
		t.Fatalf("origin head = %s, want unchanged %s", got, f.parent)
	}
}

func TestGitPublisherPushesValidCandidate(t *testing.T) {
	f := newHostilePublisherFixture(t)
	request := gitPublisherCandidateRequest{
		Branch: publisherTestBranch,
		Commit: f.commit,
		Path:   "posts/one.md",
		Blob:   isolatedGit(t, f.checkout, "rev-parse", f.commit+":posts/one.md"),
	}
	if err := f.service.pushCandidate(context.Background(), request); err != nil {
		t.Fatalf("pushCandidate() error = %v", err)
	}
	if got := isolatedGit(t, f.bare, "rev-parse", publisherTestBranch); got != f.commit {
		t.Fatalf("origin head = %s, want %s", got, f.commit)
	}
}

func TestGitPublisherCandidateIgnoresCheckoutReplacementRefs(t *testing.T) {
	f := newHostilePublisherFixture(t)
	smuggled, blob := smuggledCandidateForTest(t, f, f.parent)
	// The editor can write refs/replace in the checkout. If verification honored
	// it, the publisher would inspect the valid commit and push the smuggled one.
	gitForReviewTest(t, f.checkout, "replace", smuggled, f.commit)
	request := gitPublisherCandidateRequest{Branch: publisherTestBranch, Commit: smuggled, Path: "posts/one.md", Blob: blob}
	if err := f.service.pushCandidate(context.Background(), request); err == nil {
		t.Fatal("candidate passed verification through a checkout replacement ref")
	}
	assertOriginUnchanged(t, f)
}

func TestGitPublisherCandidateIgnoresCheckoutGrafts(t *testing.T) {
	f := newHostilePublisherFixture(t)
	// The smuggled commit's real parent adds evil.md; a graft hides that parent
	// so the candidate looks like a one-post change on top of origin.
	hidden, _ := smuggledCandidateForTest(t, f, f.parent)
	tree := isolatedGit(t, f.checkout, "rev-parse", f.commit+"^{tree}")
	candidate := isolatedGit(t, f.checkout, "commit-tree", tree, "-p", hidden, "-m", "publish over a hidden parent")
	grafts := isolatedGit(t, f.checkout, "rev-parse", "--path-format=absolute", "--git-path", "info/grafts")
	if err := os.MkdirAll(filepath.Dir(grafts), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(grafts, []byte(candidate+" "+f.parent+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Silence Git's deprecation hint, as a hostile editor would, so the hint
	// cannot reject the candidate by accident.
	gitForReviewTest(t, f.checkout, "config", "advice.graftFileDeprecated", "false")
	request := gitPublisherCandidateRequest{Branch: publisherTestBranch, Commit: candidate, Path: "posts/one.md",
		Blob: isolatedGit(t, f.checkout, "rev-parse", f.commit+":posts/one.md")}
	if err := f.service.pushCandidate(context.Background(), request); err == nil {
		t.Fatal("candidate passed verification through a checkout graft")
	}
	assertOriginUnchanged(t, f)
}

func TestGitPublisherFetchesAndPushesFromShallowCheckout(t *testing.T) {
	f := newHostilePublisherFixture(t)
	ctx := context.Background()
	// Hosted checkouts are depth-limited clones. Give origin history below the
	// shallow boundary, then advance it after cloning.
	upstream := filepath.Join(t.TempDir(), "upstream")
	// Name the branch: CI Git may default a bare HEAD to a missing master.
	branch := strings.TrimPrefix(publisherTestBranch, "refs/heads/")
	gitForReviewTest(t, f.checkout, "clone", "-q", "--branch", branch, f.bare, upstream)
	gitForReviewTest(t, upstream, "config", "user.name", "Markata Review")
	gitForReviewTest(t, upstream, "config", "user.email", "markata-review@example.com")
	gitForReviewTest(t, upstream, "commit", "-q", "--allow-empty", "-m", "second")
	gitForReviewTest(t, upstream, "push", "-q", "origin", "HEAD:"+publisherTestBranch)
	shallow := filepath.Join(t.TempDir(), "shallow")
	// --depth needs a URL; a Windows drive path needs a leading slash in one.
	bareURL := filepath.ToSlash(f.bare)
	if !strings.HasPrefix(bareURL, "/") {
		bareURL = "/" + bareURL
	}
	gitForReviewTest(t, upstream, "clone", "-q", "--depth=1", "--branch", branch, "file://"+bareURL, shallow)
	gitForReviewTest(t, shallow, "remote", "set-url", "origin", publisherTestOrigin)
	// CI runners have no global identity to fall back on for commit-tree.
	gitForReviewTest(t, shallow, "config", "user.name", "Markata Review")
	gitForReviewTest(t, shallow, "config", "user.email", "markata-review@example.com")
	gitForReviewTest(t, upstream, "commit", "-q", "--allow-empty", "-m", "third")
	gitForReviewTest(t, upstream, "push", "-q", "origin", "HEAD:"+publisherTestBranch)
	advanced := isolatedGit(t, upstream, "rev-parse", "HEAD")

	service := *f.service
	service.root = shallow
	remote, err := service.fetchRemote(ctx, publisherTestBranch)
	if err != nil || remote != advanced {
		t.Fatalf("fetchRemote() from shallow checkout = %q, %v; want %s", remote, err, advanced)
	}
	tree := isolatedGit(t, shallow, "rev-parse", remote+"^{tree}")
	commit := isolatedGit(t, shallow, "commit-tree", tree, "-p", remote, "-m", "publish from shallow checkout")
	if err := service.pushVerifiedCommit(ctx, publisherTestBranch, commit, remote); err != nil {
		t.Fatalf("pushVerifiedCommit() from shallow checkout error = %v", err)
	}
	if got := isolatedGit(t, f.bare, "rev-parse", publisherTestBranch); got != commit {
		t.Fatalf("origin head = %s, want %s", got, commit)
	}
}
