// Experimental only; not linked into Markata.
package main

import (
	"fmt"
	"html"
	"os"

	"github.com/polestorm/gomathgo/formula"
)

func render(src string, display bool) (string, bool) {
	// Apply a conservative application-level cap before invoking the converter.
	if len(src) <= 4096 {
		out, err := formula.MathML(src, formula.Options{Display: display, Strict: true})
		if err == nil {
			return string(out), true
		}
	}
	return "<code>" + html.EscapeString(src) + "</code>", false
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: mathml-spike 'formula'")
		os.Exit(2)
	}
	out, ok := render(os.Args[1], true)
	fmt.Println(out)
	if !ok {
		os.Exit(1)
	}
}
