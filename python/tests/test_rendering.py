import asyncio
import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "python/markata"))
import rendering

PAYLOAD = dict(schema_version=1, html='<p>Hello</p>', features={'code': False},
               assets=[], external_urls=[], head_html='', body_end_html='')
ASSETS_PAYLOAD = dict(schema_version=1, html='', features={'chartjs': True, 'code': False},
                      assets=[{'id': 'css/main.css', 'kind': 'style', 'placement': 'head', 'content': 'main'}],
                      external_urls=[], head_html='<style>main</style>\n', body_end_html='')
# A built renderer, e.g. `go build -o /tmp/markata ./cmd/markata-go`, enables
# end-to-end contract tests; unit tests mock the subprocess.
REAL_RENDERER = os.environ.get('MARKATA_TEST_RENDERER')
CHART = '```chartjs\n{"type":"bar","data":{"labels":["A","B"],"datasets":[{"label":"Votes","data":[1,2]}]}}\n```\n'


def completed(payload, code=0, stderr=b''):
    return subprocess.CompletedProcess([], code, json.dumps(payload).encode() if payload else b'', stderr)


class RenderingTest(unittest.TestCase):
    def test_kubernetes_labs_option(self):
        for mode in ("off", "static", "interactive"):
            with patch.object(rendering, '_command', return_value=['renderer']):
                with patch.object(subprocess, 'run', return_value=subprocess.CompletedProcess([], 0, json.dumps(PAYLOAD).encode(), b'')) as run:
                    rendering.render('lab', kubernetes_labs=mode)
            args = run.call_args.args[0]
            self.assertEqual(args[args.index('--kubernetes-labs') + 1], mode)
        for mode in ("", "bad", None, True):
            with self.assertRaisesRegex(ValueError, "kubernetes_labs"):
                rendering.render('lab', kubernetes_labs=mode)

    def test_safety_options_forwarded(self):
        cases = [
            ({}, []),
            ({'safe_attrs': True}, ['--safe-attrs']),
            ({'video_hosts': []}, ['--video-hosts=']),
            ({'video_hosts': ('videos.example.com', '.cdn.example.org', "'self'")},
             ["--video-hosts=videos.example.com,.cdn.example.org,'self'"]),
            ({'safe_attrs': True, 'video_hosts': iter(['a.example'])},
             ['--safe-attrs', '--video-hosts=a.example']),
            ({'safe_data_attrs': ['data-step-color', 'data-note']},
             ['--safe-data-attrs=data-step-color,data-note']),
            ({'safe_attrs': True, 'safe_id_prefix': 'user-content-'},
             ['--safe-attrs', '--safe-id-prefix=user-content-']),
        ]
        for kwargs, expected in cases:
            with patch.object(rendering, '_command', return_value=['renderer']):
                with patch.object(subprocess, 'run', return_value=subprocess.CompletedProcess([], 0, json.dumps(PAYLOAD).encode(), b'')) as run:
                    rendering.render('x', **kwargs)
            args = run.call_args.args[0]
            self.assertEqual([a for a in args if a.startswith(('--safe-', '--video-hosts'))], expected, kwargs)

    def test_safety_options_validated(self):
        invalid = [
            ({'safe_attrs': True, 'unsafe': True}, ValueError, 'safe_attrs cannot be combined'),
            ({'safe_attrs': 'yes'}, TypeError, 'safe_attrs must be a bool'),
            ({'safe_attrs': 1}, TypeError, 'safe_attrs must be a bool'),
            ({'video_hosts': 'videos.example.com'}, TypeError, 'not a string'),
            ({'video_hosts': b'videos.example.com'}, TypeError, 'not a string'),
            ({'video_hosts': [1]}, TypeError, 'entries must be strings'),
            ({'video_hosts': ['']}, ValueError, 'invalid video_hosts entry'),
            ({'video_hosts': ['a.example,b.example']}, ValueError, 'invalid video_hosts entry'),
            ({'video_hosts': ['"a.example"']}, ValueError, 'invalid video_hosts entry'),
            ({'video_hosts': ['a.example\n--unsafe']}, ValueError, 'invalid video_hosts entry'),
        ]
        with patch.object(rendering, '_command', return_value=['renderer']):
            with patch.object(subprocess, 'run') as run:
                for kwargs, error, message in invalid:
                    with self.assertRaisesRegex(error, message):
                        rendering.render('x', **kwargs)
        run.assert_not_called()

    def test_chart_table_option(self):
        for mode in ("auto", "open", "closed"):
            with patch.object(rendering, '_command', return_value=['renderer']):
                with patch.object(subprocess, 'run', return_value=completed(PAYLOAD)) as run:
                    rendering.render('chart', chart_table=mode)
            args = run.call_args.args[0]
            self.assertEqual(args[args.index('--chart-table') + 1], mode)
        with patch.object(rendering, '_command', return_value=['renderer']):
            with patch.object(subprocess, 'run', return_value=completed(PAYLOAD)) as run:
                rendering.render('chart')
        args = run.call_args.args[0]
        self.assertEqual(args[args.index('--chart-table') + 1], 'auto')
        for mode in ("", "collapsed", None, True):
            with patch.object(subprocess, 'run') as run:
                with self.assertRaisesRegex(ValueError, "chart_table"):
                    rendering.render('chart', chart_table=mode)
            run.assert_not_called()

    def test_assets_command(self):
        with patch.object(rendering, '_command', return_value=['renderer', 'render', '--json']) as command:
            with patch.object(subprocess, 'run', return_value=completed(ASSETS_PAYLOAD)) as run:
                result = rendering.assets(['chartjs', 'mermaid'], inline=True, asset_base='/md',
                                          mermaid_mode='client')
        command.assert_called_once_with(True, '/md', False)
        args = run.call_args.args[0]
        self.assertIn('--assets-only', args)
        self.assertEqual(args[args.index('--features') + 1], 'chartjs,mermaid')
        self.assertEqual(args[args.index('--mermaid-mode') + 1], 'client')
        self.assertEqual(run.call_args.kwargs['stdin'], subprocess.DEVNULL)
        self.assertNotIn('input', run.call_args.kwargs)
        self.assertNotIn('shell', run.call_args.kwargs)
        self.assertEqual(result.html, '')
        self.assertEqual(result.assets, tuple(ASSETS_PAYLOAD['assets']))
        self.assertEqual(result.head_html, ASSETS_PAYLOAD['head_html'])
        with patch.object(rendering, '_command', return_value=['renderer']):
            with patch.object(subprocess, 'run', return_value=completed(ASSETS_PAYLOAD)) as run:
                rendering.assets()
        self.assertNotIn('--features', run.call_args.args[0])

    def test_assets_argument_validation(self):
        for features, error in [('chartjs', TypeError), (b'chartjs', TypeError), ([1], TypeError),
                                (['chartjs,mermaid'], ValueError)]:
            with patch.object(subprocess, 'run') as run:
                with self.assertRaises(error):
                    rendering.assets(features)
            run.assert_not_called()
        for kwargs in [{'mermaid_mode': 'cli'}, {'kubernetes_labs': 'live'}]:
            with self.assertRaises(ValueError):
                rendering.assets(['chartjs'], **kwargs)

    def test_assets_unknown_feature_is_render_error(self):
        message = b'unknown standalone feature "sparkles"; valid features: admonitions, chartjs'
        with patch.object(rendering, '_command', return_value=['renderer']):
            with patch.object(subprocess, 'run', return_value=completed(None, 1, message)):
                with self.assertRaisesRegex(rendering.RenderError, 'valid features: admonitions'):
                    rendering.assets(['sparkles'])

    def test_sync_protocol_and_document_escaping(self):
        with patch.object(rendering, '_command', return_value=['renderer']) as command:
            with patch.object(subprocess, 'run', return_value=subprocess.CompletedProcess([], 0, json.dumps(PAYLOAD).encode(), b'')) as run:
                result = rendering.render('hello $(echo injected)', inline_assets=True)
        self.assertEqual(run.call_args.kwargs['input'], b'hello $(echo injected)')
        self.assertNotIn('shell', run.call_args.kwargs)
        command.assert_called_once_with(True, '/markata-assets', False)
        self.assertIn('&lt;unsafe&gt;', result.document('<unsafe>'))
        self.assertIn('lang="&quot;"', result.document(lang='"'))

    def test_bad_protocol_and_process_errors(self):
        for stdout, stderr, code in [(b'bad json', b'', 0), (b'{}', b'', 0),
                                     (b'{"schema_version":2}', b'', 0), (b'', b'failed', 1)]:
            with self.assertRaises(rendering.RenderError):
                rendering._result(stdout, stderr, code)

    def test_timeout_is_render_error(self):
        with patch.object(rendering, '_command', return_value=['renderer']):
            with patch.object(subprocess, 'run', side_effect=subprocess.TimeoutExpired('renderer', 1)):
                with self.assertRaises(rendering.RenderError):
                    rendering.render('hello')

    def test_missing_binary_is_actionable(self):
        with patch.object(rendering.Path, 'is_file', return_value=False):
            with self.assertRaisesRegex(rendering.RenderError, 'official Markata binary wheel'):
                rendering.render('hello')

    @unittest.skipIf(os.name == "nt", "POSIX executable permissions")
    def test_binary_permissions_prepared_on_first_render(self):
        with tempfile.TemporaryDirectory() as folder:
            binary = Path(folder) / 'bin/markata'
            binary.parent.mkdir()
            binary.write_bytes(b'binary')
            binary.chmod(0o644)
            with patch.object(rendering, '__file__', str(Path(folder) / 'rendering.py')):
                command = rendering._command(False, '/assets', False)
            self.assertEqual(command[0], str(binary))
            self.assertTrue(os.access(binary, os.X_OK))

    @unittest.skipIf(os.name == "nt", "POSIX executable permissions")
    def test_executable_binary_needs_no_permission_write(self):
        with tempfile.TemporaryDirectory() as folder:
            binary = Path(folder) / 'bin/markata'
            binary.parent.mkdir()
            binary.write_bytes(b'binary')
            binary.chmod(0o555)
            with patch.object(rendering, '__file__', str(Path(folder) / 'rendering.py')):
                with patch.object(Path, 'chmod', side_effect=PermissionError('read-only installation')):
                    command = rendering._command(False, '/assets', False)
            self.assertEqual(command[0], str(binary))

    def test_wheel_injection_preserves_entrypoint_and_records(self):
        spec = importlib.util.spec_from_file_location('wheel_patch', ROOT / 'scripts/add-python-renderer-to-wheels.py')
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        with tempfile.TemporaryDirectory() as folder:
            wheel = Path(folder) / 'markata.whl'
            with zipfile.ZipFile(wheel, 'w') as archive:
                archive.writestr('markata/__init__.py', 'def main(): pass\n')
                archive.writestr('markata-1.dist-info/RECORD', '')
                binary_info = zipfile.ZipInfo('markata/bin/markata')
                binary_info.external_attr = 0o755 << 16
                archive.writestr(binary_info, b'binary')
            module.add_renderer(wheel)
            with zipfile.ZipFile(wheel) as archive:
                self.assertIn(b'def main()', archive.read('markata/__init__.py'))
                self.assertIn(b'from .rendering import', archive.read('markata/__init__.py'))
                self.assertIn('markata/rendering.py', archive.namelist())
                self.assertIn('markata/pool.py', archive.namelist())
                self.assertIn(b'from .pool import RendererPool', archive.read('markata/__init__.py'))
                self.assertIn(b' assets,', archive.read('markata/__init__.py'))
                self.assertEqual(archive.getinfo('markata/bin/markata').external_attr >> 16, 0o755)
                record = archive.read('markata-1.dist-info/RECORD').decode()
                for name, source in (
                    ('lucide.txt', 'pkg/plugins/standalone_icons/LICENSE'),
                    ('gomathgo/LICENSE', 'third_party/gomathgo/LICENSE'),
                    ('gomathgo/NOTICE', 'third_party/gomathgo/NOTICE'),
                    ('perfect-freehand/LICENSE', 'third_party/perfect-freehand/LICENSE'),
                    ('perfect-freehand/NOTICE', 'third_party/perfect-freehand/NOTICE'),
                    ('roughjs/LICENSE', 'third_party/roughjs/LICENSE'),
                    ('roughjs/NOTICE', 'third_party/roughjs/NOTICE'),
                ):
                    notice = archive.read('markata-1.dist-info/licenses/' + name)
                    self.assertEqual(notice, (ROOT / source).read_bytes())
                    self.assertIn(','.join(module.record('markata-1.dist-info/licenses/' + name, notice)), record)
                self.assertIn(','.join(module.record('markata/rendering.py', archive.read('markata/rendering.py'))), record)
                self.assertIn(','.join(module.record('markata/pool.py', archive.read('markata/pool.py'))), record)


class AsyncRenderingTest(unittest.IsolatedAsyncioTestCase):
    async def test_kubernetes_labs_option(self):
        program = 'import sys; print(' + repr(json.dumps(PAYLOAD)) + ')'
        original = asyncio.create_subprocess_exec
        with patch.object(rendering, '_command', side_effect=lambda *_: [sys.executable, '-c', program]):
            with patch.object(asyncio, 'create_subprocess_exec', wraps=original) as spawn:
                for mode in ("off", "static", "interactive"):
                    await rendering.render_async('lab', kubernetes_labs=mode)
                    args = spawn.call_args.args
                    self.assertEqual(args[args.index('--kubernetes-labs') + 1], mode)
        for mode in ("", "bad", None, True):
            with self.assertRaisesRegex(ValueError, "kubernetes_labs"):
                await rendering.render_async('lab', kubernetes_labs=mode)

    async def test_safety_options_forwarded(self):
        program = 'import sys; print(' + repr(json.dumps(PAYLOAD)) + ')'
        original = asyncio.create_subprocess_exec
        with patch.object(rendering, '_command', side_effect=lambda *_: [sys.executable, '-c', program]):
            with patch.object(asyncio, 'create_subprocess_exec', wraps=original) as spawn:
                await rendering.render_async('x', safe_attrs=True, video_hosts=['videos.example.com'])
                args = spawn.call_args.args
                self.assertIn('--safe-attrs', args)
                self.assertIn('--video-hosts=videos.example.com', args)
                await rendering.render_async('x')
                self.assertFalse([a for a in spawn.call_args.args if a.startswith(('--safe-attrs', '--video-hosts'))])
        with self.assertRaisesRegex(ValueError, 'safe_attrs cannot be combined'):
            await rendering.render_async('x', safe_attrs=True, unsafe=True)

    async def test_chart_table_option(self):
        program = 'import sys; print(' + repr(json.dumps(PAYLOAD)) + ')'
        original = asyncio.create_subprocess_exec
        with patch.object(rendering, '_command', side_effect=lambda *_: [sys.executable, '-c', program]):
            with patch.object(asyncio, 'create_subprocess_exec', wraps=original) as spawn:
                for mode in ("auto", "open", "closed"):
                    await rendering.render_async('chart', chart_table=mode)
                    args = spawn.call_args.args
                    self.assertEqual(args[args.index('--chart-table') + 1], mode)
        with self.assertRaisesRegex(ValueError, "chart_table"):
            await rendering.render_async('chart', chart_table='collapsed')

    async def test_real_subprocess_protocol(self):
        program = 'import sys; sys.stdin.read(); print(' + repr(json.dumps(PAYLOAD)) + ')'
        with patch.object(rendering, '_command', return_value=[sys.executable, '-c', program]):
            result = await rendering.render_async('hello')
        self.assertEqual(result.html, PAYLOAD['html'])

    async def test_timeout_and_cancellation_reap_process(self):
        original = asyncio.create_subprocess_exec
        processes = []
        async def spawn(*args, **kwargs):
            process = await original(*args, **kwargs)
            processes.append(process)
            return process
        command = [sys.executable, '-c', 'import time; time.sleep(30)']
        with patch.object(rendering, '_command', return_value=command):
            with patch.object(asyncio, 'create_subprocess_exec', side_effect=spawn):
                with self.assertRaises(rendering.RenderError):
                    await rendering.render_async('', timeout=0.05)
                self.assertIsNotNone(processes[0].returncode)
                task = asyncio.create_task(rendering.render_async(''))
                while len(processes) < 2:
                    await asyncio.sleep(0.01)
                task.cancel()
                with self.assertRaises(asyncio.CancelledError):
                    await task
                self.assertIsNotNone(processes[1].returncode)

@unittest.skipUnless(REAL_RENDERER, 'set MARKATA_TEST_RENDERER to a built markata-go binary')
class RealRendererContractTest(unittest.TestCase):
    """End-to-end checks of the asset query and chart table against the Go renderer."""

    def setUp(self):
        patcher = patch.object(rendering, '_command', side_effect=self._command)
        patcher.start()
        self.addCleanup(patcher.stop)

    @staticmethod
    def _command(inline_assets, asset_base, unsafe):
        command = [REAL_RENDERER, 'render', '--json', '--asset-base', asset_base]
        if inline_assets:
            command.append('--inline-assets')
        if unsafe:
            command.append('--unsafe')
        return command

    def test_assets_equal_render_assets(self):
        documents = [
            '# Plain\n',
            CHART,
            '```mermaid\nflowchart TD\n A-->B\n```\n',
            '!!! note\n    Hi\n\n```python\nprint(1)\n```\n\n' + CHART,
            '::: md-tabs\n\n:::: md-tab {label="A"}\nA\n::::\n:::\n\n::: md-scrolly\n:::: md-step\nA\n::::\n:::\n',
        ]
        for inline in (False, True):
            for mermaid_mode in ('client', 'go'):
                for source in documents:
                    with self.subTest(inline=inline, mermaid_mode=mermaid_mode, source=source[:20]):
                        page = rendering.render(source, inline_assets=inline, mermaid_mode=mermaid_mode)
                        features = [name for name, on in page.features.items() if on]
                        query = rendering.assets(features, inline=inline, mermaid_mode=mermaid_mode)
                        expected = tuple(a for a in page.assets if not a['id'].startswith('generated-'))
                        self.assertEqual(query.assets, expected)
                        self.assertEqual(query.head_html, page.head_html)
                        self.assertEqual(query.html, '')

    def test_vendor_libraries(self):
        query = rendering.assets(['chartjs', 'mermaid'], inline=True, mermaid_mode='client')
        ids = [asset['id'] for asset in query.assets]
        self.assertIn('assets/vendor/chartjs/chart.min.js', ids)
        self.assertIn('assets/vendor/mermaid/mermaid.min.js', ids)
        self.assertNotIn('<script src=', query.body_end_html)
        linked = rendering.assets(['chartjs'], asset_base='/md')
        self.assertIn('<script src="/md/assets/vendor/chartjs/chart.min.js"></script>', linked.body_end_html)

    def test_self_hosted_vendor_libraries(self):
        # Reports' exact call: the only source of the complete Mermaid library.
        root = ROOT / 'pkg/themes/default/static'
        libraries = {'assets/vendor/mermaid/mermaid.min.js': ('.mermaid=', 1 << 20),
                     'assets/vendor/chartjs/chart.min.js': ('Chart.js v', 100 << 10)}
        inline = rendering.assets(["chartjs", "mermaid"], inline=True, mermaid_mode="client")
        linked = rendering.assets(["chartjs", "mermaid"], mermaid_mode="client")
        for asset_id, (marker, minimum) in libraries.items():
            for result in (inline, linked):
                asset = next(a for a in result.assets if a['id'] == asset_id)
                self.assertGreater(len(asset['content']), minimum)
                self.assertIn(marker, asset['content'])
                self.assertEqual(asset['content'], (root / asset_id).read_text())
            tag = '<script src="/markata-assets/' + asset_id + '"></script>'
            self.assertIn(tag, linked.body_end_html)
            self.assertNotIn(tag, inline.body_end_html)
            self.assertIn(marker, inline.body_end_html)

    def test_unknown_feature_lists_valid_names(self):
        with self.assertRaisesRegex(rendering.RenderError, r'"sparkles".*valid features: .*chartjs.*tabs'):
            rendering.assets(['sparkles'])

    def test_chart_table_modes(self):
        open_tag, closed_tag = '<details class="chartjs-data" open>', '<details class="chartjs-data">'
        self.assertIn(open_tag, rendering.render(CHART).html)
        self.assertIn(open_tag, rendering.render(CHART, chart_table='auto').html)
        self.assertIn(closed_tag, rendering.render(CHART, chart_table='closed').html)
        self.assertIn(open_tag, rendering.render(CHART, chart_table='open').html)

        def init(result):
            return ''.join(a['content'] for a in result.assets if a['id'].startswith('generated-'))
        # auto: data stays visible without JavaScript; a successful init collapses it.
        # Chart IDs are content-hashed (chartjs-<hash>-N); match the stable suffix.
        self.assertIn("-1-data > details')", init(rendering.render(CHART)))
        self.assertIn("const data = null;", init(rendering.render(CHART, chart_table='open')))
        with tempfile.TemporaryDirectory() as folder:
            Path(folder, 'markata-go.toml').write_text('[markata-go]\ntitle = "Site"\n')
            self.assertIn(open_tag, rendering.render(CHART, workspace=folder).html)


class AppearanceDocumentTest(unittest.TestCase):
    def test_site_defaults_apply_without_explicit_document_options(self):
        defaults = {'data-theme': 'light', 'data-palette': 'everforest-light',
                    'data-aesthetic': 'minimal', 'data-fontpack': 'system', 'data-text-size': 'small'}
        appearance = rendering.Appearance('', {}, (), (), '/assets',
                                          {key: [value] for key, value in defaults.items()}, defaults)
        result = rendering._result(json.dumps(PAYLOAD).encode(), b'', 0)
        document = result.document(appearance=appearance)
        for key, value in defaults.items():
            self.assertIn(f'{key}="{value}"', document)

    def test_feature_head_html_excludes_shared_styles(self):
        result = rendering.RenderResult(
            html='', features={}, assets=(
                {'id': 'css/main.css', 'kind': 'style', 'placement': 'head', 'content': 'shared'},
                {'id': 'css/code.css', 'kind': 'style', 'placement': 'head', 'content': 'feature'},
            ), external_urls=(), head_html='', body_end_html='',
        )
        self.assertEqual(result.feature_head_html, '<style>feature</style>')

    def test_document_site_layout_and_escaping(self):
        result = rendering._result(json.dumps(PAYLOAD).encode(), b'', 0)
        document = result.document('<title>', lang='"')
        self.assertIn('class="post h-entry"', document)
        self.assertIn('class="post-content e-content"', document)
        self.assertIn('&lt;title&gt;', document)
        self.assertNotIn("addEventListener('message'", document)
        self.assertIn('color-scheme:dark', document)
        self.assertIn('color-scheme:light', result.document(mode='light'))
        with self.assertRaises(ValueError):
            result.document(mode='invalid')

    def test_catalog_validation_and_bridge(self):
        presentation = rendering.Appearance('', {}, (), (), '/assets', {
            'data-palette': ['ayu-dark'], 'data-theme': ['dark'],
            'data-aesthetic': ['minimal'], 'data-fontpack': ['system'],
            'data-text-size': ['large'],
        })
        result = rendering._result(json.dumps(PAYLOAD).encode(), b'', 0)
        document = result.document(appearance=presentation, palette='ayu-dark', appearance_bridge=True)
        self.assertIn('e.source!==parent', document)
        self.assertIn('values.includes(value)', document)
        with self.assertRaises(ValueError):
            result.document(appearance=presentation, palette='unknown')


class AppearanceAssetsTest(unittest.TestCase):
    def test_rebased_fonts_and_control_styles(self):
        import base64
        files = {
            'css/palette.css': b"--palette-manifest: '[{\"name\":\"ayu-dark\"}]';",
            'css/aesthetic.css': b"--aesthetic-manifest: '[{\"name\":\"minimal\"}]';",
            'css/fonts.css': b"--fontpack-manifest: '[{\"name\":\"system\"}]'; @font-face{src:url('/assets/fonts/a.woff2')}",
        }
        payload = dict(schema_version=1, picker_html='<button>Colors</button>',
                       assets={key: base64.b64encode(value).decode() for key, value in files.items()},
                       styles=['css/main.css', 'css/components.css', 'css/palette.css'], scripts=[])
        process = subprocess.CompletedProcess([], 0, json.dumps(payload).encode(), b'')
        with patch.object(rendering, '_command', return_value=['renderer']):
            with patch.object(subprocess, 'run', return_value=process):
                presentation = rendering.appearance(asset_base='/custom')
        self.assertIn(b"url('/custom/assets/fonts/a.woff2')", presentation.assets['css/fonts.css'])
        self.assertIn('/custom/css/main.css', presentation.head_html)
        self.assertNotIn('main.css', presentation.controls_head_html)
        self.assertIn('/custom/css/palette.css', presentation.controls_head_html)
        self.assertEqual(presentation.choices['data-palette'], ['ayu-dark'])


if __name__ == '__main__':
    unittest.main()
