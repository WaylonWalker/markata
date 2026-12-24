package plugins

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"regexp"
	"strconv"
	"strings"
)

// Native Mermaid SVGs are images to assistive technology. Each one needs an
// accessible name, and its internal ids (arrow markers, clip paths) must not
// collide with another diagram on the same page.

const (
	mermaidA11yMaxLabels      = 6
	mermaidA11yMaxSummaryRune = 160
)

var (
	mermaidFenceTitleAttr = regexp.MustCompile(`^<pre><code class="language-mermaid"[^>]*\sdata-title="([^"]*)"`)
	mermaidSVGRootTag     = regexp.MustCompile(`<svg\b[^>]*>`)
	mermaidSVGTitle       = regexp.MustCompile(`(?s)<title(\s[^>]*)?>(.*?)</title>`)
	mermaidSVGDesc        = regexp.MustCompile(`(?s)<desc(\s[^>]*)?>(.*?)</desc>`)
	mermaidSVGText        = regexp.MustCompile(`(?s)<text\b[^>]*>(.*?)</text>`)
	mermaidSVGTag         = regexp.MustCompile(`<[^>]+>`)
	mermaidSVGID          = regexp.MustCompile(`\bid="([^"]+)"`)
	mermaidFrontmatter    = regexp.MustCompile(`(?s)\A\s*---\s*\n(.*?)\n\s*---\s*\n`)
	mermaidFrontTitle     = regexp.MustCompile(`(?m)^\s*title\s*:\s*(.+?)\s*$`)
	mermaidCommentLine    = regexp.MustCompile(`^\s*%%`)
	mermaidAccTitleLine   = regexp.MustCompile(`(?m)^\s*accTitle\s*:`)
)

// mermaidFenceTitle returns the decoded title="..." of a Mermaid fence.
func mermaidFenceTitle(block string) string {
	match := mermaidFenceTitleAttr.FindStringSubmatch(block)
	if match == nil {
		return ""
	}
	return strings.TrimSpace(html.UnescapeString(match[1]))
}

const (
	mermaidKindFlowchart = "Flowchart"
	svgTitleTag          = "title"
	svgDescTag           = "desc"
)

// mermaidDiagramKinds maps the first diagram keyword to a spoken kind.
var mermaidDiagramKinds = map[string]string{
	"graph":              mermaidKindFlowchart,
	"flowchart":          mermaidKindFlowchart,
	"flowchart-elk":      mermaidKindFlowchart,
	"sequencediagram":    "Sequence diagram",
	"classdiagram":       "Class diagram",
	"statediagram":       "State diagram",
	"statediagram-v2":    "State diagram",
	"erdiagram":          "Entity relationship diagram",
	"journey":            "User journey diagram",
	"gantt":              "Gantt chart",
	"pie":                "Pie chart",
	"quadrantchart":      "Quadrant chart",
	"requirementdiagram": "Requirement diagram",
	"gitgraph":           "Git graph",
	"mindmap":            "Mind map",
	"timeline":           "Timeline",
	"xychart-beta":       "XY chart",
	"sankey-beta":        "Sankey diagram",
	"block-beta":         "Block diagram",
	"c4context":          "C4 context diagram",
}

// mermaidDiagramKind names the diagram type from its first keyword.
func mermaidDiagramKind(source string) string {
	body := mermaidFrontmatter.ReplaceAllString(source, "")
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || mermaidCommentLine.MatchString(line) {
			continue
		}
		fields := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' || r == ';' })
		if len(fields) == 0 {
			continue
		}
		if kind, ok := mermaidDiagramKinds[strings.ToLower(fields[0])]; ok {
			return kind
		}
		return "Diagram"
	}
	return "Diagram"
}

// mermaidFrontmatterTitle returns a Mermaid frontmatter title, if present.
func mermaidFrontmatterTitle(source string) string {
	front := mermaidFrontmatter.FindStringSubmatch(source)
	if front == nil {
		return ""
	}
	title := mermaidFrontTitle.FindStringSubmatch(front[1])
	if title == nil {
		return ""
	}
	return strings.Trim(strings.TrimSpace(title[1]), `"'`)
}

// mermaidSVGSummary lists the first distinct visible labels of the diagram.
func mermaidSVGSummary(svg string) string {
	seen := map[string]bool{}
	labels := []string{}
	total := 0
	for _, match := range mermaidSVGText.FindAllStringSubmatch(svg, -1) {
		label := strings.Join(strings.Fields(html.UnescapeString(mermaidSVGTag.ReplaceAllString(match[1], " "))), " ")
		if label == "" || seen[label] {
			continue
		}
		seen[label] = true
		total++
		if len(labels) < mermaidA11yMaxLabels {
			labels = append(labels, label)
		}
	}
	if len(labels) == 0 {
		return ""
	}
	summary := "Includes " + strings.Join(labels, ", ")
	if more := total - len(labels); more > 0 {
		summary += ", and " + strconv.Itoa(more) + " more"
	}
	summary += "."
	if runes := []rune(summary); len(runes) > mermaidA11yMaxSummaryRune {
		summary = string(runes[:mermaidA11yMaxSummaryRune-1]) + "…"
	}
	return summary
}

// mermaidIDPrefix derives a stable id prefix for one diagram on one page.
func mermaidIDPrefix(source string, index int) string {
	sum := sha256.Sum256([]byte(source))
	return "mmd-" + hex.EncodeToString(sum[:4]) + "-" + strconv.Itoa(index)
}

// accessibleNativeMermaidSVG gives a native SVG a titled accessible name (and a
// summary description when it has none) and makes its ids unique per diagram.
// Precedence for the name: accTitle, fence title, Mermaid frontmatter title,
// then the diagram kind (such as "Flowchart").
func accessibleNativeMermaidSVG(svg, source, fenceTitle string, index int) string {
	if !mermaidSVGRootTag.MatchString(svg) {
		return svg
	}
	prefix := mermaidIDPrefix(source, index)
	svg = uniquifyMermaidSVGIDs(svg, prefix)
	titleID := prefix + "-title"
	descID := prefix + "-desc"

	// go-mermaid writes accTitle/accDescr as the first children of <svg>.
	// Only those name the diagram; a <title> deeper in the tree is a node
	// tooltip.
	root := mermaidSVGRootTag.FindStringIndex(svg)
	cursor := root[1]
	hasTitle, hasDesc := false, false
	for _, child := range []struct {
		tag     string
		pattern *regexp.Regexp
		id      string
		found   *bool
	}{{svgTitleTag, mermaidSVGTitle, titleID, &hasTitle}, {svgDescTag, mermaidSVGDesc, descID, &hasDesc}} {
		rest := svg[cursor:]
		loc := child.pattern.FindStringSubmatchIndex(rest)
		if len(loc) < 2 || strings.TrimSpace(rest[:loc[0]]) != "" {
			continue
		}
		// Replace the opening tag so the element carries the id we reference.
		openEnd := strings.IndexByte(rest[loc[0]:], '>') + loc[0] + 1
		replacement := "<" + child.tag + ` id="` + child.id + `">`
		svg = svg[:cursor+loc[0]] + replacement + rest[openEnd:]
		cursor += loc[0] + len(replacement) + (loc[1] - openEnd)
		*child.found = true
	}

	// go-mermaid writes accTitle, or else the frontmatter title, as <title>.
	// The fence title outranks the frontmatter title, so it replaces it.
	if hasTitle && fenceTitle != "" && !mermaidAccTitleLine.MatchString(source) {
		open := `<title id="` + titleID + `">`
		if start := strings.Index(svg, open); start >= 0 {
			if end := strings.Index(svg[start:], "</title>"); end >= 0 {
				svg = svg[:start+len(open)] + html.EscapeString(fenceTitle) + svg[start+end:]
			}
		}
	}

	var inserted strings.Builder
	if !hasTitle {
		name := fenceTitle
		if name == "" {
			name = mermaidFrontmatterTitle(source)
		}
		if name == "" {
			name = mermaidDiagramKind(source)
		}
		inserted.WriteString("\n  <title id=\"" + titleID + "\">" + html.EscapeString(name) + "</title>")
	}
	described := ""
	if hasDesc {
		described = descID
	} else if summary := mermaidSVGSummary(svg); summary != "" {
		inserted.WriteString("\n  <desc id=\"" + descID + "\">" + html.EscapeString(summary) + "</desc>")
		described = descID
	}

	root = mermaidSVGRootTag.FindStringIndex(svg)
	open := svg[root[0]:root[1]]
	attrs := ` aria-labelledby="` + titleID + `"`
	if described != "" {
		attrs += ` aria-describedby="` + described + `"`
	}
	if !strings.Contains(open, `role="img"`) {
		attrs = ` role="img"` + attrs
	}
	end := len(open) - 1
	if strings.HasSuffix(open, "/>") {
		end--
	}
	open = open[:end] + attrs + open[end:]
	return svg[:root[0]] + open + inserted.String() + svg[root[1]:]
}

// uniquifyMermaidSVGIDs prefixes every id in the SVG and rewrites its local
// references (url(#id), href="#id"), so two diagrams on a page never share
// an arrow marker id.
func uniquifyMermaidSVGIDs(svg, prefix string) string {
	ids := map[string]bool{}
	for _, match := range mermaidSVGID.FindAllStringSubmatch(svg, -1) {
		ids[match[1]] = true
	}
	if len(ids) == 0 {
		return svg
	}
	replacements := make([]string, 0, len(ids)*8)
	for id := range ids {
		renamed := prefix + "-" + id
		replacements = append(replacements,
			`id="`+id+`"`, `id="`+renamed+`"`,
			`url(#`+id+`)`, `url(#`+renamed+`)`,
			`url('#`+id+`')`, `url('#`+renamed+`')`,
			`href="#`+id+`"`, `href="#`+renamed+`"`,
		)
	}
	return strings.NewReplacer(replacements...).Replace(svg)
}
