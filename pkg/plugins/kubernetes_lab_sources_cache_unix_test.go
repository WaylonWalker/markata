//go:build unix

package plugins

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestKubernetesLabSource_RejectsRootAliasTargetTraversal(t *testing.T) {
	for _, absolute := range []bool{false, true} {
		name := "relative"
		if absolute {
			name = "absolute"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writable := filepath.Join(root, "writable")
			trusted := filepath.Join(root, "trusted")
			if err := os.Mkdir(writable, 0o777); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(writable, 0o777); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(trusted, 0o700); err != nil {
				t.Fatal(err)
			}
			target := "writable/../trusted"
			if absolute {
				target = writable + "/../trusted"
			}
			alias := filepath.Join(root, "root-owned-alias")
			if err := os.Symlink(target, alias); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			wantResolved, err := filepath.EvalSymlinks(trusted)
			if err != nil {
				t.Fatal(err)
			}
			resolved, err := filepath.EvalSymlinks(alias)
			if err != nil || resolved != wantResolved {
				t.Fatalf("probe must resolve to trusted directory: resolved=%q err=%v", resolved, err)
			}
			lstat := testLabCacheLstatOwners(t, map[string]uint32{alias: 0})
			if labSourceCacheAncestorsWithLstat(alias, lstat) {
				t.Fatal("root-owned alias hid a writable directory before ..")
			}
		})
	}
}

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
