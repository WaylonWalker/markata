package plugins

import (
	"strconv"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestCountUnifiedChanges_Patches(t *testing.T) {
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
		{"stripped blank context line", "@@ -1,4 +1,4 @@\n a\n\n-b\n+c\n d", 1, 1, true},
		{"trailing blank lines", "@@ -1 +1 @@\n-a\n+b\n\n\n", 1, 1, true},
		{"blank line between hunks", "@@ -1 +1 @@\n-a\n+b\n\n@@ -4 +4 @@\n-c\n+d", 2, 2, true},
		{"CRLF line endings", "--- a/file\r\n+++ b/file\r\n@@ -1,2 +1,2 @@\r\n-old\r\n+new\r\n context\r\n", 1, 1, true},
		{"blank line with one side complete", "@@ -1,2 +1 @@\n+x\n\n", 0, 0, false},
		{"truncated", "@@ -1,2 +1 @@\n-a\n+b", 0, 0, false},
		{"extra line", "@@ -1 +1 @@\n-a\n+b\n+extra", 0, 0, false},
		{"no hunk", "--- a/file\n+++ b/file", 0, 0, false},
		{"multi file", "@@ -1 +1 @@\n-a\n+b\ndiff --git a/x b/x\n@@ -1 +1 @@\n-c\n+d", 0, 0, false},
		{"rename headers", "diff --git a/x b/y\nsimilarity index 90%\nrename from x\nrename to y\n@@ -1 +1 @@\n-a\n+b", 0, 0, false},
		{"mode headers", "diff --git a/x b/x\nold mode 100644\nnew mode 100755\n@@ -1 +1 @@\n-a\n+b", 0, 0, false},
		{"oversized", "@@ -1 +1 @@\n-a\n+b" + strings.Repeat("\n", maxMarkdownDiffLines), 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Goldmark hands the renderer lines that keep their terminators.
			lines := strings.SplitAfter(tt.patch, "\n")
			added, removed, valid := countUnifiedChanges(lines)
			if added != tt.added || removed != tt.removed || valid != tt.valid {
				t.Fatalf("got (%d, %d, %v), want (%d, %d, %v)", added, removed, valid, tt.added, tt.removed, tt.valid)
			}
		})
	}
}

func TestMarkdownDiffSummary_Rendering(t *testing.T) {
	source := "::: md-diff\n\n```diff\n@@ -1 +1 @@\n-old\n+new\n```\n\n:::"
	got := renderContainerMarkdown(t, source)
	assertContainerHTMLInOrder(t, got, `class="md-diff"`,
		`<p class="md-diff-summary"><span class="md-diff-added">+1 addition</span><span class="visually-hidden">, </span><span class="md-diff-removed">−1 deletion</span></p>`,
		"<pre>")

	plural := renderContainerMarkdown(t, "::: md-diff\n\n```diff\n@@ -1,2 +1,3 @@\n-a\n+b\n+c\n+d\n-e\n```\n\n:::")
	if !strings.Contains(plural, ">+3 additions<") || !strings.Contains(plural, ">−2 deletions<") {
		t.Fatalf("plural counts: %s", plural)
	}
	zero := renderContainerMarkdown(t, "::: md-diff\n\n```diff\n@@ -0,0 +1 @@\n+a\n```\n\n:::")
	if !strings.Contains(zero, ">−0 deletions<") {
		t.Fatalf("zero count: %s", zero)
	}

	crlf := renderContainerMarkdown(t, strings.ReplaceAll(source, "\n", "\r\n"))
	if !strings.Contains(crlf, ">+1 addition<") {
		t.Fatalf("CRLF patch lost its summary: %s", crlf)
	}

	oversized := "::: md-diff\n\n```diff\n@@ -1 +1 @@\n-a\n+b\n" + strings.Repeat("\n", maxMarkdownDiffLines) + "```\n\n:::"
	for name, invalid := range map[string]string{
		"bad hunk length":  strings.Replace(source, "@@ -1 +1 @@", "@@ -1,2 +1 @@", 1),
		"not a diff fence": strings.Replace(source, "```diff", "```text", 1),
		"extra content":    strings.Replace(source, "\n:::", "\nAnother paragraph.\n\n:::", 1),
		"oversized":        oversized,
		"rename metadata":  strings.Replace(source, "```diff\n", "```diff\nrename from a\nrename to b\n", 1),
	} {
		if html := renderContainerMarkdown(t, invalid); strings.Contains(html, "md-diff-summary") {
			t.Fatalf("%s: unexpected summary: %s", name, html)
		}
	}
}

func TestMarkdownDiffSummary_FenceOutputUnchanged(t *testing.T) {
	fence := "```diff title=\"deployment.yaml\"\n@@ -1,2 +1,3 @@\n spec:\n-  replicas: 1\n+  replicas: 3\n+  minReadySeconds: 10\n```\n"
	render := func(content string) string {
		t.Helper()
		post := &models.Post{Path: "posts/diff.md", Content: content}
		if err := NewRenderMarkdownPlugin().renderPost(post); err != nil {
			t.Fatal(err)
		}
		return post.ArticleHTML
	}
	plain := strings.TrimSpace(render(fence))
	wrapped := render("::: md-diff\n\n" + fence + "\n:::\n")
	if !strings.Contains(wrapped, "md-diff-summary") {
		t.Fatalf("missing summary: %s", wrapped)
	}
	if !strings.Contains(wrapped, plain) {
		t.Fatalf("fence HTML changed inside md-diff.\nplain:\n%s\nwrapped:\n%s", plain, wrapped)
	}
	if strings.Count(wrapped, strconv.Quote("deployment.yaml")) != strings.Count(plain, strconv.Quote("deployment.yaml")) {
		t.Fatalf("title rendered a different number of times: %s", wrapped)
	}
}
