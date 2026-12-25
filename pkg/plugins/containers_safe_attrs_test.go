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
