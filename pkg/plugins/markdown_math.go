package plugins

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"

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
		if attr.Name.Space != "" || !mathMLAttributes[attr.Name.Local] {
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

func convertMathFence(source string) ([]byte, bool) {
	if len(source) > maxMathSourceBytes || strings.TrimSpace(source) == "" {
		return nil, false
	}
	out, err := formula.MathML(source, formula.Options{Display: true, Strict: true})
	return out, err == nil && safeGeneratedMathML(out)
}

//nolint:errcheck // Goldmark owns the writer lifecycle.
func renderMathFence(w util.BufWriter, source []byte, node *pluginFence) {
	var raw strings.Builder
	for i := 0; i < node.lines.Len(); i++ {
		line := node.lines.At(i)
		raw.Write(line.Value(source))
	}
	if out, ok := convertMathFence(raw.String()); ok {
		_, _ = w.WriteString("<div class=\"md-math\">")
		_, _ = w.Write(out)
		_, _ = w.WriteString("</div>\n")
		return
	}
	_, _ = w.WriteString("<pre><code class=\"language-math\">")
	_, _ = w.Write(util.EscapeHTML([]byte(raw.String())))
	_, _ = w.WriteString("</code></pre>\n")
}
