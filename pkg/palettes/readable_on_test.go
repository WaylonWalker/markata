package palettes

import "testing"

// TestReadableOn_ReachesAA checks the label color chosen for text on an
// accent fill. White on a light accent measured 1.9:1 in the default theme.
func TestReadableOn_ReachesAA(t *testing.T) {
	tests := []struct {
		name      string
		fill      string
		preferred []string
		want      string
	}{
		{"dark background on a light accent", "#e6b450", []string{"#0d1017", "#bfbdb6"}, "#0d1017"},
		{"light background on a dark accent", "#1d4ed8", []string{"#ffffff", "#111111"}, "#ffffff"},
		{"falls back to black or white", "#808080", []string{"#7a7a7a", "#888888"}, "#000000"},
		{"invalid fill", "nope", []string{"#ffffff"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ReadableOn(tt.fill, tt.preferred...)
			if got != tt.want {
				t.Fatalf("ReadableOn(%q) = %q, want %q", tt.fill, got, tt.want)
			}
			if got == "" {
				return
			}
			ratio, err := ContrastRatioFromHex(got, tt.fill)
			if err != nil || ratio < 4.5 {
				t.Fatalf("contrast %.2f (err %v), want at least 4.5", ratio, err)
			}
		})
	}
}
