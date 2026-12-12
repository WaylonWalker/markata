import json
import unittest
from unittest.mock import patch
from types import SimpleNamespace

from benchmark_generative_ui import asset_sizes, distribution, measure, validate


class GenerativeUIBenchmarkTest(unittest.TestCase):
    def test_distribution(self):
        self.assertEqual(distribution([2, 1, 9, 3]), {
            "min": 1, "median": 2.5, "p95": 9, "max": 9,
        })

    def test_validate_and_count_assets(self):
        result = {"html": "<table></table>", "features": {"tables": True},
                  "assets": [{"id": "js", "kind": "js", "content": "é"},
                             {"id": "css", "kind": "css", "url": "/style.css"}]}
        fixture = {"required_features": ["tables"], "markers": ["<table"]}
        validate(result, fixture)
        self.assertEqual(asset_sizes(result["assets"]), {"css": 0, "js": 2})
        with self.assertRaises(ValueError):
            validate(result, {"required_features": ["mermaid"], "markers": []})
        with self.assertRaises(ValueError):
            validate(result, {"required_features": [], "markers": ["missing"]})
        with self.assertRaises(ValueError):
            asset_sizes(result["assets"] * 2)

    @patch("benchmark_generative_ui.subprocess.run")
    def test_measure_keeps_warmups_out_of_samples(self, run):
        result = {"schema_version": 1, "html": "<h1>Title</h1>",
                  "features": {}, "assets": [], "external_urls": []}
        run.return_value = SimpleNamespace(stdout=json.dumps(result).encode())
        measured = measure("markata", b"# Title", {
            "required_features": [], "markers": ["Title"],
        }, 2, 1, 5)
        self.assertEqual(run.call_count, 3)
        self.assertEqual(len(measured["samples"]), 2)
        self.assertEqual(measured["source_bytes"], 7)
        self.assertEqual(measured["html_bytes"], 14)
        self.assertEqual(run.call_args.args[0], ["markata", "render", "--json", "--inline-assets"])

    @patch("benchmark_generative_ui.subprocess.run")
    def test_measure_rejects_variable_output(self, run):
        base = {"schema_version": 1, "features": {}, "assets": [], "external_urls": []}
        run.side_effect = [
            SimpleNamespace(stdout=json.dumps({**base, "html": "<h1>A</h1>"}).encode()),
            SimpleNamespace(stdout=json.dumps({**base, "html": "<h1>Longer</h1>"}).encode()),
        ]
        with self.assertRaises(ValueError):
            measure("markata", b"# A", {"required_features": [], "markers": []}, 2, 0, 5)


if __name__ == "__main__":
    unittest.main()
