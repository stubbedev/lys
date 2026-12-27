package vc1

import "github.com/stubbedev/lys/lib/media/yuv"

// frame is a decoded picture and what later ones need of it.
type frame struct {
	planes [3]plane
	// coding is how it was coded, and mbs the macroblocks of the frame or
	// of its top and bottom fields.
	coding frameCoding
	mbs    [2][]macroblock
	// halves is whether the vectors of each field are in half samples,
	// and refDist REFDIST of a frame of fields.
	halves  [2]bool
	refDist int
	// remap is what changes the samples of its top and bottom rows where
	// it is referred to, and rangeRed whether they are then of reduced
	// range.
	remap    [2]remap
	rangeRed bool
	// respic is the resolution index it was coded at.
	respic int
	// lent is whether the last Decode returned it, so its samples are the
	// caller's until the next.
	lent bool

	out yuv.Picture
	// scaled are its planes brought to full range, and doubled to full
	// size, where it was coded with less.
	scaled, doubled [3][]uint8
}

// layout sizes a frame for a picture of s with the header h, allocating
// only as it grows.
func (f *frame) layout(s *sequence, h *header) {
	mbw, mbh := h.macroblocks(s)
	f.coding, f.refDist, f.halves = h.coding, h.refDist, [2]bool{}
	f.mbs[0] = grow(f.mbs[0], mbw*mbh)
	if h.coding == codedFieldInterlaced {
		f.mbs[1] = grow(f.mbs[1], mbw*mbh)
		mbh *= 2
	}
	for i := range f.planes {
		size := mbSize
		if i > 0 {
			size = chromaSize
		}
		p := &f.planes[i]
		p.w, p.h, p.stride = mbw*size, mbh*size, mbw*size
		p.pix = grow(p.pix, p.stride*p.h)
		if s.profile == profileAdvanced {
			p.w, p.h = s.width*size/mbSize, s.height*size/mbSize
		}
	}
	for i := range f.remap {
		f.remap[i].on = false
	}
	f.rangeRed, f.respic = false, h.respic
}

// copyFrom makes f, laid out as g is, the picture g is, with no motion.
func (f *frame) copyFrom(g *frame) {
	for i := range f.planes {
		copy(f.planes[i].pix, g.planes[i].pix)
	}
	for i := range f.mbs {
		clear(f.mbs[i])
	}
	f.remap, f.rangeRed = g.remap, g.rangeRed
}

// remapAll adds luma and uv to what changes all of the frame's rows.
func (f *frame) remapAll(luma, uv func(v int) int) {
	for i := range f.remap {
		f.remap[i].then(luma, uv)
	}
}

// then makes the remapping also apply luma and uv, after what it does
// already.
func (m *remap) then(luma, uv func(v int) int) {
	if !m.on {
		m.on = true
		for i := range m.luma {
			m.luma[i], m.uv[i] = uint8(i), uint8(i)
		}
	}
	for i := range m.luma {
		m.luma[i] = clip(int32(luma(int(m.luma[i])))) //nolint:gosec // of a sample
		m.uv[i] = clip(int32(uv(int(m.uv[i]))))       //nolint:gosec // of a sample
	}
}

func reduced(v int) int  { return (v-sampleBias)>>1 + sampleBias }
func expanded(v int) int { return (v-sampleBias)*2 + sampleBias }

// matchRange scales a reference to the range of the picture that refers
// to it (8.3.4.11).
func (f *frame) matchRange(rangeRed bool) {
	switch {
	case rangeRed && !f.rangeRed:
		f.remapAll(reduced, reduced)
	case !rangeRed && f.rangeRed:
		f.remapAll(expanded, expanded)
	}
	f.rangeRed = rangeRed
}

// compensate adds an intensity compensation (figure 67).
func (m *remap) compensate(c intensity) {
	const (
		unit     = 64
		negative = 31
	)
	scale, shift := c.scale+32, c.shift*unit
	if c.scale == 0 {
		scale, shift = -unit, 255*unit-2*c.shift*unit
		if c.shift > negative {
			shift += 128 * unit
		}
	} else if c.shift > negative {
		shift -= unit * unit
	}
	m.then(
		func(v int) int { return (scale*v + shift + unit/2) >> 6 },
		func(v int) int { return (scale*(v-sampleBias) + sampleBias*unit + unit/2) >> 6 },
	)
}

// finish readies out: the displayed part of the planes, brought to full
// range and size where the picture was coded with less.
func (f *frame) finish(s *sequence) {
	f.out.Width, f.out.Height = s.width, s.height
	f.out.ChromaX, f.out.ChromaY = 1, 1
	factors := [3]int{s.rangeMapY, s.rangeMapUV, s.rangeMapUV}
	var full [3]plane
	for i, p := range f.planes {
		switch {
		case f.rangeRed:
			p.pix = f.rescaled(i, expanded)
		case factors[i] != 0:
			p.pix = f.rescaled(i, func(v int) int { return ((v-sampleBias)*factors[i]+4)>>3 + sampleBias })
		}
		if f.respic != 0 {
			p = f.double(i, &p)
		}
		full[i] = p
	}
	f.out.Y, f.out.Cb, f.out.Cr = full[0].pix, full[1].pix, full[2].pix
	f.out.StrideY, f.out.StrideC = full[0].stride, full[1].stride
}

// rescaled is a plane with its samples through a curve.
func (f *frame) rescaled(component int, curve func(v int) int) []uint8 {
	var lut [256]uint8
	for i := range lut {
		lut[i] = clip(int32(curve(i))) //nolint:gosec // of a sample
	}
	src := f.planes[component].pix
	dst := grow(f.scaled[component], len(src))
	for i, v := range src {
		dst[i] = lut[v]
	}
	f.scaled[component] = dst
	return dst
}

// double is a plane of a picture coded at half its size one way or both,
// brought to full size: each sample becomes two, a quarter of the way to
// its neighbours, where the downsampling of Annex B has them.
func (f *frame) double(component int, src *plane) plane {
	upX, upY := f.respic&halfWidth, f.respic&halfHeight/halfHeight
	dst := plane{stride: src.stride << upX, w: src.w << upX, h: src.h << upY}
	f.doubled[component] = grow(f.doubled[component], dst.stride*dst.h)
	dst.pix = f.doubled[component]
	at := func(x, y int) int {
		return int(src.pix[min(max(y, 0), src.h-1)*src.stride+min(max(x, 0), src.w-1)])
	}
	for y := range dst.h {
		row, sy, ny := dst.pix[y*dst.stride:][:dst.w], y>>upY, y
		if upY != 0 {
			ny = sy + y&1*2 - 1
		}
		for x := range row {
			sx, nx := x>>upX, x
			if upX != 0 {
				nx = sx + x&1*2 - 1
			}
			near, far := 3*at(sx, sy)+at(nx, sy), 3*at(sx, ny)+at(nx, ny)
			row[x] = uint8((3*near + far + 8) >> 4) //nolint:gosec // a weighted mean
		}
	}
	return dst
}
