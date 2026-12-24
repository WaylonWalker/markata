package plugins

import (
	"strings"
	"testing"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestRenderStandalone_ConditionalAssets(t *testing.T) {
	tests := []struct{ name, source, feature, asset string }{
		{"code", "```go\nfmt.Println(1)\n```", "code", "css/chroma.css"},
		{"admonition", "!!! note\n    Hello", "admonitions", "css/admonitions.css"},
		{"table", "| A | B |\n|---|---|\n|1|2|", "tables", "js/sortable-tables.js"},
		{"checklist", "::: md-checklist\n\n- [ ] Todo\n\n:::", "checklists", "js/markdown-checklists.js"},
		{"tabs", "::: md-tabs\n\n:::: md-tab {label=\"Shell\"}\nmarkata version\n::::\n:::", "tabs", "js/md-tabs.js"},
		{"road", "::: road\nHello\n:::", "roads", "js/roads.js"},
		{"scrolly", "::: md-scrolly\n:::: md-step\nA\n::::\n:::", "scrolly", "js/md-scrolly.js"},
		{"scrolly_css", "::: md-scrolly\n:::: md-step\nA\n::::\n:::", "scrolly", "css/md-scrolly.css"},
		{"stl_model", "![Part](https://dropper.waylonwalker.com/file/part.stl)", "stl_model", "js/md-3d-model.js"},
		{"mermaid", "```mermaid\nflowchart TD\n A-->B\n```", "mermaid", "assets/vendor/mermaid/mermaid.min.js"},
		{"chartjs", "```chartjs\n{\"type\":\"bar\",\"data\":{\"labels\":[\"A\"],\"datasets\":[{\"data\":[1]}]}}\n```", "chartjs", "assets/vendor/chartjs/chart.min.js"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := RenderStandalone(tt.source, StandaloneOptions{InlineAssets: true, MermaidMode: "client"})
			if err != nil {
				t.Fatal(err)
			}
			if !r.Features[tt.feature] {
				t.Fatalf("missing feature %s: %v", tt.feature, r.Features)
			}
			found := false
			for _, asset := range r.Assets {
				if asset.ID == tt.asset && asset.Content != "" {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing asset %s", tt.asset)
			}
			if len(r.ExternalURLs) != 0 {
				t.Fatalf("unexpected external dependencies: %v", r.ExternalURLs)
			}
			if strings.Contains(r.HTML, "<script") {
				t.Fatal("generated scripts leaked into fragment")
			}
			assertStandaloneInlineTags(t, r.HeadHTML+r.BodyEndHTML)
		})
	}
}

func TestRenderStandalone_AdjacentPluginFencesAreBothRendered(t *testing.T) {
	source := "```chartjs\n{\"type\":\"bar\",\"data\":{\"labels\":[\"A\"],\"datasets\":[{\"data\":[1]}]}}\n```\n\n```mermaid\ngraph LR\nA-->B\n```"
	r, err := RenderStandalone(source, StandaloneOptions{MermaidMode: "client"})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Features["chartjs"] || !r.Features["mermaid"] {
		t.Fatalf("both plugin fences should be detected, got features %v", r.Features)
	}
	if !strings.Contains(r.HTML, `class="chartjs-container"`) || !strings.Contains(r.HTML, `class="mermaid"`) {
		t.Fatalf("both plugin fences should be rendered, got %s", r.HTML)
	}
}

func TestRenderStandalone_PlainAndLinked(t *testing.T) {
	r, err := RenderStandalone("# Hello", StandaloneOptions{AssetBase: "/static/md"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.HTML, "Hello") || !strings.Contains(r.HeadHTML, `/static/md/css/main.css`) {
		t.Fatalf("unexpected result: %+v", r)
	}
	if r.BodyEndHTML != "" {
		t.Fatal("plain markdown must not load scripts")
	}
	for _, feature := range r.Features {
		if feature {
			t.Fatal("plain text requires optional assets")
		}
	}
}

func TestRenderStandalone_DropperSTLImage(t *testing.T) {
	r, err := RenderStandalone("![Part](https://dropper.waylonwalker.com/file/part.stl?token=secret)", StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`class="md-3d-model"`,
		`data-model-url="https://dropper.waylonwalker.com/file/part.stl?token=secret"`,
		`src="https://dropper.waylonwalker.com/fmt/file/part.stl.webp?height=576&amp;token=secret&amp;width=768"`,
		`Load interactive 3D view`,
	} {
		if !strings.Contains(r.HTML, want) {
			t.Errorf("standalone renderer output is missing %q: %s", want, r.HTML)
		}
	}
}

func TestRenderStandalone_DropperSTLImageRespectsMDVideoDisabled(t *testing.T) {
	r, err := RenderStandalone("![Part](https://dropper.waylonwalker.com/file/part.stl)", StandaloneOptions{
		Config: &models.Config{Extra: map[string]any{"md_video": map[string]any{"enabled": false}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.HTML, `class="md-3d-model"`) || !strings.Contains(r.HTML, `src="https://dropper.waylonwalker.com/file/part.stl"`) {
		t.Fatalf("disabled md_video config should leave the STL image unchanged: %s", r.HTML)
	}
}

func TestRenderStandalone_LinkedDropperSTLImageKeepsAuthoredLink(t *testing.T) {
	r, err := RenderStandalone("[![Part](https://dropper.waylonwalker.com/file/part.stl)](https://example.com/article)", StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(r.HTML, "<a ") != 1 || !strings.Contains(r.HTML, `href="https://example.com/article"`) || !strings.Contains(r.HTML, `data-model-url="https://dropper.waylonwalker.com/file/part.stl"`) {
		t.Fatalf("linked model should keep its authored destination and load the inline viewer: %s", r.HTML)
	}
}

func TestRenderStandalone_DropperSTLImageUsesConfiguredTrustedDomains(t *testing.T) {
	config := models.NewConfig()
	config.Templates.Media.TrustedDomains = []string{"models.example.test"}
	r, err := RenderStandalone("![Part](https://models.example.test/file/part.stl)", StandaloneOptions{Config: config})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`class="md-3d-model"`,
		`data-model-url="https://models.example.test/file/part.stl"`,
		`src="https://models.example.test/fmt/file/part.stl.webp?height=576&amp;width=768"`,
	} {
		if !strings.Contains(r.HTML, want) {
			t.Errorf("standalone renderer output is missing %q: %s", want, r.HTML)
		}
	}
}

func TestRenderStandalone_RawHTMLPolicy(t *testing.T) {
	source := `<script>alert(1)</script>`
	safe, err := RenderStandalone(source, StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(safe.HTML, "<script>") {
		t.Fatal("raw HTML must be disabled by default")
	}
	trusted, err := RenderStandalone(source, StandaloneOptions{Unsafe: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(trusted.HTML, source) {
		t.Fatal("trusted HTML missing")
	}
}

func TestRenderStandalone_MermaidEscapesMarkup(t *testing.T) {
	r, err := RenderStandalone("```mermaid\ngraph TD\nA[\"</pre><script>alert(1)</script>\"]\n```", StandaloneOptions{MermaidMode: "client"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.HTML, "<script>") || !strings.Contains(r.HTML, "&lt;/pre&gt;") {
		t.Fatal("diagram escaped its pre element")
	}
}

func TestRenderStandalone_DependenciesPrecedeInitializers(t *testing.T) {
	r, err := RenderStandalone("```mermaid\ngraph TD\nA-->B\n```", StandaloneOptions{MermaidMode: "client"})
	if err != nil {
		t.Fatal(err)
	}
	vendor, init := -1, -1
	for i, asset := range r.Assets {
		if asset.ID == "assets/vendor/mermaid/mermaid.min.js" {
			vendor = i
		}
		if asset.Module {
			init = i
		}
	}
	if vendor < 0 || init <= vendor {
		t.Fatal("mermaid initialization must follow its library")
	}
	if strings.Contains(r.BodyEndHTML, "import mermaid") {
		t.Fatal("initializer must use the bundled library")
	}
}

func assertStandaloneInlineTags(t *testing.T, source string) {
	t.Helper()
	z := xhtml.NewTokenizer(strings.NewReader(source))
	for {
		kind := z.Next()
		if kind == xhtml.ErrorToken {
			return
		}
		if kind != xhtml.StartTagToken && kind != xhtml.SelfClosingTagToken {
			continue
		}
		tag := z.Token()
		if tag.DataAtom == atom.Link {
			t.Fatal("inline output contains external styles")
		}
		if tag.Data == standaloneScriptKind {
			for _, attr := range tag.Attr {
				if attr.Key == "src" {
					t.Fatal("inline output contains external scripts")
				}
			}
		}
	}
}

func TestStandaloneRenderer_IndependentSequentialDocuments(t *testing.T) {
	renderer := NewStandaloneRenderer(StandaloneOptions{OmitAssetContent: true, AssetBase: "./appearance"})
	sources := []string{"```mermaid\ngraph LR\nA-->B\n```", "# Plain", "```chartjs\n{\"type\":\"bar\",\"data\":{\"labels\":[\"A\"],\"datasets\":[{\"data\":[1]}]}}\n```", "# Plain"}
	for _, source := range sources {
		got, err := renderer.Render(source)
		if err != nil {
			t.Fatal(err)
		}
		want, err := RenderStandalone(source, StandaloneOptions{AssetBase: "./appearance"})
		if err != nil {
			t.Fatal(err)
		}
		if got.HTML != want.HTML || got.HeadHTML != want.HeadHTML || got.BodyEndHTML != want.BodyEndHTML {
			t.Fatal("persistent renderer changed independent document output")
		}
		for _, asset := range got.Assets {
			if !strings.HasPrefix(asset.ID, "generated-") && asset.ID != "css/chroma.css" && asset.Content != "" {
				t.Fatalf("linked asset %s contains bytes", asset.ID)
			}
		}
	}
}

func TestStandaloneModelAssets(t *testing.T) {
	for _, tc := range []struct {
		name string
		html string
		want bool
	}{
		{"legacy", `<div data-markata-stl-model></div>`, true},
		{"generic", `<div data-markata-model data-model-format="stl"></div>`, true},
		{"unsupported", `<div data-markata-model data-model-format="step"></div>`, false},
		{"no marker", `<div data-model-format="stl"></div>`, false},
		{"plain", `<p>hello</p>`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := standaloneModelAssets(tc.html)
			if !tc.want {
				if len(got) != 0 {
					t.Fatalf("unexpected assets: %v", got)
				}
				return
			}
			want := []string{
				"assets/vendor/three-r128/three.min.js",
				"assets/vendor/three-r128/OrbitControls.js",
				"assets/vendor/three-r128/BufferGeometryUtils.js",
				"assets/vendor/three-r128/STLLoader.js",
			}
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Fatalf("assets = %v, want %v", got, want)
			}
		})
	}
}

func TestRenderStandalone_MultipleModelsShareAssets(t *testing.T) {
	source := "![First](https://dropper.waylonwalker.com/file/first.stl)\n\n![Second](https://dropper.waylonwalker.com/file/second.stl)"
	r, err := RenderStandalone(source, StandaloneOptions{InlineAssets: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range append(standaloneModelAssets(r.HTML), "js/md-3d-model.js") {
		count := 0
		for _, asset := range r.Assets {
			if asset.ID == name {
				count++
			}
		}
		if count != 1 {
			t.Errorf("asset %q included %d times, want one", name, count)
		}
	}
}

func TestRenderStandalone_LocalModel(t *testing.T) {
	r, err := RenderStandalone("![Part](/assets/models/part.stl)", StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Features["stl_model"] || !strings.Contains(r.HTML, `data-model-source="direct" data-model-url="/assets/models/part.stl"`) {
		t.Fatalf("local model missing from standalone result: %s", r.HTML)
	}
	if strings.Contains(r.HTML, "/fmt/") || !strings.Contains(r.BodyEndHTML, "md-3d-model.js") {
		t.Fatalf("unexpected local model dependencies: %s", r.BodyEndHTML)
	}
}
