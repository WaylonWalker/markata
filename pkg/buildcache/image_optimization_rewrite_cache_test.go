package buildcache

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestImageOptimizationRewriteCacheRoundTripAndFallback(t *testing.T) {
	cacheDir := t.TempDir()
	cache := New(cacheDir)
	const sourcePath = "posts/photo.md"
	const inputHash = "settings-and-exact-input"
	html := `<!doctype html><html><body><picture><source type="image/webp" srcset="/images/photo-320w.webp 320w"><img src="/images/photo.jpg" alt="photo"></picture></body></html>`
	targets := []ImageOptimizationTarget{{Src: "/images/photo.jpg", PostSlug: "posts/photo", Widths: []int{320}}}

	bytesWritten, err := cache.CacheImageOptimizationRewrite(sourcePath, inputHash, html, targets)
	if err != nil || bytesWritten == 0 {
		t.Fatalf("CacheImageOptimizationRewrite() = %d, %v; want a written sidecar", bytesWritten, err)
	}
	if err := cache.Save(); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	gotHTML, gotTargets, bytesRead, ok := loaded.GetCachedImageOptimizationRewrite(sourcePath, inputHash)
	if !ok || gotHTML != html || !reflect.DeepEqual(gotTargets, targets) || bytesRead == 0 {
		t.Fatalf("GetCachedImageOptimizationRewrite() = (%q, %#v, %d, %t)", gotHTML, gotTargets, bytesRead, ok)
	}
	if _, _, _, ok := loaded.GetCachedImageOptimizationRewrite(sourcePath, "different-input"); ok {
		t.Fatal("different exact input hash must miss")
	}

	entry := loaded.Posts[sourcePath]
	entry.ImageOptimizationRewriteTargets[0].Widths[0] = 640
	if _, _, _, ok := loaded.GetCachedImageOptimizationRewrite(sourcePath, inputHash); ok {
		t.Fatal("tampered target metadata must miss")
	}
	entry.ImageOptimizationRewriteTargets[0].Widths[0] = 320

	if err := os.WriteFile(entry.ImageOptimizationRewritePath, []byte("not gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := loaded.GetCachedImageOptimizationRewrite(sourcePath, inputHash); ok {
		t.Fatal("corrupt compressed HTML must miss")
	}
}

func TestCacheImageOptimizationNoopRemovesRewrittenSidecar(t *testing.T) {
	cacheDir := t.TempDir()
	cache := New(cacheDir)
	const sourcePath = "posts/photo.md"
	const html = `<img src="https://dropper.example/image.webp" width="320">`
	if _, err := cache.CacheImageOptimizationRewrite(sourcePath, "rewrite-input", html, nil); err != nil {
		t.Fatal(err)
	}
	entry := cache.Posts[sourcePath]
	path := entry.ImageOptimizationRewritePath
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("rewritten sidecar missing: %v", err)
	}

	cache.CacheImageOptimizationNoop(sourcePath, "noop-input")
	if entry.ImageOptimizationRewritePath != "" {
		t.Fatalf("rewrite metadata was not cleared: %+v", entry)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stale rewrite sidecar remains: %v", err)
	}
}

func TestImageOptimizationRewriteCacheRejectsPathOutsideCache(t *testing.T) {
	cache := New(t.TempDir())
	const sourcePath = "posts/photo.md"
	if _, err := cache.CacheImageOptimizationRewrite(sourcePath, "input", "<img>", nil); err != nil {
		t.Fatal(err)
	}
	cache.Posts[sourcePath].ImageOptimizationRewritePath = filepath.Join(t.TempDir(), "outside.gz")
	if _, _, _, ok := cache.GetCachedImageOptimizationRewrite(sourcePath, "input"); ok {
		t.Fatal("outside-cache sidecar path must miss")
	}
}

func TestImageOptimizationRewriteCacheCannotFollowSidecarSymlinkOutsideCache(t *testing.T) {
	cacheDir := t.TempDir()
	cache := New(cacheDir)
	const sourcePath = "posts/photo.md"
	outside := filepath.Join(t.TempDir(), "outside.gz")
	if err := os.WriteFile(outside, []byte("outside sentinel"), 0o600); err != nil {
		t.Fatal(err)
	}
	sidecar := cache.imageOptimizationRewritePath(sourcePath)
	if err := os.MkdirAll(filepath.Dir(sidecar), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, sidecar); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := cache.CacheImageOptimizationRewrite(sourcePath, "input", "<img>", nil); err == nil {
		t.Fatal("writing through an outside-cache sidecar symlink should fail")
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "outside sentinel" {
		t.Fatalf("outside file changed: %q, %v", data, err)
	}
}
