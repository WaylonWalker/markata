package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKubernetesLabSource_ClusterDefinitionValidation(t *testing.T) {
	for _, tc := range []struct {
		name, definition, want string
	}{
		{"mixed fixture", "name: demo\nfixture: selector-match\nsource: {path: fixture.yaml}", "choose fixture or source"},
		{"context required", "name: demo\nsource: {path: fixture.yaml}", "post build context"},
		{"unknown field", "name: demo\nsource: {path: fixture.yaml, password: hidden}", "invalid cluster definition YAML"},
		{"wrong type", "name: demo\nsource: [hidden]", "invalid cluster definition YAML"},
		{"invalid name", "name: ../demo\nsource: {path: fixture.yaml}", "invalid cluster name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			html := "<pre><code class=\"language-k8s-cluster\">" + tc.definition + "</code></pre>"
			_, _, err := renderLabFences(html)
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "hidden") {
				t.Fatalf("got %v, want safe %s", err, tc.want)
			}
		})
	}
	t.Run("trailing source documents", func(t *testing.T) {
		resources := fixtureResources(t, labFixtureSelectorMatch)
		dir := t.TempDir()
		data := append(append(resources[0], []byte("---\n")...), resources[1]...)
		if err := os.WriteFile(filepath.Join(dir, "fixture.yaml"), data, 0o600); err != nil {
			t.Fatal(err)
		}
		html := "<pre><code class=\"language-k8s-cluster\">name: demo\nsource: {path: fixture.yaml}\n---\nkind: Secret\n</code></pre>"
		_, _, err := renderLabFencesWithSources(html, dir, filepath.Join(dir, ".markata-cache"))
		if err == nil || !strings.Contains(err.Error(), "trailing YAML document") {
			t.Fatalf("accepted mixed source and inline documents: %v", err)
		}
	})
}
