package buildcache

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestCache_SaveSkipsUnchangedCache verifies that re-storing identical values
// leaves the cache clean, so Save does not rewrite the cache file.
func TestCache_SaveSkipsUnchangedCache(t *testing.T) {
	dir := t.TempDir()
	cache := New(dir)
	cache.SetGlobCache([]string{"a.md", "b.md"}, "pattern")
	cache.MarkRebuiltWithSlug("a.md", "a", "in", "out/a/index.html", "post.html")
	cache.UpdateModTime("a.md", 42, "a")
	cache.SetFeedHash("blog", "feed-hash")
	cache.SetFeedMembershipHash("a.md", "members")
	cache.SetLocalPreviewHash("a.md", "preview")
	cache.CacheLinkHrefs("a.md", "article", []string{"/x"})
	cache.CacheTailwindTokens("a.md", "html", "tokens")
	if err := cache.Save(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, CacheFileName)
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded.SetGlobCache([]string{"a.md", "b.md"}, "pattern")
	loaded.MarkRebuiltWithSlug("a.md", "a", "in", "out/a/index.html", "post.html")
	loaded.UpdateModTime("a.md", 42, "a")
	loaded.SetFeedHash("blog", "feed-hash")
	loaded.SetFeedMembershipHash("a.md", "members")
	loaded.SetLocalPreviewHash("a.md", "preview")
	loaded.CacheLinkHrefs("a.md", "article", []string{"/x"})
	loaded.CacheTailwindTokens("a.md", "html", "tokens")
	if err := loaded.Save(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Fatalf("Save rewrote an unchanged cache (mtime %v)", info.ModTime())
	}

	// A real change must still be persisted.
	loaded.SetGlobCache([]string{"a.md", "b.md", "c.md"}, "pattern")
	if err := loaded.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if files, _ := reloaded.GetGlobCache(); len(files) != 3 {
		t.Fatalf("changed glob cache not saved: %v", files)
	}
}

// TestCache_SaveSkipsNetZeroSemanticHashChanges covers stages that update a
// post's semantic hashes twice per build (load, then inline titles): a value
// that changes and changes back is not a persisted change.
func TestCache_SaveSkipsNetZeroSemanticHashChanges(t *testing.T) {
	dir := t.TempDir()
	cache := New(dir)
	cache.UpdatePostSemanticHashes("a.md", "feed-final", "tag", "garden")
	if err := cache.Save(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, CacheFileName)
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if feedChanged, _, _ := loaded.UpdatePostSemanticHashes("a.md", "feed-at-load", "tag", "garden"); !feedChanged {
		t.Fatal("intermediate change must still be reported to callers")
	}
	loaded.UpdatePostSemanticHashes("a.md", "feed-final", "tag", "garden")
	if err := loaded.Save(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("net-zero semantic change rewrote the cache (err=%v)", err)
	}

	loaded.UpdatePostSemanticHashes("a.md", "feed-new", "tag", "garden")
	if err := loaded.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if feed, _, _ := reloaded.GetPostSemanticHashes("a.md"); feed != "feed-new" {
		t.Fatalf("semantic change not saved: %q", feed)
	}
}

func TestCache_SetPostSlugPersistsOnlyChanges(t *testing.T) {
	dir := t.TempDir()
	cache := New(dir)
	cache.SetPostSlug("a.md", "old-slug")
	if err := cache.Save(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, CacheFileName)
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	loaded.SetPostSlug("a.md", "old-slug")
	if err := loaded.Save(); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("unchanged slug rewrote the cache (err=%v)", err)
	}

	loaded.SetPostSlug("a.md", "new-slug")
	if err := loaded.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.Graph.PathToSlug["a.md"]; got != "new-slug" {
		t.Fatalf("slug-only change not saved: %q", got)
	}
}
