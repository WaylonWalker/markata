package plugins

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	xhtml "golang.org/x/net/html"

	"github.com/WaylonWalker/markata/pkg/palettes"
)

// renderSafeAttrsForTest renders standalone HTML in safe attribute mode.
func renderSafeAttrsForTest(t *testing.T, source string) string {
	t.Helper()
	result, err := RenderStandalone(source, StandaloneOptions{MermaidMode: "client", SafeAttrs: true})
	if err != nil {
		t.Fatalf("RenderStandalone(safe) error = %v", err)
	}
	return result.HTML
}

// renderSafeAttrsNoTypographerForTest renders in safe mode without smart
// quotes, so quoted attribute values in inline attribute blocks are parsed.
func renderSafeAttrsNoTypographerForTest(t *testing.T, source string) string {
	t.Helper()
	config := DefaultMarkdownExtensionConfig()
	config.TypographerEnabled = false
	md := createMarkdownRenderer(palettes.DefaultChromaThemeDark, false, config, false)
	enableSafeAttributes(md)
	var output bytes.Buffer
	if err := md.Convert([]byte(source), &output); err != nil {
		t.Fatalf("Convert() error = %v", err)
	}
	return output.String()
}

// safeAttrURLNames are attributes whose value a browser loads or navigates to.
var safeAttrURLNames = map[string]bool{
	"href": true, "src": true, "action": true, "formaction": true, "srcset": true, "poster": true,
	"background": true, "ping": true, "data": true, "cite": true, "codebase": true, "xlink:href": true,
}

// frameworkAttribute reports names that htmx, Alpine, Vue, Angular,
// Knockout, Rails UJS, Turbo or Stimulus act on.
func frameworkAttribute(name string) bool {
	name = strings.TrimPrefix(name, "data-")
	for _, prefix := range []string{"hx-", "x-", "v-", "ng-", "bind", "method", "remote", "turbo", "controller", "action", ":", "@"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return name == "is" || name == "popover"
}

// safeAttrTextNames may carry an authored marker as plain text.
func safeAttrTextName(name string) bool {
	switch name {
	case "id", "class", "role", "title", "alt", "aria-label":
		return true
	}
	return strings.HasPrefix(name, "data-") || strings.HasPrefix(name, "aria-")
}

// assertNoActiveContent fails when rendered HTML contains anything an
// attacker's Markdown could use to run script or restyle the page. Payloads
// in the tests use the marker "pwn" so authored values can be told apart
// from renderer-generated markup.
func assertNoActiveContent(t *testing.T, source, rendered string) {
	t.Helper()
	z := xhtml.NewTokenizer(strings.NewReader(rendered))
	for {
		tokenType := z.Next()
		if tokenType == xhtml.ErrorToken {
			return
		}
		if tokenType != xhtml.StartTagToken && tokenType != xhtml.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		switch token.Data {
		case "script", "iframe", "object", "embed", "base", "meta", "link", "form", "frame", "frameset", "applet", "template":
			t.Errorf("source %q rendered a <%s> element:\n%s", source, token.Data, rendered)
		}
		for _, attr := range token.Attr {
			name := strings.ToLower(attr.Key)
			if attr.Namespace != "" {
				name = attr.Namespace + ":" + name
			}
			value := strings.ToLower(attr.Val)
			if strings.HasPrefix(name, "on") {
				t.Errorf("source %q rendered event handler %s=%q:\n%s", source, name, attr.Val, rendered)
			}
			if strings.Contains(name, "pwn") || strings.Contains(name, ":href") {
				t.Errorf("source %q rendered authored attribute name %q:\n%s", source, name, rendered)
			}
			if safeAttrURLNames[name] {
				if !safeAttributeURL(attr.Val, name == "src") {
					t.Errorf("source %q rendered unsafe URL %s=%q:\n%s", source, name, attr.Val, rendered)
				}
				continue
			}
			if frameworkAttribute(name) {
				t.Errorf("source %q rendered framework directive %s=%q:\n%s", source, name, attr.Val, rendered)
			}
			if strings.Contains(value, "pwn") && !safeAttrTextName(name) {
				t.Errorf("source %q let authored text reach %s=%q:\n%s", source, name, attr.Val, rendered)
			}
		}
	}
}

func TestSafeAttributeAllowed(t *testing.T) {
	tests := []struct {
		name, value string
		want        bool
	}{
		{"id", "intro", true},
		{"id", "Ünïcode_id-1:2.3", true},
		{"id", "", false},
		{"id", `a"b`, false},
		{"id", "a'b", false},
		{"id", "a b", false},
		{"id", "a<b", false},
		{"id", "a&b", false},
		{"id", "a=b", false},
		{"id", "a/b", false},
		{"id", "a\\b", false},
		{"id", "a`b", false},
		{"id", "a\x00b", false},
		{"id", strings.Repeat("a", 1025), false},
		{"class", "md-card wide", true},
		{"class", `md-card onclick="x`, true}, // invalid tokens are dropped, valid ones kept
		{"class", `md-card" onclick="x`, false},
		{"class", `"`, false},
		{"CLASS", "x", true},
		{"role", "note", true},
		{"title", `any "text" <here>`, true},
		{"aria-label", "Label", true},
		{"aria-describedby", "x", true},
		{"data-columns", "3", true},
		{"data-road-progress-mode", "scroll", true},
		{"DATA-TONE", "info", true},
		{"data-highlight", "a", true},
		{"data-show", "a", true},
		{"data-mark", "a", true},
		{"data-caption", "a", true},
		{"data-custom", "1", false},
		{"data-hx-post", "/delete", false},
		{"data-hx-on-click", "alert(1)", false},
		{"data-hx-on:click", "alert(1)", false},
		{"data-hx-trigger", "load", false},
		{"data-bind", "click: x", false},
		{"data-ng-click", "x", false},
		{"data-ng-init", "x", false},
		{"data-method", "delete", false},
		{"data-remote", "true", false},
		{"data-turbo-method", "delete", false},
		{"data-x-init", "x", false},
		{"data-action", "click->x#y", false},
		{"data-controller", "x", false},
		{"hx-post", "/x", false},
		{"x-init", "x", false},
		{"x-data", "{}", false},
		{"@click", "x", false},
		{":class", "x", false},
		{"v-on:click", "x", false},
		{"ng-click", "x", false},
		{"is", "x-evil", false},
		{"data_x", "1", false},
		{"data-", "1", false},
		{"data--x", "1", false},
		{"data-x-", "1", false},
		{"data-x:y", "1", false},
		{"data-x.y", "1", false},
		{`data-x"`, "1", false},
		{"data-markata-model", "", false},
		{"DATA-MARKATA-STL-MODEL", "", false},
		{"onclick", "x", false},
		{"ONCLICK", "x", false},
		{"onmouseover", "x", false},
		{"style", "color:red", false},
		{"href", "/docs/", false},
		{"src", "https://example.com/a.png", false},
		{"action", "/x", false},
		{"formaction", "/x", false},
		{"xlink:href", "#x", false},
		{"srcset", "a.png 1x", false},
		{"tabindex", "1", false},
		{"contenteditable", "true", false},
		{"hidden", "", false},
		{"autofocus", "", false},
		{"popover", "", false},
		{"target", "_blank", false},
		{"label", "Tab", false},
		{"variant", "brand", false},
	}
	for _, tt := range tests {
		if got := safeAttributeAllowed(tt.name, tt.value); got != tt.want {
			t.Errorf("safeAttributeAllowed(%q, %q) = %v, want %v", tt.name, tt.value, got, tt.want)
		}
	}
}

func TestSafeAttributeURL(t *testing.T) {
	tests := []struct {
		url         string
		link, image bool
	}{
		{"https://example.com/", true, true},
		{"http://example.com/a.png", true, true},
		{"HTTPS://EXAMPLE.COM/", true, true},
		{"/relative/path", true, true},
		{"relative.png", true, true},
		{"#fragment", true, true},
		{"?query=1", true, true},
		{"//example.com/a.png", true, true},
		{"path/with:colon", true, true},
		{"mailto:a@example.com", true, false},
		{"tel:+15551234", true, false},
		{"javascript:alert(1)", false, false},
		{"JaVaScRiPt:alert(1)", false, false},
		{" javascript:alert(1)", false, false},
		{"\x01javascript:alert(1)", false, false},
		{"java\tscript:alert(1)", false, false},
		{"java\nscript:alert(1)", false, false},
		{"java\rscript:alert(1)", false, false},
		{"javascript\t:alert(1)", false, false},
		{"vbscript:msgbox(1)", false, false},
		{"VBScript:msgbox(1)", false, false},
		{"data:text/html;base64,PHNjcmlwdD4=", false, false},
		{"data:image/svg+xml;base64,PHN2Zz4=", false, false},
		{"data:image/png;base64,AAAA", false, true},
		{"data:image/gif,AAAA", false, true},
		{"data:image/jpeg;base64,AAAA", false, true},
		{"data:image/webp;base64,AAAA", false, true},
		{"data:image/pngx;base64,AAAA", false, false},
		{"file:///etc/passwd", false, false},
		{"ftp://example.com/a.png", false, false},
		{"ms-msdt:/id", false, false},
		{"intent://x#Intent;end", false, false},
		{"blob:https://example.com/x", false, false},
	}
	for _, tt := range tests {
		if got := safeAttributeURL(tt.url, false); got != tt.link {
			t.Errorf("safeAttributeURL(%q, link) = %v, want %v", tt.url, got, tt.link)
		}
		if got := safeAttributeURL(tt.url, true); got != tt.image {
			t.Errorf("safeAttributeURL(%q, image) = %v, want %v", tt.url, got, tt.image)
		}
	}
}

// safeAttrsAdversarialSources hold one attack each. Every payload uses the
// marker "pwn" (see assertNoActiveContent).
var safeAttrsAdversarialSources = []string{
	// Event handlers in every attribute syntax and case.
	"::: md-box {onclick=\"pwn()\"}\nx\n:::\n",
	"::: md-box {ONCLICK=\"pwn()\"}\nx\n:::\n",
	"::: md-box {OnMouseOver='pwn()'}\nx\n:::\n",
	"::: md-box {onfocus=pwn autofocus=true tabindex=0}\nx\n:::\n",
	"# Heading {onclick=pwn}\n",
	"# Heading {ONCLICK=pwn}\n",
	"Paragraph text\n{onclick=pwn}\n",
	"Paragraph text {onclick=pwn}\n",
	"![alt](a.png){onerror=pwn}\n",
	"![alt](a.png){ONERROR=pwn}\n",
	"[link](https://example.com){onclick=pwn}\n",
	"<https://example.com>{onclick=pwn}\n",
	"https://example.com{onmouseover=pwn}\n",
	"*em*{onclick=pwn} `code`{onclick=pwn} ~~del~~{onclick=pwn}\n",
	"- item {onclick=pwn}\n- two\n",
	"- item\n  {onclick=pwn}\n",
	"| a | b |\n|---|---|\n| c {onclick=pwn} | d |\n",
	"> quote\n> {onclick=pwn}\n",
	// Inline style, including script URLs inside CSS.
	"::: md-box {style=\"background:url(javascript:pwn)\"}\nx\n:::\n",
	"::: md-box {STYLE=\"position:fixed;inset:0\" data-ok=1}\nx\n:::\n",
	"# Heading {style=background:url(javascript:pwn)}\n",
	"Paragraph {style=pwn}\n",
	"![alt](a.png){style=pwn}\n",
	"- item {style=pwn}\n",
	"| a |\n|---|\n| c {style=pwn} |\n",
	// Attribute-name and attribute-value injection.
	"::: md-box {data-x\" onclick=\"pwn()\"}\nx\n:::\n",
	"::: md-box {data-x=\"a\" onclick=\"pwn()\" data-y=\"b\"}\nx\n:::\n",
	"::: md-box {#a\" onclick=\"pwn() .b' onfocus='pwn()}\nx\n:::\n",
	"::: md-box\" onclick=\"pwn() {.x}\nx\n:::\n",
	"::: md-box onclick=pwn()\nx\n:::\n",
	"::: md-box {title=\"x\\\" onmouseover=pwn\"}\nx\n:::\n",
	"::: md-box {data-x=\"&quot; onclick=pwn()\"}\nx\n:::\n",
	"# Heading {#x\" onclick=\"pwn}\n",
	"# Heading {class=\"a\\\" onclick=\\\"pwn\"}\n",
	// URL attributes with script schemes, including obfuscation.
	"::: md-box {href=\"javascript:pwn()\"}\nx\n:::\n",
	"::: md-box {src=\"vbscript:pwn\" poster=\"javascript:pwn\" cite=\"javascript:pwn\"}\nx\n:::\n",
	"::: md-box {href=\"java\tscript:pwn()\"}\nx\n:::\n",
	"::: md-box {href=\"&#106;avascript:pwn()\"}\nx\n:::\n",
	"::: md-box {action=\"javascript:pwn\" formaction=\"javascript:pwn\" srcset=\"javascript:pwn\"}\nx\n:::\n",
	"::: md-box {xlink:href=\"javascript:pwn\"}\nx\n:::\n",
	"# Heading {xlink:href=javascript:pwn}\n",
	"![alt](a.png){srcset=javascript:pwn}\n",
	"<https://example.com>{href=javascript:pwn}\n",
	"https://example.com{href=javascript:pwn}\n",
	// Markdown links and images with script schemes.
	"[x](javascript:pwn())\n",
	"[x](JaVaScRiPt:pwn())\n",
	"[x](&#106;avascript:pwn())\n",
	"[x](&#x6A;avascript:pwn())\n",
	"[x](jav&#x09;ascript:pwn())\n",
	"[x](javascript&colon;pwn())\n",
	"[x](<java\tscript:pwn()>)\n",
	"[x](<javascript :pwn()>)\n",
	"[x](vbscript:pwn)\n",
	"[x](data:text/html;base64,cHdu)\n",
	"[x](file:///pwn)\n",
	"[x](ms-msdt:/pwn)\n",
	"[x][ref]\n\n[ref]: javascript:pwn()\n",
	"![x](javascript:pwn())\n",
	"![x](data:image/svg+xml;base64,cHdu)\n",
	"![x](data:text/html,pwn)\n",
	"<javascript:pwn()>\n",
	"<vbscript:pwn>\n",
	"<ms-msdt:/pwn>\n",
	"[![img](javascript:pwn)](javascript:pwn)\n",
	// Inline HTML through every allowed text path.
	"<img src=x onerror=pwn()>\n",
	"<script>pwn()</script>\n",
	"<a href=\"javascript:pwn()\">x</a>\n",
	"<svg><a xlink:href=\"javascript:pwn()\"><text>x</text></a></svg>\n",
	"<iframe src=\"javascript:pwn()\"></iframe>\n",
	"# <img src=x onerror=pwn()>\n",
	"| <img src=x onerror=pwn()> |\n|---|\n| <span onclick=pwn>x</span> |\n",
	"[<img src=x onerror=pwn()>](/x)\n",
	"![<img src=x onerror=pwn()>](a.png)\n",
	"[x](/x \"\\\" onclick=\\\"pwn()\")\n",
	"::: md-box {title=\"<img src=x onerror=pwn()>\" aria-label=\"<script>pwn</script>\"}\nx\n:::\n",
	"::: md-source {data-label=\"<img src=x onerror=pwn()>\"}\n```md\nx\n```\n:::\n",
	":::: md-tabs\n::: md-tab {label=\"<img src=x onerror=pwn()>\"}\nx\n:::\n::::\n",
	"!!! note \"<img src=x onerror=pwn()>\"\n    body\n",
	"> [!NOTE] <img src=x onerror=pwn()>\n> body\n",
	"Footnote[^1]\n\n[^1]: <img src=x onerror=pwn()>\n",
	"==<img src=x onerror=pwn()>== ++<script>pwn</script>++ ^<b onclick=pwn>^\n",
	"Term\n: <img src=x onerror=pwn()>\n",
	"- [ ] <img src=x onerror=pwn()>\n",
	"??? note \"<img src=x onerror=pwn()>\"\n    body\n",
	"!!! aside left \"<svg onload=pwn()>\"\n    body\n",
	"!!! note <img src=x onerror=pwn()>\n    body\n",
	"::: md-section\n## <img src=x onerror=pwn()> | kicker\n:::\n",
	"::: md-meter {data-value=\"1\" data-max=\"2\" data-label=\"<img src=x onerror=pwn()>\"}\nx\n:::\n",
	"::: md-terminal {data-label=\"<script>pwn</script>\" data-exit-code=\"1 onclick=pwn\"}\nx\n:::\n",
	"```chartjs\n{\"title\":\"<img src=x onerror=pwn()>\",\"type\":\"bar\",\"data\":{\"labels\":[\"<script>pwn</script>\"],\"datasets\":[{\"label\":\"<b onclick=pwn>\",\"data\":[1]}]}}\n```\n",
	"```python {title=\"<img src=x onerror=pwn()>\" onclick=pwn hl_style=pwn}\nprint(1)\n```\n",
	// Host-page framework directives (htmx, Alpine, Knockout, Angular, Rails UJS, Stimulus).
	"::: md-box {data-hx-on-click=\"pwn()\" data-hx-post=\"/pwn\" data-hx-trigger=\"load\"}\nx\n:::\n",
	"::: md-box {hx-on-click=\"pwn()\" hx-get=\"/pwn\" x-init=\"pwn()\" x-on:click=\"pwn()\" :class=\"pwn\" v-on:click=\"pwn\" ng-click=\"pwn()\"}\nx\n:::\n",
	"::: md-box {data-bind=\"click: pwn\" data-ng-init=\"pwn()\" data-method=\"delete\" data-remote=\"pwn\" data-controller=\"pwn\" data-action=\"click->pwn#x\"}\nx\n:::\n",
	"::: md-box {popover=\"auto\" is=\"pwn-element\" slot=\"pwn\"}\nx\n:::\n",
	"# Heading {data-hx-get=\"/pwn\" data-hx-trigger=\"load\" data-bind=\"pwn\" data-ng-init=\"pwn\"}\n",
	"[x](/y){data-method=delete data-turbo-method=pwn}\n",
	":::: md-scrolly\n::: md-step {data-hx-get=\"/pwn\" data-highlight=\"a\"}\nstep\n:::\n::::\n",
	// Renderer-reserved hooks cannot be forged.
	"::: md-box {data-markata-model=\"\" data-model-format=\"stl\" data-model-url=\"https://example.com/pwn.stl\"}\nx\n:::\n",
}

func TestRenderStandalone_SafeAttrsAdversarial(t *testing.T) {
	for _, source := range safeAttrsAdversarialSources {
		assertNoActiveContent(t, source, renderSafeAttrsForTest(t, source))
		// Without smart quotes, quoted values in inline attribute blocks parse.
		assertNoActiveContent(t, source, renderSafeAttrsNoTypographerForTest(t, source))
	}
}

func TestRenderStandalone_SafeAttrsReservedDataHooks(t *testing.T) {
	result, err := RenderStandalone(safeAttrsAdversarialSources[len(safeAttrsAdversarialSources)-1], StandaloneOptions{MermaidMode: "client", SafeAttrs: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.HTML, "data-markata-model") || result.Features[standaloneFeatureSTLModel] {
		t.Fatalf("safe mode let an author forge a model viewer hook: %s", result.HTML)
	}
	for _, asset := range result.Assets {
		if strings.Contains(asset.ID, "three") || strings.Contains(asset.ID, "md-3d-model") {
			t.Fatalf("forged hook loaded model viewer asset %s", asset.ID)
		}
	}
}

func TestRenderStandalone_SafeAttrsKeepsAllowlist(t *testing.T) {
	source := "::: md-box wide {#note .accent data-tone=\"info\" aria-label=\"Note\" role=\"note\" title=\"Tip\" DATA-SIZE=\"lg\" onclick=\"x\" style=\"color:red\" href=\"/docs/\" label=\"Hi\" variant=\"brand\" tabindex=\"0\" class=\"injected\" id=\"other\"}\nbody\n:::\n"
	tag := containerOpenTag(t, renderSafeAttrsForTest(t, source))
	want := `<div id="note" class="md-box wide accent" aria-label="Note" data-size="lg" data-tone="info" role="note" title="Tip">`
	if tag != want {
		t.Fatalf("safe container tag\n got: %s\nwant: %s", tag, want)
	}

	html := renderSafeAttrsNoTypographerForTest(t, "# Title {#intro .lead data-highlight=\"2\" data-step=\"9\" aria-hidden=\"true\" role=\"doc-subtitle\" title=\"T\" style=\"x\" tabindex=\"1\"}\n")
	if !strings.Contains(html, `<h1 id="intro" class="lead" data-highlight="2" role="doc-subtitle" title="T">Title</h1>`) {
		t.Fatalf("safe heading attributes wrong: %s", html)
	}
	html = renderSafeAttrsNoTypographerForTest(t, "![Alt](a.png){.wide data-caption=\"1\" data-zoom=\"1\" width=\"20\" loading=\"lazy\"} [x](/y){.ext data-label=\"v\" data-k=\"v\" target=\"_blank\" rel=\"opener\"}\n")
	for _, want := range []string{`<img src="a.png" alt="Alt" class="wide" data-caption="1">`, `<a href="/y" class="ext" data-label="v">x</a>`} {
		if !strings.Contains(html, want) {
			t.Fatalf("safe inline attributes missing %s in %s", want, html)
		}
	}
}

func TestRenderStandalone_SafeAttrsValidatesIDAndClass(t *testing.T) {
	html := renderSafeAttrsForTest(t, "::: md-box b\"ad ok {#bad\"id .x'y .fine}\nbody\n:::\n")
	if !strings.Contains(html, `<div class="md-box ok fine">`) {
		t.Fatalf("invalid id or classes kept: %s", html)
	}
}

func TestRenderStandalone_SafeAttrsSchemeCheckOnLinksAndImages(t *testing.T) {
	html := renderSafeAttrsForTest(t, "[a](javascript:x) [b](ms-msdt:x) [c](/ok) [d](mailto:a@example.com) ![e](ftp://x/a.png) ![f](data:image/png;base64,AA) <intent://x> <a@example.com>\n")
	for _, want := range []string{
		`<a href="">a</a>`, `<a href="">b</a>`, `<a href="/ok">c</a>`, `<a href="mailto:a@example.com">d</a>`,
		`<img src="" alt="e">`, `<img src="data:image/png;base64,AA" alt="f">`, ` intent://x `, `<a href="mailto:a@example.com">a@example.com</a>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("safe link/image output missing %q in %s", want, html)
		}
	}
}

func TestRenderStandalone_SafeAttrsRejectsUnsafe(t *testing.T) {
	_, err := RenderStandalone("# x", StandaloneOptions{SafeAttrs: true, Unsafe: true})
	if err == nil || !strings.Contains(err.Error(), "safe_attrs cannot be combined with unsafe") {
		t.Fatalf("SafeAttrs with Unsafe error = %v", err)
	}
}

func TestRenderStandalone_SafeAttrsOffKeepsDefault(t *testing.T) {
	source := "# Title {style=\"color:red\" tabindex=1}\n"
	result, err := RenderStandalone(source, StandaloneOptions{MermaidMode: "client"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.HTML, `tabindex=`) {
		t.Fatalf("default standalone output changed: %s", result.HTML)
	}
}

// TestRenderStandalone_SafeAttrsIsSubsetForComponents renders the shared
// rendering fixtures and user guides (md-scrolly, md-tabs, roads, charts,
// grids, gauges, terminals) in both modes. Safe mode must render them
// byte-for-byte the same, except Web Awesome component attributes, which are
// outside the allowlist.
func TestRenderStandalone_SafeAttrsIsSubsetForComponents(t *testing.T) {
	files, err := filepath.Glob("../../rendering-fixtures/*.md")
	if err != nil {
		t.Fatal(err)
	}
	guides, err := filepath.Glob("../../docs/guides/*.md")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, guides...)
	if len(files) < 10 {
		t.Fatalf("expected the fixture corpus, found %d files", len(files))
	}
	for _, file := range files {
		if filepath.Base(file) == "webawesome.md" {
			continue
		}
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		normal, err := RenderStandalone(string(source), StandaloneOptions{MermaidMode: "client"})
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		safe, err := RenderStandalone(string(source), StandaloneOptions{MermaidMode: "client", SafeAttrs: true})
		if err != nil {
			t.Fatalf("%s safe: %v", file, err)
		}
		if normal.HTML != safe.HTML {
			t.Errorf("%s renders differently in safe attribute mode", file)
		}
	}
}

// TestRenderStandalone_DefaultModeAdversarialElements checks that the default
// standalone mode (raw HTML off, no safe attribute mode) never emits script
// elements or event handlers for the same attacks. Safe mode additionally
// removes style and other non-allowlisted attributes.
func TestRenderStandalone_DefaultModeAdversarialElements(t *testing.T) {
	for _, source := range safeAttrsAdversarialSources {
		result, err := RenderStandalone(source, StandaloneOptions{MermaidMode: "client"})
		if err != nil {
			t.Fatal(err)
		}
		z := xhtml.NewTokenizer(strings.NewReader(result.HTML))
		for tokenType := z.Next(); tokenType != xhtml.ErrorToken; tokenType = z.Next() {
			if tokenType != xhtml.StartTagToken && tokenType != xhtml.SelfClosingTagToken {
				continue
			}
			token := z.Token()
			switch token.Data {
			case "script", "iframe", "object", "embed", "svg":
				if strings.Contains(source, "<"+token.Data) {
					t.Errorf("default mode rendered authored <%s> for %q:\n%s", token.Data, source, result.HTML)
				}
			}
			for _, attr := range token.Attr {
				if strings.HasPrefix(strings.ToLower(attr.Key), "on") {
					t.Errorf("default mode rendered %s for %q:\n%s", attr.Key, source, result.HTML)
				}
			}
		}
	}
}

func TestRenderStandalone_DefaultModeDropsFrameworkData(t *testing.T) {
	source := "# Heading {data-hx-get=\"/x\" data-hx-trigger=\"load\" data-bind=\"x\" data-ng-init=\"x\" data-method=\"delete\" data-highlight=\"a\"}\n\n" +
		"::: md-box {data-hx-post=\"/x\" hx-on-click=\"x\" x-init=\"x\" popover=\"auto\" is=\"x-y\" data-tone=\"info\"}\nbody\n:::\n"
	result, err := RenderStandalone(source, StandaloneOptions{MermaidMode: "client"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<h1 data-highlight="a" id="heading">Heading</h1>`, `<div class="md-box" data-tone="info">`} {
		if !strings.Contains(result.HTML, want) {
			t.Fatalf("default mode output missing %s:\n%s", want, result.HTML)
		}
	}
	// Site builds allow raw HTML and keep attributes as authored.
	if html := renderMarkdownModeForTest(t, source, true); !strings.Contains(html, `data-hx-get="/x"`) || !strings.Contains(html, `hx-on-click="x"`) {
		t.Fatalf("site build dropped authored attributes:\n%s", html)
	}
}

func TestRenderStandalone_SafeDataAttrsExtendsAllowlist(t *testing.T) {
	source := ":::: md-scrolly\n::: md-step {data-step-color=\"red\" data-theme-note=\"n\" data-highlight=\"a\" data-hx-get=\"/x\"}\nstep\n:::\n::::\n"
	for _, safe := range []bool{false, true} {
		result, err := RenderStandalone(source, StandaloneOptions{MermaidMode: "client", SafeAttrs: safe, SafeDataAttrs: []string{"data-step-color"}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(result.HTML, `data-highlight="a" data-step-color="red"`) || strings.Contains(result.HTML, "data-theme-note") || strings.Contains(result.HTML, "data-hx-get") {
			t.Fatalf("safe=%v: scrolly step data not limited to the allowlist:\n%s", safe, result.HTML)
		}
	}
	for _, bad := range []string{"data-markata-model", "DATA-X", "hx-get", "data-", "data-x:y", "style", ""} {
		if _, err := RenderStandalone("x", StandaloneOptions{SafeAttrs: true, SafeDataAttrs: []string{bad}}); err == nil || !strings.Contains(err.Error(), "invalid safe data attribute") {
			t.Errorf("SafeDataAttrs %q error = %v", bad, err)
		}
	}
}

func TestRenderStandalone_SafeIDPrefix(t *testing.T) {
	source := "# Intro\n\n## Chart {#chartjs-1}\n\n[to intro](#intro) [to chart](#chartjs-1) [host](#comments) [ext](https://example.com/#intro)\n\n" +
		"::: md-box {#box aria-labelledby=\"intro other\"}\nbody\n:::\n\n" +
		"```chartjs\n{\"type\":\"bar\",\"data\":{\"labels\":[\"a\"],\"datasets\":[{\"data\":[1]}]}}\n```\n"
	result, err := RenderStandalone(source, StandaloneOptions{MermaidMode: "client", SafeAttrs: true, SafeIDPrefix: "user-content-"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<h1 id="user-content-intro">Intro</h1>`, `<h2 id="user-content-chartjs-1">Chart</h2>`,
		`<a href="#user-content-intro">to intro</a>`, `<a href="#user-content-chartjs-1">to chart</a>`,
		`<a href="#comments">host</a>`, `<a href="https://example.com/#intro">ext</a>`,
		`<div id="user-content-box" class="md-box" aria-labelledby="user-content-intro other">`,
	} {
		if !strings.Contains(result.HTML, want) {
			t.Errorf("prefixed output missing %s:\n%s", want, result.HTML)
		}
	}
	// Generated chart IDs are content-hashed (chartjs-<hash>-N) and stay
	// unprefixed; the authored heading ID must not collide with the canvas.
	canvas := regexp.MustCompile(`<canvas id="(chartjs-[0-9a-f]+-1)"`).FindStringSubmatch(result.HTML)
	if canvas == nil {
		t.Fatalf("prefixed output missing an unprefixed chart canvas ID:\n%s", result.HTML)
	}
	if strings.Count(result.HTML, `id="`+canvas[1]+`"`) != 1 {
		t.Fatalf("an authored ID collides with the chart canvas:\n%s", result.HTML)
	}
	for _, options := range []StandaloneOptions{{SafeIDPrefix: "user-content-"}, {SafeAttrs: true, SafeIDPrefix: "1bad"}, {SafeAttrs: true, SafeIDPrefix: "a\" onclick"}} {
		if _, err := RenderStandalone("x", options); err == nil {
			t.Errorf("SafeIDPrefix %q accepted with SafeAttrs=%v", options.SafeIDPrefix, options.SafeAttrs)
		}
	}
}
