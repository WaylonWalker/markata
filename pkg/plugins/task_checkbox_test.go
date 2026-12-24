package plugins

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/buildcache"
	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

// TestTaskCheckBox_HasAccessibleName checks that GFM task checkboxes carry
// their item text as aria-label. Goldmark's bare <input type="checkbox">
// had no accessible name (axe "label", critical; spec/spec/MARKDOWN_CONTAINERS.md).
func TestTaskCheckBox_HasAccessibleName(t *testing.T) {
	md := createMarkdownRenderer("github", false, DefaultMarkdownExtensionConfig())
	source := "- [x] Back up the **configuration** file\n" +
		"- [ ] Run `markata build` and <b>check</b>\n" +
		"- [ ] " + strings.Repeat("long ", 50) + "\n"
	var out bytes.Buffer
	if err := md.Convert([]byte(source), &out); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{
		`<input checked="" disabled="" type="checkbox" aria-label="Back up the configuration file"> `,
		`<input disabled="" type="checkbox" aria-label="Run markata build and check"> `,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
	if strings.Count(html, `type="checkbox"`) != strings.Count(html, "aria-label=") {
		t.Errorf("every task checkbox must have an aria-label:\n%s", html)
	}
	for _, line := range strings.Split(html, "\n") {
		if i := strings.Index(line, `aria-label="long`); i >= 0 {
			label, _, _ := strings.Cut(line[i+len(`aria-label="`):], `"`)
			if n := len([]rune(label)); n > taskCheckBoxLabelLimit {
				t.Errorf("label has %d runes, want at most %d", n, taskCheckBoxLabelLimit)
			}
		}
	}
}

// TestTaskCheckBox_LabelDecodesEntitiesOnce checks that Markdown entities in
// the item text are escaped once in the attribute, not as "&amp;amp;".
func TestTaskCheckBox_LabelDecodesEntitiesOnce(t *testing.T) {
	md := createMarkdownRenderer("github", false, DefaultMarkdownExtensionConfig())
	var out bytes.Buffer
	if err := md.Convert([]byte("- [ ] Tom &amp; Jerry & \"friends\" &lt;3\n"), &out); err != nil {
		t.Fatal(err)
	}
	want := `aria-label="Tom &amp; Jerry &amp; “friends” &lt;3"`
	if !strings.Contains(out.String(), want) {
		t.Fatalf("want %s in:\n%s", want, out.String())
	}
	if strings.Contains(out.String(), "&amp;amp;") {
		t.Fatalf("label is double-escaped:\n%s", out.String())
	}
}

// TestRenderMarkdown_WarmBuildReRendersStaleTaskLists checks the renderer
// revision in the article HTML cache key. Article HTML cached by an older
// renderer under the bare content hash must not be restored, so existing
// sites get labeled task checkboxes on their next warm build.
func TestRenderMarkdown_WarmBuildReRendersStaleTaskLists(t *testing.T) {
	cache := buildcache.New(filepath.Join(t.TempDir(), "cache"))
	const content = "- [ ] Ship it\n"
	if err := cache.CacheArticleHTML("post.md", buildcache.ContentHash(content), `<ul><li><input disabled="" type="checkbox"> Ship it</li></ul>`); err != nil {
		t.Fatal(err)
	}
	m := lifecycle.NewManager()
	m.Cache().Set("build_cache", cache)
	post := models.NewPost("post.md")
	post.Content = content
	m.AddPost(post)
	renderer := NewRenderMarkdownPlugin()
	if err := renderer.Configure(m); err != nil {
		t.Fatal(err)
	}
	if err := renderer.Render(m); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(post.ArticleHTML, `aria-label="Ship it"`) {
		t.Fatalf("stale cached HTML was restored: %s", post.ArticleHTML)
	}
	if cache.GetCachedArticleHTML("post.md", articleHTMLCacheKey(content)) != post.ArticleHTML {
		t.Fatal("fresh render must be cached under the revisioned key")
	}
}
