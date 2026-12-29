package templates

import (
	"strings"
	"testing"
	"time"
)

func TestFeedSummary_BoundedTextWithoutMedia(t *testing.T) {
	for _, tree := range []string{"../../templates", "../themes/default/templates"} {
		t.Run(tree, func(t *testing.T) {
			engine, err := NewEngine(tree)
			if err != nil {
				t.Fatal(err)
			}
			ctx := map[string]interface{}{
				"variant": "summary",
				"posts": []map[string]interface{}{{
					"title": "A useful tip", "href": "/useful-tip/",
					"date":         time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC),
					"article_html": "<p>" + strings.Repeat("Useful context. ", 100) + "</p><img src=\"/large.jpg\"><video src=\"/large.mp4\"></video><pre><code>command</code></pre>",
				}},
			}
			output, err := engine.RenderToString("partials/feed_preview.html", ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{`href="/useful-tip/"`, "A useful tip", "Useful context.", "Oct 15, 2026"} {
				if !strings.Contains(output, want) {
					t.Errorf("summary missing %q: %s", want, output)
				}
			}
			for _, unwanted := range []string{"<img", "<video", "<pre", "<code", strings.Repeat("Useful context. ", 30)} {
				if strings.Contains(output, unwanted) {
					t.Errorf("summary contains full article content: %s", unwanted)
				}
			}
		})
	}
}

func TestFeedCardArchiveSummaryKeepsOnlyMediaChipAnchors(t *testing.T) {
	articleHTML := `<p>Read this <a href="https://listen.waylonwalker.com/articles/0123456789abcdef" data-media-link-chip="listen" data-media-link-chip-label="Listen">reader page</a>. ` +
		`Also <a href="https://example.com/story">an ordinary link</a>.</p>`
	for _, tree := range []string{"../../templates", "../themes/default/templates"} {
		engine, err := NewEngine(tree)
		if err != nil {
			t.Fatal(err)
		}
		for _, card := range []string{"article-card", "link-card"} {
			t.Run(tree+"/"+card, func(t *testing.T) {
				ctx := map[string]interface{}{
					"feed_presentation": "editorial",
					"item":              map[string]interface{}{"Lead": false},
					"post": map[string]interface{}{
						"title": "Post", "slug": "post", "href": "/post/",
						"article_html": articleHTML, "tags": []string{},
					},
				}
				output, err := engine.RenderToString("partials/cards/"+card+".html", ctx)
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{
					`href="https://listen.waylonwalker.com/articles/0123456789abcdef"`,
					`data-media-link-chip-label="Listen"`,
					"reader page",
					"an ordinary link",
				} {
					if !strings.Contains(output, want) {
						t.Errorf("archive card missing %q: %s", want, output)
					}
				}
				if strings.Contains(output, `<a href="https://example.com/story"`) {
					t.Fatalf("ordinary link markup should be flattened in excerpts: %s", output)
				}
			})
		}
	}
}
