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
					"host":  "listen.waylonwalker.com",
					"label": "Listen",
					"paths": []string{"/articles/"},
				},
				"brainrot": map[string]interface{}{
					"host":  "brainrot.waylonwalker.com",
					"label": "Brainrot",
					"paths": []string{"/video/", "/boring"},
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
			`<a href="https://example.com/page">An ordinary link</a></p>`,
	}
	manager.SetPosts([]*models.Post{post})
	if err := plugin.Render(manager); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	for _, want := range []string{
		`data-media-link-chip="listen" data-media-link-chip-label="Listen"`,
		`data-media-link-chip="brainrot" data-media-link-chip-label="Brainrot"`,
	} {
		if !strings.Contains(post.ArticleHTML, want) {
			t.Errorf("rendered HTML missing %q: %s", want, post.ArticleHTML)
		}
	}
	if got := strings.Count(post.ArticleHTML, "data-media-link-chip="); got != 2 {
		t.Errorf("media chip count = %d, want 2: %s", got, post.ArticleHTML)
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
		`<a href="https://listen.waylonwalker.com/private/0123456789abcdef">wrong route</a>`,
		`<a href="https://listen.waylonwalker.com/articles/%2e%2e/private">encoded route</a>`,
	}
	input := strings.Join(links, " ")
	if got := mediaLinkChipAnchorOpenRegex.ReplaceAllStringFunc(input, plugin.annotateTag); got != input {
		t.Errorf("unsafe or non-canonical URL was changed:\n got: %s\nwant: %s", got, input)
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
