package assets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegistry(t *testing.T) {
	assets := Registry()
	if len(assets) == 0 {
		t.Error("expected non-empty registry")
	}

	// Verify it returns a copy
	assets[0].Name = "modified"
	original := Registry()
	if original[0].Name == "modified" {
		t.Error("Registry should return a copy, not the original slice")
	}
}

func TestAssetURLsAreValid(t *testing.T) {
	for _, asset := range Registry() {
		if asset.URL == "" {
			t.Errorf("asset %s has empty URL", asset.Name)
		}
		if asset.LocalPath == "" {
			t.Errorf("asset %s has empty LocalPath", asset.Name)
		}
		if asset.Type == "" {
			t.Errorf("asset %s has empty Type", asset.Name)
		}
	}
}

func TestBleveSearchScript_DoesNotSetAriaExpanded(t *testing.T) {
	path := filepath.Join("..", "themes", "default", "static", "js", "bleve-search.js")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read bleve search script: %v", err)
	}

	if strings.Contains(string(content), "aria-expanded") {
		t.Fatal("bleve search script should not set aria-expanded on the input")
	}
}

func TestMermaidAssetVersionedCacheAndVendoredIntegrity(t *testing.T) {
	var asset Asset
	for _, candidate := range Registry() {
		if candidate.Name == "mermaid" {
			asset = candidate
			break
		}
	}
	if asset.Version != MermaidJSVersion || asset.Integrity == "" {
		t.Fatalf("Mermaid registry version or integrity not pinned: %+v", asset)
	}
	if asset.LocalPath != "mermaid/mermaid-v"+MermaidJSVersion+".min.js" {
		t.Fatalf("Mermaid cache path is not versioned: %q", asset.LocalPath)
	}
	if asset.PublishPath() != "mermaid/mermaid.min.js" {
		t.Fatalf("Mermaid published URL changed: %q", asset.PublishPath())
	}
	cacheDir := t.TempDir()
	cache, err := os.OpenRoot(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	if err := cache.MkdirAll("mermaid", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := cache.WriteFile("mermaid/mermaid.min.js", []byte("old vulnerable bundle"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MARKATA_GO_BUNDLED_ASSETS_CACHE_DIR", "")
	downloader := NewDownloader(cacheDir, true)
	if downloader.IsCached(asset) {
		t.Fatal("legacy unversioned Mermaid cache must not satisfy updated asset")
	}
	bundled, err := os.ReadFile(filepath.Join("..", "themes", "default", "static", "assets", "vendor", "mermaid", "mermaid.min.js"))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyIntegrity(bundled, asset.Integrity); err != nil {
		t.Fatalf("vendored Mermaid bundle does not match registry integrity: %v", err)
	}
	// A new cache entry must still be published under the stable public URL.
	if err := cache.WriteFile(asset.LocalPath, bundled, 0o600); err != nil {
		t.Fatal(err)
	}
	output := t.TempDir()
	if err := downloader.CopyToOutput(asset, output); err != nil {
		t.Fatal(err)
	}
	publishedRoot, err := os.OpenRoot(output)
	if err != nil {
		t.Fatal(err)
	}
	defer publishedRoot.Close()
	published, err := publishedRoot.ReadFile(asset.PublishPath())
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyIntegrity(published, asset.Integrity); err != nil {
		t.Fatalf("published Mermaid bundle does not match patched asset: %v", err)
	}
}
