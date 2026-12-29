package plugins

import (
	"errors"
	"fmt"
	"html"
	"io"
	"net/url"
	"sort"
	"strings"

	nethtml "golang.org/x/net/html"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

const (
	mediaLinkChipHex16     = "{hex16}"
	mediaLinkChipHex16To32 = "{hex16-32}"
)

// MediaLinkChipsConfig configures compact labels for links to known services.
type MediaLinkChipsConfig struct {
	Enabled   bool
	Providers []MediaLinkChipProvider
}

// MediaLinkChipProvider describes a canonical host and its user-facing routes.
type MediaLinkChipProvider struct {
	Name   string
	Host   string
	Label  string
	Paths  []string
	Routes []string
}

// MediaLinkChipsPlugin marks matching links in rendered post HTML. It does not
// fetch remote metadata, so the output is deterministic and safe for builds.
type MediaLinkChipsPlugin struct {
	config MediaLinkChipsConfig
}

// NewMediaLinkChipsPlugin creates the configurable media-link chip plugin.
func NewMediaLinkChipsPlugin() *MediaLinkChipsPlugin {
	return &MediaLinkChipsPlugin{}
}

// Name returns the plugin's unique name.
func (p *MediaLinkChipsPlugin) Name() string { return "media_link_chips" }

// Priority runs after encrypted post processing and before templates render.
func (p *MediaLinkChipsPlugin) Priority(stage lifecycle.Stage) int {
	if stage == lifecycle.StageRender {
		return lifecycle.PriorityLate - 10
	}
	return lifecycle.PriorityDefault
}

// Configure reads [markata-go.media_link_chips].
func (p *MediaLinkChipsPlugin) Configure(m *lifecycle.Manager) error {
	p.config = MediaLinkChipsConfig{}
	if m == nil || m.Config() == nil || m.Config().Extra == nil {
		return nil
	}
	raw, ok := m.Config().Extra["media_link_chips"].(map[string]interface{})
	if !ok {
		return nil
	}
	if enabled, ok := raw["enabled"].(bool); ok {
		p.config.Enabled = enabled
	}
	if !p.config.Enabled {
		return nil
	}

	providers, ok := raw["providers"].(map[string]interface{})
	if !ok {
		return fmt.Errorf("media_link_chips.providers must be a map of provider tables")
	}
	names := make([]string, 0, len(providers))
	for name := range providers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		provider, err := parseMediaLinkChipProvider(name, providers[name])
		if err != nil {
			return err
		}
		p.config.Providers = append(p.config.Providers, provider)
	}
	return nil
}

func parseMediaLinkChipProvider(name string, raw interface{}) (MediaLinkChipProvider, error) {
	providerRaw, ok := raw.(map[string]interface{})
	if !ok {
		return MediaLinkChipProvider{}, fmt.Errorf("media_link_chips provider %q must be a table", name)
	}
	host, hostOK := providerRaw["host"].(string)
	label, labelOK := providerRaw["label"].(string)
	if !hostOK {
		return MediaLinkChipProvider{}, fmt.Errorf("media_link_chips provider %q requires a string host", name)
	}
	if !labelOK {
		return MediaLinkChipProvider{}, fmt.Errorf("media_link_chips provider %q requires a string label", name)
	}
	host = strings.ToLower(strings.TrimSpace(host))
	label = strings.TrimSpace(label)
	if !validMediaLinkChipHost(host) {
		return MediaLinkChipProvider{}, fmt.Errorf("media_link_chips provider %q has an invalid canonical host", name)
	}
	if label == "" {
		return MediaLinkChipProvider{}, fmt.Errorf("media_link_chips provider %q requires a label", name)
	}
	paths := parseStringSlice(providerRaw["paths"])
	routes := parseStringSlice(providerRaw["routes"])
	if len(paths) == 0 && len(routes) == 0 {
		return MediaLinkChipProvider{}, fmt.Errorf("media_link_chips provider %q requires at least one path or route", name)
	}
	for i, path := range paths {
		paths[i] = strings.TrimSpace(path)
		if !validMediaLinkChipPath(paths[i]) {
			return MediaLinkChipProvider{}, fmt.Errorf("media_link_chips provider %q has an invalid path %q", name, path)
		}
	}
	for i, route := range routes {
		routes[i] = strings.TrimSpace(route)
		if !validMediaLinkChipRoute(routes[i]) {
			return MediaLinkChipProvider{}, fmt.Errorf("media_link_chips provider %q has an invalid route %q", name, route)
		}
	}
	return MediaLinkChipProvider{
		Name: strings.TrimSpace(name), Host: host, Label: label, Paths: paths, Routes: routes,
	}, nil
}

func validMediaLinkChipHost(host string) bool {
	if host == "" || strings.HasSuffix(host, ".") || strings.ContainsAny(host, ":/@?#\\") {
		return false
	}
	u, err := url.Parse("https://" + host)
	return err == nil && u.Hostname() == host && u.Port() == "" && u.Path == "" && u.User == nil
}

func validMediaLinkChipPath(path string) bool {
	return strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") && !strings.ContainsAny(path, "?#\\")
}

func validMediaLinkChipRoute(route string) bool {
	if !validMediaLinkChipPath(route) {
		return false
	}
	for _, marker := range []string{mediaLinkChipHex16, mediaLinkChipHex16To32} {
		before, after, found := strings.Cut(route, marker)
		if !found {
			continue
		}
		if strings.Count(route, marker) != 1 {
			return false
		}
		return !strings.ContainsAny(before+after, "{}") &&
			strings.HasSuffix(before, "/") &&
			(after == "" || strings.HasPrefix(after, "/"))
	}
	return !strings.ContainsAny(route, "{}")
}

// Render adds data attributes to links that match an explicitly configured
// canonical host and route. Posts then carry the same chips into feed excerpts.
func (p *MediaLinkChipsPlugin) Render(m *lifecycle.Manager) error {
	if !p.config.Enabled || len(p.config.Providers) == 0 {
		return nil
	}
	posts := m.FilterPosts(func(post *models.Post) bool {
		return !post.Skip && !post.Private && strings.Contains(post.ArticleHTML, "<a")
	})
	return m.ProcessPostsSliceConcurrently(posts, func(post *models.Post) error {
		post.ArticleHTML = p.annotateHTML(post.ArticleHTML)
		return nil
	})
}

func (p *MediaLinkChipsPlugin) annotateHTML(source string) string {
	var output strings.Builder
	output.Grow(len(source) + 64)
	tokenizer := nethtml.NewTokenizer(strings.NewReader(source))
	inputOffset := 0
	for {
		tokenType := tokenizer.Next()
		raw := tokenizer.Raw()
		tokenStart := inputOffset
		tokenEnd := tokenStart + len(raw)
		if tokenEnd > len(source) {
			return source
		}
		output.WriteString(source[inputOffset:tokenStart])
		tag := source[tokenStart:tokenEnd]
		if tokenType == nethtml.StartTagToken || tokenType == nethtml.SelfClosingTagToken {
			parsed := tokenizer.Token()
			if strings.EqualFold(parsed.Data, "a") {
				tag = p.annotateAnchor(tag, parsed, tokenType == nethtml.SelfClosingTagToken)
			}
		}
		output.WriteString(tag)
		inputOffset = tokenEnd
		if tokenType == nethtml.ErrorToken {
			if !errors.Is(tokenizer.Err(), io.EOF) {
				return source
			}
			output.WriteString(source[inputOffset:])
			return output.String()
		}
	}
}

func (p *MediaLinkChipsPlugin) annotateAnchor(raw string, parsed nethtml.Token, selfClosing bool) string {
	href := ""
	hrefCount := 0
	hasChipAttributes := false
	for _, attr := range parsed.Attr {
		key := strings.ToLower(attr.Key)
		switch key {
		case pageStyleHref:
			href = attr.Val
			hrefCount++
		case "data-media-link-chip", "data-media-link-chip-label":
			hasChipAttributes = true
		}
	}
	var provider MediaLinkChipProvider
	matched := false
	if hrefCount == 1 && href != "" {
		provider, matched = p.providerForURL(href)
	}
	if !matched || hasChipAttributes {
		return raw
	}

	var rebuilt strings.Builder
	rebuilt.WriteString("<a")
	for _, attr := range parsed.Attr {
		rebuilt.WriteByte(' ')
		rebuilt.WriteString(attr.Key)
		rebuilt.WriteString(`="`)
		rebuilt.WriteString(html.EscapeString(attr.Val))
		rebuilt.WriteByte('"')
	}
	rebuilt.WriteString(` data-media-link-chip="`)
	rebuilt.WriteString(html.EscapeString(provider.Name))
	rebuilt.WriteString(`" data-media-link-chip-label="`)
	rebuilt.WriteString(html.EscapeString(provider.Label))
	rebuilt.WriteByte('"')
	if selfClosing {
		rebuilt.WriteString(" />")
	} else {
		rebuilt.WriteByte('>')
	}
	return rebuilt.String()
}

func (p *MediaLinkChipsPlugin) providerForURL(raw string) (MediaLinkChipProvider, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != schemeHTTPS || u.Host == "" || u.User != nil {
		return MediaLinkChipProvider{}, false
	}
	if port := u.Port(); port != "" && port != "443" {
		return MediaLinkChipProvider{}, false
	}
	host := strings.ToLower(u.Hostname())
	if u.EscapedPath() != u.Path {
		return MediaLinkChipProvider{}, false
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." {
			return MediaLinkChipProvider{}, false
		}
	}
	path := u.EscapedPath()
	for _, provider := range p.config.Providers {
		if host != provider.Host {
			continue
		}
		for _, prefix := range provider.Paths {
			if mediaLinkChipPathMatches(path, prefix) {
				return provider, true
			}
		}
		for _, route := range provider.Routes {
			if mediaLinkChipRouteMatches(path, route) {
				return provider, true
			}
		}
	}
	return MediaLinkChipProvider{}, false
}

func mediaLinkChipRouteMatches(path, route string) bool {
	for _, marker := range []string{"{hex16}", "{hex16-32}"} {
		index := strings.Index(route, marker)
		if index < 0 {
			continue
		}
		prefix := route[:index]
		suffix := route[index+len(marker):]
		if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, suffix) || len(path) < len(prefix)+len(suffix) {
			return false
		}
		id := path[len(prefix) : len(path)-len(suffix)]
		if strings.Contains(id, "/") || !isHexMediaLinkChipID(id, marker == "{hex16}") {
			return false
		}
		return true
	}
	return path == route
}

func isHexMediaLinkChipID(id string, exactly16 bool) bool {
	if (exactly16 && len(id) != 16) || (!exactly16 && (len(id) < 16 || len(id) > 32)) {
		return false
	}
	for _, char := range id {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	return true
}

func mediaLinkChipPathMatches(path, prefix string) bool {
	if strings.HasSuffix(prefix, "/") {
		return strings.HasPrefix(path, prefix)
	}
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

var (
	_ lifecycle.Plugin          = (*MediaLinkChipsPlugin)(nil)
	_ lifecycle.ConfigurePlugin = (*MediaLinkChipsPlugin)(nil)
	_ lifecycle.RenderPlugin    = (*MediaLinkChipsPlugin)(nil)
	_ lifecycle.PriorityPlugin  = (*MediaLinkChipsPlugin)(nil)
)
