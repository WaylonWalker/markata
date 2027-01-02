package workbench

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This fixture exercises the current local adapter end to end: the workbench
// HTTP surface creates, opens, compare-and-swap saves, and previews one source
// document using the Go renderer.
func TestWorkbenchLocalWorkspaceContract_CreateOpenSavePreview(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "markata-go.toml"), []byte("[markata-go.glob]\npatterns = ['*.md']\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h, err := NewWithWorkspace(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Errorf("close workbench: %v", err)
		}
	})

	const path = "contract.md"
	initial := "# Contract revision one\n"
	updated := "# Contract revision two\n"
	fileURL := "/workspace/file?path=" + url.QueryEscape(path)

	call := func(method, target, body string, expectedVersion string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(context.Background(), method, "http://127.0.0.1"+target, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:43123"
		if method == http.MethodPost || method == http.MethodPut {
			req.Header.Set("Origin", "http://127.0.0.1")
			req.Header.Set("Sec-Fetch-Site", "same-origin")
		}
		if target == "/render" {
			req.Header.Set("Content-Type", "application/json")
		}
		if expectedVersion != "" {
			req.Header.Set("X-Markata-Expected-Version", expectedVersion)
		}
		response := httptest.NewRecorder()
		h.ServeHTTP(response, req)
		return response
	}
	versionFrom := func(t *testing.T, response *httptest.ResponseRecorder) string {
		t.Helper()
		var receipt struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &receipt); err != nil {
			t.Fatalf("decode source receipt %q: %v", response.Body.String(), err)
		}
		if receipt.Version == "" {
			t.Fatalf("source receipt omitted version: %s", response.Body.String())
		}
		return receipt.Version
	}

	created := call(http.MethodPost, fileURL, initial, "")
	if created.Code != http.StatusCreated {
		t.Fatalf("create returned %d: %s", created.Code, created.Body.String())
	}
	initialVersion := versionFrom(t, created)

	opened := call(http.MethodGet, fileURL, "", "")
	if opened.Code != http.StatusOK {
		t.Fatalf("open returned %d: %s", opened.Code, opened.Body.String())
	}
	var document struct {
		Source  string `json:"source"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(opened.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if document.Source != initial || document.Version != initialVersion {
		t.Fatalf("open got source/version %q/%q, want %q/%q", document.Source, document.Version, initial, initialVersion)
	}

	saved := call(http.MethodPut, fileURL, updated, initialVersion)
	if saved.Code != http.StatusOK {
		t.Fatalf("save returned %d: %s", saved.Code, saved.Body.String())
	}
	updatedVersion := versionFrom(t, saved)
	if updatedVersion == initialVersion {
		t.Fatal("save did not advance the source version")
	}
	retried := call(http.MethodPut, fileURL, updated, initialVersion)
	if retried.Code != http.StatusOK || versionFrom(t, retried) != updatedVersion {
		t.Fatalf("duplicate save receipt = %d %s, want version %s", retried.Code, retried.Body.String(), updatedVersion)
	}

	previewRequest, err := json.Marshal(map[string]any{
		"markdown":         updated,
		"source_path":      path,
		"include_document": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	preview := call(http.MethodPost, "/render", string(previewRequest), "")
	if preview.Code != http.StatusOK {
		t.Fatalf("preview returned %d: %s", preview.Code, preview.Body.String())
	}
	var rendered renderResponse
	if err := json.Unmarshal(preview.Body.Bytes(), &rendered); err != nil {
		t.Fatal(err)
	}
	if rendered.SchemaVersion != 1 || !strings.Contains(rendered.HTML, "Contract revision two") {
		t.Fatalf("preview did not render the saved source with the v1 Go renderer: %+v", rendered)
	}

	// The local receipt is the saved content version, not a Git or publish
	// receipt. An out-of-band edit makes a stale save fail with a conflict.
	if err := os.WriteFile(filepath.Join(root, path), []byte("# External change\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	conflict := call(http.MethodPut, fileURL, "# Stale browser source\n", updatedVersion)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("stale save returned %d, want conflict: %s", conflict.Code, conflict.Body.String())
	}
}
