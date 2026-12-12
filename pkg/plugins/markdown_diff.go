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

// countUnifiedChanges validates hunk lengths before returning counts.
// It never interprets or applies the patch.
func countUnifiedChanges(lines []string) (added, removed int, valid bool) {
	if len(lines) > maxMarkdownDiffLines {
		return 0, 0, false
	}
	var oldRemaining, newRemaining int
	seenHunk := false
	for _, raw := range lines {
		line := strings.TrimSuffix(strings.TrimSuffix(raw, "\n"), "\r")
		if strings.HasPrefix(line, "@@") {
			if oldRemaining != 0 || newRemaining != 0 {
				return 0, 0, false
			}
			var ok bool
			oldRemaining, newRemaining, ok = parseUnifiedHunk(line)
			if !ok {
				return 0, 0, false
			}
			seenHunk = true
			continue
		}
		if !seenHunk {
			if !isUnifiedDiffMetadata(line) {
				return 0, 0, false
			}
			continue
		}
		if line == `\ No newline at end of file` {
			continue
		}
		if line == "" {
			return 0, 0, false
		}
		switch line[0] {
		case ' ':
			oldRemaining--
			newRemaining--
		case '+':
			newRemaining--
			added++
		case '-':
			oldRemaining--
			removed++
		default:
			return 0, 0, false
		}
		if oldRemaining < 0 || newRemaining < 0 {
			return 0, 0, false
		}
	}
	if !seenHunk || oldRemaining != 0 || newRemaining != 0 {
		return 0, 0, false
	}
	return added, removed, true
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
	_, _ = w.WriteString(`<p class="md-diff-summary"><span class="md-diff-added">+` +
		strconv.Itoa(added) + ` additions</span><span class="md-diff-removed">−` +
		strconv.Itoa(removed) + ` deletions</span></p>` + "\n")
}
