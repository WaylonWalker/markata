//go:build !js

package plugins

import (
	"html"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/buildcache"
	"github.com/WaylonWalker/markata/pkg/models"

	gomermaid "github.com/zkrebbekx/go-mermaid"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// nativeMermaidPayloads are author-controlled Mermaid sources that tried to
// break out of the native SVG. go-mermaid v0.1.6 writes style colors into
// attributes without escaping them, and the browser parses the result as HTML.
var nativeMermaidPayloads = map[string]string{
	"comment_img":   "graph TD\nA --> B\nstyle A fill:#f00\"/><!--><img src=x onerror=alert(document.domain)>--><rect x=\"0",
	"div_overlay":   "graph TD\nA --> B\nstyle A fill:#f00\"/><div style=\"position:fixed;inset:0\"><a href=\"https://evil.example\">win</a></div><rect x=\"0",
	"meta_refresh":  "graph TD\nA --> B\nstyle A fill:#f00\"/><meta http-equiv=\"refresh\" content=\"0;URL=https://evil.example\"/><rect x=\"0",
	"style_overlay": "graph TD\nA --> B\nstyle A fill:red\" style=\"position:fixed;inset:0",
	"duplicate":     "graph TD\nA --> B\nstyle A stroke:red\" fill=\"blue",
	"script":        "graph TD\nA --> B\nstyle A fill:red\"/><script>alert(1)</script><rect x=\"0",
	"foreign":       "graph TD\nA --> B\nstyle A fill:red\"/><foreignObject width=\"9\" height=\"9\"><body xmlns=\"http://www.w3.org/1999/xhtml\"><img src=\"x\" onerror=\"alert(1)\"/></body></foreignObject><rect x=\"0",
	"xlink_href":    "graph TD\nA --> B\nstyle A fill:red\"/><a xmlns:xlink=\"http://www.w3.org/1999/xlink\" xlink:href=\"javascript:alert(1)\"><text>x</text></a><rect x=\"0",
	"href_js":       "graph TD\nA --> B\nstyle A fill:red\"/><a href=\"javascript:alert(1)\"><text>x</text></a><rect x=\"0",
	"on_attr":       "graph TD\nA --> B\nstyle A fill:red\" onmouseover=\"alert(1)",
	"css_url_js":    "graph TD\nA --> B\nstyle A fill:url(javascript:alert(1))",
	"css_url_host":  "graph TD\nA --> B\nstyle A fill:url(https://evil.example/p.svg#p)",
	"style_close":   "graph TD\nA --> B\nstyle A fill:red\"/><style>&lt;/style&gt;&lt;img src=x onerror=alert(1)&gt;</style><rect x=\"0",
	"label_close":   "graph TD\nA[\"</style><img src=x onerror=alert(1)>\"] --> B",
	"entity_text":   "graph TD\nA --> B\nstyle A fill:red\"/><text>&lt;img src=x onerror=alert(1)&gt;</text><rect x=\"0",
	"entity_attr":   "graph TD\nA --> B\nstyle A fill:&#34; onclick=&#34;alert(1)",
	"classdef":      "graph TD\nA:::evil --> B\nclassDef evil fill:#f00\"/><!--><img src=x onerror=alert(1)>--><rect x=\"0",
	"linkstyle":     "graph TD\nA --> B\nlinkStyle 0 stroke:red\"/><!--><img src=x onerror=alert(1)>--><path d=\"",
	"sequence_rect": "sequenceDiagram\nrect #f00\"/><!--><img src=x onerror=alert(1)>--><rect x=\"0\nAlice->>Bob: hi\nend",
}

// forbiddenMermaidElements may never appear anywhere in rendered output.
var forbiddenMermaidElements = map[string]bool{
	"img": true, "meta": true, "foreignobject": true, "script": true,
	"iframe": true, "style": true, "div": true, "body": true, "object": true,
	"embed": true, "image": true, "use": true, "set": true, "animate": true,
}

// assertNativeMermaidDOMSafe parses markup the way a browser does (HTML5) and
// rejects anything a diagram could use to run script, add page elements,
// overlay the page, or send the reader elsewhere.
func assertNativeMermaidDOMSafe(t *testing.T, markup string, svgOnly bool) {
	t.Helper()
	assertNoDuplicateAttributes(t, markup)
	nodes, err := xhtml.ParseFragment(strings.NewReader(markup), &xhtml.Node{Type: xhtml.ElementNode, Data: "body", DataAtom: atom.Body})
	if err != nil {
		t.Fatalf("parse rendered markup: %v", err)
	}
	if svgOnly {
		roots := 0
		for _, n := range nodes {
			switch {
			case n.Type == xhtml.ElementNode && n.Namespace == "svg" && n.Data == "svg":
				roots++
			case n.Type == xhtml.TextNode && strings.TrimSpace(n.Data) == "":
			default:
				t.Errorf("node outside the SVG root: type=%d data=%q ns=%q\n%s", n.Type, n.Data, n.Namespace, markup)
			}
		}
		if roots != 1 {
			t.Errorf("want exactly one SVG root, got %d:\n%s", roots, markup)
		}
	}
	var walk func(n *xhtml.Node, inSVG bool)
	walk = func(n *xhtml.Node, inSVG bool) {
		if n.Type == xhtml.CommentNode {
			t.Errorf("comment survived: %q", n.Data)
		}
		if n.Type == xhtml.ElementNode {
			name := strings.ToLower(n.Data)
			if forbiddenMermaidElements[name] {
				t.Errorf("forbidden element <%s> (ns %q) in output:\n%s", name, n.Namespace, markup)
			}
			if inSVG && n.Namespace != "svg" {
				t.Errorf("element <%s> escaped the SVG namespace:\n%s", name, markup)
			}
			if name == "svg" && n.Namespace == "svg" {
				inSVG = true
			}
			for _, a := range n.Attr {
				key := strings.ToLower(a.Key)
				value := strings.ToLower(strings.Join(strings.Fields(a.Val), ""))
				if strings.HasPrefix(key, "on") {
					t.Errorf("event attribute %s=%q on <%s>", a.Key, a.Val, name)
				}
				if inSVG && key == "style" {
					t.Errorf("style attribute %q on SVG <%s>", a.Val, name)
				}
				if strings.Contains(value, "position:fixed") || strings.Contains(value, "inset:") {
					t.Errorf("overlay CSS %s=%q on <%s>", a.Key, a.Val, name)
				}
				if strings.Contains(value, "javascript:") || strings.Contains(value, "data:") ||
					strings.Contains(value, "evil.example") || strings.Contains(value, "url=") {
					t.Errorf("unsafe URL %s=%q on <%s>", a.Key, a.Val, name)
				}
				if inSVG && (key == "href" || a.Namespace == "xlink") && name != "a" {
					t.Errorf("href %q on SVG <%s>", a.Val, name)
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inSVG)
		}
	}
	for _, n := range nodes {
		walk(n, false)
	}
}

// assertNoDuplicateAttributes tokenizes markup and rejects any start tag that
// repeats an attribute. Browsers keep the first; other parsers keep the last.
func assertNoDuplicateAttributes(t *testing.T, markup string) {
	t.Helper()
	z := xhtml.NewTokenizer(strings.NewReader(markup))
	for {
		tt := z.Next()
		if tt == xhtml.ErrorToken {
			return
		}
		if tt != xhtml.StartTagToken && tt != xhtml.SelfClosingTagToken {
			continue
		}
		tok := z.Token()
		seen := map[string]bool{}
		for _, a := range tok.Attr {
			key := strings.ToLower(a.Namespace + ":" + a.Key)
			if seen[key] {
				t.Errorf("duplicate attribute %q on <%s>:\n%s", a.Key, tok.Data, markup)
			}
			seen[key] = true
		}
	}
}

func newTestNativeMermaidRenderer(t *testing.T, palette *mermaidPaletteColors) mermaidRenderer {
	t.Helper()
	cfg := models.NewMermaidConfig()
	cfg.Mode = mermaidModeGo
	renderer, err := newMermaidRenderer(cfg, palette)
	if err != nil {
		t.Fatal(err)
	}
	return renderer
}

func TestNativeMermaid_InjectionPayloadsStayInsideSVG(t *testing.T) {
	palette := &mermaidPaletteColors{Background: "#1e1e2e", Surface: "#313244", TextColor: "#cdd6f4", Accent: "#cba6f7"}
	for _, withPalette := range []bool{false, true} {
		var colors *mermaidPaletteColors
		if withPalette {
			colors = palette
		}
		renderer := newTestNativeMermaidRenderer(t, colors)
		for name, source := range nativeMermaidPayloads {
			t.Run(name, func(t *testing.T) {
				svg, err := renderer.render(source)
				if err != nil {
					// Refusing to render is safe; nothing reaches the page.
					t.Logf("payload refused: %v", err)
					return
				}
				assertNativeMermaidDOMSafe(t, svg, true)
			})
		}
	}
}

// The default standalone render (markata.render() in Python) embeds native SVG.
func TestRenderStandalone_NativeMermaidInjectionPayloads(t *testing.T) {
	for name, source := range nativeMermaidPayloads {
		t.Run(name, func(t *testing.T) {
			result, err := RenderStandalone("```mermaid\n"+source+"\n```\n", StandaloneOptions{})
			if err != nil {
				t.Logf("payload refused: %v", err)
				return
			}
			assertNativeMermaidDOMSafe(t, result.HTML, false)
		})
	}
}

// The accessibility pass (titles, descriptions, id prefixes) runs on the
// sanitized SVG in processPost. It must not reintroduce unsafe markup, even
// with a hostile fence title and hostile diagram labels.
func TestNativeMermaid_AccessibilityPassKeepsSanitizedSVGSafe(t *testing.T) {
	hostileTitle := html.EscapeString(`"><img src=x onerror=alert(1)><svg onload=alert(1) x="`)
	for name, source := range nativeMermaidPayloads {
		t.Run(name, func(t *testing.T) {
			p := NewMermaidPlugin()
			p.config.Mode = mermaidModeGo
			p.config.Lightbox = false
			p.renderer = newNativeMermaidRenderer(p.config, nil)
			article := `<pre><code class="language-mermaid" data-title="` + hostileTitle + `">` +
				html.EscapeString(source) + "</code></pre>\n"
			post := &models.Post{Path: "a11y-security.md", ArticleHTML: article}
			if err := p.processPost(post); err != nil {
				// Refusing to render is safe; nothing reaches the page.
				t.Logf("payload refused: %v", err)
				return
			}
			assertNativeMermaidDOMSafe(t, post.ArticleHTML, false)
			if strings.Contains(post.ArticleHTML, "<svg") && !strings.Contains(post.ArticleHTML, "aria-labelledby=") {
				t.Fatalf("rendered SVG skipped the accessibility pass:\n%s", post.ArticleHTML)
			}
		})
	}
}

// The output sanitizer alone is the trust boundary: feed it go-mermaid's raw
// output for each payload, without the source-level style filter.
func TestSanitizeNativeMermaidSVG_RawGoMermaidPayloads(t *testing.T) {
	for name, source := range nativeMermaidPayloads {
		t.Run(name, func(t *testing.T) {
			raw, err := gomermaid.Render(source)
			if err != nil {
				t.Skipf("go-mermaid rejects payload: %v", err)
			}
			out, err := sanitizeNativeMermaidSVG(raw)
			if err != nil {
				t.Logf("refused: %v", err)
				return
			}
			assertNativeMermaidDOMSafe(t, string(out), true)
		})
	}
}

// The sanitizer works on any SVG, not only what go-mermaid emits today.
func TestSanitizeNativeMermaidSVG_RemovesActiveContent(t *testing.T) {
	const open = `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10" viewBox="0 0 10 10">`
	for name, body := range map[string]string{
		"comment":       `<rect fill="#f00"/><!--><img src=x onerror=alert(1)>--><rect x="0"/>`,
		"cdata":         `<text><![CDATA[</text><img src=x onerror=alert(1)>]]></text>`,
		"proc_inst":     `<?xml-stylesheet href="https://evil.example/x.css"?><rect/>`,
		"script":        `<script>alert(1)</script>`,
		"foreignObject": `<foreignObject><div xmlns="http://www.w3.org/1999/xhtml" style="position:fixed;inset:0">x</div></foreignObject>`,
		"style_element": `<style>&lt;/style&gt;&lt;img src=x onerror=alert(1)&gt;</style>`,
		"div":           `<div style="position:fixed;inset:0"><a href="https://evil.example">x</a></div>`,
		"meta":          `<meta http-equiv="refresh" content="0;URL=https://evil.example"/>`,
		"event":         `<rect onload="alert(1)" onclick="alert(2)"/>`,
		"style_attr":    `<rect fill="red" style="position:fixed;inset:0"/>`,
		"duplicate":     `<rect fill="red" fill="url(https://evil.example/x)"/>`,
		"href_js":       `<a href="javascript:alert(1)"><text>x</text></a>`,
		"href_entity":   `<a href="java&#x09;script:alert(1)"><text>x</text></a>`,
		"xlink":         `<a xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="javascript:alert(1)"><text>x</text></a>`,
		"rect_href":     `<rect href="https://evil.example/x"/>`,
		"css_url":       `<rect fill="url(javascript:alert(1))" stroke="url(https://evil.example/p)"/>`,
		"expression":    `<rect fill="expression(alert(1))"/>`,
		"quote_value":   `<rect fill="red&quot; onclick=&quot;alert(1)"/>`,
		"entity_text":   `<text>&lt;img src=x onerror=alert(1)&gt;</text>`,
		"html_ns":       `<html:img xmlns:html="http://www.w3.org/1999/xhtml" src="x" onerror="alert(1)"/>`,
		"image":         `<image href="https://evil.example/p.png"/>`,
		"use":           `<use href="https://evil.example/s.svg#x"/>`,
		"animate":       `<a><animate attributeName="href" to="javascript:alert(1)"/><text>x</text></a>`,
		"extra_root":    `</svg><img src="x" onerror="alert(1)"/><svg>`,
	} {
		t.Run(name, func(t *testing.T) {
			out, err := sanitizeNativeMermaidSVG([]byte(open + body + `</svg>`))
			if err != nil {
				t.Logf("refused: %v", err)
				return
			}
			assertNativeMermaidDOMSafe(t, string(out), true)
			if err := validateNativeMermaidSVG(out); err != nil {
				t.Errorf("sanitized SVG fails the output gate: %v\n%s", err, out)
			}
		})
	}
}

func TestSanitizeNativeMermaidSVG_KeepsDiagramMarkup(t *testing.T) {
	input := `<svg xmlns="http://www.w3.org/2000/svg" role="img" width="120" height="40" viewBox="0 0 120 40" font-family="DejaVu Sans, sans-serif" font-size="16">
  <title>Flow &amp; more</title>
  <defs><marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="#333"/></marker></defs>
  <g stroke-width="4" stroke-dasharray="5 5"><rect x="1" y="2" width="30" height="20" rx="6" fill="var(--color-surface, #313244)" stroke="#f66"/></g>
  <path d="M1,2 L3,4" fill="none" stroke="#333" marker-end="url(#arrow)"/>
  <a href="https://example.com/docs" target="_blank"><text x="5" y="15" text-anchor="middle" font-weight="bold" transform="rotate(-45 5 15)">a &lt; b <tspan x="5" y="30">&amp; c</tspan></text></a>
</svg>`
	out, err := sanitizeNativeMermaidSVG([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	for _, want := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg" role="img" width="120" height="40" viewBox="0 0 120 40" font-family="DejaVu Sans, sans-serif" font-size="16">`,
		`<title>Flow &amp; more</title>`,
		`<marker id="arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="#333"/></marker>`,
		`<g stroke-width="4" stroke-dasharray="5 5"><rect x="1" y="2" width="30" height="20" rx="6" fill="var(--color-surface, #313244)" stroke="#f66"/></g>`,
		`marker-end="url(#arrow)"`,
		`<a href="https://example.com/docs" target="_blank" rel="noopener noreferrer">`,
		`transform="rotate(-45 5 15)">a &lt; b <tspan x="5" y="30">&amp; c</tspan></text></a>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("sanitized SVG lost %s\n%s", want, got)
		}
	}
	assertNativeMermaidDOMSafe(t, got, true)
}

// Legitimate style and classDef colors keep rendering after both layers.
func TestNativeMermaid_SafeStylesStillApply(t *testing.T) {
	renderer := newTestNativeMermaidRenderer(t, nil)
	svg, err := renderer.render("flowchart LR\nA:::green --> B\nclassDef green fill:#9f6,stroke:#333\nstyle B fill:#bbf,stroke:#f66,stroke-width:2px,color:#fff,stroke-dasharray: 5 5\nlinkStyle 0 stroke:#ff3,stroke-width:4px")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`fill="#9f6"`, `stroke="#333"`, `fill="#bbf"`, `stroke="#f66"`, `stroke-width="2"`, `stroke-dasharray="5 5"`, `fill="#fff"`, `stroke="#ff3"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("safe style lost %s:\n%s", want, svg)
		}
	}
}

func TestSanitizeNativeMermaidSource_StyleDirectives(t *testing.T) {
	tests := []struct{ in, want string }{
		{"style A fill:#f9f,stroke:#333,stroke-width:4px", "style A fill:#f9f,stroke:#333,stroke-width:4px"},
		{"  classDef ok fill:var(--x),color:rgb(1 2 3)", "  classDef ok fill:var(--x),color:rgb(1 2 3)"},
		{"style A fill:red\" style=\"position:fixed;inset:0", ""},
		{"style A fill:#0f0,stroke:x\"/><img src=x onerror=alert(1)>", "style A fill:#0f0"},
		{"classDef evil fill:#f00\"/><!--><img src=x>--><rect x=\"0", ""},
		{"linkStyle 0 stroke:url(javascript:alert(1)),stroke-width:2px", "linkStyle 0 stroke-width:2px"},
		{"style A fill:&#34;", ""},
		{"style A fill:expression(alert(1))", ""},
		{"A --> B", "A --> B"},
		{"A[\"style A fill:<b>\"] --> B", "A[\"style A fill:<b>\"] --> B"},
	}
	for _, tt := range tests {
		if got := sanitizeNativeMermaidSource(tt.in); got != tt.want {
			t.Errorf("sanitizeNativeMermaidSource(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// Cached SVG from builds before the sanitizer must never be reused, and pages
// cached with that SVG (or raw admonition titles) must be rebuilt.
func TestNativeMermaid_CacheKeysInvalidatePreSanitizerOutput(t *testing.T) {
	if mermaidSVGCacheRevision != "mermaid-svg-v3" {
		t.Fatalf("mermaidSVGCacheRevision = %q, want mermaid-svg-v3 for the updated SVG sanitizer", mermaidSVGCacheRevision)
	}
	if nativeMermaidVersion != "go-mermaid/v0.4.3" || buildcache.CacheVersion < 7 {
		t.Fatalf("native renderer/version cache keys are stale: %s, %d", nativeMermaidVersion, buildcache.CacheVersion)
	}
	p := NewMermaidPlugin()
	p.config.Mode = mermaidModeGo
	p.renderKey = nativeMermaidVersion
	if hash := p.diagramRenderHash("graph TD\nA --> B"); hash == "" {
		t.Fatal("native Mermaid render hash is empty")
	}
	if buildcache.CacheVersion < 4 {
		t.Fatalf("buildcache.CacheVersion = %d; pages cached before v0.17.1 must be rebuilt", buildcache.CacheVersion)
	}
}

func TestNativeMermaid_SanitizerKeepsNewSafeGeometry(t *testing.T) {
	input := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><defs><marker id="arrow" markerUnits="userSpaceOnUse"/></defs><ellipse cx="5" cy="5" rx="4" ry="2" stroke-linejoin="round" stroke-linecap="round" onload="alert(1)"/><path d="M0 0 L5 5" marker-start="url(#arrow)" marker-end="url(https://evil.example/a.svg#x)"/></svg>`)
	svg, err := sanitizeNativeMermaidSVG(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateNativeMermaidSVG(svg); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<ellipse`, `ry="2"`, `markerUnits="userSpaceOnUse"`, `stroke-linejoin="round"`, `stroke-linecap="round"`, `marker-start="url(#arrow)"`} {
		if !strings.Contains(string(svg), want) {
			t.Errorf("sanitized SVG missing %s", want)
		}
	}
	assertNativeMermaidDOMSafe(t, string(svg), true)
}
