// Package fontpacks implements Markata's catalog-driven typography system.
//
// Normal builds only read YAML manifests and copy already-built WOFF2 files;
// font processing tools are intentionally outside this package's build path.
package fontpacks

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"gopkg.in/yaml.v3"
)

var ErrCatalogNotFound = errors.New("font pack catalog not found")

type Catalog struct {
	Schema         string                   `yaml:"schema"`
	Version        int                      `yaml:"version"`
	Catalog        CatalogPaths             `yaml:"catalog"`
	SystemStacks   map[string]SystemStack   `yaml:"system_stacks"`
	SubsetProfiles map[string]SubsetProfile `yaml:"subset_profiles"`
	FontSources    map[string]FontSource    `yaml:"font_sources"`
	FontPacks      map[string]FontPack      `yaml:"fontpacks"`
	Aliases        map[string]string        `yaml:"aliases"`
}

// CatalogSource keeps a catalog together with the filesystem that owns the
// paths referenced by its manifests. Relative asset paths therefore remain
// relative to the catalog, whether the source is embedded or user-provided.
type CatalogSource struct {
	Catalog *Catalog
	FS      fs.FS
	Root    string
	LockFS  fs.FS
	Lock    string
	Builtin bool
	// ContentDigest identifies immutable bundled catalog/lock/manifest metadata.
	ContentDigest string
}

type CatalogPaths struct {
	ContentVersion   string   `yaml:"content_version"`
	Lockfile         string   `yaml:"lockfile"`
	BundledAssetRoot string   `yaml:"bundled_asset_root"`
	ProjectAssetRoot string   `yaml:"project_asset_root"`
	OutputAssetRoot  string   `yaml:"output_asset_root"`
	ResolutionOrder  []string `yaml:"resolution_order"`
}

type SystemStack struct {
	CSS string `yaml:"css"`
}
type SubsetProfile struct {
	Unicode     []string `yaml:"unicode"`
	Passthrough bool     `yaml:"passthrough"`
}
type FontSource struct {
	Provider string `yaml:"provider"`
	Family   string `yaml:"family"`
}
type FontPack struct {
	Name        string          `yaml:"name"`
	Description string          `yaml:"description"`
	Performance Performance     `yaml:"performance"`
	Roles       map[string]Role `yaml:"roles"`
}
type Performance struct {
	Class             string `yaml:"class"`
	ExpectedFontBytes int64  `yaml:"expected_font_bytes"`
}
type Role struct {
	Stack       string  `yaml:"stack"`
	Source      string  `yaml:"source"`
	Tier        string  `yaml:"tier"`
	Fallback    string  `yaml:"fallback"`
	Weight      float64 `yaml:"weight"`
	Style       string  `yaml:"style"`
	Size        string  `yaml:"size"`
	OpticalSize float64 `yaml:"optical_size"`
}

// Manifest describes one vendored family and its stable tiers.
type Manifest struct {
	Schema  string          `yaml:"schema"`
	ID      string          `yaml:"id"`
	Family  string          `yaml:"family"`
	Scope   string          `yaml:"scope"`
	Source  ManifestSource  `yaml:"source"`
	License License         `yaml:"license"`
	Faces   map[string]Face `yaml:"faces"`
	Tiers   map[string]Tier `yaml:"tiers"`
}
type ManifestSource struct {
	Provider   string            `yaml:"provider"`
	Repository string            `yaml:"repository"`
	Revision   string            `yaml:"revision"`
	Directory  string            `yaml:"directory"`
	Files      map[string]string `yaml:"files"`
}
type License struct {
	ID        string `yaml:"id"`
	File      string `yaml:"file"`
	Copyright string `yaml:"copyright"`
	SHA256    string `yaml:"sha256"`
}

type Face struct {
	Style      string               `yaml:"style"`
	Variable   bool                 `yaml:"variable"`
	Weight     []float64            `yaml:"weight"`
	Axes       map[string][]float64 `yaml:"axes"`
	SourceFile string               `yaml:"source_file"`
}
type Tier struct {
	File         string   `yaml:"file"`
	Profile      string   `yaml:"profile"`
	SHA256       string   `yaml:"sha256"`
	Bytes        int64    `yaml:"bytes"`
	UnicodeRange []string `yaml:"unicode_range"`
}

// Load reads and validates a markata-fontpacks.yaml file.
func Load(path string) (*Catalog, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: %s", ErrCatalogNotFound, path)
		}
		return nil, err
	}
	var c Catalog
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parse font catalog: %w", err)
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// LoadSource loads a filesystem catalog and resolves its asset root relative
// to the catalog file rather than the process working directory.
func LoadSource(path string) (*CatalogSource, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	c, err := Load(abs)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(abs)
	root := c.Catalog.BundledAssetRoot
	if root == "" {
		root = "."
	}
	assetRoot := root
	if !filepath.IsAbs(assetRoot) {
		assetRoot = filepath.Join(dir, assetRoot)
	}
	assetRoot = filepath.Clean(assetRoot)
	lock := c.Catalog.Lockfile
	if lock == "" {
		lock = "markata-fonts.lock.yaml"
	}
	if !filepath.IsAbs(lock) {
		lock = filepath.Join(dir, lock)
	}
	return &CatalogSource{Catalog: c, FS: os.DirFS(assetRoot), Root: ".", LockFS: os.DirFS(filepath.Dir(lock)), Lock: filepath.Base(lock)}, nil
}

func (c *Catalog) Validate() error {
	if c == nil {
		return errors.New("font catalog is nil")
	}
	if len(c.SystemStacks) == 0 {
		return errors.New("font catalog declares no system_stacks")
	}
	if len(c.FontPacks) == 0 {
		return errors.New("font catalog declares no fontpacks")
	}
	for name, p := range c.FontPacks {
		if p.Performance.Class == "" {
			return fmt.Errorf("font pack %q has no performance class", name)
		}
		for role, r := range p.Roles {
			if r.Stack == "" && r.Source == "" {
				return fmt.Errorf("font pack %q role %q has neither stack nor source", name, role)
			}
			if r.Stack != "" && c.SystemStacks[r.Stack].CSS == "" {
				return fmt.Errorf("font pack %q role %q references missing system stack %q", name, role, r.Stack)
			}
			if r.Source != "" && c.FontSources[r.Source].Family == "" {
				return fmt.Errorf("font pack %q role %q references missing source %q", name, role, r.Source)
			}
		}
	}
	return nil
}

func (c *Catalog) ResolvePack(name string) (string, FontPack, error) {
	if name == "" {
		name = "system"
	}
	seen := map[string]bool{}
	for {
		if seen[name] {
			return "", FontPack{}, fmt.Errorf("font pack alias cycle at %q", name)
		}
		seen[name] = true
		if p, ok := c.FontPacks[name]; ok {
			return name, p, nil
		}
		next, ok := c.Aliases[name]
		if !ok {
			return "", FontPack{}, fmt.Errorf("unknown font pack %q", name)
		}
		name = next
	}
}

// RequiredTiers returns stable tiers needed by the pack and final rendered text.
func (c *Catalog) RequiredTiers(pack FontPack, renderedHTML string) map[string]map[string]bool {
	return requiredTiers(pack, coverageFromString(renderedHTML), compileSubsetProfiles(c.SubsetProfiles), nil)
}

// RequiredTiersForManifest makes optional coverage decisions against the
// tiers that a particular family actually ships. Missing optional subsets use
// the CSS family fallback rather than promoting an unrestricted full face.
func (c *Catalog) RequiredTiersForManifest(pack FontPack, renderedHTML string, manifests map[string]Manifest) map[string]map[string]bool {
	return requiredTiers(pack, coverageFromString(renderedHTML), compileSubsetProfiles(c.SubsetProfiles), manifests)
}

type unicodeInterval struct {
	start rune
	end   rune
}

type compiledSubsetProfile struct {
	passthrough bool
	intervals   []unicodeInterval
}

func compileSubsetProfiles(profiles map[string]SubsetProfile) map[string]compiledSubsetProfile {
	compiled := make(map[string]compiledSubsetProfile, len(profiles))
	for name, profile := range profiles {
		result := compiledSubsetProfile{passthrough: profile.Passthrough}
		for _, value := range profile.Unicode {
			matches := unicodeRangeRE.FindStringSubmatch(strings.TrimSpace(value))
			if len(matches) == 0 {
				continue
			}
			start, err := strconv.ParseInt(matches[1], 16, 32)
			if err != nil {
				continue
			}
			end := start
			if matches[2] != "" {
				end, err = strconv.ParseInt(matches[2], 16, 32)
				if err != nil {
					continue
				}
			}
			result.intervals = append(result.intervals, unicodeInterval{start: rune(start), end: rune(end)})
		}
		compiled[name] = result
	}
	return compiled
}

func inAnyCompiledProfile(profiles map[string]compiledSubsetProfile, tiers map[string]bool, r rune) bool {
	for tier := range tiers {
		if compiledProfileContains(profiles[tier], r) {
			return true
		}
	}
	return false
}

func compiledProfileContains(profile compiledSubsetProfile, r rune) bool {
	if profile.passthrough {
		return false
	}
	for _, interval := range profile.intervals {
		if r >= interval.start && r <= interval.end {
			return true
		}
	}
	return false
}

var unicodeRangeRE = regexp.MustCompile(`(?i)^U\+([0-9A-F]+)(?:-([0-9A-F]+))?$`)

// VisibleText extracts text nodes while excluding markup, attributes, scripts,
// and styles. It is deliberately site-level and never creates a page subset.
func VisibleText(source string) string {
	tokenizer := html.NewTokenizer(strings.NewReader(source))
	var b strings.Builder
	skipElement := ""
	for {
		tokenType := tokenizer.Next()
		switch tokenType {
		case html.TextToken:
			if skipElement == "" {
				b.WriteString(tokenizer.Token().Data)
				b.WriteByte(' ')
			}
		case html.StartTagToken:
			name, _ := tokenizer.TagName()
			if string(name) == "script" || string(name) == "style" {
				skipElement = string(name)
			}
		case html.EndTagToken:
			name, _ := tokenizer.TagName()
			if string(name) == skipElement {
				skipElement = ""
			}
		case html.SelfClosingTagToken, html.CommentToken, html.DoctypeToken:
		case html.ErrorToken:
			if errors.Is(tokenizer.Err(), io.EOF) {
				return b.String()
			}
			return stripTagsRE.ReplaceAllString(source, " ")
		}
	}
}

var stripTagsRE = regexp.MustCompile(`<[^>]*>`)

// AssetSHA256 returns the authoritative full SHA-256 hash for an asset.
func AssetSHA256(path string) (hash string, bytes int64, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", 0, err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), int64(len(b)), nil
}

// AssetSHA256FS is the filesystem equivalent of AssetSHA256.
func AssetSHA256FS(source fs.FS, path string) (hash string, bytes int64, err error) {
	b, err := fs.ReadFile(source, path)
	if err != nil {
		return "", 0, err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), int64(len(b)), nil
}

// SortedKeys makes generated CSS and reports deterministic.
func SortedKeys[T any](m map[string]T) []string {
	r := make([]string, 0, len(m))
	for k := range m {
		r = append(r, k)
	}
	sort.Strings(r)
	return r
}
