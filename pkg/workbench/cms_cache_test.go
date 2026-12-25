package workbench

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// cmsEventually polls target until check accepts its body; file writes reach
// the store through its watcher.
func cmsEventually(t *testing.T, h *Handler, target string, check func(string) bool) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		body := cmsGet(t, h, target).Body.String()
		if check(body) {
			return body
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not reach the expected state:\n%s", target, body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func cmsFeedBuilds(h *Handler) int {
	h.cms.mu.Lock()
	defer h.cms.mu.Unlock()
	return h.cms.feedBuilds
}

// Feed membership is reused between requests and rebuilt when a post or the
// configuration changes.
func TestCMS_FeedCacheFollowsPostsAndConfig(t *testing.T) {
	root, h := newCMSSite(t)
	titles := func(target string) string {
		t.Helper()
		return strings.Join(cmsListedTitles(cmsGet(t, h, target).Body.String()), "|")
	}
	if got := titles("/cms?feed=golang"); got != "Upcoming launch|Released post" {
		t.Fatalf("golang feed = %q", got)
	}
	builds := cmsFeedBuilds(h)
	for _, target := range []string{"/cms?feed=golang", "/cms?tag=go", "/cms?q=old"} {
		cmsGet(t, h, target)
	}
	if cmsFeedBuilds(h) != builds {
		t.Fatalf("unchanged site rebuilt feed membership %d times", cmsFeedBuilds(h)-builds)
	}

	// A post change (here: gaining the go tag) invalidates membership.
	source := "---\ntitle: Old note\ndate: 2020-02-02\npublished: true\ntags: [archive, go]\n---\n\nOld.\n"
	if err := h.store.Write("posts/nested/old.md", source); err != nil {
		t.Fatal(err)
	}
	cmsEventually(t, h, "/cms?feed=golang", func(body string) bool {
		return strings.Join(cmsListedTitles(body), "|") == "Upcoming launch|Released post|Old note"
	})

	// A configuration change (a different filter) invalidates it too.
	revision := h.store.ConfigRevision()
	config := "[markata-go]\ntitle = \"CMS <Test> Site\"\n[markata-go.glob]\npatterns = [\"posts/**/*.md\"]\n" +
		"[[markata-go.feeds]]\nslug = \"golang\"\ntitle = \"Go posts\"\nfilter = \"'archive' in tags\"\n"
	if err := os.WriteFile(filepath.Join(root, "markata-go.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for h.store.ConfigRevision() == revision {
		if time.Now().After(deadline) {
			t.Fatal("configuration invalidation did not arrive")
		}
		time.Sleep(10 * time.Millisecond)
	}
	waitFor := time.Now().Add(5 * time.Second)
	for {
		got := titles("/cms?feed=golang")
		if got == "Old note" {
			break
		}
		if time.Now().After(waitFor) {
			t.Fatalf("after config change, golang feed = %q", got)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// A feed with an empty slug (the site root) is selectable on its own.
func TestCMS_HomeFeedIsSelectable(t *testing.T) {
	root, h := newCMSSite(t)
	config := "[markata-go]\ntitle = \"Home test\"\n[markata-go.glob]\npatterns = [\"posts/**/*.md\"]\n" +
		"[[markata-go.feeds]]\nslug = \"\"\ntitle = \"Home\"\nfilter = \"'ideas' in tags\"\n"
	if err := os.WriteFile(filepath.Join(root, "markata-go.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var body string
	for {
		body = cmsGet(t, h, "/cms").Body.String()
		if strings.Contains(body, `href="cms?feed=%2F"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("home feed link missing:\n%s", body)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if strings.Count(body, `aria-current="page"><span>`) != 1 {
		t.Fatal("only All posts may be current without a feed filter")
	}
	home := cmsGet(t, h, "/cms?feed=%2F").Body.String()
	if got := strings.Join(cmsListedTitles(home), "|"); got != "Released post" {
		t.Fatalf("home feed lists %q", got)
	}
	if !strings.Contains(home, `<a href="cms?feed=%2F" aria-current="page"><span>Home</span>`) || strings.Contains(home, `<a href="cms" aria-current="page"><span>All posts`) {
		t.Fatal("home feed must be current alone")
	}
	if !strings.Contains(home, `<option value="/" selected>Home</option>`) {
		t.Fatal("home feed must be selected in the feed select")
	}
}

// Sources whose frontmatter does not load stay findable.
func TestCMS_ListsInvalidFrontmatter(t *testing.T) {
	root, h := newCMSSite(t)
	if err := os.WriteFile(filepath.Join(root, "posts", "broken.md"), []byte("---\ntitle: [unclosed\n---\n\nBody.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.store.Write("posts/draft-idea.md", "---\ntitle: Draft idea\ndate: 2026-01-05\npublished: false\ntags: [ideas]\n---\n\nDraft.\n"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var body string
	for {
		body = cmsGet(t, h, "/cms").Body.String()
		if strings.Contains(body, "broken.md") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("broken post not listed:\n%s", body)
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, want := range []string{`<span class="cms-post-title">broken.md</span>`, `<span class="cms-badge is-invalid">Invalid frontmatter</span>`, `href="edit/posts/broken.md">Open in editor</a>`} {
		if !strings.Contains(body, want) {
			t.Fatalf("page is missing %s", want)
		}
	}
	detail := cmsGet(t, h, "/cms?post=posts%2Fbroken.md").Body.String()
	if !strings.Contains(detail, `<p class="cms-error">`) || !strings.Contains(detail, "invalid YAML frontmatter") {
		t.Fatal("the detail pane must explain the frontmatter error")
	}
}

// The gate rebuilds its link from parsed filters: a colon in the query must
// not turn the link into html/template's #ZgotmplZ.
func TestCMS_GateLinkKeepsColonQueries(t *testing.T) {
	_, h := newCMSSite(t)
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766/cms?q=a:b&tag=x:y&bogus=javascript:alert(1)", http.NoBody)
	request.RemoteAddr = "127.0.0.1:5000"
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	body := response.Body.String()
	if strings.Contains(body, "ZgotmplZ") || !strings.Contains(body, `href="./cms?q=a%3Ab&amp;tag=x%3Ay"`) {
		t.Fatalf("gate link:\n%s", body)
	}
}

// The CMS page carries the PWA manifest and allows the service worker, so
// phones that start at /cms can still install the app and share to it.
func TestCMS_PageSupportsPWA(t *testing.T) {
	_, h := newCMSSite(t)
	response := cmsGet(t, h, "/cms")
	if !strings.Contains(response.Body.String(), `<link rel="manifest" href="manifest.webmanifest" crossorigin="use-credentials">`) {
		t.Fatal("CMS page lacks the manifest link")
	}
	csp := response.Header().Get("Content-Security-Policy")
	for _, want := range []string{"manifest-src 'self'", "worker-src 'self'", "img-src 'self' data:;"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("CSP %q lacks %s", csp, want)
		}
	}
	script, err := web.ReadFile("web/cms/cms.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), `navigator.serviceWorker.register('/sw.js', { scope: '/' })`) {
		t.Fatal("CMS script must register the service worker like the editor")
	}
}

// Remote cover images are links, never fetched by the details pane.
func TestCMS_RemoteCoverIsALink(t *testing.T) {
	_, h := newCMSSite(t)
	if err := h.store.Write("posts/released.md", "---\ntitle: Released post\ndate: 2025-06-01\npublished: true\ntags: [go, ideas]\nimage: https://cdn.example.com/cover.png\n---\n\nPublished.\n"); err != nil {
		t.Fatal(err)
	}
	// Wait for the cover itself: the frontmatter list (read from disk) can
	// show cover.png before the workspace index, which feeds the cover,
	// catches up on slower file watchers (Windows).
	link := `<a href="https://cdn.example.com/cover.png" rel="noopener noreferrer" target="_blank">View cover image</a>`
	body := cmsEventually(t, h, "/cms?post=posts%2Freleased.md", func(body string) bool { return strings.Contains(body, link) })
	if strings.Contains(body, `<img class="cms-cover"`) {
		t.Fatal("remote cover must be a link")
	}
}

// Concurrent CMS requests and presentation refreshes must not race; run
// with -race.
func TestCMS_ConcurrentWithConfigReload(t *testing.T) {
	root, h := newCMSSite(t)
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766/cms?feed=golang", http.NoBody)
				request.RemoteAddr = "127.0.0.1:5000"
				h.ServeHTTP(httptest.NewRecorder(), request)
			}
		}()
	}
	for i := 0; i < 3; i++ {
		config := "[markata-go]\ntitle = \"Reload " + string(rune('a'+i)) + "\"\n[markata-go.glob]\npatterns = [\"posts/**/*.md\"]\n"
		if err := os.WriteFile(filepath.Join(root, "markata-go.toml"), []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
		// The editor page refreshes the presentation under h.gate.
		request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766/edit", http.NoBody)
		request.RemoteAddr = "127.0.0.1:5000"
		h.ServeHTTP(httptest.NewRecorder(), request)
		time.Sleep(50 * time.Millisecond)
	}
	close(stop)
	wg.Wait()
}
