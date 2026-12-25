package plugins

import (
	"regexp"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

func renderNativeMermaidPost(t *testing.T, article string) string {
	t.Helper()
	p := NewMermaidPlugin()
	p.config.Mode = mermaidModeGo
	p.config.Lightbox = false
	p.renderer = newNativeMermaidRenderer(p.config, nil)
	post := &models.Post{Path: "a11y.md", ArticleHTML: article}
	if err := p.processPost(post); err != nil {
		t.Fatal(err)
	}
	return post.ArticleHTML
}

func TestNativeMermaidSVGIsANamedFigureWithUniqueIDs(t *testing.T) {
	block := "<pre><code class=\"language-mermaid\">graph TD\n    A --&gt; B</code></pre>\n"
	titled := "<pre><code class=\"language-mermaid\" data-title=\"Build &amp; deploy\">graph TD\n    C --&gt; D</code></pre>\n"
	got := renderNativeMermaidPost(t, block+block+titled)

	if strings.Contains(got, "<pre") {
		t.Fatalf("rendered SVG must not be wrapped in <pre>: %s", got)
	}
	if n := strings.Count(got, `<figure class="mermaid" `+mermaidStaticAttr+`>`); n != 3 {
		t.Fatalf("want 3 mermaid figures, got %d", n)
	}
	ids := map[string]int{}
	for _, match := range regexp.MustCompile(`\bid="([^"]+)"`).FindAllStringSubmatch(got, -1) {
		ids[match[1]]++
	}
	for id, count := range ids {
		if count > 1 {
			t.Fatalf("id %q repeats %d times", id, count)
		}
	}
	for _, match := range regexp.MustCompile(`url\(#([^)]+)\)`).FindAllStringSubmatch(got, -1) {
		if ids[match[1]] != 1 {
			t.Fatalf("marker reference %q has no matching id", match[1])
		}
	}
	for _, match := range regexp.MustCompile(`aria-labelledby="([^"]+)"`).FindAllStringSubmatch(got, -1) {
		if ids[match[1]] != 1 {
			t.Fatalf("aria-labelledby %q has no matching title", match[1])
		}
	}
	if n := strings.Count(got, "aria-labelledby="); n != 3 {
		t.Fatalf("want 3 named SVGs, got %d", n)
	}
	if !strings.Contains(got, ">Flowchart</title>") {
		t.Fatalf("untitled diagram should be named by its kind: %s", got)
	}
	if !strings.Contains(got, ">Build &amp; deploy</title>") {
		t.Fatalf("fence title should name the diagram: %s", got)
	}
	if !strings.Contains(got, "<desc id=") || !strings.Contains(got, "Includes A, B.") {
		t.Fatalf("diagram should carry a short label summary: %s", got)
	}
}

func TestNativeMermaidKeepsAccTitle(t *testing.T) {
	got := renderNativeMermaidPost(t, "<pre><code class=\"language-mermaid\">graph TD\n    accTitle: Release flow\n    A --&gt; B</code></pre>")
	if strings.Count(got, "<title") != 1 || !strings.Contains(got, ">Release flow</title>") {
		t.Fatalf("accTitle should remain the single accessible name: %s", got)
	}
	if !regexp.MustCompile(`<title id="mmd-[0-9a-f]+-1-title">`).MatchString(got) {
		t.Fatalf("accTitle needs an id for aria-labelledby: %s", got)
	}
}

func TestMermaidDiagramKind(t *testing.T) {
	tests := map[string]string{
		"graph LR\nA-->B":                     "Flowchart",
		"%% note\nsequenceDiagram\nA->>B: hi": "Sequence diagram",
		"---\ntitle: T\n---\nerDiagram\n":     "Entity relationship diagram",
		"unknownThing\n":                      "Diagram",
		";;\n":                                "Diagram",
	}
	for source, want := range tests {
		if got := mermaidDiagramKind(source); got != want {
			t.Errorf("mermaidDiagramKind(%q) = %q, want %q", source, got, want)
		}
	}
	if got := mermaidFrontmatterTitle("---\ntitle: \"Data flow\"\n---\ngraph TD\n"); got != "Data flow" {
		t.Errorf("frontmatter title = %q", got)
	}
}

func TestAccessibleNativeMermaidSVGIgnoresNodeTooltips(t *testing.T) {
	svg := `<svg role="img" width="10"><title class="x">Given</title><desc>Long text</desc><g><title>Node tip</title><text>A</text></g></svg>`
	got := accessibleNativeMermaidSVG(svg, "graph TD\nA", "", 1)
	if !strings.Contains(got, `<title id="mmd-`) || !strings.Contains(got, `-1-title">Given</title>`) {
		t.Fatalf("leading title should get the referenced id: %s", got)
	}
	if !strings.Contains(got, `-1-desc">Long text</desc>`) || strings.Count(got, "<desc") != 1 {
		t.Fatalf("leading desc should be reused: %s", got)
	}
	if !strings.Contains(got, "<title>Node tip</title>") {
		t.Fatalf("node tooltip must be untouched: %s", got)
	}

	plain := `<svg role="img" width="10"><g><title>Node tip</title><text>A</text></g></svg>`
	got = accessibleNativeMermaidSVG(plain, "graph TD\nA", "Named", 2)
	if !strings.Contains(got, `-2-title">Named</title>`) {
		t.Fatalf("a node tooltip is not the diagram name: %s", got)
	}
}

func TestNativeMermaidFenceTitleOutranksFrontmatterTitle(t *testing.T) {
	block := "<pre><code class=\"language-mermaid\" data-title=\"Fence &lt;name&gt;\">---\ntitle: Front\n---\ngraph TD\n    A --&gt; B</code></pre>"
	got := renderNativeMermaidPost(t, block)
	if !strings.Contains(got, ">Fence &lt;name&gt;</title>") || strings.Contains(got, ">Front</title>") {
		t.Fatalf("fence title should replace the frontmatter title: %s", got)
	}
	acc := "<pre><code class=\"language-mermaid\" data-title=\"Fence\">graph TD\n    accTitle: Acc\n    A --&gt; B</code></pre>"
	if got := renderNativeMermaidPost(t, acc); !strings.Contains(got, ">Acc</title>") {
		t.Fatalf("accTitle should outrank the fence title: %s", got)
	}
}
