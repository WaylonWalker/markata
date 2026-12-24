package templates

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"

	"github.com/PuerkitoBio/goquery"
)

// seoTemplates lists, per tree, every template that renders one post and
// therefore must carry the shared SEO partial exactly once.
var seoTemplates = map[string][]string{
	"../../templates":             {"post.html", "slides.html", "layouts/docs.html", "layouts/blog.html", "layouts/landing.html", "layouts/bare.html"},
	"../themes/default/templates": {"post.html", "slides.html", "layouts/docs.html", "layouts/landing.html", "layouts/bare.html"},
}

func renderSEODocument(t *testing.T, engine *Engine, name string, extra map[string]interface{}) *goquery.Document {
	t.Helper()
	title := "Configuration"
	description := "Every option"
	post := &models.Post{
		Title: &title, Description: &description, Slug: "docs/configuration", Href: "/docs/configuration/",
		Published: true, Extra: map[string]interface{}{},
	}
	for key, value := range extra {
		post.Extra[key] = value
	}
	config := &models.Config{Title: "Site", URL: "https://example.com"}
	rendered, err := engine.Render(name, NewContext(post, "<p>Body.</p>", config))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rendered))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestLayouts_SEOMetaExactlyOnce checks that post.html and every layout emit
// one canonical link, the Open Graph and Twitter tags and the JSON-LD from
// structured_data. The docs and landing layouts used to emit none of them,
// so docs pages had no canonical URL or link preview (spec/spec/TEMPLATES.md).
func TestLayouts_SEOMetaExactlyOnce(t *testing.T) {
	sd := models.NewStructuredData()
	sd.JSONLD = `{"@context":"https://schema.org","@type":"BlogPosting","headline":"Configuration"}`
	sd.AddOpenGraph("og:title", "Configuration")
	sd.AddOpenGraph("og:url", "https://example.com/docs/configuration/")
	sd.AddTwitter("twitter:card", "summary")

	for dir, names := range seoTemplates {
		engine, err := NewEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			t.Run(dir+"/"+name, func(t *testing.T) {
				doc := renderSEODocument(t, engine, name, map[string]interface{}{"structured_data": sd})
				for selector, want := range map[string]int{
					`link[rel="canonical"]`:              1,
					`meta[property="og:title"]`:          1,
					`meta[property="og:url"]`:            1,
					`meta[name="twitter:card"]`:          1,
					`script[type="application/ld+json"]`: 1,
				} {
					if got := doc.Find(selector).Length(); got != want {
						t.Errorf("%s: %s count = %d, want %d", name, selector, got, want)
					}
				}
				if href, _ := doc.Find(`link[rel="canonical"]`).Attr("href"); href != "https://example.com/docs/configuration/" {
					t.Errorf("%s: canonical = %q", name, href)
				}
			})
		}
	}
}

// TestSEOMeta_FallbackOGImageIsAnImage checks the fallback used when the
// structured_data plugin did not run. og:image used to point at the HTML
// og/ card page; it must be a real image or be omitted.
func TestSEOMeta_FallbackOGImageIsAnImage(t *testing.T) {
	for dir := range seoTemplates {
		engine, err := NewEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(dir+"/no image", func(t *testing.T) {
			doc := renderSEODocument(t, engine, "post.html", nil)
			if doc.Find(`meta[property="og:image"]`).Length() != 0 {
				t.Fatal("og:image must be omitted when the post and site have no image")
			}
			if doc.Find(`meta[property="og:title"]`).Length() != 1 {
				t.Fatal("fallback og:title missing")
			}
		})
		t.Run(dir+"/post image", func(t *testing.T) {
			doc := renderSEODocument(t, engine, "post.html", map[string]interface{}{"image": "/images/cover.png"})
			content, _ := doc.Find(`meta[property="og:image"]`).Attr("content")
			if content != "https://example.com/images/cover.png" {
				t.Fatalf("og:image = %q, want the absolute cover image", content)
			}
			if card, _ := doc.Find(`meta[name="twitter:card"]`).Attr("content"); card != "summary_large_image" {
				t.Fatalf("twitter:card = %q, want summary_large_image", card)
			}
		})
	}
}

// TestFeed_PaginatedPagesNameThemselves checks page 2 of a feed. It used to
// repeat page 1's title, description and JSON-LD url, so search engines and
// link previews saw duplicate pages (spec/spec/TEMPLATES.md).
func TestFeed_PaginatedPagesNameThemselves(t *testing.T) {
	feed := &models.FeedConfig{Slug: "blog", Title: "Blog", Description: "All posts", Formats: models.FeedFormats{HTML: true}}
	for _, tc := range []struct {
		dir, name string
	}{
		{"../themes/default/templates", "feed.html"},
		{"../themes/default/templates", "feed-photo-grid.html"},
		{"../../templates", "feed.html"},
		{"../../templates", "feed-photo-grid.html"},
	} {
		engine, err := NewEngine(tc.dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, number := range []int{1, 2} {
			page := &models.FeedPage{Number: number, TotalPages: 2, PaginationType: models.PaginationManual}
			ctx := NewFeedContext(feed, page, &models.Config{Title: "Site", URL: "https://example.com"})
			rendered, err := engine.Render(tc.name, ctx)
			if err != nil {
				t.Fatalf("%s/%s: %v", tc.dir, tc.name, err)
			}
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(rendered))
			if err != nil {
				t.Fatal(err)
			}
			wantURL := "https://example.com/blog/"
			if number == 2 {
				wantURL += "page/2/"
			}
			title := doc.Find("title").Text()
			description, _ := doc.Find(`meta[name="description"]`).Attr("content")
			canonical, _ := doc.Find(`link[rel="canonical"]`).Attr("href")
			ogURL, _ := doc.Find(`meta[property="og:url"]`).Attr("content")
			jsonLD := doc.Find(`script[type="application/ld+json"]`).Text()
			if doc.Find(`link[rel="canonical"]`).Length() != 1 {
				t.Errorf("%s/%s page %d: want exactly one canonical link", tc.dir, tc.name, number)
			}
			if canonical != wantURL || ogURL != wantURL {
				t.Errorf("%s/%s page %d: canonical %q og:url %q, want %q", tc.dir, tc.name, number, canonical, ogURL, wantURL)
			}
			if !strings.Contains(jsonLD, `"url": "`+wantURL+`"`) {
				t.Errorf("%s/%s page %d: JSON-LD url must be %q, got %s", tc.dir, tc.name, number, wantURL, jsonLD)
			}
			hasSuffix := strings.Contains(title, "Page 2") && strings.Contains(description, "Page 2")
			if number == 2 && !hasSuffix {
				t.Errorf("%s/%s page 2: title %q and description %q must name the page", tc.dir, tc.name, title, description)
			}
			if number == 1 && strings.Contains(title, "Page") {
				t.Errorf("%s/%s page 1: title %q must not carry a page suffix", tc.dir, tc.name, title)
			}
		}
	}
}

// TestBase_StaticThemeColorPerScheme checks that base.html renders one
// theme-color tag per color scheme plus the fallback, so browser chrome is
// right before any script runs (spec/spec/THEMES.md).
func TestBase_StaticThemeColorPerScheme(t *testing.T) {
	for dir := range seoTemplates {
		engine, err := NewEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		title := "Post"
		post := &models.Post{Title: &title, Slug: "post", Href: "/post/", Extra: map[string]interface{}{}}
		config := &models.Config{Title: "Site", URL: "https://example.com", Extra: map[string]interface{}{
			"palette_light_background": "#fafafa",
			"palette_dark_background":  "#0d1017",
		}}
		rendered, err := engine.Render("post.html", NewContext(post, "<p>Body.</p>", config))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(rendered))
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		doc.Find(`meta[name="theme-color"]`).Each(func(_ int, meta *goquery.Selection) {
			media, _ := meta.Attr("media")
			content, _ := meta.Attr("content")
			got = append(got, media+"="+content)
		})
		want := []string{"(prefers-color-scheme: light)=#fafafa", "(prefers-color-scheme: dark)=#0d1017", "=#0d1017"}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: theme-color tags = %v, want %v", dir, got, want)
		}
	}
}

// TestTemplates_JavaScriptOnlyControlsAreMarked checks that controls which do
// nothing without JavaScript carry data-requires-js, which core CSS hides for
// no-JS visitors and in print (spec/spec/THEMES.md).
func TestTemplates_JavaScriptOnlyControlsAreMarked(t *testing.T) {
	for dir := range seoTemplates {
		engine, err := NewEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		title := "Post"
		post := &models.Post{Title: &title, Slug: "post", Href: "/post/", Extra: map[string]interface{}{}}
		config := &models.Config{Title: "Site", URL: "https://example.com", Author: "Ada"}
		config.Theme.Switcher.Enabled = boolPtrForTest(true)
		rendered, err := engine.Render("post.html", NewContext(post, "<p>Body.</p>", config))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(rendered))
		if err != nil {
			t.Fatal(err)
		}
		if doc.Find(".theme-switcher").Length() == 0 {
			t.Fatalf("%s: fixture must render the theme switcher", dir)
		}
		doc.Find(".theme-switcher, .footer-shortcuts-trigger, .post-copy, .sidebar-toggle").Each(func(_ int, control *goquery.Selection) {
			if _, ok := control.Attr("data-requires-js"); !ok {
				class, _ := control.Attr("class")
				t.Errorf("%s: %q must carry data-requires-js", dir, class)
			}
		})
		doc.Find(".h-card a.u-uid").Each(func(_ int, link *goquery.Selection) {
			if tabindex, _ := link.Attr("tabindex"); tabindex != "-1" {
				t.Errorf("%s: hidden h-card link must not take focus", dir)
			}
		})
	}
}

func boolPtrForTest(value bool) *bool { return &value }

// TestFeed_JSONLDStringsStayValidJSON checks feed and homepage JSON-LD with
// emoji and markup in the title. escapejs turned emoji into escapes JSON
// parsers reject; the json_string filter keeps it valid and script-safe.
func TestFeed_JSONLDStringsStayValidJSON(t *testing.T) {
	title := "Launch 🚀 & <b>notes</b> \u2028end"
	feed := &models.FeedConfig{Slug: "blog", Title: title, Description: "Ship </script> safely", Formats: models.FeedFormats{HTML: true}}
	for _, dir := range []string{"../themes/default/templates", "../../templates"} {
		engine, err := NewEngine(dir)
		if err != nil {
			t.Fatal(err)
		}
		page := &models.FeedPage{Number: 2, TotalPages: 2, PaginationType: models.PaginationManual}
		rendered, err := engine.Render("feed.html", NewFeedContext(feed, page, &models.Config{Title: "Site", URL: "https://example.com"}))
		if err != nil {
			t.Fatal(err)
		}
		start := strings.Index(rendered, `<script type="application/ld+json">`)
		end := strings.Index(rendered[start:], "</script>")
		if start < 0 || end < 0 {
			t.Fatalf("%s: JSON-LD missing", dir)
		}
		raw := rendered[start+len(`<script type="application/ld+json">`) : start+end]
		var data map[string]interface{}
		if err := json.Unmarshal([]byte(raw), &data); err != nil {
			t.Fatalf("%s: JSON-LD is not valid JSON: %v\n%s", dir, err, raw)
		}
		if data["name"] != title+" – Page 2" || data["description"] != "Ship </script> safely (Page 2)" {
			t.Errorf("%s: JSON-LD strings = %q / %q", dir, data["name"], data["description"])
		}
		if strings.Contains(raw, "</script") || strings.Contains(raw, "<b>") || strings.Contains(raw, "\u2028") {
			t.Errorf("%s: JSON-LD must escape <, > and U+2028 for script safety:\n%s", dir, raw)
		}
	}
}
