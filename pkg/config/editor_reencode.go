package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

// decodeConfigDoc parses a config file into a normalized generic map (nested
// maps are map[string]any, lists are []any). An empty file is an empty map.
func decodeConfigDoc(data []byte, format Format) (map[string]any, error) {
	var raw map[string]any
	if len(bytes.TrimSpace(data)) > 0 {
		var err error
		switch format {
		case FormatTOML:
			err = toml.Unmarshal(data, &raw)
		case FormatYAML:
			err = yaml.Unmarshal(data, &raw)
		case FormatJSON:
			err = json.Unmarshal(data, &raw)
		default:
			err = fmt.Errorf("unsupported config format: %s", format)
		}
		if err != nil {
			return nil, err
		}
	}
	doc, ok := normalizeValue(raw).(map[string]any)
	if !ok || doc == nil {
		doc = map[string]any{}
	}
	return doc, nil
}

// reencodeConfig sets the value in the decoded document and encodes the whole
// document again. It loses comments and key order, so it is the last resort
// when no in-place edit applies.
func reencodeConfig(data []byte, format Format, path []KeySegment, value any) ([]byte, error) {
	doc, err := decodeConfigDoc(data, format)
	if err != nil {
		return nil, err
	}
	updated, err := setValueByPath(doc, path, normalizeValue(value))
	if err != nil {
		return nil, err
	}
	switch format {
	case FormatTOML:
		var buf strings.Builder
		if err := toml.NewEncoder(&buf).Encode(updated); err != nil {
			return nil, err
		}
		return []byte(buf.String()), nil
	case FormatYAML:
		return yaml.Marshal(updated)
	case FormatJSON:
		out, err := json.MarshalIndent(updated, "", "  ")
		if err != nil {
			return nil, err
		}
		return append(out, '\n'), nil
	default:
		return nil, fmt.Errorf("unsupported config format: %s", format)
	}
}

// hasConfigComments reports whether re-encoding data could drop comments.
// It errs on the side of yes: any "#" in a TOML or YAML file counts.
func hasConfigComments(data []byte, format Format) bool {
	return format != FormatJSON && bytes.ContainsRune(data, '#')
}

// verifySet reports whether updated parses and equals the document in
// original with only the value at path changed.
func verifySet(original, updated []byte, format Format, path []KeySegment, value any) bool {
	before, err := decodeConfigDoc(original, format)
	if err != nil {
		return false
	}
	after, err := decodeConfigDoc(updated, format)
	if err != nil {
		return false
	}
	expected, err := setValueByPath(before, path, normalizeValue(value))
	if err != nil {
		return false
	}
	// JSON has one number type; TOML and YAML keep integers and floats apart.
	return configValuesEqual(expected, after, format != FormatJSON)
}

// configValuesEqual compares two normalized config values. Numbers compare by
// value; when strictNumbers is set an integer never equals a float.
func configValuesEqual(a, b any, strictNumbers bool) bool {
	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for key, item := range av {
			other, exists := bv[key]
			if !exists || !configValuesEqual(item, other, strictNumbers) {
				return false
			}
		}
		return true
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !configValuesEqual(av[i], bv[i], strictNumbers) {
				return false
			}
		}
		return true
	}
	aNum, aInt, aIsNum := configNumber(a)
	bNum, bInt, bIsNum := configNumber(b)
	if aIsNum || bIsNum {
		if !aIsNum || !bIsNum || aNum != bNum {
			return false
		}
		return !strictNumbers || aInt == bInt
	}
	return reflect.DeepEqual(a, b)
}

// configNumber returns value as a float64 and whether it is an integer type.
func configNumber(value any) (number float64, isInt, ok bool) {
	switch v := value.(type) {
	case int:
		return float64(v), true, true
	case int64:
		return float64(v), true, true
	case uint64:
		return float64(v), true, true
	case float64:
		return v, false, true
	default:
		return 0, false, false
	}
}

// checkSetPath reports a clear error, before anything is written, when
// setting value at path would delete or change the type of existing data:
// a path through a scalar or through a list without an index, an index that
// is out of range, or a scalar replacing a table or a list of tables.
func checkSetPath(doc map[string]any, path []KeySegment, value any) error {
	var current any = doc
	for i, segment := range path {
		table, ok := current.(map[string]any)
		if !ok {
			return nil
		}
		name := displayKeyPath(path[:i+1])
		next, exists := table[segment.Key]
		last := i == len(path)-1
		if segment.Index != nil {
			items, isList := next.([]any)
			switch {
			case !exists:
				return fmt.Errorf("%s is not set, so %s does not exist; add the first entry to the config file by hand", segment.Key, name)
			case !isList:
				return fmt.Errorf("%s is a %s, not a list; remove the [%d] index", segment.Key, configKindName(next), *segment.Index)
			case *segment.Index < 0 || *segment.Index >= len(items):
				return fmt.Errorf("%s has %d entries, so [%d] is out of range; use an index from 0 to %d, or add the entry to the config file by hand", segment.Key, len(items), *segment.Index, len(items)-1)
			}
			next = items[*segment.Index]
		} else if !exists {
			return nil
		}
		if last {
			return checkSetLeaf(name, next, value)
		}
		if items, isList := next.([]any); isList && segment.Index == nil {
			rest := displayKeyPath(path[i+1:])
			if len(items) > 0 && isTableList(items) {
				return fmt.Errorf("%s is a list of tables (%d entries); choose one entry, for example %s[0].%s", name, len(items), name, rest)
			}
			return fmt.Errorf("%s is a list, not a table, so %s cannot be set", name, displayKeyPath(path))
		}
		if _, isTable := next.(map[string]any); !isTable {
			return fmt.Errorf("%s is a %s, not a table, so %s cannot be set; set %s itself instead", name, configKindName(next), displayKeyPath(path), name)
		}
		current = next
	}
	return nil
}

// checkSetLeaf refuses to replace a table or a list of tables with a value
// of another kind, which would delete every key in it.
func checkSetLeaf(name string, existing, value any) error {
	value = normalizeValue(value)
	if _, isTable := existing.(map[string]any); isTable {
		if _, valueIsTable := value.(map[string]any); !valueIsTable {
			return fmt.Errorf("%s is a table; set one of its keys instead, for example %s.<key>", name, name)
		}
	}
	if items, isList := existing.([]any); isList && len(items) > 0 && isTableList(items) {
		if values, valueIsList := value.([]any); !valueIsList || !isTableList(values) {
			return fmt.Errorf("%s is a list of tables; set a key of one entry instead, for example %s[0].<key>", name, name)
		}
	}
	return nil
}

func isTableList(items []any) bool {
	for _, item := range items {
		if _, isTable := item.(map[string]any); !isTable {
			return false
		}
	}
	return true
}

func configKindName(value any) string {
	switch value.(type) {
	case string:
		return "string"
	case bool:
		return "boolean"
	case int, int64, uint64, float64:
		return "number"
	case []any:
		return "list"
	case map[string]any:
		return "table"
	default:
		return fmt.Sprintf("%T", value)
	}
}

// displayKeyPath formats a key path the way users type it, without the
// markata-go namespace.
func displayKeyPath(path []KeySegment) string {
	if isNamespacedPath(path) && len(path) > 1 {
		path = path[1:]
	}
	var b strings.Builder
	for i, segment := range path {
		if i > 0 {
			b.WriteByte('.')
		}
		b.WriteString(segment.Key)
		if segment.Index != nil {
			fmt.Fprintf(&b, "[%d]", *segment.Index)
		}
	}
	return b.String()
}
