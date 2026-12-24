package plugins

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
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

	// headerAccept is the HTTP Accept header name.
	headerAccept = "Accept"

	// remoteFetchUserAgent identifies markata-go to remote servers.
	remoteFetchUserAgent = "markata-go/1.0 (+https://github.com/WaylonWalker/markata)"
)

// errPlaceholderHost reports a URL whose host can never be a real server,
// such as "https://url/" or example.com. No request is made for it.
var errPlaceholderHost = errors.New("placeholder host is not fetched")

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
