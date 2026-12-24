package excalidrawsvg

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Limits keep a hostile or accidental scene from turning one fence into an
// unbounded build. Scenes beyond them fail with an actionable error.
const (
	MaxSceneBytes        = 4 << 20
	maxElements          = 20_000
	maxPointsPerElement  = 50_000
	maxCoordinate        = 1e7
	maxDimension         = 2e5
	maxImageBytes        = 3 << 20
	defaultExportPadding = 20
	// Excalidraw's roughness picker offers 0, 1, and 2. Larger values only
	// come from hand-edited scenes; the slack keeps those drawable while
	// bounding how far rough strokes can wander.
	maxRoughness = 4
	// maxLineHeight is a multiple of the font size; Excalidraw uses ~1.25.
	maxLineHeight = 100
	// maxFontFamily bounds the font-family id; Excalidraw's ids are below 10.
	maxFontFamily = 1 << 16
	// maxFrameNameRunes bounds a frame label before truncation. A frame
	// would need to be over 10,000 px wide to show that many characters.
	maxFrameNameRunes = 4096
)

const (
	roundnessLegacy               = 1
	roundnessProportionalRadius   = 2
	roundnessAdaptiveRadius       = 3
	defaultProportionalRadius     = 0.25
	defaultAdaptiveRadius         = 32
	lineConfirmThreshold          = 8
	roughnessCartoonist           = 2
	defaultFontFamilyExcalifont   = 5
	defaultFontSize               = 20
	defaultViewBackground         = "#ffffff"
	defaultStrokeColor            = "#1e1e1e"
	defaultBackgroundColor        = "transparent"
	elementTypeText               = "text"
	elementTypeImage              = "image"
	elementTypeFrame              = "frame"
	elementTypeMagicFrame         = "magicframe"
	elementTypeArrow              = "arrow"
	elementTypeLine               = "line"
	elementTypeFreedraw           = "freedraw"
	elementTypeRectangle          = "rectangle"
	elementTypeDiamond            = "diamond"
	elementTypeEllipse            = "ellipse"
	arrowheadArrow                = "arrow"
	textAlignCenter               = "center"
	textAlignRight                = "right"
	fillStyleSolid                = "solid"
	fillStyleZigzag               = "zigzag"
	paintNone                     = "none"
	arrowheadCircle               = "circle"
	arrowheadDiamond              = "diamond"
	arrowheadDiamondOutline       = "diamond_outline"
	arrowheadCrowfootOneOrMany    = "crowfoot_one_or_many"
	positionStart                 = "start"
	positionEnd                   = "end"
	mimeWebP                      = "image/webp"
	strokeStyleSolid              = "solid"
	strokeStyleDashed             = "dashed"
	strokeStyleDotted             = "dotted"
	frameNameOffsetY              = 3
	frameNameFontSize             = 14
	frameNameLineHeight           = 1.25
	frameNameColorLight           = "#999999"
	frameNameColorDark            = "#7a7a7a"
	frameStrokeColor              = "#bbb"
	frameStrokeWidth              = 2
	frameRadius                   = 8
	fontFamilyHelvetica           = 2
	excalidrawSceneVersionCurrent = 2
)

type rawScene struct {
	Type     string                     `json:"type"`
	Version  int                        `json:"version"`
	Elements []json.RawMessage          `json:"elements"`
	AppState map[string]json.RawMessage `json:"appState"`
	Files    map[string]rawFile         `json:"files"`
}

type rawFile struct {
	MimeType string `json:"mimeType"`
	ID       string `json:"id"`
	DataURL  string `json:"dataURL"`
}

type roundness struct {
	Type  int      `json:"type"`
	Value *float64 `json:"value"`
}

type boundElement struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

type imageCrop struct {
	X             float64 `json:"x"`
	Y             float64 `json:"y"`
	Width         float64 `json:"width"`
	Height        float64 `json:"height"`
	NaturalWidth  float64 `json:"naturalWidth"`
	NaturalHeight float64 `json:"naturalHeight"`
}

// rawElement holds the JSON fields the renderer reads. Pointer fields keep
// "missing" distinct from zero so restore defaults can follow Excalidraw.
type rawElement struct {
	ID               string          `json:"id"`
	Type             string          `json:"type"`
	X                *float64        `json:"x"`
	Y                *float64        `json:"y"`
	Width            *float64        `json:"width"`
	Height           *float64        `json:"height"`
	Angle            *float64        `json:"angle"`
	StrokeColor      string          `json:"strokeColor"`
	BackgroundColor  string          `json:"backgroundColor"`
	FillStyle        string          `json:"fillStyle"`
	StrokeWidth      *float64        `json:"strokeWidth"`
	StrokeStyle      *string         `json:"strokeStyle"`
	Roughness        *float64        `json:"roughness"`
	Opacity          *float64        `json:"opacity"`
	Seed             *float64        `json:"seed"`
	Roundness        *roundness      `json:"roundness"`
	StrokeSharpness  string          `json:"strokeSharpness"`
	IsDeleted        bool            `json:"isDeleted"`
	FrameID          *string         `json:"frameId"`
	ContainerID      *string         `json:"containerId"`
	BoundElements    []boundElement  `json:"boundElements"`
	Points           [][]float64     `json:"points"`
	Pressures        []float64       `json:"pressures"`
	SimulatePressure bool            `json:"simulatePressure"`
	StartArrowhead   json.RawMessage `json:"startArrowhead"`
	EndArrowhead     json.RawMessage `json:"endArrowhead"`
	Elbowed          bool            `json:"elbowed"`
	Text             *string         `json:"text"`
	OriginalText     *string         `json:"originalText"`
	FontSize         *float64        `json:"fontSize"`
	FontFamily       *float64        `json:"fontFamily"`
	TextAlign        string          `json:"textAlign"`
	LineHeight       *float64        `json:"lineHeight"`
	Name             *string         `json:"name"`
	FileID           *string         `json:"fileId"`
	Scale            []float64       `json:"scale"`
	Crop             *imageCrop      `json:"crop"`
	Link             *string         `json:"link"`
}

type element struct {
	id              string
	kind            string
	x, y            float64
	width, height   float64
	angle           float64
	strokeColor     string
	backgroundColor string
	fillStyle       string
	strokeWidth     float64
	strokeStyle     string
	roughness       float64
	opacity         float64
	seed            int64
	roundness       *roundness
	frameID         string
	containerID     string
	boundText       string
	points          []point
	pressures       []float64
	simulatePress   bool
	startArrowhead  string
	endArrowhead    string
	elbowed         bool
	text            string
	originalText    string
	fontSize        float64
	fontFamily      int
	textAlign       string
	lineHeight      float64
	name            string
	hasName         bool
	fileID          string
	scale           [2]float64
	crop            *imageCrop
}

type scene struct {
	elements       []*element
	viewBackground string
	exportBack     bool
	frameEnabled   bool
	frameName      bool
	frameOutline   bool
	frameClip      bool
	files          map[string]rawFile
}

// parseScene decodes and restores a scene, applying the defaults Excalidraw's
// restore step uses before export.
func parseScene(source []byte) (*scene, []string, error) {
	if len(source) > MaxSceneBytes {
		return nil, nil, fmt.Errorf("scene JSON exceeds the %d-byte limit", MaxSceneBytes)
	}
	decoder := json.NewDecoder(bytes.NewReader(source))
	var raw rawScene
	if err := decoder.Decode(&raw); err != nil {
		return nil, nil, fmt.Errorf("invalid scene JSON: %w", err)
	}
	if raw.Type != "excalidraw" || raw.Version != excalidrawSceneVersionCurrent || raw.Elements == nil {
		return nil, nil, errors.New("expected an Excalidraw version 2 scene with an elements array")
	}
	if len(raw.Elements) > maxElements {
		return nil, nil, fmt.Errorf("scene has %d elements; the native renderer supports at most %d", len(raw.Elements), maxElements)
	}
	s := &scene{
		viewBackground: defaultViewBackground,
		exportBack:     true,
		frameEnabled:   true,
		frameName:      true,
		frameOutline:   true,
		frameClip:      true,
		files:          raw.Files,
	}
	var diagnostics []string
	if value, ok := raw.AppState["viewBackgroundColor"]; ok {
		var color string
		if json.Unmarshal(value, &color) == nil && color != "" {
			s.viewBackground = color
		}
	}
	if value, ok := raw.AppState["exportBackground"]; ok {
		var flag bool
		if json.Unmarshal(value, &flag) == nil {
			s.exportBack = flag
		}
	}
	if value, ok := raw.AppState["frameRendering"]; ok {
		var fr struct {
			Enabled *bool `json:"enabled"`
			Name    *bool `json:"name"`
			Outline *bool `json:"outline"`
			Clip    *bool `json:"clip"`
		}
		if json.Unmarshal(value, &fr) == nil {
			assignBool(&s.frameEnabled, fr.Enabled)
			assignBool(&s.frameName, fr.Name)
			assignBool(&s.frameOutline, fr.Outline)
			assignBool(&s.frameClip, fr.Clip)
		}
	}
	for index, data := range raw.Elements {
		var re rawElement
		if err := json.Unmarshal(data, &re); err != nil {
			return nil, nil, fmt.Errorf("element %d: %w", index+1, err)
		}
		if re.IsDeleted {
			continue
		}
		el, notes, err := restoreElement(re)
		if err != nil {
			return nil, nil, fmt.Errorf("element %d (%s): %w", index+1, re.Type, err)
		}
		diagnostics = append(diagnostics, notes...)
		if el != nil {
			s.elements = append(s.elements, el)
		}
	}
	return s, diagnostics, nil
}

func assignBool(target, value *bool) {
	if value != nil {
		*target = *value
	}
}

func floatOr(value *float64, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return *value
}

// truthyFloat mirrors JavaScript's `value || fallback`.
func truthyFloat(value *float64, fallback float64) float64 {
	if value == nil || *value == 0 || math.IsNaN(*value) {
		return fallback
	}
	return *value
}

func finite(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > maxCoordinate {
			return false
		}
	}
	return true
}

func isUsingAdaptiveRadius(kind string) bool {
	switch kind {
	case elementTypeRectangle, "embeddable", "iframe", elementTypeImage:
		return true
	}
	return false
}

//nolint:gocyclo // Mirrors Excalidraw's restoreElement: one default rule per field and element type.
func restoreElement(re rawElement) (*element, []string, error) {
	el := &element{
		id:              re.ID,
		kind:            re.Type,
		x:               floatOr(re.X, 0),
		y:               floatOr(re.Y, 0),
		width:           truthyFloat(re.Width, 0),
		height:          truthyFloat(re.Height, 0),
		angle:           truthyFloat(re.Angle, 0),
		strokeColor:     re.StrokeColor,
		backgroundColor: re.BackgroundColor,
		fillStyle:       re.FillStyle,
		strokeWidth:     truthyFloat(re.StrokeWidth, 2),
		strokeStyle:     strokeStyleSolid,
		roughness:       floatOr(re.Roughness, 1),
		opacity:         floatOr(re.Opacity, 100),
		seed:            seedFromJSON(floatOr(re.Seed, 1)),
		roundness:       re.Roundness,
	}
	if re.StrokeStyle != nil {
		el.strokeStyle = *re.StrokeStyle
	}
	if el.strokeColor == "" {
		el.strokeColor = defaultStrokeColor
	}
	if el.backgroundColor == "" {
		el.backgroundColor = defaultBackgroundColor
	}
	if el.fillStyle == "" {
		el.fillStyle = fillStyleSolid
	}
	if el.roundness != nil && el.roundness.Type == 0 {
		el.roundness = nil
	}
	if el.roundness == nil && re.StrokeSharpness == "round" {
		rt := roundnessProportionalRadius
		if isUsingAdaptiveRadius(re.Type) {
			rt = roundnessAdaptiveRadius
		}
		el.roundness = &roundness{Type: rt}
	}
	if re.FrameID != nil {
		el.frameID = *re.FrameID
	}
	if re.ContainerID != nil {
		el.containerID = *re.ContainerID
	}
	for _, bound := range re.BoundElements {
		if bound.Type == elementTypeText && el.boundText == "" {
			el.boundText = bound.ID
		}
	}
	if !finite(el.x, el.y, el.angle, el.strokeWidth, el.roughness, el.opacity) ||
		!finite(el.width, el.height) || math.Abs(el.width) > maxDimension || math.Abs(el.height) > maxDimension {
		return nil, nil, errors.New("element geometry is not finite or exceeds the supported size")
	}
	if el.strokeWidth < 0 || el.strokeWidth > 1000 {
		return nil, nil, errors.New("stroke width is out of range")
	}
	if el.roughness < 0 || el.roughness > maxRoughness {
		return nil, nil, fmt.Errorf("roughness %g is outside the supported range 0 to %d", el.roughness, maxRoughness)
	}
	if el.roundness != nil && el.roundness.Value != nil {
		if v := *el.roundness.Value; math.IsNaN(v) || v < 0 || v > maxDimension {
			return nil, nil, fmt.Errorf("roundness value %g is outside the supported range 0 to %g", v, float64(maxDimension))
		}
	}
	var notes []string
	switch re.Type {
	case elementTypeLine, elementTypeArrow:
		if err := restoreLinear(el, re); err != nil {
			return nil, nil, err
		}
	case elementTypeFreedraw:
		if err := restorePoints(el, re.Points); err != nil {
			return nil, nil, err
		}
		if err := validatePressures(re.Pressures); err != nil {
			return nil, nil, err
		}
		el.pressures = re.Pressures
		el.simulatePress = re.SimulatePressure
	case elementTypeText:
		if err := restoreText(el, re); err != nil {
			return nil, nil, err
		}
		if el.text == "" {
			return nil, nil, nil
		}
	case elementTypeImage:
		if re.FileID != nil {
			el.fileID = *re.FileID
		}
		el.scale = [2]float64{1, 1}
		if len(re.Scale) == 2 && finite(re.Scale[0], re.Scale[1]) {
			el.scale = [2]float64{re.Scale[0], re.Scale[1]}
		}
		if re.Crop != nil {
			c := *re.Crop
			if !finite(c.X, c.Y, c.Width, c.Height, c.NaturalWidth, c.NaturalHeight) || c.Width <= 0 || c.Height <= 0 || c.NaturalWidth <= 0 || c.NaturalHeight <= 0 {
				return nil, nil, errors.New("image crop is invalid")
			}
			el.crop = &c
		}
	case elementTypeFrame, elementTypeMagicFrame:
		if re.Name != nil {
			el.name = *re.Name
			el.hasName = true
			if runes := []rune(el.name); len(runes) > maxFrameNameRunes {
				el.name = string(runes[:maxFrameNameRunes])
				notes = append(notes, fmt.Sprintf("element %s: frame name is longer than %d characters and was shortened", el.id, maxFrameNameRunes))
			}
		}
	case elementTypeRectangle, elementTypeDiamond, elementTypeEllipse:
	default:
		return nil, nil, fmt.Errorf("unsupported element type %q", re.Type)
	}
	if el.fillStyle != fillStyleSolid && el.fillStyle != "hachure" && el.fillStyle != "cross-hatch" && el.fillStyle != fillStyleZigzag {
		notes = append(notes, fmt.Sprintf("element %s: fill style %q is drawn as hachure", el.id, el.fillStyle))
	}
	return el, notes, nil
}

// seedFromJSON reduces a seed the way JavaScript's ToInt32 does before
// Math.imul: truncate, then wrap modulo 2^32. Converting a float64 of 2^63
// or more straight to int64 is implementation-defined in Go.
func seedFromJSON(v float64) int64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return int64(math.Mod(math.Trunc(v), 1<<32))
}

// validatePressures accepts pointer-event pressures, which lie in [0, 1].
func validatePressures(pressures []float64) error {
	if len(pressures) > maxPointsPerElement {
		return fmt.Errorf("element has %d pressures; at most %d are supported", len(pressures), maxPointsPerElement)
	}
	for _, p := range pressures {
		if math.IsNaN(p) || p < 0 || p > 1 {
			return fmt.Errorf("pressure %g is outside the supported range 0 to 1", p)
		}
	}
	return nil
}

func restorePoints(el *element, raw [][]float64) error {
	if len(raw) > maxPointsPerElement {
		return fmt.Errorf("element has %d points; at most %d are supported", len(raw), maxPointsPerElement)
	}
	el.points = make([]point, 0, len(raw))
	for _, p := range raw {
		if len(p) < 2 || !finite(p[0], p[1]) {
			return errors.New("element points must be finite [x, y] pairs")
		}
		el.points = append(el.points, point{p[0], p[1]})
	}
	return nil
}

func rawArrowhead(raw json.RawMessage, fallback string) string {
	if len(raw) == 0 {
		return fallback
	}
	var value *string
	if json.Unmarshal(raw, &value) != nil || value == nil {
		return ""
	}
	return *value
}

func restoreLinear(el *element, re rawElement) error {
	if err := restorePoints(el, re.Points); err != nil {
		return err
	}
	endDefault := ""
	if re.Type == elementTypeArrow {
		endDefault = arrowheadArrow
	}
	el.startArrowhead = rawArrowhead(re.StartArrowhead, "")
	el.endArrowhead = rawArrowhead(re.EndArrowhead, endDefault)
	el.elbowed = re.Type == elementTypeArrow && re.Elbowed
	if len(el.points) < 2 {
		el.points = []point{{0, 0}, {el.width, el.height}}
	}
	if el.points[0] != (point{0, 0}) {
		ox, oy := el.points[0][0], el.points[0][1]
		for i := range el.points {
			el.points[i] = point{el.points[i][0] - ox, el.points[i][1] - oy}
		}
		el.x += ox
		el.y += oy
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range el.points {
		minX = math.Min(minX, p[0])
		minY = math.Min(minY, p[1])
		maxX = math.Max(maxX, p[0])
		maxY = math.Max(maxY, p[1])
	}
	el.width = maxX - minX
	el.height = maxY - minY
	return nil
}

func restoreText(el *element, re rawElement) error {
	if re.Text != nil {
		el.text = strings.ReplaceAll(strings.ReplaceAll(*re.Text, "\r\n", "\n"), "\r", "\n")
	}
	el.originalText = el.text
	if re.OriginalText != nil && *re.OriginalText != "" {
		el.originalText = *re.OriginalText
	}
	el.fontSize = floatOr(re.FontSize, defaultFontSize)
	if math.IsNaN(el.fontSize) || el.fontSize < 0 || el.fontSize > maxDimension {
		return fmt.Errorf("font size %g is outside the supported range 0 to %g", el.fontSize, float64(maxDimension))
	}
	fontFamily := floatOr(re.FontFamily, defaultFontFamilyExcalifont)
	if math.IsNaN(fontFamily) || fontFamily < 0 || fontFamily > maxFontFamily {
		return fmt.Errorf("font family %g is out of range", fontFamily)
	}
	el.fontFamily = int(fontFamily)
	el.textAlign = re.TextAlign
	if el.textAlign == "" {
		el.textAlign = "left"
	}
	switch {
	case re.LineHeight != nil && *re.LineHeight != 0:
		el.lineHeight = *re.LineHeight
	case el.height != 0 && el.fontSize != 0:
		el.lineHeight = el.height / float64(len(strings.Split(el.text, "\n"))) / el.fontSize
	default:
		el.lineHeight = fontMetricsFor(el.fontFamily).lineHeight
	}
	if math.IsNaN(el.lineHeight) || el.lineHeight < 0 || el.lineHeight > maxLineHeight {
		return fmt.Errorf("line height %g is outside the supported range 0 to %d", el.lineHeight, maxLineHeight)
	}
	return nil
}
