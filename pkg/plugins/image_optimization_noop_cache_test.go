package plugins

import (
	"bytes"
	"testing"

	"github.com/WaylonWalker/markata/pkg/buildcache"
	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
	markatatemplates "github.com/WaylonWalker/markata/pkg/templates"
)

// A small remote avatar needs no rewrite; a large remote image does.
const (
	noopRenderedPage    = `<!doctype html><html><body><img src="https://dropper.waylonwalker.com/file/a.webp" height="24"><p>unchanged</p></body></html>`
	rewriteRenderedPage = `<!doctype html><html><body><img src="https://dropper.waylonwalker.com/file/b.webp" width="160" height="160"></body></html>`
)

func newImageOptimizationNoopTest(t *testing.T, cache *buildcache.Cache) (*ImageOptimizationPlugin, *lifecycle.Manager) {
	t.Helper()
	plugin := NewImageOptimizationPlugin()
	plugin.config = defaultImageOptimizationConfig()
	plugin.availableFormats = nil
	manager := lifecycle.NewManager()
	if cache != nil {
		manager.Cache().Set("build_cache", cache)
	}
	return plugin, manager
}

// writeRenderedPages runs the Write stage on fresh posts with the given HTML,
// as a build that restored them from the full-page cache would.
func writeRenderedPages(t *testing.T, cache *buildcache.Cache, pages map[string]string) (map[string]*models.Post, imageOptimizationStats) {
	t.Helper()
	plugin, manager := newImageOptimizationNoopTest(t, cache)
	posts := map[string]*models.Post{}
	list := make([]*models.Post, 0, len(pages))
	for path, page := range pages {
		post := &models.Post{Path: path, Slug: path, HTML: page}
		posts[path] = post
		list = append(list, post)
	}
	manager.SetPosts(list)
	if err := plugin.Write(manager); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	return posts, plugin.stats
}

func TestImageOptimization_NoopCacheSkipsUnchangedPagesWithSameOutput(t *testing.T) {
	pages := map[string]string{"noop.md": noopRenderedPage, "rewrite.md": rewriteRenderedPage}
	uncached, _ := writeRenderedPages(t, nil, pages)

	cache := buildcache.New(t.TempDir())
	first, firstStats := writeRenderedPages(t, cache, pages)
	if firstStats.pagesScanned != 2 || firstStats.pagesNoopCached != 0 {
		t.Fatalf("first build stats = %+v, want 2 scanned pages", firstStats)
	}
	second, secondStats := writeRenderedPages(t, cache, pages)
	// Only the unchanged page is skipped. A rewritten page is processed again.
	if secondStats.pagesScanned != 1 || secondStats.pagesNoopCached != 1 {
		t.Fatalf("second build stats = %+v, want 1 scanned and 1 cached page", secondStats)
	}
	for path := range pages {
		for name, run := range map[string]map[string]*models.Post{"first": first, "second": second} {
			if run[path].HTML != uncached[path].HTML {
				t.Fatalf("%s build %s HTML differs from uncached output:\n got: %s\nwant: %s", name, path, run[path].HTML, uncached[path].HTML)
			}
			if len(imageOptimizationTargetsFrom(run[path].Extra["image_optimization"])) != 0 {
				t.Fatalf("%s build %s recorded targets for remote images", name, path)
			}
		}
	}
	if second["noop.md"].HTML != noopRenderedPage {
		t.Fatalf("noop page changed: %s", second["noop.md"].HTML)
	}
}

func TestImageOptimization_NoopCacheMissesWhenPageChanges(t *testing.T) {
	cache := buildcache.New(t.TempDir())
	writeRenderedPages(t, cache, map[string]string{"post.md": noopRenderedPage})
	// The same post now renders an image that needs a rewrite.
	posts, stats := writeRenderedPages(t, cache, map[string]string{"post.md": rewriteRenderedPage})
	if stats.pagesNoopCached != 0 {
		t.Fatalf("stats = %+v, want the changed page to be scanned", stats)
	}
	if !bytes.Contains([]byte(posts["post.md"].HTML), []byte(`srcset=`)) {
		t.Fatalf("changed page was not rewritten: %s", posts["post.md"].HTML)
	}
}

func TestImageOptimization_NoopSettingsHashCoversRewriteSettings(t *testing.T) {
	base, _ := newImageOptimizationNoopTest(t, nil)
	baseHash := base.renderedHTMLSettingsHash()
	mutations := map[string]func(*ImageOptimizationPlugin){
		"formats": func(p *ImageOptimizationPlugin) { p.availableFormats = []string{formatWebP} },
		"widths":  func(p *ImageOptimizationPlugin) { p.config.Widths = []int{320, 640} },
		"sizes":   func(p *ImageOptimizationPlugin) { p.config.Sizes = "50vw" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			plugin, _ := newImageOptimizationNoopTest(t, nil)
			mutate(plugin)
			if bytes.Equal(plugin.renderedHTMLSettingsHash(), baseHash) {
				t.Fatalf("settings hash ignores %s", name)
			}
		})
	}
	t.Run("trusted media domains", func(t *testing.T) {
		previous := markatatemplates.TrustedMediaDomains()
		t.Cleanup(func() { markatatemplates.SetTrustedMediaDomains(previous) })
		markatatemplates.SetTrustedMediaDomains([]string{"media.example.com"})
		if bytes.Equal(base.renderedHTMLSettingsHash(), baseHash) {
			t.Fatal("settings hash ignores the trusted media domains")
		}
	})
}

func TestImageOptimization_NoopCacheMissesWhenTrustedDomainsChange(t *testing.T) {
	previous := markatatemplates.TrustedMediaDomains()
	t.Cleanup(func() { markatatemplates.SetTrustedMediaDomains(previous) })
	page := `<!doctype html><html><body><img src="https://media.example.com/a.webp" width="160"></body></html>`
	cache := buildcache.New(t.TempDir())

	// media.example.com is not trusted, so the image is left as authored.
	markatatemplates.SetTrustedMediaDomains([]string{"other.example.com"})
	posts, _ := writeRenderedPages(t, cache, map[string]string{"post.md": page})
	if posts["post.md"].HTML != page {
		t.Fatalf("untrusted image was rewritten: %s", posts["post.md"].HTML)
	}
	// Trusting the domain must invalidate the cached "unchanged" verdict.
	markatatemplates.SetTrustedMediaDomains([]string{"media.example.com"})
	posts, stats := writeRenderedPages(t, cache, map[string]string{"post.md": page})
	if stats.pagesNoopCached != 0 || !bytes.Contains([]byte(posts["post.md"].HTML), []byte(`srcset=`)) {
		t.Fatalf("stats = %+v, HTML = %s; want the newly trusted image rewritten", stats, posts["post.md"].HTML)
	}
}
