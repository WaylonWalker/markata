//go:build unix

package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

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
