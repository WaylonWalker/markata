package assets

import "strings"

// MermaidJSVersion identifies the shared client and Chromium compatibility bundle.
const MermaidJSVersion = "10.9.8"

// Asset represents an external CDN asset that can be self-hosted.
type Asset struct {
	// Name is a unique identifier for the asset (e.g., "glightbox-js")
	Name string

	// URL is the full CDN URL for the asset
	URL string

	// LocalPath is the path relative to the vendor output directory
	// e.g., "glightbox/glightbox.min.js"
	LocalPath string

	// OutputPath optionally overrides where the asset is published relative to the
	// site output directory. Empty means publish under the shared vendor root
	// using LocalPath.
	OutputPath string

	// Integrity is the SRI hash (e.g., "sha384-...")
	// Empty string means no integrity verification
	Integrity string

	// Version is the asset version
	Version string

	// Type is the asset type: "js", "css", or "other"
	Type string

	// ExtractPath is an optional path prefix inside a downloaded archive that
	// should be extracted into LocalPath. Empty means the asset is a single file.
	ExtractPath string
}

// PublishPath returns the path where the asset should be written under the
// configured output directory.
func (a Asset) PublishPath() string {
	if a.OutputPath != "" {
		return a.OutputPath
	}
	return a.LocalPath
}

// assetRegistry holds all known CDN assets.
var assetRegistry = []Asset{
	// GLightbox - image lightbox
	{
		Name:      "glightbox-css",
		URL:       "https://cdn.jsdelivr.net/npm/glightbox@3.3.0/dist/css/glightbox.min.css",
		LocalPath: "glightbox/glightbox.min.css",
		Integrity: "", // SRI hash can be added later
		Version:   "3.3.0",
		Type:      "css",
	},
	{
		Name:      "glightbox-js",
		URL:       "https://cdn.jsdelivr.net/npm/glightbox@3.3.0/dist/js/glightbox.min.js",
		LocalPath: "glightbox/glightbox.min.js",
		Integrity: "", // SRI hash can be added later
		Version:   "3.3.0",
		Type:      "js",
	},

	// HTMX - hypermedia framework
	{
		Name:      "htmx",
		URL:       "https://unpkg.com/htmx.org@1.9.10",
		LocalPath: "htmx/htmx.min.js",
		Integrity: "", // SRI hash can be added later
		Version:   "1.9.10",
		Type:      "js",
	},

	// Mermaid - diagram/chart library. The UMD bundle is self-contained; the
	// ESM build lazily imports dozens of per-diagram chunks and cannot be
	// vendored as a single file.
	{
		Name:       "mermaid",
		URL:        "https://cdn.jsdelivr.net/npm/mermaid@" + MermaidJSVersion + "/dist/mermaid.min.js",
		LocalPath:  "mermaid/mermaid-v" + MermaidJSVersion + ".min.js",
		OutputPath: "mermaid/mermaid.min.js",
		Integrity:  "sha384-N3QqR/7q+xm3BGX+CBbNI8AUmRRqcsDzToy+0z1NLDI0QmTKW8zvwLvqulJgk3dP", // pragma: allowlist secret -- CDN bundle SRI
		Version:    MermaidJSVersion,
		Type:       "js",
	},

	// Chart.js - chart library
	{
		Name:      "chartjs",
		URL:       "https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js",
		LocalPath: "chartjs/chart.min.js",
		Integrity: "", // Version can vary
		Version:   "4.4.1",
		Type:      "js",
	},

	// Cal-Heatmap - calendar heatmap (contribution graph)
	{
		Name:      "cal-heatmap-css",
		URL:       "https://unpkg.com/cal-heatmap@4.2.4/dist/cal-heatmap.css",
		LocalPath: "cal-heatmap/cal-heatmap.css",
		Integrity: "",
		Version:   "4.2.4",
		Type:      "css",
	},
	{
		Name:      "cal-heatmap-js",
		URL:       "https://unpkg.com/cal-heatmap@4.2.4/dist/cal-heatmap.min.js",
		LocalPath: "cal-heatmap/cal-heatmap.min.js",
		Integrity: "",
		Version:   "4.2.4",
		Type:      "js",
	},
	{
		Name:      "cal-heatmap-tooltip",
		URL:       "https://unpkg.com/cal-heatmap@4.2.4/dist/plugins/Tooltip.min.js",
		LocalPath: "cal-heatmap/plugins/Tooltip.min.js",
		Integrity: "",
		Version:   "4.2.4",
		Type:      "js",
	},

	// D3.js - data visualization library (dependency of Cal-Heatmap)
	{
		Name:      "d3",
		URL:       "https://d3js.org/d3.v7.min.js",
		LocalPath: "d3/d3.v7.min.js",
		Integrity: "",
		Version:   "7",
		Type:      "js",
	},

	// Popper.js - tooltip positioning (dependency of Cal-Heatmap Tooltip)
	{
		Name:      "popper",
		URL:       "https://unpkg.com/@popperjs/core@2.11.8/dist/umd/popper.min.js",
		LocalPath: "popper/popper.min.js",
		Integrity: "",
		Version:   "2.11.8",
		Type:      "js",
	},

	// svg-pan-zoom - SVG pan & zoom for mermaid diagram lightbox
	{
		Name:      "svg-pan-zoom",
		URL:       "https://cdn.jsdelivr.net/npm/svg-pan-zoom@3.6.2/dist/svg-pan-zoom.min.js",
		LocalPath: "svg-pan-zoom/svg-pan-zoom.min.js",
		Integrity: "",
		Version:   "3.6.2",
		Type:      "js",
	},

	// Lite YouTube Embed - fast YouTube embeds
	{
		Name:      "lite-youtube-js",
		URL:       "https://cdn.jsdelivr.net/npm/lite-youtube-embed@0.3.4/src/lite-yt-embed.js",
		LocalPath: "lite-youtube-embed/lite-yt-embed.js",
		Integrity: "",
		Version:   "0.3.4",
		Type:      "js",
	},
	{
		Name:      "lite-youtube-css",
		URL:       "https://cdn.jsdelivr.net/npm/lite-youtube-embed@0.3.4/src/lite-yt-embed.css",
		LocalPath: "lite-youtube-embed/lite-yt-embed.css",
		Integrity: "",
		Version:   "0.3.4",
		Type:      "css",
	},

	// Tailwind CSS CDN JS
	{
		Name:      "tailwindcss-js",
		URL:       "https://cdn.tailwindcss.com",
		LocalPath: "tailwindcss/tailwindcss.js",
		Integrity: "",
		Version:   "cdn",
		Type:      "js",
	},

	// Reveal.js - presentation framework for slides.html
	{
		Name:      "revealjs-css",
		URL:       "https://cdn.jsdelivr.net/npm/reveal.js@5/dist/reveal.css",
		LocalPath: "revealjs/reveal.css",
		Integrity: "",
		Version:   "5",
		Type:      "css",
	},
	{
		Name:      "revealjs-theme-black",
		URL:       "https://cdn.jsdelivr.net/npm/reveal.js@5/dist/theme/black.css",
		LocalPath: "revealjs/theme/black.css",
		Integrity: "",
		Version:   "5",
		Type:      "css",
	},
	{
		Name:      "revealjs-js",
		URL:       "https://cdn.jsdelivr.net/npm/reveal.js@5/dist/reveal.js",
		LocalPath: "revealjs/reveal.js",
		Integrity: "",
		Version:   "5",
		Type:      "js",
	},

	NewWebAwesomeAsset("3.5.0", "assets/vendor/webawesome"),
}

// Registry returns a copy of all registered assets.
func Registry() []Asset {
	result := make([]Asset, len(assetRegistry))
	copy(result, assetRegistry)
	return result
}

// NewWebAwesomeAsset returns the archive asset for the browser-ready Web
// Awesome dist-cdn subtree from the npm tarball.
func NewWebAwesomeAsset(version, outputDir string) Asset {
	if version == "" {
		version = "3.5.0"
	}
	if outputDir == "" {
		outputDir = "assets/vendor/webawesome"
	}

	asset := Asset{
		Name:        "webawesome",
		URL:         "https://registry.npmjs.org/@awesome.me/webawesome/-/webawesome-" + version + ".tgz",
		LocalPath:   "webawesome",
		OutputPath:  trimVendorOutputPath(outputDir),
		Version:     version,
		Type:        "archive",
		ExtractPath: "package/dist-cdn",
	}
	if version == "3.5.0" {
		asset.Integrity = "sha512-/hJOe5vsKu9GejyTB3xFyQvvGRzXCLqdOGtBa4a+ifDNPRwzQLR3bzxcEpJsLmVfOhhem1XGbyOD9cMwefuAlA==" // pragma: allowlist secret -- npm registry SRI hash
	}
	return asset
}

func trimVendorOutputPath(outputDir string) string {
	outputDir = strings.Trim(outputDir, "/")
	return strings.TrimPrefix(outputDir, "assets/vendor/")
}
