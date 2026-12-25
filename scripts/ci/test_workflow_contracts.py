"""Workflow runner and publishing contract tests."""
from pathlib import Path
import re
import unittest

ROOT = Path(__file__).resolve().parents[2]
WORKFLOWS = ROOT / ".github" / "workflows"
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


def step_condition(job, step_name):
    """Return the `if:` text of the named step inside a job block."""
    match = re.search(
        rf"^      - name: {re.escape(step_name)}\n((?:        .*\n?)+)", job, re.M)
    if not match:
        raise AssertionError(f"step not found: {step_name}")
    cond = re.search(r"^        if:\s*(.*)$", match.group(1), re.M)
    return cond.group(1) if cond else ""


def pull_request_trigger(text):
    """Return the `pull_request:` trigger block of a workflow."""
    match = re.search(r"^  pull_request:\n((?:    .*\n|\s*\n)*)", text, re.M)
    return match.group(1) if match else ""


class RequiredChecks(unittest.TestCase):
    """Required checks must report on every PR (no workflow-level paths)."""

    def test_required_check_workflows_run_on_every_pull_request(self):
        for name in ("ci.yml", "pr-fast.yml"):
            trigger = pull_request_trigger((WORKFLOWS / name).read_text(encoding="utf-8"))
            with self.subTest(workflow=name):
                self.assertNotIn("paths", trigger)
                self.assertNotIn("types:", trigger)

    def test_required_check_names(self):
        ci = jobs(WORKFLOWS / "ci.yml")
        self.assertRegex(ci["lint"], r"(?m)^    name: Lint$")
        self.assertRegex(ci["test-linux"], r"(?m)^    name: Test \(ubuntu-latest, 1\.27\)$")
        gate = jobs(WORKFLOWS / "pr-fast.yml")["fast"]
        self.assertRegex(gate, r"(?m)^    name: PR Gate$")
        self.assertEqual(condition(gate), "")

    def test_linux_aggregate_depends_only_on_linux_shards(self):
        aggregate = jobs(WORKFLOWS / "ci.yml")["test-linux"]
        self.assertRegex(
            aggregate, r"(?m)^    needs: \[test-linux-core, test-linux-cli, test-linux-site\]$")
        self.assertEqual(runs_on(aggregate), "ubuntu-latest")


class MacOSScope(unittest.TestCase):
    def setUp(self):
        self.text = (WORKFLOWS / "ci-macos.yml").read_text(encoding="utf-8")
        self.jobs = jobs(WORKFLOWS / "ci-macos.yml")

    def test_ci_workflow_does_not_wait_for_macos(self):
        ci = (WORKFLOWS / "ci.yml").read_text(encoding="utf-8")
        self.assertNotRegex(ci, r"(?m)^\s+(runs-on|os):.*macos")

    def test_macos_runs_on_main_nightly_dispatch_and_labelled_prs(self):
        self.assertRegex(self.text, r"(?m)^  push:\n    branches: \[main, master\]")
        self.assertRegex(self.text, r"(?m)^  schedule:\n    - cron:")
        self.assertRegex(self.text, r"(?m)^  workflow_dispatch:")
        self.assertRegex(pull_request_trigger(self.text), r"types: \[[^]]*\blabeled\b")
        test = self.jobs["test-macos"]
        self.assertEqual(runs_on(test), "macos-latest")
        gate = condition(test)
        self.assertIn("github.event_name != 'pull_request'", gate)
        self.assertIn("contains(github.event.pull_request.labels.*.name, 'ci:macos')", gate)
        self.assertIn("github.event.label.name == 'ci:macos'", gate)
        self.assertIn("needs.changes.outputs.darwin == 'true'", gate)
        # Classification failure runs macOS instead of skipping it.
        self.assertIn("needs.changes.result != 'success'", gate)

    def test_other_label_events_cannot_cancel_macos(self):
        group = re.search(r"(?m)^  group: (.*)$", self.text).group(1)
        self.assertIn("github.event.label.name != 'ci:macos'", group)
        self.assertIn("github.run_id", group)

    def test_darwin_filters(self):
        changes = self.jobs["changes"]
        for pattern in ("'**/*_darwin.go'", "'**/*_darwin_test.go'", "'.goreleaser.yml'"):
            self.assertIn(pattern, changes)
        self.assertIn("darwin|ios|unix", changes)

    def test_release_still_requires_native_macos_and_windows_tests(self):
        release = jobs(WORKFLOWS / "release.yml")
        self.assertRegex(release["release"], r"(?m)^    needs: \[test, test-nonlinux\]$")
        native = release["test-nonlinux"]
        self.assertRegex(native, r"os: \[macos-latest, windows-latest\]")
        self.assertIn("run: go test -v ./...", native)


class FastPRGate(unittest.TestCase):
    def test_pull_requests_skip_duplicate_short_suite(self):
        gate = jobs(WORKFLOWS / "pr-fast.yml")["fast"]
        cond = step_condition(gate, "Build CLI and run short Go suite")
        self.assertIn("github.event_name != 'pull_request'", cond)
        # The editor browser test must build its own binary.
        self.assertIn('go build -o "$MARKATA_GO_EDITOR_BINARY"', gate)


class DockerPullRequests(unittest.TestCase):
    def setUp(self):
        self.text = (WORKFLOWS / "docker.yml").read_text(encoding="utf-8")
        self.jobs = jobs(WORKFLOWS / "docker.yml")

    def test_pr_paths_are_docker_specific(self):
        trigger = pull_request_trigger(self.text)
        self.assertIn('"Dockerfile*"', trigger)
        self.assertNotIn('"cmd/**"', trigger)
        self.assertNotIn('"pkg/**"', trigger)

    def test_pr_builds_do_not_write_cache(self):
        for name in ("build-pr-minimal", "build-pr-builder"):
            with self.subTest(job=name):
                self.assertIn("cache-from: type=gha", self.jobs[name])
                self.assertNotIn("cache-to:", self.jobs[name])
        for name in ("build-minimal", "build-builder"):
            with self.subTest(job=name):
                self.assertIn("cache-to: type=gha", self.jobs[name])

    def test_publish_gate_skips_pull_requests(self):
        self.assertEqual(condition(self.jobs["verify-publish"]), "github.event_name != 'pull_request'")
        for name in ("build-minimal", "build-builder"):
            self.assertIn("needs: verify-publish", self.jobs[name])

    def test_only_pull_requests_are_cancelled(self):
        for name in ("docker.yml", "wasm-workbench.yml", "native-builder-smoke.yml"):
            text = (WORKFLOWS / name).read_text(encoding="utf-8")
            with self.subTest(workflow=name):
                self.assertRegex(
                    text, r"(?m)^  cancel-in-progress: \$\{\{ github.event_name == 'pull_request' \}\}$")
                group = re.search(r"(?m)^  group: (.*)$", text).group(1)
                self.assertIn("github.run_id", group)


class GoToolchain(unittest.TestCase):
    def test_one_toolchain_for_required_checks_and_docker(self):
        toolchain = re.search(r"(?m)^toolchain go(\S+)$", (ROOT / "go.mod").read_text(encoding="utf-8"))
        self.assertIsNotNone(toolchain, "go.mod must pin a toolchain")
        docker = re.search(r"golang:(\S+)-alpine", (ROOT / "Dockerfile").read_text(encoding="utf-8"))
        self.assertEqual(docker.group(1), toolchain.group(1))
        for name in ("ci.yml", "ci-macos.yml", "pr-fast.yml"):
            text = (WORKFLOWS / name).read_text(encoding="utf-8")
            with self.subTest(workflow=name):
                self.assertNotRegex(text, r"(?m)^\s+go-version:")
                self.assertIn("go-version-file: go.mod", text)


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
