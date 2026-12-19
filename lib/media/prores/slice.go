package prores

import (
	"encoding/binary"
	"math/bits"

	"github.com/stubbedev/lys/lib/media/internal/dct"
	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// plane is one of a frame's planes.
type plane uint8

const (
	planeY plane = iota
	planeCb
	planeCr
)

// The codebooks of the adaptive Rice and exp-Golomb code: a byte of the
// Rice order in its top three bits, the exp-Golomb order in the next
// three and the prefix that switches between them in the last two.
const firstDCCodebook = 0xb8

var (
	dcCodebooks    = [...]uint8{0x04, 0x28, 0x28, 0x4d, 0x4d, 0x70, 0x70}
	runCodebooks   = [...]uint8{0x06, 0x06, 0x05, 0x05, 0x04, 0x29, 0x29, 0x29, 0x29, 0x28, 0x28, 0x28, 0x28, 0x28, 0x28, 0x4c}
	levelCodebooks = [...]uint8{0x04, 0x0a, 0x05, 0x06, 0x04, 0x28, 0x28, 0x28, 0x28, 0x4c}
	// progressiveScan and interlacedScan are the natural positions of
	// a block's coefficients in the order a slice codes them.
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
	// maxCodeBits bounds the bits one exp-Golomb code takes.
	maxCodeBits = 31
	// coefScale takes a level times its quantizer to the orthonormal
	// DCT's coefficient: the levels count quarter steps of it.
	coefScale     = 0.25
	startDCCode   = 5
	startRun      = 4
	startLevel    = 2
	alphaRunBits  = 4
	alphaLongRun  = 11
	maxSliceMBs   = 1 << maxSliceLog2
	blocksPerMB   = 4
	samplesPerMB  = mbSize * mbSize
	maxSliceBlock = maxSliceMBs * blocksPerMB
)

// worker is the scratch one goroutine decodes slices with.
type worker struct {
	r      msb.Reader
	levels [maxSliceBlock * 64]int32
	alpha  [maxSliceMBs * samplesPerMB]uint16
	block  [64]float32
}

// slice decodes one slice into the frame: its header, then its Y, Cb,
// Cr and alpha data, each the size the header gives.
func (d *Decoder) slice(w *worker, s *slice, h *header, bottom bool) error {
	b := s.data
	if len(b) < sliceHeader {
		return invalid("a slice of %d bytes", len(b))
	}
	hdr := int(b[0] >> 3)
	if hdr < sliceHeader || hdr > len(b) {
		return invalid("a slice header of %d bytes in %d", hdr, len(b))
	}
	qscale := int32(min(max(b[1], 1), maxQScale))
	if qscale > qscaleSplit {
		qscale = (qscale - 96) << 2
	}
	sizes := [4]int{int(binary.BigEndian.Uint16(b[2:])), int(binary.BigEndian.Uint16(b[4:]))}
	rest := len(b) - hdr - sizes[0] - sizes[1]
	sizes[2] = rest
	if hdr >= sliceHeaderV {
		sizes[2] = int(binary.BigEndian.Uint16(b[6:]))
	}
	sizes[3] = rest - sizes[2]
	if rest < 0 || sizes[3] < 0 {
		return invalid("plane data of %v bytes in a slice of %d", sizes, len(b))
	}
	b = b[hdr:]
	scan := &progressiveScan
	if h.scan != Progressive {
		scan = &interlacedScan
	}
	mbs := 1 << s.log2Count
	f := &d.frame
	chromaLog2 := 1
	if h.chroma == Chroma444 {
		chromaLog2 = 2
	}
	for p, part := range [...]struct {
		plane  plane
		matrix *[matrixSize]uint8
		log2   int
		dst    []uint16
		stride int
	}{
		{planeY, &h.luma, 2, f.Y, f.Stride},
		{planeCb, &h.chroma8, chromaLog2, f.Cb, f.ChromaStride},
		{planeCr, &h.chroma8, chromaLog2, f.Cr, f.ChromaStride},
	} {
		data := b[:sizes[p]]
		b = b[sizes[p]:]
		if err := d.planeData(w, data, s, mbs, part.plane, part.matrix, qscale, scan, part.log2, part.dst, part.stride, bottom); err != nil {
			return err
		}
	}
	if h.alpha == NoAlpha {
		return nil
	}
	return d.alpha(w, b[:sizes[3]], s, mbs, h.alpha, bottom)
}

// planeData decodes one plane's data of a slice: the DC levels of its
// blocks, their AC levels interleaved, then each block dequantized and
// transformed into dst.
func (d *Decoder) planeData(w *worker, data []byte, s *slice, mbs int, p plane, matrix *[matrixSize]uint8, qscale int32, scan *[64]uint8, log2PerMB int, dst []uint16, stride int, bottom bool) error {
	perMB := 1 << log2PerMB
	blocks := mbs * perMB
	levels := w.levels[:blocks*64]
	clear(levels)
	if len(data) > 0 {
		w.r.Reset(data)
		if !readDCs(&w.r, levels, blocks) || !readACs(&w.r, levels, blocks, scan) || w.r.Overrun() {
			return invalid("the levels of plane %d run past its %d bytes or their bound", p, len(data))
		}
	}
	var q [64]float32
	for i, m := range matrix {
		q[i] = float32(int32(m)*qscale) * coefScale
	}
	for k := range blocks {
		m, kb := k/perMB, k%perMB
		var bx, by int
		switch {
		case p == planeY:
			bx, by = m*mbSize+kb&1*blockSize, kb>>1*blockSize
		case perMB == 2:
			bx, by = m*blockSize, kb*blockSize
		default:
			bx, by = m*mbSize+kb>>1*blockSize, kb&1*blockSize
		}
		if p == planeY || perMB == 4 {
			bx += s.mbx * mbSize
		} else {
			bx += s.mbx * blockSize
		}
		lv := (*[64]int32)(levels[k*64 : k*64+64])
		if d.observe != nil {
			d.observe(p, bottom, bx, s.mby*mbSize+by, lv)
		}
		for i, v := range lv {
			w.block[i] = float32(v) * q[i]
		}
		dct.Inverse(&w.block)
		for y := range blockSize {
			row := rowOf(s.mby*mbSize+by+y, bottom, d.frame.Scan)
			out := dst[row*stride+bx : row*stride+bx+blockSize]
			for x := range out {
				out[x] = sample(w.block[y*blockSize+x])
			}
		}
	}
	return nil
}

// rowOf is the plane row of line y of a picture: itself in a frame, in
// a field every other row from the top or the second.
func rowOf(y int, bottom bool, scan Scan) int {
	if scan == Progressive {
		return y
	}
	if bottom {
		return 2*y + 1
	}
	return 2 * y
}

// sample is a transformed value as a 10-bit sample: rounded, offset to
// mid-scale and clipped to the codes video samples take.
func sample(v float32) uint16 {
	return uint16(min(max(v+sampleBias+0.5, sampleMin), sampleClip+0.5))
}

// codeword reads one value of the code codebook names: q zero bits and
// a one, then the Rice order's bits, for q up to the switch; past it
// the exp-Golomb code. It fails a code longer than maxCodeBits, which a
// 32-bit window bounds.
func codeword(r *msb.Reader, codebook uint8) (uint32, bool) {
	switchBits := uint(codebook & 3)
	rice := uint(codebook >> 5)
	exp := uint(codebook >> 2 & 7)
	q := uint(bits.LeadingZeros32(uint32(r.Peek(32)))) //nolint:gosec // 32 bits
	switch {
	case q > switchBits:
		n := exp - switchBits + q<<1
		if n > maxCodeBits {
			return 0, false
		}
		return uint32(r.Read(n)) - 1<<exp + uint32(switchBits+1)<<rice, true //nolint:gosec // at most 25 bits
	case rice > 0:
		r.Skip(q + 1)
		return uint32(q<<rice) + uint32(r.Read(rice)), true //nolint:gosec // at most 25 bits
	}
	r.Skip(q + 1)
	return uint32(q), true //nolint:gosec // at most 32
}

// readDCs reads the DC levels of blocks blocks: the first coded on its
// own, each after it as a difference from the one before, its sign
// carried over.
func readDCs(r *msb.Reader, levels []int32, blocks int) bool {
	code, ok := codeword(r, firstDCCodebook)
	if !ok {
		return false
	}
	prev := int16(code>>1) ^ -int16(code&1) //nolint:gosec // the stream's 16-bit DC
	levels[0] = int32(prev)
	code = startDCCode
	sign := int16(0)
	for i := 1; i < blocks; i++ {
		if code, ok = codeword(r, dcCodebooks[min(code, uint32(len(dcCodebooks)-1))]); !ok {
			return false
		}
		if code == 0 {
			sign = 0
		} else {
			sign ^= -int16(code & 1)
		}
		prev += (int16((code+1)>>1) ^ sign) - sign //nolint:gosec // the stream's 16-bit DC
		levels[i*64] = int32(prev)
	}
	return true
}

// readACs reads the AC levels of blocks blocks, a power of two of them,
// interleaved: runs and levels in turn, each coded through the codebook
// the one before chose, until the bits left are all zero.
func readACs(r *msb.Reader, levels []int32, blocks int, scan *[64]uint8) bool {
	log2 := bits.TrailingZeros(uint(blocks))
	mask := blocks - 1
	maxPos := 64 << log2
	run, level := uint32(startRun), uint32(startLevel)
	for pos := mask; ; {
		left := r.Left()
		if left <= 0 || left < 32 && r.Peek(uint(left)) == 0 {
			return true
		}
		var ok bool
		if run, ok = codeword(r, runCodebooks[min(run, uint32(len(runCodebooks)-1))]); !ok {
			return false
		}
		pos += int(run) + 1
		if pos >= maxPos {
			return false
		}
		if level, ok = codeword(r, levelCodebooks[min(level, uint32(len(levelCodebooks)-1))]); !ok {
			return false
		}
		level++
		v := int32(level) //nolint:gosec // at most 2^25
		if r.Flag() {
			v = -v
		}
		levels[(pos&mask)<<6+int(scan[pos>>log2])] = v
	}
}

// alpha decodes a slice's alpha data into the frame: differences from
// the sample before, short or full, and runs of the same sample, from
// full scale on, raster order over the slice's 16 rows.
func (d *Decoder) alpha(w *worker, data []byte, s *slice, mbs int, depth Alpha, bottom bool) error {
	n := mbs * samplesPerMB
	out := w.alpha[:n]
	if len(data) == 0 {
		for i := range out {
			out[i] = SampleMax
		}
	} else {
		w.r.Reset(data)
		unpackAlpha(&w.r, out, depth)
		if w.r.Overrun() {
			return invalid("the alpha runs past its %d bytes", len(data))
		}
	}
	width := mbs * mbSize
	for y := range mbSize {
		row := rowOf(s.mby*mbSize+y, bottom, d.frame.Scan)
		copy(d.frame.A[row*d.frame.Stride+s.mbx*mbSize:], out[y*width:(y+1)*width])
	}
	return nil
}

func unpackAlpha(r *msb.Reader, out []uint16, depth Alpha) {
	full, short := uint(8), uint(4)
	if depth == Alpha16 {
		full, short = 16, 7
	}
	mask := int(1)<<full - 1
	value := mask
	put := func() uint16 {
		if depth == Alpha16 {
			return uint16(value >> 6) //nolint:gosec // 10 bits
		}
		return uint16(value<<2 | value>>6) //nolint:gosec // 10 bits
	}
	for i := 0; i < len(out); {
		for {
			var delta int
			if r.Flag() {
				delta = r.Int(full)
			} else {
				delta = r.Int(short)
				neg := delta&1 == 1
				delta = (delta + 2) >> 1
				if neg {
					delta = -delta
				}
			}
			value = (value + delta) & mask
			out[i] = put()
			i++
			if i >= len(out) {
				return
			}
			if r.Left() <= 0 || !r.Flag() {
				break
			}
		}
		run := r.Int(alphaRunBits)
		if run == 0 {
			run = r.Int(alphaLongRun)
		}
		run = min(run, len(out)-i)
		v := put()
		for range run {
			out[i] = v
			i++
		}
	}
}
