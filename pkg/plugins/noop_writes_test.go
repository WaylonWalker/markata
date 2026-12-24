package plugins

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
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

// TestStaticCopyAndMinify_GroupWritableSourceIsNoop covers a 0664 static
// source (umask 002) whose minified form equals its bytes. The static copy
// keeps the source mode and minify accepts it, so after priming a no-op build
// neither rewrites the file nor flips its mode back and forth.
func TestStaticCopyAndMinify_GroupWritableSourceIsNoop(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits and link counts")
	}
	config, cache, path := newMinifyFixture(t, cssMinifyPluginName)
	cache.close()
	config.Extra["theme"] = "no-such-minify-test-theme"
	config.Extra[cssMinifyPluginName] = models.CSSMinifyConfig{Enabled: true}
	source := filepath.Join(config.ContentDir, "static", filepath.Base(path))
	writeMinifyFixture(t, source, []byte(".CLASS{margin:1em}"))
	if err := os.Chmod(source, 0o664); err != nil { // independent of the umask
		t.Fatal(err)
	}
	manager := lifecycle.NewManager()
	manager.SetConfig(config)
	static, css := NewStaticAssetsPlugin(), NewCSSMinifyPlugin()
	build := func() {
		t.Helper()
		if err := static.Configure(manager); err != nil {
			t.Fatal(err)
		}
		if err := css.Configure(manager); err != nil {
			t.Fatal(err)
		}
		if err := static.Write(manager); err != nil {
			t.Fatal(err)
		}
		if err := css.Write(manager); err != nil {
			t.Fatal(err)
		}
	}
	build()
	build()
	if got := readMinifyFixture(t, path); string(got) != ".CLASS{margin:1em}" {
		t.Fatalf("fixture is not byte-identical after minify: %q", got)
	}
	before := statMinifyFixture(t, path)
	backdateNoopFile(t, path)

	build()
	after := statMinifyFixture(t, path)
	if !os.SameFile(before, after) {
		t.Error("no-op build republished the minified file")
	}
	if after.Mode().Perm() != 0o664 {
		t.Errorf("mode = %o, want the source mode 0664", after.Mode().Perm())
	}
	requireNoopMtime(t, path, true)
}

func TestPublishablePerm(t *testing.T) {
	for perm, want := range map[os.FileMode]bool{
		0o644: true, 0o664: true, 0o444: true,
		0o600: false, 0o640: false, 0o666: false, 0o755: false, 0o744: false,
	} {
		if got := publishablePerm(perm); got != want {
			t.Errorf("publishablePerm(%o) = %v, want %v", perm, got, want)
		}
	}
}

func TestStaticAssets_CopyDirKeepsSpecialModeBits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX mode bits")
	}
	root := t.TempDir()
	source := filepath.Join(root, "static")
	destination := filepath.Join(root, "output")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(source, "shared.txt")
	if err := os.WriteFile(src, []byte("same"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(src, 0o644|os.ModeSetgid); err != nil {
		t.Skipf("setgid on files unavailable: %v", err)
	}
	if info, err := os.Stat(src); err != nil || info.Mode()&os.ModeSetgid == 0 {
		t.Skip("filesystem drops setgid on regular files")
	}
	if err := os.MkdirAll(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(destination, "shared.txt")
	if err := os.WriteFile(out, []byte("same"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := NewStaticAssetsPlugin().copyDir(source, destination); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSetgid == 0 || info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v, want setgid and 0644 like a fresh copy", info.Mode())
	}
}
