//go:build unix

package plugins

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

func labSourceCachePlatformSupported() bool { return true }

func labSourceCacheOwned(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int64(stat.Uid) == int64(os.Geteuid()) && info.Mode().Perm()&0o022 == 0
}

func labSourceCacheAncestors(directory string) bool {
	current, err := filepath.Abs(directory)
	if err != nil {
		return false
	}
	for {
		info, err := os.Lstat(current)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return false
		}
		if err == nil && !trustedLabCacheAncestor(info) {
			return false
		}
		parent := filepath.Dir(current)
		if parent == current {
			return true
		}
		current = parent
	}
}

func trustedLabCacheAncestor(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	if stat.Uid != 0 && int64(stat.Uid) != int64(os.Geteuid()) {
		return false
	}
	return info.Mode().Perm()&0o022 == 0 || info.Mode()&os.ModeSticky != 0
}
