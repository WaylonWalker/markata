package excalidrawsvg

// This file is a Go port of the parts of rough.js 4.6 that Excalidraw uses to
// draw its hand-drawn shapes, together with its hachure-fill,
// points-on-curve, and points-on-path helpers.
//
// rough.js, hachure-fill, points-on-curve, and points-on-path:
// Copyright (c) 2019 Preet Shihn. Released under the MIT License.
// The full license text is in third_party/roughjs/LICENSE.
//
// The port keeps the original evaluation order of every pseudo-random call:
// the output of a seeded shape depends on that order, and matching it is what
// lets native output reproduce the strokes of Excalidraw's own exporter.

import (
	"fmt"
	"math"
	"sort"
)

type opKind uint8

const (
	opMove opKind = iota
	opBCurveTo
	opLineTo
)

type roughOp struct {
	kind opKind
	data []float64
}

type opSetKind uint8

const (
	setPath opSetKind = iota
	setFillPath
	setFillSketch
)

type opSet struct {
	kind opSetKind
	ops  []roughOp
}

type drawable struct {
	shape string
	sets  []opSet
	o     *roughOptions
}

type point = [2]float64

// roughOptions mirrors rough.js options. Copying the struct copies the
// randomizer pointer, which matches JavaScript's Object.assign semantics: a
// copy made after the source started drawing shares its random sequence.
type roughOptions struct {
	maxRandomnessOffset    float64
	roughness              float64
	bowing                 float64
	stroke                 string
	strokeWidth            float64
	curveTightness         float64
	curveFitting           float64
	curveStepCount         float64
	fillStyle              string
	fillWeight             float64
	hachureAngle           float64
	hachureGap             float64
	dashOffset             float64
	dashGap                float64
	zigzagOffset           float64
	seed                   int64
	disableMultiStroke     bool
	disableMultiStrokeFill bool
	preserveVertices       bool
	fillShapeRoughnessGain float64
	fill                   string
	strokeLineDash         []float64

	randomizer *roughRandom
	// budget is shared by every copy of the options, like randomizer.
	budget *workBudget
}

func defaultRoughOptions() roughOptions {
	return roughOptions{
		maxRandomnessOffset:    2,
		roughness:              1,
		bowing:                 1,
		stroke:                 "#000",
		strokeWidth:            1,
		curveTightness:         0,
		curveFitting:           0.95,
		curveStepCount:         9,
		fillStyle:              "hachure",
		fillWeight:             -1,
		hachureAngle:           -41,
		hachureGap:             -1,
		dashOffset:             -1,
		dashGap:                -1,
		zigzagOffset:           -1,
		fillShapeRoughnessGain: 0.8,
	}
}

func (o *roughOptions) clone() *roughOptions {
	c := *o
	return &c
}

// roughRandom is rough.js's Park-Miller generator. A zero seed falls back to
// Math.random in JavaScript; the native renderer substitutes a fixed seed so
// output stays deterministic.
type roughRandom struct {
	seed int32
}

func newRoughRandom(seed int64) *roughRandom {
	s := int32(uint32(seed)) //nolint:gosec // Math.imul truncates the seed to 32 bits; wrapping is intended.
	if s == 0 {
		s = 1
	}
	return &roughRandom{seed: s}
}

func (r *roughRandom) next() float64 {
	r.seed = int32(uint32(48271) * uint32(r.seed)) //nolint:gosec // Reproduces Math.imul's 32-bit wrap-around.
	return float64(int64(0x7fffffff)&int64(r.seed)) / (1 << 31)
}

func random(o *roughOptions) float64 {
	if o.randomizer == nil {
		o.randomizer = newRoughRandom(o.seed)
	}
	return o.randomizer.next()
}

func offset(minValue, maxValue float64, o *roughOptions, roughnessGain float64) float64 {
	return o.roughness * roughnessGain * ((random(o) * (maxValue - minValue)) + minValue)
}

func offsetOpt(x float64, o *roughOptions, roughnessGain float64) float64 {
	return offset(-x, x, o, roughnessGain)
}

func cloneOptionsAlterSeed(o *roughOptions) *roughOptions {
	result := o.clone()
	result.randomizer = nil
	if o.seed != 0 {
		result.seed = o.seed + 1
	}
	return result
}

// ---------------------------------------------------------------------------
// Generator

func roughGen(options *roughOptions) *roughOptions {
	if options == nil {
		d := defaultRoughOptions()
		return &d
	}
	return options.clone()
}

func genLine(x1, y1, x2, y2 float64, options *roughOptions) drawable {
	o := roughGen(options)
	return drawable{shape: "line", sets: []opSet{roughLine(x1, y1, x2, y2, o)}, o: o}
}

func genRectangle(x, y, width, height float64, options *roughOptions) drawable {
	o := roughGen(options)
	var paths []opSet
	outline := roughRectangle(x, y, width, height, o)
	if o.fill != "" {
		points := []point{{x, y}, {x + width, y}, {x + width, y + height}, {x, y + height}}
		if o.fillStyle == fillStyleSolid {
			paths = append(paths, solidFillPolygon([][]point{points}, o))
		} else {
			paths = append(paths, patternFillPolygons([][]point{points}, o))
		}
	}
	if o.stroke != paintNone {
		paths = append(paths, outline)
	}
	return drawable{shape: "rectangle", sets: paths, o: o}
}

func genEllipse(x, y, width, height float64, options *roughOptions) drawable {
	o := roughGen(options)
	var paths []opSet
	params := generateEllipseParams(width, height, o)
	response := ellipseWithParams(x, y, o, params)
	if o.fill != "" {
		if o.fillStyle == fillStyleSolid {
			shape := ellipseWithParams(x, y, o, params).opset
			shape.kind = setFillPath
			paths = append(paths, shape)
		} else {
			paths = append(paths, patternFillPolygons([][]point{response.estimatedPoints}, o))
		}
	}
	if o.stroke != paintNone {
		paths = append(paths, response.opset)
	}
	return drawable{shape: "ellipse", sets: paths, o: o}
}

func genCircle(x, y, diameter float64, options *roughOptions) drawable {
	d := genEllipse(x, y, diameter, diameter, options)
	d.shape = arrowheadCircle
	return d
}

func genLinearPath(points []point, options *roughOptions) drawable {
	o := roughGen(options)
	return drawable{shape: "linearPath", sets: []opSet{roughLinearPath(points, false, o)}, o: o}
}

func genPolygon(points []point, options *roughOptions) drawable {
	o := roughGen(options)
	var paths []opSet
	outline := roughLinearPath(points, true, o)
	if o.fill != "" {
		if o.fillStyle == fillStyleSolid {
			paths = append(paths, solidFillPolygon([][]point{points}, o))
		} else {
			paths = append(paths, patternFillPolygons([][]point{points}, o))
		}
	}
	if o.stroke != paintNone {
		paths = append(paths, outline)
	}
	return drawable{shape: "polygon", sets: paths, o: o}
}

func genCurve(points []point, options *roughOptions) drawable {
	o := roughGen(options)
	var paths []opSet
	outline := roughCurve(points, o)
	if o.fill != "" && o.fill != paintNone {
		if o.fillStyle == fillStyleSolid {
			fillOptions := o.clone()
			fillOptions.disableMultiStroke = true
			if o.roughness != 0 {
				fillOptions.roughness = o.roughness + o.fillShapeRoughnessGain
			} else {
				fillOptions.roughness = 0
			}
			fillShape := roughCurve(points, fillOptions)
			paths = append(paths, opSet{kind: setFillPath, ops: mergedShape(fillShape.ops)})
		} else {
			var polyPoints []point
			switch {
			case len(points) == 0:
			case len(points) < 3:
				polyPoints = append(polyPoints, points...)
			case len(points) == 3:
				polyPoints = append(polyPoints, pointsOnBezierCurves(curveToBezier([]point{points[0], points[0], points[1], points[2]}, 0), 10, (1+o.roughness)/2, o.budget)...)
			default:
				polyPoints = append(polyPoints, pointsOnBezierCurves(curveToBezier(points, 0), 10, (1+o.roughness)/2, o.budget)...)
			}
			if len(polyPoints) > 0 {
				paths = append(paths, patternFillPolygons([][]point{polyPoints}, o))
			}
		}
	}
	if o.stroke != paintNone {
		paths = append(paths, outline)
	}
	return drawable{shape: "curve", sets: paths, o: o}
}

// genPath draws an SVG path given as already-absolute M/L/C/Q/Z segments.
func genPath(segments []pathSegment, options *roughOptions) drawable {
	o := roughGen(options)
	var paths []opSet
	if len(segments) == 0 {
		return drawable{shape: "path", o: o}
	}
	normalized := normalizePath(segments)
	hasFill := o.fill != "" && o.fill != defaultBackgroundColor && o.fill != paintNone
	hasStroke := o.stroke != paintNone
	distance := (1 + o.roughness) / 2
	sets := pointsOnPath(normalized, 1, distance, o.budget)
	shape := svgPath(normalized, o)
	if hasFill {
		if o.fillStyle == fillStyleSolid {
			if len(sets) == 1 {
				fillOptions := o.clone()
				fillOptions.disableMultiStroke = true
				if o.roughness != 0 {
					fillOptions.roughness = o.roughness + o.fillShapeRoughnessGain
				} else {
					fillOptions.roughness = 0
				}
				fillShape := svgPath(normalized, fillOptions)
				paths = append(paths, opSet{kind: setFillPath, ops: mergedShape(fillShape.ops)})
			} else {
				paths = append(paths, solidFillPolygon(sets, o))
			}
		} else {
			paths = append(paths, patternFillPolygons(sets, o))
		}
	}
	if hasStroke {
		paths = append(paths, shape)
	}
	return drawable{shape: "path", sets: paths, o: o}
}

func mergedShape(input []roughOp) []roughOp {
	out := make([]roughOp, 0, len(input))
	for i, d := range input {
		if i == 0 || d.kind != opMove {
			out = append(out, d)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Renderer primitives

func roughLine(x1, y1, x2, y2 float64, o *roughOptions) opSet {
	return opSet{kind: setPath, ops: doubleLine(x1, y1, x2, y2, o, false)}
}

func roughLinearPath(points []point, closePath bool, o *roughOptions) opSet {
	n := len(points)
	switch {
	case n > 2:
		var ops []roughOp
		for i := 0; i < n-1; i++ {
			ops = append(ops, doubleLine(points[i][0], points[i][1], points[i+1][0], points[i+1][1], o, false)...)
		}
		if closePath {
			ops = append(ops, doubleLine(points[n-1][0], points[n-1][1], points[0][0], points[0][1], o, false)...)
		}
		return opSet{kind: setPath, ops: ops}
	case n == 2:
		return roughLine(points[0][0], points[0][1], points[1][0], points[1][1], o)
	}
	return opSet{kind: setPath}
}

func roughRectangle(x, y, width, height float64, o *roughOptions) opSet {
	points := []point{{x, y}, {x + width, y}, {x + width, y + height}, {x, y + height}}
	return roughLinearPath(points, true, o)
}

func roughCurve(points []point, o *roughOptions) opSet {
	if len(points) == 0 {
		return opSet{kind: setPath}
	}
	o1 := curveWithOffset(points, 1*(1+o.roughness*0.2), o)
	var o2 []roughOp
	if !o.disableMultiStroke {
		o2 = curveWithOffset(points, 1.5*(1+o.roughness*0.22), cloneOptionsAlterSeed(o))
	}
	return opSet{kind: setPath, ops: append(o1, o2...)}
}

type ellipseParams struct {
	increment, rx, ry float64
}

type ellipseResult struct {
	estimatedPoints []point
	opset           opSet
}

func generateEllipseParams(width, height float64, o *roughOptions) ellipseParams {
	psq := math.Sqrt(math.Pi * 2 * math.Sqrt((math.Pow(width/2, 2)+math.Pow(height/2, 2))/2))
	stepCount := math.Ceil(math.Max(o.curveStepCount, (o.curveStepCount/math.Sqrt(200))*psq))
	increment := (math.Pi * 2) / stepCount
	rx := math.Abs(width / 2)
	ry := math.Abs(height / 2)
	curveFitRandomness := 1 - o.curveFitting
	rx += offsetOpt(rx*curveFitRandomness, o, 1)
	ry += offsetOpt(ry*curveFitRandomness, o, 1)
	return ellipseParams{increment: increment, rx: rx, ry: ry}
}

func ellipseWithParams(x, y float64, o *roughOptions, params ellipseParams) ellipseResult {
	inner := offset(0.4, 1, o, 1)
	overlap := params.increment * offset(0.1, inner, o, 1)
	ap1, cp1 := computeEllipsePoints(params.increment, x, y, params.rx, params.ry, 1, overlap, o)
	o1 := roughCurveOps(ap1, nil, o)
	if !o.disableMultiStroke && o.roughness != 0 {
		ap2, _ := computeEllipsePoints(params.increment, x, y, params.rx, params.ry, 1.5, 0, o)
		o1 = append(o1, roughCurveOps(ap2, nil, o)...)
	}
	return ellipseResult{estimatedPoints: cp1, opset: opSet{kind: setPath, ops: o1}}
}

func svgPath(segments []pathSegment, o *roughOptions) opSet {
	var ops []roughOp
	first := point{0, 0}
	current := point{0, 0}
	for _, segment := range segments {
		data := segment.data
		switch segment.key {
		case 'M':
			current = point{data[0], data[1]}
			first = point{data[0], data[1]}
		case 'L':
			ops = append(ops, doubleLine(current[0], current[1], data[0], data[1], o, false)...)
			current = point{data[0], data[1]}
		case 'C':
			ops = append(ops, bezierTo(data[0], data[1], data[2], data[3], data[4], data[5], current, o)...)
			current = point{data[4], data[5]}
		case 'Z':
			ops = append(ops, doubleLine(current[0], current[1], first[0], first[1], o, false)...)
			current = first
		}
	}
	return opSet{kind: setPath, ops: ops}
}

func solidFillPolygon(polygonList [][]point, o *roughOptions) opSet {
	var ops []roughOp
	for _, points := range polygonList {
		if len(points) <= 2 {
			continue
		}
		off := o.maxRandomnessOffset
		x := points[0][0] + offsetOpt(off, o, 1)
		y := points[0][1] + offsetOpt(off, o, 1)
		ops = append(ops, roughOp{kind: opMove, data: []float64{x, y}})
		for i := 1; i < len(points); i++ {
			px := points[i][0] + offsetOpt(off, o, 1)
			py := points[i][1] + offsetOpt(off, o, 1)
			ops = append(ops, roughOp{kind: opLineTo, data: []float64{px, py}})
		}
	}
	return opSet{kind: setFillPath, ops: ops}
}

func doubleLine(x1, y1, x2, y2 float64, o *roughOptions, filling bool) []roughOp {
	singleStroke := o.disableMultiStroke
	if filling {
		singleStroke = o.disableMultiStrokeFill
	}
	o1 := roughLineOps(x1, y1, x2, y2, o, true, false)
	if singleStroke {
		return o1
	}
	o2 := roughLineOps(x1, y1, x2, y2, o, true, true)
	return append(o1, o2...)
}

func roughLineOps(x1, y1, x2, y2 float64, o *roughOptions, move, overlay bool) []roughOp {
	lengthSq := math.Pow(x1-x2, 2) + math.Pow(y1-y2, 2)
	length := math.Sqrt(lengthSq)
	roughnessGain := 1.0
	switch {
	case length < 200:
		roughnessGain = 1
	case length > 500:
		roughnessGain = 0.4
	default:
		roughnessGain = (-0.0016668)*length + 1.233334
	}
	off := o.maxRandomnessOffset
	if off*off*100 > lengthSq {
		off = length / 10
	}
	halfOffset := off / 2
	divergePoint := 0.2 + random(o)*0.2
	midDispX := o.bowing * o.maxRandomnessOffset * (y2 - y1) / 200
	midDispY := o.bowing * o.maxRandomnessOffset * (x1 - x2) / 200
	midDispX = offsetOpt(midDispX, o, roughnessGain)
	midDispY = offsetOpt(midDispY, o, roughnessGain)
	randomHalf := func() float64 { return offsetOpt(halfOffset, o, roughnessGain) }
	randomFull := func() float64 { return offsetOpt(off, o, roughnessGain) }
	preserve := o.preserveVertices
	var ops []roughOp
	if move {
		var mx, my float64
		if overlay {
			mx, my = x1, y1
			if !preserve {
				mx = x1 + randomHalf()
				my = y1 + randomHalf()
			}
		} else {
			mx, my = x1, y1
			if !preserve {
				mx = x1 + offsetOpt(off, o, roughnessGain)
				my = y1 + offsetOpt(off, o, roughnessGain)
			}
		}
		ops = append(ops, roughOp{kind: opMove, data: []float64{mx, my}})
	}
	rnd := randomFull
	if overlay {
		rnd = randomHalf
	}
	c1x := midDispX + x1 + (x2-x1)*divergePoint + rnd()
	c1y := midDispY + y1 + (y2-y1)*divergePoint + rnd()
	c2x := midDispX + x1 + 2*(x2-x1)*divergePoint + rnd()
	c2y := midDispY + y1 + 2*(y2-y1)*divergePoint + rnd()
	ex, ey := x2, y2
	if !preserve {
		ex = x2 + rnd()
		ey = y2 + rnd()
	}
	ops = append(ops, roughOp{kind: opBCurveTo, data: []float64{c1x, c1y, c2x, c2y, ex, ey}})
	return ops
}

func curveWithOffset(points []point, off float64, o *roughOptions) []roughOp {
	if len(points) == 0 {
		return nil
	}
	ps := make([]point, 0, len(points)+2)
	next := func(p point) point {
		x := p[0] + offsetOpt(off, o, 1)
		y := p[1] + offsetOpt(off, o, 1)
		return point{x, y}
	}
	ps = append(ps, next(points[0]), next(points[0]))
	for i := 1; i < len(points); i++ {
		ps = append(ps, next(points[i]))
		if i == len(points)-1 {
			ps = append(ps, next(points[i]))
		}
	}
	return roughCurveOps(ps, nil, o)
}

func roughCurveOps(points []point, closePoint *point, o *roughOptions) []roughOp {
	n := len(points)
	var ops []roughOp
	switch {
	case n > 3:
		s := 1 - o.curveTightness
		ops = append(ops, roughOp{kind: opMove, data: []float64{points[1][0], points[1][1]}})
		for i := 1; i+2 < n; i++ {
			v := points[i]
			b1x := v[0] + (s*points[i+1][0]-s*points[i-1][0])/6
			b1y := v[1] + (s*points[i+1][1]-s*points[i-1][1])/6
			b2x := points[i+1][0] + (s*points[i][0]-s*points[i+2][0])/6
			b2y := points[i+1][1] + (s*points[i][1]-s*points[i+2][1])/6
			ops = append(ops, roughOp{kind: opBCurveTo, data: []float64{b1x, b1y, b2x, b2y, points[i+1][0], points[i+1][1]}})
		}
		if closePoint != nil {
			ro := o.maxRandomnessOffset
			x := closePoint[0] + offsetOpt(ro, o, 1)
			y := closePoint[1] + offsetOpt(ro, o, 1)
			ops = append(ops, roughOp{kind: opLineTo, data: []float64{x, y}})
		}
	case n == 3:
		ops = append(ops,
			roughOp{kind: opMove, data: []float64{points[1][0], points[1][1]}},
			roughOp{kind: opBCurveTo, data: []float64{points[1][0], points[1][1], points[2][0], points[2][1], points[2][0], points[2][1]}},
		)
	case n == 2:
		ops = append(ops, roughLineOps(points[0][0], points[0][1], points[1][0], points[1][1], o, true, true)...)
	}
	return ops
}

func computeEllipsePoints(increment, cx, cy, rx, ry, off, overlap float64, o *roughOptions) (allPoints, corePoints []point) {
	if o.roughness == 0 {
		increment /= 4
		allPoints = append(allPoints, point{cx + rx*math.Cos(-increment), cy + ry*math.Sin(-increment)})
		for angle := 0.0; angle <= math.Pi*2; angle += increment {
			p := point{cx + rx*math.Cos(angle), cy + ry*math.Sin(angle)}
			corePoints = append(corePoints, p)
			allPoints = append(allPoints, p)
		}
		allPoints = append(allPoints,
			point{cx + rx*math.Cos(0), cy + ry*math.Sin(0)},
			point{cx + rx*math.Cos(increment), cy + ry*math.Sin(increment)},
		)
		return allPoints, corePoints
	}
	radOffset := offsetOpt(0.5, o, 1) - (math.Pi / 2)
	px := offsetOpt(off, o, 1) + cx + 0.9*rx*math.Cos(radOffset-increment)
	py := offsetOpt(off, o, 1) + cy + 0.9*ry*math.Sin(radOffset-increment)
	allPoints = append(allPoints, point{px, py})
	endAngle := math.Pi*2 + radOffset - 0.01
	for angle := radOffset; angle < endAngle; angle += increment {
		x := offsetOpt(off, o, 1) + cx + rx*math.Cos(angle)
		y := offsetOpt(off, o, 1) + cy + ry*math.Sin(angle)
		p := point{x, y}
		corePoints = append(corePoints, p)
		allPoints = append(allPoints, p)
	}
	x := offsetOpt(off, o, 1) + cx + rx*math.Cos(radOffset+math.Pi*2+overlap*0.5)
	y := offsetOpt(off, o, 1) + cy + ry*math.Sin(radOffset+math.Pi*2+overlap*0.5)
	allPoints = append(allPoints, point{x, y})
	x = offsetOpt(off, o, 1) + cx + 0.98*rx*math.Cos(radOffset+overlap)
	y = offsetOpt(off, o, 1) + cy + 0.98*ry*math.Sin(radOffset+overlap)
	allPoints = append(allPoints, point{x, y})
	x = offsetOpt(off, o, 1) + cx + 0.9*rx*math.Cos(radOffset+overlap*0.5)
	y = offsetOpt(off, o, 1) + cy + 0.9*ry*math.Sin(radOffset+overlap*0.5)
	allPoints = append(allPoints, point{x, y})
	return allPoints, corePoints
}

func bezierTo(x1, y1, x2, y2, x, y float64, current point, o *roughOptions) []roughOp {
	ops := make([]roughOp, 0, 4)
	base := o.maxRandomnessOffset
	if base == 0 {
		base = 1
	}
	ros := [2]float64{base, base + 0.3}
	iterations := 2
	if o.disableMultiStroke {
		iterations = 1
	}
	preserve := o.preserveVertices
	for i := 0; i < iterations; i++ {
		if i == 0 {
			ops = append(ops, roughOp{kind: opMove, data: []float64{current[0], current[1]}})
		} else {
			mx, my := current[0], current[1]
			if !preserve {
				mx = current[0] + offsetOpt(ros[0], o, 1)
				my = current[1] + offsetOpt(ros[0], o, 1)
			}
			ops = append(ops, roughOp{kind: opMove, data: []float64{mx, my}})
		}
		fx, fy := x, y
		if !preserve {
			fx = x + offsetOpt(ros[i], o, 1)
			fy = y + offsetOpt(ros[i], o, 1)
		}
		c1x := x1 + offsetOpt(ros[i], o, 1)
		c1y := y1 + offsetOpt(ros[i], o, 1)
		c2x := x2 + offsetOpt(ros[i], o, 1)
		c2y := y2 + offsetOpt(ros[i], o, 1)
		ops = append(ops, roughOp{kind: opBCurveTo, data: []float64{c1x, c1y, c2x, c2y, fx, fy}})
	}
	return ops
}

// ---------------------------------------------------------------------------
// Fillers

func patternFillPolygons(polygonList [][]point, o *roughOptions) opSet {
	switch o.fillStyle {
	case fillStyleZigzag:
		return zigzagFill(polygonList, o)
	case "cross-hatch":
		set := hachureFill(polygonList, o)
		o2 := o.clone()
		o2.hachureAngle = o.hachureAngle + 90
		set2 := hachureFill(polygonList, o2)
		set.ops = append(set.ops, set2.ops...)
		return set
	default:
		return hachureFill(polygonList, o)
	}
}

func hachureFill(polygonList [][]point, o *roughOptions) opSet {
	lines := polygonHachureLines(polygonList, o)
	return opSet{kind: setFillSketch, ops: renderHachureLines(lines, o)}
}

func renderHachureLines(lines [][2]point, o *roughOptions) []roughOp {
	// Each line becomes a move and a curve, twice unless multi-stroke fills
	// are disabled.
	if !o.budget.spend(len(lines) * 4) {
		return nil
	}
	ops := make([]roughOp, 0, len(lines)*4)
	for _, line := range lines {
		ops = append(ops, doubleLine(line[0][0], line[0][1], line[1][0], line[1][1], o, true)...)
	}
	return ops
}

func zigzagFill(polygonList [][]point, o *roughOptions) opSet {
	gap := o.hachureGap
	if gap < 0 {
		gap = o.strokeWidth * 4
	}
	gap = math.Max(gap, 0.1)
	o2 := o.clone()
	o2.hachureGap = gap
	lines := polygonHachureLines(polygonList, o2)
	zigZagAngle := (math.Pi / 180) * o.hachureAngle
	var zigzagLines [][2]point
	dgx := gap * 0.5 * math.Cos(zigZagAngle)
	dgy := gap * 0.5 * math.Sin(zigZagAngle)
	for _, line := range lines {
		p1, p2 := line[0], line[1]
		if lineLength(p1, p2) != 0 {
			zigzagLines = append(zigzagLines,
				[2]point{{p1[0] - dgx, p1[1] + dgy}, p2},
				[2]point{{p1[0] + dgx, p1[1] - dgy}, p2},
			)
		}
	}
	return opSet{kind: setFillSketch, ops: renderHachureLines(zigzagLines, o)}
}

func lineLength(p1, p2 point) float64 {
	return math.Sqrt(math.Pow(p1[0]-p2[0], 2) + math.Pow(p1[1]-p2[1], 2))
}

func polygonHachureLines(polygonList [][]point, o *roughOptions) [][2]point {
	angle := o.hachureAngle + 90
	gap := o.hachureGap
	if gap < 0 {
		gap = o.strokeWidth * 4
	}
	gap = jsRound(math.Max(gap, 0.1))
	skipOffset := 1.0
	if o.roughness >= 1 {
		var r float64
		if o.randomizer != nil {
			r = o.randomizer.next()
		}
		if r > 0.7 {
			skipOffset = gap
		}
	}
	if skipOffset == 0 {
		skipOffset = 1
	}
	return hachureLines(polygonList, gap, angle, skipOffset, o.budget)
}

func rotatePoints(points []point, center point, degrees float64) {
	angle := (math.Pi / 180) * degrees
	cos := math.Cos(angle)
	sin := math.Sin(angle)
	cx, cy := center[0], center[1]
	for i := range points {
		x, y := points[i][0], points[i][1]
		points[i][0] = ((x - cx) * cos) - ((y - cy) * sin) + cx
		points[i][1] = ((x - cx) * sin) + ((y - cy) * cos) + cy
	}
}

type hachureEdge struct {
	ymin, ymax, x, islope float64
}

type activeEdge struct {
	edge *hachureEdge
}

// maxHachureScanLines bounds the scan-line fill so a huge shape with a tiny
// gap cannot stall a build. Larger fills are reported by the caller.
const maxHachureScanLines = 2_000_000

func hachureLines(polygons [][]point, hachureGap, hachureAngle, stepOffset float64, budget *workBudget) [][2]point {
	gap := math.Max(hachureGap, 0.1)
	// The reference rotates the caller's points in place and back again; the
	// copies below avoid mutating geometry that the caller still uses.
	rotated := make([][]point, len(polygons))
	for i, polygon := range polygons {
		rotated[i] = append([]point(nil), polygon...)
		if hachureAngle != 0 {
			rotatePoints(rotated[i], point{0, 0}, hachureAngle)
		}
	}
	lines := straightHachureLines(rotated, gap, stepOffset, budget)
	if !budget.ok() {
		return nil
	}
	if hachureAngle != 0 {
		for i := range lines {
			pts := lines[i][:]
			rotatePoints(pts, point{0, 0}, -hachureAngle)
		}
	}
	return lines
}

//nolint:gocyclo // Faithful port of hachure-fill's scan-line fill; splitting it would obscure the parity with upstream.
func straightHachureLines(polygons [][]point, gap, stepOffset float64, budget *workBudget) [][2]point {
	var vertexArray [][]point
	for _, polygon := range polygons {
		if len(polygon) == 0 {
			continue
		}
		vertices := append([]point(nil), polygon...)
		if vertices[0] != vertices[len(vertices)-1] {
			vertices = append(vertices, vertices[0])
		}
		if len(vertices) > 2 {
			vertexArray = append(vertexArray, vertices)
		}
	}
	var lines [][2]point
	gap = math.Max(gap, 0.1)
	var edges []*hachureEdge
	for _, vertices := range vertexArray {
		for i := 0; i < len(vertices)-1; i++ {
			p1 := vertices[i]
			p2 := vertices[i+1]
			if p1[1] != p2[1] {
				ymin := math.Min(p1[1], p2[1])
				x := p2[0]
				if ymin == p1[1] {
					x = p1[0]
				}
				edges = append(edges, &hachureEdge{
					ymin:   ymin,
					ymax:   math.Max(p1[1], p2[1]),
					x:      x,
					islope: (p2[0] - p1[0]) / (p2[1] - p1[1]),
				})
			}
		}
	}
	if len(edges) > maxFillEdges {
		budget.fail(fmt.Sprintf("a pattern fill with %d edges (at most %d)", len(edges), maxFillEdges))
		return nil
	}
	sort.SliceStable(edges, func(i, j int) bool {
		e1, e2 := edges[i], edges[j]
		if e1.ymin != e2.ymin {
			return e1.ymin < e2.ymin
		}
		if e1.x != e2.x {
			return e1.x < e2.x
		}
		return e1.ymax < e2.ymax
	})
	if len(edges) == 0 {
		return lines
	}
	var active []activeEdge
	y := edges[0].ymin
	iteration := 0
	for len(active) > 0 || len(edges) > 0 {
		if iteration > maxHachureScanLines {
			break
		}
		// Charging before the work keeps a polygon with many active edges
		// from spending unbounded time between emitted lines.
		if !budget.step(len(active) + 1) {
			return lines
		}
		if len(edges) > 0 {
			ix := -1
			for i := range edges {
				if edges[i].ymin > y {
					break
				}
				ix = i
			}
			for _, edge := range edges[:ix+1] {
				active = append(active, activeEdge{edge: edge})
			}
			edges = edges[ix+1:]
		}
		filtered := active[:0]
		for _, ae := range active {
			if ae.edge.ymax > y {
				filtered = append(filtered, ae)
			}
		}
		active = filtered
		sort.SliceStable(active, func(i, j int) bool {
			return active[i].edge.x < active[j].edge.x
		})
		if stepOffset != 1 || math.Mod(float64(iteration), gap) == 0 {
			if len(active) > 1 {
				for i := 0; i < len(active); i += 2 {
					next := i + 1
					if next >= len(active) {
						break
					}
					if !budget.spend(1) {
						return lines
					}
					ce := active[i].edge
					ne := active[next].edge
					lines = append(lines, [2]point{{jsRound(ce.x), y}, {jsRound(ne.x), y}})
				}
			}
		}
		y += stepOffset
		for _, ae := range active {
			ae.edge.x += stepOffset * ae.edge.islope
		}
		iteration++
	}
	return lines
}

// ---------------------------------------------------------------------------
// points-on-curve

func distanceSq(p1, p2 point) float64 {
	return math.Pow(p1[0]-p2[0], 2) + math.Pow(p1[1]-p2[1], 2)
}

func lerpPoint(a, b point, t float64) point {
	return point{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
}

func distanceToSegmentSq(p, v, w point) float64 {
	l2 := distanceSq(v, w)
	if l2 == 0 {
		return distanceSq(p, v)
	}
	t := ((p[0]-v[0])*(w[0]-v[0]) + (p[1]-v[1])*(w[1]-v[1])) / l2
	t = math.Max(0, math.Min(1, t))
	return distanceSq(p, lerpPoint(v, w, t))
}

func flatness(points []point, off int) float64 {
	p1, p2, p3, p4 := points[off], points[off+1], points[off+2], points[off+3]
	ux := 3*p2[0] - 2*p1[0] - p4[0]
	ux *= ux
	uy := 3*p2[1] - 2*p1[1] - p4[1]
	uy *= uy
	vx := 3*p3[0] - 2*p4[0] - p1[0]
	vx *= vx
	vy := 3*p3[1] - 2*p4[1] - p1[1]
	vy *= vy
	if ux < vx {
		ux = vx
	}
	if uy < vy {
		uy = vy
	}
	return ux + uy
}

func pointsOnBezierCurveWithSplitting(points []point, off int, tolerance float64, out []point, depth int, budget *workBudget) []point {
	if !budget.spend(1) {
		return out
	}
	if flatness(points, off) < tolerance || depth > 48 {
		p0 := points[off]
		if len(out) > 0 {
			if math.Sqrt(distanceSq(out[len(out)-1], p0)) > 1 {
				out = append(out, p0)
			}
		} else {
			out = append(out, p0)
		}
		return append(out, points[off+3])
	}
	const t = 0.5
	p1, p2, p3, p4 := points[off], points[off+1], points[off+2], points[off+3]
	q1 := lerpPoint(p1, p2, t)
	q2 := lerpPoint(p2, p3, t)
	q3 := lerpPoint(p3, p4, t)
	r1 := lerpPoint(q1, q2, t)
	r2 := lerpPoint(q2, q3, t)
	red := lerpPoint(r1, r2, t)
	out = pointsOnBezierCurveWithSplitting([]point{p1, q1, r1, red}, 0, tolerance, out, depth+1, budget)
	return pointsOnBezierCurveWithSplitting([]point{red, r2, q3, p4}, 0, tolerance, out, depth+1, budget)
}

func simplifyPoints(points []point, start, end int, epsilon float64, out []point, budget *workBudget) []point {
	// Douglas-Peucker is quadratic in the worst case; charge every scan.
	if !budget.step(end - start) {
		return out
	}
	s := points[start]
	e := points[end-1]
	maxDistSq := 0.0
	maxNdx := 1
	for i := start + 1; i < end-1; i++ {
		d := distanceToSegmentSq(points[i], s, e)
		if d > maxDistSq {
			maxDistSq = d
			maxNdx = i
		}
	}
	if math.Sqrt(maxDistSq) > epsilon {
		out = simplifyPoints(points, start, maxNdx+1, epsilon, out, budget)
		out = simplifyPoints(points, maxNdx, end, epsilon, out, budget)
	} else {
		if len(out) == 0 {
			out = append(out, s)
		}
		out = append(out, e)
	}
	return out
}

func simplify(points []point, distance float64, budget *workBudget) []point {
	if len(points) == 0 {
		return nil
	}
	return simplifyPoints(points, 0, len(points), distance, nil, budget)
}

func pointsOnBezierCurves(points []point, tolerance, distance float64, budget *workBudget) []point {
	var newPoints []point
	numSegments := (len(points) - 1) / 3
	for i := 0; i < numSegments; i++ {
		newPoints = pointsOnBezierCurveWithSplitting(points, i*3, tolerance, newPoints, 0, budget)
	}
	if distance > 0 && len(newPoints) > 0 {
		return simplifyPoints(newPoints, 0, len(newPoints), distance, nil, budget)
	}
	return newPoints
}

func curveToBezier(pointsIn []point, curveTightness float64) []point {
	n := len(pointsIn)
	if n < 3 {
		return append([]point(nil), pointsIn...)
	}
	var out []point
	if n == 3 {
		return append(out, pointsIn[0], pointsIn[1], pointsIn[2], pointsIn[2])
	}
	points := []point{pointsIn[0], pointsIn[0]}
	for i := 1; i < n; i++ {
		points = append(points, pointsIn[i])
		if i == n-1 {
			points = append(points, pointsIn[i])
		}
	}
	s := 1 - curveTightness
	out = append(out, points[0])
	for i := 1; i+2 < len(points); i++ {
		v := points[i]
		b1 := point{v[0] + (s*points[i+1][0]-s*points[i-1][0])/6, v[1] + (s*points[i+1][1]-s*points[i-1][1])/6}
		b2 := point{points[i+1][0] + (s*points[i][0]-s*points[i+2][0])/6, points[i+1][1] + (s*points[i][1]-s*points[i+2][1])/6}
		out = append(out, b1, b2, points[i+1])
	}
	return out
}

// ---------------------------------------------------------------------------
// points-on-path for absolute, normalized segments.

type pathSegment struct {
	key  byte
	data []float64
}

// normalizePath converts Q segments to cubic curves; M, L, C and Z pass
// through. The Excalidraw shapes passed to genPath only use these commands.
func normalizePath(segments []pathSegment) []pathSegment {
	out := make([]pathSegment, 0, len(segments))
	var cx, cy float64
	for _, segment := range segments {
		d := segment.data
		switch segment.key {
		case 'M', 'L':
			out = append(out, pathSegment{key: segment.key, data: []float64{d[0], d[1]}})
			cx, cy = d[0], d[1]
		case 'C':
			out = append(out, pathSegment{key: 'C', data: append([]float64(nil), d...)})
			cx, cy = d[4], d[5]
		case 'Q':
			x1, y1, x, y := d[0], d[1], d[2], d[3]
			c1x := cx + 2*(x1-cx)/3
			c1y := cy + 2*(y1-cy)/3
			c2x := x + 2*(x1-x)/3
			c2y := y + 2*(y1-y)/3
			out = append(out, pathSegment{key: 'C', data: []float64{c1x, c1y, c2x, c2y, x, y}})
			cx, cy = x, y
		case 'Z':
			out = append(out, pathSegment{key: 'Z'})
		}
	}
	return out
}

func pointsOnPath(segments []pathSegment, tolerance, distance float64, budget *workBudget) [][]point {
	var sets [][]point
	var current []point
	start := point{0, 0}
	var pending []point
	appendPendingCurve := func() {
		if len(pending) >= 4 {
			current = append(current, pointsOnBezierCurves(pending, tolerance, 0, budget)...)
		}
		pending = nil
	}
	appendPendingPoints := func() {
		appendPendingCurve()
		if len(current) > 0 {
			sets = append(sets, current)
			current = nil
		}
	}
	for _, segment := range segments {
		d := segment.data
		switch segment.key {
		case 'M':
			appendPendingPoints()
			start = point{d[0], d[1]}
			current = append(current, start)
		case 'L':
			appendPendingCurve()
			current = append(current, point{d[0], d[1]})
		case 'C':
			if len(pending) == 0 {
				last := start
				if len(current) > 0 {
					last = current[len(current)-1]
				}
				pending = append(pending, last)
			}
			pending = append(pending, point{d[0], d[1]}, point{d[2], d[3]}, point{d[4], d[5]})
		case 'Z':
			appendPendingCurve()
			current = append(current, start)
		}
	}
	appendPendingPoints()
	if distance == 0 {
		return sets
	}
	var out [][]point
	for _, set := range sets {
		simplified := simplify(set, distance, budget)
		if len(simplified) > 0 {
			out = append(out, simplified)
		}
	}
	return out
}

// opsToPath serializes ops with two fixed decimals, as Excalidraw's SVG
// exporter requests through rough.js's fixedDecimalPlaceDigits option.
func opsToPath(set opSet) string {
	buf := make([]byte, 0, len(set.ops)*40)
	for _, item := range set.ops {
		d := item.data
		switch item.kind {
		case opMove:
			buf = append(buf, 'M')
			buf = append(buf, jsFixed2(d[0])...)
			buf = append(buf, ' ')
			buf = append(buf, jsFixed2(d[1])...)
			buf = append(buf, ' ')
		case opBCurveTo:
			buf = append(buf, 'C')
			buf = append(buf, jsFixed2(d[0])...)
			buf = append(buf, ' ')
			buf = append(buf, jsFixed2(d[1])...)
			buf = append(buf, ", "...)
			buf = append(buf, jsFixed2(d[2])...)
			buf = append(buf, ' ')
			buf = append(buf, jsFixed2(d[3])...)
			buf = append(buf, ", "...)
			buf = append(buf, jsFixed2(d[4])...)
			buf = append(buf, ' ')
			buf = append(buf, jsFixed2(d[5])...)
			buf = append(buf, ' ')
		case opLineTo:
			buf = append(buf, 'L')
			buf = append(buf, jsFixed2(d[0])...)
			buf = append(buf, ' ')
			buf = append(buf, jsFixed2(d[1])...)
			buf = append(buf, ' ')
		}
	}
	for len(buf) > 0 && buf[len(buf)-1] == ' ' {
		buf = buf[:len(buf)-1]
	}
	return string(buf)
}
