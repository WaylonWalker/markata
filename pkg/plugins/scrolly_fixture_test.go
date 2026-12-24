package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// TestScrollytellingFixture renders rendering-fixtures/scrollytelling.md
// through the standalone renderer (the Python wheel path) and checks the
// output contract in spec/spec/SCROLLYTELLING.md.
func TestScrollytellingFixture(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "rendering-fixtures", "scrollytelling.md"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := RenderStandalone(string(source), StandaloneOptions{InlineAssets: true})
	if err != nil {
		t.Fatalf("RenderStandalone() error = %v", err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(result.HTML))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"chart-stage":      "md-scrolly[md-stage md-step[p] md-step[p]]",
		"decorative-stage": "md-scrolly[md-stage[p] md-step[p] md-step[p]]",
		"nested-scrolly":   "md-scrolly[md-step[p] md-step[p]]",
	}
	for id, want := range cases {
		node := doc.Find("#" + id)
		if node.Length() != 1 || goquery.NodeName(node) != "section" {
			t.Fatalf("#%s must render once as a section\n%s", id, result.HTML)
		}
		if got := containerOutline(node.Get(0)); got != want {
			t.Errorf("#%s outline = %q, want %q", id, got, want)
		}
	}
	if doc.Find("#chart-stage > .md-stage .chartjs-container canvas").Length() != 1 {
		t.Errorf("chart must render inside the stage\n%s", result.HTML)
	}
	if got, _ := doc.Find("#chart-stage > .md-step").Eq(1).Attr("data-value"); got != "1.0" {
		t.Errorf("step data-value = %q", got)
	}
	if got, _ := doc.Find("#decorative-stage > .md-stage").Attr("aria-hidden"); got != "true" {
		t.Errorf("decorative stage aria-hidden = %q", got)
	}
	if _, ok := doc.Find("#chart-stage > .md-stage").Attr("aria-hidden"); ok {
		t.Error("a chart stage must stay exposed to assistive technology")
	}
	if doc.Find("#sticky-section.sticky > .md-section-head > h2 .md-section-kicker").Length() != 1 ||
		doc.Find("#sticky-section > .md-section-body #nested-scrolly").Length() != 1 {
		t.Errorf("sticky section structure changed\n%s", result.HTML)
	}
	if doc.Find("[data-md-active], .is-active, [aria-current]").Length() != 0 {
		t.Error("runtime state must not be rendered server-side")
	}
	if !result.Features[standaloneFeatureScrolly] || !strings.Contains(result.BodyEndHTML, "MarkataScrolly") {
		t.Error("fixture must inline the scrolly runtime")
	}
}
