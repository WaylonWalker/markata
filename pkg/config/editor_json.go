package config

import (
	"errors"
	"fmt"
)

func getValueByPath(doc any, path []KeySegment) (any, error) {
	current := doc
	for _, segment := range path {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("path not found")
		}
		value, exists := m[segment.Key]
		if !exists {
			return nil, fmt.Errorf("path not found")
		}
		current = value
		if segment.Index != nil {
			arr, ok := current.([]any)
			if !ok {
				return nil, fmt.Errorf("expected array at %s", segment.Key)
			}
			if *segment.Index < 0 || *segment.Index >= len(arr) {
				return nil, fmt.Errorf("index out of range")
			}
			current = arr[*segment.Index]
		}
	}
	return current, nil
}

// setValueByPath sets value at path in doc, creating missing tables. It
// never replaces existing data of another kind: a scalar or list where the
// path needs a table, or a non-list where the path has an index, is an error.
// An index may address an existing entry or append one at len(list). Lists
// of tables must be []any (see normalizeValue).
func setValueByPath(doc any, path []KeySegment, value any) (any, error) {
	if len(path) == 0 {
		return value, nil
	}
	root, ok := doc.(map[string]any)
	if !ok {
		if doc != nil {
			return nil, errors.New("config document is not a table")
		}
		root = map[string]any{}
	}
	current := root
	for i, segment := range path {
		last := i == len(path)-1
		existing, exists := current[segment.Key]
		if segment.Index != nil {
			items, isList := existing.([]any)
			if exists && !isList {
				return nil, fmt.Errorf("%s is not a list", segment.Key)
			}
			index := *segment.Index
			if index < 0 || index > len(items) {
				return nil, fmt.Errorf("index %d is out of range for %s (%d entries)", index, segment.Key, len(items))
			}
			if index == len(items) {
				var entry any = map[string]any{}
				if last {
					entry = value
				}
				items = append(items, entry)
			}
			current[segment.Key] = items
			if last {
				items[index] = value
				return root, nil
			}
			child, isTable := items[index].(map[string]any)
			if !isTable {
				return nil, fmt.Errorf("%s[%d] is not a table", segment.Key, index)
			}
			current = child
			continue
		}
		if last {
			current[segment.Key] = value
			return root, nil
		}
		if !exists {
			child := map[string]any{}
			current[segment.Key] = child
			current = child
			continue
		}
		child, isTable := existing.(map[string]any)
		if !isTable {
			return nil, fmt.Errorf("%s is not a table", segment.Key)
		}
		current = child
	}
	return root, nil
}
