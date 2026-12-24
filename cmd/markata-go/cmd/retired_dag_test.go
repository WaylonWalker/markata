package cmd

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func resetRetiredDAGWarning(t *testing.T) {
	t.Helper()
	retiredDAGWarned.Store(false)
	t.Cleanup(func() { retiredDAGWarned.Store(false) })
}

func TestRetiredDAGFlag_StaysVisibleOnEveryCommand(t *testing.T) {
	for _, command := range []*cobra.Command{buildCmd, serveCmd, builderAdminCmd} {
		t.Run(command.Name(), func(t *testing.T) {
			flag := command.Flags().Lookup(retiredDAGFlag)
			if flag == nil {
				t.Fatalf("%s --dag is no longer accepted", command.Name())
			}
			if flag.Hidden || flag.Deprecated != "" {
				t.Fatalf("%s --dag was hidden from --help (hidden=%v deprecated=%q)", command.Name(), flag.Hidden, flag.Deprecated)
			}
			if flag.DefValue != envValueDisabled {
				t.Fatalf("%s --dag default = %q, want false", command.Name(), flag.DefValue)
			}
			if !strings.Contains(flag.Usage, "deprecated no-op") || !strings.Contains(flag.Usage, retiredDAGVersion) {
				t.Fatalf("%s --dag usage does not say it is deprecated: %q", command.Name(), flag.Usage)
			}
		})
	}
}

func TestWarnRetiredDAGOptIn(t *testing.T) {
	for _, test := range []struct {
		name     string
		flag     string
		env      string
		wantWarn string
	}{
		{name: "no opt-in"},
		{name: "flag", flag: "true", wantWarn: "Warning: --dag is deprecated and has no effect."},
		{name: "explicit false flag", flag: "false", wantWarn: "Warning: --dag is deprecated and has no effect."},
		{name: "environment", env: "true", wantWarn: "Warning: MARKATA_GO_DAG is deprecated and has no effect."},
		{name: "invalid environment", env: "not-a-bool", wantWarn: "Warning: MARKATA_GO_DAG is deprecated and has no effect."},
		{name: "flag and environment", flag: "true", env: "true", wantWarn: "Warning: --dag and MARKATA_GO_DAG are deprecated and have no effect."},
		{name: "blank environment", env: "  "},
	} {
		t.Run(test.name, func(t *testing.T) {
			resetRetiredDAGWarning(t)
			t.Setenv(dagBuildEnv, test.env)
			var stdout, stderr bytes.Buffer
			command := &cobra.Command{Use: "build"}
			command.SetOut(&stdout)
			command.SetErr(&stderr)
			command.Flags().Bool(retiredDAGFlag, false, retiredDAGFlagHelp)
			if test.flag != "" {
				if err := command.Flags().Set(retiredDAGFlag, test.flag); err != nil {
					t.Fatal(err)
				}
			}

			// Serve rebuilds and nested build paths call this repeatedly.
			for range 3 {
				warnRetiredDAGOptIn(command)
			}

			if stdout.Len() != 0 {
				t.Fatalf("warning reached stdout: %q", stdout.String())
			}
			got := stderr.String()
			if test.wantWarn == "" {
				if got != "" {
					t.Fatalf("unexpected warning: %q", got)
				}
				return
			}
			if strings.Count(got, "\n") != 1 || !strings.HasPrefix(got, test.wantWarn) {
				t.Fatalf("stderr = %q, want one line starting %q", got, test.wantWarn)
			}
			for _, want := range []string{"retired in v0.17.0", "normal build executor", "removed in a future release"} {
				if !strings.Contains(got, want) {
					t.Fatalf("warning %q does not mention %q", got, want)
				}
			}
		})
	}
}

const retiredDAGCLIHelperEnv = "MARKATA_RETIRED_DAG_CLI_TEST"

// TestRetiredDAGCLIHelperProcess runs the real root command in a child test
// process, so flag state set by Execute cannot leak into other tests.
func TestRetiredDAGCLIHelperProcess(_ *testing.T) {
	if os.Getenv(retiredDAGCLIHelperEnv) != "1" {
		return
	}
	rootCmd.SetArgs(strings.Split(os.Getenv(retiredDAGCLIHelperEnv+"_ARGS"), "\x1f"))
	rootCmd.SetOut(os.Stdout)
	rootCmd.SetErr(os.Stderr)
	if err := rootCmd.Execute(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// TestRetiredDAGFlag_ServeAndBuilderAdminWarnOnce exercises serve and
// builder-admin through the root command without starting a server: serve
// stops at --help, and builder-admin stops at an invalid --refresh-task.
func TestRetiredDAGFlag_ServeAndBuilderAdminWarnOnce(t *testing.T) {
	for _, test := range []struct {
		name      string
		env       string
		args      []string
		wantWarn  string
		wantError string
	}{
		{name: "serve flag", args: []string{"serve", "--dag", "--help"}, wantWarn: "Warning: --dag is deprecated"},
		{name: "serve flag and environment", env: "true", args: []string{"serve", "--dag", "--help"}, wantWarn: "Warning: --dag and MARKATA_GO_DAG are deprecated"},
		{name: "serve without opt-in", args: []string{"serve", "--help"}},
		{
			name: "builder-admin flag", args: []string{"builder-admin", "--dag", "--refresh-task", "bad"},
			wantWarn: "Warning: --dag is deprecated", wantError: `invalid --refresh-task "bad"`,
		},
		{
			name: "builder-admin environment", env: "not-a-bool", args: []string{"builder-admin", "--refresh-task", "bad"},
			wantWarn: "Warning: MARKATA_GO_DAG is deprecated", wantError: `invalid --refresh-task "bad"`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			site := t.TempDir()
			args := append([]string{"--no-color", "--no-input", "--site-dir", site}, test.args...)
			command := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRetiredDAGCLIHelperProcess$") //nolint:gosec // Re-runs this test binary with test-controlled arguments.
			command.Dir = site
			command.Env = append(os.Environ(),
				retiredDAGCLIHelperEnv+"=1",
				retiredDAGCLIHelperEnv+"_ARGS="+strings.Join(args, "\x1f"),
				dagBuildEnv+"="+test.env,
			)
			var stdout, stderr bytes.Buffer
			command.Stdout = &stdout
			command.Stderr = &stderr
			err := command.Run()
			if (err != nil) != (test.wantError != "") {
				t.Fatalf("exit error = %v, want error %q\nstderr:\n%s", err, test.wantError, stderr.String())
			}
			if test.wantError != "" && !strings.Contains(stderr.String(), test.wantError) {
				t.Fatalf("stderr does not contain %q:\n%s", test.wantError, stderr.String())
			}
			count := strings.Count(stderr.String(), "DAG build executor was retired in v0.17.0")
			if test.wantWarn == "" {
				if count != 0 {
					t.Fatalf("unexpected deprecation warning:\n%s", stderr.String())
				}
				return
			}
			if count != 1 || !strings.Contains(stderr.String(), test.wantWarn) {
				t.Fatalf("want exactly one %q warning, got %d:\n%s", test.wantWarn, count, stderr.String())
			}
			if strings.Contains(stdout.String(), "DAG build executor was retired") {
				t.Fatalf("deprecation warning reached stdout:\n%s", stdout.String())
			}
		})
	}
}
