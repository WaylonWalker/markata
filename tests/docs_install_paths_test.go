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

// staleModulePaths match Go module paths that no longer build markata: the
// pre-rename module path and the placeholder "example" owner.
var staleModulePaths = regexp.MustCompile(`(?i)github\.com/(example/markata-go|waylonwalker/markata-go/(cmd|pkg)/)`)

// TestDocs_UseCurrentModulePath keeps install commands and import examples in
// the user documentation on the real module path, github.com/WaylonWalker/markata.
func TestDocs_UseCurrentModulePath(t *testing.T) {
	root := filepath.Join("..", "docs")
	docs, err := os.OpenRoot(root)
	if err != nil {
		t.Fatalf("open docs: %v", err)
	}
	defer docs.Close()
	var stale []string
	err = fs.WalkDir(docs.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		// The module cutover guide documents the old path on purpose.
		if entry.IsDir() || !strings.HasSuffix(path, ".md") || strings.HasSuffix(path, "go-module-cutover.md") {
			return nil
		}
		content, err := docs.ReadFile(path)
		if err != nil {
			return err
		}
		for number, line := range strings.Split(string(content), "\n") {
			if staleModulePaths.MatchString(line) {
				stale = append(stale, "docs/"+path+":"+strconv.Itoa(number+1)+": "+strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk docs: %v", err)
	}
	for _, line := range stale {
		t.Errorf("stale module path: %s", line)
	}
}
