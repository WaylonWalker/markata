package plugins

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	xhtml "golang.org/x/net/html"
)

// idPrefixFixture renders every id generator the standalone renderer has.
const idPrefixFixture = "testdata/id_prefix/components.md"

func readIDPrefixFixture(t *testing.T, path string) string {
	t.Helper()
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(source)
}

func renderWithIDPrefix(t *testing.T, source, prefix string) *StandaloneResult {
	t.Helper()
	result, err := RenderStandalone(source, StandaloneOptions{MermaidMode: mermaidModeGo, IDPrefix: prefix})
	if err != nil {
		t.Fatalf("RenderStandalone(prefix %q) error = %v", prefix, err)
	}
	return result
}

// generatedScripts returns the inline scripts the render plugins emitted.
func generatedScripts(result *StandaloneResult) string {
	var b strings.Builder
	for _, asset := range result.Assets {
		if strings.HasPrefix(asset.ID, "generated") {
			b.WriteString("\n-- " + asset.ID + " --\n" + asset.Content)
		}
	}
	return b.String()
}

func TestValidateIDPrefix(t *testing.T) {
	tests := []struct {
		prefix  string
		wantErr bool
	}{
		{"", false},
		{"n", false},
		{"note-42-", false},
		{"Note_42", false},
		{"42-note", true},
		{"-note", true},
		{"_note", true},
		{"note 42", true},
		{"note:42", true},
		{"note.42", true},
		{`note"><script>`, true},
		{"nöte", true},
	}
	for _, tt := range tests {
		err := ValidateIDPrefix(tt.prefix)
		if (err != nil) != tt.wantErr {
			t.Errorf("ValidateIDPrefix(%q) error = %v, wantErr %v", tt.prefix, err, tt.wantErr)
		}
		if err != nil && !errors.Is(err, ErrInvalidIDPrefix) {
			t.Errorf("ValidateIDPrefix(%q) error %v is not ErrInvalidIDPrefix", tt.prefix, err)
		}
	}
}

func TestRenderStandalone_IDPrefixRejectsInvalidPrefix(t *testing.T) {
	_, err := RenderStandalone("# Title\n", StandaloneOptions{IDPrefix: "1-note"})
	if !errors.Is(err, ErrInvalidIDPrefix) {
		t.Fatalf("error = %v, want ErrInvalidIDPrefix", err)
	}
}

// TestRenderStandalone_IDPrefixOmittedIsUnchanged compares unprefixed output
// with goldens captured before id prefixes existed. Regenerate them only for
// an intended output change: MARKATA_UPDATE_ID_PREFIX_GOLDEN=1 go test -run
// IDPrefixOmittedIsUnchanged ./pkg/plugins/
func TestRenderStandalone_IDPrefixOmittedIsUnchanged(t *testing.T) {
	fixtures, err := filepath.Glob("../../rendering-fixtures/*.md")
	if err != nil {
		t.Fatal(err)
	}
	fixtures = append(fixtures, idPrefixFixture)
	for _, fixture := range fixtures {
		name := strings.TrimSuffix(filepath.Base(fixture), ".md")
		t.Run(name, func(t *testing.T) {
			result := renderWithIDPrefix(t, readIDPrefixFixture(t, fixture), "")
			got := result.HTML + generatedScripts(result)
			golden := filepath.Join("testdata", "id_prefix", "unprefixed", name+".html")
			if os.Getenv("MARKATA_UPDATE_ID_PREFIX_GOLDEN") == "1" {
				if err := os.WriteFile(golden, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("unprefixed output differs from %s; regenerate only for an intended output change. Got:\n%s", golden, got)
			}
		})
	}
}

// pageIDs collects the ids and id references in an HTML fragment.
type pageIDs struct {
	ids  []string
	refs []string // "attribute=value" for each id an element points at
}

var cssURLRef = regexp.MustCompile(`url\(#([^)\s]+)\)`)

func collectPageIDs(t *testing.T, fragment string) pageIDs {
	t.Helper()
	var page pageIDs
	z := xhtml.NewTokenizer(strings.NewReader(fragment))
	for {
		//nolint:exhaustive // only start tags carry attributes
		switch z.Next() {
		case xhtml.ErrorToken:
			return page
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			for _, attr := range z.Token().Attr {
				switch {
				case attr.Key == "id":
					page.ids = append(page.ids, attr.Val)
				case idrefAttributes[attr.Key]:
					for _, ref := range strings.Fields(attr.Val) {
						page.refs = append(page.refs, attr.Key+"="+ref)
					}
				case (attr.Key == "href" || attr.Key == "xlink:href") && strings.HasPrefix(attr.Val, "#") && len(attr.Val) > 1:
					page.refs = append(page.refs, attr.Key+"="+attr.Val[1:])
				}
				for _, match := range cssURLRef.FindAllStringSubmatch(attr.Val, -1) {
					page.refs = append(page.refs, attr.Key+"="+match[1])
				}
			}
		}
	}
}

// scriptIDRefs finds the ids generated init scripts look up.
var scriptIDRefs = regexp.MustCompile(`getElementById\('([^']+)'\)|querySelector(?:All)?\('#([A-Za-z][\w:-]*)`)

func scriptRefs(scripts string) []string {
	matches := scriptIDRefs.FindAllStringSubmatch(scripts, -1)
	refs := make([]string, 0, len(matches))
	for _, match := range matches {
		refs = append(refs, match[1]+match[2])
	}
	return refs
}

// TestRenderStandalone_IDPrefixCombinedDocuments puts several renders on one
// page, as Camp does with notes, and checks that ids stay unique and every
// reference still resolves, including the lookups in generated scripts.
func TestRenderStandalone_IDPrefixCombinedDocuments(t *testing.T) {
	source := readIDPrefixFixture(t, idPrefixFixture)
	prefixes := []string{"note-1-", "note-2-", "Note_3-"}
	var html, scripts strings.Builder
	for _, prefix := range prefixes {
		result := renderWithIDPrefix(t, source, prefix)
		html.WriteString(result.HTML)
		scripts.WriteString(generatedScripts(result))
	}
	page := collectPageIDs(t, html.String())

	unprefixed := renderWithIDPrefix(t, source, "")
	single := collectPageIDs(t, unprefixed.HTML)
	if got, want := len(page.ids), len(prefixes)*len(single.ids); got != want {
		t.Fatalf("combined page has %d ids, want %d (%d per document)", got, want, len(single.ids))
	}
	for _, kind := range []string{"chartjs-", "mermaid-", "md-tab-", "fn:", "fnref:", "setup", "custom-id", "para-id", "story", "described"} {
		found := false
		for _, id := range page.ids {
			if strings.Contains(id, kind) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("fixture no longer exercises %q ids", kind)
		}
	}

	defined := make(map[string]bool, len(page.ids))
	var duplicates []string
	for _, id := range page.ids {
		if defined[id] {
			duplicates = append(duplicates, id)
		}
		defined[id] = true
		if !hasAnyPrefix(id, prefixes) {
			t.Errorf("id %q has no document prefix", id)
		}
	}
	if len(duplicates) > 0 {
		sort.Strings(duplicates)
		t.Errorf("duplicate ids on the combined page: %v", duplicates)
	}

	// The fixture links to #host-anchor and labels by host-label, which no
	// document defines: they must stay as authored for the host page.
	external := map[string]bool{"href=host-anchor": true, "aria-labelledby=host-label": true}
	seenExternal := 0
	for _, ref := range page.refs {
		if external[ref] {
			seenExternal++
			continue
		}
		_, id, _ := strings.Cut(ref, "=")
		if !defined[id] {
			t.Errorf("reference %s does not resolve on the combined page", ref)
		}
	}
	if seenExternal != len(prefixes)*len(external) {
		t.Errorf("host-page references changed: saw %d unprefixed, want %d", seenExternal, len(prefixes)*len(external))
	}

	refs := scriptRefs(scripts.String())
	if len(refs) == 0 {
		t.Fatal("generated scripts reference no ids; the chart init lookup changed")
	}
	for _, ref := range refs {
		if !defined[ref] {
			t.Errorf("generated script looks up %q, which is not on the combined page", ref)
		}
	}
}

// TestRenderStandalone_IDPrefixWithoutPrefixCollides documents why the
// option exists: the same note rendered twice repeats every id.
func TestRenderStandalone_IDPrefixWithoutPrefixCollides(t *testing.T) {
	source := readIDPrefixFixture(t, idPrefixFixture)
	first := renderWithIDPrefix(t, source, "")
	second := renderWithIDPrefix(t, source, "")
	if first.HTML != second.HTML {
		t.Fatal("unprefixed renders of one source must be deterministic")
	}
}

func TestRenderStandalone_IDPrefixPersistentRendererVariesPerDocument(t *testing.T) {
	renderer := NewStandaloneRenderer(StandaloneOptions{MermaidMode: mermaidModeGo, IDPrefix: "base-"})
	source := "## Heading\n\nNote[^1].\n\n[^1]: Text.\n"
	for _, tc := range []struct{ prefix, want string }{
		{"a-", `id="a-heading"`},
		{"b-", `id="b-heading"`},
		{"", `id="heading"`},
	} {
		result, err := renderer.RenderWithIDPrefix(source, tc.prefix)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(result.HTML, tc.want) || !strings.Contains(result.HTML, `href="#`+tc.prefix+`fn:1"`) {
			t.Errorf("prefix %q: want %s and a prefixed footnote link in\n%s", tc.prefix, tc.want, result.HTML)
		}
	}
	result, err := renderer.Render(source)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.HTML, `id="base-heading"`) {
		t.Errorf("Render must use the IDPrefix option:\n%s", result.HTML)
	}
}

func TestRenderArticleHTML_IDPrefixReachesHeadingAnchors(t *testing.T) {
	extensions := DefaultMarkdownExtensionConfig()
	extensions.AnchorEnabled = true
	p := &RenderMarkdownPlugin{md: createMarkdownRenderer("github", false, extensions, false)}
	got, err := p.renderArticleHTML("## Install\n", idPrefixParseOption("doc-")...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `id="doc-install"`) || !strings.Contains(got, `href="#doc-install"`) {
		t.Errorf("heading anchor must point at the prefixed id:\n%s", got)
	}
}

func TestScopeSVGIDs(t *testing.T) {
	svg := `<svg><defs><marker id="arrow"></marker></defs>` +
		`<path marker-end="url(#arrow)"/><use href="#arrow"/><use xlink:href="#arrow"/>` +
		`<path fill="url(#other)"/><text>id=&quot;arrow&quot; url(#arrow)</text></svg>`
	got := scopeSVGIDs(svg, "p-mermaid-1-")
	for _, want := range []string{
		`<marker id="p-mermaid-1-arrow">`, `marker-end="url(#p-mermaid-1-arrow)"`,
		`<use href="#p-mermaid-1-arrow"/>`, `<use xlink:href="#p-mermaid-1-arrow"/>`,
		`fill="url(#other)"`, `<text>id=&quot;arrow&quot; url(#arrow)</text>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("scopeSVGIDs() missing %s in\n%s", want, got)
		}
	}
	if scopeSVGIDs(`<svg><path/></svg>`, "p-") != `<svg><path/></svg>` {
		t.Error("an SVG without ids must be unchanged")
	}
}

// TestRenderStandalone_IDPrefixModelWidgets checks that STL and 3MF model
// widgets add no ids outside the render's namespace, so several notes with
// models can share one page.
func TestRenderStandalone_IDPrefixModelWidgets(t *testing.T) {
	source := "![Bracket](/assets/models/bracket.stl)\n\n![Part](/assets/models/part.3mf)\n"
	prefixes := []string{"note-1-", "note-2-"}
	var html strings.Builder
	for _, prefix := range prefixes {
		result := renderWithIDPrefix(t, source, prefix)
		for _, feature := range []string{standaloneFeatureSTLModel, standaloneFeature3MFModel} {
			if !result.Features[feature] {
				t.Fatalf("prefix %q: feature %s = false, want true", prefix, feature)
			}
		}
		html.WriteString(result.HTML)
	}
	page := collectPageIDs(t, html.String())
	defined := make(map[string]bool, len(page.ids))
	for _, id := range page.ids {
		if defined[id] {
			t.Errorf("duplicate id %q on the combined page", id)
		}
		defined[id] = true
		if !hasAnyPrefix(id, prefixes) {
			t.Errorf("id %q has no document prefix", id)
		}
	}
	for _, ref := range page.refs {
		if _, id, _ := strings.Cut(ref, "="); !defined[id] {
			t.Errorf("reference %s does not resolve on the combined page", ref)
		}
	}
}

// TestRenderStandalone_IDPrefixOutsideSafeIDPrefix checks that a per-render
// id prefix stays outermost when safe_id_prefix also applies: authored and
// heading ids become P + safe prefix + id, generated ids P + id, and every
// in-document reference follows, including heading permalinks.
func TestRenderStandalone_IDPrefixOutsideSafeIDPrefix(t *testing.T) {
	source := "## Setup {#setup}\n\nSee [setup](#setup), [intro](#intro) and [host](#host).\n\n# Intro\n\n" +
		"::: md-tabs\n::: md-tab {label=\"A\"}\na\n:::\n:::\n\nNote[^1].\n\n[^1]: Text.\n"
	renderer := NewStandaloneRenderer(StandaloneOptions{SafeAttrs: true, SafeIDPrefix: "user-content-"})
	for _, prefix := range []string{"note-1-", "note-2-"} {
		result, err := renderer.RenderWithIDPrefix(source, prefix)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			`id="` + prefix + `user-content-setup"`, `href="#` + prefix + `user-content-setup"`,
			`id="` + prefix + `user-content-intro"`, `href="#` + prefix + `user-content-intro"`,
			`href="#host"`, `id="` + prefix + `md-tab-1-0-tab"`, `href="#` + prefix + `fn:1"`,
		} {
			if !strings.Contains(result.HTML, want) {
				t.Errorf("prefix %q: missing %s in\n%s", prefix, want, result.HTML)
			}
		}
		ids := collectPageIDs(t, result.HTML)
		for _, id := range ids.ids {
			if !strings.HasPrefix(id, prefix) {
				t.Errorf("prefix %q: id %q is not inside the render prefix", prefix, id)
			}
		}
	}
	// The shared renderer keeps no per-render state between documents.
	plain, err := renderer.RenderWithIDPrefix(source, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plain.HTML, `id="user-content-setup"`) || strings.Contains(plain.HTML, "note-1-") {
		t.Errorf("a render without id_prefix must keep only the safe prefix:\n%s", plain.HTML)
	}

	extensions := DefaultMarkdownExtensionConfig()
	extensions.AnchorEnabled = true
	policy, err := newAuthorAttributePolicy(true, nil, "user-content-")
	if err != nil {
		t.Fatal(err)
	}
	p := &RenderMarkdownPlugin{md: newMarkdownRenderer("github", false, extensions, false, policy)}
	got, err := p.renderArticleHTML("## Install\n", idPrefixParseOption("doc-")...)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `id="doc-user-content-install"`) || !strings.Contains(got, `href="#doc-user-content-install"`) {
		t.Errorf("heading id and permalink must be doc- + user-content- + slug:\n%s", got)
	}
}

// TestRenderStandalone_IDPrefixContributionGraph checks the native
// contribution graph, which standalone renders draw too: its title id and the
// SVG's aria-labelledby take the render's prefix.
func TestRenderStandalone_IDPrefixContributionGraph(t *testing.T) {
	source := "```contribution-graph\n{\"data\": [{\"date\": \"2024-01-01\", \"value\": 3}]}\n```\n"
	plain := renderWithIDPrefix(t, source, "")
	if !strings.Contains(plain.HTML, `id="contribution-graph-`) {
		t.Fatalf("fixture no longer renders a native contribution graph:\n%s", plain.HTML)
	}
	for _, prefix := range []string{"note-1-", "note-2-"} {
		result := renderWithIDPrefix(t, source, prefix)
		page := collectPageIDs(t, result.HTML)
		if len(page.ids) == 0 || len(page.refs) == 0 {
			t.Fatalf("prefix %q: graph has no ids or references:\n%s", prefix, result.HTML)
		}
		defined := map[string]bool{}
		for _, id := range page.ids {
			defined[id] = true
			if !strings.HasPrefix(id, prefix+"contribution-graph-") {
				t.Errorf("prefix %q: id %q is not namespaced", prefix, id)
			}
		}
		for _, ref := range page.refs {
			if _, id, _ := strings.Cut(ref, "="); !defined[id] {
				t.Errorf("prefix %q: reference %s does not resolve", prefix, ref)
			}
		}
	}
}
