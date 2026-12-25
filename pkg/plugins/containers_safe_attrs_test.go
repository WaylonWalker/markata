package plugins

import (
	"bytes"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/palettes"
)

func renderMarkdownModeForTest(t *testing.T, input string, unsafe bool) string {
	t.Helper()
	md := createMarkdownRenderer(palettes.DefaultChromaThemeDark, false, DefaultMarkdownExtensionConfig(), unsafe)
	var output bytes.Buffer
	if err := md.Convert([]byte(input), &output); err != nil {
		t.Fatalf("Convert() error = %v", err)
	}
	return output.String()
}

// containerOpenTag returns the first container's opening tag.
func containerOpenTag(t *testing.T, html string) string {
	t.Helper()
	for rest := html; ; {
		start := strings.Index(rest, "<div")
		if start < 0 {
			t.Fatalf("no md-box container in %q", html)
		}
		end := strings.Index(rest[start:], ">")
		if end < 0 {
			t.Fatalf("unterminated tag in %q", html)
		}
		if tag := rest[start : start+end+1]; strings.Contains(tag, "md-box") {
			return tag
		}
		rest = rest[start+end+1:]
	}
}

const hostileContainerSource = `::: md-box {#note .wide onclick="alert(1)" ONMOUSEOVER="alert(2)" style="color:red" srcdoc="<b>x</b>" xlink:href="javascript:alert(3)" formaction="/steal" srcset="a.png 1x" href="javascript:alert(4)" src="vbscript:alert(5)" cite="https://example.com/source" data-tone="info" aria-label="Note" variant="brand" label="Hi"}
body
:::
`

func TestContainerAttributes_SafeModeDropsBehaviorAndDangerousURLs(t *testing.T) {
	tag := containerOpenTag(t, renderMarkdownModeForTest(t, hostileContainerSource, false))
	for _, dropped := range []string{"onclick", "ONMOUSEOVER", "onmouseover", "style=", "srcdoc", "xlink:href", "formaction", "srcset", "href=", "src=", "javascript:", "vbscript:"} {
		if strings.Contains(tag, dropped) {
			t.Errorf("safe render kept %q: %s", dropped, tag)
		}
	}
	for _, kept := range []string{`id="note"`, `class="md-box wide"`, `data-tone="info"`, `aria-label="Note"`, `variant="brand"`, `label="Hi"`} {
		if !strings.Contains(tag, kept) {
			t.Errorf("safe render dropped %s: %s", kept, tag)
		}
	}
}

func TestContainerAttributes_SafeModeNormalizesURLsLikeBrowsers(t *testing.T) {
	for _, value := range []string{"java\tscript:alert(1)", "  JavaScript:alert(1)", "\x01javascript:alert(1)", "vb\rscript:alert(1)"} {
		source := "::: md-box {href=\"" + value + "\"}\nbody\n:::\n"
		if tag := containerOpenTag(t, renderMarkdownModeForTest(t, source, false)); strings.Contains(tag, "href=") {
			t.Errorf("safe render kept obfuscated script URL %q: %s", value, tag)
		}
	}
}

func TestContainerAttributes_DefaultModeIsAnAllowlist(t *testing.T) {
	// Without raw HTML, container attributes follow an allowlist: URL
	// attributes, unknown names and framework directives are dropped.
	source := "::: md-box {href=\"/docs/\" src=\"https://example.com/a.png\" poster=\"data:image/png;base64,AAAA\" cite=\"https://example.com\" " +
		"hx-on-click=\"x\" hx-post=\"/delete\" x-init=\"x\" x-data=\"open\" :class=\"x\" v-on:click=\"x\" ng-click=\"x\" popover=\"auto\" is=\"x-evil\" tabindex=\"0\" hidden=\"\" " +
		"data-hx-post=\"/delete\" data-hx-trigger=\"load\" data-bind=\"click: x\" data-ng-click=\"x\" data-method=\"delete\" data-x-init=\"x\" data-state=\"ready\" " +
		"data-columns=\"3\" data-tone=\"info\" role=\"note\" title=\"T\" aria-label=\"L\" label=\"Tab\" variant=\"brand\"}\nbody\n:::\n"
	tag := containerOpenTag(t, renderMarkdownModeForTest(t, source, false))
	want := `<div class="md-box" aria-label="L" data-columns="3" data-tone="info" label="Tab" role="note" title="T" variant="brand">`
	if tag != want {
		t.Fatalf("default-mode container tag\n got: %s\nwant: %s", tag, want)
	}
}

func TestContainerAttributes_SiteBuildsKeepAuthoredAttributes(t *testing.T) {
	// Site builds allow raw HTML, so an attribute block may do what raw HTML can.
	tag := containerOpenTag(t, renderMarkdownModeForTest(t, hostileContainerSource, true))
	for _, kept := range []string{`onclick="alert(1)"`, `style="color:red"`, `href="javascript:alert(4)"`} {
		if !strings.Contains(tag, kept) {
			t.Errorf("site render dropped %s: %s", kept, tag)
		}
	}
}

func TestContainerAttributes_RenderInStableOrder(t *testing.T) {
	source := "::: md-box {variant=\"1\" aria-b=\"2\" data-gap=\"3\" label=\"4\"}\nbody\n:::\n"
	for _, unsafe := range []bool{false, true} {
		want := ""
		for i := 0; i < 20; i++ {
			tag := containerOpenTag(t, renderMarkdownModeForTest(t, source, unsafe))
			if !strings.Contains(tag, `aria-b="2" data-gap="3" label="4" variant="1"`) {
				t.Fatalf("attributes not sorted (unsafe=%v): %s", unsafe, tag)
			}
			if want == "" {
				want = tag
			} else if tag != want {
				t.Fatalf("render %d differs (unsafe=%v): %s vs %s", i, unsafe, tag, want)
			}
		}
	}
}

func TestRenderStandalone_DropsContainerEventHandlers(t *testing.T) {
	result, err := RenderStandalone(hostileContainerSource, StandaloneOptions{MermaidMode: "client"})
	if err != nil {
		t.Fatal(err)
	}
	tag := containerOpenTag(t, result.HTML)
	if strings.Contains(tag, "onclick") || strings.Contains(tag, "style=") {
		t.Fatalf("standalone render kept script-capable attributes: %s", tag)
	}
	if !strings.Contains(tag, `data-tone="info"`) {
		t.Fatalf("standalone render dropped data attributes: %s", tag)
	}
}

// TestContainerAttributes_WebAwesomeSettingsOnlyOnTheirComponent checks the
// per-component settings kept without raw HTML: wa-qr keeps bounded size,
// colors and error correction, wa-details keeps open, and no other
// container carries them, so a site build cannot forward them to another
// <wa-*> element (for example open on wa-tooltip).
func TestContainerAttributes_WebAwesomeSettingsOnlyOnTheirComponent(t *testing.T) {
	settings := `open="open" size="96" fill="#123" background="red" error-correction="H"`
	for _, source := range []string{
		"::: note {" + settings + "}\nx\n:::\n",
		"::: md-box {" + settings + "}\nx\n:::\n",
		"::: wa-tooltip {content=\"tip\" " + settings + "}\nx\n:::\n",
	} {
		html := renderMarkdownModeForTest(t, source, false)
		for _, name := range []string{"open=", "size=", "fill=", "background=", "error-correction="} {
			if strings.Contains(html, name) {
				t.Errorf("%q kept %s:\n%s", source, name, html)
			}
		}
	}

	qr := renderMarkdownModeForTest(t, "::: wa-qr {value=\"https://markata.dev\" "+settings+"}\n:::\n", false)
	for _, kept := range []string{`size="96"`, `fill="#123"`, `background="red"`, `error-correction="H"`, `value="https://markata.dev"`} {
		if !strings.Contains(qr, kept) {
			t.Errorf("wa-qr dropped %s:\n%s", kept, qr)
		}
	}
	if strings.Contains(qr, "open=") {
		t.Errorf("wa-qr kept the details setting open:\n%s", qr)
	}
	details := renderMarkdownModeForTest(t, "::: wa-details {summary=\"More\" "+settings+"}\nx\n:::\n", false)
	if !strings.Contains(details, `open="open"`) || !strings.Contains(details, `summary="More"`) || strings.Contains(details, "size=") {
		t.Errorf("wa-details must keep only its own settings:\n%s", details)
	}

	// Values outside the standalone renderer's bounds are dropped, so the
	// component default applies on every path.
	for _, bad := range []string{`size="9999"`, `size="8"`, `size="big"`, `fill="url(#x)"`, `background="javascript:x"`,
		`fill="#12345678901"`, `error-correction="Z"`} {
		html := renderMarkdownModeForTest(t, "::: wa-qr {value=\"x\" "+bad+"}\n:::\n", false)
		name, _, _ := strings.Cut(bad, "=")
		if strings.Contains(html, name+"=") {
			t.Errorf("wa-qr kept out-of-bounds %s:\n%s", bad, html)
		}
	}

	// The site path forwards kept settings to <wa-*> elements.
	site := renderMarkdownModeForTest(t, "::: wa-qr {value=\"https://markata.dev\" size=\"96\" fill=\"#123\"}\n:::\n\n"+
		"::: wa-tooltip {content=\"tip\" open=\"open\"}\nx\n:::\n", false)
	changed := false
	site = processWebAwesomeContainers(site, &changed, renderWebAwesomeContainer)
	if !strings.Contains(site, `<wa-qr-code value="https://markata.dev" fill="#123" size="96">`) {
		t.Errorf("site wa-qr lost its settings:\n%s", site)
	}
	if !strings.Contains(site, "<wa-tooltip") || strings.Contains(site, "open=") {
		t.Errorf("site wa-tooltip must not be forced open:\n%s", site)
	}
}
