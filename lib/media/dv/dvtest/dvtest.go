// Package dvtest encodes DV frames for tests, from the encoder's side
// of ITU-R BT.1618-1: each block through the DCT and weighting the
// recommendation defines, classed, quantized by one QNO a video segment
// fits at, coded in the variable-length code and spread over the
// segment's compressed macroblocks in the three passes of § 2.6. Its
// tables are written out apart from the decoder's, the codewords built
// from Table 24's lengths, so the decoder's are checked against them.
package dvtest

import (
	"fmt"
	"image"
	"math"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// Options are how a frame is coded.
type Options struct {
	// Mode248 codes every block of a DV25 or DVCPRO50 frame in the
	// 2-4-8 DCT, rather than 8-8.
	Mode248 bool
	// FieldDCT codes every DVCPRO HD macroblock with vertical pairs of
	// blocks in the 8-8-field-DCT mode, rather than frame.
	FieldDCT bool
	// Error flags the first compressed macroblock of the frame's first
	// video segment as holding an error (STA 0111).
	Error bool
	// Hz50 codes a 960x720 picture as 720/50p, rather than 720/60p.
	Hz50 bool
	// Lines1035 signals a 1280x1080 picture as 1035/60i, rather than
	// 1080/60i.
	Lines1035 bool
	// SecondFrame codes a 720-line picture in DIF channels 2 and 3, as
	// the second video frame of its DIF frame, rather than 0 and 1.
	SecondFrame bool
	// Output is the order the video frames of a 720-line DIF frame are
	// output in, which its VAUX source control pack signals.
	Output Output
	// Display is the display aspect a DV25 or DVCPRO50 frame's VAUX
	// source control pack states.
	Display Display
}

// Display is the DISP field of a DV25 or DVCPRO50 frame's VAUX source
// control pack: DisplayUnstated writes no pack.
type Display uint8

// The displays: none stated, 4:3, and full-format 16:9.
const (
	DisplayUnstated Display = iota
	Display4x3
	Display16x9
)

// The DISP field's 16:9 of SMPTE 314M and of IEC 61834, which a frame of
// APT 0 follows, and the source pack's signal type of DVCPRO50.
const (
	disp16x9SMPTE314 = 0x02
	disp16x9IEC61834 = 0x07
	stype50Mbps      = 0x04
)

// Output is SMPTE 370M Table 17's output of a 720-line DIF frame's two
// video frames.
type Output uint8

// The outputs: the frames in order, reversed, or one of them twice.
const (
	OutputInOrder Output = iota
	OutputReversed
	OutputFirstTwice
	OutputSecondTwice
)

const (
	blockBytes     = 80
	sequenceBlocks = 150
	width          = 720
	coefficients   = 64
	segmentMBs     = 5
	superblockMBs  = 27
)

type system struct {
	lines, sequences int
	dsf              byte
}

var (
	system525 = system{lines: 480, sequences: 10}
	system625 = system{lines: 576, sequences: 12, dsf: 0x80}
)

// Encode codes p, 720 wide and 480 or 576 lines tall, as one frame:
// DV25 for 4:1:1 and (at 625 lines) 4:2:0, DVCPRO50 for 4:2:2.
//
// A 1280x1080 or 1440x1080 picture codes as DVCPRO HD at 1080/60i or
// 1080/50i, and a 960x720 one as one video frame of 720/60p or 720/50p,
// all 4:2:2.
func Encode(p *image.YCbCr, o Options) ([]byte, error) {
	if p.Rect.Min != (image.Point{}) {
		return nil, fmt.Errorf("dvtest: a picture of %v", p.Rect)
	}
	if hd, ok := hdSystemOf(p.Rect.Size(), o); ok {
		return encodeHD(p, o, hd)
	}
	if p.Rect.Dx() != width {
		return nil, fmt.Errorf("dvtest: a picture of %v", p.Rect)
	}
	var sys system
	switch p.Rect.Dy() {
	case system525.lines:
		sys = system525
	case system625.lines:
		sys = system625
	default:
		return nil, fmt.Errorf("dvtest: %d lines", p.Rect.Dy())
	}
	channels := 1
	switch p.SubsampleRatio {
	case image.YCbCrSubsampleRatio411:
	case image.YCbCrSubsampleRatio420:
		if sys != system625 {
			return nil, fmt.Errorf("dvtest: 4:2:0 at %d lines", sys.lines)
		}
	case image.YCbCrSubsampleRatio422:
		channels = 2
	default:
		return nil, fmt.Errorf("dvtest: sampling %v", p.SubsampleRatio)
	}
	e := encoder{p: p, o: o, sys: sys, channels: channels}
	return e.frame(), nil
}

type encoder struct {
	p        *image.YCbCr
	o        Options
	sys      system
	channels int
	out      []byte
}

func (e *encoder) frame() []byte {
	e.out = make([]byte, e.channels*e.sys.sequences*sequenceBlocks*blockBytes)
	for c := range e.channels {
		for s := range e.sys.sequences {
			e.sequence(c, s)
		}
	}
	return e.out
}

// The section types of BT.1618-1 Table 2.
const (
	sectionHeader  = 0
	sectionSubcode = 1
	sectionVAUX    = 2
	sectionAudio   = 3
	sectionVideo   = 4
)

func (e *encoder) sequence(c, s int) {
	apt := byte(1)
	if e.p.SubsampleRatio == image.YCbCrSubsampleRatio420 {
		apt = 0
	}
	vaux, video := writeSequence(e.out, e.sys.sequences, c, c, s, e.sys.dsf, apt)
	if e.o.Display != DisplayUnstated {
		var disp byte
		switch {
		case e.o.Display == Display16x9 && apt == 0:
			disp = disp16x9IEC61834
		case e.o.Display == Display16x9:
			disp = disp16x9SMPTE314
		}
		stype := byte(0)
		if e.channels == 2 {
			stype = stype50Mbps
		}
		writePacks(vaux, s, []byte{0x60, 0xff, 0xff, 0xc0 | e.sys.dsf>>2 | stype, 0xff}, []byte{0x61, 0x3f, 0xc8 | disp, 0xfc, 0xff})
	}
	for k := range superblockMBs {
		e.segment(c, s, k, video[k*segmentMBs:(k+1)*segmentMBs])
	}
}

// writeSequence writes the blocks of DIF sequence s of channel c, the
// index-th of out, which has sequences a channel, and returns its VAUX
// and video blocks. The DIF channel number is coded by FSC and FSP as
// SMPTE 370M Table 5 has it, FSP set for SMPTE 314M's two channels.
func writeSequence(out []byte, sequences, index, c, s int, dsf, apt byte) (vaux, video [][]byte) {
	base := (index*sequences + s) * sequenceBlocks
	fsp := 0
	if c < 2 {
		fsp = 1
	}
	block := func(i, section, number int) []byte {
		b := out[(base+i)*blockBytes : (base+i+1)*blockBytes]
		b[0] = intconv.Must[byte](section<<5 | 0x1f)
		b[1] = intconv.Must[byte](s<<4 | c%2<<3 | fsp<<2 | 0x03)
		b[2] = intconv.Must[byte](number)
		for j := 3; j < blockBytes; j++ {
			b[j] = 0xff
		}
		return b
	}
	h := block(0, sectionHeader, 0)
	h[3] = dsf | 0x3f
	h[4] = 0xf8 | apt
	h[5], h[6], h[7] = 0x78|apt, 0x78|apt, 0x78|apt
	block(1, sectionSubcode, 0)
	block(2, sectionSubcode, 1)
	for i := range 3 {
		vaux = append(vaux, block(3+i, sectionVAUX, i))
	}
	video = make([][]byte, 0, segmentMBs*superblockMBs)
	for a := range 9 {
		block(6+a*16, sectionAudio, a)
		for v := range 15 {
			video = append(video, block(6+a*16+1+v, sectionVideo, a*15+v))
		}
	}
	return vaux, video
}

// writePacks writes packs to the VAUX blocks of DIF sequence s from
// the pack BT.1618-1 places the source pack at: 39 in an even sequence,
// 0 in an odd one.
func writePacks(vaux [][]byte, s int, packs ...[]byte) {
	first := 39
	if s%2 == 1 {
		first = 0
	}
	for i, data := range packs {
		n := first + i
		copy(vaux[n/15][3+n%15*5:], data)
	}
}

// The super block rows and columns of a video segment's macroblocks, in
// DIF block order (BT.1618-1 § 2.1.6 and Table 19).
var (
	rowOffsets = [segmentMBs]int{2, 6, 8, 0, 4}
	columns    = [segmentMBs]int{2, 1, 3, 0, 4}
)

func (e *encoder) segment(c, s, k int, cms [][]byte) {
	mbs := make([][]sampled, segmentMBs)
	for q := range segmentMBs {
		row := e.channels*((s+rowOffsets[q])%e.sys.sequences) + c
		mbs[q] = e.macroblock(row, columns[q], k)
	}
	capacity := 0
	for _, a := range e.areas() {
		capacity += a.bits + a.extra
	}
	capacity *= segmentMBs
	qno := 15
	var blocks [][][]byte
	for ; qno >= 0; qno-- {
		blocks = make([][][]byte, segmentMBs)
		total := 0
		for q, mb := range mbs {
			for _, b := range mb {
				cb := b.code(qno)
				blocks[q] = append(blocks[q], cb)
				total += len(cb)
			}
		}
		if total <= capacity || qno == 0 {
			break
		}
	}
	sta := byte(0)
	if e.o.Error && c == 0 && s == 0 && k == 0 {
		sta = 0b0111
	}
	distribute(cms, blocks, e.areas())
	for q, cm := range cms {
		cm[3] = sta<<4 | byte(qno)
		if q == 0 {
			sta = 0
		}
	}
}

type areaSpec struct {
	start, bits       int
	extraStart, extra int
}

// The compressed data areas of BT.1618-1 Figs 29 and 30, in bits from
// the DIF block's start.
func (e *encoder) areas() []areaSpec {
	if e.channels == 2 {
		return []areaSpec{{start: 32, bits: 112, extraStart: 160, extra: 96}, {start: 256, bits: 112, extraStart: 384, extra: 96}, {start: 480, bits: 80}, {start: 560, bits: 80}}
	}
	return []areaSpec{{start: 32, bits: 112}, {start: 144, bits: 112}, {start: 256, bits: 112}, {start: 368, bits: 112}, {start: 480, bits: 80}, {start: 560, bits: 80}}
}

type region struct {
	cm         []byte
	start, end int
	used       int
}

func (r *region) put(bits []byte) []byte {
	n := min(len(bits), r.end-r.start-r.used)
	for i, b := range bits[:n] {
		at := r.start + r.used + i
		mask := byte(0x80) >> (at & 7)
		if b == 0 {
			r.cm[at>>3] &^= mask
		} else {
			r.cm[at>>3] |= mask
		}
	}
	r.used += n
	return bits[n:]
}

func distribute(cms [][]byte, coded [][][]byte, specs []areaSpec) {
	own := make([][]region, len(cms))
	spare := make([][]*region, len(cms))
	var overflow [][]byte
	for q, cm := range cms {
		own[q] = make([]region, len(specs))
		var rest []byte
		for l, a := range specs {
			own[q][l] = region{cm: cm, start: a.start, end: a.start + a.bits}
			rest = append(rest, own[q][l].put(coded[q][l])...)
		}
		for l, a := range specs {
			spare[q] = append(spare[q], &own[q][l])
			if a.extra > 0 {
				spare[q] = append(spare[q], &region{cm: cm, start: a.extraStart, end: a.extraStart + a.extra})
			}
		}
		overflow = append(overflow, rest)
	}
	var segment []byte
	for q := range cms {
		rest := overflow[q]
		for _, r := range spare[q] {
			rest = r.put(rest)
		}
		segment = append(segment, rest...)
	}
	for q := range cms {
		for _, r := range spare[q] {
			segment = r.put(segment)
		}
	}
}

type plane uint8

const (
	planeY plane = iota
	planeCb
	planeCr
)

type sampled struct {
	plane    plane
	samples  [coefficients]float64
	mode248  bool
	weighted [coefficients]int
}

// The macroblock orders in a super block of BT.1618-1 Fig. 25 (4:2:2,
// and the 4:2:0 of US 5,585,930 Fig. 11) and Fig. 26 (4:1:1), by row
// and column of macroblock; -1 where the super block has none.
var (
	order3x9 = [3][9]int{
		{0, 5, 6, 11, 12, 17, 18, 23, 24},
		{1, 4, 7, 10, 13, 16, 19, 22, 25},
		{2, 3, 8, 9, 14, 15, 20, 21, 26},
	}
	order411Even = [6][5]int{
		{0, 11, 12, 23, 24},
		{1, 10, 13, 22, 25},
		{2, 9, 14, 21, 26},
		{3, 8, 15, 20, -1},
		{4, 7, 16, 19, -1},
		{5, 6, 17, 18, -1},
	}
	order411Odd = [6][5]int{
		{-1, 8, 9, 20, 21},
		{-1, 7, 10, 19, 22},
		{-1, 6, 11, 18, 23},
		{0, 5, 12, 17, 24},
		{1, 4, 13, 16, 25},
		{2, 3, 14, 15, 26},
	}
	firstColumn411 = [5]int{0, 4, 9, 13, 18}
)

type kind uint8

const (
	kind411 kind = iota
	kind411Edge
	kind420
	kind422
)

func (e *encoder) corner(row, col, k int) (x, y int, kd kind) {
	switch e.p.SubsampleRatio {
	case image.YCbCrSubsampleRatio411:
		grid := order411Even
		if col%2 == 1 {
			grid = order411Odd
		}
		for r, cells := range grid {
			for c, n := range cells {
				if n != k {
					continue
				}
				if col == 4 && c == 4 {
					return width - 16, row*48 + (k-24)*16, kind411Edge
				}
				return (firstColumn411[col] + c) * 32, row*48 + r*8, kind411
			}
		}
	case image.YCbCrSubsampleRatio420:
		x, y = find3x9(k)
		return col*144 + x*16, (row*3 + y) * 16, kind420
	}
	x, y = find3x9(k)
	return col*144 + x*16, (row*3 + y) * 8, kind422
}

func find3x9(k int) (int, int) {
	for r, cells := range order3x9 {
		for c, n := range cells {
			if n == k {
				return c, r
			}
		}
	}
	panic(fmt.Sprintf("dvtest: macroblock %d", k))
}

func (e *encoder) macroblock(row, col, k int) []sampled {
	x, y, kd := e.corner(row, col, k)
	p := e.p
	luma := func(dx, dy int) sampled {
		return e.block(planeY, p.Y, p.YStride, x+dx, y+dy, false)
	}
	chroma := func(cx, cy int, folded bool) []sampled {
		return []sampled{e.block(planeCr, p.Cr, p.CStride, cx, cy, folded), e.block(planeCb, p.Cb, p.CStride, cx, cy, folded)}
	}
	switch kd {
	case kind411:
		return append([]sampled{luma(0, 0), luma(8, 0), luma(16, 0), luma(24, 0)}, chroma(x/4, y, false)...)
	case kind411Edge:
		return append([]sampled{luma(0, 0), luma(8, 0), luma(0, 8), luma(8, 8)}, chroma(x/4, y, true)...)
	case kind420:
		return append([]sampled{luma(0, 0), luma(8, 0), luma(0, 8), luma(8, 8)}, chroma(x/2, y/2, false)...)
	}
	return append([]sampled{luma(0, 0), luma(8, 0)}, chroma(x/2, y, false)...)
}

func (e *encoder) block(pl plane, pix []byte, stride, x, y int, folded bool) sampled {
	b := sampled{plane: pl, mode248: e.o.Mode248}
	for row := range 8 {
		for col := range 8 {
			px, py := x+col, y+row
			if folded && col >= 4 {
				px, py = x+col-4, y+row+8
			}
			b.samples[row*8+col] = float64(pix[py*stride+px]) - 128
		}
	}
	c := b.transform()
	for i := range coefficients {
		v := int(math.Round(c[i] * weight(i%8, i/8, b.mode248)))
		b.weighted[i] = max(-511, min(511, v))
	}
	return b
}

var (
	basis16 = basisTable(16, 8)
	basis8  = basisTable(8, 4)
)

func basisTable(n float64, size int) [8][8]float64 {
	var t [8][8]float64
	for k := range size {
		c := 0.5
		if k == 0 {
			c = 0.5 / math.Sqrt2
		}
		for i := range 8 {
			t[k][i] = c * gomath.Cos(math.Pi*float64(k)*float64(2*i+1)/n)
		}
	}
	return t
}

// transform is the forward DCT of BT.1618-1 § 2.2.1, in natural order.
func (b *sampled) transform() [coefficients]float64 {
	var rows [8][8]float64
	for y := range 8 {
		for h := range 8 {
			for x := range 8 {
				rows[y][h] += float64(b.samples[y*8+x] * basis16[h][x])
			}
		}
	}
	var out [coefficients]float64
	for h := range 8 {
		for v := range 8 {
			sum := 0.0
			for y := range 8 {
				switch {
				case !b.mode248:
					sum += float64(rows[y][h] * basis16[v][y])
				case v >= 4 && y%2 == 1:
					sum -= float64(rows[y][h] * basis8[v-4][y/2])
				default:
					sum += float64(rows[y][h] * basis8[v%4][y/2])
				}
			}
			out[v*8+h] = sum
		}
	}
	return out
}

func cs(m int) float64 { return gomath.Cos(float64(m) * math.Pi / 16) }

// weight is BT.1618-1 § 2.2.2's weight of coefficient (h, v).
var weights = [8]float64{1, cs(4) / (4 * cs(7) * cs(2)), cs(4) / (2 * cs(6)), 1 / (2 * cs(5)), 7.0 / 8, cs(4) / cs(3), cs(4) / cs(2), cs(4) / cs(1)}

func weight(h, v int, mode248 bool) float64 {
	w := weights
	if h == 0 && v == 0 {
		return 0.25
	}
	if mode248 {
		return w[h] * w[2*(v%4)] / 2
	}
	return w[h] * w[v] / 2
}

// The output order of BT.1618-1 Fig. 27 and the areas of Fig. 28, by
// row of vertical frequency.
var (
	scan88 = [8]string{
		"1 2 6 7 15 16 28 29", "3 5 8 14 17 27 30 43", "4 9 13 18 26 31 42 44", "10 12 19 25 32 41 45 54",
		"11 20 24 33 40 46 53 55", "21 23 34 39 47 52 56 61", "22 35 38 48 51 57 60 62", "36 37 49 50 58 59 63 64",
	}
	scan248 = [8]string{
		"1 3 7 19 21 35 37 51", "5 9 17 23 33 39 49 53", "11 15 25 31 41 47 55 61", "13 27 29 43 45 57 59 63",
		"2 4 8 20 22 36 38 52", "6 10 18 24 34 40 50 54", "12 16 26 32 42 48 56 62", "14 28 30 44 46 58 60 64",
	}
	areas88  = [8]string{"x0011122", "00111222", "01112223", "11122233", "11222333", "12223333", "22233333", "22333333"}
	areas248 = [8]string{"x0111223", "01122233", "11222333", "12223333", "00112223", "01122233", "11222333", "12233333"}
)

type tables struct {
	order, area [coefficients]int
}

var (
	tables88  = tables{order: positions(scan88), area: areasOf(areas88)}
	tables248 = tables{order: positions(scan248), area: areasOf(areas248)}
)

func areasOf(rows [8]string) (a [coefficients]int) {
	for i := range coefficients {
		a[i] = areaOf(rows, i)
	}
	return a
}

func positions(rows [8]string) (natural [coefficients]int) {
	i := 0
	for _, row := range rows {
		for _, f := range splitInts(row) {
			natural[f-1] = i
			i++
		}
	}
	return natural
}

func splitInts(s string) []int {
	var out []int
	n, in := 0, false
	for _, r := range s + " " {
		if r >= '0' && r <= '9' {
			n, in = n*10+int(r-'0'), true
			continue
		}
		if in {
			out = append(out, n)
		}
		n, in = 0, false
	}
	return out
}

func areaOf(rows [8]string, i int) int {
	row := rows[i/8]
	if row[0] == 'x' {
		row = row[1:]
		if i == 0 {
			return 0
		}
		return int(row[i%8-1] - '0')
	}
	return int(row[i%8] - '0')
}

// stepTable is BT.1618-1 Table 23: for each class, its QNO 15 to 0, the
// steps of areas 0 to 3.
var stepTable = [22][4]int{
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 2},
	{1, 1, 2, 2},
	{1, 1, 2, 2},
	{1, 2, 2, 4},
	{1, 2, 2, 4},
	{2, 2, 4, 4},
	{2, 2, 4, 4},
	{2, 4, 4, 8},
	{2, 4, 4, 8},
	{4, 4, 8, 8},
	{4, 4, 8, 8},
	{4, 8, 8, 16},
	{4, 8, 8, 16},
	{8, 8, 16, 16},
	{8, 8, 16, 16},
}

var firstRow = [4]int{0, 3, 6, 5}

func step(class, qno, area int) int { return stepTable[firstRow[class]+15-qno][area] }

var classBands = [...][4]int{planeY: {0, 1, 2, 3}, planeCr: {1, 2, 3, 3}, planeCb: {2, 3, 3, 3}}

// classOf is BT.1618-1 Table 22's example classification.
func classOf(pl plane, maxAC int) int {
	bands := classBands[pl]
	switch {
	case maxAC > 35:
		return bands[3]
	case maxAC > 23:
		return bands[2]
	case maxAC > 11:
		return bands[1]
	}
	return bands[0]
}

func (b *sampled) code(qno int) []byte {
	t := &tables88
	if b.mode248 {
		t = &tables248
	}
	weighted := b.weighted
	maxAC := 0
	for _, v := range weighted[1:] {
		maxAC = max(maxAC, v, -v)
	}
	class := classOf(b.plane, maxAC)
	dc := max(-255, min(255, weighted[0]))
	var w bitWriter
	w.put(intconv.Uint32Bits(int32(dc))&0x1ff, 9)
	mode := 0
	if b.mode248 {
		mode = 1
	}
	w.put(uint32(mode), 1)
	w.put(intconv.Must[uint32](class), 2)
	run := 0
	for pos := 1; pos < coefficients; pos++ {
		i := t.order[pos]
		v := weighted[i]
		mag := max(v, -v)
		if class == 3 {
			mag >>= 1
		}
		s := step(class, qno, t.area[i])
		level := min((mag+s/2)/s, 255)
		if level == 0 {
			run++
			continue
		}
		w.symbol(run, level, v < 0)
		run = 0
	}
	w.bits = append(w.bits, eob...)
	return w.bits
}
