import {test} from 'node:test';
import assert from 'node:assert/strict';
import {editorRouteURL, parseEditorRoute, persistentSearch, routablePath, routesEnabled} from './editor-route.js';

test('parses /edit routes', () => {
  assert.deepEqual(parseEditorRoute('/edit'), {view:'edit', path:null, draft:false});
  assert.deepEqual(parseEditorRoute('/edit/'), {view:'edit', path:null, draft:false});
  assert.deepEqual(parseEditorRoute('/edit', '?draft=1'), {view:'edit', path:null, draft:true});
  assert.deepEqual(parseEditorRoute('/edit/posts/hello.md'), {view:'edit', path:'posts/hello.md', draft:false});
  assert.deepEqual(parseEditorRoute('/edit/posts/My%20Post%20%231.md'), {view:'edit', path:'posts/My Post #1.md', draft:false});
  assert.deepEqual(parseEditorRoute('/edit/caf%C3%A9.md'), {view:'edit', path:'café.md', draft:false});
});

test('separates other views', () => {
  assert.equal(parseEditorRoute('/').view, 'root');
  assert.equal(parseEditorRoute('/cms').view, 'other');
  assert.equal(parseEditorRoute('/editor/app.js').view, 'other');
  assert.equal(parseEditorRoute('/edits/x.md').view, 'other');
});

test('rejects unsafe paths', () => {
  for (const pathname of ['/edit/../secret.md', '/edit/a/%2e%2e/b.md', '/edit//etc/passwd', '/edit/a//b.md',
    '/edit/a/./b.md', '/edit/a%5Cb.md', '/edit/a%00.md', '/edit/%E0%A4%A.md', '/edit/posts/',
    // An escaped slash decodes before the check, as on the server.
    '/edit/a%2F..%2Fb.md', '/edit/a%2F%2Fb.md', '/edit/%2Fetc%2Fpasswd', '/edit/C:/Windows/win.ini', '/edit/c%3Anotes.md']) {
    assert.equal(parseEditorRoute(pathname).path, null, pathname);
  }
});

test('builds addresses that round-trip', () => {
  for (const path of ['posts/hello.md', 'posts/My Post #1.md', 'café.md', 'a/b?c=d&e.md', 'notes/100%.md']) {
    const url = new URL(editorRouteURL(path), 'http://localhost');
    assert.equal(parseEditorRoute(url.pathname, url.search).path, path);
  }
  assert.equal(editorRouteURL('posts/a b.md'), '/edit/posts/a%20b.md');
  assert.equal(editorRouteURL(null, {draft:true}), '/edit?draft=1');
  assert.equal(editorRouteURL(null), '/edit');
});

test('keeps other query parameters and the hash', () => {
  assert.equal(editorRouteURL('a.md', {search:'?share_id=x&wasm-preview=1', hash:'#top'}), '/edit/a.md?share_id=x&wasm-preview=1#top');
  assert.equal(editorRouteURL('a.md', {search:'?draft=1&flow=daily'}), '/edit/a.md?flow=daily');
  assert.equal(editorRouteURL(null, {draft:true, search:'?flow=daily'}), '/edit?flow=daily&draft=1');
  // Untouched queries keep their original encoding.
  assert.equal(editorRouteURL('a.md', {search:'?share_title=a%20b'}), '/edit/a.md?share_title=a%20b');
});

test('routing needs the server marker', () => {
  assert.equal(routesEnabled({querySelector: () => null}), false);
  assert.equal(routesEnabled({querySelector: selector => selector.includes('markata-editor-routes') ? {} : null}), true);
  assert.equal(routesEnabled(undefined), false);
});

test('routablePath matches the server rules', () => {
  for (const path of ['posts/hello.md', 'a..b.md', 'notes/v1.2..3.md', 'café.md', 'ab:c.md', 'posts/x:y.md'])
    assert.equal(routablePath(path), true, path);
  for (const path of ['', '/abs.md', 'a\\b.md', 'c:notes.md', 'C:/x.md', 'a/../b.md', '../x.md', './x.md', 'a//b.md',
    'a/', 'tab\tname.md', 'bell\u0007.md', 'del\u007f.md', 'x'.repeat(4097), 'é'.repeat(2049), null, undefined])
    assert.equal(routablePath(path), false, JSON.stringify(path));
  // Escaped slashes decode into real segments, exactly as the server reads them.
  assert.equal(parseEditorRoute('/edit/posts%2Fhello.md').path, 'posts/hello.md');
});

test('files the server cannot route get /edit, never an unreloadable link', () => {
  for (const path of ['a\\b.md', 'c:notes.md', 'line\nbreak.md', 'a/../b.md'])
    assert.equal(editorRouteURL(path, {search:'?wasm-preview=1'}), '/edit?wasm-preview=1', JSON.stringify(path));
});

test('new entries keep only editor-wide query parameters', () => {
  assert.equal(persistentSearch('?share_id=abc&flow=daily&share_title=x&wasm-preview=1&example'), '?wasm-preview=1');
  assert.equal(persistentSearch('?share_id=abc'), '');
  assert.equal(persistentSearch(''), '');
  assert.equal(editorRouteURL('a.md', {search:persistentSearch('?share_id=abc&wasm-preview=1')}), '/edit/a.md?wasm-preview=1');
});
