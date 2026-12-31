//go:build !js

package plugins

import (
	"html"
	"strings"
	"sync"
	"testing"

	"github.com/WaylonWalker/markata/pkg/diagnostics"
	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

func TestNativeMermaidBackend_SVGAndTheme(t *testing.T) {
	cfg := models.NewMermaidConfig()
	cfg.Mode = mermaidModeGo
	cfg.GoConfig.FontFamily = "DejaVu Sans"
	cfg.GoConfig.FontSize = 19
	colors := &mermaidPaletteColors{
		Background: "#10241b", Surface: "#184a35",
		TextColor: "#f7fff8", Accent: "#82eac2",
	}
	renderer, err := newMermaidRenderer(cfg, colors)
	if err != nil {
		t.Fatal(err)
	}
	defer renderer.close()
	svg, err := renderer.render("flowchart LR\n  A[Load] --> B[Serve]")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<svg", "Load", "Serve", "#f7fff8", "#82eac2", "DejaVu Sans"} {
		if !strings.Contains(svg, want) {
			t.Fatalf("SVG missing %q: %s", want, svg)
		}
	}
	if strings.Contains(svg, "<script") {
		t.Fatal("native SVG must not ship script")
	}
}

func TestNativeMermaidBackend_InvalidSyntaxIsError(t *testing.T) {
	cfg := models.NewMermaidConfig()
	cfg.Mode = mermaidModeGo
	renderer, err := newMermaidRenderer(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = renderer.render("not a mermaid diagram\nA->B"); err == nil {
		t.Fatal("unexpected success for unsupported Mermaid input")
	}
}

func TestNativeMermaidBackend_ConcurrentPalettesStayIsolated(t *testing.T) {
	a := &mermaidPaletteColors{Background: "#080c0a", Surface: "#114422", TextColor: "#fff8dd", Accent: "#71df80"}
	b := &mermaidPaletteColors{Background: "#fdf8fc", Surface: "#fff3f9", TextColor: "#222244", Accent: "#ae158c"}
	cfg := models.NewMermaidConfig()
	cfg.Mode = mermaidModeGo
	renderA := newNativeMermaidRenderer(cfg, a)
	renderB := newNativeMermaidRenderer(cfg, b)
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			renderer, color := renderA, "#fff8dd"
			if i%2 == 1 {
				renderer, color = renderB, "#222244"
			}
			svg, err := renderer.render("flowchart LR\n A[Start] --> B[End]")
			if err != nil {
				t.Errorf("render: %v", err)
				return
			}
			if !strings.Contains(svg, color) {
				t.Errorf("palette leaked: wanted %s", color)
			}
		}(i)
	}
	wg.Wait()
}

func TestRenderStandalone_NativeMermaidNoClientLibrary(t *testing.T) {
	text := "```mermaid\nflowchart LR\n  A[Load] --> B[Serve]\n```"
	result, err := RenderStandalone(text, StandaloneOptions{MermaidMode: "go"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Features["mermaid"] || !strings.Contains(result.HTML, "<svg") {
		t.Fatalf("native Mermaid not embedded: %+v", result)
	}
	if !strings.Contains(result.HTML, "Load") {
		t.Fatal("diagram lost source label")
	}
	for _, asset := range result.Assets {
		if strings.Contains(asset.ID, "mermaid.min.js") {
			t.Fatalf("native SVG should not ship Mermaid JS: %s", asset.ID)
		}
	}
	if result.BodyEndHTML != "" {
		t.Fatalf("native diagram unexpectedly requires JS: %q", result.BodyEndHTML)
	}
	if !strings.Contains(result.HeadHTML, "mermaid.css") {
		t.Fatalf("native diagram should use Mermaid presentation CSS: %s", result.HeadHTML)
	}
}

func TestRenderStandalone_NativeMermaidRejectsUnknownMode(t *testing.T) {
	if _, err := RenderStandalone("# Plain", StandaloneOptions{MermaidMode: "not-real"}); err == nil {
		t.Fatal("unexpected success for unsupported standalone Mermaid mode")
	}
}

func TestNativeMermaidBackend_FamiliesAndMalformedInput(t *testing.T) {
	cfg := models.NewMermaidConfig()
	cfg.Mode = mermaidModeGo
	renderer, err := newMermaidRenderer(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"flowchart": "flowchart TD\n A[Start] --> B[End]",
		"sequence":  "sequenceDiagram\n Alice->>Bob: Hello",
		"class":     "classDiagram\n class Person {\n +String name\n }",
		"state":     "stateDiagram-v2\n [*] --> Active",
		"er":        "erDiagram\n CUSTOMER ||--o{ ORDER : places",
		"pie":       "pie\n \"Cats\" : 4\n \"Dogs\" : 3",
		"gitgraph":  "gitGraph\n commit\n branch dev\n commit",
		"mindmap":   "mindmap\n root((idea))\n  Design",
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			svg, err := renderer.render(source)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(svg, "<svg") {
				t.Fatal("missing svg element")
			}
		})
	}
	if _, err = renderer.render("absolutely-not-a-mermaid-diagram"); err == nil {
		t.Fatal("invalid syntax succeeded")
	}
}

// The native library is the default on native targets, not just an opt-in mode.
func TestRenderStandalone_DefaultsToNativeMermaid(t *testing.T) {
	result, err := RenderStandalone("```mermaid\nflowchart LR\n A[Load] --> B[Serve]\n```", StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Features["mermaid"] || !strings.Contains(result.HTML, "<svg") {
		t.Fatalf("default Mermaid should render SVG: %+v", result)
	}
	for _, asset := range result.Assets {
		if strings.Contains(asset.ID, "mermaid.min.js") {
			t.Fatalf("default native rendering loaded browser Mermaid: %s", asset.ID)
		}
	}
}

// A site's explicit choice still overrides the native default.
func TestRenderStandalone_SiteConfigOverridesDefaultMermaid(t *testing.T) {
	cfg := &models.Config{Extra: map[string]interface{}{
		"mermaid": map[string]interface{}{"mode": "client"},
	}}
	result, err := RenderStandalone("```mermaid\nflowchart LR\n A --> B\n```", StandaloneOptions{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.HTML, "<pre class=\"mermaid\">") {
		t.Fatalf("explicit client mode not honored: %s", result.HTML)
	}
}

func TestNativeMermaidPaletteCSS_LiveThemeWithoutMutatingLabels(t *testing.T) {
	palette := &mermaidPaletteColors{
		Background: "#102030",
		Surface:    "#203040",
		TextColor:  "#f0e0d0",
		Accent:     "#aabbcc",
	}
	original := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect fill="#203040" stroke="#aabbcc"/><text fill="#f0e0d0">A #203040 label</text></svg>`)
	svg := nativeMermaidPaletteCSS(original, palette)
	for _, want := range []string{
		`fill="var(--color-surface, #203040)"`,
		`stroke="var(--color-primary, #aabbcc)"`,
		`fill="var(--color-text, #f0e0d0)"`,
		`>A #203040 label</text>`,
	} {
		if !strings.Contains(string(svg), want) {
			t.Fatalf("missing %q from %s", want, svg)
		}
	}
	if err := validateNativeMermaidSVG(svg); err != nil {
		t.Fatalf("CSS variable SVG should remain safe: %v", err)
	}
}

// Regression for #2425: Mermaid.js accepts square brackets inside a
// double-quoted node label, so the native renderer must too.
func TestNativeMermaidBackend_QuotedLabelsAcceptBrackets(t *testing.T) {
	cfg := models.NewMermaidConfig()
	cfg.Mode = mermaidModeGo
	renderer, err := newMermaidRenderer(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer renderer.close()
	svg, err := renderer.render("flowchart LR\n    A[\"[[markata-go.feeds]]\"] --> B[\"HTML [x]\"]\n    B --> C(\"f(x) [y]\")")
	if err != nil {
		t.Fatalf("quoted label with delimiters rejected: %v", err)
	}
	for _, want := range []string{"[[markata-go.feeds]]", "HTML [x]", "f(x) [y]"} {
		if !strings.Contains(svg, want) {
			t.Fatalf("SVG missing label %q: %s", want, svg)
		}
	}
	if strings.ContainsAny(svg, "\ue000\ue001\ue002\ue003\ue004\ue005") {
		t.Fatal("placeholder runes leaked into SVG")
	}
}

// Regression for #2425: a native render error must reach the content
// diagnostics ledger, so the build summary does not report "Errors: 0".
func TestMermaidPlugin_RenderErrorIsContentDiagnostic(t *testing.T) {
	m := lifecycle.NewManager()
	m.SetConfig(&lifecycle.Config{Extra: map[string]interface{}{}})
	path := "posts/broken.md"
	m.ContentLedger().Discover([]string{path})
	// An unknown diagram type falls back to client-side Mermaid with a
	// warning, so use a syntax error go-mermaid cannot parse: it must still
	// fail the build and reach the diagnostics ledger.
	unparsed := "sequenceDiagram\nthis is not a message"
	post := &models.Post{
		Path:        path,
		Content:     "Intro\n\n```mermaid\n" + unparsed + "\n```\n",
		ArticleHTML: `<pre><code class="language-mermaid">` + html.EscapeString(unparsed) + `</code></pre>`,
	}
	m.SetPosts([]*models.Post{post})
	p := NewMermaidPlugin()
	p.config.Mode = mermaidModeGo
	// A failed diagram stays a non-critical Render error, as before.
	if err := p.Render(m); err == nil {
		t.Fatal("Render() error = nil, want the diagram render error")
	}

	snapshot := m.ContentDiagnostics()
	if snapshot.Summary.Errors != 1 {
		t.Fatalf("summary errors = %d, want 1", snapshot.Summary.Errors)
	}
	var found bool
	for _, entry := range snapshot.Entries {
		for _, issue := range entry.Diagnostics {
			if issue.Code == diagnostics.ReasonMermaidRenderError && issue.File == path {
				found = true
				if issue.Range.StartLine != 2 {
					t.Errorf("issue line = %d, want 2 (0-based fence line)", issue.Range.StartLine)
				}
				if !strings.Contains(issue.Message, "Mermaid") {
					t.Errorf("issue message lacks context: %q", issue.Message)
				}
			}
		}
	}
	if !found {
		t.Fatalf("no %s diagnostic recorded: %+v", diagnostics.ReasonMermaidRenderError, snapshot.Entries)
	}
}

// Fences inside lists, admonitions and blockquotes are indented by more than
// three spaces or prefixed by ">", and must still be located.
func TestMermaidFenceLine_IndentedContainers(t *testing.T) {
	post := &models.Post{
		RawFrontmatter: "title: x",
		Content: "Intro\n\n- item\n\n    ```mermaid\n    graph TD\n    ```\n\n" +
			"!!! note\n\n        ```mermaid\n        graph TD\n        ```\n\n> ```mermaid\n> graph TD\n> ```\n",
	}
	for index, want := range map[int]int{1: 3 + 4, 2: 3 + 10, 3: 3 + 14} {
		if got := mermaidFenceLine(post, index); got != want {
			t.Errorf("diagram %d: line %d, want %d", index, got, want)
		}
	}
}

func TestNativeMermaidBackend_SequenceCriticalOption(t *testing.T) {
	renderer := newNativeMermaidRenderer(models.NewMermaidConfig(), nil)
	svg, err := renderer.render("sequenceDiagram\n  critical Connect\n    A->>B: x\n  option Fail\n    A->>B: y\n  end")
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Connect", "Fail"} {
		if !strings.Contains(svg, label) {
			t.Errorf("sequence frame missing label %q", label)
		}
	}
}
