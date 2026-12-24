package plugins

import (
	"bytes"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/palettes"
)

// TestPaletteCSS_OnPrimaryReadableForEveryBuiltinPalette checks
// --color-on-primary against --color-primary for every shipped palette, light
// and dark. .btn--primary used a fixed white label: 1.9:1 on ayu-dark
// (spec/spec/THEMES.md, Contrast Guarantees).
func TestPaletteCSS_OnPrimaryReadableForEveryBuiltinPalette(t *testing.T) {
	loader := palettes.NewLoader()
	p := NewPaletteCSSPlugin()
	names := palettes.BuiltinNames()
	if len(names) == 0 {
		t.Fatal("no built-in palettes")
	}
	for _, name := range names {
		palette, err := loader.Load(name)
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		accent := palette.Resolve("accent")
		if accent == "" {
			continue
		}
		var buf bytes.Buffer
		p.writePaletteVariablesIndented(&buf, palette, "")
		onPrimary := cssVariable(buf.String(), "--color-on-primary")
		if onPrimary == "" {
			t.Errorf("%s: --color-on-primary missing", name)
			continue
		}
		ratio, err := palettes.ContrastRatioFromHex(onPrimary, accent)
		if err != nil || ratio < 4.5 {
			t.Errorf("%s: on-primary %s on %s = %.2f:1, want at least 4.5", name, onPrimary, accent, ratio)
		}
	}
}

// TestPaletteCSS_PublishesThemeColorBackgrounds checks the static
// theme-color inputs: the effective light and dark page backgrounds.
func TestPaletteCSS_PublishesThemeColorBackgrounds(t *testing.T) {
	m := lifecycle.NewManager()
	m.SetConfig(&lifecycle.Config{
		OutputDir: t.TempDir(),
		Extra: map[string]interface{}{
			"theme": models.ThemeConfig{Name: "default", Palette: "catppuccin-latte", PaletteDark: "catppuccin-mocha"},
		},
	})
	if err := NewPaletteCSSPlugin().Configure(m); err != nil {
		t.Fatal(err)
	}
	extra := m.Config().Extra
	loader := palettes.NewLoader()
	for key, name := range map[string]string{"palette_light_background": "catppuccin-latte", "palette_dark_background": "catppuccin-mocha"} {
		palette, err := loader.Load(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := extra[key], palette.Resolve("bg-primary"); got != want {
			t.Errorf("%s = %v, want %s", key, got, want)
		}
	}
}

func cssVariable(css, name string) string {
	start := bytes.Index([]byte(css), []byte(name+": "))
	if start < 0 {
		return ""
	}
	rest := css[start+len(name)+2:]
	end := bytes.IndexByte([]byte(rest), ';')
	if end < 0 {
		return ""
	}
	return rest[:end]
}
