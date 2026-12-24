// Package prores decodes Apple ProRes frames (SMPTE RDD 36) in pure Go,
// as MOV and MP4 files carry them: 422 Proxy, LT, standard and HQ, and
// 4444 and 4444 XQ with their 8 or 16-bit alpha, progressive or
// interlaced. A frame decodes to planes of 10-bit samples: Y, Cb and Cr,
// the chroma planes of a 4:2:2 frame half as wide, and alpha, through
// the inverse DCT the standard defines, computed in float32 and
// rounded.
//
// Every size the frame states is checked against the bytes that hold it
// and against MaxWidth, MaxHeight and MaxPixels before anything is
// allocated for it, so a damaged frame fails with ErrInvalidFrame
// instead of exhausting memory.
//
//	d := prores.NewDecoder()
//	f, err := d.Decode(packet.Data)
//	y, cb, cr, a := f.Y, f.Cb, f.Cr, f.A
package prores

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"

	"github.com/stubbedev/lys/lib/media/internal/proresframe"
)

// ErrInvalidFrame is a frame that breaks the format; Decode's errors
// wrap it with what was wrong.
var ErrInvalidFrame = errors.New("invalid ProRes frame")

// The bounds of a frame Decode decodes: 8K UHD and any frame no larger.
const (
	MaxWidth  = 8192
	MaxHeight = 8192
	MaxPixels = 8192 * 4320
)

const (
	frameHeaderSize = 20
	matrixSize      = 64
	maxVersion      = 1
	defaultQuant    = 4
	pictureHeader   = 8
	sliceHeader     = 6
	sliceHeaderV    = 8
	maxSliceLog2    = 3
	mbSize          = 16
	blockSize       = 8
	// SampleMax is a sample's full scale, 10 bits; decoded video
	// samples lie in 4 to 1019, the codes past them being reserved.
	SampleMax   = 1023
	sampleMin   = 4
	sampleClip  = SampleMax - sampleMin
	sampleBias  = 512
	maxQScale   = 224
	qscaleSplit = 128
)

// Chroma is a frame's chroma sampling.
type Chroma uint8

// The samplings: 4:2:2, its chroma planes half as wide as luma, and
// 4:4:4.
const (
	Chroma422 Chroma = iota + 1
	Chroma444
)

// Scan is how a frame's lines were captured.
type Scan uint8

// The scans: whole frames, and two fields, the top or the bottom one
// first.
const (
	Progressive Scan = iota
	TopFieldFirst
	BottomFieldFirst
)

// Alpha is the depth of a frame's alpha channel as coded.
type Alpha uint8

// The alpha depths: none, 8 bits and 16 bits.
const (
	NoAlpha Alpha = iota
	Alpha8
	Alpha16
)

// Frame is a decoded frame. Its planes hold 10-bit samples row after
// row, Stride samples apart for Y and A and ChromaStride for Cb and Cr;
// rows and columns past Width and Height are padding. A is nil for a
// frame without alpha.
type Frame struct {
	Width, Height int
	Chroma        Chroma
	Scan          Scan
	Alpha         Alpha
	// Matrix is the matrix_coefficients code (ISO/IEC 23091-2) the
	// frame names its colour by: 1 for BT.709, 5 and 6 for BT.601, 9
	// for BT.2020, 0 or 2 for none named.
	Matrix               uint8
	Stride, ChromaStride int
	Y, Cb, Cr, A         []uint16
}

// ChromaWidth is the width of the frame's chroma planes.
func (f *Frame) ChromaWidth() int {
	if f.Chroma == Chroma422 {
		return (f.Width + 1) / 2
	}
	return f.Width
}

// header is what a frame header says.
type header struct {
	width, height int
	chroma        Chroma
	scan          Scan
	alpha         Alpha
	matrix        uint8
	luma, chroma8 [matrixSize]uint8
}

// Decoder decodes one stream's frames into a frame of its own, which
// the next Decode overwrites. Frames are independent of each other; a
// Decoder belongs to one goroutine, and decodes a frame's slices on as
// many as GOMAXPROCS allows.
type Decoder struct {
	frame   Frame
	workers []*worker
	// observe, when set, is given each block's quantized levels in
	// natural order before they dequantize, with the plane, the field
	// and the position in the picture of the block.
	observe func(p plane, bottom bool, x, y int, levels *[64]int32)
}

// NewDecoder makes a decoder; its frame's planes are allocated on the
// first Decode and again when a frame is larger.
func NewDecoder() *Decoder { return &Decoder{} }

func invalid(why string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(why, args...), ErrInvalidFrame)
}

// Decode decodes one frame, a MOV or MP4 sample: its size, "icpf", the
// frame header and its pictures, one or a field each.
func (d *Decoder) Decode(packet []byte) (*Frame, error) {
	if err := d.decode(packet); err != nil {
		return nil, fmt.Errorf("prores: frame of %d bytes: %w", len(packet), err)
	}
	return &d.frame, nil
}

func (d *Decoder) decode(packet []byte) error {
	if len(packet) < proresframe.HeaderSize+frameHeaderSize {
		return invalid("shorter than its headers")
	}
	size := binary.BigEndian.Uint32(packet)
	if int64(size) > int64(len(packet)) || string(packet[4:8]) != proresframe.ID {
		return invalid("a container header of %d bytes and %q", size, packet[4:8])
	}
	packet = packet[:size]
	b := packet[proresframe.HeaderSize:]
	h, hdr, err := parseHeader(b)
	if err != nil {
		return err
	}
	b = b[hdr:]
	fields := 1
	if h.scan != Progressive {
		fields = 2
	}
	if least := fields * (pictureHeader + h.slices()*(2+sliceHeader)); len(b) < least {
		return invalid("%d bytes of pictures for a %dx%d frame, which takes %d at least", len(b), h.width, h.height, least)
	}
	d.layout(h)
	for field := range fields {
		bottom := h.scan == BottomFieldFirst && field == 0 || h.scan == TopFieldFirst && field == 1
		used, err := d.picture(b, &h, bottom)
		if err != nil {
			return fmt.Errorf("picture %d: %w", field, err)
		}
		b = b[used:]
	}
	return nil
}

// parseHeader reads a frame header and returns its size.
func parseHeader(b []byte) (header, int, error) {
	size := int(binary.BigEndian.Uint16(b))
	if size < frameHeaderSize || size > len(b) {
		return header{}, 0, invalid("a frame header of %d bytes in %d", size, len(b))
	}
	if v := binary.BigEndian.Uint16(b[2:]); v > maxVersion {
		return header{}, 0, invalid("bitstream version %d", v)
	}
	h := header{
		width:  int(binary.BigEndian.Uint16(b[8:])),
		height: int(binary.BigEndian.Uint16(b[10:])),
		chroma: Chroma422,
		scan:   Scan(b[12] >> 2 & 3),
		alpha:  Alpha(b[17] & 0xf),
		matrix: b[16],
	}
	if b[12]>>6 == 3 {
		h.chroma = Chroma444
	}
	switch {
	case h.width < 1 || h.height < 1 || h.width > MaxWidth || h.height > MaxHeight || h.width*h.height > MaxPixels:
		return header{}, 0, invalid("a %dx%d frame", h.width, h.height)
	case h.scan > BottomFieldFirst:
		return header{}, 0, invalid("interlace mode 3")
	case h.alpha > Alpha16:
		return header{}, 0, invalid("alpha channel type %d", h.alpha)
	}
	m := b[frameHeaderSize:size]
	for i, flag := range [...]byte{2, 1} {
		dst := &h.luma
		if i == 1 {
			dst = &h.chroma8
		}
		switch {
		case b[19]&flag != 0 && len(m) < matrixSize:
			return header{}, 0, invalid("a quantization matrix past the frame header")
		case b[19]&flag != 0:
			copy(dst[:], m[:matrixSize])
			m = m[matrixSize:]
		case i == 0:
			for k := range dst {
				dst[k] = defaultQuant
			}
		default:
			*dst = h.luma
		}
		if slices.Contains(dst[:], 0) {
			return header{}, 0, invalid("a quantization matrix of a zero entry")
		}
	}
	return h, size, nil
}

// macroblocks is the columns and rows of macroblocks a picture of the
// frame spans, a field's rows for an interlaced frame.
func (h *header) macroblocks() (mbw, mbh int) {
	mbw = (h.width + mbSize - 1) / mbSize
	mbh = (h.height + mbSize - 1) / mbSize
	if h.scan != Progressive {
		mbh = (h.height + 2*mbSize - 1) / (2 * mbSize)
	}
	return mbw, mbh
}

// slices is the fewest slices a picture of the frame holds: a
// macroblock row in slices of the widest size.
func (h *header) slices() int {
	mbw, mbh := h.macroblocks()
	return mbh * ((mbw + 1<<maxSliceLog2 - 1) >> maxSliceLog2)
}

// layout sizes the frame's planes for h, macroblock-padded, allocating
// them anew only when they grow.
func (d *Decoder) layout(h header) {
	f := &d.frame
	mbw := (h.width + mbSize - 1) / mbSize
	rows := (h.height + mbSize - 1) / mbSize * mbSize
	if h.scan != Progressive {
		rows = (h.height + 2*mbSize - 1) / (2 * mbSize) * 2 * mbSize
	}
	f.Width, f.Height, f.Chroma, f.Scan, f.Alpha, f.Matrix = h.width, h.height, h.chroma, h.scan, h.alpha, h.matrix
	f.Stride = mbw * mbSize
	f.ChromaStride = f.Stride
	if h.chroma == Chroma422 {
		f.ChromaStride /= 2
	}
	f.Y = grow(f.Y, f.Stride*rows)
	f.Cb = grow(f.Cb, f.ChromaStride*rows)
	f.Cr = grow(f.Cr, f.ChromaStride*rows)
	if h.alpha == NoAlpha {
		f.A = nil
		return
	}
	f.A = grow(f.A, f.Stride*rows)
}

func grow(s []uint16, n int) []uint16 {
	if cap(s) < n {
		return make([]uint16, n)
	}
	return s[:n]
}

// slice is one slice of a picture: its bytes and the macroblocks it
// covers.
type slice struct {
	data      []byte
	mbx, mby  int
	log2Count int
}

// picture decodes the picture at the start of b, a frame or one field,
// the bottom one if bottom, and returns its size.
func (d *Decoder) picture(b []byte, h *header, bottom bool) (int, error) {
	if len(b) < pictureHeader {
		return 0, invalid("%d bytes where a picture header belongs", len(b))
	}
	hdr := int(b[0] >> 3)
	size := int(binary.BigEndian.Uint32(b[1:]))
	if hdr < pictureHeader || size < hdr || size > len(b) {
		return 0, invalid("a picture of %d bytes, its header %d, in %d", size, hdr, len(b))
	}
	log2W, log2H := int(b[7]>>4), int(b[7]&0xf)
	if log2W > maxSliceLog2 || log2H != 0 {
		return 0, invalid("slices of 2^%d by 2^%d macroblocks", log2W, log2H)
	}
	mbw, mbh := h.macroblocks()
	count := mbh * (mbw>>log2W + popcount(mbw&(1<<log2W-1)))
	index := b[hdr:size]
	if len(index) < 2*count {
		return 0, invalid("a slice table of %d slices in %d bytes", count, len(index))
	}
	data := index[2*count:]
	list := make([]slice, 0, count)
	for mby := range mbh {
		log2 := log2W
		for mbx := 0; mbx < mbw; mbx += 1 << log2 {
			for mbw-mbx < 1<<log2 {
				log2--
			}
			n := int(binary.BigEndian.Uint16(index[2*len(list):]))
			if n > len(data) {
				return 0, invalid("slice %d of %d bytes in %d", len(list), n, len(data))
			}
			list = append(list, slice{data: data[:n], mbx: mbx, mby: mby, log2Count: log2})
			data = data[n:]
		}
	}
	if err := d.slices(list, h, bottom); err != nil {
		return 0, err
	}
	return size, nil
}

func popcount(x int) int {
	n := 0
	for ; x != 0; x &= x - 1 {
		n++
	}
	return n
}

// slices decodes a picture's slices, split by rows among the workers.
func (d *Decoder) slices(all []slice, h *header, bottom bool) error {
	n := min(runtime.GOMAXPROCS(0), max(len(all)/8, 1))
	for len(d.workers) < n {
		d.workers = append(d.workers, &worker{})
	}
	errs := make([]error, n)
	var wg sync.WaitGroup
	for w := range n {
		lo, hi := w*len(all)/n, (w+1)*len(all)/n
		wk := d.workers[w]
		run := func() {
			for i := lo; i < hi; i++ {
				if err := d.slice(wk, &all[i], h, bottom); err != nil {
					errs[w] = fmt.Errorf("slice %d: %w", i, err)
					return
				}
			}
		}
		if w == n-1 {
			run()
			continue
		}
		wg.Go(run)
	}
	wg.Wait()
	return errors.Join(errs...)
}
