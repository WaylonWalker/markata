package plugins

import (
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestGroupDailyActivity(t *testing.T) {
	base := time.Date(2026, 12, 5, 0, 0, 0, 0, time.FixedZone("CST", -6*3600))
	posts := []*models.Post{nil, {}, {Date: &base}}
	for i := 1; i <= 205; i++ {
		stamp := base.Add(time.Duration(i) * time.Second)
		posts = append(posts, &models.Post{Date: &stamp})
	}
	older := base.AddDate(0, 0, -2)
	posts = append(posts, &models.Post{Date: &older})
	days := groupDailyActivity(posts)
	if len(days) != 2 || days[0].Date != "2026-12-05" || days[1].Date != "2026-12-03" {
		t.Fatalf("unexpected day grouping: %+v", days)
	}
	day := days[0]
	if day.Count != 206 || len(day.Pages) != 3 || len(day.Pages[2]) != 6 {
		t.Fatalf("unexpected pagination: %+v", day)
	}
	if !day.Pages[0][0].Date.Equal(base.Add(205 * time.Second)) {
		t.Fatal("newest post should come first")
	}
	if !day.Pages[2][5].Date.Equal(base) {
		t.Fatal("oldest post should come last")
	}
}

func TestGroupDailyHours(t *testing.T) {
	makePost := func(stamp, raw string) *models.Post {
		t.Helper()
		date, err := time.Parse(time.RFC3339, stamp)
		if err != nil {
			t.Fatal(err)
		}
		return &models.Post{Date: &date, RawFrontmatter: "date: " + raw}
	}
	posts := []*models.Post{
		makePost("2026-12-05T01:10:00-06:00", "2026-12-05T01:10:00-06:00"),
		makePost("2026-12-05T01:05:00-06:00", "2026-12-05T01:05:00-06:00"),
		makePost("2026-12-05T01:55:00-05:00", "2026-12-05T01:55:00-05:00"),
		makePost("2026-12-05T00:00:00-06:00", "2026-12-05T00:00:00-06:00"),
		makePost("2026-12-05T00:00:00-06:00", "2026-12-05"),
	}
	if !dailyMixedOffsets(posts) {
		t.Fatal("day with -06:00 and -05:00 posts must report mixed offsets")
	}
	groups := groupDailyHours(posts, dailyMixedOffsets(posts))
	wantLabels := []string{"01:00 -06:00", "01:00 -05:00", "00:00 -06:00", "Time not specified"}
	wantCounts := []int{2, 1, 1, 1}
	if len(groups) != len(wantLabels) {
		t.Fatalf("got %d groups; want %d", len(groups), len(wantLabels))
	}
	for i, group := range groups {
		if group.Label != wantLabels[i] || group.Count != wantCounts[i] || len(group.Posts) != wantCounts[i] {
			t.Errorf("group %d: label=%q count=%d rows=%d", i, group.Label, group.Count, len(group.Posts))
		}
	}
	if got := groupDailyHours(posts[:2], dailyMixedOffsets(posts[:2])); len(got) != 1 || got[0].Label != "01:00" || got[0].Count != 2 {
		t.Fatalf("single-offset day: %+v", got)
	}
	if got := groupDailyHours(nil, false); len(got) != 0 {
		t.Fatalf("empty page: %+v", got)
	}
}

func TestDailyHourLabelsConsistentAcrossPages(t *testing.T) {
	cst := time.FixedZone("", -6*3600)
	posts := make([]*models.Post, 0, dailyActivityPageSize+1)
	for i := range dailyActivityPageSize {
		stamp := time.Date(2026, 12, 5, 10, 0, i, 0, cst)
		posts = append(posts, &models.Post{Date: &stamp, RawFrontmatter: "date: " + stamp.Format(time.RFC3339)})
	}
	est := time.Date(2026, 12, 5, 8, 0, 0, 0, time.FixedZone("", -5*3600))
	posts = append(posts, &models.Post{Date: &est, RawFrontmatter: "date: " + est.Format(time.RFC3339)})
	day := groupDailyActivity(posts)[0]
	if len(day.Pages) != 2 || !day.MixedOffsets {
		t.Fatalf("want two pages of a mixed-offset day: pages=%d mixed=%v", len(day.Pages), day.MixedOffsets)
	}
	first := groupDailyHours(day.Pages[0], day.MixedOffsets)
	second := groupDailyHours(day.Pages[1], day.MixedOffsets)
	if first[0].Label != "10:00 -06:00" || second[0].Label != "08:00 -05:00" {
		t.Fatalf("labels differ in style across pages: %q, %q", first[0].Label, second[0].Label)
	}
}
