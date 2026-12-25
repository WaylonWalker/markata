package workbench

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// newCMSBenchSite writes a synthetic site with posts and feeds, each feed
// selecting one tag, and returns a warmed handler.
func newCMSBenchSite(b *testing.B, posts, feeds int) *Handler {
	b.Helper()
	root := b.TempDir()
	var config strings.Builder
	config.WriteString("[markata-go]\ntitle = \"Bench\"\n[markata-go.glob]\npatterns = [\"posts/**/*.md\"]\n")
	for i := 0; i < feeds; i++ {
		fmt.Fprintf(&config, "[[markata-go.feeds]]\nslug = \"feed-%d\"\ntitle = \"Feed %d\"\nfilter = \"'tag-%d' in tags\"\n", i, i, i)
	}
	if err := os.WriteFile(filepath.Join(root, "markata-go.toml"), []byte(config.String()), 0o600); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < posts; i++ {
		dir := filepath.Join(root, "posts", fmt.Sprintf("section-%02d", i%30))
		if err := os.MkdirAll(dir, 0o750); err != nil {
			b.Fatal(err)
		}
		source := fmt.Sprintf("---\ntitle: Post %d\ndate: 2025-%02d-%02d\npublished: %t\ntags: [tag-%d, tag-%d]\n---\n\nBody %d.\n",
			i, i%12+1, i%28+1, i%5 != 0, i%feeds, (i*7)%feeds, i)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("post-%d.md", i)), []byte(source), 0o600); err != nil {
			b.Fatal(err)
		}
	}
	h, err := NewWithWorkspace(context.Background(), root)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = h.Close() })
	if _, err := h.workspace.Files(); err != nil {
		b.Fatal(err)
	}
	return h
}

// BenchmarkCMS_Page3000 measures one warm GET /cms on 3,000 posts and 200
// feeds, the path paid on every filter change.
//
//	go test -run '^$' -bench CMS_Page3000 -benchtime 20x ./pkg/workbench/
func BenchmarkCMS_Page3000(b *testing.B) {
	h := newCMSBenchSite(b, 3000, 200)
	request := func() {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8766/cms?tag=tag-3&q=post", http.NoBody)
		r.RemoteAddr = "127.0.0.1:5000"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			b.Fatalf("status %d", w.Code)
		}
	}
	request() // warm caches, as a second filter change would
	b.ResetTimer()
	for b.Loop() {
		request()
	}
}
