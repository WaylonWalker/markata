import {test} from 'node:test';
import assert from 'node:assert/strict';
import {editorRouteURL, parseEditorRoute, routesEnabled} from './editor-route.js';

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
    '/edit/a/./b.md', '/edit/a%5Cb.md', '/edit/a%00.md', '/edit/%E0%A4%A.md', '/edit/posts/']) {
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
