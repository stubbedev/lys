package confined

import (
	"encoding/binary"
	"fmt"
	"math/bits"

	"github.com/stubbedev/lys/lib/parallel"
)

// The header of Fujifilm's compressed raw strip, as LibRaw's
// parse_fuji_compressed_header reads it: 16 bytes, big-endian, its
// signature "IS".
const (
	fujiHeaderSize      = 16
	fujiSignature       = 0x4953
	fujiBlockWidth      = 0x300
	fujiMaxBlocks       = 0x10
	fujiMaxLines        = 0xAAB
	fujiMaxWidth        = 0x4200
	fujiMinWidth        = 0x300
	fujiMaxHeight       = 0x4002
	fujiRawTypeBayer    = 0
	fujiRawTypeXTrans   = 16
	fujiGradients       = 41
	fujiGradMinValue    = 0x40
	fujiQGradMultiplier = 9
)

// fujiHeader is a compressed strip's header: whether its samples are
// lossless, its sensor's layout (X-Trans or Bayer), bits, size, blocks
// of fujiBlockWidth columns and lines of six rows.
type fujiHeader struct {
	lossless bool
	xtrans   bool
	bits     int
	w, h     int
	blocks   int
	lines    int
}

// fujiHeaderOf is a strip's compressed header; false where the strip
// has none, as LibRaw validates one.
func fujiHeaderOf(strip []byte) (fujiHeader, bool) {
	if len(strip) < fujiHeaderSize {
		return fujiHeader{}, false
	}
	bo := binary.BigEndian
	signature := bo.Uint16(strip)
	lossless, rawType, bits := strip[2], strip[3], int(strip[4])
	h, rounded, w := int(bo.Uint16(strip[5:])), int(bo.Uint16(strip[7:])), int(bo.Uint16(strip[9:]))
	block, blocks, lines := int(bo.Uint16(strip[11:])), int(strip[13]), int(bo.Uint16(strip[14:]))
	switch {
	case signature != fujiSignature || lossless > 1,
		h > fujiMaxHeight || h < 6 || h%6 != 0,
		block != fujiBlockWidth,
		w > fujiMaxWidth || w < fujiMinWidth || w%24 != 0,
		rounded > fujiMaxWidth || rounded < block || rounded%block != 0 || rounded-w >= block,
		blocks > fujiMaxBlocks || blocks == 0 || blocks != rounded/block,
		lines > fujiMaxLines || lines == 0 || lines != h/6,
		bits != 12 && bits != 14 && bits != 16,
		rawType != fujiRawTypeBayer && rawType != fujiRawTypeXTrans:
		return fujiHeader{}, false
	}
	return fujiHeader{lossless: lossless == 1, xtrans: rawType == fujiRawTypeXTrans, bits: bits, w: w, h: h, blocks: blocks, lines: lines}, true
}

// fujiLine names one of the line buffers a block decodes through: two
// lines of red, green and blue each carried from the line of six rows
// before, then three of red, six of green and three of blue.
type fujiLine int

const (
	fujiR0 fujiLine = iota
	fujiR1
	fujiR2
	fujiR3
	fujiR4
	fujiG0
	fujiG1
	fujiG2
	fujiG3
	fujiG4
	fujiG5
	fujiG6
	fujiG7
	fujiB0
	fujiB1
	fujiB2
	fujiB3
	fujiB4
	fujiLines
)

// fujiEven is how a pass decodes a line's even positions: each coded,
// each interpolated, or coded unless the position's remainder by four
// is the one named.
type fujiEven int

const (
	fujiCoded fujiEven = iota
	fujiInterpolated
	fujiCodedUnless0
	fujiCodedUnless2
)

// fujiPass is one of the six passes a block's line of six rows
// decodes in: two lines, each's even positions as it says, both
// through one of three tables of gradients.
type fujiPass struct {
	a, b         fujiLine
	evenA, evenB fujiEven
	grads        int
}

// The passes of LibRaw's fuji_bayer_decode_block and
// xtrans_decode_block.
var (
	fujiBayerPasses = [6]fujiPass{
		{fujiR2, fujiG2, fujiCoded, fujiCoded, 0},
		{fujiG3, fujiB2, fujiCoded, fujiCoded, 1},
		{fujiR3, fujiG4, fujiCoded, fujiCoded, 2},
		{fujiG5, fujiB3, fujiCoded, fujiCoded, 0},
		{fujiR4, fujiG6, fujiCoded, fujiCoded, 1},
		{fujiG7, fujiB4, fujiCoded, fujiCoded, 2},
	}
	fujiXTransPasses = [6]fujiPass{
		{fujiR2, fujiG2, fujiInterpolated, fujiCoded, 0},
		{fujiG3, fujiB2, fujiCoded, fujiInterpolated, 1},
		{fujiR3, fujiG4, fujiCodedUnless0, fujiInterpolated, 2},
		{fujiG5, fujiB3, fujiCoded, fujiCodedUnless2, 0},
		{fujiR4, fujiG6, fujiCodedUnless2, fujiCoded, 1},
		{fujiG7, fujiB4, fujiInterpolated, fujiCodedUnless0, 2},
	}
)

// fujiGroup is the first and last decoded line of one colour.
type fujiGroup struct{ first, last fujiLine }

var (
	fujiReds   = fujiGroup{fujiR2, fujiR4}
	fujiGreens = fujiGroup{fujiG2, fujiG7}
	fujiBlues  = fujiGroup{fujiB2, fujiB4}
)

// groupOf is the colour group a decoded line belongs to.
func groupOf(l fujiLine) fujiGroup {
	switch {
	case l <= fujiR4:
		return fujiReds
	case l <= fujiG7:
		return fujiGreens
	}
	return fujiBlues
}

// fujiCoder is what decoding a compressed strip shares: its samples'
// largest value, and the quantisation of gradients of LibRaw's lossless
// table.
type fujiCoder struct {
	maxValue    int
	totalValues int
	rawBits     int
	maxBits     int
	qTable      []int8
}

// newFujiCoder is the lossless coder of samples of bits, as LibRaw's
// init_fuji_compr and init_main_qtable set it up at a quantisation base
// of 0.
func newFujiCoder(bits int) fujiCoder {
	maxValue := 1<<bits - 1
	qp := [5]int{0, 0x12, 0x43, 0x114, maxValue}
	if qp[1] >= maxValue+1 || qp[1] < 1 {
		qp[1] = 1
	}
	if qp[2] < qp[1] || qp[2] >= maxValue+1 {
		qp[2] = qp[1]
	}
	if qp[3] < qp[2] || qp[3] >= maxValue+1 {
		qp[3] = qp[2]
	}
	c := fujiCoder{maxValue: maxValue, totalValues: maxValue + 1, rawBits: bits, maxBits: 4 * bits, qTable: make([]int8, 2*maxValue+1)}
	for i := range c.qTable {
		v := i - maxValue
		switch {
		case v <= -qp[3]:
			c.qTable[i] = -4
		case v <= -qp[2]:
			c.qTable[i] = -3
		case v <= -qp[1]:
			c.qTable[i] = -2
		case v < -qp[0]:
			c.qTable[i] = -1
		case v <= qp[0]:
			c.qTable[i] = 0
		case v < qp[1]:
			c.qTable[i] = 1
		case v < qp[2]:
			c.qTable[i] = 2
		case v < qp[3]:
			c.qTable[i] = 3
		default:
			c.qTable[i] = 4
		}
	}
	return c
}

// gradient is the quantised gradient of two differences.
func (c *fujiCoder) gradient(d1, d2 int) int {
	return fujiQGradMultiplier*int(c.qTable[c.maxValue+d1]) + int(c.qTable[c.maxValue+d2])
}

// fujiGrad is one gradient's running sum of codes and count.
type fujiGrad struct{ sum, count int }

// fujiBits reads a block's bits most significant first: its bytes, then
// one zero byte, past which it is damaged, as LibRaw's buffer reads.
type fujiBits struct {
	data []byte
	pos  int
}

func (r *fujiBits) byteAt(i int) byte {
	if i < len(r.data) {
		return r.data[i]
	}
	return 0
}

func (r *fujiBits) check() error {
	if r.pos >= 8*(len(r.data)+1) {
		return fmt.Errorf("%w: a compressed block of %d bytes read past its end", ErrDamaged, len(r.data))
	}
	return nil
}

// zeros counts the zero bits up to a one, which it reads too.
func (r *fujiBits) zeros() (int, error) {
	n := 0
	for {
		rest := r.byteAt(r.pos>>3) << (r.pos & 7)
		if rest != 0 {
			lead := bits.LeadingZeros8(rest)
			r.pos += lead + 1
			return n + lead, r.check()
		}
		left := 8 - r.pos&7
		n += left
		r.pos += left
		if err := r.check(); err != nil {
			return 0, err
		}
	}
}

// read reads n bits.
func (r *fujiBits) read(n int) (int, error) {
	v := 0
	for n > 0 {
		left := 8 - r.pos&7
		take := min(left, n)
		v = v<<take | int(r.byteAt(r.pos>>3)>>(left-take))&(1<<take-1)
		r.pos += take
		n -= take
	}
	return v, r.check()
}

// fujiBlock decodes one block of a compressed strip: its bits, its
// line buffers (each two wider than a line, for its neighbours at both
// ends) and its tables of gradients for even and odd positions.
type fujiBlock struct {
	coder     *fujiCoder
	bits      fujiBits
	lineWidth int
	buf       []uint16
	even, odd [3][fujiGradients]fujiGrad
}

func newFujiBlock(coder *fujiCoder, data []byte, lineWidth int) *fujiBlock {
	b := &fujiBlock{coder: coder, bits: fujiBits{data: data}, lineWidth: lineWidth, buf: make([]uint16, int(fujiLines)*(lineWidth+2))}
	start := max(2, (coder.totalValues+0x20)>>6)
	for j := range 3 {
		for i := range fujiGradients {
			b.even[j][i] = fujiGrad{start, 1}
			b.odd[j][i] = fujiGrad{start, 1}
		}
	}
	return b
}

// at is the index in buf of position pos of line l.
func (b *fujiBlock) at(l fujiLine, pos int) int { return int(l)*(b.lineWidth+2) + 1 + pos }

// code reads one sample's code through gradient g, as LibRaw's
// fuji_decode_sample does: its zeros and the bits they ask for (or the
// raw bits past too many), mapped to a signed difference, g updated.
func (b *fujiBlock) code(g *fujiGrad) (int, error) {
	c := b.coder
	zeros, err := b.bits.zeros()
	if err != nil {
		return 0, err
	}
	var code int
	if zeros < c.maxBits-c.rawBits-1 {
		n := bitDiff(g.sum, g.count)
		v, err := b.bits.read(n)
		if err != nil {
			return 0, err
		}
		code = v + zeros<<n
	} else {
		v, err := b.bits.read(c.rawBits)
		if err != nil {
			return 0, err
		}
		code = v + 1
	}
	if code >= c.totalValues {
		return 0, fmt.Errorf("%w: a compressed code %d of %d values", ErrDamaged, code, c.totalValues)
	}
	if code&1 == 1 {
		code = -1 - code/2
	} else {
		code /= 2
	}
	g.sum += max(code, -code)
	if g.count == fujiGradMinValue {
		g.sum >>= 1
		g.count >>= 1
	}
	g.count++
	return code, nil
}

// bitDiff is the bits a code reads past its zeros: the least shift
// taking count to sum, at most 15.
func bitDiff(sum, count int) int {
	n := 0
	if count < sum {
		for n <= 14 {
			n++
			if count<<n >= sum {
				break
			}
		}
	}
	return n
}

// put stores a decoded sample: v wrapped once into range, clipped.
func (b *fujiBlock) put(i, v, grad, code int) {
	c := b.coder
	if grad < 0 {
		v -= code
	} else {
		v += code
	}
	if v < 0 {
		v += c.totalValues
	} else if v > c.maxValue {
		v -= c.totalValues
	}
	b.buf[i] = uint16(min(max(v, 0), c.maxValue)) //nolint:gosec // clipped to the bits
}

// evenPrediction is an even position's neighbours' prediction (four
// times over) and gradient.
func (b *fujiBlock) evenPrediction(i int) (int, int) {
	w := b.lineWidth
	rb, rc, rd, rf := int(b.buf[i-2-w]), int(b.buf[i-3-w]), int(b.buf[i-1-w]), int(b.buf[i-4-2*w])
	dcb, dfb, ddb := abs(rc-rb), abs(rf-rb), abs(rd-rb)
	grad := b.coder.gradient(rb-rf, rc-rb)
	switch {
	case dcb > dfb && dcb > ddb:
		return rf + rd + 2*rb, grad
	case ddb > dcb && ddb > dfb:
		return rf + rc + 2*rb, grad
	}
	return rd + rc + 2*rb, grad
}

func abs(v int) int { return max(v, -v) }

func (b *fujiBlock) decodeEven(l fujiLine, pos int, grads *[fujiGradients]fujiGrad) error {
	i := b.at(l, pos)
	pred, grad := b.evenPrediction(i)
	code, err := b.code(&grads[abs(grad)])
	if err != nil {
		return err
	}
	b.put(i, pred>>2, grad, code)
	return nil
}

func (b *fujiBlock) interpolateEven(l fujiLine, pos int) {
	i := b.at(l, pos)
	pred, _ := b.evenPrediction(i)
	b.buf[i] = uint16(pred >> 2) //nolint:gosec // a mean of samples
}

func (b *fujiBlock) decodeOdd(l fujiLine, pos int, grads *[fujiGradients]fujiGrad) error {
	w := b.lineWidth
	i := b.at(l, pos)
	ra, rb, rc, rd, rg := int(b.buf[i-1]), int(b.buf[i-2-w]), int(b.buf[i-3-w]), int(b.buf[i-1-w]), int(b.buf[i+1])
	grad := b.coder.gradient(rb-rc, rc-ra)
	pred := (ra + rg) >> 1
	if (rb > rc && rb > rd) || (rb < rc && rb < rd) {
		pred = (rg + ra + 2*rb) >> 2
	}
	code, err := b.code(&grads[abs(grad)])
	if err != nil {
		return err
	}
	b.put(i, pred, grad, code)
	return nil
}

func (b *fujiBlock) even1(l fujiLine, mode fujiEven, pos int, grads *[fujiGradients]fujiGrad) error {
	switch {
	case mode == fujiInterpolated,
		mode == fujiCodedUnless0 && pos&3 == 0,
		mode == fujiCodedUnless2 && pos&3 == 2:
		b.interpolateEven(l, pos)
		return nil
	}
	return b.decodeEven(l, pos, grads)
}

// extend copies each line of g's ends from the line before.
func (b *fujiBlock) extend(g fujiGroup) {
	w := b.lineWidth
	for l := g.first; l <= g.last; l++ {
		b.buf[b.at(l, -1)] = b.buf[b.at(l-1, 0)]
		b.buf[b.at(l, w)] = b.buf[b.at(l-1, w-1)]
	}
}

// line decodes a line of six rows through passes.
func (b *fujiBlock) line(passes *[6]fujiPass) error {
	w := b.lineWidth
	for _, p := range passes {
		even, odd := 0, 1
		for even < w || odd < w {
			if even < w {
				if err := b.even1(p.a, p.evenA, even, &b.even[p.grads]); err != nil {
					return err
				}
				if err := b.even1(p.b, p.evenB, even, &b.even[p.grads]); err != nil {
					return err
				}
				even += 2
			}
			if even > 8 {
				if err := b.decodeOdd(p.a, odd, &b.odd[p.grads]); err != nil {
					return err
				}
				if err := b.decodeOdd(p.b, odd, &b.odd[p.grads]); err != nil {
					return err
				}
				odd += 2
			}
		}
		b.extend(groupOf(p.a))
		b.extend(groupOf(p.b))
	}
	return nil
}

// carry carries a decoded line's last two lines of each colour to the
// next line's first two.
func (b *fujiBlock) carry() {
	stride := b.lineWidth + 2
	for _, m := range [6][2]fujiLine{{fujiR0, fujiR3}, {fujiR1, fujiR4}, {fujiG0, fujiG6}, {fujiG1, fujiG7}, {fujiB0, fujiB3}, {fujiB1, fujiB4}} {
		copy(b.buf[int(m[0])*stride:int(m[0]+1)*stride], b.buf[int(m[1])*stride:int(m[1]+1)*stride])
	}
}

// clearDecoded clears the decoded lines and sets each colour's first's
// ends from the line before.
func (b *fujiBlock) clearDecoded() {
	stride := b.lineWidth + 2
	for _, g := range []fujiGroup{fujiReds, fujiGreens, fujiBlues} {
		clear(b.buf[int(g.first)*stride : int(g.last+1)*stride])
		b.buf[b.at(g.first, -1)] = b.buf[b.at(g.first-1, 0)]
		b.buf[b.at(g.first, b.lineWidth)] = b.buf[b.at(g.first-1, b.lineWidth-1)]
	}
}

// fujiLayout is how a decoded line's buffers make a block's six rows:
// the colour of each pixel, and which position of its colour's line it
// is.
type fujiLayout interface {
	colourAt(x, row int) int
	index(x int) int
	passes() *[6]fujiPass
	lineWidth() int
}

// fujiBayer is a Bayer strip's layout, by its CFA pattern from the raw
// image's origin.
type fujiBayer struct{ c cfa }

func (f fujiBayer) colourAt(x, row int) int { return f.c.at(x, row) }
func (fujiBayer) index(x int) int           { return x >> 1 }
func (fujiBayer) passes() *[6]fujiPass      { return &fujiBayerPasses }
func (fujiBayer) lineWidth() int            { return fujiBlockWidth / 2 }

// fujiXTrans is an X-Trans strip's layout, by its 6x6 pattern from the
// raw image's origin (whose blocks begin at multiples of six columns):
// each six pixels of a row four positions of their colours' lines.
type fujiXTrans struct{ c cfa }

func (f fujiXTrans) colourAt(x, row int) int { return f.c.at(x, row) }
func (fujiXTrans) index(x int) int           { return ((x*2/3)&^1 | x%3&1) + x%3>>1 }
func (fujiXTrans) passes() *[6]fujiPass      { return &fujiXTransPasses }
func (fujiXTrans) lineWidth() int            { return fujiBlockWidth * 2 / 3 }

// fujiDecompress decodes a compressed strip of header h (its block
// sizes big-endian) into dst (h.w x h.h samples), its rows' pixels
// to lines' positions by layout, as LibRaw's fuji_compressed_load_raw
// does; its blocks spread over the background goroutines.
func fujiDecompress(dst []uint16, strip []byte, h fujiHeader, layout fujiLayout) error {
	if !h.lossless {
		return fmt.Errorf("%w: a lossy compressed Fujifilm raw image", ErrUnsupported)
	}
	sizesAt := fujiHeaderSize
	dataAt := sizesAt + ((4*h.blocks + 0xF) &^ 0xF)
	if dataAt > len(strip) {
		return fmt.Errorf("%w: a compressed strip of %d bytes for %d blocks", ErrDamaged, len(strip), h.blocks)
	}
	blocks := make([][]byte, h.blocks)
	at := dataAt
	for i := range blocks {
		size := int(binary.BigEndian.Uint32(strip[sizesAt+4*i:]))
		end := min(at+size, len(strip))
		blocks[i] = strip[min(at, end):end]
		at = end
	}
	coder := newFujiCoder(h.bits)
	errs := make([]error, h.blocks)
	parallel.Each(h.blocks, func() func(int) {
		return func(i int) {
			width := min(fujiBlockWidth, h.w-i*fujiBlockWidth)
			b := newFujiBlock(&coder, blocks[i], layout.lineWidth())
			for line := range h.lines {
				if err := b.line(layout.passes()); err != nil {
					errs[i] = fmt.Errorf("block %d, line %d: %w", i, line, err)
					return
				}
				b.carry()
				for row := range 6 {
					out := dst[(6*line+row)*h.w+i*fujiBlockWidth:]
					for x := range width {
						var l fujiLine
						switch layout.colourAt(x, row) {
						case 0:
							l = fujiR2 + fujiLine(row>>1)
						case 2:
							l = fujiB2 + fujiLine(row>>1)
						default:
							l = fujiG2 + fujiLine(row)
						}
						out[x] = b.buf[b.at(l, layout.index(x))]
					}
				}
				b.clearDecoded()
			}
		}
	})
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
