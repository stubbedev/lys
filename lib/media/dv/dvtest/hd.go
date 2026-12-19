package dvtest

import (
	"fmt"
	"image"
	"math"

	"github.com/stubbedev/lys/lib/intconv"
)

// hdSystem is a DVCPRO HD system from the encoder's side of SMPTE 370M.
type hdSystem struct {
	sequences   int
	channels    int
	dsf, stype  byte
	matrix      *[2][8][8]int
	superblocks func(h int) superblocks
	segments    func(h int, place func(sequence, block int, cms [segmentMBs]cmName))
}

// cmName is CM h,i,j,k of SMPTE 370M § 3.7.2.1 but its h.
type cmName struct{ i, j, k int }

type superblocks func(i, j, k int) hdMB

type hdMB struct {
	x, y   int
	bottom bool
}

const (
	hdChannels = 4
	mbSize     = 16
	stype1080  = 0x14
	stype1035  = 0x15
	stype720   = 0x18
	dsf50Hz    = 0x80
)

func hdSystemOf(size image.Point, o Options) (hdSystem, bool) {
	switch {
	case size == image.Pt(1280, 1080) && o.Lines1035:
		return hdSystem{10, hdChannels, 0, stype1035, &matrix1080, superblocks1080i60, segments60Hz}, true
	case size == image.Pt(1280, 1080):
		return hdSystem{10, hdChannels, 0, stype1080, &matrix1080, superblocks1080i60, segments60Hz}, true
	case size == image.Pt(1440, 1080):
		return hdSystem{12, hdChannels, dsf50Hz, stype1080, &matrix1080, superblocks1080i50, segments1080i50}, true
	case size == image.Pt(960, 720) && o.Hz50:
		return hdSystem{12, hdChannels / 2, dsf50Hz, stype720, &matrix720, superblocks720, segments60Hz}, true
	case size == image.Pt(960, 720):
		return hdSystem{10, hdChannels / 2, 0, stype720, &matrix720, superblocks720, segments60Hz}, true
	}
	return hdSystem{}, false
}

// SMPTE 370M § 3.7.2.1, 60-Hz and 720/50p systems.
func segments60Hz(h int, place func(sequence, block int, cms [segmentMBs]cmName)) {
	for s := range 2 {
		for k := range superblockMBs {
			for t := range 5 {
				row := func(n int) int { return (4*h + s + 2*t + n) % 10 }
				dbn := (5*t + 25*k) % 135
				dsn := (5*t + 25*k + 675*s) / 135
				place(dsn, dbn, [segmentMBs]cmName{{row(2), 2, k}, {row(6), 1, k}, {row(8), 3, k}, {row(0), 0, k}, {row(4), 4, k}})
			}
		}
	}
}

// SMPTE 370M § 3.7.2.1, 1080/50i system.
func segments1080i50(h int, place func(sequence, block int, cms [segmentMBs]cmName)) {
	for k := range superblockMBs {
		for i := range 11 {
			row := func(n int) int { return (4*h + i + n) % 11 }
			dbn := (5*i + 55*k) % 135
			dsn := (5*i + 55*k) / 135
			place(dsn, dbn, [segmentMBs]cmName{{row(2), 2, k}, {row(6), 1, k}, {row(8), 3, k}, {row(0), 0, k}, {row(4), 4, k}})
		}
	}
	if h != 0 {
		return
	}
	for k := range superblockMBs {
		place(11, 5*k, [segmentMBs]cmName{{11, 0, k}, {11, 1, k}, {11, 2, k}, {11, 3, k}, {11, 4, k}})
	}
}

func grid(rows, cols int, at func(r, c int) hdMB) [][]hdMB {
	g := make([][]hdMB, rows)
	for r := range g {
		g[r] = make([]hdMB, cols)
		for c := range g[r] {
			g[r][c] = at(r, c)
		}
	}
	return g
}

// divided is divided block h of SMPTE 370M § 4.1.3.2 from the halfway
// blocks of width macroblocks.
func divided(rearranged [][]hdMB, h, width int, interleaved bool) [][]hdMB {
	var d [][]hdMB
	for m, row := range rearranged {
		if interleaved && m%2 != h/2 {
			continue
		}
		var out []hdMB
		for n := h % 2; n*width < len(row); n += 2 {
			out = append(out, row[n*width:(n+1)*width]...)
		}
		d = append(d, out)
	}
	return d
}

// SMPTE 370M Figs 20, 23, 26 and 27.
func superblocks1080i60(h int) superblocks {
	rearranged := grid(60, 80, func(r, c int) hdMB { return hdMB{x: c * mbSize, y: (r + 4) * mbSize} })
	var side [][]hdMB
	for n := range 8 {
		for r := range 4 {
			side = append(side, grid(1, 10, func(_, c int) hdMB { return hdMB{x: (10*n + c) * mbSize, y: r * mbSize} })[0])
		}
	}
	for n := range 8 {
		for r := range 3 {
			side = append(side, grid(1, 10, func(_, c int) hdMB { return hdMB{x: (10*n + c) * mbSize, y: (64 + r) * mbSize} })[0])
		}
	}
	for r := range 4 {
		side = append(side, grid(1, 10, func(_, c int) hdMB { return hdMB{x: (10*r + c) * 2 * mbSize, y: 67 * mbSize, bottom: true} })[0])
	}
	for r := range rearranged {
		rearranged[r] = append(rearranged[r], side[r]...)
	}
	d := divided(rearranged, h, 9, true)
	return func(i, j, k int) hdMB { return d[3*i+k/9][9*j+k%9] }
}

// SMPTE 370M Figs 21, 24, 28 and 29.
func superblocks1080i50(h int) superblocks {
	main := grid(66, 90, func(r, c int) hdMB { return hdMB{x: c * mbSize, y: (r + 1) * mbSize} })
	edge := grid(1, 90, func(_, c int) hdMB { return hdMB{x: c * mbSize} })[0]
	edge = append(edge, grid(1, 45, func(_, c int) hdMB { return hdMB{x: c * 2 * mbSize, y: 67 * mbSize, bottom: true} })[0]...)
	d := divided(main, h, 9, true)
	return func(i, j, k int) hdMB {
		if i == 11 {
			return edge[superblockMBs*j+k]
		}
		return d[3*i+k/9][9*j+k%9]
	}
}

// SMPTE 370M Fig. 31, the second super block from row 4's middle on.
var fig31 = [9][6]int{
	{0, 1, 2, 3, 4, 5},
	{6, 7, 8, 9, 10, 11},
	{12, 13, 14, 15, 16, 17},
	{18, 19, 20, 21, 22, 23},
	{24, 25, 26, 0, 1, 2},
	{3, 4, 5, 6, 7, 8},
	{9, 10, 11, 12, 13, 14},
	{15, 16, 17, 18, 19, 20},
	{21, 22, 23, 24, 25, 26},
}

// SMPTE 370M Figs 22, 25, 30 and 31.
func superblocks720(h int) superblocks {
	d := divided(grid(45, 60, func(r, c int) hdMB { return hdMB{x: c * mbSize, y: r * mbSize} }), h, 6, false)
	return func(i, j, k int) hdMB {
		for r, cells := range fig31 {
			for c, n := range cells {
				second := r > 4 || (r == 4 && c >= 3)
				if n == k && second == (i%2 == 1) {
					return d[i/2*9+r][6*j+c]
				}
			}
		}
		panic("dvtest: no macroblock in Fig. 31")
	}
}

// SMPTE 370M Figs 33 to 35, luminance then colour difference.
var (
	matrix1080 = [2][8][8]int{{
		{128, 16, 17, 18, 18, 19, 42, 44},
		{16, 17, 18, 18, 19, 38, 43, 45},
		{17, 18, 19, 19, 40, 41, 45, 48},
		{18, 18, 19, 40, 41, 42, 46, 49},
		{18, 19, 40, 41, 42, 43, 48, 101},
		{19, 38, 41, 42, 43, 44, 98, 104},
		{42, 43, 45, 46, 48, 98, 109, 116},
		{44, 45, 48, 49, 101, 104, 116, 123},
	}, {
		{128, 16, 17, 25, 26, 26, 42, 44},
		{16, 17, 25, 25, 26, 38, 43, 91},
		{17, 25, 26, 27, 40, 41, 91, 96},
		{25, 25, 27, 40, 41, 84, 93, 197},
		{26, 26, 40, 41, 84, 86, 191, 203},
		{26, 38, 41, 84, 86, 177, 197, 209},
		{42, 43, 91, 93, 191, 197, 219, 232},
		{44, 91, 96, 197, 203, 209, 232, 246},
	}}
	matrix720 = [2][8][8]int{{
		{128, 16, 17, 18, 18, 19, 42, 44},
		{16, 17, 18, 18, 19, 38, 43, 68},
		{17, 18, 19, 19, 40, 41, 68, 96},
		{18, 18, 19, 40, 41, 63, 92, 98},
		{18, 19, 40, 41, 63, 86, 96, 202},
		{19, 38, 41, 63, 86, 88, 196, 208},
		{42, 43, 68, 92, 96, 196, 218, 232},
		{44, 68, 96, 98, 202, 208, 232, 246},
	}, {
		{128, 24, 26, 36, 36, 38, 84, 88},
		{24, 26, 36, 36, 38, 76, 86, 182},
		{26, 36, 38, 38, 80, 82, 182, 192},
		{36, 36, 38, 80, 82, 168, 186, 394},
		{36, 38, 80, 82, 168, 192, 382, 406},
		{38, 76, 82, 168, 172, 354, 394, 418},
		{84, 86, 182, 186, 382, 394, 438, 464},
		{88, 182, 192, 394, 406, 418, 464, 492},
	}}
)

// matrixUnit is the matrix entry that leaves a coefficient as it is,
// which SMPTE 370M leaves unstated: ffmpeg codes at 32.
const matrixUnit = 32

// SMPTE 370M Table 26, zero where it has no step.
var steps = [16][4]int{
	1: {1, 2, 4, 8}, 2: {2, 4, 8}, 3: {3, 6, 12}, 4: {4, 8}, 5: {5, 10}, 6: {6, 12}, 7: {7, 14}, 8: {8},
	9: {16, 32, 64}, 10: {18, 36, 72}, 11: {20, 40, 80}, 12: {22, 44, 88}, 13: {24, 48, 96}, 14: {28, 56, 112}, 15: {52, 104},
}

// SMPTE 370M Fig. 37, in bits.
var hdAreas = []areaSpec{{start: 32, bits: 80}, {start: 112, bits: 80}, {start: 192, bits: 80}, {start: 272, bits: 80}, {start: 352, bits: 80}, {start: 432, bits: 80}, {start: 512, bits: 64}, {start: 576, bits: 64}}

func encodeHD(p *image.YCbCr, o Options, sys hdSystem) ([]byte, error) {
	if p.SubsampleRatio != image.YCbCrSubsampleRatio422 {
		return nil, fmt.Errorf("dvtest: DVCPRO HD of sampling %v", p.SubsampleRatio)
	}
	first := 0
	if o.SecondFrame {
		if sys.channels == hdChannels {
			return nil, fmt.Errorf("dvtest: a second video frame of a %v picture", p.Rect)
		}
		first = 2
	}
	out := make([]byte, sys.channels*sys.sequences*sequenceBlocks*blockBytes)
	for c := range sys.channels {
		h := first + c
		video := make([][][]byte, sys.sequences)
		for s := range sys.sequences {
			vaux, v := writeSequence(out, sys.sequences, c, h, s, sys.dsf, 1)
			video[s] = v
			sys.writeVAUX(vaux, s, o.Output)
		}
		sb := sys.superblocks(h)
		sys.segments(h, func(sequence, block int, cms [segmentMBs]cmName) {
			var mbs [segmentMBs]hdMB
			for q, n := range cms {
				mbs[q] = sb(n.i, n.j, n.k)
			}
			sta := byte(0)
			if o.Error && c == 0 && sequence == 0 && block == 0 {
				sta = 0b0111
			}
			codeHDSegment(p, o, sys.matrix, mbs, video[sequence][block:block+segmentMBs], sta)
		})
	}
	return out, nil
}

func (sys hdSystem) writeVAUX(vaux [][]byte, s int, out Output) {
	hz := sys.dsf >> 2
	ff, fs := byte(1), byte(1)
	switch out {
	case OutputReversed:
		fs = 0
	case OutputFirstTwice:
		ff = 0
	case OutputSecondTwice:
		ff, fs = 0, 0
	case OutputInOrder:
	}
	vs := []byte{0x60, 0xff, 0xff, 0xc0 | hz | sys.stype, 0x7f}
	vsc := []byte{0x61, 0x3f, 0xca, ff<<7 | fs<<6 | 0x3c, 0xff}
	pack := 39
	if s%2 == 1 {
		pack = 0
	}
	for i, data := range [][]byte{vs, vsc} {
		n := pack + i
		copy(vaux[n/15][3+n%15*5:], data)
	}
}

func codeHDSegment(p *image.YCbCr, o Options, matrix *[2][8][8]int, mbs [segmentMBs]hdMB, cms [][]byte, sta byte) {
	var blocks [segmentMBs][]hdBlock
	for q, mb := range mbs {
		blocks[q] = hdMacroblock(p, mb, o.FieldDCT && !mb.bottom, matrix)
	}
	capacity := 0
	for _, a := range hdAreas {
		capacity += a.bits
	}
	capacity *= segmentMBs
	var coded [][][]byte
	qno := 1
	for ; qno <= 15; qno++ {
		coded = make([][][]byte, segmentMBs)
		total := 0
		for q := range blocks {
			for l, b := range blocks[q] {
				bits := b.code(qno, l == 0)
				coded[q] = append(coded[q], bits)
				total += len(bits)
			}
		}
		if total <= capacity || qno == 15 {
			break
		}
	}
	distribute(cms, coded, hdAreas)
	for _, cm := range cms {
		cm[3] = sta<<4 | byte(qno)
		sta = 0
	}
}

type hdBlock struct {
	weighted [coefficients]int
	field    bool
}

// SMPTE 370M Figs 18, 19 and 32.
func hdMacroblock(p *image.YCbCr, mb hdMB, field bool, matrix *[2][8][8]int) []hdBlock {
	luma := [4][2]int{{0, 0}, {8, 0}, {0, 8}, {8, 8}}
	chroma := [2][2]int{{0, 0}, {0, 8}}
	if mb.bottom {
		luma = [4][2]int{{0, 0}, {8, 0}, {16, 0}, {24, 0}}
		chroma = [2][2]int{{0, 0}, {8, 0}}
	}
	out := make([]hdBlock, 0, 8)
	for _, d := range luma {
		out = append(out, hdSample(p.Y, p.YStride, mb.x+d[0], mb.y, d[1], field, &matrix[0]))
	}
	for _, pix := range [][]byte{p.Cr, p.Cb} {
		for _, d := range chroma {
			out = append(out, hdSample(pix, p.CStride, mb.x/2+d[0], mb.y, d[1], field, &matrix[1]))
		}
	}
	return out
}

func hdSample(pix []byte, stride, x, top, dy int, field bool, matrix *[8][8]int) hdBlock {
	b := sampled{}
	for row := range 8 {
		y := top + dy + row
		if field {
			y = top + dy/8 + 2*row
		}
		for col := range 8 {
			b.samples[row*8+col] = float64(pix[y*stride+x+col]) - 128
		}
	}
	c := b.transform()
	out := hdBlock{field: field}
	for i := range coefficients {
		v := int(math.Round(c[i] * matrixUnit / float64(matrix[i/8][i%8])))
		limit := 2047
		if i == 0 {
			limit = 255
		}
		out.weighted[i] = max(-limit, min(limit, v))
	}
	return out
}

// code codes the block in the smallest class whose step keeps every AC
// level within 255.
func (b hdBlock) code(qno int, first bool) []byte {
	maxAC := 0
	for _, v := range b.weighted[1:] {
		maxAC = max(maxAC, v, -v)
	}
	class := 0
	for c, s := range steps[qno] {
		if s == 0 {
			break
		}
		class = c
		if (maxAC+s/2)/s <= 255 {
			break
		}
	}
	s := steps[qno][class]
	var w bitWriter
	w.put(intconv.Uint32Bits(intconv.Must[int32](b.weighted[0]))&0x1ff, 9)
	mode := uint32(1)
	if first && !b.field {
		mode = 0
	}
	w.put(mode, 1)
	w.put(intconv.Must[uint32](class), 2)
	run := 0
	for pos := 1; pos < coefficients; pos++ {
		i := tables88.order[pos]
		v := b.weighted[i]
		level := min((max(v, -v)+s/2)/s, 255)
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
