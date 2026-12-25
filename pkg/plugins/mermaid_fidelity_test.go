//go:build render_fidelity

package plugins

// TestMermaidNativeCoverageSheet renders each coverage fixture with the
// native renderer and with Mermaid.js in Chromium, and writes side-by-side
// PNGs. It documents which native diagram types are simplified. Run with
//
//	MERMAID_FIDELITY_OUT=/tmp/mermaid go test -tags render_fidelity \
//	  -run TestMermaidNativeCoverageSheet ./pkg/plugins/

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestMermaidNativeCoverageSheet(t *testing.T) {
	outDir := os.Getenv("MERMAID_FIDELITY_OUT")
	if outDir == "" {
		t.Skip("set MERMAID_FIDELITY_OUT to compare native Mermaid with Mermaid.js")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := models.NewMermaidConfig()
	config.UseCSSVariables = false
	native := newNativeMermaidRenderer(config, nil)
	chromeConfig := config
	chromeConfig.Mode = mermaidModeChromium
	created, err := newMermaidRenderer(chromeConfig, nil)
	if err != nil {
		t.Fatal(err)
	}
	chrome := created.(*chromiumRenderer)
	defer chrome.close()

	excalidrawConfig := models.NewExcalidrawConfig()
	excalidrawConfig.Mode = excalidrawModeChromium
	rasterRenderer, err := newChromiumExcalidrawRenderer(excalidrawConfig, false)
	if err != nil {
		t.Fatal(err)
	}
	raster := rasterRenderer.(*chromiumExcalidrawRenderer)
	defer raster.Close()
	if err := raster.ensureBrowser(context.Background()); err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(nativeMermaidCoverageFixtures))
	for name := range nativeMermaidCoverageFixtures {
		names = append(names, name)
	}
	sort.Strings(names)
	var rows []string
	for _, name := range names {
		source := nativeMermaidCoverageFixtures[name]
		nativeSVG, nativeErr := native.render(source)
		jsSVG, jsErr := chrome.render(source)
		row := fmt.Sprintf("%-13s native_err=%v mermaidjs_err=%v", name, nativeErr != nil, jsErr != nil)
		if jsErr != nil {
			row += " (" + strings.SplitN(jsErr.Error(), "\n", 2)[0] + ")"
		}
		rows = append(rows, row)
		if nativeErr != nil || jsErr != nil {
			continue
		}
		jsSVG = strings.Replace(jsSVG, "<svg ", `<svg xmlns="http://www.w3.org/2000/svg" `, 1)
		a, errA := rasterizeSVG(raster, []byte(jsSVG))
		b, errB := rasterizeSVG(raster, []byte(nativeSVG))
		if errA != nil || errB != nil {
			t.Logf("%s rasterize: %v %v", name, errA, errB)
			continue
		}
		_, sheet := comparePNGs(a, b)
		_ = os.WriteFile(filepath.Join(outDir, name+".png"), sheet, 0o644)
	}
	_ = os.WriteFile(filepath.Join(outDir, "report.txt"), []byte(strings.Join(rows, "\n")+"\n"), 0o644)
	t.Log("\n" + strings.Join(rows, "\n"))
}
