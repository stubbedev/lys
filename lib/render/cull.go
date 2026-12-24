package render

import "math"

var everywhere = Rect{X: -1 << 30, Y: -1 << 30, W: 1 << 31, H: 1 << 31}

func (l *Layer) wanted() Rect {
	if l == nil || !l.needing {
		return everywhere
	}
	return l.need
}

func (l *Layer) want(r Rect) {
	if l != nil && l.needing {
		l.need = l.need.Union(r)
	}
}

// reach is how far a pixel the filters write depends on pixels away from
// it, and the grid a blur's downsampling tiles a region on.
func (f *Filters) reach(scale DeviceScale) (px, align int) {
	f64 := scale.float64()
	align = 1
	for i := range f.N {
		op := &f.Ops[i]
		//exhaustive:enforce
		switch op.Kind {
		case FilterBrightness, FilterContrast, FilterGrayscale, FilterHueRotate, FilterInvert, FilterOpacity, FilterSaturate, FilterSepia:
		case FilterBlur:
			if pl, ok := BlurPlanOf(op.Amount * f64); ok {
				px += pl.D * (pl.Boxes[0] + pl.Boxes[1] + pl.Boxes[2] + 3)
				if align%pl.D != 0 {
					align *= pl.D
				}
			}
		case FilterDropShadow:
			pl := ShadowPlanOf(op.Shadow, f64)
			px += max(abs(pl.DX), abs(pl.DY)) + pl.Boxes[0] + pl.Boxes[1] + pl.Boxes[2] + 1
		case FilterRefract:
			px += int(math.Ceil(op.Amount*f64)) + 1
		}
	}
	return px, align
}

func snapOut(lo, hi, base, end, align int) (int, int) {
	lo = base + (lo-base)/align*align
	hi = min(end, base+(hi-base+align-1)/align*align)
	return lo, hi
}

func filterRegion(need, region Rect, reach, align int) Rect {
	in := need.Intersect(region)
	if in.Empty() {
		return Rect{}
	}
	g := Insets{reach, reach, reach, reach}.Grow(in).Intersect(region)
	x0, x1 := snapOut(g.X, g.X+g.W, region.X, region.X+region.W, align)
	y0, y1 := snapOut(g.Y, g.Y+g.H, region.Y, region.Y+region.H, align)
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// cull drops the calls nothing shows of, once, before l first plays: those
// drawing where a later one fills the same canvas (opaques), unless a call
// between them reads the canvas there, and those drawing outside what is
// read of a scratch layer, whose other calls it trims to what is.
//
// Every call that takes pixels from a canvas, other than by blending over
// the ones it draws onto, reads it (opaques.expose), one that rewrites a
// canvas from what it held included.
func (l *List) cull() {
	if l.culled {
		return
	}
	l.culled = true
	var later opaques
	for i := len(l.ops) - 1; i >= 0; i-- {
		o := &l.ops[i]
		on, a := l.states[o.state].layer, l.argsOf(o)
		//exhaustive:enforce
		switch o.kind {
		case opClear, opFill, opRetained, opRoundedRect, opLine, opShadow, opImage, opImageCover, opImageDevice,
			opImageRect, opImageMapped, opIcon, opArc, opBoxShadow, opGrain, opBorder, opRRect, opGradient,
			opGradientTiles, opImageTiles, opPath, opGlyph:
			if l.cullDraw(o, on, &later); !o.skip {
				later.add(on, l.opaque(o))
			}
		case opRelease:
			a.layer.needing, a.layer.need = true, Rect{}
		case opLayer:
		case opScratch:
			a.r = a.layer.wanted().Intersect(a.layer.cv.Rect())
			a.layer.needing = false
		case opSnapshot:
			a.r = a.r.Intersect(a.layer.wanted())
			o.skip = a.r.Empty()
			later.read(on, a.r)
		case opComposite, opProjective:
			if o.cullTo(on, &later); !o.skip {
				later.read(a.layer, a.r.Intersect(a.layer.cv.Rect()))
			}
		case opLayerAt:
			if o.cullTo(on, &later); !o.skip {
				later.read(a.layer, o.bounds.Shifted(-a.i[0], -a.i[1]))
			}
		case opDrawLayer:
			if o.cullTo(on, &later); !o.skip {
				later.read(a.layer, o.bounds)
				if a.mode != BlendNormal {
					later.read(on, o.bounds)
				}
			}
		case opCrossFadeOver:
			if o.cullTo(on, &later); !o.skip {
				later.read(a.layer, o.bounds)
				later.read(a.other, o.bounds)
			}
		case opCrossFade, opMaskLayer:
			a.r = a.r.Intersect(a.layer.wanted())
			o.skip = a.r.Empty()
			later.read(a.layer, a.r)
			later.read(a.other, a.r)
		case opPathMask:
			a.r = a.r.Intersect(a.layer.wanted())
			o.skip = a.r.Empty()
			later.read(a.layer, a.r)
		case opFilters:
			region := a.r.Intersect(a.layer.cv.Rect())
			reach, align := a.filt.reach(a.layer.cv.scale)
			a.r = filterRegion(a.layer.wanted(), region, reach, align)
			o.skip = a.r.Empty()
			later.read(a.layer, a.r)
		}
	}
}

// cullTo trims what the call o draws on on's canvas to what is read of it
// and skips it when nothing is left, or when later fills over all that is.
func (o *op) cullTo(on *Layer, later *opaques) {
	o.bounds = o.bounds.Intersect(on.wanted())
	o.skip = o.bounds.Empty() || later.hide(on, o.bounds)
}

// cullDraw is cullTo for a drawing call, which its clip trims as well: the
// clip narrows in a state of its own.
func (l *List) cullDraw(o *op, on *Layer, later *opaques) {
	o.cullTo(on, later)
	if o.skip || on == nil || !on.needing {
		return
	}
	st := l.states[o.state]
	if clip := st.clip.Intersect(on.need); clip != st.clip {
		st.clip = clip
		l.states = append(l.states, st)
		o.state = index(len(l.states) - 1)
	}
}
