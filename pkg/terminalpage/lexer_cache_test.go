package terminalpage

import (
	"testing"

	"github.com/alecthomas/chroma/v2/lexers"
)

func TestLookupLexer_MatchesChromaLookup(t *testing.T) {
	for _, lang := range []string{"go", "python", "py", "bash", "", "definitely-not-a-language", "go"} {
		want := lexers.Get(lang)
		for i := 0; i < 2; i++ { // second pass hits the memo
			got := lookupLexer(lang)
			if (got == nil) != (want == nil) {
				t.Fatalf("lookupLexer(%q) nil=%v, want nil=%v", lang, got == nil, want == nil)
			}
			if got != nil && got.Config().Name != want.Config().Name {
				t.Fatalf("lookupLexer(%q) = %s, want %s", lang, got.Config().Name, want.Config().Name)
			}
		}
	}
}
