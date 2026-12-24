package fontpacks

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type Asset struct {
	Source, Tier, File, URL string
	Bytes                   int64
	SHA256                  string
	UnicodeRange            []string
	Style                   string
	Weight                  []float64
}
type Resolved struct {
	Name        string
	Pack        FontPack
	Packs       map[string]FontPack
	CSS         string
	Assets      []Asset
	Bytes       int64
	fullSources map[string]bool
}

// ResolveOptions controls validation performed while resolving bundled font
// assets. Built-in assets are immutable application artifacts and can skip
// checksum reads during normal builds; custom catalogs must keep validation.
type ResolveOptions struct {
	ValidateChecksums bool
}

const roleStyleProperty = "style"
const fontFullTier = "full"

const managedFontsManifest = ".markata-fonts.json"

// ResolveMany resolves a site pack plus any per-page overrides into one
// reusable stylesheet and one deduplicated asset set. Font binaries remain
// site-level; only the semantic variables vary per page.
func (c *Catalog) ResolveMany(names []string, catalogRoot, renderedHTML string) (*Resolved, error) {
	return c.ResolveManyFS(names, os.DirFS(catalogRoot), ".", renderedHTML)
}

// ResolveManyFS resolves multiple packs from a portable filesystem source.
func (c *Catalog) ResolveManyFS(names []string, assetFS fs.FS, assetRoot, renderedHTML string) (*Resolved, error) {
	return c.ResolveManyFSWithOptions(names, assetFS, assetRoot, renderedHTML, ResolveOptions{ValidateChecksums: true})
}

// ResolveManyFSWithOptions resolves packs with explicit asset validation.
func (c *Catalog) ResolveManyFSWithOptions(names []string, assetFS fs.FS, assetRoot, renderedHTML string, options ResolveOptions) (*Resolved, error) {
	return c.ResolveManyFSWithCoverage(names, assetFS, assetRoot, coverageFromString(renderedHTML), options)
}

// ResolveManyFSWithCoverage resolves packs using previously collected immutable
// coverage. Manifests and validated asset metadata are shared only within this
// call, so mutable custom sources are always revalidated on subsequent calls.
func (c *Catalog) ResolveManyFSWithCoverage(names []string, assetFS fs.FS, assetRoot string, coverage Coverage, options ResolveOptions) (*Resolved, error) {
	if len(names) == 0 {
		names = []string{"system"}
	}
	result := &Resolved{Packs: map[string]FontPack{}}
	fullSources := map[string]map[string]bool{}
	resolver := newCoverageResolver(c, assetFS, assetRoot, coverage, options.ValidateChecksums)
	seen := map[string]bool{}
	for _, name := range names {
		resolved, err := resolver.resolve(name)
		if err != nil {
			return nil, err
		}
		result.Packs[resolved.Name] = resolved.Pack
		if len(resolved.fullSources) > 0 {
			fullSources[resolved.Name] = resolved.fullSources
		}
		if result.Name == "" {
			result.Name, result.Pack = resolved.Name, resolved.Pack
		}
		for i := range resolved.Assets {
			asset := resolved.Assets[i]
			key := asset.Source + "\x00" + asset.Tier
			if seen[key] {
				continue
			}
			seen[key] = true
			result.Assets = append(result.Assets, asset)
			result.Bytes += asset.Bytes
		}
	}
	result.CSS = c.cssForPacks(result.Packs, result.Assets, fullSources)
	return result, nil
}

// Resolve builds deterministic CSS and the asset copy plan. catalogRoot is the
// directory containing family directories with manifest.yaml files.
func (c *Catalog) Resolve(name, catalogRoot, outputDir, renderedHTML string) (*Resolved, error) {
	_ = outputDir // retained for API compatibility; output is written by Copy.
	return c.ResolveFS(name, os.DirFS(catalogRoot), ".", renderedHTML)
}

// ResolveFS resolves manifests and assets from an fs.FS. The filesystem is
// rooted at the catalog's asset directory, so all catalog paths are portable.
func (c *Catalog) ResolveFS(name string, assetFS fs.FS, assetRoot, renderedHTML string) (*Resolved, error) {
	resolver := newCoverageResolver(c, assetFS, assetRoot, coverageFromString(renderedHTML), true)
	resolved, err := resolver.resolve(name)
	if err != nil {
		return nil, err
	}
	resolved.CSS = c.css(resolved.Name, resolved.Pack, resolved.Assets, resolved.fullSources)
	return resolved, nil
}

type coverageResolver struct {
	catalog           *Catalog
	assetFS           fs.FS
	assetRoot         string
	coverage          Coverage
	profiles          map[string]compiledSubsetProfile
	validateChecksums bool
	manifests         map[string]Manifest
	assets            map[string]Asset
}

func newCoverageResolver(c *Catalog, assetFS fs.FS, root string, coverage Coverage, validateChecksums bool) *coverageResolver {
	return &coverageResolver{
		catalog: c, assetFS: assetFS, assetRoot: root, coverage: coverage,
		profiles: compileSubsetProfiles(c.SubsetProfiles), validateChecksums: validateChecksums,
		manifests: map[string]Manifest{}, assets: map[string]Asset{},
	}
}

func (resolver *coverageResolver) resolve(name string) (*Resolved, error) {
	c := resolver.catalog
	resolvedName, pack, err := c.ResolvePack(name)
	if err != nil {
		return nil, err
	}
	r := &Resolved{Name: resolvedName, Pack: pack}
	for source := range baseTiers(pack) {
		if _, ok := resolver.manifests[source]; ok {
			continue
		}
		manifestPath := filepath.ToSlash(filepath.Join(resolver.assetRoot, source, "manifest.yaml"))
		data, err := fs.ReadFile(resolver.assetFS, manifestPath)
		if err != nil {
			return nil, fmt.Errorf("font source %q requires %s: %w", source, manifestPath, err)
		}
		var manifest Manifest
		if err := yamlUnmarshal(data, &manifest); err != nil {
			return nil, fmt.Errorf("parse font manifest %q: %w", source, err)
		}
		resolver.manifests[source] = manifest
	}
	if err := ValidateRoleCapabilities(c, map[string]FontPack{resolvedName: pack}, resolver.manifests); err != nil {
		return nil, err
	}
	required := requiredTiers(pack, resolver.coverage, resolver.profiles, resolver.manifests)
	r.fullSources = map[string]bool{}
	for _, source := range SortedKeys(required) {
		manifest := resolver.manifests[source]
		for _, tier := range SortedKeys(required[source]) {
			if tier == fontFullTier {
				r.fullSources[source] = true
			}
			key := source + "\x00" + tier
			if asset, ok := resolver.assets[key]; ok {
				r.Assets = append(r.Assets, asset)
				r.Bytes += asset.Bytes
				continue
			}
			entry, ok := manifest.Tiers[tier]
			if !ok {
				return nil, fmt.Errorf("font source %q has no required tier %q", source, tier)
			}
			path := filepath.ToSlash(filepath.Join(resolver.assetRoot, source, entry.File))
			info, err := fs.Stat(resolver.assetFS, path)
			if err != nil {
				return nil, fmt.Errorf("font tier %q for %s is missing: %w", tier, source, err)
			}
			if entry.Profile != "" && entry.Profile != tier {
				return nil, fmt.Errorf("font tier %q for %s declares profile %q", tier, source, entry.Profile)
			}
			if resolver.validateChecksums && entry.SHA256 != "" {
				hash, _, hashErr := AssetSHA256FS(resolver.assetFS, path)
				if hashErr != nil || entry.SHA256 != hash {
					return nil, fmt.Errorf("font tier %q for %s has checksum %q, want %s", tier, source, hash, entry.SHA256)
				}
			}
			face := manifest.Faces["normal"]
			asset := Asset{Source: source, Tier: tier, File: entry.File, URL: "/assets/fonts/" + filepath.ToSlash(entry.File), Bytes: info.Size(), SHA256: entry.SHA256, UnicodeRange: entry.UnicodeRange, Style: face.Style, Weight: face.Weight}
			resolver.assets[key] = asset
			r.Assets = append(r.Assets, asset)
			r.Bytes += info.Size()
		}
	}
	return r, nil
}

func yamlUnmarshal(data []byte, v any) error { return yaml.Unmarshal(data, v) }

func (c *Catalog) css(packName string, pack FontPack, assets []Asset, fullSources map[string]bool) string {
	var b strings.Builder
	b.WriteString("/* Markata font pack: ")
	b.WriteString(pack.Name)
	b.WriteString(" */\n")
	for i := range assets {
		a := assets[i]
		family := c.assetFamily(a, packName)
		b.WriteString("@font-face {\n  font-family: ")
		b.WriteString(cssQuote(family))
		b.WriteString(";\n  src: url('")
		b.WriteString(a.URL)
		b.WriteString("') format('woff2');\n  font-display: swap;\n")
		if a.Style != "" {
			b.WriteString("  font-style: ")
			b.WriteString(a.Style)
			b.WriteString(";\n")
		}
		if len(a.Weight) == 2 {
			b.WriteString(fmt.Sprintf("  font-weight: %g %g;\n", a.Weight[0], a.Weight[1]))
		} else if len(a.Weight) == 1 {
			b.WriteString(fmt.Sprintf("  font-weight: %g;\n", a.Weight[0]))
		}
		if len(a.UnicodeRange) > 0 {
			b.WriteString("  unicode-range: ")
			b.WriteString(strings.Join(a.UnicodeRange, ", "))
			b.WriteString(";\n")
		}
		b.WriteString("}\n")
	}
	b.WriteString(rolesCSS(c, packName, pack, fullSources))
	return b.String()
}

func (c *Catalog) cssForPacks(packs map[string]FontPack, assets []Asset, fullSources map[string]map[string]bool) string {
	var b strings.Builder
	b.WriteString("/* Markata font packs */\n")
	for i := range assets {
		a := assets[i]
		family := c.assetFamily(a, "")
		if a.Tier == fontFullTier {
			// Full faces have no unicode-range and would otherwise compete with
			// every smaller face sharing their family. Give each explicit full
			// pack its own family so only that pack can request the unrestricted
			// asset.
			for _, name := range SortedKeys(packs) {
				if !fullSources[name][a.Source] {
					continue
				}
				c.writeFace(&b, a, packFullFamily(c, name, a.Source))
			}
			continue
		}
		c.writeFace(&b, a, family)
	}
	for _, name := range SortedKeys(packs) {
		b.WriteString("[data-fontpack=\"")
		b.WriteString(name)
		b.WriteString("\"] {\n")
		b.WriteString(roleDeclarations(c, name, packs[name], fullSources[name]))
		b.WriteString("}\n")
	}
	writeLayeredRoleRules(&b, roleRulesForPacks(packs))
	return b.String()
}

func (c *Catalog) assetFamily(asset Asset, packName string) string {
	source, ok := c.FontSources[asset.Source]
	if !ok {
		return ""
	}
	if asset.Tier == fontFullTier && packName != "" {
		return packFullFamily(c, packName, asset.Source)
	}
	return source.Family
}

func packFullFamily(c *Catalog, packName, sourceName string) string {
	source := c.FontSources[sourceName]
	return source.Family + " [Markata " + packName + " full]"
}

func (c *Catalog) writeFace(b *strings.Builder, a Asset, family string) {
	b.WriteString("@font-face {\n  font-family: ")
	b.WriteString(cssQuote(family))
	b.WriteString(";\n  src: url('")
	b.WriteString(a.URL)
	b.WriteString("') format('woff2');\n  font-display: swap;\n")
	if a.Style != "" {
		b.WriteString("  font-style: ")
		b.WriteString(a.Style)
		b.WriteString(";\n")
	}
	if len(a.Weight) == 2 {
		fmt.Fprintf(b, "  font-weight: %g %g;\n", a.Weight[0], a.Weight[1])
	} else if len(a.Weight) == 1 {
		fmt.Fprintf(b, "  font-weight: %g;\n", a.Weight[0])
	}
	if len(a.UnicodeRange) > 0 {
		b.WriteString("  unicode-range: ")
		b.WriteString(strings.Join(a.UnicodeRange, ", "))
		b.WriteString(";\n")
	}
	b.WriteString("}\n")
}

// writeLayeredRoleRules emits element role rules inside @layer base so that
// component styles (TOC titles, feed navigation labels, controls) can keep
// their UI typography while ordinary headings and prose still receive the
// pack's fonts. Unlayered rules would beat every layered component rule.
func writeLayeredRoleRules(b *strings.Builder, rules string) {
	if rules == "" {
		return
	}
	b.WriteString("@layer base {\n")
	b.WriteString(rules)
	b.WriteString("}\n")
}

func rolesCSS(c *Catalog, packName string, pack FontPack, fullSources map[string]bool) string {
	var b strings.Builder
	b.WriteString(":root {\n")
	b.WriteString(roleDeclarations(c, packName, pack, fullSources))
	b.WriteString("}\n")
	writeLayeredRoleRules(&b, roleRulesForPack(pack))
	return b.String()
}

func roleDeclarations(c *Catalog, packName string, pack FontPack, fullSources map[string]bool) string {
	var b strings.Builder
	for _, role := range SortedKeys(pack.Roles) {
		r := pack.Roles[role]
		value := ""
		if r.Stack != "" {
			value = c.SystemStacks[r.Stack].CSS
		} else if src, ok := c.FontSources[r.Source]; ok {
			family := src.Family
			if fullSources[r.Source] {
				family = packFullFamily(c, packName, r.Source)
			}
			value = cssQuote(family) + ", " + fallback(c, r.Fallback)
		}
		if value != "" {
			b.WriteString("  --font-")
			b.WriteString(role)
			b.WriteString(": ")
			b.WriteString(value)
			b.WriteString(";\n")
		}
		if r.Weight != 0 {
			writeRoleProperty(&b, role, "weight", fmt.Sprintf("%g", r.Weight))
		}
		if r.Style != "" {
			writeRoleProperty(&b, role, roleStyleProperty, r.Style)
		}
		if r.Size != "" {
			writeRoleProperty(&b, role, "size", r.Size)
		}
		if r.OpticalSize != 0 {
			writeRoleProperty(&b, role, "variation", fmt.Sprintf(`"opsz" %g`, r.OpticalSize))
		}
	}
	if _, ok := pack.Roles["code"]; ok {
		// Shared component CSS still uses the historical --font-mono token for
		// kbd and small interface labels. Keep it aligned with the active pack's
		// code role so a system stack does not select an unrelated bundled face.
		b.WriteString("  --font-mono: var(--font-code);\n")
	}
	return b.String()
}

func writeRoleProperty(b *strings.Builder, role, property, value string) {
	b.WriteString("  --font-")
	b.WriteString(role)
	b.WriteByte('-')
	b.WriteString(property)
	b.WriteString(": ")
	b.WriteString(value)
	b.WriteString(";\n")
}

func roleRulesForPack(pack FontPack) string {
	var b strings.Builder
	writeRoleRule(&b, "body", "body", pack)
	writeRoleRule(&b, "h1", headingRole(pack), pack)
	writeRoleRule(&b, "h2, h3, h4, h5, h6", "heading", pack)
	writeRoleRule(&b, "code, pre, kbd, samp", "code", pack)
	writeRoleRule(&b, ".lead", "lead", pack)
	writeRoleRule(&b, "blockquote, .quote", "quote", pack)
	writeRoleRule(&b, ".caption, figcaption", "caption", pack)
	return b.String()
}

func roleRulesForPacks(packs map[string]FontPack) string {
	var b strings.Builder
	for _, name := range SortedKeys(packs) {
		prefix := `[data-fontpack="` + name + `"] `
		writeRoleRuleForPack(&b, prefix+"body", "body", "", packs[name])
		writeRoleRuleForPack(&b, prefix+"h1", headingRole(packs[name]), "", packs[name])
		writeRoleRuleForPack(&b, prefix+"h2, "+prefix+"h3, "+prefix+"h4, "+prefix+"h5, "+prefix+"h6", "heading", "", packs[name])
		writeRoleRuleForPack(&b, prefix+"code, "+prefix+"pre, "+prefix+"kbd, "+prefix+"samp", "code", "", packs[name])
		writeRoleRuleForPack(&b, prefix+".lead", "lead", "body", packs[name])
		writeRoleRuleForPack(&b, prefix+"blockquote, "+prefix+".quote", "quote", "body", packs[name])
		writeRoleRuleForPack(&b, prefix+".caption, "+prefix+"figcaption", "caption", "body", packs[name])
	}
	return b.String()
}

func headingRole(pack FontPack) string {
	return firstRole(pack, "display", "heading")
}

func writeRoleRuleForPack(b *strings.Builder, selector, role, fallback string, pack FontPack) {
	if _, ok := pack.Roles[role]; !ok {
		if fallback == "" {
			return
		}
		if _, ok := pack.Roles[fallback]; !ok {
			return
		}
		role = fallback
	}
	// Resolve fallback at the role level, not independently for each
	// property. An existing specialized role must not inherit optional body
	// properties that it omitted; an absent role uses the fallback role in its
	// entirety.
	fallback = ""
	props := make([]string, 0, 5)
	if roleValue(pack, role) {
		props = append(props, "font-family: "+roleVar(role, fallback))
	}
	for _, property := range []string{"weight", roleStyleProperty, "size", "variation"} {
		if roleHasProperty(pack, role, property) {
			cssProperty := "font-" + property
			if property == "variation" {
				cssProperty = "font-variation-settings"
			}
			props = append(props, cssProperty+": "+rolePropertyVar(role, fallback, property))
		}
	}
	if len(props) == 0 {
		return
	}
	b.WriteString(selector + " {\n")
	for _, prop := range props {
		b.WriteString("  " + prop + ";\n")
	}
	b.WriteString("}\n")
}

func roleVar(role, fallback string) string {
	value := "var(--font-" + role + ")"
	if fallback != "" {
		value = "var(--font-" + role + ", var(--font-" + fallback + "))"
	}
	return value
}

func rolePropertyVar(role, fallback, property string) string {
	value := "var(--font-" + role + "-" + property + ")"
	if fallback != "" {
		value = "var(--font-" + role + "-" + property + ", var(--font-" + fallback + "-" + property + "))"
	}
	return value
}

func roleHasProperty(pack FontPack, role, property string) bool {
	r, ok := pack.Roles[role]
	if !ok {
		return false
	}
	switch property {
	case "weight":
		return r.Weight != 0
	case roleStyleProperty:
		return r.Style != ""
	case "size":
		return r.Size != ""
	case "variation":
		return r.OpticalSize != 0
	default:
		return false
	}
}

func firstRole(pack FontPack, preferred, fallback string) string {
	if _, ok := pack.Roles[preferred]; ok {
		return preferred
	}
	return fallback
}

func writeRoleRule(b *strings.Builder, selector, role string, pack FontPack) {
	writeRoleRuleForPack(b, selector, role, "", pack)
}

func roleValue(pack FontPack, role string) bool {
	r, ok := pack.Roles[role]
	if !ok {
		return false
	}
	return r.Source != "" || r.Stack != ""
}
func fallback(c *Catalog, name string) string {
	if s, ok := c.SystemStacks[name]; ok {
		return s.CSS
	}
	switch name {
	case "handwriting":
		return "cursive"
	case "serif":
		return "ui-serif, Georgia, serif"
	case "mono":
		return "ui-monospace, monospace"
	}
	if s, ok := c.SystemStacks["sans"]; ok {
		return s.CSS
	}
	return "system-ui, sans-serif"
}
func cssQuote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"` }

// Copy writes only selected assets and the shared font stylesheet.
func (r *Resolved) Copy(catalogRoot, outputDir string) error {
	return r.CopyFS(os.DirFS(catalogRoot), ".", outputDir)
}

// CopyFS copies selected assets from a portable filesystem source and records
// which files Markata owns. Previous Markata-managed files are removed before
// the new selection is written; unrelated user files are preserved.
func (r *Resolved) CopyFS(assetFS fs.FS, assetRoot, outputDir string) error {
	if err := os.MkdirAll(filepath.Join(outputDir, "assets", "fonts"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(outputDir, "css"), 0o755); err != nil {
		return err
	}
	for i := range r.Assets {
		a := r.Assets[i]
		name := filepath.Base(a.File)
		src := filepath.ToSlash(filepath.Join(assetRoot, a.Source, a.File))
		data, err := fs.ReadFile(assetFS, src)
		if err != nil {
			return err
		}
		// Generated web asset must remain world-readable for static hosting.
		if err := writePublicFile(filepath.Join(outputDir, "assets", "fonts", name), data); err != nil {
			return err
		}
	}
	if err := updateManagedFonts(outputDir, r.Assets); err != nil {
		return err
	}
	// Generated web asset must remain world-readable for static hosting.
	return writePublicFile(filepath.Join(outputDir, "css", "fonts.css"), []byte(r.CSS))
}

func writePublicFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".markata-write-")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

type managedFonts struct {
	Files []string `json:"files"`
}

func updateManagedFonts(outputDir string, assets []Asset) error {
	dir := filepath.Join(outputDir, "assets", "fonts")
	manifestPath := filepath.Join(dir, managedFontsManifest)
	var previous managedFonts
	if data, err := os.ReadFile(manifestPath); err == nil {
		if err := json.Unmarshal(data, &previous); err != nil {
			return fmt.Errorf("parse generated font manifest: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	wanted := make(map[string]bool, len(assets))
	for i := range assets {
		asset := assets[i]
		wanted[filepath.Base(asset.File)] = true
	}
	for _, name := range previous.Files {
		name = filepath.Base(name)
		if !wanted[name] && name != managedFontsManifest {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove stale generated font %q: %w", name, err)
			}
		}
	}
	files := make([]string, 0, len(wanted))
	for name := range wanted {
		files = append(files, name)
	}
	sort.Strings(files)
	data, err := json.MarshalIndent(managedFonts{Files: files}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	// Generated web asset must remain world-readable for static hosting.
	return writePublicFile(manifestPath, data)
}

// ManagedFontFiles returns the authoritative list of Markata-generated font
// files in an output directory.
func ManagedFontFiles(outputDir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(outputDir, "assets", "fonts", managedFontsManifest))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var manifest managedFonts
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	sort.Strings(manifest.Files)
	return manifest.Files, nil
}

// RoleFontFamily returns the CSS font-family value for the first role of pack
// that exists, or "" when none do. It matches the --font-<role> declarations.
func (c *Catalog) RoleFontFamily(pack FontPack, roles ...string) (family string, weight float64) {
	for _, role := range roles {
		r, ok := pack.Roles[role]
		if !ok {
			continue
		}
		if r.Stack != "" {
			family = c.SystemStacks[r.Stack].CSS
		} else if src, ok := c.FontSources[r.Source]; ok {
			family = cssQuote(src.Family) + ", " + fallback(c, r.Fallback)
		}
		if family != "" {
			return family, r.Weight
		}
	}
	return "", 0
}
