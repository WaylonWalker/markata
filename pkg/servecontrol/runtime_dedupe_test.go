package servecontrol

import "testing"

func TestRuntimeDeduplicatesEquivalentLogDiagnostics(t *testing.T) {
	runtime := NewRuntime()
	jobID := runtime.QueueJob(JobSpec{Name: "build", Type: "build"})
	otherJobID := runtime.QueueJob(JobSpec{Name: "other", Type: "build"})

	runtime.AddLog(LogEntry{Level: "warning", Message: " warning: missing   title ", JobID: jobID})
	runtime.AddDiagnostic(Diagnostic{Code: "serve.log_warning", Severity: "warning", Message: " warning: missing   title ", JobID: jobID})
	runtime.AddDiagnostic(Diagnostic{Code: "frontmatter.invalid_title", Severity: "warning", Message: "missing title", File: "one.md", Line: 4, JobID: jobID})
	runtime.AddDiagnostic(Diagnostic{Code: "frontmatter.invalid_title", Severity: "warning", Message: "missing title", File: "two.md", Line: 7, JobID: jobID})
	runtime.AddDiagnostic(Diagnostic{Code: "serve.log_warning", Severity: "warning", Message: "another warning", JobID: jobID})
	runtime.AddDiagnostic(Diagnostic{Code: "serve.log_warning", Severity: "warning", Message: "missing title", JobID: otherJobID})

	snapshot := runtime.Snapshot()
	if len(snapshot.Diagnostics) != 4 {
		t.Fatalf("inbox diagnostics = %+v", snapshot.Diagnostics)
	}
	if len(snapshot.Jobs[0].Diagnostics) != 3 {
		t.Fatalf("first job diagnostics = %+v", snapshot.Jobs[0].Diagnostics)
	}
	if len(snapshot.Jobs[1].Diagnostics) != 1 {
		t.Fatalf("other job diagnostic was incorrectly deduplicated: %+v", snapshot.Jobs[1].Diagnostics)
	}
	if len(snapshot.Logs) != 1 || len(snapshot.Jobs[0].Logs) != 1 {
		t.Fatalf("source log should remain visible, logs=%+v job logs=%+v", snapshot.Logs, snapshot.Jobs[0].Logs)
	}
}

func TestRuntimeSessionDiagnosticsDeduplicateAcrossRebuilds(t *testing.T) {
	runtime := NewRuntime()
	issues := []Diagnostic{
		{Code: "frontmatter.parse_error", Severity: "error", Message: "bad yaml", File: "posts/a.md", Line: 2, Column: 1},
		{Code: "missing-alt-text", Severity: "warning", Message: "image link missing alt text", File: "posts/b.md", Line: 9, Column: 3},
		{Code: "serve.plugin_warning", Severity: "warning", Message: "images: already exists"},
	}
	var lastJob string
	for build := 0; build < 5; build++ {
		lastJob = runtime.QueueJob(JobSpec{Name: "build", Type: "build"})
		for _, issue := range issues {
			issue.JobID = lastJob
			runtime.AddDiagnostic(issue)
		}
	}

	snapshot := runtime.Snapshot()
	if len(snapshot.Diagnostics) != len(issues) {
		t.Fatalf("session diagnostics = %d, want %d unique issues: %+v", len(snapshot.Diagnostics), len(issues), snapshot.Diagnostics)
	}
	for _, diagnostic := range snapshot.Diagnostics {
		if diagnostic.JobID != lastJob {
			t.Errorf("diagnostic %q job = %q, want latest job %q", diagnostic.Code, diagnostic.JobID, lastJob)
		}
	}
	for i := range snapshot.Jobs {
		if got := len(snapshot.Jobs[i].Diagnostics); got != len(issues) {
			t.Errorf("job %s diagnostics = %d, want %d (per-job history is kept)", snapshot.Jobs[i].ID, got, len(issues))
		}
	}

	// A changed message or location is a different issue.
	runtime.AddDiagnostic(Diagnostic{Code: "frontmatter.parse_error", Severity: "error", Message: "bad yaml", File: "posts/a.md", Line: 3, Column: 1, JobID: lastJob})
	if got := len(runtime.Snapshot().Diagnostics); got != len(issues)+1 {
		t.Fatalf("session diagnostics after a new location = %d, want %d", got, len(issues)+1)
	}
}
