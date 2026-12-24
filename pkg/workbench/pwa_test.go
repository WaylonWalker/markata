package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func fetchManifest(t *testing.T, h *Handler) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://localhost/manifest.webmanifest", http.NoBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /manifest.webmanifest returned %d", rec.Code)
	}
	var manifest map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil {
		t.Fatalf("invalid manifest JSON: %v", err)
	}
	return manifest
}

func TestPWAManifest_Installable(t *testing.T) {
	manifest := fetchManifest(t, newHandler(t))
	for key, want := range map[string]string{"id": "/", "start_url": "/", "scope": "/", "display": "standalone"} {
		if manifest[key] != want {
			t.Errorf("manifest %s = %v, want %q", key, manifest[key], want)
		}
	}
	if name, ok := manifest["name"].(string); !ok || name == "" {
		t.Error("manifest needs a name")
	}
	var icons []struct {
		Sizes   string `json:"sizes"`
		Type    string `json:"type"`
		Purpose string `json:"purpose"`
	}
	encoded, err := json.Marshal(manifest["icons"])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &icons); err != nil {
		t.Fatalf("manifest icons: %v", err)
	}
	found := map[string]bool{}
	for _, icon := range icons {
		found[icon.Sizes+" "+icon.Type+" "+icon.Purpose] = true
	}
	for _, want := range []string{"192x192 image/png any", "512x512 image/png any", "512x512 image/png maskable"} {
		if !found[want] {
			t.Errorf("manifest icons missing %q: %v", want, found)
		}
	}
}

// Web Share Target Level 2 nests files in params. Chrome ignores a top-level
// files key, so Android would never offer the app for shared photos.
func TestPWAManifest_ShareTargetFilesInsideParams(t *testing.T) {
	manifest := fetchManifest(t, newHandler(t))
	target, ok := manifest["share_target"].(map[string]any)
	if !ok {
		t.Fatal("manifest missing share_target")
	}
	if target["action"] != pwaShareTargetPath || target["method"] != "POST" || target["enctype"] != "multipart/form-data" {
		t.Fatalf("share target must be a multipart POST to %s: %#v", pwaShareTargetPath, target)
	}
	if _, misplaced := target["files"]; misplaced {
		t.Fatal("share_target.files must be nested in share_target.params")
	}
	params, ok := target["params"].(map[string]any)
	if !ok {
		t.Fatal("share target missing params")
	}
	for key, want := range map[string]string{"title": "share_title", "text": "share_text", "url": "share_url"} {
		if params[key] != want {
			t.Errorf("params.%s = %v, want %q", key, params[key], want)
		}
	}
	files, ok := params["files"].([]any)
	if !ok {
		t.Fatalf("params.files must be a list: %#v", params["files"])
	}
	type entry struct {
		Name   string   `json:"name"`
		Accept []string `json:"accept"`
	}
	var got []entry
	encoded, err := json.Marshal(files)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	want := []entry{
		{Name: "images", Accept: []string{"image/png", "image/jpeg", "image/gif", "image/webp", ".png", ".jpg", ".jpeg", ".gif", ".webp"}},
		{Name: "documents", Accept: []string{"text/markdown", "text/x-markdown", "text/plain", ".md", ".markdown", ".txt"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("params.files = %#v, want %#v", got, want)
	}
}

func TestPWAServiceWorker_HandlesEveryManifestFileField(t *testing.T) {
	sw := string(pwaServiceWorkerBytes)
	for _, field := range []string{"'" + pwaSharePhotosField + "'", "'" + pwaShareDocumentsField + "'", "'share_title'", "'share_text'", "'share_url'", "'/share-target'", "share_id"} {
		if !strings.Contains(sw, field) {
			t.Errorf("service worker does not reference %s", field)
		}
	}
}

func shareTargetBody(t *testing.T, fields, files map[string]string) (body *bytes.Buffer, contentType string) {
	t.Helper()
	body = &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for name, value := range fields {
		if err := writer.WriteField(name, value); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range files {
		part, err := writer.CreateFormFile(pwaSharePhotosField, name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body, writer.FormDataContentType()
}

// postShareTarget posts a share with no service worker and decodes the
// handoff page's JSON data block.
func postShareTarget(t *testing.T, h *Handler, body *bytes.Buffer, contentType string) (rec *httptest.ResponseRecorder, share pwaShareHandoff) {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://localhost/share-target", body)
	req.Header.Set("Content-Type", contentType)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("POST /share-target = %d %q, want 200 HTML: %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	if rec.Header().Get("Location") != "" {
		t.Fatalf("shared text must not travel in a redirect: %q", rec.Header().Get("Location"))
	}
	page := rec.Body.String()
	const open = `<script type="application/json" id="markata-share">`
	start := strings.Index(page, open)
	end := strings.Index(page, `</script><script src="`+pwaShareHandoffPath+`"></script>`)
	if start < 0 || end < start {
		t.Fatalf("handoff page lacks its data block and script: %s", page)
	}
	if err := json.Unmarshal([]byte(page[start+len(open):end]), &share); err != nil {
		t.Fatalf("handoff data: %v", err)
	}
	return rec, share
}

func TestShareTargetFallback_HandsTextToQuickNoteWithoutURL(t *testing.T) {
	h := newHandler(t)
	body, contentType := shareTargetBody(t, map[string]string{
		"share_title": "Interesting article",
		"share_text":  "Worth reading",
		"share_url":   "https://example.com/post",
		"unexpected":  "dropped",
	}, nil)
	rec, share := postShareTarget(t, h, body, contentType)
	want := pwaShareHandoff{Title: "Interesting article", Text: "Worth reading", URL: "https://example.com/post"}
	if share != want {
		t.Fatalf("handoff = %#v, want %#v", share, want)
	}
	if strings.Contains(rec.Body.String(), "dropped") {
		t.Fatal("unexpected field reached the handoff page")
	}
	for header, want := range map[string]string{
		"Cache-Control":   "no-store",
		"Referrer-Policy": "no-referrer",
	} {
		if rec.Header().Get(header) != want {
			t.Errorf("%s = %q, want %q", header, rec.Header().Get(header), want)
		}
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") {
		t.Errorf("handoff CSP must allow only same-origin scripts: %q", csp)
	}
}

// Percent-encoding a large non-ASCII share in a redirect would exceed common
// proxy header limits (8 KiB) and put private text in access logs.
func TestShareTargetFallback_LargeNonASCIIShareStaysOutOfHeaders(t *testing.T) {
	h := newHandler(t)
	text := strings.Repeat("日本語のテキスト ", 2000)
	body, contentType := shareTargetBody(t, map[string]string{
		"share_title": strings.Repeat("título ", 500),
		"share_text":  text,
		"share_url":   "https://example.com/" + strings.Repeat("ü", 3000),
	}, nil)
	rec, share := postShareTarget(t, h, body, contentType)
	headerBytes := 0
	for name, values := range rec.Header() {
		for _, value := range values {
			headerBytes += len(name) + len(value)
		}
	}
	if headerBytes > 1024 {
		t.Fatalf("response headers are %d bytes; shared text must stay in the body", headerBytes)
	}
	if strings.Contains(strings.Join(rec.Header().Values("Location"), ""), "%E6") {
		t.Fatal("shared text leaked into Location")
	}
	if !strings.HasPrefix(text, share.Text) || share.Text == "" || len(share.Text) > pwaShareFallbackMaxText {
		t.Fatalf("text = %d bytes, want a non-empty prefix within %d bytes", len(share.Text), pwaShareFallbackMaxText)
	}
	for _, value := range []string{share.Title, share.Text, share.URL} {
		if !utf8.ValidString(value) {
			t.Fatalf("handoff field is not valid UTF-8: %q", value)
		}
	}
	if strings.Contains(rec.Body.String(), "</script><script>") {
		t.Fatal("handoff page must not contain inline script")
	}
}

// Shared text cannot close the data block: json.Marshal escapes '<'.
func TestShareTargetFallback_EscapesScriptBreakout(t *testing.T) {
	h := newHandler(t)
	body, contentType := shareTargetBody(t, map[string]string{
		"share_text": `</script><script>alert(1)</script>`,
	}, nil)
	rec, share := postShareTarget(t, h, body, contentType)
	if strings.Contains(rec.Body.String(), "alert(1)</script>") {
		t.Fatalf("share text escaped the data block: %s", rec.Body.String())
	}
	if share.Text != `</script><script>alert(1)</script>` {
		t.Fatalf("text = %q", share.Text)
	}
}

func TestShareTargetFallback_DiscardsFilesAndExplains(t *testing.T) {
	h := newHandler(t)
	body, contentType := shareTargetBody(t,
		map[string]string{"share_title": "Holiday"},
		map[string]string{"photo.jpg": strings.Repeat("x", 64<<10)})
	rec, share := postShareTarget(t, h, body, contentType)
	if share.Title != "Holiday" {
		t.Fatalf("title lost when files were present: %#v", share)
	}
	if share.Notice != pwaShareFallbackFilesMsg {
		t.Fatalf("notice = %q, want files message", share.Notice)
	}
	if strings.Contains(rec.Body.String(), "xxxx") {
		t.Fatal("file content leaked into the handoff page")
	}
}

func TestShareTargetFallback_TruncatesLongFields(t *testing.T) {
	h := newHandler(t)
	// The ASCII prefix makes the byte limit fall inside a two-byte rune.
	body, contentType := shareTargetBody(t, map[string]string{
		"share_title": strings.Repeat("t", pwaShareFallbackMaxTitle+500),
		"share_text":  "a" + strings.Repeat("é", pwaShareFallbackMaxText),
	}, nil)
	_, share := postShareTarget(t, h, body, contentType)
	if got := len(share.Title); got != pwaShareFallbackMaxTitle {
		t.Fatalf("title length = %d, want %d", got, pwaShareFallbackMaxTitle)
	}
	if !utf8.ValidString(share.Text) || strings.ContainsRune(share.Text, utf8.RuneError) {
		t.Fatalf("text truncated mid-rune: %q", share.Text[len(share.Text)-4:])
	}
	// "a" + 4095 complete runes = 8191 bytes; the split half rune is dropped.
	if want := 1 + 2*((pwaShareFallbackMaxText-1)/2); len(share.Text) != want || !strings.HasPrefix(share.Text, "aé") {
		t.Fatalf("text = %d bytes, want %d", len(share.Text), want)
	}
}

func TestShareTargetFallback_RejectsMalformedBodies(t *testing.T) {
	h := newHandler(t)
	_, share := postShareTarget(t, h, bytes.NewBufferString("share_title=x"), "application/x-www-form-urlencoded")
	if share.Notice != pwaShareFallbackReadMsg || share.Title != "" {
		t.Fatalf("non-multipart share = %#v", share)
	}
	limit := pwaShareFallbackMaxBody
	pwaShareFallbackMaxBody = 1 << 10
	t.Cleanup(func() { pwaShareFallbackMaxBody = limit })
	oversized := bytes.NewBufferString("--b\r\nContent-Disposition: form-data; name=\"images\"; filename=\"a.png\"\r\n\r\n")
	oversized.Write(bytes.Repeat([]byte("x"), int(pwaShareFallbackMaxBody)+1))
	_, share = postShareTarget(t, h, oversized, "multipart/form-data; boundary=b")
	if share.Notice != pwaShareFallbackReadMsg {
		t.Fatalf("oversized share = %#v", share)
	}
}

func TestShareTargetHandoffScriptServed(t *testing.T) {
	h := newHandler(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://localhost"+pwaShareHandoffPath, http.NoBody))
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/javascript") {
		t.Fatalf("GET %s = %d %q", pwaShareHandoffPath, rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, want := range []string{"markata-share-captures-v1", "'captures'", "/?share_id=", "markata-share"} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("handoff script missing %q", want)
		}
	}
}

func TestShareTargetFallback_OnlyAcceptsPost(t *testing.T) {
	h := newHandler(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://localhost/share-target", http.NoBody))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("GET /share-target = %d Allow=%q, want 405 Allow=POST", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestShareTargetFallback_RequiresHostedAuth(t *testing.T) {
	h := newHandler(t)
	if err := h.EnableHostedAuth(HostedAuthConfig{
		PublicOrigin:      "https://edit.example.com",
		TrustedProxyCIDRs: []string{"10.42.0.0/24"},
		RequiredScope:     "markata-editor:admin",
	}); err != nil {
		t.Fatal(err)
	}
	body, contentType := shareTargetBody(t, map[string]string{"share_title": "x"}, nil)
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "https://edit.example.com/share-target", body)
	req.Header.Set("Content-Type", contentType)
	req.RemoteAddr = "192.0.2.5:443"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated hosted share = %d, want 401", rec.Code)
	}
}
