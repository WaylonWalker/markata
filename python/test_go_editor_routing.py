"""Browser coverage for Go editor URL routing (spec/spec/GO_WORKBENCH.md, "Routes").

Set MARKATA_GO_EDITOR_BINARY to a built markata-go executable. The test
creates a temporary Git site, starts `markata editor` on it and checks:

- /edit/<path> deep-links to a file, including escaped names;
- /edit opens the most recently modified post and / resumes the last file;
- opening files pushes history, and Back/Forward move between them while
  keeping unsaved edits;
- reloading /edit/<path> and /edit?draft=1 reopens the same file;
- unknown paths land on /edit, and unsafe paths (traversal, absolute,
  files outside the workspace) return 404 without reading them.
"""
import http.client
import os
import socket
import subprocess
import tempfile
import time
import unittest
from pathlib import Path
from urllib.parse import quote

from playwright.sync_api import expect, sync_playwright

SECRET = "outside-the-workspace-secret"


@unittest.skipUnless(os.environ.get("MARKATA_GO_EDITOR_BINARY"), "Set MARKATA_GO_EDITOR_BINARY to a built markata-go executable")
class GoEditorRoutingTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory(prefix="markata-routing-browser-")
        (Path(cls.temp.name) / "secret.md").write_text(f"# {SECRET}\n", encoding="utf-8")
        cls.site = Path(cls.temp.name) / "site"
        posts = cls.site / "posts"
        posts.mkdir(parents=True)
        (cls.site / "markata-go.toml").write_text(
            '[markata-go.glob]\npatterns = ["posts/**/*.md"]\n', encoding="utf-8")
        for name, title in (("alpha.md", "Alpha post"), ("beta.md", "Beta post"),
                            ("My Post #1.md", "Escaped name"), ("guides/deep.md", "Nested guide")):
            path = posts / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(f"---\ntitle: {title}\n---\n\n# {title} heading\n\nBody of {name}.\n", encoding="utf-8")
        (posts / "newest.md").write_text("---\ntitle: Newest post\n---\n\n# Newest post heading\n", encoding="utf-8")
        old = time.time() - 30 * 86400
        for path in posts.rglob("*.md"):
            if path.name != "newest.md":
                os.utime(path, (old, old))
        for args in (["init", "-q", "-b", "main"], ["add", "-A"],
                     ["-c", "user.name=Route Test", "-c", "user.email=route@example.invalid", "commit", "-qm", "base"]):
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

    def new_page(self, context=None):
        if context is None:
            context = self.browser.new_context()
            self.addCleanup(context.close)
        page = context.new_page()
        errors, missing = [], []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.on("response", lambda response: missing.append(response.url) if response.status == 404 else None)
        self.addCleanup(lambda: self.assertEqual(errors, []))
        self.addCleanup(lambda: self.assertEqual(missing, [], "subresource requests failed"))
        return page

    @staticmethod
    def edit_url(path):
        return "edit/" + "/".join(quote(part, safe="") for part in path.split("/"))

    def assert_open(self, page, path):
        expect(page.locator("#active-file")).to_have_text(path, timeout=30000)
        page.wait_for_function("() => window.MarkataSiteTree?.isReady?.()", timeout=30000)
        expect(page).to_have_url(self.url + self.edit_url(path))

    def raw_get(self, target):
        """Send a request target exactly as written; browsers normalize '..'."""
        connection = http.client.HTTPConnection("127.0.0.1", self.port, timeout=10)
        try:
            connection.request("GET", target)
            response = connection.getresponse()
            return response.status, response.getheader("Location"), response.read().decode("utf-8", "replace")
        finally:
            connection.close()

    def test_deep_link_opens_file_and_reload_keeps_it(self):
        page = self.new_page()
        for path in ("posts/beta.md", "posts/My Post #1.md", "posts/guides/deep.md"):
            page.goto(self.url + self.edit_url(path))
            self.assert_open(page, path)
        expect(page.frame_locator("#preview").locator("h1").first).to_contain_text("Nested guide", timeout=30000)
        page.reload()
        self.assert_open(page, "posts/guides/deep.md")
        expect(page.frame_locator("#preview").locator("h1").first).to_contain_text("Nested guide", timeout=30000)

    def test_edit_opens_newest_post_and_root_resumes_last_file(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = self.new_page(context)
        page.goto(self.url + "edit")
        self.assert_open(page, "posts/newest.md")
        page.evaluate("(p) => window.MarkataSiteTree.openFile(p)", "posts/alpha.md")
        self.assert_open(page, "posts/alpha.md")
        # "/" returns this browser to its last file.
        page.goto(self.url)
        self.assert_open(page, "posts/alpha.md")
        cookies = {cookie["name"]: cookie for cookie in context.cookies()}
        self.assertEqual(cookies["markata_editor_view"]["value"], "edit")
        self.assertTrue(cookies["markata_editor_view"]["httpOnly"])
        # A remembered view this build does not serve falls back to the editor.
        context.add_cookies([{"name": "markata_editor_view", "value": "gallery", "url": self.url}])
        page.goto(self.url)
        self.assert_open(page, "posts/alpha.md")
        # "/edit" always opens the newest post, whatever was last open.
        page.goto(self.url + "edit")
        self.assert_open(page, "posts/newest.md")
        # A fresh browser at "/" gets the newest post.
        fresh = self.new_page()
        fresh.goto(self.url)
        self.assert_open(fresh, "posts/newest.md")

    def test_back_and_forward_move_between_files(self):
        page = self.new_page()
        page.goto(self.url + self.edit_url("posts/alpha.md"))
        self.assert_open(page, "posts/alpha.md")
        start = page.evaluate("() => history.length")
        # A real tree click pushes history like any other open.
        page.locator("#workspace-tab-files").click()
        page.locator('#site-files [data-item-path="posts/beta.md"]').click()
        self.assert_open(page, "posts/beta.md")
        page.evaluate("""() => {
          const editor = document.querySelector('.CodeMirror').CodeMirror;
          editor.replaceRange('\\nUnsaved beta line.\\n', editor.posFromIndex(editor.getValue().length), undefined, '+input');
        }""")
        page.evaluate("(p) => window.MarkataSiteTree.openFile(p)", "posts/guides/deep.md")
        self.assert_open(page, "posts/guides/deep.md")
        self.assertEqual(page.evaluate("() => history.length"), start + 2)
        # Opening the file that is already open adds no entry.
        page.evaluate("(p) => window.MarkataSiteTree.openFile(p)", "posts/guides/deep.md")
        self.assertEqual(page.evaluate("() => history.length"), start + 2)

        page.go_back()
        self.assert_open(page, "posts/beta.md")
        self.assertIn("Unsaved beta line.", page.evaluate("() => document.querySelector('.CodeMirror').CodeMirror.getValue()"))
        page.go_back()
        self.assert_open(page, "posts/alpha.md")
        expect(page.frame_locator("#preview").locator("h1").first).to_contain_text("Alpha post", timeout=30000)
        page.go_forward()
        self.assert_open(page, "posts/beta.md")
        page.go_forward()
        self.assert_open(page, "posts/guides/deep.md")
        # Back/Forward moved without adding entries.
        self.assertEqual(page.evaluate("() => history.length"), start + 2)

    def test_unsaved_draft_has_its_own_route(self):
        page = self.new_page()
        page.goto(self.url + self.edit_url("posts/alpha.md"))
        self.assert_open(page, "posts/alpha.md")
        page.evaluate("() => window.MarkataSiteTree.import('# Imported draft\\n')")
        expect(page).to_have_url(self.url + "edit?draft=1")
        scratch = page.locator("#active-file").text_content()
        self.assertNotIn("/", scratch)
        page.reload()
        expect(page.locator("#active-file")).to_have_text(scratch, timeout=30000)
        expect(page).to_have_url(self.url + "edit?draft=1")
        self.assertIn("Imported draft", page.evaluate("() => document.querySelector('.CodeMirror').CodeMirror.getValue()"))
        page.go_back()
        self.assert_open(page, "posts/alpha.md")

    def test_unknown_and_unsafe_paths_fail_safely(self):
        page = self.new_page()
        # A safe path that is not a workspace source lands on /edit.
        page.goto(self.url + "edit/posts/missing.md")
        self.assert_open(page, "posts/newest.md")
        page.goto(self.url + "edit/markata-go.toml")
        self.assert_open(page, "posts/newest.md")

        status, location, _ = self.raw_get("/edit/posts/missing.md?share_id=abc")
        self.assertEqual((status, location), (302, "/edit?share_id=abc"))
        for target in ("/edit/../secret.md", "/edit/%2e%2e/secret.md", "/edit/posts/..%2F..%2Fsecret.md",
                       "/edit//etc/passwd", "/edit/%2Fetc%2Fpasswd", "/edit/C:/Windows/win.ini",
                       "/edit/posts%5C..%5C..%5Csecret.md", "/edit/posts/alpha%00.md"):
            status, location, body = self.raw_get(target)
            self.assertEqual(status, 404, f"{target} -> {status} {location}")
            self.assertNotIn(SECRET, body)
            self.assertNotIn("markata-editor-routes", body)
        # The workspace file API keeps its own containment for the same names.
        status, _, body = self.raw_get("/workspace/file?path=" + quote("../secret.md"))
        self.assertEqual(status, 404)
        self.assertNotIn(SECRET, body)


if __name__ == "__main__":
    unittest.main()
