package plugins

import "testing"

func TestMarkdownInSpans_SortedMergedLookup(t *testing.T) {
	spans := mergeMarkdownSpans([]markdownSpan{{20, 25}, {0, 5}, {3, 8}, {8, 10}, {30, 31}})
	want := []markdownSpan{{0, 10}, {20, 25}, {30, 31}}
	if len(spans) != len(want) {
		t.Fatalf("merged = %v, want %v", spans, want)
	}
	for i := range want {
		if spans[i] != want[i] {
			t.Fatalf("merged = %v, want %v", spans, want)
		}
	}
	for _, tc := range []struct {
		pos  int
		want bool
	}{{-1, false}, {0, true}, {9, true}, {10, false}, {19, false}, {20, true}, {24, true}, {25, false}, {30, true}, {31, false}, {99, false}} {
		if got := markdownInSpans(spans, tc.pos); got != tc.want {
			t.Errorf("markdownInSpans(%d) = %v, want %v", tc.pos, got, tc.want)
		}
	}
	if markdownInSpans(nil, 0) {
		t.Error("empty spans must not contain any position")
	}
}

func TestBlankMarkdownSpans_KeepsOffsetsAndNewlines(t *testing.T) {
	got := blankMarkdownSpans("a `<a\nb>` c", []markdownSpan{{2, 9}})
	if got != "a    \n    c" {
		t.Fatalf("got %q", got)
	}
}
