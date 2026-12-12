package plugins

import (
	"strings"
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestNativeMathFence(t *testing.T) {
	for _, tt := range []struct{ source, want string }{
		{"\\frac{1}{2}", "<mfrac>"},
		{"x^2", "<msup>"},
		{"\\sqrt{x}", "<msqrt>"},
		{"\\begin{pmatrix}a&b\\\\c&d\\end{pmatrix}", "<mtable"},
	} {
		out, ok := convertMathFence(tt.source)
		if !ok || !strings.Contains(string(out), tt.want) {
			t.Fatalf("math source %q did not render %q: %s", tt.source, tt.want, out)
		}
	}
	p := NewRenderMarkdownPlugin()
	post := &models.Post{Content: "Price $10 and $20.\n\n" + "~~~math\n\\frac{1}{2}\n~~~\n\n~~~text\n\\frac{1}{2}\n~~~\n\n~~~math\n\\unknown{<script>alert(1)</script>}\n~~~"}
	if err := p.renderPost(post); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Price $10 and $20.", "<mfrac>", "language-math", "&lt;script&gt;"} {
		if !strings.Contains(post.ArticleHTML, want) {
			t.Fatalf("missing %q: %s", want, post.ArticleHTML)
		}
	}
	if strings.Contains(post.ArticleHTML, "<script>") || strings.Count(post.ArticleHTML, "<math ") != 1 {
		t.Fatalf("unexpected native math or script: %s", post.ArticleHTML)
	}
}

func TestNativeMathRejectsUnsafeMarkup(t *testing.T) {
	for _, body := range []string{
		"<mi onclick=\"alert(1)\">x</mi>",
		"<mi style=\"background:url(https://example.com)\">x</mi>",
		"<mi href=\"https://example.com\">x</mi>",
		"<annotation-xml><script>alert(1)</script></annotation-xml>",
		"<mtext><img src=\"x\"/></mtext>",
		"<mi xmlns=\"http://www.w3.org/1999/xhtml\">x</mi>",
		"<!-- comment --><mi>x</mi>",
		"<math><mi>x</mi></math>",
	} {
		data := []byte("<math xmlns=\"" + mathMLNamespace + "\" display=\"block\">" + body + "</math>")
		if safeGeneratedMathML(data) {
			t.Fatalf("accepted unsafe output %s", data)
		}
	}
	for _, src := range []string{"", "\\input{/etc/passwd}", "\\frac{a}", strings.Repeat("x", maxMathSourceBytes+1)} {
		if _, ok := convertMathFence(src); ok {
			t.Fatalf("accepted unsupported source %q", src)
		}
	}
}
