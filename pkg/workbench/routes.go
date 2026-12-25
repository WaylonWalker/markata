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
	editorViewCMS    = "cms"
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
	editorViewCMS:  cmsPath,
}

// phoneDefaultViewScript sends a browser with no remembered view from "/" to
// the CMS list when its screen is phone sized: narrower than 760 px, or a
// touch (coarse pointer) screen whose shorter side is under 760 px, so a
// landscape phone counts. It reads the screen, not the viewport, because it
// runs before the page's viewport meta tag. It is served only for "/" without
// a query string, so share hand-offs, PWA shortcuts and /edit/<path> deep
// links are never redirected. The server never sniffs the user agent.
const phoneDefaultViewScript = `<script>(function(){var s=screen,phone=s.width<760||(matchMedia('(pointer: coarse)').matches&&Math.min(s.width,s.height)<760);if(phone&&location.pathname==='/'&&!location.search&&!location.hash)location.replace('/cms')})()</script>`

func isEditRoute(routePath string) bool {
	return routePath == editRoute || strings.HasPrefix(routePath, editRoute+"/")
}

// serveRoot returns the browser to its last view. The editor view is served
// in place: the editor itself reopens the remembered file and replaces the
// address with /edit/<path>. A query string (share hand-offs, PWA shortcuts)
// always belongs to the editor.
func (h *Handler) serveRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		h.serveEditor(w, r, "")
		return
	}
	cookie, err := r.Cookie(editorViewCookie)
	remembered := false
	if err == nil {
		_, remembered = editorViews[cookie.Value]
	}
	if remembered && cookie.Value != editorViewEdit {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, editorViews[cookie.Value], http.StatusFound)
		return
	}
	head := ""
	if !remembered {
		// No remembered view: phones start in the CMS list, desktops in the editor.
		head = phoneDefaultViewScript
	}
	h.serveEditor(w, r, head)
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
	h.serveEditor(w, r, "")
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

func (h *Handler) serveEditor(w http.ResponseWriter, r *http.Request, head string) {
	h.rememberEditorView(w, r, editorViewEdit)
	h.serveIndex(w, r, head)
}

// rememberEditorView sets the markata_editor_view cookie to view unless the
// request already carries it. Call it before the response header is written.
func (h *Handler) rememberEditorView(w http.ResponseWriter, r *http.Request, view string) {
	if cookie, err := r.Cookie(editorViewCookie); err == nil && cookie.Value == view {
		return
	}
	// Local editors run on plain loopback HTTP, where a Secure cookie is
	// dropped; hosted (HTTPS) mode always sets Secure.
	//nolint:gosec // G124: Secure is set whenever the origin is HTTPS.
	http.SetCookie(w, &http.Cookie{
		Name: editorViewCookie, Value: view, Path: "/", MaxAge: editorViewMaxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.hostedAuth != nil || r.TLS != nil,
	})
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
