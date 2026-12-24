package plugins

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

// fakeTailwindCLI writes a POSIX script that copies cssSource to the -o path,
// records that path in a log, and with --map appends a sourceMappingURL to the
// -o file's name and writes the map beside it, as the real CLI does.
func fakeTailwindCLI(t *testing.T, dir, cssSource string) (cli, outLog string) {
	t.Helper()
	cli = filepath.Join(dir, "tailwindcss")
	outLog = filepath.Join(dir, "cli-outputs.log")
	script := "#!/bin/sh\nout=; map=\n" +
		"while [ $# -gt 0 ]; do case \"$1\" in -o) out=\"$2\"; shift;; --map) map=1;; esac; shift; done\n" +
		"echo \"$out\" >> \"" + outLog + "\"\n" +
		"cat \"" + cssSource + "\" > \"$out\"\n" +
		"if [ -n \"$map\" ]; then printf '\\n/*# sourceMappingURL=%s.map */' \"$(basename \"$out\")\" >> \"$out\"; echo '{}' > \"$out.map\"; fi\n"
	//nolint:gosec // The fake CLI must be executable.
	if err := os.WriteFile(cli, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return cli, outLog
}

func newFakeTailwindBuild(t *testing.T) (plugin *TailwindPlugin, config *lifecycle.Config, outLog string) {
	t.Helper()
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
	cli, outLog := fakeTailwindCLI(t, dir, cssSource)
	plugin = NewTailwindPlugin()
	plugin.config = models.NewTailwindConfig()
	plugin.config.Binary = cli
	config = lifecycle.NewConfig()
	config.OutputDir = filepath.Join(dir, "output")
	return plugin, config, outLog
}

func TestTailwindPlugin_StagesOutputInBuildCacheDir(t *testing.T) {
	plugin, config, outLog := newFakeTailwindBuild(t)
	if err := plugin.runTailwindBuild(config, nil); err != nil {
		t.Fatal(err)
	}
	logged, err := os.ReadFile(outLog)
	if err != nil {
		t.Fatal(err)
	}
	stagedDir := filepath.Dir(strings.TrimSpace(string(logged)))
	if stagedDir != tailwindStagingDir(config) {
		t.Fatalf("CLI wrote to %s, want the staging directory %s", stagedDir, tailwindStagingDir(config))
	}
	entries, err := os.ReadDir("static")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "markata-tailwind.css" {
		t.Fatalf("static/ = %v, want only markata-tailwind.css", entries)
	}
	if staged, err := filepath.Glob(filepath.Join(tailwindStagingDir(config), "*")); err != nil || len(staged) != 0 {
		t.Fatalf("staged files left behind: %v, %v", staged, err)
	}
}

func TestTailwindPlugin_SweepsStaleStagedFiles(t *testing.T) {
	plugin, config, _ := newFakeTailwindBuild(t)
	staging := tailwindStagingDir(config)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join("static", ".markata-tailwind-123.css")
	stale := filepath.Join(staging, "tailwind-stale.css")
	fresh := filepath.Join(staging, "tailwind-fresh.css")
	for _, path := range []string{legacy, stale, fresh} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * tailwindStaleStagedAge)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if err := plugin.runTailwindBuild(config, nil); err != nil {
		t.Fatal(err)
	}
	for path, wantExists := range map[string]bool{legacy: false, stale: false, fresh: true} {
		if _, err := os.Stat(path); (err == nil) != wantExists {
			t.Fatalf("%s exists=%t, want %t", path, err == nil, wantExists)
		}
	}
}

func TestTailwindPlugin_RejectsOutputInExtraArgs(t *testing.T) {
	for _, args := range [][]string{{"-o", "x.css"}, {"--output", "x.css"}, {"--output=x.css"}, {"-o=x.css"}} {
		plugin, config, outLog := newFakeTailwindBuild(t)
		outputPath := filepath.Join("static", "markata-tailwind.css")
		if err := os.WriteFile(outputPath, []byte(".kept{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		plugin.config.ExtraArgs = args
		if err := plugin.runTailwindBuild(config, nil); err == nil {
			t.Fatalf("extra_args %v: want an error", args)
		}
		if data, err := os.ReadFile(outputPath); err != nil || string(data) != ".kept{}" {
			t.Fatalf("extra_args %v changed the output: %q, %v", args, data, err)
		}
		if _, err := os.Stat(outLog); err == nil {
			t.Fatalf("extra_args %v: the CLI ran", args)
		}
	}
}

func TestTailwindPlugin_SourceMapNamesRealOutputAndIsStable(t *testing.T) {
	plugin, config, _ := newFakeTailwindBuild(t)
	plugin.config.ExtraArgs = []string{"--map"}
	outputPath := filepath.Join("static", "markata-tailwind.css")
	var builds []string
	for i := 0; i < 2; i++ {
		if err := plugin.runTailwindBuild(config, nil); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(outputPath)
		if err != nil {
			t.Fatal(err)
		}
		builds = append(builds, string(data))
	}
	if builds[0] != builds[1] {
		t.Fatalf("source-mapped output changed between identical builds:\n%s\n%s", builds[0], builds[1])
	}
	if !strings.Contains(builds[0], "sourceMappingURL=markata-tailwind.css.map") {
		t.Fatalf("source map URL does not name the output: %s", builds[0])
	}
	if _, err := os.Stat(outputPath + ".map"); err != nil {
		t.Fatalf("source map not beside the output: %v", err)
	}
	if staged, err := filepath.Glob(filepath.Join(tailwindStagingDir(config), "*")); err != nil || len(staged) != 0 {
		t.Fatalf("staged files left behind: %v, %v", staged, err)
	}
}

func TestTailwindArgHelpers(t *testing.T) {
	for _, tc := range []struct {
		args          []string
		setsOutput    bool
		wantSourceMap bool
	}{
		{nil, false, false},
		{[]string{"--map"}, false, true},
		{[]string{"--map=inline"}, false, true},
		{[]string{"--mapx", "--minify"}, false, false},
		{[]string{"-o", "x"}, true, false},
		{[]string{"--output=x", "--map"}, true, true},
		{[]string{"--outputs"}, false, false},
	} {
		if got := validateTailwindExtraArgs(tc.args) != nil; got != tc.setsOutput {
			t.Errorf("validateTailwindExtraArgs(%v) error = %t, want %t", tc.args, got, tc.setsOutput)
		}
		if got := tailwindArgsWriteSourceMap(tc.args); got != tc.wantSourceMap {
			t.Errorf("tailwindArgsWriteSourceMap(%v) = %t, want %t", tc.args, got, tc.wantSourceMap)
		}
	}
}
