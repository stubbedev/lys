package onerender

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// This file builds the contours of boxes with shaped corners (CSS Borders 4
// section 3.9.4) and of border-shape.

type shapePt struct{ x, y float64 }

func (a shapePt) add(b shapePt) shapePt   { return shapePt{a.x + b.x, a.y + b.y} }
func (a shapePt) sub(b shapePt) shapePt   { return shapePt{a.x - b.x, a.y - b.y} }
func (a shapePt) scale(f float64) shapePt { return shapePt{float64(a.x * f), float64(a.y * f)} }
func (a shapePt) dot(b shapePt) float64   { return float64(a.x*b.x) + float64(a.y*b.y) }
func (a shapePt) perp() shapePt           { return shapePt{-a.y, a.x} }
func (a shapePt) norm() shapePt {
	l := gomath.Hypot(a.x, a.y)
	if l == 0 {
		return a
	}
	return shapePt{a.x / l, a.y / l}
}

// shapeCurveSteps is how many segments a shaped corner curve is cut into.
const shapeCurveSteps = 50

// outsetAdjustedRadius is CSS Borders 4 section 3 "outset-adjusted border
// radius": it keeps a small rounded corner from turning disproportionally
// round when an edge is expanded by a large outset.
func outsetAdjustedRadius(w, h, rw, rh, ow, oh float64) (float64, float64) {
	coverage := 2 * math.Min(rw/w, rh/h)
	if !(w > 0 && h > 0) {
		coverage = 0
	}
	dim := func(r, o float64) float64 {
		if r > o || coverage > 1 {
			return r + o
		}
		ratio := r / o
		return r + float64(o*(1-float64(gomath.Pow(1-ratio, 3)*(1-float64(coverage*coverage*coverage)))))
	}
	return dim(rw, ow), dim(rh, oh)
}

// halfCorner is the normalized superellipse half corner of K (CSS Borders 4
// section 3.9.6).
func halfCorner(k float64) float64 {
	switch {
	case math.IsInf(k, -1):
		return 0
	case math.IsInf(k, 1):
		return 1
	}
	c := gomath.Pow(0.5, 1/gomath.Pow(2, math.Abs(k)))
	if k < 0 {
		return 1 - c
	}
	return c
}

// lineIntersect intersects the infinite lines (a1,a2) and (b1,b2); ok is
// false when they are parallel.
func lineIntersect(a1, a2, b1, b2 shapePt) (shapePt, bool) {
	d1, d2 := a2.sub(a1), b2.sub(b1)
	den := float64(d1.x*d2.y) - float64(d1.y*d2.x)
	if math.Abs(den) < 1e-12 {
		return shapePt{}, false
	}
	t := (float64((b1.x-a1.x)*d2.y) - float64((b1.y-a1.y)*d2.x)) / den
	return a1.add(d1.scale(t)), true
}

// shapedCorner returns the points of one corner of a contour, from where the
// previous edge ends to where the next edge starts (CSS Borders 4 section
// 3.9.4.2, the border-aligned corner clip-out path). The result is nil when
// the corner stays a plain corner: out comes back unchanged.
func shapedCorner(startR, endR, startIn, endIn float64, target, v3, v2 shapePt, k float64, out []shapePt) []shapePt {
	if !(startR > 0 && endR > 0) || math.IsInf(k, 1) {
		return out
	}
	origOuter := target.add(v3.scale(-endIn)).add(v2.scale(-startIn))
	origStart := origOuter.add(v3.scale(endR))
	origEnd := origOuter.add(v2.scale(startR))
	hc := halfCorner(k)
	cpx := math.Min(math.Max(float64(1/(math.Sqrt2-1)*hc)-1/math.Sqrt2, 0), 1)
	if k > 0 && k != 1 {
		// Browsers' superellipse corners start their inset curves with a
		// normal that leans toward the edge by an amount that grows with
		// 1-hc (fitted to the shapes they draw for k from 0.6 to 4; a
		// round corner, k = 1, is a circle and keeps its normal on the
		// axis).
		cpx = math.Min(float64(0.7177*hc)+0.3107, 1)
	}
	insetDiff := math.Min(math.Max(endIn-startIn, -startR), endR)
	if k <= 0 && (insetDiff == -startR || insetDiff == endR) {
		return out
	}
	startCP, endCP := cpx, cpx
	if insetDiff != 0 {
		s := math.Sqrt(math.Max(float64(startR*startR)+float64(endR*endR)-float64(insetDiff*insetDiff), 0))
		bnx := float64(endR*insetDiff) + float64(startR*s)
		bny := float64(-startR*insetDiff) + float64(endR*s)
		bevel := startR * bny / (float64(startR*bny) + float64(endR*bnx))
		if k < 0 {
			startCP = bevel * (2 * cpx)
		} else {
			startCP = 1 - float64((1-bevel)*(2*(1-cpx)))
		}
		endCP = 2*cpx - startCP
	}
	usn := shapePt{(1 - startCP) * startR, startCP * endR}.norm()
	uen := shapePt{endCP * startR, (1 - endCP) * endR}.norm()
	startN := v3.scale(usn.x).add(v2.scale(usn.y))
	endN := v3.scale(uen.x).add(v2.scale(uen.y))
	adjStart := origStart.add(startN.scale(startIn))
	adjEnd := origEnd.add(endN.scale(endIn))
	startTan := startN.perp().scale(-1)
	endTan := endN.perp()
	miterStart, miterEnd := adjStart, adjEnd
	if startIn < 0 {
		clipStart := target.add(v3)
		if p, ok := lineIntersect(adjStart, adjStart.add(startTan), clipStart, target); ok {
			miterStart = p
		}
		if k >= 0 {
			adjStart = miterStart
		}
	}
	if endIn < 0 {
		clipEnd := target.add(v2)
		if p, ok := lineIntersect(adjEnd, adjEnd.add(endTan), clipEnd, target); ok {
			miterEnd = p
		}
		if k >= 0 {
			adjEnd = miterEnd
		}
	}
	diag := adjEnd.sub(adjStart)
	adjH := diag.dot(v2)
	adjOuter := adjEnd.add(v2.scale(-adjH))
	adjCenter := adjStart.add(v2.scale(adjH))
	mapTo := func(x, y float64, start, end, center shapePt) shapePt {
		return center.add(end.sub(center).scale(x)).add(start.sub(center).scale(y))
	}
	var self *shapePt
	if k < 0 && startIn < 0 && endIn < 0 {
		if -endIn >= startR {
			if p, ok := lineIntersect(miterStart, adjStart, miterEnd, adjEnd); ok && onSegment(p, miterStart, adjStart) {
				self = &p
			}
		}
		if self == nil && -startIn >= endR {
			if p, ok := lineIntersect(miterEnd, adjEnd, miterStart, adjStart); ok && onSegment(p, miterEnd, adjEnd) {
				self = &p
			}
		}
	}
	out = append(out, miterStart)
	switch {
	case self != nil:
		out = append(out, *self)
	case math.IsInf(k, -1):
		out = append(out, adjCenter)
	case k > 0 || k <= -1:
		n := gomath.Pow(2, math.Abs(k))
		centre := adjCenter
		if k < 0 {
			centre = adjOuter
		}
		if k == 2 {
			// A squircle corner is drawn the way browsers draw it: two cubic
			// curves that meet on the diagonal, each within a thousandth of
			// the exact superellipse, so edges land on the same pixels.
			for i := 0; i <= shapeCurveSteps/2; i++ {
				c := cubicPt(squircleHalf, float64(i)/(shapeCurveSteps/2))
				out = append(out, mapTo(c.x, c.y, adjStart, adjEnd, centre))
			}
			for i := 1; i <= shapeCurveSteps/2; i++ {
				c := cubicPt(squircleHalf, 1-float64(i)/(shapeCurveSteps/2))
				out = append(out, mapTo(c.y, c.x, adjStart, adjEnd, centre))
			}
			out = append(out, miterEnd)
			return out
		}
		for i := 0; i <= shapeCurveSteps; i++ {
			t := float64(i) / shapeCurveSteps
			out = append(out, mapTo(gomath.Pow(t, 1/n), gomath.Pow(1-t, 1/n), adjStart, adjEnd, centre))
		}
	case k > -1 && k < 0:
		ti, ok := lineIntersect(adjStart, adjStart.add(startTan), adjEnd, adjEnd.add(endTan))
		if !ok {
			ti = adjStart
		}
		for i := 0; i <= shapeCurveSteps; i++ {
			t := float64(i) / shapeCurveSteps
			out = append(out, mapTo(1-math.Sqrt(1-t), 1-math.Sqrt(t), adjStart, adjEnd, ti))
		}
	}
	out = append(out, miterEnd)
	return out
}

// squircleHalf holds the control points, in the unit corner (the start of the
// curve at (0, 1), the diagonal at (0.8409, 0.8409)), of the first half of a
// squircle corner; the second half is its mirror image.
var squircleHalf = [4]shapePt{{0, 1}, {0.44005, 1}, {0.68037, 1.00142}, {0.840896, 0.840896}}

// cubicPt evaluates a cubic Bezier curve at t.
func cubicPt(c [4]shapePt, t float64) shapePt {
	u := 1 - t
	a, b, d, e := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
	return shapePt{float64(a*c[0].x) + float64(b*c[1].x) + float64(d*c[2].x) + float64(e*c[3].x), float64(a*c[0].y) + float64(b*c[1].y) + float64(d*c[2].y) + float64(e*c[3].y)}
}

func onSegment(p, a, b shapePt) bool {
	d := b.sub(a)
	l2 := d.dot(d)
	if l2 == 0 {
		return false
	}
	t := p.sub(a).dot(d) / l2
	return t >= -1e-9 && t <= 1+1e-9
}

// shapeContour traces the border contour of the border box r with the used
// radii rad and corner shapes ks (top-left, top-right, bottom-right,
// bottom-left), inset by ins (top, right, bottom, left; negative grows it).
// The path is one closed figure, clockwise.
func shapeContour(pb *PathBuilder, r Rect, rad Radii, ks [4]float64, ins [4]float64) {
	t := Rect{r.X + ins[3], r.Y + ins[0], r.W - ins[3] - ins[1], r.H - ins[0] - ins[2]}
	left, top, right, bottom := t.X, t.Y, t.X+t.W, t.Y+t.H
	adj := func(i int, ix, iy float64) (float64, float64) {
		aw, ah := outsetAdjustedRadius(r.W, r.H, rad[2*i], rad[2*i+1], -ix, -iy)
		return rad[2*i] - aw, rad[2*i+1] - ah
	}
	var buf [4*(shapeCurveSteps+3) + 4]shapePt
	pts := buf[:0]
	corner := func(n0 int, p shapePt) {
		if len(pts) == n0 {
			pts = append(pts, p)
		}
	}
	n0 := len(pts)
	w, h := adj(0, ins[3], ins[0])
	pts = shapedClipped(t, n0, shapedCorner(rad[0], rad[1], w, h, shapePt{left, top}, shapePt{0, 1}, shapePt{1, 0}, ks[0], pts))
	corner(n0, shapePt{left, top})
	n0 = len(pts)
	w, h = adj(1, ins[1], ins[0])
	pts = shapedClipped(t, n0, shapedCorner(rad[3], rad[2], h, w, shapePt{right, top}, shapePt{-1, 0}, shapePt{0, 1}, ks[1], pts))
	corner(n0, shapePt{right, top})
	n0 = len(pts)
	w, h = adj(2, ins[1], ins[2])
	pts = shapedClipped(t, n0, shapedCorner(rad[4], rad[5], w, h, shapePt{right, bottom}, shapePt{0, -1}, shapePt{-1, 0}, ks[2], pts))
	corner(n0, shapePt{right, bottom})
	n0 = len(pts)
	w, h = adj(3, ins[3], ins[2])
	pts = shapedClipped(t, n0, shapedCorner(rad[7], rad[6], h, w, shapePt{left, bottom}, shapePt{1, 0}, shapePt{0, -1}, ks[3], pts))
	corner(n0, shapePt{left, bottom})
	for i, p := range pts {
		if i == 0 {
			pb.MoveTo(p.x, p.y)
		} else {
			pb.LineTo(p.x, p.y)
		}
	}
	pb.Close()
}

// shapedClipped keeps the part of the corner points pts[n0:] that lies inside
// the target rectangle t: the clip-out region of a corner only removes area
// from the rectangle (CSS Borders 4 section 3.9.4.2), so a curve that starts
// beyond an edge of an inset rectangle is cut where it crosses that edge.
func shapedClipped(t Rect, n0 int, pts []shapePt) []shapePt {
	if len(pts) <= n0 {
		return pts
	}
	c := pts[n0:]
	const eps = 1e-6
	x0, y0, x1, y1 := t.X-eps, t.Y-eps, t.X+t.W+eps, t.Y+t.H+eps
	inside := true
	for _, p := range c {
		if p.x < x0 || p.x > x1 || p.y < y0 || p.y > y1 {
			inside = false
			break
		}
	}
	if inside {
		return pts
	}
	var tmp [4*(shapeCurveSteps+3) + 4]shapePt
	out := tmp[:0]
	for i := 0; i+1 < len(c); i++ {
		a, b := c[i], c[i+1]
		t0, t1 := 0.0, 1.0
		d := b.sub(a)
		ok := true
		for _, e := range [4][2]float64{{-d.x, a.x - x0}, {d.x, x1 - a.x}, {-d.y, a.y - y0}, {d.y, y1 - a.y}} {
			p, q := e[0], e[1]
			if p == 0 {
				if q < 0 {
					ok = false
				}
				continue
			}
			r := q / p
			if p < 0 {
				t0 = math.Max(t0, r)
			} else {
				t1 = math.Min(t1, r)
			}
		}
		if !ok || t0 > t1 {
			continue
		}
		p0, p1 := a.add(d.scale(t0)), a.add(d.scale(t1))
		if len(out) == 0 || out[len(out)-1] != p0 {
			out = append(out, p0)
		}
		out = append(out, p1)
	}
	pts = pts[:n0]
	return append(pts, out...)
}
