//go:build cgo

package config

import (
	"strings"
	"testing"
)

func TestSetYamlValue_UpdatesNestedKey(t *testing.T) {
	input := []byte("markata-go:\n  theme:\n    palette: light\n")
	path, err := ParseKeyPath("theme.palette")
	if err != nil {
		t.Fatalf("ParseKeyPath error: %v", err)
	}
	path = normalizeConfigPath(path)
	updated, ok := editYamlInPlace(input, path, "dark")
	if !ok {
		t.Fatal("editYamlInPlace found no edit")
	}
	if !strings.Contains(string(updated), "palette: dark") {
		t.Fatalf("unexpected output: %s", string(updated))
	}
}
