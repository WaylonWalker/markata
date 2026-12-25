// Editor address routes (spec/spec/GO_WORKBENCH.md, "Routes"):
// /edit/<path> opens a workspace file, /edit?draft=1 the unsaved browser
// draft, and /edit alone the most recently modified post.

const EDIT = '/edit';
// Query parameters that describe the editor itself rather than one visit.
// Share hand-offs and PWA shortcuts (share_id, share_*, flow) stay on the
// entry that received them; a new file entry must not replay them.
const PERSISTENT_PARAMS = ['wasm-preview'];

// The Go workbench marks pages it serves under /edit/<path>. Other hosts of
// these scripts (the FastAPI example) keep their address unchanged.
export function routesEnabled(doc = globalThis.document) {
  return Boolean(doc?.querySelector?.('meta[name="markata-editor-routes"]'));
}

// routablePath mirrors the server's editRouteSource (pkg/workbench/routes.go):
// a clean, workspace-relative, slash-separated path. The server answers 404
// for any other /edit/<path>, so the editor never puts one in the address.
export function routablePath(path) {
  if (typeof path !== 'string' || !path || path.startsWith('/') || path.includes('\\')) return false;
  if (new TextEncoder().encode(path).length > 4096) return false;
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(path)) return false;
  if (path.split('/').some(segment => !segment || segment === '.' || segment === '..')) return false;
  return !/^[A-Za-z]:/.test(path);
}

// parseEditorRoute returns {view, path, draft}. view is 'edit' for /edit
// routes, 'root' for / and 'other' for anything else. path is null when the
// route names no file or one the server rejects. Like the server, it decodes
// the whole path before checking it, so an escaped slash (%2F) cannot hide a
// '..' segment.
export function parseEditorRoute(pathname, search = '') {
  const draft = new URLSearchParams(search).get('draft') === '1';
  if (pathname === EDIT || pathname === EDIT + '/') return {view:'edit', path:null, draft};
  if (!pathname.startsWith(EDIT + '/')) return {view:pathname === '/' ? 'root' : 'other', path:null, draft:false};
  let path;
  try { path = decodeURIComponent(pathname.slice(EDIT.length + 1)); }
  catch { return {view:'edit', path:null, draft:false}; }
  return {view:'edit', path:routablePath(path) ? path : null, draft:false};
}

// persistentSearch keeps only the query parameters that a new history entry
// inherits from the current one.
export function persistentSearch(search = '') {
  const from = new URLSearchParams(String(search || '').replace(/^\?/, ''));
  const kept = new URLSearchParams();
  for (const name of PERSISTENT_PARAMS) for (const value of from.getAll(name)) kept.append(name, value);
  const query = kept.toString();
  return query ? '?' + query : '';
}

// editorRouteURL builds the address for a file, or for the draft when draft
// is set. A missing path, or one the server would reject, becomes /edit.
// Query parameters other than draft are kept as written.
export function editorRouteURL(path, {draft = false, search = '', hash = ''} = {}) {
  let query = String(search || '').replace(/^\?/, '');
  const params = new URLSearchParams(query);
  if (params.has('draft') || draft) {
    params.delete('draft');
    if (draft) params.set('draft', '1');
    query = params.toString();
  }
  const pathname = draft || !routablePath(path) ? EDIT : EDIT + '/' + String(path).split('/').map(encodeURIComponent).join('/');
  return pathname + (query ? '?' + query : '') + (hash || '');
}
