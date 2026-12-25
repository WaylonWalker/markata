package plugins

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

// combinedStandalonePage builds one page from several renders the way a host
// such as Camp does: bundled assets once by id, and every render's generated
// initialization scripts in order.
func combinedStandalonePage(t *testing.T, source string, prefixes []string) string {
	t.Helper()
	options := StandaloneOptions{InlineAssets: true, MermaidMode: mermaidModeGo}
	var head, body, scripts strings.Builder
	seen := map[string]bool{}
	for _, prefix := range prefixes {
		options.IDPrefix = prefix
		result, err := RenderStandalone(source, options)
		if err != nil {
			t.Fatal(err)
		}
		body.WriteString(`<article class="post-content">` + result.HTML + "</article>\n")
		for _, asset := range result.Assets {
			generated := strings.HasPrefix(asset.ID, "generated")
			if !generated && seen[asset.ID] {
				continue
			}
			seen[asset.ID] = true
			if asset.Placement == "head" {
				head.WriteString(asset.tag(options) + "\n")
			} else {
				scripts.WriteString(asset.tag(options) + "\n")
			}
		}
	}
	return "<!doctype html><html><head><meta charset=\"utf-8\">" + head.String() +
		"</head><body>" + body.String() + scripts.String() + "</body></html>"
}

// TestRenderStandalone_IDPrefixScriptsRunTogether_Browser runs the generated
// Chart.js and md-tabs scripts of two renders on one page. Unprefixed, the
// second note's chart init finds the first note's canvas and fails; with
// prefixes every chart initializes and each tab group controls its own panels.
func TestRenderStandalone_IDPrefixScriptsRunTogether_Browser(t *testing.T) {
	browserPath := ""
	for _, candidate := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable"} {
		if path, err := exec.LookPath(candidate); err == nil {
			browserPath = path
			break
		}
	}
	if browserPath == "" {
		t.Skip("Chromium is unavailable")
	}
	source := readIDPrefixFixture(t, idPrefixFixture)
	pages := map[string]string{
		"/prefixed":   combinedStandalonePage(t, source, []string{"note-1-", "note-2-"}),
		"/unprefixed": combinedStandalonePage(t, source, []string{"", ""}),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		if _, err := fmt.Fprint(w, page); err != nil {
			t.Errorf("write page: %v", err)
		}
	}))
	defer server.Close()

	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(browserPath),
		chromedp.NoFirstRun,
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
	)...)
	defer cancelAllocator()
	browser, cancelBrowser := chromedp.NewContext(allocator)
	defer cancelBrowser()
	browser, cancelTimeout := context.WithTimeout(browser, 90*time.Second)
	defer cancelTimeout()

	type pageState struct {
		Canvases       int  `json:"canvases"`
		Charts         int  `json:"charts"`
		VisibleCharts  int  `json:"visibleCharts"`
		ClosedTables   int  `json:"closedTables"`
		TabGroups      int  `json:"tabGroups"`
		ReadyTabGroups int  `json:"readyTabGroups"`
		LabelsResolve  bool `json:"labelsResolve"`
		Isolated       bool `json:"isolated"`
	}
	const inspect = `(() => {
		const canvases = [...document.querySelectorAll('canvas')];
		const groups = [...document.querySelectorAll('[data-md-tabs]')];
		const panels = [...document.querySelectorAll('.md-tab[role="tabpanel"]')];
		const state = {
			canvases: canvases.length,
			charts: canvases.filter(c => window.Chart && Chart.getChart(c)).length,
			visibleCharts: canvases.filter(c => !c.hidden && window.Chart && Chart.getChart(c)).length,
			closedTables: document.querySelectorAll('[id$="-data"] details.chartjs-data:not([open])').length,
			tabGroups: groups.length,
			readyTabGroups: groups.filter(g => g.dataset.mdTabsReady === 'true').length,
			labelsResolve: panels.every(p => {
				const tab = document.getElementById(p.getAttribute('aria-labelledby'));
				return tab && tab.getAttribute('aria-controls') === p.id && tab.closest('[data-md-tabs]') === p.closest('[data-md-tabs]');
			}),
			isolated: false,
		};
		// Activating the second note's second tab must not touch the first note.
		const [first, second] = document.querySelectorAll('article');
		second.querySelector('[role="tab"]:nth-child(2)').click();
		const firstPanels = first.querySelectorAll('[data-md-tabs] .md-tab');
		const secondPanels = second.querySelectorAll('[data-md-tabs] .md-tab');
		state.isolated = !firstPanels[0].hidden && firstPanels[1].hidden && secondPanels[0].hidden && !secondPanels[1].hidden;
		return state;
	})()`

	read := func(path string) pageState {
		t.Helper()
		var got pageState
		if err := chromedp.Do(browser,
			chromedp.Navigate(server.URL+path),
			chromedp.Poll[chromedp.Void](`document.readyState === 'complete' && typeof Chart === 'function'`),
			evaluateInto(inspect, &got),
		); err != nil {
			t.Fatal(err)
		}
		return got
	}

	prefixed := read("/prefixed")
	if prefixed.Canvases != 4 || prefixed.Charts != 4 || prefixed.VisibleCharts != 4 {
		t.Errorf("every chart on the prefixed page must initialize: %+v", prefixed)
	}
	// Standalone chart_table "auto" collapses every chart's data table once
	// the chart draws, so each init script must close its own table, not its
	// twin's: a collision would leave one table open and close another twice.
	if prefixed.ClosedTables != 4 {
		t.Errorf("each titled chart's init script must close its own data table: %+v", prefixed)
	}
	if prefixed.TabGroups != 4 || prefixed.ReadyTabGroups != 4 || !prefixed.LabelsResolve || !prefixed.Isolated {
		t.Errorf("each tab group must enhance and control only its own panels: %+v", prefixed)
	}

	unprefixed := read("/unprefixed")
	if unprefixed.Charts == unprefixed.Canvases {
		t.Errorf("control: unprefixed renders should collide on chart ids, got %+v", unprefixed)
	}
}

func evaluateInto[T any](expression string, result *T) chromedp.Action[chromedp.Void] {
	evaluate := chromedp.Evaluate[T](expression, chromedp.EvalAwaitPromise)
	return chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		value, err := evaluate(ctx, target)
		if err != nil {
			return err
		}
		*result = value
		return nil
	})
}
