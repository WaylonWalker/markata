package plugins

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"regexp"
	"strings"

	"github.com/WaylonWalker/markata/pkg/models"

	"github.com/polestorm/gomathgo/formula"
	"github.com/yuin/goldmark/util"
)

const (
	mathMLNamespace    = "http://www.w3.org/1998/Math/MathML"
	maxMathSourceBytes = 4096
	maxMathOutputBytes = 256 * 1024

	// mathFenceLanguage is the code fence info string that opts into MathML.
	mathFenceLanguage = "math"

	// MathML names that collide with unrelated string constants elsewhere in
	// the package; named here so the allowlists stay self-describing.
	mathMLRootElement = "math"
	mathMLNoneElement = "none"
	mathMLAccentAttr  = "accent"
	mathMLWidthAttr   = "width"

	mathMLStyleAttr = "style"
	mathMLColorAttr = "mathcolor"

	// mathFallbackAttr marks a math fence that stayed escaped source. Its
	// value is a fixed reason code, never author input, so warm builds can
	// report the fallback from cached HTML.
	mathFallbackAttr = "data-md-math-fallback"

	mathFallbackEmpty        = "empty"
	mathFallbackTooLong      = "source-too-long"
	mathFallbackOutputSize   = "output-too-large"
	mathFallbackUnsafeOutput = "output-not-allowlisted"
	mathFallbackPanic        = "converter-panic"
	mathFallbackConvert      = "conversion-error"
)

// Only renderer-generated presentation MathML from the pinned library is
// accepted. This intentionally rejects styling, links, annotations, foreign
// content, and unfamiliar elements rather than expanding the HTML trust policy.
var mathMLElements = map[string]bool{
	mathMLRootElement: true, "mrow": true, "mi": true, "mn": true, "mo": true,
	"mtext": true, "mspace": true, "mfrac": true, "msqrt": true, "mroot": true,
	"msub": true, "msup": true, "msubsup": true, "munder": true, "mover": true,
	"munderover": true, "mtable": true, "mtr": true, "mtd": true,
	"mstyle": true, "mmultiscripts": true, "mprescripts": true, mathMLNoneElement: true,
	"mpadded": true, "mphantom": true,
}

var mathMLAttributes = map[string]bool{
	"display": true, "displaystyle": true, "scriptlevel": true,
	"stretchy": true, "symmetric": true, "movablelimits": true,
	"largeop": true, mathMLAccentAttr: true, "accentunder": true, "fence": true,
	"separator": true, "form": true, "lspace": true, "rspace": true,
	"minsize": true, "maxsize": true, mathMLWidthAttr: true, "height": true,
	"depth": true, "linethickness": true, "mathvariant": true, "columnalign": true,
}

// The pinned converter writes a few fixed CSS declarations where MathML Core
// has no attribute (column alignment, rules, boxes, negative space). These
// sets enumerate every value it can emit, per element; any other style value
// is rejected. See formula/mathml.go in github.com/polestorm/gomathgo.
const (
	mathStyleLeft       = "text-align:left;justify-items:start"
	mathStyleRight      = "text-align:right;justify-items:end"
	mathStyleRuleLeft   = "border-left:0.04em solid;padding-left:0.4em"
	mathStyleRuleRight  = "border-right:0.04em solid;padding-right:0.4em"
	mathStyleRuleTop    = "border-top:0.04em solid;padding-top:0.5ex"
	mathStyleRuleBottom = "border-bottom:0.04em solid;padding-bottom:0.5ex"
)

var mathMLRowStyles = map[string]bool{
	"border:0.06em solid;padding:0.2em":         true, // \boxed
	"border-top:0.05em solid;padding-top:0.1em": true, // \overline
	"background:linear-gradient(to top left,transparent calc(50% - 0.03em),currentColor calc(50% - 0.03em),currentColor calc(50% + 0.03em),transparent calc(50% + 0.03em))": true, // \cancel
}

var mathMLSpaceStyles = map[string]bool{
	"margin-left:-0.1667em": true, // \!
	"margin-left:-0.2222em": true, // \negmedspace
	"margin-left:-0.2778em": true, // \negthickspace
}

// mathMLCellStyles holds every mtd style: aligned/cases/split/alignat cell
// alignment, plus array cells that combine alignment with rules in the
// converter's fixed order (alignment, left, right, top, bottom).
var mathMLCellStyles = buildMathCellStyles()

// mathMLColors are the values of the converter's closed xcolor name table;
// mathcolor never carries author-supplied text.
var mathMLColors = map[string]bool{
	"#000000": true, "#ffffff": true, "#ff0000": true, "#00ff00": true, "#0000ff": true,
	"#00ffff": true, "#ff00ff": true, "#ffff00": true, "#404040": true, "#808080": true,
	"#bfbfbf": true, "#bf8040": true, "#bfff00": true, "#808000": true, "#ff8000": true,
	"#ffbfbf": true, "#bf0040": true, "#008080": true, "#800080": true, "#ff6321": true,
	"#8c24ff": true, "#660000": true, "#361fff": true, "#0080ff": true, "#ff3b21": true,
	"#009900": true,
}

func buildMathCellStyles() map[string]bool {
	styles := map[string]bool{
		mathStyleLeft + ";padding-left:0":                  true, // aligned pairs
		mathStyleRight + ";padding-right:0":                true,
		mathStyleLeft + ";padding-left:0;padding-right:0":  true, // alignat
		mathStyleRight + ";padding-left:0;padding-right:0": true,
	}
	rules := []string{mathStyleRuleLeft, mathStyleRuleRight, mathStyleRuleTop, mathStyleRuleBottom}
	for _, align := range []string{"", mathStyleLeft, mathStyleRight} { // "" is a centered column
		for mask := 0; mask < 1<<len(rules); mask++ {
			parts := make([]string, 0, len(rules)+1)
			if align != "" {
				parts = append(parts, align)
			}
			for i, rule := range rules {
				if mask&(1<<i) != 0 {
					parts = append(parts, rule)
				}
			}
			if len(parts) > 0 {
				styles[strings.Join(parts, ";")] = true
			}
		}
	}
	return styles
}

// safeMathMLStyledAttr accepts the converter's fixed style and color values
// on the elements that carry them.
func safeMathMLStyledAttr(element, name, value string) bool {
	switch name {
	case mathMLStyleAttr:
		switch element {
		case "mrow":
			return mathMLRowStyles[value]
		case "mspace":
			return mathMLSpaceStyles[value]
		case "mtd":
			return mathMLCellStyles[value]
		}
	case mathMLColorAttr:
		return element == "mstyle" && mathMLColors[value]
	}
	return false
}

func safeMathMLStart(node xml.StartElement, depth int) bool {
	if node.Name.Space != mathMLNamespace || !mathMLElements[node.Name.Local] {
		return false
	}
	if (depth == 0) != (node.Name.Local == mathMLRootElement) {
		return false
	}
	seen := make(map[xml.Name]bool, len(node.Attr))
	for _, attr := range node.Attr {
		if seen[attr.Name] {
			return false
		}
		seen[attr.Name] = true
		if attr.Name.Local == "xmlns" && attr.Name.Space == "" {
			if depth != 0 || attr.Value != mathMLNamespace {
				return false
			}
			continue
		}
		if attr.Name.Space != "" {
			return false
		}
		if !mathMLAttributes[attr.Name.Local] && !safeMathMLStyledAttr(node.Name.Local, attr.Name.Local, attr.Value) {
			return false
		}
	}
	return true
}

func safeGeneratedMathML(data []byte) bool {
	if len(data) == 0 || len(data) > maxMathOutputBytes {
		return false
	}
	// The converter emits one unprefixed root. Refuse XML declarations,
	// doctypes, comments, namespaced prefixes and trailing markup.
	if !bytes.HasPrefix(data, []byte("<math ")) || !bytes.HasSuffix(data, []byte("</math>")) {
		return false
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	depth, roots := 0, 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return depth == 0 && roots == 1
		}
		if err != nil {
			return false
		}
		switch node := token.(type) {
		case xml.StartElement:
			if !safeMathMLStart(node, depth) {
				return false
			}
			if depth == 0 {
				roots++
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(node)) != 0 {
				return false
			}
		default:
			return false
		}
	}
}

// convertMathFence converts one display fence. On failure it returns a fixed
// reason code (the converter's error code or one of the mathFallback* codes)
// for the fallback marker; the code never contains author input.
func convertMathFence(source string) (out []byte, reason string) {
	if strings.TrimSpace(source) == "" {
		return nil, mathFallbackEmpty
	}
	if len(source) > maxMathSourceBytes {
		return nil, mathFallbackTooLong
	}
	defer func() {
		// A converter bug must not abort the build: keep the source readable.
		if recovered := recover(); recovered != nil {
			log.Printf("[math] warning: converter panic: %v", recovered)
			out, reason = nil, mathFallbackPanic
		}
	}()
	out, err := mathMLConverter(source)
	if err != nil {
		var formulaErr *formula.Error
		if errors.As(err, &formulaErr) && mathErrorCode.MatchString(string(formulaErr.Code)) {
			return nil, string(formulaErr.Code)
		}
		return nil, mathFallbackConvert
	}
	if len(out) > maxMathOutputBytes {
		return nil, mathFallbackOutputSize
	}
	if !safeGeneratedMathML(out) {
		return nil, mathFallbackUnsafeOutput
	}
	return out, ""
}

// mathErrorCode guards the converter's error codes before they become an
// attribute value.
var mathErrorCode = regexp.MustCompile(`^[a-z]+(?:-[a-z]+)*$`)

// mathMLConverter is the pinned converter; tests replace it to exercise the
// output cap and panic recovery.
var mathMLConverter = func(source string) ([]byte, error) {
	return formula.MathML(source, formula.Options{Display: true, Strict: true})
}

//nolint:errcheck // Goldmark owns the writer lifecycle.
func renderMathFence(w util.BufWriter, source []byte, node *pluginFence) {
	var raw strings.Builder
	for i := 0; i < node.lines.Len(); i++ {
		line := node.lines.At(i)
		raw.Write(line.Value(source))
	}
	out, reason := convertMathFence(raw.String())
	if reason == "" {
		// A focusable, labeled region lets keyboard users scroll wide equations.
		_, _ = w.WriteString(`<div class="md-math" role="region" aria-label="Equation" tabindex="0">`)
		_, _ = w.Write(out)
		_, _ = w.WriteString("</div>\n")
		return
	}
	_, _ = w.WriteString(`<pre ` + mathFallbackAttr + `="` + reason + `"><code class="language-math">`)
	_, _ = w.Write(util.EscapeHTML([]byte(raw.String())))
	_, _ = w.WriteString("</code></pre>\n")
}

// mathFallbackReasons lists the fallback reason codes in rendered article HTML.
func mathFallbackReasons(articleHTML string) []string {
	marker := mathFallbackAttr + `="`
	var reasons []string
	for rest := articleHTML; ; {
		i := strings.Index(rest, marker)
		if i < 0 {
			return reasons
		}
		rest = rest[i+len(marker):]
		end := strings.IndexByte(rest, '"')
		if end < 0 {
			return reasons
		}
		reasons = append(reasons, rest[:end])
		rest = rest[end:]
	}
}

// warnMathFallbacks logs one build warning per math fence in a post that
// stayed escaped source. It runs for fresh and cache-restored HTML alike.
func warnMathFallbacks(post *models.Post) {
	if !strings.Contains(post.ArticleHTML, mathFallbackAttr) {
		return
	}
	for _, reason := range mathFallbackReasons(post.ArticleHTML) {
		log.Printf("[math] warning: %s: math fence shown as source (%s)", post.Path, mathFallbackDescription(reason))
	}
}

func mathFallbackDescription(reason string) string {
	switch reason {
	case mathFallbackEmpty:
		return "empty fence"
	case mathFallbackTooLong:
		return fmt.Sprintf("source over %d bytes", maxMathSourceBytes)
	case mathFallbackOutputSize:
		return fmt.Sprintf("MathML over %d bytes", maxMathOutputBytes)
	case mathFallbackUnsafeOutput:
		return "generated MathML outside the allowlist"
	case mathFallbackPanic:
		return "converter panic"
	default:
		return "unsupported or invalid LaTeX: " + reason
	}
}
