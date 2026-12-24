package lifecycle

import (
	"errors"
	"testing"
)

// The DAG-era API is deprecated since v0.17.0 but must keep compiling for
// importers. These assignments fail to build if a shim's signature changes or
// the shim is removed.
var (
	_ BuildExecutor                       = BuildExecutorDAG
	_ func(*Manager, BuildExecutor) error = (*Manager).SetBuildExecutor
	_ func(*Manager, Stage) error         = (*Manager).MarkStageComplete
	_ func([]Plugin, Stage) []Plugin      = SortPluginsByPriority
	_ func(Plugin, Stage) bool            = PluginSupportsStage
	_ func(*Manager, Plugin, Stage) error = ExecutePluginHook
	_ func(BuildExecutor) bool            = BuildExecutor.Valid
)

type deprecatedShimPlugin struct {
	name     string
	priority int
	err      error
	calls    *[]string
}

func (p *deprecatedShimPlugin) Name() string { return p.name }

func (p *deprecatedShimPlugin) Priority(Stage) int { return p.priority }

func (p *deprecatedShimPlugin) Render(*Manager) error {
	*p.calls = append(*p.calls, p.name)
	return p.err
}

func TestDeprecatedSetBuildExecutor_KeepsLegacy(t *testing.T) {
	manager := NewManager()
	for _, executor := range []BuildExecutor{BuildExecutorDAG, BuildExecutorLegacy} {
		if err := manager.SetBuildExecutor(executor); err != nil {
			t.Fatalf("SetBuildExecutor(%q) = %v", executor, err)
		}
		if got := manager.BuildExecutor(); got != BuildExecutorLegacy {
			t.Fatalf("BuildExecutor() after SetBuildExecutor(%q) = %q, want legacy", executor, got)
		}
	}
	if err := manager.SetBuildExecutor("parallel-magic"); err == nil {
		t.Fatal("SetBuildExecutor accepted an unknown executor")
	}
	var nilManager *Manager
	if err := nilManager.SetBuildExecutor(BuildExecutorLegacy); err == nil {
		t.Fatal("SetBuildExecutor on a nil manager returned nil")
	}
}

func TestDeprecatedSchedulerHooks_MatchLifecycle(t *testing.T) {
	var calls []string
	late := &deprecatedShimPlugin{name: "late", priority: PriorityLate, calls: &calls}
	early := &deprecatedShimPlugin{name: "early", priority: PriorityEarly, calls: &calls}

	sorted := SortPluginsByPriority([]Plugin{late, early}, StageRender)
	if len(sorted) != 2 || sorted[0] != early || sorted[1] != late {
		t.Fatalf("SortPluginsByPriority() = %v, want early then late", sorted)
	}
	if !PluginSupportsStage(early, StageRender) || PluginSupportsStage(early, StageWrite) || PluginSupportsStage(nil, StageRender) {
		t.Fatal("PluginSupportsStage() does not match the plugin's hook interfaces")
	}

	manager := NewManager()
	if err := ExecutePluginHook(manager, early, StageRender); err != nil {
		t.Fatalf("ExecutePluginHook() = %v", err)
	}
	if len(calls) != 1 || calls[0] != "early" {
		t.Fatalf("hook calls = %v, want [early]", calls)
	}
	if manager.HasRun(StageRender) {
		t.Fatal("ExecutePluginHook marked the stage complete")
	}
	if err := ExecutePluginHook(manager, early, StageWrite); err == nil {
		t.Fatal("ExecutePluginHook ran a hook the plugin does not implement")
	}

	// Render errors are non-critical: they become manager warnings.
	failing := &deprecatedShimPlugin{name: "failing", err: errors.New("boom"), calls: &calls}
	if err := ExecutePluginHook(manager, failing, StageRender); err != nil {
		t.Fatalf("non-critical hook error was returned: %v", err)
	}
	if warnings := manager.Warnings(); len(warnings) != 1 || warnings[0].Plugin != "failing" {
		t.Fatalf("warnings = %v, want one from the failing plugin", warnings)
	}

	if err := manager.MarkStageComplete(StageRender); err != nil {
		t.Fatalf("MarkStageComplete() = %v", err)
	}
	if !manager.HasRun(StageRender) {
		t.Fatal("MarkStageComplete did not record the stage")
	}
	if err := manager.MarkStageComplete("not-a-stage"); err == nil {
		t.Fatal("MarkStageComplete accepted an invalid stage")
	}
}
