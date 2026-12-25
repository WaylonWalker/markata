"""Tests for FastAPI-owned persistent rendering without requiring a Go build."""
import asyncio
import json
import os
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "python"))

from markata.pool import RendererPool
from markata.rendering import RenderError

# A minimal stdio peer verifies framing, process reuse and lifecycle.
FAKE_RENDERER = r'''
import json
import os
import sys
import time

for line in sys.stdin:
    request = json.loads(line)
    operation = request["op"]
    if operation == "capabilities":
        response = {"id": request["id"], "ok": True,
                    "capabilities": {"schema_version": 1}}
    elif operation == "assets":
        response = {"id": request["id"], "ok": True,
                    "result": {"schema_version": 1, "html": "",
                               "features": {name: True for name in request["features"]},
                               "assets": [], "external_urls": [],
                               "head_html": json.dumps(request["options"]),
                               "body_end_html": ",".join(request["features"])}}
        if "sparkles" in request["features"]:
            response = {"id": request["id"], "ok": False,
                        "error": {"code": "unknown_feature", "message": "valid features: chartjs"}}
    elif operation == "render":
        source = request["source"]
        if source == "CRASH":
            sys.exit(7)
        if source == "SLOW":
            time.sleep(0.25)
        if source == "ERROR":
            response = {"id": request["id"], "ok": False,
                        "error": {"code": "render_failed", "message": "bad source"}}
        else:
            if source == "OPTIONS":
                source = request["options"]["kubernetes_labs"]
            if source == "SAFETY":
                options = request["options"]
                source = json.dumps([options.get(key, "absent") for key in
                                     ("safe_attrs", "video_hosts", "safe_data_attrs", "safe_id_prefix")])
            if source == "CHART_TABLE":
                source = request["options"]["chart_table"]
            response = {"id": request["id"], "ok": True,
                        "result": {"schema_version": 1,
                                   "html": f"<p>{os.getpid()}:{source}</p>",
                                   "features": {"code": False},
                                   "assets": [], "external_urls": [],
                                   "head_html": "", "body_end_html": ""}}
    else:
        response = {"id": request["id"], "ok": True}
    print(json.dumps(response), flush=True)
'''


def pool(*, workers=1, max_pending=8):
    return RendererPool(workers=workers, max_pending=max_pending,
                        command=[sys.executable, "-u", "-c", FAKE_RENDERER])


class PoolTest(unittest.IsolatedAsyncioTestCase):
    async def test_kubernetes_labs_option(self):
        async with pool() as renderer:
            for mode in ("off", "static", "interactive"):
                result = await renderer.render("OPTIONS", kubernetes_labs=mode)
                self.assertIn(":" + mode + "</p>", result.html)
            for mode in ("", "bad", None, True):
                with self.assertRaisesRegex(ValueError, "kubernetes_labs"):
                    await renderer.render("OPTIONS", kubernetes_labs=mode)
            self.assertIn(":off</p>", (await renderer.render("OPTIONS")).html)

    async def test_safety_options(self):
        async with pool() as renderer:
            cases = [
                ({}, ["absent"] * 4),
                ({"safe_attrs": True}, [True, "absent", "absent", "absent"]),
                ({"video_hosts": []}, ["absent", [], "absent", "absent"]),
                ({"safe_attrs": True, "video_hosts": ("videos.example.com", "'self'")},
                 [True, ["videos.example.com", "'self'"], "absent", "absent"]),
                ({"safe_attrs": True, "safe_data_attrs": ["data-step-color"], "safe_id_prefix": "user-content-"},
                 [True, "absent", ["data-step-color"], "user-content-"]),
            ]
            for kwargs, expected in cases:
                result = await renderer.render("SAFETY", **kwargs)
                self.assertEqual(json.loads(result.html.split(":", 1)[1][:-4]), expected)
            with self.assertRaisesRegex(ValueError, "safe_attrs cannot be combined"):
                await renderer.render("SAFETY", safe_attrs=True, unsafe=True)
            with self.assertRaisesRegex(TypeError, "not a string"):
                await renderer.render("SAFETY", video_hosts="videos.example.com")

    async def test_chart_table_option(self):
        async with pool() as renderer:
            for mode in ("auto", "open", "closed"):
                result = await renderer.render("CHART_TABLE", chart_table=mode)
                self.assertIn(":" + mode + "</p>", result.html)
            self.assertIn(":auto</p>", (await renderer.render("CHART_TABLE")).html)
            for mode in ("", "collapsed", None):
                with self.assertRaisesRegex(ValueError, "chart_table"):
                    await renderer.render("CHART_TABLE", chart_table=mode)

    async def test_assets_operation(self):
        async with pool() as renderer:
            result = await renderer.assets(["chartjs", "mermaid"], inline=True,
                                           asset_base="/md", mermaid_mode="client")
            self.assertEqual(result.html, "")
            self.assertEqual(result.body_end_html, "chartjs,mermaid")
            self.assertEqual(json.loads(result.head_html), {
                "inline_assets": True, "asset_base": "/md",
                "mermaid_mode": "client", "kubernetes_labs": "off"})
            with self.assertRaisesRegex(RenderError, "unknown_feature.*valid features"):
                await renderer.assets(["sparkles"])
            with self.assertRaises(TypeError):
                await renderer.assets("chartjs")
            # The worker survives an asset error.
            self.assertEqual((await renderer.assets()).body_end_html, "")

    async def test_reuses_warm_process(self):
        async with pool() as renderer:
            first = await renderer.render("first")
            second = await renderer.render("second")
            self.assertEqual(first.html.split(":")[0], second.html.split(":")[0])
            self.assertIn("second", second.html)
        with self.assertRaisesRegex(RenderError, "lifespan"):
            await renderer.render("closed")

    async def test_parallel_render_uses_multiple_processes(self):
        async with pool(workers=2) as renderer:
            a, b = await asyncio.gather(renderer.render("SLOW"), renderer.render("SLOW"))
            self.assertNotEqual(a.html.split(":")[0], b.html.split(":")[0])

    async def test_protocol_error_does_not_kill_worker(self):
        async with pool() as renderer:
            original = await renderer.render("before")
            with self.assertRaisesRegex(RenderError, "render_failed"):
                await renderer.render("ERROR")
            after = await renderer.render("after")
            self.assertEqual(original.html.split(":")[0], after.html.split(":")[0])

    async def test_crash_restarts_worker(self):
        async with pool() as renderer:
            with self.assertRaises(RenderError):
                await renderer.render("CRASH")
            recovered = await renderer.render("after", timeout=3)
            self.assertIn("after", recovered.html)

    async def test_timeout_restarts_worker(self):
        async with pool() as renderer:
            with self.assertRaisesRegex(RenderError, "timed out"):
                await renderer.render("SLOW", timeout=0.01)
            recovered = await renderer.render("after", timeout=3)
            self.assertIn("after", recovered.html)

    async def test_cancel_restarts_worker(self):
        async with pool() as renderer:
            task = asyncio.create_task(renderer.render("SLOW"))
            await asyncio.sleep(0.03)
            task.cancel()
            with self.assertRaises(asyncio.CancelledError):
                await task
            recovered = await renderer.render("after", timeout=3)
            self.assertIn("after", recovered.html)

    async def test_backpressure(self):
        async with pool(max_pending=0) as renderer:
            active = asyncio.create_task(renderer.render("SLOW"))
            await asyncio.sleep(0.03)
            with self.assertRaisesRegex(RenderError, "queue is full"):
                await renderer.render("overflow")
            await active

    async def test_size_limit(self):
        async with pool() as renderer:
            with self.assertRaisesRegex(RenderError, "200000"):
                await renderer.render("x" * 200001)

    async def test_subprocesses_reaped_at_shutdown(self):
        renderer = pool(workers=2)
        async with renderer:
            processes = [worker.process for worker in renderer._children]
            self.assertEqual(len(processes), 2)
        self.assertTrue(all(proc.returncode is not None for proc in processes))

    def test_bad_configuration(self):
        for kw in [{"workers": 0}, {"workers": 65}, {"max_pending": -1},
                   {"command": []}]:
            with self.assertRaises(ValueError):
                RendererPool(**kw)


@unittest.skipUnless(os.environ.get("MARKATA_TEST_RENDERER"), "set MARKATA_TEST_RENDERER to a built markata-go binary")
class RealPoolContractTest(unittest.IsolatedAsyncioTestCase):
    async def test_assets_equal_render_assets_over_stdio(self):
        chart = '```chartjs\n{"type":"bar","data":{"labels":["A"],"datasets":[{"data":[1]}]}}\n```\n'
        source = "!!! note\n    Hi\n\n" + chart + "\n```mermaid\nflowchart TD\n A-->B\n```\n"
        command = [os.environ["MARKATA_TEST_RENDERER"], "render", "--stdio"]
        async with RendererPool(workers=1, command=command) as renderer:
            page = await renderer.render(source, mermaid_mode="client")
            self.assertIn('<details class="chartjs-data" open>', page.html)
            closed = await renderer.render(source, mermaid_mode="client", chart_table="closed")
            self.assertIn('<details class="chartjs-data">', closed.html)
            features = [name for name, on in page.features.items() if on]
            query = await renderer.assets(features, mermaid_mode="client")
            expected = tuple(a for a in page.assets if not a["id"].startswith("generated-"))
            self.assertEqual(query.assets, expected)
            with self.assertRaisesRegex(RenderError, "unknown_feature"):
                await renderer.assets(["sparkles"])


if __name__ == "__main__":
    unittest.main()
