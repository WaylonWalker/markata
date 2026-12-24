package excalidrawsvg

// This file ports perfect-freehand 1.2, which Excalidraw uses to outline
// freedraw strokes, and Excalidraw's getSvgPathFromStroke helper.
//
// perfect-freehand: Copyright (c) 2021 Stephen Ruiz Ltd. Released under the
// MIT License. The full license text is in third_party/perfect-freehand/LICENSE.

import (
	"math"
	"regexp"
	"strings"
)

const (
	freehandRateOfPressureChange = 0.275
	freehandFixedPi              = math.Pi + 1e-4
)

type vec = [2]float64

func vAdd(a, b vec) vec            { return vec{a[0] + b[0], a[1] + b[1]} }
func vSub(a, b vec) vec            { return vec{a[0] - b[0], a[1] - b[1]} }
func vMul(a vec, n float64) vec    { return vec{a[0] * n, a[1] * n} }
func vDiv(a vec, n float64) vec    { return vec{a[0] / n, a[1] / n} }
func vPer(a vec) vec               { return vec{a[1], -a[0]} }
func vNeg(a vec) vec               { return vec{-a[0], -a[1]} }
func vDpr(a, b vec) float64        { return a[0]*b[0] + a[1]*b[1] }
func vLen(a vec) float64           { return math.Hypot(a[0], a[1]) }
func vLen2(a vec) float64          { return a[0]*a[0] + a[1]*a[1] }
func vDist2(a, b vec) float64      { return vLen2(vSub(a, b)) }
func vUni(a vec) vec               { return vDiv(a, vLen(a)) }
func vDist(a, b vec) float64       { return math.Hypot(a[1]-b[1], a[0]-b[0]) }
func vLrp(a, b vec, t float64) vec { return vAdd(a, vMul(vSub(b, a), t)) }
func vPrj(a, b vec, c float64) vec { return vAdd(a, vMul(b, c)) }

func vRotAround(a, c vec, r float64) vec {
	s := math.Sin(r)
	co := math.Cos(r)
	px := a[0] - c[0]
	py := a[1] - c[1]
	nx := px*co - py*s
	ny := px*s + py*co
	return vec{nx + c[0], ny + c[1]}
}

type freehandInput struct {
	x, y        float64
	pressure    float64
	hasPressure bool
}

type strokePoint struct {
	point         vec
	pressure      float64
	vector        vec
	distance      float64
	runningLength float64
}

type freehandOptions struct {
	size             float64
	thinning         float64
	smoothing        float64
	streamline       float64
	simulatePressure bool
	last             bool
}

func freehandEasing(t float64) float64 { return math.Sin(t * math.Pi / 2) }

func strokeRadius(size, thinning, pressure float64) float64 {
	return size * freehandEasing(0.5-thinning*(0.5-pressure))
}

func getStrokePoints(input []freehandInput, opts freehandOptions) []strokePoint {
	if len(input) == 0 {
		return nil
	}
	t := 0.15 + (1-opts.streamline)*0.85
	pts := append([]freehandInput(nil), input...)
	if len(pts) == 2 {
		last := pts[1]
		pts = pts[:1]
		for b := 1; b < 5; b++ {
			p := vLrp(vec{pts[0].x, pts[0].y}, vec{last.x, last.y}, float64(b)/4)
			pts = append(pts, freehandInput{x: p[0], y: p[1]})
		}
	}
	if len(pts) == 1 {
		first := pts[0]
		p := vAdd(vec{first.x, first.y}, vec{1, 1})
		pts = append(pts, freehandInput{x: p[0], y: p[1], pressure: first.pressure, hasPressure: first.hasPressure})
	}
	firstPressure := 0.25
	if pts[0].hasPressure && pts[0].pressure >= 0 {
		firstPressure = pts[0].pressure
	}
	out := []strokePoint{{point: vec{pts[0].x, pts[0].y}, pressure: firstPressure, vector: vec{1, 1}}}
	hasReachedMinimumLength := false
	runningLength := 0.0
	prev := out[0]
	last := len(pts) - 1
	for i := 1; i < len(pts); i++ {
		var p vec
		if opts.last && i == last {
			p = vec{pts[i].x, pts[i].y}
		} else {
			p = vLrp(prev.point, vec{pts[i].x, pts[i].y}, t)
		}
		if p == prev.point {
			continue
		}
		distance := vDist(p, prev.point)
		runningLength += distance
		if i < last && !hasReachedMinimumLength {
			if runningLength < opts.size {
				continue
			}
			hasReachedMinimumLength = true
		}
		pressure := 0.5
		if pts[i].hasPressure && pts[i].pressure >= 0 {
			pressure = pts[i].pressure
		}
		prev = strokePoint{point: p, pressure: pressure, vector: vUni(vSub(prev.point, p)), distance: distance, runningLength: runningLength}
		out = append(out, prev)
	}
	if len(out) > 1 {
		out[0].vector = out[1].vector
	} else {
		out[0].vector = vec{0, 0}
	}
	return out
}

//nolint:gocyclo // Faithful port of perfect-freehand's getStrokeOutlinePoints; kept whole for parity.
func getStrokeOutlinePoints(points []strokePoint, opts freehandOptions) []vec {
	size := opts.size
	if len(points) == 0 || size <= 0 {
		return nil
	}
	totalLength := points[len(points)-1].runningLength
	minDistance := math.Pow(size*opts.smoothing, 2)
	var leftPts, rightPts []vec
	prevPressure := points[0].pressure
	for i, curr := range points {
		if i >= 10 {
			break
		}
		pressure := curr.pressure
		if opts.simulatePressure {
			sp := math.Min(1, curr.distance/size)
			rp := math.Min(1, 1-sp)
			pressure = math.Min(1, prevPressure+(rp-prevPressure)*(sp*freehandRateOfPressureChange))
		}
		prevPressure = (prevPressure + pressure) / 2
	}
	radius := strokeRadius(size, opts.thinning, points[len(points)-1].pressure)
	firstRadius := math.NaN()
	prevVector := points[0].vector
	pl := points[0].point
	pr := pl
	tl := pl
	tr := pr
	isPrevPointSharpCorner := false
	for i := 0; i < len(points); i++ {
		pressure := points[i].pressure
		curr := points[i]
		if i < len(points)-1 && totalLength-curr.runningLength < 3 {
			continue
		}
		if opts.thinning != 0 {
			if opts.simulatePressure {
				sp := math.Min(1, curr.distance/size)
				rp := math.Min(1, 1-sp)
				pressure = math.Min(1, prevPressure+(rp-prevPressure)*(sp*freehandRateOfPressureChange))
			}
			radius = strokeRadius(size, opts.thinning, pressure)
		} else {
			radius = size / 2
		}
		if math.IsNaN(firstRadius) {
			firstRadius = radius
		}
		radius = math.Max(0.01, radius)
		nextVector := curr.vector
		if i < len(points)-1 {
			nextVector = points[i+1].vector
		}
		nextDpr := 1.0
		if i < len(points)-1 {
			nextDpr = vDpr(curr.vector, nextVector)
		}
		prevDpr := vDpr(curr.vector, prevVector)
		isPointSharpCorner := prevDpr < 0 && !isPrevPointSharpCorner
		isNextPointSharpCorner := nextDpr < 0
		if isPointSharpCorner || isNextPointSharpCorner {
			offsetVec := vMul(vPer(prevVector), radius)
			step := 1.0 / 13
			for t := 0.0; t <= 1; t += step {
				tl = vRotAround(vSub(curr.point, offsetVec), curr.point, freehandFixedPi*t)
				leftPts = append(leftPts, tl)
				tr = vRotAround(vAdd(curr.point, offsetVec), curr.point, freehandFixedPi*-t)
				rightPts = append(rightPts, tr)
			}
			pl = tl
			pr = tr
			if isNextPointSharpCorner {
				isPrevPointSharpCorner = true
			}
			continue
		}
		isPrevPointSharpCorner = false
		if i == len(points)-1 {
			offsetVec := vMul(vPer(curr.vector), radius)
			leftPts = append(leftPts, vSub(curr.point, offsetVec))
			rightPts = append(rightPts, vAdd(curr.point, offsetVec))
			continue
		}
		offsetVec := vMul(vPer(vLrp(nextVector, curr.vector, nextDpr)), radius)
		tl = vSub(curr.point, offsetVec)
		if i <= 1 || vDist2(pl, tl) > minDistance {
			leftPts = append(leftPts, tl)
			pl = tl
		}
		tr = vAdd(curr.point, offsetVec)
		if i <= 1 || vDist2(pr, tr) > minDistance {
			rightPts = append(rightPts, tr)
			pr = tr
		}
		prevPressure = pressure
		prevVector = curr.vector
	}
	firstPoint := points[0].point
	lastPoint := vAdd(points[0].point, vec{1, 1})
	if len(points) > 1 {
		lastPoint = points[len(points)-1].point
	}
	var startCap, endCap []vec
	if len(points) == 1 {
		r := firstRadius
		if math.IsNaN(r) || r == 0 {
			r = radius
		}
		start := vPrj(firstPoint, vUni(vPer(vSub(firstPoint, lastPoint))), -r)
		var dot []vec
		step := 1.0 / 13
		for t := step; t <= 1; t += step {
			dot = append(dot, vRotAround(start, firstPoint, freehandFixedPi*2*t))
		}
		return dot
	}
	if len(rightPts) > 0 {
		step := 1.0 / 13
		for t := step; t <= 1; t += step {
			startCap = append(startCap, vRotAround(rightPts[0], firstPoint, freehandFixedPi*t))
		}
	}
	direction := vPer(vNeg(points[len(points)-1].vector))
	start := vPrj(lastPoint, direction, radius)
	step := 1.0 / 29
	for t := step; t < 1; t += step {
		endCap = append(endCap, vRotAround(start, lastPoint, freehandFixedPi*3*t))
	}
	result := make([]vec, 0, len(leftPts)+len(endCap)+len(rightPts)+len(startCap))
	result = append(result, leftPts...)
	result = append(result, endCap...)
	for i := len(rightPts) - 1; i >= 0; i-- {
		result = append(result, rightPts[i])
	}
	result = append(result, startCap...)
	return result
}

var freehandFixedPrecision = regexp.MustCompile(`(\s?[A-Z]?,?-?\d*\.\d{0,2})((\d|e|-)*)`)

// svgPathFromStroke mirrors Excalidraw's getSvgPathFromStroke, including its
// textual two-decimal truncation of every coordinate.
func svgPathFromStroke(points []vec) string {
	if len(points) == 0 {
		return ""
	}
	pointText := func(p vec) string { return jsNumber(p[0]) + "," + jsNumber(p[1]) }
	mid := func(a, b vec) vec { return vec{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2} }
	tokens := make([]string, 0, len(points)*2+6)
	tokens = append(tokens, "M", pointText(points[0]), "Q")
	maxIndex := len(points) - 1
	for i, p := range points {
		if i == maxIndex {
			tokens = append(tokens, pointText(p), pointText(mid(p, points[0])), "L", pointText(points[0]), "Z")
		} else {
			tokens = append(tokens, pointText(p), pointText(mid(p, points[i+1])))
		}
	}
	return freehandFixedPrecision.ReplaceAllString(strings.Join(tokens, " "), "${1}")
}

// freedrawPath returns the SVG path data for a freedraw element.
func freedrawPath(points []point, pressures []float64, simulatePressure bool, strokeWidth float64) string {
	var input []freehandInput
	switch {
	case simulatePressure:
		for _, p := range points {
			input = append(input, freehandInput{x: p[0], y: p[1]})
		}
	case len(points) > 0:
		for i, p := range points {
			in := freehandInput{x: p[0], y: p[1]}
			if i < len(pressures) {
				in.pressure = pressures[i]
				in.hasPressure = true
			}
			input = append(input, in)
		}
	default:
		input = []freehandInput{{x: 0, y: 0, pressure: 0.5, hasPressure: true}}
	}
	opts := freehandOptions{
		size:             strokeWidth * 4.25,
		thinning:         0.6,
		smoothing:        0.5,
		streamline:       0.5,
		simulatePressure: simulatePressure,
		// The reference passes !!element.lastCommittedPoint, and its restore
		// step resets lastCommittedPoint to null before export.
		last: false,
	}
	return svgPathFromStroke(getStrokeOutlinePoints(getStrokePoints(input, opts), opts))
}
