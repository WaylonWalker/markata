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


def condition(job):
    match = re.search(r"^    if:\s*(>-\n(?:      .*\n?)+|.*)", job, re.M)
    return match.group(1) if match else ""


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


class NativeWheelSmoke(unittest.TestCase):
    def setUp(self):
        self.path = WORKFLOWS / "pypi-go-wheels.yml"
        self.text = self.path.read_text(encoding="utf-8")
        self.jobs = jobs(self.path)

    def test_weekly_schedule_and_smoke_dispatch(self):
        self.assertRegex(self.text, r"(?m)^  schedule:\n    - cron: '[^']+'")
        self.assertRegex(self.text, r"(?m)^      smoke_only:\n(?:        .*\n)*?        type: boolean")

    def test_native_smoke_runs_outside_pull_requests(self):
        smoke = self.jobs["smoke-platforms"]
        self.assertIn("macos-latest", smoke)
        self.assertIn("windows-latest", smoke)
        self.assertEqual(condition(smoke).strip(), "github.event_name != 'pull_request'")

    def test_non_release_events_build_without_publish_rights(self):
        source = self.jobs["release-source"]
        self.assertIn('"$EVENT_NAME" == "schedule"', source)
        self.assertIn('"$SMOKE_ONLY" == "true"', source)
        dev_path = source.split('"$SMOKE_ONLY" == "true"', 1)[1].split("exit 0", 1)[0]
        self.assertIn('echo "publish=false"', dev_path)
        self.assertIn('echo "publish=true"', source.split("exit 0", 1)[1])

    def test_publish_and_verify_require_release_and_native_smoke(self):
        for name in ("publish", "verify-pypi"):
            gate = condition(self.jobs[name])
            with self.subTest(job=name):
                self.assertIn("needs.release-source.outputs.publish == 'true'", gate)
                self.assertIn("needs.smoke-platforms.result == 'success'", gate)
        publish = condition(self.jobs["publish"])
        self.assertIn("github.event_name == 'workflow_run'", publish)
        self.assertIn("!inputs.smoke_only", publish)
        self.assertNotIn("schedule", publish)


if __name__ == "__main__":
    unittest.main()
