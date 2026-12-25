"""Run against an installed official binary wheel on each supported CI OS."""
import asyncio
from html.parser import HTMLParser
from pathlib import Path
from unittest.mock import patch
from markata import render, render_async, RendererPool

source = '# Hello\n\n```mermaid\ngraph TD\nA-->B\n```\n\n```chartjs\n{"type":"bar","data":{"labels":["A"],"datasets":[{"data":[1]}]}}\n```'
result = render(source, inline_assets=True)
assert '<h1' in result.html
assert result.features['mermaid'] and result.features['chartjs']
assert result.external_urls == ()
class AssetParser(HTMLParser):
    def handle_starttag(self, tag, attrs):
        assert tag != "link", "inline output contains external CSS"
        assert tag != "script" or "src" not in dict(attrs), "inline output contains external JS"
AssetParser().feed(result.head_html + result.body_end_html)
assert '<style>' in result.head_html
assert '<!doctype html>' in result.document()
parity = render(
    '> [!WARNING]\n> Careful.\n\n```csv\na,b\n1,2\n```\n\n![Demo](clip.mp4)\n\n'
    '::: wa-qr {value="https://markata.dev"}\n:::\n\nSee [[some-post|Some post]].\n\n'
    'https://youtu.be/dQw4w9WgXcQ',
    inline_assets=True,
)
assert 'class="admonition warning"' in parity.html and parity.features['github_alerts']
assert parity.features['csv'] and parity.features['video'] and parity.features['qr']
assert parity.features['youtube'] and parity.features['site_only_fallbacks']
assert '[[' not in parity.html and '[!WARNING]' not in parity.html and '<iframe' not in parity.html
assert parity.external_urls == ()
AssetParser().feed(parity.head_html + parity.body_end_html)
print('Site-parity Markdown transforms render offline through the wheel.')
async_result = asyncio.run(render_async('# Async'))
assert 'Async' in async_result.html
print('Python sync/async renderer and inline browser dependencies verified.')

# An executable installed wheel must render even when site-packages cannot be changed.
with patch.object(Path, 'chmod', side_effect=PermissionError('read-only installation')):
    assert 'Read-only sync' in render('# Read-only sync').html
    assert 'Read-only async' in asyncio.run(render_async('# Read-only async')).html
print('Installed wheel renders without permission writes.')


async def smoke_pool():
    async with RendererPool(workers=2) as pool:
        results = await asyncio.gather(
            pool.render("# Warm one"),
            pool.render("# Warm two"),
            pool.render("# Reused worker"),
        )
        assert all("Warm" in item.html or "Reused" in item.html for item in results)

asyncio.run(smoke_pool())
print('Persistent pool and worker reuse verified against the bundled binary.')
