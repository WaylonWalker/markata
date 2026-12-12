"""Reproducible cold-process measurements for the native Markdown renderer."""
import argparse
from collections import Counter
from datetime import datetime, timezone
import hashlib
import json
import math
from pathlib import Path
import platform
import statistics
import subprocess
import time

ROOT = Path(__file__).resolve().parents[1]
FIXTURES = ROOT / "benchmarks" / "generative-ui"


def distribution(values):
    ordered = sorted(values)
    return {
        "min": round(ordered[0], 3),
        "median": round(statistics.median(ordered), 3),
        "p95": round(ordered[math.ceil(len(ordered) * 0.95) - 1], 3),
        "max": round(ordered[-1], 3),
    }


def validate(result, fixture):
    if not isinstance(result.get("html"), str):
        raise ValueError("renderer did not return HTML")
    if not isinstance(result.get("assets"), list):
        raise ValueError("renderer did not return an asset manifest")
    for feature in fixture["required_features"]:
        if not result.get("features", {}).get(feature):
            raise ValueError(f"missing feature: {feature}")
    for marker in fixture["markers"]:
        if marker not in result["html"]:
            raise ValueError(f"missing output marker: {marker}")


def asset_sizes(assets):
    sizes = Counter()
    seen = set()
    for asset in assets:
        # Inline assets and linked URLs have different measurement boundaries.
        # Count each manifest ID once and report only actual inline bytes.
        key = asset["id"]
        if key in seen:
            raise ValueError(f"duplicate asset ID: {key}")
        seen.add(key)
        content = asset.get("content", "")
        sizes[asset["kind"]] += len(content.encode("utf-8"))
    return dict(sorted(sizes.items()))


def measure(binary, source, fixture, samples, warmups, timeout):
    runs = []
    signature = None
    for index in range(samples + warmups):
        start = time.perf_counter()
        process = subprocess.run(
            [binary, "render", "--json", "--inline-assets"],
            input=source, capture_output=True, check=True, timeout=timeout,
        )
        elapsed_ms = (time.perf_counter() - start) * 1000
        result = json.loads(process.stdout)
        validate(result, fixture)
        current = {
            "schema_version": result["schema_version"],
            "features": result["features"],
            "html_bytes": len(result["html"].encode("utf-8")),
            "asset_bytes_by_kind": asset_sizes(result["assets"]),
            "asset_ids": [asset["id"] for asset in result["assets"]],
            "external_urls": result.get("external_urls", []),
        }
        if signature is None:
            signature = current
        elif signature != current:
            raise ValueError("fixture feature or size signature varied between runs")
        if index >= warmups:
            runs.append({"process_ms": round(elapsed_ms, 3), "response_bytes": len(process.stdout)})
    return {
        "source_sha256": hashlib.sha256(source).hexdigest(),
        "source_bytes": len(source),
        **signature,
        "process_ms": distribution([run["process_ms"] for run in runs]),
        "response_bytes": distribution([run["response_bytes"] for run in runs]),
        "samples": runs,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--samples", type=int, default=10)
    parser.add_argument("--warmups", type=int, default=2)
    parser.add_argument("--timeout", type=float, default=30)
    args = parser.parse_args()
    if args.samples < 1 or args.warmups < 0 or args.timeout <= 0:
        parser.error("samples and timeout must be positive; warmups must be nonnegative")
    binary = str(args.binary.resolve(strict=True))
    version = subprocess.run([binary, "version"], capture_output=True, check=True,
                             timeout=args.timeout, text=True).stdout.strip()
    manifest = json.loads((FIXTURES / "manifest.json").read_text(encoding="utf-8"))
    report = {
        "schema_version": 1,
        "recorded_at": datetime.now(timezone.utc).isoformat(),
        "platform": platform.platform(),
        "renderer_version": version,
        "binary_sha256": hashlib.sha256(Path(binary).read_bytes()).hexdigest(),
        "measurement_boundary": "cold process wall time including startup, stdin, render, JSON and stdout; excludes browser and validation",
        "warmups": args.warmups,
        "fixtures": {},
        "unimplemented_tasks": manifest["unimplemented_tasks"],
        "external_reference_projects": [
            {**reference, "status": "not measured"} for reference in manifest["references"]
        ],
    }
    for fixture in manifest["fixtures"]:
        source = (FIXTURES / fixture["file"]).read_bytes()
        report["fixtures"][fixture["file"]] = measure(
            binary, source, fixture, args.samples, args.warmups, args.timeout)
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    print(args.output)


if __name__ == "__main__":
    main()
