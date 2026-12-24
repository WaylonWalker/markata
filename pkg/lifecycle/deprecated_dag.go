package lifecycle

import "fmt"

// This file keeps the exported API that the experimental DAG executor used.
// The executor was retired in v0.17.0; these identifiers remain so that Go
// code importing pkg/lifecycle keeps compiling. They are thin wrappers over
// the normal lifecycle and will be removed in a future release.

// BuildExecutorDAG identified the experimental DAG executor.
//
// Deprecated: The DAG executor was retired in v0.17.0 and this constant will be
// removed in a future release. It is still accepted by BuildExecutor.Valid and
// Manager.SetBuildExecutor, which map it to BuildExecutorLegacy.
const BuildExecutorDAG BuildExecutor = "dag"

// SetBuildExecutor used to select the build executor.
//
// Deprecated: Since v0.17.0 the normal lifecycle is the only executor, and this
// method will be removed in a future release. It returns an error for an
// unknown executor and otherwise does nothing: BuildExecutorDAG is accepted and
// builds still report BuildExecutorLegacy.
func (m *Manager) SetBuildExecutor(executor BuildExecutor) error {
	if m == nil {
		return fmt.Errorf("lifecycle: manager is nil")
	}
	if !executor.Valid() {
		return fmt.Errorf("lifecycle: unsupported build executor %q", executor)
	}
	return nil
}

// SortPluginsByPriority returns a stable priority-ordered copy of plugins for
// stage, using the same order as the normal lifecycle.
//
// Deprecated: This scheduler hook served the DAG executor, which was retired in
// v0.17.0. It will be removed in a future release.
func SortPluginsByPriority(plugins []Plugin, stage Stage) []Plugin {
	return sortPluginsByPriority(plugins, stage)
}

// PluginSupportsStage reports whether plugin implements the hook interface for
// stage.
//
// Deprecated: This scheduler hook served the DAG executor, which was retired in
// v0.17.0. It will be removed in a future release.
func PluginSupportsStage(plugin Plugin, stage Stage) bool {
	if plugin == nil {
		return false
	}
	switch stage {
	case StageConfigure:
		_, ok := plugin.(ConfigurePlugin)
		return ok
	case StageValidate:
		_, ok := plugin.(ValidatePlugin)
		return ok
	case StageGlob:
		_, ok := plugin.(GlobPlugin)
		return ok
	case StageLoad:
		_, ok := plugin.(LoadPlugin)
		return ok
	case StageTransform:
		_, ok := plugin.(TransformPlugin)
		return ok
	case StageRender:
		_, ok := plugin.(RenderPlugin)
		return ok
	case StageCollect:
		_, ok := plugin.(CollectPlugin)
		return ok
	case StageWrite:
		_, ok := plugin.(WritePlugin)
		return ok
	case StageCleanup:
		_, ok := plugin.(CleanupPlugin)
		return ok
	default:
		return false
	}
}

// ExecutePluginHook runs one plugin's hook for stage with the normal
// lifecycle's error severity, warning collection and timing. A critical error
// is returned as a *HookError; a non-critical error is recorded as a manager
// warning. It does not mark the stage complete.
//
// Deprecated: This scheduler hook served the DAG executor, which was retired in
// v0.17.0. It will be removed in a future release. Use Manager.Run or
// Manager.RunTo.
func ExecutePluginHook(m *Manager, plugin Plugin, stage Stage) error {
	if m == nil {
		return fmt.Errorf("lifecycle: manager is nil")
	}
	if plugin == nil {
		return fmt.Errorf("lifecycle: plugin is nil")
	}
	if !IsValidStage(stage) {
		return fmt.Errorf("lifecycle: invalid stage %q", stage)
	}
	if !PluginSupportsStage(plugin, stage) {
		return fmt.Errorf("lifecycle: plugin %q does not support stage %s", plugin.Name(), stage)
	}

	m.mu.Lock()
	m.currentStage = stage
	m.mu.Unlock()

	hookErrors := executeHooks(m, stage, []Plugin{plugin},
		func(p Plugin) (Plugin, bool) { return p, true },
		func(p Plugin) error { return runPluginStageHook(m, p, stage) },
	)
	for _, hookErr := range hookErrors.Errors {
		if hookErr.Critical {
			return hookErr
		}
		m.mu.Lock()
		m.warnings = append(m.warnings, hookErr)
		m.mu.Unlock()
	}
	return nil
}

// runPluginStageHook calls plugin's hook for stage.
func runPluginStageHook(m *Manager, plugin Plugin, stage Stage) error {
	switch stage {
	case StageConfigure:
		if hook, ok := plugin.(ConfigurePlugin); ok {
			return hook.Configure(m)
		}
	case StageValidate:
		if hook, ok := plugin.(ValidatePlugin); ok {
			return hook.Validate(m)
		}
	case StageGlob:
		if hook, ok := plugin.(GlobPlugin); ok {
			return hook.Glob(m)
		}
	case StageLoad:
		if hook, ok := plugin.(LoadPlugin); ok {
			return hook.Load(m)
		}
	case StageTransform:
		if hook, ok := plugin.(TransformPlugin); ok {
			return hook.Transform(m)
		}
	case StageRender:
		if hook, ok := plugin.(RenderPlugin); ok {
			return hook.Render(m)
		}
	case StageCollect:
		if hook, ok := plugin.(CollectPlugin); ok {
			return hook.Collect(m)
		}
	case StageWrite:
		if hook, ok := plugin.(WritePlugin); ok {
			return hook.Write(m)
		}
	case StageCleanup:
		if hook, ok := plugin.(CleanupPlugin); ok {
			return hook.Cleanup(m)
		}
	}
	return fmt.Errorf("lifecycle: plugin %q does not support stage %s", plugin.Name(), stage)
}

// MarkStageComplete records stage as completed without running its hooks.
//
// Deprecated: Alternate executors called this after running a stage
// themselves. The DAG executor was retired in v0.17.0, and this method will be
// removed in a future release. Use Manager.Run or Manager.RunTo.
func (m *Manager) MarkStageComplete(stage Stage) error {
	if m == nil {
		return fmt.Errorf("lifecycle: manager is nil")
	}
	if !IsValidStage(stage) {
		return fmt.Errorf("lifecycle: invalid stage %q", stage)
	}

	m.mu.Lock()
	m.currentStage = stage
	m.stagesRun[stage] = true
	m.mu.Unlock()
	return nil
}
