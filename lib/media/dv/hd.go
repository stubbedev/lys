package dv

// SMPTE 370M Figs 18 and 19; the 1080-line bottom macroblock has no
// vertical pairs to field-DCT.
var (
	kindHD = macroblockKind{blocks: append(luma2x2[:4:4],
		placement{planeCr, 0, 0, false}, placement{planeCr, 0, blockSize, false},
		placement{planeCb, 0, 0, false}, placement{planeCb, 0, blockSize, false},
	), fieldPairs: true}
	kindHDBottom = macroblockKind{blocks: []placement{
		{planeY, 0, 0, false},
		{planeY, blockSize, 0, false},
		{planeY, 2 * blockSize, 0, false},
		{planeY, 3 * blockSize, 0, false},
		{planeCr, 0, 0, false},
		{planeCr, blockSize, 0, false},
		{planeCb, 0, 0, false},
		{planeCb, blockSize, 0, false},
	}}

	// SMPTE 370M Fig. 37.
	areasHD = []blockArea{{4, 14, 0, 0}, {14, 24, 0, 0}, {24, 34, 0, 0}, {34, 44, 0, 0}, {44, 54, 0, 0}, {54, 64, 0, 0}, {64, 72, 0, 0}, {72, 80, 0, 0}}
)

const (
	macroblockSize   = 16
	bottomWidth      = 2 * macroblockSize
	superblockRows   = 3
	superblockCols   = 9
	superblock720    = 6
	rows60Hz         = 10
	rows50Hz         = 11
	edgeRow          = rows50Hz
	sequenceSegments = superblockMacroblocks
	segmentsPerRow   = segmentMacroblocks * superblockMacroblocks
)

// hdShuffle is a DVCPRO HD system's shuffling: the video segments of
// DIF channel h, the super block rows and columns of video segment g's
// macroblocks in DIF block order and their order k, and where
// macroblock k of super block (i, j) of divided block h lies.
type hdShuffle interface {
	segments(h int) int
	segment(h, g int) (rows, cols [segmentMacroblocks]int, k int)
	place(h, i, j, k int) (x, y int, kind *macroblockKind)
}

// SMPTE 370M § 3.7.2.1, 60-Hz and 720/50p systems.
type segments60Hz struct{}

func (segments60Hz) segments(int) int { return rows60Hz * superblockMacroblocks }

func (segments60Hz) segment(h, g int) (rows, cols [segmentMacroblocks]int, k int) {
	s, k, t := g/segmentsPerRow, g%segmentsPerRow/segmentMacroblocks, g%segmentMacroblocks
	for q, off := range segmentRowOffsets {
		rows[q] = (4*h + s + 2*t + off) % rows60Hz
	}
	return rows, segmentColumns, k
}

// SMPTE 370M Figs 20, 23, 26 and 27.
type raster1080i60 struct{ segments60Hz }

func (raster1080i60) place(h, i, j, k int) (x, y int, kind *macroblockKind) {
	const (
		mainColumns = 80
		top         = 4
		sideWidth   = 10
		topRows     = 4
		topSets     = 8
		bottomRows  = 3
		mainRows    = 60
	)
	r, c := 2*(superblockRows*i+k/superblockCols)+h/2, (2*j+h%2)*superblockCols+k%superblockCols
	if c < mainColumns {
		return c * macroblockSize, (r + top) * macroblockSize, &kindHD
	}
	c -= mainColumns
	switch {
	case r < topSets*topRows:
		return (sideWidth*(r/topRows) + c) * macroblockSize, r % topRows * macroblockSize, &kindHD
	case r < topSets*(topRows+bottomRows):
		r -= topSets * topRows
		return (sideWidth*(r/bottomRows) + c) * macroblockSize, (top + mainRows + r%bottomRows) * macroblockSize, &kindHD
	}
	b := (r-topSets*(topRows+bottomRows))*sideWidth + c
	return b * bottomWidth, (top + mainRows + bottomRows) * macroblockSize, &kindHDBottom
}

// SMPTE 370M § 3.7.2.1, 1080/50i system, and Figs 21, 24, 28 and 29:
// channel 0's super block row 11 is the edge unit.
type raster1080i50 struct{}

func (raster1080i50) segments(h int) int {
	if h == 0 {
		return (rows50Hz + 1) * sequenceSegments
	}
	return rows50Hz * sequenceSegments
}

func (raster1080i50) segment(h, g int) (rows, cols [segmentMacroblocks]int, k int) {
	if g >= rows50Hz*sequenceSegments {
		for q := range segmentMacroblocks {
			rows[q], cols[q] = edgeRow, q
		}
		return rows, cols, g - rows50Hz*sequenceSegments
	}
	i, k := g%rows50Hz, g/rows50Hz
	for q, off := range segmentRowOffsets {
		rows[q] = (4*h + i + off) % rows50Hz
	}
	return rows, segmentColumns, k
}

func (raster1080i50) place(h, i, j, k int) (x, y int, kind *macroblockKind) {
	const (
		columns  = 90
		mainRows = 66
	)
	if i == edgeRow {
		e := j*superblockMacroblocks + k
		if e < columns {
			return e * macroblockSize, 0, &kindHD
		}
		return (e - columns) * bottomWidth, (1 + mainRows) * macroblockSize, &kindHDBottom
	}
	r, c := 2*(superblockRows*i+k/superblockCols)+h/2, (2*j+h%2)*superblockCols+k%superblockCols
	return c * macroblockSize, (r + 1) * macroblockSize, &kindHD
}

// SMPTE 370M Figs 22, 25, 30 and 31; divided blocks 2 and 3 are the
// second video frame's.
type raster720 struct{ segments60Hz }

func (raster720) place(h, i, j, k int) (x, y int, kind *macroblockKind) {
	const (
		pairRows = 9
		fullRows = 4
		split    = fullRows * superblock720
		rest     = superblockMacroblocks - split
	)
	row, col := i/2*pairRows, k%superblock720
	switch {
	case i%2 == 0 && k < split:
		row += k / superblock720
	case i%2 == 0:
		row, col = row+fullRows, k-split
	case k < rest:
		row, col = row+fullRows, superblock720-rest+k
	default:
		row, col = row+fullRows+1+(k-rest)/superblock720, (k-rest)%superblock720
	}
	return ((2*j+h%2)*superblock720 + col) * macroblockSize, row * macroblockSize, &kindHD
}

func newHDLayout(f format) *layout {
	spec := systems[f.system]
	l := &layout{coding: hdCoding{spec.weights}}
	for c := range f.channels {
		h := f.first + c
		for g := range spec.shuffle.segments(h) {
			rows, cols, k := spec.shuffle.segment(h, g)
			for q := range segmentMacroblocks {
				x, y, kind := spec.shuffle.place(h, rows[q], cols[q], k)
				offset := videoBlockOffset(c*spec.sequences+g/sequenceSegments, g%sequenceSegments*segmentMacroblocks+q)
				l.macroblocks = append(l.macroblocks, macroblock{offset: offset, x: x, y: y, kind: kind})
			}
		}
	}
	return l
}

// hdCoding is SMPTE 370M § 4.2 to 4.5: the first block's mode bit
// field-DCTs the whole macroblock.
type hdCoding struct {
	weights *[2][blockCoefficients]float32
}

func (hdCoding) areas() []blockArea { return areasHD }

func (c hdCoding) start(b *block, pl plane, _, field bool, class, qno uint8) bool {
	step := quantizationSteps[qno][class]
	if step == 0 {
		return false
	}
	w := &c.weights[0]
	if pl != planeY {
		w = &c.weights[1]
	}
	b.mode, b.field = mode88, field
	b.scale = scale{scan: &scan[mode88], area: &oneArea, weight: w, step: [areas]float32{float32(step)}}
	return true
}

var oneArea [blockCoefficients]uint8

// SMPTE 370M Table 26 by QNO and class, zero where it has no step.
var quantizationSteps = [maxQNO + 1][classes]uint8{
	1:  {1, 2, 4, 8},
	2:  {2, 4, 8},
	3:  {3, 6, 12},
	4:  {4, 8},
	5:  {5, 10},
	6:  {6, 12},
	7:  {7, 14},
	8:  {8},
	9:  {16, 32, 64},
	10: {18, 36, 72},
	11: {20, 40, 80},
	12: {22, 44, 88},
	13: {24, 48, 96},
	14: {28, 56, 112},
	15: {52, 104},
}

// SMPTE 370M Figs 33 and 34 (1080 lines) and 35 (720), luminance then
// colour difference.
var (
	matrix1080 = [2][blockCoefficients]uint16{{
		128, 16, 17, 18, 18, 19, 42, 44,
		16, 17, 18, 18, 19, 38, 43, 45,
		17, 18, 19, 19, 40, 41, 45, 48,
		18, 18, 19, 40, 41, 42, 46, 49,
		18, 19, 40, 41, 42, 43, 48, 101,
		19, 38, 41, 42, 43, 44, 98, 104,
		42, 43, 45, 46, 48, 98, 109, 116,
		44, 45, 48, 49, 101, 104, 116, 123,
	}, {
		128, 16, 17, 25, 26, 26, 42, 44,
		16, 17, 25, 25, 26, 38, 43, 91,
		17, 25, 26, 27, 40, 41, 91, 96,
		25, 25, 27, 40, 41, 84, 93, 197,
		26, 26, 40, 41, 84, 86, 191, 203,
		26, 38, 41, 84, 86, 177, 197, 209,
		42, 43, 91, 93, 191, 197, 219, 232,
		44, 91, 96, 197, 203, 209, 232, 246,
	}}
	matrix720 = [2][blockCoefficients]uint16{{
		128, 16, 17, 18, 18, 19, 42, 44,
		16, 17, 18, 18, 19, 38, 43, 68,
		17, 18, 19, 19, 40, 41, 68, 96,
		18, 18, 19, 40, 41, 63, 92, 98,
		18, 19, 40, 41, 63, 86, 96, 202,
		19, 38, 41, 63, 86, 88, 196, 208,
		42, 43, 68, 92, 96, 196, 218, 232,
		44, 68, 96, 98, 202, 208, 232, 246,
	}, {
		128, 24, 26, 36, 36, 38, 84, 88,
		24, 26, 36, 36, 38, 76, 86, 182,
		26, 36, 38, 38, 80, 82, 182, 192,
		36, 36, 38, 80, 82, 168, 186, 394,
		36, 38, 80, 82, 168, 192, 382, 406,
		38, 76, 82, 168, 172, 354, 394, 418,
		84, 86, 182, 186, 382, 394, 438, 464,
		88, 182, 192, 394, 406, 418, 464, 492,
	}}
	weights1080 = unweightHD(&matrix1080)
	weights720  = unweightHD(&matrix720)
)

// SMPTE 370M leaves the matrices' scale unstated: at 1/32 the DC's 128
// weights as BT.1618-1's 1/4 does, which ffmpeg's decoding matches.
const matrixScale = 1.0 / 32

func unweightHD(m *[2][blockCoefficients]uint16) *[2][blockCoefficients]float32 {
	var w [2][blockCoefficients]float32
	for p := range m {
		for i, v := range m[p] {
			w[p][i] = float32(v) * matrixScale
		}
	}
	return &w
}
