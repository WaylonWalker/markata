package themes_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/themes"

	"github.com/chromedp/chromedp"
)

// TestSidebarTablesStayInColumn_Browser guards wide-screen docs pages. The
// viewport-centered table breakout must not slide under a layout sidebar, and
// a table that cannot fit must scroll inside the column instead of the page.
// Without a sidebar, tables keep the wider breakout.
func TestSidebarTablesStayInColumn_Browser(t *testing.T) {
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

	tables := `<table><thead><tr><th>Step</th><th>Guide</th><th>Description</th></tr></thead>
<tbody><tr><td>1</td><td>Getting Started</td><td>Installation and a first site with every default explained along the way</td></tr></tbody></table>
<table><thead><tr><th>Plugin</th><th>Resources</th></tr></thead>
<tbody><tr><td><code>` + strings.Repeat("unbreakable_plugin_identifier_", 8) + `</code></td><td>read</td></tr></tbody></table>`
	page := func(sidebar bool) string {
		aside := ""
		if sidebar {
			aside = `<aside class="layout-sidebar layout-sidebar--left"><nav>Guides</nav></aside>`
		}
		return `<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="stylesheet" href="/css/main.css">
<link rel="stylesheet" href="/css/layouts.css">
</head><body class="layout layout--docs"><div class="layout-container">` + aside +
			`<main class="layout-content"><article class="post"><div class="post-content"><p>Intro.</p>` + tables +
			`</div></article></main></div></body></html>`
	}

	// Serve the embedded theme CSS rather than a test-only copy of the rule.
	stylesheets := map[string][]byte{}
	for _, name := range []string{"css/main.css", "css/layouts.css"} {
		css, err := themes.ReadStatic(name)
		if err != nil {
			t.Fatal(err)
		}
		stylesheets["/"+name] = css
	}

	var fixture string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if css, ok := stylesheets[r.URL.Path]; ok {
			w.Header().Set("Content-Type", "text/css")
			if _, writeErr := w.Write(css); writeErr != nil {
				t.Errorf("write CSS fixture: %v", writeErr)
			}
			return
		}
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		if _, writeErr := fmt.Fprint(w, fixture); writeErr != nil {
			t.Errorf("write HTML fixture: %v", writeErr)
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

	type tableGeometry struct {
		Left        float64 `json:"left"`
		Right       float64 `json:"right"`
		Scrolls     bool    `json:"scrolls"`
		StepWidth   float64 `json:"stepWidth"`
		StepText    float64 `json:"stepText"`
		ColumnLeft  float64 `json:"columnLeft"`
		ColumnRight float64 `json:"columnRight"`
		SidebarEnd  float64 `json:"sidebarEnd"`
		PageScrolls bool    `json:"pageScrolls"`
	}
	const inspect = `(() => {
		const column = document.querySelector(".post-content").getBoundingClientRect();
		const sidebar = document.querySelector(".layout-sidebar");
		const range = document.createRange();
		const step = document.querySelector("th");
		range.selectNodeContents(step);
		return [...document.querySelectorAll(".post-content > table")].map(table => {
			const box = table.getBoundingClientRect();
			return {left: box.left, right: box.right, scrolls: table.scrollWidth > table.clientWidth + 1,
				stepWidth: step.clientWidth, stepText: range.getBoundingClientRect().width,
				columnLeft: column.left, columnRight: column.right,
				sidebarEnd: sidebar ? sidebar.getBoundingClientRect().right : 0,
				pageScrolls: document.documentElement.scrollWidth > document.documentElement.clientWidth};
		});
	})()`

	for _, tc := range []struct {
		name    string
		width   int64
		sidebar bool
	}{
		{"docs sidebar at 1400px", 1400, true},
		{"docs sidebar at 1100px", 1100, true},
		{"no sidebar keeps breakout", 1400, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture = page(tc.sidebar)
			var got []tableGeometry
			if err := chromedp.Do(browser,
				setDeviceMetricsOverride(tc.width, 900, 1, false),
				chromedp.Navigate(server.URL),
				pollVoid(`document.querySelectorAll(".post-content > table").length === 2 && [...document.styleSheets].length === 2`),
				evaluateInto(inspect, &got),
			); err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 {
				t.Fatalf("want 2 tables, got %d", len(got))
			}
			if !tc.sidebar {
				if got[0].Left >= got[0].ColumnLeft || got[0].Right <= got[0].ColumnRight {
					t.Fatalf("without a sidebar the table should break out of the column: %+v", got[0])
				}
				return
			}
			for i, table := range got {
				if table.Left < table.SidebarEnd-1 {
					t.Errorf("table %d slides under the sidebar: %+v", i, table)
				}
				if table.Left < table.ColumnLeft-1 || table.Right > table.ColumnRight+1 {
					t.Errorf("table %d leaves the content column: %+v", i, table)
				}
				if table.PageScrolls {
					t.Errorf("table %d makes the page scroll sideways: %+v", i, table)
				}
			}
			if got[0].Scrolls || got[0].StepWidth+1 < got[0].StepText {
				t.Errorf("a table that fits must not scroll or split header words: %+v", got[0])
			}
			if !got[1].Scrolls {
				t.Errorf("a table that cannot fit must scroll inside the column: %+v", got[1])
			}
		})
	}
}
