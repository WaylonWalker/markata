package plugins

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

// captureMathLog redirects the standard logger for one test.
func captureMathLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prevOut, prevFlags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() {
		log.SetOutput(prevOut)
		log.SetFlags(prevFlags)
	})
	return &buf
}

// stubMathConverter replaces the pinned converter for one test.
func stubMathConverter(t *testing.T, fn func(string) ([]byte, error)) {
	t.Helper()
	prev := mathMLConverter
	mathMLConverter = fn
	t.Cleanup(func() { mathMLConverter = prev })
}

func renderMathPost(t *testing.T, path, content string) *models.Post {
	t.Helper()
	post := &models.Post{Path: path, Content: content}
	if err := NewRenderMarkdownPlugin().renderPost(post); err != nil {
		t.Fatal(err)
	}
	return post
}

func TestConvertMathFence_SupportedConstructs(t *testing.T) {
	tests := []struct{ name, source, want string }{
		{"fraction", `\frac{1}{2}`, "<mfrac>"},
		{"superscript", `x^2`, "<msup>"},
		{"square root", `\sqrt{x}`, "<msqrt>"},
		{"pmatrix", `\begin{pmatrix}a&b\\c&d\end{pmatrix}`, "<mtable"},
		{"cases", `f(x)=\begin{cases}1&x>0\\0&\text{otherwise}\end{cases}`, `columnalign="left" style="text-align:left;justify-items:start"`},
		{"align", `\begin{align}a&=b\\c&=d\end{align}`, `style="text-align:right;justify-items:end;padding-right:0"`},
		{"aligned", `\begin{aligned}a&=b\\c&=d\end{aligned}`, "<mtable"},
		{"split", `\begin{split}a&=b\\&=d\end{split}`, "<mtable"},
		{"alignat", `\begin{alignat}{2}a&=b&c&=d\end{alignat}`, "padding-left:0;padding-right:0"},
		{"negative thin space", `a\!b`, `<mspace style="margin-left:-0.1667em"/>`},
		{"overline", `\overline{x}`, `style="border-top:0.05em solid;padding-top:0.1em"`},
		{"boxed", `\boxed{x}`, `style="border:0.06em solid;padding:0.2em"`},
		{"cancel", `\cancel{x}`, `style="background:linear-gradient(`},
		{"color switch", `{\color{red} x}`, `<mstyle mathcolor="#ff0000">`},
		{"textcolor", `\textcolor{RoyalBlue}{x}`, `mathcolor="#0080ff"`},
		{"ruled array", `\begin{array}{|l|r|}\hline a&b\\\hline\end{array}`, "border-left:0.04em solid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, reason := convertMathFence(tt.source)
			if reason != "" || !strings.Contains(string(out), tt.want) {
				t.Fatalf("source %q: reason %q, want %q in %s", tt.source, reason, tt.want, out)
			}
		})
	}
}

func TestRenderMarkdown_MathFenceRendersAccessibleRegion(t *testing.T) {
	post := renderMathPost(t, "posts/cases.md", "```math\n\\begin{cases}1&x>0\\\\0&x\\le0\\end{cases}\n```\n\n```math\n{\\color{red} x}\n```\n")
	if got := strings.Count(post.ArticleHTML, `<div class="md-math" role="region" aria-label="Equation" tabindex="0"><math `); got != 2 {
		t.Fatalf("want 2 focusable math regions, got %d: %s", got, post.ArticleHTML)
	}
	if strings.Contains(post.ArticleHTML, mathFallbackAttr) {
		t.Fatalf("unexpected fallback: %s", post.ArticleHTML)
	}
}

func TestRenderMarkdown_MathFenceLeavesOtherMarkdownUnchanged(t *testing.T) {
	post := renderMathPost(t, "posts/prose.md", "Price $10 and $20. Inline `\\frac{1}{2}` and `$x$` stay code.\n\n~~~text\n\\frac{1}{2}\n~~~\n")
	for _, want := range []string{
		"Price $10 and $20.",
		"<code>\\frac{1}{2}</code>",
		"<code>$x$</code>",
		`data-lang="text"`,
	} {
		if !strings.Contains(post.ArticleHTML, want) {
			t.Fatalf("missing %q: %s", want, post.ArticleHTML)
		}
	}
	if strings.Contains(post.ArticleHTML, "<math") || strings.Contains(post.ArticleHTML, "md-math") {
		t.Fatalf("non-fence content became math: %s", post.ArticleHTML)
	}
}

func TestRenderMarkdown_MathFenceFallbackWarns(t *testing.T) {
	logs := captureMathLog(t)
	post := renderMathPost(t, "posts/bad-math.md", "```math\n\\unknown{<script>alert(1)</script>}\n```\n")
	for _, want := range []string{`<pre data-md-math-fallback="unknown-command"><code class="language-math">`, "&lt;script&gt;"} {
		if !strings.Contains(post.ArticleHTML, want) {
			t.Fatalf("missing %q: %s", want, post.ArticleHTML)
		}
	}
	if strings.Contains(post.ArticleHTML, "<script>") || strings.Contains(post.ArticleHTML, "<math") {
		t.Fatalf("unsafe or native output: %s", post.ArticleHTML)
	}
	got := logs.String()
	if !strings.Contains(got, "posts/bad-math.md") || !strings.Contains(got, "unknown-command") {
		t.Fatalf("warning must name the post and reason, got %q", got)
	}
}

func TestWarnMathFallbacks_CachedHTMLWarnsPerFence(t *testing.T) {
	logs := captureMathLog(t)
	warnMathFallbacks(&models.Post{Path: "posts/cached.md", ArticleHTML: `<pre data-md-math-fallback="source-too-long"><code></code></pre><pre data-md-math-fallback="converter-panic"><code></code></pre>`})
	got := logs.String()
	if strings.Count(got, "posts/cached.md") != 2 || !strings.Contains(got, "source over 4096 bytes") || !strings.Contains(got, "converter panic") {
		t.Fatalf("want one warning per fallback, got %q", got)
	}
}

func TestConvertMathFence_RecoversConverterPanic(t *testing.T) {
	logs := captureMathLog(t)
	stubMathConverter(t, func(string) ([]byte, error) { panic("boom") })
	post := renderMathPost(t, "posts/panic.md", "```math\nx\n```\n")
	if !strings.Contains(post.ArticleHTML, `data-md-math-fallback="converter-panic"`) {
		t.Fatalf("panic did not fall back: %s", post.ArticleHTML)
	}
	if !strings.Contains(logs.String(), "posts/panic.md") || !strings.Contains(logs.String(), "boom") {
		t.Fatalf("panic not reported: %q", logs.String())
	}
}

func TestConvertMathFence_OutputCap(t *testing.T) {
	wrap := func(n int) []byte {
		body := "<mrow>" + strings.Repeat("<mi>x</mi>", n) + "</mrow>"
		return []byte(`<math xmlns="` + mathMLNamespace + `" display="block">` + body + "</math>")
	}
	small := wrap(10)
	stubMathConverter(t, func(string) ([]byte, error) { return small, nil })
	if out, reason := convertMathFence("x"); reason != "" || !bytes.Equal(out, small) {
		t.Fatalf("small output rejected: %q", reason)
	}
	big := wrap(maxMathOutputBytes/len("<mi>x</mi>") + 1)
	if len(big) <= maxMathOutputBytes {
		t.Fatalf("fixture is %d bytes, not over the cap", len(big))
	}
	stubMathConverter(t, func(string) ([]byte, error) { return big, nil })
	if _, reason := convertMathFence("x"); reason != mathFallbackOutputSize {
		t.Fatalf("oversized output: reason %q, want %q", reason, mathFallbackOutputSize)
	}
}

func TestConvertMathFence_RejectsUnsupportedSource(t *testing.T) {
	tests := []struct{ name, source, reason string }{
		{"empty", "  \n", mathFallbackEmpty},
		{"input command", `\input{/etc/passwd}`, "unknown-command"},
		{"missing argument", `\frac{a}`, "missing-argument"},
		{"too long", strings.Repeat("x", maxMathSourceBytes+1), mathFallbackTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, reason := convertMathFence(tt.source); reason != tt.reason {
				t.Fatalf("reason %q, want %q", reason, tt.reason)
			}
		})
	}
	stubMathConverter(t, func(string) ([]byte, error) { return nil, errors.New("other") })
	if _, reason := convertMathFence("x"); reason != mathFallbackConvert {
		t.Fatalf("non-formula error: reason %q", reason)
	}
}

func TestSafeGeneratedMathML_RejectsUnsafeMarkup(t *testing.T) {
	for _, body := range []string{
		`<mi onclick="alert(1)">x</mi>`,
		`<mi style="background:url(https://example.com)">x</mi>`,
		`<mrow style="background:url(https://example.com)">x</mrow>`,
		`<mtd style="text-align:left;background:url(x)">x</mtd>`,
		`<mspace style="margin-left:-9em"/>`,
		`<mi style="border:0.06em solid;padding:0.2em">x</mi>`,
		`<mstyle mathcolor="#123456"><mi>x</mi></mstyle>`,
		`<mstyle mathcolor="red"><mi>x</mi></mstyle>`,
		`<mrow mathcolor="#ff0000"><mi>x</mi></mrow>`,
		`<mi href="https://example.com">x</mi>`,
		`<annotation-xml><script>alert(1)</script></annotation-xml>`,
		`<mtext><img src="x"/></mtext>`,
		`<mi xmlns="http://www.w3.org/1999/xhtml">x</mi>`,
		`<!-- comment --><mi>x</mi>`,
		`<math><mi>x</mi></math>`,
	} {
		data := []byte(`<math xmlns="` + mathMLNamespace + `" display="block">` + body + "</math>")
		if safeGeneratedMathML(data) {
			t.Fatalf("accepted unsafe output %s", data)
		}
	}
}
