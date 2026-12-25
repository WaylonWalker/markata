//go:build !cgo

package config

// editTomlInPlace needs tree-sitter, which CGO-disabled builds lack; the
// caller falls back to the bake editor or re-encoding.
func editTomlInPlace([]byte, []KeySegment, any) ([]byte, bool) {
	return nil, false
}
