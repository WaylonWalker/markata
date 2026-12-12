//go:build unix

package plugins

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func labSourceCachePlatformSupported() bool { return true }

func labSourceCacheOwned(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int64(stat.Uid) == int64(os.Geteuid()) && info.Mode().Perm()&0o022 == 0
}

func labSourceCacheAncestors(directory string) bool {
	return labSourceCacheAncestorsWithLstat(directory, os.Lstat)
}

func labSourceCacheAncestorsWithLstat(directory string, lstat func(string) (os.FileInfo, error)) bool {
	current, err := filepath.Abs(directory)
	if err != nil {
		return false
	}
	paths := []string{current}
	checked := make(map[string]bool)
	for len(paths) > 0 {
		current = paths[len(paths)-1]
		paths = paths[:len(paths)-1]
		for !checked[current] {
			checked[current] = true
			info, err := lstat(current)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return false
			}
			if err == nil {
				if info.Mode()&os.ModeSymlink != 0 {
					targets, ok := trustedLabCacheSymlinkTargets(current, info, lstat)
					if !ok {
						return false
					}
					paths = append(paths, targets...)
				} else if !trustedLabCacheAncestor(info) {
					return false
				}
			}
			current = filepath.Dir(current)
		}
	}
	return true
}

func trustedLabCacheSymlinkTargets(link string, info os.FileInfo, lstat func(string) (os.FileInfo, error)) ([]string, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != 0 {
		return nil, false
	}
	parent := filepath.Dir(link)
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return nil, false
	}
	parentInfo, err := lstat(resolvedParent)
	if err != nil || !trustedLabCacheAncestor(parentInfo) {
		return nil, false
	}
	target, err := os.Readlink(link)
	if err != nil {
		return nil, false
	}
	for _, part := range strings.Split(target, string(filepath.Separator)) {
		if part == ".." {
			return nil, false
		}
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(parent, target)
	}
	resolved, err := filepath.EvalSymlinks(link)
	if err != nil {
		return nil, false
	}
	return []string{resolvedParent, target, resolved}, true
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
