// Package dav1d is a pure Go port of dav1d 1.5.3, the AV1 decoder of
// VideoLAN: AV1 bitstreams of OBUs in, pictures out, bit-exact with dav1d.
// See README.lys-lib.md for what is ported and what lys changed.
package dav1d

import (
	"fmt"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/decode"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// Layout is a picture's chroma layout.
type Layout uint8

// The chroma layouts, numbered as dav1d's Dav1dPixelLayout.
const (
	I400 Layout = Layout(levels.PixelLayoutI400)
	I420 Layout = Layout(levels.PixelLayoutI420)
	I422 Layout = Layout(levels.PixelLayoutI422)
	I444 Layout = Layout(levels.PixelLayoutI444)
)

// Settings mirror the Dav1dSettings libavif sets: OperatingPoint selects
// the operating point of a scalable stream, AllLayers outputs every
// spatial layer instead of only the highest of that operating point, and
// FrameSizeLimit is the most pixels a frame (after superres) may have,
// checked before anything is allocated for it. A FrameSizeLimit of 0 is
// DefaultFrameSizeLimit. Threads is the most goroutines a frame decodes on,
// the caller's included, as Dav1dSettings.n_threads: 0 is
// parallel.Background, leaving a processor to a frame loop, and 1 decodes on the calling
// goroutine alone. Tile columns decode in parallel, and each superblock
// row's in-loop filters run while the next rows decode; the output does not
// depend on Threads. The zero value is libavif's default.
type Settings struct {
	OperatingPoint int
	AllLayers      bool
	FrameSizeLimit int
	Threads        int
}

// DefaultFrameSizeLimit is the frame size limit of a zero Settings:
// 16384x16384 pixels, libavif's default image size limit.
const DefaultFrameSizeLimit = decode.DefaultFrameSizeLimit

// Picture is a decoded frame. Planes hold the samples of Y, U and V as
// uint16 at every bit depth, Stride is in samples; U and V are nil for
// I400. Width and Height are the frame's size after super-resolution.
type Picture struct {
	Width, Height int
	BitDepth      int
	Layout        Layout
	Planes        [3][]uint16
	Stride        [3]int

	ColorPrimaries          uint8
	TransferCharacteristics uint8
	MatrixCoefficients      uint8
	FullRange               bool
	ChromaSamplePosition    uint8
	SpatialID               uint8

	out *decode.Output
}

// Release returns the picture's planes to the decoder's pool. The picture
// is unusable afterwards; a second call does nothing. It may be called from
// any goroutine.
func (p *Picture) Release() {
	if p.out != nil {
		p.out.Release()
	}
	p.Planes = [3][]uint16{}
}

func newPicture(o *decode.Output) *Picture {
	seq := o.SeqHdr
	return &Picture{
		Width: o.Width, Height: o.Height, BitDepth: o.BitDepth, Layout: Layout(o.Layout),
		Planes: o.Planes, Stride: o.Stride,
		ColorPrimaries: uint8(seq.Pri), TransferCharacteristics: uint8(seq.Trc), MatrixCoefficients: uint8(seq.Mtrx),
		FullRange: seq.ColorRange, ChromaSamplePosition: uint8(seq.Chr), SpatialID: uint8(o.SpatialID),
		out: o,
	}
}

// Decoder decodes a sequence of temporal units, as an animated AVIF's
// samples, one at a time. It is not safe for concurrent use; the pictures
// it returns are independent of it and may be used and released anywhere.
type Decoder struct {
	d *decode.Decoder
}

// NewDecoder returns a decoder with the given settings.
func NewDecoder(s Settings) *Decoder {
	return &Decoder{d: decode.New(decode.Settings{OperatingPoint: s.OperatingPoint, AllLayers: s.AllLayers, FrameSizeLimit: s.FrameSizeLimit, Threads: s.Threads})}
}

func wrap(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("dav1d: %w", err)
}

// Decode takes one temporal unit, a sequence of OBUs in the low-overhead
// format, and returns the first picture it outputs, or nil and no error
// when it outputs none. Next returns the unit's further pictures.
func (d *Decoder) Decode(tu []byte) (*Picture, error) {
	if len(tu) == 0 {
		return nil, fmt.Errorf("dav1d: empty temporal unit")
	}
	if err := d.d.SendData(tu); err != nil {
		return nil, wrap(err)
	}
	return d.Next()
}

// Next returns the next picture the temporal unit last given to Decode
// outputs, as dav1d_get_picture does, and nil and no error when it outputs
// no more.
func (d *Decoder) Next() (*Picture, error) {
	o, err := d.d.GetPicture()
	if err != nil {
		return nil, wrap(err)
	}
	if o == nil {
		return nil, nil
	}
	return newPicture(o), nil
}

// DecodeStill decodes data, an AV1 bitstream of OBUs as an AVIF item
// holds, and returns the first picture dav1d outputs for it.
func DecodeStill(data []byte, s Settings) (*Picture, error) {
	d := NewDecoder(s)
	defer d.d.Close()
	p, err := d.Decode(data)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("dav1d: the bitstream shows no frame")
	}
	return p, nil
}
