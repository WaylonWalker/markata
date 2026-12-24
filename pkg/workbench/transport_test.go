package workbench

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/plugins"
)

func serveGet(t *testing.T, h *Handler, target, acceptEncoding string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1"+target, http.NoBody)
	if acceptEncoding != "" {
		r.Header.Set("Accept-Encoding", acceptEncoding)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func gunzip(t *testing.T, body []byte) []byte {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("response is not gzip: %v", err)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func varyHasAcceptEncoding(header http.Header) bool {
	for _, value := range header.Values("Vary") {
		if strings.Contains(strings.ToLower(value), "accept-encoding") {
			return true
		}
	}
	return false
}

func TestTransport_CompressesTextAssetsWhenAccepted(t *testing.T) {
	h := newHandler(t)
	want, err := web.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"/editor/app.js", "/editor/codemirror/lib/codemirror.css", "/appearance/css/main.css", "/"} {
		w := serveGet(t, h, target, "br, gzip, deflate")
		if w.Code != http.StatusOK {
			t.Fatalf("%s status %d", target, w.Code)
		}
		if w.Header().Get("Content-Encoding") != "gzip" || !varyHasAcceptEncoding(w.Header()) {
			t.Fatalf("%s headers = %v, want gzip with Vary: Accept-Encoding", target, w.Header())
		}
		body := gunzip(t, w.Body.Bytes())
		if target == "/editor/app.js" && !bytes.Equal(body, want) {
			t.Fatal("decompressed app.js differs from the embedded asset")
		}
	}
	plain := serveGet(t, h, "/editor/app.js", "")
	if plain.Header().Get("Content-Encoding") != "" || !bytes.Equal(plain.Body.Bytes(), want) {
		t.Fatal("identity response must be served without Accept-Encoding")
	}
	if !varyHasAcceptEncoding(plain.Header()) {
		t.Fatal("identity response must still vary on Accept-Encoding")
	}
	refused := serveGet(t, h, "/editor/app.js", "gzip;q=0")
	if refused.Header().Get("Content-Encoding") != "" {
		t.Fatal("gzip;q=0 must not be compressed")
	}
	icon := serveGet(t, h, "/favicon.ico", "gzip")
	if icon.Header().Get("Content-Encoding") != "" {
		t.Fatal("binary favicon must not be gzip encoded")
	}
}

func TestTransport_CompressesJSONResponses(t *testing.T) {
	h := newHandler(t)
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://localhost/render",
		strings.NewReader(`{"markdown":"# Hello\n\nA paragraph.","include_document":true}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "gzip" || !varyHasAcceptEncoding(w.Header()) {
		t.Fatalf("render status %d headers %v", w.Code, w.Header())
	}
	if !bytes.Contains(gunzip(t, w.Body.Bytes()), []byte(`"document"`)) {
		t.Fatal("compressed render response is not the render JSON")
	}
}

func TestTransport_VersionedAssetsAreImmutable(t *testing.T) {
	h := newHandler(t)
	index := serveGet(t, h, "/", "")
	if got := index.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("index Cache-Control = %q", got)
	}
	references := regexp.MustCompile(`(?:src|href)="(/(?:editor|appearance)/[^"?]+\?v=[0-9a-f]{16})"`).FindAllStringSubmatch(index.Body.String(), -1)
	if len(references) < 20 {
		t.Fatalf("index has %d versioned asset references", len(references))
	}
	for _, reference := range references {
		w := serveGet(t, h, reference[1], "gzip")
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != immutableAssetCacheControl {
			t.Fatalf("%s status %d Cache-Control %q", reference[1], w.Code, w.Header().Get("Cache-Control"))
		}
	}
	for _, target := range []string{"/editor/app.js", "/editor/app.js?v=0000000000000000", "/appearance/css/main.css"} {
		if got := serveGet(t, h, target, "").Header().Get("Cache-Control"); got != revalidateCacheControl {
			t.Fatalf("%s Cache-Control = %q, want %q", target, got, revalidateCacheControl)
		}
	}
	fonts := string(h.assets["css/fonts.css"])
	match := regexp.MustCompile(`/appearance/assets/fonts/[^"')\s]+\?v=[0-9a-f]{16}`).FindString(fonts)
	if match == "" {
		t.Fatal("fonts.css does not reference versioned font files")
	}
	font := serveGet(t, h, match, "gzip")
	if font.Code != http.StatusOK || font.Header().Get("Cache-Control") != immutableAssetCacheControl ||
		font.Header().Get("Access-Control-Allow-Origin") != "*" || font.Header().Get("Content-Encoding") != "" {
		t.Fatalf("font %s status %d headers %v", match, font.Code, font.Header())
	}
}

func TestTransport_HostedModeKeepsVersionedAssetsPrivate(t *testing.T) {
	h := newHandler(t)
	reference := regexp.MustCompile(`src="(/editor/app\.js\?v=[0-9a-f]{16})"`).FindStringSubmatch(string(h.index))
	if reference == nil {
		t.Fatal("index has no versioned app.js")
	}
	if err := h.EnableHostedAuth(HostedAuthConfig{
		PublicOrigin:      "https://edit.example.com",
		TrustedProxyCIDRs: []string{"10.42.0.0/24"},
		RequiredScope:     "markata-editor:admin",
	}); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "https://edit.example.com"+reference[1], http.NoBody)
	r.RemoteAddr = "10.42.0.12:8443"
	r.Header.Set("X-Hlab-User-Id", "usr_123")
	r.Header.Set("X-Hlab-Scopes", "markata-editor:admin")
	r.Header.Set("Accept-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("hosted versioned asset status %d headers %v", w.Code, w.Header())
	}
}

func TestTransport_TestAndProofOfConceptFilesAreNotServed(t *testing.T) {
	h := newHandler(t)
	for _, name := range []string{
		"offline-outbox.test.mjs", "offline-sync.test.mjs", "offline-session.test.mjs",
		"offline-outbox.README.md", "offline-sync.README.md", "offline-session.README.md",
		"offline-outbox.mjs", "offline-sync.mjs", "offline-session.mjs",
		"offline-outbox.browser.html", "offline-outbox.browser-runner.mjs",
		"preview-contract.test.cjs", "wasm-preview.test.cjs", "starter-template.test.cjs", "writing-prompts.test.cjs",
	} {
		if w := serveGet(t, h, "/editor/"+name, ""); w.Code != http.StatusNotFound {
			t.Errorf("/editor/%s status %d, want 404", name, w.Code)
		}
	}
	for _, name := range []string{"app.js", "command-palette-example.md", "site-tree.LICENSE", "wasm/worker.js"} {
		if w := serveGet(t, h, "/editor/"+name, ""); w.Code != http.StatusOK {
			t.Errorf("/editor/%s status %d, want 200", name, w.Code)
		}
	}
}

func TestTransport_HeadScriptsDoNotBlockRendering(t *testing.T) {
	h := newHandler(t)
	head, _, ok := strings.Cut(string(h.index), "</head>")
	if !ok {
		t.Fatal("index has no head")
	}
	for _, tag := range regexp.MustCompile(`<script\b[^>]*\bsrc="[^"]*"[^>]*>`).FindAllString(head, -1) {
		if !strings.Contains(tag, " defer") && !strings.Contains(tag, " async") {
			t.Errorf("render-blocking head script: %s", tag)
		}
	}
}

func TestTransport_AcceptsGzipQValues(t *testing.T) {
	tests := []struct {
		header string
		want   bool
	}{
		{"", false},
		{"gzip", true},
		{"br, gzip, deflate", true},
		{"gzip;q=0", false},
		{"gzip; q=0.000", false},
		{"gzip;q=0.5", true},
		{"*", true},
		{"*;q=0", false},
		{"*;q=0, gzip", true},
		{"gzip;q=0, *", false},
		{"identity, br", false},
		{"x-gzip", true},
	}
	for _, tt := range tests {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1/", http.NoBody)
		r.Header.Set("Accept-Encoding", tt.header)
		if got := acceptsGzip(r); got != tt.want {
			t.Errorf("acceptsGzip(%q) = %v, want %v", tt.header, got, tt.want)
		}
	}
}

func TestTransport_FlushBeforeWriteDecidesEncoding(t *testing.T) {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1/", http.NoBody)
	r.Header.Set("Accept-Encoding", "gzip")
	recorder := httptest.NewRecorder()
	writer := newCompressWriter(recorder, r)
	writer.Header().Set("Content-Type", "application/json")
	writer.Flush()
	if _, err := writer.Write([]byte(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	if recorder.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("headers after early Flush = %v", recorder.Header())
	}
	if got := string(gunzip(t, recorder.Body.Bytes())); got != `{"ok":true}` {
		t.Fatalf("body = %q", got)
	}
}

func TestTransport_VersionFontURLsMatchesWholeURLs(t *testing.T) {
	appearance := &plugins.StandaloneAppearance{
		Assets:           map[string][]byte{"assets/fonts/x.woff": []byte("woff"), "assets/fonts/x.woff2": []byte("woff2")},
		FontAssetSources: map[string]string{"/assets/fonts/x.woff": "a", "/assets/fonts/x.woff2": "a"},
	}
	css := []byte(`src:url("/appearance/assets/fonts/x.woff2") format("woff2"),url('/appearance/assets/fonts/x.woff') format("woff"),url(/appearance/assets/fonts/other.woff2)`)
	got := string(versionFontURLs(css, appearance))
	want := `src:url("/appearance/assets/fonts/x.woff2?v=` + assetVersion([]byte("woff2")) + `") format("woff2"),url('/appearance/assets/fonts/x.woff?v=` +
		assetVersion([]byte("woff")) + `') format("woff"),url(/appearance/assets/fonts/other.woff2)`
	if got != want {
		t.Fatalf("versionFontURLs:\n got %s\nwant %s", got, want)
	}
}
