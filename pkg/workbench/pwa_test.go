package workbench

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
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

func postShareTarget(t *testing.T, h *Handler, body *bytes.Buffer, contentType string) (rec *httptest.ResponseRecorder, query url.Values) {
	t.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://localhost/share-target", body)
	req.Header.Set("Content-Type", contentType)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /share-target returned %d, want 303: %s", rec.Code, rec.Body.String())
	}
	location, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || location.Path != "/" {
		t.Fatalf("redirect location = %q, want /", rec.Header().Get("Location"))
	}
	return rec, location.Query()
}

func TestShareTargetFallback_ForwardsTextFieldsToQuickNote(t *testing.T) {
	h := newHandler(t)
	body, contentType := shareTargetBody(t, map[string]string{
		"share_title": "Interesting article",
		"share_text":  "Worth reading",
		"share_url":   "https://example.com/post",
		"unexpected":  "dropped",
	}, nil)
	rec, query := postShareTarget(t, h, body, contentType)
	want := url.Values{
		"share_title": {"Interesting article"},
		"share_text":  {"Worth reading"},
		"share_url":   {"https://example.com/post"},
	}
	if !reflect.DeepEqual(query, want) {
		t.Fatalf("redirect query = %v, want %v", query, want)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("share redirect cache policy = %q", rec.Header().Get("Cache-Control"))
	}
}

func TestShareTargetFallback_DiscardsFilesAndExplains(t *testing.T) {
	h := newHandler(t)
	body, contentType := shareTargetBody(t,
		map[string]string{"share_title": "Holiday"},
		map[string]string{"photo.jpg": strings.Repeat("x", 64<<10)})
	_, query := postShareTarget(t, h, body, contentType)
	if query.Get("share_title") != "Holiday" {
		t.Fatalf("title lost when files were present: %v", query)
	}
	if query.Get("share_error") != pwaShareFallbackFilesMsg {
		t.Fatalf("share_error = %q, want files message", query.Get("share_error"))
	}
	if strings.Contains(query.Encode(), "xxxx") {
		t.Fatal("file content leaked into the redirect")
	}
}

func TestShareTargetFallback_TruncatesLongFields(t *testing.T) {
	h := newHandler(t)
	body, contentType := shareTargetBody(t, map[string]string{
		"share_title": strings.Repeat("t", pwaShareFallbackMaxTitle+500),
		"share_text":  strings.Repeat("é", pwaShareFallbackMaxText),
	}, nil)
	_, query := postShareTarget(t, h, body, contentType)
	if got := len(query.Get("share_title")); got != pwaShareFallbackMaxTitle {
		t.Fatalf("title length = %d, want %d", got, pwaShareFallbackMaxTitle)
	}
	text := query.Get("share_text")
	if len(text) > pwaShareFallbackMaxText || !strings.HasPrefix(text, "éé") || strings.ContainsRune(text, '�') {
		t.Fatalf("text not truncated to valid UTF-8 within %d bytes: %d bytes", pwaShareFallbackMaxText, len(text))
	}
}

func TestShareTargetFallback_RejectsMalformedBodies(t *testing.T) {
	h := newHandler(t)
	_, query := postShareTarget(t, h, bytes.NewBufferString("share_title=x"), "application/x-www-form-urlencoded")
	if query.Get("share_error") != pwaShareFallbackReadMsg || query.Get("share_title") != "" {
		t.Fatalf("non-multipart share query = %v", query)
	}
	limit := pwaShareFallbackMaxBody
	pwaShareFallbackMaxBody = 1 << 10
	t.Cleanup(func() { pwaShareFallbackMaxBody = limit })
	oversized := bytes.NewBufferString("--b\r\nContent-Disposition: form-data; name=\"images\"; filename=\"a.png\"\r\n\r\n")
	oversized.Write(bytes.Repeat([]byte("x"), int(pwaShareFallbackMaxBody)+1))
	_, query = postShareTarget(t, h, oversized, "multipart/form-data; boundary=b")
	if query.Get("share_error") != pwaShareFallbackReadMsg {
		t.Fatalf("oversized share query = %v", query)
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
