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
