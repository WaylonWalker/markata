package config

import (
	"errors"
	"strings"
	"testing"
)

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
	RegisterSectionNameSource(func() []string { return []string{"icons"} })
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
