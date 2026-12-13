package imagedecodetest

import (
	"encoding/binary"
	"fmt"

	"github.com/stubbedev/lys/lib/intconv"
)

// The lines a compressed block's line of six rows decodes through, as
// LibRaw's fuji_compressed.cpp names them: two of each colour carried
// from the line before, then three red, six green and three blue.
const (
	fcR0 = iota
	fcR1
	fcR2
	fcR3
	fcR4
	fcG0
	fcG1
	fcG2
	fcG3
	fcG4
	fcG5
	fcG6
	fcG7
	fcB0
	fcB1
	fcB2
	fcB3
	fcB4
	fcLines
)

// How a pass codes a line's even positions: each, none (interpolated),
// or each but those of remainder 0 or 2 by four.
const (
	fcCoded = iota
	fcInterpolated
	fcCodedUnless0
	fcCodedUnless2
)

// fcPass is one of a line's six passes: two lines, how each codes its
// even positions, and the table of gradients both use.
type fcPass struct{ a, b, evenA, evenB, grads int }

// The passes of LibRaw's fuji_bayer_decode_block and
// xtrans_decode_block.
var (
	fcBayerPasses = [6]fcPass{
		{fcR2, fcG2, fcCoded, fcCoded, 0},
		{fcG3, fcB2, fcCoded, fcCoded, 1},
		{fcR3, fcG4, fcCoded, fcCoded, 2},
		{fcG5, fcB3, fcCoded, fcCoded, 0},
		{fcR4, fcG6, fcCoded, fcCoded, 1},
		{fcG7, fcB4, fcCoded, fcCoded, 2},
	}
	fcXTransPasses = [6]fcPass{
		{fcR2, fcG2, fcInterpolated, fcCoded, 0},
		{fcG3, fcB2, fcCoded, fcInterpolated, 1},
		{fcR3, fcG4, fcCodedUnless0, fcInterpolated, 2},
		{fcG5, fcB3, fcCoded, fcCodedUnless2, 0},
		{fcR4, fcG6, fcCodedUnless2, fcCoded, 1},
		{fcG7, fcB4, fcInterpolated, fcCodedUnless0, 2},
	}
)

// fcEncoder codes one block of Fujifilm's lossless compression, as
// LibRaw's decoder reads it back: the samples' bits, the line buffers,
// the targets of each line's positions (-1 for none, coded as
// predicted), the gradients and the bits written.
type fcEncoder struct {
	maxValue, bits int
	q              []int8
	lw             int
	buf, target    []int
	even, odd      [3][41][2]int
	out            []byte
	nbits          int
}

func newFCEncoder(bits, lw int) *fcEncoder {
	e := &fcEncoder{maxValue: 1<<bits - 1, bits: bits, lw: lw, buf: make([]int, fcLines*(lw+2)), target: make([]int, fcLines*(lw+2))}
	e.q = make([]int8, 2*e.maxValue+1)
	qp := [4]int{0, 0x12, 0x43, 0x114}
	for i := range e.q {
		v := i - e.maxValue
		switch {
		case v <= -qp[3]:
			e.q[i] = -4
		case v <= -qp[2]:
			e.q[i] = -3
		case v <= -qp[1]:
			e.q[i] = -2
		case v < -qp[0]:
			e.q[i] = -1
		case v <= qp[0]:
			e.q[i] = 0
		case v < qp[1]:
			e.q[i] = 1
		case v < qp[2]:
			e.q[i] = 2
		case v < qp[3]:
			e.q[i] = 3
		default:
			e.q[i] = 4
		}
	}
	start := max(2, (e.maxValue+1+0x20)>>6)
	for j := range 3 {
		for i := range 41 {
			e.even[j][i] = [2]int{start, 1}
			e.odd[j][i] = [2]int{start, 1}
		}
	}
	return e
}

func (e *fcEncoder) at(line, pos int) int { return line*(e.lw+2) + 1 + pos }

func (e *fcEncoder) put(bit int) {
	if e.nbits%8 == 0 {
		e.out = append(e.out, 0)
	}
	if bit == 1 {
		e.out[len(e.out)-1] |= 0x80 >> (e.nbits % 8)
	}
	e.nbits++
}

func (e *fcEncoder) putBits(v, n int) {
	for k := n - 1; k >= 0; k-- {
		e.put(v >> k & 1)
	}
}

func iabs(v int) int { return max(v, -v) }

// code codes position i, whose prediction is base and gradient grad,
// as its target and sets it to what the decoder reads.
func (e *fcEncoder) code(i, base, grad int, g *[2]int) {
	total := e.maxValue + 1
	c := 0
	if t := e.target[i]; t >= 0 {
		c = t - base
		if grad < 0 {
			c = base - t
		}
		c = ((c+total/2)%total+total)%total - total/2
	}
	u := 2 * c
	if c < 0 {
		u = -2*c - 1
	}
	n := 0
	if g[1] < g[0] {
		for n <= 14 {
			n++
			if g[1]<<n >= g[0] {
				break
			}
		}
	}
	if limit := 4*e.bits - e.bits - 1; u>>n < limit {
		e.putBits(0, u>>n)
		e.put(1)
		e.putBits(u, n)
	} else {
		e.putBits(0, limit)
		e.put(1)
		e.putBits(u-1, e.bits)
	}
	g[0] += iabs(c)
	if g[1] == 0x40 {
		g[0] >>= 1
		g[1] >>= 1
	}
	g[1]++
	v := base + c
	if grad < 0 {
		v = base - c
	}
	if v < 0 {
		v += total
	} else if v > e.maxValue {
		v -= total
	}
	if t := e.target[i]; t >= 0 && v != t {
		panic(fmt.Sprintf("a compressed sample codes %d as %d", t, v))
	}
	e.buf[i] = min(max(v, 0), e.maxValue)
}

func (e *fcEncoder) evenPrediction(i int) (int, int) {
	w := e.lw
	rb, rc, rd, rf := e.buf[i-2-w], e.buf[i-3-w], e.buf[i-1-w], e.buf[i-4-2*w]
	grad := 9*int(e.q[e.maxValue+rb-rf]) + int(e.q[e.maxValue+rc-rb])
	dcb, dfb, ddb := iabs(rc-rb), iabs(rf-rb), iabs(rd-rb)
	switch {
	case dcb > dfb && dcb > ddb:
		return rf + rd + 2*rb, grad
	case ddb > dcb && ddb > dfb:
		return rf + rc + 2*rb, grad
	}
	return rd + rc + 2*rb, grad
}

func (e *fcEncoder) even1(line, mode, pos, grads int) {
	i := e.at(line, pos)
	pred, grad := e.evenPrediction(i)
	if mode == fcInterpolated || mode == fcCodedUnless0 && pos&3 == 0 || mode == fcCodedUnless2 && pos&3 == 2 {
		if t := e.target[i]; t >= 0 && t != pred>>2 {
			panic(fmt.Sprintf("a pixel of %d at an interpolated position of %d", t, pred>>2))
		}
		e.buf[i] = pred >> 2
		return
	}
	e.code(i, pred>>2, grad, &e.even[grads][iabs(grad)])
}

func (e *fcEncoder) odd1(line, pos, grads int) {
	w := e.lw
	i := e.at(line, pos)
	ra, rb, rc, rd, rg := e.buf[i-1], e.buf[i-2-w], e.buf[i-3-w], e.buf[i-1-w], e.buf[i+1]
	grad := 9*int(e.q[e.maxValue+rb-rc]) + int(e.q[e.maxValue+rc-ra])
	pred := (ra + rg) >> 1
	if (rb > rc && rb > rd) || (rb < rc && rb < rd) {
		pred = (rg + ra + 2*rb) >> 2
	}
	e.code(i, pred, grad, &e.odd[grads][iabs(grad)])
}

func fcGroup(line int) (int, int) {
	switch {
	case line <= fcR4:
		return fcR2, fcR4
	case line <= fcG7:
		return fcG2, fcG7
	}
	return fcB2, fcB4
}

func (e *fcEncoder) extend(line int) {
	first, last := fcGroup(line)
	for l := first; l <= last; l++ {
		e.buf[e.at(l, -1)] = e.buf[e.at(l-1, 0)]
		e.buf[e.at(l, e.lw)] = e.buf[e.at(l-1, e.lw-1)]
	}
}

// line codes a line of six rows through passes, then carries its last
// lines to the next and clears the rest.
func (e *fcEncoder) line(passes *[6]fcPass) {
	for _, p := range passes {
		even, odd := 0, 1
		for even < e.lw || odd < e.lw {
			if even < e.lw {
				e.even1(p.a, p.evenA, even, p.grads)
				e.even1(p.b, p.evenB, even, p.grads)
				even += 2
			}
			if even > 8 {
				e.odd1(p.a, odd, p.grads)
				e.odd1(p.b, odd, p.grads)
				odd += 2
			}
		}
		e.extend(p.a)
		e.extend(p.b)
	}
}

func (e *fcEncoder) carry() {
	stride := e.lw + 2
	for _, m := range [6][2]int{{fcR0, fcR3}, {fcR1, fcR4}, {fcG0, fcG6}, {fcG1, fcG7}, {fcB0, fcB3}, {fcB1, fcB4}} {
		copy(e.buf[m[0]*stride:(m[0]+1)*stride], e.buf[m[1]*stride:(m[1]+1)*stride])
	}
	for _, first := range []int{fcR2, fcG2, fcB2} {
		_, last := fcGroup(first)
		clear(e.buf[first*stride : (last+1)*stride])
		e.buf[e.at(first, -1)] = e.buf[e.at(first-1, 0)]
		e.buf[e.at(first, e.lw)] = e.buf[e.at(first-1, e.lw-1)]
	}
}

// fcLineOf is the line a block's pixel of row (of six) of colour is
// coded in.
func fcLineOf(colour, row int) int {
	switch colour {
	case 0:
		return fcR2 + row>>1
	case 2:
		return fcB2 + row>>1
	}
	return fcG2 + row
}

// FujiCompressed is a w x h raw image of samples within bits coded as
// Fujifilm's lossless compressed strip, as LibRaw's
// fuji_compressed_load_raw reads it, its pixels' colours pattern's from
// the raw image's origin, row by row: a Bayer sensor's of 2x2, its
// pixels a line's every position; or an X-Trans sensor's of 6x6, its
// six pixels four of a line's positions (where its decoder
// interpolates the positions no pixel takes, a pixel must be what it
// interpolates): a 16-byte header (signature "IS", lossless,
// the layout, the bits, the height, the width rounded up to blocks of
// 768 columns, the width, the block's width, the blocks and the lines
// of six rows), each block's length (four bytes), all big-endian,
// padded to 16 bytes, then the blocks. w is a multiple of 24, at least
// 768; h a multiple of 6.
func FujiCompressed(values []uint16, w, h, bits int, pattern []int) []byte {
	bo := binary.BigEndian
	const blockWidth = 768
	blocks := (w + blockWidth - 1) / blockWidth
	lines := h / 6
	xtrans := len(pattern) == 36
	side, lw, passes, rawType := 2, blockWidth/2, &fcBayerPasses, byte(0)
	index := func(x int) int { return x >> 1 }
	if xtrans {
		side, lw, passes, rawType = 6, blockWidth*2/3, &fcXTransPasses, 16
		index = func(x int) int { return ((x*2/3)&^1 | x%3&1) + x%3>>1 }
	}
	coded := make([][]byte, blocks)
	for b := range blocks {
		e := newFCEncoder(bits, lw)
		width := min(blockWidth, w-b*blockWidth)
		for line := range lines {
			for i := range e.target {
				e.target[i] = -1
			}
			for row := range 6 {
				for x := range width {
					l := fcLineOf(pattern[row%side*side+x%side], row)
					e.target[e.at(l, index(x))] = int(values[(6*line+row)*w+b*blockWidth+x])
				}
			}
			e.line(passes)
			e.carry()
		}
		coded[b] = e.out
	}
	head := bo.AppendUint16(nil, 0x4953)
	head = append(head, 1, rawType, intconv.Must[byte](bits))
	head = bo.AppendUint16(head, intconv.Must[uint16](h))
	head = bo.AppendUint16(head, intconv.Must[uint16](blocks*blockWidth))
	head = bo.AppendUint16(head, intconv.Must[uint16](w))
	head = bo.AppendUint16(head, blockWidth)
	head = append(head, intconv.Must[byte](blocks))
	head = bo.AppendUint16(head, intconv.Must[uint16](lines))
	for _, c := range coded {
		head = bo.AppendUint32(head, intconv.Must[uint32](len(c)))
	}
	for len(head)%16 != 0 {
		head = append(head, 0)
	}
	for _, c := range coded {
		head = append(head, c...)
	}
	return head
}
