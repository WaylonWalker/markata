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

func fencedCodeRanges(src string) [][2]int {
	var ranges [][2]int
	inFence := false
	var fenceChar byte
	fenceLen := 0
	fenceStart := 0

	for lineStart := 0; lineStart < len(src); {
		lineEnd := len(src)
		if idx := strings.IndexByte(src[lineStart:], '\n'); idx >= 0 {
			lineEnd = lineStart + idx + 1
		}
		line := src[lineStart:lineEnd]
		if inFence {
			if isClosingCodeFence(line, fenceChar, fenceLen) {
				ranges = append(ranges, [2]int{fenceStart, lineEnd})
				inFence = false
			}
		} else if ch, n, ok := openingCodeFence(line); ok {
			inFence = true
			fenceChar = ch
			fenceLen = n
			fenceStart = lineStart
		}
		lineStart = lineEnd
	}
	if inFence {
		ranges = append(ranges, [2]int{fenceStart, len(src)})
	}
	return ranges
}

// trimFencePrefix removes indentation and blockquote markers.
func trimFencePrefix(line string) string {
	return strings.TrimLeft(line, " \t>")
}

// trimListMarker removes one leading list marker ("- ", "* ", "+ ", "1. ",
// "1) ") so a fence that opens a list item is still recognized.
func trimListMarker(line string) string {
	if len(line) >= 2 && (line[0] == '-' || line[0] == '*' || line[0] == '+') && (line[1] == ' ' || line[1] == '\t') {
		return strings.TrimLeft(line[2:], " \t")
	}
	i := 0
	for i < len(line) && i < 9 && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(line) && (line[i] == '.' || line[i] == ')') && (line[i+1] == ' ' || line[i+1] == '\t') {
		return strings.TrimLeft(line[i+2:], " \t")
	}
	return line
}

func openingCodeFence(line string) (fenceChar byte, fenceLen int, ok bool) {
	trimmed := trimListMarker(trimFencePrefix(line))
	if trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return 0, 0, false
	}
	ch := trimmed[0]
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.IndexByte(trimmed[n:], '`') >= 0 {
		// "```code```" on one line is an inline code span, not a fence.
		return 0, 0, false
	}
	return ch, n, true
}

func isClosingCodeFence(line string, fenceChar byte, fenceLen int) bool {
	trimmed := trimFencePrefix(line)
	n := 0
	for n < len(trimmed) && trimmed[n] == fenceChar {
		n++
	}
	if n < fenceLen {
		return false
	}
	return strings.TrimSpace(trimmed[n:]) == ""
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
