"""Tests for the npm lockfile and default CDN security inventory."""
import importlib.util
import io
import json
import pathlib
import tempfile
import unittest
from unittest.mock import patch

SCRIPT = pathlib.Path(__file__).resolve().parents[1] / "security" / "check_npm_osv.py"
SPEC = importlib.util.spec_from_file_location("check_npm_osv", SCRIPT)
scanner = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(scanner)


class NpmSecurityTests(unittest.TestCase):
    def test_inventory_scoped_nested_and_alias_packages(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            (root / "package-lock.json").write_text(json.dumps({"packages": {
                "": {"version": "0.1.0"},
                "node_modules/@example/test": {"version": "1.2.3"},
                "node_modules/@example/test/node_modules/alias": {
                    "name": "actual", "version": "2.0.0"
                },
                "node_modules/local": {"link": True}
            }}))
            assets = [
                {"Name": "test", "Version": "1.2.3",
                 "URL": "https://unpkg.com/@example/test@1.2.3/dist/test.js"},
                {"Name": "tar", "Version": "2.0.0",
                 "URL": "https://registry.npmjs.org/actual/-/actual-2.0.0.tgz"},
                {"Name": "tailwindcss-js", "Version": "3.4.17",
                 "URL": "https://cdn.tailwindcss.com/3.4.17"}
            ]
            with patch.object(scanner.subprocess, "check_output", return_value=b"package-lock.json\0"):
                found = scanner.inventory(root, assets)
                self.assertEqual(found[("@example/test", "1.2.3")], {"package-lock.json", "CDN:test"})
                self.assertEqual(found[("actual", "2.0.0")], {"package-lock.json", "CDN:tar"})
                self.assertEqual(found[("tailwindcss", "3.4.17")], {"CDN:tailwindcss-js"})
                for version, url in [
                    ("cdn", "https://cdn.tailwindcss.com"),
                    ("3.4.19", "https://cdn.tailwindcss.com/3.4.17"),
                ]:
                    with self.assertRaises(ValueError):
                        scanner.inventory(root, [{"Name": "tailwindcss-js", "Version": version,
                                                  "URL": url}])
                with self.assertRaises(ValueError):
                    scanner.inventory(root, [{"Name": "new", "Version": "latest",
                                              "URL": "https://unpkg.com/new@latest"}])

    def test_advisories_and_incomplete_responses(self):
        inventory = {("test", "1.2.3"): {"package-lock.json"}}
        for response, count in [
            ({"results": [{}]}, 0),
            ({"results": [{"vulns": [{"id": "GHSA-test"}]}]}, 1)
        ]:
            with patch.object(scanner.urllib.request, "urlopen",
                              return_value=io.BytesIO(json.dumps(response).encode())):
                self.assertEqual(scanner.scan(inventory), count)
        for response in [{"results": []}, {"results": [{"next_page_token": "more"}]}]:
            with patch.object(scanner.urllib.request, "urlopen",
                              return_value=io.BytesIO(json.dumps(response).encode())):
                with self.assertRaises(ValueError):
                    scanner.scan(inventory)
