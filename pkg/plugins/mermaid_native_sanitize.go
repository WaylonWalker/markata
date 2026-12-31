//go:build !js

package plugins

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
)

// Native Mermaid SVG is embedded in HTML pages, and browsers parse it as HTML,
// not XML. Renderer output is untrusted, so its markup is never emitted
// directly (go-mermaid v0.1.6 previously wrote raw style colors). The sanitizer
// parses it as XML and writes a new SVG that contains only allowlisted
// elements and attributes, with every value and text node escaped. Anything
// else is dropped: comments, CDATA markers, processing instructions,
// doctypes, unknown elements with their content, and unknown attributes.

const nativeSVGNamespace = "http://www.w3.org/2000/svg"

// nativeSVGElements are the SVG elements that native Mermaid draws.
var nativeSVGElements = nativeSVGWordSet(
	"svg g defs marker title desc a rect circle ellipse line path polygon text tspan")

// nativeSVGAttributes are the presentation and geometry attributes that native
// Mermaid uses. There is no style attribute: go-mermaid writes colors as
// presentation attributes, so a style attribute can only come from injection.
// role, href, target, id and font-family have their own checks.
var nativeSVGAttributes = nativeSVGWordSet(
	"x y x1 y1 x2 y2 cx cy r rx ry width height dy d points viewBox " +
		"refX refY markerWidth markerHeight markerUnits orient transform " +
		"fill fill-opacity stroke stroke-width stroke-dasharray stroke-opacity stroke-linejoin stroke-linecap " +
		"marker-start marker-end text-anchor font-size font-weight")

// nativeSVGHrefAttribute is the only URL attribute kept (Mermaid click links).
const nativeSVGHrefAttribute = "href"

func nativeSVGWordSet(words string) map[string]bool {
	set := make(map[string]bool)
	for _, word := range strings.Fields(words) {
		set[word] = true
	}
	return set
}

var (
	// nativeSVGValue allows numbers, units, path data, transforms, colors,
	// rgb()/var() calls, and local url(#id) references. It excludes quotes,
	// ';', ':', '/', '\', '<', '>', '&' and '@', so a value cannot be read as
	// a URL, a CSS declaration, or markup.
	nativeSVGValue = regexp.MustCompile(`^[A-Za-z0-9#%.,()\s_+-]*$`)
	// nativeSVGFontFamily also allows quoted family names.
	nativeSVGFontFamily = regexp.MustCompile(`^[A-Za-z0-9\s,"'_-]*$`)
	nativeSVGID         = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]*$`)
)

// nativeSVGWriter builds the sanitized SVG.
type nativeSVGWriter struct {
	out       strings.Builder
	open      []string // allowlisted elements written and not yet closed
	skip      int      // >0 while inside a dropped element and its content
	pending   bool     // a start tag is written but not yet ended with '>'
	rootEnded bool
}

// sanitizeNativeMermaidSVG re-serializes an SVG from an allowlist. It returns
// an error when the input is not one well-formed SVG root element.
func sanitizeNativeMermaidSVG(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data) > maxNativeMermaidSVGBytes {
		return nil, fmt.Errorf("native Mermaid SVG is empty or exceeds %d bytes", maxNativeMermaidSVGBytes)
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	w := &nativeSVGWriter{}
	w.out.Grow(len(data))
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("native Mermaid SVG XML: %w", err)
		}
		if w.rootEnded {
			continue // Nothing after the root element reaches the page.
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if err := w.start(t); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if err := w.end(); err != nil {
				return nil, err
			}
		case xml.CharData:
			if w.skip == 0 && len(w.open) > 0 {
				w.closePending()
				w.out.WriteString(html.EscapeString(string(t)))
			}
		}
		// xml.Comment, xml.ProcInst and xml.Directive are always dropped.
	}
	if !w.rootEnded {
		return nil, fmt.Errorf("native Mermaid SVG has no valid root")
	}
	return []byte(w.out.String()), nil
}

func (w *nativeSVGWriter) closePending() {
	if w.pending {
		w.out.WriteByte('>')
		w.pending = false
	}
}

func (w *nativeSVGWriter) start(t xml.StartElement) error {
	if w.skip > 0 {
		w.skip++
		return nil
	}
	name := t.Name.Local
	if t.Name.Space != nativeSVGNamespace && t.Name.Space != "" {
		name = "" // HTML, xlink or any other namespace is never SVG content
	}
	root := len(w.open) == 0
	if root && name != qrFormatSVG {
		return fmt.Errorf("native Mermaid returned an unexpected SVG root")
	}
	if !root && (name == qrFormatSVG || !nativeSVGElements[name]) {
		w.skip = 1
		return nil
	}
	w.closePending()
	w.out.WriteByte('<')
	w.out.WriteString(name)
	if root {
		w.out.WriteString(` xmlns="` + nativeSVGNamespace + `"`)
	}
	writeNativeSVGAttributes(&w.out, name, root, t.Attr)
	w.pending = true
	w.open = append(w.open, name)
	return nil
}

func (w *nativeSVGWriter) end() error {
	if w.skip > 0 {
		w.skip--
		return nil
	}
	if len(w.open) == 0 {
		return fmt.Errorf("native Mermaid SVG has an unbalanced element")
	}
	name := w.open[len(w.open)-1]
	w.open = w.open[:len(w.open)-1]
	if w.pending {
		w.out.WriteString("/>")
		w.pending = false
	} else {
		w.out.WriteString("</" + name + ">")
	}
	w.rootEnded = len(w.open) == 0
	return nil
}

// writeNativeSVGAttributes writes allowlisted attributes with escaped values.
// It keeps only the first of duplicate attributes, as browsers do.
func writeNativeSVGAttributes(out *strings.Builder, element string, root bool, attrs []xml.Attr) {
	seen := make(map[string]bool, len(attrs))
	keptTarget := false
	for _, a := range attrs {
		if a.Name.Space != "" {
			continue // xmlns:*, xlink:* and any other namespaced attribute
		}
		key := a.Name.Local
		if seen[key] {
			continue
		}
		seen[key] = true
		if !safeNativeSVGAttribute(element, root, key, a.Value) {
			continue
		}
		keptTarget = keptTarget || key == "target"
		out.WriteByte(' ')
		out.WriteString(key)
		out.WriteString(`="`)
		out.WriteString(html.EscapeString(a.Value))
		out.WriteByte('"')
	}
	// A new-window link must not hand the opener to the linked page.
	if element == "a" && keptTarget {
		out.WriteString(` rel="noopener noreferrer"`)
	}
}

func safeNativeSVGAttribute(element string, root bool, key, value string) bool {
	switch key {
	case "role":
		return root && value == "img"
	case nativeSVGHrefAttribute:
		// Mermaid click links keep the output gate's URL policy:
		// http(s), mailto, and relative URLs only.
		return element == "a" && safeNativeMermaidURL(strings.TrimSpace(value))
	case "target":
		return element == "a" && value == "_blank"
	case "id":
		return nativeSVGID.MatchString(value)
	case "font-family":
		return nativeSVGFontFamily.MatchString(value)
	}
	if !nativeSVGAttributes[key] || !nativeSVGValue.MatchString(value) {
		return false
	}
	if strings.Contains(strings.ToLower(value), "expression") {
		return false
	}
	// Only local references such as marker-end="url(#arrow)".
	return !strings.Contains(strings.ToLower(svgLocalURL.ReplaceAllString(value, "")), "url(")
}

// nativeMermaidStyleDirectives carry CSS-like values that go-mermaid copies
// into SVG attributes.
var nativeMermaidStyleDirectives = []string{"style ", "classDef ", "linkStyle "}

// nativeMermaidStyleValue is the syntax allowed in style declarations:
// colors, numbers, units, dash arrays, and rgb()/var() calls.
var nativeMermaidStyleValue = regexp.MustCompile(`^[A-Za-z0-9#%.()\s_+-]*$`)

// sanitizeNativeMermaidSource removes unsafe declarations from style,
// classDef and linkStyle directives before go-mermaid reads them. This is a
// second layer; sanitizeNativeMermaidSVG is the trust boundary.
func sanitizeNativeMermaidSource(source string) string {
	lines := strings.Split(source, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		for _, directive := range nativeMermaidStyleDirectives {
			if strings.HasPrefix(trimmed, directive) {
				lines[i] = sanitizeNativeMermaidStyleLine(line, directive)
				break
			}
		}
	}
	return strings.Join(lines, "\n")
}

func sanitizeNativeMermaidStyleLine(line, directive string) string {
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	rest := strings.TrimSpace(strings.TrimSpace(line)[len(directive):])
	target, props, ok := strings.Cut(rest, " ")
	if !ok {
		return line
	}
	var kept []string
	for _, decl := range strings.Split(props, ",") {
		key, value, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		lower := strings.ToLower(value)
		if !nativeMermaidStyleValue.MatchString(key) || !nativeMermaidStyleValue.MatchString(value) ||
			strings.Contains(lower, "url(") || strings.Contains(lower, "expression") {
			continue
		}
		kept = append(kept, decl)
	}
	if len(kept) == 0 {
		// Keep a blank line so Mermaid error line numbers do not move.
		return ""
	}
	return indent + directive + target + " " + strings.Join(kept, ",")
}
