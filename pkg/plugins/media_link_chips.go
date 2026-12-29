package plugins

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

// MediaLinkChipsConfig configures compact labels for links to known services.
type MediaLinkChipsConfig struct {
	Enabled   bool
	Providers []MediaLinkChipProvider
}

// MediaLinkChipProvider describes a canonical host and its user-facing routes.
type MediaLinkChipProvider struct {
	Name  string
	Host  string
	Label string
	Paths []string
}

// MediaLinkChipsPlugin marks matching links in rendered post HTML. It does not
// fetch remote metadata, so the output is deterministic and safe for builds.
type MediaLinkChipsPlugin struct {
	config MediaLinkChipsConfig
}

var mediaLinkChipAnchorOpenRegex = regexp.MustCompile(`<a\s[^>]*>`)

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
		providerRaw, ok := providers[name].(map[string]interface{})
		if !ok {
			return fmt.Errorf("media_link_chips provider %q must be a table", name)
		}
		host, _ := providerRaw["host"].(string)
		label, _ := providerRaw["label"].(string)
		host = strings.ToLower(strings.TrimSpace(host))
		label = strings.TrimSpace(label)
		if !validMediaLinkChipHost(host) {
			return fmt.Errorf("media_link_chips provider %q has an invalid canonical host", name)
		}
		if label == "" {
			return fmt.Errorf("media_link_chips provider %q requires a label", name)
		}
		paths := parseStringSlice(providerRaw["paths"])
		if len(paths) == 0 {
			return fmt.Errorf("media_link_chips provider %q requires at least one path", name)
		}
		for i, path := range paths {
			paths[i] = strings.TrimSpace(path)
			if !validMediaLinkChipPath(paths[i]) {
				return fmt.Errorf("media_link_chips provider %q has an invalid path %q", name, path)
			}
		}
		p.config.Providers = append(p.config.Providers, MediaLinkChipProvider{
			Name: strings.TrimSpace(name), Host: host, Label: label, Paths: paths,
		})
	}
	return nil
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
		post.ArticleHTML = mediaLinkChipAnchorOpenRegex.ReplaceAllStringFunc(post.ArticleHTML, p.annotateTag)
		return nil
	})
}

func (p *MediaLinkChipsPlugin) annotateTag(tag string) string {
	attrs := parseAnchorAttrs(tag)
	if attrs["href"] == "" || attrs["data-media-link-chip"] != "" {
		return tag
	}
	provider, ok := p.providerForURL(attrs["href"])
	if !ok {
		return tag
	}
	end := len(tag) - 1
	if strings.HasSuffix(tag, "/>") {
		end = len(tag) - 2
	}
	return tag[:end] + ` data-media-link-chip="` + html.EscapeString(provider.Name) +
		`" data-media-link-chip-label="` + html.EscapeString(provider.Label) + `"` + tag[end:]
}

func (p *MediaLinkChipsPlugin) providerForURL(raw string) (MediaLinkChipProvider, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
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
	}
	return MediaLinkChipProvider{}, false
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
