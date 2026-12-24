package agentskill

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/config"
	"github.com/WaylonWalker/markata/pkg/plugins"
)

// configCheckSkipMarker opts one fenced TOML block out of the config
// conformance check. Put it on the last non-blank line before the opening
// fence, followed by a short reason, for example:
//
//	<!-- config-check: skip (intentionally wrong example) -->
//
// Blocks that do not declare a [markata-go...] table are not site config
// (palettes, wrangler.toml, bare key fragments) and are skipped
// automatically, so the marker is only needed for deliberately invalid or
// version-specific snippets.
const configCheckSkipMarker = "<!-- config-check: skip"

type fencedBlock struct {
	line    int
	body    string
	skipped bool
}

// fencedBlocks returns the bodies of top-level fences whose info string
// starts with lang. Fences nested inside longer fences are ignored because
// they are examples of Markdown source, not standalone snippets.
func fencedBlocks(src, lang string) []fencedBlock {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var blocks []fencedBlock
	for i := 0; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		fence := leadingFence(trimmed)
		if fence == "" {
			continue
		}
		info := strings.TrimSpace(trimmed[len(fence):])
		end := i + 1
		for end < len(lines) {
			closing := strings.TrimSpace(lines[end])
			if strings.HasPrefix(closing, fence) && strings.Trim(closing, fence[:1]) == "" {
				break
			}
			end++
		}
		if firstWord(info) == lang {
			blocks = append(blocks, fencedBlock{
				line:    i + 1,
				body:    strings.Join(lines[i+1:min(end, len(lines))], "\n"),
				skipped: precededBySkipMarker(lines, i),
			})
		}
		i = end
	}
	return blocks
}

func leadingFence(line string) string {
	for _, ch := range []string{"`", "~"} {
		n := len(line) - len(strings.TrimLeft(line, ch))
		if n >= 3 {
			return strings.Repeat(ch, n)
		}
	}
	return ""
}

func firstWord(info string) string {
	info = strings.TrimPrefix(info, "{")
	info = strings.TrimPrefix(info, ".")
	if fields := strings.FieldsFunc(info, func(r rune) bool { return r == ' ' || r == '{' || r == '}' }); len(fields) > 0 {
		return fields[0]
	}
	return ""
}

func precededBySkipMarker(lines []string, fenceLine int) bool {
	for j := fenceLine - 1; j >= 0; j-- {
		prev := strings.TrimSpace(lines[j])
		if prev == "" {
			continue
		}
		return strings.HasPrefix(prev, configCheckSkipMarker)
	}
	return false
}

// isSiteConfigSnippet reports whether a TOML block is markata-go site
// config: it declares a [markata-go...] table, or its first table is named
// like a markata-go section (for example a bare [encryption]), which the
// loader would silently ignore.
func isSiteConfigSnippet(body string) bool {
	first := ""
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[markata-go") || strings.HasPrefix(line, "[[markata-go") {
			return true
		}
		if first == "" && strings.HasPrefix(line, "[") {
			first = strings.Trim(line, "[] \t")
			if end := strings.IndexAny(first, ".]"); end >= 0 {
				first = first[:end]
			}
			first = strings.Trim(first, `"'`)
		}
	}
	return first != "" && config.IsMarkataSectionName(first)
}

func checkConfigSnippets(t *testing.T, name, src string) int {
	t.Helper()
	checked := 0
	for _, block := range fencedBlocks(src, "toml") {
		if block.skipped || !isSiteConfigSnippet(block.body) {
			continue
		}
		checked++
		cfg, err := config.LoadFromString(block.body, config.FormatTOML)
		if err != nil {
			t.Errorf("%s:%d: TOML example does not load as markata-go config: %v\n"+
				"Fix the example, or mark an intentionally invalid snippet with %q",
				name, block.line, err, configCheckSkipMarker+" (reason) -->")
			continue
		}
		// A top-level table named like a markata-go section is silently
		// ignored by the loader, so the example would not do what it shows.
		for _, issue := range config.ValidateConfig(cfg) {
			var vErr config.ValidationError
			if errors.As(issue, &vErr) && vErr.Code == config.CodeIgnoredConfigSection {
				t.Errorf("%s:%d: TOML example has an ignored table: %v", name, block.line, vErr)
			}
		}
	}
	return checked
}

// checkMarkdownTreeConfigSnippets runs checkConfigSnippets on every Markdown
// file below dir and returns how many examples it checked.
func checkMarkdownTreeConfigSnippets(t *testing.T, dir, label string) int {
	t.Helper()
	tree := os.DirFS(dir)
	checked := 0
	err := fs.WalkDir(tree, ".", func(rel string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || path.Ext(rel) != ".md" {
			return nil
		}
		data, err := fs.ReadFile(tree, rel)
		if err != nil {
			return err
		}
		checked += checkConfigSnippets(t, label+"/"+rel, string(data))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

// registerPluginSections makes plugin names known section names, as the CLI
// does in Execute, for the duration of one test.
func registerPluginSections(t *testing.T) {
	t.Helper()
	t.Cleanup(config.RegisterSectionNameSource(plugins.RegisteredPlugins))
}

// TestSiteSkill_TOMLExamplesLoad parses every [markata-go] TOML example in
// the bundled skill through the real config loader, so a renamed or
// misplaced key fails CI instead of breaking a user's build.
func TestSiteSkill_TOMLExamplesLoad(t *testing.T) {
	registerPluginSections(t)
	skillFS, err := SiteSkill()
	if err != nil {
		t.Fatal(err)
	}
	files, err := ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, rel := range files {
		data, err := fs.ReadFile(skillFS, rel)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case strings.HasSuffix(rel, ".md"):
			checked += checkConfigSnippets(t, rel, string(data))
		case strings.HasSuffix(rel, ".toml") && isSiteConfigSnippet(string(data)):
			checked++
			if _, err := config.LoadFromString(string(data), config.FormatTOML); err != nil {
				t.Errorf("%s: example config does not load: %v", rel, err)
			}
		}
	}
	if checked < 20 {
		t.Fatalf("checked only %d TOML config examples; fence extraction is probably broken", checked)
	}
}

// TestSpec_TOMLExamplesLoad applies the same check to the specification,
// which agents and contributors copy examples from.
func TestSpec_TOMLExamplesLoad(t *testing.T) {
	registerPluginSections(t)
	if checked := checkMarkdownTreeConfigSnippets(t, filepath.Join("..", "..", "spec"), "spec"); checked == 0 {
		t.Fatal("no spec TOML examples were checked")
	}
}

// TestDocs_TOMLExamplesLoad applies the same check to the user docs, the
// first place site authors copy configuration from.
func TestDocs_TOMLExamplesLoad(t *testing.T) {
	registerPluginSections(t)
	if checked := checkMarkdownTreeConfigSnippets(t, filepath.Join("..", "..", "docs"), "docs"); checked < 50 {
		t.Fatalf("checked only %d docs TOML config examples; fence extraction is probably broken", checked)
	}
}
