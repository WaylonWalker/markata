package plugins

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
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
	inline := "<pre><code class=\"language-k8s-cluster\">name: demo\nfixture: selector-match\n</code></pre>\n" +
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
	component := (labFence{kind: "view", cluster: "demo", title: "Service endpoints"}).component(fixture)
	if !strings.Contains(want, component) {
		t.Fatalf("Git source does not produce inline fixture component\n got: %s\nwant component: %s", want, component)
	}
	if strings.Contains(component, "apiVersion") || strings.Contains(component, "github.com") || strings.Contains(component, "012345") {
		t.Fatalf("source details reached generated bundle: %s", component)
	}
}

func TestKubernetesLabSource_OfflineCacheReuseAndMissingRef(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(outside, "secret.yaml"), []byte("kind: Secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(articleDir, "linked")); err == nil {
		for _, input := range []string{"../secret.yaml", "linked/secret.yaml", "missing.yaml"} {
			if _, err := resolveLabSource(labSourceSpec{Path: input}, articleDir, ""); err == nil {
				t.Errorf("accepted unsafe/missing source %q", input)
			}
		}
	}
}

func TestKubernetesLabSource_RejectsCredentialAndSecretLeakage(t *testing.T) {
	fakeCredential := strings.Repeat("x", 12)
	spec := labSourceSpec{Repository: "https://user:" + fakeCredential + "@github.com/example/repo.git", Commit: testLabCommit, Subdirectory: "manifests"}
	if err := validateLabGitSource(spec); err == nil || strings.Contains(err.Error(), fakeCredential) {
		t.Fatalf("credential URL validation leaked or succeeded: %v", err)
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
