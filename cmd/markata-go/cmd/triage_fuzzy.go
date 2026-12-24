package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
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
	index, err := fuzzyfinder.Find(options,
		func(i int) string { return triageIntakeOptionLabel(q, options[i]) },
		fuzzyfinder.WithHeader(q.prompt))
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

func triageIsMarkdown(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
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
// Markdown paths up to triageMaxPostCandidates. All reads go through an
// os.Root opened on the site, so no path can resolve outside the site.
type triagePostCandidates struct {
	site  fs.FS
	root  *os.Root
	paths []string
	seen  map[string]bool
}

func (c *triagePostCandidates) full() bool { return len(c.paths) >= triageMaxPostCandidates }

func (c *triagePostCandidates) add(rel string) {
	if len(rel) <= triageMaxPostBytes && !c.seen[rel] {
		c.seen[rel] = true
		c.paths = append(c.paths, rel)
	}
}

func triageMarkdownCandidates(siteRoot string) []string {
	if siteRoot == "" {
		return nil
	}
	root, err := os.OpenRoot(siteRoot)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }() // Read-only listing; a close error changes nothing.
	candidates := &triagePostCandidates{
		site:  root.FS(),
		root:  root,
		paths: make([]string, 0, 256),
		seen:  make(map[string]bool),
	}
	candidates.addRootMarkdown()
	for _, folder := range triageContentRoots {
		if candidates.full() {
			break
		}
		candidates.walkContentFolder(folder)
	}
	sort.Strings(candidates.paths)
	return candidates.paths
}

// addRootMarkdown includes root-level Markdown posts without recursively
// walking the entire repository.
func (c *triagePostCandidates) addRootMarkdown() {
	entries, err := fs.ReadDir(c.site, ".")
	if err != nil {
		return
	}
	for _, entry := range entries {
		if c.full() {
			return
		}
		if entry.Type().IsRegular() && !strings.HasPrefix(entry.Name(), ".") &&
			!triageIsRepositoryMeta(entry.Name()) && triageIsMarkdown(entry.Name()) {
			c.add(entry.Name())
		}
	}
}

// isRealDir reports whether every component of the slash-separated,
// site-relative folder is a directory and none is a symlink. A symlinked
// "src" would otherwise make "src/posts" list another directory's files.
func (c *triagePostCandidates) isRealDir(folder string) bool {
	current := ""
	for _, part := range strings.Split(folder, "/") {
		current = path.Join(current, part)
		info, err := c.root.Lstat(filepath.FromSlash(current))
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return true
}

// walkContentFolder adds Markdown files below one content folder. Symlinked
// folders and files, hidden and generated directories, and deep nesting are
// skipped. Missing or unreadable content folders never block triage.
func (c *triagePostCandidates) walkContentFolder(folder string) {
	if !c.isRealDir(folder) {
		return
	}
	err := fs.WalkDir(c.site, folder, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if c.full() {
			return fs.SkipAll
		}
		if entry.IsDir() {
			if name != folder && triageSkipContentDir(folder, name, entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		// fs.WalkDir never follows symlinks; skip symlinked files as well.
		if entry.Type()&fs.ModeSymlink == 0 && !strings.HasPrefix(entry.Name(), ".") && triageIsMarkdown(entry.Name()) {
			c.add(name)
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.SkipAll) {
		return // An unreadable content tree should not prevent triage.
	}
}

// triageSkipContentDir reports whether to skip a directory below a content
// folder. Both names are slash-separated and relative to the site.
func triageSkipContentDir(folder, name, base string) bool {
	if triageExcludedDirSet[base] || strings.HasPrefix(base, ".") {
		return true
	}
	rel := strings.TrimPrefix(name, folder+"/")
	return strings.Count(rel, "/") >= triageMaxPostNestedLevels
}
