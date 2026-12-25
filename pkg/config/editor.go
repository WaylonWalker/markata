package config

import (
	"bytes"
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

// getValueAt returns the value at an exact key path in config data. It reads
// the decoded document, so comments and layout never affect the result.
func getValueAt(data []byte, format Format, segments []KeySegment) (any, error) {
	doc, err := decodeConfigDoc(data, format)
	if err != nil {
		return nil, fmt.Errorf("parse config file: %w", err)
	}
	var current any = doc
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

// ErrSetNeedsReformat means a value could only be set by re-encoding the
// whole file, which would drop its comments, and SetOptions.AllowReformat
// was false.
var ErrSetNeedsReformat = errors.New("setting this value would rewrite the file and drop its comments")

// SetOptions controls SetValueInFileWithResult.
type SetOptions struct {
	// AllowReformat lets the editor re-encode the whole file when no
	// in-place edit applies. Re-encoding drops comments and key order.
	AllowReformat bool
}

// SetResult describes how a config file was changed.
type SetResult struct {
	// TopLevel is true when a top-level key was updated in place because the
	// file has no markata-go table. Builds ignore top-level keys.
	TopLevel bool
	// StrayTopLevel is true when the value was written under markata-go and
	// the same key also exists at the top level, where builds ignore it.
	StrayTopLevel bool
	// Reformatted is true when the file was re-encoded, dropping comments
	// and key order.
	Reformatted bool
}

// SetValueInFile updates a config file in place with the provided key
// path/value, re-encoding the file when no in-place edit applies. See
// SetValueInFileWithResult.
func SetValueInFile(path, key string, value any) error {
	_, err := setValueInFile(path, key, value, true, SetOptions{AllowReformat: true})
	return err
}

// SetValueInFileWithResult updates one key of a config file.
//
// The key is written under the markata-go namespace. Only when the file has
// no markata-go table and already sets the key at the top level is that
// top-level value updated in place (result.TopLevel). When the file has a
// markata-go table and a stray top-level copy of the key, the value goes
// into the table and result.StrayTopLevel is set.
//
// The edit never deletes or changes the kind of existing data: a path through
// a scalar, a list without an index, an out-of-range index, or a scalar over
// a table is an error, and nothing is written. Edits are tried in order: the
// comment-preserving bake editor (TOML and YAML scalars and string lists), a
// tree-sitter byte-range edit (CGO builds), then re-encoding the file when
// opts.AllowReformat is set or the file has no comments. Each candidate must
// re-parse to the original document with only this value changed.
func SetValueInFileWithResult(path, key string, value any, opts SetOptions) (SetResult, error) {
	return setValueInFile(path, key, value, true, opts)
}

// SetValueInFileDirect updates a config file without adding the legacy
// markata-go namespace to the key path.
func SetValueInFileDirect(path, key string, value any) error {
	_, err := setValueInFile(path, key, value, false, SetOptions{AllowReformat: true})
	return err
}

func setValueInFile(path, key string, value any, normalize bool, opts SetOptions) (SetResult, error) {
	var result SetResult
	segments, err := ParseKeyPath(key)
	if err != nil {
		return result, err
	}
	format := detectConfigFormat(path)

	info, err := os.Stat(path)
	if err != nil {
		return result, fmt.Errorf("stat config file: %w", err)
	}
	mode := info.Mode().Perm()

	data, err := os.ReadFile(path)
	if err != nil {
		return result, fmt.Errorf("read config file: %w", err)
	}
	doc, err := decodeConfigDoc(data, format)
	if err != nil {
		return result, fmt.Errorf("parse config file: %w", err)
	}

	if normalize && !isNamespacedPath(segments) {
		_, hasNamespace := doc["markata-go"]
		_, topErr := getValueByPath(doc, segments)
		topExists := topErr == nil
		switch {
		case hasNamespace:
			segments = normalizeConfigPath(segments)
			result.StrayTopLevel = topExists
		case topExists:
			result.TopLevel = true
		default:
			segments = normalizeConfigPath(segments)
		}
	}

	if err := checkSetPath(doc, segments, value); err != nil {
		return result, err
	}

	for _, candidate := range setCandidates(path, data, format, segments, value) {
		if candidate == nil || !verifySet(data, candidate, format, segments, value) {
			continue
		}
		return result, writeConfigEdit(path, candidate, mode)
	}

	if hasConfigComments(data, format) && !opts.AllowReformat {
		return result, fmt.Errorf("cannot set %s in %s without rewriting the file: %w", displayKeyPath(segments), path, ErrSetNeedsReformat)
	}
	updated, err := reencodeConfig(data, format, segments, value)
	if err != nil {
		return result, err
	}
	if !verifySet(data, updated, format, segments, value) {
		return result, fmt.Errorf("cannot set %s in %s: the edited file did not keep the other settings unchanged, so nothing was written", displayKeyPath(segments), path)
	}
	result.Reformatted = !bytes.Equal(data, updated)
	return result, writeConfigEdit(path, updated, mode)
}

// setCandidates returns the in-place edits to try, best first. Entries may be
// nil when an editor does not apply.
func setCandidates(path string, data []byte, format Format, segments []KeySegment, value any) [][]byte {
	var candidates [][]byte
	if setting, ok := bakeSettingFor(segments, value); ok && format != FormatJSON {
		if plan, err := PlanBake(path, []BakeSetting{setting}); err == nil {
			candidates = append(candidates, plan.After)
		}
	}
	switch format {
	case FormatTOML:
		if updated, ok := editTomlInPlace(data, segments, value); ok {
			candidates = append(candidates, updated)
		}
	case FormatYAML:
		if updated, ok := editYamlInPlace(data, segments, value); ok {
			candidates = append(candidates, updated)
		}
	}
	return candidates
}

func writeConfigEdit(path string, data []byte, mode os.FileMode) error {
	if err := WriteFileAtomic(path, data, mode); err != nil {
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
