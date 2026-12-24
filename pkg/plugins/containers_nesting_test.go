package plugins

import (
	"testing"
)

// TestContainerExtension_CloseFenceMatchesNearestSameDepth covers issue #2409:
// a bare closing fence closes the nearest open container opened with the same
// number of colons, in either nesting order, tight or blank-line separated.
func TestContainerExtension_CloseFenceMatchesNearestSameDepth(t *testing.T) {
	const stepPair = "<div class=\"scrolly\">\n<div class=\"step\">\n<p>Q1</p>\n</div>\n<div class=\"step\">\n<p>Q3</p>\n</div>\n</div>\n"
	const statPair = "<div class=\"md-columns\">\n<div class=\"md-stat\">\n<p>A</p>\n</div>\n<div class=\"md-stat\">\n<p>B</p>\n</div>\n</div>\n"
	const threeLevels = "<div class=\"a\">\n<div class=\"b\">\n<div class=\"c\">\n<p>X</p>\n</div>\n<p>Y</p>\n</div>\n<p>Z</p>\n</div>\n"
	const innerThenAfter = "<div class=\"outer\">\n<div class=\"inner\">\n<p>Q1</p>\n</div>\n<p>after</p>\n</div>\n"
	const emptyChapters = "<div class=\"md-chapters\">\n</div>\n<p>after</p>\n"
	const bothClosedThenAfter = "<div class=\"outer\">\n<div class=\"inner\">\n<p>Q1</p>\n</div>\n</div>\n<p>after</p>\n"

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "outer longer tight",
			input: ":::: scrolly\n::: step\nQ1\n:::\n::: step\nQ3\n:::\n::::\n",
			want:  stepPair,
		},
		{
			name:  "outer longer blank lines",
			input: ":::: scrolly\n\n::: step\n\nQ1\n\n:::\n\n::: step\n\nQ3\n\n:::\n\n::::\n",
			want:  stepPair,
		},
		{
			name:  "outer shorter blank lines",
			input: "::: md-columns\n\n:::: md-stat\nA\n::::\n\n:::: md-stat\nB\n::::\n\n:::\n",
			want:  statPair,
		},
		{
			name:  "outer shorter tight",
			input: "::: md-columns\n:::: md-stat\nA\n::::\n:::: md-stat\nB\n::::\n:::\n",
			want:  statPair,
		},
		{
			name:  "three levels outer longer tight",
			input: ":::::: a\n::::: b\n:::: c\nX\n::::\nY\n:::::\nZ\n::::::\n",
			want:  threeLevels,
		},
		{
			name:  "three levels outer longer blank lines",
			input: ":::::: a\n\n::::: b\n\n:::: c\n\nX\n\n::::\n\nY\n\n:::::\n\nZ\n\n::::::\n",
			want:  threeLevels,
		},
		{
			name:  "three levels outer shorter tight",
			input: "::: a\n:::: b\n::::: c\nX\n:::::\nY\n::::\nZ\n:::\n",
			want:  threeLevels,
		},
		{
			name:  "three levels outer shorter blank lines",
			input: "::: a\n\n:::: b\n\n::::: c\n\nX\n\n:::::\n\nY\n\n::::\n\nZ\n\n:::\n",
			want:  threeLevels,
		},
		{
			name:  "top-level siblings tight",
			input: "::: a\nX\n:::\n::: b\nY\n:::\nafter\n",
			want:  "<div class=\"a\">\n<p>X</p>\n</div>\n<div class=\"b\">\n<p>Y</p>\n</div>\n<p>after</p>\n",
		},
		{
			name:  "content after inner close stays in parent tight",
			input: ":::: outer\n::: inner\nQ1\n:::\nafter\n::::\n",
			want:  innerThenAfter,
		},
		{
			name:  "close after list item",
			input: "::: a\n- item\n:::\nafter\n",
			want:  "<div class=\"a\">\n<ul>\n<li>item</li>\n</ul>\n</div>\n<p>after</p>\n",
		},
		{
			name:  "empty container tight",
			input: "::: md-chapters\n:::\nafter\n",
			want:  emptyChapters,
		},
		{
			name:  "empty container blank line",
			input: "::: md-chapters\n\n:::\n\nafter\n",
			want:  emptyChapters,
		},
		{
			name:  "empty four-colon container tight",
			input: ":::: md-chapters\n::::\nafter\n",
			want:  emptyChapters,
		},
		{
			name:  "empty container with attributes",
			input: "::: md-chapters {#rail}\n:::\nafter\n",
			want:  "<div id=\"rail\" class=\"md-chapters\">\n</div>\n<p>after</p>\n",
		},
		{
			name:  "empty container nested outer longer",
			input: ":::: story\n::: md-chapters\n:::\nafter\n::::\n",
			want:  "<div class=\"story\">\n<div class=\"md-chapters\">\n</div>\n<p>after</p>\n</div>\n",
		},
		{
			name:  "empty container nested outer shorter",
			input: "::: story\n\n:::: md-chapters\n::::\n\nafter\n\n:::\n",
			want:  "<div class=\"story\">\n<div class=\"md-chapters\">\n</div>\n<p>after</p>\n</div>\n",
		},
		{
			name:  "backtick and tilde fences hide colon lines",
			input: ":::: box\n```md\n:::\n::::\n```\n~~~\n:::\n~~~\nafter\n::::\n",
			want:  "<div class=\"box\">\n<pre><code class=\"language-md\">:::\n::::\n</code></pre>\n<pre><code>:::\n</code></pre>\n<p>after</p>\n</div>\n",
		},
		{
			name:  "fence inside nested container",
			input: "::: a\n:::: b\n```\n:::\n```\n::::\n:::\n",
			want:  "<div class=\"a\">\n<div class=\"b\">\n<pre><code>:::\n</code></pre>\n</div>\n</div>\n",
		},
		{
			name:  "closing fence with trailing whitespace",
			input: ":::: outer\n::: inner\nQ1\n:::   \nafter\n::::\t\n",
			want:  innerThenAfter,
		},
		{
			name:  "unclosed containers close at end of document",
			input: ":::: outer\n::: inner\nQ1\n",
			want:  "<div class=\"outer\">\n<div class=\"inner\">\n<p>Q1</p>\n</div>\n</div>\n",
		},
		{
			name:  "longer outer fence closes open inner containers",
			input: ":::: outer\n::: inner\nQ1\n::::\nafter\n",
			want:  bothClosedThenAfter,
		},
		{
			name:  "shorter outer fence closes open inner containers",
			input: "::: outer\n:::: inner\nQ1\n:::\nafter\n",
			want:  bothClosedThenAfter,
		},
		{
			name:  "unmatched longer fence closes innermost",
			input: ":::: outer\n::: inner\nQ1\n:::::\nafter\n::::\n",
			want:  innerThenAfter,
		},
		{
			name:  "unmatched shorter fence closes innermost",
			input: ":::: a\nX\n:::\nafter\n",
			want:  "<div class=\"a\">\n<p>X</p>\n</div>\n<p>after</p>\n",
		},
		{
			name:  "attribute syntax preserved",
			input: ":::: outer {#o .wide data-kind=\"note\"}\n::: inner {.x key=value}\nQ1\n:::\n::::\n",
			want:  "<div id=\"o\" class=\"outer wide\" data-kind=\"note\">\n<div class=\"inner x\" key=\"value\">\n<p>Q1</p>\n</div>\n</div>\n",
		},
		{
			name:  "bare fence outside containers is text",
			input: "para\n:::\n",
			want:  "<p>para\n:::</p>\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := renderContainerMarkdown(t, tt.input); got != tt.want {
				t.Fatalf("render mismatch\ninput:\n%s\ngot:\n%s\nwant:\n%s", tt.input, got, tt.want)
			}
		})
	}
}
