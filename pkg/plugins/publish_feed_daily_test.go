package plugins

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

func TestDailyOutputCleanupPreservesReplacement(t *testing.T) {
	dir := t.TempDir()
	old := []byte("old daily")
	replacement := []byte("new post")
	if err := os.WriteFile(filepath.Join(dir, "index.html"), replacement, 0o600); err != nil {
		t.Fatal(err)
	}
	dayDir := filepath.Join(dir, "2026-12-05")
	if err := os.Mkdir(dayDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dayDir, "index.html"), old, 0o600); err != nil {
		t.Fatal(err)
	}
	manifest, err := json.Marshal(dailyOutputManifest{"index.html": dailyOutputHash(old), filepath.Join("2026-12-05", "index.html"): dailyOutputHash(old)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, dailyActivityMarker), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cleanupDailyActivity(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dayDir, "index.html")); !os.IsNotExist(err) {
		t.Fatalf("stale page remains: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil || !bytes.Equal(got, replacement) {
		t.Fatalf("replacement not preserved: %s, %v", got, err)
	}
}

func TestDailyViewRejectsRouteCollision(t *testing.T) {
	feeds := []models.FeedConfig{{Views: []string{models.FeedViewDefault, models.FeedViewDaily}, Formats: models.FeedFormats{HTML: true}}}
	posts := []*models.Post{{Slug: "daily/2026-12-05", Published: true}}
	if err := validateDailyRoutes(feeds, posts); err == nil {
		t.Fatal("daily route must reject an existing post")
	}
}

func TestPublishDailyActivityPages(t *testing.T) {
	output := t.TempDir()
	cfg := lifecycle.NewConfig()
	cfg.OutputDir = output
	stamp := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	feed := &models.FeedConfig{
		Slug: "activity", Title: "Development log",
		Views:        []string{models.FeedViewDefault, models.FeedViewDaily},
		Formats:      models.FeedFormats{HTML: true},
		ItemsPerPage: 10,
	}
	for i := range 105 {
		title := fmt.Sprintf("Activity %03d", i)
		date := stamp.Add(time.Duration(i) * time.Minute)
		feed.Posts = append(feed.Posts, &models.Post{
			Slug: fmt.Sprintf("p%03d", i), Href: fmt.Sprintf("/p%03d/", i), Title: &title,
			Date: &date, Published: true, ArticleHTML: `<img src="/image.png" alt="">`,
			RawFrontmatter: "date: " + date.Format(time.RFC3339),
		})
	}
	older := stamp.AddDate(0, 0, -1)
	feed.Posts = append(feed.Posts,
		&models.Post{Slug: "older", Href: "/older/", Date: &older, Published: true, ArticleHTML: "older"},
		&models.Post{Slug: "private-secret", Href: "/private-secret/", Date: &stamp, Published: true, Private: true},
		&models.Post{Slug: "draft-secret", Href: "/draft-secret/", Date: &stamp, Published: true, Draft: true},
	)
	plugin := NewPublishFeedsPlugin()
	if err := plugin.publishFeed(feed, cfg, output); err != nil {
		t.Fatal(err)
	}
	read := func(parts ...string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(append([]string{output, "activity"}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	first := read("daily", dailyIndexFile)
	if n := strings.Count(first, `class="daily-post h-entry"`); n != 100 {
		t.Fatalf("latest day has %d rows; want 100", n)
	}
	for _, want := range []string{"105 posts", "Activity 104", "01:44", "card-media-inventory", "/activity/daily/2026-12-05/page/2/", "/activity/daily/2026-12-04/"} {
		if !strings.Contains(first, want) {
			t.Errorf("daily page missing %q", want)
		}
	}
	for _, unwanted := range []string{"Activity 000", "private-secret", "draft-secret"} {
		if strings.Contains(first, unwanted) {
			t.Errorf("daily page unexpectedly includes %q", unwanted)
		}
	}
	second := read("daily", "2026-12-05", "page", "2", dailyIndexFile)
	if n := strings.Count(second, `class="daily-post h-entry"`); n != 5 {
		t.Fatalf("second page has %d rows; want 5", n)
	}
	for _, want := range []string{"01:00", "45 on this page", "00:00", "55 on this page"} {
		if !strings.Contains(first, want) {
			t.Errorf("hourly grouping missing %q", want)
		}
	}
	if !strings.Contains(second, "00:00") || !strings.Contains(second, "5 on this page") {
		t.Error("hour continuing onto page 2 must have a page-local heading and count")
	}
	if !strings.Contains(read("daily", "2026-12-04", dailyIndexFile), "Time not specified") {
		t.Error("date-only post must not receive a midnight heading")
	}
	if !strings.Contains(read(dailyIndexFile), `href="/activity/daily/"`) {
		t.Error("primary feed missing Daily link")
	}
	dailyRoot := filepath.Join(output, "activity", dailyActivityDir)
	pagePath := filepath.Join(dailyRoot, "2026-12-05", "page", "2", dailyIndexFile)
	before, err := os.Stat(pagePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := plugin.publishFeed(feed, cfg, output); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(pagePath)
	if err != nil || !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("unchanged daily page was rewritten: %v", err)
	}
	if err := os.Remove(pagePath); err != nil {
		t.Fatal(err)
	}
	if dailyActivityOutputsExist(dailyRoot) {
		t.Fatal("missing paginated day was not detected")
	}
	if err := plugin.publishFeed(feed, cfg, output); err != nil {
		t.Fatal(err)
	}
	if !dailyActivityOutputsExist(dailyRoot) {
		t.Fatal("rebuild did not restore missing page")
	}
	feed.Views = []string{models.FeedViewDefault}
	if err := plugin.publishFeed(feed, cfg, output); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(output, "activity", "daily", "2026-12-05", "page", "2", dailyIndexFile)); !os.IsNotExist(err) {
		t.Fatalf("disabled daily output remains: %v", err)
	}
	if strings.Contains(read(dailyIndexFile), `href="/activity/daily/"`) {
		t.Error("primary feed still links to disabled Daily view")
	}
}

func TestDailyRouteReconciliationRemovesDeletedFeed(t *testing.T) {
	output := t.TempDir()
	cfg := lifecycle.NewConfig()
	cfg.OutputDir = output
	plugin := NewPublishFeedsPlugin()
	feed := models.FeedConfig{
		Slug: "activity", Views: []string{models.FeedViewDefault, models.FeedViewDaily},
		Formats: models.FeedFormats{HTML: true},
	}
	if err := plugin.publishFeed(&feed, cfg, output); err != nil {
		t.Fatal(err)
	}
	if err := plugin.reconcileDailyRoutes(output, []models.FeedConfig{feed}); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(output, "activity", dailyActivityDir, dailyIndexFile)
	if _, err := os.Stat(page); err != nil {
		t.Fatal(err)
	}
	if err := plugin.reconcileDailyRoutes(output, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(page); !os.IsNotExist(err) {
		t.Fatalf("deleted feed's daily page remains: %v", err)
	}
}

func TestDailyOwnershipRefreshAdoptsOnlyOwnedRewrites(t *testing.T) {
	output := t.TempDir()
	dir := filepath.Join(output, "activity", dailyActivityDir)
	dayDir := filepath.Join(dir, "2026-12-05")
	if err := os.MkdirAll(dayDir, 0o700); err != nil {
		t.Fatal(err)
	}
	ours := []byte("rendered daily")
	foreign := []byte("someone else's page")
	if err := os.WriteFile(filepath.Join(dir, dailyIndexFile), ours, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dayDir, dailyIndexFile), foreign, 0o600); err != nil {
		t.Fatal(err)
	}
	day := filepath.Join("2026-12-05", dailyIndexFile)
	manifest, err := json.Marshal(dailyOutputManifest{dailyIndexFile: dailyOutputHash(ours), day: dailyOutputHash(ours)})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, dailyActivityMarker), manifest, 0o600); err != nil {
		t.Fatal(err)
	}
	feeds := []models.FeedConfig{{Slug: "activity", Views: []string{models.FeedViewDaily}, Formats: models.FeedFormats{HTML: true}}}
	p := NewPublishFeedsPlugin()
	if err := p.snapshotDailyOwnership(output, feeds); err != nil {
		t.Fatal(err)
	}
	rewritten := []byte("rendered daily with final CSS link")
	if err := os.WriteFile(filepath.Join(dir, dailyIndexFile), rewritten, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dayDir, dailyIndexFile), []byte("rewritten foreign"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.refreshDailyOwnership(); err != nil {
		t.Fatal(err)
	}
	got, err := readDailyManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got[dailyIndexFile] != dailyOutputHash(rewritten) {
		t.Error("owned page was not re-hashed after post-processing")
	}
	if got[day] != dailyOutputHash(ours) {
		t.Error("foreign page must never be adopted into the manifest")
	}
}
