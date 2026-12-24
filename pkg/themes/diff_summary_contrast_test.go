package themes

import (
	"regexp"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/palettes"
)

// TestDefaultTheme_DiffSummaryMeetsTextContrast keeps md-diff counts on the
// readable text token (accent colors only on a decorative marker) and checks
// that token against the background at WCAG AA in light and dark mode.
func TestDefaultTheme_DiffSummaryMeetsTextContrast(t *testing.T) {
	t.Parallel()

	componentsCSS, err := ReadStatic("css/components.css")
	if err != nil {
		t.Fatalf("read components.css: %v", err)
	}
	components := normalizeNewlines(string(componentsCSS))
	if !strings.Contains(components, ".post-content .md-diff-added,\n  .post-content .md-diff-removed {\n    display: inline-flex;\n    align-items: center;\n    gap: .35em;\n    color: var(--color-text);") {
		t.Error("md-diff counts should use the --color-text token")
	}
	textColor := regexp.MustCompile(`\.md-diff-(?:added|removed)\s*\{[^}]*[^-]color:\s*var\(--color-(?:success|error)`)
	if textColor.MatchString(components) {
		t.Error("md-diff count text must not use success/error accents; they fail AA at small sizes")
	}
	for _, marker := range []string{
		".post-content .md-diff-added::before { background: var(--color-success, currentColor); }",
		".post-content .md-diff-removed::before { background: var(--color-error, currentColor); }",
	} {
		if !strings.Contains(components, marker) {
			t.Errorf("missing decorative accent marker %q", marker)
		}
	}

	variablesCSS, err := ReadStatic("css/variables.css")
	if err != nil {
		t.Fatalf("read variables.css: %v", err)
	}
	variables := string(variablesCSS)
	darkStart := strings.Index(variables, "prefers-color-scheme: dark")
	if darkStart < 0 {
		t.Fatal("variables.css has no dark mode block")
	}
	token := func(css, name string) string {
		t.Helper()
		match := regexp.MustCompile(regexp.QuoteMeta(name) + `:\s*(#[0-9a-fA-F]{6})`).FindStringSubmatch(css)
		if match == nil {
			t.Fatalf("no hex value for %s", name)
		}
		return match[1]
	}
	for mode, css := range map[string]string{"light": variables[:darkStart], "dark": variables[darkStart:]} {
		ratio, err := palettes.ContrastRatioFromHex(token(css, "--color-text"), token(css, "--color-background"))
		if err != nil {
			t.Fatal(err)
		}
		if ratio < 4.5 {
			t.Errorf("%s mode: md-diff summary text contrast %.2f:1 is below WCAG AA 4.5:1", mode, ratio)
		}
	}
}
