//go:build !cgo

package config

import (
	"github.com/BurntSushi/toml"
)

func getTomlValue(data []byte, path []KeySegment) (any, error) {
	var doc map[string]any
	if err := toml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc == nil {
		doc = map[string]any{}
	}
	return getValueByPath(normalizeValue(doc), path)
}

// setTomlValue re-encodes the document with the value set. Namespaced keys
// with scalar values are written by BakeSettings first, which keeps comments.
func setTomlValue(data []byte, path []KeySegment, value any) ([]byte, error) {
	return reencodeTomlValue(data, path, value)
}
