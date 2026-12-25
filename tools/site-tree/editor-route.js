// Editor address routes (spec/spec/GO_WORKBENCH.md, "Routes"):
// /edit/<path> opens a workspace file, /edit?draft=1 the unsaved browser
// draft, and /edit alone the most recently modified post.

const EDIT = '/edit';

// The Go workbench marks pages it serves under /edit/<path>. Other hosts of
// these scripts (the FastAPI example) keep their address unchanged.
export function routesEnabled(doc = globalThis.document) {
  return Boolean(doc?.querySelector?.('meta[name="markata-editor-routes"]'));
}

// parseEditorRoute returns {view, path, draft}. view is 'edit' for /edit
// routes, 'root' for / and 'other' for anything else. path is null when the
// route names no file or names an unsafe one.
export function parseEditorRoute(pathname, search = '') {
  const draft = new URLSearchParams(search).get('draft') === '1';
  if (pathname === EDIT || pathname === EDIT + '/') return {view:'edit', path:null, draft};
  if (!pathname.startsWith(EDIT + '/')) return {view:pathname === '/' ? 'root' : 'other', path:null, draft:false};
  let segments;
  try { segments = pathname.slice(EDIT.length + 1).split('/').map(decodeURIComponent); }
  catch { return {view:'edit', path:null, draft:false}; }
  // eslint-disable-next-line no-control-regex
  if (segments.some(segment => !segment || segment === '.' || segment === '..' || /[\\\u0000-\u001f\u007f]/.test(segment)))
    return {view:'edit', path:null, draft:false};
  return {view:'edit', path:segments.join('/'), draft:false};
}

// editorRouteURL builds the address for a file (or the draft when path is
// null). Query parameters other than draft are kept as written.
export function editorRouteURL(path, {draft = false, search = '', hash = ''} = {}) {
  let query = String(search || '').replace(/^\?/, '');
  const params = new URLSearchParams(query);
  if (params.has('draft') || draft) {
    params.delete('draft');
    if (draft) params.set('draft', '1');
    query = params.toString();
  }
  const pathname = draft || !path ? EDIT : EDIT + '/' + String(path).split('/').map(encodeURIComponent).join('/');
  return pathname + (query ? '?' + query : '') + (hash || '');
}
