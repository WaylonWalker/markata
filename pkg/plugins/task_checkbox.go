package plugins

import (
	"html"
	"strings"

	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// taskCheckBoxLabelLimit caps the accessible name of a task-list checkbox.
// It matches the limit markdown-checklists.js uses for interactive lists.
const taskCheckBoxLabelLimit = 160

// accessibleTaskListExtension renders GFM task-list checkboxes with an
// aria-label taken from the item text. Goldmark's renderer emits a bare
// <input disabled type="checkbox">, which has no accessible name, so screen
// readers announce "checkbox, not checked" with no hint of the task
// (WCAG 4.1.2; axe "label", critical). The markup is otherwise identical to
// Goldmark's, so md-checklist enhancement and existing styles still apply
// (spec/spec/MARKDOWN.md).
type accessibleTaskListExtension struct{}

// Extend registers the renderer ahead of Goldmark's TaskList renderer
// (priority 500; lower values take precedence).
func (e *accessibleTaskListExtension) Extend(m goldmark.Markdown) {
	m.Renderer().AddOptions(renderer.WithNodeRenderers(
		util.Prioritized(&taskCheckBoxRenderer{}, 400),
	))
}

// taskCheckBoxRenderer renders extast.TaskCheckBox nodes.
type taskCheckBoxRenderer struct{}

// RegisterFuncs implements renderer.NodeRenderer.
func (r *taskCheckBoxRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(extast.KindTaskCheckBox, r.render)
}

func (r *taskCheckBoxRenderer) render(w util.BufWriter, source []byte, node gast.Node, entering bool) (gast.WalkStatus, error) {
	if !entering {
		return gast.WalkContinue, nil
	}
	box, ok := node.(*extast.TaskCheckBox)
	if !ok {
		return gast.WalkContinue, nil
	}
	var b strings.Builder
	if box.IsChecked {
		b.WriteString(`<input checked="" disabled="" type="checkbox"`)
	} else {
		b.WriteString(`<input disabled="" type="checkbox"`)
	}
	if label := taskCheckBoxLabel(box, source); label != "" {
		b.WriteString(` aria-label="`)
		b.WriteString(html.EscapeString(label))
		b.WriteString(`"`)
	}
	b.WriteString("> ")
	if _, err := w.WriteString(b.String()); err != nil {
		return gast.WalkStop, err
	}
	return gast.WalkContinue, nil
}

// taskCheckBoxLabel returns the plain text that follows the checkbox in its
// list item's first block, with whitespace collapsed and capped at
// taskCheckBoxLabelLimit runes.
func taskCheckBoxLabel(box *extast.TaskCheckBox, source []byte) string {
	var b strings.Builder
	for sibling := box.NextSibling(); sibling != nil; sibling = sibling.NextSibling() {
		writeInlineText(&b, sibling, source)
	}
	// Source text keeps Markdown's entities ("&amp;", typographer "&rsquo;"),
	// so decode them once; render() escapes the label again for the attribute.
	label := strings.Join(strings.Fields(html.UnescapeString(b.String())), " ")
	if runes := []rune(label); len(runes) > taskCheckBoxLabelLimit {
		label = strings.TrimSpace(string(runes[:taskCheckBoxLabelLimit]))
	}
	return label
}

// writeInlineText appends the visible text of an inline node and its
// children. Raw HTML is skipped; soft and hard line breaks become spaces.
func writeInlineText(b *strings.Builder, node gast.Node, source []byte) {
	switch n := node.(type) {
	case *gast.Text:
		b.Write(n.Segment.Value(source))
		if n.SoftLineBreak() || n.HardLineBreak() {
			b.WriteByte(' ')
		}
		return
	case *gast.String:
		b.Write(n.Value)
		return
	case *gast.AutoLink:
		b.Write(n.Label(source))
		return
	case *gast.RawHTML:
		return
	}
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		writeInlineText(b, child, source)
	}
}
