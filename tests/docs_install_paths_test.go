package tests

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// staleModulePaths match Go module paths and install commands that no longer
// build markata: the pre-rename module path, the placeholder "example" owner,
// and `go install` of the legacy cmd/markata-go entry point, which installs a
// binary named markata-go rather than markata.
var staleModulePaths = regexp.MustCompile(`(?i)github\.com/(example/markata-go|waylonwalker/markata-go/(cmd|pkg)/)|go install github\.com/waylonwalker/markata/cmd/markata-go@`)

// TestDocs_UseCurrentModulePath keeps install commands and import examples in
// the user documentation and the bundled site skill on the real module path,
// github.com/WaylonWalker/markata, and the canonical markata entry point.
func TestDocs_UseCurrentModulePath(t *testing.T) {
	roots := []string{
		"docs",
		filepath.Join("pkg", "agentskill", "bundle", "markata-go-site"),
	}
	for _, root := range roots {
		for _, line := range staleModulePathLines(t, root) {
			t.Errorf("stale module path: %s", line)
		}
	}
}

// staleModulePathLines returns "path:line: text" for every Markdown line under
// root (relative to the repository) that matches staleModulePaths.
func staleModulePathLines(t *testing.T, root string) []string {
	t.Helper()
	dir, err := os.OpenRoot(filepath.Join("..", root))
	if err != nil {
		t.Fatalf("open %s: %v", root, err)
	}
	defer dir.Close()
	var stale []string
	err = fs.WalkDir(dir.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		// The module cutover guide documents the old path and the legacy
		// entry point on purpose.
		if entry.IsDir() || !strings.HasSuffix(path, ".md") || strings.HasSuffix(path, "go-module-cutover.md") {
			return nil
		}
		content, err := dir.ReadFile(path)
		if err != nil {
			return err
		}
		for number, line := range strings.Split(string(content), "\n") {
			if staleModulePaths.MatchString(line) {
				stale = append(stale, filepath.ToSlash(filepath.Join(root, path))+":"+strconv.Itoa(number+1)+": "+strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return stale
}
