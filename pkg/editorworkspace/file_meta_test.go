package editorworkspace

import (
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestFileStatusAndDate(t *testing.T) {
	day := time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		post models.Post
		want string
	}{
		{"draft wins over published", models.Post{Draft: true, Published: true}, "draft"},
		{"published", models.Post{Published: true}, "published"},
		{"neither", models.Post{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fileStatus(&tt.post); got != tt.want {
				t.Errorf("fileStatus() = %q, want %q", got, tt.want)
			}
		})
	}
	if got := fileDate(&models.Post{Date: &day}); got != "2026-03-04" {
		t.Errorf("fileDate() = %q, want 2026-03-04", got)
	}
	if got := fileDate(&models.Post{}); got != "" {
		t.Errorf("fileDate() without date = %q, want empty", got)
	}
}

func TestFile_PublicationStatus(t *testing.T) {
	const today = "2026-12-24"
	tests := []struct {
		name string
		file File
		want string
	}{
		{"draft flag", File{Status: "draft", Date: "2020-01-01"}, StatusDraft},
		{"unpublished", File{Date: "2020-01-01"}, StatusDraft},
		{"future draft stays draft", File{Status: "draft", Date: "2099-01-01"}, StatusDraft},
		{"published past", File{Status: "published", Date: "2026-12-23"}, StatusPublished},
		{"published today", File{Status: "published", Date: today}, StatusPublished},
		{"published undated", File{Status: "published"}, StatusPublished},
		{"scheduled tomorrow", File{Status: "published", Date: "2026-12-25"}, StatusScheduled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.file.PublicationStatus(today); got != tt.want {
				t.Errorf("PublicationStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}
