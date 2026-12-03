package workbench

import (
	"io/fs"
	"net/http"
	"net/url"
	"strings"

	"github.com/WaylonWalker/markata/pkg/plugins"
)

const drawioEditorPrefix = "/editor/drawio-local/"

func drawioWorkbenchReady() bool {
	if len(plugins.GetStandaloneCapabilities().DiagramModes["drawio"]) == 0 {
		return false
	}
	_, err := web.ReadFile("web/drawio-local/markata-ready.json")
	return err == nil
}

// drawioEditorCSP restricts requests to the static distribution, including
// the translation and stencil XML fetched by the sandboxed official editor.
func drawioEditorCSP(r *http.Request) (string, bool) {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	origin, err := url.Parse(scheme + "://" + r.Host)
	if err != nil || origin.Host != r.Host || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" || !isLoopbackHost(origin.Hostname()) {
		return "", false
	}
	assets := origin.String() + drawioEditorPrefix
	return "default-src 'none'; script-src " + assets + " 'unsafe-inline' 'unsafe-eval'; style-src " + assets + " 'unsafe-inline'; img-src " + assets + " data: blob:; font-src " + assets + " data:; connect-src " + assets + "; object-src 'none'; frame-src 'none'; worker-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'; sandbox allow-scripts", true
}

func (h *Handler) serveDrawioEditorAsset(w http.ResponseWriter, r *http.Request) {
	// The opaque-origin frame must never gain access to the authenticated
	// workbench. Hosted mode remains disabled until independently tested.
	if h.hostedAuth != nil || !drawioWorkbenchReady() {
		http.NotFound(w, r)
		return
	}
	policy, ok := drawioEditorCSP(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, drawioEditorPrefix)
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, "\\") {
		http.NotFound(w, r)
		return
	}
	data, err := web.ReadFile("web/drawio-local/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// The assets contain public upstream distribution bytes only. Allow the
	// opaque frame to read these files, never workspace data or credentials.
	if r.Header.Get("Origin") == "null" {
		w.Header().Set("Access-Control-Allow-Origin", "null")
	}
	w.Header().Set("Vary", "Origin")
	w.Header().Set("Content-Security-Policy", policy)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-cache")
	serve(w, r, name, data)
}
