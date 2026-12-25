package themes

import (
	"regexp"
	"strings"
	"testing"
)

var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// cssRuleBody returns the declarations, without comments, of every rule
// whose selector list ends with selector on its own line, joined together;
// "" when there is none.
func cssRuleBody(css, selector string) string {
	pattern := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(selector) + `\s*\{([^}]*)\}`)
	matches := pattern.FindAllStringSubmatch(css, -1)
	bodies := make([]string, 0, len(matches))
	for _, match := range matches {
		bodies = append(bodies, cssComment.ReplaceAllString(match[1], ""))
	}
	return strings.Join(bodies, "\n")
}

func readCSS(t *testing.T, name string) string {
	t.Helper()
	source, err := ReadStatic("css/" + name)
	if err != nil {
		t.Fatal(err)
	}
	// Windows checkouts use CRLF; the assertions below match LF text.
	return strings.ReplaceAll(string(source), "\r\n", "\n")
}

// TestLateStylesheets_DoNotSizeFirstPaint guards the first-paint CSS split.
// search.css and calendar-feed.css load after first paint; when they held
// header, trigger or switch sizing the page shifted (header 52px, CLS 0.035;
// feed header CLS up to 0.165) and search.css overrode header.sticky (#2437).
func TestLateStylesheets_DoNotSizeFirstPaint(t *testing.T) {
	search := readCSS(t, "search.css")
	if regexp.MustCompile(`(?m)^\.site-header\s*\{`).MatchString(search) {
		t.Error("search.css must not style .site-header; its position belongs to the layout classes")
	}
	if cssRuleBody(search, "#pagefind-search:empty") != "" {
		t.Error("the search placeholder size must live in components.css")
	}
	components := readCSS(t, "components.css")
	if body := cssRuleBody(components, "#pagefind-search:empty"); !strings.Contains(body, "height: 2.125rem") {
		t.Error("components.css must size the closed search placeholder")
	}

	calendar := readCSS(t, "calendar-feed.css")
	if regexp.MustCompile(`(?m)^\.calendar-view-switch\s*\{`).MatchString(calendar) {
		t.Error("calendar-feed.css must not size the view switch; feeds.css does at first paint")
	}
	if !strings.Contains(calendar, ".calendar-feed [hidden]:not([data-calendar-switch])") {
		t.Error("calendar-feed.css must not force the reserved switch back to display:none")
	}
	feeds := readCSS(t, "feeds.css")
	if body := cssRuleBody(feeds, "html.js .calendar-view-switch[data-calendar-switch][hidden]"); !strings.Contains(body, "visibility: hidden") || !strings.Contains(body, "display: inline-flex") {
		t.Error("feeds.css must reserve the switch's box with visibility:hidden when JavaScript runs")
	}

	layouts := readCSS(t, "layouts.css")
	if body := cssRuleBody(layouts, ".site-header--transparent"); strings.Contains(body, "absolute") {
		t.Error("the transparent header must stay in normal flow")
	}
	if body := cssRuleBody(layouts, ".site-header--transparent.site-header--sticky"); !strings.Contains(body, "position: sticky") {
		t.Error("a transparent sticky header must stick")
	}
}

// TestMutedText_NotFaded guards the contrast fixes: muted text is checked
// at full opacity, so fading it fails WCAG 1.4.3.
func TestMutedText_NotFaded(t *testing.T) {
	main := readCSS(t, "main.css")
	if body := cssRuleBody(main, ".post-byline__role"); body == "" || strings.Contains(body, "opacity") {
		t.Error(".post-byline__role must not fade muted text")
	}
	components := readCSS(t, "components.css")
	if body := cssRuleBody(components, ".sidebar-toggle"); !strings.Contains(body, "opacity: 1;") {
		t.Error(".sidebar-toggle label must render at full opacity")
	}
	layouts := readCSS(t, "layouts.css")
	if body := cssRuleBody(layouts, ".btn--primary"); !strings.Contains(body, "var(--color-on-primary") {
		t.Error(".btn--primary must take its label color from --color-on-primary")
	}
	tags, err := ReadTemplate("tags.html")
	if err != nil {
		t.Fatal(err)
	}
	if body := cssRuleBody(string(tags), ".tag-count"); body == "" || strings.Contains(body, "opacity") {
		t.Error(".tag-count must not fade muted text")
	}
}

// TestFocusIndicators_Present guards visible focus on hover-card triggers
// and glossary terms, which used outline:none with a faint tint.
func TestFocusIndicators_Present(t *testing.T) {
	main := readCSS(t, "main.css")
	for _, selector := range []string{".glossary-term:focus-visible", "a.wikilink:focus-visible"} {
		if body := cssRuleBody(main, selector); !strings.Contains(body, "outline: 2px solid") {
			t.Errorf("%s must draw a focus outline", selector)
		}
	}
	if !strings.Contains(main, "[data-hover-description]:focus-visible {\n  outline: 2px solid") {
		t.Error("hover-card triggers must draw a focus outline")
	}
	if !strings.Contains(main, "html:not(.js) [data-requires-js]") {
		t.Error("core CSS must hide JavaScript-only controls without JavaScript")
	}
}
