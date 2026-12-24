package excalidrawsvg

import (
	"math"
)

// This file follows Excalidraw 0.18.1's element bounds, which decide the
// exported canvas size and every element's rotation center.

type coords struct {
	x1, y1, x2, y2, cx, cy float64
}

func pointsMinMax(points []point) (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	for _, p := range points {
		minX = math.Min(minX, p[0])
		minY = math.Min(minY, p[1])
		maxX = math.Max(maxX, p[0])
		maxY = math.Max(maxY, p[1])
	}
	return
}

func pointsCoords(el *element) coords {
	minX, minY, maxX, maxY := pointsMinMax(el.points)
	x1, y1, x2, y2 := minX+el.x, minY+el.y, maxX+el.x, maxY+el.y
	return coords{x1, y1, x2, y2, (x1 + x2) / 2, (y1 + y2) / 2}
}

// cubicBounds ports getCubicBezierCurveBound.
func cubicRoots(p0, p1, p2, p3 float64) (v1, v2 float64, ok1, ok2, hasRoots bool) {
	i := p1 - p0
	r := p2 - p1
	l := p3 - p2
	a := 3*i - 6*r + 3*l
	b := 6*r - 6*i
	c := 3 * i
	d := b*b - 4*a*c
	if !(d >= 0) {
		return 0, 0, false, false, false
	}
	hasRoots = true
	var t1, t2 float64
	if a == 0 {
		t1 = -c / b
		t2 = t1
	} else {
		t1 = (-b + math.Sqrt(d)) / (2 * a)
		t2 = (-b - math.Sqrt(d)) / (2 * a)
	}
	eval := func(t float64) float64 {
		u := 1 - t
		return math.Pow(u, 3)*p0 + 3*math.Pow(u, 2)*t*p1 + 3*u*math.Pow(t, 2)*p2 + math.Pow(t, 3)*p3
	}
	ok1 = t1 >= 0 && t1 <= 1
	ok2 = t2 >= 0 && t2 <= 1
	if ok1 {
		v1 = eval(t1)
	}
	if ok2 {
		v2 = eval(t2)
	}
	return v1, v2, ok1, ok2, hasRoots
}

func cubicBounds(p0, p1, p2, p3 point) (minX, minY, maxX, maxY float64) {
	minX = math.Min(p0[0], p3[0])
	maxX = math.Max(p0[0], p3[0])
	if v1, v2, ok1, ok2, ok := cubicRoots(p0[0], p1[0], p2[0], p3[0]); ok {
		if ok1 {
			minX, maxX = math.Min(minX, v1), math.Max(maxX, v1)
		}
		if ok2 {
			minX, maxX = math.Min(minX, v2), math.Max(maxX, v2)
		}
	}
	minY = math.Min(p0[1], p3[1])
	maxY = math.Max(p0[1], p3[1])
	if v1, v2, ok1, ok2, ok := cubicRoots(p0[1], p1[1], p2[1], p3[1]); ok {
		if ok1 {
			minY, maxY = math.Min(minY, v1), math.Max(maxY, v1)
		}
		if ok2 {
			minY, maxY = math.Min(minY, v2), math.Max(maxY, v2)
		}
	}
	return
}

// opsBounds ports getMinMaxXYFromCurvePathOps.
func opsBounds(ops []roughOp, transform func(point) point) (minX, minY, maxX, maxY float64) {
	minX, minY = math.Inf(1), math.Inf(1)
	maxX, maxY = math.Inf(-1), math.Inf(-1)
	current := point{0, 0}
	for _, op := range ops {
		switch op.kind {
		case opMove:
			current = point{op.data[0], op.data[1]}
		case opBCurveTo:
			c1 := point{op.data[0], op.data[1]}
			c2 := point{op.data[2], op.data[3]}
			end := point{op.data[4], op.data[5]}
			p0 := current
			if transform != nil {
				c1, c2, end, p0 = transform(c1), transform(c2), transform(end), transform(current)
			}
			current = point{op.data[4], op.data[5]}
			x1, y1, x2, y2 := cubicBounds(p0, c1, c2, end)
			minX, minY = math.Min(minX, x1), math.Min(minY, y1)
			maxX, maxY = math.Max(maxX, x2), math.Max(maxY, y2)
		case opLineTo:
			// The reference ignores lineTo ops when measuring curves.
		}
	}
	return
}

// boundsShape is the shape the reference uses for linear bounds: never the
// elbow path, and generated with the non-continuous rough options.
func boundsShape(el *element) drawable {
	o := generateRoughOptions(el, false)
	switch {
	case el.roundness != nil:
		return genCurve(el.points, o)
	case o.fill != "":
		return genPolygon(el.points, o)
	}
	return genLinearPath(el.points, o)
}

type renderContext struct {
	byID map[string]*element
}

// absoluteCoords ports getElementAbsoluteCoords. shape, when non-nil, is the
// already generated linear shape used once the reference has cached it.
func (rc *renderContext) absoluteCoords(el *element, shape *drawable) coords {
	switch {
	case el.kind == elementTypeFreedraw:
		return pointsCoords(el)
	case isLinear(el):
		if len(el.points) < 2 || shape == nil {
			return pointsCoords(el)
		}
		minX, minY, maxX, maxY := opsBounds(curvePathOps(*shape), nil)
		x1, y1, x2, y2 := minX+el.x, minY+el.y, maxX+el.x, maxY+el.y
		return coords{x1, y1, x2, y2, (x1 + x2) / 2, (y1 + y2) / 2}
	case el.kind == elementTypeText:
		if container := rc.container(el); container != nil && container.kind == elementTypeArrow {
			p := rc.boundTextPosition(container, el, nil)
			return coords{p[0], p[1], p[0] + el.width, p[1] + el.height, p[0] + el.width/2, p[1] + el.height/2}
		}
	}
	return coords{el.x, el.y, el.x + el.width, el.y + el.height, el.x + el.width/2, el.y + el.height/2}
}

func (rc *renderContext) container(el *element) *element {
	if el.containerID == "" {
		return nil
	}
	return rc.byID[el.containerID]
}

func (rc *renderContext) boundTextElement(el *element) *element {
	if el.boundText == "" {
		return nil
	}
	text := rc.byID[el.boundText]
	if text == nil || text.kind != elementTypeText {
		return nil
	}
	return text
}

// boundTextPosition ports LinearElementEditor.getBoundTextElementPosition.
// For a curved arrow with an even number of points the reference measures
// along the curve; the native renderer keeps the label's stored position.
func (rc *renderContext) boundTextPosition(arrow, text *element, shape *drawable) point {
	c := rc.absoluteCoords(arrow, shape)
	center := point{c.cx, c.cy}
	global := func(p point) point { return rotatePoint(point{arrow.x + p[0], arrow.y + p[1]}, center, arrow.angle) }
	n := len(arrow.points)
	if n%2 == 1 {
		mid := global(arrow.points[n/2])
		return point{mid[0] - text.width/2, mid[1] - text.height/2}
	}
	if n > 2 && arrow.roundness != nil {
		return point{text.x, text.y}
	}
	l := n/2 - 1
	a := global(arrow.points[l])
	b := global(arrow.points[l+1])
	mid := point{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2}
	return point{mid[0] - text.width/2, mid[1] - text.height/2}
}

// minMaxWithBoundText ports getMinMaxXYWithBoundText.
func (rc *renderContext) minMaxWithBoundText(arrow, text *element, b [4]float64) [4]float64 {
	x1, y1, x2, y2 := b[0], b[1], b[2], b[3]
	cx, cy := (x1+x2)/2, (y1+y2)/2
	pos := rc.boundTextPosition(arrow, text, nil)
	d, c := pos[0], pos[1]
	h := d + text.width
	u := c + text.height
	center := point{cx, cy}
	g := rotatePoint(point{x1, y1}, center, arrow.angle)
	m := rotatePoint(point{x2, y1}, center, arrow.angle)
	w := rotatePoint(point{d, c}, center, -arrow.angle)
	v := rotatePoint(point{h, c}, center, -arrow.angle)
	y := rotatePoint(point{d, u}, center, -arrow.angle)
	x := rotatePoint(point{h, u}, center, -arrow.angle)
	switch {
	case g[0] < m[0] && g[1] >= m[1]:
		x1 = math.Min(x1, y[0])
		x2 = math.Max(x2, math.Max(v[0], x[0]))
		y1 = math.Min(y1, w[1])
		y2 = math.Max(y2, x[1])
	case g[0] >= m[0] && g[1] > m[1]:
		x1 = math.Min(x1, x[0])
		x2 = math.Max(x2, math.Max(w[0], v[0]))
		y1 = math.Min(y1, y[1])
		y2 = math.Max(y2, v[1])
	case g[0] >= m[0]:
		x1 = math.Min(x1, v[0])
		x2 = math.Max(x2, y[0])
		y1 = math.Min(y1, x[1])
		y2 = math.Max(y2, w[1])
	case g[1] <= m[1]:
		x1 = math.Min(x1, math.Min(v[0], w[0]))
		x2 = math.Max(x2, x[0])
		y1 = math.Min(y1, v[1])
		y2 = math.Max(y2, y[1])
	}
	return [4]float64{x1, y1, x2, y2}
}

// elementBounds ports ElementBounds.calculateBounds.
func (rc *renderContext) elementBounds(el *element) [4]float64 {
	c := rc.absoluteCoords(el, nil)
	center := point{c.cx, c.cy}
	switch {
	case el.kind == elementTypeFreedraw:
		rotated := make([]point, len(el.points))
		for i, p := range el.points {
			rotated[i] = rotatePoint(p, point{c.cx - el.x, c.cy - el.y}, el.angle)
		}
		minX, minY, maxX, maxY := pointsMinMax(rotated)
		return [4]float64{minX + el.x, minY + el.y, maxX + el.x, maxY + el.y}
	case isLinear(el):
		var b [4]float64
		if len(el.points) < 2 {
			p := rotatePoint(point{el.x + el.points[0][0], el.y + el.points[0][1]}, center, el.angle)
			b = [4]float64{p[0], p[1], p[0], p[1]}
		} else {
			shape := boundsShape(el)
			minX, minY, maxX, maxY := opsBounds(curvePathOps(shape), func(p point) point {
				return rotatePoint(point{el.x + p[0], el.y + p[1]}, center, el.angle)
			})
			b = [4]float64{minX, minY, maxX, maxY}
		}
		if text := rc.boundTextElement(el); text != nil {
			b = rc.minMaxWithBoundText(el, text, b)
		}
		return b
	case el.kind == elementTypeDiamond:
		a := rotatePoint(point{c.cx, c.y1}, center, el.angle)
		b := rotatePoint(point{c.cx, c.y2}, center, el.angle)
		d := rotatePoint(point{c.x1, c.cy}, center, el.angle)
		e := rotatePoint(point{c.x2, c.cy}, center, el.angle)
		return [4]float64{
			math.Min(math.Min(a[0], b[0]), math.Min(d[0], e[0])),
			math.Min(math.Min(a[1], b[1]), math.Min(d[1], e[1])),
			math.Max(math.Max(a[0], b[0]), math.Max(d[0], e[0])),
			math.Max(math.Max(a[1], b[1]), math.Max(d[1], e[1])),
		}
	case el.kind == elementTypeEllipse:
		w := (c.x2 - c.x1) / 2
		h := (c.y2 - c.y1) / 2
		cos := math.Cos(el.angle)
		sin := math.Sin(el.angle)
		ww := math.Hypot(w*cos, h*sin)
		hh := math.Hypot(h*cos, w*sin)
		return [4]float64{c.cx - ww, c.cy - hh, c.cx + ww, c.cy + hh}
	}
	a := rotatePoint(point{c.x1, c.y1}, center, el.angle)
	b := rotatePoint(point{c.x1, c.y2}, center, el.angle)
	d := rotatePoint(point{c.x2, c.y2}, center, el.angle)
	e := rotatePoint(point{c.x2, c.y1}, center, el.angle)
	return [4]float64{
		math.Min(math.Min(a[0], b[0]), math.Min(d[0], e[0])),
		math.Min(math.Min(a[1], b[1]), math.Min(d[1], e[1])),
		math.Max(math.Max(a[0], b[0]), math.Max(d[0], e[0])),
		math.Max(math.Max(a[1], b[1]), math.Max(d[1], e[1])),
	}
}
