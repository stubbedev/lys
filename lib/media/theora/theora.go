// Package theora decodes Theora video (the Xiph.Org Theora I
// specification, bitstream versions 3.2.x) in pure Go: every pixel
// format, intra and inter frames, the golden frame, the loop filter and
// the picture region. Decoding is defined exactly, so the pictures are
// those of any other conforming decoder, byte for byte.
//
//	d, err := theora.NewDecoder(id, comment, setup)
//	pictures, err := d.Decode(packet.Data, packet.PTS)
package theora

import (
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/internal/theorahead"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// ErrInvalidHeader is a header NewDecoder cannot read, and
// ErrInvalidFrame a packet that breaks the format; errors wrap them with
// what was wrong.
var (
	ErrInvalidHeader = errors.New("invalid Theora header")
	ErrInvalidFrame  = errors.New("invalid Theora frame")
)

// The bounds of a coded frame NewDecoder accepts.
const (
	MaxWidth  = 8192
	MaxHeight = 8192
	MaxPixels = 8192 * 4320
)

// Decoder decodes one stream's packets. It belongs to one goroutine.
type Decoder struct {
	info   theorahead.Info
	setup  setup
	layout layout
	r      msb.Reader

	// frames are the golden and previous frame and one to decode into.
	// golden and previous are nil until a keyframe is decoded.
	frames           [3]*frame
	golden, previous *frame

	header  frameHeader
	blocks  []blockState
	coeffs  []coefficients
	coded   []int32
	active  []int32
	sbCoded []superblockCoding
	modes   []mode
	taper   taper

	picture yuv.Picture
	out     [1]*yuv.Picture
}

// NewDecoder parses the stream's identification, comment and setup
// headers.
func NewDecoder(id, comment, setupHeader []byte) (*Decoder, error) {
	info, err := theorahead.Parse(id)
	if err != nil {
		return nil, fmt.Errorf("theora: identification header: %w: %w", ErrInvalidHeader, err)
	}
	if info.CodedWidth > MaxWidth || info.CodedHeight > MaxHeight || info.CodedWidth*info.CodedHeight > MaxPixels {
		return nil, fmt.Errorf("theora: a coded frame of %dx%d is past the %dx%d of %d pixels decoded: %w", info.CodedWidth, info.CodedHeight, MaxWidth, MaxHeight, MaxPixels, ErrInvalidHeader)
	}
	if _, err := theorahead.Body(comment, theorahead.Comment); err != nil {
		return nil, fmt.Errorf("theora: comment header: %w: %w", ErrInvalidHeader, err)
	}
	body, err := theorahead.Body(setupHeader, theorahead.Setup)
	if err != nil {
		return nil, fmt.Errorf("theora: setup header: %w: %w", ErrInvalidHeader, err)
	}
	d := &Decoder{info: info}
	if err := d.setup.parse(body); err != nil {
		return nil, fmt.Errorf("theora: setup header of %d bytes: %w", len(setupHeader), err)
	}
	d.layout = newLayout(info)
	for i := range d.frames {
		d.frames[i] = d.layout.newFrame()
	}
	n := len(d.layout.order)
	d.blocks = make([]blockState, n)
	d.coeffs = make([]coefficients, n)
	d.coded = make([]int32, 0, n)
	d.active = make([]int32, 0, n)
	d.sbCoded = make([]superblockCoding, len(d.layout.superblocks))
	d.modes = make([]mode, len(d.layout.macroblocks))
	return d, nil
}

// Decode decodes one packet and returns its picture, cropped to the
// stream's picture region and valid until the next call. An empty packet
// repeats the picture before. Frames before the first keyframe after
// NewDecoder or Reset have nothing to be predicted from and yield no
// picture. An invalid packet leaves the decoder as it was, the next one
// predicted from the frame before it.
func (d *Decoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	if err := d.decode(packet); err != nil {
		return nil, fmt.Errorf("theora: packet of %d bytes: %w", len(packet), err)
	}
	if d.previous == nil {
		return nil, nil
	}
	d.show(d.previous, pts)
	d.out[0] = &d.picture
	return d.out[:], nil
}

// Flush returns the pictures held back for reordering, which Theora has
// none of.
func (d *Decoder) Flush() []*yuv.Picture { return nil }

// Reset forgets the frames decoded so far, for a seek: decoding restarts
// at the next keyframe.
func (d *Decoder) Reset() { d.golden, d.previous = nil, nil }

func (d *Decoder) decode(packet []byte) error {
	if len(packet) == 0 || d.previous == nil && !theorahead.IsKeyframe(packet) && !theorahead.IsHeader(packet) {
		return nil
	}
	if err := d.parse(packet); err != nil {
		for _, b := range d.coded {
			d.coeffs[b] = coefficients{}
		}
		return err
	}
	if len(d.coded) == 0 {
		return nil
	}
	f := d.spare()
	d.reconstruct(f)
	if !d.header.inter {
		d.golden = f
	}
	d.previous = f
	return nil
}

// spare is a frame that is not a reference.
func (d *Decoder) spare() *frame {
	for _, f := range d.frames {
		if f != d.golden && f != d.previous {
			return f
		}
	}
	panic("theora: three frames for two references")
}

func (d *Decoder) show(f *frame, pts time.Duration) {
	xs, ys := d.info.Format.Shifts()
	crop := func(p *plane, xs, ys uint) []uint8 {
		return p.pix[(d.info.Top>>ys)*p.width+d.info.Left>>xs:]
	}
	d.picture = yuv.Picture{
		Width: d.info.Width, Height: d.info.Height,
		Y: crop(&f[0], 0, 0), Cb: crop(&f[1], xs, ys), Cr: crop(&f[2], xs, ys),
		StrideY: f[0].width, StrideC: f[1].width,
		ChromaX: int(xs), ChromaY: int(ys),
		PTS: pts,
	}
}
