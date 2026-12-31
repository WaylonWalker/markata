#!/usr/bin/env python3
"""Check exact npm lockfile and default CDN package versions using OSV."""
import argparse
import collections
import json
import pathlib
import re
import subprocess
import sys
import urllib.request

OSV_URL = "https://api.osv.dev/v1/querybatch"
EXACT = re.compile(r"\d+\.\d+\.\d+(?:[-+][0-9A-Za-z.+-]+)?\Z")
CDN_PACKAGE = re.compile(
    r"https://(?:cdn\.jsdelivr\.net/npm/|unpkg\.com/)"
    r"((?:@[^/]+/)?[^/@]+)@([^/]+)(?:/|$)"
)
TARBALL_PACKAGE = re.compile(r"https://registry\.npmjs\.org/((?:@[^/]+/)?[^/]+)/-/[^/]+\.tgz$")
# These existing registry entries use moving version aliases; OSV cannot
# establish the version installed from them. Warn explicitly, and reject
# any additional unidentifiable/unpinned registry entry.
UNPINNED = {
    ("d3", "7"), ("tailwindcss-js", "cdn"),
    ("revealjs-css", "5"), ("revealjs-theme-black", "5"),
    ("revealjs-js", "5"),
}


def inventory(root, assets):
    packages = collections.defaultdict(set)
    paths = subprocess.check_output(
        ["git", "-C", str(root), "ls-files", "-z", "*package-lock.json"]
    ).decode().split("\0")
    locks = [p for p in paths if p]
    if not locks:
        raise ValueError("no tracked npm lockfiles")
    for path in locks:
        lock = json.loads((root / path).read_text())
        for key, entry in lock["packages"].items():
            if not key or "/node_modules/" not in "/" + key or entry.get("link"):
                continue
            name = entry.get("name") or key.rsplit("node_modules/", 1)[1]
            version = entry.get("version", "")
            if not EXACT.fullmatch(version):
                raise ValueError(f"{path}: unrecognized version for {name}: {version}")
            packages[name, version].add(path)
    if not assets:
        raise ValueError("empty CDN asset inventory")
    for asset in assets:
        name, version, url = asset["Name"], asset["Version"], asset["URL"]
        if (name, version) in UNPINNED:
            print(f"UNCOVERED CDN asset: {name} ({version}) {url}", file=sys.stderr)
            continue
        cdn = CDN_PACKAGE.match(url)
        tarball = TARBALL_PACKAGE.fullmatch(url)
        if not EXACT.fullmatch(version):
            raise ValueError(f"Unpinned CDN asset: {name} ({version})")
        if cdn and cdn[2] == version:
            package = cdn[1]
        elif tarball and url.endswith(f"-{version}.tgz"):
            package = tarball[1]
        else:
            raise ValueError(f"Cannot establish npm identity for CDN asset: {name}: {url}")
        packages[package, version].add(f"CDN:{name}")
    return packages


def scan(packages):
    matches = 0
    ordered = sorted(packages)
    for start in range(0, len(ordered), 100):
        batch = ordered[start:start+100]
        body = {"queries": [
            {"package": {"ecosystem": "npm", "name": name}, "version": version}
            for name, version in batch
        ]}
        request = urllib.request.Request(OSV_URL, json.dumps(body).encode(),
                                         {"Content-Type": "application/json"})
        with urllib.request.urlopen(request, timeout=90) as response:
            results = json.load(response)["results"]
        if len(results) != len(batch):
            raise ValueError("incomplete OSV response")
        for key, result in zip(batch, results):
            if result.get("next_page_token"):
                raise ValueError(f"paginated OSV result for {key}; scan incomplete")
            for advisory in result.get("vulns", []):
                matches += 1
                print(f"{key[0]}@{key[1]}: {advisory['id']} "
                      f"({', '.join(sorted(packages[key]))})")
    print(f"OSV: {len(ordered)} exact npm versions checked; {matches} advisory matches")
    return matches


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--assets", required=True, type=pathlib.Path)
    parser.add_argument("--root", type=pathlib.Path, default=pathlib.Path("."))
    args = parser.parse_args()
    try:
        return int(bool(scan(inventory(args.root, json.loads(args.assets.read_text())))))
    except (OSError, ValueError, KeyError, TypeError, subprocess.CalledProcessError) as exc:
        print(f"Security scan failed: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
