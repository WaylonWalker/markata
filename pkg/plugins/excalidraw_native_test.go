package plugins

import (
	"context"
	"encoding/base64"
	"html"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/visualizations"
)

const testExcalidrawRectScene = `{"type":"excalidraw","version":2,"elements":[{"id":"r","type":"rectangle","x":0,"y":0,"width":120,"height":60,"seed":5,"backgroundColor":"#a5d8ff","fillStyle":"hachure"}],"appState":{},"files":{}}`

func testExcalidrawImageScene() string {
	png := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	return `{"type":"excalidraw","version":2,"elements":[{"id":"i","type":"image","x":0,"y":0,"width":40,"height":30,"fileId":"f","scale":[1,1]}],` +
		`"appState":{},"files":{"f":{"id":"f","mimeType":"image/png","dataURL":"data:image/png;base64,` + png + `"}}}`
}

func TestExcalidrawAutoMode_RendersNativelyWithoutArtifact(t *testing.T) {
	var launches []string
	restore := ObserveBrowserLaunchesForTesting(func(component string) { launches = append(launches, component) })
	defer restore()
	renderer, err := newExcalidrawRenderer(models.NewExcalidrawConfig(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer renderer.Close()
	var pipeline visualizations.Pipeline
	asset, err := pipeline.Compile(context.Background(), renderer, visualizations.Request{Source: testExcalidrawRectScene})
	if err != nil {
		t.Fatalf("auto mode without an artifact error = %v, want a native render", err)
	}
	if !strings.Contains(string(asset.SVG), `stroke-linecap="round"`) || !strings.Contains(string(asset.SVG), `filter="invert(93%) hue-rotate(180deg)"`) {
		t.Fatalf("auto mode output is not the native dark-theme render: %s", asset.SVG)
	}
	if len(launches) > 0 {
		t.Fatalf("auto mode started a browser: %v", launches)
	}
}

func TestExcalidrawAutoMode_PrefersMatchingArtifact(t *testing.T) {
	cached := newTestCachedExcalidrawRenderer(t, excalidrawModeAuto, true)
	source := withTestExcalidrawArtifact(t, testExcalidrawTextScene, makeTestExcalidrawArtifact(t, cached.rendererVersion))
	renderer, err := newExcalidrawRenderer(models.NewExcalidrawConfig(), true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := renderer.RenderSVG(context.Background(), visualizations.Request{Source: source})
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != testExcalidrawSVG {
		t.Fatalf("auto mode ignored a matching editor artifact: %s", got)
	}
	stale := withTestExcalidrawArtifact(t, strings.Replace(testExcalidrawTextScene, "Flow", "Changed", 1), makeTestExcalidrawArtifact(t, cached.rendererVersion))
	got, err = renderer.RenderSVG(context.Background(), visualizations.Request{Source: stale})
	if err != nil {
		t.Fatalf("auto mode with a stale artifact error = %v, want a native render", err)
	}
	if string(got) == testExcalidrawSVG || !strings.Contains(string(got), "Changed") {
		t.Fatalf("auto mode reused a stale artifact instead of rendering natively")
	}
}

func TestExcalidrawModes_EmbeddedImages(t *testing.T) {
	scene := testExcalidrawImageScene()
	article := `<pre><code class="language-excalidraw">` + html.EscapeString(scene) + `</code></pre>`
	for _, tt := range []struct {
		mode    string
		wantErr bool
	}{
		{mode: excalidrawModeNative}, {mode: excalidrawModeAuto}, {mode: excalidrawModeCached, wantErr: true},
	} {
		t.Run(tt.mode, func(t *testing.T) {
			config := models.NewExcalidrawConfig()
			config.Mode = tt.mode
			renderer, err := newExcalidrawRenderer(config, false)
			if err != nil {
				t.Fatal(err)
			}
			defer renderer.Close()
			var pipeline visualizations.Pipeline
			_, assets, err := replaceExcalidrawBlocksForMode(article, excalidrawModeAllowsImages(tt.mode), func(source string) (visualizations.Asset, error) {
				return pipeline.Compile(context.Background(), renderer, visualizations.Request{Source: source})
			}, inlineExcalidrawFigure)
			if tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), "embedded image") {
					t.Fatalf("mode %s error = %v, want an embedded-image error", tt.mode, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("mode %s error = %v", tt.mode, err)
			}
			if len(assets) != 1 || assets[0].Policy != visualizations.SVGPolicyInlineRasterImages {
				t.Fatalf("want one inline-raster asset, got %+v", assets)
			}
			if _, err := visualizations.Publish(t.TempDir(), assets[0]); err != nil {
				t.Fatalf("Publish() rejected the native image asset: %v", err)
			}
			if !strings.Contains(string(assets[0].SVG), "data:image/png;base64,") {
				t.Fatal("embedded image is missing from the SVG")
			}
		})
	}
}

func TestExcalidrawNativeMode_ReportsUnsafeImage(t *testing.T) {
	svgPayload := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	scene := strings.Replace(testExcalidrawImageScene(), `"mimeType":"image/png","dataURL":"data:image/png;base64,`, `"mimeType":"image/svg+xml","dataURL":"data:image/svg+xml;base64,`+svgPayload+`#`, 1)
	config := models.NewExcalidrawConfig()
	config.Mode = excalidrawModeNative
	renderer, err := newExcalidrawRenderer(config, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := renderer.RenderSVG(context.Background(), visualizations.Request{Source: scene}); err == nil || !strings.Contains(err.Error(), "not an allowed raster type") {
		t.Fatalf("native renderer error = %v, want a rejected nested SVG", err)
	}
}

func TestNativeExcalidrawRenderer_DiagnosticsAreHandedOverOnce(t *testing.T) {
	renderer, err := newNativeExcalidrawRenderer(false)
	if err != nil {
		t.Fatal(err)
	}
	approximated := strings.Replace(testExcalidrawRectScene, `"fillStyle":"hachure"`, `"fillStyle":"dots"`, 1)
	for _, source := range []string{approximated, testExcalidrawRectScene} {
		if _, err := renderer.RenderSVG(context.Background(), visualizations.Request{Source: source}); err != nil {
			t.Fatal(err)
		}
	}
	notes := renderer.Diagnostics(approximated)
	if len(notes) != 1 || !strings.Contains(notes[0], "drawn as hachure") {
		t.Fatalf("Diagnostics() = %v, want the fill-style note", notes)
	}
	if again := renderer.Diagnostics(approximated); len(again) != 0 {
		t.Fatalf("second Diagnostics() = %v, want the notes handed over only once", again)
	}
	renderer.mu.Lock()
	defer renderer.mu.Unlock()
	if len(renderer.diagnostics) != 0 {
		t.Fatalf("renderer still holds %d diagnostic entries, want none between renders", len(renderer.diagnostics))
	}
}

func TestExcalidrawAutoMode_ArtifactMustPassStrictPolicy(t *testing.T) {
	cached := newTestCachedExcalidrawRenderer(t, excalidrawModeAuto, true)
	png := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	raster := `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="10"><image href="data:image/png;base64,` + png + `" width="20" height="10"/></svg>`
	if _, err := visualizations.NewSVGAssetWithPolicy([]byte(raster), visualizations.SVGPolicyInlineRasterImages); err != nil {
		t.Fatalf("test artifact must pass the inline-raster policy: %v", err)
	}
	if _, err := visualizations.NewSVGAsset([]byte(raster)); err == nil {
		t.Fatal("test artifact must fail the strict policy")
	}
	source := withTestExcalidrawArtifact(t, testExcalidrawTextScene, makeTestExcalidrawArtifactWithSVG(t, cached.rendererVersion, raster))
	renderer, err := newExcalidrawRenderer(models.NewExcalidrawConfig(), true)
	if err != nil {
		t.Fatal(err)
	}
	got, err := renderer.RenderSVG(context.Background(), visualizations.Request{Source: source})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "<image") || !strings.Contains(string(got), "Flow") {
		t.Fatalf("auto mode used an image-bearing editor artifact instead of rendering natively: %s", got)
	}
}
