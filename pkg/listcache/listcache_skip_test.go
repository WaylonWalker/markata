package listcache

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
)

func TestLoadOrRefresh_SkipsBadFilesWithDeterministicErrors(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"good.md":           "---\ntitle: Good\ndate: 2026-01-01\npublished: true\n---\n\nGood post.\n",
		"zz-also-good.md":   "---\ntitle: Also good\ndate: 2026-01-02\npublished: true\n---\n\nAnother.\n",
		"b-broken.md":       "---\ntitle: \"Broken\ndate: 2026-01-01\n---\n\nBody\n",
		"a-bad-date.md":     "---\ntitle: Bad date\ndate: 24/12/2026\n---\n\nBody\n",
		"nested/c-break.md": "---\ntags: [a, b\n---\n\nBody\n",
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Skipped paths use the same slash-separated, content-relative form as
	// post.Path on every platform.
	wantSkipped := []string{"a-bad-date.md", "b-broken.md", "nested/c-break.md"}

	// The first run parses every file; later runs reuse the list cache and
	// must still report the files that could not be listed.
	for run := 0; run < 3; run++ {
		m := lifecycle.NewManager()
		m.SetConfig(&lifecycle.Config{ContentDir: dir, GlobPatterns: []string{"**/*.md"}, Extra: map[string]interface{}{}})
		opts := Options{CacheDir: filepath.Join(dir, ".list-cache"), ConfigHash: "test"}
		if err := LoadOrRefresh(context.Background(), m, opts); err != nil {
			t.Fatalf("run %d: LoadOrRefresh() error = %v", run, err)
		}
		paths := make([]string, 0, len(m.Posts()))
		for _, post := range m.Posts() {
			paths = append(paths, post.Path)
		}
		if strings.Join(paths, ",") != "good.md,zz-also-good.md" {
			t.Fatalf("run %d: listed posts = %v, want the two valid files", run, paths)
		}
		skipped := SkippedFiles(m)
		if len(skipped) != len(wantSkipped) {
			t.Fatalf("run %d: skipped = %v, want %v", run, skipped, wantSkipped)
		}
		for i, want := range wantSkipped {
			if skipped[i].Path != want {
				t.Fatalf("run %d: skipped[%d] = %q, want %q (order must be deterministic)", run, i, skipped[i].Path, want)
			}
		}
		if !strings.Contains(skipped[0].Error(), "unable to parse date: 24/12/2026") {
			t.Errorf("run %d: bad-date error = %q, want parser detail", run, skipped[0].Error())
		}
		if !strings.Contains(skipped[1].Error(), "unexpected end of stream") {
			t.Errorf("run %d: broken error = %q, want YAML detail", run, skipped[1].Error())
		}
	}
}
