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
		`<a href="edit">Editor</a><a href="cms" aria-current="page">CMS</a>`,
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
	if location != "../cms?post=posts%2Funicode-quoted-draft-title.md&status=draft" {
		t.Fatalf("Location = %q", location)
	}
	var flash *http.Cookie
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == cmsCreatedCookie {
			flash = cookie
		}
	}
	if flash == nil || !flash.HttpOnly || flash.SameSite != http.SameSiteLaxMode || flash.MaxAge <= 0 {
		t.Fatalf("created flash cookie = %+v", flash)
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
	follow := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766/cms?post=posts%2Funicode-quoted-draft-title.md&status=draft", http.NoBody)
	follow.RemoteAddr = "127.0.0.1:5000"
	follow.AddCookie(flash)
	followed := httptest.NewRecorder()
	h.ServeHTTP(followed, follow)
	page := followed.Body.String()
	if !strings.Contains(page, "Draft created.") || !strings.Contains(page, `<span class="cms-badge is-draft">Draft</span>`) {
		t.Fatal("the new draft is not listed as a draft")
	}
	cleared := false
	for _, cookie := range followed.Result().Cookies() {
		cleared = cleared || (cookie.Name == cmsCreatedCookie && cookie.MaxAge < 0)
	}
	if !cleared {
		t.Fatal("the created flash must be shown once")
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
		{"title": {"x"}, "folder": {".git/hooks"}},
		{"title": {"x"}, "folder": {"posts/.hidden"}},
		{"title": {"x"}, "folder": {"./posts"}},
		{"title": {"x"}, "folder": {"output"}},
		{"title": {"x"}, "folder": {"templates/partials"}},
		{"title": {"x"}, "folder": {"posts/" + strings.Repeat("a", 200)}},
		{"title": {strings.Repeat("é", 201)}, "folder": {"posts"}},
	} {
		if response := cmsPostNew(h, bad, "http://127.0.0.1:8766", nil); response.Code != http.StatusBadRequest {
			t.Fatalf("%v: status %d", bad, response.Code)
		}
	}
	for _, dir := range []string{"outside", ".git", "output", "templates"} {
		if _, err := os.Stat(filepath.Join(root, dir)); !os.IsNotExist(err) {
			t.Fatalf("a rejected folder created %s", dir)
		}
	}
	// 200 characters is accepted even when they take more than 200 bytes.
	long := url.Values{"title": {strings.Repeat("é", 200)}, "folder": {"posts"}}
	if response := cmsPostNew(h, long, "http://127.0.0.1:8766", nil); response.Code != http.StatusSeeOther {
		t.Fatalf("200-character title: status %d", response.Code)
	}
	// A new subfolder is allowed when the content globs include it.
	nested := url.Values{"title": {"Deep note"}, "folder": {"posts/new-section"}}
	if response := cmsPostNew(h, nested, "http://127.0.0.1:8766", nil); response.Code != http.StatusSeeOther {
		t.Fatalf("glob-matched folder: status %d", response.Code)
	}
	// A title without Latin letters or digits gets a dated slug.
	cjk := cmsPostNew(h, url.Values{"title": {"日本語のメモ"}, "folder": {"posts"}}, "http://127.0.0.1:8766", nil)
	if cjk.Code != http.StatusSeeOther || !regexp.MustCompile(`post=posts%2Fpost-\d{8}-\d{6}\.md`).MatchString(cjk.Header().Get("Location")) {
		t.Fatalf("CJK title: %d %q", cjk.Code, cjk.Header().Get("Location"))
	}
}

// ?created=1 or any URL cannot make the page announce a draft.
func TestCMS_CreatedNoticeNeedsFlash(t *testing.T) {
	_, h := newCMSSite(t)
	for _, target := range []string{"/cms?post=Evil+text&created=1", "/cms?post=posts%2Freleased.md&created=1"} {
		if body := cmsGet(t, h, target).Body.String(); strings.Contains(body, "Draft created") {
			t.Fatalf("%s shows a created notice without the flash cookie", target)
		}
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766/cms?post=posts%2Freleased.md", http.NoBody)
	request.RemoteAddr = "127.0.0.1:5000"
	request.AddCookie(&http.Cookie{Name: cmsCreatedCookie, Value: "cG9zdHMvb3RoZXIubWQ", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}) // posts/other.md
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if strings.Contains(response.Body.String(), "Draft created") {
		t.Fatal("a flash for another path must not show")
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

// "Open in editor" links use routing's /edit/<escaped path>.
func TestCMS_OpenInEditorLinksUseEditRoute(t *testing.T) {
	_, h := newCMSSite(t)
	if err := h.store.Create("posts/My Post #1.md", "---\ntitle: Spaced post\npublished: true\n---\n\nBody.\n"); err != nil {
		t.Fatal(err)
	}
	body := cmsGet(t, h, "/cms?q=spaced").Body.String()
	link := regexp.MustCompile(`<a class="cms-post-edit" href="([^"]+)">`).FindStringSubmatch(body)
	if len(link) != 2 || link[1] != "edit/posts/My%20Post%20%231.md" {
		t.Fatalf("Open in editor link = %v", link)
	}
	for _, target := range []string{"/" + link[1], "/edit/posts/nested/old.md"} {
		response := cmsGet(t, h, target)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), editorRoutesMeta) {
			t.Fatalf("%s = %d, want the routed editor", target, response.Code)
		}
	}
}

// A cross-site request (no-cors fetch, <img>, <link>, <script>, iframe or a
// link from another site) must not reveal whether a post exists: it gets the
// same status, headers and body for every path, and no workspace data.
func TestCMS_CrossSiteRequestsGetConstantGate(t *testing.T) {
	_, h := newCMSSite(t)
	get := func(target, site string) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766"+target, http.NoBody)
		request.RemoteAddr = "127.0.0.1:5000"
		if site != "" {
			request.Header.Set("Sec-Fetch-Site", site)
		}
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		return response
	}
	for _, site := range []string{"cross-site", "same-site"} {
		existing := get("/cms?post=posts%2Freleased.md", site)
		missing := get("/cms?post=posts%2Fmissing.md", site)
		listing := get("/cms?status=draft", site)
		for _, response := range []*httptest.ResponseRecorder{existing, missing, listing} {
			body := response.Body.String()
			if response.Code != http.StatusOK || !strings.Contains(body, "Open the CMS") {
				t.Fatalf("%s: status %d", site, response.Code)
			}
			for _, leak := range []string{"Released post", "Draft idea", "posts/", "CMS &lt;Test&gt; Site", "cms-post"} {
				if strings.Contains(body, leak) {
					t.Fatalf("%s: gate leaks %q", site, leak)
				}
			}
			if len(response.Result().Cookies()) != 0 {
				t.Fatalf("%s: a cross-site request changed the remembered view", site)
			}
		}
		// Apart from the echoed query, both responses are identical.
		same := strings.ReplaceAll(missing.Body.String(), "missing", "released")
		if existing.Body.String() != same {
			t.Fatalf("%s: response depends on whether the post exists", site)
		}
		for _, key := range []string{"Content-Type", "Cache-Control", "Content-Security-Policy"} {
			if existing.Header().Get(key) != missing.Header().Get(key) {
				t.Fatalf("%s: header %s differs", site, key)
			}
		}
		if !strings.Contains(existing.Body.String(), `href="./cms?post=posts%2Freleased.md"`) {
			t.Fatalf("%s: gate must link to the same view", site)
		}
	}
	for _, site := range []string{"", "same-origin", "none"} {
		if body := get("/cms?post=posts%2Freleased.md", site).Body.String(); !strings.Contains(body, `<h2 class="cms-detail-title">Released post</h2>`) {
			t.Fatalf("Sec-Fetch-Site %q must render the CMS", site)
		}
	}
}

// Visiting /cms makes "/" return to the CMS view; opening the editor
// switches back. See spec/spec/EDITOR_CMS.md, "Editor handoff".
func TestCMS_RemembersViewForRoot(t *testing.T) {
	_, h := newCMSSite(t)
	page := cmsGet(t, h, "/cms")
	var view *http.Cookie
	for _, cookie := range page.Result().Cookies() {
		if cookie.Name == editorViewCookie {
			view = cookie
		}
	}
	if view == nil || view.Value != editorViewCMS || !view.HttpOnly || view.SameSite != http.SameSiteLaxMode || view.Path != "/" || view.Secure {
		t.Fatalf("view cookie = %+v", view)
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766/cms", http.NoBody)
	request.RemoteAddr = "127.0.0.1:5000"
	request.AddCookie(viewCookie(editorViewCMS))
	again := httptest.NewRecorder()
	h.ServeHTTP(again, request)
	if len(again.Result().Cookies()) != 0 {
		t.Fatal("an unchanged view must not be set again")
	}
	root := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766/", http.NoBody)
	root.RemoteAddr = "127.0.0.1:5000"
	root.AddCookie(view)
	resume := httptest.NewRecorder()
	h.ServeHTTP(resume, root)
	if resume.Code != http.StatusFound || resume.Header().Get("Location") != cmsPath {
		t.Fatalf("/ with the cms view = %d %q", resume.Code, resume.Header().Get("Location"))
	}
	// A refused request must not change the remembered view.
	remote := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766/cms", http.NoBody)
	remote.RemoteAddr = "192.0.2.4:5000"
	refused := httptest.NewRecorder()
	h.ServeHTTP(refused, remote)
	if len(refused.Result().Cookies()) != 0 {
		t.Fatal("a refused /cms request set the view cookie")
	}
}

// Only "/" without a query, for a browser with no remembered view, carries
// the phone default script.
func TestCMS_PhoneDefaultOnlyForFreshRoot(t *testing.T) {
	_, h := newCMSSite(t)
	if body := cmsGet(t, h, "/").Body.String(); !strings.Contains(body, phoneDefaultViewScript) {
		t.Fatal("a fresh / must carry the phone default script")
	}
	for _, target := range []string{"/?share_id=abc", "/?flow=quick", "/edit", "/edit/posts/released.md"} {
		if body := cmsGet(t, h, target).Body.String(); strings.Contains(body, phoneDefaultViewScript) {
			t.Fatalf("%s must never redirect to the CMS", target)
		}
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766/", http.NoBody)
	request.RemoteAddr = "127.0.0.1:5000"
	request.AddCookie(viewCookie(editorViewEdit))
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	if strings.Contains(response.Body.String(), phoneDefaultViewScript) {
		t.Fatal("a remembered editor view must not redirect")
	}
}

func TestCMSSlugAndImage(t *testing.T) {
	for title, want := range map[string]string{"Hello, World!": "hello-world", "Ünïcode café": "unicode-cafe", "  --  ": "", "日本語": ""} {
		if got := cmsSlug(title); got != want {
			t.Errorf("cmsSlug(%q) = %q, want %q", title, got, want)
		}
	}
	for raw, want := range map[string][2]string{
		"https://cdn.example.com/a.png": {"", "https://cdn.example.com/a.png"},
		"/images/a.png":                 {"/images/a.png", ""},
		"javascript:alert(1)":           {"", ""},
		"http://x/a.png":                {"", ""},
		"//evil.example/a.png":          {"", ""},
	} {
		if local, external := cmsImageURLs(raw); local != want[0] || external != want[1] {
			t.Errorf("cmsImageURLs(%q) = %q, %q, want %q", raw, local, external, want)
		}
	}
}
