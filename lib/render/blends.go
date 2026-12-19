package render

import "fmt"

// Blends replays Lists on the CPU, as Raster paints them, and counts at
// each device pixel the source-over blends that made it: each call that
// laid a partly transparent colour over a painted pixel, and through a
// layer drawn there, every blend that made the layer's pixels. A GPU
// blends source-over in its fixed-function blender, whose rounding may
// differ from the CPU's by one level, so a GPU frame of the Lists may
// land one level per counted blend from the CPU's at each pixel; where
// nothing blends (opaque draws, copies, draws over nothing) the count is
// 0. One Blends follows the frames of one target, layers kept from one
// List to the next included.
type Blends struct {
	cv, alone *Canvas
	before    []byte
	frame     []uint8
	layers    map[*Layer]*blendLayer
}

// blendLayer is what Blends keeps for a recorded layer: the raster layer
// its replay paints, the layer's counts and, while a List plays
// (adopted), the backing another player keeps for it.
type blendLayer struct {
	raster  *Layer
	counts  []uint8
	kept    Backing
	adopted bool
}

// NewBlends is a Blends over a transparent w x h frame at scale.
func NewBlends(w, h int, scale DeviceScale) *Blends {
	return &Blends{
		cv:     NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, scale),
		alone:  NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, scale),
		before: make([]byte, Stride(w)*h),
		frame:  make([]uint8, w*h),
		layers: map[*Layer]*blendLayer{},
	}
}

// At is the number of blends counted at the device pixel (x, y).
func (b *Blends) At(x, y int) int { return int(b.frame[y*b.cv.w+x]) }

// Close frees the raster layers b's replays painted.
func (b *Blends) Close() {
	for _, e := range b.layers {
		switch {
		case e.raster == nil:
		case e.raster.scratch:
			e.raster.Release()
		default:
			e.raster.Free()
		}
	}
	clear(b.layers)
}

// Play replays l onto b's frame, counting its blends. The recorded
// layers l names keep, after it, the backings another player gave them.
func (b *Blends) Play(l *List) {
	if l.ended {
		panic("render: Blends.Play of an ended List")
	}
	l.cull()
	b.adopt(l)
	defer b.restore()
	p := rasterPlayer{dst: b.cv}
	for i := range l.ops {
		o := &l.ops[i]
		if o.skip {
			continue
		}
		b.count(l, p, o)
		if a := l.argsOf(o); a != nil {
			b.track(a.layer)
			b.track(a.other)
		}
	}
}

// adopt hands each recorded layer l names its raster layer, keeping the
// backing it had.
func (b *Blends) adopt(l *List) {
	for i := range l.ops {
		a := l.argsOf(&l.ops[i])
		if a == nil {
			continue
		}
		for _, ly := range [2]*Layer{a.layer, a.other} {
			if ly == nil {
				continue
			}
			e := b.layer(ly)
			if e.adopted {
				continue
			}
			e.kept, e.adopted, ly.backing = ly.backing, true, nil
			if e.raster != nil {
				ly.backing = rasterBacking{e.raster}
			}
		}
	}
}

// restore gives every adopted layer back the backing it had.
func (b *Blends) restore() {
	for ly, e := range b.layers {
		if e.adopted {
			ly.backing, e.kept, e.adopted = e.kept, nil, false
		}
	}
}

// track keeps the raster layer the replay left ly backed by.
func (b *Blends) track(ly *Layer) {
	if ly == nil {
		return
	}
	r, _ := ly.backing.(rasterBacking)
	b.layer(ly).raster = r.Layer
}

// layer is what b keeps for ly, made on first sight.
func (b *Blends) layer(ly *Layer) *blendLayer {
	e, ok := b.layers[ly]
	if !ok {
		e = &blendLayer{counts: make([]uint8, len(b.frame))}
		b.layers[ly] = e
	}
	return e
}

// target is the canvas a call under s paints and its counts.
func (b *Blends) target(s State) (*Canvas, []uint8) {
	if s.Layer == nil {
		return b.cv, b.frame
	}
	return rasterOf(s.Layer).cv, b.layers[s.Layer].counts
}

// count plays o onto b's replay through p and updates the counts of
// what it paints, by how o meets the pixels under it.
func (b *Blends) count(l *List, p rasterPlayer, o *op) {
	s, a := l.stateAt(o), l.argsOf(o)
	//exhaustive:enforce
	switch o.kind {
	case opClear:
		if s.Round.Active() {
			b.over(l, p, o, s, 0)
			return
		}
		l.play(p, o)
		_, counts := b.target(s)
		b.each(s.Bounds, func(i int) { counts[i] = 0 })
	case opFill, opRetained, opRoundedRect, opLine, opShadow, opImage, opImageCover, opImageDevice,
		opImageRect, opImageMapped, opIcon, opArc, opBoxShadow, opGrain, opBorder, opRRect, opGradient,
		opGradientTiles, opImageTiles, opPath, opGlyph:
		b.over(l, p, o, s, 0)
	case opLayerAt, opComposite, opProjective:
		b.over(l, p, o, s, b.most(a.layer))
	case opCrossFadeOver:
		b.over(l, p, o, s, max(b.most(a.layer), b.most(a.other)))
	case opDrawLayer:
		if a.mode == BlendNormal {
			b.over(l, p, o, s, b.most(a.layer))
			return
		}
		b.blendMode(l, p, o, s, a)
	case opLayer, opScratch, opRelease:
		l.play(p, o)
		clear(b.layer(a.layer).counts)
	case opSnapshot:
		l.play(p, o)
		_, from := b.target(s)
		to := b.layer(a.layer).counts
		b.each(a.r, func(i int) { to[i] = from[i] })
	case opCrossFade:
		l.play(p, o)
		c, other := b.layer(a.layer).counts, b.layer(a.other).counts
		b.each(a.r, func(i int) { c[i] = max(c[i], other[i]) })
	case opMaskLayer:
		l.play(p, o)
		c, mask := b.layer(a.layer).counts, b.layer(a.other).counts
		b.each(a.r, func(i int) { c[i] = saturate(int(c[i]) + int(mask[i])) })
	case opPathMask:
		l.play(p, o)
	case opFilters:
		l.play(p, o)
		c := b.layer(a.layer).counts
		var most uint8
		b.each(a.r, func(i int) { most = max(most, c[i]) })
		b.each(a.r, func(i int) { c[i] = most })
	default:
		panic(fmt.Sprintf("render: op kind %d", o.kind))
	}
}

// over plays o, a source-over call under s whose source holds inner
// blends at most, and counts its blends at each pixel (OverBlends).
func (b *Blends) over(l *List, p rasterPlayer, o *op, s State, inner int) {
	cv, counts := b.target(s)
	r := s.Bounds.Intersect(cv.Rect())
	w := Stride(r.W)
	for y := range r.H {
		clear(b.alone.data[b.alone.at(r.X, r.Y+y):][:w])
	}
	b.snapshot(cv, r)
	alone := s
	alone.Layer = nil
	l.playUnder(rasterPlayer{dst: b.alone}, o, alone)
	l.play(p, o)
	for y := range r.H {
		for x := range r.W {
			src := ColorFromBytes(b.alone.data[b.alone.at(r.X+x, r.Y+y):])
			i := (r.Y+y)*b.cv.w + r.X + x
			counts[i] = saturate(OverBlends(src, ColorFromBytes(b.before[y*w+x*4:]), int(counts[i]), inner))
		}
	}
}

// OverBlends is the blends a pixel holds after a source-over draw lays
// src over it, src being what the draw paints there over nothing and
// holding inner blends, when the pixel showed dst on the CPU and held
// under blends: as many as before where the draw paints nothing, the
// source's where it covers the pixel whole, and else both and one more
// for this blend, unless nothing lay under it.
func OverBlends(src, dst Color, under, inner int) int {
	switch {
	case src == 0:
		return under
	case src.A() == 255:
		return inner
	case under > 0 || dst != 0:
		return under + inner + 1
	}
	return inner
}

// blendMode plays o, a DrawLayer under another blend mode than
// source-over, which a GPU computes in its shader as the CPU does, so
// only the levels the backdrop and the layer hold already reach the
// result, as far as the mode's function stretches them: each pixel
// holds the most any channel of the mode's result moves when every
// channel of the layer's pixel moves by the layer's count there and
// every channel of the backdrop by its own.
func (b *Blends) blendMode(l *List, p rasterPlayer, o *op, s State, a *opArgs) {
	cv, counts := b.target(s)
	src := rasterOf(a.layer).cv
	r := s.Bounds.Intersect(cv.Rect()).Intersect(src.Rect())
	b.snapshot(cv, r)
	l.play(p, o)
	inner := b.layer(a.layer).counts
	w := Stride(r.W)
	for y := range r.H {
		for x := range r.W {
			col := src.get(r.X+x, r.Y+y)
			i := (r.Y+y)*b.cv.w + r.X + x
			if col == 0 || inner[i] == 0 && counts[i] == 0 {
				continue
			}
			if cv.alphaScale != 255 {
				col = col.Scale(cv.alphaScale)
			}
			under := ColorFromBytes(b.before[y*w+x*4:])
			counts[i] = saturate(stretch(a.mode, col, under, int(inner[i]), int(counts[i])))
		}
	}
}

// stretch is the most a channel of blendPixel(m, src, dst) moves when
// each channel of src moves by up to ds and each of dst by up to dd,
// over every corner of those moves.
func stretch(m BlendMode, src, dst Color, ds, dd int) int {
	want := blendPixel(m, src, dst)
	most := 0
	for sc := range 16 {
		s := nudge(src, sc, ds)
		for dc := range 16 {
			got := blendPixel(m, s, nudge(dst, dc, dd))
			most = max(most, absDiff(got.R(), want.R()), absDiff(got.G(), want.G()), absDiff(got.B(), want.B()), absDiff(got.A(), want.A()))
		}
	}
	return most
}

// nudge is c with each channel moved by d, down where corner's bit for
// it is clear and up where it is set, held to a premultiplied colour.
func nudge(c Color, corner, d int) Color {
	ch := [4]int{int(c.R()), int(c.G()), int(c.B()), int(c.A())}
	for k := range ch {
		if corner>>k&1 == 0 {
			ch[k] -= d
		} else {
			ch[k] += d
		}
	}
	a := min(max(ch[3], 0), 255)
	for k := range 3 {
		ch[k] = min(max(ch[k], 0), a)
	}
	return ColorFromBytes([]byte{byte(ch[2]), byte(ch[1]), byte(ch[0]), byte(a)}) //nolint:gosec // every channel is held to [0, 255] above
}

func absDiff(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }

// most is the most blends any pixel of ly holds.
func (b *Blends) most(ly *Layer) int {
	var n uint8
	for _, c := range b.layer(ly).counts {
		n = max(n, c)
	}
	return int(n)
}

// snapshot copies the pixels of r on cv into b.before, row after row.
func (b *Blends) snapshot(cv *Canvas, r Rect) {
	w := Stride(r.W)
	for y := range r.H {
		copy(b.before[y*w:(y+1)*w], cv.data[cv.at(r.X, r.Y+y):])
	}
}

// each calls f with the index in the counts of every pixel of r within
// the frame.
func (b *Blends) each(r Rect, f func(i int)) {
	r = r.Intersect(b.cv.Rect())
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			f(y*b.cv.w + x)
		}
	}
}

// saturate is n held to a count's range.
func saturate(n int) uint8 { return uint8(min(n, 255)) } //nolint:gosec // n is a count, never negative
