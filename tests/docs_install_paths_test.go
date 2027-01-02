package tests

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// staleModulePaths match Go module paths and commands that no longer build
// markata: the pre-rename module path, the placeholder "example" owner, and
// `go install` / `go run` (with or without flags such as -v) of the legacy
// cmd/markata-go entry point, which installs a binary named markata-go rather
// than markata.
// legacyModule is split so the module-path migration check does not flag
// this test's own sample inputs.
const legacyModule = "github.com/WaylonWalker/" + "markata-go"

var staleModulePaths = regexp.MustCompile(`(?i)github\.com/(example/markata-go|waylonwalker/markata-go/(cmd|pkg)/)|go\s+(install|run)(\s+-\S+)*\s+github\.com/waylonwalker/markata/cmd/markata-go@`)

// wrongOutputEnvVar matches MARKATA_GO_OUTPUT used as a whole variable name.
// The real variable is MARKATA_GO_OUTPUT_DIR.
var wrongOutputEnvVar = regexp.MustCompile(`MARKATA_GO_OUTPUT([^A-Za-z0-9_]|$)`)

// publicDirReference matches a snippet that uses a relative public/ directory
// as the site output: `public/`, `./public`, a quoted "public" setting, or
// "public" as the argument of a publish command (--dir=, -d, cd, deploy,
// sync, directory:). Absolute paths such as /var/www/site/public/ do not match.
var publicDirReference = regexp.MustCompile("(^|[^\\w/.-])public/|\\./public\\b|[\"'`]public[\"'`]|(--dir=|-d |cd |deploy |sync |directory: )public\\b")

// explicitPublicBuild matches a build that writes to public/ on purpose, as
// GitLab Pages requires.
var explicitPublicBuild = regexp.MustCompile(`-o\s+public\b`)

// installDocRoots are the Markdown trees scanned for stale install commands
// and environment variable names.
var installDocRoots = []string{
	"docs",
	filepath.Join("pkg", "agentskill", "bundle", "markata-go-site"),
}

// deployDocPaths are the deployment guides whose snippets must publish the
// default output/ directory.
var deployDocPaths = []string{
	filepath.Join("docs", "guides", "deployment"),
	filepath.Join("docs", "guides", "ci-cd"),
	filepath.Join("docs", "guides", "quality-assurance"),
	filepath.Join("docs", "guides", "self-hosting.md"),
	filepath.Join("docs", "advanced-usage.md"),
	filepath.Join("pkg", "agentskill", "bundle", "markata-go-site", "topics", "build-deployment.md"),
}

// TestDocs_UseCurrentModulePath keeps install commands and import examples in
// the user documentation, the README, the deploy/ examples, and the bundled
// site skill on the real module path, github.com/WaylonWalker/markata, and
// the canonical markata entry point.
func TestDocs_UseCurrentModulePath(t *testing.T) {
	for path, content := range installTextFiles(t) {
		// The module cutover guide documents the old path and the legacy
		// entry point on purpose.
		if strings.HasSuffix(path, "go-module-cutover.md") {
			continue
		}
		for _, line := range matchingLines(path, content, staleModulePaths) {
			t.Errorf("stale module path: %s", line)
		}
	}
}

// TestHomepage_InstallCommandIsVisibleBeforeTabs keeps the canonical installer
// and agent entry point in the homepage's first install section, before the
// alternative methods that require tab interaction.
func TestHomepage_InstallCommandIsVisibleBeforeTabs(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "docs", "index.md"))
	if err != nil {
		t.Fatalf("read homepage: %v", err)
	}
	homepage := string(content)
	for _, want := range []string{
		"Write anywhere.",
		"Keep your Markdown. Publish everywhere. Own everything.",
		`href: "#install"`,
	} {
		if !strings.Contains(homepage, want) {
			t.Errorf("homepage is missing product entry point %q", want)
		}
	}
	installHeading := strings.Index(homepage, "## Install Markata {#install}")
	installTabs := strings.Index(homepage, "::: md-tabs")
	if installHeading < 0 || installTabs < 0 || installHeading >= installTabs {
		t.Fatal("homepage must keep the #install section and direct install command before the install-method tabs")
	}
	firstInstallSection := homepage[installHeading:installTabs]
	for _, want := range []string{
		"curl -fsSL https://markata.dev/install.sh | bash",
		"markata version",
		"markata --skill",
		"/docs/quickstart/",
		"https://github.com/WaylonWalker/markata/blob/main/install.sh",
	} {
		if !strings.Contains(firstInstallSection, want) {
			t.Errorf("homepage install section is missing %q", want)
		}
	}
}

// TestDocs_UseOutputDirEnvVar rejects MARKATA_GO_OUTPUT, which markata does
// not read; the output directory variable is MARKATA_GO_OUTPUT_DIR.
func TestDocs_UseOutputDirEnvVar(t *testing.T) {
	for path, content := range installTextFiles(t) {
		for _, line := range matchingLines(path, content, wrongOutputEnvVar) {
			t.Errorf("use MARKATA_GO_OUTPUT_DIR: %s", line)
		}
	}
}

// TestDocs_DeploySnippetsPublishOutputDir keeps deployment snippets in line
// with the default output_dir, output/. A guide may publish public/ only when
// it builds with -o public (GitLab Pages requires public/).
func TestDocs_DeploySnippetsPublishOutputDir(t *testing.T) {
	files := map[string]string{}
	for _, path := range deployDocPaths {
		collectTextFiles(t, path, true, files)
	}
	for path, content := range files {
		for _, line := range publicDirViolations(path, content) {
			t.Errorf("publishes public/ but the default output is output/ (build with -o public or publish output/): %s", line)
		}
	}
}

// TestPublicDirViolations_Samples pins the public/ rule on known good and bad
// snippets, so a regex change cannot silently disable the guard.
func TestPublicDirViolations_Samples(t *testing.T) {
	bad := []string{
		`  publish = "public"`,
		"| Publish directory | `public` |",
		`wrangler pages deploy public --project-name=my-site`,
		`aws s3 sync public/ s3://my-site-bucket --delete`,
		`          path: ./public`,
		`netlify deploy --dir=public --prod`,
		`cd public && vercel --prod`,
		`gh-pages -d public`,
		`COPY public/ /usr/share/nginx/html/`,
		"After building, your `public/` directory contains:",
	}
	for _, line := range bad {
		if len(publicDirViolations("sample.md", line)) != 1 {
			t.Errorf("rule missed a public/ snippet: %s", line)
		}
	}
	good := []string{
		`sudo mkdir -p /var/www/mysite/{public,.go}`,
		`    root /var/www/mysite/public;`,
		`rsync -avz --delete output/ user@server:/var/www/mysite/public/`,
		`ExecStart=/usr/local/bin/markata build --clean -o /var/www/mysite/public`,
		`For a public GitHub repository, the chart can initialize the source.`,
		`Cache-Control: public, max-age=31536000, immutable`,
		`aws s3 sync output/ s3://my-site-bucket --delete`,
	}
	for _, line := range good {
		if got := publicDirViolations("sample.md", line); len(got) != 0 {
			t.Errorf("rule flagged a valid line: %v", got)
		}
	}
	gitlab := "    - markata build --clean -o public\n  artifacts:\n    paths:\n      - public/\n"
	if got := publicDirViolations("gitlab.md", gitlab); len(got) != 0 {
		t.Errorf("rule flagged a GitLab build that passes -o public: %v", got)
	}
}

// TestStaleModulePaths_Samples pins the install-command rule.
func TestStaleModulePaths_Samples(t *testing.T) {
	bad := []string{
		"go install " + legacyModule + "/cmd/markata-go@latest",
		`go install github.com/WaylonWalker/markata/cmd/markata-go@latest`,
		`go install -v github.com/WaylonWalker/markata/cmd/markata-go@latest`,
		`go run github.com/WaylonWalker/markata/cmd/markata-go@latest build`,
		`import "` + legacyModule + `/pkg/models"`,
	}
	for _, line := range bad {
		if !staleModulePaths.MatchString(line) {
			t.Errorf("rule missed a stale install command: %s", line)
		}
	}
	for _, line := range []string{
		`go install github.com/WaylonWalker/markata/cmd/markata@latest`,
		`go install -v github.com/WaylonWalker/markata/cmd/markata@latest`,
	} {
		if staleModulePaths.MatchString(line) {
			t.Errorf("rule flagged a current install command: %s", line)
		}
	}
	if !wrongOutputEnvVar.MatchString("| `MARKATA_GO_OUTPUT` | Output directory |") || wrongOutputEnvVar.MatchString("MARKATA_GO_OUTPUT_DIR=public") {
		t.Error("MARKATA_GO_OUTPUT rule does not separate the wrong and right names")
	}
}

// publicDirViolations returns "path:line: text" for each line of content that
// publishes a relative public/ directory, unless content builds with
// -o public.
func publicDirViolations(path, content string) []string {
	if explicitPublicBuild.MatchString(content) {
		return nil
	}
	return matchingLines(path, content, publicDirReference)
}

// installTextFiles returns the README, the Markdown files under docs/ and the
// bundled skill, and every file under deploy/, keyed by slash-separated path
// relative to the repository root.
func installTextFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, root := range installDocRoots {
		collectTextFiles(t, root, true, files)
	}
	collectTextFiles(t, "deploy", false, files)
	collectTextFiles(t, "README.md", true, files)
	return files
}

// collectTextFiles adds root (a file or a directory, relative to the
// repository root) to files. mdOnly limits a directory walk to Markdown.
func collectTextFiles(t *testing.T, root string, mdOnly bool, files map[string]string) {
	t.Helper()
	full := filepath.Join("..", root)
	info, err := os.Stat(full)
	if err != nil {
		t.Fatalf("stat %s: %v", root, err)
	}
	if !info.IsDir() {
		content, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("read %s: %v", root, err)
		}
		files[filepath.ToSlash(root)] = string(content)
		return
	}
	dir, err := os.OpenRoot(full)
	if err != nil {
		t.Fatalf("open %s: %v", root, err)
	}
	defer dir.Close()
	err = fs.WalkDir(dir.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || (mdOnly && !strings.HasSuffix(path, ".md")) {
			return nil
		}
		content, err := dir.ReadFile(path)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(filepath.Join(root, path))] = string(content)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
}

// matchingLines returns "path:line: text" for every line of content that
// matches pattern.
func matchingLines(path, content string, pattern *regexp.Regexp) []string {
	var matches []string
	for number, line := range strings.Split(content, "\n") {
		if pattern.MatchString(line) {
			matches = append(matches, path+":"+strconv.Itoa(number+1)+": "+strings.TrimSpace(line))
		}
	}
	return matches
}
