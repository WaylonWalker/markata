package plugins

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/WaylonWalker/markata/pkg/models"
)

const dailyRoutesFile = ".markata-daily-routes.json"

// reconcileDailyRoutes remembers generated routes across feed removal and
// renaming. Only files still matching their per-route ownership manifest
// are eligible for deletion.
func (p *PublishFeedsPlugin) reconcileDailyRoutes(output string, feeds []models.FeedConfig) error {
	current := make(map[string]bool)
	for i := range feeds {
		if dailyViewEnabled(&feeds[i]) {
			route := strings.Trim(dailyBaseURL(&feeds[i]), "/")
			current[route] = true
		}
	}
	ledger := filepath.Join(output, dailyRoutesFile)
	previous := make(map[string]bool)
	raw, err := os.ReadFile(ledger)
	if err == nil {
		if err := json.Unmarshal(raw, &previous); err != nil {
			return fmt.Errorf("invalid daily route ledger: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for route := range previous {
		if current[route] {
			continue
		}
		relative := filepath.FromSlash(route)
		if !filepath.IsLocal(relative) || filepath.Base(relative) != dailyActivityDir {
			return fmt.Errorf("invalid daily route %q", route)
		}
		if err := cleanupDailyActivity(filepath.Join(output, relative)); err != nil {
			return err
		}
	}
	if len(previous) == 0 && len(current) == 0 {
		return nil
	}
	data, err := json.Marshal(current)
	if err != nil {
		return err
	}
	return p.safeWriteFile(ledger, data)
}
