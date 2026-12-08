package confined

import (
	"encoding/binary"
	"fmt"
	"image"
	"math/bits"

	"github.com/stubbedev/lys/lib/intconv"
)

// astcFormat is ASTC of a block footprint.
//
// ASTC (the Khronos Data Format Specification's ASTC chapter): blocks of
// 128 bits for a footprint of up to 12 x 12 texels, decoded in the HDR
// profile, which holds the LDR one: a block whose endpoints are HDR
// makes the picture light, tone mapped; else its texels are bytes, as
// the decode_unorm8 mode gives them. A block the profile does not allow
// is magenta.
type astcFormat struct{ bw, bh int }

func (f astcFormat) levelBytes(w, h int) int {
	return (w + f.bw - 1) / f.bw * ((h + f.bh - 1) / f.bh) * 16
}

func (f astcFormat) draw(data []byte, w, h int) (image.Image, error) {
	if n := f.levelBytes(w, h); len(data) < n {
		return nil, fmt.Errorf("%w: %d bytes of ASTC blocks, want %d", ErrDamaged, len(data), n)
	}
	p := floatPicture{w: w, h: h, rgb: make([]float32, 3*w*h), alpha: make([]float32, w*h)}
	hdr := false
	var texels [144][4]float32
	bx := (w + f.bw - 1) / f.bw
	for by := range (h + f.bh - 1) / f.bh {
		for x0 := range bx {
			at := (by*bx + x0) * 16
			hdr = decodeASTC(data[at:at+16], f.bw, f.bh, &texels) || hdr
			for t := range f.bw * f.bh {
				x, y := x0*f.bw+t%f.bw, by*f.bh+t/f.bw
				if x >= w || y >= h {
					continue
				}
				i := y*w + x
				copy(p.rgb[3*i:], texels[t][:3])
				p.alpha[i] = texels[t][3]
			}
		}
	}
	if hdr {
		return p.toneMapped(), nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = unitByte(p.rgb[3*i]), unitByte(p.rgb[3*i+1]), unitByte(p.rgb[3*i+2]), unitByte(p.alpha[i])
	}
	return img, nil
}

// The ASTC formats by footprint.
var astcFootprints = [...][2]int{{4, 4}, {5, 4}, {5, 5}, {6, 5}, {6, 6}, {8, 5}, {8, 6}, {8, 8}, {10, 5}, {10, 6}, {10, 8}, {10, 10}, {12, 10}, {12, 12}}

// astcError is the colour of a block the profile does not allow.
var astcError = [4]float32{1, 0, 1, 1}

// astcBlock is a block's bits: read forwards, or (for its weights)
// backwards from its end.
type astcBlock struct{ lo, hi uint64 }

// bits is n bits from offset on, 0 past the block.
func (b astcBlock) bits(offset, n int) int {
	if n == 0 || offset >= 128 {
		return 0
	}
	v := b.hi >> max(offset-64, 0)
	if offset < 64 {
		v = b.lo>>offset | b.hi<<(64-offset)
	}
	return intconv.Must[int](v & (1<<n - 1))
}

// within is the block with only bits [from, to) kept.
func (b astcBlock) within(from, to int) astcBlock {
	mask := func(n int) astcBlock {
		switch {
		case n <= 0:
			return astcBlock{}
		case n < 64:
			return astcBlock{lo: 1<<n - 1}
		case n < 128:
			return astcBlock{lo: ^uint64(0), hi: 1<<(n-64) - 1}
		}
		return astcBlock{lo: ^uint64(0), hi: ^uint64(0)}
	}
	hi, lo := mask(to), mask(from)
	return astcBlock{lo: b.lo & hi.lo &^ lo.lo, hi: b.hi & hi.hi &^ lo.hi}
}

// reversed is the block with its bits in the other order.
func (b astcBlock) reversed() astcBlock {
	return astcBlock{lo: bits.Reverse64(b.hi), hi: bits.Reverse64(b.lo)}
}

// astcMode is a block mode: its weight grid, its weights' levels,
// whether it has two planes of weights.
type astcMode struct {
	w, h, levels int
	dual         bool
}

// astcWeightLevels are the weights' levels by the mode's range and its
// precision bit.
var astcWeightLevels = [2][8]int{{0, 0, 2, 3, 4, 5, 6, 8}, {0, 0, 10, 12, 16, 20, 24, 32}}

// astcBlockMode reads the 11 bits of a block mode; a reserved one is
// not ok.
func astcBlockMode(m int) (astcMode, bool) {
	bit := func(i int) int { return m >> i & 1 }
	var mode astcMode
	var r int
	a, b := m>>5&3, m>>7&3
	if m&3 != 0 {
		r = bit(4) | (m&3)<<1
		switch m >> 2 & 3 {
		case 0:
			mode.w, mode.h = b+4, a+2
		case 1:
			mode.w, mode.h = b+8, a+2
		case 2:
			mode.w, mode.h = a+2, b+8
		default:
			if bit(8) == 0 {
				mode.w, mode.h = a+2, bit(7)+6
			} else {
				mode.w, mode.h = bit(7)+2, a+2
			}
		}
	} else {
		r = bit(4) | (m>>2&3)<<1
		if m>>2&3 == 0 {
			return astcMode{}, false
		}
		switch m >> 7 & 3 {
		case 0:
			mode.w, mode.h = 12, a+2
		case 1:
			mode.w, mode.h = a+2, 12
		case 2:
			mode.w, mode.h = a+6, m>>9&3+6
			m &^= 3 << 9
		default:
			switch a {
			case 0:
				mode.w, mode.h = 6, 10
			case 1:
				mode.w, mode.h = 10, 6
			default:
				return astcMode{}, false
			}
		}
	}
	mode.levels = astcWeightLevels[m>>9&1][r]
	mode.dual = m>>10&1 == 1
	return mode, true
}

// iseShape is how an integer sequence encodes values of levels: a
// trit or a quint (or neither) and bits below it.
type iseShape struct {
	trit, quint bool
	bits        int
}

// iseShapes are the integer sequence encodings by levels.
var iseShapes = map[int]iseShape{
	2: {bits: 1}, 3: {trit: true}, 4: {bits: 2}, 5: {quint: true}, 6: {trit: true, bits: 1}, 8: {bits: 3},
	10: {quint: true, bits: 1}, 12: {trit: true, bits: 2}, 16: {bits: 4}, 20: {quint: true, bits: 2},
	24: {trit: true, bits: 3}, 32: {bits: 5}, 40: {quint: true, bits: 3}, 48: {trit: true, bits: 4},
	64: {bits: 6}, 80: {quint: true, bits: 4}, 96: {trit: true, bits: 5}, 128: {bits: 7},
	160: {quint: true, bits: 5}, 192: {trit: true, bits: 6}, 256: {bits: 8},
}

// astcColourLevels are the levels colour endpoints may be quantised to,
// fewest first.
var astcColourLevels = [...]int{6, 8, 10, 12, 16, 20, 24, 32, 40, 48, 64, 80, 96, 128, 160, 192, 256}

// iseBits is how many bits n values of levels take.
func iseBits(n, levels int) int {
	s := iseShapes[levels]
	total := n * s.bits
	switch {
	case s.trit:
		total += (8*n + 4) / 5
	case s.quint:
		total += (7*n + 2) / 3
	}
	return total
}

// decodeISE reads n values of levels from offset of b: each the bits
// below it and, where the levels have them, its trit or quint, five
// trits packed in eight bits across five values, three quints in seven
// across three; the bits a last, partial group lacks are 0.
func decodeISE(b astcBlock, offset, n, levels int) []int {
	b = b.within(offset, offset+iseBits(n, levels))
	s := iseShapes[levels]
	out := make([]int, n)
	switch {
	case s.trit:
		for g := 0; g < n; g += 5 {
			var m [5]int
			t := 0
			at := offset
			for i, tb := range [5]int{2, 2, 1, 2, 1} {
				m[i] = b.bits(at, s.bits)
				at += s.bits
				t |= b.bits(at, tb) << [5]int{0, 2, 4, 5, 7}[i]
				at += tb
			}
			trits := decodeTrits(t)
			for i := range 5 {
				if g+i < n {
					out[g+i] = trits[i]<<s.bits | m[i]
				}
			}
			offset = at
		}
	case s.quint:
		for g := 0; g < n; g += 3 {
			var m [3]int
			q := 0
			at := offset
			for i, qb := range [3]int{3, 2, 2} {
				m[i] = b.bits(at, s.bits)
				at += s.bits
				q |= b.bits(at, qb) << [3]int{0, 3, 5}[i]
				at += qb
			}
			quints := decodeQuints(q)
			for i := range 3 {
				if g+i < n {
					out[g+i] = quints[i]<<s.bits | m[i]
				}
			}
			offset = at
		}
	default:
		for i := range out {
			out[i] = b.bits(offset, s.bits)
			offset += s.bits
		}
	}
	return out
}

// decodeTrits unpacks five trits from eight bits.
func decodeTrits(t int) [5]int {
	bit := func(v, i int) int { return v >> i & 1 }
	var c, t3, t4 int
	if t>>2&7 == 7 {
		c, t3, t4 = (t>>5&7)<<2|t&3, 2, 2
	} else {
		c = t & 0x1f
		if t>>5&3 == 3 {
			t3, t4 = bit(t, 7), 2
		} else {
			t3, t4 = t>>5&3, bit(t, 7)
		}
	}
	var t0, t1, t2 int
	switch {
	case c&3 == 3:
		t2, t1 = 2, bit(c, 4)
		t0 = bit(c, 3)<<1 | bit(c, 2)&^bit(c, 3)
	case c>>2&3 == 3:
		t2, t1, t0 = 2, 2, c&3
	default:
		t2, t1 = bit(c, 4), c>>2&3
		t0 = bit(c, 1)<<1 | bit(c, 0)&^bit(c, 1)
	}
	return [5]int{t0, t1, t2, t3, t4}
}

// decodeQuints unpacks three quints from seven bits.
func decodeQuints(q int) [3]int {
	bit := func(v, i int) int { return v >> i & 1 }
	if q>>1&3 == 3 && q>>5&3 == 0 {
		return [3]int{4, 4, bit(q, 0)<<2 | (bit(q, 4)&^bit(q, 0))<<1 | bit(q, 3)&^bit(q, 0)}
	}
	var c, q2 int
	if q>>1&3 == 3 {
		q2 = 4
		c = (q>>3&3)<<3 | (^(q>>5)&3)<<1 | bit(q, 0)
	} else {
		q2, c = q>>5&3, q&0x1f
	}
	if c&7 == 5 {
		return [3]int{c >> 3 & 3, 4, q2}
	}
	return [3]int{c & 7, c >> 3 & 3, q2}
}

// unquantize expands a value of levels to a range: by repeating its
// bits, or (for a trit or quint) the specification's formula with its
// constants, from a value of top bits (eight for colours, six for
// weights).
func unquantize(v, levels int, weights bool) int {
	s := iseShapes[levels]
	if !s.trit && !s.quint {
		top := 8
		if weights {
			top = 6
		}
		out := 0
		for have := 0; have < top; have += s.bits {
			out = out<<s.bits | v
		}
		out >>= (s.bits - top%s.bits) % s.bits
		return out
	}
	m, d := v&(1<<s.bits-1), v>>s.bits
	if weights && s.bits == 0 {
		if s.trit {
			return [3]int{0, 32, 63}[d]
		}
		return [5]int{0, 16, 32, 47, 63}[d]
	}
	bit := func(i int) int { return m >> i & 1 }
	a := 0
	if bit(0) == 1 {
		a = 0x1ff
		if weights {
			a = 0x7f
		}
	}
	var b, c int
	switch {
	case !weights && s.trit:
		c = [7]int{0, 204, 93, 44, 22, 11, 5}[s.bits]
		switch s.bits {
		case 2:
			b = bit(1)<<8 | bit(1)<<4 | bit(1)<<2 | bit(1)<<1
		case 3:
			b = bit(2)<<8 | bit(1)<<7 | bit(2)<<3 | bit(1)<<2 | bit(2)<<1 | bit(1)
		case 4:
			b = bit(3)<<8 | bit(2)<<7 | bit(1)<<6 | bit(3)<<2 | bit(2)<<1 | bit(1)
		case 5:
			b = bit(4)<<8 | bit(3)<<7 | bit(2)<<6 | bit(1)<<5 | bit(4)<<1 | bit(3)
		case 6:
			b = bit(5)<<8 | bit(4)<<7 | bit(3)<<6 | bit(2)<<5 | bit(1)<<4 | bit(5)
		}
	case !weights:
		c = [6]int{0, 113, 54, 26, 13, 6}[s.bits]
		switch s.bits {
		case 2:
			b = bit(1)<<8 | bit(1)<<3 | bit(1)<<2
		case 3:
			b = bit(2)<<8 | bit(1)<<7 | bit(2)<<2 | bit(1)<<1 | bit(2)
		case 4:
			b = bit(3)<<8 | bit(2)<<7 | bit(1)<<6 | bit(3)<<1 | bit(2)
		case 5:
			b = bit(4)<<8 | bit(3)<<7 | bit(2)<<6 | bit(1)<<5 | bit(4)
		}
	case s.trit:
		c = [4]int{0, 50, 23, 11}[s.bits]
		switch s.bits {
		case 2:
			b = bit(1)<<6 | bit(1)<<2 | bit(1)
		case 3:
			b = bit(2)<<6 | bit(1)<<5 | bit(2)<<1 | bit(1)
		}
	default:
		c = [3]int{0, 28, 13}[s.bits]
		if s.bits == 2 {
			b = bit(1)<<6 | bit(1)<<1
		}
	}
	t := (d*c + b) ^ a
	if weights {
		return a&0x20 | t>>2
	}
	return a&0x80 | t>>2
}

// unquantizeWeight is a weight of levels as 0..64.
func unquantizeWeight(v, levels int) int {
	w := unquantize(v, levels, true)
	if w > 32 {
		w++
	}
	return w
}

// decodeASTC decodes a block of a bw x bh footprint into its texels,
// row by row, RGBA (LDR channels as bytes over 255, HDR ones as light),
// and reports whether any channel is HDR.
func decodeASTC(data []byte, bw, bh int, out *[144][4]float32) bool {
	b := astcBlock{lo: binary.LittleEndian.Uint64(data), hi: binary.LittleEndian.Uint64(data[8:])}
	n := bw * bh
	fail := func() bool {
		for t := range n {
			out[t] = astcError
		}
		return false
	}
	if b.bits(0, 9) == 0x1fc {
		lowS, highS, lowT, highT := b.bits(12, 13), b.bits(25, 13), b.bits(38, 13), b.bits(51, 13)
		allOnes := lowS == 0x1fff && highS == 0x1fff && lowT == 0x1fff && highT == 0x1fff
		if b.bits(10, 2) != 3 || (!allOnes && (lowS >= highS || lowT >= highT)) {
			return fail()
		}
		return astcVoidExtent(b, n, out)
	}
	mode, ok := astcBlockMode(b.bits(0, 11))
	if !ok || mode.w > bw || mode.h > bh {
		return fail()
	}
	planes := 1
	if mode.dual {
		planes = 2
	}
	weightCount := mode.w * mode.h * planes
	weightBits := iseBits(weightCount, mode.levels)
	partitions := b.bits(11, 2) + 1
	if weightCount > 64 || weightBits < 24 || weightBits > 96 || (mode.dual && partitions == 4) {
		return fail()
	}
	cems := make([]int, partitions)
	colourAt, below := 17, 128-weightBits
	seed := 0
	if partitions == 1 {
		cems[0] = b.bits(13, 4)
	} else {
		seed = b.bits(13, 10)
		colourAt = 29
		field := b.bits(23, 6)
		if field&3 == 0 {
			for i := range cems {
				cems[i] = field >> 2
			}
		} else {
			extra := 3*partitions - 4
			below -= extra
			all := field>>2 | b.bits(below, extra)<<4
			base := field&3 - 1
			for i := range cems {
				cems[i] = (base+all>>i&1)<<2 | all>>(partitions+2*i)&3
			}
		}
	}
	plane2 := -1
	if mode.dual {
		below -= 2
		plane2 = b.bits(below, 2)
	}
	values := 0
	for _, c := range cems {
		values += (c>>2 + 1) * 2
	}
	if values > 18 {
		return fail()
	}
	levels := 0
	for _, l := range astcColourLevels {
		if iseBits(values, l) <= below-colourAt {
			levels = l
		}
	}
	if levels == 0 {
		return fail()
	}
	raw := decodeISE(b, colourAt, values, levels)
	for i, v := range raw {
		raw[i] = unquantize(v, levels, false)
	}
	var ends [4][2][4]int
	var hdrLanes [4][4]bool
	at := 0
	for p, c := range cems {
		k := (c>>2 + 1) * 2
		ends[p], hdrLanes[p] = astcEndpoints(c, raw[at:at+k])
		at += k
	}
	grid := decodeISE(b.reversed(), 0, weightCount, mode.levels)
	for i, v := range grid {
		grid[i] = unquantizeWeight(v, mode.levels)
	}
	hdr := false
	for t := range n {
		x, y := t%bw, t/bw
		part := 0
		if partitions > 1 {
			part = astcPartition(seed, x, y, partitions, n < 31)
		}
		for ch := range 4 {
			plane := 0
			if ch == plane2 {
				plane = 1
			}
			w := infill(grid, mode, planes, plane, x, y, bw, bh)
			v := (ends[part][0][ch]*(64-w) + ends[part][1][ch]*w + 32) >> 6
			if hdrLanes[part][ch] {
				hdr = true
				out[t][ch] = halfToFloat(lnsToHalf(v))
			} else {
				out[t][ch] = float32(float32(v>>8) / 255)
			}
		}
	}
	return hdr
}

// infill is the weight of texel (x, y) of a bw x bh block from the
// mode's grid of weights, plane of planes: the grid scaled over the
// block, the texel's weight its four grid neighbours' bilinearly.
func infill(grid []int, mode astcMode, planes, plane, x, y, bw, bh int) int {
	ds, dt := (1024+bw/2)/(bw-1), (1024+bh/2)/(bh-1)
	gs, gt := (ds*x*(mode.w-1)+32)>>6, (dt*y*(mode.h-1)+32)>>6
	js, fs, jt, ft := gs>>4, gs&0xf, gt>>4, gt&0xf
	at := func(s, t int) int {
		if s >= mode.w || t >= mode.h {
			return 0
		}
		return grid[(t*mode.w+s)*planes+plane]
	}
	w11 := (fs*ft + 8) >> 4
	w10, w01 := ft-w11, fs-w11
	w00 := 16 - fs - ft + w11
	return (at(js, jt)*w00 + at(js+1, jt)*w01 + at(js, jt+1)*w10 + at(js+1, jt+1)*w11 + 8) >> 4
}

// astcVoidExtent decodes a void-extent block (its reserved bits set, its
// extent all ones or each low end below its high one): one colour for
// every texel, four 16-bit values, halves where the block says HDR.
func astcVoidExtent(b astcBlock, n int, out *[144][4]float32) bool {
	hdr := b.bits(9, 1) == 1
	var c [4]float32
	for k := range 4 {
		v := b.bits(64+16*k, 16)
		if hdr {
			c[k] = halfToFloat(uint16(v)) //nolint:gosec // 16 bits
		} else {
			c[k] = float32(float32(v>>8) / 255)
		}
	}
	for t := range n {
		out[t] = c
	}
	return hdr
}

// lnsToHalf turns a 16-bit HDR value of ASTC's logarithmic encoding into
// a half's bits.
func lnsToHalf(v int) uint16 {
	m, e := v&0x7ff, v>>11
	switch {
	case m < 512:
		m *= 3
	case m < 1536:
		m = 4*m - 512
	default:
		m = 5*m - 2048
	}
	return uint16(min(e<<10|m>>3, 0x7bff)) //nolint:gosec // clamped to a half's finite range
}

// astcPartition is the partition texel (x, y) lies in, of a block of
// partitions from seed: the specification's hash, on doubled
// coordinates in a block of fewer than 31 texels.
func astcPartition(seed, x, y, partitions int, small bool) int {
	if small {
		x, y = x<<1, y<<1
	}
	seed += (partitions - 1) * 1024
	r := hash52(uint32(seed)) //nolint:gosec // a 12-bit seed
	var s [12]uint32
	for i := range 8 {
		s[i] = r >> (4 * i) & 0xf
	}
	s[8], s[9], s[10] = r>>18&0xf, r>>22&0xf, r>>26&0xf
	s[11] = (r>>30 | r<<2) & 0xf
	for i := range s {
		s[i] *= s[i]
	}
	var sh1, sh2 uint32
	if seed&1 != 0 {
		sh1, sh2 = 5, 5
		if seed&2 != 0 {
			sh1 = 4
		}
		if partitions == 3 {
			sh2 = 6
		}
	} else {
		sh1, sh2 = 5, 5
		if partitions == 3 {
			sh1 = 6
		}
		if seed&2 != 0 {
			sh2 = 4
		}
	}
	sh3 := sh2
	if seed&0x10 != 0 {
		sh3 = sh1
	}
	for i := range 8 {
		if i%2 == 0 {
			s[i] >>= sh1
		} else {
			s[i] >>= sh2
		}
	}
	for i := 8; i < 12; i++ {
		s[i] >>= sh3
	}
	ux, uy := uint32(x), uint32(y) //nolint:gosec // a texel's coordinates
	a := (s[0]*ux + s[1]*uy + r>>14) & 0x3f
	b := (s[2]*ux + s[3]*uy + r>>10) & 0x3f
	c := (s[4]*ux + s[5]*uy + r>>6) & 0x3f
	d := (s[6]*ux + s[7]*uy + r>>2) & 0x3f
	if partitions < 4 {
		d = 0
	}
	if partitions < 3 {
		c = 0
	}
	switch {
	case a >= b && a >= c && a >= d:
		return 0
	case b >= c && b >= d:
		return 1
	case c >= d:
		return 2
	}
	return 3
}

// hash52 is the specification's partition hash.
func hash52(p uint32) uint32 {
	p ^= p >> 15
	p -= p << 17
	p += p << 7
	p += p << 4
	p ^= p >> 5
	p += p << 16
	p ^= p >> 7
	p ^= p >> 3
	p ^= p << 6
	p ^= p >> 17
	return p
}

// astcEndpoints are a partition's two endpoints of a colour endpoint
// mode from its unquantized values (eight bits each), in 16 bits a
// channel (LDR ones as their byte repeated), and which channels are HDR
// (the logarithmic encoding lnsToHalf reads).
func astcEndpoints(cem int, v []int) ([2][4]int, [4]bool) {
	var e [2][4]int
	var hdr [4]bool
	rgb := func(c [3]int, a int) [4]int { return [4]int{c[0], c[1], c[2], a} }
	grey := func(l, a int) [4]int { return [4]int{l, l, l, a} }
	contract := func(c [4]int) [4]int { return [4]int{(c[0] + c[2]) >> 1, (c[1] + c[2]) >> 1, c[2], c[3]} }
	transfer := func(a, b int) (int, int) {
		b = b>>1 | a&0x80
		a = a >> 1 & 0x3f
		if a&0x20 != 0 {
			a -= 0x40
		}
		return a, b
	}
	clamp := func(c [4]int) [4]int {
		for k := range c {
			c[k] = min(max(c[k], 0), 255)
		}
		return c
	}
	direct := func(a0, a1 int) {
		c0 := [4]int{v[0], v[2], v[4], a0}
		c1 := [4]int{v[1], v[3], v[5], a1}
		if c0[0]+c0[1]+c0[2] > c1[0]+c1[1]+c1[2] {
			c0, c1 = contract(c1), contract(c0)
		}
		e = [2][4]int{c0, c1}
	}
	delta := func(alpha bool) {
		var d, base [4]int
		for k := range 3 {
			d[k], base[k] = transfer(v[2*k+1], v[2*k])
		}
		d[3], base[3] = 0, 255
		if alpha {
			d[3], base[3] = transfer(v[7], v[6])
		}
		end := [4]int{base[0] + d[0], base[1] + d[1], base[2] + d[2], base[3] + d[3]}
		if d[0]+d[1]+d[2] < 0 {
			base, end = contract(end), contract(base)
		}
		e = [2][4]int{clamp(base), clamp(end)}
	}
	switch cem {
	case 0:
		e = [2][4]int{grey(v[0], 255), grey(v[1], 255)}
	case 1:
		l0 := v[0]>>2 | v[1]&0xc0
		e = [2][4]int{grey(l0, 255), grey(min(l0+v[1]&0x3f, 255), 255)}
	case 4:
		e = [2][4]int{grey(v[0], v[2]), grey(v[1], v[3])}
	case 5:
		dl, l0 := transfer(v[1], v[0])
		da, a0 := transfer(v[3], v[2])
		e = [2][4]int{grey(l0, a0), clamp(grey(l0+dl, a0+da))}
	case 6:
		c := [3]int{v[0], v[1], v[2]}
		e = [2][4]int{rgb([3]int{c[0] * v[3] >> 8, c[1] * v[3] >> 8, c[2] * v[3] >> 8}, 255), rgb(c, 255)}
	case 8:
		direct(255, 255)
	case 9:
		delta(false)
	case 10:
		c := [3]int{v[0], v[1], v[2]}
		e = [2][4]int{rgb([3]int{c[0] * v[3] >> 8, c[1] * v[3] >> 8, c[2] * v[3] >> 8}, v[4]), rgb(c, v[5])}
	case 12:
		direct(v[6], v[7])
	case 13:
		delta(true)
	default:
		return astcHDREndpoints(cem, v)
	}
	for i := range e {
		for k := range e[i] {
			e[i][k] *= 257
		}
	}
	return e, hdr
}

// astcHDREndpoints decodes the HDR colour endpoint modes: luminance of
// a large or small range (2, 3), RGB of a base and scale (7), RGB (11),
// and RGB with LDR or HDR alpha (14, 15); their alpha, where they have
// none, 1.
func astcHDREndpoints(cem int, v []int) ([2][4]int, [4]bool) {
	var e [2][4]int
	hdr := [4]bool{true, true, true, true}
	grey := func(l int) [4]int { return [4]int{l << 4, l << 4, l << 4, 0x7800} }
	switch cem {
	case 2:
		y0, y1 := v[0]<<4, v[1]<<4
		if v[1] < v[0] {
			y0, y1 = v[1]<<4+8, v[0]<<4-8
		}
		e = [2][4]int{grey(y0), grey(y1)}
	case 3:
		var y0, y1 int
		if v[0]&0x80 != 0 {
			y0, y1 = (v[1]&0xe0)<<4|(v[0]&0x7f)<<2, (v[1]&0x1f)<<2
		} else {
			y0, y1 = (v[1]&0xf0)<<4|(v[0]&0x7f)<<1, (v[1]&0xf)<<1
		}
		e = [2][4]int{grey(y0), grey(min(y0+y1, 0xfff))}
	case 7:
		e = hdrRGBScale(v)
	case 11:
		e = hdrRGB(v)
	case 14:
		e = hdrRGB(v)
		e[0][3], e[1][3] = v[6]*257, v[7]*257
		hdr[3] = false
	case 15:
		e = hdrRGB(v)
		e[0][3], e[1][3] = hdrAlpha(v[6], v[7])
	}
	return e, hdr
}

// hdrRGBScale decodes HDR RGB of a base and a scale (mode 7).
func hdrRGBScale(v []int) [2][4]int {
	modeval := v[0]&0xc0>>6 | (v[1]&0x80>>7)<<2 | (v[2]&0x80>>7)<<3
	var major, mode int
	switch {
	case modeval&0xc != 0xc:
		major, mode = modeval>>2, modeval&3
	case modeval != 0xf:
		major, mode = modeval&3, 4
	default:
		major, mode = 0, 5
	}
	red, green, blue, scale := v[0]&0x3f, v[1]&0x1f, v[2]&0x1f, v[3]&0x1f
	bit := func(x, i int) int { return x >> i & 1 }
	b0, b1, b2, b3, b4, b5, b6 := bit(v[1], 6), bit(v[1], 5), bit(v[2], 6), bit(v[2], 5), bit(v[3], 7), bit(v[3], 6), bit(v[3], 5)
	oh := 1 << mode
	or := func(mask int, dst *int, b, shift int) {
		if oh&mask != 0 {
			*dst |= b << shift
		}
	}
	or(0x30, &green, b0, 6)
	or(0x3a, &green, b1, 5)
	or(0x30, &blue, b2, 6)
	or(0x3a, &blue, b3, 5)
	or(0x3d, &scale, b6, 5)
	or(0x2d, &scale, b5, 6)
	or(0x04, &scale, b4, 7)
	or(0x3b, &red, b4, 6)
	or(0x04, &red, b3, 6)
	or(0x10, &red, b5, 7)
	or(0x0f, &red, b2, 7)
	or(0x05, &red, b1, 8)
	or(0x0a, &red, b0, 8)
	or(0x05, &red, b0, 9)
	or(0x02, &red, b6, 9)
	or(0x01, &red, b3, 10)
	or(0x02, &red, b5, 10)
	shift := [6]int{1, 1, 2, 3, 4, 5}[mode]
	red, green, blue, scale = red<<shift, green<<shift, blue<<shift, scale<<shift
	if mode != 5 {
		green, blue = red-green, red-blue
	}
	switch major {
	case 1:
		red, green = green, red
	case 2:
		red, blue = blue, red
	}
	c1 := [3]int{max(red, 0), max(green, 0), max(blue, 0)}
	c0 := [3]int{max(red-scale, 0), max(green-scale, 0), max(blue-scale, 0)}
	return [2][4]int{{c0[0] << 4, c0[1] << 4, c0[2] << 4, 0x7800}, {c1[0] << 4, c1[1] << 4, c1[2] << 4, 0x7800}}
}

// hdrRGB decodes HDR RGB direct (mode 11).
func hdrRGB(v []int) [2][4]int {
	modeval := v[1]&0x80>>7 | (v[2]&0x80>>7)<<1 | (v[3]&0x80>>7)<<2
	major := v[4]&0x80>>7 | (v[5]&0x80>>7)<<1
	if major == 3 {
		return [2][4]int{{v[0] << 8, v[2] << 8, (v[4] & 0x7f) << 9, 0x7800}, {v[1] << 8, v[3] << 8, (v[5] & 0x7f) << 9, 0x7800}}
	}
	a, b0, b1, c, d0, d1 := v[0]|(v[1]&0x40)<<2, v[2]&0x3f, v[3]&0x3f, v[1]&0x3f, v[4]&0x7f, v[5]&0x7f
	dbits := [8]int{7, 6, 7, 6, 5, 6, 5, 6}[modeval]
	bit := func(x, i int) int { return x >> i & 1 }
	x0, x1, x2, x3, x4, x5 := bit(v[2], 6), bit(v[3], 6), bit(v[4], 6), bit(v[5], 6), bit(v[4], 5), bit(v[5], 5)
	oh := 1 << modeval
	or := func(mask int, dst *int, b, shift int) {
		if oh&mask != 0 {
			*dst |= b << shift
		}
	}
	or(0xa4, &a, x0, 9)
	or(0x8, &a, x2, 9)
	or(0x50, &a, x4, 9)
	or(0x50, &a, x5, 10)
	or(0xa0, &a, x1, 10)
	or(0xc0, &a, x2, 11)
	or(0x4, &c, x1, 6)
	or(0xe8, &c, x3, 6)
	or(0x20, &c, x2, 7)
	or(0x5b, &b0, x0, 6)
	or(0x5b, &b1, x1, 6)
	or(0x12, &b0, x2, 7)
	or(0x12, &b1, x3, 7)
	or(0xaf, &d0, x4, 5)
	or(0xaf, &d1, x5, 5)
	or(0x5, &d0, x2, 6)
	or(0x5, &d1, x3, 6)
	d0, d1 = signExtend(d0, dbits), signExtend(d1, dbits)
	shift := modeval>>1 ^ 3
	a, b0, b1, c, d0, d1 = a<<shift, b0<<shift, b1<<shift, c<<shift, d0<<shift, d1<<shift
	cl := func(x int) int { return min(max(x, 0), 4095) }
	r1, g1, bl1 := cl(a), cl(a-b0), cl(a-b1)
	r0, g0, bl0 := cl(a-c), cl(a-b0-c-d0), cl(a-b1-c-d1)
	switch major {
	case 1:
		r0, g0, r1, g1 = g0, r0, g1, r1
	case 2:
		r0, bl0, r1, bl1 = bl0, r0, bl1, r1
	}
	return [2][4]int{{r0 << 4, g0 << 4, bl0 << 4, 0x7800}, {r1 << 4, g1 << 4, bl1 << 4, 0x7800}}
}

// hdrAlpha decodes HDR alpha (mode 15's last two values).
func hdrAlpha(v6, v7 int) (int, int) {
	mode := v6>>7&1 | v7>>6&2
	v6, v7 = v6&0x7f, v7&0x7f
	if mode == 3 {
		return v6 << 5 << 4, v7 << 5 << 4
	}
	v6 |= v7 << (mode + 1) & 0x780
	v7 &= 0x3f >> mode
	v7 ^= 32 >> mode
	v7 -= 32 >> mode
	v6 <<= 4 - mode
	v7 = min(max(v6+v7<<(4-mode), 0), 0xfff)
	return v6 << 4, v7 << 4
}

// astcMagic begins an .astc file.
const astcMagic = 0x5ca1ab13

// isASTC reports the head of an .astc file.
func isASTC(head []byte) bool {
	return len(head) >= 4 && binary.LittleEndian.Uint32(head) == astcMagic
}

// decodeASTCFile decodes an .astc file: its magic, its block footprint
// (a depth of one block), its size in 24-bit numbers, then its blocks.
func decodeASTCFile(data []byte, maxPixels int) (image.Image, error) {
	if len(data) < 16 {
		return nil, fmt.Errorf("%w: a header of %d bytes", ErrDamaged, len(data))
	}
	u24 := func(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }
	bw, bh, bd := int(data[4]), int(data[5]), int(data[6])
	w, h, d := u24(data[7:]), u24(data[10:]), u24(data[13:])
	if bd != 1 || d > 1 {
		return nil, fmt.Errorf("%w: a volume of %d slices in blocks %dx%dx%d", ErrUnsupported, d, bw, bh, bd)
	}
	f, ok := astcFootprint(bw, bh)
	if !ok {
		return nil, fmt.Errorf("%w: blocks of %dx%d", ErrDamaged, bw, bh)
	}
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	return f.draw(data[16:], w, h)
}

// astcFootprint is the ASTC format of a bw x bh footprint, ok where it
// is one of the specification's.
func astcFootprint(bw, bh int) (astcFormat, bool) {
	for _, fp := range astcFootprints {
		if fp == [2]int{bw, bh} {
			return astcFormat{bw, bh}, true
		}
	}
	return astcFormat{}, false
}

// astcRun is where a container numbers its ASTC formats: the first
// footprint's number, and the step to the next.
type astcRun struct{ first, step uint32 }

// withASTC is m with each run's ASTC formats, by footprint, added.
func withASTC(m map[uint32]levelFormat, runs ...astcRun) map[uint32]levelFormat {
	for _, r := range runs {
		for i, fp := range astcFootprints {
			m[r.first+r.step*uint32(i)] = astcFormat{fp[0], fp[1]}
		}
	}
	return m
}
