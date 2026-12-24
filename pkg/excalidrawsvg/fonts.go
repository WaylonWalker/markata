package excalidrawsvg

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/WaylonWalker/markata/pkg/visualizations"
)

type fontMetrics struct {
	unitsPerEm float64
	ascender   float64
	descender  float64
	lineHeight float64
}

type fontFace struct {
	file         string // path below excalidraw-fonts/
	unicodeRange string // CSS unicode-range; empty means every character
}

type fontFamily struct {
	name      string
	metrics   fontMetrics
	fallbacks []string
	local     bool // a system font: no @font-face is embedded
	faces     []fontFace
}

const (
	unicodeLatin     = "U+0000-00FF, U+0131, U+0152-0153, U+02BB-02BC, U+02C6, U+02DA, U+02DC, U+0304, U+0308, U+0329, U+2000-206F, U+2074, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD"
	unicodeLatinExt  = "U+0100-02AF, U+0304, U+0308, U+0329, U+1E00-1E9F, U+1EF2-1EFF, U+2020, U+20A0-20AB, U+20AD-20C0, U+2113, U+2C60-2C7F, U+A720-A7FF"
	unicodeCyrilExt  = "U+0460-052F, U+1C80-1C88, U+20B4, U+2DE0-2DFF, U+A640-A69F, U+FE2E-FE2F"
	unicodeCyrillic  = "U+0301, U+0400-045F, U+0490-0491, U+04B0-04B1, U+2116"
	unicodeVietnam   = "U+0102-0103, U+0110-0111, U+0128-0129, U+0168-0169, U+01A0-01A1, U+01AF-01B0, U+0300-0301, U+0303-0304, U+0308-0309, U+0323, U+0329, U+1EA0-1EF9, U+20AB"
	segoeEmoji       = "Segoe UI Emoji"
	xiaolai          = "Xiaolai"
	excalifontPrefix = "Excalifont/Excalifont-Regular-"
)

var excalidrawMetrics = fontMetrics{unitsPerEm: 1000, ascender: 886, descender: -374, lineHeight: 1.25}

// fontFamilies mirrors the font registry of the bundled Excalidraw 0.18.1
// package (FONT_METADATA and the per-family font-face lists). The files are
// the ones listed in pkg/visualizations/excalidraw/excalidraw-fonts.
var fontFamilies = map[int]fontFamily{
	1: {name: "Virgil", metrics: excalidrawMetrics, fallbacks: []string{segoeEmoji}, faces: []fontFace{{file: "Virgil/Virgil-Regular.woff2"}}},
	2: {name: "Helvetica", metrics: fontMetrics{2048, 1577, -471, 1.15}, fallbacks: []string{segoeEmoji}, local: true},
	3: {name: "Cascadia", metrics: fontMetrics{2048, 1900, -480, 1.2}, fallbacks: []string{segoeEmoji}, faces: []fontFace{{file: "Cascadia/CascadiaCode-Regular.woff2"}}},
	5: {name: "Excalifont", metrics: excalidrawMetrics, fallbacks: []string{xiaolai, segoeEmoji}, faces: []fontFace{
		{file: excalifontPrefix + "a88b72a24fb54c9f94e3b5fdaa7481c9.woff2", unicodeRange: "U+20-7e,U+a0-a3,U+a5-a6,U+a8-ab,U+ad-b1,U+b4,U+b6-b8,U+ba-ff,U+131,U+152-153,U+2bc,U+2c6,U+2da,U+2dc,U+304,U+308,U+2013-2014,U+2018-201a,U+201c-201e,U+2020,U+2022,U+2024-2026,U+2030,U+2039-203a,U+20ac,U+2122,U+2212"},
		{file: excalifontPrefix + "be310b9bcd4f1a43f571c46df7809174.woff2", unicodeRange: "U+100-130,U+132-137,U+139-149,U+14c-151,U+154-17e,U+192,U+1fc-1ff,U+218-21b,U+237,U+1e80-1e85,U+1ef2-1ef3,U+2113"},
		{file: excalifontPrefix + "b9dcf9d2e50a1eaf42fc664b50a3fd0d.woff2", unicodeRange: "U+400-45f,U+490-491,U+2116"},
		{file: excalifontPrefix + "41b173a47b57366892116a575a43e2b6.woff2", unicodeRange: "U+37e,U+384-38a,U+38c,U+38e-393,U+395-3a1,U+3a3-3a8,U+3aa-3cf,U+3d7"},
		{file: excalifontPrefix + "3f2c5db56cc93c5a6873b1361d730c16.woff2", unicodeRange: "U+2c7,U+2d8-2d9,U+2db,U+2dd,U+302,U+306-307,U+30a-30c,U+326-328,U+212e,U+2211,U+fb01-fb02"},
		{file: excalifontPrefix + "349fac6ca4700ffec595a7150a0d1e1d.woff2", unicodeRange: "U+462-463,U+472-475,U+4d8-4d9,U+4e2-4e3,U+4e6-4e9,U+4ee-4ef"},
		{file: excalifontPrefix + "623ccf21b21ef6b3a0d87738f77eb071.woff2", unicodeRange: "U+300-301,U+303"},
	}},
	6: {name: "Nunito", metrics: fontMetrics{1000, 1011, -353, 1.35}, fallbacks: []string{segoeEmoji}, faces: []fontFace{
		{file: "Nunito/Nunito-Regular-XRXI3I6Li01BKofiOc5wtlZ2di8HDIkhdTk3j6zbXWjgevT5.woff2", unicodeRange: unicodeCyrilExt},
		{file: "Nunito/Nunito-Regular-XRXI3I6Li01BKofiOc5wtlZ2di8HDIkhdTA3j6zbXWjgevT5.woff2", unicodeRange: unicodeCyrillic},
		{file: "Nunito/Nunito-Regular-XRXI3I6Li01BKofiOc5wtlZ2di8HDIkhdTs3j6zbXWjgevT5.woff2", unicodeRange: unicodeVietnam},
		{file: "Nunito/Nunito-Regular-XRXI3I6Li01BKofiOc5wtlZ2di8HDIkhdTo3j6zbXWjgevT5.woff2", unicodeRange: unicodeLatinExt},
		{file: "Nunito/Nunito-Regular-XRXI3I6Li01BKofiOc5wtlZ2di8HDIkhdTQ3j6zbXWjgeg.woff2", unicodeRange: unicodeLatin},
	}},
	7: {name: "Lilita One", metrics: fontMetrics{1000, 923, -220, 1.15}, fallbacks: []string{segoeEmoji}, faces: []fontFace{
		{file: "Lilita/Lilita-Regular-i7dPIFZ9Zz-WBtRtedDbYE98RXi4EwSsbg.woff2", unicodeRange: unicodeLatinExt},
		{file: "Lilita/Lilita-Regular-i7dPIFZ9Zz-WBtRtedDbYEF8RXi4EwQ.woff2", unicodeRange: unicodeLatin},
	}},
	8: {name: "Comic Shanns", metrics: fontMetrics{1000, 750, -250, 1.25}, fallbacks: []string{segoeEmoji}, faces: []fontFace{
		{file: "ComicShanns/ComicShanns-Regular-279a7b317d12eb88de06167bd672b4b4.woff2", unicodeRange: "U+20-7e,U+a1-a6,U+a8,U+ab-ac,U+af-b1,U+b4,U+b8,U+bb-bc,U+bf-cf,U+d1-d7,U+d9-de,U+e0-ef,U+f1-f7,U+f9-ff,U+131,U+152-153,U+2c6,U+2da,U+2dc,U+2013-2014,U+2018-201a,U+201c-201d,U+2020-2022,U+2026,U+2039-203a,U+2044,U+20ac,U+2191,U+2193,U+2212"},
		{file: "ComicShanns/ComicShanns-Regular-fcb0fc02dcbee4c9846b3e2508668039.woff2", unicodeRange: "U+100-10f,U+112-125,U+128-130,U+134-137,U+139-13c,U+141-148,U+14c-151,U+154-161,U+164-165,U+168-17f,U+1bf,U+1f7,U+218-21b,U+237,U+1e80-1e85,U+1ef2-1ef3,U+a75b"},
		{file: "ComicShanns/ComicShanns-Regular-dc6a8806fa96795d7b3be5026f989a17.woff2", unicodeRange: "U+2c7,U+2d8-2d9,U+2db,U+2dd,U+315,U+2190,U+2192,U+2200,U+2203-2204,U+2264-2265,U+f6c3"},
		{file: "ComicShanns/ComicShanns-Regular-6e066e8de2ac57ea9283adb9c24d7f0c.woff2", unicodeRange: "U+3bb"},
	}},
	9: {name: "Liberation Sans", metrics: fontMetrics{2048, 1854, -434, 1.15}, fallbacks: []string{segoeEmoji}, faces: []fontFace{{file: "Liberation/LiberationSans-Regular.woff2"}}},
}

func fontMetricsFor(family int) fontMetrics {
	if f, ok := fontFamilies[family]; ok {
		return f.metrics
	}
	return excalidrawMetrics
}

// verticalOffsetMetrics follows getVerticalOffset, which falls back to
// Virgil's metrics for an unregistered family.
func verticalOffsetMetrics(family int) fontMetrics {
	if f, ok := fontFamilies[family]; ok {
		return f.metrics
	}
	return fontFamilies[1].metrics
}

// fontFamilyString follows getFontFamilyString: the family followed by its
// fallbacks, or only the emoji fallback for an unknown family id.
func fontFamilyString(family int) string {
	f, ok := fontFamilies[family]
	if !ok {
		return segoeEmoji
	}
	return strings.Join(append([]string{f.name}, f.fallbacks...), ", ")
}

type runeRange struct{ lo, hi rune }

var parsedRanges sync.Map // string -> []runeRange

func parseUnicodeRange(text string) []runeRange {
	if cached, ok := parsedRanges.Load(text); ok {
		if ranges, ok := cached.([]runeRange); ok {
			return ranges
		}
	}
	var ranges []runeRange
	for _, part := range strings.Split(text, ",") {
		part = strings.TrimSpace(part)
		part = strings.TrimPrefix(strings.TrimPrefix(part, "U+"), "u+")
		lo, hi, isRange := strings.Cut(part, "-")
		start, err := strconv.ParseUint(lo, 16, 21)
		if err != nil {
			continue
		}
		end := start
		if isRange {
			if parsed, err := strconv.ParseUint(hi, 16, 21); err == nil {
				end = parsed
			}
		}
		ranges = append(ranges, runeRange{rune(start), rune(end)})
	}
	parsedRanges.Store(text, ranges)
	return ranges
}

func faceCovers(face fontFace, chars map[rune]struct{}) bool {
	if face.unicodeRange == "" {
		return len(chars) > 0
	}
	ranges := parseUnicodeRange(face.unicodeRange)
	for r := range chars {
		for _, rr := range ranges {
			if r >= rr.lo && r <= rr.hi {
				return true
			}
		}
	}
	return false
}

func cssFamilyName(name string) string {
	if strings.ContainsAny(name, " ") {
		return `"` + name + `"`
	}
	return name
}

var fontDataCache sync.Map // file -> string (base64)

func fontBase64(file string) (string, error) {
	if cached, ok := fontDataCache.Load(file); ok {
		if encoded, ok := cached.(string); ok {
			return encoded, nil
		}
	}
	data, err := visualizations.ReadExcalidrawAsset("excalidraw-fonts/" + file)
	if err != nil {
		return "", fmt.Errorf("read bundled Excalidraw font %q: %w", file, err)
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	fontDataCache.Store(file, encoded)
	return encoded, nil
}

// fontFaceDeclarations embeds every bundled font file whose unicode range
// covers a character the scene draws in that family. Families are listed in
// the order the scene first uses them, as the reference exporter does.
func fontFaceDeclarations(elements []*element) ([]string, error) {
	var order []int
	chars := map[int]map[rune]struct{}{}
	for _, el := range elements {
		if el.kind != elementTypeText {
			continue
		}
		set, ok := chars[el.fontFamily]
		if !ok {
			set = map[rune]struct{}{}
			chars[el.fontFamily] = set
			order = append(order, el.fontFamily)
		}
		for _, r := range el.originalText {
			set[r] = struct{}{}
		}
	}
	var declarations []string
	for _, id := range order {
		family, ok := fontFamilies[id]
		if !ok || family.local {
			continue
		}
		for _, face := range family.faces {
			if !faceCovers(face, chars[id]) {
				continue
			}
			data, err := fontBase64(face.file)
			if err != nil {
				return nil, err
			}
			declaration := "@font-face { font-family: " + cssFamilyName(family.name) + "; src: url(data:font/woff2;base64," + data + ");"
			if face.unicodeRange != "" {
				declaration += " unicode-range: " + face.unicodeRange + ";"
			}
			declarations = append(declarations, declaration+" }")
		}
	}
	return declarations, nil
}
