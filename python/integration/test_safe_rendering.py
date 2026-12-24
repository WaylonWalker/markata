"""Multi-user safety options against the real bundled renderer, not mocks.

Run against an installed wheel, or a source checkout with the Go binary at
python/markata/bin/markata and PYTHONPATH=python.
"""
import asyncio
import re
import unittest
from html.parser import HTMLParser

from markata.pool import RendererPool
from markata.rendering import render, render_async

GOOD = "https://videos.example.com/clip.mp4"

# One attack per entry; every payload uses the marker "pwn".
ATTACKS = [
    '::: md-card {onclick="pwn()" ONMOUSEOVER="pwn()" style="background:url(javascript:pwn)"}\nx\n:::',
    '::: md-card {data-x" onclick="pwn()" href="javascript:pwn()" xlink:href="javascript:pwn"}\nx\n:::',
    '::: md-card" onclick="pwn() {#a"b .c\'d}\nx\n:::',
    "# Heading {onclick=pwn style=pwn tabindex=0}",
    "Paragraph\n{style=position:fixed onclick=pwn}",
    "![a](a.png){onerror=pwn srcset=javascript:pwn style=pwn}",
    "<https://example.com>{href=javascript:pwn}",
    "[x](javascript:pwn()) [y](JaVaScRiPt:pwn) [z](&#106;avascript:pwn) [w](<java\tscript:pwn>)",
    "[v](vbscript:pwn) [d](data:text/html,pwn) [m](ms-msdt:/pwn) <javascript:pwn>",
    "![s](data:image/svg+xml;base64,cHdu) ![j](javascript:pwn)",
    "<img src=x onerror=pwn()> <script>pwn()</script> <svg onload=pwn()>",
    '!!! note "<img src=x onerror=pwn()>"\n    body',
    ':::: md-tabs\n::: md-tab {label="<img src=x onerror=pwn()>"}\nx\n:::\n::::',
    '::: md-card {data-markata-model="" data-model-format="stl" data-model-url="https://example.com/pwn.stl"}\nx\n:::',
    '::: md-card {data-hx-on-click="pwn()" data-hx-post="/pwn" data-hx-trigger="load" hx-get="/pwn" x-init="pwn()" :class="pwn"}\nx\n:::',
    '::: md-card {data-bind="click: pwn" data-ng-init="pwn()" data-method="delete" popover="auto" is="pwn-el"}\nx\n:::',
]

FRAMEWORK = ("hx-", "x-", "ng-", "bind", "method", ":", "@")

ALLOWED_TEXT = ("id", "class", "role", "title", "alt", "aria-label")
URL_ATTRS = {"href", "src", "action", "formaction", "srcset", "poster", "xlink:href", "data", "ping"}


class _Collect(HTMLParser):
    def __init__(self):
        super().__init__()
        self.tags = []

    def handle_starttag(self, tag, attrs):
        self.tags.append((tag, attrs))

    handle_startendtag = handle_starttag


def _tags(html):
    parser = _Collect()
    parser.feed(html)
    return parser.tags


class SafeAttrsTest(unittest.TestCase):
    def assert_inert(self, source, html):
        for tag, attrs in _tags(html):
            self.assertNotIn(tag, {"script", "iframe", "object", "embed", "form", "base"}, (source, html))
            for name, value in attrs:
                value = (value or "").lower()
                self.assertFalse(name.startswith("on"), (source, html))
                self.assertNotIn("pwn", name, (source, html))
                self.assertFalse(name.removeprefix("data-").startswith(FRAMEWORK), (source, html))
                self.assertNotIn(name, {"is", "popover"}, (source, html))
                if name in URL_ATTRS:
                    compact = "".join(value.split())
                    self.assertFalse(compact.startswith(("javascript:", "vbscript:", "data:text")), (source, html))
                elif "pwn" in value:
                    self.assertTrue(name in ALLOWED_TEXT or name.startswith(("data-", "aria-")), (source, name, html))

    def test_adversarial_sources_render_inert(self):
        for source in ATTACKS:
            result = render(source, inline_assets=True, safe_attrs=True)
            self.assert_inert(source, result.html)
            self.assertNotIn("data-markata-model", result.html)
            self.assertFalse(result.features.get("stl_model"))

    def test_allowlist_and_components_survive(self):
        source = ('::: md-grid {#plan .wide data-columns="3" aria-label="Plan" role="list" title="T" style="color:red"}\n'
                  "::: md-stat\n**4**\n:::\n:::\n\n"
                  ':::: md-tabs\n::: md-tab {label="One"}\nfirst\n:::\n::::\n')
        html = render(source, safe_attrs=True).html
        self.assertIn('<div id="plan" class="md-grid wide" aria-label="Plan" data-columns="3" role="list" title="T">', html)
        self.assertIn("data-md-tabs", html)
        self.assertIn(">One</button>", html)
        self.assertNotIn("color:red", html)
        self.assertEqual(html, render(source.replace(' style="color:red"', '')).html)

    def test_default_mode_drops_framework_data_and_hosts_can_extend(self):
        source = '::: md-card {data-hx-post="/x" hx-on-click="x" data-tone="info" data-step-color="red"}\nx\n:::'
        self.assertIn('<div class="md-card" data-tone="info">', render(source).html)
        extended = render(source, safe_attrs=True, safe_data_attrs=["data-step-color"]).html
        self.assertIn('<div class="md-card" data-step-color="red" data-tone="info">', extended)

    def test_safe_id_prefix(self):
        source = "# Intro {#chartjs-1}\n\n[back](#chartjs-1) [host](#comments)\n\n```chartjs\n" \
                 '{"type":"bar","data":{"labels":["a"],"datasets":[{"data":[1]}]}}\n```'
        html = render(source, safe_attrs=True, safe_id_prefix="user-content-").html
        self.assertIn('<h1 id="user-content-chartjs-1">', html)
        self.assertIn('href="#user-content-chartjs-1"', html)
        self.assertIn('href="#comments"', html)
        # Generated chart IDs are content-hashed (chartjs-<hash>-N) and stay unprefixed.
        canvas = re.search(r'<canvas id="(chartjs-[0-9a-f]+-1)"', html)
        self.assertIsNotNone(canvas, html)
        self.assertEqual(html.count(f'id="{canvas.group(1)}"'), 1)

    def test_safe_attrs_rejects_unsafe(self):
        with self.assertRaisesRegex(ValueError, "safe_attrs cannot be combined"):
            render("x", safe_attrs=True, unsafe=True)


class VideoHostsTest(unittest.TestCase):
    def test_only_listed_hosts_play(self):
        source = "\n\n".join(f"![Clip]({url})" for url in [
            GOOD,
            "https://evil.example/clip.mp4",
            "https://videos.example.com@evil.example/clip.mp4",
            "https://videos.example.com.evil.example/clip.mp4",
            "http://videos.example.com/clip.mp4",
            "https://videos.example.com:8443/clip.mp4",
            "/local/clip.mp4",
        ])
        html = render(source, video_hosts=["videos.example.com"]).html
        self.assertEqual(html.count("<video"), 1)
        self.assertIn(f'<source src="{GOOD}" type="video/mp4">', html)
        self.assertEqual(html.count('class="md-video-link"'), 6)

    def test_subdomains_self_and_empty(self):
        source = "![a](https://a.cdn.example.org/a.webm)\n\n![b](https://cdn.example.org/b.webm)\n\n![c](/media/c.mp4)"
        html = render(source, video_hosts=[".cdn.example.org", "'self'"]).html
        self.assertEqual(html.count("<video"), 2)
        self.assertIn('href="https://cdn.example.org/b.webm"', html)
        self.assertNotIn("<video", render(source, video_hosts=[]).html)
        self.assertNotIn("md-video-link", render(source).html)

    def test_invalid_host_is_an_error(self):
        from markata.rendering import RenderError
        with self.assertRaisesRegex(RenderError, "invalid video host"):
            render("x", video_hosts=["https://videos.example.com/"])


class AsyncAndPoolTest(unittest.IsolatedAsyncioTestCase):
    async def test_async_and_pool_match_sync(self):
        source = f'::: md-card {{onclick="pwn()" data-tone="info"}}\n![Clip]({GOOD})\n\n![Bad](https://evil.example/b.mp4)\n:::'
        options = dict(safe_attrs=True, video_hosts=["videos.example.com"])
        expected = render(source, **options).html
        self.assertEqual((await render_async(source, **options)).html, expected)
        async with RendererPool(workers=1) as pool:
            pooled, plain = await asyncio.gather(pool.render(source, **options), pool.render(source))
        self.assertEqual(pooled.html, expected)
        self.assertNotIn("onclick", pooled.html)
        self.assertIn("md-video-link", pooled.html)
        self.assertNotIn("md-video-link", plain.html)


if __name__ == "__main__":
    unittest.main()
