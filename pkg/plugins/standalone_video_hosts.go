package plugins

import (
	"fmt"
	"html"
	"net"
	"net/url"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/idna"

	"github.com/WaylonWalker/markata/pkg/models"
)

// VideoHostSelf is the video host entry that allows same-origin relative URLs
// such as /media/clip.mp4. Quotes keep it distinct from any real host name.
const VideoHostSelf = "'self'"

// videoHostLabel matches one ASCII (IDNA-encoded) DNS label.
var videoHostLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// videoHostPolicy decides which video URLs may become <video> elements in a
// standalone render. A nil policy allows every host (the default behavior).
type videoHostPolicy struct {
	exact      map[string]bool // "host" or "host:port"
	subdomains []string        // ".example.com" entries, stored with the dot
	self       bool
}

// newVideoHostPolicy validates video host entries. A nil slice disables the
// policy; an empty, non-nil slice allows no host. Each entry is a host name or
// IPv4 address with an optional ":port", ".example.com" for subdomains of
// example.com (not example.com itself), or VideoHostSelf. Entries are
// lowercased and IDNA-encoded; anything else is an error.
func newVideoHostPolicy(entries []string) (*videoHostPolicy, error) {
	if entries == nil {
		return nil, nil
	}
	policy := &videoHostPolicy{exact: map[string]bool{}}
	for _, entry := range entries {
		if entry == VideoHostSelf {
			policy.self = true
			continue
		}
		if strings.EqualFold(strings.Trim(entry, `"`), "self") {
			return nil, fmt.Errorf("invalid video host %q: write %s, with single quotes, to allow relative URLs", entry, VideoHostSelf)
		}
		subdomain := strings.HasPrefix(entry, ".")
		host, port, err := splitVideoHostEntry(strings.TrimPrefix(entry, "."))
		if err != nil {
			return nil, fmt.Errorf("invalid video host %q: %w", entry, err)
		}
		if subdomain {
			if port != "" {
				return nil, fmt.Errorf("invalid video host %q: subdomain entries cannot have a port", entry)
			}
			if net.ParseIP(host) != nil {
				return nil, fmt.Errorf("invalid video host %q: an IP address has no subdomains", entry)
			}
			policy.subdomains = append(policy.subdomains, "."+host)
			continue
		}
		policy.exact[joinVideoHostPort(host, port)] = true
	}
	return policy, nil
}

// splitVideoHostEntry parses "host" or "host:port" from an allowlist entry.
func splitVideoHostEntry(entry string) (host, port string, err error) {
	if entry == "" || strings.ContainsAny(entry, "/\\@?#[]*% \t\r\n") {
		return "", "", fmt.Errorf("want a host name such as videos.example.com, without scheme, path or wildcard")
	}
	host = entry
	if i := strings.LastIndexByte(entry, ':'); i >= 0 {
		host, port = entry[:i], entry[i+1:]
		if !validVideoPort(port) {
			return "", "", fmt.Errorf("invalid port %q", port)
		}
	}
	normalized, ok := normalizeVideoHost(host)
	if !ok {
		return "", "", fmt.Errorf("not a valid host name")
	}
	return normalized, canonicalVideoPort(port), nil
}

// normalizeVideoHost lowercases and IDNA-encodes a host the way browsers do
// (UTS #46 lookup mapping), removes one trailing dot, and checks the result is
// a DNS name or IPv4 address.
func normalizeVideoHost(host string) (string, bool) {
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return "", false
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.To4() == nil {
			return "", false // IPv6 literals are not supported
		}
		return ip.String(), true
	}
	ascii, err := idna.Lookup.ToASCII(host)
	if err != nil || ascii == "" || len(ascii) > 253 {
		return "", false
	}
	ascii = strings.ToLower(ascii)
	for _, label := range strings.Split(ascii, ".") {
		if !videoHostLabel.MatchString(label) {
			return "", false
		}
	}
	return ascii, true
}

func validVideoPort(port string) bool {
	if port == "" || len(port) > 5 {
		return false
	}
	n := 0
	for _, c := range port {
		if c < '0' || c > '9' {
			return false
		}
		n = n*10 + int(c-'0')
	}
	return n > 0 && n <= 65535
}

// canonicalVideoPort treats https's default port as no port.
func canonicalVideoPort(port string) string {
	port = strings.TrimLeft(port, "0")
	if port == "443" {
		return ""
	}
	return port
}

func joinVideoHostPort(host, port string) string {
	if port == "" {
		return host
	}
	return host + ":" + port
}

// allows reports whether raw (an authored, unescaped URL) may play as video.
// Absolute URLs must use https, carry no user info, and name an allowed host
// (and port). Relative URLs need VideoHostSelf. URLs that browsers and Go
// could parse differently (backslashes, opaque or scheme-relative forms,
// controls) are never allowed.
func (p *videoHostPolicy) allows(raw string) bool {
	parsed, ok := parseVideoURL(raw)
	if !ok {
		return false
	}
	if parsed.Scheme == "" {
		return p.self && parsed.Host == "" && parsed.User == nil && parsed.Opaque == ""
	}
	if parsed.Scheme != schemeHTTPS || parsed.Opaque != "" || parsed.User != nil || parsed.Host == "" {
		return false
	}
	// Go accepts "https://host:/x" and "https://host:0443/x"; browsers read
	// them as the default port, so compare canonical ports.
	port := parsed.Port()
	if port != "" && !validVideoPort(port) {
		return false
	}
	host, ok := normalizeVideoHost(parsed.Hostname())
	if !ok {
		return false
	}
	port = canonicalVideoPort(port)
	if p.exact[joinVideoHostPort(host, port)] {
		return true
	}
	return port == "" && p.matchesSubdomain(host)
}

// matchesSubdomain reports whether host is below a ".example.com" entry.
func (p *videoHostPolicy) matchesSubdomain(host string) bool {
	for _, suffix := range p.subdomains {
		if strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
			return true
		}
	}
	return false
}

// parseVideoURL normalizes raw as browsers do and parses it. It refuses
// forms that browsers and Go's net/url read differently: backslashes,
// remaining control characters and scheme-relative URLs ("//host/x").
func parseVideoURL(raw string) (*url.URL, bool) {
	value := browserURLForCheck(raw)
	if value == "" || strings.HasPrefix(value, "//") || strings.ContainsRune(value, '\\') ||
		strings.ContainsFunc(value, func(c rune) bool { return c < ' ' || c == 0x7f }) {
		return nil, false
	}
	parsed, err := url.Parse(value)
	return parsed, err == nil
}

// allowsAll reports whether every URL a video loads is allowed.
func (p *videoHostPolicy) allowsAll(sources []string) bool {
	for _, src := range sources {
		if !p.allows(src) {
			return false
		}
	}
	return true
}

// HTML element names the video host policy reads.
const (
	htmlTagImg    = "img"
	htmlTagVideo  = "video"
	htmlTagSource = "source"
	htmlTagTrack  = "track"
)

// applyVideoHostPolicy replaces video media that the policy does not allow
// with plain links. It runs after every standalone transform that can produce
// <video> elements. Markdown images of video files from allowed hosts become
// md-video elements here when md_video is enabled; other video images become
// links. A <video> is kept only if its src and every <source> and <track> src
// are allowed. Other markup is copied unchanged.
func applyVideoHostPolicy(articleHTML string, policy *videoHostPolicy, config *models.Config) string {
	if policy == nil {
		return articleHTML
	}
	lower := strings.ToLower(articleHTML)
	if !strings.Contains(lower, "<"+htmlTagImg) && !strings.Contains(lower, "<"+htmlTagVideo) {
		return articleHTML
	}
	v := videoPolicyWriter{policy: policy, converter: NewMDVideoPlugin(), convertImages: mdVideoEnabled(config),
		post: &models.Post{Extra: map[string]interface{}{}}}
	v.out.Grow(len(articleHTML))
	z := xhtml.NewTokenizer(strings.NewReader(articleHTML))
	for {
		tokenType := z.Next()
		if tokenType == xhtml.ErrorToken {
			return v.out.String()
		}
		raw := string(z.Raw())
		switch tokenType {
		case xhtml.EndTagToken:
			if name, _ := z.TagName(); string(name) == "a" && v.links > 0 {
				v.links--
			}
			v.out.WriteString(raw)
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			v.writeTag(z, tokenType, raw)
		default:
			v.out.WriteString(raw)
		}
	}
}

// videoPolicyWriter carries applyVideoHostPolicy's output and link depth.
type videoPolicyWriter struct {
	policy        *videoHostPolicy
	converter     *MDVideoPlugin
	convertImages bool
	post          *models.Post
	out           strings.Builder
	links         int // open <a> elements; fallback links must not nest
}

// writeTag writes one start tag, applying the policy to <img> and <video>.
func (v *videoPolicyWriter) writeTag(z *xhtml.Tokenizer, tokenType xhtml.TokenType, raw string) {
	token := z.Token()
	switch token.Data {
	case "a":
		if tokenType == xhtml.StartTagToken {
			v.links++
		}
		v.out.WriteString(raw)
	case htmlTagImg:
		src, alt := tokenAttr(token, "src"), tokenAttr(token, "alt")
		switch {
		case !v.convertImages || !v.converter.isVideoURL(src):
			v.out.WriteString(raw)
		case v.policy.allows(src):
			v.out.WriteString(v.converter.buildVideoTag(v.post, html.EscapeString(src), html.EscapeString(alt)))
		default:
			v.out.WriteString(videoFallbackLink(src, alt, v.links > 0))
		}
	case htmlTagVideo:
		block, sources, label := readVideoBlock(z, raw, token)
		if v.policy.allowsAll(sources) {
			v.out.WriteString(block)
		} else {
			v.out.WriteString(videoFallbackLink(sources[0], label, v.links > 0))
		}
	default:
		v.out.WriteString(raw)
	}
}

// readVideoBlock consumes a <video> element through its end tag. It returns
// the element's raw markup, the URLs it loads, and a label for a fallback link.
func readVideoBlock(z *xhtml.Tokenizer, openRaw string, open xhtml.Token) (block string, sources []string, label string) {
	var b strings.Builder
	b.WriteString(openRaw)
	if src := tokenAttr(open, "src"); src != "" {
		sources = append(sources, src)
	}
	label = tokenAttr(open, "aria-label")
	if open.Type == xhtml.SelfClosingTagToken {
		return b.String(), sources, label
	}
	var text strings.Builder
	for {
		tokenType := z.Next()
		if tokenType == xhtml.ErrorToken {
			break
		}
		b.Write(z.Raw())
		if tokenType == xhtml.TextToken {
			text.Write(z.Text())
			continue
		}
		token := z.Token()
		if tokenType == xhtml.EndTagToken && token.Data == htmlTagVideo {
			break
		}
		if token.Data == htmlTagSource || token.Data == htmlTagTrack {
			if src := tokenAttr(token, "src"); src != "" {
				sources = append(sources, src)
			}
		}
	}
	if label == "" {
		label = strings.TrimSpace(text.String())
	}
	if len(sources) == 0 {
		sources = []string{""}
	}
	return b.String(), sources, label
}

// tokenAttr returns an attribute's unescaped value.
func tokenAttr(token xhtml.Token, name string) string {
	for _, attr := range token.Attr {
		if attr.Namespace == "" && attr.Key == name {
			return attr.Val
		}
	}
	return ""
}

// videoFallbackLink renders a disallowed video as a link to its URL, or as
// text when the URL is empty, uses a scheme a safe link may not use, or the
// video is already inside a link (links cannot nest).
func videoFallbackLink(src, label string, insideLink bool) string {
	if label == "" {
		label = src
	}
	if label == "" {
		label = "Video"
	}
	if src == "" || insideLink || !safeAttributeURL(src, false) {
		return `<span class="md-video-link">` + html.EscapeString(label) + `</span>`
	}
	return `<a class="md-video-link" href="` + html.EscapeString(src) + `">` + html.EscapeString(label) + `</a>`
}
