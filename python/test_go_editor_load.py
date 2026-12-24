"""Browser coverage for Go editor load transport and first-screen fixes.

Set MARKATA_GO_EDITOR_BINARY to a built markata-go executable. The test
creates a temporary Git site, starts `markata editor` on it and checks:

- load issues one /render, one publish review and no preview font request;
- JavaScript is gzip-compressed (under 600 KB transferred) and hashed
  assets are immutable; test and proof-of-concept files return 404;
- the first run opens the most recently modified post;
- the preview header parses YAML flow lists;
- tree labels keep the dot and show an ellipsis when truncated;
- the preview-only layout does not hide the first heading;
- one consistent save and publish status line;
- readable disabled Review queue button, copy fixes.
"""
import os
import re
import socket
import subprocess
import tempfile
import time
import unittest
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

LONG_NAME = "builddag-plugin-ownership-and-scheduling-notes.md"


@unittest.skipUnless(os.environ.get("MARKATA_GO_EDITOR_BINARY"), "Set MARKATA_GO_EDITOR_BINARY to a built markata-go executable")
class GoEditorLoadTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory(prefix="markata-load-browser-")
        cls.site = Path(cls.temp.name) / "site"
        posts = cls.site / "posts"
        posts.mkdir(parents=True)
        (cls.site / "markata-go.toml").write_text(
            '[markata-go.glob]\npatterns = ["posts/**/*.md"]\n',
            encoding="utf-8",
        )
        (posts / "aaa-reference.md").write_text("---\ntitle: Alphabetically first\n---\n\n# Reference\n", encoding="utf-8")
        (posts / "flow-tags.md").write_text(
            "---\ntitle: Flow tags\npublished: true\ntags: [alpha, beta]\n---\n\n# Flow tags heading\n\nBody.\n",
            encoding="utf-8",
        )
        (posts / "long-read.md").write_text(
            "---\ntitle: Long read title\ndescription: A long post whose header must stay visible.\n---\n\n"
            + "".join(f"Paragraph {index} has enough words to wrap across the preview width.\n\n" for index in range(80)),
            encoding="utf-8",
        )
        (posts / "status.md").write_text(
            "---\ntitle: Status post\npublished: true\n---\n\n# Status heading\n\nBody.\n", encoding="utf-8")
        nested = posts / "architecture"
        nested.mkdir()
        (nested / LONG_NAME).write_text("# Long name\n", encoding="utf-8")
        (posts / "recent-notes.md").write_text(
            "---\ntitle: Recent notes\npublished: true\n---\n\n# Recent notes heading\n\nNewest post.\n",
            encoding="utf-8",
        )
        old = time.time() - 30 * 86400
        for path in posts.rglob("*.md"):
            if path.name != "recent-notes.md":
                os.utime(path, (old, old))
        for args in (["init", "-q", "-b", "main"], ["add", "-A"],
                     ["-c", "user.name=Load Test", "-c", "user.email=load@example.invalid", "commit", "-qm", "base"]):
            subprocess.run(["git", *args], cwd=cls.site, check=True, capture_output=True)
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            cls.port = sock.getsockname()[1]
        cls.url = f"http://127.0.0.1:{cls.port}/"
        cls.server = subprocess.Popen(
            [os.environ["MARKATA_GO_EDITOR_BINARY"], "editor", "--workspace", str(cls.site),
             "--listen", f"127.0.0.1:{cls.port}"],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        for _ in range(300):
            if cls.server.poll() is not None:
                raise RuntimeError("Go editor exited before the browser test started")
            try:
                with socket.create_connection(("127.0.0.1", cls.port), timeout=0.2):
                    break
            except OSError:
                time.sleep(0.1)
        else:
            cls.server.terminate()
            raise RuntimeError("Go editor did not start")
        cls.driver = sync_playwright().start()
        options = {"headless": True}
        if executable := os.environ.get("MARKATA_TEST_CHROMIUM"):
            options["executable_path"] = executable
        cls.browser = cls.driver.chromium.launch(**options)

    @classmethod
    def tearDownClass(cls):
        if hasattr(cls, "browser"):
            cls.browser.close()
            cls.driver.stop()
        if hasattr(cls, "server"):
            cls.server.terminate()
            try:
                cls.server.wait(timeout=5)
            except subprocess.TimeoutExpired:
                cls.server.kill()
        cls.temp.cleanup()

    def new_page(self, **context_options):
        context = self.browser.new_context(**context_options)
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        self.addCleanup(lambda: self.assertEqual(errors, []))
        return page

    @staticmethod
    def wait_ready(page):
        expect(page.frame_locator("#preview").locator("h1").first).to_be_visible(timeout=30000)
        page.wait_for_function("() => window.MarkataSiteTree?.isReady?.()", timeout=30000)

    @staticmethod
    def open_file(page, path):
        page.wait_for_function("(p) => window.MarkataSiteTree?.files?.().some(f => f.path === p)", arg=path, timeout=15000)
        page.evaluate("(p) => window.MarkataSiteTree.openFile(p)", path)
        expect(page.locator("#active-file")).to_have_text(path)

    def test_load_requests_transport_and_first_run(self):
        page = self.new_page()
        cdp = page.context.new_cdp_session(page)
        cdp.send("Network.enable")
        responses, encoded = {}, {}
        cdp.on("Network.responseReceived", lambda event: responses.__setitem__(event["requestId"], event))
        cdp.on("Network.loadingFinished", lambda event: encoded.__setitem__(event["requestId"], event["encodedDataLength"]))
        renders, reviews, font_css = [], [], []
        page.on("request", lambda request: renders.append(request.post_data or "") if request.url.endswith("/render") else None)
        page.on("request", lambda request: reviews.append(request.url) if "/workspace/publish/review" in request.url else None)
        page.on("request", lambda request: font_css.append(request.url) if "/preview-fonts.css" in request.url else None)
        page.goto(self.url)
        self.wait_ready(page)
        # First run: the most recently modified post, not the alphabetically first.
        newest = max((self.site / "posts").rglob("*.md"), key=lambda path: path.stat().st_mtime)
        expect(page.locator("#active-file")).to_have_text(newest.relative_to(self.site).as_posix())
        expect(page.locator("#markata-publish-status")).to_have_text("No unpublished changes", timeout=15000)
        page.wait_for_timeout(1500)  # let any duplicate or late load requests land

        self.assertEqual(len(renders), 1, renders)
        self.assertIn('"include_document":true', renders[0])
        self.assertLessEqual(len(reviews), 1, reviews)
        self.assertEqual(font_css, [])

        scripts = [event for request_id, event in responses.items() if event.get("type") == "Script"]
        self.assertGreater(len(scripts), 20)
        script_bytes = sum(encoded.get(event["requestId"], 0) for event in scripts)
        self.assertLess(script_bytes, 600 * 1024, f"compressed JavaScript transfer {script_bytes} bytes")
        for event in responses.values():
            response = event["response"]
            headers = {key.lower(): value for key, value in response["headers"].items()}
            if event.get("type") in ("Script", "Stylesheet") and encoded.get(event["requestId"], 0) > 2048:
                self.assertEqual(headers.get("content-encoding"), "gzip", response["url"])
            if re.search(r"/(editor|appearance)/[^?]+\?v=[0-9a-f]{16}$", response["url"]):
                self.assertEqual(headers.get("cache-control"), "public, max-age=31536000, immutable", response["url"])

        for name in ("offline-outbox.test.mjs", "offline-sync.README.md", "offline-outbox.mjs", "preview-contract.test.cjs"):
            self.assertEqual(page.request.get(self.url + "editor/" + name).status, 404, name)

        # Head scripts never block first paint.
        blocking = page.evaluate("""() => [...document.head.querySelectorAll('script[src]')]
          .filter(script => !script.defer && !script.async).map(script => script.src)""")
        self.assertEqual(blocking, [])

        # Local preview fonts are referenced, not inlined, and still load.
        frame = page.locator("#preview").element_handle().content_frame()
        fonts_css = frame.evaluate("document.getElementById('markata-preview-fonts')?.textContent || ''")
        self.assertNotIn("data:font/woff2", fonts_css)

    def test_preview_header_parses_yaml_flow_tags(self):
        page = self.new_page()
        page.goto(self.url)
        self.wait_ready(page)
        self.open_file(page, "posts/flow-tags.md")
        details = page.locator("#preview-details")
        expect(details).to_contain_text("Tags: alpha, beta", timeout=10000)
        expect(details).to_contain_text("Public")
        self.assertNotIn("[", details.text_content())
        expect(page.locator("#preview-title")).to_have_text("Flow tags")

    def test_tree_label_keeps_dot_and_ellipsis(self):
        page = self.new_page(viewport={"width": 1280, "height": 800})
        page.goto(self.url)
        self.wait_ready(page)
        page.evaluate("() => document.querySelector('#site-sidebar').style.width = '190px'")
        label = page.wait_for_function("""(name) => {
          const host = document.querySelector('#site-files');
          const root = [...host.querySelectorAll('*')].find(node => node.shadowRoot)?.shadowRoot;
          const row = root && [...root.querySelectorAll('[data-item-section="content"]')]
            .find(node => node.textContent.includes(name.slice(0, 20)));
          if (!row) return null;
          const style = getComputedStyle(row);
          return {text: row.innerText, clipped: row.scrollWidth > row.clientWidth,
                  overflow: style.textOverflow, whiteSpace: style.whiteSpace};
        }""", arg=LONG_NAME, timeout=15000).json_value()
        self.assertTrue(label["clipped"], label)
        self.assertEqual(label["overflow"], "ellipsis", label)
        self.assertEqual(label["whiteSpace"], "nowrap", label)
        # The full name (with its dot) is the label text; CSS adds the ellipsis.
        self.assertEqual(label["text"].strip(), LONG_NAME)

    def test_preview_only_layout_shows_first_heading(self):
        page = self.new_page(viewport={"width": 1280, "height": 800})
        page.goto(self.url)
        self.wait_ready(page)
        self.open_file(page, "posts/long-read.md")
        expect(page.frame_locator("#preview").locator(".post-content")).to_contain_text("Paragraph 79")
        page.wait_for_timeout(800)  # let scroll sync place the preview for the cursor (line 0)
        page.locator('.header-modes [data-layout-mode="preview"]').click()
        expect(page.locator("#workbench")).to_have_attribute("data-layout", "preview")
        page.wait_for_timeout(300)
        heading = page.frame_locator("#preview").locator("h1").first
        expect(heading).to_have_text("Long read title")
        frame_box = page.locator("#preview").bounding_box()
        meta_box = page.locator("#preview-meta").bounding_box()
        heading_box = heading.bounding_box()
        # With the cursor in the frontmatter, the title header is in view:
        # inside the frame, below the meta bar, and not covered by anything.
        self.assertGreaterEqual(heading_box["y"], frame_box["y"] - 1, (heading_box, frame_box))
        self.assertGreaterEqual(heading_box["y"], meta_box["y"] + meta_box["height"] - 1)
        top = page.evaluate("""([x, y]) => document.elementFromPoint(x, y)?.id""",
                            [heading_box["x"] + 4, heading_box["y"] + heading_box["height"] / 2])
        self.assertEqual(top, "preview")

    def test_status_line_is_consistent_while_editing(self):
        page = self.new_page()
        page.goto(self.url)
        self.wait_ready(page)
        self.open_file(page, "posts/status.md")
        status = page.locator("#markata-publish-status")
        expect(status).to_have_text("No unpublished changes", timeout=15000)
        expect(page.locator("#preview-details")).to_contain_text("Public", timeout=10000)
        expect(page.locator("#preview-details")).not_to_contain_text("Published")
        seen = []
        page.expose_function("recordSaved", lambda text: seen.append(text))
        page.evaluate("""() => new MutationObserver(() => window.recordSaved(document.querySelector('#saved').textContent))
          .observe(document.querySelector('#saved'), {childList:true, characterData:true, subtree:true})""")
        page.evaluate("""() => {
          const editor=document.querySelector('.CodeMirror').CodeMirror;
          editor.replaceRange('\\nAn edit.\\n', editor.posFromIndex(editor.getValue().length), undefined, '+input');
        }""")
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        expect(status).to_have_text("Unpublished changes", timeout=10000)
        self.assertNotIn("Draft saved on this device", seen)
        self.assertNotIn("Saved on device", page.locator("#header-doc-meta").text_content())

    def test_copy_and_disabled_review_contrast(self):
        page = self.new_page()
        page.goto(self.url)
        self.wait_ready(page)
        labels = page.evaluate("""() => Object.fromEntries((window.MarkataMarkdownCommands || [])
          .filter(command => command.id.startsWith('admonition-')).map(command => [command.id, command.description]))""")
        self.assertEqual(labels["admonition-abstract"], "Insert an abstract admonition.")
        self.assertEqual(labels["admonition-info"], "Insert an info admonition.")
        self.assertEqual(labels["admonition-bug"], "Insert a bug admonition.")

        page.wait_for_function("() => !document.querySelector('#workspace-tab-feeds')?.disabled", timeout=15000)
        page.locator("#workspace-tab-feeds").click()
        context = page.locator("#site-context")
        expect(context).to_contain_text("configured feed")
        count = int(context.text_content().split()[0])
        noun = "feed" if count == 1 else "feeds"
        expect(context).to_have_text(f"{count} configured {noun} · select a post to open it.")
        self.assertEqual(count, 1, "the fixture site has only the default feed")

        page.locator("#workspace-tab-changes").click()
        button = page.locator("#workspace-changes-review-open")
        expect(button).to_be_disabled(timeout=10000)
        page.wait_for_timeout(500)  # let the button's color transitions finish
        ratio = button.evaluate("""element => {
          const parse = value => value.match(/[\\d.]+/g).slice(0, 4).map(Number);
          const luminance = ([r, g, b]) => {
            const channel = c => { c /= 255; return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4; };
            return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b);
          };
          let node = element, background = null;
          while (node && !background) {
            const color = parse(getComputedStyle(node).backgroundColor);
            if (color.length < 4 || color[3] > 0) background = color;
            node = node.parentElement;
          }
          const style = getComputedStyle(element);
          const opacity = Number(style.opacity);
          const fg = parse(style.color).slice(0, 3).map((c, i) => c * opacity + background[i] * (1 - opacity));
          const [a, b] = [luminance(fg), luminance(background.slice(0, 3))].sort((x, y) => y - x);
          return (a + 0.05) / (b + 0.05);
        }""")
        self.assertGreaterEqual(ratio, 3.0, f"disabled Review queue contrast {ratio:.2f}:1")


if __name__ == "__main__":
    unittest.main()
