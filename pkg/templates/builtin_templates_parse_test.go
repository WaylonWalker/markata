package templates

import (
	"bytes"
	"encoding/xml"
	"errors"
	htmltemplate "html/template"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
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
		err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			relative, relErr := filepath.Rel(root, file)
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

// pongo2TemplateExtensions are rendered through the pongo2 engine: HTML pages,
// text and ANSI post formats, and the well-known JSON/text files.
var pongo2TemplateExtensions = map[string]bool{".html": true, ".txt": true, ".ansi": true, ".json": true}

func htmlTemplates(names []string) []string {
	var templates []string
	for _, name := range names {
		if pongo2TemplateExtensions[path.Ext(name)] && !goTemplateFiles[name] {
			templates = append(templates, name)
		}
	}
	sort.Strings(templates)
	return templates
}

// TestBuiltinTemplates_XSLIsWellFormed checks the feed stylesheets, which are
// copied verbatim rather than rendered, as well-formed XML in both trees.
func TestBuiltinTemplates_XSLIsWellFormed(t *testing.T) {
	names, err := themes.ListTemplates()
	if err != nil {
		t.Fatalf("ListTemplates() error = %v", err)
	}
	checked := 0
	for _, name := range names {
		if path.Ext(name) != ".xsl" {
			continue
		}
		embedded, readErr := themes.ReadTemplate(name)
		if readErr != nil {
			t.Fatalf("read embedded %s: %v", name, readErr)
		}
		assertWellFormedXML(t, "embedded "+name, embedded)
		checked++
		if repo, repoErr := os.ReadFile(filepath.Join("..", "..", "templates", name)); repoErr == nil {
			assertWellFormedXML(t, "templates/"+name, repo)
		}
	}
	if checked == 0 {
		t.Fatal("no XSL templates found")
	}
}

func assertWellFormedXML(t *testing.T, label string, content []byte) {
	t.Helper()
	decoder := xml.NewDecoder(bytes.NewReader(content))
	for {
		_, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			t.Errorf("%s is not well-formed XML: %v", label, err)
			return
		}
	}
}

func assertTemplatesParse(t *testing.T, engine *Engine, names []string) {
	t.Helper()
	if len(names) == 0 {
		t.Fatal("no templates found")
	}
	for _, name := range names {
		if _, err := engine.LoadTemplate(name); err != nil {
			t.Errorf("template %s does not parse: %v", name, err)
		}
	}
}

func TestBuiltinTemplates_GoTemplatesParse(t *testing.T) {
	for name := range goTemplateFiles {
		file := filepath.Join("..", "..", "templates", name)
		if _, err := os.Stat(file); err != nil {
			continue
		}
		if _, err := htmltemplate.ParseFiles(file); err != nil {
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
