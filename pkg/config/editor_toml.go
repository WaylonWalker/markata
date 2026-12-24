//go:build cgo

package config

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
	sitter "github.com/smacker/go-tree-sitter"
	tstoml "github.com/smacker/go-tree-sitter/toml"
)

func getTomlValue(data []byte, path []KeySegment) (any, error) {
	valueNode, err := findTomlValueNode(data, path)
	if err != nil {
		return nil, err
	}
	valueText := strings.TrimSpace(nodeText(data, valueNode))
	return decodeTomlValue(valueText)
}

// setTomlValue edits one key with a tree-sitter byte-range edit and
// re-encodes the document when that edit does not produce exactly the
// requested change (for example a key inside a table, which the byte-range
// lookup does not find).
func setTomlValue(data []byte, path []KeySegment, value any) ([]byte, error) {
	valueText, err := encodeTomlValue(value)
	if err != nil {
		return nil, err
	}
	if updated, ok := setTomlValueTreeSitter(data, path, valueText); ok && tomlEditMatches(data, updated, path, valueText) {
		return updated, nil
	}
	return reencodeTomlValue(data, path, value)
}

func setTomlValueTreeSitter(data []byte, path []KeySegment, valueText string) ([]byte, bool) {
	if valueNode, err := findTomlValueNode(data, path); err == nil {
		ed := Edit{Start: int(valueNode.StartByte()), End: int(valueNode.EndByte()), NewText: valueText}
		return applyEdit(data, ed), true
	}

	if len(path) == 0 {
		return nil, false
	}
	insertPos, tablePath, found := findTomlInsertPosition(data, path[:len(path)-1])
	keyName := path[len(path)-1].Key
	insertText := buildTomlInsertText(tablePath, keyName, valueText, found)
	switch {
	case insertPos == 0:
		insertText = strings.TrimLeft(insertText, "\n") + "\n"
	case insertPos == len(data) && strings.HasSuffix(string(data), "\n"):
		insertText = strings.TrimPrefix(insertText, "\n") + "\n"
	}
	return applyEdit(data, Edit{Start: insertPos, End: insertPos, NewText: insertText}), true
}

// tomlSections parses data and returns the root pairs followed by each
// table's header path and pairs. Tree-sitter nests a table's pairs inside the
// table node, so they are read from there rather than from the document root.
func tomlSections(data []byte) ([]tomlSection, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(tstoml.GetLanguage())
	tree, err := parser.ParseCtx(context.Background(), nil, data)
	if err != nil {
		return nil, err
	}
	root := tree.RootNode()

	sections := []tomlSection{{headerEnd: 0}}
	arrayIndices := make(map[string]int)
	for i := 0; i < int(root.NamedChildCount()); i++ {
		node := root.NamedChild(i)
		if !isTomlTableNode(node) {
			if node.Type() == "pair" {
				sections[0].pairs = append(sections[0].pairs, node)
			}
			continue
		}
		section := tomlSection{path: parseTomlTablePath(data, node, arrayIndices), headerEnd: int(node.StartByte())}
		for j := 0; j < int(node.NamedChildCount()); j++ {
			child := node.NamedChild(j)
			switch {
			case child.Type() == "pair":
				section.pairs = append(section.pairs, child)
			case isTomlKeyNode(child):
				section.headerEnd = tomlLineEnd(data, int(child.EndByte()))
			}
		}
		sections = append(sections, section)
	}
	return sections, nil
}

// tomlSection is the root table or one [table] / [[array]] element.
type tomlSection struct {
	path      []KeySegment
	headerEnd int
	pairs     []*sitter.Node
}

func findTomlValueNode(data []byte, path []KeySegment) (*sitter.Node, error) {
	sections, err := tomlSections(data)
	if err != nil {
		return nil, err
	}
	for _, section := range sections {
		for _, pair := range section.pairs {
			keyNode := pair.NamedChild(0)
			valueNode := pair.NamedChild(int(pair.NamedChildCount()) - 1)
			if keyNode == nil || valueNode == nil || pair.NamedChildCount() < 2 {
				continue
			}
			segments := parseTomlKeyText(nodeText(data, keyNode))
			fullPath := append(append([]KeySegment{}, section.path...), segments...)
			if keySegmentsEqual(fullPath, path) {
				return valueNode, nil
			}
		}
	}

	return nil, fmt.Errorf("key not found")
}

// findTomlInsertPosition returns the byte offset after the last pair of the
// table at tablePath (or after its header when it has no pairs) and whether
// the table exists. A missing table is appended at the end of the document.
func findTomlInsertPosition(data []byte, tablePath []KeySegment) (int, []KeySegment, bool) {
	sections, err := tomlSections(data)
	if err != nil {
		return len(data), tablePath, len(tablePath) == 0
	}
	for _, section := range sections {
		if !keySegmentsEqual(section.path, tablePath) {
			continue
		}
		if len(section.pairs) > 0 {
			return int(section.pairs[len(section.pairs)-1].EndByte()), tablePath, true
		}
		return section.headerEnd, tablePath, true
	}
	return len(data), tablePath, false
}

func buildTomlInsertText(tablePath []KeySegment, keyName, valueText string, tableFound bool) string {
	keyLine := fmt.Sprintf("%s = %s", keyName, valueText)
	if len(tablePath) == 0 {
		return "\n" + keyLine
	}
	if tableFound {
		return "\n" + keyLine
	}
	return fmt.Sprintf("\n\n[%s]\n%s", tomlTablePathString(tablePath), keyLine)
}

func parseTomlTablePath(data []byte, node *sitter.Node, arrayIndices map[string]int) []KeySegment {
	var segments []KeySegment
	for i := 0; i < int(node.NamedChildCount()); i++ {
		if child := node.NamedChild(i); isTomlKeyNode(child) {
			segments = parseTomlKeyText(nodeText(data, child))
			break
		}
	}
	if node.Type() == "table_array_element" && len(segments) > 0 {
		key := tomlTablePathString(segments)
		idx := arrayIndices[key]
		arrayIndices[key] = idx + 1
		segments[len(segments)-1].Index = &idx
	}
	return segments
}

func isTomlKeyNode(node *sitter.Node) bool {
	return strings.HasSuffix(node.Type(), "key")
}

// tomlLineEnd returns the offset just before the newline that ends the line
// containing offset, or len(data) on the last line.
func tomlLineEnd(data []byte, offset int) int {
	if i := strings.IndexByte(string(data[offset:]), '\n'); i >= 0 {
		return offset + i
	}
	return len(data)
}

func isTomlTableNode(node *sitter.Node) bool {
	return strings.Contains(node.Type(), "table")
}

func nodeText(data []byte, node *sitter.Node) string {
	if node == nil {
		return ""
	}
	return string(data[node.StartByte():node.EndByte()])
}

// tomlEditMatches reports whether edited decodes to original with only the
// value at path set to valueText.
func tomlEditMatches(original, edited []byte, path []KeySegment, valueText string) bool {
	var before, after map[string]any
	if err := toml.Unmarshal(original, &before); err != nil {
		return false
	}
	if err := toml.Unmarshal(edited, &after); err != nil {
		return false
	}
	want, err := decodeTomlValue(valueText)
	if err != nil {
		return false
	}
	if before == nil {
		before = map[string]any{}
	}
	expected, err := setValueByPath(normalizeValue(before), path, normalizeValue(want))
	if err != nil {
		return false
	}
	return reflect.DeepEqual(expected, normalizeValue(after))
}

func tomlTablePathString(path []KeySegment) string {
	parts := make([]string, 0, len(path))
	for _, seg := range path {
		parts = append(parts, seg.Key)
	}
	return strings.Join(parts, ".")
}

func parseTomlKeyText(text string) []KeySegment {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	parts := strings.Split(text, ".")
	segments := make([]KeySegment, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		part = strings.Trim(part, `"'`)
		if part == "" {
			continue
		}
		segments = append(segments, KeySegment{Key: part})
	}
	return segments
}

func decodeTomlValue(valueText string) (any, error) {
	var wrapper map[string]any
	_, err := toml.Decode("value = "+valueText, &wrapper)
	if err != nil {
		return nil, err
	}
	return wrapper["value"], nil
}

func encodeTomlValue(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return fmt.Sprintf("%q", v), nil
	case bool:
		if v {
			return BoolTrue, nil
		}
		return BoolFalse, nil
	case int:
		return fmt.Sprintf("%d", v), nil
	case int64:
		return fmt.Sprintf("%d", v), nil
	case float64:
		return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%f", v), "0"), "."), nil
	case []string:
		items := make([]string, 0, len(v))
		for _, item := range v {
			items = append(items, fmt.Sprintf("%q", item))
		}
		return "[" + strings.Join(items, ", ") + "]", nil
	case []any:
		items := make([]string, 0, len(v))
		for _, item := range v {
			text, err := encodeTomlValue(item)
			if err != nil {
				return "", err
			}
			items = append(items, text)
		}
		return "[" + strings.Join(items, ", ") + "]", nil
	case map[string]any:
		parts := make([]string, 0, len(v))
		for key, item := range v {
			text, err := encodeTomlValue(item)
			if err != nil {
				return "", err
			}
			parts = append(parts, fmt.Sprintf("%s = %s", key, text))
		}
		return "{" + strings.Join(parts, ", ") + "}", nil
	default:
		return jsonValueString(value), nil
	}
}
