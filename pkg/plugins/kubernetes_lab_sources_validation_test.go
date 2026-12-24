package plugins

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKubernetesLabSource_GitSpecValidation(t *testing.T) {
	valid := labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "examples/selector"}
	if err := validateLabGitSource(valid); err != nil {
		t.Fatal(err)
	}
	for _, repo := range []string{
		"http://github.com/example/fixtures", "https://evil.test/example/fixtures",
		"https://github.com:443/example/fixtures", "https://github.com/example/fixtures?q=1",
		"https://github.com/example/fixtures#fragment", "https:github.com/example/fixtures",
		"https://github.com/./fixtures", "https://github.com/example/..",
		"https://github.com/example%5cname/fixtures", "https://github.com/example/%00",
		"https://github.com/example/%2e%2e", "https://github.com/example/fixtures/",
	} {
		t.Run(repo, func(t *testing.T) {
			spec := valid
			spec.Repository = repo
			if err := validateLabGitSource(spec); err == nil {
				t.Fatal("accepted unsafe repository")
			}
		})
	}
	for _, commit := range []string{"", "main", "v1.0.0", testLabCommit[:39], testLabCommit + "0", strings.Repeat("g", 40)} {
		spec := valid
		spec.Commit = commit
		if err := validateLabGitSource(spec); err == nil {
			t.Errorf("accepted mutable/invalid commit %q", commit)
		}
	}
	for _, directory := range []string{"", ".", "..", "../selector", "/selector", "examples/../selector", "examples//selector", "examples\\selector"} {
		spec := valid
		spec.Subdirectory = directory
		if err := validateLabGitSource(spec); err == nil {
			t.Errorf("accepted unsafe subdirectory %q", directory)
		}
	}
	for _, spec := range []labSourceSpec{{}, {Path: "fixture.yaml", Repository: valid.Repository}, {Path: " fixture.yaml"}} {
		if _, err := resolveLabSourceWithFetch(spec, t.TempDir(), t.TempDir(), func(labSourceSpec) ([]byte, error) {
			t.Fatal("invalid source reached network")
			return nil, nil
		}); err == nil {
			t.Error("accepted invalid source choice")
		}
	}
}

func TestKubernetesLabSource_LocalDirectoryValidation(t *testing.T) {
	dir := t.TempDir()
	resources := fixtureResources(t, labFixtureSelectorMatch)
	data := append(append(resources[0], []byte("---\n")...), resources[1]...)
	if err := os.Mkdir(filepath.Join(dir, "manifests"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, content, want string
	}{
		{"empty", "", "no YAML"},
		{"fixture.txt", string(data), "extension"},
		{"large.yaml", strings.Repeat(" ", labSourceMaxBytes+1), "1 MiB"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			if tc.path == "empty" {
				if err := os.Mkdir(filepath.Join(dir, tc.path), 0o700); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(filepath.Join(dir, tc.path), []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := readLocalLabSource(dir, tc.path)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
	if err := os.WriteFile(filepath.Join(dir, "manifests", "all.yaml"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Run("nested symlink", func(t *testing.T) {
		if err := os.Symlink(filepath.Join(dir, "manifests", "all.yaml"), filepath.Join(dir, "manifests", "ignored.txt")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if _, err := readLocalLabSource(dir, "manifests"); err == nil {
			t.Fatal("accepted directory containing symlink even with non-YAML name")
		}
	})
	t.Run("aggregate bound", func(t *testing.T) {
		root := t.TempDir()
		for _, name := range []string{"01.yaml", "02.yaml"} {
			if err := os.WriteFile(filepath.Join(root, name), bytes.Repeat([]byte(" "), labSourceMaxBytes/2+1), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := readLocalLabDirectory(root); err == nil {
			t.Fatal("accepted source exceeding aggregate byte bound")
		}
	})
}

func TestKubernetesLabSource_TransportBoundsAndRedirects(t *testing.T) {
	spec := labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "selector"}
	var expanded bytes.Buffer
	writer := gzip.NewWriter(&expanded)
	if _, err := writer.Write(bytes.Repeat([]byte("x"), labSourceMaxBytes+1)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, want string
		body       []byte
		status     int
	}{
		{"compressed bound", "download exceeds", bytes.Repeat([]byte("x"), labSourceMaxBytes+1), http.StatusOK},
		{"expanded bound", "expanded Git archive exceeds", expanded.Bytes(), http.StatusOK},
		{"invalid gzip", "archive is invalid", []byte("not gzip"), http.StatusOK},
		{"missing pin", "could not be downloaded", nil, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: labRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tc.status, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(tc.body)), Request: req}, nil
			})}
			_, err := fetchLabGitSourceWithClient(context.Background(), spec, client)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
	pin := "https://codeload.github.com/example/fixtures/legacy.tar.gz/" + testLabCommit
	for _, location := range []string{
		"https://evil.test/archive", strings.Replace(pin, "https:", "http:", 1),
		pin + "?query=1", strings.Replace(pin, "codeload.github.com", "user@codeload.github.com", 1),
		pin,
	} {
		t.Run(location, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: labRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": {location}}, Body: io.NopCloser(strings.NewReader("")), Request: req}, nil
			})}
			if _, err := fetchLabGitSourceWithClient(context.Background(), spec, client); err == nil {
				t.Fatal("accepted unsafe redirect or unbounded redirect loop")
			}
			if calls > 4 {
				t.Fatalf("followed %d redirects", calls)
			}
		})
	}
}

func TestKubernetesLabSource_CacheIdentityAndSymlinks(t *testing.T) {
	if !labSourceCachePlatformSupported() {
		t.Skip("offline cache requires Unix ownership checks")
	}
	spec := labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "selector"}
	dir := t.TempDir()
	if err := saveLabSourceCache(dir, spec, strings.Repeat("a", 64), labFixtureSelectorMatch); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(labSourceCachePath(dir, spec))
	if err != nil {
		t.Fatal(err)
	}
	var valid labSourceCache
	if err := json.Unmarshal(data, &valid); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*labSourceCache){
		"version":    func(c *labSourceCache) { c.Version++ },
		"repository": func(c *labSourceCache) { c.Repository += "-other" },
		"commit":     func(c *labSourceCache) { c.Commit = strings.Repeat("f", 40) },
		"directory":  func(c *labSourceCache) { c.Subdirectory += "/other" },
		"digest":     func(c *labSourceCache) { c.Digest = strings.Repeat("g", 64) },
		"short hash": func(c *labSourceCache) { c.Digest = "aa" },
		"fixture":    func(c *labSourceCache) { c.Fixture = labReadinessFixture },
	} {
		t.Run(name, func(t *testing.T) {
			record := valid
			mutate(&record)
			if _, ok := validatedLabSourceCache(record, spec); ok {
				t.Fatal("accepted invalid cached identity")
			}
		})
	}
	for _, target := range []string{"root", "directory", "entry"} {
		t.Run(target, func(t *testing.T) {
			other := t.TempDir()
			cache := filepath.Join(other, "cache")
			if target == "root" {
				if err := os.Symlink(dir, cache); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			} else {
				if err := os.Mkdir(cache, 0o700); err != nil {
					t.Fatal(err)
				}
				link, source := filepath.Join(cache, "kubernetes-labs"), filepath.Join(dir, "kubernetes-labs")
				if target == "entry" {
					if err := os.Mkdir(link, 0o700); err != nil {
						t.Fatal(err)
					}
					link, source = labSourceCachePath(cache, spec), labSourceCachePath(dir, spec)
				}
				if err := os.Symlink(source, link); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			}
			if _, ok := loadLabSourceCache(cache, spec); ok {
				t.Fatal("accepted symlink cache")
			}
			if target != "entry" {
				if err := saveLabSourceCache(cache, spec, valid.Digest, valid.Fixture); err == nil {
					t.Fatal("wrote through symlink cache")
				}
			}
		})
	}
}
