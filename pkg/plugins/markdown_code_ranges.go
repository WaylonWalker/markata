package plugins

import "strings"

// markdownCodeRanges returns the byte ranges [start, end) of fenced code
// blocks and inline code spans in Markdown source, in ascending order.
//
// The scanner follows CommonMark closely enough to protect authored code
// examples from embed processing:
//   - A fence is a line of three or more backticks or tildes, optionally
//     indented or prefixed by blockquote markers or a list marker. A backtick
//     fence's info string cannot contain backticks. The block ends at a line
//     with a run of the same character that is at least as long and has only
//     trailing whitespace. An unclosed fence runs to the end of the document.
//   - Outside fences, a run of N backticks opens a code span that ends at the
//     next run of exactly N backticks. A span cannot cross a blank line. A
//     run with no matching close is literal text. A backslash escapes the
//     next character outside code spans.
func markdownCodeRanges(src string) [][2]int {
	fences := fencedCodeRanges(src)
	var ranges [][2]int
	gapStart := 0
	for _, fence := range fences {
		ranges = appendInlineCodeRanges(ranges, src, gapStart, fence[0])
		ranges = append(ranges, fence)
		gapStart = fence[1]
	}
	return appendInlineCodeRanges(ranges, src, gapStart, len(src))
}

// transformOutsideMarkdownCode applies fn to every part of content that is
// not inside a fenced code block or inline code span and returns the result.
// Code is copied through unchanged.
func transformOutsideMarkdownCode(content string, fn func(string) string) string {
	ranges := markdownCodeRanges(content)
	if len(ranges) == 0 {
		return fn(content)
	}
	var sb strings.Builder
	sb.Grow(len(content))
	last := 0
	for _, r := range ranges {
		if r[0] > last {
			sb.WriteString(fn(content[last:r[0]]))
		}
		sb.WriteString(content[r[0]:r[1]])
		last = r[1]
	}
	if last < len(content) {
		sb.WriteString(fn(content[last:]))
	}
	return sb.String()
}

// stripMarkdownCode returns content with all code blocks and code spans
// replaced by a newline, so only prose that embeds may transform remains.
func stripMarkdownCode(content string) string {
	ranges := markdownCodeRanges(content)
	if len(ranges) == 0 {
		return content
	}
	var sb strings.Builder
	last := 0
	for _, r := range ranges {
		sb.WriteString(content[last:r[0]])
		// Keep a separator so text on both sides of a span does not join
		// into a new embed match.
		sb.WriteByte('\n')
		last = r[1]
	}
	sb.WriteString(content[last:])
	return sb.String()
}

// fencedCodeRanges finds fenced code blocks, tracking the list items and
// blockquotes that contain them so indentation is measured relative to the
// container, as in CommonMark:
//   - a fence opens only with at most 3 spaces of indentation beyond the
//     content column of the enclosing list item (or the document), so a
//     fence-like line inside an indented code block is not a fence;
//   - a fence closes at a matching closing line, or where its container
//     ends: a non-blank line indented less than the list item's content
//     column, or a line with fewer blockquote markers. Only a fence at
//     document level runs to the end of an unterminated document.
func fencedCodeRanges(src string) [][2]int {
	var ranges [][2]int
	var lists []int // content columns of open list items, innermost last
	var fence *openFence

	for lineStart := 0; lineStart < len(src); {
		lineEnd := len(src)
		if idx := strings.IndexByte(src[lineStart:], '\n'); idx >= 0 {
			lineEnd = lineStart + idx + 1
		}
		line := mdLineOf(src[lineStart:lineEnd])

		if fence != nil {
			if line.quotes < fence.quotes || (!line.blank && line.indent < fence.container) {
				// The container ended; the fence ends with it.
				ranges = append(ranges, [2]int{fence.start, lineStart})
				fence = nil
			} else {
				if line.indent-fence.container <= 3 && isClosingFenceRun(line.rest, fence.char, fence.length) {
					ranges = append(ranges, [2]int{fence.start, lineEnd})
					fence = nil
				}
				lineStart = lineEnd
				continue
			}
		}

		if line.blank {
			lineStart = lineEnd
			continue
		}
		for len(lists) > 0 && line.indent < lists[len(lists)-1] {
			lists = lists[:len(lists)-1]
		}
		container := 0
		if len(lists) > 0 {
			container = lists[len(lists)-1]
		}
		if line.indent-container > 3 {
			// Indented code (or a lazy continuation): no block starts here.
			lineStart = lineEnd
			continue
		}
		rest, column := line.rest, line.indent
		if width, ok := listMarkerWidth(rest); ok {
			contentColumn := column + width
			lists = append(lists, contentColumn)
			container = contentColumn
			rest = strings.TrimLeft(rest[width:], " \t")
		}
		if ch, n, ok := openingFenceRun(rest); ok {
			fence = &openFence{start: lineStart, char: ch, length: n, container: container, quotes: line.quotes}
		}
		lineStart = lineEnd
	}
	if fence != nil {
		ranges = append(ranges, [2]int{fence.start, len(src)})
	}
	return ranges
}

type openFence struct {
	start     int
	char      byte
	length    int
	container int // content column of the enclosing list item, or 0
	quotes    int // blockquote depth
}

// mdLine is one line after removing blockquote markers.
type mdLine struct {
	quotes int    // number of leading blockquote markers
	indent int    // columns of indentation after them (tabs to 4)
	rest   string // text after the indentation, without the newline
	blank  bool
}

func mdLineOf(raw string) mdLine {
	text := strings.TrimRight(raw, "\r\n")
	var line mdLine
	for {
		trimmed := strings.TrimLeft(text, " ")
		if len(text)-len(trimmed) > 3 || !strings.HasPrefix(trimmed, ">") {
			break
		}
		line.quotes++
		text = strings.TrimPrefix(trimmed[1:], " ")
	}
	column := 0
	i := 0
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		if text[i] == '\t' {
			column += 4 - column%4
		} else {
			column++
		}
		i++
	}
	line.indent = column
	line.rest = text[i:]
	line.blank = strings.TrimSpace(line.rest) == ""
	return line
}

// listMarkerWidth returns the width of a list marker and the spaces after
// it ("- ", "* ", "+ ", "1. ", "1) "), or false if rest is not a list item.
func listMarkerWidth(rest string) (int, bool) {
	n := 0
	switch {
	case len(rest) >= 1 && (rest[0] == '-' || rest[0] == '*' || rest[0] == '+'):
		n = 1
	default:
		for n < len(rest) && n < 9 && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		if n == 0 || n >= len(rest) || (rest[n] != '.' && rest[n] != ')') {
			return 0, false
		}
		n++
	}
	if n >= len(rest) {
		return 0, false
	}
	if rest[n] != ' ' && rest[n] != '\t' {
		return 0, false
	}
	spaces := 0
	for n+spaces < len(rest) && rest[n+spaces] == ' ' {
		spaces++
	}
	if spaces > 4 {
		// Indented code inside the item: the content starts one space in.
		spaces = 1
	}
	return n + spaces, true
}

// openingFenceRun reports a fence opener at the start of rest.
func openingFenceRun(rest string) (fenceChar byte, fenceLen int, ok bool) {
	if rest == "" || (rest[0] != '`' && rest[0] != '~') {
		return 0, 0, false
	}
	ch := rest[0]
	n := 0
	for n < len(rest) && rest[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.IndexByte(rest[n:], '`') >= 0 {
		// "```code```" on one line is an inline code span, not a fence.
		return 0, 0, false
	}
	return ch, n, true
}

func isClosingFenceRun(rest string, fenceChar byte, fenceLen int) bool {
	n := 0
	for n < len(rest) && rest[n] == fenceChar {
		n++
	}
	return n >= fenceLen && strings.TrimSpace(rest[n:]) == ""
}

func appendInlineCodeRanges(ranges [][2]int, src string, start, end int) [][2]int {
	i := start
	for i < end {
		c := src[i]
		if c == '\\' {
			i += 2
			continue
		}
		if c != '`' {
			i++
			continue
		}
		openStart := i
		for i < end && src[i] == '`' {
			i++
		}
		runLen := i - openStart
		if closeEnd := findClosingBacktickRun(src, i, end, runLen); closeEnd >= 0 {
			ranges = append(ranges, [2]int{openStart, closeEnd})
			i = closeEnd
		}
	}
	return ranges
}

// findClosingBacktickRun returns the end offset of the first run of exactly
// runLen backticks in src[from:end], or -1 if a blank line or end comes first.
func findClosingBacktickRun(src string, from, end, runLen int) int {
	j := from
	for j < end {
		switch src[j] {
		case '`':
			k := j
			for k < end && src[k] == '`' {
				k++
			}
			if k-j == runLen {
				return k
			}
			j = k
		case '\n':
			if isBlankLineAt(src, j+1, end) {
				return -1
			}
			j++
		default:
			j++
		}
	}
	return -1
}

func isBlankLineAt(src string, pos, end int) bool {
	for pos < end {
		switch src[pos] {
		case ' ', '\t', '\r':
			pos++
		case '\n':
			return true
		default:
			return false
		}
	}
	return true
}
