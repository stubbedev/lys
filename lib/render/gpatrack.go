package render

import (
	"math"

	"golang.org/x/image/math/fixed"

	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/lib/third_party/oksvg"
	"github.com/stubbedev/lys/lib/third_party/rasterx"
)

const gpaFlattenSteps = 16

type trackSegment struct {
	x, y, dx, dy  float64
	start, length float64
}

type pathTrack struct {
	segments               []trackSegment
	length                 float64
	startX, startY         float64
	minX, minY, maxX, maxY float64
}

func flattenPath(p *oksvg.SvgPath, t rasterx.Matrix2D) pathTrack {
	c := &trackCollector{t: t, track: pathTrack{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}}
	p.Path.AddTo(c)
	return c.track
}

func (t *pathTrack) at(offset float64) (x, y, angle float64) {
	n := len(t.segments)
	if n == 0 {
		return t.startX, t.startY, 0
	}
	d := float64(min(max(offset, 0), 1) * t.length)
	lo, hi := 0, n-1
	for lo < hi {
		mid := (lo + hi) / 2
		if s := t.segments[mid]; s.start+s.length < d {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	s := t.segments[lo]
	u := min(max(d-s.start, 0), s.length)
	return s.x + float64(s.dx*u), s.y + float64(s.dy*u), gomath.Atan2(s.dy, s.dx)
}

func (t *pathTrack) hasArea() bool { return t.maxX > t.minX && t.maxY > t.minY }

type trackCollector struct {
	t              rasterx.Matrix2D
	x, y           float64
	startX, startY float64
	started        bool
	track          pathTrack
}

func (c *trackCollector) point(p fixed.Point26_6) (float64, float64) {
	return c.t.Transform(float64(p.X)/64, float64(p.Y)/64)
}

func (c *trackCollector) lineTo(x, y float64) {
	length := gomath.Hypot(x-c.x, y-c.y)
	if length > 0 {
		tr := &c.track
		tr.segments = append(tr.segments, trackSegment{x: c.x, y: c.y, dx: (x - c.x) / length, dy: (y - c.y) / length, start: tr.length, length: length})
		tr.length += length
		tr.minX, tr.maxX = min(tr.minX, c.x, x), max(tr.maxX, c.x, x)
		tr.minY, tr.maxY = min(tr.minY, c.y, y), max(tr.maxY, c.y, y)
	}
	c.x, c.y = x, y
}

func (c *trackCollector) Start(a fixed.Point26_6) {
	c.x, c.y = c.point(a)
	c.startX, c.startY = c.x, c.y
	if !c.started {
		c.track.startX, c.track.startY, c.started = c.x, c.y, true
	}
}

func (c *trackCollector) Line(b fixed.Point26_6) { c.lineTo(c.point(b)) }

func (c *trackCollector) QuadBezier(b, d fixed.Point26_6) {
	x0, y0 := c.x, c.y
	x1, y1 := c.point(b)
	x2, y2 := c.point(d)
	for k := 1; k <= gpaFlattenSteps; k++ {
		t := float64(float64(k) / gpaFlattenSteps)
		u := 1 - t
		a, b, d := float64(u*u), float64(2*u*t), float64(t*t)
		c.lineTo(float64(a*x0)+float64(b*x1)+float64(d*x2), float64(a*y0)+float64(b*y1)+float64(d*y2))
	}
}

func (c *trackCollector) CubeBezier(b, d, e fixed.Point26_6) {
	x0, y0 := c.x, c.y
	x1, y1 := c.point(b)
	x2, y2 := c.point(d)
	x3, y3 := c.point(e)
	for k := 1; k <= gpaFlattenSteps; k++ {
		t := float64(float64(k) / gpaFlattenSteps)
		u := 1 - t
		a, b, d, f := float64(u*u*u), float64(3*u*u*t), float64(3*u*t*t), float64(t*t*t)
		c.lineTo(float64(a*x0)+float64(b*x1)+float64(d*x2)+float64(f*x3), float64(a*y0)+float64(b*y1)+float64(d*y2)+float64(f*y3))
	}
}

func (c *trackCollector) Stop(closeLoop bool) {
	if closeLoop {
		c.lineTo(c.startX, c.startY)
	}
}

var _ rasterx.Adder = (*trackCollector)(nil)
