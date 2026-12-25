"""Exercise the authenticated hosted WASM path through a local proxy."""
import argparse
import json
import re
import shutil
import subprocess
import tempfile
import threading
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

from playwright.sync_api import sync_playwright, expect

ROOT = Path(__file__).resolve().parents[2]
PUBLIC_HOST = 'editor.example.test'


def assert_unauthorized_asset(endpoint):
    request = urllib.request.Request(
        endpoint + 'editor/wasm/markata.wasm',
        headers={'Host': PUBLIC_HOST},
    )
    try:
        urllib.request.urlopen(request, timeout=10)
    except urllib.error.HTTPError as error:
        assert error.code == 401, error.code
        assert error.headers.get('Cache-Control') == 'private, no-store'
        return
    raise AssertionError('unauthenticated WASM asset request was accepted')


def authenticated_proxy(upstream):
    class ForwardAuthProxy(BaseHTTPRequestHandler):
        protocol_version = 'HTTP/1.1'

        def log_message(self, *_args):
            pass

        def forward(self):
            if self.headers.get('Upgrade', '').lower() == 'websocket':
                self.send_error(501, 'WebSocket forwarding is outside this preview smoke test')
                return
            body = self.rfile.read(int(self.headers.get('Content-Length', '0')))
            headers = {
                key: value for key, value in self.headers.items()
                if key.lower() not in {'host', 'connection', 'content-length', 'transfer-encoding', 'upgrade'}
            }
            headers.update({
                'Host': PUBLIC_HOST,
                'Origin': 'https://' + PUBLIC_HOST,
                'X-Hlab-User-Id': 'usr_test_editor',
                'X-Hlab-Scopes': 'markata-editor:admin',
            })
            request = urllib.request.Request(
                upstream.rstrip('/') + self.path,
                data=body if body else None,
                headers=headers,
                method=self.command,
            )
            try:
                response = urllib.request.urlopen(request, timeout=30)
            except urllib.error.HTTPError as error:
                response = error
            with response:
                payload = response.read()
                self.send_response(response.status)
                for key, value in response.headers.items():
                    if key.lower() not in {'connection', 'content-length', 'transfer-encoding', 'keep-alive'}:
                        self.send_header(key, value)
                content_length = response.headers.get('Content-Length') if self.command == 'HEAD' else None
                self.send_header('Content-Length', content_length or str(len(payload)))
                self.end_headers()
                if payload:
                    try:
                        self.wfile.write(payload)
                    except (BrokenPipeError, ConnectionResetError):
                        pass

        do_GET = forward
        do_HEAD = forward
        do_POST = forward
        do_PUT = forward
        do_DELETE = forward

    server = ThreadingHTTPServer(('127.0.0.1', 0), ForwardAuthProxy)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    return server


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--go-binary', required=True)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix='markata-wasm-editor-') as root:
        site = Path(root) / 'site'
        shutil.copytree(ROOT / 'examples/editor-site', site)
        # This smoke test covers the renderer-compatible no-site-config path.
        (site / 'markata-go.toml').unlink(missing_ok=True)
        model_dir = site / 'static/assets/models'
        model_dir.mkdir(parents=True, exist_ok=True)
        (model_dir / 'part.stl').write_text(
            'solid part\nfacet normal 0 0 1\nouter loop\n'
            'vertex 0 0 0\nvertex 20 0 0\nvertex 0 10 0\n'
            'endloop\nendfacet\nendsolid part\n'
        )
        (model_dir / 'not-referenced.stl').write_text('solid private\nendsolid private\n')
        (site / 'posts').mkdir(exist_ok=True)
        (site / 'posts/relative-model.md').write_text(
            '---\ntitle: Relative model\nslug: relative-model\npublished: true\n---\n'
            '\n![Relative](./part.stl)\n'
        )
        relative_dir = site / 'static/relative-model'
        relative_dir.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(model_dir / 'part.stl', relative_dir / 'part.stl')
        process = subprocess.Popen(
            [
                args.go_binary, 'editor', '--listen', '127.0.0.1:0', '--workspace', str(site),
                '--public-origin', 'https://' + PUBLIC_HOST,
                '--trusted-proxy-cidr', '127.0.0.1/32',
                '--required-scope', 'markata-editor:admin',
            ],
            stderr=subprocess.PIPE, text=True,
        )
        watchdog = threading.Timer(180, process.terminate)
        watchdog.start()
        proxy = None
        try:
            endpoint = None
            for line in process.stderr:
                endpoint = re.search(r'http://127\.0\.0\.1:\d+/', line)
                if endpoint:
                    break
            if not endpoint:
                raise AssertionError('Could not start hosted-capable Go editor')
            upstream = endpoint.group(0)
            assert_unauthorized_asset(upstream)
            proxy = authenticated_proxy(upstream)
            browser_endpoint = f'http://127.0.0.1:{proxy.server_port}/'

            with sync_playwright() as driver:
                browser = driver.chromium.launch(headless=True, args=[
                    '--use-gl=angle', '--use-angle=swiftshader', '--enable-unsafe-swiftshader',
                ])
                try:
                    context = browser.new_context()
                    # Headless Chromium omits deviceMemory and reports the
                    # container CPU limit. Simulate a capable device so this
                    # test exercises the worker path.
                    context.add_init_script("""Object.defineProperty(navigator, 'deviceMemory', {get: () => 8});
                      Object.defineProperty(navigator, 'hardwareConcurrency', {get: () => 8});""")
                    page = context.new_page()
                    rendered_requests = []
                    errors = []
                    console_messages = []
                    failed_requests = []
                    page.on('request', lambda request: rendered_requests.append(request)
                            if request.url.endswith('/render') else None)
                    page.on('pageerror', lambda error: errors.append(str(error)))
                    page.on('console', lambda message: console_messages.append(message.text))
                    page.on('requestfailed', lambda request: failed_requests.append(
                        f'{request.method} {request.url}: {request.failure}'))
                    page.goto(browser_endpoint + '?wasm-preview=1')
                    expect(page.frame_locator('#preview').locator('h1')).to_be_visible(timeout=60000)
                    page.wait_for_function("""() => {
                      const editor = document.querySelector('.CodeMirror')?.CodeMirror;
                      return !!editor && typeof ready !== 'undefined' && ready;
                    }""", timeout=60000)
                    # First run opens the most recently modified post, which is
                    # posts/relative-model.md (written last above). Scratch the
                    # parity edits into another page so the later openFile of
                    # relative-model.md loads it from disk.
                    page.evaluate("() => window.MarkataSiteTree.openFile('pages/about.md')")
                    expect(page.locator('#active-file')).to_have_text('pages/about.md', timeout=30000)
                    page.evaluate("""() => document.querySelector('.CodeMirror').CodeMirror.setValue(
                      '# Native parity\\n\\nOriginal body.')""")
                    try:
                        page.wait_for_function("""() => typeof wasmReady !== 'undefined' &&
                          wasmReady && !!wasmParity""", timeout=90000)
                    except Exception:
                        state = page.evaluate("""() => ({
                          hardwareConcurrency: navigator.hardwareConcurrency,
                          deviceMemory: navigator.deviceMemory,
                          wasmReady: typeof wasmReady === 'undefined' ? null : wasmReady,
                          worker: typeof wasmWorker === 'undefined' ? null : !!wasmWorker,
                          parity: typeof wasmParity === 'undefined' ? null : wasmParity,
                          fingerprint: window.MARKATA_PREVIEW_FINGERPRINT,
                          wasmVersion: window.MARKATA_WASM_VERSION,
                          status: document.querySelector('#status')?.textContent,
                        })""")
                        raise AssertionError(json.dumps({
                            'browser': state, 'console': console_messages,
                            'page_errors': errors, 'failed_requests': failed_requests,
                        }, indent=2))
                    page.wait_for_function("""() => document.querySelector('#status').textContent
                      .includes('Preview')""", timeout=60000)
                    count = len(rendered_requests)
                    page.evaluate("""() => document.querySelector('.CodeMirror').CodeMirror.setValue(
                      '# Local WASM\\n\\nUpdated paragraph.')""")
                    expect(page.locator('#status')).to_contain_text('Quick local preview', timeout=60000)
                    preview = page.frame_locator('#preview')
                    expect(preview.locator('h1')).to_have_text('Local WASM')
                    expect(preview.locator('p')).to_contain_text('Updated paragraph.')
                    assert len(rendered_requests) == count, 'Local-only edit made a Go /render request'
                    wasm_memory_bytes = page.evaluate(
                        'window.MarkataDiagnostics.snapshot().wasm_worker_memory_bytes')
                    assert wasm_memory_bytes > 0, 'WASM worker memory was not recorded'
                    page.evaluate("""() => {
                      const editor = document.querySelector('.CodeMirror').CodeMirror;
                      editor.focus(); editor.setCursor({line: 2, ch: 1});
                    }""")
                    expect(preview.locator('p.markata-sync-position')).to_contain_text(
                        'Updated paragraph.', timeout=10000)
                    wasm_response = page.evaluate("""async () => {
                      const response = await fetch('/editor/wasm/markata.wasm', {method: 'HEAD'});
                      return {status: response.status, version: response.headers.get('X-Markata-Wasm-Version'),
                        cache: response.headers.get('Cache-Control'), cors: response.headers.get('Access-Control-Allow-Origin')};
                    }""")
                    assert wasm_response['status'] == 200, 'authorized WASM asset request failed'
                    assert wasm_response['version'], 'WASM version header is missing'
                    assert wasm_response['cache'] == 'private, no-store'
                    assert not wasm_response['cors']

                    stale_asset_pattern = re.compile(r'/editor/wasm/markata\.wasm\?v=stale-build$')
                    context.route(stale_asset_pattern, lambda route: route.fulfill(
                        status=200,
                        headers={'Content-Type': 'application/wasm', 'X-Markata-Wasm-Version': 'current-build'},
                        body='',
                    ))
                    mismatch = page.evaluate("""async () => {
                      const worker = window.MarkataWasmPreview.create('stale-build');
                      try { await worker.ready; return ''; }
                      catch (error) { return error.message; }
                      finally { worker.close(); }
                    }""")
                    assert 'version mismatch' in mismatch, mismatch

                    page.evaluate("""() => {
                      const fence = String.fromCharCode(96).repeat(3);
                      document.querySelector('.CodeMirror').CodeMirror.setValue(
                        '# Native fallback\\n\\n' + fence + 'mermaid\\ngraph LR\\nA-->B\\n' + fence);
                    }""")
                    expect(preview.locator('h1')).to_have_text('Native fallback', timeout=60000)
                    assert len(rendered_requests) > count, 'Feature Markdown did not fall back to Go'
                    # A feature render must preserve the opaque-origin sandbox,
                    # while the authenticated parent brokers the referenced STL.
                    page.evaluate("""() => document.querySelector('.CodeMirror').CodeMirror.setValue(
                        '# Local model\\n\\n![Part](/assets/models/part.stl?rx=30)')""")
                    expect(preview.locator('h1')).to_have_text('Local model', timeout=60000)
                    widget = preview.locator('[data-markata-model]')
                    expect(widget).to_have_count(1)
                    assert 'allow-same-origin' not in page.locator('#preview').get_attribute('sandbox')
                    model_requests = []
                    page.on('request', lambda request: model_requests.append(request.url)
                            if '/workspace/model?' in request.url else None)
                    widget.locator('.md-3d-model-trigger').click()
                    expect(widget.locator('.md-3d-model-fit')).to_be_enabled(timeout=30000)
                    expect(widget.locator('canvas')).to_be_visible()
                    assert len(model_requests) == 1, model_requests
                    assert 'part.stl' in model_requests[0], model_requests
                    # A request from the real frame for an unreferenced file must
                    # not trigger a parent fetch, even if that file exists.
                    denied = preview.locator('body').evaluate("""async () => {
                        const channel = new MessageChannel();
                        const answer = new Promise(resolve => {
                            channel.port1.onmessage = event => resolve(event.data);
                        });
                        parent.postMessage({type:'preview-model-request',
                            url:'/assets/models/not-referenced.stl'}, '*', [channel.port2]);
                        const result = await answer;
                        channel.port1.close();
                        return !!result.error && !result.buffer;
                    }""")
                    assert denied, 'preview could read an unreferenced model'
                    assert len(model_requests) == 1, model_requests
                    widget.locator('.md-3d-model-close').click()
                    expect(widget.locator('canvas')).to_have_count(0)
                    # Open a saved page with a known slug. The relative URL
                    # must resolve to its published directory, not the editor.
                    page.wait_for_function("""() => window.MarkataSiteTree.files().some(
                        file => file.path === 'posts/relative-model.md' && file.slug === 'relative-model')""",
                        timeout=30000)
                    page.evaluate("""async () => {
                        await window.MarkataSiteTree.openFile('posts/relative-model.md');
                    }""")
                    relative_widget = preview.locator('[data-markata-model][data-model-url="./part.stl"]')
                    expect(relative_widget).to_have_count(1, timeout=30000)
                    relative_widget.locator('.md-3d-model-trigger').click()
                    expect(relative_widget.locator('.md-3d-model-fit')).to_be_enabled(timeout=30000)
                    expect(relative_widget.locator('canvas')).to_be_visible()
                    assert len(model_requests) == 2, model_requests
                    assert 'relative-model%2Fpart.stl' in model_requests[-1], model_requests
                    relative_widget.locator('.md-3d-model-close').click()
                    assert not errors, errors
                    context.close()
                finally:
                    browser.close()
        finally:
            if proxy is not None:
                proxy.shutdown()
                proxy.server_close()
            watchdog.cancel()
            process.terminate()
            process.wait(timeout=15)


if __name__ == '__main__':
    main()
