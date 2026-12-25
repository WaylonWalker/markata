package excalidrawsvg

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Every author-controlled string reaches the SVG through attr or text. Both
// replace invalid UTF-8 and characters XML 1.0 cannot carry, then escape the
// markup characters, so text cannot close an element or open a new one.

func xmlSafeRune(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' ||
		(r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF)
}

func escapeXML(s string, attribute bool) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == utf8.RuneError && size <= 1 {
			b.WriteRune('�')
			continue
		}
		if !xmlSafeRune(r) {
			b.WriteRune('�')
			continue
		}
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			if attribute {
				b.WriteString("&quot;")
			} else {
				b.WriteRune(r)
			}
		case '\'':
			if attribute {
				b.WriteString("&#39;")
			} else {
				b.WriteRune(r)
			}
		case '\t', '\n', '\r':
			if attribute {
				fmt.Fprintf(&b, "&#x%X;", r)
			} else {
				b.WriteRune(r)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func attr(s string) string { return escapeXML(s, true) }
func text(s string) string { return escapeXML(s, false) }

var (
	hexColorPattern   = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	namedColorPattern = regexp.MustCompile(`^[a-zA-Z]{3,30}$`)
	funcColorPattern  = regexp.MustCompile(`^(?:rgb|rgba|hsl|hsla)\(\s*[-+0-9.%]+(?:\s*[,/ ]\s*[-+0-9.%]+(?:deg)?){2,3}\s*\)$`)
)

// safeColor accepts the color syntaxes Excalidraw produces. Anything else
// could smuggle CSS such as url(...) into a paint attribute, so it is
// replaced with the element default and reported.
func safeColor(color, fallback, field string, diagnostics *[]string) string {
	trimmed := strings.TrimSpace(color)
	if trimmed == "" {
		return fallback
	}
	if hexColorPattern.MatchString(trimmed) || namedColorPattern.MatchString(trimmed) || funcColorPattern.MatchString(trimmed) {
		return trimmed
	}
	*diagnostics = append(*diagnostics, fmt.Sprintf("%s %q is not a supported color; using %s", field, truncateForDiagnostic(color), fallback))
	return fallback
}

func truncateForDiagnostic(s string) string {
	if utf8.RuneCountInString(s) <= 40 {
		return s
	}
	runes := []rune(s)
	return string(runes[:40]) + "…"
}
