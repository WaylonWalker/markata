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
                self.assertEqual(archive.getinfo('markata/bin/markata').external_attr >> 16, 0o755)
                record = archive.read('markata-1.dist-info/RECORD').decode()
                for name, source in (
                    ('lucide.txt', 'pkg/plugins/standalone_icons/LICENSE'),
                    ('gomathgo/LICENSE', 'third_party/gomathgo/LICENSE'),
                    ('gomathgo/NOTICE', 'third_party/gomathgo/NOTICE'),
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
