"""Exercise the pinned, sandboxed diagrams.net editor, not a mock bridge."""
import argparse
import base64
from contextlib import ExitStack
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import threading
from urllib.parse import urlsplit
from xml.etree import ElementTree

from playwright.sync_api import expect, sync_playwright

ROOT = Path(__file__).resolve().parents[2]
FIXTURE = ROOT / "tools/drawio-renderer-spike/flow.drawio"


def markdown(xml):
    return "# Diagram round trip\n\n```drawio\n" + xml.strip() + "\n```\n\nAfter diagram.\n"


def get_source(page):
    return page.evaluate("document.querySelector('.CodeMirror').CodeMirror.getValue()")


def set_source(page, source):
    page.evaluate("""source => {
      const editor = document.querySelector('.CodeMirror').CodeMirror;
      editor.setValue(source);
      editor.setCursor({line:2,ch:0});
    }""", source)


def native_svg(binary, source):
    result = json.loads(subprocess.check_output(
        [binary, "render", "--json"], input=source.encode(),
        env={**os.environ, "PATH": "/nonexistent"}, timeout=30))
    assert result["features"]["drawio"]
    match = re.search(r'data:image/svg\+xml;base64,([A-Za-z0-9+/=]+)', result["html"])
    assert match, result["html"]
    return base64.b64decode(match.group(1))


def check(page, binary, url):
    origin = urlsplit(url).netloc
    external = []
    unexpected = []
    diagnostics = []

    def route(request_route):
        request = request_route.request
        target = urlsplit(request.url)
        if target.scheme in ("http", "https") and target.netloc != origin:
            external.append(request.url)
            print("Blocked external request:", request.url, flush=True)
            request_route.abort()
            return
        try:
            frame_url = request.frame.url
        except Exception:
            frame_url = ""
        if "/editor/drawio-local/" in frame_url and not target.path.startswith("/editor/drawio-local/"):
            unexpected.append(request.url)
            print("Blocked non-editor request:", request.url, flush=True)
            request_route.abort()
            return
        request_route.continue_()

    page.context.route("**/*", route)
    def console(message):
        if message.type == "error":
            diagnostics.append(message.text)
            print("Browser console:", message.text, flush=True)

    page.on("console", console)
    page.on("pageerror", lambda error: print("Browser exception:", error, flush=True))
    page.goto(url)
    expect(page.locator("#drawio-open")).to_be_visible(timeout=30000)
    source = markdown(FIXTURE.read_text())
    set_source(page, source)
    preview = page.frame_locator("#preview").locator(".markata-visualization img")
    expect(preview).to_be_visible(timeout=60000)
    original_svg = base64.b64decode(preview.get_attribute("src").split(",", 1)[1])
    assert original_svg == native_svg(binary, source)
    controls = page.locator(".drawio-fence-controls")
    expect(controls.get_by_role("button", name="Show XML")).to_be_visible()
    controls.get_by_role("button", name="Show XML").click()
    expect(controls.get_by_role("button", name="Hide XML")).to_be_visible()
    assert get_source(page) == source
    controls.get_by_role("button", name="Hide XML").click()

    # Open from the actual command palette, then cancel. The real iframe must
    # initialize and accept the source before this check can pass.
    page.locator("#commands").click()
    page.get_by_role("combobox", name="Find a command or action").fill("Edit Draw.io diagram")
    page.keyboard.press("Enter")
    expect(page.locator("#drawio-dialog")).to_be_visible()
    expect(page.locator("#drawio-status")).to_contain_text("Use Save", timeout=30000)
    expect(page.locator("#drawio-frame-host iframe")).to_have_attribute("sandbox", "allow-scripts")
    frame = page.frame_locator("#drawio-frame-host iframe")
    expect(frame.locator(".geDiagramContainer")).to_be_visible(timeout=30000)
    page.locator("#drawio-cancel").click()
    expect(page.locator("#drawio-dialog")).not_to_be_visible()
    assert get_source(page) == source

    # Real editor save: no synthetic window message, no fake XML reply.
    controls.get_by_role("button", name="Edit diagram").click()
    expect(page.locator("#drawio-status")).to_contain_text("Use Save", timeout=30000)
    frame = page.frame_locator("#drawio-frame-host iframe")
    expect(frame.locator(".geDiagramContainer")).to_be_visible(timeout=30000)
    save = frame.get_by_text(re.compile(r"^Save(?: and Exit)?$"), exact=True).first
    expect(save).to_be_visible(timeout=30000)
    save.click()
    expect(page.locator("#drawio-dialog")).not_to_be_visible(timeout=30000)
    saved = get_source(page)
    match = re.search(r"```drawio\n([\s\S]*?)\n```", saved)
    assert match, saved
    assert ElementTree.fromstring(match[1]).tag in {"mxfile", "mxGraphModel"}
    assert saved.startswith("# Diagram round trip\n\n") and saved.endswith("\n\nAfter diagram.\n")
    expected_svg = native_svg(binary, saved)
    assert b"Start" in expected_svg and b"Finish" in expected_svg
    expect(preview).to_have_attribute("src", "data:image/svg+xml;base64," + base64.b64encode(expected_svg).decode(), timeout=60000)

    # Insert must be available independently of edit; cancel leaves the
    # source unchanged. The new diagram canvas must be initialized too.
    page.locator("#commands").click()
    page.get_by_role("combobox", name="Find a command or action").fill("Insert Draw.io diagram")
    page.keyboard.press("Enter")
    expect(page.locator("#drawio-status")).to_contain_text("Use Save", timeout=30000)
    expect(page.frame_locator("#drawio-frame-host iframe").locator(".geDiagramContainer")).to_be_visible(timeout=30000)
    page.locator("#drawio-cancel").click()
    expect(page.locator("#drawio-dialog")).not_to_be_visible()
    assert get_source(page) == saved

    page.evaluate("document.querySelector('.CodeMirror').CodeMirror.setOption('readOnly', true)")
    expect(page.locator("#drawio-open")).to_be_disabled()
    expect(controls.get_by_role("button", name="Edit diagram")).to_be_disabled()
    assert not external, external
    assert not unexpected, unexpected
    print("Editor round trip, native preview equality, cancellation and read-only passed")
    print("Browser diagnostics:", diagnostics)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--go-binary", required=True)
    args = parser.parse_args()
    with ExitStack() as stack:
        site = Path(stack.enter_context(tempfile.TemporaryDirectory())) / "site"
        shutil.copytree(ROOT / "examples/editor-site", site)
        process = subprocess.Popen(
            [args.go_binary, "editor", "--listen", "127.0.0.1:0", "--workspace", str(site)],
            stderr=subprocess.PIPE, text=True)
        stack.callback(process.wait, timeout=15)
        stack.callback(process.terminate)
        timer = threading.Timer(45, process.terminate)
        timer.start()
        try:
            for line in process.stderr:
                match = re.search(r"http://127\.0\.0\.1:\d+/", line)
                if match:
                    break
            else:
                raise RuntimeError("Experimental editor failed to start")
        finally:
            timer.cancel()
        driver = stack.enter_context(sync_playwright())
        browser = driver.chromium.launch()
        stack.callback(browser.close)
        context = browser.new_context(service_workers="block")
        stack.callback(context.close)
        context.tracing.start(screenshots=True, snapshots=True, sources=True)
        page = context.new_page()
        try:
            check(page, args.go_binary, match[0])
        finally:
            folder = Path(os.environ.get("MARKATA_DRAWIO_ARTIFACTS", "/tmp/drawio-browser-evidence"))
            folder.mkdir(parents=True, exist_ok=True)
            try:
                page.screenshot(path=str(folder / "editor.png"))
            finally:
                context.tracing.stop(path=str(folder / "trace.zip"))


if __name__ == "__main__":
    main()
