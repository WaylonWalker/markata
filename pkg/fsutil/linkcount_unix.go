//go:build unix

package fsutil

import (
	"os"
	"syscall"
)

// LinkCount returns the number of hard links to the file described by info.
// ok is false when the platform does not report link counts.
func LinkCount(info os.FileInfo) (count uint64, ok bool) {
	stat, isStat := info.Sys().(*syscall.Stat_t)
	if !isStat || stat == nil {
		return 0, false
	}
	return uint64(stat.Nlink), true //nolint:unconvert // Nlink width differs by platform.
}
