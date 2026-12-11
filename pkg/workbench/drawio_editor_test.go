package workbench

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDrawioEditorCSP(t *testing.T) {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://127.0.0.1:8765/editor/drawio-local/index.html", http.NoBody)
	policy, ok := drawioEditorCSP(r)
	if !ok {
		t.Fatal("loopback editor denied")
	}
	assets := "http://127.0.0.1:8765/editor/drawio-local/"
	for _, directive := range []string{"script-src " + assets, "style-src " + assets, "connect-src " + assets + ";", "img-src " + assets, "font-src " + assets, "form-action 'none'", "sandbox allow-scripts"} {
		if !strings.Contains(policy, directive) {
			t.Fatalf("missing restricted directive %q in %q", directive, policy)
		}
	}
	for _, host := range []string{"example.org", "127.0.0.1; connect-src *", "127.0.0.1/other", "127.0.0.1?x=y", "127.0.0.1@example.org"} {
		r.Host = host
		if _, ok := drawioEditorCSP(r); ok {
			t.Fatalf("accepted invalid host %q", host)
		}
	}
}
