package plugins

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/WaylonWalker/markata/pkg/logging"
	"github.com/WaylonWalker/markata/pkg/models"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Link avatar icon cache defaults.
const (
	defaultLinkAvatarsCacheDir         = models.DefaultLinkAvatarsCacheDir
	defaultLinkAvatarsCacheTTLSeconds  = 30 * 24 * 60 * 60
	defaultLinkAvatarsFetchConcurrency = 16
	defaultLinkAvatarsFetchPerHost     = 8
)

// linkAvatarIconExts lists the icon file extensions in lookup order. SVG is
// not accepted: an SVG served from the site origin can run script when its
// URL is opened directly.
var linkAvatarIconExts = []string{linkAvatarIconExtICO, extPNG, linkAvatarIconExtGIF, extJPG, linkAvatarIconExtWEBP}

// linkAvatarMaxIconBytes is the largest icon accepted. A larger response
// is rejected, not truncated.
const linkAvatarMaxIconBytes = 1 << 20

// Permanent icon response failures.
var (
	errLinkAvatarNotImage = errors.New("favicon response is not an ICO, PNG, GIF, JPEG, or WebP image")
	errLinkAvatarTooLarge = errors.New("favicon response exceeds 1 MiB")
)

// sniffIconExtension returns the file extension for icon bytes whose
// content, not their declared type, is a supported raster image.
func sniffIconExtension(data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	switch http.DetectContentType(data) {
	case "image/x-icon", "image/vnd.microsoft.icon":
		return linkAvatarIconExtICO, true
	case "image/png":
		return extPNG, true
	case "image/gif":
		return linkAvatarIconExtGIF, true
	case "image/jpeg":
		return extJPG, true
	case "image/webp":
		return linkAvatarIconExtWEBP, true
	default:
		return "", false
	}
}

// isAcceptedIconFile reports whether fileName has a supported extension and
// its bytes are an image of that type.
func isAcceptedIconFile(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	ext, ok := sniffIconExtension(data)
	return ok && strings.EqualFold(ext, filepath.Ext(path))
}

func hasAcceptedIconExt(fileName string) bool {
	ext := filepath.Ext(fileName)
	for _, accepted := range linkAvatarIconExts {
		if ext == accepted {
			return true
		}
	}
	return false
}

// Icon lookup failures. A permanent failure (the favicon service answered
// 4xx: it has no icon for the host) lets the rewritten post HTML be cached
// as final. A transient failure (network error, timeout, 408, 429, 5xx, or
// an open circuit) does not, so the post is re-resolved on the next build.
var (
	errLinkAvatarCachedMiss   = errors.New("favicon request failed recently")
	errLinkAvatarTransient    = errors.New("favicon request failed transiently")
	errLinkAvatarCircuitOpen  = errors.New("favicon service unreachable in this build")
	linkAvatarTransientMarker = []byte("transient\n")
	linkAvatarMissingMarker   = []byte("missing\n")
)

// linkAvatarCircuitThreshold is how many consecutive transport failures
// (no HTTP response) against one favicon service host open its circuit for
// the rest of the build. An offline build therefore makes a few requests
// instead of one per link host.
const linkAvatarCircuitThreshold = 3

// isTransientIconError reports whether an icon lookup failure may succeed
// on a later build.
func isTransientIconError(err error) bool {
	return errors.Is(err, errLinkAvatarTransient) || errors.Is(err, errLinkAvatarCircuitOpen)
}

// iconCircuits tracks consecutive transport failures per favicon service
// host for one Render.
type iconCircuits struct {
	mu          sync.Mutex
	consecutive map[string]int
	open        map[string]bool
}

func newIconCircuits() *iconCircuits {
	return &iconCircuits{consecutive: map[string]int{}, open: map[string]bool{}}
}

func (c *iconCircuits) isOpen(host string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.open[host]
}

// record notes a request outcome. responded is true when the service sent
// any HTTP response.
func (c *iconCircuits) record(host string, responded bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if responded {
		c.consecutive[host] = 0
		return
	}
	c.consecutive[host]++
	if c.consecutive[host] >= linkAvatarCircuitThreshold && !c.open[host] {
		c.open[host] = true
		logging.Component("link_avatars").Phase("render").Printf(
			"favicon service %s unreachable after %d failures; skipping remaining icon downloads this build", host, c.consecutive[host])
	}
}

// linkAvatarIcons resolves one icon per link host for a single Render.
// Icons are kept in the persistent cache directory and copied into the
// output assets directory only when the output copy is missing or differs.
type linkAvatarIcons struct {
	plugin    *LinkAvatarsPlugin
	assetsDir string
	entries   sync.Map // hostname -> *linkAvatarIconEntry
	circuits  *iconCircuits
	published map[string]bool // restore: icon file name -> available in output
}

type linkAvatarIconEntry struct {
	once     sync.Once
	fileName string
	err      error
}

func newLinkAvatarIcons(plugin *LinkAvatarsPlugin, assetsDir string) *linkAvatarIcons {
	return &linkAvatarIcons{plugin: plugin, assetsDir: assetsDir, circuits: newIconCircuits(), published: map[string]bool{}}
}

// restoreReferencedIcons makes sure every icon that cached post HTML points
// at exists in the output, copying it from the cache directory when the
// output was deleted. It returns false when an icon is in neither place,
// so the caller re-renders the post instead of restoring broken links.
// It is not safe for concurrent use.
func (i *linkAvatarIcons) restoreReferencedIcons(htmlContent, publicBase string) bool {
	prefix := strings.TrimRight(publicBase, "/") + "/"
	rest := htmlContent
	for {
		index := strings.Index(rest, linkAvatarFaviconAttr)
		if index < 0 {
			return true
		}
		rest = rest[index+len(linkAvatarFaviconAttr):]
		end := strings.IndexByte(rest, '"')
		if end < 0 {
			return false
		}
		value := html.UnescapeString(rest[:end])
		rest = rest[end:]
		if !strings.HasPrefix(value, prefix) {
			continue
		}
		fileName := value[len(prefix):]
		if fileName == "" || strings.ContainsAny(fileName, "/\\") || !hasAcceptedIconExt(fileName) {
			return false
		}
		available, seen := i.published[fileName]
		if !seen {
			available = i.ensurePublished(fileName)
			i.published[fileName] = available
		}
		if !available {
			return false
		}
	}
}

// ensurePublished reports whether fileName is in the output, copying it
// from the cache directory if needed.
func (i *linkAvatarIcons) ensurePublished(fileName string) bool {
	if isAcceptedIconFile(filepath.Join(i.assetsDir, fileName)) {
		return true
	}
	return publishIcon(i.plugin.cacheDir(), i.assetsDir, fileName) == nil
}

// linkAvatarFaviconAttr starts the attribute that records a link's icon URL.
const linkAvatarFaviconAttr = `data-favicon="`

// ensure returns the icon file name for host, downloading it at most once
// per Render. The first origin seen for a host is used for the request.
func (i *linkAvatarIcons) ensure(host, origin string) (string, error) {
	// Key by the sanitized file name stem, so hosts that differ only in
	// case or map to the same name never write the same file concurrently.
	key := sanitizeHost(host)
	if key == "" {
		return "", fmt.Errorf("invalid host %q", host)
	}
	value, _ := i.entries.LoadOrStore(key, &linkAvatarIconEntry{})
	entry, ok := value.(*linkAvatarIconEntry)
	if !ok {
		return "", fmt.Errorf("invalid icon cache entry for %s", host)
	}
	entry.once.Do(func() {
		entry.fileName, entry.err = i.plugin.ensureIconForHost(i.assetsDir, host, origin, i.circuits)
	})
	return entry.fileName, entry.err
}

// prefetch downloads the icons for every external link host in posts with
// at most fetch_concurrency downloads in flight and at most fetch_per_host
// downloads from one favicon service host. Hosts that the HTML rewrite
// later skips (for example links with an ignored class) may be fetched
// into the cache directory, but are never copied into the output.
func (i *linkAvatarIcons) prefetch(posts []*models.Post) {
	origins := i.plugin.collectAvatarOrigins(posts)
	if len(origins) == 0 {
		return
	}
	started := time.Now()
	stats := runHostLimited(origins, i.plugin.faviconRequestHostKey, i.plugin.fetchConcurrency(), i.plugin.fetchPerHost(), func(origin string) {
		parsed, err := url.Parse(origin)
		if err != nil {
			return
		}
		//nolint:errcheck // failures are memoized and handled by the rewrite
		_, _ = i.ensure(parsed.Hostname(), origin)
	})
	logging.Component("link_avatars").Phase("render").Level("debug").Printf(
		"prefetch: hosts=%d duration=%s slowest=%s",
		len(origins), time.Since(started).Round(time.Millisecond), formatHostRunStats(stats, 3))
}

// collectAvatarOrigins returns one origin per unique link host that the
// HTML rewrite can decorate: absolute http(s) <a href> links that are not
// already decorated, do not carry an ignored class, do not wrap an image,
// and pass the host-level skip rules. Selector, ID, and selector-based
// ignore rules are applied later by the rewrite, which also fetches any
// host this pass did not predict.
func (p *LinkAvatarsPlugin) collectAvatarOrigins(posts []*models.Post) []string {
	seen := make(map[string]struct{})
	var origins []string
	for _, post := range posts {
		if post == nil || post.ArticleHTML == "" {
			continue
		}
		for _, link := range p.avatarLinkCandidates(post.ArticleHTML) {
			if _, ok := seen[link.host]; ok {
				continue
			}
			seen[link.host] = struct{}{}
			if p.isIgnoredAvatarHost(link.host, link.origin) {
				continue
			}
			origins = append(origins, link.origin)
		}
	}
	return origins
}

type avatarLinkCandidate struct {
	host   string
	origin string
}

// avatarLinkCandidates tokenizes HTML and returns the <a> links that may
// receive an avatar, in document order.
func (p *LinkAvatarsPlugin) avatarLinkCandidates(content string) []avatarLinkCandidate {
	var links []avatarLinkCandidate
	tokenizer := html.NewTokenizer(strings.NewReader(content))
	var pending *avatarLinkCandidate
	for {
		kind := tokenizer.Next()
		if kind == html.ErrorToken {
			if pending != nil {
				links = append(links, *pending)
			}
			return links
		}
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			token := tokenizer.Token()
			if token.DataAtom == atom.A {
				if pending != nil {
					links = append(links, *pending)
				}
				pending = p.avatarCandidateFromAttrs(token.Attr)
			} else if token.DataAtom == atom.Img || token.DataAtom == atom.Picture {
				pending = nil
			}
			continue
		}
		if kind == html.EndTagToken && pending != nil {
			if name, _ := tokenizer.TagName(); string(name) == "a" {
				links = append(links, *pending)
				pending = nil
			}
		}
	}
}

func (p *LinkAvatarsPlugin) avatarCandidateFromAttrs(attrs []html.Attribute) *avatarLinkCandidate {
	var href string
	for _, attr := range attrs {
		switch attr.Key {
		case pageStyleHref:
			href = attr.Val
		case htmlAttrClass:
			for _, class := range strings.Fields(attr.Val) {
				if class == "has-avatar" {
					return nil
				}
				for _, ignored := range p.config.IgnoreClasses {
					if class == strings.TrimSpace(ignored) {
						return nil
					}
				}
			}
		}
	}
	parsed, err := url.Parse(strings.TrimSpace(href))
	if err != nil || (parsed.Scheme != schemeHTTP && parsed.Scheme != schemeHTTPS) || parsed.Hostname() == "" {
		return nil
	}
	return &avatarLinkCandidate{host: parsed.Hostname(), origin: parsed.Scheme + "://" + parsed.Host}
}

// isIgnoredAvatarHost applies the link-independent ignore rules: same
// origin, local-only hosts, ignore_domains, and ignore_origins.
func (p *LinkAvatarsPlugin) isIgnoredAvatarHost(host, origin string) bool {
	if p.siteOrigin != "" && origin == p.siteOrigin {
		return true
	}
	if isLocalOnlyHost(host) {
		return true
	}
	lowerHost := strings.ToLower(host)
	for _, domain := range p.config.IgnoreDomains {
		domain = strings.ToLower(strings.TrimSpace(domain))
		if domain != "" && (lowerHost == domain || strings.HasSuffix(lowerHost, "."+domain)) {
			return true
		}
	}
	for _, ignoredOrigin := range p.config.IgnoreOrigins {
		if ignoredOrigin = strings.TrimSpace(ignoredOrigin); ignoredOrigin != "" && origin == ignoredOrigin {
			return true
		}
	}
	return false
}

// faviconRequestHostKey returns the host that serves the icon request for
// a link origin, so per-host limits protect the favicon service.
func (p *LinkAvatarsPlugin) faviconRequestHostKey(origin string) string {
	parsed, err := url.Parse(origin)
	if err != nil {
		return ""
	}
	faviconURL, err := p.faviconURL(parsed.Hostname(), origin)
	if err != nil {
		return ""
	}
	request, err := url.Parse(faviconURL)
	if err != nil {
		return ""
	}
	return remoteHostKey(request.Hostname())
}

func (p *LinkAvatarsPlugin) cacheDir() string {
	if dir := strings.TrimSpace(p.config.CacheDir); dir != "" {
		return dir
	}
	return defaultLinkAvatarsCacheDir
}

func (p *LinkAvatarsPlugin) cacheTTL() time.Duration {
	if p.config.CacheTTL > 0 {
		return time.Duration(p.config.CacheTTL) * time.Second
	}
	return defaultLinkAvatarsCacheTTLSeconds * time.Second
}

func (p *LinkAvatarsPlugin) negativeCacheTTL() time.Duration {
	if p.config.NegativeCacheTTL > 0 {
		return time.Duration(p.config.NegativeCacheTTL) * time.Second
	}
	return defaultNegativeCacheTTLSeconds * time.Second
}

func (p *LinkAvatarsPlugin) transientNegativeCacheTTL() time.Duration {
	if p.config.TransientNegativeCacheTTL > 0 {
		return time.Duration(p.config.TransientNegativeCacheTTL) * time.Second
	}
	return defaultTransientNegativeCacheTTLSeconds * time.Second
}

func (p *LinkAvatarsPlugin) fetchConcurrency() int {
	if p.config.FetchConcurrency > 0 {
		return p.config.FetchConcurrency
	}
	return defaultLinkAvatarsFetchConcurrency
}

func (p *LinkAvatarsPlugin) fetchPerHost() int {
	if p.config.FetchPerHost > 0 {
		return p.config.FetchPerHost
	}
	return defaultLinkAvatarsFetchPerHost
}

// ensureIconForHost returns the icon file name for host and makes sure the
// icon exists in assetsDir.
//
// Lookup order:
//  1. A cached icon younger than cache_ttl is copied to the output.
//  2. An icon already in the output from an earlier build is adopted.
//  3. A failure younger than negative_cache_ttl skips the request: an
//     expired cached icon is used if there is one, else an error returns.
//  4. Otherwise the icon is downloaded. A failed download is remembered for
//     negative_cache_ttl, and an expired cached icon is still used
//     (stale-if-error).
func (p *LinkAvatarsPlugin) ensureIconForHost(assetsDir, host, origin string, circuits *iconCircuits) (string, error) {
	safeHost := sanitizeHost(host)
	if safeHost == "" {
		return "", fmt.Errorf("invalid host")
	}
	cacheDir := p.cacheDir()

	cachedName, cachedAge, haveCached := findIconWithAge(cacheDir, safeHost)
	if haveCached && !isAcceptedIconFile(filepath.Join(cacheDir, cachedName)) {
		// Not an image of its declared type (for example HTML cached by an
		// older version): drop it and download again.
		_ = os.Remove(filepath.Join(cacheDir, cachedName))
		haveCached = false
	}
	if haveCached && cachedAge < p.cacheTTL() {
		return cachedName, publishIcon(cacheDir, assetsDir, cachedName)
	}
	if !haveCached {
		if outputName, outputAge, ok := findIconWithAge(assetsDir, safeHost); ok && outputAge < p.cacheTTL() &&
			isAcceptedIconFile(filepath.Join(assetsDir, outputName)) {
			adoptIcon(assetsDir, cacheDir, outputName)
			return outputName, nil
		}
	}
	missPath := filepath.Join(cacheDir, safeHost+linkAvatarMissExt)
	if missAge, ok := fileAge(missPath); ok {
		marker, _ := os.ReadFile(missPath) //nolint:errcheck // an unreadable marker counts as permanent
		transient := bytes.Equal(marker, linkAvatarTransientMarker)
		ttl := p.negativeCacheTTL()
		if transient {
			ttl = p.transientNegativeCacheTTL()
		}
		if missAge < ttl {
			if haveCached {
				// A refresh failed recently; keep serving the expired icon.
				return cachedName, publishIcon(cacheDir, assetsDir, cachedName)
			}
			if transient {
				return "", fmt.Errorf("%w: %w", errLinkAvatarTransient, errLinkAvatarCachedMiss)
			}
			return "", errLinkAvatarCachedMiss
		}
	}

	data, ext, err := p.downloadIcon(host, origin, circuits)
	if err != nil {
		// Remember the failure either way, so the next builds neither
		// retry the download nor drop an expired icon. A request skipped
		// by an open circuit was never tried and is not remembered.
		if !errors.Is(err, errLinkAvatarCircuitOpen) {
			writeIconMiss(cacheDir, safeHost, isTransientIconError(err))
		}
		if haveCached {
			return cachedName, publishIcon(cacheDir, assetsDir, cachedName)
		}
		return "", err
	}

	fileName := safeHost + ext
	if err := storeIcon(cacheDir, safeHost, fileName, data); err != nil {
		// The cache is best effort; still publish the downloaded bytes.
		if writeErr := writeFileIfChanged(filepath.Join(assetsDir, fileName), data); writeErr != nil {
			return "", writeErr
		}
		return fileName, nil
	}
	return fileName, publishIcon(cacheDir, assetsDir, fileName)
}

// downloadIcon fetches the icon bytes and picks a file extension.
// Transport failures, timeouts, and 408/429/5xx responses are wrapped in
// errLinkAvatarTransient.
func (p *LinkAvatarsPlugin) downloadIcon(host, origin string, circuits *iconCircuits) (data []byte, ext string, err error) {
	faviconURL, err := p.faviconURL(host, origin)
	if err != nil {
		return nil, "", err
	}
	serviceHost := ""
	if parsed, parseErr := url.Parse(faviconURL); parseErr == nil {
		serviceHost = remoteHostKey(parsed.Hostname())
	}
	if circuits.isOpen(serviceHost) {
		return nil, "", errLinkAvatarCircuitOpen
	}
	retry := p.retry
	if retry.Attempts == 0 {
		retry = defaultRemoteRetryPolicy
	}
	data, ext, err = p.fetchIcon(faviconURL, retry)
	// Transport failures, 429/5xx, and non-image bodies (for example a
	// captive portal page) count toward the circuit; a 4xx answer or a
	// refused private address does not.
	circuits.record(serviceHost, err == nil || !isTransientIconError(err))
	return data, ext, err
}

// fetchIcon downloads and validates one icon. Only a 2xx response whose
// bytes are an ICO, PNG, GIF, JPEG, or WebP image, at most 1 MiB, is
// accepted. The declared Content-Type is ignored.
func (p *LinkAvatarsPlugin) fetchIcon(faviconURL string, retry remoteRetryPolicy) (data []byte, ext string, err error) {
	resp, err := doRemoteGET(p.client, faviconURL, nil, retry)
	if err != nil {
		if errors.Is(err, errPrivateAddress) {
			return nil, "", err
		}
		return nil, "", fmt.Errorf("%w: %w", errLinkAvatarTransient, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		statusErr := &remoteStatusError{Status: resp.StatusCode}
		if isTransientStatus(resp.StatusCode) {
			return nil, "", fmt.Errorf("%w: %w", errLinkAvatarTransient, statusErr)
		}
		return nil, "", statusErr
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, linkAvatarMaxIconBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", errLinkAvatarTransient, err)
	}
	if len(data) > linkAvatarMaxIconBytes {
		return nil, "", errLinkAvatarTooLarge
	}
	ext, ok := sniffIconExtension(data)
	if !ok {
		// Treated as transient: a captive portal or proxy page now does not
		// mean the service has no icon.
		return nil, "", fmt.Errorf("%w: %w", errLinkAvatarTransient, errLinkAvatarNotImage)
	}
	return data, ext, nil
}

// findIconWithAge returns the first icon file for safeHost in dir and the
// time since it was written.
func findIconWithAge(dir, safeHost string) (string, time.Duration, bool) {
	for _, ext := range linkAvatarIconExts {
		fileName := safeHost + ext
		if age, ok := fileAge(filepath.Join(dir, fileName)); ok {
			return fileName, age, true
		}
	}
	return "", 0, false
}

func fileAge(path string) (time.Duration, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0, false
	}
	age := time.Since(info.ModTime())
	if age < 0 {
		age = 0
	}
	return age, true
}

// storeIcon writes a downloaded icon into the cache directory and removes
// any older icon with another extension and any failure marker.
func storeIcon(cacheDir, safeHost, fileName string, data []byte) error {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(cacheDir, fileName), data); err != nil {
		return err
	}
	for _, ext := range linkAvatarIconExts {
		if other := safeHost + ext; other != fileName {
			_ = os.Remove(filepath.Join(cacheDir, other))
		}
	}
	_ = os.Remove(filepath.Join(cacheDir, safeHost+linkAvatarMissExt))
	return nil
}

// publishIcon copies a cached icon into the output assets directory unless
// the output already holds the same bytes.
func publishIcon(cacheDir, assetsDir, fileName string) error {
	data, err := os.ReadFile(filepath.Join(cacheDir, fileName))
	if err != nil {
		return err
	}
	if ext, ok := sniffIconExtension(data); !ok || ext != filepath.Ext(fileName) {
		return errLinkAvatarNotImage
	}
	return writeFileIfChanged(filepath.Join(assetsDir, fileName), data)
}

// adoptIcon copies an icon written by an earlier build straight into the
// output into the cache directory, keeping its modification time so the
// TTL still counts from the original download. Failures are ignored.
func adoptIcon(assetsDir, cacheDir, fileName string) {
	source := filepath.Join(assetsDir, fileName)
	data, err := os.ReadFile(source)
	if err != nil {
		return
	}
	info, err := os.Stat(source)
	if err != nil {
		return
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return
	}
	target := filepath.Join(cacheDir, fileName)
	if err := writeFileAtomic(target, data); err != nil {
		return
	}
	_ = os.Chtimes(target, info.ModTime(), info.ModTime()) //nolint:errcheck // age falls back to now
}

func writeIconMiss(cacheDir, safeHost string, transient bool) {
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return
	}
	marker := linkAvatarMissingMarker
	if transient {
		marker = linkAvatarTransientMarker
	}
	//nolint:errcheck // the negative cache is best effort
	_ = writeFileAtomic(filepath.Join(cacheDir, safeHost+linkAvatarMissExt), marker)
}

// writeFileIfChanged writes data to path unless path already holds the
// same bytes, so unchanged icons are never rewritten.
func writeFileIfChanged(path string, data []byte) error {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	return os.WriteFile(path, data, 0o644) //nolint:gosec // static assets need world-readable permissions
}

// writeFileAtomic writes a world-readable file atomically (see
// writeFileAtomicMode).
func writeFileAtomic(path string, data []byte) error {
	return writeFileAtomicMode(path, data, 0o644)
}

// writeFileAtomicMode writes data to a temporary file in the same directory
// and renames it over path, so concurrent readers never see a partial file.
func writeFileAtomicMode(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
