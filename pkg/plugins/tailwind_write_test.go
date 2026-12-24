package plugins

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/buildcache"
	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

func TestReplaceFileIfChanged_KeepsIdenticalTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "site.css")
	if err := os.WriteFile(target, []byte("a{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(target, old, old); err != nil {
		t.Fatal(err)
	}

	staged := filepath.Join(dir, "staged.css")
	if err := os.WriteFile(staged, []byte("a{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	replaced, err := replaceFileIfChanged(staged, target)
	if err != nil || replaced {
		t.Fatalf("replaceFileIfChanged(identical) = %t, %v; want false, nil", replaced, err)
	}
	if info, err := os.Stat(target); err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("identical rebuild touched the target: %v, %v", info.ModTime(), err)
	}

	if err := os.WriteFile(staged, []byte("b{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	replaced, err = replaceFileIfChanged(staged, target)
	if err != nil || !replaced {
		t.Fatalf("replaceFileIfChanged(changed) = %t, %v; want true, nil", replaced, err)
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "b{}" {
		t.Fatalf("target = %q, %v; want the new bytes", data, err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o644 {
			t.Fatalf("target mode = %v, %v; want 0644", info.Mode().Perm(), err)
		}
	}
}

func TestWriteFileIfChanged_KeepsIdenticalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "site.css")
	if err := writeFileIfChanged(path, []byte("a{}")); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if err := writeFileIfChanged(path, []byte("a{}")); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("identical write touched the file: %v, %v", info.ModTime(), err)
	}
	if err := writeFileIfChanged(path, []byte("b{}")); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "b{}" {
		t.Fatalf("file = %q, %v; want the new bytes", data, err)
	}
}

// TestTailwindPlugin_IdenticalRebuildKeepsAssetFingerprint covers #2411: a
// Tailwind rebuild that produces the same CSS must not rewrite the source
// asset, and the static asset fingerprint of the next build must not change.
func TestTailwindPlugin_IdenticalRebuildKeepsAssetFingerprint(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake Tailwind CLI is a POSIX shell script")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("static", 0o755); err != nil {
		t.Fatal(err)
	}
	cssSource := filepath.Join(dir, "built.css")
	if err := os.WriteFile(cssSource, []byte(".a{color:red}"), 0o600); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(dir, "tailwindcss")
	script := "#!/bin/sh\nwhile [ $# -gt 0 ]; do if [ \"$1\" = -o ]; then cat \"" + cssSource + "\" > \"$2\"; fi; shift; done\n"
	//nolint:gosec // The fake CLI must be executable.
	if err := os.WriteFile(cli, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	plugin := NewTailwindPlugin()
	plugin.config = models.NewTailwindConfig()
	plugin.config.Binary = cli
	config := lifecycle.NewConfig()
	config.OutputDir = filepath.Join(dir, "output")
	outputPath := filepath.Join("static", "markata-tailwind.css")

	fingerprint := func() string {
		t.Helper()
		hashes := map[string]string{}
		if err := NewStaticAssetsPlugin().hashDirectoryAssets("static", "", hashes); err != nil {
			t.Fatal(err)
		}
		return buildcache.HashAssetMap(hashes)
	}

	if err := plugin.runTailwindBuild(config, nil); err != nil {
		t.Fatalf("first build: %v", err)
	}
	first := fingerprint()
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(outputPath, old, old); err != nil {
		t.Fatal(err)
	}

	if err := plugin.runTailwindBuild(config, nil); err != nil {
		t.Fatalf("identical rebuild: %v", err)
	}
	if info, err := os.Stat(outputPath); err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("identical rebuild rewrote %s: %v, %v", outputPath, info.ModTime(), err)
	}
	if got := fingerprint(); got != first {
		t.Fatalf("asset fingerprint changed after an identical rebuild")
	}
	leftovers, err := filepath.Glob(filepath.Join("static", ".markata-tailwind-*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("staged outputs left behind: %v, %v", leftovers, err)
	}

	if err := os.WriteFile(cssSource, []byte(".b{color:blue}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := plugin.runTailwindBuild(config, nil); err != nil {
		t.Fatalf("changed rebuild: %v", err)
	}
	if data, err := os.ReadFile(outputPath); err != nil || string(data) != ".b{color:blue}" {
		t.Fatalf("changed rebuild output = %q, %v", data, err)
	}
	if fingerprint() == first {
		t.Fatal("asset fingerprint did not change after the CSS changed")
	}
}
