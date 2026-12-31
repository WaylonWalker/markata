package cmd

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/WaylonWalker/markata/pkg/plugins"
	"github.com/WaylonWalker/markata/pkg/visualizations"
)

// TestDefaultBuildNeverLaunchesBrowser is the guard for the browser-free
// default: a full build with the default configuration renders Mermaid
// (including a diagram type the native renderer cannot draw) and Excalidraw
// (with and without an editor-cached SVG) without starting or probing a
// browser. Chromium must stay an explicit mode = "chromium" opt-in.
func TestDefaultBuildNeverLaunchesBrowser(t *testing.T) {
	var launches []string
	var mu sync.Mutex
	restore := plugins.ObserveBrowserLaunchesForTesting(func(component string) {
		mu.Lock()
		defer mu.Unlock()
		launches = append(launches, component)
	})
	defer restore()
	// No browser or mmdc is reachable through PATH either.
	t.Setenv("PATH", t.TempDir())

	var logs bytes.Buffer
	previousOutput := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previousOutput)

	site := t.TempDir()
	configPath := filepath.Join(site, "markata-go.toml")
	writeTestFile(t, configPath, "[markata-go]\ntitle = \"Browser-free\"\nurl = \"https://example.com\"\n")
	writeTestFile(t, filepath.Join(site, "diagrams.md"), "---\ntitle: Diagrams\nslug: diagrams\n---\n\n"+
		"```mermaid\nflowchart LR\n  Start --> Done\n```\n\n"+
		"```mermaid\nsequenceDiagram\n  Alice->>Bob: Hello\n```\n\n"+
		"```mermaid\npie title Pets\n  \"Dogs\" : 3\n  \"Cats\" : 2\n```\n\n"+
		"```mermaid\nclassDiagram-v2\n  class Database\n  note \"Database <b>main</b>\"\n```\n\n"+
		"```mermaid\narchitecture-beta\n  service db(database)[ArchDB]\n```\n")

	uncached := `{"type":"excalidraw","version":2,"elements":[` +
		`{"id":"box","type":"rectangle","x":0,"y":0,"width":160,"height":80,"seed":7,"backgroundColor":"#a5d8ff","fillStyle":"hachure"},` +
		`{"id":"label","type":"text","x":10,"y":90,"width":140,"height":25,"text":"Native <scene>","fontSize":20,"fontFamily":5}` +
		`],"appState":{},"files":{}}`
	cachedScene := `{"type":"excalidraw","version":2,"elements":[{"id":"cached-text","type":"text","x":0,"y":0,"width":80,"height":25,"text":"From cache","fontSize":20,"fontFamily":5}],"appState":{},"files":{}}`
	const cachedMarker = `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect id="markata-cached-marker" width="40" height="20"/></svg>`
	cached := withEditorArtifact(t, cachedScene, cachedMarker, "dark")
	writeTestFile(t, filepath.Join(site, "scenes.md"), "---\ntitle: Scenes\nslug: scenes\n---\n\n"+
		"```excalidraw\n"+uncached+"\n```\n\n```excalidraw\n"+cached+"\n```\n")

	manager, err := createManager(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.Run(); err != nil {
		t.Fatalf("default build failed without a browser: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(launches) > 0 {
		t.Fatalf("default build started or probed a browser: %v", launches)
	}

	output := manager.Config().OutputDir
	diagrams := readTestFile(t, filepath.Join(output, "diagrams", "index.html"))
	const staticBlock = `<figure class="mermaid" data-markata-mermaid-static>`
	if got := strings.Count(diagrams, staticBlock); got != 4 {
		t.Errorf("want 4 server-rendered Mermaid SVGs marked static, got %d", got)
	}
	if !strings.Contains(diagrams, `data-markata-mermaid-fallback="client"`) || !strings.Contains(diagrams, "Database &lt;b&gt;main&lt;/b&gt;") {
		t.Error("unsupported diagram did not fall back to an escaped client-side Mermaid block")
	}
	if strings.Contains(diagrams, "Database <b>main</b>") {
		t.Error("client fallback emitted unescaped diagram source")
	}
	var architectureRendered bool
	for _, fragment := range strings.Split(diagrams, staticBlock)[1:] {
		figure, _, ok := strings.Cut(fragment, "</figure>")
		if ok && strings.Contains(figure, "<svg") && strings.Contains(figure, ">ArchDB<") {
			architectureRendered = true
		}
	}
	if !architectureRendered {
		t.Error("architecture diagram did not render as a static SVG")
	}
	warning := logs.String()
	for _, want := range []string{"diagrams.md", `"classDiagram-v2" diagram`, `mode = "chromium"`, "client-side"} {
		if !strings.Contains(warning, want) {
			t.Errorf("fallback warning is missing %q:\n%s", want, warning)
		}
	}

	scenes := readTestFile(t, filepath.Join(output, "scenes", "index.html"))
	if strings.Count(scenes, `<figure class="markata-visualization">`) != 2 {
		t.Fatalf("want two static Excalidraw figures:\n%s", scenes)
	}
	svgs, err := filepath.Glob(filepath.Join(output, "assets", "visualizations", "*.svg"))
	if err != nil || len(svgs) != 2 {
		t.Fatalf("want two published Excalidraw SVGs, got %v (%v)", svgs, err)
	}
	var sawCached, sawNative bool
	for _, path := range svgs {
		svg := readTestFile(t, path)
		sawCached = sawCached || strings.Contains(svg, "markata-cached-marker")
		sawNative = sawNative || (strings.Contains(svg, `stroke-linecap="round"`) && strings.Contains(svg, "Native &lt;scene&gt;"))
	}
	if !sawCached || !sawNative {
		t.Errorf("cached artifact used = %t, native render used = %t; want both", sawCached, sawNative)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// withEditorArtifact embeds an editor SVG artifact the way the workbench's
// Apply does, fingerprinted against the canonical scene JSON.
func withEditorArtifact(t *testing.T, scene, svg, theme string) string {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(scene))
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		t.Fatal(err)
	}
	var canonical bytes.Buffer
	encoder := json.NewEncoder(&canonical)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(root); err != nil {
		t.Fatal(err)
	}
	sceneSum := sha256.Sum256(bytes.TrimSuffix(canonical.Bytes(), []byte("\n")))
	rendererVersion, err := visualizations.ExcalidrawRendererVersion()
	if err != nil {
		t.Fatal(err)
	}
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write([]byte(svg)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	svgSum := sha256.Sum256([]byte(svg))
	root["_markata"] = map[string]any{"excalidraw_svg": map[string]any{
		"format":           "markata-excalidraw-svg-v1",
		"source_sha256":    hex.EncodeToString(sceneSum[:]),
		"renderer_version": rendererVersion,
		"theme":            theme,
		"options":          "padding=20;fonts=inline-local-woff2;svg=1",
		"encoding":         "gzip+base64",
		"svg_sha256":       hex.EncodeToString(svgSum[:]),
		"svg":              base64.StdEncoding.EncodeToString(compressed.Bytes()),
	}}
	encoded, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

// TestChromiumModeIsAnExplicitOptIn is the negative control for the guard
// above: selecting mode = "chromium" does reach the browser path, so the
// observer would catch a default path that started one.
func TestChromiumModeIsAnExplicitOptIn(t *testing.T) {
	var launches []string
	var mu sync.Mutex
	restore := plugins.ObserveBrowserLaunchesForTesting(func(component string) {
		mu.Lock()
		defer mu.Unlock()
		launches = append(launches, component)
	})
	defer restore()
	t.Setenv("PATH", t.TempDir())

	site := t.TempDir()
	configPath := filepath.Join(site, "markata-go.toml")
	writeTestFile(t, configPath, "[markata-go]\ntitle = \"Opt-in\"\n\n[markata-go.excalidraw]\nmode = \"chromium\"\nbrowser_path = \"/nonexistent/chromium\"\n")
	writeTestFile(t, filepath.Join(site, "scene.md"), "---\ntitle: Scene\n---\n\n```excalidraw\n"+
		`{"type":"excalidraw","version":2,"elements":[{"id":"r","type":"rectangle","x":0,"y":0,"width":10,"height":10}],"appState":{},"files":{}}`+
		"\n```\n")
	manager, err := createManager(configPath)
	if err != nil {
		t.Fatal(err)
	}
	err = manager.Run()
	mu.Lock()
	defer mu.Unlock()
	if err == nil && len(launches) == 0 {
		t.Fatal("explicit chromium mode neither reached the browser path nor reported a missing browser")
	}
	if err != nil && !strings.Contains(err.Error(), "Chrome or Chromium") {
		t.Fatalf("chromium mode error = %v, want an actionable missing-browser error", err)
	}
}
