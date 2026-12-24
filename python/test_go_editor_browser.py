"""Run against a Go workbench with MARKATA_GO_WORKBENCH_URL set."""
import os
import json
import hashlib
import re
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

from playwright.sync_api import expect, sync_playwright


@unittest.skipUnless(os.environ.get("MARKATA_GO_WORKBENCH_URL"), "Set MARKATA_GO_WORKBENCH_URL to a running Go workbench")
class GoEditorBrowserTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.driver = sync_playwright().start()
        cls.addClassCleanup(cls.driver.stop)
        options = {"headless": True}
        if executable := os.environ.get("MARKATA_TEST_CHROMIUM"):
            options["executable_path"] = executable
        cls.browser = cls.driver.chromium.launch(**options)
        cls.addClassCleanup(cls.browser.close)

    def setUp(self):
        self.context = self.browser.new_context()
        self.addCleanup(self.context.close)
        self.page = self.context.new_page()
        self.errors, self.stylesheets, self.renders = [], [], []
        self.page.on("pageerror", lambda error: self.errors.append(str(error)))
        self.page.on("request", lambda req: self.stylesheets.append(req.url)
                     if req.resource_type == "stylesheet" else None)
        self.page.on("response", lambda response: self.renders.append(response.json())
                     if response.url.endswith("/render") and response.ok else None)
        self.page.goto(os.environ["MARKATA_GO_WORKBENCH_URL"])
        self.preview = self.page.frame_locator("#preview")
        expect(self.preview.locator("h1")).to_be_visible()
        self.frame = self.page.locator("#preview").element_handle().content_frame()
        self.frame.evaluate("window.__persistentPreview = 'retained'")

    def tearDown(self):
        self.assertEqual(self.errors, [])

    def edit(self, markdown):
        self.page.evaluate("s => document.querySelector('.CodeMirror').CodeMirror.setValue(s)", markdown)

    def defer_dropper_upload(self):
        self.page.evaluate("""() => {
          const originalFetch = window.fetch.bind(window);
          window.__resolveDropperUpload = null;
          window.fetch = (url, options) => {
            if (String(url) !== '/workspace/dropper-upload') return originalFetch(url, options);
            return new Promise(resolve => {
              window.__resolveDropperUpload = (status, payload) => resolve(new Response(JSON.stringify(payload), {
                status, headers: {'Content-Type': 'application/json'}
              }));
            });
          };
        }""")

    def paste_test_image(self):
        return self.page.evaluate("""() => {
          const cm = document.querySelector('.CodeMirror').CodeMirror;
          cm.setValue('before selected after');
          cm.setSelection({line: 0, ch: 7}, {line: 0, ch: 15});
          const clipboard = new DataTransfer();
          clipboard.items.add(new File([new Uint8Array([137, 80, 78, 71])], 'pasted-photo.png', {type: 'image/png'}));
          const event = new ClipboardEvent('paste', {bubbles: true, cancelable: true, clipboardData: clipboard});
          cm.getWrapperElement().dispatchEvent(event);
          return {prevented: event.defaultPrevented, source: cm.getValue()};
        }""")

    def test_pasted_image_shows_placeholder_then_inserts_markdown(self):
        self.defer_dropper_upload()
        pasted = self.paste_test_image()
        self.assertTrue(pasted['prevented'])
        self.assertIn('data-markata-upload-id=', pasted['source'])
        self.assertIn('aria-busy="true"', pasted['source'])
        self.assertIn('⏳ Uploading image…', pasted['source'])
        self.assertNotIn('https://dropper.example.com/file/pasted.png', pasted['source'])

        self.page.evaluate("""() => window.__resolveDropperUpload(201, {
          provider: 'dropper', url: 'https://dropper.example.com/file/pasted.png'
        })""")
        self.page.wait_for_function("""() => document.querySelector('.CodeMirror').CodeMirror.getValue()
          === 'before ![pasted-photo](<https://dropper.example.com/file/pasted.png>) after'""")
        self.assertEqual(self.page.locator('#image-upload-status').text_content(), 'pasted-photo.png uploaded to Dropper.')

    def test_failed_pasted_image_restores_selected_text(self):
        self.defer_dropper_upload()
        pasted = self.paste_test_image()
        self.assertIn('Uploading image…', pasted['source'])
        self.page.evaluate("""() => window.__resolveDropperUpload(502, {error: 'Dropper is unavailable'})""")
        self.page.wait_for_function("""() => document.querySelector('.CodeMirror').CodeMirror.getValue()
          === 'before selected after'""")
        self.assertIn('Could not upload pasted-photo.png to Dropper: Dropper is unavailable.', self.page.locator('#image-upload-status').text_content())
        self.assertEqual(self.page.locator('#image-upload-status').get_attribute('data-state'), 'error')

    def test_vim_paste_uses_browser_clipboard_image_before_register_paste(self):
        self.defer_dropper_upload()
        self.page.evaluate("""() => {
          const cm = document.querySelector('.CodeMirror').CodeMirror;
          const keymap = document.querySelector('#keymap');
          keymap.value = 'vim';
          keymap.dispatchEvent(new Event('change'));
          cm.setValue('before after');
          cm.setCursor({line: 0, ch: 6});
          window.CodeMirror.Vim.exitInsertMode(cm);
          Object.defineProperty(navigator.clipboard, 'read', {configurable: true, value: async () => [{
            types: ['image/png'],
            getType: async type => new Blob([new Uint8Array([137, 80, 78, 71])], {type})
          }]});
          cm.getInputField().dispatchEvent(new KeyboardEvent('keydown', {
            bubbles: true, cancelable: true, key: 'p'
          }));
        }""")
        self.page.wait_for_function("""() => window.__resolveDropperUpload
          && document.querySelector('.CodeMirror').CodeMirror.getValue().includes('⏳ Uploading image…')""")
        source = self.page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")
        self.assertTrue(source.startswith('before<span class="markata-image-upload"'))
        self.assertIn('aria-busy="true"', source)
        self.assertTrue(source.endswith('</span> after'))
        self.page.evaluate("""() => window.__resolveDropperUpload(201, {
          provider: 'dropper', url: 'https://dropper.example.com/file/pasted-image.png'
        })""")
        self.page.wait_for_function("""() => document.querySelector('.CodeMirror').CodeMirror.getValue()
          === 'before![pasted-image](<https://dropper.example.com/file/pasted-image.png>) after'""")

    def test_vim_paste_without_clipboard_image_uses_vim_register(self):
        self.page.evaluate("""() => {
          const cm = document.querySelector('.CodeMirror').CodeMirror;
          const keymap = document.querySelector('#keymap');
          keymap.value = 'vim';
          keymap.dispatchEvent(new Event('change'));
          cm.setValue('before after');
          cm.setCursor({line: 0, ch: 6});
          window.CodeMirror.Vim.exitInsertMode(cm);
          window.CodeMirror.Vim.getRegisterController().getRegister('"').setText('from register', false);
          Object.defineProperty(navigator.clipboard, 'read', {configurable: true, value: async () => [{types: ['text/plain']}]});
          cm.getInputField().dispatchEvent(new KeyboardEvent('keydown', {
            bubbles: true, cancelable: true, key: 'p'
          }));
        }""")
        self.page.wait_for_function("""() => document.querySelector('.CodeMirror').CodeMirror.getValue()
          === 'beforefrom register after'""")

    def test_template_metadata_preview_updates_without_body(self):
        self.edit("---\ntemplate: shot\nimage: /images/first.webp\n---\n")
        image = self.preview.locator(".workbench-frontmatter-image img")
        expect(image).to_have_attribute("src", "/workspace/image?path=images%2Ffirst.webp")
        # The preview can update before Playwright delivers the response
        # event; pump events until the metadata-only render is recorded.
        for _ in range(100):
            if self.renders and self.renders[-1]["source_lines"] == []:
                break
            self.page.wait_for_timeout(50)
        self.assertEqual(self.renders[-1]["source_lines"], [])
        self.edit("---\ntemplate: photo.html\nimage: /images/second.webp\n---\n\nCaption.")
        expect(image).to_have_attribute("src", "/workspace/image?path=images%2Fsecond.webp")
        expect(self.preview.get_by_text("Caption.", exact=True)).to_be_visible()
        self.edit("---\ntemplate: link\nurl: https://example.com/article\n---\n")
        link = self.preview.locator('a[href="https://example.com/article"]')
        expect(link).to_have_count(1)
        expect(image).to_have_count(0)
        self.edit("---\ntemplate: link\nurl: https://example.com/updated\n---\n\nMy note.")
        expect(self.preview.locator('a[href="https://example.com/updated"]')).to_have_count(1)
        expect(link).to_have_count(0)
        expect(self.preview.get_by_text("My note.", exact=True)).to_be_visible()

    def test_fragments_retain_frame_and_styles(self):
        self.edit("# Plain")
        expect(self.preview.locator("h1")).to_have_text("Plain")
        baseline = list(self.stylesheets)
        for i in range(3):
            self.edit(f"# Edit {i}")
            expect(self.preview.locator("h1")).to_have_text(f"Edit {i}")
            self.assertEqual(self.frame.evaluate("window.__persistentPreview"), "retained")
            self.assertIsNone(self.renders[-1]["document"])
            self.assertEqual(self.renders[-1]["document_bytes"], 0)
            self.assertNotIn("palette.css", self.renders[-1]["feature_head_html"])
        self.assertEqual(self.stylesheets, baseline)
        self.assertIsNotNone(self.renders[0]["document"])
        self.assertEqual(self.frame.evaluate("""() => {
          const links=[...document.querySelectorAll('link[rel=stylesheet]')].map(n=>n.href);
          return links.length===new Set(links).size;
        }"""), True)

    def test_new_edits_do_not_wait_for_initial_image_load(self):
        requested = threading.Event()
        release = threading.Event()

        class SlowImage(BaseHTTPRequestHandler):
            def do_GET(self):
                requested.set()
                release.wait(10)
                self.send_response(200)
                self.send_header("Content-Type", "image/svg+xml")
                self.end_headers()
                self.wfile.write(b'<svg xmlns="http://www.w3.org/2000/svg"/>')

            def log_message(self, *_args):
                pass

        server = ThreadingHTTPServer(("127.0.0.1", 0), SlowImage)
        worker = threading.Thread(target=server.serve_forever, daemon=True)
        worker.start()
        try:
            context = self.browser.new_context()
            self.addCleanup(context.close)
            page = context.new_page()

            def slow_initial_document(route):
                response = route.fetch()
                data = response.json()
                if data.get("document"):
                    image = f'<img src="http://127.0.0.1:{server.server_port}/slow.svg">'
                    data["document"] = data["document"].replace("</body>", image + "</body>")
                route.fulfill(response=response, body=json.dumps(data))

            page.route("**/render", slow_initial_document)
            page.goto(os.environ["MARKATA_GO_WORKBENCH_URL"])
            for _ in range(50):
                if requested.is_set():
                    break
                page.wait_for_timeout(100)
            self.assertTrue(requested.is_set(), "initial preview did not request the slow image")
            page.evaluate("document.querySelector('.CodeMirror').CodeMirror.setValue('# Fresh before image')")
            expect(page.frame_locator("#preview").locator("h1")).to_have_text(
                "Fresh before image", timeout=3000)
            self.assertFalse(release.is_set())
        finally:
            release.set()
            server.shutdown()
            worker.join(timeout=2)

    def test_conditional_styles_are_added_reused_and_removed(self):
        self.edit("# Code\n\n```go\nfmt.Println(1)\n```")
        expect(self.preview.locator("h1")).to_have_text("Code")
        expect(self.preview.locator('head [data-markata-render-head]')).to_have_count(2)
        baseline = list(self.stylesheets)
        self.frame.evaluate("window.__codeStyle = document.querySelector('link[href$=\"/css/code.css\"]')")
        self.edit("# Code again\n\n```go\nfmt.Println(2)\n```")
        expect(self.preview.locator("h1")).to_have_text("Code again")
        self.assertEqual(self.stylesheets, baseline)
        self.assertTrue(self.frame.evaluate("window.__codeStyle === document.querySelector('link[href$=\"/css/code.css\"]')"))
        self.edit("# Plain again")
        expect(self.preview.locator("h1")).to_have_text("Plain again")
        expect(self.preview.locator('head [data-markata-render-head]')).to_have_count(0)

    def test_tables_remain_sortable_without_reloading_scripts(self):
        for label in ["First", "Second", "Third"]:
            self.edit(f"# {label}\n\n| Name | Value |\n|---|---|\n| B | 2 |\n| A | 1 |")
            expect(self.preview.locator("h1")).to_have_text(label)
            expect(self.preview.locator(".table-sort-button")).to_have_count(2)
            self.preview.get_by_role("button", name="Sort by Name").click()
            expect(self.preview.locator("tbody tr").first).to_contain_text("A")
            expect(self.preview.locator('script[src$="/js/sortable-tables.js"]')).to_have_count(1)

    def test_opt_in_searchable_table_and_sorting(self):
        for title in ["First inventory", "Second inventory"]:
            self.edit(f"""# {title}

::: md-table

| Service | Count | Status |
| --- | ---: | --- |
| Worker | 10 | Failing |
| API | 2 | Passing |
| Database | 1 | Passing |

:::

| Plain |
| --- |
| No search |
""")
            expect(self.preview.locator("h1")).to_have_text(title)
            wrapper = self.preview.locator(".md-table")
            expect(wrapper.locator('input[type="search"]')).to_have_count(1)
            wrapper.get_by_label("Column").select_option("2")
            wrapper.get_by_label("Search rows").fill("PASSING")
            expect(wrapper.locator("tbody tr:visible")).to_have_count(2)
            expect(wrapper.get_by_role("status")).to_have_text("2 of 3 rows")
            wrapper.get_by_role("button", name="Sort by Count").click()
            expect(wrapper.locator("tbody tr:visible").first).to_contain_text("Database")
            wrapper.get_by_label("Search rows").fill("missing")
            expect(wrapper.get_by_role("status")).to_have_text("0 of 3 rows")
            wrapper.get_by_role("button", name="Clear search").click()
            expect(wrapper.locator("tbody tr:visible")).to_have_count(3)
            expect(self.preview.locator('input[type="search"]')).to_have_count(1)

    def test_charts_and_mermaid_update_without_reloading(self):
        for label in ["First", "Second"]:
            self.edit(f'''# {label}

```chartjs
{{"type":"bar","data":{{"labels":["{label}"],"datasets":[{{"data":[1]}}]}}}}
```
''')
            self.frame.wait_for_function("""label => {
              const canvas=document.querySelector('canvas');
              return canvas && window.Chart?.getChart(canvas)?.data.labels[0]===label;
            }""", arg=label)
            self.assertEqual(self.frame.evaluate("Object.keys(window.Chart.instances).length"), 1)
            self.assertTrue(self.frame.evaluate("""() => {
              const sources=[...document.scripts].filter(n=>n.src).map(n=>n.src);
              return sources.length===new Set(sources).size;
            }"""))
        self.edit("# Plain")
        expect(self.preview.locator("h1")).to_have_text("Plain")
        self.assertEqual(self.frame.evaluate("Object.keys(window.Chart.instances).length"), 0)
        for label in ["First", "Second"]:
            self.edit(f"# {label}\n\n```mermaid\ngraph LR\n{label}-->End\n```")
            expect(self.preview.locator("h1")).to_have_text(label)
            expect(self.preview.locator(".mermaid svg")).to_be_visible()
            expect(self.preview.locator(".mermaid svg")).to_contain_text(label)
        self.assertEqual(self.frame.evaluate("window.__persistentPreview"), "retained")

    def test_unrelated_edit_preserves_rendered_mermaid(self):
        diagram = "```mermaid\ngraph LR\nStart-->End\n```"
        self.edit(f"# Mermaid\n\n{diagram}\n\nBefore")
        expect(self.preview.locator("pre.mermaid svg")).to_be_visible()
        self.frame.evaluate("window.__mermaidSvg = document.querySelector('pre.mermaid svg')")

        self.edit(f"# Mermaid\n\n{diagram}\n\nAfter")
        expect(self.preview.locator(".post-content p").last).to_have_text("After")
        self.assertTrue(self.frame.evaluate(
            "window.__mermaidSvg === document.querySelector('pre.mermaid svg')"))

        self.edit("# Mermaid\n\n```mermaid\ngraph LR\nChanged-->End\n```\n\nAfter")
        expect(self.preview.locator("pre.mermaid svg")).to_contain_text("Changed")
        self.assertFalse(self.frame.evaluate(
            "window.__mermaidSvg === document.querySelector('pre.mermaid svg')"))

    def test_offscreen_mermaid_renders_when_scrolled_into_view(self):
        paragraphs = "\n\n".join(f"Paragraph {number}. " + "Read this text. " * 20
                                  for number in range(30))
        self.edit("# Long page\n\n" + paragraphs +
                  "\n\n```mermaid\ngraph LR\nLazy-->Visible\n```")
        expect(self.preview.locator("pre.mermaid")).to_have_count(1)
        self.page.wait_for_timeout(500)
        expect(self.preview.locator("pre.mermaid svg")).to_have_count(0)

        self.frame.evaluate("window.scrollTo(0, document.body.scrollHeight)")
        expect(self.preview.locator("pre.mermaid svg")).to_contain_text("Lazy")


    def test_publish_rich_diff_marks_prose_and_safely_escapes_text(self):
        result = self.page.evaluate("""() => window.MarkataRichPublishDiff.richHTML(
          '<h1>A title</h1><p>A small page.</p>',
          '<h1>A title</h1><p>A more useful page.</p>'
        )""")
        self.assertIn('mk-rich-insert', result)
        self.assertIn('mk-rich-delete', result)
        self.assertIn('<h1>A title</h1>', result)
        risky = self.page.evaluate("""() => window.MarkataRichPublishDiff.richHTML(
          '<p>Keep the old text</p>',
          '<p>&lt;script&gt;not executable&lt;/script&gt;</p>'
        )""")
        self.assertNotIn('<script>', risky)
        self.assertIn('&lt;script&gt;', risky)

    def test_continuous_typing_still_updates_preview(self):
        self.page.evaluate("""() => {
          window.__typingProbe={done:false,updates:0};
          window.addEventListener('message', event => {
            if(event.data?.type==='preview-updated' && !window.__typingProbe.done)
              window.__typingProbe.updates++;
          });
          const editor=document.querySelector('.CodeMirror').CodeMirror;
          let count=0;
          const interval=setInterval(() => {
            editor.replaceRange(`\\nLive typing ${count}`, {line:editor.lastLine(),ch:editor.getLine(editor.lastLine()).length}, null, '+input');
            count++;
            if(count===40) {clearInterval(interval);window.__typingProbe.done=true;}
          },40);
        }""")
        self.page.wait_for_function('window.__typingProbe.done', timeout=10000)
        self.assertGreater(self.page.evaluate('window.__typingProbe.updates'), 0)
        expect(self.preview.locator('.post-content')).to_contain_text('Live typing 39', timeout=10000)

    def test_stale_autosave_pauses_and_keeps_conflict_draft(self):
        paths = self.page.evaluate("""() => window.MarkataSiteTree.files()
          .map(file => file.path).filter(path => /\\.(md|markdown|mdown|mkd)$/i.test(path))""")
        if not paths:
            self.skipTest("the attached workbench has no Markdown files")
        path = paths[0]
        self.page.evaluate("path => window.MarkataSiteTree.openFile(path)", path)
        self.page.wait_for_function("path => window.MarkataSiteTree.activeFile() === path", arg=path)

        writes = []

        def conflict_on_put(route):
            if route.request.method == "PUT":
                writes.append(route.request.post_data)
                route.fulfill(status=409, content_type="application/json", body=json.dumps({
                    "error": "file changed on disk; browser recovery copy kept; compare copies to resolve conflict"
                }))
            else:
                route.continue_()

        self.page.route(re.compile(r".*/workspace/file\?.*"), conflict_on_put)
        self.page.evaluate("""() => {
          const editor=document.querySelector('.CodeMirror').CodeMirror;
          const line=editor.lastLine();
          editor.replaceRange('\\n<!-- first local edit -->',
            {line,ch:editor.getLine(line).length},null,'+input');
        }""")
        expect(self.page.locator("#saved")).to_contain_text("Site save failed", timeout=5000)
        expect(self.page.get_by_role("button", name="Compare copies…")).to_be_visible()

        self.page.evaluate("""() => {
          const editor=document.querySelector('.CodeMirror').CodeMirror;
          const line=editor.lastLine();
          editor.replaceRange('\\n<!-- second local edit -->',
            {line,ch:editor.getLine(line).length},null,'+input');
        }""")
        self.page.wait_for_timeout(700)
        self.assertEqual(len(writes), 1, "autosave retried after the version conflict")
        self.assertIn("second local edit", self.page.evaluate(
            "() => document.querySelector('.CodeMirror').CodeMirror.getValue()"))
        self.assertTrue(self.page.evaluate("""() => Object.keys(localStorage).some(key =>
          localStorage.getItem(key)?.includes('second local edit'))"""),
            "the browser recovery copy did not retain the latest edit")

        self.page.get_by_role("button", name="Compare copies…").click()
        dialog = self.page.locator("#workspace-conflict-dialog")
        expect(dialog).to_be_visible()
        expect(dialog.locator("#workspace-conflict-browser")).to_contain_text("second local edit")
        dialog.locator("#workspace-conflict-done").click()

    def test_excalidraw_loads_local_fonts_and_uses_its_worker_chunk(self):
        paths = self.page.evaluate("""() => window.MarkataSiteTree.files()
          .map(file => file.path).filter(path => /\\.(md|markdown|mdown|mkd)$/i.test(path))""")
        if not paths:
            self.skipTest("the attached workbench has no Markdown files")
        path = paths[0]
        self.page.evaluate("path => window.MarkataSiteTree.openFile(path)", path)
        self.page.wait_for_function("path => window.MarkataSiteTree.activeFile() === path", arg=path)

        writes = []

        def acknowledge_browser_save(route):
            if route.request.method == "PUT":
                source = route.request.post_data or ""
                writes.append(source)
                route.fulfill(status=200, content_type="application/json", body=json.dumps({
                    "version": hashlib.sha256(source.encode()).hexdigest()
                }))
            else:
                route.continue_()

        self.page.route(re.compile(r".*/workspace/file\?.*"), acknowledge_browser_save)
        fixture = Path(__file__).resolve().parents[1] / "pkg/plugins/testdata/excalidraw/renderer-corpus/text-fonts.excalidraw"
        scene = json.loads(fixture.read_text(encoding="utf-8"))
        scene["x_markata_future_field"] = {"preserve": "roundtrip"}
        scene["_markata"] = {"user_note": "keep me", "excalidraw_svg": {"stale": True}}
        self.assertTrue(scene["elements"], "fixture must contain a scene element")
        scene["elements"][0]["x_future_element_field"] = "preserve this too"
        source = "# Excalidraw fonts\n\n```excalidraw\n" + json.dumps(scene) + "\n```\n"
        font_responses, worker_warnings = [], []
        self.page.on("response", lambda response: font_responses.append((response.status, response.url))
                     if "/editor/excalidraw-fonts/fonts/" in response.url else None)
        self.page.on("console", lambda message: worker_warnings.append(message.text)
                     if "WorkerInTheMainChunkError" in message.text or "Failed to use workers for subsetting" in message.text else None)
        self.page.evaluate("""source => {
          const editor=document.querySelector('.CodeMirror').CodeMirror;
          editor.setValue(source);
          editor.setCursor({line:2,ch:0});
        }""", source)
        expect(self.page.locator("#drawing-open")).to_have_text("Edit drawing")
        self.page.locator("#drawing-open").click()
        expect(self.page.locator("#excalidraw-canvas")).to_be_visible(timeout=10000)
        self.page.locator("#excalidraw-apply").click()
        expect(self.page.locator("#excalidraw-dialog")).not_to_be_visible(timeout=20000)
        self.assertTrue(font_responses, "Excalidraw did not request its bundled font files")
        self.assertTrue(all(status == 200 for status, _ in font_responses), font_responses)
        self.assertFalse(worker_warnings, worker_warnings)
        expect(self.page.locator("#saved")).to_have_text("Saved to site", timeout=5000)
        self.assertEqual(len(writes), 1, "applying the drawing should autosave one updated source")
        serialized = writes[0].split("```excalidraw\n", 1)[1].split("\n```", 1)[0]
        saved_scene = json.loads(serialized)
        self.assertEqual(saved_scene["x_markata_future_field"], {"preserve": "roundtrip"})
        self.assertEqual(saved_scene["elements"][0]["x_future_element_field"], "preserve this too")
        self.assertEqual(saved_scene["_markata"]["user_note"], "keep me")
        self.assertNotEqual(saved_scene["_markata"].get("excalidraw_svg"), {"stale": True})

    def test_preview_discards_obsolete_inflight_frame_render(self):
        self.edit("# Latest edit")
        expect(self.preview.locator("h1")).to_have_text("Latest edit")
        self.page.evaluate("""() => {
          const preview=document.querySelector('#preview').contentWindow;
          // Simulate an older completed render arriving after the editor
          // announced a newer source revision.
          preview.postMessage({type:'preview-invalidate',version:900000},'*');
          preview.postMessage({
            type:'markdown-render',version:899999,
            html:'<h1>Obsolete rendering</h1>',
            source_lines:[0],source_anchors:[],source_offset:0,line_count:1,
            feature_head_html:'',body_end_html:'',attributes:{}
          },'*');
        }""")
        self.page.wait_for_timeout(150)
        expect(self.preview.locator("h1")).to_have_text("Latest edit")
        self.assertEqual(self.frame.evaluate("window.__persistentPreview"), "retained")

    def test_publish_rich_diff_one_edit_in_large_page(self):
        result = self.page.evaluate("""() => {
          const old=Array.from({length:600},(_,i)=>'<p>Paragraph '+i+'</p>');
          const next=[...old];
          next[300]='<p>Paragraph 300 with one small edit</p>';
          return window.MarkataRichPublishDiff.richHTML(old.join(''),next.join(''));
        }""")
        self.assertIn('mk-rich-insert', result)
        self.assertIn('one', result)
        self.assertIn('Paragraph 599', result)
        self.assertNotIn('too complex', result)

    def test_publish_rich_diff_keeps_complex_blocks_as_before_after(self):
        result = self.page.evaluate("""() => window.MarkataRichPublishDiff.richHTML(
          '<pre><code>old()</code></pre>',
          '<pre><code>new()</code></pre>'
        )""")
        self.assertIn('mk-rich-remove', result)
        self.assertIn('mk-rich-add', result)
        self.assertIn('old()', result)
        self.assertIn('new()', result)

    def test_publish_review_shortcut_opens_without_writing(self):
        # No Git checkout in this temporary fixture: provide a recoverable
        # state rather than fabricating a deployed version.
        self.page.keyboard.press('Control+Shift+Enter')
        expect(self.page.locator('#publish-review')).to_be_visible()
        expect(self.page.locator('#publish-confirm')).to_be_disabled()
        self.page.locator('#publish-close').click()
        expect(self.page.locator('#publish-review')).not_to_be_visible()


if __name__ == "__main__":
    unittest.main()
