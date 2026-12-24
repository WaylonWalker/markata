package cmd

import (
	"bytes"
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
