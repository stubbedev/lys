package render

import (
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/lib/third_party/oksvg"
	"github.com/stubbedev/lys/lib/third_party/rasterx"
)

// StatefulIcon is a GTK symbolic icon with states, rasterized once per
// path at one pixel size: the whole path, and for paths that draw
// themselves on or morph, each quantised step of that motion. A path
// attached to another (gpa:attach-to) is rasterized once around the
// point it rides by and placed along its target each frame. A frame
// blends these masks; nothing is rasterized after the load.
type StatefulIcon struct {
	doc        *gpaDoc
	w, h       int
	fit        rasterx.Matrix2D
	tracks     []*pathTrack
	full       []*image.Alpha
	transition [][]*image.Alpha
	animation  [][]*image.Alpha
}

type pathRaster struct {
	m    rasterx.Matrix2D
	w, h int
}

// LoadStatefulSVG rasterizes a stateful GTK symbolic icon (IsStatefulSVG)
// at w x h pixels, its strokes weighted and snapped as LoadSymbolicSVG
// does. The icon it returns shows the initial state at rest and carries
// the StatefulIcon a player draws its other states and motion from.
func LoadStatefulSVG(data []byte, w, h int, weight StrokeWeight) (*Icon, error) {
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
	fit := snapStrokes(doc, m, w, h, weight)
	s := &StatefulIcon{
		doc:        gdoc,
		w:          w,
		h:          h,
		fit:        fit,
		tracks:     make([]*pathTrack, len(paths)),
		full:       make([]*image.Alpha, len(paths)),
		transition: make([][]*image.Alpha, len(paths)),
		animation:  make([][]*image.Alpha, len(paths)),
	}
	local := make([]pathTrack, len(paths))
	for i := range paths {
		local[i] = flattenPath(&paths[i], rasterx.Identity)
	}
	for i := range paths {
		r, err := s.raster(local, i)
		if err != nil {
			return nil, err
		}
		if err := s.rasterPath(&paths[i], i, r, &local[i]); err != nil {
			return nil, err
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	player := NewIconPlayer(s, 0)
	player.Settle(true)
	player.Draw(s, img, 0, RGBA(255, 255, 255, 255))
	ic := stillIcon(img, 0, 0)
	ic.states = s
	return ic, nil
}

func (s *StatefulIcon) raster(local []pathTrack, i int) (pathRaster, error) {
	g := s.doc.paths[i]
	if g.attach == nil {
		return pathRaster{m: s.fit, w: s.w, h: s.h}, nil
	}
	t := g.attach.target
	if local[t].length == 0 {
		return pathRaster{}, fmt.Errorf("render: stateful svg: shape #%d attaches to shape #%d, which has no length to ride along", i, t)
	}
	s.tracks[t] = &local[t]
	ox, oy, _ := local[i].at(g.origin)
	m := rasterx.Matrix2D{A: s.fit.A, D: s.fit.D, E: float64(s.w) - float64(s.fit.A*ox), F: float64(s.h) - float64(s.fit.D*oy)}
	return pathRaster{m: m, w: 2 * s.w, h: 2 * s.h}, nil
}

func (s *StatefulIcon) rasterPath(p *oksvg.SvgPath, i int, r pathRaster, local *pathTrack) error {
	g := s.doc.paths[i]
	s.full[i] = s.mask(p, r, nil)
	stroked := p.Stroked()
	length := pathLength(p, r.m)
	if stroked && g.transitions() && g.transition.kind == gpaTransitionAnimate {
		grow := gpaGrow(g.origin)
		s.transition[i] = s.steps(p, r, length, gpaSteps, func(k int) gpaKeyframe {
			return grow.at(float64(k)/gpaSteps, gpaEasingLinear)
		})
	}
	if stroked && g.animates() {
		motion := g.motion()
		n := motion.steps()
		s.animation[i] = s.steps(p, r, length, n, func(k int) gpaKeyframe {
			return motion.at(float64(k)/float64(n), g.animation.easing)
		})
	}
	if g.transition.kind != gpaTransitionMorph {
		return nil
	}
	if !local.hasArea() {
		return fmt.Errorf("render: stateful svg: shape #%d morphs but its bounding box has no area, which GTK's morph filter draws as nothing", i)
	}
	t := r.m.Mult(p.Transform())
	region := morphRegion(local, t, r.w, r.h)
	filter := func(a *image.Alpha) *morphSource {
		return newMorphSource(a, region, gomath.Hypot(t.A, t.B), gomath.Hypot(t.C, t.D))
	}
	for k, a := range s.animation[i] {
		s.animation[i][k] = filter(a).step(1)
	}
	source := filter(s.full[i])
	s.full[i] = source.step(1)
	if g.transitions() {
		steps := make([]*image.Alpha, gpaSteps+1)
		for k := range gpaSteps {
			steps[k] = source.step(float64(k) / gpaSteps)
		}
		steps[gpaSteps] = s.full[i]
		s.transition[i] = steps
	}
	return nil
}

func (s *StatefulIcon) steps(p *oksvg.SvgPath, r pathRaster, length float64, n int, at func(k int) gpaKeyframe) []*image.Alpha {
	out := make([]*image.Alpha, n+1)
	for k := range out {
		ivs := at(k).intervals()
		out[k] = s.mask(p, r, &dashed{intervals: ivs, length: length})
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

func (s *StatefulIcon) mask(p *oksvg.SvgPath, r pathRaster, d *dashed) *image.Alpha {
	a := image.NewAlpha(image.Rect(0, 0, r.w, r.h))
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
	drawSVGPaths(a, []oksvg.SvgPath{*p}, r.m)
	p.Dash, p.DashOffset = saved, savedOffset
	return a
}

func pathLength(p *oksvg.SvgPath, fit rasterx.Matrix2D) float64 {
	t := fit.Mult(p.Transform())
	scale := math.Sqrt(math.Abs(float64(t.A*t.D) - float64(t.B*t.C)))
	if scale == 0 {
		return 0
	}
	return flattenPath(p, t).length / scale
}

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
		opacity := uint32(math.Round(f.opacity * 255))
		if path.attach == nil {
			blendCoverage(dst, icon.maskFor(i, f), opacity)
			continue
		}
		x, y, angle := p.placement(icon, path.attach, now)
		icon.blendPlaced(dst, icon.maskFor(i, f), opacity, x, y, angle)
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

func (p *IconPlayer) placement(icon *StatefulIcon, a *gpaAttachment, now time.Duration) (x, y, angle float64) {
	target := icon.doc.paths[a.target]
	f, _ := p.frame(target, a.target, now)
	px, py, angle := icon.tracks[a.target].at(a.offset(target, f))
	x, y = icon.fit.Transform(px, py)
	return x, y, angle
}

func (s *StatefulIcon) blendPlaced(dst *image.RGBA, mask *image.Alpha, opacity uint32, x, y, angle float64) {
	sin, cos := gomath.Sincos(angle)
	m00, m01 := cos, float64(sin*s.fit.A)/s.fit.D
	m10, m11 := -float64(sin*s.fit.D)/s.fit.A, cos
	cx, cy := float64(s.w)-0.5, float64(s.h)-0.5
	for py := range s.h {
		dy := float64(py) + 0.5 - y
		row := dst.Pix[py*dst.Stride:][:4*s.w]
		for px := range s.w {
			dx := float64(px) + 0.5 - x
			c := sampleAlpha(mask, cx+float64(m00*dx)+float64(m01*dy), cy+float64(m10*dx)+float64(m11*dy))
			if c == 0 {
				continue
			}
			row[4*px+3] = over(row[4*px+3], c*opacity/255)
		}
	}
}

func sampleAlpha(a *image.Alpha, x, y float64) uint32 {
	fx, fy := math.Floor(x), math.Floor(y)
	x0, y0 := int(fx), int(fy)
	w, h := a.Rect.Dx(), a.Rect.Dy()
	if x0 < -1 || y0 < -1 || x0 >= w || y0 >= h {
		return 0
	}
	tx, ty := x-fx, y-fy
	at := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= w || y >= h {
			return 0
		}
		return float64(a.Pix[y*a.Stride+x])
	}
	top := at(x0, y0) + float64((at(x0+1, y0)-at(x0, y0))*tx)
	bottom := at(x0, y0+1) + float64((at(x0+1, y0+1)-at(x0, y0+1))*tx)
	return uint32(math.Round(top + float64((bottom-top)*ty)))
}

func over(a uint8, c uint32) uint8 {
	return uint8(min(uint32(a)+c*(255-uint32(a))/255, 255))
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
			row[4*x+3] = over(row[4*x+3], uint32(m)*opacity/255)
		}
	}
}
