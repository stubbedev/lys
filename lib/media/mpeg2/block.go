package mpeg2

import "encoding/binary"

const (
	maxLevel = 2047
	minLevel = -2048
	lastCoef = 63
)

// block is a block's coefficients in raster order. rows has a bit for
// each of its rows that may hold one other than zero.
type block struct {
	coefs [64]int32
	rows  uint8
}

func (b *block) set(at uint8, v int32) {
	b.coefs[at&lastCoef] = v
	b.rows |= 1 << (at >> 3 & 7)
}

// target is where block i of the macroblock goes: its plane from the
// block's first sample on, and the distance from line to line.
func (s *slice) target(i int, fieldDCT bool) (dst []uint8, stride int) {
	p := s.p
	plane, x, y, height := 0, s.col*mbSize+i&1*blockSize, s.row*mbSize, i>>1
	if i >= lumaBlocks {
		plane = 1 + i&1
		_, h := p.layout.macroblock(plane)
		x, y, height = s.col*blockSize, s.row*h, (i-lumaBlocks)>>1
		fieldDCT = fieldDCT && p.layout.chroma422
	}
	width, _ := p.layout.plane(plane)
	stride = width * p.dst.step
	at := p.dst.first*width + y*stride + x
	if fieldDCT {
		return p.dst.frame.planes[plane][at+height*stride:], 2 * stride
	}
	return p.dst.frame.planes[plane][at+height*blockSize*stride:], stride
}

// blocks is how many blocks a macroblock has.
func (s *slice) blocks() int {
	if s.p.layout.chroma422 {
		return maxBlocks
	}
	return maxBlocks - 2
}

// matrix is the quantiser matrix of block i: chroma has its own in 4:2:2
// only.
func (s *slice) matrix(i, luma int) *[64]uint8 {
	if i >= lumaBlocks && s.p.layout.chroma422 {
		return &s.p.matrices[luma+matrixChromaIntra]
	}
	return &s.p.matrices[luma]
}

func (s *slice) intraBlocks(fieldDCT bool) error {
	const dcScale = 8
	table := &s.t.coef[s.p.intraTable]
	for i := range s.blocks() {
		sizes, component := &s.t.dcSizeLuma, 0
		if i >= lumaBlocks {
			sizes, component = &s.t.dcSizeChroma, 1+i&1
		}
		size, ok := sizes.next(&s.r)
		if !ok {
			return invalid("intra DC size")
		}
		s.dc[component] += dcDifference(s.r.Int(uint(size)), size)
		dc := s.dc[component]
		if dc < 0 || dc >= 256<<s.p.dcPrecision {
			return invalid("intra DC %d", dc)
		}
		dc *= dcScale >> s.p.dcPrecision
		b := &s.block
		b.set(0, int32(dc)) //nolint:gosec // at most 2047
		last, err := s.coefficients(table, s.matrix(i, matrixIntra), 0, 0, dc)
		dst, stride := s.target(i, fieldDCT)
		switch {
		case err != nil:
			*b = block{}
			return err
		case last == 0 && flatDC(dc):
			b.clearDC()
			fill(dst, stride, uint8(min((dc+4)>>3, 255))) //nolint:gosec // dc is positive
		default:
			b.inverse()
			b.put(dst, stride)
			*b = block{}
		}
	}
	return nil
}

func (s *slice) interBlocks(pattern int, fieldDCT bool) error {
	for i := range s.blocks() {
		if pattern&(1<<(maxBlocks-1-i)) == 0 {
			continue
		}
		b := &s.block
		if err := s.interCoefficients(i); err != nil {
			*b = block{}
			return err
		}
		dst, stride := s.target(i, fieldDCT)
		b.inverse()
		b.add(dst, stride)
		*b = block{}
	}
	return nil
}

// interCoefficients reads a non-intra block, whose first coefficient has
// a code of its own: 1 for a run of none and a level of one, which would
// else be the end of a block there cannot be.
func (s *slice) interCoefficients(i int) error {
	matrix := s.matrix(i, matrixNonIntra)
	at, sum := -1, 0
	if s.r.Peek(1) == 1 {
		v := s.dequantise(1, 1, matrix[0])
		sum, at = v, 0
		if s.r.Int(2)&1 != 0 {
			v = -v
		}
		s.block.set(0, int32(v)) //nolint:gosec // saturated
	}
	_, err := s.coefficients(&s.t.coef[0], matrix, at, 1, sum)
	return err
}

// dequantise is the magnitude of a coefficient from its level's: 7.4.2.3
// and, for a rounding of 1, a non-intra block. MPEG-1 makes it odd.
func (s *slice) dequantise(level, rounding int, weight uint8) int {
	const shift = 5
	v := (2*level + rounding) * int(weight) * s.scale >> shift
	if s.p.mpeg1 && v > 0 {
		v = (v - 1) | 1
	}
	return min(v, maxLevel)
}

// coefficients reads a block's coefficients after the one at scan
// position at, dequantised, saturated and, but in MPEG-1, with the
// mismatch control of 7.4.4, for which sum is the sum of those before.
// It returns the last one's scan position.
func (s *slice) coefficients(table *coefTable, matrix *[64]uint8, at, rounding, sum int) (int, error) {
	r, b := &s.r, &s.block
	scan := &zigzag
	if s.p.alternateScan {
		scan = &alternate
	}
	mpeg1 := s.p.mpeg1
	for {
		const window = 32
		bits := r.Peek(window)
		e := table.lookup(bits >> (window - coefBits))
		var level int
		var negative bool
		switch e.kind {
		case coefLevel:
			at += int(e.run) + 1
			level = int(e.level)
			negative = bits>>(window-1-uint(e.length))&1 != 0
			r.Skip(uint(e.length) + 1)
		case coefEnd:
			r.Skip(uint(e.length))
			if !mpeg1 && sum&1 == 0 {
				b.set(lastCoef, b.coefs[lastCoef]^1)
			}
			return at, nil
		case coefEscaped:
			run, l, n := escaped(bits, mpeg1)
			r.Skip(n)
			if l == 0 {
				return at, invalid("escaped level 0")
			}
			at += run + 1
			level, negative = l, l < 0
			if negative {
				level = -l
			}
		case coefNone:
			return at, invalid("coefficient code")
		}
		if at > lastCoef {
			return at, invalid("coefficient %d of a block", at)
		}
		to := scan[at]
		v := s.dequantise(level, rounding, matrix[to])
		if negative {
			v = -v
		}
		sum += v
		b.set(to, int32(v)) //nolint:gosec // saturated
	}
}

// escaped reads the run and level after an escape at the top of 32 bits,
// and how many bits they take with it: a level of 12 bits, or in MPEG-1
// one of 8, and 8 more after 0 and -128.
func escaped(bits uint64, mpeg1 bool) (run, level int, length uint) {
	const (
		afterRun = 32 - 6 - 6
		runMask  = 1<<6 - 1
	)
	run = int(bits >> afterRun & runMask)
	if !mpeg1 {
		const levelBits = 12
		v := int(bits >> (afterRun - levelBits) & (1<<levelBits - 1))
		if v > maxLevel {
			v -= 1 << levelBits
		}
		return run, v, 32 - afterRun + levelBits
	}
	const levelBits = 8
	first := int(int8(bits >> (afterRun - levelBits))) //nolint:gosec // the level's sign
	if first != 0 && first != -128 {
		return run, first, 32 - afterRun + levelBits
	}
	second := int(uint8(bits >> (afterRun - 2*levelBits))) //nolint:gosec // the low byte
	return run, 2*first + second, 32 - afterRun + 2*levelBits
}

func (b *block) clearDC() {
	b.coefs[0], b.coefs[lastCoef], b.rows = 0, 0, 0
}

// flatDC reports whether a block of the DC dc alone comes out as one value
// whatever mismatch control added: its last coefficient of one moves no
// sample by a quarter, so by a rounding only from close to a half.
func flatDC(dc int) bool {
	eighths := dc & 7
	return eighths < 3 || eighths > 5
}

const spread = 0x0101010101010101

func fill(dst []uint8, stride int, v uint8) {
	word := uint64(v) * spread
	for y := range blockSize {
		binary.LittleEndian.PutUint64(dst[y*stride:], word)
	}
}

func clamp(v int32) uint8 {
	if uint32(v) > 255 { //nolint:gosec // negative values wrap to large ones
		return uint8(^v >> 31) //nolint:gosec // 0 below the range and 255 above it
	}
	return uint8(v) //nolint:gosec // in range
}

func (b *block) put(dst []uint8, stride int) {
	for y := range blockSize {
		row := (*[blockSize]uint8)(dst[y*stride:])
		in := (*[blockSize]int32)(b.coefs[y*blockSize:])
		for x := range row {
			row[x] = clamp(in[x])
		}
	}
}

func (b *block) add(dst []uint8, stride int) {
	for y := range blockSize {
		row := (*[blockSize]uint8)(dst[y*stride:])
		in := (*[blockSize]int32)(b.coefs[y*blockSize:])
		for x := range row {
			row[x] = clamp(int32(row[x]) + in[x])
		}
	}
}
