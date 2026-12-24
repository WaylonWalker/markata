package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	fuzzyfinder "github.com/ktr0731/go-fuzzyfinder"
)

const (
	triageManualPostOption    = "Enter a Markdown path manually..."
	triageMaxPostCandidates   = 5000
	triageMaxPostNestedLevels = 10
)

var errTriageIntakeCanceled = errors.New("triage intake canceled")

// triagePicker lets tests exercise the question order without opening a
// terminal UI. The production picker uses the same fuzzyfinder as the
// installed-agent picker.
type triagePicker func(q triageQuestion, options []string) (string, error)

func triageFuzzyPick(q triageQuestion, options []string) (string, error) {
	if len(options) == 0 {
		return "", fmt.Errorf("no choices available for %s", q.key)
	}
	index, err := fuzzyfinder.Find(options, func(i int) string { return triageIntakeOptionLabel(q, options[i]) })
	if errors.Is(err, fuzzyfinder.ErrAbort) {
		return "", errTriageIntakeCanceled
	}
	if err != nil {
		return "", fmt.Errorf("triage %s selection: %w", q.key, err)
	}
	if index < 0 || index >= len(options) {
		return "", fmt.Errorf("triage %s selection returned invalid index", q.key)
	}
	return options[index], nil
}

// triageIntakeOptionLabels explains each fixed intake choice in the picker.
var triageIntakeOptionLabels = map[string]map[string]string{
	triageKeyCategory: {
		triageCategoryPost:    "Debug or enhance an existing Markdown post",
		triageCategoryLint:    "Find content errors in a post or the whole site",
		triageCategoryGeneral: "Troubleshoot Markata or its configuration",
	},
	triageKeyScope: {
		triageScopePost: "Lint a specific Markdown post",
		triageScopeSite: "Lint the whole site",
	},
	triageKeyAction: {
		triageActionDebug:   "Fix a broken post feature or renderer error",
		triageActionEnhance: "Add a chart, road, diagram, or other feature",
		triageActionReview:  "Evaluate existing Markdown and structure",
	},
	triageKeyFeature: {
		triageFeatureChart:    "Chart data, syntax, axes, or rendering",
		triageFeatureRoad:     "Timeline, milestones, or static progress",
		triageFeatureMermaid:  "Diagram syntax or rendering",
		triageFeatureMarkdown: "Formatting, tables, and other Markdown",
		triageFeatureOther:    "Another post feature",
	},
}

func triageIntakeOptionLabel(q triageQuestion, option string) string {
	if description, ok := triageIntakeOptionLabels[q.key][option]; ok {
		return option + " — " + description
	}
	// Post paths remain visually identical to the values included in the
	// handoff, which makes substring/fuzzy matching predictable.
	return option
}

func triageIsMarkdown(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == markdownShortExtension || ext == markdownExtension
}

// triageMarkdownCandidates returns *filenames only*. It neither parses site
// config nor opens Markdown contents. Restrict traversal to known content
// folders and refuse hidden, generated and dependency directories. Symlinks
// are never followed. Users with custom content locations can enter a path.
func triageIsRepositoryMeta(name string) bool {
	switch strings.ToLower(name) {
	case "readme.md", "agents.md", "contributing.md", "changelog.md",
		"code_of_conduct.md", "security.md", "license.md":
		return true
	}
	return false
}

// Content folders searched for post candidates, and directory names never
// entered while walking them.
var (
	triageContentRoots   = strings.Fields("posts pages docs content src/posts src/pages src/content")
	triageExcludedDirSet = triageStringSet(strings.Fields(".git .markata .markata-cache node_modules vendor dist build output static __pycache__"))
)

func triageStringSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

// triagePostCandidates collects unique, site-relative, slash-separated
// Markdown paths up to triageMaxPostCandidates.
type triagePostCandidates struct {
	siteRoot string
	paths    []string
	seen     map[string]bool
}

func (c *triagePostCandidates) full() bool { return len(c.paths) >= triageMaxPostCandidates }

func (c *triagePostCandidates) add(path string) {
	rel, err := filepath.Rel(c.siteRoot, path)
	if err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
		return
	}
	rel = filepath.ToSlash(rel)
	if len(rel) <= triageMaxPostBytes && !c.seen[rel] {
		c.seen[rel] = true
		c.paths = append(c.paths, rel)
	}
}

func triageMarkdownCandidates(siteRoot string) []string {
	if siteRoot == "" {
		return nil
	}
	candidates := &triagePostCandidates{
		siteRoot: siteRoot,
		paths:    make([]string, 0, 256),
		seen:     make(map[string]bool),
	}
	candidates.addRootMarkdown()
	for _, folder := range triageContentRoots {
		if candidates.full() {
			break
		}
		candidates.walkContentFolder(filepath.Join(siteRoot, filepath.FromSlash(folder)))
	}
	sort.Strings(candidates.paths)
	return candidates.paths
}

// addRootMarkdown includes root-level Markdown posts without recursively
// walking the entire repository.
func (c *triagePostCandidates) addRootMarkdown() {
	entries, err := os.ReadDir(c.siteRoot)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if c.full() {
			return
		}
		if entry.Type().IsRegular() && !strings.HasPrefix(entry.Name(), ".") &&
			!triageIsRepositoryMeta(entry.Name()) && triageIsMarkdown(entry.Name()) {
			c.add(filepath.Join(c.siteRoot, entry.Name()))
		}
	}
}

// walkContentFolder adds Markdown files below one content folder. Symlinked
// folders and files, hidden and generated directories, and deep nesting are
// skipped. Missing or unreadable content folders never block triage.
func (c *triagePostCandidates) walkContentFolder(base string) {
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return
	}
	err = filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if c.full() {
			return filepath.SkipAll
		}
		if entry.IsDir() {
			if path != base && triageSkipContentDir(base, path, entry.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeSymlink == 0 && !strings.HasPrefix(entry.Name(), ".") && triageIsMarkdown(entry.Name()) {
			c.add(path)
		}
		return nil
	})
	if err != nil && !errors.Is(err, filepath.SkipAll) {
		return // An unreadable content tree should not prevent triage.
	}
}

func triageSkipContentDir(base, path, name string) bool {
	if triageExcludedDirSet[name] || strings.HasPrefix(name, ".") {
		return true
	}
	rel, err := filepath.Rel(base, path)
	if err != nil {
		return true
	}
	return strings.Count(filepath.ToSlash(rel), "/") >= triageMaxPostNestedLevels
}
