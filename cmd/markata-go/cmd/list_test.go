package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestRenderPostsTable_UsesCommandWriter(t *testing.T) {
	stdout := bytes.NewBuffer(nil)
	listCmd.SetOut(stdout)
	currentCmd = listCmd
	defer func() { currentCmd = nil }()

	err := renderPostsTable([]postRow{{
		Title:       "Hello",
		Date:        "2024-01-15",
		Words:       120,
		ReadingTime: 1,
		Tags:        []string{"go"},
		Path:        "posts/hello.md",
	}})
	if err != nil {
		t.Fatalf("renderPostsTable() error = %v", err)
	}

	output := stdout.String()
	if !strings.Contains(output, "TITLE") || !strings.Contains(output, "posts/hello.md") {
		t.Fatalf("expected table output in command writer, got %q", output)
	}
}

func TestPostTitle_UsesUntitledPlaceholderForDerivedEmptyTitle(t *testing.T) {
	title := "<!-- hidden -->"
	post := &models.Post{Title: &title, TitleTextDerived: true}

	if post.PlainTitle() != "" {
		t.Fatalf("PlainTitle() = %q, want empty semantic title", post.PlainTitle())
	}
	if got := postTitle(post); got != "(untitled)" {
		t.Fatalf("postTitle() = %q, want %q", got, "(untitled)")
	}
}

func TestListPosts_SkipsBadFilesAndShowsStatus(t *testing.T) {
	t.Chdir(t.TempDir())
	files := map[string]string{
		"markata-go.toml":      "[markata-go]\ntitle = \"Test\"\n\n[markata-go.glob]\npatterns = [\"posts/**/*.md\"]\n",
		"posts/good.md":        "---\ntitle: Good\ndate: 2026-01-01\npublished: true\n---\n\nGood.\n",
		"posts/draft.md":       "---\ntitle: Drafty\ndate: 2026-01-02\npublished: false\ndraft: true\n---\n\nDraft.\n",
		"posts/future.md":      "---\ntitle: Later\ndate: 2999-01-01\npublished: true\n---\n\nLater.\n",
		"posts/b-broken.md":    "---\ntitle: \"Broken\ndate: 2026-01-01\n---\n\nBody\n",
		"posts/a-bad-date.md":  "---\ntitle: Bad date\ndate: 24/12/2026\n---\n\nBody\n",
		"posts/unpublished.md": "---\ntitle: Hidden\ndate: 2026-01-03\npublished: false\n---\n\nHidden.\n",
	}
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	previousCfg := cfgFile
	cfgFile = ""
	t.Cleanup(func() { cfgFile = previousCfg; currentCmd = nil })

	for run := 0; run < 2; run++ {
		stdout, stderr := bytes.NewBuffer(nil), bytes.NewBuffer(nil)
		cmd := listPostsCmd()
		cmd.SetOut(stdout)
		cmd.SetErr(stderr)
		cmd.SetContext(context.Background())
		currentCmd = cmd
		if err := cmd.RunE(cmd, nil); err != nil {
			t.Fatalf("run %d: list posts error = %v\nstderr:\n%s", run, err, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "STATUS") {
			t.Fatalf("run %d: table has no STATUS column:\n%s", run, out)
		}
		for title, status := range map[string]string{"Good": "published", "Drafty": "draft", "Later": "future", "Hidden": "unpublished"} {
			line := ""
			for _, candidate := range strings.Split(out, "\n") {
				if strings.HasPrefix(candidate, title+" ") {
					line = candidate
				}
			}
			if !strings.Contains(line, " "+status+" ") {
				t.Errorf("run %d: row for %s = %q, want status %q", run, title, line, status)
			}
		}
		errOut := stderr.String()
		first := strings.Index(errOut, "posts/a-bad-date.md")
		second := strings.Index(errOut, "posts/b-broken.md")
		if first < 0 || second < 0 || first > second {
			t.Fatalf("run %d: skipped files not reported in path order:\n%s", run, errOut)
		}
		if !strings.Contains(errOut, "unable to parse date: 24/12/2026") || !strings.Contains(errOut, "unexpected end of stream") {
			t.Errorf("run %d: skipped file errors lack parser detail:\n%s", run, errOut)
		}
	}
}

func TestPostStatus(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	tests := []struct {
		name string
		post *models.Post
		want string
	}{
		{"published", &models.Post{Published: true, Date: &past}, "published"},
		{"no date", &models.Post{Published: true}, "published"},
		{"future", &models.Post{Published: true, Date: &future}, "future"},
		{"draft", &models.Post{Published: true, Draft: true}, "draft"},
		{"unpublished", &models.Post{Published: false}, "unpublished"},
		{"skipped", &models.Post{Published: true, Skip: true}, "skipped"},
	}
	for _, tt := range tests {
		if got := postStatus(tt.post, now); got != tt.want {
			t.Errorf("%s: postStatus() = %q, want %q", tt.name, got, tt.want)
		}
	}
}
