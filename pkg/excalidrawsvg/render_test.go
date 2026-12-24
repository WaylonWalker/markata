package excalidrawsvg

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/WaylonWalker/markata/pkg/visualizations"
)

// The reference SVGs in testdata/reference were exported by the official
// Excalidraw 0.18.1 package in Chromium (see the render_fidelity harness
// in pkg/plugins). These tests need no browser: they compare native output
// with those goldens after a normalization that removes only differences that
// do not change pixels.

func loadCase(t *testing.T, name string) []byte {
	t.Helper()
	path := filepath.Join("testdata", "cases", name+".excalidraw")
	if strings.HasPrefix(name, "corpus-") {
		path = filepath.Join("..", "plugins", "testdata", "excalidraw", "renderer-corpus", strings.TrimPrefix(name, "corpus-")+".excalidraw")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestRender_MatchesChromiumReferences(t *testing.T) {
	references, err := filepath.Glob(filepath.Join("testdata", "reference", "*.svg"))
	if err != nil || len(references) == 0 {
		t.Fatalf("no reference SVGs found: %v", err)
	}
	for _, path := range references {
		base := strings.TrimSuffix(filepath.Base(path), ".svg")
		name, theme, _ := strings.Cut(base, ".")
		t.Run(base, func(t *testing.T) {
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Render(loadCase(t, name), Options{DarkMode: theme == "dark"})
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}
			wantNorm := normalizeSVG(t, want)
			gotNorm := normalizeSVG(t, got.SVG)
			if diff := compareWithTolerance(wantNorm, gotNorm, 0.011); diff != "" {
				t.Fatalf("native SVG differs from the Chromium reference: %s", diff)
			}
		})
	}
}

// normalizeSVG canonicalizes an SVG: it drops comments, metadata, empty
// masks, and the reference's clipPaths that browsers ignore (they are
// attached through namespaced attributes); it reduces font CSS to family
// names and renumbers ids in order of first use.
func normalizeSVG(t *testing.T, data []byte) string {
	t.Helper()
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var out strings.Builder
	ids := map[string]string{}
	idFor := func(id string) string {
		if mapped, ok := ids[id]; ok {
			return mapped
		}
		mapped := "id" + strconv.Itoa(len(ids)+1)
		ids[id] = mapped
		return mapped
	}
	refPattern := regexp.MustCompile(`url\(#([^)]+)\)`)
	type frame struct{ unwrap bool }
	var stack []frame
	skipping := 0
	inStyle := false
	var pendingEmpty *xml.StartElement
	flushPending := func() {
		if pendingEmpty != nil {
			out.WriteString("<mask>")
			pendingEmpty = nil
		}
	}
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("SVG is not well-formed XML: %v", err)
		}
		switch item := token.(type) {
		case xml.StartElement:
			if skipping > 0 {
				skipping++
				continue
			}
			name := item.Name.Local
			if name == "metadata" || name == "clipPath" {
				skipping = 1
				continue
			}
			// The reference attaches frame clipping as a namespaced
			// attribute on an otherwise empty group; browsers ignore it.
			unwrap := name == "g" && len(item.Attr) > 0
			for _, a := range item.Attr {
				if a.Name.Space == "" {
					unwrap = false
				}
			}
			stack = append(stack, frame{unwrap: unwrap})
			if unwrap {
				continue
			}
			flushPending()
			if name == "mask" && len(item.Attr) == 0 {
				copyItem := item
				pendingEmpty = &copyItem
				continue
			}
			out.WriteString("<" + name)
			for _, a := range item.Attr {
				if a.Name.Space != "" || a.Name.Local == "xmlns" || a.Name.Local == "clip-path" {
					continue
				}
				value := a.Value
				switch {
				case a.Name.Local == "id":
					value = idFor(value)
				case a.Name.Local == "href" && strings.HasPrefix(value, "#"):
					value = "#" + idFor(value[1:])
				default:
					value = refPattern.ReplaceAllStringFunc(value, func(ref string) string {
						return "url(#" + idFor(refPattern.FindStringSubmatch(ref)[1]) + ")"
					})
				}
				out.WriteString(" " + a.Name.Local + "=\"" + value + "\"")
			}
			out.WriteString(">")
			inStyle = name == "style"
		case xml.EndElement:
			if skipping > 0 {
				skipping--
				continue
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if top.unwrap {
				continue
			}
			if pendingEmpty != nil && item.Name.Local == "mask" {
				pendingEmpty = nil
				continue
			}
			flushPending()
			out.WriteString("</" + item.Name.Local + ">")
			inStyle = false
		case xml.CharData:
			if skipping > 0 {
				continue
			}
			flushPending()
			if inStyle {
				out.WriteString(strings.Join(cssFontFamilies(string(item)), ","))
				continue
			}
			out.WriteString(string(item))
		}
	}
	return out.String()
}

var fontFacePattern = regexp.MustCompile(`font-family:\s*"?([^";]+)"?;`)

func cssFontFamilies(css string) []string {
	seen := map[string]bool{}
	var families []string
	for _, match := range fontFacePattern.FindAllStringSubmatch(css, -1) {
		if !seen[match[1]] {
			seen[match[1]] = true
			families = append(families, match[1])
		}
	}
	return families
}

var numberPattern = regexp.MustCompile(`-?(?:\d+\.?\d*|\.\d+)(?:e[-+]?\d+)?`)

// compareWithTolerance requires identical text between numbers and numbers
// within tolerance, which absorbs last-bit differences that can flip a
// two-decimal rounding on platforms that fuse multiply-add instructions.
func compareWithTolerance(want, got string, tolerance float64) string {
	wantNums := numberPattern.FindAllString(want, -1)
	gotNums := numberPattern.FindAllString(got, -1)
	wantText := numberPattern.ReplaceAllString(want, "#")
	gotText := numberPattern.ReplaceAllString(got, "#")
	if wantText != gotText {
		i := 0
		for i < len(wantText) && i < len(gotText) && wantText[i] == gotText[i] {
			i++
		}
		lo := max(0, i-120)
		return fmt.Sprintf("structure differs at byte %d:\nwant …%s\n got …%s", i, excerpt(wantText, lo, i+120), excerpt(gotText, lo, i+120))
	}
	for i := range wantNums {
		w, errW := strconv.ParseFloat(wantNums[i], 64)
		g, errG := strconv.ParseFloat(gotNums[i], 64)
		if errW != nil || errG != nil {
			return fmt.Sprintf("number %d does not parse: %q, %q", i, wantNums[i], gotNums[i])
		}
		if math.Abs(w-g) > tolerance {
			return fmt.Sprintf("number %d differs: want %s, got %s", i, wantNums[i], gotNums[i])
		}
	}
	return ""
}

func excerpt(s string, lo, hi int) string {
	return s[min(lo, len(s)):min(hi, len(s))]
}

func TestRender_IsDeterministic(t *testing.T) {
	cases, err := filepath.Glob(filepath.Join("testdata", "cases", "*.excalidraw"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range cases {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		first, err := Render(source, Options{})
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		var wg sync.WaitGroup
		results := make([][]byte, 8)
		for i := range results {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				r, err := Render(source, Options{})
				if err == nil {
					results[i] = r.SVG
				}
			}(i)
		}
		wg.Wait()
		for i, r := range results {
			if !bytes.Equal(first.SVG, r) {
				t.Fatalf("%s: concurrent render %d differs from the first render", path, i)
			}
		}
	}
}

func sceneJSON(t *testing.T, elements []map[string]any, files map[string]any) []byte {
	t.Helper()
	if files == nil {
		files = map[string]any{}
	}
	data, err := json.Marshal(map[string]any{"type": "excalidraw", "version": 2, "elements": elements, "appState": map[string]any{}, "files": files})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func roughRect(seed int) map[string]any {
	return map[string]any{"id": "r", "type": "rectangle", "x": 0, "y": 0, "width": 120, "height": 80, "seed": seed, "backgroundColor": "#a5d8ff", "fillStyle": "hachure"}
}

func TestRender_SeedDrivesStrokes(t *testing.T) {
	a, err := Render(sceneJSON(t, []map[string]any{roughRect(11)}, nil), Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(sceneJSON(t, []map[string]any{roughRect(11)}, nil), Options{})
	if err != nil {
		t.Fatal(err)
	}
	c, err := Render(sceneJSON(t, []map[string]any{roughRect(12)}, nil), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.SVG, b.SVG) {
		t.Fatal("the same seed produced different SVG")
	}
	if bytes.Equal(a.SVG, c.SVG) {
		t.Fatal("a different seed produced identical strokes")
	}
}

func TestRender_EscapesTextAndRejectsCSSInjection(t *testing.T) {
	hostile := `</text><script>alert(1)</script><text>"'&` + "\x01\uFFFE"
	elements := []map[string]any{
		{"id": `"><script>alert(2)</script>`, "type": "text", "x": 0, "y": 0, "width": 200, "height": 25, "text": hostile, "fontSize": 20, "fontFamily": 5,
			"strokeColor": `red" onload="alert(3)`},
		{"id": "evil-fill", "type": "rectangle", "x": 0, "y": 40, "width": 100, "height": 50,
			"backgroundColor": "url(https://evil.example/x.svg#a)", "strokeColor": "expression(alert(4))"},
		{"id": "evil-arrow\"", "type": "arrow", "x": 0, "y": 120, "width": 100, "height": 0, "points": [][]float64{{0, 0}, {100, 0}},
			"boundElements": []map[string]any{{"id": "lbl", "type": "text"}}},
		{"id": "lbl", "type": "text", "x": 30, "y": 110, "width": 40, "height": 25, "text": "<i>x</i>", "containerId": "evil-arrow\"", "fontSize": 20},
	}
	result, err := Render(sceneJSON(t, elements, nil), Options{})
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	svg := string(result.SVG)
	for _, forbidden := range []string{"<script", "onload", "evil.example", "expression(", "<i>"} {
		if strings.Contains(svg, forbidden) {
			t.Errorf("SVG contains %q", forbidden)
		}
	}
	if !strings.Contains(svg, "&lt;/text&gt;&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Error("hostile text was not escaped as character data")
	}
	if len(result.Diagnostics) < 3 {
		t.Errorf("want diagnostics for the replaced colors, got %v", result.Diagnostics)
	}
	if _, err := visualizations.NewSVGAsset(result.SVG); err != nil {
		t.Fatalf("escaped output fails the strict shared validator: %v", err)
	}
	// The decoded text must round-trip to the author's text minus characters
	// XML cannot carry.
	decoder := xml.NewDecoder(bytes.NewReader(result.SVG))
	var texts []string
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if data, ok := token.(xml.CharData); ok && strings.Contains(string(data), "alert(1)") {
			texts = append(texts, string(data))
		}
	}
	if len(texts) != 1 || texts[0] != `</text><script>alert(1)</script><text>"'&`+"\uFFFD\uFFFD" {
		t.Errorf("decoded text = %q", texts)
	}
}

func pngBytes() []byte {
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
	if err != nil {
		panic(err)
	}
	return data
}

func imageScene(t *testing.T, mime, dataURL string) []byte {
	t.Helper()
	return sceneJSON(t, []map[string]any{{"id": "img", "type": "image", "x": 0, "y": 0, "width": 40, "height": 30, "fileId": "f", "scale": []int{1, 1}}},
		map[string]any{"f": map[string]any{"id": "f", "mimeType": mime, "dataURL": dataURL}})
}

func TestRender_ImagesAreBoundedRasterDataURLs(t *testing.T) {
	png := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes())
	tests := []struct {
		name, mime, url, wantErr string
	}{
		{name: "png", mime: "image/png", url: png},
		{name: "svg payload", mime: "image/svg+xml", url: "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)), wantErr: "not an allowed raster type"},
		{name: "remote url", mime: "image/png", url: "https://example.com/a.png", wantErr: "not a base64 data URL"},
		{name: "javascript url", mime: "image/png", url: "javascript:alert(1)", wantErr: "not a base64 data URL"},
		{name: "signature mismatch", mime: "image/png", url: "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("GIF89a not a png")), wantErr: "does not match"},
		{name: "mime mismatch", mime: "image/jpeg", url: png, wantErr: "does not match its data URL"},
		{name: "bad base64", mime: "image/png", url: "data:image/png;base64,***", wantErr: "not valid base64"},
		{name: "oversized", mime: "image/png", url: "data:image/png;base64," + base64.StdEncoding.EncodeToString(append(pngBytes(), make([]byte, maxImageBytes)...)), wantErr: "exceeds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := Render(imageScene(t, tt.mime, tt.url), Options{DarkMode: true})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Render() error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}
			if _, err := visualizations.NewSVGAssetWithPolicy(result.SVG, visualizations.SVGPolicyInlineRasterImages); err != nil {
				t.Fatalf("image SVG fails the inline-raster policy: %v", err)
			}
			if _, err := visualizations.NewSVGAsset(result.SVG); err == nil {
				t.Fatal("the strict shared validator accepted an <image>; it must stay strict")
			}
			if !strings.Contains(string(result.SVG), `filter="`+imageInvertFilter+`"`) {
				t.Error("dark mode image is missing the reference's color-restoring filter")
			}
		})
	}
}

func TestRender_RejectsUnsupportedAndOversizedScenes(t *testing.T) {
	manyPoints := make([][]float64, maxPointsPerElement+1)
	for i := range manyPoints {
		manyPoints[i] = []float64{float64(i), 0}
	}
	tests := []struct {
		name    string
		source  []byte
		wantErr string
	}{
		{name: "malformed", source: []byte(`{`), wantErr: "invalid scene JSON"},
		{name: "version 3", source: []byte(`{"type":"excalidraw","version":3,"elements":[]}`), wantErr: "version 2"},
		{name: "unknown element", source: sceneJSON(t, []map[string]any{{"id": "x", "type": "magic-portal"}}, nil), wantErr: "unsupported element type"},
		{name: "huge dimension", source: sceneJSON(t, []map[string]any{{"id": "x", "type": "rectangle", "width": 1e9, "height": 10}}, nil), wantErr: "exceeds the supported size"},
		{name: "too many points", source: sceneJSON(t, []map[string]any{{"id": "x", "type": "line", "points": manyPoints}}, nil), wantErr: "points"},
		{name: "bad point", source: []byte(`{"type":"excalidraw","version":2,"elements":[{"id":"x","type":"line","points":[[0]]}]}`), wantErr: "finite"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Render(tt.source, Options{}); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Render() error = %v, want %q", err, tt.wantErr)
			}
		})
	}
	if _, err := Render(sceneJSON(t, []map[string]any{roughRect(3)}, nil), Options{MaxBytes: 200}); !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("Render() with a tiny limit error = %v, want ErrOutputTooLarge", err)
	}
}

func TestRender_EmbedsOnlyBundledFontsForUsedCharacters(t *testing.T) {
	result, err := Render(sceneJSON(t, []map[string]any{
		{"id": "a", "type": "text", "x": 0, "y": 0, "width": 50, "height": 25, "text": "abc", "fontFamily": 5},
		{"id": "b", "type": "text", "x": 0, "y": 30, "width": 50, "height": 25, "text": "Привет", "fontFamily": 5},
		{"id": "c", "type": "text", "x": 0, "y": 60, "width": 50, "height": 25, "text": "local", "fontFamily": 2},
	}, nil), Options{})
	if err != nil {
		t.Fatal(err)
	}
	families := cssFontFamilies(string(result.SVG))
	if strings.Join(families, ",") != "Excalifont" {
		t.Fatalf("embedded families = %v, want only Excalifont (Helvetica is a local font)", families)
	}
	if got := strings.Count(string(result.SVG), "@font-face"); got != 2 {
		t.Fatalf("want the Latin and Cyrillic Excalifont files, got %d @font-face rules", got)
	}
	if strings.Contains(string(result.SVG), "http") && strings.Contains(string(result.SVG), "url(http") {
		t.Fatal("font CSS references a remote URL")
	}
}

func TestJSNumberFormatting(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{0, "0"}, {math.Copysign(0, -1), "0"}, {1, "1"}, {-2.5, "-2.5"}, {math.Nextafter(0.3, 1), "0.30000000000000004"},
		{17.619999999999997, "17.619999999999997"}, {1e21, "1e+21"}, {1.5e-7, "1.5e-7"}, {123456789012, "123456789012"},
		{0.000001, "0.000001"},
	}
	for _, tt := range tests {
		if got := jsNumber(tt.in); got != tt.want {
			t.Errorf("jsNumber(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
	fixed := []struct {
		in   float64
		want string
	}{
		{0.125, "0.13"}, {-0.125, "-0.13"}, {2.675, "2.67"}, {1.005, "1"}, {3.14159, "3.14"}, {-0.001, "0"}, {10, "10"}, {1.5, "1.5"},
	}
	for _, tt := range fixed {
		if got := jsFixed2(tt.in); got != tt.want {
			t.Errorf("jsFixed2(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestRoughRandomMatchesJavaScript(t *testing.T) {
	// Values printed by rough.js's Random in Node.js; the second seed checks
	// 32-bit wrap-around in Math.imul.
	for _, tt := range []struct {
		seed int64
		want []float64
	}{
		{seed: 11, want: []float64{0.000247257296, 0.935356935021, 0.614610376302}},
		{seed: 2147483647, want: []float64{0.9999775220640004, 0.9149675513617694}},
	} {
		r := newRoughRandom(tt.seed)
		for i, want := range tt.want {
			if got := r.next(); math.Abs(got-want) > 1e-12 {
				t.Fatalf("seed %d value %d = %.16f, want %.16f", tt.seed, i, got, want)
			}
		}
	}
}

func FuzzRender(f *testing.F) {
	for _, name := range []string{"rect-sharp-hachure", "arrow-curved-label", "text-injection", "image-png", "frames"} {
		data, err := os.ReadFile(filepath.Join("testdata", "cases", name+".excalidraw"))
		if err == nil {
			f.Add(data)
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		result, err := Render(data, Options{MaxBytes: 1 << 20})
		if err != nil {
			return
		}
		if _, err := visualizations.NewSVGAssetWithPolicy(result.SVG, visualizations.SVGPolicyInlineRasterImages); err != nil {
			t.Fatalf("rendered SVG fails validation: %v\n%s", err, result.SVG)
		}
	})
}

// allocatedBytes reports the bytes fn allocates. Package tests do not run in
// parallel, so the process-wide counter measures fn alone.
func allocatedBytes(fn func()) uint64 {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// closedZigzag is a closed line whose points alternate between y=0 and
// y=height. With a hachure fill every edge is active on every scan line, so
// the fill grows with points² while the JSON grows with points.
func closedZigzag(points int, height float64) map[string]any {
	pts := make([][]float64, 0, points+1)
	for i := 0; i < points; i++ {
		y := 0.0
		if i%2 == 1 {
			y = height
		}
		pts = append(pts, []float64{float64(i), y})
	}
	pts = append(pts, []float64{0, 0})
	return map[string]any{"id": "zigzag", "type": "line", "points": pts, "backgroundColor": "#ff0000", "fillStyle": "hachure", "roughness": 0, "strokeWidth": 1}
}

func TestRender_FillWorkFailsEarlyWithBoundedAllocation(t *testing.T) {
	// Before the shared work budget this ~10 KB scene allocated about 352 MB
	// before the SVG size check rejected it.
	source := sceneJSON(t, []map[string]any{closedZigzag(1000, 2000)}, nil)
	var err error
	allocated := allocatedBytes(func() { _, err = Render(source, Options{}) })
	if !errors.Is(err, ErrOutputTooLarge) || !strings.Contains(err.Error(), "work budget") {
		t.Fatalf("Render() error = %v, want the work-budget ErrOutputTooLarge", err)
	}
	if allocated > 96<<20 {
		t.Fatalf("Render() allocated %d MB before failing; want an early failure", allocated>>20)
	}

	// A fill with more edges than the cap fails before scanning.
	tooManyEdges := sceneJSON(t, []map[string]any{closedZigzag(maxFillEdges+2, 10)}, nil)
	if _, err := Render(tooManyEdges, Options{}); !errors.Is(err, ErrOutputTooLarge) || !strings.Contains(err.Error(), "edges") {
		t.Fatalf("Render() error = %v, want the fill-edge limit", err)
	}
}

func TestRender_BudgetNeverRejectsOutputThatFits(t *testing.T) {
	// The budget is derived from MaxBytes. Every reference scene must still
	// render, byte for byte, with MaxBytes set to its own SVG size.
	cases, err := filepath.Glob(filepath.Join("testdata", "cases", "*.excalidraw"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range cases {
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		full, err := Render(source, Options{})
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		tight, err := Render(source, Options{MaxBytes: len(full.SVG)})
		if err != nil {
			t.Fatalf("%s: Render() with MaxBytes = its own size: %v", path, err)
		}
		if !bytes.Equal(full.SVG, tight.SVG) {
			t.Fatalf("%s: the budget changed the output", path)
		}
	}
}

func TestTruncateHelvetica_LinearAndMatchesNaiveMeasure(t *testing.T) {
	naive := func(s string, fontSize, maxWidth float64) string {
		runes := []rune(s)
		for i := len(runes); i > 0; i-- {
			if candidate := string(runes[:i]) + "..."; measureHelvetica(candidate, fontSize) <= maxWidth {
				return candidate
			}
		}
		return s
	}
	for _, name := range []string{"", "W", "Frame", "Iteration planning", "Привет мир", strings.Repeat("Wi", 200)} {
		for _, width := range []float64{0, 5, 20, 47.3, 100, 1000} {
			if got, want := truncateHelvetica(name, frameNameFontSize, width), naive(name, frameNameFontSize, width); got != want {
				t.Errorf("truncateHelvetica(%q, %v) = %q, want %q", name, width, got, want)
			}
		}
	}

	// Before the prefix sums a 20,000-character name took 1.8 s and 402 MB.
	long := strings.Repeat("W", 20_000)
	source := sceneJSON(t, []map[string]any{{"id": "f", "type": "frame", "x": 0, "y": 0, "width": 100, "height": 100, "name": long}}, nil)
	var result Result
	var err error
	allocated := allocatedBytes(func() { result, err = Render(source, Options{}) })
	if err != nil {
		t.Fatal(err)
	}
	if allocated > 8<<20 {
		t.Fatalf("a long frame name allocated %d MB", allocated>>20)
	}
	if !strings.Contains(strings.Join(result.Diagnostics, "\n"), "frame name is longer than") {
		t.Errorf("diagnostics = %v, want a note that the frame name was shortened", result.Diagnostics)
	}
}

func TestRender_RejectsOutOfRangeStyleNumbers(t *testing.T) {
	text := func(extra map[string]any) map[string]any {
		el := map[string]any{"id": "t", "type": "text", "x": 0, "y": 0, "width": 50, "height": 25, "text": "hi", "fontFamily": 5, "fontSize": 20}
		for k, v := range extra {
			el[k] = v
		}
		return el
	}
	freedraw := func(pressures []float64) map[string]any {
		return map[string]any{"id": "d", "type": "freedraw", "points": [][]float64{{0, 0}, {10, 10}}, "pressures": pressures}
	}
	rect := func(extra map[string]any) map[string]any {
		el := roughRect(1)
		for k, v := range extra {
			el[k] = v
		}
		return el
	}
	tests := []struct {
		name    string
		element map[string]any
		wantErr string
	}{
		// Before the range check, roughness 1e6 spent 2.7 s and 852 MB per element.
		{"huge roughness", rect(map[string]any{"type": "ellipse", "roughness": 1e6}), "roughness"},
		{"negative roughness", rect(map[string]any{"roughness": -1}), "roughness"},
		{"roughness above the slack", rect(map[string]any{"roughness": maxRoughness + 0.5}), "roughness"},
		{"negative roundness value", rect(map[string]any{"roundness": map[string]any{"type": 3, "value": -1e7}}), "roundness value"},
		{"huge roundness value", rect(map[string]any{"roundness": map[string]any{"type": 3, "value": 1e300}}), "roundness value"},
		{"huge font size", text(map[string]any{"fontSize": 1e308}), "font size"},
		{"negative font size", text(map[string]any{"fontSize": -4}), "font size"},
		{"huge line height", text(map[string]any{"lineHeight": 1e308}), "line height"},
		{"negative line height", text(map[string]any{"lineHeight": -1.25}), "line height"},
		{"huge font family", text(map[string]any{"fontFamily": 1e300}), "font family"},
		{"pressure above one", freedraw([]float64{0.5, 2}), "pressure"},
		{"negative pressure", freedraw([]float64{-0.1, 0.5}), "pressure"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Render(sceneJSON(t, []map[string]any{tt.element}, nil), Options{}); err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Render() error = %v, want %q", err, tt.wantErr)
			}
		})
	}
	for _, roughness := range []float64{0, 1, 2, maxRoughness} {
		if _, err := Render(sceneJSON(t, []map[string]any{rect(map[string]any{"roughness": roughness})}, nil), Options{}); err != nil {
			t.Errorf("roughness %v: %v", roughness, err)
		}
	}
}

func TestSeedFromJSON_MatchesToInt32(t *testing.T) {
	tests := []struct {
		in   float64
		want int64
	}{
		{11, 11}, {11.9, 11}, {-1, -1}, {1 << 31, 1 << 31}, {1<<32 + 11, 11}, {-(1<<32 + 11), -11},
		{math.Pow(2, 63) + 1<<12, 1 << 12}, {1e300, int64(math.Mod(1e300, 1<<32))},
	}
	for _, tt := range tests {
		got := seedFromJSON(tt.in)
		if got != tt.want {
			t.Errorf("seedFromJSON(%v) = %d, want %d", tt.in, got, tt.want)
		}
		// rough.js sees the same 32-bit seed as JavaScript's ToInt32.
		if a, b := newRoughRandom(got).next(), newRoughRandom(tt.want).next(); a != b {
			t.Errorf("seed %v: random sequence differs", tt.in)
		}
	}
	a, err := Render(sceneJSON(t, []map[string]any{roughRect(11)}, nil), Options{})
	if err != nil {
		t.Fatal(err)
	}
	wrapped := roughRect(0)
	wrapped["seed"] = float64(1<<32 + 11)
	b, err := Render(sceneJSON(t, []map[string]any{wrapped}, nil), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.SVG, b.SVG) {
		t.Fatal("seed 2^32+11 did not draw like seed 11")
	}
}
