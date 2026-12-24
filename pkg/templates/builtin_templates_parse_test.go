package templates

import (
	"bytes"
	htmltemplate "html/template"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/themes"
)

// TestBuiltinTemplates_AllParse compiles every HTML template that ships with
// markata-go, in both template trees, so an unbalanced block tag (for
// example a missing {% endif %}) fails CI instead of breaking a site build.
func TestBuiltinTemplates_AllParse(t *testing.T) {
	t.Run("embedded default theme", func(t *testing.T) {
		names, err := themes.ListTemplates()
		if err != nil {
			t.Fatalf("ListTemplates() error = %v", err)
		}
		engine := NewEmbeddedEngine()
		assertTemplatesParse(t, engine, htmlTemplates(names))
	})

	t.Run("repository templates tree", func(t *testing.T) {
		root := filepath.Join("..", "..", "templates")
		var names []string
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			relative, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			names = append(names, filepath.ToSlash(relative))
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
		engine, err := NewEngine(root)
		if err != nil {
			t.Fatalf("NewEngine(%q) error = %v", root, err)
		}
		assertTemplatesParse(t, engine, htmlTemplates(names))
	})
}

// goTemplateFiles are HTML files rendered with Go's html/template rather than
// pongo2. They are checked by TestBuiltinTemplates_GoTemplatesParse.
var goTemplateFiles = map[string]bool{
	"redirect.html": true, // redirects plugin redirect_template
}

func htmlTemplates(names []string) []string {
	var html []string
	for _, name := range names {
		if strings.HasSuffix(name, ".html") && !goTemplateFiles[name] {
			html = append(html, name)
		}
	}
	sort.Strings(html)
	return html
}

func assertTemplatesParse(t *testing.T, engine *Engine, names []string) {
	t.Helper()
	if len(names) == 0 {
		t.Fatal("no HTML templates found")
	}
	for _, name := range names {
		if _, err := engine.LoadTemplate(name); err != nil {
			t.Errorf("template %s does not parse: %v", name, err)
		}
	}
}

func TestBuiltinTemplates_GoTemplatesParse(t *testing.T) {
	for name := range goTemplateFiles {
		path := filepath.Join("..", "..", "templates", name)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if _, err := htmltemplate.ParseFiles(path); err != nil {
			t.Errorf("Go template %s does not parse: %v", name, err)
		}
	}
}

// TestBuiltinTemplates_AuthorTemplateTreesMatch guards the author profile template,
// which exists in both trees and must stay identical.
func TestBuiltinTemplates_AuthorTemplateTreesMatch(t *testing.T) {
	repo, err := os.ReadFile(filepath.Join("..", "..", "templates", "author.html"))
	if err != nil {
		t.Fatalf("read repository author.html: %v", err)
	}
	embedded, err := themes.ReadTemplate("author.html")
	if err != nil {
		t.Fatalf("read embedded author.html: %v", err)
	}
	if !bytes.Equal(repo, embedded) {
		t.Fatal("templates/author.html and pkg/themes/default/templates/author.html differ")
	}
}
