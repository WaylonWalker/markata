//go:build !js

package plugins

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

// The standard builder image no longer ships Chromium, so a missing browser
// in Chromium mode must point container users at the browser-enabled image.
func TestChromiumMissingBrowserNamesBrowserBuilderImage(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-chromium")

	info := checkChromiumDependency(missing)
	if info.IsInstalled {
		t.Fatalf("a missing browser path must not be reported as installed")
	}
	for _, image := range []string{"ghcr.io/waylonwalker/markata-browser-builder", "markata-go-browser-builder"} {
		if !strings.Contains(info.InstallInstructions, image) {
			t.Errorf("Mermaid Chromium instructions do not name %s:\n%s", image, info.InstallInstructions)
		}
	}

	config := models.NewExcalidrawConfig()
	config.Mode = excalidrawModeChromium
	config.Chromium.BrowserPath = missing
	_, err := newChromiumExcalidrawRenderer(config, false)
	if err == nil || !strings.Contains(err.Error(), "ghcr.io/waylonwalker/markata-browser-builder") {
		t.Fatalf("Excalidraw Chromium error does not name the browser builder image: %v", err)
	}
}
