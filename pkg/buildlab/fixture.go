package buildlab

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// FixtureConfig controls the bounded, deterministic fixture generator.
type FixtureConfig struct {
	Seed               int64   `json:"seed"`
	Posts              int     `json:"posts"`
	Feeds              int     `json:"feeds"`
	Tags               int     `json:"tags"`
	Wikilinks          int     `json:"wikilinks"`
	Embeds             int     `json:"embeds"`
	WikilinkDensity    float64 `json:"wikilink_density,omitempty"`
	EmbedDensity       float64 `json:"embed_density,omitempty"`
	DependencyDepth    int     `json:"dependency_depth"`
	Assets             int     `json:"assets"`
	TemplateVariations int     `json:"template_variations"`
}
type FixtureState struct {
	Seed       int64         `json:"seed"`
	Config     FixtureConfig `json:"config"`
	Operations []Operation   `json:"operations"`
}

// Apply applies the generated mutation sequence to root.
func (s FixtureState) Apply(root string) error {
	return (Scenario{ID: "generated", Version: "1", Seed: s.Seed, Operations: s.Operations}).Apply(root)
}

// GenerateFixture creates a small site fixture and returns the state used to
// create it. The same seed and parameters produce identical bytes.
func GenerateFixture(root string, cfg FixtureConfig) (FixtureState, error) {
	if err := validateFixtureConfig(cfg); err != nil {
		return FixtureState{}, err
	}
	//nolint:gosec // A seeded PRNG is required for reproducible fixture bytes.
	r := rand.New(rand.NewSource(cfg.Seed))
	state := FixtureState{Seed: cfg.Seed, Config: cfg}
	write := fixtureWriter(root)
	if err := writePosts(write, cfg, r); err != nil {
		return state, err
	}
	if err := write("markata-go.toml", generatedConfig(cfg)); err != nil {
		return state, err
	}
	if err := writeFeedsAndTags(write, cfg); err != nil {
		return state, err
	}
	if err := writeAssetsAndTemplates(write, cfg, r); err != nil {
		return state, err
	}
	return state, nil
}

func validateFixtureConfig(cfg FixtureConfig) error {
	if cfg.Posts < 0 || cfg.Feeds < 0 || cfg.Tags < 0 || cfg.Wikilinks < 0 || cfg.Embeds < 0 || cfg.WikilinkDensity < 0 || cfg.WikilinkDensity > 1 || cfg.EmbedDensity < 0 || cfg.EmbedDensity > 1 || cfg.DependencyDepth < 0 || cfg.Assets < 0 || cfg.TemplateVariations < 0 {
		return fmt.Errorf("fixture counts must be non-negative")
	}
	return nil
}

type fixtureFileWriter func(name, data string) error

func fixtureWriter(root string) fixtureFileWriter {
	return func(name, data string) error {
		p, err := safePath(root, name)
		if err == nil {
			err = os.MkdirAll(filepath.Dir(p), 0o755)
		}
		if err == nil {
			err = os.WriteFile(p, []byte(data), 0o600)
		}
		return err
	}
}

func writePosts(write fixtureFileWriter, cfg FixtureConfig, r *rand.Rand) error {
	for i := 0; i < cfg.Posts; i++ {
		links := ""
		linkCount := cfg.Wikilinks
		if linkCount == 0 && cfg.WikilinkDensity > 0 && r.Float64() < cfg.WikilinkDensity {
			linkCount = 1
		}
		for j := 0; j < linkCount; j++ {
			links += fmt.Sprintf(" [[post-%d]]", (i+j+1)%maxInt(1, cfg.Posts))
		}
		embeds := ""
		embedCount := cfg.Embeds
		if embedCount == 0 && cfg.EmbedDensity > 0 && r.Float64() < cfg.EmbedDensity {
			embedCount = 1
		}
		for j := 0; j < embedCount; j++ {
			target := (i + j + 1) % maxInt(1, cfg.Posts)
			embeds += fmt.Sprintf("\n![[post-%d]]", target)
		}
		if e := write(fmt.Sprintf("content/post-%03d.md", i), fmt.Sprintf("---\ntitle: Post %d\n---\n# Post %d\n%s%s\n", i, i, links, embeds)); e != nil {
			return e
		}
	}
	return nil
}

func writeFeedsAndTags(write fixtureFileWriter, cfg FixtureConfig) error {
	for i := 0; i < cfg.Feeds; i++ {
		if e := write(fmt.Sprintf("feeds/feed-%03d.toml", i), fmt.Sprintf("name = \"feed-%d\"\n", i)); e != nil {
			return e
		}
	}
	for i := 0; i < cfg.Tags; i++ {
		if e := write(fmt.Sprintf("tags/tag-%03d.txt", i), fmt.Sprintf("tag-%d\n", i)); e != nil {
			return e
		}
	}
	return nil
}

func writeAssetsAndTemplates(write fixtureFileWriter, cfg FixtureConfig, r *rand.Rand) error {
	for i := 0; i < cfg.Assets; i++ {
		if e := write(fmt.Sprintf("assets/asset-%03d.bin", i), strconv.Itoa(r.Int())); e != nil {
			return e
		}
	}
	for i := 0; i < cfg.DependencyDepth; i++ {
		if e := write(fmt.Sprintf("templates/part-%03d.html", i), fmt.Sprintf("part-%d\n", i)); e != nil {
			return e
		}
	}
	for i := 0; i < cfg.TemplateVariations; i++ {
		if e := write(fmt.Sprintf("templates/variant-%03d.html", i), strings.Repeat("template\n", i+1)); e != nil {
			return e
		}
	}
	return nil
}
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// GeneratedMutationScenario returns a deterministic stateful sequence. It
// includes a priming build and one incremental checkpoint after each mutation.
// Each operation is safe to apply in order to a fixture produced by
// GenerateFixture.
func GeneratedMutationScenario(cfg FixtureConfig, count int) FixtureState {
	//nolint:gosec // A seeded PRNG is required for reproducible mutations.
	r := rand.New(rand.NewSource(cfg.Seed))
	s := FixtureState{Seed: cfg.Seed, Config: cfg}
	if cfg.Posts <= 0 || count <= 0 {
		return s
	}
	s.Operations = append(s.Operations, Operation{Type: OpBuild})
	current := make([]string, cfg.Posts)
	for i := range current {
		current[i] = fmt.Sprintf("# Post %d", i)
	}
	for i := 0; i < count; i++ {
		n := r.Intn(cfg.Posts)
		p := fmt.Sprintf("content/post-%03d.md", n)
		old := current[n]
		newValue := fmt.Sprintf("# Post %d mutation-%d", n, i)
		s.Operations = append(s.Operations, Operation{Type: OpReplaceExact, Path: p, Old: old, New: newValue})
		current[n] = newValue
		s.Operations = append(s.Operations, Operation{Type: OpBuild})
	}
	return s
}

func generatedConfig(_ FixtureConfig) string {
	return `[markata-go]
title = "Generated Build Lab Fixture"
license = false
output_dir = "output"

[markata-go.glob]
patterns = ["content/**/*.md"]
use_gitignore = false

[markata-go.search]
enabled = false

[markata-go.tailwind]
include = false
build = false
`
}

// CopyFixture recursively copies regular files and symlinks without following
// links. Existing destination content is replaced, but source is never changed.
// Regular-file modification times are preserved so cache decisions see the same
// fixture state in every clean comparison workspace.
func CopyFixture(src, dst string) error {
	if filepath.Clean(src) == filepath.Clean(dst) {
		return fmt.Errorf("source and destination are identical")
	}
	sourceInfo, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("inspect source: %w", err)
	}
	if sourceInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("source is a symlink: %q", src)
	}
	if !sourceInfo.IsDir() {
		return fmt.Errorf("source is not a directory: %q", src)
	}
	if err := validateFixtureCopyPaths(src, dst); err != nil {
		return err
	}
	if info, err := os.Lstat(dst); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("destination is a symlink: %q", dst)
		}
		if !info.IsDir() {
			return fmt.Errorf("destination is not a directory: %q", dst)
		}
		if err := os.RemoveAll(dst); err != nil {
			return fmt.Errorf("clear destination: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect destination: %w", err)
	}
	return copyDir(src, dst, nil)
}

func copyDir(src, dst string, excluded []string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, e := filepath.Rel(src, path)
		if e != nil {
			return e
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		if shouldExcludeFixturePath(rel, excluded) || (excluded != nil && isBuildMetadataPath(rel)) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.Mode()&os.ModeSymlink != 0 {
			v, e := os.Readlink(path)
			if e == nil {
				e = validateFixtureSymlink(src, path, v)
			}
			if e == nil {
				v, e = rewriteFixtureSymlink(src, path, dst, rel, v)
			}
			if e == nil {
				e = os.MkdirAll(filepath.Dir(target), 0o755)
			}
			if e == nil {
				e = os.Symlink(v, target)
			}
			return e
		}
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		b, e := os.ReadFile(path)
		if e == nil {
			e = os.MkdirAll(filepath.Dir(target), 0o755)
		}
		if e == nil {
			e = os.WriteFile(target, b, info.Mode().Perm())
		}
		if e == nil {
			e = os.Chtimes(target, info.ModTime(), info.ModTime())
		}
		return e
	})
}

// validateFixtureCopyPaths rejects source/destination paths that refer to the
// same tree, including aliases through symlinked parents. Without this check,
// replacing an existing destination could delete the source, or copying into
// the source could recursively copy the destination back into itself.
func validateFixtureCopyPaths(src, dst string) error {
	canonicalSource, err := canonicalFixturePath(src)
	if err != nil {
		return fmt.Errorf("canonicalize fixture source: %w", err)
	}
	canonicalDestination, err := canonicalFixturePath(dst)
	if err != nil {
		return fmt.Errorf("canonicalize fixture destination: %w", err)
	}
	if fixturePathsOverlap(canonicalSource, canonicalDestination) {
		return fmt.Errorf("fixture source and destination overlap: %q and %q", src, dst)
	}
	return nil
}

func fixturePathsOverlap(first, second string) bool {
	return fixturePathWithin(first, second) || fixturePathWithin(second, first)
}

func fixturePathWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func shouldExcludeFixturePath(path string, excluded []string) bool {
	cleanPath := filepath.Clean(filepath.FromSlash(path))
	for _, excludedPath := range excluded {
		cleanExcluded := filepath.Clean(filepath.FromSlash(excludedPath))
		if cleanExcluded == "." || cleanExcluded == "" {
			continue
		}
		// Root build-state directories (for example output and cache) are
		// excluded only at the fixture root. A content file named
		// content/output/example.md is valid source input and must not be
		// mistaken for the site's generated output tree. Explicit nested
		// exclusions, such as assets/vendor, still match their descendants.
		if filepath.Dir(cleanExcluded) == "." {
			firstPathPart := cleanPath
			if separator := string(filepath.Separator); strings.Contains(cleanPath, separator) {
				firstPathPart = strings.SplitN(cleanPath, separator, 2)[0]
			}
			if firstPathPart != cleanExcluded {
				continue
			}
		}
		if cleanPath == cleanExcluded || strings.HasPrefix(cleanPath, cleanExcluded+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func validateFixtureSymlink(root, path, target string) error {
	root, err := canonicalFixturePath(root)
	if err != nil {
		return err
	}
	resolved, err := resolveFixtureSymlink(path, target)
	if err != nil {
		return err
	}
	resolved, err = canonicalFixturePath(resolved)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("fixture symlink %q escapes fixture", path)
	}
	return nil
}

func rewriteFixtureSymlink(src, path, dst, relativePath, target string) (string, error) {
	if !filepath.IsAbs(target) {
		return target, nil
	}
	root, err := canonicalFixturePath(src)
	if err != nil {
		return "", err
	}
	resolved, err := resolveFixtureSymlink(path, target)
	if err != nil {
		return "", err
	}
	resolved, err = canonicalFixturePath(resolved)
	if err != nil {
		return "", err
	}
	relativeTarget, err := filepath.Rel(root, resolved)
	if err != nil || relativeTarget == ".." || strings.HasPrefix(relativeTarget, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("fixture symlink %q escapes fixture", path)
	}
	linkPath := filepath.Join(dst, relativePath)
	return filepath.Rel(filepath.Dir(linkPath), filepath.Join(dst, relativeTarget))
}

func resolveFixtureSymlink(path, target string) (string, error) {
	resolved := target
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(filepath.Dir(path), resolved)
	}
	return filepath.Abs(resolved)
}

// canonicalFixturePath resolves the existing portion of path before appending
// any missing components. This keeps containment checks correct when a
// platform exposes the same directory through multiple path spellings, such
// as /var and /private/var on macOS or short and long paths on Windows.
func canonicalFixturePath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	missing := make([]string, 0)
	current := abs
	for {
		resolved, evalErr := filepath.EvalSymlinks(current)
		if evalErr == nil {
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return filepath.Clean(resolved), nil
		}
		if !os.IsNotExist(evalErr) {
			return "", evalErr
		}
		if info, statErr := os.Lstat(current); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("path contains unresolved symlink %q", current)
		} else if statErr != nil && !os.IsNotExist(statErr) {
			return "", statErr
		}
		parent := filepath.Dir(current)
		if parent == current {
			return abs, nil
		}
		missing = append(missing, filepath.Base(current))
		current = parent
	}
}
