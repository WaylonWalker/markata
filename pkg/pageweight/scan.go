package pageweight

import "bytes"

// The scanners in this file replace the case-insensitive regular expressions
// that page weight used before:
//
//	(?is)<script\b([^>]*)>(.*?)</script\s*>
//	(?is)<style\b[^>]*>(.*?)</style\s*>
//	(?is)<link\b[^>]*>
//	(?i)<img\b
//	(?i)<iframe\b
//	(?is)\bdata-graph="([^"]*)"
//	(?i)(?:^|\s)src\s*=
//
// They return the same non-overlapping, leftmost-first matches as Go's regexp
// package, including its rules for case folding, \b and \s:
//
//   - (?i) uses Unicode simple case folding. For the letters used here, that
//     adds U+017F (long s) to "s" and U+212A (Kelvin sign) to "k".
//   - \b is an ASCII word boundary. A non-ASCII rune is never a word character.
//   - \s is [\t\n\f\r ].
//
// pageweight's differential tests compare these scanners with the regular
// expressions on generated and real pages.

const (
	longS      = "\u017f" // folds to "s" under (?i)
	kelvinSign = "\u212a" // folds to "k" under (?i)
)

// isASCIIWordByte reports whether b is in regexp's \w class.
func isASCIIWordByte(b byte) bool {
	return b == '_' || ('0' <= b && b <= '9') || ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

// isRegexpSpace reports whether b is in regexp's \s class.
func isRegexpSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\f' || b == '\r'
}

// foldPrefix matches word at data[i:] with regexp (?i) semantics. word must
// be lower-case ASCII. It returns the end of the match and whether the last
// matched rune is an ASCII word character.
func foldPrefix(data []byte, i int, word string) (end int, lastWord, ok bool) {
	for j := 0; j < len(word); j++ {
		want := word[j]
		if i < len(data) {
			got := data[i]
			if 'A' <= got && got <= 'Z' {
				got += 'a' - 'A'
			}
			if got == want {
				lastWord = isASCIIWordByte(data[i])
				i++
				continue
			}
		}
		switch {
		case want == 's' && bytes.HasPrefix(data[i:], []byte(longS)):
			i += len(longS)
		case want == 'k' && bytes.HasPrefix(data[i:], []byte(kelvinSign)):
			i += len(kelvinSign)
		default:
			return 0, false, false
		}
		lastWord = false
	}
	return i, lastWord, true
}

// wordBoundaryAfter evaluates \b between a matched rune and data[end].
func wordBoundaryAfter(data []byte, end int, previousWord bool) bool {
	nextWord := end < len(data) && isASCIIWordByte(data[end])
	return previousWord != nextWord
}

// tagNameAt matches "<name\b" at data[i], where data[i] is '<'.
func tagNameAt(data []byte, i int, name string) (end int, ok bool) {
	end, lastWord, ok := foldPrefix(data, i+1, name)
	if !ok || !wordBoundaryAfter(data, end, lastWord) {
		return 0, false
	}
	return end, true
}

// findClosingTag finds the first "</name\s*>" at or after from. It returns the
// start and end of the closing tag.
func findClosingTag(data []byte, from int, name string) (start, end int, ok bool) {
	for pos := from; pos < len(data); {
		offset := bytes.IndexByte(data[pos:], '<')
		if offset < 0 {
			return 0, 0, false
		}
		start = pos + offset
		if start+1 < len(data) && data[start+1] == '/' {
			if nameEnd, _, matched := foldPrefix(data, start+2, name); matched {
				end = nameEnd
				for end < len(data) && isRegexpSpace(data[end]) {
					end++
				}
				if end < len(data) && data[end] == '>' {
					return start, end + 1, true
				}
			}
		}
		pos = start + 1
	}
	return 0, 0, false
}

// forEachRawTextElement visits each match of (?is)<name\b([^>]*)>(.*?)</name\s*>
// with its attribute text and body.
func forEachRawTextElement(data []byte, name string, visit func(attrs, body []byte)) {
	for pos := 0; pos < len(data); {
		offset := bytes.IndexByte(data[pos:], '<')
		if offset < 0 {
			return
		}
		start := pos + offset
		nameEnd, ok := tagNameAt(data, start, name)
		if !ok {
			pos = start + 1
			continue
		}
		gt := bytes.IndexByte(data[nameEnd:], '>')
		if gt < 0 {
			// Every later start would also lack a '>'.
			return
		}
		gt += nameEnd
		closeStart, closeEnd, found := findClosingTag(data, gt+1, name)
		if !found {
			// Every later start would search a suffix of this range.
			return
		}
		visit(data[nameEnd:gt], data[gt+1:closeStart])
		pos = closeEnd
	}
}

// forEachOpenTag visits each match of (?is)<name\b[^>]*>.
func forEachOpenTag(data []byte, name string, visit func(tag []byte)) {
	for pos := 0; pos < len(data); {
		offset := bytes.IndexByte(data[pos:], '<')
		if offset < 0 {
			return
		}
		start := pos + offset
		nameEnd, ok := tagNameAt(data, start, name)
		if !ok {
			pos = start + 1
			continue
		}
		gt := bytes.IndexByte(data[nameEnd:], '>')
		if gt < 0 {
			return
		}
		gt += nameEnd
		visit(data[start : gt+1])
		pos = gt + 1
	}
}

// countTagStarts counts the matches of (?i)<name\b.
func countTagStarts(data []byte, name string) int {
	count := 0
	for pos := 0; pos < len(data); {
		offset := bytes.IndexByte(data[pos:], '<')
		if offset < 0 {
			break
		}
		start := pos + offset
		if nameEnd, ok := tagNameAt(data, start, name); ok {
			count++
			pos = nameEnd
			continue
		}
		pos = start + 1
	}
	return count
}

// graphAttributeBytes sums the value lengths of (?is)\bdata-graph="([^"]*)".
func graphAttributeBytes(data []byte) int {
	const prefix = "data-graph=\""
	const dashOffset = len("data")
	total := 0
	for pos := 0; pos < len(data); {
		offset := bytes.IndexByte(data[pos:], '-')
		if offset < 0 {
			break
		}
		dash := pos + offset
		start := dash - dashOffset
		if start < pos {
			pos = dash + 1
			continue
		}
		// "d" is a word character, so \b needs a non-word rune (or the start
		// of the input) before it. Any non-ASCII byte ends a non-word rune.
		if start > 0 && isASCIIWordByte(data[start-1]) {
			pos = dash + 1
			continue
		}
		valueStart, _, ok := foldPrefix(data, start, prefix)
		if !ok {
			pos = dash + 1
			continue
		}
		quote := bytes.IndexByte(data[valueStart:], '"')
		if quote < 0 {
			break
		}
		total += quote
		pos = valueStart + quote + 1
	}
	return total
}

// hasSrcAttribute reports whether attrs matches (?i)(?:^|\s)src\s*=.
func hasSrcAttribute(attrs string) bool {
	data := []byte(attrs)
	for i := 0; i < len(data); i++ {
		if i > 0 && !isRegexpSpace(data[i-1]) {
			continue
		}
		end, _, ok := foldPrefix(data, i, "src")
		if !ok {
			continue
		}
		for end < len(data) && isRegexpSpace(data[end]) {
			end++
		}
		if end < len(data) && data[end] == '=' {
			return true
		}
	}
	return false
}
