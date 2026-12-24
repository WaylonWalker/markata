package excalidrawsvg

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Version identifies the native renderer's output contract. Change it
// whenever a code change can alter generated SVG bytes, so content-addressed
// caches and published assets are refreshed.
const Version = "markata-excalidraw-native-v1"

const (
	themeFilter       = "invert(93%) hue-rotate(180deg)"
	imageInvertFilter = "invert(100%) hue-rotate(180deg) saturate(1.25)"
	svgNamespace      = "http://www.w3.org/2000/svg"
)

// Options controls theme and output limits.
type Options struct {
	// DarkMode applies Excalidraw's dark export filter.
	DarkMode bool
	// MaxBytes bounds the generated SVG. Zero means 4 MiB.
	MaxBytes int
}

// Result is a rendered scene plus diagnostics for anything the native
// renderer approximated or skipped.
type Result struct {
	SVG         []byte
	Diagnostics []string
}

// maxCanvasPixels matches the shared SVG validator's dimension limit.
const maxCanvasPixels = 100000

// ErrOutputTooLarge reports a scene whose SVG would exceed Options.MaxBytes.
var ErrOutputTooLarge = errors.New("rendered Excalidraw SVG exceeds the size limit")

type renderer struct {
	renderContext
	opts        Options
	offsetX     float64
	offsetY     float64
	background  string
	body        bytes.Buffer
	symbols     []string
	symbolSeen  map[string]bool
	diagnostics []string
	files       map[string]rawFile
	maxBytes    int
}

// Render converts Excalidraw scene JSON into a self-contained static SVG. It
// never starts a browser, subprocess, or network request.
func Render(source []byte, opts Options) (Result, error) {
	s, diagnostics, err := parseScene(source)
	if err != nil {
		return Result{}, err
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = 4 << 20
	}
	r := &renderer{
		opts:        opts,
		diagnostics: diagnostics,
		files:       s.files,
		symbolSeen:  map[string]bool{},
		maxBytes:    maxBytes,
	}
	r.budget = newWorkBudget(maxBytes)
	r.background = safeColor(s.viewBackground, defaultViewBackground, "viewBackgroundColor", &r.diagnostics)
	for _, el := range s.elements {
		el.strokeColor = safeColor(el.strokeColor, defaultStrokeColor, "element "+el.id+" strokeColor", &r.diagnostics)
		el.backgroundColor = safeColor(el.backgroundColor, defaultBackgroundColor, "element "+el.id+" backgroundColor", &r.diagnostics)
	}

	renderElements := s.elements
	if s.frameEnabled && s.frameName {
		renderElements = addFrameLabels(s.elements, opts.DarkMode)
	}
	r.byID = make(map[string]*element, len(renderElements))
	for _, el := range renderElements {
		if _, exists := r.byID[el.id]; !exists {
			r.byID[el.id] = el
		}
	}

	minX, minY, maxX, maxY := r.commonBounds(rootElements(renderElements))
	if err := r.budget.err(); err != nil {
		return Result{}, err
	}
	padding := float64(defaultExportPadding)
	width := math.Abs(minX-maxX) + padding*2
	height := math.Abs(minY-maxY) + padding*2
	if !finite(width, height) || width <= 0 || height <= 0 || width > maxCanvasPixels || height > maxCanvasPixels {
		return Result{}, fmt.Errorf("scene canvas is %s×%s px; static SVG supports at most %d px per side", jsNumber(width), jsNumber(height), maxCanvasPixels)
	}
	r.offsetX = -minX + padding
	r.offsetY = -minY + padding

	fontFaces, err := fontFaceDeclarations(s.elements)
	if err != nil {
		return Result{}, err
	}

	if s.exportBack && r.background != "" {
		fmt.Fprintf(&r.body, `<rect x="0" y="0" width="%s" height="%s" fill="%s"/>`, jsNumber(width), jsNumber(height), attr(r.background))
	}
	if err := r.renderScene(renderElements, s); err != nil {
		return Result{}, err
	}

	svg, err := r.document(width, height, fontFaces)
	if err != nil {
		return Result{}, err
	}
	return Result{SVG: svg, Diagnostics: r.diagnostics}, nil
}

// document wraps the rendered body in the root svg element and defs.
func (r *renderer) document(width, height float64, fontFaces []string) ([]byte, error) {
	var out bytes.Buffer
	out.Grow(r.body.Len() + 4096)
	fmt.Fprintf(&out, `<svg version="1.1" xmlns="%s" viewBox="0 0 %s %s" width="%s" height="%s"`, svgNamespace, jsNumber(width), jsNumber(height), jsNumber(width), jsNumber(height))
	if r.opts.DarkMode {
		out.WriteString(` filter="` + themeFilter + `"`)
	}
	out.WriteString(`><defs>`)
	for i := len(r.symbols) - 1; i >= 0; i-- {
		out.WriteString(r.symbols[i])
	}
	out.WriteString(`<style class="style-fonts">`)
	out.WriteString("\n      " + strings.Join(fontFaces, "\n      "))
	out.WriteString(`</style></defs>`)
	out.Write(r.body.Bytes())
	out.WriteString(`</svg>`)
	if out.Len() > r.maxBytes {
		return nil, fmt.Errorf("%w (%d bytes, limit %d)", ErrOutputTooLarge, out.Len(), r.maxBytes)
	}
	return out.Bytes(), nil
}

func rootElements(elements []*element) []*element {
	frames := map[string]bool{}
	for _, el := range elements {
		if el.kind == elementTypeFrame || el.kind == elementTypeMagicFrame {
			frames[el.id] = true
		}
	}
	var roots []*element
	for _, el := range elements {
		if frames[el.id] || el.frameID == "" || !frames[el.frameID] {
			roots = append(roots, el)
		}
	}
	return roots
}

func (r *renderer) commonBounds(elements []*element) (minX, minY, maxX, maxY float64) {
	if len(elements) == 0 {
		return 0, 0, 0, 0
	}
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	for _, el := range elements {
		b := r.elementBounds(el)
		minX = math.Min(minX, b[0])
		minY = math.Min(minY, b[1])
		maxX = math.Max(maxX, b[2])
		maxY = math.Max(maxY, b[3])
	}
	return
}

// addFrameLabels inserts the frame-name text the reference exporter draws
// above each frame.
func addFrameLabels(elements []*element, darkMode bool) []*element {
	out := make([]*element, 0, len(elements)+4)
	for _, el := range elements {
		if el.kind == elementTypeFrame || el.kind == elementTypeMagicFrame {
			name := el.name
			if !el.hasName {
				name = "Frame"
				if el.kind == elementTypeMagicFrame {
					name = "AI Frame"
				}
			}
			color := frameNameColorLight
			if darkMode {
				color = frameNameColorDark
			}
			lineHeightPx := float64(frameNameFontSize) * frameNameLineHeight
			label := &element{
				id:              "frame-label:" + el.id,
				kind:            elementTypeText,
				x:               el.x,
				y:               el.y - frameNameOffsetY,
				width:           measureHelvetica(name, frameNameFontSize),
				height:          lineHeightPx,
				strokeColor:     color,
				backgroundColor: defaultBackgroundColor,
				opacity:         100,
				text:            name,
				originalText:    name,
				fontSize:        frameNameFontSize,
				fontFamily:      fontFamilyHelvetica,
				textAlign:       "left",
				lineHeight:      frameNameLineHeight,
			}
			label.y -= label.height
			if label.width > el.width {
				label.text = truncateHelvetica(name, frameNameFontSize, el.width)
				label.width = el.width
			}
			out = append(out, label)
		}
		out = append(out, el)
	}
	return out
}

func (r *renderer) renderScene(elements []*element, s *scene) error {
	for _, el := range elements {
		if el.kind == elementTypeText && el.containerID != "" {
			if _, ok := r.byID[el.containerID]; ok {
				continue
			}
		}
		shape, err := r.renderElement(el, s, el.x+r.offsetX, el.y+r.offsetY)
		if err != nil {
			return err
		}
		if text := r.boundTextElement(el); text != nil {
			if _, err := r.renderElementWithShape(text, s, text.x+r.offsetX, text.y+r.offsetY, shape); err != nil {
				return err
			}
		}
		if err := r.budget.err(); err != nil {
			return err
		}
		if r.body.Len() > r.maxBytes {
			return fmt.Errorf("%w (limit %d bytes)", ErrOutputTooLarge, r.maxBytes)
		}
	}
	return nil
}

func (r *renderer) renderElement(el *element, s *scene, offX, offY float64) (*drawable, error) {
	return r.renderElementWithShape(el, s, offX, offY, nil)
}

func (r *renderer) frameOf(el *element) *element {
	if el.frameID == "" {
		return nil
	}
	frame := r.byID[el.frameID]
	if frame == nil || (frame.kind != elementTypeFrame && frame.kind != elementTypeMagicFrame) {
		return nil
	}
	return frame
}

// renderElementWithShape ports renderElementToSvg.
//
// already generated shape of an arrow whose label is being drawn.
//
//nolint:gocyclo // One case per element type, mirroring the reference switch. containerShape is the
func (r *renderer) renderElementWithShape(el *element, s *scene, offX, offY float64, containerShape *drawable) (*drawable, error) {
	c := r.absoluteCoords(el, nil)
	cx := (c.x2-c.x1)/2 - (el.x - c.x1)
	cy := (c.y2-c.y1)/2 - (el.y - c.y1)
	if el.kind == elementTypeText {
		if container := r.container(el); container != nil && container.kind == elementTypeArrow {
			cc := r.absoluteCoords(container, containerShape)
			pos := r.boundTextPosition(container, el, containerShape)
			cx = (cc.x2-cc.x1)/2 - (pos[0] - cc.x1)
			cy = (cc.y2-cc.y1)/2 - (pos[1] - cc.y1)
			offX = offX + pos[0] - el.x
			offY = offY + pos[1] - el.y
		}
	}
	degree := 180 * el.angle / math.Pi
	frameOpacity := 100.0
	if frame := r.frameOf(el); frame != nil {
		frameOpacity = frame.opacity
	}
	opacity := frameOpacity * el.opacity / 10000
	transform := "translate(" + jsNumber(offX) + " " + jsNumber(offY) + ") rotate(" + jsNumber(degree) + " " + jsNumber(cx) + " " + jsNumber(cy) + ")"
	opacityAttrs := ""
	if opacity != 1 {
		o := jsNumber(opacity)
		opacityAttrs = ` stroke-opacity="` + o + `" fill-opacity="` + o + `"`
	}
	w := &r.body
	switch el.kind {
	case elementTypeRectangle, elementTypeDiamond, elementTypeEllipse:
		shapes := elementShapes(el, r.background, r.budget)
		for _, d := range shapes {
			w.WriteString(`<g` + opacityAttrs + ` stroke-linecap="round" transform="` + transform + `">`)
			writeDrawableSets(w, d)
			w.WriteString(`</g>`)
		}
	case elementTypeLine, elementTypeArrow:
		shapes := elementShapes(el, r.background, r.budget)
		var shapeRef *drawable
		if len(shapes) > 0 {
			shapeRef = &shapes[0]
		}
		text := r.boundTextElement(el)
		maskID := ""
		var mask string
		if text != nil {
			maskID = "mask-" + safeID(el.id)
			pos := r.boundTextPosition(el, text, shapeRef)
			maskX := offX + pos[0] - el.x
			maskY := offY + pos[1] - el.y
			mask = `<mask id="` + maskID + `"><rect x="0" y="0" fill="#fff" width="` + jsNumber(el.width+100+offX) + `" height="` + jsNumber(el.height+100+offY) + `"/>` +
				`<rect x="` + jsNumber(maskX) + `" y="` + jsNumber(maskY) + `" fill="#000" width="` + jsNumber(text.width) + `" height="` + jsNumber(text.height) + `" opacity="1"/></mask>`
		}
		w.WriteString(`<g`)
		if maskID != "" {
			w.WriteString(` mask="url(#` + maskID + `)"`)
		}
		w.WriteString(` stroke-linecap="round">`)
		loopFill := el.kind == elementTypeLine && isPathALoop(el.points) && el.backgroundColor != defaultBackgroundColor
		for _, d := range shapes {
			w.WriteString(`<g` + opacityAttrs + ` transform="` + transform + `"`)
			if loopFill {
				w.WriteString(` fill-rule="evenodd"`)
			}
			w.WriteString(`>`)
			writeDrawableSets(w, d)
			w.WriteString(`</g>`)
		}
		w.WriteString(`</g>`)
		w.WriteString(mask)
		return shapeRef, nil
	case elementTypeFreedraw:
		shapes := elementShapes(el, r.background, r.budget)
		w.WriteString(`<g` + opacityAttrs + ` transform="` + transform + `" stroke="none">`)
		for _, d := range shapes {
			writeDrawableSets(w, d)
		}
		w.WriteString(`<path fill="` + attr(el.strokeColor) + `" d="` + attr(freedrawPath(el.points, el.pressures, el.simulatePress, el.strokeWidth)) + `"/>`)
		w.WriteString(`</g>`)
	case elementTypeImage:
		return nil, r.renderImage(el, offX, offY, cx, cy, degree, opacity)
	case elementTypeFrame, elementTypeMagicFrame:
		if s.frameEnabled && s.frameOutline {
			fmt.Fprintf(w, `<rect transform="%s" width="%spx" height="%spx" rx="%d" ry="%d" fill="none" stroke="%s" stroke-width="%d"/>`,
				transform, jsNumber(el.width), jsNumber(el.height), frameRadius, frameRadius, frameStrokeColor, frameStrokeWidth)
		}
	case elementTypeText:
		r.renderText(el, transform, opacityAttrs)
	}
	return nil, nil
}

func (r *renderer) renderText(el *element, transform, opacityAttrs string) {
	w := &r.body
	w.WriteString(`<g` + opacityAttrs + ` transform="` + transform + `">`)
	lines := strings.Split(el.text, "\n")
	lineHeightPx := el.fontSize * el.lineHeight
	horizontal := 0.0
	switch el.textAlign {
	case textAlignCenter:
		horizontal = el.width / 2
	case textAlignRight:
		horizontal = el.width
	}
	m := verticalOffsetMetrics(el.fontFamily)
	fontSizeEm := el.fontSize / m.unitsPerEm
	lineGap := (lineHeightPx - fontSizeEm*m.ascender + fontSizeEm*m.descender) / 2
	vertical := fontSizeEm*m.ascender + lineGap
	direction := "ltr"
	if isRTL(el.text) {
		direction = "rtl"
	}
	anchor := "start"
	switch {
	case el.textAlign == textAlignCenter:
		anchor = "middle"
	case el.textAlign == textAlignRight || direction == "rtl":
		anchor = "end"
	}
	family := attr(fontFamilyString(el.fontFamily))
	for i, line := range lines {
		fmt.Fprintf(w, `<text x="%s" y="%s" font-family="%s" font-size="%spx" fill="%s" text-anchor="%s" style="white-space: pre;" direction="%s" dominant-baseline="alphabetic">`,
			jsNumber(horizontal), jsNumber(float64(i)*lineHeightPx+vertical), family, jsNumber(el.fontSize), attr(el.strokeColor), anchor, direction)
		w.WriteString(text(line))
		w.WriteString(`</text>`)
	}
	w.WriteString(`</g>`)
}

// Excalidraw's isRTL: text is right-to-left when an RTL character appears
// before any left-to-right character.
var (
	ltrRanges = []runeRange{{'A', 'Z'}, {'a', 'z'}, {0xC0, 0xD6}, {0xD8, 0xF6}, {0xF8, 0x2B8}, {0x300, 0x590},
		{0x800, 0x1FFF}, {0x2C00, 0xFB1C}, {0xFDFE, 0xFE6F}, {0xFEFD, 0xFFFF}}
	rtlRanges = []runeRange{{0x591, 0x7FF}, {0xFB1D, 0xFDFD}, {0xFE70, 0xFEFC}}
)

func inRanges(r rune, ranges []runeRange) bool {
	for _, rr := range ranges {
		if r >= rr.lo && r <= rr.hi {
			return true
		}
	}
	return false
}

func isRTL(s string) bool {
	for _, r := range s {
		if inRanges(r, ltrRanges) {
			return false
		}
		if inRanges(r, rtlRanges) {
			return true
		}
	}
	return false
}

// writeDrawableSets ports RoughSVG.draw for the sets of one drawable.
func writeDrawableSets(w *bytes.Buffer, d drawable) {
	o := d.o
	for _, set := range d.sets {
		switch set.kind {
		case setPath:
			w.WriteString(`<path d="` + opsToPath(set) + `" stroke="` + attr(o.stroke) + `" stroke-width="` + jsNumber(o.strokeWidth) + `" fill="none"`)
			if len(o.strokeLineDash) > 0 {
				w.WriteString(` stroke-dasharray="` + dashString(o.strokeLineDash) + `"`)
			}
			w.WriteString(`/>`)
		case setFillPath:
			w.WriteString(`<path d="` + opsToPath(set) + `" stroke="none" stroke-width="0" fill="` + attr(o.fill) + `"`)
			if d.shape == "curve" || d.shape == "polygon" {
				w.WriteString(` fill-rule="evenodd"`)
			}
			w.WriteString(`/>`)
		case setFillSketch:
			weight := o.fillWeight
			if weight < 0 {
				weight = o.strokeWidth / 2
			}
			w.WriteString(`<path d="` + opsToPath(set) + `" stroke="` + attr(o.fill) + `" stroke-width="` + jsNumber(weight) + `" fill="none"/>`)
		}
	}
}

func dashString(values []float64) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = jsNumber(v)
	}
	return strings.Join(parts, " ")
}

// safeID derives a short, attribute- and CSS-safe identifier from an
// author-controlled element id.
func safeID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}
