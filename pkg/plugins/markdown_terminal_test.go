package plugins

import (
	"strings"
	"testing"
)

func TestTerminalMetadata(t *testing.T) {
	tests := []struct {
		name, code, duration, wantCode, wantDuration string
	}{
		{"success", "0", "1842", "0", "1842"},
		{"failure", "1", "0", "1", "0"},
		{"maximum", "255", "4294967295", "255", "4294967295"},
		{"missing", "", "", "", ""},
		{"invalid", "-1", "NaN", "", ""},
		{"overflow", "256", "4294967296", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, duration := terminalMetadata(map[string]string{
				"data-exit-code": tt.code, "data-duration-ms": tt.duration,
			})
			if code != tt.wantCode || duration != tt.wantDuration {
				t.Fatalf("got (%q, %q), want (%q, %q)", code, duration, tt.wantCode, tt.wantDuration)
			}
		})
	}
}

func TestTerminalSummaryRendersAuthoredEvidence(t *testing.T) {
	source := "::: md-terminal {data-label=\"Build & test\" data-exit-code=\"1\" data-duration-ms=\"1234\"}\n\n~~~bash\ngo test ./...\n~~~\n\n~~~text\nFAIL\n~~~\n\n:::"
	got := renderContainerMarkdown(t, source)
	assertContainerHTMLInOrder(t, got, `class="md-terminal-summary"`, "Build &amp; test", `class="md-terminal-nonzero"`, "Exit 1", "1234 ms", "<pre>", "go test ./...", "<pre>", "FAIL")
	if strings.Contains(got, "md-terminal-zero") {
		t.Fatalf("nonzero exit rendered as zero: %s", got)
	}
	for _, source := range []string{
		"::: md-terminal {data-exit-code=\"nope\"}\n\nOutput\n\n:::",
		"::: md-card {data-exit-code=\"0\"}\n\nOutput\n\n:::",
	} {
		html := renderContainerMarkdown(t, source)
		if strings.Contains(html, "Exit 0") || strings.Contains(html, "md-terminal-zero") {
			t.Fatalf("unexpected status: %s", html)
		}
	}
}
