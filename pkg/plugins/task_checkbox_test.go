package plugins

import (
	"bytes"
	"strings"
	"testing"
)

// TestTaskCheckBox_HasAccessibleName checks that GFM task checkboxes carry
// their item text as aria-label. Goldmark's bare <input type="checkbox">
// had no accessible name (axe "label", critical; spec/spec/MARKDOWN_CONTAINERS.md).
func TestTaskCheckBox_HasAccessibleName(t *testing.T) {
	md := createMarkdownRenderer("github", false, DefaultMarkdownExtensionConfig())
	source := "- [x] Back up the **configuration** file\n" +
		"- [ ] Run `markata build` and <b>check</b>\n" +
		"- [ ] " + strings.Repeat("long ", 50) + "\n"
	var out bytes.Buffer
	if err := md.Convert([]byte(source), &out); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{
		`<input checked="" disabled="" type="checkbox" aria-label="Back up the configuration file"> `,
		`<input disabled="" type="checkbox" aria-label="Run markata build and check"> `,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
	if strings.Count(html, `type="checkbox"`) != strings.Count(html, "aria-label=") {
		t.Errorf("every task checkbox must have an aria-label:\n%s", html)
	}
	for _, line := range strings.Split(html, "\n") {
		if i := strings.Index(line, `aria-label="long`); i >= 0 {
			label, _, _ := strings.Cut(line[i+len(`aria-label="`):], `"`)
			if n := len([]rune(label)); n > taskCheckBoxLabelLimit {
				t.Errorf("label has %d runes, want at most %d", n, taskCheckBoxLabelLimit)
			}
		}
	}
}
