package plugins

import (
	"strings"
	"testing"
)

func TestGitHubAlerts_MapToAdmonitions(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"note", "> [!NOTE]\n> Useful information.", "<div class=\"admonition note\" data-alert=\"note\">\n<p class=\"admonition-title\">Note</p>\n<p>Useful information.</p>\n</div>\n"},
		{"tip", "> [!TIP]\n> Helpful advice.", "<div class=\"admonition tip\" data-alert=\"tip\">\n<p class=\"admonition-title\">Tip</p>\n<p>Helpful advice.</p>\n</div>\n"},
		{"important", "> [!IMPORTANT]\n> Key fact.", "<div class=\"admonition important\" data-alert=\"important\">\n<p class=\"admonition-title\">Important</p>\n<p>Key fact.</p>\n</div>\n"},
		{"warning", "> [!WARNING]\n> Careful **now**.", "<div class=\"admonition warning\" data-alert=\"warning\">\n<p class=\"admonition-title\">Warning</p>\n<p>Careful <strong>now</strong>.</p>\n</div>\n"},
		{"caution", "> [!CAUTION]\n> Risky.", "<div class=\"admonition caution\" data-alert=\"caution\">\n<p class=\"admonition-title\">Caution</p>\n<p>Risky.</p>\n</div>\n"},
		{"lowercase marker", "> [!note]\n> Lower.", "<div class=\"admonition note\" data-alert=\"note\">\n<p class=\"admonition-title\">Note</p>\n<p>Lower.</p>\n</div>\n"},
		{"custom title is escaped", "> [!TIP] Use <b>this</b> & that\n> Body.", "<div class=\"admonition tip\" data-alert=\"tip\">\n<p class=\"admonition-title\">Use &lt;b&gt;this&lt;/b&gt; &amp; that</p>\n<p>Body.</p>\n</div>\n"},
		{"blank line after marker", "> [!NOTE]\n>\n> First.\n>\n> Second.", "<div class=\"admonition note\" data-alert=\"note\">\n<p class=\"admonition-title\">Note</p>\n<p>First.</p>\n<p>Second.</p>\n</div>\n"},
		{"marker only", "> [!WARNING]", "<div class=\"admonition warning\" data-alert=\"warning\">\n<p class=\"admonition-title\">Warning</p>\n</div>\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderAdmonitionMarkdown(tt.input); got != tt.want {
				t.Errorf("got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestGitHubAlerts_NonAlertsStayBlockquotes(t *testing.T) {
	for _, input := range []string{
		"> [!UNKNOWN]\n> Not an alert.",
		"> Plain quote [!NOTE]\n> text.",
		"> [!NOTE] but **bold\n> spans** lines.",
		"```markdown\n> [!NOTE]\n> In code.\n```",
	} {
		got := renderAdmonitionMarkdown(input)
		if strings.Contains(got, "admonition") {
			t.Errorf("input %q became an admonition: %q", input, got)
		}
	}
}

func TestGitHubAlerts_NestedContent(t *testing.T) {
	got := renderAdmonitionMarkdown("> [!IMPORTANT]\n> - one\n> - two\n>\n> > quoted")
	for _, want := range []string{`<div class="admonition important" data-alert="important">`, "<li>one</li>", "<blockquote>\n<p>quoted</p>\n</blockquote>"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestGitHubAlerts_SiteRendererUsesAdmonitionMarkup(t *testing.T) {
	p := NewRenderMarkdownPlugin()
	got, err := p.renderArticleHTML("> [!NOTE]\n> Rendered by the site build.")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `<div class="admonition note" data-alert="note">`) || strings.Contains(got, "[!NOTE]") {
		t.Fatalf("site renderer did not convert the alert: %q", got)
	}
}

// TestGitHubAlerts_SiteExtensions uses the site renderer, which enables the
// typographer and linkify, so marker lines and bodies contain String and
// AutoLink nodes that have no text segments.
func TestGitHubAlerts_SiteExtensions(t *testing.T) {
	tests := []struct {
		name, input, title string
		body               []string
	}{
		{"apostrophe in title", "> [!NOTE] Don't panic\n> Body.", "Don&#39;t panic", []string{"<p>Body.</p>"}},
		{"quotes in title", "> [!TIP] Use \"quotes\"\n> Body.", "Use &#34;quotes&#34;", []string{"<p>Body.</p>"}},
		{"dashes in title", "> [!NOTE] -- dash\n> Body.", "-- dash", []string{"<p>Body.</p>"}},
		{"link in title", "> [!NOTE] See https://example.com\n> Body.", "See https://example.com", []string{"<p>Body.</p>"}},
		{"quoted body", "> [!NOTE]\n> \"Quoted\" text", "Note", []string{"&ldquo;Quoted&rdquo; text"}},
		{"linkified body", "> [!WARNING]\n> https://example.com/x", "Warning", []string{`<a href="https://example.com/x">`}},
		{"dashed body", "> [!CAUTION]\n> --- em dash", "Caution", []string{"&mdash; em dash"}},
		{"ellipsis body", "> [!IMPORTANT]\n> Wait...", "Important", []string{"Wait&hellip;"}},
		{"hard break marker", "> [!NOTE]  \n> Body.", "Note", []string{"<p>Body.</p>"}},
	}
	p := NewRenderMarkdownPlugin()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := p.renderArticleHTML(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got, "<blockquote>") || strings.Contains(got, "[!") {
				t.Fatalf("alert stayed a blockquote: %q", got)
			}
			if !strings.Contains(got, `<p class="admonition-title">`+tt.title+`</p>`) {
				t.Errorf("missing title %q in %q", tt.title, got)
			}
			for _, want := range tt.body {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in %q", want, got)
				}
			}
			if strings.Contains(got, "<br>") {
				t.Errorf("marker line break leaked into the body: %q", got)
			}
		})
	}
}
