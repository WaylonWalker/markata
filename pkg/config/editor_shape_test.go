package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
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

const commentedTOML = `[markata-go]
title = "My Site" # site name
nums = [1] # nc
ratio = 0.5

[[markata-go.feeds]]
slug = "archive"

[[markata-go.feeds]]
slug = "notes"
`

func TestSetValueInFile_TrailingCommentsAndNumberTypes(t *testing.T) {
	path := writeEditorTestConfig(t, commentedTOML)
	if title, err := GetValueFromFile(path, "title"); err != nil || title != "My Site" {
		t.Fatalf("get title with trailing comment = %v, %v; want My Site", title, err)
	}

	// Scalars go through the bake editor in every build, which keeps the
	// trailing comment.
	if err := SetValueInFile(path, "title", "New"); err != nil {
		t.Fatalf("set title: %v", err)
	}
	if content := readEditorTestConfig(t, path); !strings.Contains(content, `title = "New" # site name`) {
		t.Fatalf("set title dropped its trailing comment:\n%s", content)
	}

	steps := []struct {
		key   string
		value any
		want  any
	}{
		{"nums", []any{int64(1), int64(2)}, []any{int64(1), int64(2)}},
		{"ratio", 0.1234567, 0.1234567},
		{"ratio", 0.0000001, 0.0000001},
		{"ratio", 2.0, 2.0},
	}
	for _, step := range steps {
		if err := SetValueInFile(path, step.key, step.value); err != nil {
			t.Fatalf("set %s: %v", step.key, err)
		}
		got, err := GetValueFromFile(path, step.key)
		if err != nil || !reflect.DeepEqual(got, step.want) {
			t.Fatalf("after set %s = %#v: get = %#v, %v", step.key, step.value, got, err)
		}
	}
}

func TestSetValueInFile_RefusesDestructivePaths(t *testing.T) {
	tests := []struct {
		key     string
		value   any
		wantErr string
	}{
		{"feeds.title", "X", "feeds[0].title"},
		{"title.sub", "x", "title is a string, not a table"},
		{"feeds[3].title", "X", "feeds has 2 entries"},
		{"feeds[2].title", "X", "feeds has 2 entries"},
		{"feeds", "X", "list of tables"},
		{"missing[0].title", "X", "missing is not set"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			path := writeEditorTestConfig(t, commentedTOML)
			err := SetValueInFile(path, tt.key, tt.value)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("SetValueInFile(%s) error = %v, want it to mention %q", tt.key, err, tt.wantErr)
			}
			if got := readEditorTestConfig(t, path); got != commentedTOML {
				t.Fatalf("refused set still changed the file:\n%s", got)
			}
		})
	}
}

func TestSetValueInFile_StrayTopLevelKeyGoesUnderNamespace(t *testing.T) {
	path := writeEditorTestConfig(t, "title = \"Top\"\n\n[markata-go]\nurl = \"https://example.com\"\n")
	result, err := SetValueInFileWithResult(path, "title", "New", SetOptions{})
	if err != nil {
		t.Fatalf("SetValueInFileWithResult: %v", err)
	}
	if !result.StrayTopLevel || result.TopLevel {
		t.Fatalf("result = %+v, want StrayTopLevel only", result)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Title != "New" {
		t.Fatalf("loaded title = %q, %v; want New", cfg.Title, err)
	}
	if top, err := getValueAt([]byte(readEditorTestConfig(t, path)), FormatTOML, []KeySegment{{Key: "title"}}); err != nil || top != "Top" {
		t.Fatalf("stray top-level title = %v, %v; want it left as Top", top, err)
	}
}

func TestSetValueInFile_YAMLStaysValid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "markata-go.yaml")
	content := "markata-go:\n  # site name\n  title: a\n  feeds:\n    - slug: archive\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if err := SetValueInFile(path, "title", "b"); err != nil {
		t.Fatalf("set title: %v", err)
	}
	if err := SetValueInFile(path, "feeds[0].title", "Everything"); err != nil {
		t.Fatalf("set feeds[0].title: %v", err)
	}
	got := readEditorTestConfig(t, path)
	if strings.Count(got, "markata-go:") != 1 {
		t.Fatalf("YAML set duplicated the markata-go mapping:\n%s", got)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load after YAML set: %v\n%s", err, got)
	}
	if cfg.Title != "b" || len(cfg.Feeds) != 1 || cfg.Feeds[0].Title != "Everything" {
		t.Fatalf("loaded title %q, feeds %+v", cfg.Title, cfg.Feeds)
	}
}

func TestBakeQuote_EscapesDelete(t *testing.T) {
	if got := bakeQuote("a\x7fb"); got != `"a\u007Fb"` {
		t.Fatalf("bakeQuote(DEL) = %s", got)
	}
}
