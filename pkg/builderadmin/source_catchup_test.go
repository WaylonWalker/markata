package builderadmin

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/diagnostics"
)

func TestPublishedSourceBehindCheckout(t *testing.T) {
	source, head := initCatchUpSourceRepo(t)
	site := t.TempDir()
	svc, err := New(Config{
		SourceDir:             source,
		SiteDir:               site,
		SyncSourceBeforeBuild: true,
		Webhook:               WebhookConfig{Enabled: true, Branch: "main", Secret: "test-secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.leaderLock.Close() })

	if !svc.publishedSourceBehindCheckout() {
		t.Fatal("missing live release should require a catch-up build")
	}

	writeLiveSourceArtifact(t, site, head)
	if svc.publishedSourceBehindCheckout() {
		t.Fatal("matching live source should not require a catch-up build")
	}

	writeLiveSourceArtifact(t, site, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if !svc.publishedSourceBehindCheckout() {
		t.Fatal("stale live source should require a catch-up build")
	}
}

func TestWebhookSkipRequiresLiveReleaseToMatchCheckout(t *testing.T) {
	source, head := initCatchUpSourceRepo(t)
	site := t.TempDir()
	svc, err := New(Config{
		SourceDir:             source,
		SiteDir:               site,
		HistoryDir:            filepath.Join(site, ".builder-admin"),
		SyncSourceBeforeBuild: true,
		Webhook:               WebhookConfig{Enabled: true, Branch: "main", Secret: "test-secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.leaderLock.Close() })

	writeLiveSourceArtifact(t, site, head)
	svc.process(context.Background(), queueRequest{QueuedOperation: QueuedOperation{
		ID: "webhook-current", Kind: "build", TriggerType: "webhook", SyncSource: true, EnqueuedAt: time.Now().UTC(),
	}})
	if builds := svc.snapshotState().Builds; len(builds) != 0 {
		t.Fatalf("unchanged matching webhook recorded a build: %+v", builds)
	}

	writeLiveSourceArtifact(t, site, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	svc.process(context.Background(), queueRequest{QueuedOperation: QueuedOperation{
		ID: "webhook-stale-live", Kind: "build", TriggerType: "webhook", SyncSource: true, EnqueuedAt: time.Now().UTC(),
	}})
	builds := svc.snapshotState().Builds
	if len(builds) != 1 {
		t.Fatalf("stale live release was not rebuilt: %+v", builds)
	}
}

func TestSourceCatchUpDoesNotRetryFailedRevision(t *testing.T) {
	source, head := initCatchUpSourceRepo(t)
	site := t.TempDir()
	svc, err := New(Config{
		SourceDir:             source,
		SiteDir:               site,
		HistoryDir:            filepath.Join(site, ".builder-admin"),
		SyncSourceBeforeBuild: true,
		Webhook:               WebhookConfig{Enabled: true, Branch: "main", Secret: "test-secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.leaderLock.Close() })

	writeLiveSourceArtifact(t, site, "cccccccccccccccccccccccccccccccccccccccc")
	svc.finishBuild(BuildRecord{ID: "failed-head", Kind: "build", Status: "failed", TriggerType: sourceCatchUpTrigger, SourceCommit: head})
	// A later pull failure has no revision and must not hide the failed build.
	svc.finishBuild(BuildRecord{ID: "pull-failed", Kind: "build", Status: "failed", TriggerType: sourceCatchUpTrigger})
	catchUp := func(id string) {
		svc.process(context.Background(), queueRequest{QueuedOperation: QueuedOperation{
			ID: id, Kind: "build", TriggerType: sourceCatchUpTrigger, SyncSource: true, EnqueuedAt: time.Now().UTC(),
		}})
	}

	catchUp("catch-up-same-revision")
	if builds := svc.snapshotState().Builds; len(builds) != 2 {
		t.Fatalf("catch-up retried a failed revision: %+v", builds)
	}

	if err := os.WriteFile(filepath.Join(source, "post.md"), []byte("fixed"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitAt(t, source, "commit", "-am", "fix")
	catchUp("catch-up-new-revision")
	builds := svc.snapshotState().Builds
	if len(builds) != 3 || builds[0].ID != "catch-up-new-revision" {
		t.Fatalf("catch-up did not build a new revision: %+v", builds)
	}
}

func TestSourceCatchUpKeepsRollbackUntilHeadMoves(t *testing.T) {
	source, _ := initCatchUpSourceRepo(t)
	site := t.TempDir()
	svc, err := New(Config{
		SourceDir:             source,
		SiteDir:               site,
		HistoryDir:            filepath.Join(site, ".builder-admin"),
		SyncSourceBeforeBuild: true,
		Webhook:               WebhookConfig{Enabled: true, Branch: "main", Secret: "test-secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.leaderLock.Close() })
	run := func(id, kind, trigger string) {
		req := QueuedOperation{ID: id, Kind: kind, TriggerType: trigger, SyncSource: kind == "build", EnqueuedAt: time.Now().UTC()}
		if kind == "rollback" {
			req.ReleaseID = "live"
		}
		svc.process(context.Background(), queueRequest{QueuedOperation: req})
	}

	writeLiveSourceArtifact(t, site, "dddddddddddddddddddddddddddddddddddddddd")
	if err := os.WriteFile(filepath.Join(site, "releases", "live", "index.html"), []byte("<h1>old</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("rollback", "rollback", "manual")
	if builds := svc.snapshotState().Builds; len(builds) != 1 || builds[0].Status != "success" {
		t.Fatalf("rollback did not succeed: %+v", builds)
	}

	run("catch-up-after-rollback", "build", sourceCatchUpTrigger)
	if builds := svc.snapshotState().Builds; len(builds) != 1 {
		t.Fatalf("catch-up replaced a rollback at the same HEAD: %+v", builds)
	}

	run("webhook-after-rollback", "build", "webhook")
	if builds := svc.snapshotState().Builds; len(builds) != 2 || builds[0].ID != "webhook-after-rollback" {
		t.Fatalf("webhook after rollback did not build: %+v", builds)
	}

	run("rollback-again", "rollback", "manual")
	if err := os.WriteFile(filepath.Join(source, "post.md"), []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitAt(t, source, "commit", "-am", "newer")
	run("catch-up-new-head", "build", sourceCatchUpTrigger)
	if builds := svc.snapshotState().Builds; len(builds) != 4 || builds[0].ID != "catch-up-new-head" {
		t.Fatalf("catch-up did not build a revision committed after rollback: %+v", builds)
	}
}

func TestSourceCatchUpDoesNotRetryEarlyBuildFailure(t *testing.T) {
	source, head := initCatchUpSourceRepo(t)
	site := t.TempDir()
	svc, err := New(Config{
		SourceDir:             source,
		SiteDir:               site,
		HistoryDir:            filepath.Join(site, ".builder-admin"),
		SyncSourceBeforeBuild: true,
		Webhook:               WebhookConfig{Enabled: true, Branch: "main", Secret: "test-secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.leaderLock.Close() })
	// A file where the releases directory belongs makes the prepare step fail.
	if err := os.WriteFile(filepath.Join(site, "releases"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	catchUp := func(id string) {
		svc.process(context.Background(), queueRequest{QueuedOperation: QueuedOperation{
			ID: id, Kind: "build", TriggerType: sourceCatchUpTrigger, SyncSource: true, EnqueuedAt: time.Now().UTC(),
		}})
	}

	catchUp("catch-up-prepare-fails")
	builds := svc.snapshotState().Builds
	if len(builds) != 1 || builds[0].Status != "failed" || builds[0].SourceCommit != head {
		t.Fatalf("early failure record = %+v, want failed at %s", builds, head)
	}
	catchUp("catch-up-retry")
	if builds := svc.snapshotState().Builds; len(builds) != 1 {
		t.Fatalf("catch-up retried an early failure at the same HEAD: %+v", builds)
	}
}

func TestStartupSourceCatchUpEnqueuesWhenWebhookSyncEnabled(t *testing.T) {
	svc, err := New(Config{
		SourceDir:             t.TempDir(),
		SiteDir:               t.TempDir(),
		HistoryDir:            t.TempDir(),
		SyncSourceBeforeBuild: true,
		Webhook:               WebhookConfig{Enabled: true, Branch: "main", Secret: "test-secret"},
		SourceCatchUpInterval: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.leaderLock.Close() })
	svc.resumeLeaderSession()
	if got := len(svc.state.Queue); got != 1 {
		t.Fatalf("startup catch-up queue length = %d, want 1: %+v", got, svc.state.Queue)
	}
	if svc.state.Queue[0].TriggerType != "source-catch-up" || !svc.state.Queue[0].SyncSource {
		t.Fatalf("startup catch-up provenance = %+v", svc.state.Queue[0])
	}
}

func TestSourceCatchUpIntervalDefaultsForWebhookSync(t *testing.T) {
	svc, err := New(Config{
		SiteDir:               t.TempDir(),
		SyncSourceBeforeBuild: true,
		Webhook:               WebhookConfig{Enabled: true, Branch: "main", Secret: "test-secret"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.leaderLock.Close() })
	if svc.cfg.SourceCatchUpInterval != defaultSourceCatchUpInterval {
		t.Fatalf("catch-up interval = %s, want %s", svc.cfg.SourceCatchUpInterval, defaultSourceCatchUpInterval)
	}
}

func initCatchUpSourceRepo(t *testing.T) (string, string) {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, "init", "--bare", remote)
	source := filepath.Join(t.TempDir(), "source")
	runGit(t, "clone", remote, source)
	runGitAt(t, source, "config", "user.email", "builder@example.com")
	runGitAt(t, source, "config", "user.name", "Builder")
	runGitAt(t, source, "checkout", "-b", "main")
	if err := os.WriteFile(filepath.Join(source, "post.md"), []byte("initial"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGitAt(t, source, "add", "post.md")
	runGitAt(t, source, "commit", "-m", "initial")
	runGitAt(t, source, "push", "-u", "origin", "main")
	head, err := gitHead(source)
	if err != nil {
		t.Fatal(err)
	}
	return source, head
}

func writeLiveSourceArtifact(t *testing.T, site, sourceCommit string) {
	t.Helper()
	release := filepath.Join(site, "releases", "live")
	artifact, err := diagnostics.MarshalArtifact(diagnostics.ContentLedgerSnapshot{
		Entries: []diagnostics.ContentDisposition{},
	}, diagnostics.ArtifactBuildInfo{
		MarkataVersion: "test",
		MarkataCommit:  "0123456789abcdef0123456789abcdef01234567",
		SourceCommit:   sourceCommit,
		BuiltAt:        time.Unix(1, 0).UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(release, ".markata"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(release, diagnostics.DefaultArtifactPath), artifact, 0o644); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(site, "current")
	_ = os.Remove(current)
	if err := os.Symlink(filepath.Join("releases", "live"), current); err != nil {
		t.Fatal(err)
	}
}
