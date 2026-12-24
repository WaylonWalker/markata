package plugins

import (
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/palettes"
)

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
