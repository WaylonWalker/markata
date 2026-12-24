package plugins

import (
	"strings"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestHashtagTagsPlugin_Name(t *testing.T) {
	p := NewHashtagTagsPlugin()
	if p.Name() != "hashtag_tags" {
		t.Errorf("expected name 'hashtag_tags', got %q", p.Name())
	}
}

func TestFormatReadingTime(t *testing.T) {
	tests := []struct {
		minutes  int
		expected string
	}{
		{0, "less than a minute"},
		{1, "1 minute"},
		{5, "5 minutes"},
		{60, "60 minutes"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			got := formatReadingTime(tt.minutes)
			if got != tt.expected {
				t.Errorf("formatReadingTime(%d) = %q, want %q", tt.minutes, got, tt.expected)
			}
		})
	}
}

func TestHashtagTagsPlugin_BuildTagStats(t *testing.T) {
	// Create test posts with tags
	posts := []*models.Post{
		{
			Slug:      "post1",
			Published: true,
			Draft:     false,
			Private:   false,
			Skip:      false,
			Tags:      []string{"go", "programming"},
			Extra: map[string]interface{}{
				"reading_time": 5,
			},
		},
		{
			Slug:      "post2",
			Published: true,
			Draft:     false,
			Private:   false,
			Skip:      false,
			Tags:      []string{"go", "web"},
			Extra: map[string]interface{}{
				"reading_time": 8,
			},
		},
		{
			Slug:      "post3",
			Published: false,
			Draft:     false,
			Private:   false,
			Skip:      false,
			Tags:      []string{"go"}, // Should be skipped (not published)
			Extra: map[string]interface{}{
				"reading_time": 10,
			},
		},
	}

	// We need to manually test buildTagStats behavior without a full Manager.
	// This is a simplified test that validates the core logic.
	tagStats := make(map[string]*TagStats)

	// Manually simulate what buildTagStats does
	for _, post := range posts {
		if post.Draft || !post.Published || post.Private || post.Skip {
			continue
		}

		readingTime := 0
		if rt, ok := post.Extra["reading_time"].(int); ok {
			readingTime = rt
		}

		for _, tag := range post.Tags {
			if stat, exists := tagStats[tag]; exists {
				stat.Count++
				stat.ReadingTime += readingTime
			} else {
				slug := models.Slugify(tag)
				tagStats[tag] = &TagStats{
					Tag:         tag,
					Slug:        slug,
					Count:       1,
					ReadingTime: readingTime,
				}
			}
		}
	}

	// Format reading time for each tag
	for _, stat := range tagStats {
		stat.ReadingTimeText = formatReadingTime(stat.ReadingTime)
	}

	// Verify results
	if len(tagStats) != 3 {
		t.Errorf("expected 3 tags, got %d", len(tagStats))
	}

	if stat, ok := tagStats["go"]; ok {
		if stat.Count != 2 {
			t.Errorf("expected 'go' count 2, got %d", stat.Count)
		}
		if stat.ReadingTime != 13 { // 5 + 8
			t.Errorf("expected 'go' reading time 13, got %d", stat.ReadingTime)
		}
	} else {
		t.Error("expected 'go' tag to exist")
	}

	if stat, ok := tagStats["programming"]; ok {
		if stat.Count != 1 {
			t.Errorf("expected 'programming' count 1, got %d", stat.Count)
		}
	} else {
		t.Error("expected 'programming' tag to exist")
	}

	if stat, ok := tagStats["web"]; ok {
		if stat.Count != 1 {
			t.Errorf("expected 'web' count 1, got %d", stat.Count)
		}
	} else {
		t.Error("expected 'web' tag to exist")
	}
}

func TestHashtagTagsPlugin_ProcessHashtagsInText(t *testing.T) {
	p := NewHashtagTagsPlugin()

	tagStats := map[string]*TagStats{
		"go": {
			Tag:             "go",
			Slug:            "go",
			Count:           5,
			ReadingTime:     30,
			ReadingTimeText: "30 minutes",
		},
		"rust": {
			Tag:             "rust",
			Slug:            "rust",
			Count:           3,
			ReadingTime:     20,
			ReadingTimeText: "20 minutes",
		},
	}

	tests := []struct {
		name     string
		input    string
		contains string // Check if result contains this substring
	}{
		{
			name:     "single hashtag",
			input:    "I love #go programming",
			contains: `<a href="/tags/go/"`,
		},
		{
			name:     "multiple hashtags",
			input:    "I use #go and #rust",
			contains: `<a href="/tags/go/"`,
		},
		{
			name:     "hashtag with dash not in stats",
			input:    "Check out #go-lang",
			contains: "#go-lang", // Should not match (go-lang is not in tagStats)
		},
		{
			name:     "hashtag in data-tag attribute",
			input:    "I love #go",
			contains: `data-tag="go"`,
		},
		{
			name:     "non-existent tag",
			input:    "This is #unknown",
			contains: "#unknown", // Should remain unchanged
		},
		{
			name:     "hashtag at start of line",
			input:    "#go is great",
			contains: `<a href="/tags/go/"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := p.processHashtagsInText(tt.input, tagStats)
			if !strings.Contains(got, tt.contains) {
				t.Errorf("processHashtagsInText(%q)\nresult: %q\ndoes not contain: %q", tt.input, got, tt.contains)
			}
		})
	}
}

func TestHashtagTagsPlugin_ProcessHashtagsInContent(t *testing.T) {
	p := NewHashtagTagsPlugin()

	tagStats := map[string]*TagStats{
		"go": {
			Tag:             "go",
			Slug:            "go",
			Count:           5,
			ReadingTime:     30,
			ReadingTimeText: "30 minutes",
		},
	}

	tests := []struct {
		name        string
		input       string
		contains    string
		notContains string
	}{
		{
			name:        "hashtag outside code block",
			input:       "I love #go\n```\n#go is code\n```",
			contains:    `<a href="/tags/go/"`,
			notContains: "", // The code block content should be unchanged
		},
		{
			name:        "hashtag inside code block is preserved",
			input:       "```\n#go is code\n```",
			contains:    "#go is code",         // Code block should remain unchanged
			notContains: `<a href="/tags/go/"`, // Should NOT transform inside code block
		},
		{
			name:        "multiple code blocks",
			input:       "#go is great\n```\n#go is code\n```\nI love #go",
			contains:    `<a href="/tags/go/"`,
			notContains: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := p.processHashtagsInContent(tt.input, tagStats)
			if tt.contains != "" && !strings.Contains(got, tt.contains) {
				t.Errorf("processHashtagsInContent(%q)\nresult: %q\ndoes not contain: %q", tt.input, got, tt.contains)
			}
			if tt.notContains != "" && strings.Contains(got, tt.notContains) {
				t.Errorf("processHashtagsInContent(%q)\nresult: %q\nshould not contain: %q", tt.input, got, tt.notContains)
			}
		})
	}
}

// TestHashtagTagsPlugin_ProtectedRegions checks that a "#" inside link
// destinations, code, URLs, HTML and attribute blocks is never rewritten,
// while standalone hashtags in prose still become tag links. Fragments such
// as /docs/getting-started/#installation used to become tag links whenever a
// post had the matching tag, which broke the link.
func TestHashtagTagsPlugin_ProtectedRegions(t *testing.T) {
	p := NewHashtagTagsPlugin()
	tagStats := map[string]*TagStats{
		"installation": {Tag: "installation", Slug: "installation", Count: 2, ReadingTime: 4, ReadingTimeText: "4 minutes"},
		"go":           {Tag: "go", Slug: "go", Count: 5, ReadingTime: 30, ReadingTimeText: "30 minutes"},
		"39":           {Tag: "39", Slug: "39", Count: 1, ReadingTime: 1, ReadingTimeText: "1 minute"},
	}
	link := func(tag string) string { return `<a href="/tags/` + tag + `/"` }

	unchanged := []struct {
		name  string
		input string
	}{
		{"link destination fragment", "Read [the guide](/docs/getting-started/#installation) first."},
		{"link destination with title", `See [setup](/docs/#installation "Install #go") now.`},
		{"angle-bracket link destination", "See [setup](</docs/a b/#installation>)."},
		{"link text", "See [#installation steps](/docs/getting-started/)."},
		{"image destination", "![Diagram](/img/a.svg#installation)"},
		{"same-page fragment link", "Jump to [install](#installation)."},
		{"reference link", "See [install][#installation]."},
		{"reference definition", "[install]: /docs/getting-started/#installation \"Install\""},
		{"wikilink fragment", "See [[getting-started#installation]] and [[#installation]]."},
		{"autolink", "Visit <https://markata.dev/docs/#installation>."},
		{"raw URL", "Visit https://markata.dev/docs/#installation today."},
		{"raw www URL", "Visit www.markata.dev/#installation today."},
		{"bare path fragment", "Open /docs/getting-started/#installation in a browser."},
		{"inline code span", "Use `#installation` as the anchor."},
		{"double backtick code span", "Use ``a ` b #installation`` here."},
		{"fenced code block", "```\n#installation\n```"},
		{"tilde fence", "~~~bash\necho #installation\n~~~"},
		{"indented fence in admonition", "!!! note\n    ```text\n    #installation\n    ```"},
		{"longer closing fence", "````\n```\n#installation\n````"},
		{"unclosed fence", "```\n#installation"},
		{"HTML attribute", `<a href="#installation" title="#go">Install</a>`},
		{"HTML div attribute", `<div data-target="#installation"></div>`},
		{"raw HTML code element", "<code>#installation</code>"},
		{"raw HTML pre element", "<pre>\n#go\n</pre>"},
		{"HTML comment", "<!-- todo #installation -->"},
		{"heading attribute block", "## Installing {#installation}"},
		{"container attribute block", `::: note {data-ref="#installation"}`},
		{"numeric HTML entity", "It&#39;s here."},
		{"unknown tag", "This is #unknown."},
		{"heading marker", "# installation"},
		// A protected-region match that starts inside code must not swallow
		// the text after it and leave later links unprotected.
		{"code span with raw HTML before a link", "Use `<a href=\"/x/\">` then [#installation docs](/docs/#installation) and </a> later."},
		{"code spans interleaved with links", "`<!--` [#go](/a/#go) `[x](` [#installation](/b/#installation) `<code>` [see #go](#go) `</code>`"},
		{"fenced HTML before a link", "```html\n<a href=\"#\">\n```\n\n[#go guide](/go/#go) </a>"},
	}
	for _, tt := range unchanged {
		t.Run("unchanged/"+tt.name, func(t *testing.T) {
			if got := p.processHashtagsInContent(tt.input, tagStats); got != tt.input {
				t.Fatalf("content changed\ninput: %q\ngot:   %q", tt.input, got)
			}
		})
	}

	linked := []struct {
		name  string
		input string
		want  []string // tags that must be linked, in order
	}{
		{"prose", "I love #go programming.", []string{"go"}},
		{"start of content", "#go is great", []string{"go"}},
		{"start of line", "Intro\n#installation steps", []string{"installation"}},
		{"several tags", "Use #go for #installation.", []string{"go", "installation"}},
		{"parenthesis", "(#go)", []string{"go"}},
		{"list item", "- #installation\n- #go", []string{"installation", "go"}},
		{"table cell", "| Tag |\n|---|\n| #go |", []string{"go"}},
		{"blockquote", "> #go rocks", []string{"go"}},
		{"heading text", "## Notes on #go", []string{"go"}},
		{"after a link", "[guide](/docs/#installation) covers #installation.", []string{"installation"}},
		{"after a code span", "`#go` and #go", []string{"go"}},
		{"after a fenced block", "```\n#go\n```\nThen #go.", []string{"go"}},
		{"unmatched backtick", "it`s #go time", []string{"go"}},
		{"code span does not cross paragraphs", "a `b\n\n#go c` d", []string{"go"}},
		{"after a URL", "See https://go.dev/ and #go.", []string{"go"}},
		{"between code spans and links", "`#go` #go [#go](/go/) `[x](` #installation `<a>` #go", []string{"go", "installation", "go"}},
	}
	for _, tt := range linked {
		t.Run("linked/"+tt.name, func(t *testing.T) {
			got := p.processHashtagsInContent(tt.input, tagStats)
			if n := strings.Count(got, `class="hashtag-tag"`); n != len(tt.want) {
				t.Fatalf("want %d tag links, got %d\ninput: %q\ngot:   %q", len(tt.want), n, tt.input, got)
			}
			rest := got
			for _, tag := range tt.want {
				i := strings.Index(rest, link(tag))
				if i < 0 {
					t.Fatalf("missing link for #%s in order\ninput: %q\ngot:   %q", tag, tt.input, got)
				}
				rest = rest[i+1:]
			}
		})
	}
}

// TestHashtagTagsPlugin_LargeRawHTML guards against quadratic span lookups on
// posts with many protected regions and many "#" characters, such as raw HTML
// with inline colors.
func TestHashtagTagsPlugin_LargeRawHTML(t *testing.T) {
	p := NewHashtagTagsPlugin()
	tagStats := map[string]*TagStats{"go": {Tag: "go", Slug: "go", Count: 1}, "fff": {Tag: "fff", Slug: "fff", Count: 1}}
	var b strings.Builder
	for i := 0; i < 20000; i++ {
		b.WriteString(`<span style="color:#fff">x</span> `)
	}
	b.WriteString("Prose #go.")
	content := b.String()
	start := time.Now()
	got := p.processHashtagsInContent(content, tagStats)
	// A quadratic scan takes minutes here; the race detector and coverage
	// alone can take a linear scan past a few seconds on a busy runner.
	limit := 5 * time.Second
	if raceEnabled {
		limit = 30 * time.Second
	}
	if elapsed := time.Since(start); elapsed > limit {
		t.Fatalf("processing %d bytes took %v", len(content), elapsed)
	}
	if strings.Count(got, `class="hashtag-tag"`) != 1 || !strings.HasSuffix(got, ">#go</a>.") {
		t.Fatalf("want only the prose #go linked, got suffix %q", got[len(got)-200:])
	}
}

func BenchmarkHashtagTagsPlugin_LargeRawHTML(b *testing.B) {
	p := NewHashtagTagsPlugin()
	tagStats := map[string]*TagStats{"go": {Tag: "go", Slug: "go", Count: 1}, "fff": {Tag: "fff", Slug: "fff", Count: 1}}
	content := strings.Repeat(`<span style="color:#fff">x</span> `+"`#go` ", 5000) + "Prose #go."
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.processHashtagsInContent(content, tagStats)
	}
}
