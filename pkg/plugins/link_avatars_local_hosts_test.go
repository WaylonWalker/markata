package plugins

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"
)

// localOnlyLinkHosts maps link hrefs to whether the spec requires the
// link_avatars plugin to skip them as local-only hosts.
var localOnlyLinkHosts = []struct {
	href      string
	localOnly bool
}{
	{"http://localhost:8000", true},
	{"http://LOCALHOST:8000/docs/", true},
	{"http://localhost.:8000", true},
	{"http://app.localhost:3000", true},
	{"http://127.0.0.1:8000", true},
	{"http://127.1.2.3/", true},
	{"http://0.0.0.0:8000", true},
	{"http://[::1]:8000", true},
	{"http://[::]:8000", true},
	{"https://example.com/path", false},
	{"https://localhost.example.com/", false},
	{"https://mylocalhost.dev/", false},
	{"http://10.0.0.1/", false},
}

func TestIsLocalOnlyHost_SpecHosts(t *testing.T) {
	for _, tc := range localOnlyLinkHosts {
		t.Run(tc.href, func(t *testing.T) {
			parsed, err := url.Parse(tc.href)
			if err != nil {
				t.Fatal(err)
			}
			if got := isLocalOnlyHost(parsed.Hostname()); got != tc.localOnly {
				t.Fatalf("isLocalOnlyHost(%q)=%t, want %t", parsed.Hostname(), got, tc.localOnly)
			}
		})
	}
}

func TestLinkAvatars_Render_LocalModeSkipsLocalOnlyHosts(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "image/png")
		if _, err := w.Write([]byte(testPNGIcon)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	var article strings.Builder
	for _, tc := range localOnlyLinkHosts {
		article.WriteString(`<p><a href="` + tc.href + `">link</a></p>`)
	}

	m := lifecycle.NewManager()
	m.SetConfig(&lifecycle.Config{
		OutputDir: t.TempDir(),
		Extra: map[string]interface{}{
			"models_config": &models.Config{URL: "https://mysite.test"},
			"link_avatars": map[string]any{
				"enabled":             true,
				"mode":                "local",
				"cache_dir":           t.TempDir(),
				"allow_private_hosts": true, // httptest serves on 127.0.0.1
				"service":             "custom",
				"template":            server.URL + "/favicon/{host}.png",
			},
		},
	})
	post := &models.Post{Path: "post.md", ArticleHTML: article.String()}
	m.SetPosts([]*models.Post{post})

	plugin := NewLinkAvatarsPlugin()
	if err := plugin.Configure(m); err != nil {
		t.Fatalf("configure error: %v", err)
	}
	if err := plugin.Render(m); err != nil {
		t.Fatalf("render error: %v", err)
	}

	paragraphs := strings.Split(post.ArticleHTML, "</p>")
	for i, tc := range localOnlyLinkHosts {
		if got := strings.Contains(paragraphs[i], "has-avatar"); got == tc.localOnly {
			t.Errorf("%s: has-avatar=%t, want %t in %s", tc.href, got, !tc.localOnly, paragraphs[i])
		}
	}
	publicHosts := 0
	for _, tc := range localOnlyLinkHosts {
		if !tc.localOnly {
			publicHosts++
		}
	}
	if got := int(requests.Load()); got != publicHosts {
		t.Fatalf("favicon requests=%d, want %d (local-only hosts must not be fetched)", got, publicHosts)
	}
}

// linkAvatarsJSHarness runs the generated browser script against a minimal DOM
// without IntersectionObserver and prints the favicon URL assigned to each link.
const linkAvatarsJSHarness = `
const fs = require('fs');
const [scriptPath, hrefsJSON] = process.argv.slice(2);
const links = JSON.parse(hrefsJSON).map((href) => {
  const classes = new Set();
  return {
    href, favicon: null,
    classList: { contains: (c) => classes.has(c), add: (c) => classes.add(c) },
    style: { setProperty() {} },
    setAttribute(name, value) { if (name === 'data-favicon') this.favicon = value; },
    closest: () => null, querySelector: () => null, matches: () => false,
  };
});
global.window = { location: { origin: 'https://mysite.test' } };
global.document = { readyState: 'complete', querySelectorAll: () => links };
eval(fs.readFileSync(scriptPath, 'utf8'));
console.log(JSON.stringify(links.map((link) => link.favicon)));
`

func TestLinkAvatars_JSMode_SkipsLocalOnlyHosts(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js unavailable for link avatar script execution")
	}

	plugin := NewLinkAvatarsPlugin()
	dir := t.TempDir()
	scriptPath := filepath.Join(dir, "link-avatars.js")
	harnessPath := filepath.Join(dir, "harness.cjs")
	if err := os.WriteFile(scriptPath, []byte(plugin.generateJavaScript()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(harnessPath, []byte(linkAvatarsJSHarness), 0o600); err != nil {
		t.Fatal(err)
	}

	hrefs := make([]string, 0, len(localOnlyLinkHosts))
	for _, tc := range localOnlyLinkHosts {
		hrefs = append(hrefs, tc.href)
	}
	hrefsJSON, err := json.Marshal(hrefs)
	if err != nil {
		t.Fatal(err)
	}

	out, err := exec.CommandContext(t.Context(), node, harnessPath, scriptPath, string(hrefsJSON)).CombinedOutput()
	if err != nil {
		t.Fatalf("run link avatar script: %v\n%s", err, out)
	}
	var favicons []*string
	if err := json.Unmarshal(out, &favicons); err != nil {
		t.Fatalf("decode script output %q: %v", out, err)
	}
	for i, tc := range localOnlyLinkHosts {
		if got := favicons[i] != nil; got == tc.localOnly {
			t.Errorf("%s: favicon assigned=%t, want %t (url %v)", tc.href, got, !tc.localOnly, favicons[i])
		}
	}
}
