package plugins

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

// Count only lines inside a well-formed unified hunk, not ---/+++ file headers.
// This deliberately supports one file per container; ordinary diff fences
// remain the fallback for malformed, combined, or multi-file patches.
var unifiedHunkHeader = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@(?: .*)?$`)

const maxMarkdownDiffLines = 10000

func hunkCount(value string) (int, bool) {
	if value == "" {
		return 1, true
	}
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= 0 && n <= maxMarkdownDiffLines
}

// isUnifiedDiffMetadata recognizes the pre-hunk headers of a single-file patch.
// Rename, copy, similarity and mode headers are deliberately not recognized:
// such patches render without a summary.
func isUnifiedDiffMetadata(line string) bool {
	if line == "" {
		return true
	}
	for _, prefix := range []string{
		"diff --git ", "index ", "--- ", "+++ ", "new file mode ", "deleted file mode ",
	} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

func parseUnifiedHunk(line string) (oldLines, newLines int, valid bool) {
	match := unifiedHunkHeader.FindStringSubmatch(line)
	if match == nil {
		return 0, 0, false
	}
	oldCount, oldOK := hunkCount(match[1])
	newCount, newOK := hunkCount(match[2])
	return oldCount, newCount, oldOK && newOK
}

// unifiedHunkCounter tracks the lines a unified hunk still expects and the
// changes counted so far.
type unifiedHunkCounter struct {
	oldRemaining, newRemaining int
	added, removed             int
}

func (c *unifiedHunkCounter) complete() bool {
	return c.oldRemaining == 0 && c.newRemaining == 0
}

// line consumes one hunk body line and reports whether it is valid.
func (c *unifiedHunkCounter) line(line string) bool {
	if line == `\ No newline at end of file` {
		return true
	}
	if line == "" {
		// Editors and Markdown tooling often strip the single space of a
		// blank context line. Like git apply and GNU patch, read it as
		// context while the hunk still expects lines; ignore blank lines
		// once the hunk is complete (trailing or between hunks).
		if c.complete() {
			return true
		}
		line = " "
	}
	switch line[0] {
	case ' ':
		c.oldRemaining--
		c.newRemaining--
	case '+':
		c.newRemaining--
		c.added++
	case '-':
		c.oldRemaining--
		c.removed++
	default:
		return false
	}
	return c.oldRemaining >= 0 && c.newRemaining >= 0
}

// countUnifiedChanges validates hunk lengths before returning counts.
// It never interprets or applies the patch.
func countUnifiedChanges(lines []string) (added, removed int, valid bool) {
	if len(lines) > maxMarkdownDiffLines {
		return 0, 0, false
	}
	var counter unifiedHunkCounter
	seenHunk := false
	for _, raw := range lines {
		line := strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
		switch {
		case strings.HasPrefix(line, "@@"):
			if !counter.complete() {
				return 0, 0, false
			}
			var ok bool
			counter.oldRemaining, counter.newRemaining, ok = parseUnifiedHunk(line)
			if !ok {
				return 0, 0, false
			}
			seenHunk = true
		case !seenHunk:
			if !isUnifiedDiffMetadata(line) {
				return 0, 0, false
			}
		case !counter.line(line):
			return 0, 0, false
		}
	}
	if !seenHunk || !counter.complete() {
		return 0, 0, false
	}
	return counter.added, counter.removed, true
}

// renderDiffSummary adds a static, accessible summary above the original
// highlighted fence; existing copy controls still copy the original patch.
//
//nolint:errcheck // Goldmark owns the writer lifecycle.
func (r *containerHTMLRenderer) renderDiffSummary(w util.BufWriter, source []byte, container *Container) {
	if !slices.Contains(container.Classes, "md-diff") {
		return
	}
	fence, ok := container.FirstChild().(*ast.FencedCodeBlock)
	if !ok || fence.NextSibling() != nil || string(fence.Language(source)) != "diff" ||
		fence.Lines().Len() > maxMarkdownDiffLines {
		return
	}
	lines := make([]string, 0, fence.Lines().Len())
	for i := 0; i < fence.Lines().Len(); i++ {
		line := fence.Lines().At(i)
		lines = append(lines, string(line.Value(source)))
	}
	added, removed, valid := countUnifiedChanges(lines)
	if !valid {
		return
	}
	// The visually hidden separator keeps the two counts apart where CSS is
	// absent (feeds, reader views, plain-text copies) and for screen readers.
	_, _ = w.WriteString(`<p class="md-diff-summary"><span class="md-diff-added">+` +
		pluralCount(added, "addition", "additions") + `</span><span class="visually-hidden">, </span><span class="md-diff-removed">−` +
		pluralCount(removed, "deletion", "deletions") + `</span></p>` + "\n")
}

func pluralCount(n int, singular, plural string) string {
	if n == 1 {
		return "1 " + singular
	}
	return strconv.Itoa(n) + " " + plural
}
