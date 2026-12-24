package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// namespacedTOML mirrors the file written by `config init`.
const namespacedTOML = `# Markata-go configuration file
# All settings live under the [markata-go] namespace.

[markata-go]
# Site metadata
title = "My Site"
url = "https://example.com"

# Output settings
output_dir = "output"

# File discovery
[markata-go.glob]
patterns = ["*.md", "pages/**/*.md"]
use_gitignore = true

# Default feed
[[markata-go.feeds]]
slug = "archive"
title = "Archive"
`

const topLevelTOML = `# Site settings
title = "Top"
url = "https://example.com"
`

func writeEditorTestConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "markata-go.toml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func readEditorTestConfig(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	return string(data)
}

func TestLookupValueInFile_ReadsBothShapes(t *testing.T) {
	tests := []struct {
		name         string
		content      string
		key          string
		want         any
		wantTopLevel bool
	}{
		{"namespaced", namespacedTOML, "title", "My Site", false},
		{"namespaced nested", namespacedTOML, "glob.use_gitignore", true, false},
		{"namespaced array of tables", namespacedTOML, "feeds[0].slug", "archive", false},
		{"explicit namespace", namespacedTOML, "markata-go.url", "https://example.com", false},
		{"top level", topLevelTOML, "title", "Top", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeEditorTestConfig(t, tt.content)
			got, topLevel, err := LookupValueInFile(path, tt.key)
			if err != nil {
				t.Fatalf("LookupValueInFile(%q) error: %v", tt.key, err)
			}
			if got != tt.want || topLevel != tt.wantTopLevel {
				t.Fatalf("LookupValueInFile(%q) = %v, topLevel %v; want %v, %v", tt.key, got, topLevel, tt.want, tt.wantTopLevel)
			}
		})
	}

	path := writeEditorTestConfig(t, topLevelTOML)
	if _, _, err := LookupValueInFile(path, "description"); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("missing key error = %v, want ErrKeyNotFound", err)
	}
}

func TestSetValueInFile_NamespacedKeyKeepsLayout(t *testing.T) {
	path := writeEditorTestConfig(t, namespacedTOML)
	if err := SetValueInFile(path, "title", "New Title"); err != nil {
		t.Fatalf("SetValueInFile: %v", err)
	}
	if err := SetValueInFile(path, "glob.use_gitignore", false); err != nil {
		t.Fatalf("SetValueInFile nested: %v", err)
	}

	got := readEditorTestConfig(t, path)
	want := strings.Replace(namespacedTOML, `title = "My Site"`, `title = "New Title"`, 1)
	want = strings.Replace(want, "use_gitignore = true", "use_gitignore = false", 1)
	if got != want {
		t.Fatalf("config set changed more than the two values:\n%s", got)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Title != "New Title" {
		t.Fatalf("loaded title = %q, want %q", cfg.Title, "New Title")
	}
}

func TestSetValueInFile_TopLevelKeyUpdatedInPlace(t *testing.T) {
	path := writeEditorTestConfig(t, topLevelTOML)
	if err := SetValueInFile(path, "title", "New"); err != nil {
		t.Fatalf("SetValueInFile: %v", err)
	}
	got := readEditorTestConfig(t, path)
	if strings.Contains(got, "markata-go") {
		t.Fatalf("set on a top-level key added a [markata-go] table:\n%s", got)
	}
	if strings.Count(got, "title") != 1 {
		t.Fatalf("expected exactly one title key:\n%s", got)
	}
	value, topLevel, err := LookupValueInFile(path, "title")
	if err != nil || value != "New" || !topLevel {
		t.Fatalf("LookupValueInFile = %v, %v, %v; want New, true, nil", value, topLevel, err)
	}
}

func TestSetValueInFile_NewKeyGoesUnderNamespace(t *testing.T) {
	path := writeEditorTestConfig(t, topLevelTOML)
	if err := SetValueInFile(path, "description", "About"); err != nil {
		t.Fatalf("SetValueInFile: %v", err)
	}
	value, topLevel, err := LookupValueInFile(path, "description")
	if err != nil || value != "About" || topLevel {
		t.Fatalf("LookupValueInFile = %v, %v, %v; want About, false, nil", value, topLevel, err)
	}
}

func TestSetValueInFile_ArrayOfTablesStaysValid(t *testing.T) {
	path := writeEditorTestConfig(t, namespacedTOML)
	if err := SetValueInFile(path, "feeds[0].title", "Everything"); err != nil {
		t.Fatalf("SetValueInFile: %v", err)
	}
	value, err := GetValueFromFile(path, "feeds[0].title")
	if err != nil || value != "Everything" {
		t.Fatalf("GetValueFromFile = %v, %v; want Everything", value, err)
	}
	if title, err := GetValueFromFile(path, "title"); err != nil || title != "My Site" {
		t.Fatalf("site title = %v, %v; want My Site", title, err)
	}
}

func TestParseKeyPath_IndexFollowedByKey(t *testing.T) {
	segments, err := ParseKeyPath("feeds[0].title")
	if err != nil {
		t.Fatalf("ParseKeyPath error: %v", err)
	}
	if len(segments) != 2 || segments[0].Key != "feeds" || segments[0].Index == nil || *segments[0].Index != 0 || segments[1].Key != "title" {
		t.Fatalf("ParseKeyPath(feeds[0].title) = %+v", segments)
	}
	if _, err := ParseKeyPath("feeds..title"); err == nil {
		t.Fatal("ParseKeyPath(feeds..title) succeeded, want error")
	}
}
