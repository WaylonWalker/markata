#!/usr/bin/env python3
"""Validate and summarize Build Lab production reproducibility evidence.

This is only a result consumer. Build Lab itself runs the pinned, isolated
production builds and produces the source-of-truth versioned JSON result.
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path


def _section(parent: dict, key: str, where: str) -> dict:
    """Return an optional object section; absent is empty, any non-object is invalid."""
    value = parent.get(key, {})
    if not isinstance(value, dict):
        raise ValueError(f"{where}: {key} must be an object, got {type(value).__name__}")
    return value


def _seconds(section: dict) -> str:
    value = section.get("duration_seconds", 0)
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        raise ValueError(f"duration_seconds must be a number, got {value!r}")
    return f"{value:.2f}"


def summarize(result: dict) -> str:
    if not isinstance(result, dict):
        raise ValueError(f"result must be a JSON object, got {type(result).__name__}")
    if result.get("schema_version") != 1:
        raise ValueError("unsupported or missing Build Lab result schema")
    checkpoints = result.get("checkpoints")
    if not isinstance(checkpoints, list) or not checkpoints:
        raise ValueError("no build checkpoints; a missing build cannot pass")
    fixture = _section(result, "fixture", "result")
    candidate = _section(result, "candidate", "result")
    environment = _section(result, "environment", "result")

    rows = [
        "## Build Lab: isolated production-build evidence",
        "",
        f"- Verdict: **{result.get('verdict', 'missing')}**",
        f"- Fixture SHA-256: `{fixture.get('digest', 'missing')}`",
        f"- Builder SHA-256: `{candidate.get('binary_sha256', 'missing')}`",
        f"- Runtime: `{environment.get('goos', '?')}/{environment.get('goarch', '?')}`",
        "",
        "| Checkpoint | Clean (s) | Repeat clean (s) | Incremental (s) | Identical? |",
        "|---|---:|---:|---:|---|",
    ]
    failures = []
    for i, item in enumerate(checkpoints, start=1):
        where = f"checkpoint {i}"
        if not isinstance(item, dict):
            raise ValueError(f"{where}: must be an object, got {type(item).__name__}")
        equality = _section(item, "correctness", where)
        clean = _section(item, "candidate_clean", where)
        incremental = _section(item, "candidate_incremental", where)
        repeat = item.get("candidate_determinism")
        if not isinstance(repeat, dict):
            failures.append(f"{where}: no repeated clean-build evidence")
            repeat = {}
        applicable = bool(equality.get("incremental_applicable"))
        if not clean.get("successful") or not repeat.get("successful"):
            failures.append(f"{where}: a clean build did not succeed")
        if not equality.get("deterministic_equal"):
            failures.append(f"{where}: repeated clean outputs differ")
        if not equality.get("differential_equal"):
            failures.append(f"{where}: baseline and candidate differ")
        if applicable and not equality.get("incremental_equal"):
            failures.append(f"{where}: incremental output differs from clean")
        if applicable and not incremental.get("successful"):
            failures.append(f"{where}: incremental build failed")
        rows.append(
            f"| {i}: {item.get('operation', '?')} | "
            f"{_seconds(clean)} | "
            f"{_seconds(repeat)} | "
            f"{_seconds(incremental) if applicable else 'n/a'} | "
            f"{'yes' if equality.get('deterministic_equal') else 'NO'} |"
        )
    rows.extend(
        [
            "",
            "These timings are observations on this runner, not a cross-machine speed guarantee.",
            "Incremental time is n/a where Build Lab marks the incremental comparison not applicable, such as the first build.",
            "This check compares published output using Build Lab's manifest contract.",
        ]
    )
    if result.get("verdict") != "pass":
        failures.append(f"Build Lab verdict: {result.get('verdict', 'missing')}")
    if result.get("failure_class"):
        failures.append(f"Failure class: {result['failure_class']}")
    if failures:
        raise ValueError("; ".join(failures))
    return "\n".join(rows) + "\n"


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Check Build Lab JSON and create a human-readable summary")
    parser.add_argument("result", type=Path)
    parser.add_argument("--summary", type=Path, help="append verified evidence to the GitHub run summary")
    args = parser.parse_args(argv)
    try:
        result = json.loads(args.result.read_text(encoding="utf-8"))
        rendered = summarize(result)
        print(rendered)
        if args.summary:
            with args.summary.open("a", encoding="utf-8") as target:
                target.write(rendered)
    except (OSError, ValueError, TypeError, KeyError) as error:
        print(f"Build Lab evidence invalid: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
