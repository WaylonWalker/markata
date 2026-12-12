//go:build unix

package plugins

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestKubernetesLabSource_SymlinkedCacheLeavesTargetUntouched(t *testing.T) {
	for _, leaf := range []string{".", "missing"} {
		t.Run(leaf, func(t *testing.T) {
			root := t.TempDir()
			target := t.TempDir()
			cache := filepath.Join(root, ".markata-cache")
			if err := os.Symlink(filepath.Join(target, leaf), cache); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			if prepareLabSourceCache(cache) {
				t.Fatal("accepted symlinked cache root")
			}
			entries, err := os.ReadDir(target)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Fatalf("cache preparation wrote through symlink: %v", entries)
			}
		})
	}
}

func TestKubernetesLabSource_IgnoresUntrustedPreseededCache(t *testing.T) {
	resources := fixtureResources(t, labFixtureSelectorMatch)
	var manifests bytes.Buffer
	manifests.Write(resources[0])
	manifests.WriteString("\n---\n")
	manifests.Write(resources[1])
	spec := labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "selector"}
	for _, target := range []string{"ancestor", "root", "directory", "entry"} {
		for _, mode := range []os.FileMode{0o770, 0o707} {
			t.Run(fmt.Sprintf("%s/%o", target, mode), func(t *testing.T) {
				parent := t.TempDir()
				cache := filepath.Join(parent, "cache")
				if err := saveLabSourceCache(cache, spec, strings.Repeat("a", 64), labFixtureSelectorBroken); err != nil {
					t.Fatal(err)
				}
				location := map[string]string{
					"ancestor":  parent,
					"root":      cache,
					"directory": filepath.Join(cache, "kubernetes-labs"),
					"entry":     labSourceCachePath(cache, spec),
				}[target]
				info, err := os.Stat(location)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(location, mode); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Chmod(location, info.Mode().Perm()); err != nil {
						t.Error(err)
					}
				})
				calls := 0
				fixture, err := resolveLabSourceWithFetch(spec, parent, cache, func(labSourceSpec) ([]byte, error) {
					calls++
					return manifests.Bytes(), nil
				})
				if err != nil || fixture != labFixtureSelectorMatch || calls != 1 {
					t.Fatalf("untrusted cache replaced pinned fixture: fixture=%q fetches=%d err=%v", fixture, calls, err)
				}
				if target != "entry" {
					_, err = resolveLabSourceWithFetch(spec, parent, cache, func(labSourceSpec) ([]byte, error) {
						return nil, errors.New("offline with sensitive details")
					})
					if err == nil || strings.Contains(err.Error(), "sensitive details") {
						t.Fatalf("untrusted offline cache did not fail safely: %v", err)
					}
				}
			})
		}
	}
}

type labSourceOwnerTestInfo struct {
	os.FileInfo
	stat syscall.Stat_t
}

func (info labSourceOwnerTestInfo) Sys() any { return &info.stat }

func TestKubernetesLabSource_RejectsCacheOwnedByAnotherUser(t *testing.T) {
	dir := t.TempDir()
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatal("missing Unix ownership metadata")
	}
	other := labSourceOwnerTestInfo{FileInfo: info, stat: *stat}
	other.stat.Uid++
	if labSourceCacheOwned(other) || trustedLabCacheAncestor(other) {
		t.Fatal("trusted cache path owned by another user")
	}
}

func TestKubernetesLabSource_RejectsLocalSpecialFiles(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "fifo.yaml"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLocalLabSource(dir, "fifo.yaml"); err == nil {
		t.Fatal("accepted FIFO source")
	}
	if err := os.Mkdir(filepath.Join(dir, "manifests"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "manifests", "ignored.txt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLocalLabSource(dir, "manifests"); err == nil || !strings.Contains(err.Error(), "special file") {
		t.Fatalf("accepted directory containing special file: %v", err)
	}
}

func TestKubernetesLabSource_PrivateCachePermissions(t *testing.T) {
	dir := t.TempDir()
	spec := labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "selector"}
	if err := saveLabSourceCache(dir, spec, strings.Repeat("a", 64), labFixtureSelectorMatch); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]os.FileMode{
		filepath.Join(dir, "kubernetes-labs"): 0o700,
		labSourceCachePath(dir, spec):         0o600,
	} {
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Fatalf("cache permissions = %o, want %o", info.Mode().Perm(), want)
		}
	}
}
