//go:build render_fidelity

package plugins

// This harness compares the native Excalidraw renderer with the official
// exporter running in Chromium. It is the only place Excalidraw rendering
// uses a browser outside an explicit mode = "chromium", and it never runs in
// a normal build or test: it needs `-tags render_fidelity`.
//
//	EXCALIDRAW_FIDELITY_OUT=/tmp/fidelity go test -tags render_fidelity \
//	  -run TestExcalidrawNativeFidelity ./pkg/plugins/
//
// EXCALIDRAW_FIDELITY_UPDATE=1 also rewrites the Chromium reference SVGs in
// pkg/excalidrawsvg/testdata/reference, which the browser-free unit tests use
// as goldens.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/excalidrawsvg"
	"github.com/WaylonWalker/markata/pkg/models"

	"github.com/chromedp/chromedp"
)

var fidelityFontDataPattern = regexp.MustCompile(`url\(data:font/woff2;base64,[A-Za-z0-9+/=]+\)`)

type fidelityCase struct {
	name   string
	source []byte
}

func fidelityCases(t *testing.T) []fidelityCase {
	t.Helper()
	var cases []fidelityCase
	add := func(dir, prefix string, names []string) {
		for _, name := range names {
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			cases = append(cases, fidelityCase{name: prefix + strings.TrimSuffix(name, ".excalidraw"), source: data})
		}
	}
	caseDir := filepath.Join("..", "excalidrawsvg", "testdata", "cases")
	entries, err := os.ReadDir(caseDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".excalidraw") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	add(caseDir, "", names)
	add(filepath.Join("testdata", "excalidraw", "renderer-corpus"), "corpus-", []string{
		"shapes-rough.excalidraw", "text-fonts.excalidraw", "freedraw-frames-groups.excalidraw",
		"embedded-raster-image.excalidraw", "large-unusual-coordinates.excalidraw",
	})
	return cases
}

func TestExcalidrawNativeFidelity(t *testing.T) {
	outDir := os.Getenv("EXCALIDRAW_FIDELITY_OUT")
	if outDir == "" {
		t.Skip("set EXCALIDRAW_FIDELITY_OUT to run the Chromium fidelity comparison")
	}
	update := os.Getenv("EXCALIDRAW_FIDELITY_UPDATE") == "1"
	referenceDir := filepath.Join("..", "excalidrawsvg", "testdata", "reference")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if update {
		if err := os.MkdirAll(referenceDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	config := models.NewExcalidrawConfig()
	config.Mode = excalidrawModeChromium
	var rows []string
	var worst float64
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		created, err := newChromiumExcalidrawRenderer(config, dark)
		if err != nil {
			t.Fatal(err)
		}
		chromium := created.(*chromiumExcalidrawRenderer)
		if err := chromium.ensureBrowser(context.Background()); err != nil {
			t.Fatal(err)
		}
		for _, tc := range fidelityCases(t) {
			reference, err := chromiumReferenceSVG(chromium, tc.source, dark)
			if err != nil {
				t.Fatalf("%s/%s chromium: %v", tc.name, theme, err)
			}
			native, err := excalidrawsvg.Render(tc.source, excalidrawsvg.Options{DarkMode: dark})
			if err != nil {
				t.Fatalf("%s/%s native: %v", tc.name, theme, err)
			}
			if update && !strings.HasPrefix(tc.name, "corpus-large") {
				stripped := fidelityFontDataPattern.ReplaceAll(reference, []byte("url(data:font/woff2;base64,)"))
				if err := os.WriteFile(filepath.Join(referenceDir, tc.name+"."+theme+".svg"), stripped, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			refPNG, err := rasterizeSVG(chromium, reference)
			if err != nil {
				t.Fatalf("%s/%s rasterize reference: %v", tc.name, theme, err)
			}
			natPNG, err := rasterizeSVG(chromium, native.SVG)
			if err != nil {
				t.Fatalf("%s/%s rasterize native: %v", tc.name, theme, err)
			}
			metrics, sheet := comparePNGs(refPNG, natPNG)
			if err := os.WriteFile(filepath.Join(outDir, tc.name+"."+theme+".png"), sheet, 0o644); err != nil {
				t.Fatal(err)
			}
			_ = os.WriteFile(filepath.Join(outDir, tc.name+"."+theme+".reference.svg"), reference, 0o644)
			_ = os.WriteFile(filepath.Join(outDir, tc.name+"."+theme+".native.svg"), native.SVG, 0o644)
			worst = math.Max(worst, metrics.mismatch)
			rows = append(rows, fmt.Sprintf("%-34s %-5s %6dx%-5d identical=%7.3f%% mismatch>40=%7.4f%% mean_abs=%.5f svg_ref=%d svg_native=%d",
				tc.name, theme, metrics.width, metrics.height, metrics.identical*100, metrics.mismatch*100, metrics.meanAbs, len(reference), len(native.SVG)))
		}
		if err := chromium.Close(); err != nil {
			t.Fatal(err)
		}
	}
	report := strings.Join(rows, "\n") + fmt.Sprintf("\nworst mismatch>40: %.4f%%\n", worst*100)
	_ = os.WriteFile(filepath.Join(outDir, "report.txt"), []byte(report), 0o644)
	t.Log("\n" + report)
}

// chromiumReferenceSVG runs the bundled official exporter directly. It skips
// Markata's scene gate so the comparison also covers embedded images.
func chromiumReferenceSVG(r *chromiumExcalidrawRenderer, source []byte, dark bool) ([]byte, error) {
	var scene map[string]any
	if err := json.Unmarshal(source, &scene); err != nil {
		return nil, err
	}
	literal, err := json.Marshal(string(source))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(r.browserCtx, 60*time.Second)
	defer cancel()
	script := "window.markataRenderExcalidrawSvg(JSON.parse(" + string(literal) + ")," + fmt.Sprint(dark) + ")"
	svg, err := chromedp.Run(ctx, chromedp.Evaluate[string](script, chromedp.EvalAwaitPromise))
	if err != nil {
		return nil, err
	}
	return inlineExcalidrawSVGFonts([]byte(strings.TrimSpace(svg)))
}

func rasterizeSVG(r *chromiumExcalidrawRenderer, svg []byte) ([]byte, error) {
	tab, cancel := chromedp.NewContext(r.browserCtx)
	defer cancel()
	ctx, timeout := context.WithTimeout(tab, 60*time.Second)
	defer timeout()
	dataURL := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svg)
	setup := `(async () => {
	  document.documentElement.style.background = '#ffffff';
	  document.body.style.margin = '0';
	  document.body.innerHTML = '';
	  const img = document.createElement('img');
	  img.id = 'subject';
	  img.style.display = 'block';
	  img.src = ` + "`" + dataURL + "`" + `;
	  document.body.appendChild(img);
	  await img.decode();
	  await document.fonts.ready;
	  return [img.naturalWidth, img.naturalHeight];
	})()`
	if _, err := chromedp.Run(ctx, chromedp.Navigate("about:blank")); err != nil {
		return nil, err
	}
	size, err := chromedp.Run(ctx, chromedp.Evaluate[[]float64](setup, chromedp.EvalAwaitPromise))
	if err != nil {
		return nil, err
	}
	if len(size) != 2 || size[0] <= 0 || size[1] <= 0 {
		return nil, fmt.Errorf("image did not decode: %v", size)
	}
	width, height := int64(math.Ceil(size[0])), int64(math.Ceil(size[1]))
	if width > 4000 {
		height = height * 4000 / width
		width = 4000
	}
	if _, err := chromedp.Run(ctx, chromedp.EmulateViewport(width, height)); err != nil {
		return nil, err
	}
	return chromedp.Run(ctx, chromedp.CaptureScreenshot())
}

type pixelMetrics struct {
	width, height int
	identical     float64
	mismatch      float64
	meanAbs       float64
}

func comparePNGs(referencePNG, nativePNG []byte) (pixelMetrics, []byte) {
	ref, _ := png.Decode(bytes.NewReader(referencePNG))
	nat, _ := png.Decode(bytes.NewReader(nativePNG))
	width := max(ref.Bounds().Dx(), nat.Bounds().Dx())
	height := max(ref.Bounds().Dy(), nat.Bounds().Dy())
	sheet := image.NewRGBA(image.Rect(0, 0, width*3+20, height))
	draw.Draw(sheet, sheet.Bounds(), &image.Uniform{color.RGBA{128, 128, 128, 255}}, image.Point{}, draw.Src)
	draw.Draw(sheet, image.Rect(0, 0, width, height), ref, ref.Bounds().Min, draw.Src)
	draw.Draw(sheet, image.Rect(width+10, 0, width*2+10, height), nat, nat.Bounds().Min, draw.Src)
	at := func(img image.Image, x, y int) (int, int, int) {
		if !(image.Point{x, y}.In(img.Bounds())) {
			return 255, 255, 255
		}
		r, g, b, _ := img.At(x, y).RGBA()
		return int(r >> 8), int(g >> 8), int(b >> 8)
	}
	var identical, mismatch int
	var total float64
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r1, g1, b1 := at(ref, x, y)
			r2, g2, b2 := at(nat, x, y)
			d := max(abs(r1-r2), abs(g1-g2), abs(b1-b2))
			total += float64(abs(r1-r2)+abs(g1-g2)+abs(b1-b2)) / (3 * 255)
			c := color.RGBA{255, 255, 255, 255}
			if d == 0 {
				identical++
			} else if d > 40 {
				mismatch++
				c = color.RGBA{220, 0, 0, 255}
			} else {
				c = color.RGBA{255, 200, 200, 255}
			}
			sheet.Set(width*2+20+x, y, c)
		}
	}
	n := float64(width * height)
	var out bytes.Buffer
	_ = png.Encode(&out, sheet)
	return pixelMetrics{width: width, height: height, identical: float64(identical) / n, mismatch: float64(mismatch) / n, meanAbs: total / n}, out.Bytes()
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
