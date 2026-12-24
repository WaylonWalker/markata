package lifecycle

import "testing"

func TestBuildExecutor_AlwaysLegacy(t *testing.T) {
	if got := NewManager().BuildExecutor(); got != BuildExecutorLegacy {
		t.Fatalf("BuildExecutor() = %q, want %q", got, BuildExecutorLegacy)
	}
	var manager *Manager
	if got := manager.BuildExecutor(); got != BuildExecutorLegacy {
		t.Fatalf("nil manager BuildExecutor() = %q, want %q", got, BuildExecutorLegacy)
	}
}

func TestBuildExecutor_Valid(t *testing.T) {
	for _, test := range []struct {
		executor BuildExecutor
		want     bool
	}{
		{BuildExecutorLegacy, true},
		{BuildExecutorDAG, true},
		{"", false},
		{"parallel-magic", false},
	} {
		if got := test.executor.Valid(); got != test.want {
			t.Errorf("BuildExecutor(%q).Valid() = %v, want %v", test.executor, got, test.want)
		}
	}
}
