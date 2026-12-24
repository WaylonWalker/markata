package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrKeyNotFound means a valid key path is absent from the config file.
var ErrKeyNotFound = errors.New("config key not found")

// GetValueFromFile reads a config file and returns the value for a key path.
// A key is looked up under the markata-go namespace first; see
// LookupValueInFile for files that keep settings at the top level.
func GetValueFromFile(path, key string) (any, error) {
	value, _, err := LookupValueInFile(path, key)
	return value, err
}

// LookupValueInFile reads a config file and returns the value for a key path.
// The key is read from the markata-go namespace ([markata-go] in TOML). When
// it is absent there but present at the top level of the file, the top-level
// value is returned and topLevel is true. Builds read only the namespace, so
// callers should tell the user that a top-level value has no effect.
func LookupValueInFile(path, key string) (value any, topLevel bool, err error) {
	segments, err := ParseKeyPath(key)
	if err != nil {
		return nil, false, err
	}

	format := detectConfigFormat(path)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("read config file: %w", err)
	}

	value, err = getValueAt(data, format, normalizeConfigPath(segments))
	if !errors.Is(err, ErrKeyNotFound) || isNamespacedPath(segments) {
		return value, false, err
	}
	topValue, topErr := getValueAt(data, format, segments)
	if topErr != nil {
		return nil, false, err
	}
	return topValue, true, nil
}

// getValueAt returns the value at an exact key path in config data.
func getValueAt(data []byte, format Format, segments []KeySegment) (any, error) {
	var value any
	var err error
	switch format {
	case FormatTOML:
		value, err = getTomlValue(data, segments)
	case FormatYAML:
		value, err = getYamlValue(data, segments)
	case FormatJSON:
		value, err = getJSONValue(data, segments)
	default:
		return nil, fmt.Errorf("unsupported config format: %s", format)
	}
	if err == nil {
		return value, nil
	}
	if !strings.Contains(err.Error(), "not found") {
		return nil, err
	}
	// Syntax-tree lookups can miss keys inside a table. Confirm absence against
	// the parsed document before reporting a missing key.
	raw, err := loadRawConfigData(data, format)
	if err != nil {
		return nil, fmt.Errorf("parse config file: %w", err)
	}
	var current any = raw
	for _, segment := range segments {
		values, ok := current.(map[string]any)
		if !ok {
			return nil, ErrKeyNotFound
		}
		current, ok = values[segment.Key]
		if !ok {
			return nil, ErrKeyNotFound
		}
		if segment.Index != nil {
			items, ok := current.([]any)
			if !ok || *segment.Index < 0 || *segment.Index >= len(items) {
				return nil, ErrKeyNotFound
			}
			current = items[*segment.Index]
		}
	}
	return current, nil
}

// SetValueInFile updates a config file in place with the provided key path/value.
// The key is written under the markata-go namespace, except when it is absent
// there and already set at the top level of the file: that top-level value is
// updated in place instead of adding a second copy (see LookupValueInFile).
func SetValueInFile(path, key string, value any) error {
	return setValueInFile(path, key, value, true)
}

// SetValueInFileDirect updates a config file without adding the legacy
// markata-go namespace to the key path.
func SetValueInFileDirect(path, key string, value any) error {
	return setValueInFile(path, key, value, false)
}

func setValueInFile(path, key string, value any, normalize bool) error {
	segments, err := ParseKeyPath(key)
	if err != nil {
		return err
	}
	format := detectConfigFormat(path)

	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat config file: %w", err)
	}
	mode := info.Mode().Perm()

	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config file: %w", err)
	}

	if normalize && !isNamespacedPath(segments) {
		namespaced := normalizeConfigPath(segments)
		_, nsErr := getValueAt(data, format, namespaced)
		_, topErr := getValueAt(data, format, segments)
		if !errors.Is(nsErr, ErrKeyNotFound) || topErr != nil {
			segments = namespaced
		}
	}

	// Namespaced TOML scalar and string-list settings go through the bake
	// editor, which keeps comments, blank lines and key order and verifies
	// the result in every build (CGO or not).
	if setting, ok := bakeSettingFor(segments, value); ok && format == FormatTOML {
		if plan, planErr := PlanBake(path, []BakeSetting{setting}); planErr == nil {
			return plan.Write()
		}
	}

	var updated []byte
	switch format {
	case FormatTOML:
		updated, err = setTomlValue(data, segments, value)
	case FormatYAML:
		updated, err = setYamlValue(data, segments, value)
	case FormatJSON:
		updated, err = setJSONValue(data, segments, value)
	default:
		return fmt.Errorf("unsupported config format: %s", format)
	}
	if err != nil {
		return err
	}

	if err := os.WriteFile(path, updated, mode); err != nil {
		return fmt.Errorf("write config file: %w", err)
	}
	return nil
}

type Edit struct {
	Start   int
	End     int
	NewText string
}

func applyEdit(source []byte, edit Edit) []byte {
	if edit.Start < 0 {
		edit.Start = 0
	}
	if edit.End < edit.Start {
		edit.End = edit.Start
	}
	updated := make([]byte, 0, len(source)+(len(edit.NewText)))
	updated = append(updated, source[:edit.Start]...)
	updated = append(updated, []byte(edit.NewText)...)
	updated = append(updated, source[edit.End:]...)
	return updated
}

func detectConfigFormat(path string) Format {
	switch filepath.Ext(path) {
	case ".toml":
		return FormatTOML
	case ".yaml", ".yml":
		return FormatYAML
	case ".json":
		return FormatJSON
	default:
		return FormatTOML
	}
}

func jsonValueString(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%v", value)
	}
	return string(data)
}

// bakeSettingFor converts a markata-go.* key path and value into a
// BakeSetting. ok is false for paths with array indexes or values that the
// bake editor cannot write.
func bakeSettingFor(segments []KeySegment, value any) (BakeSetting, bool) {
	if len(segments) < 2 || !isNamespacedPath(segments) {
		return BakeSetting{}, false
	}
	keys := make([]string, 0, len(segments)-1)
	for _, segment := range segments[1:] {
		if segment.Index != nil {
			return BakeSetting{}, false
		}
		keys = append(keys, segment.Key)
	}
	if items, isList := value.([]any); isList {
		strs := make([]string, 0, len(items))
		for _, item := range items {
			str, isString := item.(string)
			if !isString {
				return BakeSetting{}, false
			}
			strs = append(strs, str)
		}
		value = strs
	}
	if checkBakeValue(value) != nil || IsBakeRemove(value) {
		return BakeSetting{}, false
	}
	return BakeSetting{Path: keys, Value: value}, true
}

// isNamespacedPath reports whether a key path already starts with markata-go.
func isNamespacedPath(path []KeySegment) bool {
	return len(path) > 0 && strings.EqualFold(path[0].Key, "markata-go")
}

func normalizeConfigPath(path []KeySegment) []KeySegment {
	if len(path) == 0 || isNamespacedPath(path) {
		return path
	}
	return append([]KeySegment{{Key: "markata-go"}}, path...)
}
