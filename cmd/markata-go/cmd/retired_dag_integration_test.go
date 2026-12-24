package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/buildlab"
)

// retiredDAGFastConfig turns off the plugins that dominate a fixture build but
// play no part in the --dag compatibility contract: the Web Awesome vendor
// download (a network request) and CSS/JS minification.
const retiredDAGFastConfig = `[markata-go.webawesome]
enabled = false

[markata-go.css_minify]
enabled = false

[markata-go.js_minify]
enabled = false
`

// retiredDAGVolatileOutputs change on every build, so they are compared by
// path and type only.
var retiredDAGVolatileOutputs = map[string]buildlab.OutputClass{
	".markata/diagnostics.json": buildlab.ClassVolatile,
	".well-known/time":          buildlab.ClassVolatile,
}

type retiredDAGBuild struct {
	stdout   string
	stderr   string
	manifest buildlab.Manifest
	executor string
}

func runRetiredDAGBuild(t *testing.T, binary, env string, flags ...string) retiredDAGBuild {
	t.Helper()
	workspace, err := buildlab.NewWorkspace(filepath.Join(moduleRoot(t), "cmd", "markata-go", "cmd", "testdata", "buildlab-site"), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	environment, err := workspace.Environment([]string{"MARKATA_GO_ENCRYPTION_ENABLED=false"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if env != "" {
		environment = append(environment, dagBuildEnv+"="+env)
	}
	fastConfig := filepath.Join(workspace.Root, "retired-dag-fast.toml")
	if err := os.WriteFile(fastConfig, []byte(retiredDAGFastConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	benchmark := filepath.Join(workspace.Root, "benchmark.json")
	args := append([]string{
		"build", "--no-color", "--no-input",
		"--merge-config", fastConfig,
		"--merge-config", workspace.IsolationConfig,
		"--benchmark-json=" + benchmark,
	}, flags...)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = workspace.SiteDir
	command.Env = environment
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err = command.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("build timed out:\nstdout:\n%s\nstderr:\n%s", stdout.String(), stderr.String())
	}
	if err != nil {
		t.Fatalf("build %v with %s=%q failed: %v\nstdout:\n%s\nstderr:\n%s", flags, dagBuildEnv, env, err, stdout.String(), stderr.String())
	}

	manifest, err := buildlab.BuildManifest(filepath.Join(workspace.SiteDir, "output"), retiredDAGVolatileOutputs)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(benchmark)
	if err != nil {
		t.Fatal(err)
	}
	var report map[string]json.RawMessage
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	return retiredDAGBuild{
		stdout:   stdout.String(),
		stderr:   stderr.String(),
		manifest: manifest,
		executor: string(report["executor"]),
	}
}

// TestRetiredDAGOptInsAreNoOps checks the v0.17.0 compatibility contract with
// the real CLI: every retired DAG opt-in still builds, warns once on stderr,
// and produces the same output as a build without it.
func TestRetiredDAGOptInsAreNoOps(t *testing.T) {
	binary := buildTestBinary(t)
	baseline := runRetiredDAGBuild(t, binary, "")
	if strings.Contains(baseline.stdout+baseline.stderr, "DAG build executor was retired") {
		t.Fatalf("build without a DAG opt-in printed the deprecation warning:\n%s%s", baseline.stdout, baseline.stderr)
	}
	if len(baseline.manifest.Records) == 0 {
		t.Fatal("baseline build produced no output")
	}

	for _, test := range []struct {
		name  string
		env   string
		flags []string
	}{
		{name: "flag", flags: []string{"--dag"}},
		{name: "explicit false flag", flags: []string{"--dag=false"}},
		{name: "environment", env: "true"},
		{name: "invalid environment", env: "not-a-bool"},
		{name: "flag and environment", env: "true", flags: []string{"--dag"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := runRetiredDAGBuild(t, binary, test.env, test.flags...)
			if count := strings.Count(got.stderr, "DAG build executor was retired in v0.17.0"); count != 1 {
				t.Fatalf("deprecation warnings on stderr = %d, want 1:\n%s", count, got.stderr)
			}
			if strings.Contains(got.stdout, "DAG build executor was retired") {
				t.Fatalf("deprecation warning reached stdout:\n%s", got.stdout)
			}
			if got.executor != `"legacy"` {
				t.Fatalf("benchmark executor = %s, want \"legacy\"", got.executor)
			}
			if diff := buildlab.CompareManifests(baseline.manifest, got.manifest, nil); !diff.Equal() {
				t.Fatalf("output differs from a build without the opt-in: %+v", diff)
			}
		})
	}
}
