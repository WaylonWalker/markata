package cmd

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
)

func TestBenchmarkJSONIncludesExecutor(t *testing.T) {
	// "dag" is the retired DAG executor identity; it is accepted and reported
	// as legacy.
	for _, executor := range []lifecycle.BuildExecutor{"", lifecycle.BuildExecutorLegacy, "dag"} {
		t.Run(string(executor), func(t *testing.T) {
			writers := map[string]func(*bytes.Buffer, *BuildResult) error{
				"full":    func(w *bytes.Buffer, r *BuildResult) error { return writeBenchmarkJSON(w, r) },
				"summary": func(w *bytes.Buffer, r *BuildResult) error { return writeBenchmarkSummaryJSON(w, r) },
			}
			for name, write := range writers {
				var output bytes.Buffer
				if err := write(&output, &BuildResult{Executor: executor}); err != nil {
					t.Fatalf("%s benchmark writer = %v", name, err)
				}
				var decoded map[string]json.RawMessage
				if err := json.Unmarshal(output.Bytes(), &decoded); err != nil {
					t.Fatalf("%s benchmark JSON = %v", name, err)
				}
				if got := string(decoded["executor"]); got != `"legacy"` {
					t.Fatalf("%s executor = %s, want \"legacy\"", name, got)
				}
			}
		})
	}
}

func TestBenchmarkJSONRejectsInvalidExecutor(t *testing.T) {
	for _, executor := range []lifecycle.BuildExecutor{"invalid", "parallel-magic"} {
		var output bytes.Buffer
		if err := writeBenchmarkJSON(&output, &BuildResult{Executor: executor}); err == nil {
			t.Fatalf("executor %q was serialized as a successful benchmark", executor)
		}
	}
}

func TestRunBuildObservedReportsLegacyExecutor(t *testing.T) {
	previousCommand := currentCmd
	currentCmd = nil
	t.Cleanup(func() { currentCmd = previousCommand })
	t.Setenv(dagBuildEnv, "")
	result, err := runBuildObserved(lifecycle.NewManager(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Executor != lifecycle.BuildExecutorLegacy {
		t.Fatalf("result executor = %q, want %q", result.Executor, lifecycle.BuildExecutorLegacy)
	}
}
