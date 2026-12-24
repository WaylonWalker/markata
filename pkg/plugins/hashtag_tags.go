// Package plugins provides lifecycle plugins for markata-go.
package plugins

import (
	"fmt"
	"html"
	"log"
	"regexp"
	"strings"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

// HashtagTagsPlugin transforms #tag syntax into HTML links with tag statistics.
// The hashtag references tags but does not modify the post's actual tags.
type HashtagTagsPlugin struct {
	cssClass string
}

// NewHashtagTagsPlugin creates a new HashtagTagsPlugin.
func NewHashtagTagsPlugin() *HashtagTagsPlugin {
	return &HashtagTagsPlugin{
		cssClass: "hashtag-tag",
	}
}

// Name returns the unique name of the plugin.
func (p *HashtagTagsPlugin) Name() string {
	return "hashtag_tags"
}

// Configure reads configuration options for the plugin.
func (p *HashtagTagsPlugin) Configure(m *lifecycle.Manager) error {
	config := m.Config()

	// Check for custom CSS class in config
	if config.Extra != nil {
		if cssClass, ok := config.Extra["hashtag_tags_css_class"].(string); ok && cssClass != "" {
			p.cssClass = cssClass
		}
	}
	return nil
}

// Priority returns the plugin's priority for a given stage.
// Runs late in transform stage, after markdown rendering but before other text transforms.
func (p *HashtagTagsPlugin) Priority(stage lifecycle.Stage) int {
	if stage == lifecycle.StageTransform {
		return lifecycle.PriorityLate
	}
	return lifecycle.PriorityDefault
}

// Transform processes #tag references in all post content.
func (p *HashtagTagsPlugin) Transform(m *lifecycle.Manager) error {
	// Fast incremental mode: skip when no feed-relevant changes
	if config := m.Config(); config.Extra != nil {
		if incremental, ok := config.Extra["feeds_incremental"].(bool); ok && incremental {
			if cache := GetBuildCache(m); cache != nil {
				if len(cache.GetChangedFeedSlugs()) == 0 {
					return nil
				}
			}
		}
	}

	// Build tag statistics map from all published posts
	tagStats := p.buildTagStats(m)

	if len(tagStats) == 0 {
		log.Printf("[hashtag_tags] No tags found, skipping")
		return nil
	}

	log.Printf("[hashtag_tags] Found %d tags", len(tagStats))

	// Cache tag stats for other plugins
	m.Cache().Set("hashtag_tag_stats", tagStats)

	// Filter posts to process
	posts := m.FilterPosts(func(post *models.Post) bool {
		return !post.Skip && post.Content != ""
	})

	if lifecycle.IsServeIncremental(m) {
		if affected := lifecycle.GetServeAffectedPaths(m); len(affected) > 0 {
			filtered := posts[:0]
			for _, post := range posts {
				if affected[post.Path] {
					filtered = append(filtered, post)
				}
			}
			posts = filtered
		}
	}

	log.Printf("[hashtag_tags] Processing %d posts", len(posts))

	return m.ProcessPostsSliceConcurrently(posts, func(post *models.Post) error {
		content := p.processHashtagsInContent(post.Content, tagStats)
		post.Content = content
		return nil
	})
}

// TagStats holds statistics about a tag.
type TagStats struct {
	Tag             string // The tag name
	Slug            string // URL-safe slug
	Count           int    // Number of posts with this tag
	ReadingTime     int    // Total reading time (minutes)
	ReadingTimeText string // Formatted reading time text
}

// buildTagStats collects tag statistics from all published posts.
func (p *HashtagTagsPlugin) buildTagStats(m *lifecycle.Manager) map[string]*TagStats {
	config := m.Config()
	tagsConfig := getTagsConfig(config)

	tagStats := make(map[string]*TagStats)

	// Iterate through all posts
	for _, post := range m.Posts() {
		// Skip draft/unpublished/private/skip posts
		if post.Draft || !post.Published || post.Private || post.Skip {
			continue
		}

		// Get reading time for this post
		readingTime := 0
		if rt, ok := post.Extra["reading_time"].(int); ok {
			readingTime = rt
		}

		// Process each tag in the post
		for _, tag := range post.Tags {
			// Skip blacklisted and private tags
			if tagsConfig.IsBlacklisted(tag) || tagsConfig.IsPrivate(tag) {
				continue
			}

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

	// Format reading time text for each tag
	for _, stat := range tagStats {
		stat.ReadingTimeText = formatReadingTime(stat.ReadingTime)
	}

	return tagStats
}

// formatReadingTime converts minutes into human-readable text.
func formatReadingTime(minutes int) string {
	if minutes == 0 {
		return "less than a minute"
	}
	if minutes == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", minutes)
}

// hashtagRegex matches a #tag that starts the text or follows a character
// that cannot belong to a word, a URL path or an HTML entity. Excluding "/"
// keeps fragments such as /docs/guide/#installation intact; excluding "&"
// keeps numeric entities such as &#39; intact.
var hashtagRegex = regexp.MustCompile(`(?:^|[^\w#&/])#([a-zA-Z0-9](?:[a-zA-Z0-9_-]*[a-zA-Z0-9])?)`)

// hashtagProtectedRegex matches inline Markdown and HTML regions whose "#"
// characters are not hashtags: HTML comments, raw HTML elements whose content
// is code or already a link, HTML tags with their attributes (and autolinks),
// wikilinks, inline links and images (text, destination and title), reference
// links, reference definitions, raw URLs and attribute blocks.
var hashtagProtectedRegex = regexp.MustCompile(strings.Join([]string{
	`<!--[\s\S]*?-->`,
	`(?i:<a\b[^>]*>[\s\S]*?</a\s*>)`,
	`(?i:<code\b[^>]*>[\s\S]*?</code\s*>)`,
	`(?i:<pre\b[^>]*>[\s\S]*?</pre\s*>)`,
	`(?i:<script\b[^>]*>[\s\S]*?</script\s*>)`,
	`(?i:<style\b[^>]*>[\s\S]*?</style\s*>)`,
	`(?i:<textarea\b[^>]*>[\s\S]*?</textarea\s*>)`,
	`</?[A-Za-z][^<>]*>`,
	`\[\[[^\]\n]*\]\]`,
	`!?\[(?:[^\[\]]|\[[^\[\]]*\])*\]\((?:<[^>\n]*>|(?:[^()\s]|\([^()\s]*\))*)(?:\s+(?:"[^"]*"|'[^']*'|\([^)]*\)))?\s*\)`,
	`!?\[(?:[^\[\]]|\[[^\[\]]*\])*\]\[[^\]\n]*\]`,
	`(?m:^[ \t]{0,3}\[[^\]\n]+\]:[^\n]*)`,
	`(?:[a-zA-Z][a-zA-Z0-9+.-]*://|www\.)[^\s<>]+`,
	`\{[^{}\n]*\}`,
}, "|"))

// processHashtagsInContent links standalone hashtags in post content.
// Hashtags inside fenced code blocks, code spans, links, URLs, HTML and
// attribute blocks are left unchanged (see spec/spec/DEFAULT_PLUGINS.md).
func (p *HashtagTagsPlugin) processHashtagsInContent(content string, tagStats map[string]*TagStats) string {
	if !strings.Contains(content, "#") {
		return content
	}
	protected := hashtagProtectedSpans(content)

	var result strings.Builder
	lastEnd := 0
	for _, match := range hashtagRegex.FindAllStringSubmatchIndex(content, -1) {
		// match[2]:match[3] is the tag name; the "#" sits just before it.
		hashPos, tagStart, tagEnd := match[2]-1, match[2], match[3]
		if markdownInSpans(protected, hashPos) {
			continue
		}
		link, ok := p.hashtagLink(content[tagStart:tagEnd], tagStats)
		if !ok {
			continue
		}
		result.WriteString(content[lastEnd:hashPos])
		result.WriteString(link)
		lastEnd = tagEnd
	}
	if lastEnd == 0 {
		return content
	}
	result.WriteString(content[lastEnd:])
	return result.String()
}

// processHashtagsInText links standalone hashtags in a text segment. It
// applies the same protected regions as processHashtagsInContent.
func (p *HashtagTagsPlugin) processHashtagsInText(text string, tagStats map[string]*TagStats) string {
	return p.processHashtagsInContent(text, tagStats)
}

// hashtagLink returns the HTML link for a known tag.
func (p *HashtagTagsPlugin) hashtagLink(tag string, tagStats map[string]*TagStats) (string, bool) {
	stat, found := tagStats[tag]
	if !found {
		return "", false
	}
	dataAttrs := fmt.Sprintf(` data-tag=%q data-count=%d data-reading-time=%d data-reading-time-text=%q`,
		html.EscapeString(tag),
		stat.Count,
		stat.ReadingTime,
		html.EscapeString(stat.ReadingTimeText),
	)
	return fmt.Sprintf(`<a href="/tags/%s/" class=%q%s>#%s</a>`,
		html.EscapeString(stat.Slug),
		p.cssClass,
		dataAttrs,
		html.EscapeString(tag),
	), true
}

// hashtagProtectedSpans returns sorted, merged byte ranges of content where
// a "#" is never a hashtag: code (see markdownCodeRegions) and the inline
// regions of hashtagProtectedRegex. Code is blanked before the regex runs, so
// a region cannot start inside code and swallow the text after it (matches
// never overlap, so such a match would hide later links).
func hashtagProtectedSpans(content string) []markdownSpan {
	code := markdownCodeRegions(content)
	spans := append([]markdownSpan(nil), code...)
	for _, loc := range hashtagProtectedRegex.FindAllStringIndex(blankMarkdownSpans(content, code), -1) {
		spans = append(spans, markdownSpan{loc[0], loc[1]})
	}
	return mergeMarkdownSpans(spans)
}

// Ensure HashtagTagsPlugin implements the required interfaces.
var (
	_ lifecycle.Plugin          = (*HashtagTagsPlugin)(nil)
	_ lifecycle.ConfigurePlugin = (*HashtagTagsPlugin)(nil)
	_ lifecycle.TransformPlugin = (*HashtagTagsPlugin)(nil)
	_ lifecycle.PriorityPlugin  = (*HashtagTagsPlugin)(nil)
)
