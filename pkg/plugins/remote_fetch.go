package plugins

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Build-time remote fetch defaults shared by plugins that resolve remote
// metadata (embeds, link_avatars). See spec/spec/EMBEDS.md and
// spec/spec/LINK_AVATARS.md for the user-visible contract.
const (
	// defaultNegativeCacheTTLSeconds is how long a failed remote lookup is
	// remembered before the build tries the network again (1 day).
	defaultNegativeCacheTTLSeconds = 24 * 60 * 60

	// defaultTransientNegativeCacheTTLSeconds is how long a transient
	// failure (timeout, transport error, 408, 429, 5xx) is remembered (1 hour).
	defaultTransientNegativeCacheTTLSeconds = 60 * 60

	// headerAccept is the HTTP Accept header name.
	headerAccept = "Accept"

	// remoteFetchUserAgent identifies markata-go to remote servers.
	remoteFetchUserAgent = "markata-go/1.0 (+https://github.com/WaylonWalker/markata)"
)

// errPlaceholderHost reports a URL whose host can never be a real server,
// such as "https://url/" or example.com. No request is made for it.
var errPlaceholderHost = errors.New("placeholder host is not fetched")

// errPrivateAddress reports a connection refused by the remote dial guard:
// the resolved address is loopback, private, link-local, unique-local, or
// unspecified. It is a permanent failure and is never retried.
var errPrivateAddress = errors.New("remote fetch to a private or local address is not allowed")

// remoteDialGuard rejects connections to non-public addresses after DNS
// resolution, so a hostname that resolves (or rebinds) to an internal
// address cannot be reached. Every new connection is checked, including
// those opened while following redirects. The zero value blocks private
// addresses; AllowPrivate is set only from an explicit config flag.
type remoteDialGuard struct {
	allowPrivate atomic.Bool
}

// SetAllowPrivate turns the private-address check off (true) or on.
func (g *remoteDialGuard) SetAllowPrivate(allow bool) {
	if g != nil {
		g.allowPrivate.Store(allow)
	}
}

// control is a net.Dialer Control hook. address is the resolved ip:port.
func (g *remoteDialGuard) control(_, address string, _ syscall.RawConn) error {
	if g != nil && g.allowPrivate.Load() {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", errPrivateAddress, address)
	}
	ip := net.ParseIP(host)
	if ip == nil || isNonPublicIP(ip) {
		return fmt.Errorf("%w: %s", errPrivateAddress, address)
	}
	return nil
}

// isNonPublicIP reports loopback, private (RFC 1918 and IPv6 unique local),
// link-local, multicast, and unspecified addresses.
func isNonPublicIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}

// newGuardedHTTPClient returns a client for build-time remote fetches whose
// direct connections pass through guard. Connections to a configured
// HTTP(S) proxy are allowed; the proxy then resolves the target itself.
func newGuardedHTTPClient(timeout time.Duration, guard *remoteDialGuard) *http.Client {
	base, ok := http.DefaultTransport.(*http.Transport)
	var transport *http.Transport
	if ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	guarded := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, Control: guard.control}
	direct := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	proxies := proxyDialAddresses()
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if proxies[address] {
			return direct.DialContext(ctx, network, address)
		}
		return guarded.DialContext(ctx, network, address)
	}
	return &http.Client{Timeout: timeout, Transport: transport}
}

// proxyDialAddresses returns the host:port of HTTP(S) proxies configured in
// the environment.
func proxyDialAddresses() map[string]bool {
	addresses := map[string]bool{}
	for _, key := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Hostname() == "" {
			continue
		}
		port := parsed.Port()
		if port == "" {
			port = "80"
			if parsed.Scheme == schemeHTTPS {
				port = "443"
			}
		}
		addresses[net.JoinHostPort(parsed.Hostname(), port)] = true
	}
	return addresses
}

// remoteStatusError is a non-success HTTP status from a remote fetch.
type remoteStatusError struct {
	Status int
}

func (e *remoteStatusError) Error() string {
	return fmt.Sprintf("remote request failed: %d %s", e.Status, http.StatusText(e.Status))
}

// isTransientStatus reports whether a status may change on a later build:
// 408, 429, and 5xx.
func isTransientStatus(status int) bool {
	return status >= http.StatusInternalServerError || status == http.StatusRequestTimeout || status == http.StatusTooManyRequests
}

// isTransientRemoteError reports whether a failed fetch may succeed on a
// later build: transport errors, timeouts, and 408/429/5xx statuses. A
// 4xx status, the private-address guard, a placeholder host, and malformed
// responses are permanent.
func isTransientRemoteError(err error) bool {
	if err == nil || errors.Is(err, errPrivateAddress) || errors.Is(err, errPlaceholderHost) {
		return false
	}
	var statusErr *remoteStatusError
	if errors.As(err, &statusErr) {
		return isTransientStatus(statusErr.Status)
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

// remoteRetryPolicy controls retries for transient remote failures.
// Attempts counts the first request, so Attempts=3 means up to two retries.
type remoteRetryPolicy struct {
	Attempts  int
	BaseDelay time.Duration
	MaxDelay  time.Duration
}

// defaultRemoteRetryPolicy retries fast transient failures (HTTP 429, 502,
// 503, 504, and dropped connections) twice with exponential backoff and
// jitter. Timeouts are not retried, so one URL never costs more than about
// one configured timeout.
var defaultRemoteRetryPolicy = remoteRetryPolicy{
	Attempts:  3,
	BaseDelay: 250 * time.Millisecond,
	MaxDelay:  2 * time.Second,
}

// isRetryableStatus reports whether an HTTP status is a transient failure
// worth retrying after a backoff.
func isRetryableStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// isRetryableNetError reports whether a transport error is a fast transient
// failure. Timeouts, cancellations, refused connections, and unknown hosts
// are permanent for the purposes of a build and are not retried.
func isRetryableNetError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return false
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return dnsErr.IsTemporary && !dnsErr.IsNotFound
	}
	return errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNABORTED) ||
		errors.Is(err, syscall.EPIPE)
}

// backoff returns the delay before retry number attempt (1-based).
func (p remoteRetryPolicy) backoff(attempt int, resp *http.Response) time.Duration {
	if resp != nil {
		if seconds, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && seconds >= 0 {
			delay := time.Duration(seconds) * time.Second
			if p.MaxDelay > 0 && delay > p.MaxDelay {
				delay = p.MaxDelay
			}
			return delay
		}
	}
	delay := p.BaseDelay << (attempt - 1)
	if p.MaxDelay > 0 && delay > p.MaxDelay {
		delay = p.MaxDelay
	}
	if half := int64(delay / 2); half > 0 {
		delay += time.Duration(rand.Int64N(half)) //nolint:gosec // jitter does not need a CSPRNG
	}
	return delay
}

// doRemoteGET performs a GET request with retries for transient failures.
// headers are applied to every attempt. The caller owns the returned
// response body. A non-retryable or final status is returned as a response,
// not an error, so callers keep their own status handling.
func doRemoteGET(client *http.Client, rawURL string, headers map[string]string, policy remoteRetryPolicy) (*http.Response, error) {
	attempts := policy.Attempts
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, rawURL, http.NoBody)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", remoteFetchUserAgent)
		for key, value := range headers {
			req.Header.Set(key, value)
		}

		resp, err := client.Do(req)
		final := attempt == attempts
		switch {
		case err != nil:
			lastErr = err
			if final || !isRetryableNetError(err) {
				return nil, err
			}
			time.Sleep(policy.backoff(attempt, nil))
		case isRetryableStatus(resp.StatusCode) && !final:
			delay := policy.backoff(attempt, resp)
			//nolint:errcheck // drain so the connection can be reused; failures only cost reuse
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
			resp.Body.Close()
			time.Sleep(delay)
		default:
			return resp, nil
		}
	}
	return nil, lastErr
}

// hostRunStat summarizes the items run for one host key.
type hostRunStat struct {
	Key     string
	Items   int
	Elapsed time.Duration // first start to last finish for the key
}

// runHostLimited calls fn once for every item, with at most concurrency calls
// running in total and at most perHost calls running for items that share a
// host key. Each host key gets its own small set of workers, so a host with
// many items never blocks the global slots that other hosts could use.
// It returns after every call has finished, with per-host statistics sorted
// by elapsed time, longest first.
func runHostLimited(items []string, hostKey func(string) string, concurrency, perHost int, fn func(string)) []hostRunStat {
	if len(items) == 0 {
		return nil
	}
	if concurrency < 1 {
		concurrency = 1
	}
	if perHost < 1 {
		perHost = 1
	}

	groups := make(map[string][]string)
	order := make([]string, 0)
	for _, item := range items {
		key := hostKey(item)
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], item)
	}

	global := make(chan struct{}, concurrency)
	stats := make([]hostRunStat, len(order))
	var wg sync.WaitGroup
	for index, key := range order {
		group := groups[key]
		queue := make(chan string, len(group))
		for _, item := range group {
			queue <- item
		}
		close(queue)

		workers := perHost
		if workers > len(group) {
			workers = len(group)
		}
		var mu sync.Mutex
		var first, last time.Time
		stats[index] = hostRunStat{Key: key, Items: len(group)}
		stat := &stats[index]
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for item := range queue {
					global <- struct{}{} // Acquire
					started := time.Now()
					fn(item)
					finished := time.Now()
					<-global // Release
					mu.Lock()
					if first.IsZero() || started.Before(first) {
						first = started
					}
					if finished.After(last) {
						last = finished
					}
					stat.Elapsed = last.Sub(first)
					mu.Unlock()
				}
			}()
		}
	}
	wg.Wait()
	sort.Slice(stats, func(i, j int) bool { return stats[i].Elapsed > stats[j].Elapsed })
	return stats
}

// formatHostRunStats renders the slowest host keys for a debug log line.
func formatHostRunStats(stats []hostRunStat, limit int) string {
	parts := make([]string, 0, limit)
	for i := 0; i < len(stats) && i < limit; i++ {
		parts = append(parts, fmt.Sprintf("%s=%d/%s", stats[i].Key, stats[i].Items, stats[i].Elapsed.Round(time.Millisecond)))
	}
	return strings.Join(parts, " ")
}

// remoteHostKey returns the rate-limiting key for a URL: its lower-case
// hostname without a leading "www.".
func remoteHostKey(host string) string {
	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	return strings.TrimPrefix(host, "www.")
}

// isPlaceholderHost reports whether host can never be a real remote server:
// an empty host, a single-label name other than localhost (for example the
// "url" in "https://url/"), a malformed label, or a name reserved for
// documentation and testing by RFC 2606 and RFC 6761 (example.com,
// example.net, example.org, and the .example, .invalid, and .test TLDs).
// IP literals and localhost are not placeholders.
func isPlaceholderHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if host == "" {
		return true
	}
	if net.ParseIP(host) != nil {
		return false
	}
	if host == localhostHostname || strings.HasSuffix(host, "."+localhostHostname) {
		return false
	}
	if len(host) > 253 {
		return true
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return true
	}
	for _, label := range labels {
		if !isValidHostLabel(label) {
			return true
		}
	}
	switch labels[len(labels)-1] {
	case "example", "invalid", "test":
		return true
	}
	registrable := strings.Join(labels[len(labels)-2:], ".")
	switch registrable {
	case "example.com", "example.net", "example.org":
		return true
	}
	return false
}

func isValidHostLabel(label string) bool {
	if label == "" || len(label) > 63 {
		return false
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for i := 0; i < len(label); i++ {
		c := label[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c >= 0x80:
			// 0x80 and up: internationalized labels before punycode conversion.
		default:
			return false
		}
	}
	return true
}
