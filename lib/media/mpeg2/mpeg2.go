// Package mpeg2 decodes MPEG-1 and MPEG-2 video (ISO/IEC 11172-2 and
// 13818-2, Rec. ITU-T H.262) in pure Go, written from H.262 (07/1995):
// the Simple, Main and 4:2:2 profiles, 4:2:0 and 4:2:2, I, P and B
// pictures, progressive and interlaced frame pictures and pairs of field
// pictures.
//
// Pictures come out in display order, so a packet's own may be held back
// until the next one that is no B picture. A slice that does not decode
// is concealed from the reference picture and does not fail the stream.
// MPEG-1's D pictures, 4:4:4 and the scalable extensions are
// ErrUnsupported.
//
//	d := mpeg2.NewDecoder()
//	pictures, err := d.Decode(packet.Data, packet.PTS)
//	...
//	pictures = d.Flush()
package mpeg2

import (
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/media/yuv"
)

var (
	// ErrInvalidPacket is a packet that breaks the format; the errors
	// of Decode and ParseSequence wrap it with what was wrong.
	ErrInvalidPacket = errors.New("invalid MPEG-2 video")
	// ErrUnsupported is video of a profile or picture type this package
	// does not decode.
	ErrUnsupported = errors.New("unsupported MPEG-2 video")
)

// The bounds of a picture Decode decodes, beyond the 1920x1152 of the
// High level.
const (
	MaxWidth  = 4096
	MaxHeight = 4096
	MaxPixels = 4096 * 2304
)

// sequenceState is how far the decoder is with the last sequence header.
type sequenceState uint8

const (
	noSequence sequenceState = iota
	sequenceRead
	sequenceActive
)

// Decoder decodes one stream's pictures in order. It belongs to one
// goroutine.
type Decoder struct {
	tables *tables
	slice  slice

	// call numbers the calls that hand out pictures, out holds the
	// current one's and pts its packet's.
	call int
	out  []*yuv.Picture
	pts  time.Duration
	// recognised is set once the packet has a picture that was decoded,
	// or rightly dropped.
	recognised bool

	// coded is the last sequence header with its extensions, active the
	// one the frames are laid out for.
	coded, active sequence
	// sequences is how far coded is: none read, one read, or in effect.
	sequences sequenceState
	matrices  matrices
	// atSequence is set from a sequence header to the picture after it.
	atSequence bool
	gop        groupOfPictures
	layout     layout
	frames     []*frame
	// older and newer are the last two anchors (I or P) in coding
	// order. held is set while newer is yet to be handed out.
	older, newer *frame
	held         bool

	picture picture
	state   pictureState
	// open is the frame being decoded: a frame picture's until it ends,
	// a field picture's until both fields have.
	open *frame
}

// pictureState is how far the decoder is with the last picture header.
type pictureState uint8

const (
	noPicture pictureState = iota
	// headed is a picture whose slices have not begun.
	headed
	decoding
	// skipped is a picture whose slices are passed over: one that needs
	// a reference there is none of, or one that is invalid.
	skipped
)

// NewDecoder makes a decoder. The stream itself carries the headers that
// configure it.
func NewDecoder() *Decoder { return &Decoder{tables: sharedTables()} }

// Decode decodes a packet, a coded picture or both fields of one with
// the headers before it, and returns the pictures it completes in
// display order, which are valid until the next call. A picture that
// needs a reference from before the stream's start or the last Reset is
// dropped, which is no error; a packet with no picture that decodes is
// one.
func (d *Decoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	d.begin()
	d.pts = pts
	d.recognised = false
	var failure error
	units := unitReader{b: packet}
	for units.next() {
		if err := d.unit(units.code, units.data); err != nil && failure == nil {
			failure = err
		}
	}
	if err := d.endPicture(); err != nil && failure == nil {
		failure = err
	}
	switch {
	case d.recognised || len(d.out) > 0:
		return d.out, nil
	case failure == nil:
		failure = invalid("no picture")
	}
	return nil, fmt.Errorf("mpeg2: packet of %d bytes: %w", len(packet), failure)
}

// Flush ends the stream: it returns the picture held back for
// reordering, if any, valid until the next call.
func (d *Decoder) Flush() []*yuv.Picture {
	d.begin()
	d.closeFrame()
	d.releaseHeld()
	return d.out
}

// Reset forgets the pictures decoded so far, for decoding from a packet
// that does not follow the last one. Pictures are dropped until one that
// needs none before it.
func (d *Decoder) Reset() {
	d.forgetReferences()
	d.open = nil
	d.state = noPicture
	d.gop = groupOfPictures{}
	d.atSequence = false
}

func (d *Decoder) begin() {
	d.call++
	d.out = d.out[:0]
}

func (d *Decoder) forgetReferences() { d.older, d.newer, d.held = nil, nil, false }

func invalid(why string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(why, args...), ErrInvalidPacket)
}

func unsupported(what string) error { return fmt.Errorf("%s: %w", what, ErrUnsupported) }

// unit decodes what one start code begins. A sequence end code needs
// nothing done: what follows begins with a sequence header.
func (d *Decoder) unit(code byte, data []byte) error {
	begin := d.pictureHeader
	switch {
	case code >= sliceStartMin && code <= sliceStartMax:
		return d.decodeSlice(int(code-sliceStartMin), data)
	case code == extensionStart:
		return d.extension(data)
	case code == pictureStart:
	case code == groupStart:
		begin = d.groupHeader
	case code == sequenceStart:
		begin = d.sequenceHeader
	default:
		return nil
	}
	err := d.endPicture()
	return errors.Join(err, begin(data))
}
