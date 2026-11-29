package render

import (
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"golang.org/x/image/math/fixed"

	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/lib/third_party/oksvg"
	"github.com/stubbedev/lys/lib/third_party/rasterx"
)

const gpaFlattenSteps = 16

// StatefulIcon is a GTK symbolic icon with states, rasterized once per
// path at one pixel size: the whole path, and for paths that draw
// themselves on, each quantised step of that motion. A frame blends
// these masks; nothing is rasterized after the load.
type StatefulIcon struct {
	doc        *gpaDoc
	w, h       int
	full       []*image.Alpha
	transition [][]*image.Alpha
	animation  [][]*image.Alpha
}

// LoadStatefulSVG rasterizes a stateful GTK symbolic icon (IsStatefulSVG)
// at w x h pixels, its strokes snapped as LoadSymbolicSVG snaps them. The
// icon it returns shows the initial state at rest and carries the
// StatefulIcon a player draws its other states and motion from.
func LoadStatefulSVG(data []byte, w, h int) (*Icon, error) {
	gdoc, err := parseGPA(data)
	if err != nil {
		return nil, err
	}
	doc, _, m, err := fitSVG(data, w, h)
	if err != nil {
		return nil, err
	}
	paths := doc.icon.SVGPaths
	if len(paths) != len(gdoc.paths) {
		return nil, fmt.Errorf("render: stateful svg draws %d paths but declares %d shapes", len(paths), len(gdoc.paths))
	}
	for _, c := range doc.clips {
		if len(c) > 0 {
			return nil, errors.New("render: stateful svg uses a clip-path")
		}
	}
	fit := snapStrokes(doc, m, w, h)
	s := &StatefulIcon{
		doc:        gdoc,
		w:          w,
		h:          h,
		full:       make([]*image.Alpha, len(paths)),
		transition: make([][]*image.Alpha, len(paths)),
		animation:  make([][]*image.Alpha, len(paths)),
	}
	for i := range paths {
		s.rasterPath(&paths[i], i, fit)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	player := NewIconPlayer(s, 0)
	player.Settle(true)
	player.Draw(s, img, 0, RGBA(255, 255, 255, 255))
	ic := stillIcon(img, 0, 0)
	ic.states = s
	return ic, nil
}

func (s *StatefulIcon) rasterPath(p *oksvg.SvgPath, i int, fit rasterx.Matrix2D) {
	s.full[i] = s.mask(p, fit, nil)
	if !p.Stroked() {
		return
	}
	g := s.doc.paths[i]
	length := pathLength(p, fit)
	if g.transitions() && g.transition.kind == gpaTransitionAnimate {
		grow := gpaGrow(g.origin)
		s.transition[i] = s.steps(p, fit, length, gpaSteps, func(k int) gpaKeyframe {
			return grow.at(float64(k)/gpaSteps, gpaEasingLinear)
		})
	}
	if g.animates() {
		motion := g.motion()
		n := motion.steps()
		s.animation[i] = s.steps(p, fit, length, n, func(k int) gpaKeyframe {
			return motion.at(float64(k)/float64(n), g.animation.easing)
		})
	}
}

func (s *StatefulIcon) steps(p *oksvg.SvgPath, fit rasterx.Matrix2D, length float64, n int, at func(k int) gpaKeyframe) []*image.Alpha {
	out := make([]*image.Alpha, n+1)
	for k := range out {
		ivs := at(k).intervals()
		out[k] = s.mask(p, fit, &dashed{intervals: ivs, length: length})
	}
	return out
}

type dashed struct {
	intervals [][2]float64
	length    float64
}

func (d *dashed) pattern() (dash []float64, offset float64) {
	at := 0.0
	for i, iv := range d.intervals {
		if i > 0 {
			dash = append(dash, (iv[0]-at)*d.length)
		}
		dash = append(dash, (iv[1]-iv[0])*d.length)
		at = iv[1]
	}
	dash = append(dash, 4*d.length)
	period := 0.0
	for _, v := range dash {
		period += v
	}
	return dash, period - float64(d.intervals[0][0]*d.length)
}

func (s *StatefulIcon) mask(p *oksvg.SvgPath, fit rasterx.Matrix2D, d *dashed) *image.Alpha {
	a := image.NewAlpha(image.Rect(0, 0, s.w, s.h))
	if d != nil {
		if len(d.intervals) == 0 {
			return a
		}
		if len(d.intervals) == 1 && d.intervals[0] == [2]float64{0, 1} {
			d = nil
		}
	}
	saved, savedOffset := p.Dash, p.DashOffset
	if d != nil {
		p.Dash, p.DashOffset = d.pattern()
	}
	drawSVGPaths(a, []oksvg.SvgPath{*p}, fit)
	p.Dash, p.DashOffset = saved, savedOffset
	return a
}

func pathLength(p *oksvg.SvgPath, fit rasterx.Matrix2D) float64 {
	t := fit.Mult(p.Transform())
	c := &lengthCollector{t: t}
	p.Path.AddTo(c)
	scale := math.Sqrt(math.Abs(float64(t.A*t.D) - float64(t.B*t.C)))
	if scale == 0 {
		return 0
	}
	return c.length / scale
}

type lengthCollector struct {
	t              rasterx.Matrix2D
	x, y           float64
	startX, startY float64
	length         float64
}

func (c *lengthCollector) point(p fixed.Point26_6) (float64, float64) {
	return c.t.Transform(float64(p.X)/64, float64(p.Y)/64)
}

func (c *lengthCollector) lineTo(x, y float64) {
	c.length += gomath.Hypot(x-c.x, y-c.y)
	c.x, c.y = x, y
}

func (c *lengthCollector) Start(a fixed.Point26_6) {
	c.x, c.y = c.point(a)
	c.startX, c.startY = c.x, c.y
}

func (c *lengthCollector) Line(b fixed.Point26_6) { c.lineTo(c.point(b)) }

func (c *lengthCollector) QuadBezier(b, d fixed.Point26_6) {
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

func (c *lengthCollector) CubeBezier(b, d, e fixed.Point26_6) {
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

func (c *lengthCollector) Stop(closeLoop bool) {
	if closeLoop {
		c.lineTo(c.startX, c.startY)
	}
}

var _ rasterx.Adder = (*lengthCollector)(nil)

// States are the icon's state names, state n at index n; empty when its
// states are only numbered.
func (s *StatefulIcon) States() []string { return s.doc.stateNames }

// Initial is the state the icon declares it starts in.
func (s *StatefulIcon) Initial() int { return s.doc.initial }

// Size is the pixel size the icon was rasterized at.
func (s *StatefulIcon) Size() (int, int) { return s.w, s.h }

// StateNamed is the state a name or a number from 0 to 63 picks.
func (s *StatefulIcon) StateNamed(name string) (int, error) {
	n, err := s.doc.state(name)
	if err != nil {
		return 0, fmt.Errorf("render: stateful icon state: %w", err)
	}
	return n, nil
}

func (s *StatefulIcon) maskFor(i int, f gpaPathFrame) *image.Alpha {
	switch f.kind {
	case gpaMaskTransition:
		if steps := s.transition[i]; steps != nil {
			return steps[f.step]
		}
	case gpaMaskAnimation:
		if steps := s.animation[i]; steps != nil {
			return steps[f.step]
		}
	}
	return s.full[i]
}

// Draw paints the icon as the player has it at now into dst, a raster of
// the icon's size, in tint: dst is overwritten, its alpha the union of
// the paths at their current opacity and draw step. It reports whether
// a later instant draws differently, so the caller knows to ask for
// another frame.
func (p *IconPlayer) Draw(icon *StatefulIcon, dst *image.RGBA, now time.Duration, tint Color) (moving bool) {
	w, h := icon.w, icon.h
	if dst.Rect.Dx() != w || dst.Rect.Dy() != h {
		panic(fmt.Sprintf("render: stateful icon of %dx%d drawn into %dx%d", w, h, dst.Rect.Dx(), dst.Rect.Dy()))
	}
	for y := range h {
		clear(dst.Pix[y*dst.Stride:][:4*w])
	}
	for i, path := range icon.doc.paths {
		f, more := p.frame(path, i, now)
		moving = moving || more
		if f.opacity <= 0 {
			continue
		}
		blendCoverage(dst, icon.maskFor(i, f), uint32(math.Round(f.opacity*255)))
	}
	tr, tg, tb, ta := uint32(tint.R()), uint32(tint.G()), uint32(tint.B()), uint32(tint.A())
	for y := range h {
		row := dst.Pix[y*dst.Stride:][:4*w]
		for x := 3; x < len(row); x += 4 {
			a := uint32(row[x])
			row[x-3] = uint8(min(tr*a/255, 255))
			row[x-2] = uint8(min(tg*a/255, 255))
			row[x-1] = uint8(min(tb*a/255, 255))
			row[x] = uint8(min(ta*a/255, 255))
		}
	}
	return moving
}

func blendCoverage(dst *image.RGBA, mask *image.Alpha, opacity uint32) {
	w, h := mask.Rect.Dx(), mask.Rect.Dy()
	for y := range h {
		src := mask.Pix[y*mask.Stride:][:w]
		row := dst.Pix[y*dst.Stride:][:4*w]
		for x, m := range src {
			if m == 0 {
				continue
			}
			c := uint32(m) * opacity / 255
			a := uint32(row[4*x+3])
			row[4*x+3] = uint8(min(a+c*(255-a)/255, 255))
		}
	}
}
