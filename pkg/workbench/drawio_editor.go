package workbench

import (
	"io/fs"
	"net/http"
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

func (h *Handler) serveDrawioEditorAsset(w http.ResponseWriter, r *http.Request) {
	// The opaque-origin frame must never gain access to the authenticated
	// workbench. Hosted mode remains disabled until independently tested.
	if h.hostedAuth != nil || !drawioWorkbenchReady() {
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
	// No external URLs, form submissions, popups, workers or API requests.
	// The iframe also omits allow-same-origin, allow-forms and allow-popups.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'none'; object-src 'none'; frame-src 'none'; worker-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'; sandbox allow-scripts")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-cache")
	serve(w, r, name, data)
}
