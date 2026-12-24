package plugins

import (
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

// Output contract from spec/spec/SCROLLYTELLING.md: a section with the stage
// and steps in source order, step data-* passed through, and no runtime state.
func TestScrolly_RendersSectionStageAndStepsInBothNestingOrders(t *testing.T) {
	sources := map[string]string{
		"outer longer": `:::: md-scrolly {#c1}
::: md-stage
Stage
:::
::: md-step {data-highlight="Q1"}
**Q1 2027.** First.
:::
::: md-step {data-highlight="Q3" data-value="1.0"}
**Q3.** Second.
:::
::::`,
		"outer shorter": `::: md-scrolly {#c1}

:::: md-stage
Stage
::::

:::: md-step {data-highlight="Q1"}
**Q1 2027.** First.
::::

:::: md-step {data-highlight="Q3" data-value="1.0"}
**Q3.** Second.
::::

:::`,
	}
	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			got := renderContainerMarkdown(t, source)
			assertContainerHTMLInOrder(t, got,
				`<section id="c1" class="md-scrolly">`,
				`<div class="md-stage">`, "Stage", "</div>",
				`<div class="md-step" data-highlight="Q1">`, "<strong>Q1 2027.</strong> First.", "</div>",
				`<div class="md-step" data-highlight="Q3" data-value="1.0">`, "<strong>Q3.</strong> Second.", "</div>",
				"</section>",
			)
			for _, state := range []string{"data-md-active", "is-active", "aria-current", "aria-hidden"} {
				if strings.Contains(got, state) {
					t.Errorf("server output must not contain runtime state %q:\n%s", state, got)
				}
			}
		})
	}
}

func TestScrolly_DecorativeStageIsAriaHidden(t *testing.T) {
	for _, source := range []string{
		"::: md-scrolly\n:::: md-stage {.decorative}\n42\n::::\n:::: md-step\nForty-two.\n::::\n:::",
		"::: md-scrolly\n:::: md-stage decorative\n42\n::::\n:::: md-step\nForty-two.\n::::\n:::",
	} {
		got := renderContainerMarkdown(t, source)
		if !strings.Contains(got, `<div class="md-stage decorative" aria-hidden="true">`) {
			t.Errorf("decorative stage must be aria-hidden:\n%s", got)
		}
	}
	// An authored aria-hidden is passed through once, not duplicated.
	got := renderContainerMarkdown(t, "::: md-stage decorative {aria-hidden=\"false\"}\nx\n:::")
	if strings.Count(got, "aria-hidden") != 1 || !strings.Contains(got, `aria-hidden="false"`) {
		t.Errorf("authored aria-hidden must win:\n%s", got)
	}
	// Only stages are decorative.
	if got := renderContainerMarkdown(t, "::: md-card decorative\nx\n:::"); strings.Contains(got, "aria-hidden") {
		t.Errorf("non-stage containers must not be hidden:\n%s", got)
	}
}

func TestScrolly_StepDataSurvivesSafeMode(t *testing.T) {
	r, err := RenderStandalone("::: md-scrolly\n:::: md-step {data-highlight=\"Q1\" data-mark=\"Q1:Start\" onclick=\"x()\"}\nA\n::::\n:::", StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.HTML, `<div class="md-step" data-highlight="Q1" data-mark="Q1:Start">`) || strings.Contains(r.HTML, "onclick") {
		t.Fatalf("step data-* must pass through and handlers must drop: %s", r.HTML)
	}
}

func TestScrolly_StickySectionKeepsHeadStructure(t *testing.T) {
	got := renderContainerMarkdown(t, "::: md-section {.sticky}\n## 01 · Title\nLede.\n\nBody.\n:::")
	assertContainerHTMLInOrder(t, got,
		`<section class="md-section sticky">`, `<div class="md-section-head">`,
		`<span class="md-section-kicker">01</span>`, "Title</h2>", "<p>Lede.</p>",
		`<div class="md-section-body">`, "<p>Body.</p>",
	)
}

func TestRenderMarkdownPlugin_DetectStickySection(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{"sticky section", "::: md-section {.sticky}\n## Title\n\nBody\n:::", true},
		{"sticky first", "::: sticky md-section\n## Title\n\nBody\n:::", true},
		{"plain section", "::: md-section\n## Title\n\nBody\n:::", false},
		{"sticky elsewhere", "::: md-card sticky\nBody\n:::", false},
		{"in a code fence", "```markdown\n::: md-section {.sticky}\n```", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewRenderMarkdownPlugin()
			post := &models.Post{Content: tt.content}
			if err := p.renderPost(post); err != nil {
				t.Fatalf("renderPost error: %v", err)
			}
			if got := post.Extra["needs_md_sticky_section"] == true; got != tt.want {
				t.Errorf("needs_md_sticky_section = %v, want %v\nhtml: %s", got, tt.want, post.ArticleHTML)
			}
		})
	}
}

func TestRenderMarkdownPlugin_DetectScrolly(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    bool
	}{
		{"scrolly", "::: md-scrolly\n:::: md-step\nA\n::::\n:::", true},
		{"scrolly with classes", "::: md-scrolly wide {#x}\n:::: md-step\nA\n::::\n:::", true},
		{"sticky section only", "::: md-section {.sticky}\n## Title\n\nBody\n:::", false},
		{"similar class", "::: md-scrolly-note\nA\n:::", false},
		{"word in text", "Write an md-scrolly container.", false},
		{"fenced code block", "```markdown\n:::: md-scrolly\n::: md-step\nA\n:::\n::::\n```", false},
		{"fenced html in code", "```html\n<section class=\"md-scrolly\"><div class=\"md-step\">A</div></section>\n```", false},
		{"tilde fence", "~~~~\n::: md-scrolly\n~~~~", false},
		{"inline code", "Use `::: md-scrolly` for stories.", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := NewRenderMarkdownPlugin()
			post := &models.Post{Content: tt.content}
			if err := p.renderPost(post); err != nil {
				t.Fatalf("renderPost error: %v", err)
			}
			if got := post.Extra["needs_md_scrolly"] == true; got != tt.want {
				t.Errorf("needs_md_scrolly = %v, want %v\nhtml: %s", got, tt.want, post.ArticleHTML)
			}
		})
	}
}

// The wheel path (markata.render(md, inline_assets=True)) inlines the runtime
// only for pages that use it.
func TestRenderStandalone_ScrollyAssetsAreGatedAndInline(t *testing.T) {
	r, err := RenderStandalone("::: md-scrolly\n:::: md-stage\nS\n::::\n:::: md-step\nA\n::::\n:::", StandaloneOptions{InlineAssets: true})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Features[standaloneFeatureScrolly] {
		t.Fatalf("missing scrolly feature: %v", r.Features)
	}
	var css, js string
	for _, asset := range r.Assets {
		switch asset.ID {
		case "css/md-scrolly.css":
			css = asset.Content
			if asset.Placement != "head" || asset.Kind != "style" {
				t.Errorf("scrolly CSS placement = %s/%s", asset.Kind, asset.Placement)
			}
		case "js/md-scrolly.js":
			js = asset.Content
			if asset.Placement != "body_end" {
				t.Errorf("scrolly JS placement = %s", asset.Placement)
			}
		}
	}
	if !strings.Contains(css, ".md-scrolly[data-md-active]") || !strings.Contains(js, "md:step") {
		t.Fatal("scrolly CSS and JS must be bundled with content")
	}
	if !strings.Contains(r.HeadHTML, "<style>/* md-scrolly") || !strings.Contains(r.BodyEndHTML, "MarkataScrolly") {
		t.Fatal("inline assets must embed the scrolly CSS and JS")
	}
	if strings.Contains(r.HeadHTML+r.BodyEndHTML, "md-scrolly.css\"") || strings.Contains(r.HeadHTML+r.BodyEndHTML, "md-scrolly.js\"") || len(r.ExternalURLs) != 0 {
		t.Fatal("inline scrolly assets must not be fetched")
	}
	assertStandaloneInlineTags(t, r.HeadHTML+r.BodyEndHTML)

	linked, err := RenderStandalone("::: md-scrolly\n:::: md-step\nA\n::::\n:::", StandaloneOptions{AssetBase: "/static/md"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(linked.HeadHTML, `/static/md/css/md-scrolly.css`) || !strings.Contains(linked.BodyEndHTML, `/static/md/js/md-scrolly.js`) {
		t.Fatalf("linked mode must reference bundled scrolly assets: %s %s", linked.HeadHTML, linked.BodyEndHTML)
	}

	for _, source := range []string{"# Plain", "::: md-section {.sticky}\n## Title\n\nBody\n:::"} {
		plain, err := RenderStandalone(source, StandaloneOptions{InlineAssets: true})
		if err != nil {
			t.Fatal(err)
		}
		if plain.Features[standaloneFeatureScrolly] || strings.Contains(plain.HeadHTML+plain.BodyEndHTML, "md-scrolly") || strings.Contains(plain.BodyEndHTML, "MarkataScrolly") {
			t.Fatalf("%q must not load scrolly assets", source)
		}
	}
}
