package cmd

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
)

func TestBenchmarkJSONIncludesExecutor(t *testing.T) {
	for _, executor := range []lifecycle.BuildExecutor{"", lifecycle.BuildExecutorLegacy} {
		t.Run(string(executor), func(t *testing.T) {
			var output bytes.Buffer
			if err := writeBenchmarkJSON(&output, &BuildResult{Executor: executor}); err != nil {
				t.Fatalf("writeBenchmarkJSON() = %v", err)
			}
			var decoded map[string]json.RawMessage
			if err := json.Unmarshal(output.Bytes(), &decoded); err != nil {
				t.Fatalf("benchmark JSON = %v", err)
			}
			if got := string(decoded["executor"]); got != `"legacy"` {
				t.Fatalf("executor = %s, want \"legacy\"", got)
			}
		})
	}
}

func TestBenchmarkJSONRejectsInvalidExecutor(t *testing.T) {
	for _, executor := range []lifecycle.BuildExecutor{"invalid", "dag"} {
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
