package builderadmin

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/runtimeenv"
)

func TestBuildCommandArgsForceCleansRenderCache(t *testing.T) {
	for _, test := range []struct {
		name         string
		force        bool
		cacheMount   string
		sourceDir    string
		wantCacheDir string
		wantClean    bool
	}{
		{name: "normal build retains cache", cacheMount: "/cache", sourceDir: "/source"},
		{name: "forced build uses cache mount", force: true, cacheMount: "/cache", sourceDir: "/source", wantCacheDir: filepath.Join("/cache", "build"), wantClean: true},
		{name: "forced build uses source cache without mount", force: true, sourceDir: "/source", wantCacheDir: filepath.Join("/source", ".markata"), wantClean: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			overrideDir := t.TempDir()
			service := &Service{
				cfg: Config{
					ConfigPath: "markata-go.toml",
					CacheMount: test.cacheMount,
					SourceDir:  test.sourceDir,
					HistoryDir: t.TempDir(),
				},
				overrideDir: overrideDir,
			}
			args, cleanup, err := service.buildCommandArgs("build-test", t.TempDir(), test.force)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()

			gotClean := false
			for _, arg := range args {
				if arg == "--clean" {
					gotClean = true
				}
			}
			if gotClean != test.wantClean {
				t.Fatalf("build args %q include --clean=%t, want %t", strings.Join(args, " "), gotClean, test.wantClean)
			}
			benchmarkFlag := "--benchmark-summary-json="
			var benchmarkPath string
			for _, arg := range args {
				if strings.HasPrefix(arg, benchmarkFlag) {
					benchmarkPath = strings.TrimPrefix(arg, benchmarkFlag)
				}
			}
			wantBenchmarkPath, err := benchmarkArtifactPath(service.cfg.HistoryDir, "build-test")
			if err != nil {
				t.Fatal(err)
			}
			if benchmarkPath != wantBenchmarkPath {
				t.Fatalf("benchmark path = %q, want %q in args %q", benchmarkPath, wantBenchmarkPath, args)
			}
			override, err := os.ReadFile(filepath.Join(overrideDir, "builder-admin.toml"))
			if err != nil {
				t.Fatal(err)
			}
			// The force option changes process behavior, but the file hashed by
			// the normal build must have exactly the same contents.
			if _, cleanup, err := service.buildCommandArgs("build-test", t.TempDir(), false); err != nil {
				t.Fatal(err)
			} else {
				defer cleanup()
			}
			ordinaryOverride, err := os.ReadFile(filepath.Join(overrideDir, "builder-admin.toml"))
			if err != nil {
				t.Fatal(err)
			}
			if string(ordinaryOverride) != string(override) || strings.Contains(string(override), "cache_dir = ") {
				t.Fatalf("build override differs on force: %q versus %q", override, ordinaryOverride)
			}
			var wantEnv []string
			if test.wantCacheDir != "" {
				wantEnv = []string{runtimeenv.EnvBuilderCleanCacheDir + "=" + test.wantCacheDir}
			}
			if got := service.buildCommandEnv(test.force); !reflect.DeepEqual(got, wantEnv) {
				t.Fatalf("build environment = %v, want %v", got, wantEnv)
			}
		})
	}
}
