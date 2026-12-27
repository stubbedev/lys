// Package vp6 decodes On2's VP6 video in pure Go, written from On2's VP6
// Bitstream & Decoder Specification: VP60, VP61 and VP62 as AVI and Flash
// store them, the simple and advanced profiles, coefficients by the
// BoolCoder and by Huffman codes, the golden frame, and the loop filter
// on predictions. The alpha plane of Flash's VP6A is passed over.
//
//	d := vp6.NewDecoder(vp6head.Flash)
//	pictures, err := d.Decode(packet.Data, packet.PTS)
//
// Pictures are whole macroblocks. A container whose video is smaller
// shows their top left.
//
// Where the specification and the files encoders made disagree, the files
// decide: the bounds of the loop filter, the order of the vector
// availabilities, the sign only of vector components that are not zero,
// and VP6.2's variance bound.
package vp6

import (
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/media/vp6/vp6head"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// ErrInvalidFrame is a packet that breaks the format; errors wrap it with
// what was wrong.
var ErrInvalidFrame = errors.New("invalid VP6 frame")

// The bounds of a frame Decode decodes, all that the format can code.
const (
	MaxWidth  = vp6head.MaxSide
	MaxHeight = vp6head.MaxSide
	MaxPixels = MaxWidth * MaxHeight
)

// Decoder decodes one stream's packets. It belongs to one goroutine.
type Decoder struct {
	flavour vp6head.Flavour

	// key is the last keyframe's head and state what the frames since
	// have changed. A frame reads its changes into next, which becomes
	// the state once the frame has decoded.
	key         vp6head.Key
	state, next state

	// frames are the golden and previous frame and one to decode into.
	// golden and previous are nil until a keyframe is decoded.
	frames           [3]*frame
	golden, previous *frame

	// first and second are the partitions' readers.
	first, second boolReader

	bool    boolCoefficients
	huffman huffmanCoefficients
	motions motionField
	dcs     dcField
	trees   [availabilities][modes]modeTree
	coeffs  coefficients
	diff    residual

	picture yuv.Picture
	out     [1]*yuv.Picture
}

// state is what a frame hands on to the next.
type state struct {
	predictor    predictor
	coefficients coefficientModel
	modes        modeWeights
	vectors      [2]vectorProbs
}

// NewDecoder makes a decoder of packets stored as flavour. The stream
// itself carries the rest.
func NewDecoder(flavour vp6head.Flavour) *Decoder { return &Decoder{flavour: flavour} }

// Decode decodes one packet and returns its picture, valid until the next
// call. An empty packet repeats the picture before. Frames before the
// first keyframe after NewDecoder or Reset have nothing to be predicted
// from and yield no picture. An invalid packet leaves the decoder as it
// was, the next one predicted from the frame before it; only a keyframe
// of another size leaves it as Reset does.
func (d *Decoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	if err := d.decode(packet); err != nil {
		return nil, fmt.Errorf("vp6: packet of %d bytes: %w: %w", len(packet), ErrInvalidFrame, err)
	}
	if d.previous == nil {
		return nil, nil
	}
	d.picture = d.previous.picture()
	d.picture.PTS = pts
	d.out[0] = &d.picture
	return d.out[:], nil
}

// Flush returns the pictures held back for reordering, which VP6 has none
// of.
func (d *Decoder) Flush() []*yuv.Picture { return nil }

// Reset forgets the frames decoded so far, for a seek: decoding restarts
// at the next keyframe.
func (d *Decoder) Reset() { d.golden, d.previous = nil, nil }

func (d *Decoder) decode(packet []byte) error {
	data, err := d.flavour.Frame(packet)
	if err != nil || len(data) == 0 {
		return err
	}
	head, err := vp6head.Parse(data, d.key)
	if err != nil {
		return err
	}
	if !head.Keyframe && d.previous == nil {
		return nil
	}
	if head.Keyframe {
		d.resize(head.Key)
	}
	f := d.spare()
	refresh, err := d.frame(f, &head)
	if err != nil {
		return err
	}
	d.key, d.state = head.Key, d.next
	d.previous = f
	if refresh {
		d.golden = f
	}
	return nil
}
