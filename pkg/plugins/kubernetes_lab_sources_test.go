package plugins

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/WaylonWalker/markata/pkg/lifecycle"
	"github.com/WaylonWalker/markata/pkg/models"

	"gopkg.in/yaml.v3"
)

const testLabCommit = "0123456789abcdef0123456789abcdef01234567"

type labRoundTripFunc func(*http.Request) (*http.Response, error)

func (f labRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fixtureResources(t *testing.T, fixtureName string) [][]byte {
	t.Helper()
	var fixtures map[string][]any
	if err := json.Unmarshal(labFixtureJSON, &fixtures); err != nil {
		t.Fatal(err)
	}
	resources := make([][]byte, 0, 2)
	for _, resource := range fixtures[fixtureName] {
		data, err := yaml.Marshal(resource)
		if err != nil {
			t.Fatal(err)
		}
		resources = append(resources, data)
	}
	return resources
}

func TestKubernetesLabSource_LocalFileAndDirectoryMatchFixedFixture(t *testing.T) {
	resources := fixtureResources(t, labFixtureSelectorBroken)
	articleDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(articleDir, "all.yaml"), append(append(resources[0], []byte("---\n")...), resources[1]...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(articleDir, "manifests"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Create files in reverse order. The names, not filesystem enumeration,
	// determine the combined resource order.
	if err := os.WriteFile(filepath.Join(articleDir, "manifests", "02-service.yaml"), resources[1], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(articleDir, "manifests", "01-deployment.yaml"), resources[0], 0o600); err != nil {
		t.Fatal(err)
	}
	for _, sourcePath := range []string{"all.yaml", "manifests"} {
		fixture, err := resolveLabSource(labSourceSpec{Path: sourcePath}, articleDir, "")
		if err != nil || fixture != labFixtureSelectorBroken {
			t.Errorf("resolve %s: fixture=%q err=%v", sourcePath, fixture, err)
		}
	}
}

func TestKubernetesLabSource_GitAndInlineRenderEquivalent(t *testing.T) {
	resources := fixtureResources(t, labFixtureSelectorMatch)
	var source bytes.Buffer
	source.Write(resources[0])
	source.WriteString("\n---\n")
	source.Write(resources[1])
	inline := "<pre><code class=\"language-k8s-cluster\">name: demo\n---\n" + source.String() + "</code></pre>\n" +
		"<pre><code class=\"language-k8s-view\">cluster: demo\n</code></pre>"
	want, _, err := renderLabFences(inline)
	if err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	articleDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(articleDir, "manifest.yaml"), source.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	localHTML := "<pre><code class=\"language-k8s-cluster\">name: demo\nsource:\n  path: manifest.yaml\n</code></pre>\n" +
		"<pre><code class=\"language-k8s-view\">cluster: demo\n</code></pre>"
	localBundle, _, err := renderLabFencesWithSources(localHTML, articleDir, filepath.Join(articleDir, ".markata-cache"))
	if err != nil || localBundle != want {
		t.Fatalf("local source bundle differs from inline fixture: err=%v\n got: %s\nwant: %s", err, localBundle, want)
	}
	localFixture, err := resolveLabSource(labSourceSpec{Path: "manifest.yaml"}, articleDir, cache)
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := resolveLabSourceWithFetch(labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "selector"}, articleDir, cache, func(labSourceSpec) ([]byte, error) { return source.Bytes(), nil })
	if err != nil || fixture != labFixtureSelectorMatch {
		t.Fatalf("resolve Git fixture = %q, %v", fixture, err)
	}
	if fixture != localFixture {
		t.Fatalf("local fixture %q differs from Git fixture %q", localFixture, fixture)
	}
	gitHTML := "<pre><code class=\"language-k8s-cluster\">name: demo\nsource:\n  repository: https://github.com/example/fixtures.git\n  commit: " + testLabCommit + "\n  subdirectory: selector\n</code></pre>\n" +
		"<pre><code class=\"language-k8s-view\">cluster: demo\n</code></pre>"
	if labSourceCachePlatformSupported() {
		gitBundle, _, err := renderLabFencesWithSources(gitHTML, articleDir, cache)
		if err != nil || gitBundle != want {
			t.Fatalf("cached pinned source bundle differs from inline: err=%v\n got: %s\nwant: %s", err, gitBundle, want)
		}
	}
	component := (labFence{kind: "view", cluster: "demo", title: "Service endpoints"}).component(fixture)
	if !strings.Contains(want, component) {
		t.Fatalf("Git source does not produce inline fixture component\n got: %s\nwant component: %s", want, component)
	}
	if strings.Contains(component, "apiVersion") || strings.Contains(component, "github.com") || strings.Contains(component, "012345") {
		t.Fatalf("source details reached generated bundle: %s", component)
	}
}

func TestKubernetesLabSource_OfflineCacheReuseAndMissingRef(t *testing.T) {
	if !labSourceCachePlatformSupported() {
		t.Skip("offline cache requires Unix ownership checks")
	}
	cacheDir := t.TempDir()
	spec := labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "selector"}
	if err := saveLabSourceCache(cacheDir, spec, strings.Repeat("a", 64), labFixtureSelectorMatch); err != nil {
		t.Fatal(err)
	}
	called := false
	fixture, err := resolveLabSourceWithFetch(spec, t.TempDir(), cacheDir, func(labSourceSpec) ([]byte, error) {
		called = true
		return nil, errors.New("network should not run")
	})
	if err != nil || fixture != labFixtureSelectorMatch || called {
		t.Fatalf("offline reuse = %q, %v, fetched=%v", fixture, err, called)
	}
	_, err = resolveLabSourceWithFetch(labSourceSpec{Repository: spec.Repository, Commit: strings.Repeat("f", 40), Subdirectory: spec.Subdirectory}, t.TempDir(), t.TempDir(), func(labSourceSpec) ([]byte, error) {
		return nil, errors.New("missing pinned ref")
	})
	if err == nil || strings.Contains(err.Error(), "missing pinned ref") || strings.Contains(err.Error(), spec.Repository) {
		t.Fatalf("missing ref diagnostic leaked details or succeeded: %v", err)
	}
}

func TestKubernetesLabSource_RejectsTraversalSymlinksAndMissingSources(t *testing.T) {
	articleDir := t.TempDir()
	outside := t.TempDir()
	resources := fixtureResources(t, labFixtureSelectorMatch)
	data := append(append(resources[0], []byte("---\n")...), resources[1]...)
	if err := os.WriteFile(filepath.Join(outside, "fixture.yaml"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{"../fixture.yaml", "nested/../fixture.yaml", "/fixture.yaml", "nested\\fixture.yaml", ".", "missing.yaml"} {
		if _, err := resolveLabSource(labSourceSpec{Path: input}, articleDir, ""); err == nil {
			t.Errorf("accepted unsafe/missing source %q", input)
		}
	}
	t.Run("symlink", func(t *testing.T) {
		if err := os.Symlink(outside, filepath.Join(articleDir, "linked")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if _, err := resolveLabSource(labSourceSpec{Path: "linked/fixture.yaml"}, articleDir, ""); err == nil {
			t.Fatal("accepted source through symlink")
		}
	})
}

func TestKubernetesLabSource_RejectsCredentialAndSecretLeakage(t *testing.T) {
	fakeCredential := strings.Repeat("x", 12)
	spec := labSourceSpec{Repository: "https://user:" + fakeCredential + "@github.com/example/repo.git", Commit: testLabCommit, Subdirectory: "manifests"}
	if err := validateLabGitSource(spec); err == nil || strings.Contains(err.Error(), fakeCredential) {
		t.Fatalf("credential URL validation leaked or succeeded: %v", err)
	}
	for _, repo := range []string{"https://github.com/example%2frepo.git", "https://github.com/example%252frepo.git", "https://github.com/example/repo.git@evil", "https://github.com/example/repo.git/extra"} {
		if err := validateLabGitSource(labSourceSpec{Repository: repo, Commit: testLabCommit, Subdirectory: "selector"}); err == nil {
			t.Errorf("accepted ambiguous repository URL %q", repo)
		}
	}
	secret := []byte("apiVersion: v1\nkind: Secret\nmetadata:\n  name: hidden\ndata:\n  token: " + fakeCredential + "\n")
	if _, err := matchLabSourceBytes(secret); err == nil || strings.Contains(err.Error(), fakeCredential) {
		t.Fatalf("Secret validation leaked or succeeded: %v", err)
	}
	cacheDir := t.TempDir()
	_, err := resolveLabSourceWithFetch(labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "selector"}, t.TempDir(), cacheDir, func(labSourceSpec) ([]byte, error) { return secret, nil })
	if err == nil {
		t.Fatal("accepted Secret source")
	}
	if entries, readErr := os.ReadDir(filepath.Join(cacheDir, "kubernetes-labs")); readErr == nil && len(entries) != 0 {
		t.Fatalf("wrote rejected source to cache: %v", entries)
	}
	if _, err := matchLabSourceBytes(append(secret, bytes.Repeat([]byte(" "), labSourceMaxBytes)...)); err == nil {
		t.Fatal("accepted source over the 1 MiB limit")
	}
}

func TestKubernetesLabSource_CacheBoundAndContractInvalidation(t *testing.T) {
	if !labSourceCachePlatformSupported() {
		t.Skip("offline cache requires Unix ownership checks")
	}
	cache := t.TempDir()
	spec := labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "selector"}
	if err := saveLabSourceCache(cache, spec, strings.Repeat("a", 64), labFixtureSelectorMatch); err != nil {
		t.Fatal(err)
	}
	path := labSourceCachePath(cache, spec)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved labSourceCache
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Version != labSourceCacheVersion || saved.Contract != labFixtureContract {
		t.Fatalf("cache contract not recorded: %+v", saved)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), labSourceCacheMaxBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadLabSourceCache(cache, spec); ok {
		t.Fatal("accepted oversized cache entry")
	}
	if err := saveLabSourceCache(cache, spec, strings.Repeat("a", 64), labFixtureSelectorMatch); err != nil {
		t.Fatal(err)
	}
	saved.Contract = "stale-fixture-contract"
	data, err = json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadLabSourceCache(cache, spec); ok {
		t.Fatal("accepted stale fixture contract cache")
	}
}

func TestKubernetesLabSource_FailedRenderClearsUnvalidatedSource(t *testing.T) {
	credential := strings.Repeat("x", 12)
	source := "name: demo\nsource:\n  repository: https://user:" + credential + "@github.com/example/repo.git\n  commit: " + testLabCommit + "\n  subdirectory: selector\n"
	articleHTML := "<pre><code class=\"language-k8s-cluster\">" + source + "</code></pre>"
	post := &models.Post{Path: "article.md", Content: source, ArticleHTML: articleHTML}
	manager := lifecycle.NewManager()
	manager.Config().ContentDir = t.TempDir()
	manager.SetPosts([]*models.Post{post})
	err := (&kubernetesLabsPlugin{}).Render(manager)
	if err == nil || strings.Contains(err.Error(), credential) {
		t.Fatalf("render error leaked credential or succeeded: %v", err)
	}
	if post.Content != "" || post.ArticleHTML != "" {
		t.Fatal("failed article retained unvalidated source for page, feed, or source-copy output")
	}
}

func TestKubernetesLabSource_GitArchiveSizeAndTimeBounds(t *testing.T) {
	var archive bytes.Buffer
	w := tar.NewWriter(&archive)
	if err := w.WriteHeader(&tar.Header{Name: "fixture/selector/large.yaml", Mode: 0o600, Size: labSourceMaxBytes + 1, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(bytes.Repeat([]byte("x"), labSourceMaxBytes+1)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := readLabTar(archive.Bytes(), "selector"); err == nil {
		t.Fatal("accepted oversized Git archive member")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	started := time.Now()
	if _, err := fetchLabGitSourceWithContext(ctx, labSourceSpec{Repository: "https://github.com/example/repo.git", Commit: testLabCommit, Subdirectory: "selector"}); err == nil {
		t.Fatal("fetch with canceled context succeeded")
	}
	if time.Since(started) > time.Second {
		t.Fatal("canceled Git fetch did not stop promptly")
	}
	if labGitTimeout <= 0 || labGitTimeout > 30*time.Second {
		t.Fatalf("Git timeout %s is outside the documented bound", labGitTimeout)
	}
}

func TestKubernetesLabSource_FetchesPinnedCompressedArchiveAndRejectsRedirectPath(t *testing.T) {
	resources := fixtureResources(t, labFixtureSelectorMatch)
	var tarBytes bytes.Buffer
	tw := tar.NewWriter(&tarBytes)
	for i, data := range resources {
		name := []string{"fixture/selector/01-deployment.yaml", "fixture/selector/02-service.yaml"}[i]
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	if _, err := zw.Write(tarBytes.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	spec := labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "selector"}
	var requested string
	client := &http.Client{Transport: labRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		requested = req.URL.String()
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(compressed.Bytes())), Request: req}, nil
	})}
	got, err := fetchLabGitSourceWithClient(context.Background(), spec, client)
	if err != nil {
		t.Fatal(err)
	}
	if requested != "https://codeload.github.com/example/fixtures/legacy.tar.gz/"+testLabCommit {
		t.Fatalf("requested %q", requested)
	}
	fixture, err := matchLabSourceBytes(got)
	if err != nil || fixture != labFixtureSelectorMatch {
		t.Fatalf("archive fixture=%q err=%v", fixture, err)
	}

	redirectClient := &http.Client{Transport: labRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"https://codeload.github.com/example/fixtures/legacy.tar.gz/other"}}, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
	})}
	if _, err := fetchLabGitSourceWithClient(context.Background(), spec, redirectClient); err == nil {
		t.Fatal("accepted redirect to a different archive pin")
	}
}

func TestKubernetesLabSource_RejectsSymlinkInSelectedPathAncestors(t *testing.T) {
	resources := fixtureResources(t, labFixtureSelectorMatch)
	for _, symlink := range []string{"fixture/selector", "fixture"} {
		t.Run(symlink, func(t *testing.T) {
			var archive bytes.Buffer
			tw := tar.NewWriter(&archive)
			if err := tw.WriteHeader(&tar.Header{Name: symlink, Typeflag: tar.TypeSymlink, Linkname: "elsewhere"}); err != nil {
				t.Fatal(err)
			}
			for i, data := range resources {
				name := []string{"fixture/selector/01-deployment.yaml", "fixture/selector/02-service.yaml"}[i]
				if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
					t.Fatal(err)
				}
				if _, err := tw.Write(data); err != nil {
					t.Fatal(err)
				}
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := readLabTar(archive.Bytes(), "selector"); err == nil {
				t.Fatal("accepted YAML beneath symlink in selected path")
			}
		})
	}
}

func TestKubernetesLabSource_RejectsYAMLExtensionsAndReadiness(t *testing.T) {
	resources := fixtureResources(t, labFixtureSelectorMatch)
	valid := string(resources[0]) + "---\n" + string(resources[1])
	tests := map[string]string{
		"alias":        strings.Replace(strings.Replace(valid, "app: web", "app: &app web", 1), "app: web", "app: *app", 1),
		"custom tag":   strings.Replace(valid, "apps/v1", "!custom apps/v1", 1),
		"merge key":    strings.Replace(valid, "apiVersion:", "<<: {}\napiVersion:", 1),
		"duplicate":    "apiVersion: apps/v1\n" + valid,
		"unknown":      strings.Replace(valid, "apiVersion:", "unknown: true\napiVersion:", 1),
		"empty":        "",
		"one resource": string(resources[0]),
		"third":        valid + "---\n" + string(resources[1]),
		"invalid":      "[unterminated",
	}
	tests["readiness"] = strings.Replace(valid, "image: markata/http:1.0", "image: markata/http:1.0\n                readinessProbe: {httpGet: {path: /, port: 8080}}", 1)
	for name, data := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := matchLabSourceBytes([]byte(data)); err == nil {
				t.Fatal("accepted unsupported source YAML")
			}
		})
	}
}

func testLabArchive(t *testing.T, headers []*tar.Header, bodies [][]byte) []byte {
	t.Helper()
	var archive bytes.Buffer
	writer := tar.NewWriter(&archive)
	for i, header := range headers {
		if err := writer.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if header.Typeflag == tar.TypeReg && len(bodies[i]) > 0 {
			if _, err := writer.Write(bodies[i]); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return archive.Bytes()
}

func TestKubernetesLabSource_ArchiveValidation(t *testing.T) {
	resources := fixtureResources(t, labFixtureSelectorMatch)
	for _, tc := range []struct {
		name, entry string
		kind        byte
	}{
		{"traversal", "fixture/selector/../other", tar.TypeDir},
		{"absolute", "/fixture/selector", tar.TypeDir},
		{"backslash", "fixture\\selector", tar.TypeDir},
		{"unclean", "fixture//selector", tar.TypeDir},
		{"multiple roots", "other/unused", tar.TypeDir},
		{"file ancestor", "fixture", tar.TypeReg},
		{"selected directory is file", "fixture/selector", tar.TypeReg},
		{"selected symlink", "fixture/selector/link", tar.TypeSymlink},
		{"selected hardlink", "fixture/selector/link", tar.TypeLink},
		{"selected special", "fixture/selector/fifo", tar.TypeFifo},
		{"duplicate", "fixture/selector/01.yaml", tar.TypeReg},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := []*tar.Header{
				{Name: "fixture/selector/01.yaml", Typeflag: tar.TypeReg, Size: int64(len(resources[0]))},
				{Name: "fixture/selector/02.yaml", Typeflag: tar.TypeReg, Size: int64(len(resources[1]))},
				{Name: tc.entry, Typeflag: tc.kind},
			}
			archive := testLabArchive(t, headers, [][]byte{resources[0], resources[1], nil})
			if _, err := readLabTar(archive, "selector"); err == nil {
				t.Fatal("accepted unsafe archive")
			}
		})
	}
	t.Run("entry bound", func(t *testing.T) {
		headers := []*tar.Header{
			{Name: "fixture/selector/01.yaml", Typeflag: tar.TypeReg, Size: int64(len(resources[0]))},
			{Name: "fixture/selector/02.yaml", Typeflag: tar.TypeReg, Size: int64(len(resources[1]))},
		}
		bodies := [][]byte{resources[0], resources[1]}
		for i := 0; i < labArchiveMaxEntries; i++ {
			headers = append(headers, &tar.Header{Name: fmt.Sprintf("fixture/unused/%d", i), Typeflag: tar.TypeDir})
			bodies = append(bodies, nil)
		}
		if _, err := readLabTar(testLabArchive(t, headers, bodies), "selector"); err == nil {
			t.Fatal("accepted too many archive entries")
		}
	})
	t.Run("missing selected YAML", func(t *testing.T) {
		if _, err := readLabTar(testLabArchive(t, []*tar.Header{{Name: "fixture/elsewhere", Typeflag: tar.TypeDir}}, [][]byte{nil}), "selector"); err == nil {
			t.Fatal("accepted missing source")
		}
	})
}
