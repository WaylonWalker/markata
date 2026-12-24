package plugins

import (
	"slices"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/util"
)

// terminalMetadata accepts only explicit, bounded, nonnegative integer values.
// Missing or malformed metadata never becomes a successful exit by default.
func terminalMetadata(attrs map[string]string) (exit, elapsed string) {
	if n, err := strconv.ParseUint(attrs["data-exit-code"], 10, 8); err == nil {
		exit = strconv.FormatUint(n, 10)
	}
	if n, err := strconv.ParseUint(attrs["data-duration-ms"], 10, 32); err == nil {
		elapsed = strconv.FormatUint(n, 10)
	}
	return exit, elapsed
}

// renderTerminalSummary presents authored evidence without executing commands.
// The Markdown body, including separate command and output fences, is unchanged.
//
//nolint:errcheck // Goldmark owns the writer lifecycle.
func (r *containerHTMLRenderer) renderTerminalSummary(w util.BufWriter, container *Container) {
	if !slices.Contains(container.Classes, "md-terminal") {
		return
	}
	label := strings.TrimSpace(container.ExtraAttrs["data-label"])
	if label == "" {
		label = "Terminal transcript"
	}
	exit, elapsed := terminalMetadata(container.ExtraAttrs)
	_, _ = w.WriteString(`<div class="md-terminal-summary"><strong>` + escapeHTMLAttr(label) + "</strong>")
	if exit != "" {
		status := "md-terminal-nonzero"
		if exit == "0" {
			status = "md-terminal-zero"
		}
		_, _ = w.WriteString(`<span class="` + status + `">Exit ` + exit + "</span>")
	}
	if elapsed != "" {
		_, _ = w.WriteString(`<span class="md-terminal-duration">` + elapsed + " ms</span>")
	}
	_, _ = w.WriteString("</div>\n")
}
