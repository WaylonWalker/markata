package plugins

import (
	"strings"
	"testing"
)

func TestCountUnifiedChanges(t *testing.T) {
	tests := []struct {
		name, patch    string
		added, removed int
		valid          bool
	}{
		{"one replacement", "--- a/file\n+++ b/file\n@@ -1,2 +1,2 @@\n-old\n+new\n context", 1, 1, true},
		{"new file", "@@ -0,0 +1,2 @@\n+first\n+second", 2, 0, true},
		{"multiple hunks", "@@ -1 +1 @@\n-a\n+b\n@@ -4 +4 @@\n-c\n+d", 2, 2, true},
		{"literal header", "@@ -1 +1 @@\n--- value\n+++ value", 1, 1, true},
		{"no newline", "@@ -1 +1 @@\n-a\n\\ No newline at end of file\n+b\n\\ No newline at end of file", 1, 1, true},
		{"truncated", "@@ -1,2 +1 @@\n-a\n+b", 0, 0, false},
		{"extra line", "@@ -1 +1 @@\n-a\n+b\n+extra", 0, 0, false},
		{"no hunk", "--- a/file\n+++ b/file", 0, 0, false},
		{"multi file", "@@ -1 +1 @@\n-a\n+b\ndiff --git a/x b/x\n@@ -1 +1 @@\n-c\n+d", 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			added, removed, valid := countUnifiedChanges(strings.Split(tt.patch, "\n"))
			if added != tt.added || removed != tt.removed || valid != tt.valid {
				t.Fatalf("got (%d, %d, %v), want (%d, %d, %v)", added, removed, valid, tt.added, tt.removed, tt.valid)
			}
		})
	}
}

func TestMarkdownDiffSummary(t *testing.T) {
	source := "::: md-diff\n\n```diff\n@@ -1 +1 @@\n-old\n+new\n```\n\n:::"
	got := renderContainerMarkdown(t, source)
	assertContainerHTMLInOrder(t, got, `class="md-diff"`, `class="md-diff-summary"`, "+1 additions", "−1 deletions", "<pre>")
	for _, invalid := range []string{
		strings.Replace(source, "@@ -1 +1 @@", "@@ -1,2 +1 @@", 1),
		strings.Replace(source, "```diff", "```text", 1),
		strings.Replace(source, "\n:::", "\nAnother paragraph.\n\n:::", 1),
	} {
		if html := renderContainerMarkdown(t, invalid); strings.Contains(html, "md-diff-summary") {
			t.Fatalf("unexpected summary for invalid source: %s", html)
		}
	}
}
