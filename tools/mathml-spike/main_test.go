package main

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestMathMLCorpus(t *testing.T) {
	for _, tt := range []struct {
		name, src, marker string
	}{
		{"fraction", "\\frac{1}{2}", "<mfrac>"},
		{"superscript", "x^2", "<msup>"},
		{"subscript", "x_1", "<msub>"},
		{"root", "\\sqrt{x}", "<msqrt>"},
		{"integral", "\\int_0^1 x\\,dx", "∫"},
		{"Greek", "\\alpha+\\beta", "α"},
		{"sum", "\\sum_{k=1}^n k", "∑"},
		{"matrix", "\\begin{pmatrix}a&b\\\\c&d\\end{pmatrix}", "<mtable"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, display := range []bool{false, true} {
				got, ok := render(tt.src, display)
				if !ok || !strings.Contains(got, tt.marker) {
					t.Fatalf("unsupported or incorrect output: %s", got)
				}
				again, _ := render(tt.src, display)
				if got != again {
					t.Fatal("non-deterministic output")
				}
				mode := "inline"
				if display {
					mode = "block"
				}
				if !strings.Contains(got, "display=\""+mode+"\"") {
					t.Fatalf("wrong display mode: %s", got)
				}
				decoder := xml.NewDecoder(strings.NewReader(got))
				roots := 0
				depth := 0
				for {
					token, err := decoder.Token()
					if err == io.EOF {
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					switch node := token.(type) {
					case xml.StartElement:
						if depth == 0 {
							roots++
							if node.Name.Local != "math" || node.Name.Space != "http://www.w3.org/1998/Math/MathML" {
								t.Fatalf("unexpected root: %v", node.Name)
							}
						}
						depth++
						if node.Name.Space != "http://www.w3.org/1998/Math/MathML" {
							t.Fatalf("foreign element: %v", node.Name)
						}
						for _, attr := range node.Attr {
							name := strings.ToLower(attr.Name.Local)
							if strings.HasPrefix(name, "on") || name == "href" || name == "src" {
								t.Fatalf("unexpected attribute: %v", attr)
							}
						}
					case xml.EndElement:
						depth--
					}
				}
				if roots != 1 || depth != 0 {
					t.Fatalf("expected a single complete math element: %s", got)
				}
			}
		})
	}
}

func TestRejectedFormulaFallback(t *testing.T) {
	for _, src := range []string{
		"\\unknown{a}", "\\frac{a}", "\\input{/etc/passwd}",
		"\\def\\evil{a}\\evil", "\\href{javascript:alert(1)}{x}",
		"\\unknown{<script>alert(1)</script>}",
		strings.Repeat("x", 4097),
		strings.Repeat("{", 120) + "x" + strings.Repeat("}", 120),
	} {
		got, ok := render(src, false)
		if ok || !strings.HasPrefix(got, "<code>") || strings.Contains(got, "<script>") {
			t.Fatalf("expected escaped literal fallback for %q", src)
		}
	}
}

func BenchmarkMathML(b *testing.B) {
	for b.Loop() {
		if _, ok := render("\\frac{-b\\pm\\sqrt{b^2-4ac}}{2a}", true); !ok {
			b.Fatal("formula rejected")
		}
	}
}
