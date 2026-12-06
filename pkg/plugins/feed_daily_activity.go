package plugins

import (
	"sort"

	"github.com/WaylonWalker/markata/pkg/models"
)

const dailyActivityPageSize = 100

// dailyActivityDay holds an entire publishing day's count and bounded pages.
// Only pass the already visibility-filtered posts for the target feed.
type dailyActivityDay struct {
	Date  string
	Count int
	Pages [][]*models.Post
}

// groupDailyActivity groups by the publication's civil date, matching the
// calendar's date key. Stable ordering preserves feed order for equal times.
func groupDailyActivity(posts []*models.Post) []dailyActivityDay {
	byDate := make(map[string][]*models.Post)
	for _, post := range posts {
		if post == nil || post.Date == nil {
			continue
		}
		key := post.Date.Format("2006-01-02")
		byDate[key] = append(byDate[key], post)
	}
	dates := make([]string, 0, len(byDate))
	for key := range byDate {
		dates = append(dates, key)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))
	days := make([]dailyActivityDay, 0, len(dates))
	for _, key := range dates {
		items := byDate[key]
		sort.SliceStable(items, func(i, j int) bool {
			return items[i].Date.After(*items[j].Date)
		})
		day := dailyActivityDay{Date: key, Count: len(items)}
		for start := 0; start < len(items); start += dailyActivityPageSize {
			end := min(start+dailyActivityPageSize, len(items))
			day.Pages = append(day.Pages, items[start:end])
		}
		days = append(days, day)
	}
	return days
}
