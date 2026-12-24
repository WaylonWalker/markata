//go:build !unix

package fsutil

import "os"

// LinkCount returns the number of hard links to the file described by info.
// ok is false when the platform does not report link counts, as here.
func LinkCount(os.FileInfo) (count uint64, ok bool) {
	return 0, false
}
