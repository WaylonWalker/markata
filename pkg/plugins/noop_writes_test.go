package plugins

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/themes"
)

var noopTestTime = time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

func backdateNoopFile(t *testing.T, path string) {
	t.Helper()
	if err := os.Chtimes(path, noopTestTime, noopTestTime); err != nil {
		t.Fatal(err)
	}
}

func requireNoopMtime(t *testing.T, path string, wantUnchanged bool) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged := info.ModTime().Equal(noopTestTime); unchanged != wantUnchanged {
		t.Fatalf("%s mtime unchanged = %v, want %v", path, unchanged, wantUnchanged)
	}
}

func TestStaticAssets_CopyDirKeepsUnchangedFiles(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "static", ".icons", "lucide")
	destination := filepath.Join(root, "output")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	same := filepath.Join(source, "same.svg")
	changed := filepath.Join(source, "changed.svg")
	if err := os.WriteFile(same, []byte("<svg>same</svg>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(changed, []byte("<svg>v1</svg>"), 0o600); err != nil {
		t.Fatal(err)
	}
	plugin := NewStaticAssetsPlugin()
	staticRoot := filepath.Join(root, "static")
	if err := plugin.copyDir(staticRoot, destination); err != nil {
		t.Fatal(err)
	}
	outSame := filepath.Join(destination, ".icons", "lucide", "same.svg")
	outChanged := filepath.Join(destination, ".icons", "lucide", "changed.svg")
	backdateNoopFile(t, outSame)
	backdateNoopFile(t, outChanged)
	// Same size, different bytes: must be detected by content, not size.
	if err := os.WriteFile(changed, []byte("<svg>v2</svg>"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := plugin.copyDir(staticRoot, destination); err != nil {
		t.Fatal(err)
	}
	requireNoopMtime(t, outSame, true)
	requireNoopMtime(t, outChanged, false)
	if data, err := os.ReadFile(outChanged); err != nil || string(data) != "<svg>v2</svg>" {
		t.Fatalf("changed static file = %q, %v", data, err)
	}
}

func TestStaticAssets_CopyDirAlignsPermissionsWithoutRewrite(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits")
	}
	root := t.TempDir()
	source := filepath.Join(root, "static")
	destination := filepath.Join(root, "output")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // G306: the test needs an executable source mode to copy.
	if err := os.WriteFile(filepath.Join(source, "run.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(destination, "run.sh")
	if err := os.WriteFile(out, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	backdateNoopFile(t, out)
	if err := NewStaticAssetsPlugin().copyDir(source, destination); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 || !info.ModTime().Equal(noopTestTime) {
		t.Fatalf("mode=%o mtime=%v, want 0755 and unchanged mtime", info.Mode().Perm(), info.ModTime())
	}
}

func TestStaticAssets_EmbeddedCopyKeepsUnchangedFiles(t *testing.T) {
	staticFS := themes.DefaultStatic()
	if staticFS == nil {
		t.Skip("no embedded static files")
	}
	var first string
	if err := fs.WalkDir(staticFS, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && first == "" && !d.IsDir() {
			first = path
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if first == "" {
		t.Skip("no embedded static files")
	}
	outputDir := t.TempDir()
	plugin := NewStaticAssetsPlugin()
	copyOnce := func() {
		t.Helper()
		root, err := openOutputRoot(outputDir)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		if err := plugin.copyEmbeddedStaticWithRoot(outputDir, root); err != nil {
			t.Fatal(err)
		}
	}
	copyOnce()
	out := filepath.Join(outputDir, filepath.FromSlash(first))
	backdateNoopFile(t, out)
	copyOnce()
	requireNoopMtime(t, out, true)

	if err := os.WriteFile(out, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	backdateNoopFile(t, out)
	copyOnce()
	requireNoopMtime(t, out, false)
}

func TestRedirectsPlugin_Write_KeepsUnchangedStubs(t *testing.T) {
	tmpDir := t.TempDir()
	outputDir := filepath.Join(tmpDir, "output")
	redirectsFile := filepath.Join(tmpDir, "_redirects")
	if err := os.WriteFile(redirectsFile, []byte("/old /new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := lifecycle.NewManager()
	m.Config().OutputDir = outputDir
	p := NewRedirectsPlugin()
	p.SetConfig(RedirectsConfig{RedirectsFile: redirectsFile})
	if err := p.Write(m); err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(outputDir, "old", "index.html")
	nginx := filepath.Join(outputDir, nginxRedirectsFilename)
	backdateNoopFile(t, stub)
	backdateNoopFile(t, nginx)
	if err := p.Write(m); err != nil {
		t.Fatal(err)
	}
	requireNoopMtime(t, stub, true)
	requireNoopMtime(t, nginx, true)

	if err := os.WriteFile(redirectsFile, []byte("/old /newer\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.Write(m); err != nil {
		t.Fatal(err)
	}
	requireNoopMtime(t, stub, false)
	requireNoopMtime(t, nginx, false)
}
