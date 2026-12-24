// Package prorestest encodes Apple ProRes frames for tests, from the
// encoder's side of SMPTE RDD 36: each 8x8 block through the DCT the
// standard defines, quantized by the frame's matrices and a slice's
// scale, its levels coded in the adaptive Rice and exp-Golomb codes the
// decoder reads, and alpha as differences and runs. It returns the
// levels it coded with the frame, so a decoder's reading of them can be
// checked exactly.
package prorestest

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/media/internal/proresframe"
	"github.com/stubbedev/lys/lib/media/prores"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The codebooks and scans a slice codes its levels by, as the standard
// gives them, written out apart from the decoder's so its tables are
// checked against them.
const firstDCCodebook = 0xb8

var (
	dcCodebooks     = [...]uint8{0x04, 0x28, 0x28, 0x4d, 0x4d, 0x70, 0x70}
	runCodebooks    = [...]uint8{0x06, 0x06, 0x05, 0x05, 0x04, 0x29, 0x29, 0x29, 0x29, 0x28, 0x28, 0x28, 0x28, 0x28, 0x28, 0x4c}
	levelCodebooks  = [...]uint8{0x04, 0x0a, 0x05, 0x06, 0x04, 0x28, 0x28, 0x28, 0x28, 0x4c}
	progressiveScan = [64]uint8{
		0, 1, 8, 9, 2, 3, 10, 11, 16, 17, 24, 25, 18, 19, 26, 27,
		4, 5, 12, 20, 13, 6, 7, 14, 21, 28, 29, 22, 15, 23, 30, 31,
		32, 33, 40, 48, 41, 34, 35, 42, 49, 56, 57, 50, 43, 36, 37, 44,
		51, 58, 59, 52, 45, 38, 39, 46, 53, 60, 61, 54, 47, 55, 62, 63,
	}
	interlacedScan = [64]uint8{
		0, 8, 1, 9, 16, 24, 17, 25, 2, 10, 3, 11, 18, 26, 19, 27,
		32, 40, 33, 34, 41, 48, 56, 49, 42, 35, 43, 50, 57, 58, 51, 59,
		4, 12, 5, 6, 13, 20, 28, 21, 14, 7, 15, 22, 29, 36, 44, 37,
		30, 23, 31, 38, 45, 52, 60, 53, 46, 39, 47, 54, 61, 62, 55, 63,
	}
)

const (
	mbSize     = 16
	blockSize  = 8
	sampleBias = 512
	// quarterSteps is how many levels a coefficient's quantizer step
	// spans: a level counts quarter steps of the orthonormal DCT.
	quarterSteps = 4
)

// Picture is a frame to encode: 10-bit samples, Y and A Width wide,
// Cb and Cr as wide as the chroma sampling makes them, Height rows of
// each, every row packed. A holds alpha at its coded depth, 8 or 16
// bits, and is nil for a frame without alpha.
type Picture struct {
	Width, Height int
	Chroma        prores.Chroma
	Scan          prores.Scan
	Alpha         prores.Alpha
	Matrix        uint8
	Y, Cb, Cr, A  []uint16
}

// Options are how a frame is coded: its slices' quantizer scale, its
// matrices (all 4 where nil), and the macroblocks a slice spans, 2^SliceLog2.
type Options struct {
	QScale       int
	Luma, Chroma *[64]uint8
	SliceLog2    int
}

// Block names one coded block: its plane (0 for Y, 1 for Cb, 2 for
// Cr), whether it is of the bottom field, and its top-left sample in
// its picture.
type Block struct {
	Plane  int
	Bottom bool
	X, Y   int
}

// Encode codes p as one frame, a MOV sample, and returns the levels of
// each block in natural order.
func Encode(p Picture, o Options) ([]byte, map[Block][64]int32, error) {
	if o.QScale < 1 || o.QScale > 128 || o.SliceLog2 < 0 || o.SliceLog2 > 3 {
		return nil, nil, fmt.Errorf("prorestest: quantizer %d, slices of 2^%d", o.QScale, o.SliceLog2)
	}
	luma, chroma := flat(), flat()
	flags := byte(0)
	if o.Luma != nil {
		luma, flags = *o.Luma, flags|2
	}
	if o.Chroma != nil {
		chroma, flags = *o.Chroma, flags|1
	} else if o.Luma != nil {
		chroma = luma
	}
	hdr := []byte{0, 0, 0, 0, 'l', 'y', 's', '0'}
	hdr = binary.BigEndian.AppendUint16(hdr, intconv.Must[uint16](p.Width))
	hdr = binary.BigEndian.AppendUint16(hdr, intconv.Must[uint16](p.Height))
	chromaCode := byte(2)
	if p.Chroma == prores.Chroma444 {
		chromaCode = 3
	}
	hdr = append(hdr, chromaCode<<6|byte(p.Scan)<<2, 0, 1, 1, p.Matrix, byte(p.Alpha), 0, flags)
	if flags&2 != 0 {
		hdr = append(hdr, luma[:]...)
	}
	if flags&1 != 0 {
		hdr = append(hdr, chroma[:]...)
	}
	if p.Alpha != prores.NoAlpha {
		binary.BigEndian.PutUint16(hdr[2:], 1)
	}
	binary.BigEndian.PutUint16(hdr, intconv.Must[uint16](len(hdr)))
	levels := map[Block][64]int32{}
	frame := hdr
	fields := []bool{false}
	switch p.Scan {
	case prores.TopFieldFirst:
		fields = []bool{false, true}
	case prores.BottomFieldFirst:
		fields = []bool{true, false}
	}
	e := encoder{p: p, o: o, luma: luma, chroma: chroma, levels: levels}
	for _, bottom := range fields {
		frame = append(frame, e.picture(bottom)...)
	}
	out := binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](proresframe.HeaderSize+len(frame)))
	out = append(out, proresframe.ID...)
	return append(out, frame...), levels, nil
}

func flat() (m [64]uint8) {
	for i := range m {
		m[i] = 4
	}
	return m
}

type encoder struct {
	p            Picture
	o            Options
	luma, chroma [64]uint8
	levels       map[Block][64]int32
}

// picture codes one picture: the frame, or the field bottom names.
func (e *encoder) picture(bottom bool) []byte {
	mbw := (e.p.Width + mbSize - 1) / mbSize
	mbh := (e.p.Height + mbSize - 1) / mbSize
	if e.p.Scan != prores.Progressive {
		mbh = (e.p.Height + 2*mbSize - 1) / (2 * mbSize)
	}
	var sizes, data []byte
	count := 0
	for mby := range mbh {
		log2 := e.o.SliceLog2
		for mbx := 0; mbx < mbw; mbx += 1 << log2 {
			for mbw-mbx < 1<<log2 {
				log2--
			}
			s := e.slice(mbx, mby, 1<<log2, bottom)
			sizes = binary.BigEndian.AppendUint16(sizes, intconv.Must[uint16](len(s)))
			data = append(data, s...)
			count++
		}
	}
	h := []byte{8 << 3, 0, 0, 0, 0}
	h = binary.BigEndian.AppendUint16(h, intconv.Must[uint16](count))
	h = append(h, intconv.Must[byte](e.o.SliceLog2)<<4)
	pic := append(append(h, sizes...), data...)
	binary.BigEndian.PutUint32(pic[1:], intconv.Must[uint32](len(pic)))
	return pic
}

// sampleAt is plane's sample at x, y of the picture, its edges
// repeated past the frame.
func (e *encoder) sampleAt(plane []uint16, width, x, y int, bottom bool) int {
	row := y
	if e.p.Scan != prores.Progressive {
		row = 2 * y
		if bottom {
			row++
		}
	}
	row = min(row, e.p.Height-1)
	if e.p.Scan != prores.Progressive && row%2 != boolInt(bottom) {
		row--
	}
	return int(plane[row*width+min(x, width-1)])
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// slice codes one slice: its header, then its Y, Cb, Cr and alpha data.
func (e *encoder) slice(mbx, mby, mbs int, bottom bool) []byte {
	cw := e.p.Width
	chromaPerMB, chromaWidth := 4, mbSize
	if e.p.Chroma == prores.Chroma422 {
		cw, chromaPerMB, chromaWidth = (e.p.Width+1)/2, 2, blockSize
	}
	planes := [][]byte{
		e.plane(0, e.p.Y, e.p.Width, mbx, mby, mbs, 4, mbSize, &e.luma, bottom),
		e.plane(1, e.p.Cb, cw, mbx, mby, mbs, chromaPerMB, chromaWidth, &e.chroma, bottom),
		e.plane(2, e.p.Cr, cw, mbx, mby, mbs, chromaPerMB, chromaWidth, &e.chroma, bottom),
	}
	hdrSize := 6
	if e.p.Alpha != prores.NoAlpha {
		hdrSize = 8
		planes = append(planes, e.alpha(mbx, mby, mbs, bottom))
	}
	h := []byte{intconv.Must[byte](hdrSize << 3), intconv.Must[byte](e.o.QScale)}
	for _, pl := range planes[:hdrSize/2-1] {
		h = binary.BigEndian.AppendUint16(h, intconv.Must[uint16](len(pl)))
	}
	for _, pl := range planes {
		h = append(h, pl...)
	}
	return h
}

// plane codes one plane of a slice: each block transformed and
// quantized, its DC levels and then its AC levels interleaved.
func (e *encoder) plane(index int, samples []uint16, width, mbx, mby, mbs, perMB, mbWidth int, matrix *[64]uint8, bottom bool) []byte {
	blocks := make([][64]int32, mbs*perMB)
	for k := range blocks {
		m, kb := k/perMB, k%perMB
		var bx, by int
		switch {
		case index == 0:
			bx, by = m*mbSize+kb&1*blockSize, kb>>1*blockSize
		case perMB == 2:
			bx, by = m*blockSize, kb*blockSize
		default:
			bx, by = m*mbSize+kb>>1*blockSize, kb&1*blockSize
		}
		bx += mbx * mbWidth
		by += mby * mbSize
		var px [64]float64
		for y := range blockSize {
			for x := range blockSize {
				px[y*blockSize+x] = float64(e.sampleAt(samples, width, bx+x, by+y, bottom) - sampleBias)
			}
		}
		coef := FDCT(px)
		for i, c := range coef {
			blocks[k][i] = int32(math.Round(c * quarterSteps / float64(int(matrix[i])*e.o.QScale)))
		}
		e.levels[Block{Plane: index, Bottom: bottom, X: bx, Y: by}] = blocks[k]
	}
	var w bitWriter
	writeDCs(&w, blocks)
	scan := &progressiveScan
	if e.p.Scan != prores.Progressive {
		scan = &interlacedScan
	}
	writeACs(&w, blocks, scan)
	return w.bytes()
}

// FDCT is the orthonormal 8x8 DCT of a block of samples in natural
// order, the transform RDD 36 inverts, in float64.
func FDCT(px [64]float64) (out [64]float64) {
	for v := range blockSize {
		for u := range blockSize {
			var sum float64
			for y := range blockSize {
				for x := range blockSize {
					sum += float64(px[y*blockSize+x] * basis(u, x) * basis(v, y))
				}
			}
			out[v*blockSize+u] = sum
		}
	}
	return out
}

// IDCT is the orthonormal 8x8 inverse DCT of coefficients in natural
// order, in float64: the reconstruction RDD 36 defines, before its
// rounding, offset and clipping.
func IDCT(coef [64]float64) (out [64]float64) {
	for y := range blockSize {
		for x := range blockSize {
			var sum float64
			for v := range blockSize {
				for u := range blockSize {
					sum += float64(coef[v*blockSize+u] * basis(u, x) * basis(v, y))
				}
			}
			out[y*blockSize+x] = sum
		}
	}
	return out
}

func basis(u, x int) float64 {
	c := 1.0
	if u == 0 {
		c = 1 / math.Sqrt2
	}
	return c / 2 * gomath.Cos(float64((2*x+1)*u)*math.Pi/16)
}

// zigzag is a signed value's code: 0, -1, 1, -2, 2 as 0 to 4.
func zigzag(v int32) uint32 { return uint32(v<<1 ^ v>>31) } //nolint:gosec // the code's bits

func writeDCs(w *bitWriter, blocks [][64]int32) {
	prev := blocks[0][0]
	w.codeword(firstDCCodebook, zigzag(prev))
	index, sign := uint32(5), int32(0)
	for _, b := range blocks[1:] {
		delta := b[0] - prev
		newSign := delta >> 31
		code := zigzag((delta ^ sign) - sign)
		w.codeword(dcCodebooks[min(index, 6)], code)
		index, sign, prev = code, newSign, b[0]
	}
}

func writeACs(w *bitWriter, blocks [][64]int32, scan *[64]uint8) {
	run, prevRun, prevLevel := uint32(0), uint32(4), uint32(2)
	for _, pos := range scan[1:] {
		for _, b := range blocks {
			level := b[pos]
			if level == 0 {
				run++
				continue
			}
			mag := uint32(max(level, -level)) //nolint:gosec // a magnitude
			w.codeword(runCodebooks[min(prevRun, 15)], run)
			w.codeword(levelCodebooks[min(prevLevel, 9)], mag-1)
			w.put(uint64(boolInt(level < 0)), 1) //nolint:gosec // one bit
			prevRun, prevLevel, run = min(run, 15), min(mag, 9), 0
		}
	}
}

// alpha codes a slice's alpha, raster order over its 16 rows:
// differences from the sample before, from full scale, short where they
// fit, and runs of the same sample.
func (e *encoder) alpha(mbx, mby, mbs int, bottom bool) []byte {
	full, short := 8, 4
	if e.p.Alpha == prores.Alpha16 {
		full, short = 16, 7
	}
	mask := 1<<full - 1
	half := 1 << (short - 1)
	var w bitWriter
	diff := func(cur, prev int) {
		d := (cur - prev) & mask
		if d >= 1<<full-half {
			d -= 1 << full
		}
		if d < -half || d > half || d == 0 {
			w.put(1, 1)
			w.put(uint64(d&mask), full) //nolint:gosec // masked
			return
		}
		w.put(0, 1)
		w.put(uint64(max(d, -d)-1), short-1) //nolint:gosec // a magnitude
		w.put(uint64(boolInt(d < 0)), 1)     //nolint:gosec // one bit
	}
	runOf := func(n int) {
		if n == 0 {
			w.put(1, 1)
			return
		}
		w.put(0, 1)
		if n < 16 {
			w.put(uint64(n), 4) //nolint:gosec // under 16
			return
		}
		w.put(uint64(n), 15)
	}
	width := mbs * mbSize
	prev, run := mask, 0
	for i := range width * mbSize {
		cur := e.sampleAt(e.p.A, e.p.Width, mbx*mbSize+i%width, mby*mbSize+i/width, bottom)
		switch {
		case i == 0:
			diff(cur, prev)
			prev = cur
		case cur != prev:
			runOf(run)
			diff(cur, prev)
			prev, run = cur, 0
		default:
			run++
		}
	}
	if run > 0 {
		runOf(run)
	}
	return w.bytes()
}

// bitWriter writes bits most significant first.
type bitWriter struct {
	b []byte
	n int
}

func (w *bitWriter) put(v uint64, k int) {
	for i := k - 1; i >= 0; i-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		if v>>i&1 == 1 {
			w.b[len(w.b)-1] |= 0x80 >> (w.n % 8)
		}
		w.n++
	}
}

func (w *bitWriter) bytes() []byte { return w.b }

// codeword writes v in the code codebook names: a Rice code below the
// switch, past it the exp-Golomb code.
func (w *bitWriter) codeword(codebook uint8, v uint32) {
	switchBits := uint32(codebook&3) + 1
	rice := uint32(codebook >> 5)
	exp := uint32(codebook >> 2 & 7)
	switchVal := switchBits << rice
	if v >= switchVal {
		v -= switchVal - 1<<exp
		e := uint32(bits.Len32(v)) - 1 //nolint:gosec // at most 31
		w.put(0, int(e-exp+switchBits))
		w.put(uint64(v), int(e+1))
		return
	}
	w.put(0, int(v>>rice))
	w.put(1, 1)
	w.put(uint64(v&(1<<rice-1)), int(rice))
}
