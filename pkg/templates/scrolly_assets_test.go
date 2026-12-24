package templates

import (
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

// Both template trees load the scrollytelling CSS and runtime only for posts
// whose rendered Markdown contains an md-scrolly (spec/spec/SCROLLYTELLING.md).
func TestBaseTemplate_ScrollyAssetsOnlyOnScrollyPages(t *testing.T) {
	cases := []struct {
		name            string
		flags           []string
		wantCSS, wantJS bool
	}{
		{"scrolly", []string{"needs_md_scrolly"}, true, true},
		// Sticky bands need the runtime only to measure a really sticky header.
		{"sticky section", []string{"needs_md_sticky_section"}, false, true},
		{"plain", nil, false, false},
	}
	for _, dir := range []string{"../../templates", "../themes/default/templates"} {
		engine, err := NewEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range cases {
			post := &models.Post{Slug: "story", Extra: map[string]interface{}{}}
			for _, flag := range tc.flags {
				post.Extra[flag] = true
			}
			rendered, err := engine.Render("base.html", NewContext(post, "", models.NewConfig()))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(rendered, "md-scrolly.css"); got != tc.wantCSS {
				t.Errorf("%s %s: md-scrolly.css present = %v, want %v", dir, tc.name, got, tc.wantCSS)
			}
			if got := strings.Contains(rendered, "md-scrolly.js"); got != tc.wantJS {
				t.Errorf("%s %s: md-scrolly.js present = %v, want %v", dir, tc.name, got, tc.wantJS)
			}
		}
	}
}
