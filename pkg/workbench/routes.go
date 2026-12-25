package workbench

import (
	"net/http"
	"path/filepath"
	"strings"
)

// Page routes. The handler is mounted at the root of an origin (hosted mode
// has no path prefix), so every view owns one absolute top-level route.
const (
	editRoute        = "/edit"
	editorViewCookie = "markata_editor_view"
	editorViewEdit   = "edit"
	editorViewMaxAge = 365 * 24 * 60 * 60
)

// editorRoutesMeta tells the editor scripts that this server serves
// /edit/<path>. Other hosts of the same scripts omit it and keep their address.
const editorRoutesMeta = `<meta name="markata-editor-routes" content="edit">`

// editorViews maps a markata_editor_view cookie value to its route. Add a
// view here when its route is registered in ServeHTTP: "/" redirects only to
// a listed view, so a cookie from a newer or older build falls back safely.
var editorViews = map[string]string{
	editorViewEdit: editRoute,
}

func isEditRoute(routePath string) bool {
	return routePath == editRoute || strings.HasPrefix(routePath, editRoute+"/")
}

// serveRoot returns the browser to its last view. The editor view is served
// in place: the editor itself reopens the remembered file and replaces the
// address with /edit/<path>. A query string (share hand-offs, PWA shortcuts)
// always belongs to the editor.
func (h *Handler) serveRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery == "" {
		if cookie, err := r.Cookie(editorViewCookie); err == nil && cookie.Value != editorViewEdit {
			if target, ok := editorViews[cookie.Value]; ok {
				w.Header().Set("Cache-Control", "no-store")
				http.Redirect(w, r, target, http.StatusFound)
				return
			}
		}
	}
	h.serveEditor(w, r)
}

// serveEditRoute serves /edit and /edit/<path>. It never reads the file: a
// safe path must be in the workspace source index, and the editor then loads
// it through /workspace/file with that route's containment checks.
func (h *Handler) serveEditRoute(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != editRoute {
		raw := strings.TrimPrefix(r.URL.Path, editRoute+"/")
		if raw == "" {
			h.redirectToEdit(w, r)
			return
		}
		name, ok := editRouteSource(raw)
		if !ok {
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		if !h.workspaceHasSource(r, name) {
			h.redirectToEdit(w, r)
			return
		}
	}
	h.serveEditor(w, r)
}

func (h *Handler) redirectToEdit(w http.ResponseWriter, r *http.Request) {
	target := editRoute
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	w.Header().Set("Cache-Control", "no-store")
	//nolint:gosec // G710: the target is the fixed /edit path plus this request's own query.
	http.Redirect(w, r, target, http.StatusFound)
}

func (h *Handler) serveEditor(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(editorViewCookie); err != nil || cookie.Value != editorViewEdit {
		// Local editors run on plain loopback HTTP, where a Secure cookie is
		// dropped; hosted (HTTPS) mode always sets Secure.
		//nolint:gosec // G124: Secure is set whenever the origin is HTTPS.
		http.SetCookie(w, &http.Cookie{
			Name: editorViewCookie, Value: editorViewEdit, Path: "/", MaxAge: editorViewMaxAge,
			HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.hostedAuth != nil || r.TLS != nil,
		})
	}
	h.serveIndex(w, r)
}

// editRouteSource validates a decoded /edit/<path> suffix. It accepts only a
// clean, workspace-relative, slash-separated path and rejects traversal,
// absolute and drive-letter paths, backslashes and control characters.
func editRouteSource(name string) (string, bool) {
	if name == "" || len(name) > 4096 || strings.HasPrefix(name, "/") || strings.ContainsRune(name, '\\') {
		return "", false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", false
		}
	}
	if len(name) >= 2 && name[1] == ':' && ((name[0] >= 'a' && name[0] <= 'z') || (name[0] >= 'A' && name[0] <= 'Z')) {
		return "", false
	}
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", false
	}
	return name, true
}

// workspaceHasSource reports whether name is in the workspace source index.
// Peers that cannot read the workspace get false for every path, so the
// route reveals nothing about which files exist.
func (h *Handler) workspaceHasSource(r *http.Request, name string) bool {
	if h.workspace == nil || (h.hostedAuth == nil && !localWorkspaceRequest(r)) {
		return false
	}
	files, err := h.workspace.Paths()
	if err != nil {
		return false
	}
	for i := range files {
		if files[i].Path == name {
			return true
		}
	}
	return false
}
