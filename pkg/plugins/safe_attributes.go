package plugins

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"go.abhg.dev/goldmark/anchor"
)

// Author attribute policy. Without raw HTML, an attribute block must not add
// what raw HTML would have provided, including attributes that a host page's
// own framework acts on (htmx data-hx-*, Alpine x-*, Knockout data-bind,
// Angular data-ng-*). So every authored data-* name must be one that Markata
// components read, or one the host lists. Safe attribute mode, an opt-in for
// hosts that render Markdown written by other people, also limits every other
// authored attribute and link and image URLs; see
// spec/spec/PYTHON_RENDERER.md#safe-attribute-mode.

// authorAttributesPriority runs the transformer after every other AST
// transformer (goldmark runs lower priority values first), so it sees the
// attributes that attribute syntax, heading IDs and component transformers set.
const authorAttributesPriority = 1_000_000

// safeAttributeReservedDataPrefix names data attributes that Markata's own
// runtime scripts treat as renderer output (model viewers, labs, UI chrome).
// Authors cannot forge them, and hosts cannot allow them.
const safeAttributeReservedDataPrefix = "data-markata-"

// Attribute names allowed with any value in safe attribute mode.
const (
	htmlAttrRole  = "role"
	htmlAttrTitle = "title"
	htmlAttrID    = "id"
)

// maxSafeAttributeToken bounds one id or class token. It is generous because
// automatic heading IDs repeat the whole heading text.
const maxSafeAttributeToken = 1024

// componentDataAttributes are the data-* names that Markata components,
// bundled styles and bundled scripts read from authored Markdown: grids and
// stats (columns, gap, size, align, tone, direction), gauges, sparklines and
// terminals (label, value, max, values, exit-code, duration-ms), md-tabs
// (style), md-scrolly steps (highlight, show, mark, caption), roads and their
// hover cards, and persistent checklists (id). Keep this list in sync with
// spec/spec/PYTHON_RENDERER.md#safe-attribute-mode.
var componentDataAttributes = attributeNameSet("data-align data-caption data-columns data-direction " +
	"data-duration-ms data-exit-code data-gap data-highlight data-hover-description data-hover-title " +
	"data-id data-label data-mark data-max data-road data-road-current data-road-progress " +
	"data-road-progress-mode data-road-spacing data-show data-size data-style data-title data-tone " +
	"data-value data-values")

// containerComponentAttributes are documented component settings that any
// container keeps without safe attribute mode (Web Awesome components read
// them). None is an event handler, URL, style or framework directive.
var containerComponentAttributes = attributeNameSet("caption content label navigation pagination " +
	"position summary text value variant")

const (
	// webAwesomeQRCode names the wa-qr-code component (wa-qr is an alias).
	webAwesomeQRCode = "qr-code"
	// qrAttrBackground is the QR background color setting.
	qrAttrBackground = "background"
)

// webAwesomeComponentSettings are settings that only one Web Awesome
// component keeps without safe attribute mode, each with the value check that
// the standalone renderer applies; a value that fails is dropped so the
// component default applies. Site builds forward kept settings to the <wa-*>
// element, so other containers must not get them: open would force a tooltip
// open, and background is a legacy URL attribute on some elements. Here it is
// only a QR color.
var webAwesomeComponentSettings = map[string]map[string]func(string) bool{
	"qr":             qrCodeSettings,
	webAwesomeQRCode: qrCodeSettings,
	"details":        {"open": func(string) bool { return true }},
}

// qrCodeSettings bound wa-qr settings: size 32 to 1024 (optional px), a hex
// or named color, and an L, M, Q or H error-correction level.
var qrCodeSettings = map[string]func(string) bool{
	"size":             validQRCodeSize,
	"fill":             standaloneColorRegex.MatchString,
	qrAttrBackground:   standaloneColorRegex.MatchString,
	"error-correction": validQRCodeErrorCorrection,
}

// validQRCodeSize reports whether value is a QR size from 32 to 1024 pixels.
func validQRCodeSize(value string) bool {
	_, ok := parseQRCodeSize(value)
	return ok
}

// parseQRCodeSize parses a QR size in pixels ("96" or "96px") within 32 to
// 1024. Other values report false.
func parseQRCodeSize(value string) (int, bool) {
	size, err := strconv.Atoi(strings.TrimSuffix(strings.TrimSpace(value), "px"))
	if err != nil || size < 32 || size > 1024 {
		return 0, false
	}
	return size, true
}

// validQRCodeErrorCorrection reports whether value is a QR error-correction
// level.
func validQRCodeErrorCorrection(value string) bool {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "L", "M", "Q", "H":
		return true
	}
	return false
}

// ariaIDRefAttributes hold element IDs, rewritten with the author ID prefix.
var ariaIDRefAttributes = attributeNameSet("aria-activedescendant aria-controls aria-describedby " +
	"aria-details aria-errormessage aria-flowto aria-labelledby aria-owns")

var (
	// safeDataAttributeName matches data-* and aria-* names that are valid,
	// lowercase, and not namespaced.
	safeDataAttributeName = regexp.MustCompile(`^(?:data|aria)-[a-z0-9]+(?:[-_][a-z0-9]+)*$`)
	// safeIDPrefixPattern matches an author ID prefix.
	safeIDPrefixPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)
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

// authorAttributePolicy decides which authored attributes a render without
// raw HTML writes. The zero value is the default policy.
type authorAttributePolicy struct {
	// safe selects safe attribute mode.
	safe bool
	// data lists host-allowed data-* names in addition to the components'.
	data map[string]bool
	// idPrefix is added to every authored or heading ID in safe mode.
	idPrefix string
	// renderPrefix is the per-render id prefix (see idPrefixTransformer),
	// already applied to every ID this transformer sees. It stays outermost:
	// renderPrefix + idPrefix + authored ID. Set per parse, never shared.
	renderPrefix string
}

// newAuthorAttributePolicy validates host options for a render without raw
// HTML. extraData names must be valid lowercase data-* names outside the
// reserved data-markata-* prefix. idPrefix needs safe mode.
func newAuthorAttributePolicy(safe bool, extraData []string, idPrefix string) (*authorAttributePolicy, error) {
	policy := &authorAttributePolicy{safe: safe, data: map[string]bool{}}
	for _, name := range extraData {
		if !strings.HasPrefix(name, "data-") || !safeDataAttributeName.MatchString(name) || strings.HasPrefix(name, safeAttributeReservedDataPrefix) {
			return nil, fmt.Errorf("invalid safe data attribute %q: want a lowercase data-* name outside data-markata-*", name)
		}
		policy.data[name] = true
	}
	if idPrefix != "" {
		if !safe {
			return nil, errors.New("safe_id_prefix needs safe_attrs")
		}
		if !safeIDPrefixPattern.MatchString(idPrefix) {
			return nil, fmt.Errorf("invalid safe_id_prefix %q: want a letter, then up to 63 letters, digits, _ or -", idPrefix)
		}
		policy.idPrefix = idPrefix
	}
	return policy, nil
}

// enableAuthorAttributePolicy adds the author attribute transformer to md.
// Call it before the first Parse: goldmark builds its transformer list lazily.
func enableAuthorAttributePolicy(md goldmark.Markdown, policy *authorAttributePolicy) {
	md.Parser().AddOptions(parser.WithASTTransformers(
		util.Prioritized(&authorAttributeTransformer{policy: policy}, authorAttributesPriority),
	))
}

// enableSafeAttributes adds safe attribute mode with no host extensions.
func enableSafeAttributes(md goldmark.Markdown) {
	enableAuthorAttributePolicy(md, &authorAttributePolicy{safe: true})
}

// dataAllowed reports whether an authored data-* name may be written.
func (p *authorAttributePolicy) dataAllowed(lower string) bool {
	if strings.HasPrefix(lower, safeAttributeReservedDataPrefix) {
		return false
	}
	return componentDataAttributes[lower] || (p != nil && p.data[lower])
}

// allowed reports whether an authored attribute may be written in safe
// attribute mode. Names are compared in lowercase. Only id, class, role,
// title, aria-* and allowlisted data-* are allowed. id and class values must
// be lists of plain tokens (see safeAttributeToken).
func (p *authorAttributePolicy) allowed(name, value string) bool {
	lower := strings.ToLower(name)
	switch lower {
	case htmlAttrID:
		return safeAttributeToken(value)
	case htmlAttrClass:
		return safeClassValue(value) != ""
	case htmlAttrRole, htmlAttrTitle:
		return true
	}
	if !safeDataAttributeName.MatchString(lower) {
		return false
	}
	return strings.HasPrefix(lower, "aria-") || p.dataAllowed(lower)
}

// containerAllowed reports whether an extra container attribute is written.
// IDs and classes come from the container's own fields. Without safe mode,
// documented component settings are also kept, and a Web Awesome component
// keeps its own bounded settings (webAwesomeComponentSettings).
func (p *authorAttributePolicy) containerAllowed(container *Container, name, value string) bool {
	lower := strings.ToLower(name)
	if lower == htmlAttrID || lower == htmlAttrClass {
		return false
	}
	if p.allowed(name, value) {
		return true
	}
	if p.safe {
		return false
	}
	if containerComponentAttributes[lower] {
		return true
	}
	valid, ok := webAwesomeComponentSettings[webAwesomeComponentName(container.Classes)][lower]
	return ok && valid(value)
}

// safeAttributeAllowed applies safe attribute mode with no host extensions.
func safeAttributeAllowed(name, value string) bool {
	return (&authorAttributePolicy{safe: true}).allowed(name, value)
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

// authorAttributeTransformer applies an authorAttributePolicy to a parsed
// document. The default policy removes data-* names outside the allowlist from
// goldmark nodes (goldmark's own filters already drop other unknown names) and
// marks containers so the renderer writes only allowed attributes. Safe mode
// also filters every other attribute, checks URLs and can prefix IDs.
type authorAttributeTransformer struct {
	policy *authorAttributePolicy
}

// Transform implements parser.ASTTransformer.
func (t *authorAttributeTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	source := reader.Source()
	policy := t.policy.forParse(pc)
	var unsafeAutoLinks []*ast.AutoLink
	ids := map[string]string{}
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
			policy.markContainer(node, ids)
		case *ast.Link:
			if policy.safe && !safeAttributeURL(string(node.Destination), false) {
				node.Destination = nil
			}
		case *ast.Image:
			if policy.safe && !safeAttributeURL(string(node.Destination), true) {
				node.Destination = nil
			}
		case *ast.AutoLink:
			if policy.safe && node.AutoLinkType != ast.AutoLinkEmail && !safeAttributeURL(string(node.URL(source)), false) {
				unsafeAutoLinks = append(unsafeAutoLinks, node)
			}
		}
		policy.filterNodeAttributes(n, ids)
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
	if policy.idPrefix != "" && len(ids) > 0 {
		rewriteAuthorIDReferences(doc, ids)
	}
}

// forParse returns the policy for one parse. When the parse has a per-render
// id prefix and the policy prefixes author IDs, it returns a copy that knows
// the render prefix: the configured policy is shared by every render.
func (p *authorAttributePolicy) forParse(pc parser.Context) *authorAttributePolicy {
	renderPrefix, ok := pc.Get(idPrefixContextKey).(string)
	if !ok || renderPrefix == "" || p.idPrefix == "" {
		return p
	}
	scoped := *p
	scoped.renderPrefix = renderPrefix
	return &scoped
}

// filterNodeAttributes keeps only allowed AST attributes on n. IDs it keeps
// are prefixed in safe mode and recorded in ids (original to written).
func (p *authorAttributePolicy) filterNodeAttributes(n ast.Node, ids map[string]string) {
	attrs := n.Attributes()
	if len(attrs) == 0 {
		return
	}
	kept := make([]ast.Attribute, 0, len(attrs))
	for _, attr := range attrs {
		name := string(attr.Name)
		lower := strings.ToLower(name)
		if !p.safe {
			// Goldmark's renderers already drop unknown names except data-*.
			if !strings.HasPrefix(lower, "data-") || p.dataAllowed(lower) {
				kept = append(kept, attr)
			}
			continue
		}
		switch value := attr.Value.(type) {
		case []byte, string:
			textValue := normalizeAttributeValue(value)
			if lower == htmlAttrClass {
				textValue = safeClassValue(textValue)
			}
			if !p.allowed(name, textValue) {
				continue
			}
			if lower == htmlAttrID {
				textValue = p.prefixID(textValue, ids)
			}
			kept = append(kept, ast.Attribute{Name: []byte(lower), Value: []byte(textValue)})
		default:
			// Numbers, booleans and lists render as empty values; only
			// allowed names keep them, and id and class must be text.
			if lower != htmlAttrID && lower != htmlAttrClass && p.allowed(name, "") {
				kept = append(kept, ast.Attribute{Name: []byte(lower), Value: value})
			}
		}
	}
	n.RemoveAttributes()
	for _, attr := range kept {
		n.SetAttribute(attr.Name, attr.Value)
	}
}

// prefixID returns id with the author ID prefix and records it. With a
// per-render prefix, the result is renderPrefix + idPrefix + authored ID.
func (p *authorAttributePolicy) prefixID(id string, ids map[string]string) string {
	if p.idPrefix == "" {
		return id
	}
	prefixed := p.idPrefix + id
	if base, ok := strings.CutPrefix(id, p.renderPrefix); ok && p.renderPrefix != "" {
		// The per-render prefix stays outside the author ID prefix.
		prefixed = p.renderPrefix + p.idPrefix + base
	}
	ids[id] = prefixed
	return prefixed
}

// markContainer attaches the policy to a container. In safe mode it also
// validates and prefixes the ID and drops invalid classes. Components read
// their own settings (tab labels, gauge values) from ExtraAttrs before the
// renderer's attribute filter.
func (p *authorAttributePolicy) markContainer(container *Container, ids map[string]string) {
	container.attrPolicy = p
	if !p.safe {
		return
	}
	if safeAttributeToken(container.ContainerID) {
		container.ContainerID = p.prefixID(container.ContainerID, ids)
	} else {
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

// rewriteAuthorIDReferences points in-document links ("#id"), heading
// permalinks and ARIA ID references at prefixed IDs. References to IDs the
// document does not define (for example the host page's #comments) stay as
// written.
func rewriteAuthorIDReferences(doc *ast.Document, ids map[string]string) {
	refs := func(value string) string {
		fields := strings.Fields(value)
		for i, field := range fields {
			if prefixed, ok := ids[field]; ok {
				fields[i] = prefixed
			}
		}
		return strings.Join(fields, " ")
	}
	//nolint:errcheck // the walker never returns an error
	ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *anchor.Node:
			// Heading permalinks copied the heading ID before this transformer.
			if prefixed, ok := ids[string(node.ID)]; ok {
				node.ID = []byte(prefixed)
			}
		case *ast.Link:
			if fragment, ok := strings.CutPrefix(string(node.Destination), "#"); ok {
				if prefixed, found := ids[fragment]; found {
					node.Destination = []byte("#" + prefixed)
				} else if unescaped, err := url.PathUnescape(fragment); err == nil {
					if prefixed, found := ids[unescaped]; found {
						node.Destination = []byte("#" + prefixed)
					}
				}
			}
		case *Container:
			for key, value := range node.ExtraAttrs {
				if ariaIDRefAttributes[strings.ToLower(key)] {
					node.ExtraAttrs[key] = refs(value)
				}
			}
		}
		for _, attr := range n.Attributes() {
			if value, ok := attr.Value.([]byte); ok && ariaIDRefAttributes[string(attr.Name)] {
				n.SetAttribute(attr.Name, []byte(refs(string(value))))
			}
		}
		return ast.WalkContinue, nil
	})
}
