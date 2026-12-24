package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/config"

	"gopkg.in/yaml.v3"
)

func generatedFrontmatter(t *testing.T, content string) map[string]interface{} {
	t.Helper()
	parts := strings.SplitN(content, "---\n", 3)
	if len(parts) != 3 {
		t.Fatalf("generated content has no frontmatter:\n%s", content)
	}
	var fm map[string]interface{}
	if err := yaml.Unmarshal([]byte(parts[1]), &fm); err != nil {
		t.Fatalf("generated frontmatter is not valid YAML: %v\n%s", err, parts[1])
	}
	return fm
}

func TestBuiltinStarters_WriteQuotedTitle(t *testing.T) {
	titles := []string{
		"Hello World",
		`Ben's "Big": Day #1`,
		"yes",
		"2026",
	}
	date := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	for name, template := range builtinTemplates() {
		for _, title := range titles {
			t.Run(name+"/"+title, func(t *testing.T) {
				content := generateTemplatedContent(title, generateSlug(title), date, false, false, nil, template)
				fm := generatedFrontmatter(t, content)
				if got, ok := fm["title"].(string); !ok || got != title {
					t.Fatalf("title = %#v, want %q:\n%s", fm["title"], title, content)
				}
				if !strings.Contains(content, "\ntitle: \"") {
					t.Errorf("title is not double-quoted:\n%s", content)
				}
			})
		}
	}
}

func TestBuiltinLinkStarter_IsUnpublishedPerSpec(t *testing.T) {
	template := builtinTemplates()["link"]
	date := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	fm := generatedFrontmatter(t, generateTemplatedContent("A link", "a-link", date, false, false, nil, template))
	if fm["published"] != false {
		t.Fatalf("link starter published = %#v, want false (CONTENT_TEMPLATES.md)", fm["published"])
	}
	// An explicit --draft=false still publishes it.
	fm = generatedFrontmatter(t, generateTemplatedContent("A link", "a-link", date, false, true, nil, template))
	if fm["published"] != true {
		t.Fatalf("link starter with --draft=false published = %#v, want true", fm["published"])
	}
}

func TestRunNewCommand_WarnsWhenStarterIsOutsideGlob(t *testing.T) {
	tests := []struct {
		name     string
		template string
		wantWarn bool
	}{
		{name: "docs starter outside pages and posts", template: "docs", wantWarn: true},
		{name: "page starter inside pages", template: "page", wantWarn: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, stderr := linkTestCommand(t)
			siteConfig := "[markata-go.glob]\npatterns = [\"pages/**/*.md\", \"posts/**/*.md\"]\n"
			if err := os.WriteFile("markata-go.toml", []byte(siteConfig), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := cmd.ParseFlags([]string{"--template", tt.template}); err != nil {
				t.Fatal(err)
			}
			currentCmd = cmd
			if err := runNewCommand(cmd, []string{"Getting Started"}); err != nil {
				t.Fatalf("runNewCommand() error = %v", err)
			}
			warned := strings.Contains(stderr.String(), "not matched by the configured glob patterns")
			if warned != tt.wantWarn {
				t.Fatalf("glob warning = %v, want %v; stderr:\n%s", warned, tt.wantWarn, stderr.String())
			}
			if tt.wantWarn && !strings.Contains(stderr.String(), `"docs/**/*.md"`) {
				t.Errorf("warning does not suggest the pattern to add:\n%s", stderr.String())
			}
		})
	}
}

func TestDefaultConfigTemplates_LoadAndIncludeDocsStarter(t *testing.T) {
	docsFile := filepath.ToSlash(filepath.Join(builtinTemplates()["docs"].Directory, "getting-started.md"))
	for name, content := range map[string]string{
		"markata-go.toml": defaultConfigTOML,
		"markata-go.yaml": defaultConfigYAML,
		"markata-go.json": defaultConfigJSON,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(path)
			if err != nil {
				t.Fatalf("config.Load(%s) error = %v", name, err)
			}
			// The generated values must be read, not silently replaced by defaults.
			if cfg.Title != "My Site" {
				t.Errorf("title = %q, want %q (config init output was ignored)", cfg.Title, "My Site")
			}
			if !globPatternsMatch(cfg.GlobConfig.Patterns, docsFile) {
				t.Errorf("glob %v does not match the docs starter file %q", cfg.GlobConfig.Patterns, docsFile)
			}
		})
	}
}
