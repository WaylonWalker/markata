package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/buildcache"
	"github.com/WaylonWalker/markata/pkg/models"
)

func TestRemoteDialGuard_RejectsNonPublicAddresses(t *testing.T) {
	guard := &remoteDialGuard{}
	for _, address := range []string{
		"127.0.0.1:80", "10.1.2.3:443", "172.16.0.1:80", "192.168.1.1:80",
		"169.254.169.254:80", "0.0.0.0:80", "[::1]:443", "[::]:80", "[fd00::1]:80", "[fe80::1]:80",
	} {
		if err := guard.control("tcp", address, nil); !errors.Is(err, errPrivateAddress) {
			t.Errorf("control(%s) = %v, want errPrivateAddress", address, err)
		}
	}
	for _, address := range []string{"93.184.216.34:443", "[2606:4700::1111]:443"} {
		if err := guard.control("tcp", address, nil); err != nil {
			t.Errorf("control(%s) = %v, want nil", address, err)
		}
	}
	guard.SetAllowPrivate(true)
	if err := guard.control("tcp", "127.0.0.1:80", nil); err != nil {
		t.Errorf("allow_private_hosts must permit loopback, got %v", err)
	}
}

func TestEmbedsPlugin_PrivateAddressBlockedByDefault(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, testOGPage)
	}))
	defer server.Close()

	blocked := NewEmbedsPlugin()
	config := models.NewEmbedsConfig()
	config.CacheDir = t.TempDir()
	config.OEmbedEnabled = false
	blocked.SetConfig(config)
	post := &models.Post{Path: "a.md", Content: "![embed](" + server.URL + "/page)"}
	runEmbedsTransform(t, blocked, post)
	if got := requests.Load(); got != 0 {
		t.Fatalf("requests = %d, want 0: 127.0.0.1 must be refused by default", got)
	}
	if !strings.Contains(post.Content, "External Link") {
		t.Fatalf("expected fallback card, got %s", post.Content)
	}

	allowed := newOGEmbedsPlugin(t, t.TempDir()) // sets allow_private_hosts
	post = &models.Post{Path: "a.md", Content: "![embed](" + server.URL + "/page)"}
	runEmbedsTransform(t, allowed, post)
	if got := requests.Load(); got != 1 || !strings.Contains(post.Content, "Fetched Title") {
		t.Fatalf("with allow_private_hosts: requests = %d, content %s", got, post.Content)
	}
}

func TestLinkAvatars_PrivateAddressBlockedByDefault(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, testPNGIcon)
	}))
	defer server.Close()

	settings := localAvatarSettings(server.URL, t.TempDir())
	delete(settings, "allow_private_hosts")
	post := avatarPost("github.com")
	renderLinkAvatars(t, t.TempDir(), settings, post)
	if got := requests.Load(); got != 0 {
		t.Fatalf("requests = %d, want 0: a custom template must not reach 127.0.0.1 by default", got)
	}
	if strings.Contains(post.ArticleHTML, "data-favicon=") {
		t.Fatalf("no icon expected, got %s", post.ArticleHTML)
	}
}

func TestEmbedsPlugin_TransientFailuresUseShortRetry(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/gone") {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer server.Close()

	p := newOGEmbedsPlugin(t, t.TempDir())
	runEmbedsTransform(t, p, &models.Post{Path: "a.md", Content: "![embed](" + server.URL + "/gone)\n\n![embed](" + server.URL + "/down)"})

	now := time.Now().Unix()
	for _, tc := range []struct {
		path string
		ttl  int
	}{{"/gone", p.negativeCacheTTL()}, {"/down", p.transientNegativeCacheTTL()}} {
		data, err := os.ReadFile(p.getCacheFilePath(server.URL+tc.path, "og"))
		if err != nil {
			t.Fatal(err)
		}
		var entry OGMetadata
		if err := json.Unmarshal(data, &entry); err != nil {
			t.Fatal(err)
		}
		if !entry.Failed || entry.RetryAt < now+int64(tc.ttl)-5 || entry.RetryAt > now+int64(tc.ttl)+5 {
			t.Errorf("%s: failed=%t retry_at in %ds, want about %ds", tc.path, entry.Failed, entry.RetryAt-now, tc.ttl)
		}
	}
	if p.transientNegativeCacheTTL() >= p.negativeCacheTTL() {
		t.Fatalf("transient TTL %d must be shorter than permanent TTL %d", p.transientNegativeCacheTTL(), p.negativeCacheTTL())
	}
}

func TestLinkAvatars_RejectsNonImageResponses(t *testing.T) {
	tooLarge := testPNGIcon + strings.Repeat("x", linkAvatarMaxIconBytes)
	bodies := map[string]struct {
		contentType string
		body        string
	}{
		"portal.dev": {"image/png", "<!doctype html><html><body>Sign in to Wi-Fi</body></html>"},
		"svg.dev":    {"image/svg+xml", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`},
		"huge.dev":   {"image/png", tooLarge},
		"ico.dev":    {"text/plain", "\x00\x00\x01\x00\x01\x00\x10\x10"},
		"gif.dev":    {"", "GIF89a\x01\x00\x01\x00"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.TrimSuffix(filepath.Base(r.URL.Path), ".png")
		reply := bodies[host]
		if reply.contentType != "" {
			w.Header().Set("Content-Type", reply.contentType)
		}
		fmt.Fprint(w, reply.body)
	}))
	defer server.Close()

	cacheDir := t.TempDir()
	outputDir := t.TempDir()
	post := avatarPost("portal.dev", "svg.dev", "huge.dev", "ico.dev", "gif.dev")
	renderLinkAvatars(t, outputDir, localAvatarSettings(server.URL, cacheDir), post)

	for _, accepted := range []string{"ico.dev.ico", "gif.dev.gif"} {
		if !strings.Contains(post.ArticleHTML, accepted) {
			t.Errorf("expected %s (type sniffed from bytes), got %s", accepted, post.ArticleHTML)
		}
	}
	for _, rejected := range []string{"portal.dev", "svg.dev", "huge.dev"} {
		if strings.Contains(post.ArticleHTML, rejected+".") {
			t.Errorf("%s must not get an icon: %s", rejected, post.ArticleHTML)
		}
		for _, dir := range []string{cacheDir, filepath.Join(outputDir, "assets", "markata", "link-avatars")} {
			matches, err := filepath.Glob(filepath.Join(dir, rejected+".*"))
			if err != nil {
				t.Fatal(err)
			}
			for _, match := range matches {
				if !strings.HasSuffix(match, linkAvatarMissExt) {
					t.Errorf("rejected response stored as %s", match)
				}
			}
		}
	}
}

func TestLinkAvatars_InvalidCachedIconIsReplaced(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		fmt.Fprint(w, testPNGIcon)
	}))
	defer server.Close()

	cacheDir := t.TempDir()
	// An older build cached a captive portal page as an icon.
	if err := os.WriteFile(filepath.Join(cacheDir, "github.com.ico"), []byte("<html>portal</html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	outputDir := t.TempDir()
	post := avatarPost("github.com")
	renderLinkAvatars(t, outputDir, localAvatarSettings(server.URL, cacheDir), post)
	if requests.Load() != 1 || !strings.Contains(post.ArticleHTML, "github.com.png") {
		t.Fatalf("invalid cached icon must be replaced: requests=%d html=%s", requests.Load(), post.ArticleHTML)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "github.com.ico")); !os.IsNotExist(err) {
		t.Fatalf("invalid cached icon must be removed, stat err = %v", err)
	}
}

func TestLinkAvatars_RestoreRejectsUnsupportedIconFiles(t *testing.T) {
	assetsDir := t.TempDir()
	icons := newLinkAvatarIcons(NewLinkAvatarsPlugin(), assetsDir)
	icons.plugin.config.CacheDir = t.TempDir()
	if err := os.WriteFile(filepath.Join(assetsDir, "old.dev.svg"), []byte("<svg/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	cached := `<a href="https://old.dev/" data-favicon="/assets/markata/link-avatars/old.dev.svg">x</a>`
	if icons.restoreReferencedIcons(cached, "/assets/markata/link-avatars") {
		t.Fatal("cached HTML pointing at an SVG icon must be re-rendered, not restored")
	}
}

func TestLinkAvatars_TransientMissRetriedSoonerThanPermanent(t *testing.T) {
	var gone, down atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "gone.dev") {
			gone.Add(1)
			http.NotFound(w, r)
			return
		}
		down.Add(1)
		http.Error(w, "busy", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	settings := localAvatarSettings(server.URL, t.TempDir())
	settings["transient_negative_cache_ttl"] = 1
	renderLinkAvatars(t, t.TempDir(), settings, avatarPost("gone.dev", "down.dev"))
	time.Sleep(1100 * time.Millisecond)
	renderLinkAvatars(t, t.TempDir(), settings, avatarPost("gone.dev", "down.dev"))

	if got := gone.Load(); got != 1 {
		t.Errorf("404 host requests = %d, want 1 (1-day negative TTL)", got)
	}
	if got := int(down.Load()); got != 2*fastRetryPolicy.Attempts {
		t.Errorf("503 host requests = %d, want %d (retried after the 1s transient TTL)", got, 2*fastRetryPolicy.Attempts)
	}
}

func TestLinkAvatars_CircuitCountsRetryableStatuses(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "overloaded", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	var hosts []string
	for i := 0; i < 100; i++ {
		hosts = append(hosts, fmt.Sprintf("site%d.dev", i))
	}
	settings := localAvatarSettings(server.URL, t.TempDir())
	cache := buildcache.New(t.TempDir())
	renderWithBuildCache(t, t.TempDir(), cache, settings, nil, avatarPost(hosts...))

	// Each failed host costs up to Attempts requests; the circuit opens
	// after linkAvatarCircuitThreshold hosts, plus those already in flight.
	limit := (linkAvatarCircuitThreshold + defaultLinkAvatarsFetchPerHost) * fastRetryPolicy.Attempts
	if got := int(requests.Load()); got > limit {
		t.Fatalf("requests = %d, want <= %d: 503 responses must open the circuit", got, limit)
	}
}

func TestLinkAvatars_HostsSharingAFileNameAreFetchedOnce(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		time.Sleep(20 * time.Millisecond)
		fmt.Fprint(w, testPNGIcon)
	}))
	defer server.Close()

	post := avatarPost("GitHub.com", "github.com", "GITHUB.COM")
	renderLinkAvatars(t, t.TempDir(), localAvatarSettings(server.URL, t.TempDir()), post)
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1 for hosts that differ only in case", got)
	}
	if strings.Count(post.ArticleHTML, "github.com.png") != 6 { // style and data-favicon per link
		t.Fatalf("expected all three links to share github.com.png: %s", post.ArticleHTML)
	}
	if got := sanitizeHost("例え.jp"); got != "xn--r8jz45g.jp" {
		t.Fatalf("sanitizeHost(IDN) = %q, want punycode", got)
	}
}
