package cmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestReportGeneratedPageWeight_CollapsesInlineJSFindings(t *testing.T) {
	outputDir := t.TempDir()
	inlineJS := "<script>" + strings.Repeat("x", 30*1024) + "</script>"
	for i := 0; i < 22; i++ {
		dir := filepath.Join(outputDir, fmt.Sprintf("page-%02d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		html := "<html><body>" + inlineJS + "</body></html>"
		if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(html), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// One author-actionable finding: a very large page.
	big := "<html><body>" + strings.Repeat("<p>words</p>", 40*1024) + "</body></html>"
	if err := os.WriteFile(filepath.Join(outputDir, "big.html"), []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}

	stderr := bytes.NewBuffer(nil)
	cmd := &cobra.Command{Use: "build"}
	cmd.SetOut(bytes.NewBuffer(nil))
	cmd.SetErr(stderr)
	currentCmd = cmd
	t.Cleanup(func() { currentCmd = nil })
	previousKB := buildPageWeightHTMLKB
	buildPageWeightHTMLKB = 160
	t.Cleanup(func() { buildPageWeightHTMLKB = previousKB })

	if err := reportGeneratedPageWeight(outputDir, t.TempDir()); err != nil {
		t.Fatalf("reportGeneratedPageWeight() error = %v", err)
	}
	output := stderr.String()
	if got := strings.Count(output, "INLINE_JS_OVER_BUDGET"); got != 0 {
		t.Errorf("inline JS findings printed %d times, want them collapsed:\n%s", got, output)
	}
	if got := strings.Count(output, "inline JS"); got != 1 {
		t.Errorf("inline JS summary lines = %d, want 1:\n%s", got, output)
	}
	if !strings.Contains(output, "22 pages") {
		t.Errorf("inline JS summary does not count the pages:\n%s", output)
	}
	if !strings.Contains(output, "[page-weight:HTML_OVER_BUDGET] big.html") {
		t.Errorf("author-actionable HTML finding missing:\n%s", output)
	}

	// The JSON report keeps every finding.
	report, err := os.ReadFile(filepath.Join(outputDir, ".markata", "page-weight.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(report), `"INLINE_JS_OVER_BUDGET"`); got != 22 {
		t.Errorf("JSON report inline JS findings = %d, want 22", got)
	}
}
