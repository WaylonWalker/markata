package lifecycle

// BuildExecutor identifies the engine responsible for a build. Benchmark JSON
// and the diagnostics artifact report it in their "executor" field.
type BuildExecutor string

// BuildExecutorLegacy is the normal lifecycle executor. It is the only build
// executor since the experimental DAG executor was retired in v0.17.0; the
// identity keeps the value "legacy" so machine-readable consumers do not break.
const BuildExecutorLegacy BuildExecutor = "legacy"

// Valid reports whether the executor is an accepted build engine identity.
// The retired BuildExecutorDAG is still accepted for compatibility; builds map
// it to BuildExecutorLegacy.
func (executor BuildExecutor) Valid() bool {
	return executor == BuildExecutorLegacy || executor == BuildExecutorDAG
}

// BuildExecutor returns the executor that runs this manager's builds, which is
// always the normal lifecycle executor.
func (m *Manager) BuildExecutor() BuildExecutor {
	return BuildExecutorLegacy
}
