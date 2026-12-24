package excalidrawsvg

import (
	"math"
)

// This file follows Excalidraw 0.18.1's element shape generation
// (generateRoughOptions, _generateElementShape, and the arrowhead helpers).

func isTransparentColor(color string) bool {
	return (len(color) == 5 && color[4] == '0') ||
		(len(color) == 9 && color[7:9] == "00") ||
		color == defaultBackgroundColor
}

func isLinear(el *element) bool {
	return el.kind == elementTypeLine || el.kind == elementTypeArrow
}

func canChangeRoundness(kind string) bool {
	switch kind {
	case elementTypeRectangle, "iframe", "embeddable", elementTypeLine, elementTypeDiamond, elementTypeImage:
		return true
	}
	return false
}

func isPathALoop(points []point) bool {
	if len(points) < 3 {
		return false
	}
	first, last := points[0], points[len(points)-1]
	return math.Hypot(last[0]-first[0], last[1]-first[1]) <= lineConfirmThreshold
}

func adjustRoughness(el *element) float64 {
	r := el.roughness
	maxSize := math.Max(el.width, el.height)
	minSize := math.Min(el.width, el.height)
	if (minSize >= 20 && maxSize >= 50) ||
		(minSize >= 15 && el.roundness != nil && canChangeRoundness(el.kind)) ||
		(isLinear(el) && maxSize >= 50) {
		return r
	}
	divisor := 2.0
	if maxSize < 10 {
		divisor = 3
	}
	return math.Min(r/divisor, 2.5)
}

func dashArrayDashed(strokeWidth float64) []float64 { return []float64{8, 8 + strokeWidth} }
func dashArrayDotted(strokeWidth float64) []float64 { return []float64{1.5, 6 + strokeWidth} }

func generateRoughOptions(el *element, continuousPath bool, budget *workBudget) *roughOptions {
	o := defaultRoughOptions()
	o.budget = budget
	o.seed = el.seed
	switch el.strokeStyle {
	case strokeStyleDashed:
		o.strokeLineDash = dashArrayDashed(el.strokeWidth)
	case strokeStyleDotted:
		o.strokeLineDash = dashArrayDotted(el.strokeWidth)
	}
	o.disableMultiStroke = el.strokeStyle != strokeStyleSolid
	o.strokeWidth = el.strokeWidth
	if el.strokeStyle != strokeStyleSolid {
		o.strokeWidth = el.strokeWidth + 0.5
	}
	o.fillWeight = el.strokeWidth / 2
	o.hachureGap = el.strokeWidth * 4
	o.roughness = adjustRoughness(el)
	o.stroke = el.strokeColor
	o.preserveVertices = continuousPath || el.roughness < roughnessCartoonist
	switch el.kind {
	case elementTypeRectangle, elementTypeDiamond, elementTypeEllipse:
		o.fillStyle = el.fillStyle
		if !isTransparentColor(el.backgroundColor) {
			o.fill = el.backgroundColor
		}
		if el.kind == elementTypeEllipse {
			o.curveFitting = 1
		}
	case elementTypeLine, elementTypeFreedraw:
		if isPathALoop(el.points) {
			o.fillStyle = el.fillStyle
			if el.backgroundColor != defaultBackgroundColor {
				o.fill = el.backgroundColor
			}
		}
	}
	return &o
}

func cornerRadius(x float64, el *element) float64 {
	if el.roundness == nil {
		return 0
	}
	switch el.roundness.Type {
	case roundnessProportionalRadius, roundnessLegacy:
		return x * defaultProportionalRadius
	case roundnessAdaptiveRadius:
		fixed := float64(defaultAdaptiveRadius)
		if el.roundness.Value != nil {
			fixed = *el.roundness.Value
		}
		cutoff := fixed / defaultProportionalRadius
		if x <= cutoff {
			return x * defaultProportionalRadius
		}
		return fixed
	}
	return 0
}

// diamondPoints returns the top, right, bottom, and left points.
func diamondPoints(el *element) [4]point {
	topX := math.Floor(el.width/2) + 1
	rightY := math.Floor(el.height/2) + 1
	return [4]point{{topX, 0}, {el.width, rightY}, {topX, el.height}, {0, rightY}}
}

func seg(key byte, data ...float64) pathSegment { return pathSegment{key: key, data: data} }

// elementShapes returns the rough drawables for an element in render order.
func elementShapes(el *element, canvasBackground string, budget *workBudget) []drawable {
	switch el.kind {
	case elementTypeRectangle:
		if el.roundness != nil {
			w, h := el.width, el.height
			r := cornerRadius(math.Min(w, h), el)
			path := []pathSegment{
				seg('M', r, 0), seg('L', w-r, 0), seg('Q', w, 0, w, r), seg('L', w, h-r),
				seg('Q', w, h, w-r, h), seg('L', r, h), seg('Q', 0, h, 0, h-r), seg('L', 0, r),
				seg('Q', 0, 0, r, 0),
			}
			return []drawable{genPath(path, generateRoughOptions(el, true, budget))}
		}
		return []drawable{genRectangle(0, 0, el.width, el.height, generateRoughOptions(el, false, budget))}
	case elementTypeDiamond:
		dp := diamondPoints(el)
		topX, topY, rightX, rightY := dp[0][0], dp[0][1], dp[1][0], dp[1][1]
		bottomX, bottomY, leftX, leftY := dp[2][0], dp[2][1], dp[3][0], dp[3][1]
		if el.roundness != nil {
			vr := cornerRadius(math.Abs(topX-leftX), el)
			hr := cornerRadius(math.Abs(rightY-topY), el)
			path := []pathSegment{
				seg('M', topX+vr, topY+hr), seg('L', rightX-vr, rightY-hr),
				seg('C', rightX, rightY, rightX, rightY, rightX-vr, rightY+hr),
				seg('L', bottomX+vr, bottomY-hr),
				seg('C', bottomX, bottomY, bottomX, bottomY, bottomX-vr, bottomY-hr),
				seg('L', leftX+vr, leftY+hr),
				seg('C', leftX, leftY, leftX, leftY, leftX+vr, leftY-hr),
				seg('L', topX-vr, topY+hr),
				seg('C', topX, topY, topX, topY, topX+vr, topY+hr),
			}
			return []drawable{genPath(path, generateRoughOptions(el, true, budget))}
		}
		return []drawable{genPolygon([]point{{topX, topY}, {rightX, rightY}, {bottomX, bottomY}, {leftX, leftY}}, generateRoughOptions(el, false, budget))}
	case elementTypeEllipse:
		return []drawable{genEllipse(el.width/2, el.height/2, el.width, el.height, generateRoughOptions(el, false, budget))}
	case elementTypeLine, elementTypeArrow:
		return linearShapes(el, canvasBackground, budget)
	case elementTypeFreedraw:
		if isPathALoop(el.points) {
			simplified := simplify(el.points, 0.75, budget)
			o := generateRoughOptions(el, false, budget)
			o.stroke = paintNone
			return []drawable{genCurve(simplified, o)}
		}
	}
	return nil
}

func linearShapes(el *element, canvasBackground string, budget *workBudget) []drawable {
	options := generateRoughOptions(el, false, budget)
	points := el.points
	if len(points) == 0 {
		points = []point{{0, 0}}
	}
	var shapes []drawable
	switch {
	case el.elbowed:
		shapes = []drawable{genPath(elbowArrowPath(points, 16), generateRoughOptions(el, true, budget))}
	case el.roundness != nil:
		shapes = []drawable{genCurve(points, options)}
	case options.fill != "":
		shapes = []drawable{genPolygon(points, options)}
	default:
		shapes = []drawable{genLinearPath(points, options)}
	}
	if el.kind == elementTypeArrow {
		if el.startArrowhead != "" {
			shapes = append(shapes, arrowheadShapes(el, shapes, positionStart, el.startArrowhead, options, canvasBackground)...)
		}
		if el.endArrowhead != "" {
			shapes = append(shapes, arrowheadShapes(el, shapes, positionEnd, el.endArrowhead, options, canvasBackground)...)
		}
	}
	return shapes
}

func headingIsHorizontal(a, b point) bool {
	dx := a[0] - b[0]
	dy := a[1] - b[1]
	absY := math.Abs(dy)
	switch {
	case dx > absY:
		return true // right
	case dx <= -absY:
		return true // left
	}
	return false
}

// elbowArrowPath ports generateElbowArrowShape: straight runs joined by
// quadratic corners of at most radius r.
func elbowArrowPath(points []point, radius float64) []pathSegment {
	var corners []point
	for i := 1; i < len(points)-1; i++ {
		prev := points[i-1]
		next := points[i+1]
		current := points[i]
		prevHorizontal := headingIsHorizontal(current, prev)
		nextHorizontal := headingIsHorizontal(next, current)
		corner := math.Min(radius, math.Min(distance(points[i], next)/2, distance(points[i], prev)/2))
		corners = append(corners, elbowCorner(current, prev, prevHorizontal, corner), current, elbowCorner(current, next, nextHorizontal, corner))
	}
	path := []pathSegment{seg('M', points[0][0], points[0][1])}
	for i := 0; i+2 < len(corners); i += 3 {
		path = append(path,
			seg('L', corners[i][0], corners[i][1]),
			seg('Q', corners[i+1][0], corners[i+1][1], corners[i+2][0], corners[i+2][1]),
		)
	}
	last := points[len(points)-1]
	return append(path, seg('L', last[0], last[1]))
}

// elbowCorner offsets a corner point by radius toward its neighbor.
func elbowCorner(current, neighbor point, horizontal bool, radius float64) point {
	switch {
	case horizontal && neighbor[0] < current[0]:
		return point{current[0] - radius, current[1]}
	case horizontal:
		return point{current[0] + radius, current[1]}
	case neighbor[1] < current[1]:
		return point{current[0], current[1] - radius}
	default:
		return point{current[0], current[1] + radius}
	}
}

func distance(a, b point) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }

func rotatePoint(p, center point, angle float64) point {
	return point{
		(p[0]-center[0])*math.Cos(angle) - (p[1]-center[1])*math.Sin(angle) + center[0],
		(p[0]-center[0])*math.Sin(angle) + (p[1]-center[1])*math.Cos(angle) + center[1],
	}
}

func degreesToRadians(d float64) float64 { return d * math.Pi / 180 }

// curvePathOps returns the ops of the first stroke set, as getCurvePathOps does.
func curvePathOps(d drawable) []roughOp {
	for _, set := range d.sets {
		if set.kind == setPath {
			return set.ops
		}
	}
	if len(d.sets) > 0 {
		return d.sets[0].ops
	}
	return nil
}

func arrowheadSize(kind string) float64 {
	switch kind {
	case arrowheadArrow:
		return 25
	case arrowheadDiamond, arrowheadDiamondOutline:
		return 12
	case "crowfoot_many", "crowfoot_one", arrowheadCrowfootOneOrMany:
		return 20
	}
	return 15
}

func arrowheadAngle(kind string) float64 {
	switch kind {
	case "bar":
		return 90
	case arrowheadArrow:
		return 20
	}
	return 25
}

//nolint:gocyclo // Faithful port of Excalidraw's getArrowheadPoints; kept whole for parity.
func arrowheadPoints(el *element, shapes []drawable, position, kind string) []float64 {
	if len(shapes) < 1 {
		return nil
	}
	ops := curvePathOps(shapes[0])
	if len(ops) < 2 {
		return nil
	}
	index := len(ops) - 1
	if position == positionStart {
		index = 1
	}
	data := ops[index].data
	if len(data) != 6 {
		return nil
	}
	p3 := point{data[4], data[5]}
	p2 := point{data[2], data[3]}
	p1 := point{data[0], data[1]}
	prev := ops[index-1]
	p0 := point{0, 0}
	switch prev.kind {
	case opMove:
		p0 = point{prev.data[0], prev.data[1]}
	case opBCurveTo:
		p0 = point{prev.data[4], prev.data[5]}
	case opLineTo:
		// Linear shapes never emit lineTo; keep the reference's origin.
	}
	equation := func(t float64, idx int) float64 {
		return math.Pow(1-t, 3)*p3[idx] + 3*t*math.Pow(1-t, 2)*p2[idx] + 3*math.Pow(t, 2)*(1-t)*p1[idx] + p0[idx]*math.Pow(t, 3)
	}
	x2, y2 := p3[0], p3[1]
	if position == positionStart {
		x2, y2 = p0[0], p0[1]
	}
	x1, y1 := equation(0.3, 0), equation(0.3, 1)
	dist := math.Hypot(x2-x1, y2-y1)
	nx := (x2 - x1) / dist
	ny := (y2 - y1) / dist
	size := arrowheadSize(kind)
	var length float64
	{
		pts := el.points
		var c, p point
		if position == positionEnd {
			c = pts[len(pts)-1]
		} else {
			c = pts[0]
		}
		if len(pts) > 1 {
			if position == positionEnd {
				p = pts[len(pts)-2]
			} else {
				p = pts[1]
			}
		}
		length = math.Hypot(c[0]-p[0], c[1]-p[1])
	}
	multiplier := 0.5
	if kind == arrowheadDiamond || kind == arrowheadDiamondOutline {
		multiplier = 0.25
	}
	minSize := math.Min(size, length*multiplier)
	xs := x2 - nx*minSize
	ys := y2 - ny*minSize
	if kind == "dot" || kind == arrowheadCircle || kind == "circle_outline" {
		diameter := math.Hypot(ys-y2, xs-x2) + el.strokeWidth - 2
		return []float64{x2, y2, diameter}
	}
	angle := arrowheadAngle(kind)
	if kind == "crowfoot_many" || kind == arrowheadCrowfootOneOrMany {
		a := rotatePoint(point{x2, y2}, point{xs, ys}, degreesToRadians(-angle))
		b := rotatePoint(point{x2, y2}, point{xs, ys}, degreesToRadians(angle))
		return []float64{xs, ys, a[0], a[1], b[0], b[1]}
	}
	a := rotatePoint(point{xs, ys}, point{x2, y2}, -angle*math.Pi/180)
	b := rotatePoint(point{xs, ys}, point{x2, y2}, degreesToRadians(angle))
	if kind == arrowheadDiamond || kind == arrowheadDiamondOutline {
		var opposite point
		if position == positionStart {
			px := point{0, 0}
			if len(el.points) > 1 {
				px = el.points[1]
			}
			opposite = rotatePoint(point{x2 + minSize*2, y2}, point{x2, y2}, math.Atan2(px[1]-y2, px[0]-x2))
		} else {
			px := point{0, 0}
			if len(el.points) > 1 {
				px = el.points[len(el.points)-2]
			}
			opposite = rotatePoint(point{x2 - minSize*2, y2}, point{x2, y2}, math.Atan2(y2-px[1], x2-px[0]))
		}
		return []float64{x2, y2, a[0], a[1], opposite[0], opposite[1], b[0], b[1]}
	}
	return []float64{x2, y2, a[0], a[1], b[0], b[1]}
}

// arrowheadShapes mutates options exactly like the reference: a start
// arrowhead's dash and roughness changes carry over to the end arrowhead.
func arrowheadShapes(el *element, shapes []drawable, position, kind string, options *roughOptions, canvasBackground string) []drawable {
	pts := arrowheadPoints(el, shapes, position, kind)
	if pts == nil {
		return nil
	}
	crowfootOne := func(p []float64, o *roughOptions) []drawable {
		if len(p) < 6 {
			return nil
		}
		return []drawable{genLine(p[2], p[3], p[4], p[5], o)}
	}
	fillFor := func(outline string) string {
		if kind == outline {
			return canvasBackground
		}
		return el.strokeColor
	}
	switch kind {
	case "dot", arrowheadCircle, "circle_outline":
		options.strokeLineDash = nil
		o := options.clone()
		o.fill = fillFor("circle_outline")
		o.fillStyle = fillStyleSolid
		o.stroke = el.strokeColor
		o.roughness = math.Min(0.5, options.roughness)
		return []drawable{genCircle(pts[0], pts[1], pts[2], o)}
	case "triangle", "triangle_outline":
		options.strokeLineDash = nil
		o := options.clone()
		o.fill = fillFor("triangle_outline")
		o.fillStyle = fillStyleSolid
		o.roughness = math.Min(1, options.roughness)
		return []drawable{genPolygon([]point{{pts[0], pts[1]}, {pts[2], pts[3]}, {pts[4], pts[5]}, {pts[0], pts[1]}}, o)}
	case arrowheadDiamond, arrowheadDiamondOutline:
		options.strokeLineDash = nil
		o := options.clone()
		o.fill = fillFor(arrowheadDiamondOutline)
		o.fillStyle = fillStyleSolid
		o.roughness = math.Min(1, options.roughness)
		return []drawable{genPolygon([]point{{pts[0], pts[1]}, {pts[2], pts[3]}, {pts[4], pts[5]}, {pts[6], pts[7]}, {pts[0], pts[1]}}, o)}
	case "crowfoot_one":
		return crowfootOne(pts, options)
	}
	if el.strokeStyle == strokeStyleDotted {
		dash := dashArrayDotted(el.strokeWidth - 1)
		options.strokeLineDash = []float64{dash[0], dash[1] - 1}
	} else {
		options.strokeLineDash = nil
	}
	options.roughness = math.Min(1, options.roughness)
	result := []drawable{
		genLine(pts[2], pts[3], pts[0], pts[1], options),
		genLine(pts[4], pts[5], pts[0], pts[1], options),
	}
	if kind == arrowheadCrowfootOneOrMany {
		result = append(result, crowfootOne(arrowheadPoints(el, shapes, position, "crowfoot_one"), options)...)
	}
	return result
}
