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
var unifiedHunkHeader = regexp.MustCompile(`^@@ -[0-9]+(?:,([0-9]+))? \+[0-9]+(?:,([0-9]+))? @@(?: .*)?$`)

const maxMarkdownDiffLines = 10000

func hunkCount(value string) (int, bool) {
	if value == "" {
		return 1, true
	}
	n, err := strconv.Atoi(value)
	return n, err == nil && n >= 0 && n <= maxMarkdownDiffLines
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
			match := unifiedHunkHeader.FindStringSubmatch(line)
			if match == nil {
				return 0, 0, false
			}
			var ok bool
			oldRemaining, ok = hunkCount(match[1])
			if !ok {
				return 0, 0, false
			}
			newRemaining, ok = hunkCount(match[2])
			if !ok {
				return 0, 0, false
			}
			seenHunk = true
			continue
		}
		if !seenHunk {
			// Git and traditional unified diff metadata, before the first hunk.
			if line == "" || strings.HasPrefix(line, "diff --git ") ||
				strings.HasPrefix(line, "index ") || strings.HasPrefix(line, "--- ") ||
				strings.HasPrefix(line, "+++ ") || strings.HasPrefix(line, "new file mode ") ||
				strings.HasPrefix(line, "deleted file mode ") {
				continue
			}
			return 0, 0, false
		}
		if line == `\ No newline at end of file` {
			continue
		}
		if len(line) == 0 {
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
