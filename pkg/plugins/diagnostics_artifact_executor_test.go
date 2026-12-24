package plugins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/WaylonWalker/markata/pkg/diagnostics"
	"github.com/WaylonWalker/markata/pkg/lifecycle"
)

// The DAG executor was retired in v0.17.0. The artifact keeps its executor
// field and reports "legacy", so machine-readable consumers do not break.
func TestDiagnosticsArtifactPersistsLegacyExecutor(t *testing.T) {
	outputDir := t.TempDir()
	manager := lifecycle.NewManager()
	manager.SetConfig(&lifecycle.Config{ContentDir: t.TempDir(), OutputDir: outputDir, Extra: map[string]interface{}{}})
	manager.RegisterPlugin(NewDiagnosticsArtifactPlugin())
	if err := manager.Run(); err != nil {
		t.Fatalf("Manager.Run() error = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(outputDir, diagnostics.DefaultArtifactPath))
	if err != nil {
		t.Fatalf("read diagnostics artifact: %v", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decode diagnostics artifact: %v", err)
	}
	if got := string(raw["executor"]); got != `"legacy"` {
		t.Fatalf("executor = %s, want \"legacy\"", got)
	}
}
