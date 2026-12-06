package templates

import (
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestFeedTimePrecision(t *testing.T) {
	stamp := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"date: 2026-12-05", ""},
		{"date: '2026-12-05 00:00:00'", "second"},
		{"date: 2026-12-05T00:00:00-06:00", "second"},
		{"date: 2026-12-05 10:22", "minute"},
		{"date: 2026-12-05T10:22:00Z", "second"},
		{"publishdate: 2026-12-05\ndate: 2026-12-05T10:22:00Z", ""},
		{"publishdate: null\npubdate: '2026-12-05 10:22'", "minute"},
		{"", ""},
	} {
		p := &models.Post{Date: &stamp, RawFrontmatter: tc.raw}
		if got := feedTimePrecision(p); got != tc.want {
			t.Errorf("feedTimePrecision(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
