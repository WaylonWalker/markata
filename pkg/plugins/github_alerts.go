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

	// Collect the inline nodes on the marker line. Every one must end on
	// that line; a node continuing onto the next line cannot be split.
	var markerNodes []ast.Node
	for child := para.FirstChild(); child != nil; child = child.NextSibling() {
		start, stop, ok := inlineSourceRange(child)
		if !ok {
			return
		}
		if start >= markerLine.Stop {
			break
		}
		if stop > markerLine.Stop {
			return
		}
		markerNodes = append(markerNodes, child)
	}

	alertType := strings.ToLower(string(match[1]))
	title := strings.TrimSpace(string(match[2]))
	if title == "" {
		title = githubAlertTitles[alertType]
	}
	admonition := NewAdmonition(alertType, html.EscapeString(title), false, false, "")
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

// inlineSourceRange returns the source span covered by an inline node's text.
func inlineSourceRange(node ast.Node) (start, stop int, ok bool) {
	start, stop = -1, -1
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) { //nolint:errcheck // callback always returns a nil error
		if !entering {
			return ast.WalkContinue, nil
		}
		var segments []text.Segment
		switch value := n.(type) {
		case *ast.Text:
			segments = []text.Segment{value.Segment}
		case *ast.RawHTML:
			for i := 0; i < value.Segments.Len(); i++ {
				segments = append(segments, value.Segments.At(i))
			}
		}
		for _, segment := range segments {
			if start < 0 || segment.Start < start {
				start = segment.Start
			}
			if segment.Stop > stop {
				stop = segment.Stop
			}
		}
		return ast.WalkContinue, nil
	})
	return start, stop, start >= 0
}
