package plugins

import (
	"html"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// githubAlertMarker matches the first line of a GitHub-style alert blockquote:
//
//	> [!NOTE]
//	> [!WARNING] Optional title
//
// Group 1 is the alert type and group 2 an optional title (an Obsidian-style
// extension; GitHub itself ignores text after the marker).
var githubAlertMarker = regexp.MustCompile(`(?i)^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\][ \t]*(.*?)[ \t]*$`)

// githubAlertTitles are the default titles for each supported alert type.
var githubAlertTitles = map[string]string{
	"note":      "Note",
	"tip":       "Tip",
	"important": "Important",
	"warning":   "Warning",
	"caution":   "Caution",
}

// githubAlertTransformer converts GitHub alert blockquotes into Admonition
// nodes so they share admonition markup, classes, and styling.
type githubAlertTransformer struct{}

// Transform implements parser.ASTTransformer.
func (t *githubAlertTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	var quotes []*ast.Blockquote
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) { //nolint:errcheck // callback always returns a nil error
		if quote, ok := n.(*ast.Blockquote); ok && entering {
			quotes = append(quotes, quote)
		}
		return ast.WalkContinue, nil
	})
	for _, quote := range quotes {
		convertGitHubAlert(quote, source)
	}
}

// convertGitHubAlert replaces quote with an admonition when its first
// paragraph line is an alert marker. Anything it cannot convert safely,
// such as inline markup spanning the marker line, stays a blockquote.
func convertGitHubAlert(quote *ast.Blockquote, source []byte) {
	para, ok := quote.FirstChild().(*ast.Paragraph)
	if !ok || para.Lines().Len() == 0 {
		return
	}
	markerLine := para.Lines().At(0)
	match := githubAlertMarker.FindSubmatch([]byte(strings.TrimSpace(string(markerLine.Value(source)))))
	if match == nil {
		return
	}

	// The marker line ends at the first inline line break. Goldmark ends each
	// source line with a Text node flagged as a soft or hard line break, so this
	// works whatever node types (typographer, links, raw HTML) the line holds.
	markerNodes, ok := githubAlertMarkerNodes(para)
	if !ok {
		return
	}

	alertType := strings.ToLower(string(match[1]))
	title := strings.TrimSpace(string(match[2]))
	if title == "" {
		title = githubAlertTitles[alertType]
	}
	admonition := NewAdmonition(alertType, html.EscapeString(title), false, false, "")
	admonition.Alert = true
	admonition.Lines().Append(markerLine)

	for _, node := range markerNodes {
		para.RemoveChild(para, node)
	}
	if para.FirstChild() == nil {
		quote.RemoveChild(quote, para)
	}
	parent := quote.Parent()
	if parent == nil {
		return
	}
	for child := quote.FirstChild(); child != nil; {
		next := child.NextSibling()
		admonition.AppendChild(admonition, child)
		child = next
	}
	parent.ReplaceChild(parent, quote, admonition)
}

// githubAlertMarkerNodes returns the paragraph's inline children on its first
// line. It reports false when markup starting on that line continues onto the
// next one, because such a node cannot be split.
func githubAlertMarkerNodes(para *ast.Paragraph) ([]ast.Node, bool) {
	var nodes []ast.Node
	for child := para.FirstChild(); child != nil; child = child.NextSibling() {
		nodes = append(nodes, child)
		if textNode, isText := child.(*ast.Text); isText {
			if textNode.SoftLineBreak() || textNode.HardLineBreak() {
				return nodes, true
			}
			continue
		}
		if containsLineBreak(child) {
			return nil, false
		}
	}
	// A single-line paragraph is all marker line.
	return nodes, true
}

// containsLineBreak reports whether any text inside node ends a source line.
func containsLineBreak(node ast.Node) bool {
	found := false
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) { //nolint:errcheck // callback always returns a nil error
		if textNode, isText := n.(*ast.Text); entering && isText && (textNode.SoftLineBreak() || textNode.HardLineBreak()) {
			found = true
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}
