package plugins

import (
	"sort"

	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/templates"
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

// dailyHourGroup contains consecutive rows on a single daily page. Keeping
// runs rather than sorting by clock hour preserves chronological instant order
// even when authored offsets differ (including repeated DST hours).
type dailyHourGroup struct {
	Label string
	Count int
	Posts []map[string]interface{}
}

func groupDailyHours(posts []*models.Post) []dailyHourGroup {
	rows := templates.PostsToMaps(posts)
	offsets := make(map[int]struct{})
	for i, post := range posts {
		precision, ok := rows[i]["feed_time_precision"].(string)
		if post == nil || post.Date == nil || !ok || precision == "" {
			continue
		}
		_, offset := post.Date.Zone()
		offsets[offset] = struct{}{}
	}
	var groups []dailyHourGroup
	previousKey := ""
	for i, post := range posts {
		if post == nil || post.Date == nil {
			continue
		}
		key, label := "unknown", "Time not specified"
		if precision, ok := rows[i]["feed_time_precision"].(string); ok && precision != "" {
			key = post.Date.Format("15:00 -07:00")
			label = post.Date.Format("15:00")
			if len(offsets) > 1 {
				label = key
			}
		}
		if len(groups) == 0 || key != previousKey {
			groups = append(groups, dailyHourGroup{Label: label})
			previousKey = key
		}
		group := &groups[len(groups)-1]
		group.Posts = append(group.Posts, rows[i])
		group.Count++
	}
	return groups
}
