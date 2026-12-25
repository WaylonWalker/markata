package excalidrawsvg

import (
	"math"
	"strconv"
	"strings"
)

// jsNumber formats a float64 the way JavaScript's Number#toString does. The
// reference exporter builds SVG attributes with template strings, so using
// the same formatting keeps native output byte-comparable where the geometry
// matches.
func jsNumber(x float64) string {
	if x == 0 || math.IsNaN(x) || math.IsInf(x, 0) {
		// NaN and infinities never reach the SVG: the scene loader rejects
		// non-finite input and geometry guards reject non-finite output.
		return "0"
	}
	if x < 0 {
		return "-" + jsNumber(-x)
	}
	formatted := strconv.FormatFloat(x, 'e', -1, 64)
	mantissa, exponentText, _ := strings.Cut(formatted, "e")
	exponent, err := strconv.Atoi(exponentText)
	if err != nil {
		return strconv.FormatFloat(x, 'g', -1, 64)
	}
	digits := strings.Replace(mantissa, ".", "", 1)
	k := len(digits)
	n := exponent + 1
	switch {
	case k <= n && n <= 21:
		return digits + strings.Repeat("0", n-k)
	case 0 < n && n <= 21:
		return digits[:n] + "." + digits[n:]
	case -6 < n && n <= 0:
		return "0." + strings.Repeat("0", -n) + digits
	}
	sign := "+"
	if n-1 < 0 {
		sign = "-"
	}
	e := n - 1
	if e < 0 {
		e = -e
	}
	if k == 1 {
		return digits + "e" + sign + strconv.Itoa(e)
	}
	return digits[:1] + "." + digits[1:] + "e" + sign + strconv.Itoa(e)
}

// jsFixed2 reproduces `+x.toFixed(2)` followed by Number#toString. JavaScript
// rounds exact binary ties away from zero; Go's FormatFloat rounds them to
// even, so ties are detected and handled explicitly.
func jsFixed2(x float64) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "0"
	}
	negative := x < 0
	abs := math.Abs(x)
	var text string
	// A value is a tie at two decimals only when it is j/8 for odd j.
	eighths := abs * 8
	if eighths == math.Trunc(eighths) && math.Mod(eighths, 2) == 1 && abs < 1<<50 {
		cents := math.Floor(abs*100) + 1
		text = strconv.FormatFloat(cents/100, 'f', 2, 64)
	} else {
		text = strconv.FormatFloat(abs, 'f', 2, 64)
	}
	text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	if text == "" || text == "0" {
		return "0"
	}
	if negative {
		return "-" + text
	}
	return text
}

// jsRound reproduces Math.round, which rounds halves toward positive infinity.
func jsRound(x float64) float64 {
	return math.Floor(x + 0.5)
}
