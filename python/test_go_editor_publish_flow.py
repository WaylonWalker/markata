"""Isolated browser coverage for the Go editor's publish flow.

Set MARKATA_GO_EDITOR_BINARY to a built markata-go executable to run this
end-to-end test. It creates a temporary site repository and bare remote.
"""
import base64
import json
import os
import re
import socket
import subprocess
import tempfile
import time
import unittest
from pathlib import Path

from playwright.sync_api import expect, sync_playwright


@unittest.skipUnless(os.environ.get("MARKATA_GO_EDITOR_BINARY"), "Set MARKATA_GO_EDITOR_BINARY to a built markata-go executable")
class GoEditorPublishFlowTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.temp = tempfile.TemporaryDirectory(prefix="markata-publish-browser-")
        cls.root = Path(cls.temp.name)
        cls.site = cls.root / "site"
        cls.site.mkdir()
        cls.remote = cls.root / "origin.git"
        cls.git(cls.root, "init", "--bare", str(cls.remote))
        cls.git(cls.site, "init", "-b", "main")
        cls.git(cls.site, "config", "user.name", "Markata Browser Test")
        cls.git(cls.site, "config", "user.email", "browser-test@example.invalid")
        cls.git(cls.site, "remote", "add", "origin", str(cls.remote))
        # Make discovery deterministic: the default glob must not decide
        # whether direct posts/*.md children match a recursive glob.
        (cls.site / "markata-go.toml").write_text(
            '[markata-go.glob]\npatterns = ["posts/*.md"]\n',
            encoding="utf-8",
        )
        posts = cls.site / "posts"
        posts.mkdir()
        post = posts / "publish-flow.md"
        post.write_text(
            "---\ntitle: Publish flow fixture\npublished: false\ndraft: false\n"
            "tags:\n  - initial\n---\n\n# Before\n\nInitial copy.\n",
            encoding="utf-8",
        )
        quick_post = posts / "quick-publish.md"
        quick_post.write_text(
            "---\npublished: false\ndraft: false\n---\n\n# Quick before\n",
            encoding="utf-8",
        )
        sent_post = posts / "sent-status.md"
        sent_post.write_text(
            "---\npublished: true\ndraft: false\n---\n\n# Before send\n",
            encoding="utf-8",
        )
        review_post = posts / "review-publish.md"
        review_post.write_text(
            "---\npublished: true\ndraft: false\n---\n\n# Before review\n",
            encoding="utf-8",
        )
        sync_post = posts / "sync-publish.md"
        sync_post.write_text(
            "---\npublished: false\ndraft: false\n---\n\n# Sync before\n",
            encoding="utf-8",
        )
        conflict_post = posts / "conflict-publish.md"
        conflict_post.write_text(
            "---\npublished: true\ndraft: false\n---\n\n# Conflict before\n",
            encoding="utf-8",
        )
        take_origin_post = posts / "take-origin.md"
        take_origin_post.write_text(
            "---\npublished: true\ndraft: false\n---\n\n# Take before\n",
            encoding="utf-8",
        )
        unreadable_origin_post = posts / "unreadable-origin.md"
        unreadable_origin_post.write_text(
            "---\npublished: true\ndraft: false\n---\n\n# Unreadable before\n",
            encoding="utf-8",
        )
        recovery_review_post = posts / "recovery-review.md"
        recovery_review_post.write_text(
            "---\npublished: true\ndraft: false\n---\n\n# Recovery before\n",
            encoding="utf-8",
        )
        long_post = posts / "long-gutter.md"
        long_post.write_text(
            "---\ntitle: Long gutter fixture\npublished: false\n---\n\n"
            + "".join(f"Line {index}: stable content\n" for index in range(600)),
            encoding="utf-8",
        )
        discard_post = posts / "discard-flow.md"
        discard_post.write_text("---\ntitle: Discard fixture\npublished: false\n---\n\n# Original\n", encoding="utf-8")
        external_post = posts / "external-edit.md"
        external_post.write_text("# First external version\n", encoding="utf-8")
        clean_post = posts / "autosave-clean.md"
        clean_post.write_text("# Initial clean draft\n", encoding="utf-8")
        update_post = posts / "editor-update.md"
        update_post.write_text("# Before editor update\n", encoding="utf-8")
        (posts / "autosave-retry.md").write_text("# Before retry\n", encoding="utf-8")
        (posts / "autosave-resume.md").write_text("# Before resume\n", encoding="utf-8")
        cls.git(cls.site, "add", "markata-go.toml", "posts/publish-flow.md", "posts/long-gutter.md", "posts/discard-flow.md", "posts/external-edit.md", "posts/autosave-clean.md", "posts/editor-update.md", "posts/autosave-retry.md", "posts/autosave-resume.md", "posts/quick-publish.md", "posts/sent-status.md", "posts/review-publish.md", "posts/sync-publish.md", "posts/conflict-publish.md", "posts/take-origin.md", "posts/unreadable-origin.md", "posts/recovery-review.md")
        cls.git(cls.site, "commit", "-m", "Fixture baseline")
        cls.git(cls.site, "push", "-u", "origin", "main")

        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            cls.port = sock.getsockname()[1]
        cls.url = f"http://127.0.0.1:{cls.port}/"
        cls.server = subprocess.Popen(
            [
                os.environ["MARKATA_GO_EDITOR_BINARY"], "editor",
                "--workspace", str(cls.site), "--listen", f"127.0.0.1:{cls.port}",
            ],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        for _ in range(100):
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
        if hasattr(cls, "temp"):
            cls.temp.cleanup()

    @staticmethod
    def git(root, *args):
        return subprocess.run(
            ["git", *args], cwd=root, check=True, text=True,
            stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        ).stdout.strip()

    def phone_context(self, **options):
        """A 390 px context that already chose the editor view, so "/" stays in
        the editor instead of the phone default (/cms). See EDITOR_CMS.md."""
        context = self.browser.new_context(viewport={"width": 390, "height": 844}, **options)
        context.add_cookies([{"name": "markata_editor_view", "value": "edit", "url": self.url}])
        return context

    def test_discard_restores_disk_browser_and_gutter(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/discard-flow.md", errors)
        expect(page.locator("#markata-gutter-status")).to_contain_text("No Git changes")
        original = (self.site / "posts/discard-flow.md").read_text(encoding="utf-8")
        source = page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.edit_source(page, source.replace("# Original", "# Unpublished local edit"))
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        expect(page.locator("#markata-gutter-status")).to_contain_text("Git change region")
        self.open_changes(page)
        panel = page.locator("#workspace-changes-panel")
        expect(panel.locator("#workspace-changes-list")).to_contain_text("posts/discard-flow.md")
        self.open_review(page)
        review = page.locator("#publish-review")
        expect(review).to_be_visible()
        expect(review.locator("#publish-discard")).to_be_enabled()
        review.locator("#publish-discard").click()
        expect(review.locator("#publish-discard-confirmation")).to_be_visible()
        expect(review.locator("#publish-discard-description")).to_contain_text("posts/discard-flow.md")
        review.locator("#publish-discard-accept").click()
        expect(review).not_to_be_visible(timeout=10000)
        expect(page.locator("#markata-gutter-status")).to_contain_text("No Git changes")
        self.assertEqual((self.site / "posts/discard-flow.md").read_text(encoding="utf-8"), original)
        self.assertEqual(page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()"), original)
        page.get_by_role("button", name="Close changes panel").click()

        # Regression: a Discard followed by fresh typing must not reuse the
        # previous review iframe or the old preview cursor/scroll geometry.
        fresh = original + "\nFirst fresh paragraph.\n\nSecond fresh paragraph.\n"
        self.edit_source(page, fresh)
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        expect(page.frame_locator("#preview").locator(".post-content")).to_contain_text("Second fresh paragraph.")
        expect(page.locator("#markata-gutter-status")).to_contain_text("Git change region")
        page.evaluate("""() => {
          const editor=document.querySelector('.CodeMirror').CodeMirror;
          const line=editor.getValue().split('\\n').findIndex(text=>text.includes('Second fresh paragraph.'));
          editor.focus(); editor.setCursor({line,ch:4});
        }""")
        expect(page.frame_locator("#preview").locator(".markata-sync-position")).to_contain_text(
            "Second fresh paragraph.", timeout=10000
        )
        # The reverse interaction must also land on the correct fresh source
        # line, rather than an anchor retained from before Discard.
        page.frame_locator("#preview").locator("p").filter(has_text="Second fresh paragraph.").click()
        page.wait_for_function("""() => {
          const editor=document.querySelector('.CodeMirror').CodeMirror;
          return editor.getLine(editor.getCursor().line).includes('Second fresh paragraph.');
        }""")
        # Additional edits can arrive while an earlier render is still in
        # flight. The preview must eventually reflect the newest revision,
        # including during rapid typing immediately after a Discard.
        for number in range(4):
            fresh += f"\nLive revision {number}.\n"
            self.edit_source(page, fresh)
            page.wait_for_timeout(140)
        expect(page.frame_locator("#preview").locator(".post-content")).to_contain_text(
            "Live revision 3.", timeout=15000
        )
        expect(page.frame_locator("#preview").locator(".post-content")).not_to_contain_text(
            "Unpublished local edit"
        )
        self.open_review(page)
        expect(review).to_be_visible()
        expect(review.locator("#publish-source-diff")).to_contain_text("Live revision 3.")
        expect(review.locator("#publish-source-diff")).to_contain_text("First fresh paragraph.")
        expect(review.locator("#publish-source-diff")).to_contain_text("Second fresh paragraph.")
        expect(review.locator("#publish-source-diff")).not_to_contain_text("Unpublished local edit")
        expect(review.locator('[data-publish-mode="source"]')).to_have_attribute("aria-selected", "true")
        # Large rendered pages are deliberately loaded only when requested.
        review.locator('[data-publish-mode="rich"]').click()
        expect(page.frame_locator("#publish-rich-frame").locator(".post-content")).to_contain_text(
            "Live revision 3.", timeout=10000
        )
        expect(page.frame_locator("#publish-rich-frame").locator(".post-content")).to_contain_text(
            "Second fresh paragraph.", timeout=10000
        )
        expect(page.frame_locator("#publish-rich-frame").locator(".post-content")).not_to_contain_text(
            "Unpublished local edit"
        )
        review.locator("#publish-back").click()
        expect(review).not_to_be_visible()
        self.assertEqual((self.site / "posts/discard-flow.md").read_text(encoding="utf-8"), fresh)
        page.reload()
        expect(page.locator("#active-file")).to_contain_text("posts/discard-flow.md")
        self.assertEqual(page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()"), fresh)
        self.assertEqual(self.git(self.site, "diff", "--cached", "--name-only"), "")
        self.assertEqual(errors, [])

    def test_autosave_preserves_external_edit_and_browser_recovery(self):
        context = self.browser.new_context(accept_downloads=True)
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/external-edit.md", errors)
        expect(page.locator("#markata-gutter-status")).to_contain_text("No Git changes")

        # Another process changes the file after the browser has loaded it.
        post = self.site / "posts/external-edit.md"
        external = "# Changed by external editor\n"
        post.write_text(external, encoding="utf-8")
        browser_draft = "# Uncommitted browser edit\n"
        self.edit_source(page, browser_draft)
        expect(page.locator("#saved")).to_contain_text("Site save failed", timeout=10000)
        expect(page.locator("#saved")).to_contain_text("browser recovery copy kept")
        self.assertEqual(post.read_text(encoding="utf-8"), external)
        expect(page.locator("#workspace-conflict-review")).to_be_visible()
        page.locator("#workspace-conflict-review").click()
        compare = page.locator("#workspace-conflict-dialog")
        expect(compare).to_be_visible()
        expect(compare.locator("#workspace-conflict-browser")).to_have_text(browser_draft)
        expect(compare.locator("#workspace-conflict-disk")).to_have_text(external)
        expect(compare.locator("#workspace-conflict-keep-browser")).to_be_enabled()
        expect(compare.locator("#workspace-conflict-use-disk")).to_be_enabled()
        compare.locator("#workspace-conflict-done").click()
        expect(compare).not_to_be_visible()
        # Comparing the two copies must never mutate the filesystem.
        self.assertEqual(post.read_text(encoding="utf-8"), external)

        # The dirty recovery copy must survive a reload without replacing disk.
        page.reload()
        expect(page.locator("#active-file")).to_contain_text("posts/external-edit.md")
        expect(page.locator("#saved")).to_contain_text("File changed on disk")
        self.assertEqual(page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()"), browser_draft)
        self.assertEqual(post.read_text(encoding="utf-8"), external)
        self.assertEqual(errors, [])

    def test_autosave_ack_updates_recovery_version(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/autosave-clean.md", errors)
        post = self.site / "posts/autosave-clean.md"
        self.edit_source(page, "# First autosave\n")
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        self.assertEqual(post.read_text(encoding="utf-8"), "# First autosave\n")

        page.reload()
        expect(page.locator("#active-file")).to_contain_text("posts/autosave-clean.md")
        self.assertEqual(page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()"), "# First autosave\n")
        self.edit_source(page, "# Second autosave\n")
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        self.assertEqual(post.read_text(encoding="utf-8"), "# Second autosave\n")
        self.assertEqual(errors, [])

    def test_autosave_retries_after_transient_server_failure(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        failures = []

        def flaky_save(route):
            # The first save hits a restarting server; later ones go through.
            if route.request.method == "PUT" and not failures:
                failures.append(route.request.url)
                route.fulfill(status=503, content_type="application/json",
                              body=json.dumps({"error": "editor is restarting"}))
            else:
                route.continue_()

        page.route("**/workspace/file?path=posts%2Fautosave-retry.md", flaky_save)
        page.goto(self.url)
        self.open_site_file(page, "posts/autosave-retry.md", errors)
        post = self.site / "posts/autosave-retry.md"
        self.edit_source(page, "# Saved after a retry\n")
        expect(page.locator("#saved")).to_contain_text("Not saved to site yet", timeout=10000)
        expect(page.locator("#saved")).to_contain_text("retrying")
        expect(page.locator("#saved")).to_contain_text("draft kept on this device")
        # No further keystroke: the retry alone must deliver the edit.
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=15000)
        self.assertEqual(post.read_text(encoding="utf-8"), "# Saved after a retry\n")
        self.assertEqual(len(failures), 1)
        self.assertEqual(errors, [])

    def test_reopening_resumes_a_draft_that_never_reached_the_site(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        target = "**/workspace/file?path=posts%2Fautosave-resume.md"

        def offline_save(route):
            if route.request.method == "PUT":
                route.abort("internetdisconnected")
            else:
                route.continue_()

        page.route(target, offline_save)
        page.goto(self.url)
        self.open_site_file(page, "posts/autosave-resume.md", errors)
        post = self.site / "posts/autosave-resume.md"
        draft = "# Written while offline\n"
        self.edit_source(page, draft)
        expect(page.locator("#saved")).to_contain_text(re.compile("Not saved to site yet|Site save failed"), timeout=10000)
        self.assertEqual(post.read_text(encoding="utf-8"), "# Before resume\n")

        # The tab is reloaded before any retry succeeds. Reopening the post
        # must send the device draft without waiting for another keystroke.
        page.unroute(target)
        page.reload()
        expect(page.locator("#active-file")).to_contain_text("posts/autosave-resume.md", timeout=10000)
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        self.assertEqual(post.read_text(encoding="utf-8"), draft)
        self.assertEqual(page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()"), draft)
        self.assertEqual(errors, [])

    def open_autosave_page(self, path, handler=None, clock=False):
        # The autosave failure cases reuse one post and reset it first. More
        # fixture posts would push draft.md out of the virtualized file tree.
        (self.site / path).write_text("# Before autosave case\n", encoding="utf-8")
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        if clock:
            page.clock.install()
        if handler:
            page.route("**/workspace/file?path=" + path.replace("/", "%2F"), handler)
        page.goto(self.url)
        self.open_site_file(page, path, errors)
        return page, errors

    def test_autosave_does_not_trust_a_sign_in_page_reply(self):
        puts = []

        def sign_in_page(route):
            # An expired proxy session answers with its HTML login page.
            if route.request.method == "PUT" and not puts:
                puts.append(route.request.post_data)
                route.fulfill(status=200, content_type="text/html", body="<!doctype html><title>Sign in</title>")
            else:
                route.continue_()

        page, errors = self.open_autosave_page("posts/autosave-retry.md", sign_in_page)
        post = self.site / "posts/autosave-retry.md"
        self.edit_source(page, "# Saved after signing in\n")
        expect(page.locator("#saved")).to_contain_text("Not saved to site yet", timeout=10000)
        expect(page.locator("#saved")).to_contain_text("sign in again")
        self.assertEqual(post.read_text(encoding="utf-8"), "# Before autosave case\n")
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=15000)
        self.assertEqual(post.read_text(encoding="utf-8"), "# Saved after signing in\n")
        self.assertEqual(errors, [])

    def test_lost_save_reply_is_not_reported_as_a_conflict(self):
        lost = []

        def lose_first_reply(route):
            if route.request.method == "PUT" and not lost:
                # The write reaches the disk, but the proxy times out.
                lost.append(route.fetch().status)
                route.fulfill(status=502, content_type="application/json", body='{"error":"bad gateway"}')
            else:
                route.continue_()

        page, errors = self.open_autosave_page("posts/autosave-retry.md", lose_first_reply)
        post = self.site / "posts/autosave-retry.md"
        self.edit_source(page, "# First text\n")
        expect(page.locator("#saved")).to_contain_text("Not saved to site yet", timeout=10000)
        self.assertEqual(lost, [200])
        self.assertEqual(post.read_text(encoding="utf-8"), "# First text\n")
        # A newer edit is sent with the version from before the lost write.
        self.edit_source(page, "# Second text\n")
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        self.assertEqual(post.read_text(encoding="utf-8"), "# Second text\n")
        expect(page.locator("#workspace-conflict-review")).to_be_hidden()
        self.assertEqual(errors, [])

    def test_autosave_retries_only_the_newest_edit(self):
        bodies = []

        def fail_first(route):
            if route.request.method == "PUT":
                bodies.append(route.request.post_data)
                if len(bodies) == 1:
                    route.fulfill(status=503, content_type="application/json", body='{"error":"restarting"}')
                    return
            route.continue_()

        page, errors = self.open_autosave_page("posts/autosave-retry.md", fail_first)
        post = self.site / "posts/autosave-retry.md"
        self.edit_source(page, "# Older edit\n")
        expect(page.locator("#saved")).to_contain_text("Not saved to site yet", timeout=10000)
        self.edit_source(page, "# Newest edit\n")
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        page.wait_for_timeout(3000)  # Past the first retry delay.
        self.assertEqual(post.read_text(encoding="utf-8"), "# Newest edit\n")
        self.assertEqual(bodies, ["# Older edit\n", "# Newest edit\n"])
        self.assertEqual(errors, [])

    def test_using_the_disk_copy_cancels_a_pending_retry(self):
        bodies = []

        def always_fail(route):
            if route.request.method == "PUT":
                bodies.append(route.request.post_data)
                route.fulfill(status=503, content_type="application/json", body='{"error":"restarting"}')
            else:
                route.continue_()

        page, errors = self.open_autosave_page("posts/autosave-retry.md", always_fail)
        post = self.site / "posts/autosave-retry.md"
        self.edit_source(page, "# Edit to throw away\n")
        expect(page.locator("#saved")).to_contain_text("retrying in 2s", timeout=10000)
        disk = page.request.get(self.url + "workspace/file?path=posts%2Fautosave-retry.md").json()
        self.assertTrue(page.evaluate(
            "([path, source, version]) => window.MarkataSiteTree.useDiskCopy(path, source, version)",
            ["posts/autosave-retry.md", disk["source"], disk["version"]]))
        page.wait_for_timeout(3500)
        self.assertEqual(bodies, ["# Edit to throw away\n"])
        self.assertEqual(post.read_text(encoding="utf-8"), "# Before autosave case\n")
        expect(page.locator("#saved")).to_contain_text("Using disk copy")
        self.assertEqual(errors, [])

    def test_autosave_retry_budget_runs_out(self):
        bodies = []

        def always_fail(route):
            if route.request.method == "PUT":
                bodies.append(route.request.post_data)
                route.fulfill(status=503, content_type="application/json", body='{"error":"restarting"}')
            else:
                route.continue_()

        page, errors = self.open_autosave_page("posts/autosave-retry.md", always_fail, clock=True)
        self.edit_source(page, "# Never reaches the site\n")
        for attempt, delay in enumerate((2, 4, 8, 16, 32, 60, 60, 60), start=1):
            # Wait for this attempt's request and its failure handling before
            # moving the clock; repeated 60s statuses look the same.
            for _ in range(200):
                if len(bodies) >= attempt:
                    break
                page.wait_for_timeout(50)
            self.assertEqual(len(bodies), attempt)
            expect(page.locator("#saved")).to_contain_text(f"retrying in {delay}s", timeout=10000)
            page.wait_for_timeout(300)
            page.clock.fast_forward(delay * 1000 + 500)
        expect(page.locator("#saved")).to_contain_text("edit again or reconnect to retry", timeout=10000)
        page.clock.fast_forward(120000)
        self.assertEqual(len(bodies), 9)
        self.assertEqual(errors, [])

    def test_reopening_does_not_resend_a_draft_after_the_disk_moved(self):
        target = "**/workspace/file?path=posts%2Fautosave-retry.md"
        puts = []

        def offline_save(route):
            if route.request.method == "PUT":
                route.abort("internetdisconnected")
            else:
                route.continue_()

        page, errors = self.open_autosave_page("posts/autosave-retry.md", offline_save)
        post = self.site / "posts/autosave-retry.md"
        self.edit_source(page, "# Offline draft\n")
        expect(page.locator("#saved")).to_contain_text("Not saved to site yet", timeout=10000)
        post.write_text("# Changed by another device\n", encoding="utf-8")
        page.unroute(target)
        page.on("request", lambda request: puts.append(request.url) if request.method == "PUT" else None)
        page.reload()
        expect(page.locator("#saved")).to_contain_text("File changed on disk", timeout=10000)
        page.wait_for_timeout(1000)
        self.assertEqual(puts, [])
        self.assertEqual(post.read_text(encoding="utf-8"), "# Changed by another device\n")
        self.assertEqual(page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()"), "# Offline draft\n")
        self.assertEqual(errors, [])

    def test_changes_panel_explains_paused_origin_updates(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        state = {"origin_sync": {
            "state": "blocked", "checked_at": "2026-12-24T10:00:00Z",
            "message": "origin changed these drafts since this editor last saw them; publish or review them to resume origin updates",
            "paths": ["posts/conflict-publish.md"],
        }}

        def with_origin_sync(route):
            response = route.fetch()
            data = response.json()
            data["origin_sync"] = state["origin_sync"]
            route.fulfill(response=response, body=json.dumps(data))

        page.route("**/workspace/changes", with_origin_sync)
        page.goto(self.url)
        self.open_site_file(page, "posts/publish-flow.md")
        self.open_changes(page)
        notice = page.locator("#workspace-changes-panel #workspace-changes-origin")
        expect(notice).to_be_visible(timeout=10000)
        expect(notice).to_contain_text("Origin updates paused")
        expect(notice).to_contain_text("posts/conflict-publish.md")
        expect(notice).to_have_attribute("data-state", "blocked")

        state["origin_sync"] = {"state": "current", "checked_at": "2026-12-24T10:05:00Z",
                                "current_at": "2026-12-24T10:05:00Z"}
        page.locator("#workspace-changes-refresh").click()
        expect(notice).to_contain_text("Up to date with origin")
        expect(notice).to_have_attribute("data-state", "current")

    @staticmethod
    def edit_source(page, content):
        # CodeMirror.setValue() is a load/reset operation and deliberately
        # does not invoke browser autosave. Use a real edit origin instead.
        page.evaluate("""source => {
          const editor=document.querySelector('.CodeMirror').CodeMirror;
          editor.replaceRange(
            source, {line:0,ch:0},
            editor.posFromIndex(editor.getValue().length), '+input');
        }""", content)

    @staticmethod
    def open_site_file(page, path, errors=None):
        # The initial /workspace fetch is async. Earlier tests asked openFile
        # before the registry was populated, so the call silently did nothing.
        try:
            page.wait_for_function(
                "(target) => Boolean(window.MarkataSiteTree?.files?.().some(item => item.path === target))",
                arg=path,
                timeout=10000,
            )
        except Exception as error:
            debug = page.evaluate("""() => ({
              files:window.MarkataSiteTree?.files?.().map(file => file.path),
              visibleError:document.querySelector('#error')?.textContent,
              activeFile:window.MarkataSiteTree?.activeFile?.(),
              readyState:document.readyState,
              codeMirror:!!document.querySelector('.CodeMirror')?.CodeMirror,
              shortcutCount:window.MarkataShortcuts?.all?.().length,
              publishDialog:!!document.querySelector('#publish-review'),
            })""")
            server = page.request.get(page.url.rstrip("/") + "/workspace")
            raise AssertionError(
                f"workspace file {path!r} never became available: browser={debug}, "
                f"javascript_errors={errors}, server={server.status} {server.text()[:1500]}"
            ) from error
        page.evaluate("(target) => window.MarkataSiteTree.openFile(target)", path)
        expect(page.locator("#active-file")).to_have_text(path)

    @staticmethod
    def open_changes(page):
        page.locator("#workspace-tab-changes").click()

    @classmethod
    def open_review(cls, page):
        cls.open_changes(page)
        page.locator("#publish-review-open").click()

    def test_discard_new_untracked_post_removes_source_and_only_its_recovery(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)

        path = "posts/untracked-discard.md"
        original = "# New untracked draft\\n"
        created = page.request.post(
            self.url.rstrip("/") + "/workspace/file?path=" + path,
            data=original,
            headers={"Origin": self.url.rstrip("/"), "Content-Type": "text/plain"},
        )
        self.assertEqual(created.status, 201, created.text())
        page.reload()
        self.open_site_file(page, path, errors)
        self.assertEqual(page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()"), original)
        # Keep a separate browser recovery copy untouched.
        page.evaluate("""() => {
          localStorage.setItem('markata-unrelated-draft-test', 'keep');
          window.MarkataSiteTree.save();
        }""")
        self.open_review(page)
        review = page.locator("#publish-review")
        expect(review).to_be_visible()
        expect(review.locator("#publish-before-name")).to_have_text("New page")
        expect(review.locator("#publish-discard")).to_be_enabled()
        review.locator("#publish-discard").click()
        expect(review.locator("#publish-discard-description")).to_contain_text("Permanently delete")
        expect(review.locator("#publish-discard-description")).to_contain_text(path)
        review.locator("#publish-discard-accept").click()
        page.wait_for_function("""() => window.MarkataSiteTree?.activeFile?.() !== 'posts/untracked-discard.md'""", timeout=15000)
        self.assertFalse((self.site / path).exists())
        self.assertEqual(self.git(self.site, "diff", "--cached", "--name-only"), "")
        self.assertIsNone(page.evaluate("""() => {
          const id = window.MarkataSiteTree.workspaceId();
          return localStorage.getItem('markata-workspace-v1:' + id + ':buffer:file:posts/untracked-discard.md');
        }"""))
        self.assertEqual(page.evaluate("localStorage.getItem('markata-unrelated-draft-test')"), "keep")
        self.assertEqual(errors, [])

    def test_review_close_inflight_request_does_not_block_reopening(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/autosave-clean.md", errors)

        # Hold the first review response after the user opens the dialog.
        # A closed review must not block a fresh one or overwrite its state.
        page.evaluate("""() => {
          const realFetch = window.fetch.bind(window);
          let held = false;
          window.fetch = (input, options) => {
            const url = typeof input === 'string' ? input : input.url;
            if (!held && url.startsWith('/workspace/publish/review?')) {
              held = true;
              return new Promise((resolve, reject) => {
                window.__releaseHeldReview = () =>
                  realFetch(input, options).then(resolve, reject);
              });
            }
            return realFetch(input, options);
          };
        }""")
        self.open_review(page)
        review = page.locator("#publish-review")
        expect(review).to_be_visible()
        page.wait_for_function("typeof window.__releaseHeldReview === 'function'")
        review.locator("#publish-back").click()
        expect(review).not_to_be_visible()

        # The previous network response is deliberately still outstanding.
        self.open_review(page)
        expect(review).to_be_visible()
        expect(review.locator("#publish-body")).to_be_visible(timeout=10000)
        expect(review.locator("#publish-path")).to_have_text("posts/autosave-clean.md")
        page.evaluate("window.__releaseHeldReview()")
        expect(review.locator("#publish-body")).to_be_visible()
        expect(review).to_have_attribute("data-unavailable", "false")
        self.assertEqual(errors, [])
        review.locator("#publish-back").click()

    def test_frontmatter_review_commit_message_and_temporary_push(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/publish-flow.md", errors)

        page.get_by_role("button", name="Properties", exact=True).click()
        tags = page.locator('[data-field="tags"]')
        tags.get_by_role("textbox", name="New tag").fill("browser-test")
        tags.get_by_role("button", name="Add", exact=True).click()
        expect(tags.locator(".fm-tag-chip")).to_have_count(2)
        expect(tags.locator(".fm-tag-chip").nth(1)).to_contain_text("browser-test")
        published = page.locator('[data-field="published"] input[type="checkbox"]')
        published.check()
        expect(page.locator("#source")).to_have_value(re.compile(r"published: true"))
        expect(page.locator("#source")).to_have_value(re.compile(r"browser-test"))

        page.get_by_role("button", name="Back to Markdown").click()
        source = page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.edit_source(page, source.replace(
            "# Before\n\nInitial copy.", "# After\n\nRevised copy for browser verification."
        ))
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        self.open_changes(page)
        panel = page.locator("#workspace-changes-panel")
        expect(panel.locator("#workspace-changes-list")).to_contain_text("posts/publish-flow.md")
        self.open_review(page)
        review = page.locator("#publish-review")
        expect(review).to_be_visible()
        expect(review.locator('[data-publish-mode="source"]')).to_have_attribute("aria-selected", "true")
        review.get_by_role("tab", name="Source diff").click()
        expect(review.locator('[data-publish-view="source"]')).to_be_visible()
        expect(review.locator('[data-publish-view="source"]')).to_contain_text("published")
        # Optional Pierre must actually initialize and render. A missing module,
        # failed chunk, or asynchronously rejected render is a regression.
        review.get_by_role("tab", name="Full diff").click()
        pierre = review.locator("#publish-pierre-host")
        expect(pierre).to_have_attribute("data-state", "ready", timeout=20000)
        expect(pierre.locator("pre[data-diff]").first).to_have_attribute("data-diff-type", "single")
        expect(pierre.locator("code").last).to_contain_text(
            "Revised copy for browser verification.", timeout=20000
        )
        expect(review.locator("#publish-pierre-error")).to_be_hidden()
        review.get_by_role("tab", name="Commit message").click()
        message = "Publish browser fixture: revised post"
        review.locator("#publish-commit-message").fill(message)
        review.get_by_role("tab", name="Rendered diff").click()
        review.get_by_role("button", name="Commit selected page").click()
        expect(review.get_by_role("button", name="Push to origin")).to_be_visible()
        # Immediately update the still-open Changes panel when publication
        # creates a commit; don't wait for the 15-second polling interval.
        expect(panel.locator("#workspace-changes-list")).not_to_contain_text("posts/publish-flow.md", timeout=3000)
        self.assertEqual(self.git(self.site, "log", "-1", "--format=%B"), message)
        committed_post = self.git(self.site, "show", "HEAD:posts/publish-flow.md")
        self.assertIn("published: true", committed_post)
        self.assertIn("browser-test", committed_post)
        self.assertIn("Revised copy for browser verification.", committed_post)

        original_commit = self.git(self.site, "rev-parse", "HEAD")
        remote_work = self.root / "push-race-remote-work"
        self.git(self.root, "clone", "--branch", "main", str(self.remote), str(remote_work))
        self.git(remote_work, "config", "user.name", "Remote Push Race Test")
        self.git(remote_work, "config", "user.email", "remote-push-race@example.invalid")
        (remote_work / "remote-push-race.txt").write_text("Origin moved during review.\n", encoding="utf-8")
        self.git(remote_work, "add", "remote-push-race.txt")
        self.git(remote_work, "commit", "-m", "Remote changed during review")
        self.git(remote_work, "push", "origin", "main")
        remote_parent = self.git(remote_work, "rev-parse", "HEAD")
        review.get_by_role("button", name="Push to origin").click()
        expect(review).not_to_be_visible(timeout=30000)
        expect(page.locator("#markata-publish-status")).to_contain_text("Sent to site", timeout=10000)
        commit = self.git(self.site, "rev-parse", "HEAD")
        self.assertNotEqual(commit, original_commit, "sync should rebase the reviewed post commit")
        self.assertEqual(self.git(self.site, "rev-parse", "HEAD^"), remote_parent)
        self.assertEqual(self.git(self.remote, "rev-parse", "refs/heads/main"), commit)
        self.assertEqual(self.git(self.remote, "log", "-1", "--format=%B", "refs/heads/main"), message)
        self.assertEqual(self.git(self.remote, "show", "refs/heads/main:remote-push-race.txt"), "Origin moved during review.")
        self.assertEqual(errors, [])


    def test_editor_remains_typable_when_workspace_is_unavailable(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        # The source editor must remain available if workspace discovery
        # fails; recovery stays local until the server becomes available.
        page.route(re.compile(r"/workspace(?:\\?|$)"), lambda route: route.abort())
        page.goto(self.url, wait_until="domcontentloaded")
        page.wait_for_selector(".CodeMirror")
        page.locator(".CodeMirror").click()
        page.keyboard.type("Local-first editor probe")
        page.wait_for_function("""() => document.querySelector('.CodeMirror').CodeMirror
            .getValue().includes('Local-first editor probe')""")

    def test_editor_update_notice_saves_before_reload(self):
        post = self.site / "posts" / "editor-update.md"
        original = post.read_text(encoding="utf-8")
        self.addCleanup(lambda: post.write_text(original, encoding="utf-8"))
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        page.goto(self.url)
        self.open_site_file(page, "posts/editor-update.md")
        self.edit_source(page, "# Saved through update notice\n")

        def newer_asset(route):
            if route.request.method == "HEAD":
                route.fulfill(status=200, headers={"ETag": '"' + "f" * 64 + '"'})
            else:
                route.continue_()

        page.route(re.compile(r"/editor/publish-review\.js"), newer_asset)
        page.evaluate("window.dispatchEvent(new Event('focus'))")
        notice = page.locator("#markata-editor-update")
        expect(notice).to_contain_text("Editor update ready")
        with page.expect_navigation():
            notice.get_by_role("button", name="Save and reload").click()
        page.wait_for_function("""() => document.querySelector('.CodeMirror')?.CodeMirror
            .getValue().includes('Saved through update notice')""")
        self.assertIn("Saved through update notice", post.read_text(encoding="utf-8"))

    def test_changes_panel_lists_all_unopened_files(self):
        # The workspace-wide inventory must include files never opened in
        # CodeMirror, staged content and changes outside the content glob.
        staged = self.site / "posts" / "changes-staged.md"
        untracked = self.site / "posts" / "changes-untracked.md"
        outside = self.site / "changes-outside.txt"
        staged.write_text("# Staged but not opened\n", encoding="utf-8")
        untracked.write_text("# New but not opened\n", encoding="utf-8")
        outside.write_text("Non-Markdown worktree change\n", encoding="utf-8")
        self.git(self.site, "add", "--", "posts/changes-staged.md")
        try:
            context = self.phone_context()
            self.addCleanup(context.close)
            page = context.new_page()
            page.goto(self.url)
            self.open_changes(page)
            panel = page.locator("#workspace-changes-panel")
            expect(panel).to_be_visible()
            expect(panel.locator("#workspace-changes-list")).to_contain_text("posts/changes-staged.md")
            expect(panel.locator("#workspace-changes-list")).to_contain_text("posts/changes-untracked.md")
            expect(panel.locator("#workspace-changes-list")).to_contain_text("changes-outside.txt")
            expect(panel.locator("#workspace-changes-list")).to_contain_text("staged")
            expect(panel.locator("#workspace-changes-list")).to_contain_text("New / untracked")
            expect(panel.locator("#workspace-changes-summary")).to_contain_text("to review")
            # A mobile bottom sheet should never exceed the device viewport.
            assert panel.bounding_box()["width"] <= 391
            panel.locator("#workspace-changes-review-open").click()
            review = page.locator("#workspace-changes-review")
            review.locator(".workspace-review-item").filter(has_text="posts/changes-untracked.md").click()
            publish = review.locator("#workspace-review-publish")
            expect(publish).to_be_visible()
            button_box = publish.bounding_box()
            assert button_box["x"] >= 0 and button_box["x"] + button_box["width"] <= 391
            review.locator("#workspace-review-close").click()
            panel.locator("#workspace-changes-close").click()
            expect(panel).not_to_be_visible()
        finally:
            self.git(self.site, "reset", "-q", "HEAD", "--", "posts/changes-staged.md")
            staged.unlink(missing_ok=True)
            untracked.unlink(missing_ok=True)
            outside.unlink(missing_ok=True)

    def test_changes_panel_opens_diff_without_full_post_review(self):
        post = self.site / "posts" / "external-edit.md"
        original = post.read_text(encoding="utf-8")
        post.write_text("# Changed without opening in editor\n", encoding="utf-8")
        try:
            context = self.browser.new_context()
            self.addCleanup(context.close)
            page = context.new_page()
            page.goto(self.url)
            self.open_changes(page)
            panel = page.locator("#workspace-changes-panel")
            row = panel.locator(".workspace-change").filter(has_text="posts/external-edit.md")
            expect(row).to_be_visible()
            panel.locator("#workspace-changes-review-open").click()
            review = page.locator("#workspace-changes-review")
            expect(review).to_be_visible()
            review.locator(".workspace-review-item").filter(has_text="posts/external-edit.md").click()
            expect(review.locator("#workspace-review-diff")).to_contain_text("Changed without opening")
            expect(page.locator("#publish-review")).not_to_be_visible()
        finally:
            post.write_text(original, encoding="utf-8")

    def test_changes_review_publishes_selected_post_after_final_review(self):
        post = self.site / "posts" / "review-publish.md"
        original = post.read_text(encoding="utf-8")
        self.addCleanup(lambda: post.write_text(original, encoding="utf-8"))
        post.write_text(original.replace("# Before review", "# Published from review"), encoding="utf-8")
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        page.goto(self.url)
        self.open_site_file(page, "posts/quick-publish.md")
        self.open_changes(page)
        page.locator("#workspace-changes-review-open").click()
        queue = page.locator("#workspace-changes-review")
        queue.locator(".workspace-review-item").filter(has_text="posts/review-publish.md").click()
        expect(queue.locator("#workspace-review-publish")).to_be_enabled()
        self.assertIn("# Before review", self.git(self.remote, "show", "refs/heads/main:posts/review-publish.md"))
        queue.locator("#workspace-review-publish").click()
        expect(queue).not_to_be_visible()
        review = page.locator("#publish-review")
        expect(review).to_be_visible()
        expect(review.locator("#publish-path")).to_have_text("posts/review-publish.md")
        expect(review.locator("#publish-commit-and-push")).to_be_enabled(timeout=10000)
        self.assertIn("# Before review", self.git(self.remote, "show", "refs/heads/main:posts/review-publish.md"))
        review.locator("#publish-commit-and-push").click()
        expect(page.locator("#markata-publish-status")).to_contain_text("Sent to site", timeout=30000)
        self.assertIn("# Published from review", self.git(self.remote, "show", "refs/heads/main:posts/review-publish.md"))

    def test_changes_badge_excludes_post_already_sent_to_github(self):
        post = self.site / "posts" / "sent-status.md"
        original = post.read_text(encoding="utf-8")
        self.addCleanup(lambda: post.write_text(original, encoding="utf-8"))
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        page.goto(self.url)
        self.open_site_file(page, "posts/sent-status.md")
        source = page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.edit_source(page, source.replace("# Before send", "# Sent to GitHub"))
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        before = page.request.get(self.url + "workspace/changes").json()
        self.assertEqual(before["attention"], before["total"])
        page.locator("#publish-open").click()
        expect(page.locator("#markata-publish-status")).to_contain_text("Sent to site", timeout=30000)
        expect(page.locator("#markata-gutter-status")).to_contain_text("No unsent changes", timeout=10000)
        expect(page.locator(".markata-change-marker")).to_have_count(0)
        after = page.request.get(self.url + "workspace/changes").json()
        sent = next(item for item in after["entries"] if item["path"] == "posts/sent-status.md")
        self.assertTrue(sent["confirmed_sent"])
        self.assertEqual(after["attention"], after["total"] - 1)
        badge = page.locator("#workspace-tab-changes .workspace-changes-count")
        if after["attention"]:
            expect(badge).to_have_text(str(after["attention"]))
        else:
            expect(badge).to_be_hidden()
        self.open_changes(page)
        panel = page.locator("#workspace-changes-panel")
        row = panel.locator(".workspace-change").filter(has_text="posts/sent-status.md")
        expect(row).to_have_count(0)
        expect(panel.locator("#workspace-changes-summary")).to_contain_text("already sent")
        expect(panel.locator(".workspace-changes-git-details")).not_to_have_attribute("open", "")
        expect(panel.locator("#workspace-changes-raw-summary")).to_contain_text("local Git")
        review = page.locator("#workspace-changes-review")
        if panel.locator("#workspace-changes-review-open").is_enabled():
            panel.locator("#workspace-changes-review-open").click()
            expect(review.locator(".workspace-review-item").filter(has_text="posts/sent-status.md")).to_have_count(0)
            review.locator("#workspace-review-close").click()
        panel.locator('[data-inventory-filter="sent"]').click()
        expect(row).to_contain_text("Sent to GitHub")
        expect(row).to_have_attribute("data-sent", "true")
        row.click()
        expect(review.locator('[data-review-filter="sent"]')).to_have_attribute("aria-pressed", "true")
        review.locator(".workspace-review-item").filter(has_text="posts/sent-status.md").click()
        expect(review.locator("#workspace-review-baseline")).to_contain_text("Older local commit")
        expect(review.locator("#workspace-review-keep")).to_be_hidden()
        expect(review.locator("#workspace-review-reset")).to_be_hidden()
        expect(review.locator("#workspace-review-publish")).to_be_hidden()
        review.locator("#workspace-review-close").click()
        panel.locator("#workspace-changes-close").click()
        self.edit_source(page, page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()") + "\nAnother edit.\n")
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        expect(page.locator("#markata-gutter-status")).to_contain_text("unsent change region")
        expect(page.locator(".markata-change-marker").first).to_be_visible()
        changed = page.request.get(self.url + "workspace/changes").json()
        edited = next(item for item in changed["entries"] if item["path"] == "posts/sent-status.md")
        self.assertFalse(edited["confirmed_sent"])
        self.assertEqual(changed["attention"], changed["total"])
        self.open_changes(page)
        panel.locator('[data-inventory-filter="all"]').click()
        expect(row).to_contain_text("posts/sent-status.md")

    def test_new_numbered_ping_keeps_entered_title(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        page.goto(self.url)
        # Opening files changes the address with history.pushState; only a
        # reload would drop this marker.
        page.evaluate("window.__markataSameDocument = true")
        page.evaluate("window.MarkataSiteTree.import('# Scratch kept across creation\\n')")
        page.wait_for_function(
            "() => Boolean(window.MarkataShortcuts?.all?.().some(c => c.id === 'workbench.newPost'))"
        )
        self.assertTrue(page.evaluate("window.MarkataShortcuts.execute('workbench.newPost')"))
        expect(page.locator("#template-picker")).to_be_visible()
        page.locator("#template-picker-query").fill("Ping")
        page.locator(".template-choice").filter(has_text="A short ping post.").click()
        expect(page.locator("#create-dialog")).to_be_visible()
        expect(page.locator("#create-filename-mode")).to_have_value("numbered")
        page.locator("#create-title").fill("A ping with a real title")
        page.locator("#create-directory").fill("posts")
        page.locator("#create-remember-defaults").uncheck()
        destination = page.locator("#create-path-preview").inner_text().split(" · ")[0]
        self.assertRegex(destination, r"^posts/ping-\d+\.md$")
        post = self.site / destination
        self.addCleanup(lambda: post.unlink(missing_ok=True))
        page.locator("#create-submit").click()
        expect(page.locator("#active-file")).to_contain_text(destination, timeout=10000)
        self.assertTrue(page.evaluate("window.__markataSameDocument === true"), "creating a post must not reload the editor")
        expect(page).to_have_url(self.url + "edit/" + destination)
        self.assertIn('title: "A ping with a real title"', post.read_text(encoding="utf-8"))
        page.evaluate("window.MarkataFrontmatter.open()")
        expect(page.locator("#fm-summary-title")).to_have_text("A ping with a real title")
        page.evaluate("window.MarkataSiteTree.openPicker()")
        page.locator("#files-query").fill(destination.split("/")[-1])
        expect(page.locator("#files-results")).to_contain_text(destination)
        page.locator(".file-picker .commands-close").click()
        page.locator("#workspace-tab-files").click()
        expect(self.reveal_tree_item(page, destination.split("/")[-1])).to_be_visible()
        # Return to the unsaved scratch buffer through the Open file dialog.
        # The tree is virtualized, so its draft.md row may not be rendered.
        self.open_with_picker(page, "draft.md")
        expect(page.locator("#active-file")).to_have_text("draft.md")
        self.assertEqual(page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()"),
                         "# Scratch kept across creation\n")

    @staticmethod
    def open_with_picker(page, path):
        # Open a workspace entry, including the unsaved scratch buffer, the
        # way a user does: Open file dialog, type the name, choose the row.
        page.evaluate("window.MarkataSiteTree.openPicker()")
        page.locator("#files-query").fill(path)
        page.locator("#files-results [role=option]").filter(
            has=page.locator(".file-result-path", has_text=re.compile(f"^{re.escape(path)}$"))
        ).click()
        expect(page.locator(".file-picker")).not_to_be_visible()

    @staticmethod
    def reveal_tree_item(page, name, max_scrolls=40):
        # The file tree renders only the rows near its viewport. Fixture
        # posts created by earlier tests can push a row out of the DOM, so
        # scroll the tree from the top until the row is rendered.
        tree = page.locator("#site-files")
        item = tree.get_by_role("treeitem", name=name, exact=True)
        tree.get_by_role("treeitem").first.hover()
        page.mouse.wheel(0, -100000)
        for _ in range(max_scrolls):
            if item.count():
                break
            page.mouse.wheel(0, 300)
            page.wait_for_timeout(50)
        return item

    def test_quick_publish_only_active_post(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/quick-publish.md", errors)
        source = page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.edit_source(page, source.replace("# Quick before", "# Quick after"))
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        self.open_changes(page)
        panel = page.locator("#workspace-changes-panel")
        expect(panel.locator("#workspace-changes-list")).to_contain_text("posts/quick-publish.md")
        local_head = self.git(self.site, "rev-parse", "HEAD")
        page.locator(".CodeMirror").click()
        page.keyboard.press("Control+S")
        expect(page.locator("#markata-publish-status")).to_contain_text("Sent to site", timeout=30000)
        self.assertIn("# Quick after", self.git(self.remote, "show", "refs/heads/main:posts/quick-publish.md"))
        self.assertIn("published: true", self.git(self.remote, "show", "refs/heads/main:posts/quick-publish.md"))
        self.assertEqual(self.git(self.site, "rev-parse", "HEAD"), local_head)
        publish_button = page.locator("#publish-open")
        expect(publish_button).to_have_text("Publish post", timeout=15000)
        expect(publish_button).to_be_enabled()
        source = page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.edit_source(page, source + "\nA later edit to publish.\n")
        expect(publish_button).to_have_text("Publish post", timeout=15000)
        expect(publish_button).to_be_enabled()
        self.assertEqual(errors, [])

    def test_quick_publish_syncs_disjoint_origin_change(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/sync-publish.md", errors)
        source = page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.edit_source(page, source.replace("# Sync before", "# Sync after"))
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)

        remote_work = self.root / "quick-sync-remote-work"
        self.git(self.root, "clone", "--branch", "main", str(self.remote), str(remote_work))
        self.git(remote_work, "config", "user.name", "Remote Sync Test")
        self.git(remote_work, "config", "user.email", "remote-sync@example.invalid")
        (remote_work / "remote-only.txt").write_text("Remote changed another file.\n", encoding="utf-8")
        self.git(remote_work, "add", "remote-only.txt")
        self.git(remote_work, "commit", "-m", "Remote unrelated change")
        self.git(remote_work, "push", "origin", "main")

        local_head = self.git(self.site, "rev-parse", "HEAD")
        page.locator(".CodeMirror").click()
        page.keyboard.press("Control+S")
        expect(page.locator("#markata-publish-status")).to_contain_text("Sent to site", timeout=30000)
        self.assertIn("# Sync after", self.git(self.remote, "show", "refs/heads/main:posts/sync-publish.md"))
        self.assertEqual(self.git(self.site, "rev-parse", "HEAD"), local_head)
        self.assertEqual(self.git(self.remote, "show", "refs/heads/main:remote-only.txt"), "Remote changed another file.")
        self.assertEqual(errors, [])

    def test_quick_publish_shows_one_same_post_conflict(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/conflict-publish.md", errors)
        source = page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.edit_source(page, source.replace("# Conflict before", "# My edit"))
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)

        remote_work = self.root / "conflict-remote-work"
        self.git(self.root, "clone", "--branch", "main", str(self.remote), str(remote_work))
        self.git(remote_work, "config", "user.name", "Remote Conflict Test")
        self.git(remote_work, "config", "user.email", "remote-conflict@example.invalid")
        remote_post = remote_work / "posts" / "conflict-publish.md"
        remote_post.write_text(source.replace("# Conflict before", "# Origin edit"), encoding="utf-8")
        self.git(remote_work, "add", "posts/conflict-publish.md")
        self.git(remote_work, "commit", "-m", "Origin changed same post")
        self.git(remote_work, "push", "origin", "main")

        page.locator(".CodeMirror").click()
        page.keyboard.press("Control+S")
        review = page.locator("#publish-review")
        expect(review).to_be_visible(timeout=30000)
        expect(review.locator("#publish-notice")).to_contain_text("The published post changed")
        expect(page.locator("#markata-publish-status")).to_have_text("Review needed")
        expect(page.locator("#cms-publish-toast")).to_be_hidden()
        expect(review.locator("#publish-source-diff")).to_contain_text("# My edit")
        expect(review.locator("#publish-source-diff")).to_contain_text("# Origin edit")
        self.assertIn("# My edit", (self.site / "posts" / "conflict-publish.md").read_text(encoding="utf-8"))

        # Publish my version resolves the review instead of asking again.
        local_head = self.git(self.site, "rev-parse", "HEAD")
        expect(review.locator("#publish-take-origin")).to_be_visible()
        review.locator("#publish-keep-mine").click()
        expect(review).to_be_hidden(timeout=30000)
        expect(page.locator("#markata-publish-status")).to_contain_text("Sent to site", timeout=30000)
        self.assertIn("# My edit", self.git(self.remote, "show", "refs/heads/main:posts/conflict-publish.md"))
        self.assertEqual(self.git(self.site, "rev-parse", "HEAD"), local_head)

        # The pushed version is the new baseline, so a later edit publishes directly.
        source = page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.edit_source(page, source + "\nAfter resolving.\n")
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        page.locator(".CodeMirror").click()
        page.keyboard.press("Control+S")
        expect(page.locator("#markata-publish-status")).to_contain_text("Sent to site", timeout=30000)
        self.assertIn("After resolving.", self.git(self.remote, "show", "refs/heads/main:posts/conflict-publish.md"))
        expect(review).to_be_hidden()
        self.assertEqual(errors, [])

    def test_same_post_conflict_can_use_origin_version(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/take-origin.md", errors)
        source = page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.edit_source(page, source.replace("# Take before", "# Mine"))
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)

        remote_work = self.root / "take-origin-remote-work"
        self.git(self.root, "clone", "--branch", "main", str(self.remote), str(remote_work))
        self.git(remote_work, "config", "user.name", "Remote Take Test")
        self.git(remote_work, "config", "user.email", "remote-take@example.invalid")
        origin_source = source.replace("# Take before", "# Origin wins")
        (remote_work / "posts" / "take-origin.md").write_text(origin_source, encoding="utf-8")
        self.git(remote_work, "add", "posts/take-origin.md")
        self.git(remote_work, "commit", "-m", "Origin changed same post")
        self.git(remote_work, "push", "origin", "main")
        origin_head = self.git(self.remote, "rev-parse", "refs/heads/main")

        page.locator(".CodeMirror").click()
        page.keyboard.press("Control+S")
        review = page.locator("#publish-review")
        expect(review.locator("#publish-take-origin")).to_be_visible(timeout=30000)
        review.locator("#publish-take-origin").click()
        expect(review).to_be_hidden(timeout=15000)
        self.assertEqual(page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()"), origin_source)
        self.assertEqual((self.site / "posts" / "take-origin.md").read_text(encoding="utf-8"), origin_source)
        self.assertEqual(self.git(self.remote, "rev-parse", "refs/heads/main"), origin_head)

        # Edits on top of the origin copy publish without another review.
        self.edit_source(page, origin_source + "\nBuilt on origin.\n")
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        page.locator(".CodeMirror").click()
        page.keyboard.press("Control+S")
        expect(page.locator("#markata-publish-status")).to_contain_text("Sent to site", timeout=30000)
        published = self.git(self.remote, "show", "refs/heads/main:posts/take-origin.md")
        self.assertIn("# Origin wins", published)
        self.assertIn("Built on origin.", published)
        expect(review).to_be_hidden()
        self.assertEqual(errors, [])

    def review_with_stubbed_isolated_publish(self, path, marker, body):
        """Open path, edit it, and quick-publish against a stubbed review response."""
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.route("**/workspace/publish/isolated", lambda route: route.fulfill(
            status=409, content_type="application/json", body=json.dumps(body)))
        page.goto(self.url)
        self.open_site_file(page, path, errors)
        source = page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.edit_source(page, source.replace(marker, "# Mine"))
        expect(page.locator("#saved")).to_have_text("Saved to site", timeout=10000)
        page.locator(".CodeMirror").click()
        page.keyboard.press("Control+S")
        review = page.locator("#publish-review")
        expect(review).to_be_visible(timeout=30000)
        return page, review, errors

    def test_unreadable_origin_copy_offers_no_version_choice(self):
        # The publisher could not load origin's copy. remote_exists is false but
        # says nothing, so this must not read as a deleted post or offer a choice.
        head = self.git(self.remote, "rev-parse", "refs/heads/main")
        message = "The published post changed. Compare it with your saved draft. The origin copy could not be loaded here; keep the local file and review origin in Git."
        page, review, errors = self.review_with_stubbed_isolated_publish("posts/unreadable-origin.md", "# Unreadable before", {
            "status": "review-required", "head": head, "remote_head": head, "message": message,
            "remote_exists": False, "remote_readable": False, "resolvable": False,
        })
        expect(review.locator("#publish-notice")).to_have_text(message)
        expect(review.locator("#publish-before-name")).to_have_text("Origin copy unavailable")
        expect(review.locator("#publish-body")).to_be_hidden()
        expect(review.locator("#publish-keep-mine")).to_be_hidden()
        expect(review.locator("#publish-take-origin")).to_be_hidden()
        self.assertEqual(errors, [])

    def test_sync_recovery_review_keeps_its_instructions(self):
        # Interrupted-rebase recovery is not a version choice: the comparison may
        # show, but the instructions stand alone with no publish actions.
        head = self.git(self.remote, "rev-parse", "refs/heads/main")
        message = "Git stopped while replaying this post. Your drafts are saved in refs/markata/publish-sync/drafts/x; run git rebase --abort, then git stash apply."
        page, review, errors = self.review_with_stubbed_isolated_publish("posts/recovery-review.md", "# Recovery before", {
            "status": "review-required", "head": head, "remote_head": head, "message": message,
            "remote_exists": True, "remote_source": "# Origin\n", "remote_readable": True, "resolvable": False,
        })
        expect(review.locator("#publish-notice")).to_have_text(message)
        expect(review.locator("#publish-before-name")).to_have_text("Origin version")
        expect(review.locator("#publish-keep-mine")).to_be_hidden()
        expect(review.locator("#publish-take-origin")).to_be_hidden()
        self.assertEqual(errors, [])

    def test_git_gutter_large_document(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/publish-flow.md", errors)
        self.open_site_file(page, "posts/long-gutter.md", errors)
        expect(page.locator("#markata-gutter-status")).to_contain_text("No Git changes")
        page.evaluate("""() => {
          const editor=document.querySelector('.CodeMirror').CodeMirror;
          const line=300;
          editor.replaceRange(' locally edited', {line, ch:editor.getLine(line).length});
          editor.scrollIntoView({line,ch:0});
        }""")
        expect(page.locator("#markata-gutter-status")).to_contain_text("Git change region")
        marker = page.locator(".CodeMirror-gutter-wrapper .markata-change-marker")
        expect(marker.first).to_be_visible()
        self.assertGreater(marker.count(), 0)
        # 600-line post with a single edit: do not compare every unchanged
        # line or incorrectly announce that the diff is too large.
        self.open_review(page)
        review = page.locator("#publish-review")
        expect(review.locator("#publish-source-diff")).to_contain_text("locally edited")
        expect(review.locator("#publish-source-diff")).not_to_contain_text("Diff too large")
        assert review.locator(".publish-diff-line").count() < 40
        review.get_by_role("tab", name="Full diff").click()
        host = review.locator("#publish-pierre-host")
        expect(host).to_have_attribute("data-state", "ready", timeout=20000)
        # A one-line edit in a 600-line post must not reserve thousands of
        # pixels for unchanged lines and leave the real edit offscreen.
        size = host.evaluate("(element) => element.scrollHeight")
        self.assertLess(size, 1800, f"Pierre compact hunk layout too tall: {size}px")
        review.locator("#publish-back").click()
        self.assertEqual(errors, [])

    def test_mobile_cms_navigation_and_desktop_mode_switcher(self):
        # Desktop mode switcher and sidebar toggle
        desktop_ctx = self.browser.new_context(viewport={"width": 1440, "height": 900})
        self.addCleanup(desktop_ctx.close)
        page = desktop_ctx.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        expect(page.locator(".header-modes")).to_be_visible()
        page.locator('.header-modes [data-layout-mode="editor"]').click()
        expect(page.locator("#workbench")).to_have_attribute("data-layout", "editor")
        page.locator('.header-modes [data-layout-mode="preview"]').click()
        expect(page.locator("#workbench")).to_have_attribute("data-layout", "preview")
        page.locator('.header-modes [data-layout-mode="split"]').click()
        expect(page.locator("#workbench")).to_have_attribute("data-layout", "split")
        page.locator("#sidebar-toggle").click()
        expect(page.locator("#workbench")).to_have_class(re.compile(r"\bsidebar-hidden\b"))
        page.locator("#sidebar-toggle").click()
        expect(page.locator("#workbench")).not_to_have_class(re.compile(r"\bsidebar-hidden\b"))
        self.assertEqual(errors, [])

        # Mobile full-height CMS app shell (Content / Write / Preview / New)
        mobile_ctx = self.phone_context()
        self.addCleanup(mobile_ctx.close)
        mpage = mobile_ctx.new_page()
        merrors = []
        mpage.on("pageerror", lambda error: merrors.append(str(error)))
        mpage.goto(self.url)
        expect(mpage.locator("#mobile-nav")).to_be_visible()
        expect(mpage.locator("#site-sidebar")).to_be_visible()
        expect(mpage.locator("#editor-pane")).to_be_hidden()
        expect(mpage.locator("#preview-pane")).to_be_hidden()
        self.assertGreater(mpage.locator("#site-sidebar").bounding_box()["height"], 500)
        self.assertLessEqual(mpage.evaluate("document.documentElement.scrollWidth"), 390)

        mpage.locator('#mobile-nav [data-mobile-tab="write"]').click()
        expect(mpage.locator("#editor-pane")).to_be_visible()
        expect(mpage.locator(".CodeMirror")).to_be_visible()
        expect(mpage.locator("#mobile-editing-toolbar")).to_be_visible()
        expect(mpage.locator("#site-sidebar")).to_be_hidden()
        self.assertGreater(mpage.locator("#editor-pane").bounding_box()["height"], 500)

        # Mobile header command palette button opens Command Palette directly from Write
        mpage.locator("#header-commands").click()
        expect(mpage.locator("dialog.markdown-commands[open]")).to_be_visible()
        mpage.keyboard.press("Escape")

        # Tapping header document chip opens Page Properties on mobile
        mpage.locator("#header-doc").click()
        expect(mpage.locator("#frontmatter-panel")).to_be_visible()
        mpage.locator("#frontmatter-toggle").click()

        mpage.locator('#mobile-nav [data-mobile-tab="preview"]').click()
        expect(mpage.locator("#preview-pane")).to_be_visible()
        expect(mpage.locator("#editor-pane")).to_be_hidden()
        self.assertGreater(mpage.locator("#preview-pane").bounding_box()["height"], 500)

        mpage.locator("#mobile-new-post").click()
        expect(mpage.locator("#template-picker")).to_be_visible()
        self.assertEqual(merrors, [])


    def test_cms_publish_menu_opens_changes_and_theme_surfaces_are_opaque(self):
        context = self.browser.new_context(viewport={"width": 1366, "height": 850})
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)

        # Recoloring must settle instead of feeding the root style observer
        # back into itself and freezing the editor.
        page.evaluate("document.documentElement.setAttribute('data-theme', 'dark')")
        expect(page.locator("#header-doc")).to_be_visible()
        self.assertIn(
            page.evaluate("document.documentElement.style.getPropertyValue('--cms-on-accent')"),
            ("#ffffff", "#11151d"),
        )

        page.locator("#sidebar-toggle").click()
        expect(page.locator("#workbench")).to_have_class(re.compile(r"\bsidebar-hidden\b"))
        page.locator("#publish-menu-toggle").click()
        menu = page.locator("#publish-menu")
        expect(menu).to_be_visible()
        self.assertNotEqual(
            menu.evaluate("(node) => getComputedStyle(node).backgroundColor"),
            "rgba(0, 0, 0, 0)",
        )
        menu.locator('[data-publish-action="changes"]').click()
        expect(page.locator("#workbench")).not_to_have_class(re.compile(r"\bsidebar-hidden\b"))
        expect(page.locator("#workspace-tab-changes")).to_have_attribute("aria-selected", "true")
        self.assertEqual(errors, [])

    def test_cms_quick_note_post_metadata_and_distinct_filenames(self):
        context = self.browser.new_context(viewport={"width": 1280, "height": 800})
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        seen_methods = []
        page.on("pageerror", lambda error: errors.append(str(error)))

        def metadata_route(route):
            seen_methods.append(route.request.method)
            route.fulfill(
                status=200,
                content_type="application/json",
                body='{"title":"Quick Capture Fixture","description":"Found from link metadata"}',
            )

        page.route("**/workspace/link-metadata", metadata_route)
        page.goto(self.url)
        page.locator('#cms-quick-actions [data-cms-flow="quick"]').click()
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible()
        dialog.locator("#cms-qn-url").fill("https://example.org/quick-capture")
        dialog.locator("#cms-qn-body").click()
        expect(dialog.locator("#cms-qn-heading")).to_have_value("Quick Capture Fixture")
        self.assertEqual(seen_methods, ["POST"])
        dialog.locator("#cms-qn-submit").click()
        expect(dialog).not_to_be_visible(timeout=10000)
        expect(page.locator("#active-file")).to_contain_text("quick-capture-fixture-", timeout=10000)
        first_path = page.locator("#active-file").inner_text()
        self.assertIn("quick-capture-fixture-", first_path)

        # Another capture with the same title should create a different file.
        page.locator('#cms-quick-actions [data-cms-flow="quick"]').click()
        expect(dialog).to_be_visible()
        dialog.locator("#cms-qn-heading").fill("Quick Capture Fixture")
        dialog.locator("#cms-qn-body").fill("Second independent note")
        dialog.locator("#cms-qn-submit").click()
        expect(dialog).not_to_be_visible(timeout=10000)
        # The editor reloads when a newly created source enters the tree.
        # Ignore the temporary scratch selection during that reload.
        page.wait_for_function(
            """(previous) => {
                const current = document.querySelector('#active-file')?.textContent?.trim() || '';
                return current.includes('quick-capture-fixture-') && current !== previous;
            }""",
            arg=first_path,
            timeout=10000,
        )
        second_path = page.locator("#active-file").inner_text()
        self.assertNotEqual(first_path, second_path)
        self.assertTrue((self.site / first_path).exists())
        self.assertTrue((self.site / second_path).exists())
        self.assertEqual(errors, [])


    def test_vim_system_clipboard_and_image_picker(self):
        context = self.phone_context()
        self.addCleanup(context.close)
        page = context.new_page()
        # add_init_script evaluates source text; a bare arrow function would be
        # declared but never invoked, leaving the default keymap active.
        page.add_init_script("""(() => {
            let text = 'external';
            Object.defineProperty(navigator, 'clipboard', {configurable: true, value: {
                writeText: async value => { text = value; },
                readText: async () => text,
                read: async () => [{types:['text/plain'], getType: async () => new Blob([text], {type:'text/plain'})}]
            }});
            localStorage.setItem('markata-editor-keymap', 'vim');
        })();""")
        page.goto(self.url)
        page.locator('#mobile-nav [data-mobile-tab="write"]').click()
        expect(page.locator(".CodeMirror")).to_be_visible()
        page.evaluate("""() => {
            const cm = document.querySelector('.CodeMirror').CodeMirror;
            cm.setValue('hello world\\nsecond line');
            cm.setCursor(0,0);
            cm.focus();
            if (cm.state.vim.insertMode) CodeMirror.Vim.handleKey(cm, '<Esc>');
        }""")
        page.keyboard.press("y")
        page.keyboard.press("y")
        page.wait_for_function("async () => (await navigator.clipboard.readText()) === 'hello world\\n'")
        page.keyboard.press("p")
        page.wait_for_function("() => document.querySelector('.CodeMirror').CodeMirror.getValue() === 'hello world\\nhello world\\nsecond line'")
        expect(page.locator("#editor-add-image")).to_be_visible()
        page.route("**/workspace/dropper-upload", lambda route: route.fulfill(
            status=200, content_type="application/json", body='{"url":"https://example.com/photo.png"}'))
        with page.expect_file_chooser() as chooser:
            page.locator("#editor-add-image").click()
        chooser.value.set_files({"name":"photo.png","mimeType":"image/png","buffer":b"test image"})
        page.wait_for_function("() => document.querySelector('.CodeMirror').CodeMirror.getValue().includes('https://example.com/photo.png')")

    def test_pwa_android_multi_photo_share_capture_and_save(self):
        context = self.phone_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        page.evaluate("""async () => {
            const registration = await navigator.serviceWorker.ready;
            if (!registration.active) throw new Error('Share service worker not active');
            if (!navigator.serviceWorker.controller) {
                await new Promise((resolve, reject) => {
                    const timeout = setTimeout(() => reject(new Error('No controller')), 10000);
                    navigator.serviceWorker.addEventListener('controllerchange', () => {
                        clearTimeout(timeout); resolve();
                    }, {once: true});
                });
            }
        }""")
        shared_url = page.evaluate("""async () => {
            // A tiny, valid PNG sent through the same Web Share Target multipart
            // POST that Android delivers to an installed Markata PWA.
            const base64 = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLhqQAAAABJRU5ErkJggg==';
            const bytes = Uint8Array.from(atob(base64), c => c.charCodeAt(0));
            const form = new FormData();
            form.set('share_title', 'Weekend photos');
            form.set('share_text', 'Two images from Android');
            form.append('images', new File([bytes], 'first.png', {type: 'image/png'}));
            form.append('images', new File([bytes], 'second.png', {type: 'image/png'}));
            const response = await fetch('/share-target', {method: 'POST', body: form});
            const capture = await response.json();
            if (!response.ok || !capture.share_id) throw new Error('Share target failed: ' + JSON.stringify(capture));
            return location.origin + '/?share_id=' + encodeURIComponent(capture.share_id);
        }""")
        self.assertIn("share_id=", shared_url)
        page.goto(shared_url)
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-heading")).to_have_value("Weekend photos")
        expect(dialog.locator("#cms-qn-tags")).to_have_value("photo")
        expect(dialog.locator("#cms-qn-body")).to_have_value("Two images from Android")
        expect(dialog.locator("#cms-qn-photo-list img")).to_have_count(2)
        self.assertFalse(list((self.site / "static" / "images").glob("weekend-photos*"))
                         if (self.site / "static" / "images").exists() else False)

        # The share remains recoverable if the PWA is closed before saving.
        dialog.locator(".cms-flow-close").click()
        page.reload()
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-photo-list img")).to_have_count(2)
        dialog.locator("#cms-qn-submit").click()
        expect(dialog).not_to_be_visible(timeout=15000)
        expect(page.locator("#active-file")).to_contain_text("weekend-photos-", timeout=15000)
        self.assertNotIn("share_id=", page.url)

        post_path = page.locator("#active-file").inner_text()
        source = (self.site / post_path).read_text(encoding="utf-8")
        self.assertIn("template: photo", source)
        self.assertIn("draft: true", source)
        self.assertIn("![Shared photo 1](/images/", source)
        self.assertIn("![Shared photo 2](/images/", source)
        self.assertIn('image: "/images/', source)
        self.assertEqual(errors, [])



    def test_android_share_target_handles_real_multipart_post_navigation(self):
        context = self.phone_context()
        self.addCleanup(context.close)
        page = context.new_page()
        page.goto(self.url)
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
            const title = document.createElement('input');
            title.name = 'share_title';
            title.value = 'From Android POST navigation';
            const file = document.createElement('input');
            file.type = 'file';
            file.name = 'images';
            file.id = 'pwa-share-navigation-photo';
            form.append(title, file);
            document.body.append(form);
        }""")
        tiny_png = base64.b64decode(
            "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLhqQAAAABJRU5ErkJggg=="
        )
        page.locator("#pwa-share-navigation-photo").set_input_files(
            {"name": "nav.png", "mimeType": "image/png", "buffer": tiny_png}
        )
        with page.expect_navigation(wait_until="domcontentloaded"):
            page.evaluate("document.querySelector('form[action=\\\"/share-target\\\"]').submit()")
        self.assertIn("share_id=", page.url)
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-heading")).to_have_value("From Android POST navigation")
        expect(dialog.locator("#cms-qn-photo-list img")).to_have_count(1)
        dialog.locator("#cms-qn-discard-share").click()
        expect(dialog).not_to_be_visible()
        self.assertNotIn("share_id=", page.url)

    def _share_page(self, **context_options):
        context = self.phone_context(**context_options)
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        return context, page, errors

    def _wait_for_share_worker(self, page):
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
        }""")

    def _submit_share_form(self, page, fields, file_field=None, file_payload=None):
        """Submit a multipart POST navigation to /share-target, as Android
        Chrome does when an installed PWA is picked in the share sheet."""
        page.evaluate("""fields => {
            const form = document.createElement('form');
            form.action = '/share-target';
            form.method = 'POST';
            form.enctype = 'multipart/form-data';
            form.id = 'android-share-form';
            for (const [name, value] of Object.entries(fields)) {
                const input = document.createElement('input');
                input.type = 'hidden'; input.name = name; input.value = value;
                form.append(input);
            }
            document.body.append(form);
        }""", fields)
        if file_field:
            page.evaluate("""name => {
                const input = document.createElement('input');
                input.type = 'file'; input.name = name; input.id = 'android-share-file';
                document.querySelector('#android-share-form').append(input);
            }""", file_field)
            page.locator("#android-share-file").set_input_files(file_payload)
        with page.expect_navigation(wait_until="domcontentloaded"):
            page.evaluate("document.querySelector('#android-share-form').submit()")

    def test_android_share_url_text_creates_draft_link_post(self):
        _, page, errors = self._share_page()
        self._wait_for_share_worker(page)
        # Android browsers send the page URL in share_text with share_url empty.
        self._submit_share_form(page, {
            "share_title": "Shared article",
            "share_text": "https://example.com/articles/shared",
        })
        self.assertIn("share_id=", page.url)
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-heading")).to_have_value("Shared article")
        expect(dialog.locator("#cms-qn-url")).to_have_value("https://example.com/articles/shared")
        expect(dialog.locator("#cms-qn-body")).to_have_value("")
        expect(dialog.locator("#cms-qn-tags")).to_have_value("link")
        expect(dialog.locator("#cms-qn-publish")).not_to_be_checked()
        expect(dialog.locator("#cms-qn-discard-share")).to_be_visible()
        dialog.locator("#cms-qn-submit").click()
        expect(dialog).not_to_be_visible(timeout=15000)
        expect(page.locator("#active-file")).to_contain_text("shared-article-", timeout=15000)
        self.assertNotIn("share_id=", page.url)
        source = (self.site / page.locator("#active-file").inner_text()).read_text(encoding="utf-8")
        self.assertIn("template: link", source)
        self.assertIn('link: "https://example.com/articles/shared"', source)
        self.assertIn("draft: true", source)
        self.assertIn("published: false", source)
        self.assertIn("[Shared article](https://example.com/articles/shared)", source)
        # The saved share is removed, so a fresh start does not reopen it.
        page.goto(self.url)
        page.wait_for_timeout(1000)
        expect(dialog).not_to_be_visible()
        self.assertEqual(errors, [])

    def test_android_share_markdown_file_becomes_draft_note(self):
        _, page, errors = self._share_page()
        self._wait_for_share_worker(page)
        markdown = b"---\ntitle: Notes from my phone\ntags: [x]\n---\n\n# Heading\n\nBody from **Markdown**.\n"
        self._submit_share_form(page, {}, "documents",
                                {"name": "phone-notes.md", "mimeType": "text/markdown", "buffer": markdown})
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-heading")).to_have_value("Notes from my phone")
        expect(dialog.locator("#cms-qn-body")).to_have_value("# Heading\n\nBody from **Markdown**.")
        expect(dialog.locator("#cms-qn-photo-list img")).to_have_count(0)
        dialog.locator("#cms-qn-submit").click()
        expect(dialog).not_to_be_visible(timeout=15000)
        expect(page.locator("#active-file")).to_contain_text("notes-from-my-phone-", timeout=15000)
        source = (self.site / page.locator("#active-file").inner_text()).read_text(encoding="utf-8")
        self.assertIn('title: "Notes from my phone"', source)
        self.assertIn("Body from **Markdown**.", source)
        self.assertEqual(source.count("\n---\n"), 1, source)
        self.assertNotIn("template:", source)
        self.assertEqual(errors, [])

    def test_android_share_rejects_unsupported_file_types(self):
        _, page, _ = self._share_page()
        self._wait_for_share_worker(page)
        self._submit_share_form(page, {"share_title": "Archive"}, "images",
                                {"name": "photos.zip", "mimeType": "application/zip", "buffer": b"PK"})
        expect(page.locator(".cms-toast-message")).to_contain_text(
            "Share failed: Only PNG, JPEG, GIF, and WebP photos", timeout=10000)
        self.assertNotIn("share_", page.url)
        expect(page.locator("#cms-quick-note-dialog")).not_to_be_visible()

    def test_android_share_normalizes_nonstandard_jpeg_type(self):
        _, page, _ = self._share_page()
        self._wait_for_share_worker(page)
        self._submit_share_form(page, {"share_title": "Camera upload"}, "images",
                                {"name": "IMG_0001.jpg", "mimeType": "image/jpg", "buffer": b"\xff\xd8\xff\xd9"})
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-photo-list img")).to_have_count(1)
        self.assertEqual(page.evaluate("""async () => {
            const id = new URLSearchParams(location.search).get('share_id');
            const db = await new Promise((resolve, reject) => {
                const req = indexedDB.open('markata-share-captures-v1', 1);
                req.onsuccess = () => resolve(req.result); req.onerror = () => reject(req.error);
            });
            const capture = await new Promise(resolve => {
                const req = db.transaction('captures').objectStore('captures').get(id);
                req.onsuccess = () => resolve(req.result);
            });
            db.close();
            return capture.files[0].type;
        }"""), "image/jpeg")
        dialog.locator("#cms-qn-discard-share").click()

    def test_android_share_is_reopened_when_redirect_loses_share_id(self):
        _, page, _ = self._share_page()
        self._wait_for_share_worker(page)
        share_id = page.evaluate("""async () => {
            const form = new FormData();
            form.set('share_title', 'Shared before sign-in');
            form.set('share_text', 'Captured while the editor was away');
            const response = await fetch('/share-target', {method: 'POST', body: form});
            return (await response.json()).share_id;
        }""")
        self.assertTrue(share_id)
        # An auth proxy (or an offline launch) can drop the redirect's query.
        page.goto(self.url)
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-heading")).to_have_value("Shared before sign-in")
        self.assertIn("share_id=" + share_id, page.url)
        dialog.locator("#cms-qn-discard-share").click()
        expect(dialog).not_to_be_visible()
        page.goto(self.url)
        page.wait_for_timeout(1000)
        expect(dialog).not_to_be_visible()

    def test_android_share_closed_without_saving_is_not_reopened_on_plain_start(self):
        _, page, _ = self._share_page()
        self._wait_for_share_worker(page)
        self._submit_share_form(page, {"share_title": "Read later", "share_text": "Maybe"})
        share_url = page.url
        self.assertIn("share_id=", share_url)
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=10000)
        dialog.locator(".cms-flow-cancel").click()
        expect(dialog).not_to_be_visible()
        page.wait_for_timeout(300)
        page.goto(self.url)
        page.wait_for_timeout(1000)
        expect(dialog).not_to_be_visible()
        # The share is kept: its own link still opens it until it expires.
        page.goto(share_url)
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-heading")).to_have_value("Read later")
        dialog.locator("#cms-qn-discard-share").click()

    def test_android_share_offline_redirect_keeps_share_on_device(self):
        context, page, _ = self._share_page()
        self._wait_for_share_worker(page)
        share_id = page.evaluate("""async () => {
            const form = new FormData();
            form.set('share_text', 'Offline thought');
            const response = await fetch('/share-target', {method: 'POST', body: form});
            return (await response.json()).share_id;
        }""")
        context.set_offline(True)
        page.goto(self.url + "?share_id=" + share_id)
        expect(page.locator("h1")).to_have_text("Share saved on this device")
        context.set_offline(False)
        page.goto(self.url + "?share_id=" + share_id)
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-body")).to_have_value("Offline thought")
        dialog.locator("#cms-qn-discard-share").click()

    def test_share_target_server_fallback_without_service_worker(self):
        _, page, errors = self._share_page(service_workers="block")
        tiny_png = base64.b64decode(
            "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLhqQAAAABJRU5ErkJggg=="
        )
        # Large non-ASCII text: a percent-encoded redirect would be ~40 KiB.
        long_text = "日本語のメモ " * 1500
        self._submit_share_form(page, {
            "share_title": "No worker yet",
            "share_text": long_text,
            "share_url": "https://example.com/fallback",
        }, "images", {"name": "nav.png", "mimeType": "image/png", "buffer": tiny_png})
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-heading")).to_have_value("No worker yet")
        expect(dialog.locator("#cms-qn-url")).to_have_value("https://example.com/fallback")
        body = dialog.locator("#cms-qn-body").input_value()
        self.assertTrue(body and long_text.startswith(body), body[:40])
        self.assertLessEqual(len(body.encode("utf-8")), 8192)
        expect(dialog.locator("#cms-qn-photo-list img")).to_have_count(0)
        expect(page.locator(".cms-toast-message")).to_contain_text("Open the editor once")
        # Only an opaque share ID is in the URL, never the shared text.
        self.assertRegex(page.url, r"^[^?]*/edit/[^?]+\?share_id=[0-9a-f-]+$")
        self.assertFalse(list(self.site.rglob("no-worker-yet*")))
        dialog.locator("#cms-qn-discard-share").click()
        self.assertEqual(errors, [])

    def test_pwa_android_single_photo_is_visible_in_post_body(self):
        context = self.phone_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        page.evaluate("""async () => {
            await navigator.serviceWorker.ready;
            if (!navigator.serviceWorker.controller) {
                await new Promise((resolve, reject) => {
                    const timeout = setTimeout(() => reject(new Error('No controller')), 10000);
                    navigator.serviceWorker.addEventListener('controllerchange', () => {
                        clearTimeout(timeout); resolve();
                    }, {once: true});
                });
            }
        }""")
        shared_url = page.evaluate("""async () => {
            const base64 = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScLhqQAAAABJRU5ErkJggg==';
            const bytes = Uint8Array.from(atob(base64), c => c.charCodeAt(0));
            const form = new FormData();
            form.set('share_title', 'Single shared photo');
            form.append('images', new File([bytes], 'picture.png', {type: 'image/png'}));
            const response = await fetch('/share-target', {method: 'POST', body: form});
            const capture = await response.json();
            if (!response.ok || !capture.share_id) throw Error('Share target failed: ' + JSON.stringify(capture));
            return location.origin + '/?share_id=' + encodeURIComponent(capture.share_id);
        }""")
        page.goto(shared_url)
        dialog = page.locator("#cms-quick-note-dialog")
        expect(dialog).to_be_visible(timeout=10000)
        expect(dialog.locator("#cms-qn-photo-list img")).to_have_count(1)
        dialog.locator("#cms-qn-submit").click()
        expect(dialog).not_to_be_visible(timeout=15000)
        expect(page.locator("#active-file")).to_contain_text("single-shared-photo-", timeout=15000)
        source = (self.site / page.locator("#active-file").inner_text()).read_text(encoding="utf-8")
        self.assertIn('image: "/images/', source)
        self.assertIn("![Shared photo 1](/images/", source)
        self.assertEqual(errors, [])

    def test_00_review_unchanged_file_is_immediate_and_clear(self):
        context = self.browser.new_context()
        self.addCleanup(context.close)
        page = context.new_page()
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(self.url)
        self.open_site_file(page, "posts/long-gutter.md", errors)
        expect(page.locator("#markata-gutter-status")).to_contain_text("No Git changes")
        self.open_review(page)
        review = page.locator("#publish-review")
        expect(review.locator("#publish-no-changes")).to_be_visible()
        expect(review.locator("#publish-no-changes")).to_contain_text("All caught up")
        expect(review.locator("#publish-discard")).not_to_be_visible()
        expect(review.locator("#publish-confirm")).to_be_disabled()
        expect(review.locator(".publish-mode-tabs")).not_to_be_visible()
        review.locator("#publish-back").click()


if __name__ == "__main__":
    unittest.main()
