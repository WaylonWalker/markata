package workbench

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/editorworkspace"
)

// routeWorkspace lists fixed sources and records every access, so tests can
// prove the page routes never read files or consult the source index.
type routeWorkspace struct {
	workspaceSource
	paths     []string
	pathCalls int
	reads     []string
}

func (w *routeWorkspace) Paths() ([]editorworkspace.File, error) {
	w.pathCalls++
	files := make([]editorworkspace.File, 0, len(w.paths))
	for _, path := range w.paths {
		files = append(files, editorworkspace.File{Path: path})
	}
	return files, nil
}

func (w *routeWorkspace) Read(path string) (string, error) {
	w.reads = append(w.reads, path)
	return w.workspaceSource.Read(path)
}

// viewCookie is the browser's remembered view, as the request carries it.
func viewCookie(value string) *http.Cookie {
	return &http.Cookie{Name: editorViewCookie, Value: value, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func newRouteHandler(t *testing.T) (*Handler, *routeWorkspace) {
	t.Helper()
	h := newHandler(t)
	workspace := &routeWorkspace{workspaceSource: h.workspace, paths: []string{"posts/hello.md", "posts/My Post #1.md", "café.md"}}
	h.workspace = workspace
	return h, workspace
}

func getRoute(h *Handler, target string, configure ...func(*http.Request)) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766"+target, http.NoBody)
	request.RemoteAddr = "127.0.0.1:50000"
	for _, change := range configure {
		change(request)
	}
	response := httptest.NewRecorder()
	h.ServeHTTP(response, request)
	return response
}

func assertEditorPage(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), editorRoutesMeta) {
		t.Fatal("editor page lacks the routes marker")
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := response.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'self'" {
		t.Fatalf("Content-Security-Policy = %q", got)
	}
}

func TestEditorRoutes_EditServesEditorForWorkspaceSources(t *testing.T) {
	h, workspace := newRouteHandler(t)
	for _, target := range []string{"/edit", "/edit?draft=1", "/edit/posts/hello.md", "/edit/posts/My%20Post%20%231.md", "/edit/caf%C3%A9.md"} {
		t.Run(target, func(t *testing.T) {
			response := getRoute(h, target)
			assertEditorPage(t, response)
			cookie := response.Header().Get("Set-Cookie")
			for _, want := range []string{"markata_editor_view=edit", "Path=/", "HttpOnly", "SameSite=Lax"} {
				if !strings.Contains(cookie, want) {
					t.Fatalf("view cookie %q lacks %s", cookie, want)
				}
			}
			if strings.Contains(cookie, "Secure") {
				t.Fatalf("local HTTP view cookie is Secure: %q", cookie)
			}
		})
	}
	if len(workspace.reads) != 0 {
		t.Fatalf("page routes read workspace files: %v", workspace.reads)
	}
	// A browser that already remembers the editor gets no new cookie.
	response := getRoute(h, "/edit/posts/hello.md", func(r *http.Request) {
		r.AddCookie(viewCookie(editorViewEdit))
	})
	assertEditorPage(t, response)
	if cookie := response.Header().Get("Set-Cookie"); cookie != "" {
		t.Fatalf("unchanged view rewrote the cookie: %q", cookie)
	}
	head := httptest.NewRequestWithContext(context.Background(), http.MethodHead, "http://127.0.0.1:8766/edit/posts/hello.md", http.NoBody)
	head.RemoteAddr = "127.0.0.1:50000"
	headResponse := httptest.NewRecorder()
	h.ServeHTTP(headResponse, head)
	if headResponse.Code != http.StatusOK {
		t.Fatalf("HEAD status = %d", headResponse.Code)
	}
}

func TestEditorRoutes_EditUnsafePathsReturnNotFoundWithoutWorkspaceAccess(t *testing.T) {
	h, workspace := newRouteHandler(t)
	for _, target := range []string{
		"/edit/../go.mod",
		"/edit/posts/../../go.mod",
		"/edit/%2e%2e/go.mod",
		"/edit/posts/%2E%2E/%2E%2E/etc/passwd",
		"/edit//etc/passwd",
		"/edit/%2Fetc%2Fpasswd",
		"/edit/posts//hello.md",
		"/edit/posts/./hello.md",
		"/edit/posts/hello.md/",
		"/edit/C:/Windows/win.ini",
		"/edit/c:secret.md",
		"/edit/posts%5C..%5C..%5Cgo.mod",
		"/edit/posts/hello%00.md",
		"/edit/posts/hello%0A.md",
	} {
		t.Run(target, func(t *testing.T) {
			response := getRoute(h, target)
			if response.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404 (Location %q)", response.Code, response.Header().Get("Location"))
			}
			if strings.Contains(response.Body.String(), "<html") || response.Header().Get("Set-Cookie") != "" {
				t.Fatal("unsafe path served the editor")
			}
		})
	}
	if workspace.pathCalls != 0 || len(workspace.reads) != 0 {
		t.Fatalf("unsafe paths touched the workspace: %d index reads, files %v", workspace.pathCalls, workspace.reads)
	}
}

func TestEditorRoutes_EditDoesNotRevealWhichFilesExist(t *testing.T) {
	h, workspace := newRouteHandler(t)
	// A cross-site page can fetch these in no-cors mode and tell a 200 from
	// a redirect. Every safe path must get the same answer, byte for byte;
	// the editor itself falls back to the first-run file for unknown paths.
	nonLoopback := func(r *http.Request) { r.RemoteAddr = "192.0.2.10:50000" }
	gzipped := func(r *http.Request) { r.Header.Set("Accept-Encoding", "gzip") }
	for _, configure := range [][]func(*http.Request){nil, {gzipped}, {nonLoopback}} {
		reference := getRoute(h, "/edit/posts/hello.md", configure...)
		if reference.Code != http.StatusOK || len(reference.Body.Bytes()) == 0 {
			t.Fatalf("existing file = %d", reference.Code)
		}
		if configure == nil {
			assertEditorPage(t, reference)
		}
		for _, target := range []string{"/edit/posts/missing.md", "/edit/drafts/secret.md", "/edit/go.mod", "/edit/posts/My%20Post%20%231.md"} {
			response := getRoute(h, target, configure...)
			if response.Code != reference.Code || !bytes.Equal(response.Body.Bytes(), reference.Body.Bytes()) ||
				!reflect.DeepEqual(response.Header(), reference.Header()) {
				t.Fatalf("%s differs from an existing file: %d %v", target, response.Code, response.Header())
			}
		}
	}
	if workspace.pathCalls != 0 || len(workspace.reads) != 0 {
		t.Fatalf("page routes touched the workspace: %d index reads, files %v", workspace.pathCalls, workspace.reads)
	}
	// /edit/ names no file at all; it redirects to /edit with its query.
	for target, location := range map[string]string{"/edit/": "/edit", "/edit/?share_id=abc": "/edit?share_id=abc"} {
		response := getRoute(h, target)
		if response.Code != http.StatusFound || response.Header().Get("Location") != location {
			t.Fatalf("%s = %d Location %q, want 302 %q", target, response.Code, response.Header().Get("Location"), location)
		}
	}
}

// The browser mirrors these rules in tools/site-tree/editor-route.js
// (routablePath); keep the two tables in step.
func TestEditorRoutes_EditRouteSourceRules(t *testing.T) {
	for name, want := range map[string]bool{
		"posts/hello.md": true, "a..b.md": true, "notes/v1.2..3.md": true, "café.md": true,
		// filepath.IsLocal rejects ':' on Windows (alternate data streams), and
		// such files cannot exist there.
		"ab:c.md": runtime.GOOS != "windows", "posts/x:y.md": runtime.GOOS != "windows",
		"": false, "/abs.md": false, `a\b.md`: false, "c:notes.md": false, "C:/x.md": false, "a:b.md": false,
		"a/../b.md": false, "../x.md": false, "./x.md": false, "a//b.md": false, "a/": false,
		"tab\tname.md": false, "bell\u0007.md": false, "del\u007f.md": false, strings.Repeat("x", 4097): false,
	} {
		if got := editRouteSource(name); got != want {
			t.Errorf("editRouteSource(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestEditorRoutes_EditRejectsWrites(t *testing.T) {
	h, _ := newRouteHandler(t)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		request := httptest.NewRequestWithContext(context.Background(), method, "http://127.0.0.1:8766/edit/posts/hello.md", http.NoBody)
		request.RemoteAddr = "127.0.0.1:50000"
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		if response.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s status = %d", method, response.Code)
		}
	}
}

func TestEditorRoutes_RootReturnsToRegisteredLastView(t *testing.T) {
	h, _ := newRouteHandler(t)
	withView := func(value string) func(*http.Request) {
		return func(r *http.Request) { r.AddCookie(viewCookie(value)) }
	}
	// Default and remembered editor: "/" serves the editor in place; the
	// page then reopens the remembered file at /edit/<path>.
	assertEditorPage(t, getRoute(h, "/"))
	assertEditorPage(t, getRoute(h, "/", withView(editorViewEdit)))
	// A remembered view that this build does not register falls back.
	assertEditorPage(t, getRoute(h, "/", withView("gallery")))
	assertEditorPage(t, getRoute(h, "/", withView("../../evil")))
	cms := getRoute(h, "/", withView(editorViewCMS))
	if cms.Code != http.StatusFound || cms.Header().Get("Location") != cmsPath {
		t.Fatalf("cms view: %d Location %q", cms.Code, cms.Header().Get("Location"))
	}

	editorViews["test-view"] = "/test-view"
	t.Cleanup(func() { delete(editorViews, "test-view") })
	response := getRoute(h, "/", withView("test-view"))
	if response.Code != http.StatusFound || response.Header().Get("Location") != "/test-view" {
		t.Fatalf("registered view: %d Location %q", response.Code, response.Header().Get("Location"))
	}
	// Share hand-offs and PWA shortcuts always land in the editor.
	for _, query := range []string{"?share_id=abc", "?flow=daily", "?wasm-preview=1"} {
		assertEditorPage(t, getRoute(h, "/"+query, withView("test-view")))
	}
}

func TestEditorRoutes_EditHostedModeAuthenticatesBeforeRouting(t *testing.T) {
	h, workspace := newRouteHandler(t)
	if err := h.EnableHostedAuth(HostedAuthConfig{
		PublicOrigin:      "https://edit.waylonwalker.com",
		TrustedProxyCIDRs: []string{"10.42.0.0/24"},
		RequiredScope:     "markata-editor:admin",
	}); err != nil {
		t.Fatal(err)
	}
	hosted := func(target string, authenticated bool) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "https://edit.waylonwalker.com"+target, http.NoBody)
		request.RemoteAddr = "10.42.0.12:8443"
		if authenticated {
			request.Header.Set("X-Hlab-User-Id", "usr_123")
			request.Header.Set("X-Hlab-Scopes", "markata-editor:admin")
		}
		response := httptest.NewRecorder()
		h.ServeHTTP(response, request)
		return response
	}
	for _, target := range []string{"/edit/posts/hello.md", "/edit/posts/missing.md", "/edit/../go.mod"} {
		response := hosted(target, false)
		if response.Code != http.StatusUnauthorized || response.Header().Get("Location") != "" {
			t.Fatalf("unauthenticated %s = %d Location %q", target, response.Code, response.Header().Get("Location"))
		}
	}
	if workspace.pathCalls != 0 {
		t.Fatal("unauthenticated requests reached the workspace index")
	}
	response := hosted("/edit/posts/hello.md", true)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), editorRoutesMeta) {
		t.Fatalf("authenticated deep link = %d", response.Code)
	}
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("hosted Cache-Control = %q", response.Header().Get("Cache-Control"))
	}
	cookie := response.Header().Get("Set-Cookie")
	if !strings.Contains(cookie, "markata_editor_view=edit") || !strings.Contains(cookie, "Secure") {
		t.Fatalf("hosted view cookie = %q", cookie)
	}
	if response := hosted("/edit/posts/missing.md", true); response.Code != http.StatusOK {
		t.Fatalf("hosted unknown path = %d Location %q", response.Code, response.Header().Get("Location"))
	}
	if response := hosted("/edit/../go.mod", true); response.Code != http.StatusNotFound {
		t.Fatalf("hosted unsafe path = %d", response.Code)
	}
}
