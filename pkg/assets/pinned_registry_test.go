package assets

import (
	"strings"
	"testing"
)

func TestPinnedCDNAssetsKeepStablePublishPaths(t *testing.T) {
	expected := map[string]string{
		"d3":                   "d3/d3.v7.min.js",
		"tailwindcss-js":       "tailwindcss/tailwindcss.js",
		"revealjs-css":         "revealjs/reveal.css",
		"revealjs-theme-black": "revealjs/theme/black.css",
		"revealjs-js":          "revealjs/reveal.js",
	}
	for _, asset := range Registry() {
		want, ok := expected[asset.Name]
		if !ok {
			continue
		}
		delete(expected, asset.Name)
		if !strings.Contains(asset.URL, asset.Version) ||
			!strings.Contains(asset.LocalPath, asset.Version) ||
			!strings.HasPrefix(asset.Integrity, "sha384-") {
			t.Errorf("%s needs an exact URL, versioned cache and SRI: %+v", asset.Name, asset)
		}
		if asset.PublishPath() != want {
			t.Errorf("%s: publish path %q, want %q", asset.Name, asset.PublishPath(), want)
		}
	}
	if len(expected) > 0 {
		t.Errorf("missing CDN assets: %v", expected)
	}
}
