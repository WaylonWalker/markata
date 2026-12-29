package plugins

import (
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

func mediaLinkChipManager(t *testing.T, enabled bool) (*lifecycle.Manager, *MediaLinkChipsPlugin) {
	t.Helper()
	manager := lifecycle.NewManager()
	manager.SetConfig(&lifecycle.Config{Extra: map[string]interface{}{
		"media_link_chips": map[string]interface{}{
			"enabled": enabled,
			"providers": map[string]interface{}{
				"listen": map[string]interface{}{
					"host":   "listen.waylonwalker.com",
					"label":  "Listen",
					"routes": []string{"/articles/{hex16-32}"},
				},
				"brainrot": map[string]interface{}{
					"host":   "brainrot.waylonwalker.com",
					"label":  "Brainrot",
					"routes": []string{"/video/{hex16}", "/boring"},
				},
				"embed": map[string]interface{}{
					"host":  "embed.example",
					"label": "Embed",
					"paths": []string{"/embed/"},
				},
			},
		},
	}})
	plugin := NewMediaLinkChipsPlugin()
	if err := plugin.Configure(manager); err != nil {
		t.Fatalf("Configure() error = %v", err)
	}
	return manager, plugin
}

func TestMediaLinkChips_RenderMarksConfiguredLinksOnly(t *testing.T) {
	manager, plugin := mediaLinkChipManager(t, true)
	post := &models.Post{
		Path: "post.md",
		ArticleHTML: `<p>` +
			`<a href="https://listen.waylonwalker.com/articles/0123456789abcdef">A reader page</a> ` +
			`<a href="https://brainrot.waylonwalker.com/video/abcdef0123456789?share=1">A video</a> ` +
			`<a href="https://embed.example/embed/a/b">An embed</a> ` +
			`<a href="https://example.com/page">An ordinary link</a></p>`,
	}
	manager.SetPosts([]*models.Post{post})
	if err := plugin.Render(manager); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	for _, want := range []string{
		`data-media-link-chip="listen" data-media-link-chip-label="Listen"`,
		`data-media-link-chip="brainrot" data-media-link-chip-label="Brainrot"`,
		`data-media-link-chip="embed" data-media-link-chip-label="Embed"`,
	} {
		if !strings.Contains(post.ArticleHTML, want) {
			t.Errorf("rendered HTML missing %q: %s", want, post.ArticleHTML)
		}
	}
	if got := strings.Count(post.ArticleHTML, "data-media-link-chip="); got != 3 {
		t.Errorf("media chip count = %d, want 3: %s", got, post.ArticleHTML)
	}
	if !strings.Contains(post.ArticleHTML, `<a href="https://example.com/page">An ordinary link</a>`) {
		t.Errorf("ordinary external link changed: %s", post.ArticleHTML)
	}
}

func TestMediaLinkChips_RejectsNonCanonicalOrUnsafeURLs(t *testing.T) {
	_, plugin := mediaLinkChipManager(t, true)
	links := []string{
		`<a href="http://listen.waylonwalker.com/articles/0123456789abcdef">http</a>`,
		`<a href="https://listen.waylonwalker.com.evil.test/articles/0123456789abcdef">suffix</a>`,
		`<a href="https://user@listen.waylonwalker.com/articles/0123456789abcdef">userinfo</a>`,
		`<a href="https://listen.waylonwalker.com:8443/articles/0123456789abcdef">port</a>`,
		`<a href="https://listen.waylonwalker.com/articles/0123456789abcdef/extra">child route</a>`,
		`<a href="https://brainrot.waylonwalker.com/boring/anything">catalog child route</a>`,
		`<a href="https://brainrot.waylonwalker.com/video/abcdef0123456789/extra">video child route</a>`,
		`<a href="https://brainrot.waylonwalker.com/video/too-short">invalid video id</a>`,
		`<a href="https://listen.waylonwalker.com/articles/%2e%2e/private">encoded route</a>`,
	}
	input := strings.Join(links, " ")
	if got := plugin.annotateHTML(input); got != input {
		t.Errorf("unsafe or non-canonical URL was changed:\n got: %s\nwant: %s", got, input)
	}
}

func TestMediaLinkChips_TokenizerPreservesQuotedGreaterThanAndTrailingSlash(t *testing.T) {
	_, plugin := mediaLinkChipManager(t, true)
	input := `<a href="https://brainrot.waylonwalker.com/video/abcdef0123456789" title="2 > 1">Clip</a> ` +
		`<a href=https://embed.example/embed/path/>Embed</a>`
	got := plugin.annotateHTML(input)
	for _, want := range []string{
		`title="2 &gt; 1" data-media-link-chip="brainrot"`,
		`href="https://embed.example/embed/path/" data-media-link-chip="embed"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("tokenized output missing %q: %s", want, got)
		}
	}
}

func TestMediaLinkChips_RoutesMatchExactCanonicalPaths(t *testing.T) {
	_, plugin := mediaLinkChipManager(t, true)
	for _, raw := range []string{
		"https://listen.waylonwalker.com/articles/0123456789abcdef",
		"https://listen.waylonwalker.com/articles/0123456789abcdef0123456789abcdef",
		"https://brainrot.waylonwalker.com/video/0123456789abcdef",
		"https://brainrot.waylonwalker.com/boring",
	} {
		if _, ok := plugin.providerForURL(raw); !ok {
			t.Errorf("providerForURL(%q) did not match", raw)
		}
	}
	for _, raw := range []string{
		"https://listen.waylonwalker.com/articles/0123456789abcdef/extra",
		"https://brainrot.waylonwalker.com/video/0123456789abcdef0",
		"https://brainrot.waylonwalker.com/boring/extra",
	} {
		if _, ok := plugin.providerForURL(raw); ok {
			t.Errorf("providerForURL(%q) matched a noncanonical route", raw)
		}
	}
}

func TestMediaLinkChips_DisabledAndPrivatePostsRemainUnchanged(t *testing.T) {
	manager, plugin := mediaLinkChipManager(t, false)
	public := &models.Post{Path: "public.md", ArticleHTML: `<a href="https://listen.waylonwalker.com/articles/0123456789abcdef">Listen</a>`}
	private := &models.Post{Path: "private.md", Private: true, ArticleHTML: `<a href="https://listen.waylonwalker.com/articles/0123456789abcdef">Listen</a>`}
	manager.SetPosts([]*models.Post{public, private})
	if err := plugin.Render(manager); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	for _, post := range []*models.Post{public, private} {
		if strings.Contains(post.ArticleHTML, "data-media-link-chip") {
			t.Errorf("post %q was annotated while plugin was disabled: %s", post.Path, post.ArticleHTML)
		}
	}
}

func TestMediaLinkChips_PriorityBeforeTemplates(t *testing.T) {
	plugin := NewMediaLinkChipsPlugin()
	if got := plugin.Priority(lifecycle.StageRender); got >= lifecycle.PriorityLate {
		t.Errorf("render priority = %d, want before templates at %d", got, lifecycle.PriorityLate)
	}
}
