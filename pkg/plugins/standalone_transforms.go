package plugins

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	xhtml "golang.org/x/net/html"

	"github.com/WaylonWalker/markata/pkg/models"

	qrcode "github.com/skip2/go-qrcode"
)

// Standalone feature names for Markdown transforms ported from the site build.
const (
	standaloneFeatureCSV               = "csv"
	standaloneFeatureContributionGraph = "contribution_graph"
	standaloneFeatureVideo             = "video"
	standaloneFeatureYouTube           = "youtube"
	standaloneFeatureEmbedCards        = "embed_cards"
	standaloneFeatureQR                = "qr"
	standaloneFeatureDetails           = "details"
	standaloneFeatureGitHubAlerts      = "github_alerts"
	standaloneFeatureSiteOnly          = "site_only_fallbacks"
)

// standaloneSiteOnlyFeatures lists Markdown features that need a site build.
// Standalone output renders their syntax as plain text or links instead.
var standaloneSiteOnlyFeatures = strings.Fields(
	"glossary hashtags hover_cards image_zoom internal_embeds jinja_md link_avatars mentions toc wikilinks")

// Kinds of site-only syntax shown as plain text in standalone output.
const (
	siteOnlyWikilink      = "wikilink"
	siteOnlyInternalEmbed = "internal_embed"
)

var (
	// standaloneExternalEmbedRegex matches ![embed](url) after Markdown rendering,
	// with or without the figure extension's wrapper.
	standaloneExternalEmbedRegex = regexp.MustCompile(`(?s)<(?:figure|p)>\s*<img src="(https?://[^"]+)" alt="embed"\s*/?>\s*</(?:figure|p)>`)
	// standaloneBracketEmbedRegex matches [!embed](url) after Markdown rendering.
	standaloneBracketEmbedRegex = regexp.MustCompile(`<p><a href="(https?://[^"]+)">!embed</a></p>`)
	// standaloneWikilinkRegex matches ![[target|label]] and [[target|label]] in text.
	standaloneWikilinkRegex = regexp.MustCompile(`(!?)\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	standaloneColorRegex    = regexp.MustCompile(`^(#[0-9A-Fa-f]{3,8}|[A-Za-z]{3,20})$`)
)

// standaloneTextSkipTags hold text that site-only fallbacks must not rewrite.
var standaloneTextSkipTags = map[string]bool{
	"a": true, "code": true, "pre": true, standaloneScriptKind: true, nativeSVGStyleElement: true, "textarea": true, "svg": true,
}

// standaloneEnabled mirrors a site plugin's default-on enabled setting.
func standaloneEnabled(config *models.Config, key string) bool {
	raw, ok := configExtra(config)[key].(map[string]interface{})
	if !ok {
		return true
	}
	enabled, ok := raw["enabled"].(bool)
	return !ok || enabled
}

// prepareStandaloneSource applies source-level site transforms that do not
// need site context: Obsidian attachment embeds become Markdown images.
func prepareStandaloneSource(source string, config *models.Config) string {
	if !strings.Contains(source, "![[") || !standaloneEnabled(config, "embeds") {
		return source
	}
	embeds := NewEmbedsPlugin()
	// Without a site there is no static directory; keep authored paths relative.
	embeds.config.AttachmentsPrefix = ""
	return embeds.processAttachmentEmbeds(source)
}

// applyStandaloneTransforms ports the site build's pure render-stage Markdown
// transforms. Network-dependent features render offline fallback links, and
// syntax that needs other site posts renders as plain text.
func (r *StandaloneResult) applyStandaloneTransforms(post *models.Post, config *models.Config) {
	for _, name := range []string{
		standaloneFeatureCSV, standaloneFeatureContributionGraph, standaloneFeatureVideo, standaloneFeatureYouTube,
		standaloneFeatureEmbedCards, standaloneFeatureQR, standaloneFeatureDetails, standaloneFeatureSiteOnly,
	} {
		r.Features[name] = false
	}
	r.applyStandaloneBlockTransforms(post, config)
	r.applyStandaloneLinkTransforms(post, config)
}

// applyStandaloneBlockTransforms ports Web Awesome fallbacks, contribution
// graphs, video, and CSV tables.
func (r *StandaloneResult) applyStandaloneBlockTransforms(post *models.Post, config *models.Config) {
	if standaloneEnabled(config, "webawesome") && strings.Contains(post.ArticleHTML, "wa-") {
		changed := false
		post.ArticleHTML = processWebAwesomeContainers(post.ArticleHTML, &changed, func(component string, attrs map[string]string, body string) string {
			rendered, feature := renderStandaloneWebAwesome(component, attrs, body)
			if feature != "" {
				r.Features[feature] = true
			}
			return rendered
		})
	}
	if standaloneEnabled(config, "contribution_graph") && strings.Contains(post.ArticleHTML, `class="language-contribution-graph"`) {
		graph := NewContributionGraphPlugin()
		graph.config.Mode = mermaidModeGo // native SVG only; never load Cal-Heatmap
		if err := graph.processPost(nil, post); err == nil {
			r.Features[standaloneFeatureContributionGraph] = true
		}
	}
	if mdVideoEnabled(config) {
		video := NewMDVideoPlugin()
		before := post.ArticleHTML
		video.normalizeVideoTags(post)
		video.replaceVideoImages(post)
		r.Features[standaloneFeatureVideo] = post.ArticleHTML != before || strings.Contains(post.ArticleHTML, `class="md-video"`)
	}
	if standaloneEnabled(config, "csv_fence") && strings.Contains(post.ArticleHTML, "language-csv") {
		csv := NewCSVFencePlugin()
		csv.applyConfig(configExtra(config))
		if csv.enabled {
			_ = csv.processPost(post) //nolint:errcheck // processPost never fails
			r.Features[standaloneFeatureCSV] = strings.Contains(post.ArticleHTML, `<table class="`+csv.tableClass)
		}
	}
}

// applyStandaloneLinkTransforms renders network-dependent embeds as offline
// cards and site-only links as plain text.
func (r *StandaloneResult) applyStandaloneLinkTransforms(post *models.Post, config *models.Config) {
	if standaloneEnabled(config, "youtube") {
		youtube := NewYouTubePlugin()
		youtube.offline = true
		before := post.ArticleHTML
		if err := youtube.processPost(post); err == nil && post.ArticleHTML != before {
			r.Features[standaloneFeatureYouTube] = true
			r.Features[standaloneFeatureEmbedCards] = true
		}
	}
	if standaloneEnabled(config, "embeds") {
		before := post.ArticleHTML
		post.ArticleHTML = replaceStandaloneExternalEmbeds(post.ArticleHTML)
		if post.ArticleHTML != before {
			r.Features[standaloneFeatureEmbedCards] = true
		}
	}
	if strings.Contains(post.ArticleHTML, "[[") {
		before := post.ArticleHTML
		post.ArticleHTML = rewriteStandaloneText(post.ArticleHTML, replaceStandaloneWikilinks)
		r.Features[standaloneFeatureSiteOnly] = post.ArticleHTML != before
	}
}

// offlineEmbedCard renders the site's external embed card without fetched
// metadata, so it never requests anything from the linked host.
func offlineEmbedCard(rawURL, title, extraClass string) string {
	domain := rawURL
	if parsed, err := url.Parse(rawURL); err == nil && parsed.Host != "" {
		domain = strings.TrimPrefix(parsed.Host, "www.")
	}
	classes := "embed-card embed-card-external embed-card-offline"
	if extraClass != "" {
		classes += " " + extraClass
	}
	return `<div class="` + classes + `" data-markata-embed="true">
  <a href="` + html.EscapeString(rawURL) + `" class="embed-card-link" target="_blank" rel="noopener noreferrer">
    <div class="embed-card-content">
      <div class="embed-card-title">` + html.EscapeString(title) + `</div>
      <div class="embed-card-meta">` + html.EscapeString(domain) + `</div>
    </div>
  </a>
</div>
`
}

// replaceStandaloneExternalEmbeds turns ![embed](url) and [!embed](url) into
// offline link cards. Open Graph and oEmbed lookups need the network.
func replaceStandaloneExternalEmbeds(articleHTML string) string {
	if !strings.Contains(articleHTML, "embed") {
		return articleHTML
	}
	card := func(escapedURL string) string {
		raw := html.UnescapeString(escapedURL)
		// ![embed](url|options): options are site display hints.
		for _, separator := range []string{"%7C", "%7c", "|"} {
			if index := strings.Index(raw, separator); index >= 0 {
				raw = raw[:index]
			}
		}
		if decoded, err := url.PathUnescape(raw); err == nil && !strings.ContainsAny(decoded, " \"<>") {
			raw = decoded
		}
		return offlineEmbedCard(raw, "External Link", "")
	}
	articleHTML = standaloneExternalEmbedRegex.ReplaceAllStringFunc(articleHTML, func(match string) string {
		return card(standaloneExternalEmbedRegex.FindStringSubmatch(match)[1])
	})
	return standaloneBracketEmbedRegex.ReplaceAllStringFunc(articleHTML, func(match string) string {
		return card(standaloneBracketEmbedRegex.FindStringSubmatch(match)[1])
	})
}

// replaceStandaloneWikilinks renders wikilinks and internal embeds as plain
// text. The text arrives HTML-escaped and stays escaped.
func replaceStandaloneWikilinks(text string) string {
	return standaloneWikilinkRegex.ReplaceAllStringFunc(text, func(match string) string {
		parts := standaloneWikilinkRegex.FindStringSubmatch(match)
		target := strings.TrimSpace(parts[2])
		label := strings.TrimSpace(parts[3])
		if label == "" {
			label = target
		}
		kind := siteOnlyWikilink
		if parts[1] == "!" {
			kind = siteOnlyInternalEmbed
		}
		return `<span class="md-site-only" data-site-only="` + kind + `" data-target="` +
			html.EscapeString(html.UnescapeString(target)) + `">` + label + `</span>`
	})
}

// rewriteStandaloneText applies fn to text outside code, links, and scripts.
func rewriteStandaloneText(source string, fn func(string) string) string {
	z := xhtml.NewTokenizer(strings.NewReader(source))
	var b strings.Builder
	b.Grow(len(source))
	skip := 0
	for {
		tokenType := z.Next()
		if tokenType == xhtml.ErrorToken {
			return b.String()
		}
		raw := string(z.Raw())
		switch tokenType {
		case xhtml.StartTagToken:
			if name, _ := z.TagName(); standaloneTextSkipTags[string(name)] {
				skip++
			}
		case xhtml.EndTagToken:
			if name, _ := z.TagName(); standaloneTextSkipTags[string(name)] && skip > 0 {
				skip--
			}
		case xhtml.TextToken:
			if skip == 0 {
				raw = fn(raw)
			}
		default:
			// Comments, doctypes, and self-closing tags pass through unchanged.
		}
		b.WriteString(raw)
	}
}

// renderStandaloneWebAwesome renders Web Awesome containers that would show
// nothing without the Web Awesome runtime and returns the result feature.
// Other components keep their readable container markup.
func renderStandaloneWebAwesome(component string, attrs map[string]string, body string) (rendered, feature string) {
	switch component {
	case "qr", "qr-code":
		value := attrs["value"]
		if value == "" {
			value = plainTextFromHTML(body)
		}
		svg, err := standaloneQRCodeSVG(value, attrs)
		if err != nil {
			return "", ""
		}
		return `<figure class="md-qr">` + svg + `</figure>`, standaloneFeatureQR
	case standaloneFeatureDetails:
		summary := attrs["summary"]
		if summary == "" {
			summary = attrs["label"]
		}
		if summary == "" {
			summary = "Details"
		}
		open := ""
		if _, ok := attrs["open"]; ok {
			open = " open"
		}
		return `<details class="md-details"` + open + `><summary>` + html.EscapeString(summary) + `</summary>` + body + `</details>`, standaloneFeatureDetails
	default:
		return "", ""
	}
}

// standaloneQRCodeSVG renders a QR code as inline SVG with go-qrcode, so the
// result needs no script, image request, or Web Awesome runtime.
func standaloneQRCodeSVG(value string, attrs map[string]string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("empty QR code value")
	}
	level := qrcode.Medium
	switch strings.ToUpper(attrs["error-correction"]) {
	case "L":
		level = qrcode.Low
	case "Q":
		level = qrcode.High
	case "H":
		level = qrcode.Highest
	}
	code, err := qrcode.New(value, level)
	if err != nil {
		return "", fmt.Errorf("encode QR code: %w", err)
	}
	bitmap := code.Bitmap()
	modules := len(bitmap)
	size := 128
	if parsed, err := strconv.Atoi(strings.TrimSuffix(attrs["size"], "px")); err == nil && parsed >= 32 && parsed <= 1024 {
		size = parsed
	}
	color := func(name, fallback string) string {
		if value := attrs[name]; standaloneColorRegex.MatchString(value) {
			return value
		}
		return fallback
	}
	label := attrs["label"]
	if label == "" {
		label = "QR code: " + value
	}
	var path strings.Builder
	for y, row := range bitmap {
		for x, dark := range row {
			if dark {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	dimension, pixels := strconv.Itoa(modules), strconv.Itoa(size)
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ` + dimension + ` ` + dimension + `" width="` + pixels +
		`" height="` + pixels + `" role="img" aria-label="` + html.EscapeString(label) + `" data-qr-value="` + html.EscapeString(value) +
		`" shape-rendering="crispEdges"><rect width="` + dimension + `" height="` + dimension + `" fill="` + color("background", "#fff") +
		`"/><path d="` + path.String() + `" fill="` + color("fill", "#000") + `"/></svg>`, nil
}
