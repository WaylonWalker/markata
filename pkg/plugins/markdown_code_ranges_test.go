package plugins

import (
	"strings"
	"testing"
)

// codeTexts returns the source text of every code range.
func codeTexts(src string) []string {
	ranges := markdownCodeRanges(src)
	texts := make([]string, 0, len(ranges))
	for _, r := range ranges {
		texts = append(texts, src[r[0]:r[1]])
	}
	return texts
}

func TestMarkdownCodeRanges(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{"no code", "plain ![[https://a.dev]] text", nil},
		{"inline span", "use `![[https://url]]` syntax", []string{"`![[https://url]]`"}},
		{"double backtick span", "use `` a ` b `` here", []string{"`` a ` b ``"}},
		{"unmatched backtick is literal", "a ` b ![[https://a.dev]]", nil},
		{"span length must match", "a `` b ` c", nil},
		{"escaped backtick", "a \\` b ` c `", []string{"` c `"}},
		{"span stops at blank line", "a ` b\n\nc ` d", nil},
		{"span crosses single newline", "a ` b\nc ` d", []string{"` b\nc `"}},
		{"backtick fence", "x\n```md\n![[https://a.dev]]\n```\ny", []string{"```md\n![[https://a.dev]]\n```\n"}},
		{"fence containing backticks", "```md\nuse `code` and ![[https://a.dev]]\n```\n", []string{"```md\nuse `code` and ![[https://a.dev]]\n```\n"}},
		{"tilde fence", "~~~\n![embed](https://a.dev)\n~~~\n", []string{"~~~\n![embed](https://a.dev)\n~~~\n"}},
		{"longer closing fence", "````\n```\ninner\n```\n````\n", []string{"````\n```\ninner\n```\n````\n"}},
		{"unclosed fence runs to end", "a\n```\n![[https://a.dev]]\n", []string{"```\n![[https://a.dev]]\n"}},
		{"indented fence in list", "- item\n  ```\n  ![[https://a.dev]]\n  ```\n", []string{"  ```\n  ![[https://a.dev]]\n  ```\n"}},
		{"fence opening list item", "- ```\n  code\n  ```\n", []string{"- ```\n  code\n  ```\n"}},
		{"blockquote fence", "> ```\n> code\n> ```\n", []string{"> ```\n> code\n> ```\n"}},
		{"single-line triple backticks are a span", "a ```x``` b", []string{"```x```"}},
		{"span after fence", "```\nc\n```\nthen `d`", []string{"```\nc\n```\n", "`d`"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := codeTexts(tt.src)
			if strings.Join(got, "|") != strings.Join(tt.want, "|") || len(got) != len(tt.want) {
				t.Fatalf("code ranges = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTransformOutsideMarkdownCode_LeavesCodeUnchanged(t *testing.T) {
	src := "A `B` C\n```\nD\n```\nE"
	got := transformOutsideMarkdownCode(src, strings.ToLower)
	want := "a `B` c\n```\nD\n```\ne"
	if got != want {
		t.Fatalf("transformOutsideMarkdownCode = %q, want %q", got, want)
	}
}

func TestMarkdownCodeRanges_ContainersBoundFences(t *testing.T) {
	tests := []struct {
		name      string
		src       string
		wantEmbed bool
	}{
		{"indented code block is not a fence", "    ```\n    code\n\nThen ![embed](https://a.io/x)", true},
		{"deeply indented fence-like line", "Para\n\n        ```\n\nThen ![embed](https://a.io/x)", true},
		{"unclosed fence in list ends with the item", "- item\n  ```\n  code\nThen ![embed](https://a.io/x)", true},
		{"unclosed fence in blockquote ends with the quote", "> ```\n> code\n\nThen ![embed](https://a.io/x)", true},
		{"fence in list keeps blank lines", "- item\n  ```\n\n  ![embed](https://a.io/x)\n  ```\n", false},
		{"nested list fence", "- a\n  - b\n    ```\n    ![embed](https://a.io/x)\n    ```\n", false},
		{"top-level unclosed fence runs to end", "```\ncode\n\n![embed](https://a.io/x)", false},
		{"fence with three spaces", "   ```\n![embed](https://a.io/x)\n   ```\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strings.Contains(stripMarkdownCode(tt.src), "![embed](https://a.io/x)")
			if got != tt.wantEmbed {
				t.Fatalf("embed outside code = %t, want %t; ranges %q", got, tt.wantEmbed, codeTexts(tt.src))
			}
		})
	}
}
