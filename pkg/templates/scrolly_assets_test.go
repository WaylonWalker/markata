package templates

import (
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

// Both template trees load the scrollytelling CSS and runtime only for posts
// whose rendered Markdown contains an md-scrolly (spec/spec/SCROLLYTELLING.md).
func TestBaseTemplate_ScrollyAssetsOnlyOnScrollyPages(t *testing.T) {
	for _, dir := range []string{"../../templates", "../themes/default/templates"} {
		engine, err := NewEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, uses := range []bool{true, false} {
			post := &models.Post{Slug: "story", Extra: map[string]interface{}{}}
			if uses {
				post.Extra["needs_md_scrolly"] = true
			}
			rendered, err := engine.Render("base.html", NewContext(post, "", models.NewConfig()))
			if err != nil {
				t.Fatal(err)
			}
			for _, asset := range []string{"md-scrolly.css", "md-scrolly.js"} {
				if got := strings.Contains(rendered, asset); got != uses {
					t.Errorf("%s: %s present = %v, want %v", dir, asset, got, uses)
				}
			}
		}
	}
}
