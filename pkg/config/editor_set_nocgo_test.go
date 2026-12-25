//go:build !cgo

package config

import (
	"errors"
	"testing"
)

// Without CGO there is no byte-range editor, so an edit the bake editor cannot
// make would rewrite the file; that is refused unless AllowReformat is set.
func TestSetValueInFile_NoCGORefusesToDropComments(t *testing.T) {
	path := writeEditorTestConfig(t, commentedTOML)
	_, err := SetValueInFileWithResult(path, "feeds[1].title", "Notes", SetOptions{})
	if !errors.Is(err, ErrSetNeedsReformat) {
		t.Fatalf("error = %v, want ErrSetNeedsReformat", err)
	}
	if got := readEditorTestConfig(t, path); got != commentedTOML {
		t.Fatalf("refused set changed the file:\n%s", got)
	}
	result, err := SetValueInFileWithResult(path, "feeds[1].title", "Notes", SetOptions{AllowReformat: true})
	if err != nil || !result.Reformatted {
		t.Fatalf("reformat set = %+v, %v", result, err)
	}
	if value, err := GetValueFromFile(path, "feeds[0].slug"); err != nil || value != "archive" {
		t.Fatalf("first feed after reformat = %v, %v", value, err)
	}
}
