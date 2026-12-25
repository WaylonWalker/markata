package plugins

import (
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/WaylonWalker/markata/pkg/logging"
	"github.com/WaylonWalker/markata/pkg/models"
)

// Default remote fetch limits for external embed metadata.
const (
	defaultEmbedsFetchConcurrency = 32
	defaultEmbedsFetchPerHost     = 8
)

// memoizedMetadata resolves one URL at most once per Transform.
type memoizedMetadata struct {
	once     sync.Once
	metadata *OGMetadata
}

// fetchExternalMetadata resolves external metadata using the configured
// strategy. During Transform each URL is resolved at most once, and every
// caller receives its own copy of the result.
func (p *EmbedsPlugin) fetchExternalMetadata(rawURL string) *OGMetadata {
	memo := p.memo.Load()
	if memo == nil {
		return p.resolveExternalMetadataUncached(rawURL)
	}
	value, _ := memo.LoadOrStore(rawURL, &memoizedMetadata{})
	entry, ok := value.(*memoizedMetadata)
	if !ok {
		return p.resolveExternalMetadataUncached(rawURL)
	}
	entry.once.Do(func() {
		entry.metadata = p.resolveExternalMetadataUncached(rawURL)
		// Page HTML is only shared between oEmbed discovery and Open Graph
		// parsing of the same URL. Drop it once the URL is resolved so a
		// build never holds every fetched page in memory.
		p.pageHTML.Delete(rawURL)
		if resolved, ok := hackerNewsURLCache.Load(rawURL); ok {
			p.pageHTML.Delete(resolved)
		}
	})
	if entry.metadata == nil {
		return nil
	}
	clone := *entry.metadata
	return &clone
}

// prefetchExternalMetadata resolves the external URLs referenced by posts
// with at most fetch_concurrency requests in flight overall and at most
// fetch_per_host for one host. Results land in the Transform memo, so the
// per-post rewrite never waits on the network serially.
func (p *EmbedsPlugin) prefetchExternalMetadata(posts []*models.Post) {
	if p.memo.Load() == nil {
		return
	}
	urls := collectExternalEmbedURLs(posts)
	if len(urls) == 0 {
		return
	}
	started := time.Now()
	stats := runHostLimited(urls, embedURLHostKey, p.fetchConcurrency(), p.fetchPerHost(), func(rawURL string) {
		p.fetchExternalMetadata(rawURL)
	})
	logging.Component("embeds").Phase("transform").Level("debug").Printf(
		"prefetch: urls=%d hosts=%d duration=%s slowest=%s",
		len(urls), len(stats), time.Since(started).Round(time.Millisecond), formatHostRunStats(stats, 5))
}

func (p *EmbedsPlugin) fetchConcurrency() int {
	if p.config.FetchConcurrency > 0 {
		return p.config.FetchConcurrency
	}
	return defaultEmbedsFetchConcurrency
}

func (p *EmbedsPlugin) fetchPerHost() int {
	if p.config.FetchPerHost > 0 {
		return p.config.FetchPerHost
	}
	return defaultEmbedsFetchPerHost
}

func embedURLHostKey(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return remoteHostKey(parsed.Hostname())
}

// collectExternalEmbedURLs returns the unique external embed URLs, outside
// code, plus link-post destinations, in first-seen order. The URLs are the
// raw values that processExternalEmbedsInText passes to fetchExternalMetadata.
func collectExternalEmbedURLs(posts []*models.Post) []string {
	seen := make(map[string]struct{})
	var urls []string
	add := func(rawURL string) {
		rawURL = strings.TrimSpace(rawURL)
		if rawURL == "" {
			return
		}
		if _, ok := seen[rawURL]; ok {
			return
		}
		parsed, err := url.Parse(rawURL)
		if err != nil || (parsed.Scheme != schemeHTTP && parsed.Scheme != schemeHTTPS) {
			return
		}
		seen[rawURL] = struct{}{}
		urls = append(urls, rawURL)
	}

	for _, post := range posts {
		if post == nil {
			continue
		}
		if destination := linkPostDestination(post); destination != "" && !hasAuthoredLinkPostEmbed(post.Content, destination) {
			add(destination)
		}
		if post.Content == "" {
			continue
		}
		text := stripMarkdownCode(post.Content)
		for _, match := range embedBracketRegex.FindAllStringSubmatch(text, -1) {
			add(match[1])
		}
		for _, match := range externalEmbedWithOptionsRegex.FindAllStringSubmatch(text, -1) {
			add(match[1])
		}
		for _, match := range externalEmbedRegex.FindAllStringSubmatch(text, -1) {
			rawURL := match[1]
			if strings.Contains(rawURL, "|") {
				// Handled by externalEmbedWithOptionsRegex above.
				continue
			}
			add(rawURL)
		}
		for _, match := range externalObsidianEmbedRegex.FindAllStringSubmatch(text, -1) {
			add(match[1])
		}
	}
	return urls
}
