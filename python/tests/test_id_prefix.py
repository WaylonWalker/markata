"""id_prefix lets several Markata renders share one page without id collisions."""
import asyncio
import collections
import json
import os
import re
import subprocess
import sys
import unittest
from html.parser import HTMLParser
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "python"))

from markata import rendering
from markata.pool import RendererPool

PAYLOAD = dict(schema_version=1, html='<p>Hello</p>', features={'code': False},
               assets=[], external_urls=[], head_html='', body_end_html='')
INVALID = ("", "1note", "-note", "note 42", "note:42", "nöte", '"><x', 42, True)

# Echoes the request options so pool forwarding can be checked without Go.
ECHO_RENDERER = r'''
import json, sys
for line in sys.stdin:
    request = json.loads(line)
    if request["op"] == "capabilities":
        response = {"id": request["id"], "ok": True, "capabilities": {"schema_version": 1}}
    else:
        response = {"id": request["id"], "ok": True, "result": {
            "schema_version": 1, "html": json.dumps(request["options"], sort_keys=True),
            "features": {}, "assets": [], "external_urls": [], "head_html": "", "body_end_html": ""}}
    print(json.dumps(response), flush=True)
'''


class IDPrefixArgumentsTest(unittest.TestCase):
    def test_render_forwards_valid_prefix(self):
        with patch.object(rendering, '_command', side_effect=lambda *_: ['renderer']):
            with patch.object(subprocess, 'run', return_value=subprocess.CompletedProcess([], 0, json.dumps(PAYLOAD).encode(), b'')) as run:
                rendering.render('# A', id_prefix='note-42-')
                args = run.call_args.args[0]
                self.assertEqual(args[args.index('--id-prefix') + 1], 'note-42-')
                rendering.render('# A')
                self.assertNotIn('--id-prefix', run.call_args.args[0])

    def test_render_rejects_invalid_prefix_before_spawning(self):
        with patch.object(subprocess, 'run') as run:
            for prefix in INVALID:
                with self.assertRaisesRegex(ValueError, "id_prefix"):
                    rendering.render('# A', id_prefix=prefix)
        run.assert_not_called()


class IDPrefixAsyncTest(unittest.IsolatedAsyncioTestCase):
    async def test_render_async_forwards_and_validates(self):
        program = 'import sys; sys.stdin.read(); print(' + repr(json.dumps(PAYLOAD)) + ')'
        original = asyncio.create_subprocess_exec
        with patch.object(rendering, '_command', side_effect=lambda *_: [sys.executable, '-c', program]):
            with patch.object(asyncio, 'create_subprocess_exec', wraps=original) as spawn:
                await rendering.render_async('# A', id_prefix='Note_1-')
                args = spawn.call_args.args
                self.assertEqual(args[args.index('--id-prefix') + 1], 'Note_1-')
        for prefix in INVALID:
            with self.assertRaisesRegex(ValueError, "id_prefix"):
                await rendering.render_async('# A', id_prefix=prefix)

    async def test_pool_sends_prefix_per_request(self):
        pool = RendererPool(workers=1, command=[sys.executable, "-u", "-c", ECHO_RENDERER])
        async with pool as renderer:
            first = json.loads((await renderer.render("# A", id_prefix="a-")).html)
            second = json.loads((await renderer.render("# A")).html)
            self.assertEqual(first["id_prefix"], "a-")
            self.assertNotIn("id_prefix", second)
            for prefix in INVALID:
                with self.assertRaisesRegex(ValueError, "id_prefix"):
                    await renderer.render("# A", id_prefix=prefix)


class _IDs(HTMLParser):
    REFS = {"aria-controls", "aria-describedby", "aria-labelledby", "for", "headers"}

    def __init__(self):
        super().__init__()
        self.ids, self.refs = [], []

    def handle_starttag(self, tag, attrs):
        for name, value in attrs:
            if value is None:
                continue
            if name == "id":
                self.ids.append(value)
            elif name in self.REFS:
                self.refs += value.split()
            elif name in ("href", "xlink:href") and value.startswith("#") and len(value) > 1:
                self.refs.append(value[1:])
            self.refs += re.findall(r"url\(#([^)\s]+)\)", value)

    handle_startendtag = handle_starttag


def _real_binary():
    configured = os.environ.get("MARKATA_TEST_BINARY")
    bundled = ROOT / "python/markata/bin" / ("markata.exe" if os.name == "nt" else "markata")
    if configured:
        return configured
    return str(bundled) if bundled.is_file() else None


@unittest.skipUnless(_real_binary(), "set MARKATA_TEST_BINARY or build python/markata/bin/markata")
class IDPrefixRealRendererTest(unittest.TestCase):
    """Camp renders each note separately and shows several on one page."""

    def render(self, source, prefix):
        command = [_real_binary(), "render", "--json", "--asset-base", "/markata-assets"]
        with patch.object(rendering, '_command', return_value=command):
            return rendering.render(source, id_prefix=prefix)

    def test_two_notes_on_one_page(self):
        source = (ROOT / "pkg/plugins/testdata/id_prefix/components.md").read_text()
        notes = [self.render(source, "note-41-"), self.render(source, "note-42-")]
        page = _IDs()
        page.feed("".join(note.html for note in notes))
        duplicates = [i for i, n in collections.Counter(page.ids).items() if n > 1]
        self.assertEqual(duplicates, [])
        self.assertTrue(all(i.startswith(("note-41-", "note-42-")) for i in page.ids), page.ids)
        unresolved = set(page.refs) - set(page.ids)
        self.assertEqual(unresolved, {"host-anchor", "host-label"})  # left for the host page
        scripts = "".join(a.get("content", "") for note in notes for a in note.assets
                          if a["id"].startswith("generated"))
        lookups = re.findall(r"getElementById\('([^']+)'\)", scripts)
        self.assertTrue(lookups)
        self.assertTrue(set(lookups) <= set(page.ids), set(lookups) - set(page.ids))

    def test_invalid_prefix_from_go_is_render_error(self):
        command = [_real_binary(), "render", "--json", "--id-prefix", "1bad"]
        process = subprocess.run(command, input=b"# A", capture_output=True, check=False)
        with self.assertRaisesRegex(rendering.RenderError, "id prefix"):
            rendering._result(process.stdout, process.stderr, process.returncode)


if __name__ == "__main__":
    unittest.main()
