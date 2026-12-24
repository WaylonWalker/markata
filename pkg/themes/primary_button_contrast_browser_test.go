package themes_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/plugins"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

// generatedPaletteCSS runs the palette_css plugin with the theme picker on,
// so the stylesheet carries every shipped palette.
func generatedPaletteCSS(t *testing.T, variables map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	m := lifecycle.NewManager()
	m.SetConfig(&lifecycle.Config{OutputDir: dir, Extra: map[string]interface{}{
		"theme": models.ThemeConfig{Name: "default", Palette: "ayu-dark", Variables: variables},
	}})
	if err := plugins.NewPaletteCSSPlugin().Write(m); err != nil {
		t.Fatal(err)
	}
	css, err := os.ReadFile(filepath.Join(dir, "css", "palette.css"))
	if err != nil {
		t.Fatal(err)
	}
	return string(css)
}

func moveMouse(x, y float64) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		_, err := cdp.Call(ctx, target, input.DispatchMouseEvent, input.DispatchMouseEventParams{Type: input.DispatchMouseEventTypeMouseMoved, X: x, Y: y})
		return err
	})
}

// measurePrimaryButton returns, per palette and variant, the rendered label
// contrast of .btn--primary at rest and under a real pointer hover.
const measurePrimaryButton = `(() => {
	const root = document.documentElement, button = document.getElementById("b");
	const raw = getComputedStyle(root).getPropertyValue("--palette-manifest").trim();
	const manifest = raw ? JSON.parse(raw.slice(1, -1).replace(/\\(?!["\\\/bfnrtu])/g, "")) : [{ name: root.dataset.palette, variant: root.dataset.theme }];
	const rgb = s => s.match(/[\d.]+/g).slice(0, 3).map(Number);
	const lum = c => { const f = v => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(c[0]) + 0.7152 * f(c[1]) + 0.0722 * f(c[2]); };
	const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
	return manifest.map(entry => {
		root.dataset.theme = entry.variant; root.dataset.palette = entry.name;
		const style = getComputedStyle(button);
		return { name: entry.name + "/" + entry.variant, ratio: ratio(rgb(style.color), rgb(style.backgroundColor)) };
	});
})()`

// TestPrimaryButton_RenderedLabelContrast_Browser renders .btn--primary with
// the real theme CSS for every shipped palette and checks the label against
// the painted fill, at rest and on hover. White on a light accent measured
// 1.9:1. It also covers a [theme.variables] override of --color-primary,
// which must bring its own readable label color.
func TestPrimaryButton_RenderedLabelContrast_Browser(t *testing.T) {
	h := newVisitorUXHarness(t)
	page := func(css string) string {
		return `<!doctype html><html data-theme="dark" data-palette="ayu-dark"><head>
<link rel="stylesheet" href="/css/main.css"><link rel="stylesheet" href="/css/components.css"><link rel="stylesheet" href="/css/layouts.css">
<style>` + css + `</style><style>*, *::before, *::after { transition: none !important; }</style></head><body>
<a class="btn btn--primary" id="b" href="#" style="position:fixed;left:20px;top:20px">Install Markata</a></body></html>`
	}
	h.fixtures["/all"] = page(generatedPaletteCSS(t, nil))
	h.fixtures["/override"] = page(generatedPaletteCSS(t, map[string]string{"--color-primary": "#ffd700", "--color-primary-dark": "#2a2a72"}))

	type sample struct {
		Name  string  `json:"name"`
		Ratio float64 `json:"ratio"`
	}
	for _, path := range []string{"/all", "/override"} {
		var rest, hover []sample
		if err := chromedp.Do(h.browser,
			emulateMedia(""),
			chromedp.Navigate(h.url(path)),
			moveMouse(600, 500),
			evaluateInto(measurePrimaryButton, &rest),
			moveMouse(40, 30),
			evaluateInto(measurePrimaryButton, &hover),
		); err != nil {
			t.Fatal(err)
		}
		if path == "/all" && len(rest) < 100 {
			t.Fatalf("expected every shipped palette, measured %d", len(rest))
		}
		for label, samples := range map[string][]sample{"rest": rest, "hover": hover} {
			for _, s := range samples {
				if s.Ratio < 4.5 {
					t.Errorf("%s %s %s: label contrast %.2f:1, want at least 4.5", path, label, s.Name, s.Ratio)
				}
			}
		}
	}
}
