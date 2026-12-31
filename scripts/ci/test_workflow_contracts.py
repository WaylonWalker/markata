"""Workflow runner and publishing contract tests."""
from fnmatch import fnmatch
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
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


def setup_go_steps(path):
    """Return the text of each actions/setup-go step in a workflow."""
    lines = path.read_text(encoding="utf-8").splitlines()
    steps = []
    for index, line in enumerate(lines):
        match = re.match(r"^(\s*)(- )?uses: actions/setup-go@", line)
        if not match:
            continue
        key_column = len(match.group(1)) + (2 if match.group(2) else 0)
        body = []
        # Sibling keys of the step share its key column; the next step or
        # job starts further left.
        for following in lines[index + 1:]:
            if following.strip() and len(following) - len(following.lstrip()) < key_column:
                break
            body.append(following)
        steps.append("\n".join(body))
    return steps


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

    def test_lint_runs_on_every_event(self):
        self.assertEqual(condition(jobs(WORKFLOWS / "ci.yml")["lint"]), "")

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
        self.assertIn("!cancelled()", gate)
        self.assertIn("github.event_name != 'pull_request'", gate)
        self.assertIn("contains(github.event.pull_request.labels.*.name, 'ci:macos')", gate)
        self.assertIn("needs.changes.outputs.darwin == 'true'", gate)
        # Classification failure runs macOS instead of skipping it.
        self.assertIn("needs.changes.result != 'success'", gate)

    def test_label_events_decide_like_pushes(self):
        # A label event must classify the PR, not report a bare skip that
        # would replace a real macOS result.
        self.assertEqual(condition(self.jobs["changes"]).strip(), "github.event_name == 'pull_request'")
        self.assertNotIn("github.event.action", condition(self.jobs["test-macos"]))

    def test_push_cannot_replace_queued_nightly(self):
        group = re.search(r"(?m)^  group: (.*)$", self.text).group(1)
        self.assertIn("github.event_name", group)

    def test_darwin_filters(self):
        changes = self.jobs["changes"]
        patterns = re.findall(r"(?m)^              - '([^']+)'$", changes.split("go_sources:", 1)[0])
        for path in ("pkg/x/a_darwin.go", "pkg/x/a_darwin_test.go", "pkg/x/a_other.go",
                     "pkg/x/a_unix.go", "pkg/x/a_ios.go", ".goreleaser.yml"):
            with self.subTest(path=path):
                self.assertTrue(any(fnmatch(path, pattern) for pattern in patterns), path)
        self.assertFalse(any(fnmatch("pkg/x/a.go", pattern) for pattern in patterns))

    @unittest.skipUnless(shutil.which("grep"), "grep is required")
    def test_darwin_content_regex_matches_os_constrained_files(self):
        match = re.search(r"(?m)^          DARWIN_RE: '(.*)'$", self.jobs["changes"])
        self.assertIsNotNone(match, "DARWIN_RE env not found")
        regex = match.group(1).replace("''", "'")

        def hit(path):
            return subprocess.run(["grep", "-Eq", "-e", regex, str(path)], check=False).returncode == 0

        for name in ("internal/fileidentity/identity_other.go",
                     "pkg/buildstats/platform_other.go",
                     "cmd/markata-go/cmd/clean_publish_other.go"):
            with self.subTest(path=name):
                self.assertTrue(hit(ROOT / name), name)
        samples = {
            "sample_darwin.go": ("//go:build darwin\n\npackage sample\n", True),
            "sample_legacy.go": ("// +build freebsd openbsd\n\npackage sample\n", True),
            "sample_goos.go": ('package sample\n\nconst mac = runtime.GOOS == "darwin"\n', True),
            "sample_tagonly.go": ("//go:build markata_packedassets\n\npackage sample\n", False),
            "sample_plain.go": ("package sample\n\n// Linux and Windows in prose only.\n", False),
        }
        with tempfile.TemporaryDirectory() as tmp:
            for name, (content, expected) in samples.items():
                path = Path(tmp, name)
                path.write_text(content, encoding="utf-8")
                with self.subTest(sample=name):
                    self.assertEqual(hit(path), expected)

    def test_darwin_detection_checks_base_versions(self):
        changes = self.jobs["changes"]
        self.assertIn("fetch-depth: 2", changes)
        self.assertIn('git show "HEAD^1:$path"', changes)

    def test_release_still_requires_native_macos_and_windows_tests(self):
        release = jobs(WORKFLOWS / "release.yml")
        self.assertRegex(release["release"], r"(?m)^    needs: \[test, test-nonlinux, security\]$")
        self.assertIn("uses: ./.github/workflows/security.yml", release["security"])
        native = release["test-nonlinux"]
        self.assertRegex(native, r"os: \[macos-latest, windows-latest\]")
        self.assertIn("run: go test -v ./...", native)


class PullRequestCompileCoverage(unittest.TestCase):
    def test_lint_compiles_js_wasm_renderer_on_every_pr(self):
        lint = jobs(WORKFLOWS / "ci.yml")["lint"]
        self.assertNotIn("pull_request", step_condition(lint, "Build GOOS=js WASM renderer"))
        step = lint.split("- name: Build GOOS=js WASM renderer", 1)[1].split("- name:", 1)[0]
        self.assertRegex(step, r"GOOS: js\b")
        self.assertRegex(step, r"GOARCH: wasm\b")
        self.assertRegex(step, r'CGO_ENABLED: "0"')
        self.assertIn("go build", step)
        self.assertIn("./cmd/markata-wasm", step)


class PackedAssets(unittest.TestCase):
    def setUp(self):
        self.ci = jobs(WORKFLOWS / "ci.yml")

    def test_fails_closed(self):
        gate = condition(self.ci["packed-assets"])
        self.assertIn("!cancelled()", gate)
        self.assertIn("needs.changes.result != 'success'", gate)
        self.assertIn("needs.changes.outputs.packed_assets == 'true'", gate)

    def test_filter_covers_every_packed_tree(self):
        main = (ROOT / "internal/assetpack/cmd/assetpack/main.go").read_text(encoding="utf-8")
        packages = set(re.findall(r'Package: "([^"]+)"', main))
        self.assertTrue(packages)
        changes = self.ci["changes"]
        block = re.search(r"(?m)^            packed_assets:\n((?:              .*\n)+)", changes).group(1)
        filters = set(re.findall(r"- '([^']+)/\*\*'", block))
        self.assertEqual(packages - filters, set())
        self.assertIn("internal/assetpack", filters)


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
        self.assertEqual(condition(self.jobs["security-deps"]), "github.event_name != 'pull_request'")
        self.assertIn("uses: ./.github/workflows/security.yml", self.jobs["security-deps"])
        for name in ("build-minimal", "build-builder"):
            self.assertIn("needs: [verify-publish, security-deps]", self.jobs[name])

    def test_security_gates_precede_distribution_tags(self):
        for job, names in (("build-minimal", ("minimal",)),
                           ("build-builder", ("builder", "site builder", "browser builder"))):
            block = self.jobs[job]
            for name in names:
                with self.subTest(job=job, image=name):
                    candidate = block.index(f"Build and push scan candidate ({name})")
                    gate = block.index(f"Gate {name} candidate on every platform")
                    promotion = block.index(f"Promote verified {name} digest")
                    self.assertLess(candidate, gate)
                    self.assertLess(gate, promotion)
            self.assertEqual(block.count("--exit-code 1 --exit-on-eol 1"), len(names))
            self.assertEqual(block.count('--platform "$platform"'), len(names))
            self.assertEqual(block.count("scan-${{ github.run_id }}-${{ github.run_attempt }}"), len(names))
            self.assertEqual(block.count("docker buildx imagetools create"), len(names))
            self.assertNotRegex(block, r"(?m)^ +tags: \$\{\{ steps\.")
        self.assertNotIn("trivy-action@master", self.text)

    def test_pr_scans_all_four_image_variants(self):
        for job, count in (("build-pr-minimal", 1), ("build-pr-builder", 3)):
            block = self.jobs[job]
            with self.subTest(job=job):
                self.assertEqual(block.count('exit-code: "1"'), count)
                self.assertEqual(block.count('severity: "CRITICAL,HIGH"'), count)
                self.assertEqual(block.count('TRIVY_EXIT_ON_EOL: "1"'), count)
                self.assertNotIn("push: true", block)

        site_builder = self.jobs["build-pr-builder"]
        self.assertIn("MARKATA_BUILDER_WITH_AWS_CLI=false", site_builder)
        self.assertIn("! command -v aws", site_builder)
        self.assertIn("350 MiB", site_builder)

    def test_only_pull_requests_are_cancelled(self):
        for name in ("docker.yml", "wasm-workbench.yml", "native-builder-smoke.yml"):
            text = (WORKFLOWS / name).read_text(encoding="utf-8")
            with self.subTest(workflow=name):
                self.assertRegex(
                    text, r"(?m)^  cancel-in-progress: \$\{\{ github.event_name == 'pull_request' \}\}$")
                group = re.search(r"(?m)^  group: (.*)$", text).group(1)
                self.assertIn("github.run_id", group)


class GoToolchain(unittest.TestCase):
    # These build separate Go modules with their own Go versions.
    SEPARATE_MODULES = {"d2-native-spike.yml", "mermaid-native-ci.yml"}

    def test_docker_matches_go_mod_toolchain(self):
        toolchain = re.search(r"(?m)^toolchain go(\S+)$", (ROOT / "go.mod").read_text(encoding="utf-8"))
        self.assertIsNotNone(toolchain, "go.mod must pin a toolchain")
        docker = re.search(r"golang:(\S+)-alpine", (ROOT / "Dockerfile").read_text(encoding="utf-8"))
        self.assertEqual(docker.group(1), toolchain.group(1))

    def test_every_setup_go_reads_go_mod(self):
        checked = 0
        for path in sorted(WORKFLOWS.glob("*.yml")):
            if path.name in self.SEPARATE_MODULES:
                continue
            for block in setup_go_steps(path):
                checked += 1
                with self.subTest(workflow=path.name):
                    self.assertNotIn("go-version:", block)
                    self.assertRegex(block, r"go-version-file: (?:\S+/)?go\.mod\b")
        self.assertGreater(checked, 20)
        for name in ("ci.yml", "ci-macos.yml", "pr-fast.yml", "release.yml", "pypi-go-wheels.yml"):
            self.assertIn("go-version-file: go.mod", (WORKFLOWS / name).read_text(encoding="utf-8"))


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
