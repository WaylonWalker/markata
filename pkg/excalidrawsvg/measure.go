package excalidrawsvg

// Frame names are drawn in the local Helvetica family, and the reference
// exporter measures them with the browser's canvas. The table below holds the
// advance widths, in units of a 2048-unit em, of Liberation Sans/Arial, which
// browsers substitute for Helvetica. It reproduces the measured label widths
// for ASCII text; other characters use the average Latin advance.

var helveticaAdvance = [95]uint16{
	569, 569, 727, 1139, 1139, 1821, 1366, 391, 682, 682, 797, 1196, 569, 682, 569, 569, // ' '-'/'
	1139, 1139, 1139, 1139, 1139, 1139, 1139, 1139, 1139, 1139, // 0-9
	569, 569, 1196, 1196, 1196, 1139, 2079, // ':'-'@'
	1366, 1366, 1479, 1479, 1366, 1251, 1593, 1479, 569, 1024, 1366, 1139, 1706, // A-M
	1479, 1593, 1366, 1593, 1479, 1366, 1251, 1479, 1366, 1933, 1366, 1366, 1251, // N-Z
	569, 569, 569, 961, 1139, 682, // '['-'`'
	1139, 1139, 1024, 1139, 1139, 569, 1139, 1139, 455, 455, 1024, 455, 1706, // a-m
	1139, 1139, 1139, 1139, 682, 1024, 569, 1139, 1024, 1479, 1024, 1024, 1024, // n-z
	684, 532, 684, 1196, // '{'-'~'
}

func helveticaUnits(r rune) int {
	if r >= ' ' && r <= '~' {
		return int(helveticaAdvance[r-' '])
	}
	return 1139
}

func measureHelvetica(s string, fontSize float64) float64 {
	units := 0
	for _, r := range s {
		units += helveticaUnits(r)
	}
	return float64(units) * fontSize / 2048
}

// truncateHelvetica ports the frame-label truncation: drop characters until
// the label plus an ellipsis fits the frame width. Prefix sums of the integer
// advances make it linear in the name length and give the same widths as
// measuring each candidate string.
func truncateHelvetica(s string, fontSize, maxWidth float64) string {
	runes := []rune(s)
	prefix := make([]int, len(runes)+1)
	for i, r := range runes {
		prefix[i+1] = prefix[i] + helveticaUnits(r)
	}
	ellipsis := 3 * helveticaUnits('.')
	for i := len(runes); i > 0; i-- {
		if float64(prefix[i]+ellipsis)*fontSize/2048 <= maxWidth {
			return string(runes[:i]) + "..."
		}
	}
	return s
}
