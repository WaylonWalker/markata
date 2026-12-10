"""Workflow runner and publishing contract tests."""
from pathlib import Path
import re
import unittest

WORKFLOWS = Path(__file__).resolve().parents[2] / ".github" / "workflows"
JOB = re.compile(r"^  ([A-Za-z0-9_-]+):\s*$")
PLAYWRIGHT_156 = re.compile(r"playwright(?:@|==)1\.56\.")


def jobs(path):
    """Return {job id: job text} for a workflow using its two-space job indentation."""
    blocks, name, in_jobs = {}, None, False
    for line in path.read_text(encoding="utf-8").splitlines():
        if not line.startswith(" ") and line.strip():
            in_jobs = line.rstrip() == "jobs:"
            name = None
            continue
        match = JOB.match(line) if in_jobs else None
        if match:
            name = match.group(1)
            blocks[name] = []
        elif name:
            blocks[name].append(line)
    return {key: "\n".join(lines) for key, lines in blocks.items()}


def runs_on(job):
    match = re.search(r"^    runs-on:\s*([^#\n]+)", job, re.M)
    return match.group(1).strip() if match else None


class PlaywrightRunners(unittest.TestCase):
    def test_playwright_156_jobs_avoid_ubuntu_latest(self):
        # Playwright 1.56.x cannot install Chromium dependencies on Ubuntu 26.04.
        offenders = [
            f"{path.name}:{name} runs-on {runs_on(job)}"
            for path in sorted(WORKFLOWS.glob("*.yml"))
            for name, job in jobs(path).items()
            if PLAYWRIGHT_156.search(job) and runs_on(job) != "ubuntu-24.04"
        ]
        self.assertEqual(offenders, [])


if __name__ == "__main__":
    unittest.main()
