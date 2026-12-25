package models

const defaultExcalidrawMode = "auto"

// ExcalidrawConfig configures static rendering of Excalidraw code fences.
type ExcalidrawConfig struct {
	// Mode selects how scenes become static SVG: "auto" (default) reuses a
	// matching editor artifact and otherwise renders natively in Go;
	// "cached" requires an editor artifact; "native" always renders in Go;
	// "chromium" is the explicit opt-in browser compatibility renderer.
	// Only "chromium" starts a browser.
	Mode     string                   `json:"mode" yaml:"mode" toml:"mode"`
	Enabled  bool                     `json:"enabled" yaml:"enabled" toml:"enabled"`
	Chromium ExcalidrawChromiumConfig `json:"chromium" yaml:"chromium" toml:"chromium"`
}

// ExcalidrawChromiumConfig configures the local browser used for SVG export.
type ExcalidrawChromiumConfig struct {
	BrowserPath string `json:"browser_path" yaml:"browser_path" toml:"browser_path"`
	Timeout     int    `json:"timeout" yaml:"timeout" toml:"timeout"`
	NoSandbox   bool   `json:"no_sandbox" yaml:"no_sandbox" toml:"no_sandbox"`
}

// NewExcalidrawConfig returns defaults for the static Excalidraw renderer.
func NewExcalidrawConfig() ExcalidrawConfig {
	return ExcalidrawConfig{
		Mode:    defaultExcalidrawMode,
		Enabled: true,
		Chromium: ExcalidrawChromiumConfig{
			Timeout: 30,
		},
	}
}
