package workbench

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestSiteTemplatePreviewUsesUnsavedMediaAndLink(t *testing.T) {
	h := newHandler(t)
	for _, tc := range []struct {
		name, source, body, want string
	}{
		{"photo", "---\ntemplate: photo\nimage: https://dropper.waylonwalker.com/file/skate.webp\n---\n", "", `src="https://dropper.waylonwalker.com/file/skate.webp"`},
		{"shot file", "---\ntemplate: shot.html\nimage: /images/shot.webp\n---\n", "Caption", `src="/workspace/image?path=images%2Fshot.webp"`},
		{"legacy", "---\ntemplateKey: shots\nimage: https://example.com/shot.webp\n---\n", "", `src="https://example.com/shot.webp"`},
		{"link", "---\ntemplate: link.html\nurl: https://example.com/article\n---\n", "", `href="https://example.com/article"`},
		{"per-format", "---\ntemplates:\n  html: photo.html\nimage: /images/cover.webp\n---\n", "", `src="/workspace/image?path=images%2Fcover.webp"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, initial := range []bool{true, false} {
				input, err := json.Marshal(map[string]interface{}{
					"markdown": tc.body, "frontmatter_source": tc.source,
					"source_path": "pages/photo/draft.md", "include_document": initial,
				})
				if err != nil {
					t.Fatal(err)
				}
				response := request(h, string(input))
				if response.Code != http.StatusOK {
					t.Fatalf("render failed: %d %s", response.Code, response.Body.String())
				}
				var result renderResponse
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(result.HTML, tc.want) {
					t.Fatalf("missing %q: %s", tc.want, result.HTML)
				}
				if tc.body == "" && len(result.SourceLines) != 0 {
					t.Fatalf("template generated a source line: %v", result.SourceLines)
				}
			}
		})
	}
}

func TestSiteTemplatePreviewUnselectedAndNonPostFiles(t *testing.T) {
	for _, companion := range []bool{false, true} {
		for _, tc := range []struct {
			name, source, sourcePath string
		}{
			{"no frontmatter", "", "pages/note.md"},
			{"empty frontmatter", "---\n---\n", "pages/note.md"},
			{"unselected template", "---\ntitle: Note\n---\n", "pages/note.md"},
			{"TOML", "", "markata-go.toml"},
			{"TOML with metadata", "---\ntemplate: post\ntitle: Config\n---\n", "markata-go.toml"},
		} {
			t.Run(fmt.Sprintf("%s/companion=%t", tc.name, companion), func(t *testing.T) {
				h := newHandler(t)
				h.root = t.TempDir()
				h.siteConfig = &models.Config{TemplatesDir: "templates"}
				dir := filepath.Join(h.root, "templates", "editor")
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(h.root, "templates", "post.html"), []byte("Published layout"), 0o600); err != nil {
					t.Fatal(err)
				}
				if companion {
					if err := os.WriteFile(filepath.Join(dir, "post.html"), []byte("<header>Companion</header>"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				got := h.renderSiteFrontmatterPreview(tc.source, "Body", tc.sourcePath)
				if strings.Contains(got, "Site template preview unavailable") {
					t.Fatalf("unexpected warning: %s", got)
				}
				if (tc.source == "" || tc.name == "empty frontmatter" || strings.HasSuffix(tc.sourcePath, ".toml")) && got != "" {
					t.Fatalf("unexpected post preview: %s", got)
				}
			})
		}
	}
}
func TestSiteTemplatePreviewConfiguredResolution(t *testing.T) {
	for _, tc := range []struct {
		name, source, sourcePath, resolved string
		config                             models.Config
	}{
		{
			name: "preset", source: "---\ntemplate: project\n---\n", sourcePath: "note.md", resolved: "project-card.html",
			config: models.Config{TemplatePresets: map[string]models.TemplatePreset{"project": {HTML: "project-card.html"}}},
		},
		{
			name: "legacy preset", source: "---\ntemplateKey: project\n---\n", sourcePath: "note.md", resolved: "project-card.html",
			config: models.Config{TemplatePresets: map[string]models.TemplatePreset{"project": {HTML: "project-card.html"}}},
		},
		{
			name: "per-format overrides preset", source: "---\ntemplate: project\ntemplates:\n  html: alternate.html\n---\n",
			sourcePath: "note.md", resolved: "alternate.html",
			config: models.Config{TemplatePresets: map[string]models.TemplatePreset{"project": {HTML: "project-card.html"}}},
		},
		{
			name: "path layout", source: "---\ntitle: Note\n---\n", sourcePath: "docs/note.md", resolved: "layouts/docs.html",
			config: models.Config{Layout: models.LayoutConfig{Name: "blog", Paths: map[string]string{"/docs/": "docs"}},
				GlobConfig: models.GlobConfig{SlugMode: "path"}},
		},
		{
			name: "site layout", source: "---\ntitle: Note\n---\n", sourcePath: "note.MD", resolved: "layouts/docs.html",
			config: models.Config{Layout: models.LayoutConfig{Name: "docs"}},
		},
		{
			name: "global default", source: "---\ntitle: Note\n---\n", sourcePath: "note.markdown", resolved: "configured.html",
			config: models.Config{DefaultTemplates: map[string]string{"html": "configured.html"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHandler(t)
			h.root = t.TempDir()
			h.siteConfig = &tc.config
			fragment := filepath.Join(h.root, "templates", "editor", filepath.FromSlash(tc.resolved))
			if err := os.MkdirAll(filepath.Dir(fragment), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(fragment, []byte("<header>Selected "+tc.resolved+"</header>"), 0o600); err != nil {
				t.Fatal(err)
			}
			got := h.renderSiteFrontmatterPreview(tc.source, "Body", tc.sourcePath)
			if !strings.Contains(got, "Selected "+tc.resolved) || strings.Contains(got, "Site template preview unavailable") {
				t.Fatalf("wrong companion: %s", got)
			}
		})
	}
}

func TestSiteTemplatePreviewMissingCompanionWarnings(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		config       models.Config
		wantWarning  bool
	}{
		{name: "explicit", source: "---\ntemplate: custom\n---\n", wantWarning: true},
		{name: "legacy", source: "---\ntemplateKey: custom\n---\n", wantWarning: true},
		{name: "per-format", source: "---\ntemplates:\n  html: custom.html\n---\n", wantWarning: true},
		{name: "built-in without override", source: "---\ntemplate: post\n---\n"},
		{
			name: "preset", source: "---\ntemplate: project\n---\n", wantWarning: true,
			config: models.Config{TemplatePresets: map[string]models.TemplatePreset{"project": {HTML: "custom.html"}}},
		},
		{
			name: "default", source: "---\ntitle: Note\n---\n",
			config: models.Config{DefaultTemplates: map[string]string{"html": "custom.html"}},
		},
		{
			name: "layout", source: "---\ntitle: Note\n---\n",
			config: models.Config{Layout: models.LayoutConfig{Name: "docs"}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHandler(t)
			h.root = t.TempDir()
			h.siteConfig = &tc.config
			dir := filepath.Join(h.root, "templates", "layouts")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"custom.html", "layouts/docs.html"} {
				if err := os.WriteFile(filepath.Join(h.root, "templates", filepath.FromSlash(name)), []byte("Published"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got := h.renderSiteFrontmatterPreview(tc.source, "Body", "note.md")
			warned := strings.Contains(got, "Site template preview unavailable")
			if warned != tc.wantWarning {
				t.Fatalf("warning = %t, want %t: %s", warned, tc.wantWarning, got)
			}
		})
	}
}

func TestSiteTemplatePreviewHTTPKeepsBodyMapping(t *testing.T) {
	h := newHandler(t)
	h.root = t.TempDir()
	h.siteConfig = &models.Config{TemplatesDir: "templates"}
	dir := filepath.Join(h.root, "templates", "editor")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "post.html"), []byte("<header>Companion</header>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, sourcePath := range []string{"note.md", "markata-go.toml"} {
		for _, initial := range []bool{false, true} {
			input, err := json.Marshal(map[string]interface{}{
				"markdown": "Unique body", "frontmatter_source": "---\ntitle: Note\n---\n",
				"source_path": sourcePath, "include_document": initial,
			})
			if err != nil {
				t.Fatal(err)
			}
			response := request(h, string(input))
			if response.Code != http.StatusOK {
				t.Fatalf("render failed: %d %s", response.Code, response.Body.String())
			}
			var result renderResponse
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			wantCompanion := sourcePath == "note.md"
			if strings.Contains(result.HTML, "Companion") != wantCompanion ||
				strings.Contains(result.HTML, "Site template preview unavailable") ||
				strings.Count(result.HTML, "Unique body") != 1 {
				t.Fatalf("wrong preview for %s: %s", sourcePath, result.HTML)
			}
			if len(result.SourceLines) != 1 || result.SourceLines[0] != 0 {
				t.Fatalf("metadata changed source mapping: %v", result.SourceLines)
			}
		}
	}
}

func TestSiteTemplatePreviewCompanionAndFallback(t *testing.T) {
	h := newHandler(t)
	h.root = t.TempDir()
	h.siteConfig = &models.Config{TemplatesDir: "templates", Title: "Test Site"}
	dir := filepath.Join(h.root, "templates", "editor")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	fragment := filepath.Join(dir, "project.html")
	if err := os.WriteFile(fragment, []byte(`<header>{{ post.title }}: {{ post.Extra.status }} ({{ config.title }})</header>`), 0o600); err != nil {
		t.Fatal(err)
	}
	source := "---\ntemplate: project\ntitle: My project\nstatus: In progress\n---\n"
	got := h.renderSiteFrontmatterPreview(source, "Body", "pages/project/test.md")
	if !strings.Contains(got, "My project: In progress (Test Site)") || !strings.Contains(got, "workbench-template-preview") {
		t.Fatalf("custom fragment missing: %s", got)
	}
	got = h.renderSiteFrontmatterPreview(strings.ReplaceAll(source, "In progress", "Done"), "Body", "pages/project/test.md")
	if !strings.Contains(got, "My project: Done") || strings.Contains(got, "In progress") {
		t.Fatalf("stale custom fragment: %s", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "status.html"), []byte(`<strong>{{ post.Extra.status }}</strong>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fragment, []byte(`{% include "status.html" %}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got = h.renderSiteFrontmatterPreview(source, "Body", "pages/project/test.md")
	if !strings.Contains(got, "<strong>In progress</strong>") {
		t.Fatalf("local include missing: %s", got)
	}
	if err := os.WriteFile(fragment, []byte(`{% include "project.html" %}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got = h.renderSiteFrontmatterPreview(source, "Body", "pages/project/test.md")
	if !strings.Contains(got, "Site template preview unavailable") {
		t.Fatalf("recursive include did not fall back: %s", got)
	}
	if err := os.WriteFile(fragment, []byte(`{% include "../outside.html" %}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got = h.renderSiteFrontmatterPreview(source, "Body", "pages/project/test.md")
	if !strings.Contains(got, "Site template preview unavailable") || !strings.Contains(got, "My project") {
		t.Fatalf("invalid custom fragment did not fall back: %s", got)
	}
}
