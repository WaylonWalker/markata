"""Browser coverage for the Go editor's server-rendered CMS list (/cms).

Set MARKATA_GO_EDITOR_BINARY to a built markata-go executable. The test
creates a temporary Git site, starts `markata editor` on it and checks
spec/spec/EDITOR_CMS.md:

- /cms lists, filters and shows details with JavaScript disabled;
- + New creates an unpublished draft with a real form post;
- with JavaScript, filter changes update the list in place;
- "Open in editor" opens the editor on that file, and the editor links back;
- "/" resumes the last view, and a phone with no remembered view starts at /cms;
- the 390 px phone layout has no horizontal scrolling.

Set MARKATA_TEST_CHROMIUM to use a specific Chromium executable and
MARKATA_BROWSER_ARTIFACTS to save screenshots.
"""
import datetime
import os
import socket
import subprocess
import tempfile
import time
import unittest
from pathlib import Path

from playwright.sync_api import expect, sync_playwright


CREATED = 'Fresh "CMS" draft'


def post(title, date, published, tags):
    flags = "true" if published else "false"
    return f"---\ntitle: {title}\ndate: {date}\npublished: {flags}\ntags: [{', '.join(tags)}]\n---\n\n# {title}\n\nBody.\n"


@unittest.skipUnless(os.environ.get("MARKATA_GO_EDITOR_BINARY"), "Set MARKATA_GO_EDITOR_BINARY to a built markata-go executable")
class GoEditorCMSTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory(prefix="markata-cms-browser-")
        cls.site = Path(cls.temp.name) / "site"
        posts = cls.site / "posts"
        (posts / "notes").mkdir(parents=True)
        (cls.site / "markata-go.toml").write_text(
            '[markata-go]\ntitle = "CMS fixture"\n[markata-go.glob]\npatterns = ["posts/**/*.md"]\n'
            '[[markata-go.feeds]]\nslug = "golang"\ntitle = "Go posts"\nfilter = "\'go\' in tags"\n',
            encoding="utf-8",
        )
        future = (datetime.date.today() + datetime.timedelta(days=60)).isoformat()
        (posts / "draft-idea.md").write_text(post("Draft idea", "2026-01-05", False, ["ideas"]), encoding="utf-8")
        (posts / "released.md").write_text(post("Released post", "2025-06-01", True, ["go", "ideas"]), encoding="utf-8")
        (posts / "upcoming.md").write_text(post("Upcoming launch", future, True, ["go"]), encoding="utf-8")
        (posts / "notes" / "old-note.md").write_text(post("Old note", "2020-02-02", True, ["archive"]), encoding="utf-8")
        for args in (["init", "-q", "-b", "main"], ["add", "-A"],
                     ["-c", "user.name=CMS Test", "-c", "user.email=cms@example.invalid", "commit", "-qm", "base"]):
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
    def titles(page):
        # Ignore the draft that test_new_creates_a_draft_with_a_form_post adds.
        return [title.strip() for title in page.locator(".cms-post-title").all_text_contents() if title.strip() != CREATED]

    def screenshot(self, page, name):
        if directory := os.environ.get("MARKATA_BROWSER_ARTIFACTS"):
            Path(directory).mkdir(parents=True, exist_ok=True)
            page.screenshot(path=str(Path(directory) / name))

    def test_cms_works_without_javascript(self):
        page = self.new_page(java_script_enabled=False, viewport={"width": 1280, "height": 800})
        page.goto(self.url + "cms")
        expect(page.locator("html")).not_to_have_class("js")
        self.assertEqual(self.titles(page), ["Upcoming launch", "Draft idea", "Released post", "Old note"])
        page.locator(".cms-status a", has_text="Scheduled").click()
        self.assertEqual(self.titles(page), ["Upcoming launch"])
        self.assertIn("status=scheduled", page.url)
        page.locator(".cms-status a", has_text="All").click()
        page.locator(".cms-filters select[name=tag]").select_option("ideas")
        page.get_by_role("button", name="Apply").click()
        self.assertEqual(self.titles(page), ["Draft idea", "Released post"])
        page.locator(".cms-feeds a", has_text="Go posts").click()
        self.assertEqual(self.titles(page), ["Released post"])
        page.locator(".cms-post-link", has_text="Released post").click()
        detail = page.locator(".cms-detail")
        expect(detail.locator(".cms-detail-title")).to_have_text("Released post")
        expect(detail).to_contain_text("posts/released.md")
        expect(detail.locator(".cms-summary")).to_contain_text("Go posts")
        expect(detail.get_by_role("link", name="Open in editor")).to_have_attribute("href", "edit/posts/released.md")

    def test_new_creates_a_draft_with_a_form_post(self):
        page = self.new_page(java_script_enabled=False)
        page.goto(self.url + "cms")
        page.locator(".cms-new summary").click()
        page.locator("#cms-new-title").fill(CREATED)
        page.locator("#cms-new-folder").fill("posts")
        page.get_by_role("button", name="Create draft").click()
        expect(page.locator(".cms-notice")).to_contain_text("Draft created")
        self.assertIn("status=draft", page.url)
        expect(page.locator(".cms-detail-title")).to_have_text(CREATED)
        expect(page.locator(".cms-detail .cms-badge")).to_have_text("Draft")
        source = (self.site / "posts" / "fresh-cms-draft.md").read_text(encoding="utf-8")
        self.assertIn("published: false", source)
        self.assertRegex(source, r"(?m)^title: .*Fresh .*CMS.* draft")
        expect(page.locator(".cms-post.is-selected .cms-post-title")).to_have_text(CREATED)

    def test_filters_update_the_list_in_place(self):
        page = self.new_page(viewport={"width": 1280, "height": 800})
        page.goto(self.url + "cms")
        expect(page.locator("html")).to_have_class("js")
        expect(page.locator(".cms-apply")).to_be_hidden()
        page.evaluate("window.cmsSamePage = true")
        page.locator(".cms-filters select[name=tag]").select_option("go")
        expect(page.locator(".cms-post-title")).to_have_count(2)
        self.assertEqual(self.titles(page), ["Upcoming launch", "Released post"])
        self.assertIn("tag=go", page.url)
        page.locator(".cms-status a", has_text="Published").click()
        expect(page.locator(".cms-post-title")).to_have_count(1)
        self.assertEqual(self.titles(page), ["Released post"])
        page.locator(".cms-status a", has_text="All").click()
        page.locator(".cms-filters select[name=tag]").select_option("")
        page.locator(".cms-filters input[name=q]").fill("old")
        expect(page.locator(".cms-post-title")).to_have_text(["Old note"])
        page.locator(".cms-post-link", has_text="Old note").click()
        expect(page.locator(".cms-detail-title")).to_have_text("Old note")
        self.assertTrue(page.evaluate("window.cmsSamePage === true"), "filters must not reload the page")
        page.go_back()
        expect(page.locator(".cms-detail-title")).to_have_count(0)

    def test_open_in_editor_opens_the_file_and_links_back(self):
        page = self.new_page(viewport={"width": 1280, "height": 800})
        page.goto(self.url + "cms?q=old")
        page.locator(".cms-post", has_text="Old note").get_by_role("link", name="Open in editor").click()
        page.wait_for_url("**/edit/posts/notes/old-note.md")
        page.wait_for_function("() => window.MarkataSiteTree?.isReady?.()", timeout=30000)
        expect(page.locator("#active-file")).to_have_text("posts/notes/old-note.md", timeout=15000)
        switch = page.locator("header .view-switch")
        expect(switch.get_by_role("link", name="Editor")).to_have_attribute("aria-current", "page")
        switch.get_by_role("link", name="CMS").click()
        page.wait_for_url("**/cms")
        expect(page.locator(".view-switch a[aria-current=page]")).to_have_text("CMS")
        cookie = {c["name"]: c for c in page.context.cookies()}["markata_editor_view"]
        self.assertEqual(cookie["value"], "cms")
        self.assertTrue(cookie["httpOnly"])
        self.assertEqual(cookie["sameSite"], "Lax")
        # "/" resumes the CMS view until the editor is opened again.
        page.goto(self.url)
        page.wait_for_url(self.url + "cms")
        page.locator(".view-switch").get_by_role("link", name="Editor", exact=True).click()
        page.wait_for_url("**/edit/**")
        page.wait_for_function("() => window.MarkataSiteTree?.isReady?.()", timeout=30000)
        page.goto(self.url)
        page.wait_for_function("() => window.MarkataSiteTree?.isReady?.()", timeout=30000)
        self.assertNotIn("/cms", page.url)

    def test_cross_site_link_gets_the_gate(self):
        # localhost and 127.0.0.1 are different sites: the browser sends
        # Sec-Fetch-Site: cross-site, so the list must not be rendered.
        page = self.new_page()
        page.goto(f"http://localhost:{self.port}/cms")
        target = self.url + "cms?post=posts%2Freleased.md"
        page.evaluate("(href) => { const a = document.createElement('a'); a.href = href; a.id = 'x'; a.textContent = 'x'; document.body.append(a); }", target)
        page.locator("#x").click()
        page.wait_for_url(target)
        expect(page.locator(".cms-gate")).to_contain_text("another site")
        self.assertNotIn("Released post", page.content())
        page.get_by_role("link", name="Open the CMS").click()
        expect(page.locator(".cms-detail-title")).to_have_text("Released post")

    def test_fresh_phone_can_install_and_share_from_cms(self):
        # No view cookie: a new phone user starts at /cms and must still get
        # the manifest, the service worker and the share target.
        page = self.new_page(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True)
        violations = []
        page.on("console", lambda message: violations.append(message.text)
                if "Content Security Policy" in message.text else None)
        page.goto(self.url)
        page.wait_for_url(self.url + "cms")
        self.assertEqual({c["name"]: c["value"] for c in page.context.cookies()}["markata_editor_view"], "cms")
        manifest = page.locator('link[rel="manifest"]').get_attribute("href")
        self.assertEqual(manifest, "manifest.webmanifest")
        response = page.request.get(self.url + manifest)
        self.assertTrue(response.ok)
        self.assertIn("share_target", response.json())
        page.evaluate("""async () => {
            await navigator.serviceWorker.ready;
            if (!navigator.serviceWorker.controller) {
                await new Promise((resolve, reject) => {
                    const timeout = setTimeout(() => reject(Error('No controller')), 10000);
                    navigator.serviceWorker.addEventListener('controllerchange', () => {
                        clearTimeout(timeout); resolve();
                    }, {once: true});
                });
            }
            const form = document.createElement('form');
            form.action = '/share-target';
            form.method = 'POST';
            form.enctype = 'multipart/form-data';
            for (const [name, value] of [['share_title', 'Shared from a fresh phone'], ['share_text', 'Hello from the share sheet']]) {
                const input = document.createElement('input');
                input.name = name;
                input.value = value;
                form.append(input);
            }
            document.body.append(form);
        }""")
        with page.expect_navigation(wait_until="domcontentloaded"):
            page.evaluate("document.querySelector('form[action=\"/share-target\"]').submit()")
        self.assertIn("share_id=", page.url)
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=15000)
        expect(dialog.locator("#cms-qn-heading")).to_have_value("Shared from a fresh phone")
        self.assertEqual(violations, [])

    def test_phone_default_view(self):
        # A phone with no remembered view starts in the CMS list.
        page = self.new_page(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True)
        page.goto(self.url)
        page.wait_for_url(self.url + "cms")
        expect(page.locator(".cms-post-title").first).to_be_visible()
        # Deep links and query URLs (shares, PWA shortcuts) never redirect.
        for target in ("edit/posts/released.md", "?flow=quick"):
            fresh = self.new_page(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True)
            fresh.goto(self.url + target)
            fresh.wait_for_function("() => window.MarkataSiteTree?.isReady?.()", timeout=30000)
            fresh.wait_for_timeout(300)
            self.assertNotIn("/cms", fresh.url, target)
        # A desktop with no remembered view starts in the editor.
        desktop = self.new_page(viewport={"width": 1280, "height": 800})
        desktop.goto(self.url)
        desktop.wait_for_function("() => window.MarkataSiteTree?.isReady?.()", timeout=30000)
        self.assertNotIn("/cms", desktop.url)

    def test_phone_layout_at_390px(self):
        page = self.new_page(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True)
        page.goto(self.url + "cms")
        expect(page.locator(".cms-feeds")).to_be_hidden()
        expect(page.locator(".cms-new summary")).to_be_visible()
        expect(page.locator(".cms-filters select[name=feed]")).to_be_visible()
        widths = page.evaluate("[document.documentElement.scrollWidth, document.documentElement.clientWidth]")
        self.assertLessEqual(widths[0], widths[1], widths)
        for link in page.locator(".cms-status a").all():
            box = link.bounding_box()
            self.assertLessEqual(box["x"] + box["width"], 390, link.text_content())
        self.screenshot(page, "cms-phone-390.png")
        page.locator(".cms-post-link", has_text="Released post").click()
        expect(page.locator(".cms-detail-title")).to_have_text("Released post")
        expect(page.locator(".cms-list")).to_be_hidden()
        expect(page.locator(".cms-back")).to_be_visible()
        widths = page.evaluate("[document.documentElement.scrollWidth, document.documentElement.clientWidth]")
        self.assertLessEqual(widths[0], widths[1], widths)
        self.screenshot(page, "cms-phone-390-detail.png")
        page.locator(".cms-back").click()
        expect(page.locator(".cms-list")).to_be_visible()


if __name__ == "__main__":
    unittest.main()
