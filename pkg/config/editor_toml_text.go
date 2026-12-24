package config

import (
	"strings"

	"github.com/BurntSushi/toml"
)

// reencodeTomlValue sets the value in the decoded document and encodes the
// whole document again. It loses comments and key order, so it is the last
// resort when no byte-range edit applies.
func reencodeTomlValue(data []byte, path []KeySegment, value any) ([]byte, error) {
	var doc map[string]any
	if err := toml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc == nil {
		doc = map[string]any{}
	}
	updated, err := setValueByPath(normalizeValue(doc), path, value)
	if err != nil {
		return nil, err
	}

	var buf strings.Builder
	if err := toml.NewEncoder(&buf).Encode(updated); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}
