package plugins

import (
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

const (
	assetTestChart   = "```chartjs\n{\"type\":\"bar\",\"data\":{\"labels\":[\"A\",\"B\"],\"datasets\":[{\"label\":\"Votes\",\"data\":[1,2]}]}}\n```\n"
	assetTestMermaid = "```mermaid\nflowchart TD\n A-->B\n```\n"
	assetTestLab     = "```k8s-cluster\nname: demo\nfixture: selector-match\n```\n\n```k8s-view\ncluster: demo\n```\n"
)

// reusableAssets drops a render's per-document initializer scripts.
func reusableAssets(assets []RenderAsset) []RenderAsset {
	out := []RenderAsset{}
	for _, asset := range assets {
		if !strings.HasPrefix(asset.ID, "generated-") {
			out = append(out, asset)
		}
	}
	return out
}

func trueFeatures(features map[string]bool) []string {
	names := []string{}
	for name, on := range features {
		if on && name != "kubernetes_labs_error" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func assetIDs(assets []RenderAsset) []string {
	ids := make([]string, len(assets))
	for i, asset := range assets {
		ids[i] = asset.ID
	}
	return ids
}

func TestStandaloneAssets_MatchesRender(t *testing.T) {
	documents := map[string]string{
		"plain":      "# Title\n\nText.\n",
		"admonition": "!!! note\n    Hello\n",
		"code":       "```go\nfmt.Println(1)\n```\n",
		"table":      "| A | B |\n|---|---|\n|1|2|\n",
		"checklist":  "::: md-checklist\n\n- [ ] Todo\n\n:::\n",
		"tabs":       "::: md-tabs\n\n:::: md-tab {label=\"Shell\"}\nmarkata version\n::::\n:::\n",
		"road":       "::: road\nHello\n:::\n",
		"scrolly":    "::: md-scrolly\n:::: md-step\nA\n::::\n:::\n",
		"stl_model":  "![Part](https://dropper.waylonwalker.com/file/part.stl)\n",
		"3mf_model":  "![Part](/assets/models/part.3mf)\n",
		"stl_3mf":    "![A](/assets/models/a.stl)\n\n![B](/assets/models/b.3mf)\n",
		"chartjs":    assetTestChart,
		"mermaid":    assetTestMermaid,
		"lab":        assetTestLab,
		"csv":        "```csv\nname,count\nalpha,1\n```\n",
		"graph":      "```contribution-graph\n{\"data\":[{\"date\":\"2024-01-01\",\"value\":3}]}\n```\n",
		"video":      "![Demo](clip.mp4)\n",
		"youtube":    "https://www.youtube.com/watch?v=dQw4w9WgXcQ\n",
		"qr":         "::: wa-qr {value=\"https://markata.dev\"}\n:::\n",
		"details":    "::: wa-details {summary=\"More\"}\nHidden.\n:::\n",
		"alert":      "> [!NOTE]\n> Read this.\n",
		"wikilink":   "See [[some-post]].\n",
		"combined": "# Report\n\n!!! note\n    Hi\n\n" + assetTestChart + "\n" + assetTestMermaid +
			"\n```python\nprint(1)\n```\n\n::: md-tabs\n\n:::: md-tab {label=\"A\"}\nA\n::::\n:::\n\n" +
			"::: md-scrolly\n:::: md-step\nA\n::::\n:::\n",
	}
	variants := map[string]StandaloneOptions{
		"linked_go":          {MermaidMode: mermaidModeGo},
		"linked_client":      {MermaidMode: mermaidModeClient, AssetBase: "/static/md"},
		"inline_client":      {MermaidMode: mermaidModeClient, InlineAssets: true},
		"inline_go":          {MermaidMode: mermaidModeGo, InlineAssets: true},
		"labs_interactive":   {MermaidMode: mermaidModeClient, KubernetesLabs: labModeInteractive},
		"labs_inline":        {MermaidMode: mermaidModeClient, KubernetesLabs: labModeInteractive, InlineAssets: true},
		"labs_static_linked": {MermaidMode: mermaidModeClient, KubernetesLabs: labModeStatic},
	}
	goAvailable := false
	for _, mode := range availableMermaidModes() {
		goAvailable = goAvailable || mode == mermaidModeGo
	}
	for variantName, options := range variants {
		if options.MermaidMode == mermaidModeGo && !goAvailable {
			continue
		}
		for docName, source := range documents {
			t.Run(variantName+"/"+docName, func(t *testing.T) {
				rendered, err := RenderStandalone(source, options)
				if err != nil {
					t.Fatal(err)
				}
				features := trueFeatures(rendered.Features)
				queried, err := StandaloneAssets(features, options)
				if err != nil {
					t.Fatal(err)
				}
				want := reusableAssets(rendered.Assets)
				if !reflect.DeepEqual(queried.Assets, want) {
					t.Fatalf("assets for %v drifted from render\ngot:  %v\nwant: %v", features, assetIDs(queried.Assets), assetIDs(want))
				}
				if queried.HeadHTML != rendered.HeadHTML {
					t.Fatalf("head tags drifted from render for %v", features)
				}
				if queried.HTML != "" || len(queried.ExternalURLs) != 0 || queried.SchemaVersion != StandaloneSchemaVersion {
					t.Fatalf("assets-only result must have the render shape with empty HTML: %+v", queried)
				}
				for _, name := range features {
					if !queried.Features[name] {
						t.Fatalf("requested feature %s not reported: %v", name, queried.Features)
					}
				}
			})
		}
	}
}

func TestStandaloneAssets_ExpectedLibraries(t *testing.T) {
	tests := []struct {
		name     string
		features []string
		options  StandaloneOptions
		want     []string
		absent   []string
	}{
		{"empty", nil, StandaloneOptions{}, []string{"css/variables.css", "css/main.css", "css/components.css"}, []string{"js/md-tabs.js"}},
		{"chartjs", []string{"chartjs"}, StandaloneOptions{}, []string{"assets/vendor/chartjs/chart.min.js"}, []string{standaloneMermaidLibrary}},
		{"mermaid_client", []string{"mermaid"}, StandaloneOptions{MermaidMode: mermaidModeClient}, []string{"css/mermaid.css", standaloneMermaidLibrary}, nil},
		{"tabs_scrolly", []string{"tabs", "scrolly"}, StandaloneOptions{}, []string{"js/md-tabs.js", "js/md-scrolly.js", "css/md-scrolly.css"}, nil},
		{"admonitions", []string{"admonitions"}, StandaloneOptions{}, []string{"css/admonitions.css"}, nil},
		{"labs_static", []string{"kubernetes_labs"}, StandaloneOptions{KubernetesLabs: labModeStatic}, nil, []string{standaloneLabAssetPrefix + labArticleModule}},
		{"labs_interactive", []string{"kubernetes_labs"}, StandaloneOptions{KubernetesLabs: labModeInteractive}, []string{standaloneLabAssetPrefix + labArticleModule}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := StandaloneAssets(tt.features, tt.options)
			if err != nil {
				t.Fatal(err)
			}
			ids := strings.Join(assetIDs(result.Assets), " ")
			for _, id := range tt.want {
				if !strings.Contains(" "+ids+" ", " "+id+" ") {
					t.Errorf("missing %s in %s", id, ids)
				}
			}
			for _, id := range tt.absent {
				if strings.Contains(" "+ids+" ", " "+id+" ") {
					t.Errorf("unexpected %s in %s", id, ids)
				}
			}
		})
	}
}

func TestStandaloneAssets_InlineAndLinkedTags(t *testing.T) {
	linked, err := StandaloneAssets([]string{"chartjs"}, StandaloneOptions{AssetBase: "/md-assets"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(linked.BodyEndHTML, `<script src="/md-assets/assets/vendor/chartjs/chart.min.js"></script>`) ||
		!strings.Contains(linked.HeadHTML, `<link rel="stylesheet" href="/md-assets/css/main.css">`) {
		t.Fatalf("linked tags missing: %s %s", linked.HeadHTML, linked.BodyEndHTML)
	}
	inline, err := StandaloneAssets([]string{"chartjs"}, StandaloneOptions{InlineAssets: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(inline.BodyEndHTML, "<script src=") || strings.Contains(inline.HeadHTML, "<link rel=") {
		t.Fatal("inline mode emitted linked asset tags")
	}
	assertStandaloneInlineTags(t, inline.HeadHTML+inline.BodyEndHTML)
	for _, asset := range append(linked.Assets, inline.Assets...) {
		if asset.Content == "" {
			t.Fatalf("asset %s lacks content", asset.ID)
		}
	}
}

func TestStandaloneAssets_UnknownFeatureListsValidNames(t *testing.T) {
	_, err := StandaloneAssets([]string{"chartjs", "sparkles"}, StandaloneOptions{})
	if !errors.Is(err, ErrUnknownStandaloneFeature) {
		t.Fatalf("expected ErrUnknownStandaloneFeature, got %v", err)
	}
	if !strings.Contains(err.Error(), `"sparkles"`) {
		t.Fatalf("error does not name the feature: %v", err)
	}
	for _, name := range GetStandaloneCapabilities().Features {
		if !strings.Contains(err.Error(), name) {
			t.Fatalf("error does not list valid feature %s: %v", name, err)
		}
	}
	if _, err := StandaloneAssets([]string{"kubernetes_labs_error"}, StandaloneOptions{}); !errors.Is(err, ErrUnknownStandaloneFeature) {
		t.Fatalf("diagnostic signals are not features: %v", err)
	}
}

func TestStandaloneAssets_InvalidModes(t *testing.T) {
	if _, err := StandaloneAssets(nil, StandaloneOptions{MermaidMode: "cli"}); err == nil {
		t.Fatal("expected Mermaid mode error")
	}
	if _, err := StandaloneAssets(nil, StandaloneOptions{KubernetesLabs: "live"}); err == nil {
		t.Fatal("expected Kubernetes labs mode error")
	}
}

func chartInitScripts(result *StandaloneResult) string {
	var init string
	for _, asset := range result.Assets {
		if strings.HasPrefix(asset.ID, "generated-") {
			init += asset.Content
		}
	}
	return init
}

func TestRenderStandalone_ChartTable(t *testing.T) {
	const open, closed = `<details class="chartjs-data" open>`, `<details class="chartjs-data">`
	// Chart IDs are content-hashed (chartjs-<hash>-N), so match the stable suffix.
	const collapse, keep = "-1-data > details')", "const data = null;"
	titled := strings.Replace(assetTestChart, `{"type"`, `{"title":"Votes","type"`, 1)
	configured := func(chartjs map[string]interface{}) *models.Config {
		extra := map[string]interface{}{}
		if chartjs != nil {
			extra["chartjs"] = chartjs
		}
		return &models.Config{Extra: extra}
	}
	tests := []struct {
		name            string
		source          string
		options         StandaloneOptions
		markup, initial string
	}{
		// auto: open without JavaScript, collapsed by a successful init.
		{"default_opens_then_collapses", assetTestChart, StandaloneOptions{}, open, collapse},
		{"auto_opens_then_collapses", assetTestChart, StandaloneOptions{ChartTable: "auto"}, open, collapse},
		{"auto_titled", titled, StandaloneOptions{}, open, collapse},
		{"auto_follows_site_default", assetTestChart, StandaloneOptions{Config: configured(nil)}, open, collapse},
		{"auto_follows_site_open", assetTestChart, StandaloneOptions{Config: configured(map[string]interface{}{"data_display": "open"})}, open, collapse},
		{"auto_follows_site_collapsed", assetTestChart, StandaloneOptions{Config: configured(map[string]interface{}{"data_display": "collapsed"})}, closed, collapse},
		// open: open and kept open, even for titled charts.
		{"open_stays_open", assetTestChart, StandaloneOptions{ChartTable: "open"}, open, keep},
		{"open_titled_stays_open", titled, StandaloneOptions{ChartTable: "open"}, open, keep},
		// closed: explicit opt-in that hides data when scripts don't run.
		{"closed", assetTestChart, StandaloneOptions{ChartTable: "closed"}, closed, collapse},
		{"explicit_overrides_site", assetTestChart, StandaloneOptions{ChartTable: "closed", Config: configured(map[string]interface{}{"data_display": "open"})}, closed, collapse},
		// A chart's own key keeps the site semantics.
		{"chart_key_overrides_option", strings.Replace(assetTestChart, `{"type"`, `{"data_display":"open","type"`, 1), StandaloneOptions{ChartTable: "open"}, open, collapse},
		{"config_fallback", "```chartjs\n{\"type\":\"scatter\",\"data\":{\"datasets\":[]}}\n```\n", StandaloneOptions{}, `<details class="chartjs-data" open><summary>Chart configuration</summary>`, collapse},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := RenderStandalone(tt.source, tt.options)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(result.HTML, tt.markup) {
				t.Fatalf("expected %q in %s", tt.markup, result.HTML)
			}
			if init := chartInitScripts(result); !strings.Contains(init, tt.initial) {
				t.Fatalf("expected initializer to contain %q: %s", tt.initial, init)
			}
			// A closed table keeps a focusable summary for no-JS readers.
			if !strings.Contains(result.HTML, "<summary>") {
				t.Fatalf("chart fallback lost its summary: %s", result.HTML)
			}
		})
	}
	for _, options := range []StandaloneOptions{
		{ChartTable: "collapsed"},
		{Config: configured(map[string]interface{}{"data_display": "sideways"})},
	} {
		if _, err := RenderStandalone(assetTestChart, options); err == nil {
			t.Fatalf("expected chart table error for %+v", options)
		}
	}
	// Invalid modes fail even when the document has no chart.
	if _, err := RenderStandalone("# Plain", StandaloneOptions{ChartTable: "closed-ish"}); err == nil ||
		!strings.Contains(err.Error(), "chart table") {
		t.Fatalf("expected chart table mode error, got %v", err)
	}
}

func TestStandaloneAssets_ValidatesChartTable(t *testing.T) {
	for _, mode := range []string{"", "auto", "open", "closed"} {
		if _, err := StandaloneAssets([]string{"chartjs"}, StandaloneOptions{ChartTable: mode}); err != nil {
			t.Fatalf("chart_table %q: %v", mode, err)
		}
	}
	_, err := StandaloneAssets([]string{"chartjs"}, StandaloneOptions{ChartTable: "bogus"})
	if err == nil || !strings.Contains(err.Error(), "chart table") {
		t.Fatalf("expected chart table error, got %v", err)
	}
}

func TestStandaloneAssets_ChartTableDoesNotChangeAssets(t *testing.T) {
	base, err := StandaloneAssets([]string{"chartjs"}, StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"open", "closed"} {
		other, err := StandaloneAssets([]string{"chartjs"}, StandaloneOptions{ChartTable: mode})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(base, other) {
			t.Fatalf("chart_table %q changed the asset query", mode)
		}
	}
}

func TestRenderStandalone_ChartLibraryKeepsInitializerIDs(t *testing.T) {
	result, err := RenderStandalone(assetTestChart+"\n"+assetTestChart, StandaloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// The plugin's external tag used to be collected as generated-0 and then
	// renamed; the bundled library now takes that slot, so the initializer
	// keeps its historical ID generated-1.
	ids := assetIDs(result.Assets)
	n := len(ids)
	if n < 2 || ids[n-2] != standaloneChartLibrary() || ids[n-1] != "generated-1" {
		t.Fatalf("chart library must directly precede its initializer: %v", ids)
	}
	if strings.Contains(result.Assets[n-1].Content, "<script") || result.Assets[n-2].URL != "" {
		t.Fatalf("library tag leaked into the initializer: %+v", result.Assets[n-2:])
	}
}

// TestStandaloneAssets_3MFModel renders a 3MF model and checks that the render
// and the feature query agree on the 3mf_model feature and on the ordered
// model assets: the shared Three.js runtime, then the package reader before
// the 3MF loader, then the viewer. A 3MF-only document is not an STL model.
func TestStandaloneAssets_3MFModel(t *testing.T) {
	const vendor = "assets/vendor/three-r128/"
	shared := []string{vendor + "three.min.js", vendor + "OrbitControls.js", vendor + "BufferGeometryUtils.js"}
	tests := []struct {
		name     string
		source   string
		features []string
		want     []string
	}{
		{"3mf", "![Part](/assets/models/part.3mf)\n", []string{standaloneFeature3MFModel},
			append(append([]string{}, shared...), vendor+"markata-3mf-package.js", vendor+"3MFLoader.js", "js/md-3d-model.js")},
		{"stl_and_3mf", "![A](/assets/models/a.stl)\n\n![B](/assets/models/b.3mf)\n", []string{standaloneFeature3MFModel, standaloneFeatureSTLModel},
			append(append([]string{}, shared...), vendor+"STLLoader.js", vendor+"markata-3mf-package.js", vendor+"3MFLoader.js", "js/md-3d-model.js")},
	}
	modelAssetIDs := func(assets []RenderAsset) []string {
		ids := []string{}
		for _, id := range assetIDs(assets) {
			if strings.HasPrefix(id, vendor) || id == "js/md-3d-model.js" {
				ids = append(ids, id)
			}
		}
		return ids
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rendered, err := RenderStandalone(tt.source, StandaloneOptions{})
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, name := range []string{standaloneFeature3MFModel, standaloneFeatureSTLModel} {
				if rendered.Features[name] {
					got = append(got, name)
				}
			}
			if !reflect.DeepEqual(got, tt.features) {
				t.Fatalf("render model features = %v, want %v", got, tt.features)
			}
			if got := modelAssetIDs(rendered.Assets); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("render model assets = %v, want %v", got, tt.want)
			}
			queried, err := StandaloneAssets(tt.features, StandaloneOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if got := modelAssetIDs(queried.Assets); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("queried model assets = %v, want %v", got, tt.want)
			}
		})
	}
}
