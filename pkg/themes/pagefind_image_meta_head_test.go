package themes

import (
	"os"
	"strings"
	"testing"
)

// Pagefind accepts metadata outside data-pagefind-body, including <head>.
// HTML <meta> elements inside an article are invalid and trigger Squirrel.
//
// The tags live in partials/seo-meta.html, which base.html includes in <head>
// through its seo_meta block for every post and layout template.
func TestPostPagefindImageMetadataIsInHead(t *testing.T) {
	read := func(path string, embedded bool) string {
		t.Helper()
		var source []byte
		var err error
		if embedded {
			source, err = ReadTemplate(path)
		} else {
			source, err = os.ReadFile("../../templates/" + path)
		}
		if err != nil {
			t.Fatal(err)
		}
		return string(source)
	}

	const marker = `data-pagefind-meta="image[content]"`
	for name, embedded := range map[string]bool{"root": false, "bundled": true} {
		t.Run(name, func(t *testing.T) {
			base := read("base.html", embedded)
			headEnd := strings.Index(base, "</head>")
			include := strings.Index(base, `{% include "partials/seo-meta.html" %}`)
			if include < 0 || include > headEnd {
				t.Fatal("base.html must include partials/seo-meta.html inside <head>")
			}
			head := read("partials/seo-meta.html", embedded)
			post := read("post.html", embedded)
			contentStart := strings.Index(post, "{% block content %}")
			if contentStart < 0 {
				t.Fatal("could not find the post content block")
			}
			body := post[contentStart:]
			if count := strings.Count(head, marker); count != 4 {
				t.Fatalf("expected four prioritized image sources in head, found %d", count)
			}
			if strings.Contains(body, marker) {
				t.Fatal("Pagefind image metadata must not emit <meta> in the article body")
			}
			sources := []string{
				"post.cover_image | media_url",
				"post.Extra.image | media_url",
				"post.Extra.thumbnail | media_url",
				"config.seo.default_image | media_url",
			}
			last := -1
			for _, expression := range sources {
				at := strings.Index(head, expression)
				if at <= last {
					t.Fatalf("missing or out-of-order image fallback: %s", expression)
				}
				last = at
			}
		})
	}
}
