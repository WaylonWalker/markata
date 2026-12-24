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
