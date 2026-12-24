//go:build !js

package plugins

import (
	"errors"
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
}

// Types go-mermaid v0.1.6 cannot draw; they fall back to client-side Mermaid.
var nativeMermaidUnsupportedTypes = map[string]bool{"architecture": true}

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
	// go-mermaid v0.1.6 cannot parse critical/option blocks; Mermaid.js can.
	unparsed := "sequenceDiagram\n  critical Connect <img src=x onerror=alert(1)>\n    A->>B: x\n  option Fail\n    A->>B: y\n  end"
	// Neither go-mermaid v0.1.6 nor the bundled Mermaid.js 10.9.5 draws this.
	architecture := "architecture-beta\n  service db(database)[DB]"
	block := func(source string) string {
		return `<pre><code class="language-mermaid">` + html.EscapeString(source) + `</code></pre>`
	}
	post := &models.Post{Path: "posts/arch.md", ArticleHTML: block("flowchart LR\n  A --> B") + block(unparsed) + block(architecture)}
	if err := p.processPost(post); err != nil {
		t.Fatalf("processPost() error = %v, want client fallback", err)
	}
	out := post.ArticleHTML
	if !strings.Contains(out, `<pre class="mermaid" `+mermaidStaticAttr+`>`+"\n<svg") {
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
	for _, want := range []string{"posts/arch.md", `"sequenceDiagram" diagram`, `mode = "chromium"`, `"architecture-beta" diagram`, "published as a code block"} {
		if !strings.Contains(warning, want) {
			t.Errorf("warning is missing %q: %s", want, warning)
		}
	}
	if !strings.Contains(out, block(architecture)) {
		t.Error("a type no bundled renderer supports did not stay a code block")
	}
	if len(launches) > 0 {
		t.Fatalf("default Mermaid mode started a browser: %v", launches)
	}
}
