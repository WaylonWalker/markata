package plugins

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"github.com/WaylonWalker/markata/pkg/models"
)

// ErrInvalidIDPrefix reports an id prefix that would not keep every generated
// id a valid HTML id and an unescaped CSS identifier.
var ErrInvalidIDPrefix = errors.New("id prefix must start with an ASCII letter and contain only ASCII letters, digits, hyphens, and underscores")

// idPrefixPattern is the id prefix contract in spec/spec/RENDER_ID_PREFIX.md.
var idPrefixPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// ValidateIDPrefix accepts an empty prefix (no prefix) or one that starts
// with an ASCII letter followed by ASCII letters, digits, '-' or '_'.
func ValidateIDPrefix(prefix string) error {
	if prefix == "" || idPrefixPattern.MatchString(prefix) {
		return nil
	}
	return fmt.Errorf("%w: %q", ErrInvalidIDPrefix, prefix)
}

// elementIDs mints the HTML ids that one render generates. Every generator in
// the standalone pipeline asks it for ids, so a render-level prefix reaches
// headings, footnotes, tabs, charts, diagrams and labs alike, and so do the
// ARIA, href and script references built from those ids. The zero value adds
// no prefix and leaves output unchanged.
type elementIDs struct {
	prefix string
}

// id returns base inside this render's namespace.
func (ids elementIDs) id(base string) string {
	return ids.prefix + base
}

// postScoped returns the deterministic id of the index-th generated element
// of a kind in post, inside this render's namespace.
func (ids elementIDs) postScoped(kind string, post *models.Post, index int) string {
	return ids.id(postScopedElementID(kind, post, index))
}

// idPrefixContextKey carries a render's id prefix into the Goldmark parser.
var idPrefixContextKey = parser.NewContextKey()

// idPrefixMetaKey stores the prefix on the parsed document so renderers that
// only see nodes, such as Goldmark's footnote renderer, can read it.
const idPrefixMetaKey = "markata.id_prefix"

// idPrefixParseOption returns the parse options that apply prefix to one
// Convert call, or none when prefix is empty.
func idPrefixParseOption(prefix string) []parser.ParseOption {
	if prefix == "" {
		return nil
	}
	pc := parser.NewContext()
	pc.Set(idPrefixContextKey, prefix)
	return []parser.ParseOption{parser.WithContext(pc)}
}

// idsForNode returns the namespace of the document that owns n.
func idsForNode(n ast.Node) elementIDs {
	doc := n.OwnerDocument()
	if doc == nil {
		return elementIDs{}
	}
	prefix, ok := doc.Meta()[idPrefixMetaKey].(string)
	if !ok {
		return elementIDs{}
	}
	return elementIDs{prefix: prefix}
}

// footnoteIDPrefix is Goldmark's footnote id prefix hook. Footnote ids and
// their back-references (fn:N, fnref:N) share the document's prefix.
func footnoteIDPrefix(n ast.Node) []byte {
	if prefix := idsForNode(n).prefix; prefix != "" {
		return []byte(prefix)
	}
	return nil
}

// idrefAttributes hold one id, or a space-separated list of ids, of another
// element in the same document.
var idrefAttributes = map[string]bool{
	"aria-activedescendant": true, "aria-controls": true, "aria-describedby": true,
	"aria-details": true, "aria-errormessage": true, "aria-flowto": true,
	"aria-labelledby": true, "aria-owns": true, "for": true, "headers": true,
}

// idPrefixTransformer namespaces every id the Markdown parser produced:
// automatic and explicit heading ids, {#id} attributes on any element,
// container ids and the md-tabs ids derived from them. It then rewrites the
// references that point at those ids: Markdown links to "#id" and authored
// id-reference attributes. A fragment that names no id in this document is
// left alone because it may target the host page.
//
// It runs after the heading, attribute, section and tabs transformers and
// before the anchor extension (priority 100), so heading permalinks point at
// the prefixed id.
type idPrefixTransformer struct{}

// idPrefixTransformerPriority orders the transformer; see idPrefixTransformer.
const idPrefixTransformerPriority = 99

// Transform implements parser.ASTTransformer.
func (t *idPrefixTransformer) Transform(doc *ast.Document, _ text.Reader, pc parser.Context) {
	prefix, ok := pc.Get(idPrefixContextKey).(string)
	if !ok || prefix == "" {
		return
	}
	ids := elementIDs{prefix: prefix}
	doc.AddMeta(idPrefixMetaKey, prefix)

	defined := make(map[string]bool)
	walkEntering(doc, func(n ast.Node) {
		if id, ok := attributeText(n, "id"); ok && id != "" {
			defined[id] = true
			n.SetAttributeString("id", []byte(ids.id(id)))
		}
		if c, ok := n.(*Container); ok {
			c.IDPrefix = prefix
			if c.ContainerID != "" {
				defined[c.ContainerID] = true
				c.ContainerID = ids.id(c.ContainerID)
			}
		}
	})
	if len(defined) == 0 {
		return
	}
	walkEntering(doc, func(n ast.Node) {
		if link, ok := n.(*ast.Link); ok {
			if target, found := strings.CutPrefix(string(link.Destination), "#"); found && defined[target] {
				link.Destination = []byte("#" + ids.id(target))
			}
		}
		for _, attr := range n.Attributes() {
			name := string(attr.Name)
			if !idrefAttributes[name] {
				continue
			}
			if value, ok := attributeText(n, name); ok {
				n.SetAttributeString(name, []byte(prefixIDRefs(value, defined, ids)))
			}
		}
		if c, ok := n.(*Container); ok {
			for name, value := range c.ExtraAttrs {
				if idrefAttributes[name] {
					c.ExtraAttrs[name] = prefixIDRefs(value, defined, ids)
				}
			}
		}
	})
}

// prefixIDRefs prefixes each space-separated id in value that this document
// defines.
func prefixIDRefs(value string, defined map[string]bool, ids elementIDs) string {
	fields := strings.Fields(value)
	changed := false
	for i, field := range fields {
		if defined[field] {
			fields[i], changed = ids.id(field), true
		}
	}
	if !changed {
		return value
	}
	return strings.Join(fields, " ")
}

// attributeText returns an attribute value set by the parser ([]byte) or by
// a markata transformer (string).
func attributeText(n ast.Node, name string) (string, bool) {
	value, ok := n.AttributeString(name)
	if !ok {
		return "", false
	}
	switch v := value.(type) {
	case []byte:
		return string(v), true
	case string:
		return v, true
	default:
		return "", false
	}
}

// walkEntering calls visit for every node in document order.
func walkEntering(doc ast.Node, visit func(ast.Node)) {
	//nolint:errcheck // the callback never returns an error
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			visit(n)
		}
		return ast.WalkContinue, nil
	})
}

// svgAttributePattern finds attributes in markata-generated SVG. Text
// content cannot match because the SVG renderer escapes quotes in labels.
var svgAttributePattern = regexp.MustCompile(`(\s)([A-Za-z_:][-\w:.]*)="([^"]*)"`)

// svgURLReference finds a local paint or marker reference such as url(#arrow).
var svgURLReference = regexp.MustCompile(`url\(#([^)\s]+)\)`)

// scopeSVGIDs prefixes every id defined in svg, and every url(#id),
// href="#id" and id-reference attribute (such as aria-labelledby) that names
// one, with scope. Third-party SVG renderers use fixed ids such as "arrow"
// for markers, so each diagram needs its own scope. Text content is never
// changed.
func scopeSVGIDs(svg, scope string) string {
	defined := make(map[string]bool)
	for _, match := range svgAttributePattern.FindAllStringSubmatch(svg, -1) {
		if match[2] == "id" && match[3] != "" {
			defined[match[3]] = true
		}
	}
	if len(defined) == 0 {
		return svg
	}
	return svgAttributePattern.ReplaceAllStringFunc(svg, func(attribute string) string {
		parts := svgAttributePattern.FindStringSubmatch(attribute)
		name, value := parts[2], parts[3]
		switch {
		case name == "id" && defined[value]:
			value = scope + value
		case (name == pageStyleHref || name == "xlink:href") && strings.HasPrefix(value, "#") && defined[value[1:]]:
			value = "#" + scope + value[1:]
		case idrefAttributes[name]:
			value = prefixIDRefs(value, defined, elementIDs{prefix: scope})
		default:
			value = svgURLReference.ReplaceAllStringFunc(value, func(ref string) string {
				if id := ref[len("url(#") : len(ref)-1]; defined[id] {
					return "url(#" + scope + id + ")"
				}
				return ref
			})
		}
		return parts[1] + name + `="` + value + `"`
	})
}
