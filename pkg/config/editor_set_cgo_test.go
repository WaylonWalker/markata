//go:build cgo

package config

import (
	"strings"
	"testing"
)

// CGO builds edit values the bake editor cannot write in place, so comments
// elsewhere in the file survive.
func TestSetValueInFile_CGOEditsInPlace(t *testing.T) {
	path := writeEditorTestConfig(t, commentedTOML)
	result, err := SetValueInFileWithResult(path, "nums", []any{int64(1), int64(2)}, SetOptions{})
	if err != nil || result.Reformatted {
		t.Fatalf("set nums = %+v, %v; want an in-place edit", result, err)
	}
	result, err = SetValueInFileWithResult(path, "feeds[1].title", "Notes", SetOptions{})
	if err != nil || result.Reformatted {
		t.Fatalf("set feeds[1].title = %+v, %v; want an in-place edit", result, err)
	}
	got := readEditorTestConfig(t, path)
	for _, want := range []string{`title = "My Site" # site name`, "nums = [1, 2] # nc", `slug = "notes"` + "\ntitle = \"Notes\""} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q after in-place edits:\n%s", want, got)
		}
	}
}

func TestEditTomlInPlace_FloatsStayFloats(t *testing.T) {
	data := []byte("[markata-go]\nratios = [1.0] # keep\n")
	path := normalizeConfigPath([]KeySegment{{Key: "ratios"}})
	updated, ok := editTomlInPlace(data, path, []any{0.1234567, 0.0000001, 2.0})
	if !ok {
		t.Fatal("editTomlInPlace found no edit")
	}
	if want := "ratios = [0.1234567, 0.0000001, 2.0] # keep"; !strings.Contains(string(updated), want) {
		t.Fatalf("got:\n%s\nwant line %q", updated, want)
	}
}
