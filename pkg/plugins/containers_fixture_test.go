package plugins

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"
)

var bareFenceLine = regexp.MustCompile(`(?m)^\s*:{3,}\s*$`)

// TestNestedContainersFixture renders rendering-fixtures/nested-containers.md
// through the standalone renderer used by `markata-go render` (and the Python
// wheel) and checks the container tree of every case (issue #2409).
func TestNestedContainersFixture(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "rendering-fixtures", "nested-containers.md"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := RenderStandalone(string(source), StandaloneOptions{})
	if err != nil {
		t.Fatalf("RenderStandalone() error = %v", err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(result.HTML))
	if err != nil {
		t.Fatal(err)
	}

	steps := "md-scrolly[md-step[p] md-step[p]]"
	stats := "md-columns[md-stat[p] md-stat[p]]"
	threeLevels := "md-layout[md-columns[md-card[p] p] p]"
	cases := map[string]string{
		"outer-longer-tight":  steps,
		"outer-longer-blank":  steps,
		"outer-shorter-blank": stats,
		"outer-shorter-tight": stats,
		"scrolly-stage":       "md-scrolly[md-stage[p] md-step[p] md-step[p]]",
		"three-longer":        threeLevels,
		"three-shorter":       threeLevels,
		"code-fences":         "md-card[code code p]",
		"empty-tight":         "md-chapters",
		"empty-blank":         "md-chapters",
		"empty-four":          "md-chapters",
		"empty-nested":        "md-layout[md-chapters p]",
		"outer-close-unwinds": "md-scrolly[md-step[p]]",
	}
	for id, want := range cases {
		t.Run(id, func(t *testing.T) {
			node := doc.Find("#" + id)
			if node.Length() != 1 {
				t.Fatalf("case #%s rendered %d times\n%s", id, node.Length(), result.HTML)
			}
			if got := containerOutline(node.Get(0)); got != want {
				t.Fatalf("case #%s outline = %q, want %q", id, got, want)
			}
		})
	}

	if next := doc.Find("#outer-close-unwinds").Next(); goquery.NodeName(next) != "p" || next.Text() != "After the scrolly." {
		t.Errorf("content after an unwinding close fence must follow the container, got <%s>%q", goquery.NodeName(next), next.Text())
	}
	doc.Find("p").Each(func(_ int, p *goquery.Selection) {
		if bareFenceLine.MatchString(p.Text()) {
			t.Errorf("closing fence leaked into paragraph text: %q", p.Text())
		}
	})
}

// containerOutline summarizes rendered block structure: a div or section is
// its first class with its children in brackets, p is "p", and a code block
// is "code".
func containerOutline(n *html.Node) string {
	class := strings.Fields(fixtureAttr(n, "class"))
	if len(class) > 0 && strings.HasPrefix(class[0], "code-block") {
		return "code"
	}
	name := n.Data
	if (n.Data == "div" || n.Data == "section") && len(class) > 0 {
		name = class[0]
	}
	var children []string
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		switch c.Data {
		case "pre":
			children = append(children, "code")
		case "div", "section", "p":
			children = append(children, containerOutline(c))
		}
	}
	if n.Data == "p" || len(children) == 0 {
		return name
	}
	return name + "[" + strings.Join(children, " ") + "]"
}

func fixtureAttr(n *html.Node, key string) string {
	for _, attr := range n.Attr {
		if attr.Key == key {
			return attr.Val
		}
	}
	return ""
}
