package plugins

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"

	qrcode "github.com/skip2/go-qrcode"
)

// standaloneExternalRefRegex finds attributes that make a browser fetch a URL.
var standaloneExternalRefRegex = regexp.MustCompile(`<(?:img|iframe|script|link|source|video|audio|embed|object)\b[^>]*\s(?:src|href|poster|data)="https?://`)

func renderStandaloneForTest(t *testing.T, source string, options StandaloneOptions) *StandaloneResult {
	t.Helper()
	result, err := RenderStandalone(source, options)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestRenderStandalone_PortedSiteTransforms(t *testing.T) {
	tests := []struct {
		name, source, feature string
		want                  []string
		absent                []string
	}{
		{
			name: "csv fence", source: "```csv\nname,count\nalpha,1\n```", feature: "csv",
			want: []string{`<table class="csv-table">`, "<th>name</th>", "<td>alpha</td>"}, absent: []string{"language-csv"},
		},
		{
			name: "contribution graph", source: "```contribution-graph\n{\"data\":[{\"date\":\"2024-01-01\",\"value\":3}]}\n```", feature: "contribution_graph",
			want: []string{`<div class="contribution-graph-container"><svg`}, absent: []string{"language-contribution-graph", "code-block", "cal-heatmap"},
		},
		{
			name: "video image", source: "![Demo](clip.mp4)", feature: "video",
			want: []string{`<video`, `class="md-video"`, `preload="none"`, `<source src="clip.mp4" type="video/mp4">`}, absent: []string{"<img"},
		},
		{
			name: "youtube link", source: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=30", feature: "youtube",
			want: []string{`embed-card-offline youtube-embed-offline`, `href="https://www.youtube.com/watch?v=dQw4w9WgXcQ&amp;t=30"`, "YouTube video"}, absent: []string{"<iframe"},
		},
		{
			name: "external embed", source: "![embed](https://example.com/article)", feature: "embed_cards",
			want: []string{`embed-card-offline`, `href="https://example.com/article"`, "example.com"}, absent: []string{"<img"},
		},
		{
			name: "external embed options", source: "![embed](https://example.com/a|center)", feature: "embed_cards",
			want: []string{`href="https://example.com/a"`},
		},
		{
			name: "titled external embed", source: "![embed](https://example.com/t \"Launch notes\")", feature: "embed_cards",
			want: []string{`embed-card-offline`, `href="https://example.com/t"`, "Launch notes"}, absent: []string{"<img", "<figure"},
		},
		{
			name: "inline external embed", source: "Read ![embed](https://example.com/i) today.", feature: "embed_cards",
			want: []string{`<p>Read <a class="embed-link-offline" href="https://example.com/i" target="_blank" rel="noopener noreferrer">example.com</a> today.</p>`}, absent: []string{"<img"},
		},
		{
			name: "attribute order and reference embed", source: "![embed][ref]\n\n[ref]: https://example.com/r 'Ref title'", feature: "embed_cards",
			want: []string{`href="https://example.com/r"`, "Ref title"}, absent: []string{"<img"},
		},
		{
			name: "bracket embed", source: "[!embed](https://example.com/b)", feature: "embed_cards",
			want: []string{`href="https://example.com/b"`, "embed-card-offline"},
		},
		{
			name: "qr container", source: "::: wa-qr {value=\"https://markata.dev\" size=\"96\"}\n:::", feature: "qr",
			want: []string{`<figure class="md-qr"><svg`, `width="96"`, `aria-label="QR code: https://markata.dev"`}, absent: []string{"wa-qr"},
		},
		{
			// Without raw HTML, the container attribute allowlist must keep
			// every setting the standalone QR and details renderers read.
			name: "qr container settings", source: "::: wa-qr {value=\"https://markata.dev\" fill=\"#123\" background=\"#fafafa\" error-correction=\"H\"}\n:::", feature: "qr",
			want: []string{`fill="#123"`, `fill="#fafafa"`},
		},
		{
			name: "details container open", source: "::: wa-details {summary=\"More\" open=\"open\"}\nShown.\n:::", feature: "details",
			want: []string{`<details class="md-details" open><summary>More</summary>`},
		},
		{
			name: "details container", source: "::: wa-details {summary=\"More\"}\nHidden.\n:::", feature: "details",
			want: []string{`<details class="md-details"><summary>More</summary><p>Hidden.</p></details>`},
		},
		{
			name: "wikilinks", source: "See [[some-post]] and [[other|Other & text]].", feature: "site_only_fallbacks",
			want: []string{`<span class="md-site-only" data-site-only="wikilink" data-target="some-post">some-post</span>`, `data-target="other">Other &amp; text</span>`}, absent: []string{"[["},
		},
		{
			name: "internal embed", source: "![[some-post|A post]]", feature: "site_only_fallbacks",
			want: []string{`data-site-only="internal_embed" data-target="some-post">A post</span>`}, absent: []string{"![["},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := renderStandaloneForTest(t, tt.source, StandaloneOptions{InlineAssets: true})
			if !r.Features[tt.feature] {
				t.Fatalf("missing feature %s: %v", tt.feature, r.Features)
			}
			for _, want := range tt.want {
				if !strings.Contains(r.HTML, want) {
					t.Errorf("missing %q in %s", want, r.HTML)
				}
			}
			for _, absent := range tt.absent {
				if strings.Contains(r.HTML, absent) {
					t.Errorf("unexpected %q in %s", absent, r.HTML)
				}
			}
			if strings.Contains(r.HTML, "<script") {
				t.Fatal("generated scripts leaked into fragment")
			}
			if ref := standaloneExternalRefRegex.FindString(r.HTML + r.HeadHTML + r.BodyEndHTML); ref != "" {
				t.Fatalf("output fetches an external URL: %s", ref)
			}
			assertStandaloneInlineTags(t, r.HeadHTML+r.BodyEndHTML)
		})
	}
}

func TestRenderStandalone_GitHubAlerts(t *testing.T) {
	r := renderStandaloneForTest(t, "> [!CAUTION]\n> Back up first.", StandaloneOptions{InlineAssets: true})
	if !strings.Contains(r.HTML, `<div class="admonition caution" data-alert="caution">`) || !r.Features[standaloneFeatureAdmonitions] ||
		!r.Features[standaloneFeatureGitHubAlerts] {
		t.Fatalf("alert did not render as an admonition: %s %v", r.HTML, r.Features)
	}
	found := false
	for _, asset := range r.Assets {
		found = found || asset.ID == "css/admonitions.css"
	}
	if !found {
		t.Fatal("alert did not select admonition CSS")
	}
	plain := renderStandaloneForTest(t, "!!! caution\n    Classic.", StandaloneOptions{})
	if plain.Features[standaloneFeatureGitHubAlerts] || !plain.Features[standaloneFeatureAdmonitions] {
		t.Fatalf("classic admonition reported as an alert: %v", plain.Features)
	}
}

func TestRenderStandalone_RelativeEmbedImageIsUnchanged(t *testing.T) {
	r := renderStandaloneForTest(t, "![embed](local/diagram.png)", StandaloneOptions{})
	if !strings.Contains(r.HTML, `<img src="local/diagram.png" alt="embed">`) || r.Features[standaloneFeatureEmbedCards] {
		t.Fatalf("local image must stay an image: %s", r.HTML)
	}
}

func TestRenderStandalone_QRCodeErrorsAreVisible(t *testing.T) {
	tests := []struct{ name, source, want string }{
		{"too long", "::: wa-qr {value=\"" + strings.Repeat("x", 3000) + "\" error-correction=\"H\"}\n:::", "cannot encode 3000 bytes"},
		{"empty", "::: wa-qr\n:::", "add a value attribute"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := renderStandaloneForTest(t, tt.source, StandaloneOptions{})
			if !strings.Contains(r.HTML, `<div class="md-qr md-qr-error" role="note"><p>QR code error: `) || !strings.Contains(r.HTML, tt.want) {
				t.Fatalf("missing visible QR error %q: %s", tt.want, r.HTML)
			}
			if r.Features[standaloneFeatureQR] || strings.Contains(r.HTML, "wa-qr") {
				t.Fatalf("failed QR code reported as rendered: %s %v", r.HTML, r.Features)
			}
		})
	}
}

func TestRenderStandalone_SiteSyntaxInCodeIsUnchanged(t *testing.T) {
	source := "`[[slug]]` and `![embed](https://example.com)`\n\n```text\n[[slug]]\n![[note.png]]\n```"
	r := renderStandaloneForTest(t, source, StandaloneOptions{})
	for _, want := range []string{"<code>[[slug]]</code>", "<code>![embed](https://example.com)</code>", ">[[slug]]\n", ">![[note.png]]\n"} {
		if !strings.Contains(r.HTML, want) {
			t.Errorf("code changed; missing %q in %s", want, r.HTML)
		}
	}
	if r.Features[standaloneFeatureSiteOnly] || r.Features[standaloneFeatureEmbedCards] {
		t.Fatalf("code samples set fallback features: %v", r.Features)
	}
}

func TestRenderStandalone_AttachmentEmbedsStayRelative(t *testing.T) {
	r := renderStandaloneForTest(t, "![[images/diagram.png|Diagram]]\n\n![[clip.webm]]", StandaloneOptions{})
	if !strings.Contains(r.HTML, `<img src="images/diagram.png" alt="Diagram">`) {
		t.Fatalf("attachment image not rendered: %s", r.HTML)
	}
	if !strings.Contains(r.HTML, `<source src="clip.webm" type="video/webm">`) {
		t.Fatalf("attachment video not rendered: %s", r.HTML)
	}
}

func TestRenderStandalone_ContributionGraphNeedsData(t *testing.T) {
	r := renderStandaloneForTest(t, "```contribution-graph\n{\"options\":{}}\n```", StandaloneOptions{})
	if !strings.Contains(r.HTML, "contribution-graph-error") || !strings.Contains(r.HTML, "only available in a site build") {
		t.Fatalf("missing data error: %s", r.HTML)
	}
	r = renderStandaloneForTest(t, "```contribution-graph\n{\"data\":[{\"date\":\"2024-01-01\",\"value\":1}],\"options\":{\"domain\":\"month\"}}\n```", StandaloneOptions{})
	if !strings.Contains(r.HTML, "contribution-graph-error") || strings.Contains(r.HTML, "<script") || len(r.Assets) > 4 {
		t.Fatalf("unsupported layout must fail without client assets: %s", r.HTML)
	}
}

func TestRenderStandalone_ConfigDisablesPortedTransforms(t *testing.T) {
	config := &models.Config{Extra: map[string]interface{}{
		"csv_fence": map[string]interface{}{"enabled": false},
		"youtube":   map[string]interface{}{"enabled": false},
		"embeds":    map[string]interface{}{"enabled": false},
	}}
	source := "```csv\na,b\n```\n\nhttps://youtu.be/dQw4w9WgXcQ\n\n![embed](https://example.com/x)"
	r := renderStandaloneForTest(t, source, StandaloneOptions{Config: config})
	if r.Features[standaloneFeatureCSV] || r.Features[standaloneFeatureYouTube] || r.Features[standaloneFeatureEmbedCards] {
		t.Fatalf("disabled transforms still ran: %v", r.Features)
	}
}

func TestStandaloneQRCodeSVG_MatchesEncoder(t *testing.T) {
	svg, err := standaloneQRCodeSVG("https://markata.dev", map[string]string{"fill": "red;}", "background": "#123"})
	if err != nil {
		t.Fatal(err)
	}
	code, err := qrcode.New("https://markata.dev", qrcode.Medium)
	if err != nil {
		t.Fatal(err)
	}
	bitmap := code.Bitmap()
	segments := regexp.MustCompile(`M(\d+) (\d+)h(\d+)v1h-(\d+)z`).FindAllStringSubmatch(svg, -1)
	painted := make(map[[2]int]bool)
	for _, segment := range segments {
		x, errX := strconv.Atoi(segment[1])
		y, errY := strconv.Atoi(segment[2])
		width, errWidth := strconv.Atoi(segment[3])
		if errX != nil || errY != nil || errWidth != nil || segment[3] != segment[4] {
			t.Fatalf("malformed run %q", segment[0])
		}
		for i := 0; i < width; i++ {
			painted[[2]int{x + i, y}] = true
		}
	}
	dark := 0
	for y, row := range bitmap {
		for x, on := range row {
			if on {
				dark++
			}
			if on != painted[[2]int{x, y}] {
				t.Fatalf("module (%d,%d): encoder %v, SVG %v", x, y, on, painted[[2]int{x, y}])
			}
		}
	}
	if len(segments) >= dark {
		t.Fatalf("runs were not merged: %d segments for %d dark modules", len(segments), dark)
	}
	if !strings.Contains(svg, `fill="#000"`) || !strings.Contains(svg, `fill="#123"`) {
		t.Fatalf("colors not sanitized: %s", svg)
	}
	if _, err := standaloneQRCodeSVG("", nil); err == nil {
		t.Fatal("empty value must fail")
	}
}

func TestRenderMarkdown_ContributionGraphFenceHasNoCodeChrome(t *testing.T) {
	got, err := NewRenderMarkdownPlugin().renderArticleHTML("```contribution-graph\n{\"data\":[]}\n```")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, `<pre><code class="language-contribution-graph">`) || strings.Contains(got, "code-block") {
		t.Fatalf("contribution graph fence must reach its plugin as a plain fence: %q", got)
	}
}
