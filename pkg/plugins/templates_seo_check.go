package plugins

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// legacyPostCanonical matches the canonical link that post.html used to print
// itself: {{ config.url }}{{ post.href }}.
var legacyPostCanonical = regexp.MustCompile(`rel="canonical"[^>]*\{\{\s*post\.href\s*\}\}`)

// templateFileSuffix is the extension of HTML templates the scan reads.
const templateFileSuffix = ".html"

var extendsBase = regexp.MustCompile(`\{%-?\s*extends\s+["']base\.html["']`)

// findDuplicateSEOTemplates lists site templates (relative paths) that extend
// base.html and still print the per-post canonical link without overriding
// the seo_meta block. base.html now emits canonical, Open Graph, Twitter and
// JSON-LD tags for every post template, so such a template, usually copied
// from an older post.html, renders each tag twice (spec/spec/TEMPLATES.md).
func findDuplicateSEOTemplates(templatesDir string) []string {
	if templatesDir == "" {
		return nil
	}
	// Root-scoped reads: a symlink inside the templates directory cannot make
	// the scan read outside it.
	root, err := os.OpenRoot(templatesDir)
	if err != nil {
		return nil
	}
	defer root.Close()
	templatesFS := root.FS()
	var found []string
	walkErr := fs.WalkDir(templatesFS, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(entry.Name(), templateFileSuffix) {
			return nil //nolint:nilerr // unreadable entries are skipped, not fatal
		}
		source, readErr := fs.ReadFile(templatesFS, path)
		if readErr != nil {
			return nil //nolint:nilerr // unreadable templates are reported by the engine
		}
		text := string(source)
		if extendsBase.MatchString(text) && !strings.Contains(text, "block seo_meta") && legacyPostCanonical.MatchString(text) {
			found = append(found, path)
		}
		return nil
	})
	if walkErr != nil {
		return nil
	}
	sort.Strings(found)
	return found
}

// warnDuplicateSEOTemplates logs one warning per template found by
// findDuplicateSEOTemplates.
func warnDuplicateSEOTemplates(templatesDir string) {
	for _, name := range findDuplicateSEOTemplates(templatesDir) {
		templatesLog.Warnf("%s prints its own canonical link, and base.html now adds canonical, Open Graph, Twitter and JSON-LD tags too; remove the copied tags or add {%% block seo_meta %%}{%% endblock %%} (see docs/guides/templates.md)", filepath.Join(templatesDir, name))
	}
}
