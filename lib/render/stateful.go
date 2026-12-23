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
// path at one pixel size: the whole path in each of its poses, and for
// paths that draw themselves on, morph or blend between poses, each
// quantised step of that motion. A path attached to another
// (gpa:attach-to) is rasterized once around the point it rides by and
// placed along its target each frame. A frame blends these masks;
// nothing is rasterized after the load.
type StatefulIcon struct {
	doc        *gpaDoc
	w, h       int
	fit        rasterx.Matrix2D
	tracks     []*pathTrack
	full       [][]*image.Alpha
	transition [][][]*image.Alpha
	animation  [][]*image.Alpha
	tween      [][]*image.Alpha
	paint      []uint32
}

type pathRaster struct {
	m    rasterx.Matrix2D
	w, h int
}

// LoadStatefulSVG rasterizes a stateful GTK symbolic icon (gpa.IsStateful)
// at w x h pixels, its strokes weighted and snapped as LoadSymbolicSVG
// does. A shape drawn for one weight only (lys:weight) is left out at
// the others, so an icon can redraw what a heavier stroke would crowd.
// The icon it returns shows the initial state at rest and carries the
// StatefulIcon a player draws its other states and motion from.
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
	if err := keepWeight(gdoc, doc, weight); err != nil {
		return nil, err
	}
	paths = doc.icon.SVGPaths
	fit := snapStrokes(doc, m, w, h, weight)
	s := &StatefulIcon{
		doc:        gdoc,
		w:          w,
		h:          h,
		fit:        fit,
		tracks:     make([]*pathTrack, len(paths)),
		full:       make([][]*image.Alpha, len(paths)),
		transition: make([][][]*image.Alpha, len(paths)),
		animation:  make([][]*image.Alpha, len(paths)),
		tween:      make([][]*image.Alpha, len(paths)),
		paint:      make([]uint32, len(paths)),
	}
	for i := range paths {
		if gdoc.paths[i].opaque {
			s.paint[i] = liftPaint(&paths[i])
		}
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
	player.SetSettled(true)
	player.Draw(s, img, 0, RGBA(255, 255, 255, 255))
	ic := stillIcon(img, DeviceScale{})
	ic.states = s
	return ic, nil
}

func liftPaint(p *oksvg.SvgPath) uint32 {
	opacity := p.FillOpacity
	if p.Stroked() {
		opacity = p.LineOpacity
	}
	p.FillOpacity, p.LineOpacity = 1, 1
	return uint32(math.Round(opacity * 255))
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
	stroked := p.Stroked()
	shapes := []rasterx.Path{p.Path}
	if g.pose != nil {
		if g.transition.kind == gpaTransitionMorph {
			return fmt.Errorf("render: stateful svg: shape #%d both morphs and changes pose", i)
		}
		if !stroked && g.pose.trim != gpaWhole {
			return fmt.Errorf("render: stateful svg: shape #%d is filled, so lys:pose-trim has no stroke to trim", i)
		}
		alt, err := posedPath(p, g.pose.d)
		if err != nil {
			return fmt.Errorf("render: stateful svg: shape #%d: %w", i, err)
		}
		shapes = append(shapes, alt)
	}
	s.full[i] = make([]*image.Alpha, len(shapes))
	s.transition[i] = make([][]*image.Alpha, len(shapes))
	for pose, shape := range shapes {
		q := *p
		q.Path = shape
		trim := g.trimOf(pose)
		length := pathLength(&q, r.m)
		s.full[i][pose] = s.mask(&q, r, trimmed(trim.clip([][2]float64{{0, 1}}), length))
		if stroked && g.transitions() && g.transition.kind == gpaTransitionAnimate {
			grow := gpaGrow(g.origin)
			s.transition[i][pose] = s.steps(&q, r, length, gpaSteps, func(k int) [][2]float64 {
				return trim.clip(grow.at(float64(k)/gpaSteps, gpaEasingLinear).intervals())
			})
		}
	}
	if g.posing() {
		s.tween[i] = make([]*image.Alpha, gpaSteps+1)
		for k := range s.tween[i] {
			v := float64(k) / gpaSteps
			q := *p
			q.Path = lerpPath(shapes[0], shapes[1], v)
			trim := gpaWhole.lerp(g.pose.trim, v)
			s.tween[i][k] = s.mask(&q, r, trimmed(trim.clip([][2]float64{{0, 1}}), pathLength(&q, r.m)))
		}
	}
	length := pathLength(p, r.m)
	if stroked && g.animates() {
		motion := g.motion()
		n := motion.steps()
		s.animation[i] = s.steps(p, r, length, n, func(k int) [][2]float64 {
			return motion.at(float64(k)/float64(n), g.animation.easing).intervals()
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
	source := filter(s.full[i][0])
	s.full[i][0] = source.step(1)
	if g.transitions() {
		steps := make([]*image.Alpha, gpaSteps+1)
		for k := range gpaSteps {
			steps[k] = source.step(float64(k) / gpaSteps)
		}
		steps[gpaSteps] = s.full[i][0]
		s.transition[i][0] = steps
	}
	return nil
}

func trimmed(ivs [][2]float64, length float64) *dashed {
	if len(ivs) == 1 && ivs[0] == [2]float64{0, 1} {
		return nil
	}
	return &dashed{intervals: ivs, length: length}
}

func (s *StatefulIcon) steps(p *oksvg.SvgPath, r pathRaster, length float64, n int, at func(k int) [][2]float64) []*image.Alpha {
	out := make([]*image.Alpha, n+1)
	for k := range out {
		out[k] = s.mask(p, r, &dashed{intervals: at(k), length: length})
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
	scale := linearScale(t)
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
		if steps := s.transition[i][f.pose]; steps != nil {
			return steps[f.step]
		}
	case gpaMaskAnimation:
		if steps := s.animation[i]; steps != nil {
			return steps[f.step]
		}
	case gpaMaskTween:
		return s.tween[i][f.step]
	}
	return s.full[i][f.pose]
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
		switch {
		case path.attach != nil:
			x, y, angle := p.placement(icon, path.attach, now)
			icon.blendPlaced(dst, icon.maskFor(i, f), opacity, x, y, angle)
		case path.opaque:
			coverWith(dst, icon.maskFor(i, f), opacity, icon.paint[i])
		default:
			blendCoverage(dst, icon.maskFor(i, f), opacity)
		}
	}
	TintInto(dst, dst, tint)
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

func coverWith(dst *image.RGBA, footprint *image.Alpha, opacity, paint uint32) {
	w, h := footprint.Rect.Dx(), footprint.Rect.Dy()
	for y := range h {
		src := footprint.Pix[y*footprint.Stride:][:w]
		row := dst.Pix[y*dst.Stride:][:4*w]
		for x, m := range src {
			if m == 0 {
				continue
			}
			c := uint32(m) * opacity / 255
			row[4*x+3] = uint8(min((uint32(row[4*x+3])*(255-c)+c*paint+127)/255, 255))
		}
	}
}

func keepWeight(gdoc *gpaDoc, doc *svgDoc, weight StrokeWeight) error {
	index := make([]int, len(gdoc.paths))
	kept := 0
	for i, p := range gdoc.paths {
		index[i] = -1
		if p.weight.drawnAt(weight) {
			index[i] = kept
			kept++
		}
	}
	if kept == len(gdoc.paths) {
		return nil
	}
	paths := make([]gpaPath, 0, kept)
	svg := make([]oksvg.SvgPath, 0, kept)
	clips := make([][]*oksvg.SvgIcon, 0, kept)
	for i, p := range gdoc.paths {
		if index[i] < 0 {
			continue
		}
		if a := p.attach; a != nil {
			if index[a.target] < 0 {
				return fmt.Errorf("render: stateful svg: shape #%d rides shape #%d, which is not drawn at weight %s", i, a.target, weight)
			}
			moved := *a
			moved.target = index[a.target]
			p.attach = &moved
		}
		paths = append(paths, p)
		svg = append(svg, doc.icon.SVGPaths[i])
		clips = append(clips, doc.clips[i])
	}
	gdoc.paths, doc.icon.SVGPaths, doc.clips = paths, svg, clips
	return nil
}
