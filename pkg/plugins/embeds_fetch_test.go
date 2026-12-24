package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

const testOGPage = `<html><head><title>Page</title><meta property="og:title" content="Fetched Title"></head></html>`

// newOGEmbedsPlugin returns an embeds plugin that resolves external embeds
// through Open Graph only, with its cache in a test directory.
func newOGEmbedsPlugin(t *testing.T, cacheDir string) *EmbedsPlugin {
	t.Helper()
	return newTestEmbedsPlugin(t, cacheDir, func(config *models.EmbedsConfig) {
		config.OEmbedEnabled = false
	})
}

// newTestEmbedsPlugin applies config changes through SetConfig so the
// oEmbed resolver sees the same settings. providers.json is disabled unless
// a test sets it, so tests never reach the real network.
func newTestEmbedsPlugin(t *testing.T, cacheDir string, change func(*models.EmbedsConfig)) *EmbedsPlugin {
	t.Helper()
	config := models.NewEmbedsConfig()
	config.CacheDir = cacheDir
	config.OEmbedProvidersURL = ""
	config.AllowPrivateHosts = true // tests serve from httptest on 127.0.0.1
	if change != nil {
		change(&config)
	}
	p := NewEmbedsPlugin()
	p.SetConfig(config)
	p.retry = fastRetryPolicy
	p.oembed.retry = fastRetryPolicy
	return p
}

func runEmbedsTransform(t *testing.T, p *EmbedsPlugin, posts ...*models.Post) {
	t.Helper()
	m := lifecycle.NewManager()
	m.SetPosts(posts)
	if err := p.Transform(m); err != nil {
		t.Fatalf("Transform failed: %v", err)
	}
}

// allowPrivateHostsForTest sets the allow_private_hosts flag so the plugin
// can reach httptest servers on 127.0.0.1.
func allowPrivateHostsForTest(p *EmbedsPlugin) {
	config := p.config
	config.AllowPrivateHosts = true
	p.SetConfig(config)
}

// failingTransport records requests and fails each one.
type failingTransport struct{ requests atomic.Int32 }

func (f *failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.requests.Add(1)
	return nil, errors.New("network disabled in test")
}

func TestEmbedsPlugin_PositiveCacheAvoidsRefetch(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, testOGPage)
	}))
	defer server.Close()

	cacheDir := t.TempDir()
	for build := 0; build < 2; build++ {
		post := &models.Post{Path: "a.md", Content: "![embed](" + server.URL + "/a)"}
		runEmbedsTransform(t, newOGEmbedsPlugin(t, cacheDir), post)
		if !strings.Contains(post.Content, "Fetched Title") {
			t.Fatalf("build %d: missing fetched title in %s", build, post.Content)
		}
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1 (second build must use the cache)", got)
	}
}

func TestEmbedsPlugin_NegativeCacheSkipsDeadURL(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "gone", http.StatusInternalServerError)
	}))
	defer server.Close()

	cacheDir := t.TempDir()
	deadURL := server.URL + "/dead"
	for build := 0; build < 2; build++ {
		post := &models.Post{Path: "a.md", Content: "![embed](" + deadURL + ")"}
		runEmbedsTransform(t, newOGEmbedsPlugin(t, cacheDir), post)
		if !strings.Contains(post.Content, "External Link") {
			t.Fatalf("build %d: expected fallback title in %s", build, post.Content)
		}
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1 (failure must be negatively cached)", got)
	}

	// Once the negative TTL has passed, the URL is tried again.
	p := newOGEmbedsPlugin(t, cacheDir)
	ageCacheEntry(t, p.getCacheFilePath(deadURL, "og"), time.Duration(p.negativeCacheTTL()+1)*time.Second)
	runEmbedsTransform(t, p, &models.Post{Path: "a.md", Content: "![embed](" + deadURL + ")"})
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2 after the negative TTL expired", got)
	}
}

func TestEmbedsPlugin_StaleCacheUsedWhenRefreshFails(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "offline", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	cacheDir := t.TempDir()
	rawURL := server.URL + "/stale"
	p := newOGEmbedsPlugin(t, cacheDir)
	p.cacheMetadata(rawURL, "og", &OGMetadata{Title: "Stale Title", Source: "og"})
	ageCacheEntry(t, p.getCacheFilePath(rawURL, "og"), time.Duration(p.config.CacheTTL+60)*time.Second)

	post := &models.Post{Path: "a.md", Content: "![embed](" + rawURL + ")"}
	runEmbedsTransform(t, p, post)
	if !strings.Contains(post.Content, "Stale Title") {
		t.Fatalf("expected stale cached title when refresh fails, got %s", post.Content)
	}
	if got := int(requests.Load()); got != fastRetryPolicy.Attempts {
		t.Fatalf("requests = %d, want %d (refresh with retries)", got, fastRetryPolicy.Attempts)
	}

	// The failed refresh is remembered: the next build serves the stale
	// entry without another request.
	again := &models.Post{Path: "a.md", Content: "![embed](" + rawURL + ")"}
	runEmbedsTransform(t, newOGEmbedsPlugin(t, cacheDir), again)
	if !strings.Contains(again.Content, "Stale Title") {
		t.Fatalf("expected stale title on the next build, got %s", again.Content)
	}
	if got := int(requests.Load()); got != fastRetryPolicy.Attempts {
		t.Fatalf("requests = %d after second build, want %d (failed refresh cached)", got, fastRetryPolicy.Attempts)
	}
}

func TestEmbedsPlugin_PrefetchBoundsConcurrencyAndDeduplicates(t *testing.T) {
	tracker := newConcurrencyTracker()
	var mu sync.Mutex
	hits := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		tracker.enter("server")
		time.Sleep(10 * time.Millisecond)
		tracker.leave("server")
		fmt.Fprint(w, testOGPage)
	}))
	defer server.Close()

	p := newTestEmbedsPlugin(t, t.TempDir(), func(config *models.EmbedsConfig) {
		config.OEmbedEnabled = false
		config.FetchConcurrency = 16
		config.FetchPerHost = 3
	})

	var posts []*models.Post
	for i := 0; i < 12; i++ {
		// Every URL appears in two posts; each must be fetched once.
		content := fmt.Sprintf("![embed](%s/p%d)\n\n[!embed](%s/p%d)", server.URL, i, server.URL, (i+1)%12)
		posts = append(posts, &models.Post{Path: fmt.Sprintf("p%d.md", i), Content: content})
	}
	runEmbedsTransform(t, p, posts...)

	overall, _ := tracker.peaks()
	if overall > 3 {
		t.Errorf("peak concurrent requests to one host = %d, want <= 3", overall)
	}
	if len(hits) != 12 {
		t.Errorf("fetched %d distinct URLs, want 12", len(hits))
	}
	for path, count := range hits {
		if count != 1 {
			t.Errorf("%s fetched %d times, want 1", path, count)
		}
	}
	for _, post := range posts {
		if strings.Count(post.Content, "Fetched Title") != 2 {
			t.Errorf("%s: expected two resolved cards, got %s", post.Path, post.Content)
		}
	}
}

func TestEmbedsPlugin_SkipsEmbedSyntaxInsideCode(t *testing.T) {
	transport := &failingTransport{}
	p := newTestEmbedsPlugin(t, t.TempDir(), nil)
	p.SetMetadataHTTPClient(&http.Client{Transport: transport})

	content := strings.Join([]string{
		"Inline: `![[https://real.dev/inline]]` and `![embed](https://real.dev/inline2)`.",
		"",
		"Double: `` ![[https://real.dev/double]] ``",
		"",
		"```markdown",
		"Use `code` then ![[https://real.dev/fenced]] and [!embed](https://real.dev/fenced2)",
		"```",
		"",
		"~~~",
		"![embed](https://real.dev/tilde)",
		"~~~",
	}, "\n")
	post := &models.Post{Path: "a.md", Content: content}
	runEmbedsTransform(t, p, post)

	if post.Content != content {
		t.Fatalf("embed syntax inside code was transformed:\n%s", post.Content)
	}
	if got := transport.requests.Load(); got != 0 {
		t.Fatalf("requests = %d, want 0 for embeds inside code", got)
	}
	if urls := collectExternalEmbedURLs([]*models.Post{{Content: content}}); len(urls) != 0 {
		t.Fatalf("collectExternalEmbedURLs found %q inside code", urls)
	}
	if HasExternalEmbedCandidate(&models.Post{Content: content}) {
		t.Fatal("HasExternalEmbedCandidate reported an embed inside code")
	}
}

func TestEmbedsPlugin_PlaceholderHostsMakeNoRequest(t *testing.T) {
	transport := &failingTransport{}
	cacheDir := t.TempDir()
	p := newTestEmbedsPlugin(t, cacheDir, func(config *models.EmbedsConfig) {
		config.OEmbedAutoDiscover = true
	})
	p.SetMetadataHTTPClient(&http.Client{Transport: transport})

	post := &models.Post{Path: "a.md", Content: "![[https://url/]]\n\n![embed](https://example.com/post)\n\n[!embed](https://site.invalid/x)"}
	runEmbedsTransform(t, p, post)

	if got := transport.requests.Load(); got != 0 {
		t.Fatalf("requests = %d, want 0 for placeholder hosts", got)
	}
	if strings.Count(post.Content, "External Link") != 3 {
		t.Fatalf("expected three fallback cards, got %s", post.Content)
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("placeholder hosts must not write cache entries, found %d", len(entries))
	}
}

func TestOEmbedResolver_ProvidersJSONCachedOnDisk(t *testing.T) {
	var requests atomic.Int32
	providers := `[{"provider_name":"Vids","provider_url":"https://vids.dev","endpoints":[{"schemes":["https://vids.dev/*"],"url":"https://vids.dev/oembed","formats":["json"]}]}]`
	failing := atomic.Bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		if failing.Load() {
			http.Error(w, "down", http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, providers)
	}))
	defer server.Close()

	config := models.NewEmbedsConfig()
	config.CacheDir = t.TempDir()
	config.OEmbedProvidersURL = server.URL + "/providers.json"
	newResolver := func() *oembedResolver {
		r := newOEmbedResolverWithProviders(config, server.Client(), nil)
		r.retry = fastRetryPolicy
		return r
	}

	// Concurrent first use downloads the list once.
	first := newResolver()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := first.fetchProvidersJSON(); err != nil {
				t.Errorf("fetchProvidersJSON: %v", err)
			}
		}()
	}
	wg.Wait()
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
	if first.matchJSONProvider("https://vids.dev/watch/1") == nil {
		t.Fatal("wildcard scheme did not match")
	}

	// A new build reads the fresh copy from disk.
	if err := newResolver().fetchProvidersJSON(); err != nil {
		t.Fatalf("fetchProvidersJSON from cache: %v", err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1 (fresh disk cache)", got)
	}

	// After the TTL, a failed refresh falls back to the stale copy and is
	// not retried on every resolve.
	cachePath := first.providersCachePath()
	var cached cachedProvidersFile
	data, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cached); err != nil {
		t.Fatal(err)
	}
	cached.FetchedAt = time.Now().Add(-8 * 24 * time.Hour).Unix()
	data, err = json.Marshal(cached)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cachePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	failing.Store(true)
	offline := newResolver()
	for i := 0; i < 3; i++ {
		if err := offline.fetchProvidersJSON(); err != nil {
			t.Fatalf("fetchProvidersJSON offline: %v", err)
		}
	}
	if offline.matchJSONProvider("https://vids.dev/watch/1") == nil {
		t.Fatal("stale providers were not used offline")
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2 (one failed refresh)", got)
	}
}

func TestEmbedsCacheSignatureIgnoresFetchKnobs(t *testing.T) {
	base := models.NewEmbedsConfig()
	tuned := base
	tuned.FetchConcurrency = 2
	tuned.FetchPerHost = 1
	tuned.NegativeCacheTTL = 60
	tuned.ProvidersCacheTTL = 60
	if embedsCacheSignature(base, nil) != embedsCacheSignature(tuned, nil) {
		t.Fatal("fetch scheduling knobs must not invalidate transformed content")
	}
}

// ageCacheEntry moves a metadata cache entry's fetched_at to age ago and
// shifts its retry_at by the same amount.
func ageCacheEntry(t *testing.T, path string, age time.Duration) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read cache entry: %v", err)
	}
	var metadata OGMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		t.Fatalf("parse cache entry: %v", err)
	}
	newFetchedAt := time.Now().Add(-age).Unix()
	if metadata.RetryAt != 0 {
		metadata.RetryAt -= metadata.FetchedAt - newFetchedAt
	}
	metadata.FetchedAt = newFetchedAt
	data, err = json.Marshal(metadata)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
