package plugins

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
	"github.com/WaylonWalker/markata/pkg/templates"
)

const (
	dailyActivityDir    = "daily"
	dailyActivityMarker = ".markata-daily"
	dailyIndexFile      = "index.html"
)

func dailyViewEnabled(fc *models.FeedConfig) bool {
	return fc != nil && fc.Formats.HTML && fc.HasView(models.FeedViewDaily)
}

// A manifest records content hashes for files owned by the daily publisher.
// Stale output may have been replaced by another publisher. Never delete a
// file whose contents no longer match the manifest.
type dailyOutputManifest map[string]string

func dailyOutputHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readDailyManifest(dir string) (dailyOutputManifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, dailyActivityMarker))
	if os.IsNotExist(err) {
		return make(dailyOutputManifest), nil
	}
	if err != nil {
		return nil, err
	}
	var manifest dailyOutputManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("invalid daily output manifest: %w", err)
	}
	for name := range manifest {
		if !filepath.IsLocal(name) || filepath.Base(name) != dailyIndexFile {
			return nil, fmt.Errorf("invalid daily output path %q", name)
		}
	}
	return manifest, nil
}

func pruneDailyActivity(dir string, previous, current dailyOutputManifest) error {
	for name, hash := range previous {
		if _, keep := current[name]; keep {
			continue
		}
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if dailyOutputHash(data) != hash {
			continue
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return nil
}

func cleanupDailyActivity(dir string) error {
	previous, err := readDailyManifest(dir)
	if err != nil {
		return err
	}
	if err := pruneDailyActivity(dir, previous, nil); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, dailyActivityMarker)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// dailyActivityOutputsExist detects a missing day or later page on warm builds.
func dailyActivityOutputsExist(dir string) bool {
	manifest, err := readDailyManifest(dir)
	if err != nil || len(manifest) == 0 {
		return false
	}
	for name := range manifest {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	return true
}

// validateDailyRoutes rejects collisions before any feed writes occur.
func validateDailyRoutes(feeds []models.FeedConfig, posts []*models.Post) error {
	reserved := shortsReservedRoutes(feeds, posts)
	for i := range feeds {
		fc := &feeds[i]
		if !dailyViewEnabled(fc) {
			continue
		}
		route := dailyBaseURL(fc)
		for other := range reserved {
			if strings.HasPrefix(other, route) {
				return fmt.Errorf("daily view route %q conflicts with %q", route, other)
			}
		}
		for j := range feeds {
			other := &feeds[j]
			if other.HasView(models.FeedViewShorts) && strings.HasPrefix(other.ShortsURL(), route) {
				return fmt.Errorf("daily view route %q conflicts with Shorts route %q", route, other.ShortsURL())
			}
			if i != j && dailyViewEnabled(other) && strings.HasPrefix(dailyBaseURL(other), route) {
				return fmt.Errorf("daily view route %q overlaps %q", route, dailyBaseURL(other))
			}
		}
	}
	return nil
}

func dailyBaseURL(fc *models.FeedConfig) string {
	if fc.Slug == "" {
		return "/daily/"
	}
	return "/" + fc.Slug + "/daily/"
}

func dailyPagePath(day string, page int) string {
	if page <= 1 {
		return day + "/"
	}
	return day + "/page/" + strconv.Itoa(page) + "/"
}

type dailyDayLink struct {
	Date  string
	Count int
	URL   string
}

func dailyActivityLinks(days []dailyActivityDay, base string) []dailyDayLink {
	links := make([]dailyDayLink, 0, len(days))
	for _, day := range days {
		links = append(links, dailyDayLink{Date: day.Date, Count: day.Count, URL: base + dailyPagePath(day.Date, 1)})
	}
	return links
}

func (p *PublishFeedsPlugin) dailyActivityEngine(config *lifecycle.Config) (*templates.Engine, error) {
	templateDir := PluginNameTemplates
	if value, ok := config.Extra["templates_dir"].(string); ok && value != "" {
		templateDir = value
	}
	themeName := ThemeDefault
	switch theme := config.Extra["theme"].(type) {
	case models.ThemeConfig:
		if theme.Name != "" {
			themeName = theme.Name
		}
	case map[string]interface{}:
		if name, ok := theme["name"].(string); ok && name != "" {
			themeName = name
		}
	case string:
		if theme != "" {
			themeName = theme
		}
	}
	return p.getOrCreateEngine(templateDir, themeName)
}

func (p *PublishFeedsPlugin) publishDailyActivity(fc *models.FeedConfig, config *lifecycle.Config, modelsConfig *models.Config, feedDir string) error {
	engine, err := p.dailyActivityEngine(config)
	if err != nil {
		return err
	}
	dir := filepath.Join(feedDir, dailyActivityDir)
	if _, err := os.Stat(filepath.Join(dir, dailyIndexFile)); err == nil {
		if _, err := os.Stat(filepath.Join(dir, dailyActivityMarker)); err != nil {
			return fmt.Errorf("daily view route %q is already occupied", dir)
		}
	}
	previous, err := readDailyManifest(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	manifest := make(dailyOutputManifest)
	days := groupDailyActivity(fc.Posts)
	base := dailyBaseURL(fc)
	links := dailyActivityLinks(days, base)
	if len(days) == 0 {
		if err := p.writeDailyActivityPage(engine, fc, modelsConfig, dir, "", nil, links, 0, 0, "", "", dir, previous, manifest); err != nil {
			return err
		}
		return p.finishDailyActivity(dir, previous, manifest)
	}
	for i, day := range days {
		var newer, older string
		if i > 0 {
			newer = links[i-1].URL
		}
		if i+1 < len(links) {
			older = links[i+1].URL
		}
		for j, posts := range day.Pages {
			pageDir := filepath.Join(dir, dailyPagePath(day.Date, j+1))
			if err := p.writeDailyActivityPage(engine, fc, modelsConfig, pageDir, day.Date, posts, links, j+1, len(day.Pages), newer, older, dir, previous, manifest); err != nil {
				return err
			}
		}
	}
	latest := days[0]
	var older string
	if len(links) > 1 {
		older = links[1].URL
	}
	if err := p.writeDailyActivityPage(engine, fc, modelsConfig, dir, latest.Date, latest.Pages[0], links, 1, len(latest.Pages), "", older, dir, previous, manifest); err != nil {
		return err
	}
	return p.finishDailyActivity(dir, previous, manifest)
}

func (p *PublishFeedsPlugin) writeDailyActivityPage(engine *templates.Engine, fc *models.FeedConfig, config *models.Config, dir, date string, posts []*models.Post, links []dailyDayLink, number, total int, newer, older, root string, previous, manifest dailyOutputManifest) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	shell := *fc
	shell.Posts = nil
	shell.Pages = nil
	page := &models.FeedPage{Number: number, TotalPages: total, Posts: posts}
	base := dailyBaseURL(fc)
	if number > 1 {
		page.HasPrev = true
		page.PrevURL = base + dailyPagePath(date, number-1)
	}
	if number < total {
		page.HasNext = true
		page.NextURL = base + dailyPagePath(date, number+1)
	}
	ctx := templates.NewFeedContext(&shell, page, config)
	ctx.Set("feed_robots", fc.Robots)
	ctx.Set("needs_cards_css", true)
	ctx.Set("daily_date", date)
	ctx.Set("daily_hour_groups", groupDailyHours(posts))
	ctx.Set("daily_links", links)
	ctx.Set("daily_newer", newer)
	ctx.Set("daily_older", older)
	ctx.Set("daily_base", base)
	for _, link := range links {
		if link.Date == date {
			ctx.Set("daily_count", link.Count)
			break
		}
	}
	rendered, err := engine.Render("daily-feed.html", ctx)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, dailyIndexFile)
	name, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	data := []byte(rendered)
	if existing, err := os.ReadFile(path); err == nil {
		if previous[name] != dailyOutputHash(existing) {
			return fmt.Errorf("daily output %q is already occupied", path)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := p.safeWriteFile(path, data); err != nil {
		return err
	}
	manifest[name] = dailyOutputHash(data)
	return nil
}

func (p *PublishFeedsPlugin) finishDailyActivity(dir string, previous, manifest dailyOutputManifest) error {
	if err := pruneDailyActivity(dir, previous, manifest); err != nil {
		return err
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	return p.safeWriteFile(filepath.Join(dir, dailyActivityMarker), data)
}
