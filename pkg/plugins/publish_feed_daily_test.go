package plugins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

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
	if err != nil || string(got) != string(replacement) {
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
