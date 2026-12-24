package plugins

import (
	"regexp"
	"sort"
	"strings"
)

// markdownSpan is a half-open byte range [start, end) of Markdown source.
type markdownSpan struct{ start, end int }

// markdownFenceRegex matches the opening or closing line of a fenced code
// block. Fences may be indented (admonition and list bodies) or quoted.
var markdownFenceRegex = regexp.MustCompile("^[ \t>]*(`{3,}|~{3,})(.*)$")

// markdownFencedCodeSpans finds fenced code blocks. A block closes on a line
// with the same fence character repeated at least as often as the opening
// fence; an unclosed block runs to the end of the content.
func markdownFencedCodeSpans(content string) []markdownSpan {
	var spans []markdownSpan
	var fence string
	blockStart := 0
	for lineStart := 0; lineStart < len(content); {
		lineEnd := strings.IndexByte(content[lineStart:], '\n')
		if lineEnd < 0 {
			lineEnd = len(content)
		} else {
			lineEnd += lineStart + 1
		}
		line := strings.TrimRight(content[lineStart:lineEnd], "\r\n")
		if m := markdownFenceRegex.FindStringSubmatch(line); m != nil {
			switch {
			case fence == "" && !(m[1][0] == '`' && strings.Contains(m[2], "`")):
				fence, blockStart = m[1], lineStart
			case fence != "" && m[1][0] == fence[0] && len(m[1]) >= len(fence) && strings.TrimSpace(m[2]) == "":
				spans = append(spans, markdownSpan{blockStart, lineEnd})
				fence = ""
			}
		}
		lineStart = lineEnd
	}
	if fence != "" {
		spans = append(spans, markdownSpan{blockStart, len(content)})
	}
	return spans
}

// markdownCodeSpans finds inline code spans: a run of N backticks closed by
// the next run of exactly N backticks in the same paragraph. An unmatched run
// is literal text.
func markdownCodeSpans(content string) []markdownSpan {
	var spans []markdownSpan
	for i := 0; i < len(content); {
		if content[i] != '`' {
			i++
			continue
		}
		start := i
		for i < len(content) && content[i] == '`' {
			i++
		}
		if end := markdownCodeSpanClose(content, i, i-start); end > 0 {
			spans = append(spans, markdownSpan{start, end})
			i = end
		}
	}
	return spans
}

// markdownCodeSpanClose returns the end of the backtick run of exactly width
// that closes a code span opened before from, or 0 when the paragraph ends
// first.
func markdownCodeSpanClose(content string, from, width int) int {
	for j := from; j < len(content); {
		switch content[j] {
		case '`':
			runStart := j
			for j < len(content) && content[j] == '`' {
				j++
			}
			if j-runStart == width {
				return j
			}
		case '\n':
			// A blank line ends the paragraph, and with it any code span.
			next := content[j+1:]
			if lineEnd := strings.IndexByte(next, '\n'); lineEnd >= 0 {
				next = next[:lineEnd]
			}
			if strings.TrimSpace(next) == "" {
				return 0
			}
			j++
		default:
			j++
		}
	}
	return 0
}

// markdownCodeRegions returns the fenced code blocks and inline code spans
// of Markdown source, sorted and merged. Inline code spans are only searched
// between fences.
func markdownCodeRegions(content string) []markdownSpan {
	fenced := markdownFencedCodeSpans(content)
	spans := append([]markdownSpan(nil), fenced...)
	segmentStart := 0
	for _, block := range append(fenced, markdownSpan{len(content), len(content)}) {
		for _, span := range markdownCodeSpans(content[segmentStart:block.start]) {
			spans = append(spans, markdownSpan{segmentStart + span.start, segmentStart + span.end})
		}
		segmentStart = block.end
	}
	return mergeMarkdownSpans(spans)
}

// blankMarkdownSpans returns content with every byte inside spans replaced
// by a space, keeping newlines and length so byte offsets stay valid.
func blankMarkdownSpans(content string, spans []markdownSpan) string {
	if len(spans) == 0 {
		return content
	}
	blanked := []byte(content)
	for _, span := range spans {
		for i := span.start; i < span.end; i++ {
			if blanked[i] != '\n' {
				blanked[i] = ' '
			}
		}
	}
	return string(blanked)
}

// mergeMarkdownSpans sorts spans and merges overlapping or touching ones, so
// markdownInSpans can binary search them.
func mergeMarkdownSpans(spans []markdownSpan) []markdownSpan {
	if len(spans) < 2 {
		return spans
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	merged := spans[:1]
	for _, span := range spans[1:] {
		last := &merged[len(merged)-1]
		if span.start <= last.end {
			if span.end > last.end {
				last.end = span.end
			}
			continue
		}
		merged = append(merged, span)
	}
	return merged
}

// markdownInSpans reports whether pos falls inside any span. spans must be
// sorted and merged (see mergeMarkdownSpans).
func markdownInSpans(spans []markdownSpan, pos int) bool {
	i := sort.Search(len(spans), func(i int) bool { return spans[i].end > pos })
	return i < len(spans) && spans[i].start <= pos
}
