package vc1

// plane is one component of a frame, or of one field of it: rows of
// samples stride apart, w by h of them.
type plane struct {
	pix          []uint8
	stride, w, h int
}

// remap is a reference's samples as intensity compensation and range
// reduction change them, luma and chroma.
type remap struct {
	on       bool
	luma, uv [256]uint8
}

// source is where a block's prediction is taken from: the sample of a
// component of a reference it starts at, and the step from each of its
// rows to the next, 2 for those of one field.
type source struct {
	ref             *frame
	component, x, y int
	step            int
}

const (
	// tapsBefore and tapsAfter are the samples a bicubic filter reads
	// around a block, tapsAfter also covering a bilinear one's.
	tapsBefore = 1
	tapsAfter  = 2
	fetchSize  = mbSize + tapsBefore + tapsAfter
	// quarters is the positions between two samples, and quarterMask the
	// bits of a vector that tell them.
	quarters    = 4
	quarterMask = quarters - 1
	predStride  = mbSize
)

// predictor makes the predictions of one worker, in buffers of its own.
type predictor struct {
	fetched [fetchSize * fetchSize]uint8
	// rows are the vertically filtered samples of a block filtered both
	// ways.
	rows [mbSize * fetchSize]int16
	// second is the backward prediction of a macroblock with both.
	second [mbSize * mbSize]uint8
}

// fetch returns w x h samples from s and their stride: the plane's own
// where it holds them all unchanged, and a copy with the edges repeated
// and the samples remapped otherwise.
func (m *predictor) fetch(s source, w, h int) ([]uint8, int) {
	p := &s.ref.planes[s.component]
	across := s.x >= 0 && s.x+w <= p.w
	remapped := s.ref.remap[0].on || s.ref.remap[1].on
	if across && s.y >= 0 && s.y+(h-1)*s.step < p.h && !remapped {
		return p.pix[s.y*p.stride+s.x:], p.stride * s.step
	}
	interlaced := s.ref.coding != codedProgressive
	for i := range h {
		y := s.y + i*s.step
		row := p.pix[repeatedRow(y, p.h, interlaced)*p.stride:][:p.w]
		dst := m.fetched[i*fetchSize:][:w]
		if across {
			copy(dst, row[s.x:])
		} else {
			for j := range dst {
				dst[j] = row[min(max(s.x+j, 0), p.w-1)]
			}
		}
		if remap := &s.ref.remap[y&1]; remap.on {
			lut := &remap.luma
			if s.component != 0 {
				lut = &remap.uv
			}
			for j, v := range dst {
				dst[j] = lut[v]
			}
		}
	}
	return m.fetched[:], fetchSize
}

// repeatedRow is the row of a plane of h that stands for row y: the edge
// ones for those outside, and of an interlaced frame the ones of the same
// field (10.7.2).
func repeatedRow(y, h int, interlaced bool) int {
	switch {
	case y >= 0 && y < h:
		return y
	case !interlaced:
		return min(max(y, 0), h-1)
	case y < 0:
		return y & 1
	}
	return h - 1 - (h-1-y)&1
}

// block is a block to predict: where it goes and its size.
type block struct {
	dst    []uint8
	stride int
	size   int
}

// bilinear predicts b from s and fx, fy quarters of a sample on
// (8.3.6.5.1).
func (m *predictor) bilinear(b block, s source, fx, fy, rnd int) {
	src, stride := m.fetch(s, b.size+1, b.size+1)
	if fx|fy == 0 {
		copyBlock(b, src, stride)
		return
	}
	w00, w01 := uint32((quarters-fx)*(quarters-fy)), uint32(fx*(quarters-fy)) //nolint:gosec // at most 16
	w10, w11 := uint32((quarters-fx)*fy), uint32(fx*fy)                       //nolint:gosec // at most 16
	round := uint32(8 - rnd)                                                  //nolint:gosec // 7 or 8
	for i := range b.size {
		dst := b.dst[i*b.stride:][:b.size]
		above := src[i*stride:][:len(dst)+1]
		below := src[(i+1)*stride:][:len(dst)+1]
		a, c := uint32(above[0]), uint32(below[0])
		for j := range dst {
			a1, c1 := uint32(above[j+1]), uint32(below[j+1])
			dst[j] = uint8((w00*a + w01*a1 + w10*c + w11*c1 + round) >> 4) //nolint:gosec // a weighted mean
			a, c = a1, c1
		}
	}
}

func copyBlock(b block, src []uint8, stride int) {
	for i := range b.size {
		copy(b.dst[i*b.stride:][:b.size], src[i*stride:])
	}
}

// taps is a bicubic filter for one place between two samples, its sum a
// power of two.
type taps struct {
	c0, c1, c2, c3 int32
	shift          uint
}

var bicubicTaps = [quarters]taps{
	1: {-4, 53, 18, -3, 6},
	2: {-1, 9, 9, -1, 4},
	3: {-3, 18, 53, -4, 6},
}

// horizontalShift is how far the second pass of a filter both ways scales
// down.
const horizontalShift = 7

// bicubic predicts b from s and fx, fy quarters of a luma sample on
// (8.3.6.5.2).
func (m *predictor) bicubic(b block, s source, fx, fy, rnd int) {
	s.x -= tapsBefore
	s.y -= tapsBefore * s.step
	src, stride := m.fetch(s, b.size+tapsBefore+tapsAfter, b.size+tapsBefore+tapsAfter)
	switch {
	case fx|fy == 0:
		copyBlock(b, src[stride+tapsBefore:], stride)
	case fy == 0:
		filterRows(b, src[stride:], stride, &bicubicTaps[fx], rnd)
	case fx == 0:
		filterColumns(b, src[tapsBefore:], stride, &bicubicTaps[fy], rnd)
	default:
		m.filterBoth(b, src, stride, &bicubicTaps[fx], &bicubicTaps[fy], rnd)
	}
}

func clip(v int32) uint8 {
	if uint32(v) > 255 { //nolint:gosec // a negative one is past 255 too
		return uint8(^v >> 31) //nolint:gosec // all ones or none
	}
	return uint8(v) //nolint:gosec // just checked
}

func filterRows(b block, src []uint8, stride int, t *taps, rnd int) {
	c0, c1, c2, c3 := t.c0, t.c1, t.c2, t.c3
	shift := t.shift & 31
	round := int32(1)<<(shift-1) - int32(rnd) //nolint:gosec // 0 or 1
	for i := range b.size {
		dst := b.dst[i*b.stride:][:b.size]
		s := src[i*stride:][:len(dst)+tapsBefore+tapsAfter]
		for j := range dst {
			v := c0*int32(s[j]) + c1*int32(s[j+1]) + c2*int32(s[j+2]) + c3*int32(s[j+3])
			dst[j] = clip((v + round) >> shift)
		}
	}
}

func filterColumns(b block, src []uint8, stride int, t *taps, rnd int) {
	c0, c1, c2, c3 := t.c0, t.c1, t.c2, t.c3
	shift := t.shift & 31
	round := int32(1)<<(shift-1) - 1 + int32(rnd) //nolint:gosec // 0 or 1
	for i := range b.size {
		dst := b.dst[i*b.stride:][:b.size]
		s0, s1 := src[i*stride:][:len(dst)], src[(i+1)*stride:][:len(dst)]
		s2, s3 := src[(i+2)*stride:][:len(dst)], src[(i+3)*stride:][:len(dst)]
		for j := range dst {
			v := c0*int32(s0[j]) + c1*int32(s1[j]) + c2*int32(s2[j]) + c3*int32(s3[j])
			dst[j] = clip((v + round) >> shift)
		}
	}
}

// filterBoth filters columns and then rows, the first pass keeping the
// bits the second scales away.
func (m *predictor) filterBoth(b block, src []uint8, stride int, tx, ty *taps, rnd int) {
	c0, c1, c2, c3 := ty.c0, ty.c1, ty.c2, ty.c3
	shift := (tx.shift + ty.shift - horizontalShift) & 31
	round := int32(1)<<(shift-1) - 1 + int32(rnd) //nolint:gosec // 0 or 1
	wide := b.size + tapsBefore + tapsAfter
	for i := range b.size {
		row := m.rows[i*wide:][:wide]
		s0, s1 := src[i*stride:][:len(row)], src[(i+1)*stride:][:len(row)]
		s2, s3 := src[(i+2)*stride:][:len(row)], src[(i+3)*stride:][:len(row)]
		for j := range row {
			v := c0*int32(s0[j]) + c1*int32(s1[j]) + c2*int32(s2[j]) + c3*int32(s3[j])
			row[j] = int16((v + round) >> shift) //nolint:gosec // 14 bits at most
		}
	}
	c0, c1, c2, c3 = tx.c0, tx.c1, tx.c2, tx.c3
	round = 1<<(horizontalShift-1) - int32(rnd) //nolint:gosec // 0 or 1
	for i := range b.size {
		dst := b.dst[i*b.stride:][:b.size]
		s := m.rows[i*wide:][:len(dst)+tapsBefore+tapsAfter]
		for j := range dst {
			v := c0*int32(s[j]) + c1*int32(s[j+1]) + c2*int32(s[j+2]) + c3*int32(s[j+3])
			dst[j] = clip((v + round) >> horizontalShift)
		}
	}
}

// average leaves in b the mean of it and second, rounded up.
func average(b block, second []uint8) {
	for i := range b.size {
		dst := b.dst[i*b.stride:][:b.size]
		s := second[i*predStride:][:len(dst)]
		for j, v := range s {
			dst[j] = uint8((uint32(dst[j]) + uint32(v) + 1) >> 1) //nolint:gosec // a mean
		}
	}
}

// chromaVector is the vector of the chroma blocks under a luma one
// (8.3.5.4.3 to 8.3.5.4.5), fast rounding it to half samples.
func chromaVector(v vector, fast bool) vector {
	return vector{chromaComponent(v.x, fast), chromaComponent(v.y, fast)}
}

func chromaComponent(v int16, fast bool) int16 {
	if v&quarterMask == quarterMask {
		v++
	}
	v >>= 1
	switch {
	case !fast || v&1 == 0:
		return v
	case v > 0:
		return v - 1
	}
	return v + 1
}
