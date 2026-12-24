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

	"github.com/WaylonWalker/markata/pkg/templates"
	"github.com/WaylonWalker/markata/pkg/themes"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

// visitorUXHarness serves embedded theme assets plus named HTML fixtures to
// one shared Chromium, for the first-paint, keyboard and color-mode checks
// from the visitor UX audit.
type visitorUXHarness struct {
	t        *testing.T
	server   *httptest.Server
	browser  context.Context
	fixtures map[string]string
}

func newVisitorUXHarness(t *testing.T) *visitorUXHarness {
	t.Helper()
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
	h := &visitorUXHarness{t: t, fixtures: map[string]string{}}
	h.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/css/") || strings.HasPrefix(r.URL.Path, "/js/") {
			// ?delay=N simulates a stylesheet that arrives after first paint.
			if delay := r.URL.Query().Get("delay"); delay != "" {
				if d, err := time.ParseDuration(delay + "ms"); err == nil {
					time.Sleep(d)
				}
			}
			source, err := themes.ReadStatic(strings.TrimPrefix(r.URL.Path, "/"))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			if strings.HasSuffix(r.URL.Path, ".css") {
				w.Header().Set("Content-Type", "text/css")
			} else {
				w.Header().Set("Content-Type", "text/javascript")
			}
			// Embedded theme assets, not request data.
			if _, err := w.Write(source); err != nil { //nolint:gosec // G705: serves embedded theme files only
				t.Errorf("write asset: %v", err)
			}
			return
		}
		page, ok := h.fixtures[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		if _, err := fmt.Fprint(w, page); err != nil {
			t.Errorf("write fixture: %v", err)
		}
	}))
	t.Cleanup(h.server.Close)

	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(browserPath),
		chromedp.NoFirstRun,
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
	)...)
	t.Cleanup(cancelAllocator)
	browser, cancelBrowser := chromedp.NewContext(allocator)
	t.Cleanup(cancelBrowser)
	browser, cancelTimeout := context.WithTimeout(browser, 120*time.Second)
	t.Cleanup(cancelTimeout)
	h.browser = browser
	return h
}

func (h *visitorUXHarness) url(path string) string { return h.server.URL + path }

// bootstrap renders the real theme bootstrap partial for a dark-fallback site
// whose configured palettes are p-light and p-dark.
func (h *visitorUXHarness) bootstrap() string {
	h.t.Helper()
	return h.bootstrapWith("p-light", "p-dark")
}

// bootstrapWith renders the bootstrap for the given effective palettes.
func (h *visitorUXHarness) bootstrapWith(light, dark string) string {
	h.t.Helper()
	engine, err := templates.NewEngine("")
	if err != nil {
		h.t.Fatal(err)
	}
	html, err := engine.RenderToString("partials/theme-bootstrap.html", map[string]interface{}{
		"config": map[string]interface{}{
			"theme": map[string]interface{}{"fallback_mode": "dark"},
			"Extra": map[string]interface{}{"palette_light_effective": light, "palette_dark_effective": dark},
		},
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return html
}

func emulateMedia(media string, features ...*emulation.MediaFeature) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		_, err := cdp.Call(ctx, target, emulation.SetEmulatedMedia, emulation.SetEmulatedMediaParams{Media: media, Features: features})
		return err
	})
}

func colorScheme(value string) *emulation.MediaFeature {
	return &emulation.MediaFeature{Name: "prefers-color-scheme", Value: value}
}

func disableScripts(disabled bool) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, target *chromedp.Target) error {
		_, err := cdp.Call(ctx, target, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: disabled})
		return err
	})
}

func sleepFor(d time.Duration) chromedp.Action[chromedp.Void] {
	return chromedp.Func(func(ctx context.Context, _ *chromedp.Target) error {
		select {
		case <-time.After(d):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
}

// layoutShiftObserver records CLS from the first frame (buffered).
const layoutShiftObserver = `<script>window.__cls = 0; new PerformanceObserver(list => { for (const e of list.getEntries()) if (!e.hadRecentInput) window.__cls += e.value; }).observe({ type: "layout-shift", buffered: true });</script>`

// TestThemeBootstrap_HonoursSystemColorScheme_Browser checks the mode order:
// stored choice, then prefers-color-scheme, then theme.fallback_mode. The
// bootstrap used to jump straight to the dark fallback, so light-mode
// visitors got a dark site (spec/spec/THEMES.md). The mode is checked by an
// inline script right after the bootstrap, before any stylesheet or body
// paints, so there is no flash of the other mode.
func TestThemeBootstrap_HonoursSystemColorScheme_Browser(t *testing.T) {
	h := newVisitorUXHarness(t)
	probe := `<script>window.__first = { theme: document.documentElement.dataset.theme, palette: document.documentElement.dataset.palette, js: document.documentElement.classList.contains("js") };</script></head><body><p>Page</p></body></html>`
	h.fixtures["/mode"] = `<!doctype html><html data-palette="p-dark"><head>` + h.bootstrap() + probe
	// A dark-only site: one palette serves both modes, so a light system
	// must not flip data-theme against the palette.
	h.fixtures["/single"] = `<!doctype html><html data-palette="solo-dark"><head>` + h.bootstrapWith("solo-dark", "solo-dark") + probe

	type first struct {
		Theme   string `json:"theme"`
		Palette string `json:"palette"`
		JS      bool   `json:"js"`
	}
	for _, tc := range []struct {
		name, path, system, stored, wantTheme, wantPalette string
	}{
		{"light system, no choice", "/mode", "light", "", "light", "p-light"},
		{"dark system, no choice", "/mode", "dark", "", "dark", "p-dark"},
		{"stored choice beats system", "/mode", "light", "dark", "dark", "p-dark"},
		{"stored light beats dark system", "/mode", "dark", "light", "light", "p-light"},
		{"single palette ignores light system", "/single", "light", "", "dark", "solo-dark"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := `localStorage.clear()`
			if tc.stored != "" {
				store = `localStorage.clear(); localStorage.setItem("color-mode", "` + tc.stored + `")`
			}
			var got first
			if err := chromedp.Do(h.browser,
				emulateMedia("", colorScheme(tc.system)),
				chromedp.Navigate(h.url(tc.path)),
				evaluateVoid(store),
				chromedp.Reload(),
				evaluateInto(`window.__first`, &got),
			); err != nil {
				t.Fatal(err)
			}
			if got.Theme != tc.wantTheme || got.Palette != tc.wantPalette {
				t.Fatalf("first-paint mode = %+v, want theme %s palette %s", got, tc.wantTheme, tc.wantPalette)
			}
			if !got.JS {
				t.Fatal("bootstrap must add html.js before first paint")
			}
		})
	}
}

// TestFeedViewSwitch_NoLayoutShift_Browser covers the feed header. The
// Posts/Calendar switch used to stay hidden until calendar-feed.js ran and
// took its size from calendar-feed.css, which loads after first paint; both
// pushed the feed down (CLS 0.03 to 0.17). Now feeds.css reserves its final
// box at first paint and no-JS visitors never see the dead switch.
func TestFeedViewSwitch_NoLayoutShift_Browser(t *testing.T) {
	h := newVisitorUXHarness(t)
	h.fixtures["/feed"] = `<!doctype html><html><head><meta name="viewport" content="width=device-width,initial-scale=1">` +
		h.bootstrap() + layoutShiftObserver + `
<link rel="stylesheet" href="/css/main.css">
<link rel="stylesheet" href="/css/feeds.css">
<link rel="stylesheet" href="/css/calendar-feed.css?delay=400" media="print" onload="this.media='all'">
</head><body><main><div class="feed calendar-feed h-feed">
<header class="feed-header"><div class="feed-header-top"><div class="feed-header-copy">
<h1 class="p-name">Docs</h1>
<div class="feed-stats"><span><strong>12</strong> posts</span><span>latest post 2026-12-20</span></div>
<nav class="calendar-view-switch" data-calendar-switch hidden aria-label="Feed views">
<button type="button" data-calendar-mode="list" aria-pressed="true">Posts</button>
<button type="button" data-calendar-mode="calendar" aria-pressed="false">Calendar</button>
</nav></div></div></header>
<div class="posts" id="posts"><p>First post</p><p>Second post</p></div>
</div></main>
<script>setTimeout(() => { document.querySelector("[data-calendar-switch]").hidden = false; }, 700);</script>
</body></html>`

	type state struct {
		CLS     float64 `json:"cls"`
		Display string  `json:"display"`
		Visible string  `json:"visibility"`
	}
	const inspect = `(() => { const s = getComputedStyle(document.querySelector("[data-calendar-switch]")); return { cls: window.__cls || 0, display: s.display, visibility: s.visibility }; })()`
	var withJS state
	if err := chromedp.Do(h.browser,
		emulateMedia(""),
		disableScripts(false),
		setDeviceMetricsOverride(390, 844, 2, true),
		chromedp.Navigate(h.url("/feed")),
		sleepFor(1500*time.Millisecond),
		evaluateInto(inspect, &withJS),
	); err != nil {
		t.Fatal(err)
	}
	if withJS.CLS > 0.001 {
		t.Fatalf("feed header shifted: CLS %.4f, want 0", withJS.CLS)
	}
	if withJS.Display == "none" || withJS.Visible != "visible" {
		t.Fatalf("switch must be shown once enhanced: %+v", withJS)
	}

	var noJS state
	if err := chromedp.Do(h.browser,
		disableScripts(true),
		chromedp.Navigate(h.url("/feed")),
		sleepFor(600*time.Millisecond),
		evaluateInto(inspect, &noJS),
		disableScripts(false),
	); err != nil {
		t.Fatal(err)
	}
	if noJS.Display != "none" {
		t.Fatalf("without JavaScript the dead switch must not render: %+v", noJS)
	}
}

// TestFeedRelativeTime_KeepsWidth_Browser checks that turning an exact date
// into "3d ago" does not move the rest of the card meta line.
func TestFeedRelativeTime_KeepsWidth_Browser(t *testing.T) {
	h := newVisitorUXHarness(t)
	stamp := time.Now().Add(-75 * time.Hour).UTC().Format(time.RFC3339)
	h.fixtures["/time"] = `<!doctype html><html><head><link rel="stylesheet" href="/css/main.css"></head><body>
<p class="card-meta"><time class="dt-published" datetime="` + stamp + `" data-feed-time-precision="minute" title="` + stamp + `">December 21, 2026</time><span id="after"> · 5 min read</span></p>
<script>window.__before = document.getElementById("after").getBoundingClientRect().left;
const s = document.createElement("script"); s.src = "/js/feed-relative-time.js"; document.body.appendChild(s);</script>
</body></html>`

	type state struct {
		Before float64 `json:"before"`
		After  float64 `json:"after"`
		Label  string  `json:"label"`
		Sizer  string  `json:"sizer"`
	}
	var got state
	if err := chromedp.Do(h.browser,
		emulateMedia(""),
		chromedp.Navigate(h.url("/time")),
		pollVoid(`/ago$/.test(document.querySelector("time").lastElementChild?.textContent || "")`),
		evaluateInto(`({ before: window.__before, after: document.getElementById("after").getBoundingClientRect().left,
			label: document.querySelector("time").lastElementChild.textContent,
			sizer: document.querySelector("time > span[aria-hidden=true]")?.textContent || "" })`, &got),
	); err != nil {
		t.Fatal(err)
	}
	if got.Label != "3d ago" {
		t.Fatalf("label = %q, want 3d ago", got.Label)
	}
	if got.Sizer != "December 21, 2026" {
		t.Fatalf("exact date must stay as the hidden sizer, got %q", got.Sizer)
	}
	if diff := got.After - got.Before; diff > 0.5 || diff < -0.5 {
		t.Fatalf("meta text moved %.2fpx when the label changed", diff)
	}
}

// TestScrollRegions_FocusableOnlyWhenScrolling_Browser checks keyboard access
// to wide code blocks and tables. The configuration guide had 118 scrolling
// blocks at 390px that no keyboard user could scroll (axe
// scrollable-region-focusable).
func TestScrollRegions_FocusableOnlyWhenScrolling_Browser(t *testing.T) {
	h := newVisitorUXHarness(t)
	long := strings.Repeat("option = value ", 40)
	h.fixtures["/scroll"] = `<!doctype html><html><head><link rel="stylesheet" href="/css/main.css">
<style>.post-content { width: 320px; } pre, table { display: block; overflow-x: auto; white-space: pre; }</style></head><body>
<div class="post-content">
<div class="code-block" data-lang="toml" data-title="Config"><pre id="wide"><code>` + long + `</code></pre></div>
<pre id="narrow"><code>ok</code></pre>
<table id="table"><thead><tr><th>Option</th><th>` + long + `</th></tr></thead><tbody><tr><td>a</td><td>b</td></tr></tbody></table>
<table id="linked"><tbody><tr><td><a href="/x/">` + long + `</a></td></tr></tbody></table>
</div>
<script src="/js/scroll-regions.js" defer></script>
</body></html>`

	type attrs struct {
		Tab   *string `json:"tab"`
		Role  *string `json:"role"`
		Label *string `json:"label"`
	}
	type state struct {
		Wide, Narrow, Table, Linked attrs
	}
	const inspect = `(() => { const a = id => { const el = document.getElementById(id); return { tab: el.getAttribute("tabindex"), role: el.getAttribute("role"), label: el.getAttribute("aria-label") }; };
		return { Wide: a("wide"), Narrow: a("narrow"), Table: a("table"), Linked: a("linked") }; })()`
	var got state
	if err := chromedp.Do(h.browser,
		emulateMedia(""),
		chromedp.Navigate(h.url("/scroll")),
		pollVoid(`document.getElementById("wide").hasAttribute("tabindex")`),
		evaluateInto(inspect, &got),
	); err != nil {
		t.Fatal(err)
	}
	str := func(p *string) string {
		if p == nil {
			return "<none>"
		}
		return *p
	}
	if str(got.Wide.Tab) != "0" || str(got.Wide.Role) != "region" || str(got.Wide.Label) != "Code block 1: Config (toml)" {
		t.Errorf("wide code block = tab %s role %s label %s", str(got.Wide.Tab), str(got.Wide.Role), str(got.Wide.Label))
	}
	if got.Narrow.Tab != nil {
		t.Error("a code block that fits must not add a tab stop")
	}
	if str(got.Table.Tab) != "0" || got.Table.Role != nil || str(got.Table.Label) != "Table: Option" {
		t.Errorf("wide table = tab %s role %s label %s; it keeps its table role", str(got.Table.Tab), str(got.Table.Role), str(got.Table.Label))
	}
	if got.Linked.Tab != nil {
		t.Error("a table with focusable content needs no extra tab stop")
	}

	var after state
	if err := chromedp.Do(h.browser,
		evaluateVoid(`document.querySelector(".post-content").style.width = "12000px"`),
		pollVoid(`!document.getElementById("wide").hasAttribute("tabindex")`),
		evaluateInto(inspect, &after),
	); err != nil {
		t.Fatal(err)
	}
	if after.Wide.Role != nil || after.Wide.Label != nil {
		t.Errorf("when the block stops scrolling the script must undo its own attributes: %+v", after.Wide)
	}

	// A view-transition swap replaces the article; the new page's blocks are
	// numbered from 1 again and enhanced.
	var swapped string
	if err := chromedp.Do(h.browser,
		evaluateVoid(`document.querySelector(".post-content").outerHTML = '<div class="post-content" style="width:320px"><pre id="swapped"><code>`+long+`</code></pre></div>'; window.dispatchEvent(new Event("view-transition-complete"))`),
		pollVoid(`document.getElementById("swapped")?.hasAttribute("tabindex")`),
		evaluateInto(`document.getElementById("swapped").getAttribute("aria-label")`, &swapped),
	); err != nil {
		t.Fatal(err)
	}
	if swapped != "Code block 1" {
		t.Errorf("swapped page block label = %q, want Code block 1", swapped)
	}
}

// TestJavaScriptOnlyControls_HiddenWithoutJS_Browser checks data-requires-js:
// copy, appearance and shortcut buttons were visible but dead without
// JavaScript (11 on a post page) and printed on paper.
func TestJavaScriptOnlyControls_HiddenWithoutJS_Browser(t *testing.T) {
	h := newVisitorUXHarness(t)
	h.fixtures["/controls"] = `<!doctype html><html><head>` + h.bootstrap() + `<link rel="stylesheet" href="/css/main.css"></head><body>
<button type="button" id="control" data-requires-js>Copy</button><p>Text</p></body></html>`
	display := func(scriptsOff bool, media string) string {
		t.Helper()
		var value string
		if err := chromedp.Do(h.browser,
			disableScripts(scriptsOff),
			emulateMedia(media),
			chromedp.Navigate(h.url("/controls")),
			evaluateInto(`getComputedStyle(document.getElementById("control")).display`, &value),
			disableScripts(false),
			emulateMedia(""),
		); err != nil {
			t.Fatal(err)
		}
		return value
	}
	if got := display(false, ""); got == "none" {
		t.Error("with JavaScript the control must render")
	}
	if got := display(true, ""); got != "none" {
		t.Errorf("without JavaScript display = %q, want none", got)
	}
	if got := display(false, "print"); got != "none" {
		t.Errorf("in print display = %q, want none", got)
	}
}

// TestRoads_ListSemantics_Browser checks that road points are links inside
// listitem wrappers. roads.js used to put role=listitem on the <a> itself,
// which ARIA does not allow (axe aria-allowed-role, 21 nodes).
func TestRoads_ListSemantics_Browser(t *testing.T) {
	h := newVisitorUXHarness(t)
	h.fixtures["/road"] = `<!doctype html><html><head><link rel="stylesheet" href="/css/roads.css"></head><body>
<div class="post-content" style="width:720px"><div class="road timeline"><ul>
<li><a href="/a/">Alpha</a> 2024</li><li><a href="/b/">Beta</a> 2025</li><li><a href="/c/">Gamma</a> 2026</li>
</ul></div></div><script src="/js/roads.js" defer></script></body></html>`
	type state struct {
		Points      int    `json:"points"`
		LinkRoles   int    `json:"linkRoles"`
		Items       int    `json:"items"`
		ListRole    string `json:"listRole"`
		RootRole    string `json:"rootRole"`
		Positioned  bool   `json:"positioned"`
		StopDisplay string `json:"stopDisplay"`
	}
	var got state
	if err := chromedp.Do(h.browser,
		emulateMedia(""),
		chromedp.Navigate(h.url("/road")),
		pollVoid(`document.querySelectorAll(".road-point").length === 3`),
		evaluateInto(`(() => { const inner = document.querySelector(".road-inner"); const p = document.querySelector(".road-point");
			return { points: document.querySelectorAll(".road-point").length,
				linkRoles: document.querySelectorAll("a.road-point[role]").length,
				items: inner.querySelectorAll(":scope > .road-stop[role=listitem] > a.road-point").length,
				listRole: inner.getAttribute("role") || "", rootRole: document.querySelector(".road").getAttribute("role") || "",
				positioned: p.offsetParent === inner, stopDisplay: getComputedStyle(p.parentElement).display }; })()`, &got),
	); err != nil {
		t.Fatal(err)
	}
	if got.LinkRoles != 0 || got.Items != 3 || got.ListRole != "list" || got.RootRole != "" {
		t.Fatalf("road list structure = %+v", got)
	}
	if !got.Positioned || got.StopDisplay != "contents" {
		t.Fatalf("points must still position against .road-inner: %+v", got)
	}
}

// TestThemeColor_StaticTagsWithoutStyleReads_Browser checks theme-color.js.
// With the default palette for the system scheme it leaves the static
// per-scheme tags alone; with a stored choice that differs it switches them
// to the painted background once idle.
func TestThemeColor_StaticTagsWithoutStyleReads_Browser(t *testing.T) {
	h := newVisitorUXHarness(t)
	h.fixtures["/color"] = `<!doctype html><html data-palette="p-dark"><head>
<meta name="theme-color" media="(prefers-color-scheme: light)" content="#fafafa">
<meta name="theme-color" media="(prefers-color-scheme: dark)" content="#0d1017">
<meta name="theme-color" content="#0d1017">` + h.bootstrap() + `
<style>[data-theme="dark"] body { background: #0d1017; } [data-theme="light"] body { background: #fafafa; }</style>
<script src="/js/theme-color.js" defer></script></head><body><p>Page</p></body></html>`
	read := func(stored string) []string {
		t.Helper()
		store := `localStorage.clear()`
		if stored != "" {
			store += `; localStorage.setItem("color-mode", "` + stored + `")`
		}
		var contents []string
		if err := chromedp.Do(h.browser,
			emulateMedia("", colorScheme("dark")),
			chromedp.Navigate(h.url("/color")),
			evaluateVoid(store),
			chromedp.Reload(),
			sleepFor(1200*time.Millisecond),
			evaluateInto(`[...document.querySelectorAll('meta[name="theme-color"]')].map(m => m.content)`, &contents),
		); err != nil {
			t.Fatal(err)
		}
		return contents
	}
	if got := strings.Join(read(""), ","); got != "#fafafa,#0d1017,#0d1017" {
		t.Errorf("default visitor: theme-color = %s, want the static tags untouched", got)
	}
	if got := strings.Join(read("light"), ","); got != "rgb(250, 250, 250),rgb(250, 250, 250),rgb(250, 250, 250)" {
		t.Errorf("stored light on a dark system: theme-color = %s, want the painted light background", got)
	}
}

// TestJavaScriptOnlyControls_SurviveViewTransition_Browser navigates in-site
// with view transitions on. view-transitions.js copies the new document's
// <html class> and kept only "dark", so html.js was lost and every
// [data-requires-js] control (theme picker, docs menu, sidebar toggles,
// copy and share buttons) vanished until a full reload.
func TestJavaScriptOnlyControls_SurviveViewTransition_Browser(t *testing.T) {
	h := newVisitorUXHarness(t)
	page := func(name, next string) string {
		return `<!doctype html><html lang="en"><head><meta charset="utf-8">` + h.bootstrap() + `
<link rel="stylesheet" href="/css/main.css">
<script>window.VIEW_TRANSITIONS_CONFIG = { enabled: true, transitionDuration: 0 };</script>
<script src="/js/view-transitions.js" defer></script></head><body>
<header class="site-header"><button type="button" id="header-control" data-requires-js>Appearance</button></header>
<div id="view-transition-page"><main id="main-content"><h1 id="page-name">` + name + `</h1>
<button type="button" id="page-control" data-requires-js>Copy</button>
<a id="next" href="` + next + `">Next</a></main></div></body></html>`
	}
	h.fixtures["/a/"] = page("Page A", "/b/")
	h.fixtures["/b/"] = page("Page B", "/a/")

	type state struct {
		Name   string `json:"name"`
		JS     bool   `json:"js"`
		Header string `json:"header"`
		Page   string `json:"page"`
		Loads  int    `json:"loads"`
	}
	var got state
	if err := chromedp.Do(h.browser,
		emulateMedia(""),
		chromedp.Navigate(h.url("/a/")),
		evaluateVoid(`window.__sameDocument = true`),
		pollVoid(`!!window.VIEW_TRANSITIONS_CONFIG && document.readyState === "complete"`),
		sleepFor(300*time.Millisecond),
		evaluateVoid(`document.getElementById("next").click()`),
		pollVoid(`document.getElementById("page-name")?.textContent === "Page B"`),
		sleepFor(400*time.Millisecond),
		evaluateInto(`({ name: document.getElementById("page-name").textContent,
			js: document.documentElement.classList.contains("js"),
			header: getComputedStyle(document.getElementById("header-control")).display,
			page: getComputedStyle(document.getElementById("page-control")).display,
			loads: window.__sameDocument ? 0 : 1 })`, &got),
	); err != nil {
		t.Fatal(err)
	}
	if got.Loads != 0 {
		t.Skip("navigation reloaded the document; view transitions are unavailable in this browser")
	}
	if !got.JS || got.Header == "none" || got.Page == "none" {
		t.Fatalf("after an in-site navigation JavaScript-only controls must stay visible: %+v", got)
	}
}
