package plugins

import (
	"strings"
	"testing"
)

// Without raw HTML, attribute blocks must not add a second URL to a link or
// image. Browsers keep the first href; BeautifulSoup-style parsers keep the last.
func TestAttributeBlock_DropsURLAttributesWithoutRawHTML(t *testing.T) {
	tests := []struct {
		name, source string
		want         []string
	}{
		{"link_href", "[a](https://ok.example/){href=javascript:alert}", []string{`<a href="https://ok.example/">a</a>`}},
		{"link_ping", "[a](https://ok.example/){ping=\"//evil.example/p\" .x}", []string{`<a href="https://ok.example/" class="x">a</a>`}},
		{"image_src", "![x](/a.png){src=javascript:alert srcset=\"//evil.example/x.png 2x\"}", []string{`<img src="/a.png" alt="x">`}},
		// goldmark's link filter already drops formaction; keep it dropped.
		{"formaction", "[a](/b){formaction=\"//evil.example/f\"}", []string{`<a href="/b">a</a>`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			html := renderMarkdownModeForTest(t, tt.source, false)
			for _, want := range tt.want {
				if !strings.Contains(html, want) {
					t.Errorf("want %s in:\n%s", want, html)
				}
			}
			for _, never := range []string{"javascript:", "evil.example", "ping=", "srcset=", "formaction="} {
				if strings.Contains(html, never) {
					t.Errorf("authored URL attribute %q survived:\n%s", never, html)
				}
			}
			if strings.Count(html, "href=") > 1 || strings.Count(html, "src=") > 1 {
				t.Errorf("duplicate URL attribute:\n%s", html)
			}
		})
	}
}

// Site builds allow raw HTML, so authors keep full control of attributes.
func TestAttributeBlock_RawHTMLKeepsURLAttributes(t *testing.T) {
	html := renderMarkdownModeForTest(t, "![x](/a.png){srcset=\"/a-2x.png 2x\"}", true)
	if !strings.Contains(html, `srcset="/a-2x.png 2x"`) {
		t.Errorf("raw HTML mode dropped srcset:\n%s", html)
	}
}
