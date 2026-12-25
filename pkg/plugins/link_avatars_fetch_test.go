package plugins

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/buildcache"
	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

// renderLinkAvatars runs a local-mode Render with a fresh manager, as a
// build with an empty output directory would.
func renderLinkAvatars(t *testing.T, outputDir string, settings map[string]any, posts ...*models.Post) {
	t.Helper()
	m := lifecycle.NewManager()
	m.SetConfig(&lifecycle.Config{
		OutputDir: outputDir,
		Extra: map[string]interface{}{
			"models_config": &models.Config{URL: "https://mysite.test"},
			"link_avatars":  settings,
		},
	})
	m.SetPosts(posts)
	plugin := NewLinkAvatarsPlugin()
	plugin.retry = fastRetryPolicy
	if err := plugin.Configure(m); err != nil {
		t.Fatalf("configure error: %v", err)
	}
	if err := plugin.Render(m); err != nil {
		t.Fatalf("render error: %v", err)
	}
}

// testPNGIcon is the smallest byte sequence http.DetectContentType reports
// as image/png.
const testPNGIcon = "\x89PNG\r\n\x1a\nfake-png"

func localAvatarSettings(serverURL, cacheDir string) map[string]any {
	return map[string]any{
		"enabled":             true,
		"mode":                "local",
		"cache_dir":           cacheDir,
		"allow_private_hosts": true, // httptest serves on 127.0.0.1
		"service":             "custom",
		"template":            serverURL + "/favicon/{host}.png",
	}
}

func avatarPost(hosts ...string) *models.Post {
	var html strings.Builder
	for _, host := range hosts {
		fmt.Fprintf(&html, `<p><a href="https://%s/page">%s</a></p>`, host, host)
	}
	return &models.Post{Path: "post.md", ArticleHTML: html.String()}
}

func TestLinkAvatars_IconCacheSurvivesEmptyOutput(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "image/png")
		fmt.Fprint(w, testPNGIcon)
	}))
	defer server.Close()

	cacheDir := t.TempDir()
	settings := localAvatarSettings(server.URL, cacheDir)
	for build := 0; build < 2; build++ {
		outputDir := t.TempDir() // a cold build starts without output
		post := avatarPost("github.com", "go.dev")
		renderLinkAvatars(t, outputDir, settings, post)
		if strings.Count(post.ArticleHTML, "data-favicon=") != 2 {
			t.Fatalf("build %d: expected two avatars, got %s", build, post.ArticleHTML)
		}
		for _, name := range []string{"github.com.png", "go.dev.png"} {
			if _, err := os.Stat(filepath.Join(outputDir, "assets", "markata", "link-avatars", name)); err != nil {
				t.Fatalf("build %d: icon %s missing from output: %v", build, name, err)
			}
		}
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2 (one per host, reused by the second build)", got)
	}
}

func TestLinkAvatars_NegativeCacheCoversServerErrors(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "broken", http.StatusInternalServerError)
	}))
	defer server.Close()

	cacheDir := t.TempDir()
	settings := localAvatarSettings(server.URL, cacheDir)
	for build := 0; build < 2; build++ {
		post := avatarPost("down.dev", "down.dev")
		renderLinkAvatars(t, t.TempDir(), settings, post)
		if strings.Contains(post.ArticleHTML, "has-avatar") {
			t.Fatalf("build %d: failed icon must not be injected: %s", build, post.ArticleHTML)
		}
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1 (failure remembered across builds)", got)
	}

	// After the negative TTL the icon is requested again.
	missPath := filepath.Join(cacheDir, "down.dev"+linkAvatarMissExt)
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(missPath, old, old); err != nil {
		t.Fatal(err)
	}
	renderLinkAvatars(t, t.TempDir(), settings, avatarPost("down.dev"))
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2 after the negative TTL expired", got)
	}
}

func TestLinkAvatars_StaleIconUsedWhenRefreshFails(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "offline", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	cacheDir := t.TempDir()
	iconPath := filepath.Join(cacheDir, "old.dev.png")
	if err := os.WriteFile(iconPath, []byte(testPNGIcon+"old"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-31 * 24 * time.Hour)
	if err := os.Chtimes(iconPath, old, old); err != nil {
		t.Fatal(err)
	}

	outputDir := t.TempDir()
	post := avatarPost("old.dev")
	renderLinkAvatars(t, outputDir, localAvatarSettings(server.URL, cacheDir), post)
	if !strings.Contains(post.ArticleHTML, "old.dev.png") {
		t.Fatalf("expected stale icon to be used, got %s", post.ArticleHTML)
	}
	data, err := os.ReadFile(filepath.Join(outputDir, "assets", "markata", "link-avatars", "old.dev.png"))
	if err != nil || string(data) != testPNGIcon+"old" {
		t.Fatalf("stale icon not published: %q, %v", data, err)
	}
	if got := int(requests.Load()); got != fastRetryPolicy.Attempts {
		t.Fatalf("requests = %d, want %d (one refresh with retries)", got, fastRetryPolicy.Attempts)
	}

	// The failed refresh is remembered: the next build keeps the old icon
	// without another request.
	next := avatarPost("old.dev")
	renderLinkAvatars(t, t.TempDir(), localAvatarSettings(server.URL, cacheDir), next)
	if !strings.Contains(next.ArticleHTML, "old.dev.png") {
		t.Fatalf("expected stale icon on the next build, got %s", next.ArticleHTML)
	}
	if got := int(requests.Load()); got != fastRetryPolicy.Attempts {
		t.Fatalf("requests = %d after second build, want %d", got, fastRetryPolicy.Attempts)
	}
}

func TestLinkAvatars_PrefetchBoundsServiceConcurrency(t *testing.T) {
	tracker := newConcurrencyTracker()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		tracker.enter("service")
		time.Sleep(10 * time.Millisecond)
		tracker.leave("service")
		w.Header().Set("Content-Type", "image/png")
		fmt.Fprint(w, testPNGIcon)
	}))
	defer server.Close()

	settings := localAvatarSettings(server.URL, t.TempDir())
	settings["fetch_concurrency"] = 16
	settings["fetch_per_host"] = 3

	var posts []*models.Post
	for i := 0; i < 5; i++ {
		var hosts []string
		for j := 0; j < 6; j++ {
			hosts = append(hosts, fmt.Sprintf("site%d.dev", (i*3+j)%15))
		}
		post := avatarPost(hosts...)
		post.Path = fmt.Sprintf("post%d.md", i)
		posts = append(posts, post)
	}
	renderLinkAvatars(t, t.TempDir(), settings, posts...)

	if overall, _ := tracker.peaks(); overall > 3 {
		t.Errorf("peak concurrent icon requests = %d, want <= 3", overall)
	}
	if got := requests.Load(); got != 15 {
		t.Errorf("requests = %d, want 15 (one per unique host)", got)
	}
	for _, post := range posts {
		if strings.Count(post.ArticleHTML, "data-favicon=") != 6 {
			t.Errorf("%s: expected 6 avatars, got %s", post.Path, post.ArticleHTML)
		}
	}
}

func TestLinkAvatars_PublishSkipsUnchangedIcon(t *testing.T) {
	cacheDir := t.TempDir()
	assetsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(cacheDir, "a.dev.png"), []byte(testPNGIcon), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publishIcon(cacheDir, assetsDir, "a.dev.png"); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(assetsDir, "a.dev.png")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(target, old, old); err != nil {
		t.Fatal(err)
	}
	if err := publishIcon(cacheDir, assetsDir, "a.dev.png"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Fatalf("unchanged icon was rewritten: mtime %v, want %v", info.ModTime(), old)
	}
}

func TestLinkAvatars_PrefetchCandidatesMatchRewriteRules(t *testing.T) {
	p := NewLinkAvatarsPlugin()
	p.config.IgnoreClasses = []string{"no-avatar"}
	p.config.IgnoreDomains = []string{"skip.dev"}
	p.siteOrigin = "https://mysite.test"
	html := strings.Join([]string{
		`<p><a href="https://keep.dev/a">text</a></p>`,
		`<p><a href="https://image.dev/a"><img src="x.png"></a></p>`,
		`<p><a class="no-avatar" href="https://plain.dev/a">x</a></p>`,
		`<p><a class="has-avatar" href="https://done.dev/a">x</a></p>`,
		`<pre><code>&lt;a href="https://code.dev/a"&gt;</code></pre>`,
		`<p><a href="https://skip.dev/a">x</a> <a href="https://mysite.test/a">x</a></p>`,
		`<p><a href="http://localhost:8000/">x</a> <a href="/relative">x</a></p>`,
		`<p><a href="https://keep.dev/b">again</a> <a href="https://second.dev/">x</a></p>`,
	}, "")
	got := p.collectAvatarOrigins([]*models.Post{{ArticleHTML: html}})
	want := []string{"https://keep.dev", "https://second.dev"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("collectAvatarOrigins = %q, want %q", got, want)
	}
}

func TestLinkAvatars_DefaultModeIsLocal(t *testing.T) {
	if got := defaultLinkAvatarsConfig().Mode; got != linkAvatarModeLocal {
		t.Fatalf("default mode = %q, want %q", got, linkAvatarModeLocal)
	}
	if !LinkAvatarsRequiresBuildTimeRender(map[string]interface{}{"link_avatars": map[string]any{"enabled": true}}) {
		t.Fatal("enabled link_avatars without a mode must render at build time")
	}
}

// renderWithBuildCache runs Render with a persistent build cache, as a
// warm build would.
func renderWithBuildCache(t *testing.T, outputDir string, cache *buildcache.Cache, settings map[string]any, client *http.Client, posts ...*models.Post) {
	t.Helper()
	m := lifecycle.NewManager()
	m.SetConfig(&lifecycle.Config{
		OutputDir: outputDir,
		Extra: map[string]interface{}{
			"models_config": &models.Config{URL: "https://mysite.test"},
			"link_avatars":  settings,
		},
	})
	m.Cache().Set("build_cache", cache)
	m.SetPosts(posts)
	plugin := NewLinkAvatarsPlugin()
	plugin.retry = fastRetryPolicy
	if client != nil {
		plugin.client = client
	}
	if err := plugin.Configure(m); err != nil {
		t.Fatalf("configure error: %v", err)
	}
	if err := plugin.Render(m); err != nil {
		t.Fatalf("render error: %v", err)
	}
}

func TestLinkAvatars_TransientFailureIsNotCachedAsFinal(t *testing.T) {
	status := atomic.Int32{}
	status.Store(http.StatusServiceUnavailable)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if code := int(status.Load()); code != http.StatusOK {
			w.WriteHeader(code)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		fmt.Fprint(w, testPNGIcon)
	}))
	defer server.Close()

	cache := buildcache.New(t.TempDir())
	settings := localAvatarSettings(server.URL, t.TempDir())
	settings["transient_negative_cache_ttl"] = 1
	article := avatarPost("flaky.dev").ArticleHTML
	articleHash := buildcache.ContentHash(article)

	renderWithBuildCache(t, t.TempDir(), cache, settings, nil, &models.Post{Path: "post.md", ArticleHTML: article})
	if _, ok := cache.GetCachedLinkAvatarsHTML("post.md", articleHash); ok {
		t.Fatal("HTML rendered after a transient icon failure must not be cached as final")
	}

	// Once the failure has expired and the service recovers, the next
	// build resolves the icon and caches the final HTML.
	time.Sleep(1100 * time.Millisecond)
	status.Store(http.StatusOK)
	post := &models.Post{Path: "post.md", ArticleHTML: article}
	renderWithBuildCache(t, t.TempDir(), cache, settings, nil, post)
	if !strings.Contains(post.ArticleHTML, "data-favicon=") {
		t.Fatalf("expected icon after recovery, got %s", post.ArticleHTML)
	}
	if _, ok := cache.GetCachedLinkAvatarsHTML("post.md", articleHash); !ok {
		t.Fatal("HTML with resolved icons must be cached")
	}
}

func TestLinkAvatars_PermanentMissIsCachedAsFinal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.NotFound(w, nil)
	}))
	defer server.Close()

	cache := buildcache.New(t.TempDir())
	article := avatarPost("noicon.dev").ArticleHTML
	renderWithBuildCache(t, t.TempDir(), cache, localAvatarSettings(server.URL, t.TempDir()), nil, &models.Post{Path: "post.md", ArticleHTML: article})
	if _, ok := cache.GetCachedLinkAvatarsHTML("post.md", buildcache.ContentHash(article)); !ok {
		t.Fatal("a 404 means the service has no icon; the HTML is final and must be cached")
	}
}

func TestLinkAvatars_RestoresIconsWhenOutputDeleted(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "image/png")
		fmt.Fprint(w, testPNGIcon)
	}))
	defer server.Close()

	cache := buildcache.New(t.TempDir())
	settings := localAvatarSettings(server.URL, t.TempDir())
	article := avatarPost("github.com", "go.dev").ArticleHTML

	renderWithBuildCache(t, t.TempDir(), cache, settings, nil, &models.Post{Path: "post.md", ArticleHTML: article})

	// Same build cache and icon cache, but output/ was deleted.
	outputDir := t.TempDir()
	post := &models.Post{Path: "post.md", ArticleHTML: article}
	renderWithBuildCache(t, outputDir, cache, settings, nil, post)
	if strings.Count(post.ArticleHTML, "data-favicon=") != 2 {
		t.Fatalf("expected cached HTML with two icons, got %s", post.ArticleHTML)
	}
	for _, name := range []string{"github.com.png", "go.dev.png"} {
		if _, err := os.Stat(filepath.Join(outputDir, "assets", "markata", "link-avatars", name)); err != nil {
			t.Fatalf("icon %s not restored to the new output: %v", name, err)
		}
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2 (restore must not download again)", got)
	}

	// With the icon cache gone too, the post is rendered again instead of
	// restoring HTML that points at missing files.
	settings["cache_dir"] = t.TempDir()
	outputDir = t.TempDir()
	post = &models.Post{Path: "post.md", ArticleHTML: article}
	renderWithBuildCache(t, outputDir, cache, settings, nil, post)
	if _, err := os.Stat(filepath.Join(outputDir, "assets", "markata", "link-avatars", "go.dev.png")); err != nil {
		t.Fatalf("icon not re-downloaded when both caches were lost: %v", err)
	}
	if got := requests.Load(); got != 4 {
		t.Fatalf("requests = %d, want 4", got)
	}
}

func TestLinkAvatars_OfflineBuildFinishesQuickly(t *testing.T) {
	var dials atomic.Int32
	offline := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext: func(context.Context, string, string) (net.Conn, error) {
				dials.Add(1)
				return nil, errors.New("network is unreachable")
			},
		},
	}

	var hosts []string
	for i := 0; i < 200; i++ {
		hosts = append(hosts, fmt.Sprintf("site%d.dev", i))
	}
	cache := buildcache.New(t.TempDir())
	cacheDir := t.TempDir()
	settings := map[string]any{"enabled": true, "cache_dir": cacheDir} // default mode and service
	post := avatarPost(hosts...)
	article := post.ArticleHTML

	started := time.Now()
	renderWithBuildCache(t, t.TempDir(), cache, settings, offline, post)
	elapsed := time.Since(started)

	if elapsed > 3*time.Second {
		t.Fatalf("offline render took %s, want under 3s", elapsed)
	}
	// The circuit opens after a few failures; in-flight requests may add
	// up to fetch_per_host more.
	if got := int(dials.Load()); got > linkAvatarCircuitThreshold+defaultLinkAvatarsFetchPerHost {
		t.Fatalf("dial attempts = %d, want <= %d", got, linkAvatarCircuitThreshold+defaultLinkAvatarsFetchPerHost)
	}
	if strings.Contains(post.ArticleHTML, "data-favicon=") {
		t.Fatalf("no icon can be resolved offline: %s", post.ArticleHTML)
	}
	if _, ok := cache.GetCachedLinkAvatarsHTML("post.md", buildcache.ContentHash(article)); ok {
		t.Fatal("offline HTML must not be cached as final")
	}
	markers, err := filepath.Glob(filepath.Join(cacheDir, "*"+linkAvatarMissExt))
	if err != nil {
		t.Fatal(err)
	}
	if len(markers) > int(dials.Load()) {
		t.Fatalf("%d failure markers for %d attempted downloads; skipped hosts must not be marked", len(markers), dials.Load())
	}
}
