package plugins

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Safe attribute mode limits every attribute an author can write with Markdown
// attribute syntax ({#id .class key=value} on headings, paragraphs, links,
// images, list items, table cells and ::: containers) to a fixed allowlist, and
// limits link and image destinations to a fixed set of URL schemes. It is an
// opt-in for hosts that render Markdown written by other people; see
// spec/spec/PYTHON_RENDERER.md#safe-attribute-mode.

// safeAttributesPriority runs the transformer after every other AST
// transformer (goldmark runs lower priority values first), so it sees the
// attributes that attribute syntax, heading IDs and component transformers set.
const safeAttributesPriority = 1_000_000

// safeAttributeReservedDataPrefix names data attributes that Markata's own
// runtime scripts treat as renderer output (model viewers, labs, UI chrome).
// Authors cannot forge them in safe attribute mode.
const safeAttributeReservedDataPrefix = "data-markata-"

// Attribute names allowed with any value in safe attribute mode.
const (
	htmlAttrRole  = "role"
	htmlAttrTitle = "title"
)

// maxSafeAttributeToken bounds one id or class token. It is generous because
// automatic heading IDs repeat the whole heading text.
const maxSafeAttributeToken = 1024

var (
	// safeDataAttributeName matches data-* and aria-* names that are valid,
	// lowercase, and not namespaced.
	safeDataAttributeName = regexp.MustCompile(`^(?:data|aria)-[a-z0-9]+(?:[-_][a-z0-9]+)*$`)
	// safeURLScheme matches the scheme of a browser-normalized URL.
	safeURLScheme = regexp.MustCompile(`^([a-z][a-z0-9+.-]*):`)
	// safeDataImageURL matches the inline raster images an <img> may show.
	safeDataImageURL = regexp.MustCompile(`^data:image/(?:png|gif|jpeg|webp)[;,]`)
)

// safeLinkSchemes are the URL schemes a link may use in safe attribute mode.
// URLs without a scheme (relative paths, fragments, queries) are also allowed.
var safeLinkSchemes = map[string]bool{schemeHTTP: true, schemeHTTPS: true, "mailto": true, "tel": true}

// safeImageSchemes are the URL schemes an image may use in safe attribute mode.
var safeImageSchemes = map[string]bool{schemeHTTP: true, schemeHTTPS: true}

// enableSafeAttributes adds the safe attribute transformer to md. Call it
// before the first Parse: goldmark builds its transformer list lazily.
func enableSafeAttributes(md goldmark.Markdown) {
	md.Parser().AddOptions(parser.WithASTTransformers(
		util.Prioritized(&safeAttributeTransformer{}, safeAttributesPriority),
	))
}

// safeAttributeAllowed reports whether an authored attribute may be written in
// safe attribute mode. Names are compared in lowercase. Only id, class, role,
// title, aria-* and data-* are allowed; data-markata-* is reserved. id and
// class values must be lists of plain tokens (see safeAttributeToken).
func safeAttributeAllowed(name, value string) bool {
	switch strings.ToLower(name) {
	case "id":
		return safeAttributeToken(value)
	case htmlAttrClass:
		return safeClassValue(value) != ""
	case htmlAttrRole, htmlAttrTitle:
		return true
	}
	lower := strings.ToLower(name)
	return safeDataAttributeName.MatchString(lower) && !strings.HasPrefix(lower, safeAttributeReservedDataPrefix)
}

// safeAttributeToken reports whether value is one id or class token: 1 to 1024
// letters, digits, marks, "_", "-", ":" or ".". Quotes, angle brackets, "&",
// "=", "/", "\", backticks, whitespace and control characters never pass.
func safeAttributeToken(value string) bool {
	if value == "" || len(value) > maxSafeAttributeToken {
		return false
	}
	for _, c := range value {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || unicode.Is(unicode.Mn, c) || unicode.Is(unicode.Mc, c) {
			continue
		}
		switch c {
		case '_', '-', ':', '.':
			continue
		}
		return false
	}
	return true
}

// safeClassValue returns the valid tokens of a class list, joined by spaces.
func safeClassValue(value string) string {
	fields := strings.Fields(value)
	kept := fields[:0]
	for _, class := range fields {
		if safeAttributeToken(class) {
			kept = append(kept, class)
		}
	}
	return strings.Join(kept, " ")
}

// safeAttributeURL reports whether a link (image false) or image (image true)
// destination may be written in safe attribute mode. The value is normalized
// as browsers do before they read a scheme (browserURLForCheck), so
// "java\tscript:" and " JavaScript:" are both seen as javascript:. URLs
// without a scheme are allowed; schemed URLs must be in the allowlist, and
// images may also use data:image/png, gif, jpeg or webp.
func safeAttributeURL(raw string, image bool) bool {
	value := strings.ToLower(browserURLForCheck(raw))
	match := safeURLScheme.FindStringSubmatch(value)
	if match == nil {
		return true
	}
	if image {
		return safeImageSchemes[match[1]] || safeDataImageURL.MatchString(value)
	}
	return safeLinkSchemes[match[1]]
}

// safeAttributeTransformer applies safe attribute mode to a parsed document.
type safeAttributeTransformer struct{}

// Transform implements parser.ASTTransformer.
func (t *safeAttributeTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	var unsafeAutoLinks []*ast.AutoLink
	//nolint:errcheck // the walker never returns an error
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			// Fence attributes are highlighter parameters (hl_lines, title,
			// linenos); they are never written as HTML attributes.
			return ast.WalkContinue, nil
		case *Container:
			sanitizeSafeContainer(node)
		case *ast.Link:
			if !safeAttributeURL(string(node.Destination), false) {
				node.Destination = nil
			}
		case *ast.Image:
			if !safeAttributeURL(string(node.Destination), true) {
				node.Destination = nil
			}
		case *ast.AutoLink:
			if node.AutoLinkType != ast.AutoLinkEmail && !safeAttributeURL(string(node.URL(source)), false) {
				unsafeAutoLinks = append(unsafeAutoLinks, node)
			}
		}
		sanitizeSafeNodeAttributes(n)
		return ast.WalkContinue, nil
	})
	// An autolink with a disallowed scheme becomes its escaped label text.
	for _, link := range unsafeAutoLinks {
		label := ast.NewString(link.Label(source))
		label.SetRaw(true)
		if parent := link.Parent(); parent != nil {
			parent.ReplaceChild(parent, link, label)
		}
	}
}

// sanitizeSafeNodeAttributes keeps only allowed AST attributes on n.
func sanitizeSafeNodeAttributes(n ast.Node) {
	attrs := n.Attributes()
	if len(attrs) == 0 {
		return
	}
	kept := make([]ast.Attribute, 0, len(attrs))
	for _, attr := range attrs {
		name := string(attr.Name)
		switch value := attr.Value.(type) {
		case []byte, string:
			textValue := normalizeAttributeValue(value)
			if strings.EqualFold(name, htmlAttrClass) {
				textValue = safeClassValue(textValue)
			}
			if safeAttributeAllowed(name, textValue) {
				kept = append(kept, ast.Attribute{Name: []byte(strings.ToLower(name)), Value: []byte(textValue)})
			}
		default:
			// Numbers, booleans and lists render as empty values; only
			// allowed names keep them, and id and class must be text.
			lower := strings.ToLower(name)
			if lower != "id" && lower != htmlAttrClass && safeAttributeAllowed(name, "") {
				kept = append(kept, ast.Attribute{Name: []byte(lower), Value: value})
			}
		}
	}
	n.RemoveAttributes()
	for _, attr := range kept {
		n.SetAttribute(attr.Name, attr.Value)
	}
}

// sanitizeSafeContainer validates a container's ID and classes and marks it
// so the renderer writes only allowed extra attributes. Components read their
// own settings (tab labels, gauge values) from ExtraAttrs before that filter.
func sanitizeSafeContainer(container *Container) {
	container.safeAttrs = true
	if !safeAttributeToken(container.ContainerID) {
		container.ContainerID = ""
	}
	kept := container.Classes[:0]
	for _, class := range container.Classes {
		if safeAttributeToken(class) {
			kept = append(kept, class)
		}
	}
	container.Classes = kept
}
