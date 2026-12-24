package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/diagnostics"
	"github.com/WaylonWalker/markata/pkg/servecontrol"

	"github.com/spf13/cobra"
)

func buildResultWithContent(errors, warnings int, pluginWarnings ...string) *BuildResult {
	result := &BuildResult{PostsProcessed: 2, Warnings: pluginWarnings}
	result.Content.Summary.Errors = errors
	result.Content.Summary.Warnings = warnings
	if errors > 0 {
		result.Content.Entries = []diagnostics.ContentDisposition{{
			Path: "posts/broken.md",
			Diagnostics: []diagnostics.Issue{{
				File: "posts/broken.md", Code: diagnostics.ReasonFrontmatterParseError,
				Severity: diagnostics.SeverityError, Message: "frontmatter YAML could not be parsed",
			}},
		}}
	}
	return result
}

func captureBuildResult(t *testing.T, result *BuildResult) string {
	t.Helper()
	stdout := bytes.NewBuffer(nil)
	command := &cobra.Command{Use: "build"}
	command.SetOut(stdout)
	command.SetErr(bytes.NewBuffer(nil))
	currentCmd = command
	t.Cleanup(func() { currentCmd = nil })
	printBuildResult(result)
	return stdout.String()
}

func TestPrintBuildResult_HeadlineMatchesContentErrors(t *testing.T) {
	tests := []struct {
		name        string
		result      *BuildResult
		want        string
		notWant     string
		wantTrailer bool
	}{
		{
			name:    "clean build",
			result:  buildResultWithContent(0, 0),
			want:    "Build completed successfully!",
			notWant: "with",
		},
		{
			name:    "content warnings",
			result:  buildResultWithContent(0, 2),
			want:    "Build completed with 2 warnings",
			notWant: "successfully",
		},
		{
			name:    "plugin warning",
			result:  buildResultWithContent(0, 0, "write plugin \"images\": already exists"),
			want:    "Build completed with 1 warning",
			notWant: "successfully",
		},
		{
			name:        "content errors",
			result:      buildResultWithContent(1, 2),
			want:        "Build completed with 1 content error",
			notWant:     "successfully",
			wantTrailer: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := captureBuildResult(t, tt.result)
			if !strings.Contains(output, tt.want) {
				t.Fatalf("output missing %q:\n%s", tt.want, output)
			}
			if strings.Contains(output, tt.notWant) {
				t.Fatalf("output contains %q:\n%s", tt.notWant, output)
			}
			hasTrailer := strings.Contains(output, "lint")
			if hasTrailer != tt.wantTrailer {
				t.Fatalf("lint CI hint present = %v, want %v:\n%s", hasTrailer, tt.wantTrailer, output)
			}
		})
	}
}

func TestFinishServeJob_StateAgreesWithCLIHeadline(t *testing.T) {
	tests := []struct {
		name   string
		result *BuildResult
		want   servecontrol.State
	}{
		{name: "clean build", result: buildResultWithContent(0, 0), want: servecontrol.StateSuccess},
		{name: "content warnings", result: buildResultWithContent(0, 1), want: servecontrol.StateWarning},
		{name: "content errors", result: buildResultWithContent(1, 0), want: servecontrol.StateFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runtime := servecontrol.NewRuntime()
			setServeControl(runtime, false, nil)
			t.Cleanup(clearServeControl)
			id := startServeJob("build", "test", nil)
			// A non-fatal log line that mentions "error:" must not fail a job the
			// CLI reports as complete.
			runtime.AddDiagnostic(servecontrol.Diagnostic{Code: "serve.log_error", Severity: "error", Message: "[pagefind] error: index skipped", JobID: id})
			finishServeJob(id, nil, tt.result, nil)

			snapshot := runtime.Snapshot()
			var got servecontrol.State
			for i := range snapshot.Jobs {
				if snapshot.Jobs[i].ID == id {
					got = snapshot.Jobs[i].State
				}
			}
			want := tt.want
			if want == servecontrol.StateSuccess {
				// The log line is still surfaced, as a warning-tier signal.
				want = servecontrol.StateWarning
			}
			if got != want {
				t.Fatalf("job state = %q, want %q", got, want)
			}
			if headline := buildOutcomeHeadline(tt.result); (tt.want == servecontrol.StateFailed) != strings.Contains(headline, "error") {
				t.Fatalf("CLI headline %q disagrees with serve state %q", headline, got)
			}
		})
	}
}
