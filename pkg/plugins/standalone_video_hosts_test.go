package plugins

import (
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

func mustVideoHostPolicy(t *testing.T, entries ...string) *videoHostPolicy {
	t.Helper()
	if entries == nil {
		entries = []string{}
	}
	policy, err := newVideoHostPolicy(entries)
	if err != nil {
		t.Fatalf("newVideoHostPolicy(%q) error = %v", entries, err)
	}
	return policy
}

func TestNewVideoHostPolicy_ValidatesEntries(t *testing.T) {
	if policy, err := newVideoHostPolicy(nil); policy != nil || err != nil {
		t.Fatalf("nil entries = %v, %v; want no policy", policy, err)
	}
	if policy, err := newVideoHostPolicy([]string{}); policy == nil || err != nil {
		t.Fatalf("empty entries = %v, %v; want a deny-all policy", policy, err)
	}
	for _, entry := range []string{
		"videos.example.com", "VIDEOS.Example.COM", "videos.example.com.", ".example.com",
		"media.example.com:8443", "localhost", "10.0.0.5", "10.0.0.5:8443", "bücher.example", VideoHostSelf,
	} {
		if _, err := newVideoHostPolicy([]string{entry}); err != nil {
			t.Errorf("entry %q rejected: %v", entry, err)
		}
	}
	for _, entry := range []string{
		"", ".", "https://videos.example.com", "videos.example.com/path", "*.example.com", "user@videos.example.com",
		"videos.example.com:0", "videos.example.com:65536", "videos.example.com:x", "videos.example.com:", ".example.com:8443",
		".10.0.0.5", "[::1]", "::1", "videos example.com", "under_score.example.com", "-bad.example.com",
		"videos.example.com?x", "videos.example.com#x", "videos%2eexample.com", "videos.example.com\\", "self",
	} {
		if _, err := newVideoHostPolicy([]string{entry}); err == nil {
			t.Errorf("entry %q accepted, want an error", entry)
		}
	}
}

func TestVideoHostPolicy_Allows(t *testing.T) {
	policy := mustVideoHostPolicy(t, "videos.example.com", ".cdn.example.org", "media.example.net:8443", "bücher.example", "10.0.0.5")
	tests := []struct {
		url  string
		want bool
	}{
		{"https://videos.example.com/a.mp4", true},
		{"https://VIDEOS.EXAMPLE.COM/a.mp4", true},
		{"HTTPS://videos.example.com/a.mp4", true},
		{"https://videos.example.com./a.mp4", true},
		{"https://videos.example.com:443/a.mp4", true},
		{"https://videos.example.com:0443/a.mp4", true},
		{"https://videos.example.com/a.mp4?t=1&x=2#frag", true},
		{" https://videos.example.com/a.mp4 ", true},
		{"https://ｖｉｄｅｏｓ.example.com/a.mp4", true},
		{"https://%EF%BD%96ideos.example.com/a.mp4", true},
		{"https://bücher.example/a.mp4", true},
		{"https://xn--bcher-kva.example/a.mp4", true},
		{"https://BÜCHER.example/a.mp4", true},
		{"https://a.cdn.example.org/a.mp4", true},
		{"https://a.b.cdn.example.org/a.mp4", true},
		{"https://media.example.net:8443/a.mp4", true},
		{"https://10.0.0.5/a.mp4", true},
		// Scheme, port and host mismatches.
		{"http://videos.example.com/a.mp4", false},
		{"ftp://videos.example.com/a.mp4", false},
		{"https://videos.example.com:8443/a.mp4", false},
		{"https://media.example.net/a.mp4", false},
		{"https://media.example.net:443/a.mp4", false},
		{"https://cdn.example.org/a.mp4", false},
		{"https://evilcdn.example.org/a.mp4", false},
		{"https://a.cdn.example.org:8443/a.mp4", false},
		{"https://evilvideos.example.com/a.mp4", false},
		{"https://videos.example.com.evil.com/a.mp4", false},
		{"https://example.com/a.mp4", false},
		{"https://010.0.0.5/a.mp4", false},
		{"https://167772165/a.mp4", false},
		// User info and other parser-confusion tricks.
		{"https://videos.example.com@evil.com/a.mp4", false},
		{"https://videos.example.com:443@evil.com/a.mp4", false},
		{"https://evil.com@videos.example.com/a.mp4", false},
		{"https://user:pass@videos.example.com/a.mp4", false},
		{"https://evil.com#@videos.example.com/a.mp4", false},
		{"https://evil.com/?@videos.example.com", false},
		{"https://evil.com\\@videos.example.com/a.mp4", false},
		{"https://videos.example.com\\@evil.com/a.mp4", false},
		{"https:\\\\evil.com/a.mp4", false},
		{"https:videos.example.com/a.mp4", false},
		{"https:/videos.example.com/a.mp4", false},
		{"//videos.example.com/a.mp4", false},
		{"///videos.example.com/a.mp4", false},
		{"https://videos%2eexample.com/a.mp4", false},
		{"https://videos.example.com%2fevil.com/a.mp4", false},
		{"https://videos.example.com\x00.evil.com/a.mp4", false},
		{"https://videos.exa\tmple.com/a.mp4", true}, // browsers drop tabs: same host
		{"https://[::1]/a.mp4", false},
		{"javascript:alert(1)//videos.example.com/a.mp4", false},
		{"data:video/mp4;base64,AAAA", false},
		// Relative URLs need 'self'.
		{"/media/a.mp4", false},
		{"a.mp4", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := policy.allows(tt.url); got != tt.want {
			t.Errorf("allows(%q) = %v, want %v", tt.url, got, tt.want)
		}
	}
}

func TestVideoHostPolicy_Self(t *testing.T) {
	policy := mustVideoHostPolicy(t, VideoHostSelf)
	for url, want := range map[string]bool{
		"/media/a.mp4": true, "media/a.mp4": true, "./a.mp4?x=1": true, "../a.webm": true,
		"//evil.com/a.mp4": false, "///evil.com/a.mp4": false, "/\\evil.com/a.mp4": false, "\\\\evil.com/a.mp4": false,
		"https://evil.com/a.mp4": false, "javascript:alert(1)": false, "\t//evil.com/a.mp4": false, "/\t/evil.com/a.mp4": false,
	} {
		if got := policy.allows(url); got != want {
			t.Errorf("self allows(%q) = %v, want %v", url, got, want)
		}
	}
}

func renderVideoHostsForTest(t *testing.T, source string, options StandaloneOptions) string {
	t.Helper()
	options.MermaidMode = "client"
	result, err := RenderStandalone(source, options)
	if err != nil {
		t.Fatalf("RenderStandalone error = %v", err)
	}
	return result.HTML
}

func TestRenderStandalone_VideoHostsOffKeepsDefault(t *testing.T) {
	source := "![Clip](https://evil.example/a.mp4)\n"
	html := renderVideoHostsForTest(t, source, StandaloneOptions{})
	if strings.Contains(html, "md-video-link") {
		t.Fatalf("no video_hosts option changed output: %s", html)
	}
}

func TestRenderStandalone_VideoHostsAllowsListedHosts(t *testing.T) {
	options := StandaloneOptions{VideoHosts: []string{"videos.example.com"}}
	html := renderVideoHostsForTest(t, "![Clip & co](https://videos.example.com/a.mp4?x=1&y=2)\n", options)
	for _, want := range []string{
		`<video data-authored-autoplay="true" loop muted playsinline controls preload="none" class="md-video" style="margin-inline:auto">`,
		`<source src="https://videos.example.com/a.mp4?x=1&amp;y=2" type="video/mp4">Clip &amp; co</video>`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("allowed video missing %s:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<img") {
		t.Fatalf("allowed video left an image: %s", html)
	}
}

func TestRenderStandalone_VideoHostsTurnsOtherVideosIntoLinks(t *testing.T) {
	options := StandaloneOptions{VideoHosts: []string{"videos.example.com"}}
	for _, url := range []string{
		"https://evil.example/a.mp4",
		"https://videos.example.com@evil.example/a.mp4",
		"https://videos.example.com.evil.example/a.webm",
		"http://videos.example.com/a.mp4",
		"https://videos.example.com:8443/a.mov",
		"/media/a.mp4",
	} {
		html := renderVideoHostsForTest(t, "![Clip]("+url+")\n", options)
		if strings.Contains(html, "<video") || strings.Contains(html, "<img") {
			t.Errorf("%s became media: %s", url, html)
		}
		if !strings.Contains(html, `<a class="md-video-link" href="`) || !strings.Contains(html, `">Clip</a>`) {
			t.Errorf("%s did not become a link: %s", url, html)
		}
	}
	html := renderVideoHostsForTest(t, "![A board](https://evil.example/board.png)\n", options)
	if !strings.Contains(html, `<img src="https://evil.example/board.png" alt="A board">`) {
		t.Fatalf("an image that is not a video changed: %s", html)
	}
	html = renderVideoHostsForTest(t, "[![Clip](https://evil.example/a.mp4)](https://example.com/page)\n", options)
	if strings.Contains(html, `<a class="md-video-link"`) || !strings.Contains(html, `<span class="md-video-link">Clip</span>`) {
		t.Fatalf("a linked video must not nest links: %s", html)
	}
}

func TestRenderStandalone_VideoHostsEmptyAllowsNone(t *testing.T) {
	html := renderVideoHostsForTest(t, "![Clip](https://videos.example.com/a.mp4)\n", StandaloneOptions{VideoHosts: []string{}})
	if strings.Contains(html, "<video") || !strings.Contains(html, "md-video-link") {
		t.Fatalf("empty video_hosts must allow no host: %s", html)
	}
}

func TestRenderStandalone_VideoHostsSelfAndSubdomains(t *testing.T) {
	options := StandaloneOptions{VideoHosts: []string{VideoHostSelf, ".cdn.example.org"}}
	for url, video := range map[string]bool{
		"/media/a.mp4": true, "https://a.cdn.example.org/a.webm": true,
		"https://cdn.example.org/a.webm": false, "//a.cdn.example.org/a.mp4": false,
	} {
		html := renderVideoHostsForTest(t, "![Clip]("+url+")\n", options)
		if strings.Contains(html, "<video") != video {
			t.Errorf("%s video=%v: %s", url, !video, html)
		}
	}
}

func TestRenderStandalone_VideoHostsGovernRawVideoElements(t *testing.T) {
	options := StandaloneOptions{Unsafe: true, VideoHosts: []string{"videos.example.com"}}
	for source, kept := range map[string]bool{
		`<video src="https://videos.example.com/a.mp4" controls></video>`:                                          true,
		`<video controls><source src="https://videos.example.com/a.mp4" type="video/mp4"></video>`:                 true,
		`<video src="https://evil.example/a.mp4"></video>`:                                                         false,
		`<video><source src="https://evil.example/a.mp4"></video>`:                                                 false,
		`<VIDEO><SOURCE SRC="https://evil.example/a.mp4"></VIDEO>`:                                                 false,
		`<video><source src="https://videos.example.com/a.mp4"><source src="https://evil.example/a.webm"></video>`: false,
		`<video src="https://videos.example.com/a.mp4"><track src="https://evil.example/t.vtt"></video>`:           false,
		`<video src="https://videos.example.com@evil.example/a.mp4"></video>`:                                      false,
		`<video></video>`: false,
	} {
		html := renderVideoHostsForTest(t, source+"\n", options)
		if kept != strings.Contains(html, "<video") || kept == strings.Contains(html, "md-video-link") {
			t.Errorf("raw %s kept=%v:\n%s", source, !kept, html)
		}
		if strings.Contains(html, `<source src="https://evil.example`) || strings.Contains(html, `<video src="https://evil.example`) {
			t.Errorf("raw %s kept an untrusted source:\n%s", source, html)
		}
	}
	html := renderVideoHostsForTest(t, `<video src="https://videos.example.com/a.mp4"></video><video src="https://evil.example/b.mp4"></video>`+"\n", options)
	// md_video's standalone parity adds preload="none" to raw video tags.
	if !strings.Contains(html, `<video src="https://videos.example.com/a.mp4" preload="none"></video><a class="md-video-link" href="https://evil.example/b.mp4">`) {
		t.Fatalf("each raw video must be judged on its own sources:\n%s", html)
	}
	html = renderVideoHostsForTest(t, `<video src="javascript:alert(1)//a.mp4"></video>`+"\n", options)
	if strings.Contains(html, "javascript:") && strings.Contains(html, "href=") {
		t.Fatalf("fallback link kept a script URL: %s", html)
	}
}

func TestRenderStandalone_VideoHostsRespectMDVideoDisabled(t *testing.T) {
	config := models.NewConfig()
	config.Extra = map[string]interface{}{"md_video": map[string]interface{}{"enabled": false}}
	html := renderVideoHostsForTest(t, "![Clip](https://videos.example.com/a.mp4)\n", StandaloneOptions{Config: config, VideoHosts: []string{"videos.example.com"}})
	if strings.Contains(html, "<video") || !strings.Contains(html, "<img") {
		t.Fatalf("md_video disabled must leave images alone: %s", html)
	}
}

func TestRenderStandalone_VideoHostsNeverEmbedYouTube(t *testing.T) {
	html := renderVideoHostsForTest(t, "https://www.youtube.com/watch?v=dQw4w9WgXcQ\n\n![v](https://www.youtube.com/watch?v=dQw4w9WgXcQ)\n", StandaloneOptions{VideoHosts: []string{"videos.example.com"}})
	for _, never := range []string{"<iframe", "<video", "lite-youtube"} {
		if strings.Contains(html, never) {
			t.Fatalf("YouTube rendered %s with a video host policy: %s", never, html)
		}
	}
}

func TestRenderStandalone_VideoHostsRejectsInvalidEntries(t *testing.T) {
	_, err := RenderStandalone("x", StandaloneOptions{VideoHosts: []string{"https://videos.example.com/"}})
	if err == nil || !strings.Contains(err.Error(), "invalid video host") {
		t.Fatalf("invalid entry error = %v", err)
	}
}

func TestRenderStandalone_VideoHostsWithSafeAttrs(t *testing.T) {
	options := StandaloneOptions{SafeAttrs: true, VideoHosts: []string{"videos.example.com"}}
	html := renderVideoHostsForTest(t, "![Clip](https://videos.example.com/a.mp4){onerror=x style=y .wide}\n\n![x](javascript:alert(1)//a.mp4)\n", options)
	if !strings.Contains(html, `<source src="https://videos.example.com/a.mp4" type="video/mp4">`) {
		t.Fatalf("allowed video missing in safe mode: %s", html)
	}
	assertNoActiveContent(t, "video + safe attrs", html)
}
