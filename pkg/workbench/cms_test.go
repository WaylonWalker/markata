package workbench

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
)

const (
	cmsHostileTitle = `</title><script>alert("t")</script><b onmouseover=x>"'&amp;`
	cmsHostileTag   = `<img src=x onerror=alert(1)>`
)

// newCMSSite writes a small site with one post per status and a hostile post.
func newCMSSite(t *testing.T) (root string, h *Handler) {
	t.Helper()
	root = t.TempDir()
	write := func(name, content string) {
		t.Helper()
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	future := time.Now().AddDate(1, 0, 0).Format(cmsDateLayout)
	write("markata-go.toml", "[markata-go]\ntitle = \"CMS <Test> Site\"\n[markata-go.glob]\npatterns = [\"posts/**/*.md\"]\n"+
		"[[markata-go.feeds]]\nslug = \"golang\"\ntitle = \"Go posts\"\nfilter = \"'go' in tags\"\n")
	write("posts/draft-idea.md", "---\ntitle: Draft idea\ndate: 2026-01-05\npublished: false\ntags: [ideas]\n---\n\nDraft.\n")
	write("posts/released.md", "---\ntitle: Released post\ndate: 2025-06-01\npublished: true\ntags: [go, ideas]\ndescription: A released post.\n---\n\nPublished.\n")
	write("posts/upcoming.md", "---\ntitle: Upcoming launch\ndate: "+future+"\npublished: true\ntags: [go]\n---\n\nScheduled.\n")
	write("posts/nested/old.md", "---\ntitle: Old note\ndate: 2020-02-02\npublished: true\ntags: [archive]\n---\n\nOld.\n")
	write("posts/hostile.md", "---\ntitle: '"+strings.ReplaceAll(cmsHostileTitle, "'", "''")+"'\ndate: 2024-03-03\npublished: true\ntags: ['"+cmsHostileTag+"']\nnote: '<svg onload=alert(2)>'\n---\n\nHostile.\n")
	handler, err := NewWithWorkspace(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = handler.Close() })
	return root, handler
}

func cmsGet(t *testing.T, h *Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766"+target, http.NoBody)
	request.RemoteAddr = "127.0.0.1:5000"
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	return response
}

var cmsPostTitlePattern = regexp.MustCompile(`<span class="cms-post-title">([^<]*)</span>`)

func cmsListedTitles(body string) []string {
	matches := cmsPostTitlePattern.FindAllStringSubmatch(body, -1)
	titles := make([]string, 0, len(matches))
	for _, match := range matches {
		titles = append(titles, html.UnescapeString(match[1]))
	}
	return titles
}

func TestCMS_ListAndFilters(t *testing.T) {
	_, h := newCMSSite(t)
	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"all newest first, undated last", "", []string{"Upcoming launch", "Draft idea", "Released post", cmsHostileTitle, "Old note"}},
		{"drafts", "?status=draft", []string{"Draft idea"}},
		{"published excludes scheduled", "?status=published", []string{"Released post", cmsHostileTitle, "Old note"}},
		{"scheduled", "?status=scheduled", []string{"Upcoming launch"}},
		{"feed", "?feed=golang", []string{"Upcoming launch", "Released post"}},
		{"feed and status", "?feed=golang&status=published", []string{"Released post"}},
		{"tag", "?tag=ideas", []string{"Draft idea", "Released post"}},
		{"date range", "?from=2024-01-01&to=2025-12-31", []string{"Released post", cmsHostileTitle}},
		{"search title", "?q=LAUNCH", []string{"Upcoming launch"}},
		{"search path", "?q=nested/", []string{"Old note"}},
		{"search tag", "?q=archive", []string{"Old note"}},
		{"unknown values are ignored", "?status=bogus&feed=nope&from=yesterday", []string{"Upcoming launch", "Draft idea", "Released post", cmsHostileTitle, "Old note"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := cmsGet(t, h, "/cms"+tt.query)
			if response.Code != http.StatusOK {
				t.Fatalf("status %d: %s", response.Code, response.Body.String())
			}
			got := cmsListedTitles(response.Body.String())
			if strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Fatalf("titles = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCMS_StatusCountsAndLinks(t *testing.T) {
	_, h := newCMSSite(t)
	body := cmsGet(t, h, "/cms?tag=go&q=o").Body.String()
	for _, want := range []string{
		`href="cms?q=o&amp;status=draft&amp;tag=go">Drafts <span class="cms-count">0</span>`,
		`href="cms?q=o&amp;status=published&amp;tag=go">Published <span class="cms-count">1</span>`,
		`href="cms?q=o&amp;status=scheduled&amp;tag=go">Scheduled <span class="cms-count">1</span>`,
		`href="cms?q=o&amp;tag=go" aria-current="page">All <span class="cms-count">2</span>`,
		`href="edit/posts/released.md">Open in editor</a>`,
		`<a href="./">Editor</a><a href="cms" aria-current="page">CMS</a>`,
		`action="cms/new"`,
		`<option value="golang">Go posts</option>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing %s", want)
		}
	}
}

func TestCMS_DetailPane(t *testing.T) {
	_, h := newCMSSite(t)
	body := cmsGet(t, h, "/cms?post="+url.QueryEscape("posts/released.md")).Body.String()
	for _, want := range []string{
		`<h2 class="cms-detail-title">Released post</h2>`,
		`<dt>description</dt><dd>A released post.</dd>`,
		`<dt>tags</dt><dd><ul class="cms-chips"><li>go</li><li>ideas</li></ul></dd>`,
		`<dt>Feeds</dt><dd>Archive, Go posts</dd>`,
		`class="cms-post is-selected"`,
		`<a class="cms-primary" href="edit/posts/released.md">Open in editor</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail is missing %s", want)
		}
	}
	missing := cmsGet(t, h, "/cms?post=../../etc/passwd").Body.String()
	if !strings.Contains(missing, "Post not found") || strings.Contains(missing, "root:") {
		t.Fatal("an unknown post must show Post not found without reading it")
	}
}

func TestCMS_EscapesHostileContent(t *testing.T) {
	_, h := newCMSSite(t)
	for _, target := range []string{"/cms", "/cms?post=posts%2Fhostile.md", "/cms?q=" + url.QueryEscape(`"><script>alert(3)</script>`) + "&tag=" + url.QueryEscape(cmsHostileTag)} {
		response := cmsGet(t, h, target)
		body := response.Body.String()
		for _, raw := range []string{"<script>alert", "<img src=x", "<b onmouseover", "<svg onload", "CMS <Test> Site"} {
			if strings.Contains(body, raw) {
				t.Fatalf("%s: unescaped %q in page", target, raw)
			}
		}
		document, err := html.Parse(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		scripts := 0
		var walk func(*html.Node)
		walk = func(node *html.Node) {
			if node.Type == html.ElementNode {
				if node.Data == "script" {
					scripts++
				}
				for _, attribute := range node.Attr {
					if strings.HasPrefix(attribute.Key, "on") {
						t.Fatalf("%s: event handler attribute %s on <%s>", target, attribute.Key, node.Data)
					}
				}
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				walk(child)
			}
		}
		walk(document)
		if scripts != 1 {
			t.Fatalf("%s: %d script elements, want only the CMS script", target, scripts)
		}
		if csp := response.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'sha256-") || strings.Contains(csp, "unsafe-inline") {
			t.Fatalf("%s: CSP %q", target, csp)
		}
	}
	body := cmsGet(t, h, "/cms?post=posts%2Fhostile.md").Body.String()
	if !strings.Contains(body, html.EscapeString(cmsHostileTitle)) && !strings.Contains(body, "&lt;/title&gt;&lt;script&gt;") {
		t.Fatal("hostile title is not shown as text")
	}
}

func TestCMS_PageWeightAndAssets(t *testing.T) {
	_, h := newCMSSite(t)
	response := cmsGet(t, h, "/cms")
	body := response.Body.String()
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("page cache policy %q", response.Header().Get("Cache-Control"))
	}
	stylesheets := regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)">`).FindAllStringSubmatch(body, -1)
	if len(stylesheets) != 1 || !strings.HasPrefix(stylesheets[0][1], "editor/cms/cms.css?v=") {
		t.Fatalf("stylesheets = %v, want one versioned cms.css", stylesheets)
	}
	if strings.Contains(body, "<script src") {
		t.Fatal("the CMS page must not load external scripts")
	}
	script, err := web.ReadFile("web/cms/cms.js")
	if err != nil {
		t.Fatal(err)
	}
	if len(script) > 10<<10 {
		t.Fatalf("progressive script is %d bytes, budget 10 KiB", len(script))
	}
	css := cmsGet(t, h, "/"+html.UnescapeString(stylesheets[0][1]))
	if css.Code != http.StatusOK || css.Header().Get("Cache-Control") != immutableAssetCacheControl {
		t.Fatalf("stylesheet status %d cache %q", css.Code, css.Header().Get("Cache-Control"))
	}
}

func TestCMS_RoutesAndMethods(t *testing.T) {
	_, h := newCMSSite(t)
	redirect := cmsGet(t, h, "/cms/?status=draft")
	if redirect.Code != http.StatusPermanentRedirect || redirect.Header().Get("Location") != "../cms?status=draft" {
		t.Fatalf("/cms/ = %d %q", redirect.Code, redirect.Header().Get("Location"))
	}
	if response := cmsGet(t, h, "/cms/other"); response.Code != http.StatusNotFound {
		t.Fatalf("/cms/other = %d", response.Code)
	}
	if response := cmsGet(t, h, "/cms/new"); response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "POST" {
		t.Fatalf("GET /cms/new = %d", response.Code)
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://127.0.0.1:8766/cms", http.NoBody)
	request.RemoteAddr = "127.0.0.1:5000"
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /cms = %d", response.Code)
	}
	for _, test := range []struct{ name, target, peer string }{
		{"remote peer", "http://127.0.0.1:8766/cms", "192.0.2.4:5000"},
		{"public host", "http://example.com/cms", "127.0.0.1:5000"},
	} {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, test.target, http.NoBody)
		request.RemoteAddr = test.peer
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "Released post") {
			t.Fatalf("%s: status %d", test.name, response.Code)
		}
	}
}

func cmsPostNew(h *Handler, form url.Values, origin string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://127.0.0.1:8766/cms/new", strings.NewReader(form.Encode()))
	request.RemoteAddr = "127.0.0.1:5000"
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	if mutate != nil {
		mutate(request)
	}
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	return response
}

func TestCMS_NewDraftCSRF(t *testing.T) {
	root, h := newCMSSite(t)
	form := url.Values{"title": {"Forged"}, "type": {"builtin:blog-post"}, "folder": {"posts"}}
	for _, test := range []struct {
		name   string
		origin string
		mutate func(*http.Request)
	}{
		{"missing origin", "", nil},
		{"cross origin", "https://attacker.example", nil},
		{"other port", "http://127.0.0.1:9999", nil},
		{"null origin", "null", nil},
		{"cross-site fetch metadata", "http://127.0.0.1:8766", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := cmsPostNew(h, form, test.origin, test.mutate)
			if response.Code != http.StatusForbidden {
				t.Fatalf("status %d, want 403", response.Code)
			}
			if _, err := os.Stat(filepath.Join(root, "posts", "forged.md")); !os.IsNotExist(err) {
				t.Fatal("a rejected form post wrote a file")
			}
		})
	}
}

func TestCMS_NewDraftCreatesUnpublishedPost(t *testing.T) {
	root, h := newCMSSite(t)
	form := url.Values{"title": {`Ünïcode: "quoted" <draft> # title`}, "type": {"builtin:blog-post"}, "folder": {"posts"}}
	response := cmsPostNew(h, form, "http://127.0.0.1:8766", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") })
	if response.Code != http.StatusSeeOther {
		t.Fatalf("status %d: %s", response.Code, response.Body.String())
	}
	location := response.Header().Get("Location")
	if location != "../cms?created=1&post=posts%2Funicode-quoted-draft-title.md&status=draft" {
		t.Fatalf("Location = %q", location)
	}
	source, err := os.ReadFile(filepath.Join(root, "posts", "unicode-quoted-draft-title.md"))
	if err != nil {
		t.Fatal(err)
	}
	inspection, document, err := frontmatterDocument(string(source))
	if err != nil || !inspection.HasFrontmatter {
		t.Fatalf("created source has invalid frontmatter: %v\n%s", err, source)
	}
	properties, err := frontmatterProperties(document)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]any{}
	for _, property := range properties {
		values[property.Name] = property.Value
	}
	if values["title"] != form.Get("title") || values["published"] != false || values["date"] != time.Now().Format(cmsDateLayout) {
		t.Fatalf("frontmatter = %v\n%s", values, source)
	}
	page := cmsGet(t, h, "/cms?created=1&post=posts%2Funicode-quoted-draft-title.md&status=draft").Body.String()
	if !strings.Contains(page, "Draft created.") || !strings.Contains(page, `<span class="cms-badge is-draft">Draft</span>`) {
		t.Fatal("the new draft is not listed as a draft")
	}

	again := cmsPostNew(h, form, "http://127.0.0.1:8766", nil)
	if again.Code != http.StatusUnprocessableEntity || !strings.Contains(again.Body.String(), "already exists") {
		t.Fatalf("duplicate create = %d", again.Code)
	}
	if !strings.Contains(again.Body.String(), `<details class="cms-new" open>`) || !strings.Contains(again.Body.String(), `href="../cms"`) {
		t.Fatal("an error page must reopen the form and keep links relative to /cms")
	}
	for _, bad := range []url.Values{
		{"title": {""}},
		{"title": {"x"}, "folder": {"../outside"}},
		{"title": {"x"}, "type": {"builtin:nope"}},
		{"title": {"!!!"}, "folder": {"posts"}},
	} {
		if response := cmsPostNew(h, bad, "http://127.0.0.1:8766", nil); response.Code != http.StatusBadRequest {
			t.Fatalf("%v: status %d", bad, response.Code)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "outside")); !os.IsNotExist(err) {
		t.Fatal("folder traversal created a directory")
	}
}

func TestCMS_HostedAuth(t *testing.T) {
	root, h := newCMSSite(t)
	if err := h.EnableHostedAuth(HostedAuthConfig{
		PublicOrigin:      "https://edit.example.com",
		TrustedProxyCIDRs: []string{"10.42.0.0/24"},
		RequiredScope:     "markata-editor:admin",
	}); err != nil {
		t.Fatal(err)
	}
	send := func(method, target string, body string, headers map[string]string, authenticated bool) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(context.Background(), method, "https://edit.example.com"+target, strings.NewReader(body))
		request.RemoteAddr = "10.42.0.12:8443"
		if authenticated {
			request.Header.Set("X-Hlab-User-Id", "usr_123")
			request.Header.Set("X-Hlab-Scopes", "markata-editor:admin")
		}
		for key, value := range headers {
			request.Header.Set(key, value)
		}
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		return response
	}
	for _, target := range []string{"/cms", "/cms?status=draft", "/edit/posts/released.md"} {
		response := send(http.MethodGet, target, "", nil, false)
		if response.Code != http.StatusUnauthorized || strings.Contains(response.Body.String(), "Released post") {
			t.Fatalf("unauthenticated %s = %d", target, response.Code)
		}
	}
	page := send(http.MethodGet, "/cms", "", nil, true)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Released post") {
		t.Fatalf("authenticated /cms = %d", page.Code)
	}
	if page.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("hosted cache policy %q", page.Header().Get("Cache-Control"))
	}
	form := url.Values{"title": {"Hosted draft"}, "folder": {"posts"}}.Encode()
	formHeaders := func(origin string) map[string]string {
		return map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": origin, "Sec-Fetch-Site": "same-origin"}
	}
	if response := send(http.MethodPost, "/cms/new", form, formHeaders("https://edit.example.com"), false); response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated create = %d", response.Code)
	}
	if response := send(http.MethodPost, "/cms/new", form, formHeaders("https://evil.example.com"), true); response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin hosted create = %d", response.Code)
	}
	if _, err := os.Stat(filepath.Join(root, "posts", "hosted-draft.md")); !os.IsNotExist(err) {
		t.Fatal("rejected hosted create wrote a file")
	}
	created := send(http.MethodPost, "/cms/new", form, formHeaders("https://edit.example.com"), true)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("hosted create = %d: %s", created.Code, created.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, "posts", "hosted-draft.md")); err != nil {
		t.Fatal(err)
	}
}

func TestCMS_EditDeepLinkOpensEditorOnPath(t *testing.T) {
	_, h := newCMSSite(t)
	response := cmsGet(t, h, "/edit/posts/nested/old.md")
	if response.Code != http.StatusOK {
		t.Fatalf("status %d", response.Code)
	}
	body := response.Body.String()
	if !strings.Contains(body, `"posts/nested/old.md")}catch(e){}</script>`) || !strings.Contains(body, `id="workbench"`) {
		t.Fatal("deep link must serve the editor with the remembered file set")
	}
	hostile := cmsGet(t, h, "/edit/posts/"+url.PathEscape(`</script><script>alert(1)</script>.md`))
	if strings.Contains(hostile.Body.String(), "<script>alert(1)") {
		t.Fatal("deep-link path is not escaped")
	}
	for _, target := range []string{"/edit/", "/edit/../secret.md", "/edit//etc/passwd"} {
		if response := cmsGet(t, h, target); response.Code != http.StatusNotFound {
			t.Fatalf("%s = %d, want 404", target, response.Code)
		}
	}
}

func TestCMSSlugAndImage(t *testing.T) {
	for title, want := range map[string]string{"Hello, World!": "hello-world", "Ünïcode café": "unicode-cafe", "  --  ": "", "日本語": ""} {
		if got := cmsSlug(title); got != want {
			t.Errorf("cmsSlug(%q) = %q, want %q", title, got, want)
		}
	}
	for raw, want := range map[string]string{"https://cdn.example.com/a.png": "https://cdn.example.com/a.png", "/images/a.png": "/images/a.png", "javascript:alert(1)": "", "http://x/a.png": "", "//evil.example/a.png": ""} {
		if got := cmsImageURL(raw); got != want {
			t.Errorf("cmsImageURL(%q) = %q, want %q", raw, got, want)
		}
	}
}
