//go:build !unix

package plugins

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKubernetesLabSource_UnverifiedPlatformRefetchesPin(t *testing.T) {
	cache := t.TempDir()
	spec := labSourceSpec{Repository: "https://github.com/example/fixtures.git", Commit: testLabCommit, Subdirectory: "selector"}
	record := labSourceCache{Version: labSourceCacheVersion, Repository: spec.Repository, Commit: spec.Commit, Subdirectory: spec.Subdirectory, Digest: strings.Repeat("a", 64), Fixture: labFixtureSelectorBroken, Contract: labFixtureContract}
	data, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(cache, "kubernetes-labs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(labSourceCachePath(cache, spec), data, 0o600); err != nil {
		t.Fatal(err)
	}
	resources := fixtureResources(t, labFixtureSelectorMatch)
	var manifests bytes.Buffer
	manifests.Write(resources[0])
	manifests.WriteString("\n---\n")
	manifests.Write(resources[1])
	calls := 0
	fixture, err := resolveLabSourceWithFetch(spec, t.TempDir(), cache, func(labSourceSpec) ([]byte, error) {
		calls++
		return manifests.Bytes(), nil
	})
	if err != nil || fixture != labFixtureSelectorMatch || calls != 1 {
		t.Fatalf("unverified platform reused cache: fixture=%q fetches=%d err=%v", fixture, calls, err)
	}
	_, err = resolveLabSourceWithFetch(spec, t.TempDir(), cache, func(labSourceSpec) ([]byte, error) {
		return nil, errors.New("offline diagnostic with untrusted details")
	})
	if err == nil || strings.Contains(err.Error(), "untrusted details") {
		t.Fatalf("offline unverified cache did not fail safely: %v", err)
	}
}
