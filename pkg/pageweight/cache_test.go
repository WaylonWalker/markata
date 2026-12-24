package pageweight

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/internal/fileidentity"
)

func writePage(t *testing.T, root, name, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newCacheTestSite(t *testing.T) (root, cacheDir string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "output")
	cacheDir = filepath.Join(t.TempDir(), ".markata")
	writePage(t, root, "a/index.html", `<article class="post h-entry"><script>var a = 1;</script><img src="a.png"></article>`)
	writePage(t, root, "b/index.html", `<div class="feed h-feed"><script type="application/json">{"b":[1,2,3]}</script></div>`)
	writePage(t, root, "c/index.html", `<style>p{}</style><link rel="stylesheet" href="c.css"><div data-graph="xyz"></div>`)
	return root, cacheDir
}

// scanCachedAt runs a cached scan and checks that its report equals an
// uncached scan of the same files.
func scanCachedAt(t *testing.T, root, cacheDir string, limits Limits, observed time.Time) ScanStats {
	t.Helper()
	cached, stats, err := scanAt(root, limits, ScanOptions{CacheDir: cacheDir}, observed)
	if err != nil {
		t.Fatal(err)
	}
	uncached, err := Scan(root, limits)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(cached, uncached) {
		t.Fatalf("cached report differs from uncached report\n cached: %+v\nuncached: %+v", cached, uncached)
	}
	return stats
}

// future is an observation time after every file timestamp in a test, so
// identities recorded at that observation are reusable by the next scan.
func future() time.Time { return time.Now().Add(10 * time.Second) }

func TestScanCacheReusesUnchangedPages(t *testing.T) {
	root, cacheDir := newCacheTestSite(t)
	first := scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
	if first.Analyzed != 3 || !first.CacheWritten {
		t.Fatalf("first scan stats = %+v, want 3 analyzed pages and a written cache", first)
	}
	second := scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
	if fileidentity.Available {
		if second.ReusedByIdentity != 3 || second.CacheWritten {
			t.Fatalf("second scan stats = %+v, want 3 identity reuses and no cache write", second)
		}
	} else if second.ReusedByHash != 3 {
		t.Fatalf("second scan stats = %+v, want 3 hash reuses", second)
	}
}

func TestScanCacheRecentIdentityIsReadAgain(t *testing.T) {
	root, cacheDir := newCacheTestSite(t)
	// The first observation is not later than the files' timestamps by the
	// timestamp resolution, so the next scan must not trust the identities.
	scanCachedAt(t, root, cacheDir, DefaultLimits(), time.Now())
	second := scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
	if second.ReusedByIdentity != 0 || second.ReusedByHash != 3 {
		t.Fatalf("second scan stats = %+v, want 3 hash reuses", second)
	}
}

func TestScanCacheInvalidatesChangedPages(t *testing.T) {
	root, cacheDir := newCacheTestSite(t)
	scanCachedAt(t, root, cacheDir, DefaultLimits(), future())

	// A different body of the same size with the original mtime restored:
	// the inode change time still differs, and the hash must miss.
	path := filepath.Join(root, "a", "index.html")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := []byte(`<article class="post h-entry"><script>var b = 2;</script><img src="b.png"></article>`)
	if len(changed) != len(original) {
		t.Fatalf("test bodies must have equal sizes: %d != %d", len(changed), len(original))
	}
	if err := os.WriteFile(path, changed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	// A rewrite with identical bytes is reused by hash.
	writePage(t, root, "b/index.html", `<div class="feed h-feed"><script type="application/json">{"b":[1,2,3]}</script></div>`)
	// A content change that alters the measurements.
	writePage(t, root, "c/index.html", `<style>p{color:red}</style><div data-graph="a longer graph"></div>`)

	stats := scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
	if stats.Analyzed != 2 || stats.ReusedByHash != 1 || !stats.CacheWritten {
		t.Fatalf("stats after edits = %+v, want 2 analyzed and 1 hash reuse", stats)
	}
}

func TestScanCacheRecomputesFindingsForNewLimits(t *testing.T) {
	root, cacheDir := newCacheTestSite(t)
	scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
	tight := Limits{PostHTMLBytes: 10, OtherHTMLBytes: 10, EmbeddedJSONBytes: 1, InlineJSBytes: 1, SidebarJSONBytes: 1}
	stats := scanCachedAt(t, root, cacheDir, tight, future())
	if stats.Analyzed != 0 {
		t.Fatalf("stats = %+v, want every page reused", stats)
	}
}

func TestScanCacheDropsDeletedAndAddsNewPages(t *testing.T) {
	root, cacheDir := newCacheTestSite(t)
	scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
	if err := os.Remove(filepath.Join(root, "c", "index.html")); err != nil {
		t.Fatal(err)
	}
	stats := scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
	if stats.Pages != 2 || !stats.CacheWritten {
		t.Fatalf("stats after delete = %+v, want 2 pages and a rewritten cache", stats)
	}
	writePage(t, root, "d/index.html", `<iframe src="x"></iframe>`)
	stats = scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
	if stats.Pages != 3 || stats.Analyzed != 1 {
		t.Fatalf("stats after add = %+v, want 3 pages with 1 analyzed", stats)
	}
}

func TestScanCacheIgnoresCorruptOrOldCache(t *testing.T) {
	for name, body := range map[string][]byte{
		"corrupt": []byte("not a gob stream"),
		"empty":   {},
	} {
		t.Run(name, func(t *testing.T) {
			root, cacheDir := newCacheTestSite(t)
			if err := os.MkdirAll(cacheDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(cacheDir, CacheFileName), body, 0o600); err != nil {
				t.Fatal(err)
			}
			stats := scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
			if stats.Analyzed != 3 || !stats.CacheWritten {
				t.Fatalf("stats = %+v, want a full analysis", stats)
			}
		})
	}
	t.Run("old schema", func(t *testing.T) {
		root, cacheDir := newCacheTestSite(t)
		scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
		previous := openScanCache(cacheDir, future()).previous
		if len(previous.Pages) != 3 {
			t.Fatalf("setup: cache has %d pages, want 3", len(previous.Pages))
		}
		previous.Schema = cacheSchema - 1
		var data bytes.Buffer
		if err := gob.NewEncoder(&data).Encode(previous); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(cacheDir, CacheFileName), data.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		stats := scanCachedAt(t, root, cacheDir, DefaultLimits(), future())
		if stats.Analyzed != 3 {
			t.Fatalf("stats = %+v, want an old-schema cache to be ignored", stats)
		}
	})
}
