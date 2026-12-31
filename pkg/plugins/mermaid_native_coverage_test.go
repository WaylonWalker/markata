//go:build !js

package plugins

import (
	"errors"
	"fmt"
	"html"
	"log"
	"sort"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"

	gomermaid "github.com/zkrebbekx/go-mermaid"
)

// nativeMermaidCoverageFixtures holds one small diagram per Mermaid type. The
// coverage test records which types the bundled go-mermaid draws natively, so
// a dependency upgrade that adds or drops a type shows up as a test change.
var nativeMermaidCoverageFixtures = map[string]string{
	"flowchart":    "flowchart TD\n  A[Start] --> B{Choice}\n  B -->|yes| C[Done]\n  B -->|no| D[Retry]",
	"sequence":     "sequenceDiagram\n  Alice->>Bob: Hello Bob\n  Bob-->>Alice: Hi Alice\n  Note right of Bob: thinks",
	"class":        "classDiagram\n  class Animal {\n    +String name\n    +eat()\n  }\n  Animal <|-- Duck",
	"state":        "stateDiagram-v2\n  [*] --> Idle\n  Idle --> Running : start\n  Running --> [*]",
	"er":           "erDiagram\n  CUSTOMER ||--o{ ORDER : places\n  ORDER ||--|{ LINEITEM : contains",
	"gantt":        "gantt\n  title Plan\n  dateFormat YYYY-MM-DD\n  section A\n  Task one :a1, 2024-01-01, 3d\n  Task two :after a1, 2d",
	"pie":          "pie title Pets\n  \"Dogs\" : 386\n  \"Cats\" : 85",
	"journey":      "journey\n  title My day\n  section Work\n    Make tea: 5: Me\n    Code: 3: Me, Cat",
	"gitGraph":     "gitGraph\n  commit\n  branch develop\n  commit\n  checkout main\n  merge develop",
	"mindmap":      "mindmap\n  root((Root))\n    Alpha\n      One\n    Beta",
	"timeline":     "timeline\n  title History\n  2002 : LinkedIn\n  2004 : Facebook : Google",
	"quadrant":     "quadrantChart\n  title Reach\n  x-axis Low --> High\n  y-axis Low --> High\n  quadrant-1 Expand\n  Campaign A: [0.3, 0.6]",
	"sankey":       "sankey-beta\n  Agriculture,Bio-conversion,124.7\n  Bio-conversion,Losses,26.8",
	"xychart":      "xychart-beta\n  title Sales\n  x-axis [jan, feb, mar]\n  y-axis Revenue 0 --> 100\n  bar [20, 50, 80]\n  line [20, 50, 80]",
	"block":        "block-beta\n  columns 3\n  a b c\n  d:2 e",
	"requirement":  "requirementDiagram\n  requirement test_req {\n    id: 1\n    text: the test text.\n    risk: high\n    verifymethod: test\n  }\n  element test_entity {\n    type: simulation\n  }\n  test_entity - satisfies -> test_req",
	"c4":           "C4Context\n  title System Context\n  Person(customer, \"Customer\")\n  System(bank, \"Bank\")\n  Rel(customer, bank, \"Uses\")",
	"architecture": "architecture-beta\n  group api(cloud)[API]\n  service db(database)[Database] in api\n  service server(server)[Server] in api\n  db:L -- R:server",
	"kanban":       "kanban\n  Todo\n    [Write docs]\n  Done\n    [Ship it]",
	"packet":       "packet-beta\n  0-15: \"Source Port\"\n  16-31: \"Destination Port\"",
	"radar":        "radar-beta\n  title Team Skills\n  axis speed[\"Speed\"], power[\"Power\"], range[\"Range\"]\n  curve a[\"Team A\"]{80, 60, 90}",
	"treemap":      "treemap-beta\n  title Fruit sales\n  \"Category A\"\n    \"Item A1\": 10\n    \"Item A2\": 20\n  \"Category B\"\n    \"Item B1\": 15\n    \"Item B2\": 25",
	"zenuml":       "zenuml\n  A.SyncMessage\n  A.SyncMessage(with, parameters) {\n    B.nestedSyncMessage()\n    B->C: nested async message\n  }",
	"class-v2":     "classDiagram-v2\n  class Animal",
}

// nativeMermaidCoverageLabels lists text each native SVG must contain.
var nativeMermaidCoverageLabels = map[string][]string{
	"flowchart": {"Start", "Choice", "Done", "Retry", "yes"}, "sequence": {"Alice", "Bob", "Hello Bob", "thinks"},
	"class": {"Animal", "Duck", "name", "eat"}, "state": {"Idle", "Running", "start"}, "er": {"CUSTOMER", "ORDER", "places", "LINEITEM"},
	"gantt": {"Plan", "Task one", "Task two"}, "pie": {"Pets", "Dogs", "Cats"}, "journey": {"My day", "Make tea", "Code", "Work"},
	"gitGraph": {"develop", "main"}, "mindmap": {"Root", "Alpha", "One", "Beta"}, "timeline": {"History", "LinkedIn", "Facebook", "Google"},
	"quadrant": {"Reach", "Expand", "Campaign A"}, "sankey": {"Agriculture", "Bio-conversion", "Losses"}, "xychart": {"Sales", "jan", "Revenue"},
	"block": {">a<", ">e<"}, "requirement": {"test_req", "test_entity", "satisfies"}, "c4": {"Customer", "Bank", "Uses"},
	"architecture": {"API", "Database", "Server"}, "kanban": {"Todo", "Write docs", "Ship it"}, "packet": {"Source Port", "Destination Port"},
	"radar": {"Team Skills", "Speed", "Power"}, "treemap": {"Fruit sales", "Category A", "Category B"}, "zenuml": {"SyncMessage", "nested async message"},
}

// Unsupported keywords are still expected to report ErrUnsupported.
var nativeMermaidUnsupportedTypes = map[string]bool{"class-v2": true}

func TestNativeMermaid_DiagramTypeCoverage(t *testing.T) {
	renderer := newNativeMermaidRenderer(models.NewMermaidConfig(), nil)
	names := make([]string, 0, len(nativeMermaidCoverageFixtures))
	for name := range nativeMermaidCoverageFixtures {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			svg, err := renderer.render(nativeMermaidCoverageFixtures[name])
			if nativeMermaidUnsupportedTypes[name] {
				if !errors.Is(err, gomermaid.ErrUnsupported) {
					t.Fatalf("render error = %v, want go-mermaid ErrUnsupported (update the coverage docs if this type is now supported)", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("native render error = %v", err)
			}
			for _, label := range nativeMermaidCoverageLabels[name] {
				if label != "" && !strings.Contains(svg, label) {
					t.Errorf("native %s SVG is missing %q", name, label)
				}
			}
		})
	}
}

func TestMermaidDiagramType(t *testing.T) {
	tests := map[string]string{
		"architecture-beta\n  group api": "architecture-beta",
		"%% comment\n\nflowchart LR":     "flowchart",
		"---\ntitle: x\n---\ngantt":      "gantt",
		"":                               "unknown",
	}
	for source, want := range tests {
		if got := mermaidDiagramType(source); got != want {
			t.Errorf("mermaidDiagramType(%q) = %q, want %q", source, got, want)
		}
	}
}

// TestMermaidPlugin_GoModeFallsBackToClientWithoutBrowser checks the default
// mode: a diagram go-mermaid cannot draw becomes an escaped client-side block
// with a warning, the other diagrams stay server-rendered SVG that the client
// script skips, and no browser is involved.
func TestMermaidPlugin_GoModeFallsBackToClientWithoutBrowser(t *testing.T) {
	var launches []string
	restore := ObserveBrowserLaunchesForTesting(func(component string) { launches = append(launches, component) })
	defer restore()
	var logs strings.Builder
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)

	p := NewMermaidPlugin()
	if p.config.Mode != mermaidModeGo {
		t.Fatalf("default Mermaid mode = %q, want go", p.config.Mode)
	}
	renderer, err := newMermaidRenderer(p.config, nil)
	if err != nil {
		t.Fatal(err)
	}
	p.renderer = renderer
	// go-mermaid v0.4.3 does not know the classDiagram-v2 keyword; Mermaid.js does.
	unsupported := "classDiagram-v2\n  class Animal\n  note \"<img src=x onerror=alert(1)>\""
	// Architecture is now rendered natively, but the bundled Mermaid.js cannot draw it.
	architecture := "architecture-beta\n  service db(database)[DB]"
	block := func(source string) string {
		return `<pre><code class="language-mermaid">` + html.EscapeString(source) + `</code></pre>`
	}
	post := &models.Post{Path: "posts/arch.md", ArticleHTML: block("flowchart LR\n  A --> B") + block(unsupported) + block(architecture)}
	if err := p.processPost(post); err != nil {
		t.Fatalf("processPost() error = %v, want client fallback", err)
	}
	out := post.ArticleHTML
	if !strings.Contains(out, `<figure class="mermaid" `+mermaidStaticAttr+`>`+"\n<svg") {
		t.Error("server-rendered SVG is not marked static for the client script")
	}
	if !strings.Contains(out, `<pre class="mermaid" `+mermaidClientFallbackAttr+`>`) || !strings.Contains(out, "&lt;img src=x onerror=alert(1)&gt;") {
		t.Errorf("unsupported diagram is not an escaped client fallback block:\n%s", out)
	}
	if strings.Contains(out, "<img src=x") {
		t.Error("client fallback emitted unescaped source")
	}
	if !strings.Contains(out, "import mermaid") && !strings.Contains(out, "mermaid.initialize") {
		t.Error("client fallback did not inject the Mermaid client script")
	}
	if !strings.Contains(out, "data-markata-mermaid-static") {
		t.Error("client script does not skip static SVG blocks")
	}
	warning := logs.String()
	for _, want := range []string{"posts/arch.md", `"classDiagram-v2" diagram`, `mode = "chromium"`} {
		if !strings.Contains(warning, want) {
			t.Errorf("warning is missing %q: %s", want, warning)
		}
	}
	if strings.Contains(out, block(architecture)) || strings.Count(out, `<figure class="mermaid" `+mermaidStaticAttr+`>`) != 2 {
		t.Error("architecture did not render as the second static SVG")
	}
	if strings.Contains(warning, `"architecture-beta" diagram`) {
		t.Error("native architecture unexpectedly fell back")
	}

	// Preserve the no-renderer branch even though architecture is now native.
	// A future layout gap for a type absent from Mermaid.js must remain code.
	p.renderer = fakeNativeMermaidRenderer{err: gomermaid.ErrLayout}
	post = &models.Post{Path: "posts/arch.md", ArticleHTML: block(architecture)}
	if err := p.processPost(post); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(post.ArticleHTML, block(architecture)) || strings.Contains(post.ArticleHTML, mermaidClientFallbackAttr) {
		t.Fatal("architecture layout gap should stay a code block, not a client fallback")
	}
	if !strings.Contains(logs.String(), "published as a code block") {
		t.Error("missing no-renderer warning")
	}
	if len(launches) > 0 {
		t.Fatalf("default Mermaid mode started a browser: %v", launches)
	}
}

// fakeNativeMermaidRenderer stands in for go-mermaid so each error class can
// be checked without depending on which inputs the library rejects.
type fakeNativeMermaidRenderer struct{ err error }

func (f fakeNativeMermaidRenderer) render(string) (string, error) { return "", f.err }
func (fakeNativeMermaidRenderer) close() error                    { return nil }

// TestMermaidPlugin_GoModeFallsBackOnlyForRendererGaps checks the fallback
// decision: an unsupported type or layout gap in go-mermaid falls back to
// client-side Mermaid, while syntax errors, render errors, and sanitizer
// rejections still fail the build.
func TestMermaidPlugin_GoModeFallsBackOnlyForRendererGaps(t *testing.T) {
	var logs strings.Builder
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)

	tests := []struct {
		name         string
		err          error
		wantFallback bool
	}{
		{"unsupported type", fmt.Errorf("native Mermaid: %w", fmt.Errorf("%w: unrecognized diagram type", gomermaid.ErrUnsupported)), true},
		{"layout gap", fmt.Errorf("native Mermaid: %w", fmt.Errorf("%w: nested subgraph", gomermaid.ErrLayout)), true},
		{"syntax error", fmt.Errorf("native Mermaid: %w", fmt.Errorf("%w: line 2 col 3", gomermaid.ErrParse)), false},
		{"render error", fmt.Errorf("native Mermaid: %w", fmt.Errorf("%w: internal panic", gomermaid.ErrRender)), false},
		{"sanitizer rejection", fmt.Errorf("reject unsafe native Mermaid output: %w", errors.New("native Mermaid SVG has an unbalanced element")), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewMermaidPlugin()
			p.renderer = fakeNativeMermaidRenderer{err: tt.err}
			post := &models.Post{Path: "posts/x.md", ArticleHTML: `<pre><code class="language-mermaid">flowchart LR
  A --&gt; B</code></pre>`}
			err := p.processPost(post)
			if tt.wantFallback {
				if err != nil {
					t.Fatalf("processPost() error = %v, want a client fallback", err)
				}
				if !strings.Contains(post.ArticleHTML, mermaidClientFallbackAttr) {
					t.Fatalf("no client fallback block:\n%s", post.ArticleHTML)
				}
				return
			}
			var renderErr *models.MermaidRenderError
			if !errors.As(err, &renderErr) {
				t.Fatalf("processPost() error = %v, want a MermaidRenderError build failure", err)
			}
			if strings.Contains(post.ArticleHTML, mermaidClientFallbackAttr) {
				t.Fatal("a diagram error was published as a client fallback")
			}
		})
	}

	// The real renderer reports a syntax error go-mermaid cannot parse.
	p := NewMermaidPlugin()
	renderer, err := newMermaidRenderer(p.config, nil)
	if err != nil {
		t.Fatal(err)
	}
	p.renderer = renderer
	unparsed := "sequenceDiagram\nthis is not a message"
	post := &models.Post{Path: "posts/syntax.md", ArticleHTML: `<pre><code class="language-mermaid">` + html.EscapeString(unparsed) + `</code></pre>`}
	var renderErr *models.MermaidRenderError
	if err := p.processPost(post); !errors.As(err, &renderErr) || !errors.Is(err, gomermaid.ErrParse) {
		t.Fatalf("processPost() error = %v, want a MermaidRenderError wrapping go-mermaid ErrParse", err)
	}
}

// TestMermaidPlugin_GoModeMarksEveryServerSVGStatic covers pages that inline
// several posts: a post without a fallback still marks its SVG static, so a
// fallback script from another post on the same page skips it.
func TestMermaidPlugin_GoModeMarksEveryServerSVGStatic(t *testing.T) {
	p := NewMermaidPlugin()
	renderer, err := newMermaidRenderer(p.config, nil)
	if err != nil {
		t.Fatal(err)
	}
	p.renderer = renderer
	post := &models.Post{Path: "posts/b.md", ArticleHTML: `<pre><code class="language-mermaid">flowchart LR
  A --&gt; B</code></pre>`}
	if err := p.processPost(post); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(post.ArticleHTML, `<figure class="mermaid" `+mermaidStaticAttr+`>`+"\n<svg") {
		t.Fatalf("server-rendered SVG in a post without a fallback is not marked static:\n%.300s", post.ArticleHTML)
	}
	if strings.Contains(post.ArticleHTML, `<pre class="mermaid">`) || strings.Contains(post.ArticleHTML, `<figure class="mermaid">`) {
		t.Fatal("an unmarked Mermaid block remains")
	}
	if strings.Contains(post.ArticleHTML, "mermaid.initialize") {
		t.Fatal("a post without a fallback injected the client Mermaid script")
	}
}
