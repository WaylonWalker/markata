//go:build unix

package plugins

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestKubernetesLabSource_RootOwnedSymlinkAncestor(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		rootOwned, writableContainer bool
		writableTarget               bool
		want                         bool
	}{
		{"root-owned system alias", true, false, false, true},
		{"non-root-owned alias", false, false, false, false},
		{"writable alias parent", true, true, false, false},
		{"writable resolved target", true, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			target := t.TempDir()
			alias := filepath.Join(root, "system-alias")
			if err := os.Symlink(target, alias); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			if tc.writableContainer {
				if err := os.Chmod(root, 0o777); err != nil {
					t.Fatal(err)
				}
			}
			if tc.writableTarget {
				if err := os.Chmod(target, 0o777); err != nil {
					t.Fatal(err)
				}
			}
			owners := map[string]uint32{alias: 1}
			if tc.rootOwned {
				owners[alias] = 0
			}
			lstat := testLabCacheLstatOwners(t, owners)
			if got := labSourceCacheAncestorsWithLstat(filepath.Join(alias, "new-cache"), lstat); got != tc.want {
				t.Fatalf("ancestor trust = %v, want %v", got, tc.want)
			}
		})
	}
}

func testLabCacheLstatOwners(t *testing.T, owners map[string]uint32) func(string) (os.FileInfo, error) {
	t.Helper()
	return func(path string) (os.FileInfo, error) {
		info, err := os.Lstat(path)
		uid, override := owners[path]
		if err != nil || !override {
			return info, err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			t.Fatal("missing Unix ownership metadata")
		}
		owned := labSourceOwnerTestInfo{FileInfo: info, stat: *stat}
		owned.stat.Uid = uid
		return owned, nil
	}
}

func TestKubernetesLabSource_SymlinkAncestorChains(t *testing.T) {
	for _, nested := range []bool{false, true} {
		name := "untrusted target alias"
		if nested {
			name = "root-owned containing-directory alias"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			target := t.TempDir()
			parent := root
			owners := make(map[string]uint32)
			secondary := filepath.Join(root, "secondary-alias")
			if err := os.Symlink(target, secondary); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			if nested {
				parent = secondary
				owners[secondary] = 0
				target = t.TempDir()
			} else {
				target = secondary
				owners[secondary] = 1
			}
			alias := filepath.Join(parent, "system-alias")
			if err := os.Symlink(target, alias); err != nil {
				t.Fatal(err)
			}
			owners[alias] = 0
			got := labSourceCacheAncestorsWithLstat(alias, testLabCacheLstatOwners(t, owners))
			if got != nested {
				t.Fatalf("symlink chain trust = %v, want %v", got, nested)
			}
		})
	}
}
