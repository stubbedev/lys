package imagedecodetest

import (
	"bytes"
	"encoding/binary"
	"image"

	"github.com/stubbedev/lys/lib/intconv"
)

// JP2Options are how JP2 writes a picture.
type JP2Options struct {
	// Levels are the wavelet decompositions, RCT the reversible colour
	// transform over the first three components.
	Levels int
	RCT    bool
	// Origin is where the picture lies on the reference grid, its tile
	// beginning at the grid's.
	Origin image.Point
	// Precision is the bits of each sample, 8 where zero.
	Precision int
	// Codestream writes the bare codestream, without the JP2 boxes the
	// rest describe.
	Codestream bool
	// Brand is the file type, "jp2 " where empty.
	Brand string
	// Colour is the enumerated colour space (16 sRGB, 17 greyscale, 18
	// sYCC, 12 CMYK), or 0 for an ICC profile (of four zero bytes).
	Colour int
	// Palette, where set, are the colours (each a row of one byte a
	// column) the one component indexes.
	Palette [][]byte
	// Channels, where set, are the channel definitions: each channel's
	// type (0 colour, 1 opacity) and association.
	Channels []JP2Channel
	// Profile, where set, is the ICC profile the colour specification
	// gives (method 2), in place of Colour.
	Profile []byte
}

// JP2Channel is a channel definition: its type and the colour it is
// associated with (0 the whole picture).
type JP2Channel struct{ Type, Assoc uint16 }

// JP2 is a JPEG 2000 file of components, each w x h unsigned samples
// row by row, losslessly coded (the 5/3 wavelet, no quantisation) in
// one tile, one layer and 64 x 64 code blocks.
func JP2(w, h int, components [][]int, o JP2Options) []byte {
	if o.Precision == 0 {
		o.Precision = 8
	}
	cs := codestream(w, h, components, o)
	if o.Codestream {
		return cs
	}
	if o.Brand == "" {
		o.Brand = "jp2 "
	}
	var out bytes.Buffer
	out.Write([]byte{0, 0, 0, 12, 'j', 'P', ' ', ' ', 0x0d, 0x0a, 0x87, 0x0a})
	out.Write(box("ftyp", []byte(o.Brand), []byte{0, 0, 0, 0}, []byte(o.Brand)))
	ihdr := binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](h))
	ihdr = binary.BigEndian.AppendUint32(ihdr, intconv.Must[uint32](w))
	ihdr = binary.BigEndian.AppendUint16(ihdr, intconv.Must[uint16](len(components)))
	ihdr = append(ihdr, intconv.Must[byte](o.Precision-1), 7, 0, 0)
	colr := []byte{2, 0, 0, 0, 0, 0, 0}
	switch {
	case o.Profile != nil:
		colr = append([]byte{2, 0, 0}, o.Profile...)
	case o.Colour != 0:
		colr = binary.BigEndian.AppendUint32([]byte{1, 0, 0}, intconv.Must[uint32](o.Colour))
	}
	header := [][]byte{box("ihdr", ihdr), box("colr", colr)}
	if o.Palette != nil {
		columns := len(o.Palette[0])
		pclr := binary.BigEndian.AppendUint16(nil, intconv.Must[uint16](len(o.Palette)))
		pclr = append(pclr, intconv.Must[byte](columns))
		for range columns {
			pclr = append(pclr, 7)
		}
		for _, row := range o.Palette {
			pclr = append(pclr, row...)
		}
		var cmap []byte
		for c := range columns {
			cmap = append(cmap, 0, 0, 1, intconv.Must[byte](c))
		}
		header = append(header, box("pclr", pclr), box("cmap", cmap))
	}
	if o.Channels != nil {
		cdef := binary.BigEndian.AppendUint16(nil, intconv.Must[uint16](len(o.Channels)))
		for i, c := range o.Channels {
			cdef = binary.BigEndian.AppendUint16(cdef, intconv.Must[uint16](i))
			cdef = binary.BigEndian.AppendUint16(cdef, c.Type)
			cdef = binary.BigEndian.AppendUint16(cdef, c.Assoc)
		}
		header = append(header, box("cdef", cdef))
	}
	out.Write(box("jp2h", header...))
	out.Write(box("jp2c", cs))
	return out.Bytes()
}

// band is a subband of coefficients: its kind, its origin in the
// subband's coordinates, and its size.
type band struct {
	kind         string
	x0, y0, w, h int
	coeff        []int
}

// codestream is the components' codestream (Annex A).
func codestream(w, h int, components [][]int, o JP2Options) []byte {
	be := binary.BigEndian
	planes := make([][]int, len(components))
	for c, comp := range components {
		planes[c] = make([]int, len(comp))
		for i, v := range comp {
			planes[c][i] = v - 1<<(o.Precision-1)
		}
	}
	if o.RCT {
		r, g, b := planes[0], planes[1], planes[2]
		for i := range r {
			r[i], g[i], b[i] = (r[i]+2*g[i]+b[i])>>2, b[i]-g[i], r[i]-g[i]
		}
	}
	const guard = 2
	var out []byte
	out = append(out, 0xff, 0x4f)
	siz := be.AppendUint16([]byte{0xff, 0x51}, intconv.Must[uint16](38+3*len(components)))
	siz = be.AppendUint16(siz, 0)
	ox, oy := o.Origin.X, o.Origin.Y
	for _, v := range []int{w + ox, h + oy, ox, oy, w + ox, h + oy, 0, 0} {
		siz = be.AppendUint32(siz, intconv.Must[uint32](v))
	}
	siz = be.AppendUint16(siz, intconv.Must[uint16](len(components)))
	for range components {
		siz = append(siz, intconv.Must[byte](o.Precision-1), 1, 1)
	}
	out = append(out, siz...)
	mct := byte(0)
	if o.RCT {
		mct = 1
	}
	out = append(out, 0xff, 0x52, 0, 12, 0, 0, 0, 1, mct, intconv.Must[byte](o.Levels), 4, 4, 0, 1)
	gains := map[string]int{"LL": 0, "HL": 1, "LH": 1, "HH": 2}
	resolutions := make([][][]band, len(components))
	for c, p := range planes {
		resolutions[c] = decompose(p, w, h, o.Levels, ox, oy)
	}
	qcd := []byte{guard << 5}
	for _, res := range resolutions[0] {
		for _, b := range res {
			qcd = append(qcd, intconv.Must[byte]((o.Precision+gains[b.kind])<<3))
		}
	}
	out = append(be.AppendUint16(append(out, 0xff, 0x5c), intconv.Must[uint16](2+len(qcd))), qcd...)
	var packets []byte
	for r := 0; r <= o.Levels; r++ {
		for c := range components {
			stuffed := &stuffing{}
			var bodies []byte
			var blocks []codedBlock
			for _, b := range resolutions[c][r] {
				blocks = append(blocks, codeBand(b, guard+o.Precision+gains[b.kind]-1)...)
			}
			any := false
			for _, b := range blocks {
				any = any || b.passes > 0
			}
			if !any {
				stuffed.put(1, 0)
			} else {
				stuffed.put(1, 1)
				at := 0
				for _, b := range resolutions[c][r] {
					n := len(blocksOf(b))
					packetHeader(stuffed, blocks[at:at+n], b)
					at += n
				}
				for _, b := range blocks {
					bodies = append(bodies, b.data...)
				}
			}
			packets = append(packets, stuffed.flush()...)
			packets = append(packets, bodies...)
		}
	}
	sot := []byte{0xff, 0x90, 0, 10, 0, 0}
	sot = be.AppendUint32(sot, intconv.Must[uint32](12+2+len(packets)))
	sot = append(sot, 0, 1)
	out = append(out, sot...)
	out = append(out, 0xff, 0x93)
	out = append(out, packets...)
	return append(out, 0xff, 0xd9)
}

// decompose is p's 5/3 wavelet subbands over levels, p's first sample
// at (x0, y0) of the reference grid: each resolution's bands, the
// lowest (LL) first, then each level's HL, LH and HH.
func decompose(p []int, w, h, levels, x0, y0 int) [][]band {
	cur := append([]int{}, p...)
	cw, ch := w, h
	var highs [][]band
	for range levels {
		for x := range cw {
			col := make([]int, ch)
			for y := range ch {
				col[y] = cur[y*w+x]
			}
			lift53(col, y0&1)
			for y := range ch {
				cur[y*w+x] = col[y]
			}
		}
		for y := range ch {
			lift53(cur[y*w:y*w+cw], x0&1)
		}
		lowX, lowY := (x0+cw+1)/2-(x0+1)/2, (y0+ch+1)/2-(y0+1)/2
		pick := func(kind string, high [2]bool) band {
			first, n := [2]int{x0 & 1, y0 & 1}, [2]int{lowX, lowY}
			origin := [2]int{(x0 + 1) / 2, (y0 + 1) / 2}
			for k, size := range [2]int{cw, ch} {
				if high[k] {
					first[k] ^= 1
					n[k] = size - n[k]
					origin[k] = [2]int{x0, y0}[k] / 2
				}
			}
			b := band{kind: kind, x0: origin[0], y0: origin[1], w: n[0], h: n[1], coeff: make([]int, n[0]*n[1])}
			for y := range b.h {
				for x := range b.w {
					b.coeff[y*b.w+x] = cur[(2*y+first[1])*w+2*x+first[0]]
				}
			}
			return b
		}
		highs = append([][]band{{pick("HL", [2]bool{true, false}), pick("LH", [2]bool{false, true}), pick("HH", [2]bool{true, true})}}, highs...)
		ll := pick("LL", [2]bool{})
		for y := range ll.h {
			copy(cur[y*w:y*w+ll.w], ll.coeff[y*ll.w:(y+1)*ll.w])
		}
		cw, ch, x0, y0 = ll.w, ll.h, ll.x0, ll.y0
	}
	ll := band{kind: "LL", x0: x0, y0: y0, w: cw, h: ch, coeff: make([]int, cw*ch)}
	for y := range ch {
		copy(ll.coeff[y*cw:], cur[y*w:y*w+cw])
	}
	return append([][]band{{ll}}, highs...)
}

// lift53 is the forward 5/3 lifting of F.4.8.2 in place, of a signal
// whose first sample's coordinate has parity first (an odd one high
// pass), extended symmetrically; a lone sample at an odd coordinate
// doubles.
func lift53(x []int, first int) {
	n := len(x)
	if n < 2 {
		if n == 1 && first == 1 {
			x[0] *= 2
		}
		return
	}
	at := func(i int) int {
		for i < 0 || i >= n {
			if i < 0 {
				i = -i
			}
			if i >= n {
				i = 2*(n-1) - i
			}
		}
		return x[i]
	}
	for i := 1 - first; i < n; i += 2 {
		x[i] -= (at(i-1) + at(i+1)) >> 1
	}
	for i := first; i < n; i += 2 {
		x[i] += (at(i-1) + at(i+1) + 2) >> 2
	}
}

// codedBlock is a code block coded: its zero bit planes, its passes and
// their bytes.
type codedBlock struct {
	zero, passes int
	data         []byte
}

// blocksOf are b's code blocks, on the 64 x 64 grid of the subband's
// coordinates, row by row: each its origin within b and its size.
func blocksOf(b band) [][4]int {
	var out [][4]int
	for y := b.y0 &^ 63; y < b.y0+b.h; y += 64 {
		for x := b.x0 &^ 63; x < b.x0+b.w; x += 64 {
			bx, by := max(x, b.x0), max(y, b.y0)
			out = append(out, [4]int{bx - b.x0, by - b.y0, min(x+64, b.x0+b.w) - bx, min(y+64, b.y0+b.h) - by})
		}
	}
	return out
}

// codeBand codes each of b's code blocks, of mb magnitude bit planes.
func codeBand(b band, mb int) []codedBlock {
	var out []codedBlock
	for _, r := range blocksOf(b) {
		c := make([]int, r[2]*r[3])
		for y := range r[3] {
			copy(c[y*r[2]:], b.coeff[(r[1]+y)*b.w+r[0]:(r[1]+y)*b.w+r[0]+r[2]])
		}
		out = append(out, codeBlock(c, r[2], r[3], b.kind, mb))
	}
	return out
}

// The labels of significance (Table D-1), indexed by the packed
// neighbour counts 0dddvvhh, as the decoder indexes them.
var (
	llLabels = [...]uint8{
		0, 5, 8, 0, 3, 7, 8, 0, 4, 7, 8, 0, 0, 0, 0, 0, 1, 6, 8, 0, 3, 7, 8, 0, 4,
		7, 8, 0, 0, 0, 0, 0, 2, 6, 8, 0, 3, 7, 8, 0, 4, 7, 8, 0, 0, 0, 0, 0, 2, 6,
		8, 0, 3, 7, 8, 0, 4, 7, 8, 0, 0, 0, 0, 0, 2, 6, 8, 0, 3, 7, 8, 0, 4, 7, 8,
	}
	hlLabels = [...]uint8{
		0, 3, 4, 0, 5, 7, 7, 0, 8, 8, 8, 0, 0, 0, 0, 0, 1, 3, 4, 0, 6, 7, 7, 0, 8,
		8, 8, 0, 0, 0, 0, 0, 2, 3, 4, 0, 6, 7, 7, 0, 8, 8, 8, 0, 0, 0, 0, 0, 2, 3,
		4, 0, 6, 7, 7, 0, 8, 8, 8, 0, 0, 0, 0, 0, 2, 3, 4, 0, 6, 7, 7, 0, 8, 8, 8,
	}
	hhLabels = [...]uint8{
		0, 1, 2, 0, 1, 2, 2, 0, 2, 2, 2, 0, 0, 0, 0, 0, 3, 4, 5, 0, 4, 5, 5, 0, 5,
		5, 5, 0, 0, 0, 0, 0, 6, 7, 7, 0, 7, 7, 7, 0, 7, 7, 7, 0, 0, 0, 0, 0, 8, 8,
		8, 0, 8, 8, 8, 0, 8, 8, 8, 0, 0, 0, 0, 0, 8, 8, 8, 0, 8, 8, 8, 0, 8, 8, 8,
	}
)

// The contexts past significance's and sign's (D.3).
const (
	refineContext  = 14
	uniformContext = 17
	runContext     = 18
)

// blockCoder codes a code block's bit planes (Annex D), its state that
// of a decoder reading it.
type blockCoder struct {
	w, h      int
	c         []int
	labels    []uint8
	neighbors []uint8
	signif    []bool
	processed []bool
	first     []bool
	mq        *mqEncoder
}

// codeBlock codes the w x h coefficients c of a kind of subband, of mb
// bit planes: a cleanup pass over the top plane, then significance,
// refinement and cleanup over each below it, in one MQ codeword.
func codeBlock(c []int, w, h int, kind string, mb int) codedBlock {
	top := 0
	for _, v := range c {
		for abs(v) >= 1<<top {
			top++
		}
	}
	if top == 0 {
		return codedBlock{}
	}
	labels := llLabels[:]
	switch kind {
	case "HL":
		labels = hlLabels[:]
	case "HH":
		labels = hhLabels[:]
	}
	b := &blockCoder{w: w, h: h, c: c, labels: labels, neighbors: make([]uint8, w*h), signif: make([]bool, w*h), processed: make([]bool, w*h), first: make([]bool, w*h), mq: newMQEncoder()}
	passes := 0
	for p := top - 1; p >= 0; p-- {
		if p != top-1 {
			b.significance(p)
			b.refinement(p)
			passes += 2
		}
		b.cleanup(p)
		passes++
	}
	return codedBlock{zero: mb - top, passes: passes, data: b.mq.flush()}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// bit is coefficient i's bit at plane p.
func (b *blockCoder) bit(i, p int) int { return abs(b.c[i]) >> p & 1 }

// becomes marks coefficient i, at row and column, significant, its sign
// coded.
func (b *blockCoder) becomes(row, col, i int) {
	b.sign(row, col, i)
	b.signif[i] = true
	b.first[i] = true
	left, right := col > 0, col+1 < b.w
	for _, r := range []int{row - 1, row + 1} {
		if r < 0 || r >= b.h {
			continue
		}
		k := i + (r-row)*b.w
		if left {
			b.neighbors[k-1] += 0x10
		}
		if right {
			b.neighbors[k+1] += 0x10
		}
		b.neighbors[k] += 0x04
	}
	if left {
		b.neighbors[i-1]++
	}
	if right {
		b.neighbors[i+1]++
	}
	b.neighbors[i] |= 0x80
}

// sign codes coefficient i's sign in its context (D.3.2).
func (b *blockCoder) sign(row, col, i int) {
	neg := func(k int) int {
		if b.c[k] < 0 {
			return 1
		}
		return 0
	}
	contribution := func(lo, hi bool, kl, kh int) int {
		switch {
		case hi && lo:
			return 1 - neg(kh) - neg(kl)
		case hi:
			return 1 - 2*neg(kh)
		case lo:
			return 1 - 2*neg(kl)
		}
		return 0
	}
	horizontal := contribution(col > 0 && b.signif[i-1], col+1 < b.w && b.signif[i+1], i-1, i+1)
	vertical := contribution(row > 0 && b.signif[i-b.w], row+1 < b.h && b.signif[i+b.w], i-b.w, i+b.w)
	v := 3*horizontal + vertical
	if v >= 0 {
		b.mq.encode(9+v, neg(i))
		return
	}
	b.mq.encode(9-v, neg(i)^1)
}

func (b *blockCoder) significance(p int) {
	for y0 := 0; y0 < b.h; y0 += 4 {
		for x := range b.w {
			for y := y0; y < min(y0+4, b.h); y++ {
				i := y*b.w + x
				b.processed[i] = false
				if b.signif[i] || b.neighbors[i] == 0 {
					continue
				}
				bit := b.bit(i, p)
				b.mq.encode(int(b.labels[b.neighbors[i]]), bit)
				if bit != 0 {
					b.becomes(y, x, i)
				}
				b.processed[i] = true
			}
		}
	}
}

func (b *blockCoder) refinement(p int) {
	for y0 := 0; y0 < b.h; y0 += 4 {
		for x := range b.w {
			for y := y0; y < min(y0+4, b.h); y++ {
				i := y*b.w + x
				if !b.signif[i] || b.processed[i] {
					continue
				}
				label := refineContext + 2
				if b.first[i] {
					b.first[i] = false
					label = refineContext
					if b.neighbors[i]&127 == 0 {
						label = refineContext + 1
					}
				}
				b.mq.encode(label, b.bit(i, p))
				b.processed[i] = true
			}
		}
	}
}

func (b *blockCoder) cleanup(p int) {
	for y0 := 0; y0 < b.h; y0 += 4 {
		for x := range b.w {
			y := y0
			if y0+3 < b.h {
				empty := true
				for k := range 4 {
					i := (y0+k)*b.w + x
					empty = empty && !b.processed[i] && !b.first[i] && b.neighbors[i] == 0
				}
				if empty {
					run := 4
					for k := range 4 {
						if b.bit((y0+k)*b.w+x, p) != 0 {
							run = k
							break
						}
					}
					if run == 4 {
						b.mq.encode(runContext, 0)
						continue
					}
					b.mq.encode(runContext, 1)
					b.mq.encode(uniformContext, run>>1)
					b.mq.encode(uniformContext, run&1)
					b.becomes(y0+run, x, (y0+run)*b.w+x)
					y = y0 + run + 1
				}
			}
			for ; y < min(y0+4, b.h); y++ {
				i := y*b.w + x
				if b.signif[i] || b.processed[i] {
					continue
				}
				bit := b.bit(i, p)
				b.mq.encode(int(b.labels[b.neighbors[i]]), bit)
				if bit != 0 {
					b.becomes(y, x, i)
				}
			}
		}
	}
}

// packetHeader writes the header of the code blocks of b in one packet
// of the only layer (B.10): each one's inclusion and zero bit planes as
// tag trees, its passes and its length.
func packetHeader(w *stuffing, blocks []codedBlock, b band) {
	cols := (b.x0+b.w+63)/64 - b.x0/64
	rows := (b.y0+b.h+63)/64 - b.y0/64
	inclusion := make([]int, len(blocks))
	zero := make([]int, len(blocks))
	for i, c := range blocks {
		zero[i] = c.zero
		if c.passes == 0 {
			inclusion[i] = 1
		}
	}
	incl, zbp := newTagTree(cols, rows, inclusion), newTagTree(cols, rows, zero)
	for i, c := range blocks {
		incl.encode(w, i%cols, i/cols, 1)
		if c.passes == 0 {
			continue
		}
		zbp.encode(w, i%cols, i/cols, 1<<30)
		switch n := c.passes; {
		case n == 1:
			w.put(1, 0)
		case n == 2:
			w.put(2, 2)
		case n <= 5:
			w.put(2, 3)
			w.put(2, intconv.Must[uint64](n-3))
		case n <= 36:
			w.put(4, 15)
			w.put(5, intconv.Must[uint64](n-6))
		default:
			w.put(9, 511)
			w.put(7, intconv.Must[uint64](n-37))
		}
		bits := 0
		for 1<<(bits+1) <= c.passes {
			bits++
		}
		lblock := 3
		for len(c.data) >= 1<<(lblock+bits) {
			w.put(1, 1)
			lblock++
		}
		w.put(1, 0)
		w.put(lblock+bits, intconv.Must[uint64](len(c.data)))
	}
}

// tagTree is a tag tree (B.10.2) over the values of a grid, as far as
// it has been written.
type tagTree struct {
	levels []tagLevel
}

type tagLevel struct {
	w, h         int
	value, state []int
	known        []bool
}

func newTagTree(w, h int, leaves []int) *tagTree {
	t := &tagTree{}
	vals := leaves
	for {
		t.levels = append(t.levels, tagLevel{w: w, h: h, value: vals, state: make([]int, w*h), known: make([]bool, w*h)})
		if w == 1 && h == 1 {
			break
		}
		nw, nh := (w+1)/2, (h+1)/2
		next := make([]int, nw*nh)
		for i := range next {
			next[i] = 1 << 30
		}
		for y := range h {
			for x := range w {
				k := y/2*nw + x/2
				next[k] = min(next[k], vals[y*w+x])
			}
		}
		w, h, vals = nw, nh, next
	}
	return t
}

// encode writes the leaf at (x, y) up to threshold, root first.
func (t *tagTree) encode(out *stuffing, x, y, threshold int) {
	path := make([]int, len(t.levels))
	for l := range t.levels {
		path[l] = y*t.levels[l].w + x
		x, y = x>>1, y>>1
	}
	lo := 0
	for l := len(t.levels) - 1; l >= 0; l-- {
		lv := &t.levels[l]
		i := path[l]
		lv.state[i] = max(lv.state[i], lo)
		for !lv.known[i] && lv.state[i] < threshold {
			if lv.state[i] == lv.value[i] {
				out.put(1, 1)
				lv.known[i] = true
			} else {
				out.put(1, 0)
				lv.state[i]++
			}
		}
		lo = lv.state[i]
		if !lv.known[i] {
			return
		}
	}
}

// stuffing writes bits as a packet header does: after a 0xff byte, the
// next holds seven.
type stuffing struct {
	cur uint64
	n   int
	out []byte
}

func (s *stuffing) put(n int, v uint64) {
	for k := n - 1; k >= 0; k-- {
		s.cur = s.cur<<1 | v>>k&1
		s.n++
		room := 8
		if len(s.out) > 0 && s.out[len(s.out)-1] == 0xff {
			room = 7
		}
		if s.n == room {
			s.out = append(s.out, intconv.Must[byte](s.cur))
			s.cur, s.n = 0, 0
		}
	}
}

// flush pads the last byte with zeros, and a byte after a last 0xff.
func (s *stuffing) flush() []byte {
	if s.n > 0 {
		room := 8
		if len(s.out) > 0 && s.out[len(s.out)-1] == 0xff {
			room = 7
		}
		s.out = append(s.out, intconv.Must[byte](s.cur<<(room-s.n)))
	}
	if len(s.out) > 0 && s.out[len(s.out)-1] == 0xff {
		s.out = append(s.out, 0)
	}
	return s.out
}

// mqState is a row of the MQ coder's probability table (Table C.2).
type mqState struct {
	qe          uint32
	nmps, nlps  int
	switchSense bool
}

var mqTable = [...]mqState{
	{0x5601, 1, 1, true},
	{0x3401, 2, 6, false},
	{0x1801, 3, 9, false},
	{0x0ac1, 4, 12, false},
	{0x0521, 5, 29, false},
	{0x0221, 38, 33, false},
	{0x5601, 7, 6, true},
	{0x5401, 8, 14, false},
	{0x4801, 9, 14, false},
	{0x3801, 10, 14, false},
	{0x3001, 11, 17, false},
	{0x2401, 12, 18, false},
	{0x1c01, 13, 20, false},
	{0x1601, 29, 21, false},
	{0x5601, 15, 14, true},
	{0x5401, 16, 14, false},
	{0x5101, 17, 15, false},
	{0x4801, 18, 16, false},
	{0x3801, 19, 17, false},
	{0x3401, 20, 18, false},
	{0x3001, 21, 19, false},
	{0x2801, 22, 19, false},
	{0x2401, 23, 20, false},
	{0x2201, 24, 21, false},
	{0x1c01, 25, 22, false},
	{0x1801, 26, 23, false},
	{0x1601, 27, 24, false},
	{0x1401, 28, 25, false},
	{0x1201, 29, 26, false},
	{0x1101, 30, 27, false},
	{0x0ac1, 31, 28, false},
	{0x09c1, 32, 29, false},
	{0x08a1, 33, 30, false},
	{0x0521, 34, 31, false},
	{0x0441, 35, 32, false},
	{0x02a1, 36, 33, false},
	{0x0221, 37, 34, false},
	{0x0141, 38, 35, false},
	{0x0111, 39, 36, false},
	{0x0085, 40, 37, false},
	{0x0049, 41, 38, false},
	{0x0025, 42, 39, false},
	{0x0015, 43, 40, false},
	{0x0009, 44, 41, false},
	{0x0005, 45, 42, false},
	{0x0001, 45, 43, false},
	{0x5601, 46, 46, false},
}

// mqEncoder is the MQ arithmetic coder (C.2), its contexts set as a
// code block's begin (state 4 for the first, 46 for the uniform, 3 for
// the run-length).
type mqEncoder struct {
	a, c  uint32
	ct    int
	out   []byte
	state [19]int
	mps   [19]int
}

func newMQEncoder() *mqEncoder {
	e := &mqEncoder{a: 0x8000, ct: 12, out: []byte{0}}
	e.state[0], e.state[uniformContext], e.state[runContext] = 4, 46, 3
	return e
}

func (e *mqEncoder) encode(cx, d int) {
	s := mqTable[e.state[cx]]
	e.a -= s.qe
	if d == e.mps[cx] {
		if e.a&0x8000 != 0 {
			e.c += s.qe
			return
		}
		if e.a < s.qe {
			e.a = s.qe
		} else {
			e.c += s.qe
		}
		e.state[cx] = s.nmps
	} else {
		if e.a < s.qe {
			e.c += s.qe
		} else {
			e.a = s.qe
		}
		if s.switchSense {
			e.mps[cx] = 1 - e.mps[cx]
		}
		e.state[cx] = s.nlps
	}
	for e.a&0x8000 == 0 {
		e.a <<= 1
		e.c <<= 1
		e.ct--
		if e.ct == 0 {
			e.byteOut()
		}
	}
}

func (e *mqEncoder) byteOut() {
	last := len(e.out) - 1
	if e.out[last] == 0xff {
		e.out = append(e.out, intconv.Must[byte](e.c>>20))
		e.c &= 0xfffff
		e.ct = 7
		return
	}
	if e.c < 0x8000000 {
		e.out = append(e.out, intconv.Must[byte](e.c>>19&0xff))
		e.c &= 0x7ffff
		e.ct = 8
		return
	}
	e.out[last]++
	if e.out[last] == 0xff {
		e.c &= 0x7ffffff
		e.out = append(e.out, intconv.Must[byte](e.c>>20))
		e.c &= 0xfffff
		e.ct = 7
		return
	}
	e.out = append(e.out, intconv.Must[byte](e.c>>19&0xff))
	e.c &= 0x7ffff
	e.ct = 8
}

// flush ends the codeword (C.2.9), its first byte the coder's dummy
// one dropped, and a last 0xff with it.
func (e *mqEncoder) flush() []byte {
	temp := e.c + e.a
	e.c |= 0xffff
	if e.c >= temp {
		e.c -= 0x8000
	}
	e.c <<= e.ct
	e.byteOut()
	e.c <<= e.ct
	e.byteOut()
	out := e.out[1:]
	if len(out) > 0 && out[len(out)-1] == 0xff {
		out = out[:len(out)-1]
	}
	return out
}
