package plugins

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fastRetryPolicy keeps retry tests quick while still exercising backoff.
var fastRetryPolicy = remoteRetryPolicy{Attempts: 3, BaseDelay: time.Millisecond, MaxDelay: 5 * time.Millisecond}

// concurrencyTracker records the peak number of concurrent calls overall
// and per key.
type concurrencyTracker struct {
	mu        sync.Mutex
	current   int
	peak      int
	perKey    map[string]int
	peakByKey map[string]int
}

func newConcurrencyTracker() *concurrencyTracker {
	return &concurrencyTracker{perKey: map[string]int{}, peakByKey: map[string]int{}}
}

func (c *concurrencyTracker) enter(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.current++
	c.perKey[key]++
	if c.current > c.peak {
		c.peak = c.current
	}
	if c.perKey[key] > c.peakByKey[key] {
		c.peakByKey[key] = c.perKey[key]
	}
}

func (c *concurrencyTracker) leave(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.current--
	c.perKey[key]--
}

func (c *concurrencyTracker) peaks() (overall int, byKey map[string]int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	byKey = make(map[string]int, len(c.peakByKey))
	for k, v := range c.peakByKey {
		byKey[k] = v
	}
	return c.peak, byKey
}

func TestRunHostLimited_BoundsGlobalAndPerHostConcurrency(t *testing.T) {
	const (
		global  = 4
		perHost = 2
	)
	var items []string
	for _, host := range []string{"a", "b", "c", "d"} {
		for i := 0; i < 6; i++ {
			items = append(items, fmt.Sprintf("%s/%d", host, i))
		}
	}
	hostOf := func(item string) string { return item[:1] }

	tracker := newConcurrencyTracker()
	var calls sync.Map
	var total atomic.Int32
	runHostLimited(items, hostOf, global, perHost, func(item string) {
		if _, dup := calls.LoadOrStore(item, true); dup {
			t.Errorf("item %s processed twice", item)
		}
		total.Add(1)
		tracker.enter(hostOf(item))
		time.Sleep(5 * time.Millisecond)
		tracker.leave(hostOf(item))
	})

	if got := int(total.Load()); got != len(items) {
		t.Fatalf("processed %d items, want %d", got, len(items))
	}
	overall, byHost := tracker.peaks()
	if overall > global {
		t.Errorf("peak concurrency = %d, want <= %d", overall, global)
	}
	for host, peak := range byHost {
		if peak > perHost {
			t.Errorf("peak concurrency for host %s = %d, want <= %d", host, peak, perHost)
		}
	}
}

func TestRunHostLimited_BusyHostDoesNotBlockOtherHosts(t *testing.T) {
	// One host with many slow items and a per-host limit of 1 must not keep
	// the other hosts waiting for global slots.
	items := []string{"slow/1", "slow/2", "slow/3", "slow/4", "fast/1"}
	release := make(chan struct{})
	fastDone := make(chan struct{})
	go func() {
		select {
		case <-fastDone:
		case <-time.After(5 * time.Second):
		}
		close(release)
	}()

	runHostLimited(items, func(item string) string { return item[:4] }, 2, 1, func(item string) {
		if item == "fast/1" {
			close(fastDone)
			return
		}
		<-release
	})

	select {
	case <-fastDone:
	default:
		t.Fatal("fast host item never ran")
	}
}

func TestDoRemoteGET_RetriesTransientStatus(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) < 3 {
			w.Header().Set("Retry-After", "0")
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	resp, err := doRemoteGET(server.Client(), server.URL, nil, fastRetryPolicy)
	if err != nil {
		t.Fatalf("doRemoteGET error: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("requests = %d, want 3", got)
	}
}

func TestDoRemoteGET_ReturnsFinalTransientStatus(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "busy", http.StatusTooManyRequests)
	}))
	defer server.Close()

	resp, err := doRemoteGET(server.Client(), server.URL, nil, fastRetryPolicy)
	if err != nil {
		t.Fatalf("doRemoteGET error: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", resp.StatusCode)
	}
	if got := int(requests.Load()); got != fastRetryPolicy.Attempts {
		t.Fatalf("requests = %d, want %d", got, fastRetryPolicy.Attempts)
	}
}

func TestDoRemoteGET_DoesNotRetryPermanentStatus(t *testing.T) {
	for _, status := range []int{http.StatusNotFound, http.StatusInternalServerError, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				w.WriteHeader(status)
			}))
			defer server.Close()

			resp, err := doRemoteGET(server.Client(), server.URL, nil, fastRetryPolicy)
			if err != nil {
				t.Fatalf("doRemoteGET error: %v", err)
			}
			resp.Body.Close()
			if got := requests.Load(); got != 1 {
				t.Fatalf("requests = %d, want 1", got)
			}
		})
	}
}

func TestDoRemoteGET_DoesNotRetryTimeout(t *testing.T) {
	var requests atomic.Int32
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer server.Close()
	defer close(release)

	client := server.Client()
	client.Timeout = 50 * time.Millisecond
	resp, err := doRemoteGET(client, server.URL, nil, fastRetryPolicy)
	if err == nil {
		resp.Body.Close()
		t.Fatal("expected timeout error")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1 (timeouts are not retried)", got)
	}
}

func TestIsPlaceholderHost(t *testing.T) {
	tests := []struct {
		host string
		want bool
	}{
		{"", true},
		{"url", true},
		{"your-site", true},
		{"example.com", true},
		{"www.example.com", true},
		{"example.org", true},
		{"example.net", true},
		{"site.example", true},
		{"foo.invalid", true},
		{"foo.test", true},
		{"bad_label-.com", true},
		{"-bad.com", true},
		{"a..b", true},
		{"{{url}}", true},
		{"github.com", false},
		{"www.youtube.com", false},
		{"waylonwalker.com.", false},
		{"localhost", false},
		{"app.localhost", false},
		{"127.0.0.1", false},
		{"::1", false},
		{"[::1]", false},
		{"例え.jp", false},
		{"myexample.com", false},
	}
	for _, tt := range tests {
		if got := isPlaceholderHost(tt.host); got != tt.want {
			t.Errorf("isPlaceholderHost(%q) = %t, want %t", tt.host, got, tt.want)
		}
	}
}
