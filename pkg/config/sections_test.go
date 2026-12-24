package config

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

// registerTestSectionNames adds plugin section names for one test only.
func registerTestSectionNames(t *testing.T, names ...string) {
	t.Helper()
	t.Cleanup(RegisterSectionNameSource(func() []string { return names }))
}

func ignoredSectionMessages(t *testing.T, data string, format Format) []string {
	t.Helper()
	cfg, err := LoadFromString(data, format)
	if err != nil {
		t.Fatalf("LoadFromString: %v", err)
	}
	var messages []string
	for _, err := range ValidateConfig(cfg) {
		var vErr ValidationError
		if errors.As(err, &vErr) && vErr.Code == CodeIgnoredConfigSection {
			if !vErr.IsWarn {
				t.Fatalf("ignored section must be a warning: %v", vErr)
			}
			messages = append(messages, vErr.Error())
		}
	}
	return messages
}

// Regression for #2424: an unprefixed table that names a markata-go section
// is silently ignored, so the setting looks applied but does nothing.
func TestValidateConfig_WarnsOnUnprefixedKnownSections(t *testing.T) {
	registerTestSectionNames(t, "icons")
	tests := []struct {
		name   string
		format Format
		data   string
		want   []string
	}{
		{
			name:   "toml",
			format: FormatTOML,
			data: `[markata-go]
title = "Site"

[icons]
enabled = false

[view_transitions]
enabled = true

[resource_hints]
enabled = true

[seo]
twitter_handle = "x"
`,
			want: []string{"icons", "resource_hints", "seo", "view_transitions"},
		},
		{
			name:   "yaml",
			format: FormatYAML,
			data:   "markata-go:\n  title: Site\nsearch:\n  enabled: false\nmarkdown:\n  extensions: []\n",
			want:   []string{"markdown", "search"},
		},
		{
			name:   "json",
			format: FormatJSON,
			data:   `{"markata-go": {"title": "Site"}, "encryption": {"enabled": true}, "theme": {"name": "x"}}`,
			want:   []string{"encryption", "theme"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			messages := ignoredSectionMessages(t, tt.data, tt.format)
			if len(messages) != len(tt.want) {
				t.Fatalf("got %d warnings, want %d: %q", len(messages), len(tt.want), messages)
			}
			for i, name := range tt.want {
				if !strings.Contains(messages[i], "["+name+"]") || !strings.Contains(messages[i], "[markata-go."+name+"]") {
					t.Errorf("warning %d = %q, want it to name [%s] and suggest [markata-go.%s]", i, messages[i], name, name)
				}
			}
		})
	}
}

func TestValidateConfig_IgnoresUnrelatedTopLevelTables(t *testing.T) {
	data := `[markata-go]
title = "Site"

[tool.ruff]
line-length = 100

[project]
name = "site"

[tasks.build]
run = "markata-go build"

[markata-go.icons]
enabled = false
`
	if messages := ignoredSectionMessages(t, data, FormatTOML); len(messages) != 0 {
		t.Fatalf("unrelated tables must not warn: %q", messages)
	}
}

// The loader reads [content_templates] at the top level as well as under
// markata-go, so that table is not misplaced and must not warn.
func TestValidateConfig_TopLevelSectionsTheLoaderReadsDoNotWarn(t *testing.T) {
	data := `[markata-go]
title = "Site"

[content_templates]
directory = "archetypes"
`
	if messages := ignoredSectionMessages(t, data, FormatTOML); len(messages) != 0 {
		t.Fatalf("a table the loader reads must not warn: %q", messages)
	}
}

// Every key listed as read at the top level must really change the loaded
// config, so the exclusion list cannot drift from the loader.
func TestTopLevelSectionKeys_AreReadByTheLoader(t *testing.T) {
	samples := map[string]string{
		contentTemplatesSection: "[content_templates]\ndirectory = \"archetypes\"\n",
	}
	base, err := LoadFromString("[markata-go]\ntitle = \"Site\"\n", FormatTOML)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range topLevelSectionKeys {
		sample, ok := samples[key]
		if !ok {
			t.Fatalf("add a sample table for top-level key %q", key)
		}
		cfg, err := LoadFromString("[markata-go]\ntitle = \"Site\"\n\n"+sample, FormatTOML)
		if err != nil {
			t.Fatal(err)
		}
		if reflect.DeepEqual(cfg.ContentTemplates, base.ContentTemplates) {
			t.Errorf("top-level [%s] did not change the loaded config", key)
		}
	}
}
