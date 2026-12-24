package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/plugins"
)

func (s *testSite) buildDailyActivity() {
	s.t.Helper()
	m := lifecycle.NewManager()
	cfg := &lifecycle.Config{
		ContentDir:   s.contentDir,
		OutputDir:    s.outputDir,
		GlobPatterns: []string{"**/*.md"},
		Extra:        make(map[string]interface{}),
	}
	cfg.Extra["url"] = "https://example.com"
	cfg.Extra["title"] = "Test Site"
	cfg.Extra["feeds"] = []models.FeedConfig{{
		Slug:    "activity",
		Title:   "Activity",
		Filter:  "published == True",
		Views:   []string{models.FeedViewDefault, models.FeedViewSimple, models.FeedViewCalendar, models.FeedViewDaily},
		Formats: models.FeedFormats{HTML: true},
	}}
	// Minified CSS gets a new content hash, so final CSS link reconciliation
	// rewrites every HTML page after publish_feeds wrote it.
	cfg.Extra["js_minify"] = map[string]interface{}{"enabled": false}
	m.SetConfig(cfg)
	m.RegisterPlugins(plugins.DefaultPlugins()...)
	if err := m.Run(); err != nil {
		s.t.Fatalf("build failed: %v", err)
	}
}

// Later write and cleanup steps rewrite daily HTML on disk (for example,
// final CSS link hashing). A rebuild must still recognize those pages.
func TestIntegration_DailyActivityRebuildAfterPostProcessing(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	site := newTestSite(t)
	dated := func(title, date string) string {
		return "---\ntitle: " + title + "\ndate: " + date + "\npublished: true\n---\n" + title + "\n"
	}
	site.addPost("p01.md", dated("Post One", "2026-12-01 10:30:00"))
	site.addPost("p02.md", dated("Post Two", "2026-12-02 10:30:00"))
	site.buildDailyActivity()

	daily := filepath.Join("activity", "daily")
	if !site.fileExists(filepath.Join(daily, "2026-12-01", "index.html")) {
		t.Fatal("first build did not publish the 2026-12-01 page")
	}

	if err := os.Remove(filepath.Join(site.contentDir, "p01.md")); err != nil {
		t.Fatal(err)
	}
	site.addPost("p03.md", dated("Post Three", "2026-12-03 09:00:00"))
	site.buildDailyActivity()

	latest := site.readFile(filepath.Join(daily, "index.html"))
	if !strings.Contains(latest, "Post Three") {
		t.Error("latest daily page was not updated with the new post")
	}
	for _, link := range []string{"/activity/daily/2026-12-03/", "/activity/daily/2026-12-02/"} {
		if !strings.Contains(latest, link) {
			t.Errorf("latest daily page missing day link %q", link)
		}
	}
	if strings.Contains(latest, "/activity/daily/2026-12-01/") {
		t.Error("latest daily page still links the removed day")
	}
	if !strings.Contains(site.readFile(filepath.Join(daily, "2026-12-02", "index.html")), "/activity/daily/2026-12-03/") {
		t.Error("existing day page was not regenerated with the newer day link")
	}
	if site.fileExists(filepath.Join(daily, "2026-12-01")) {
		t.Error("stale day page was not pruned")
	}
}
