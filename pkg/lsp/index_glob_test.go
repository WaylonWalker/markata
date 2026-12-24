package lsp

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func writeIndexFixture(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func indexedPaths(t *testing.T, idx *Index, root string) []string {
	t.Helper()
	posts := idx.AllPosts()
	paths := make([]string, 0, len(posts))
	for _, post := range posts {
		rel, err := filepath.Rel(root, post.Path)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, filepath.ToSlash(rel))
	}
	sort.Strings(paths)
	return paths
}

func TestIndexBuild_RespectsGlobPatternsAndSkipsDotDirectories(t *testing.T) {
	content := func(title string) string { return "---\ntitle: " + title + "\n---\nBody\n" }
	tests := []struct {
		name   string
		config map[string]string
		want   []string
	}{
		{
			name:   "configured glob patterns",
			config: map[string]string{"markata-go.toml": "[markata-go.glob]\npatterns = [\"pages/**/*.md\", \"posts/**/*.md\"]\n"},
			want:   []string{"pages/about.md", "posts/hello.md"},
		},
		{
			name:   "unprefixed glob table is ignored like the build ignores it",
			config: map[string]string{"markata-go.toml": "[glob]\npatterns = [\"posts/**/*.md\"]\n"},
			want:   []string{"README.md", "pages/about.md", "posts/hello.md"},
		},
		{
			name:   "yaml glob",
			config: map[string]string{"markata-go.yaml": "markata-go:\n  glob:\n    patterns:\n      - notes/**/*.md\n"},
			want:   []string{"notes/idea.md"},
		},
		{
			name:   "yml glob",
			config: map[string]string{"markata-go.yml": "markata-go:\n  glob:\n    patterns:\n      - notes/**/*.md\n"},
			want:   []string{"notes/idea.md"},
		},
		{
			name:   "json glob",
			config: map[string]string{"markata-go.json": `{"markata-go": {"glob": {"patterns": ["notes/**/*.md"]}}}`},
			want:   []string{"notes/idea.md"},
		},
		{
			name:   "markata.toml is not a site config",
			config: map[string]string{"markata.toml": "[markata-go.glob]\npatterns = [\"notes/**/*.md\"]\n"},
			want:   []string{"README.md", "notes/idea.md", "pages/about.md", "posts/hello.md"},
		},
		{
			name:   "config without glob uses the build defaults",
			config: map[string]string{"markata-go.toml": "title = \"Site\"\n"},
			want:   []string{"README.md", "pages/about.md", "posts/hello.md"},
		},
		{
			name: "no config indexes every non-hidden markdown file",
			want: []string{"README.md", "notes/idea.md", "pages/about.md", "posts/hello.md"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeIndexFixture(t, root, map[string]string{
				"README.md":                        content("Readme"),
				"pages/about.md":                   content("About"),
				"posts/hello.md":                   content("Hello"),
				"notes/idea.md":                    content("Idea"),
				".claude/skills/topic/SKILL.md":    content("Skill topic"),
				".github/ISSUE_TEMPLATE/bug.md":    content("Bug"),
				"posts/.drafts/hidden.md":          content("Hidden"),
				"pages/.obsidian/templates/new.md": content("Template"),
			})
			writeIndexFixture(t, root, tt.config)

			idx := NewIndex(log.New(io.Discard, "", 0))
			if err := idx.Build(root); err != nil {
				t.Fatalf("Build() error = %v", err)
			}
			got := indexedPaths(t, idx, root)
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("indexed = %v, want %v", got, tt.want)
			}
			if results := idx.SearchPosts("skill"); len(results) != 0 {
				t.Fatalf("skill topic offered as a [[ completion target: %+v", results[0])
			}
		})
	}
}
