package media

import (
	"math"
	"time"

	"github.com/gen2brain/vpx/vp8"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/yuv"
)

// vp8Codec decodes VP8, whose frame header has 14 bits for each side.
var vp8Codec = pictureCodec{
	open:      func(demux.Track) (pictureDecoder, error) { return &vp8Decoder{}, nil },
	maxWidth:  math.MaxUint16 >> 2,
	maxHeight: math.MaxUint16 >> 2,
	maxPixels: vp8MaxPixels,
}

// vp8MaxPixels is the largest frame decoded, one of 8192x4352.
const vp8MaxPixels = 8192 * 4352

type vp8Decoder struct {
	dec     vp8.Decoder
	picture yuv.Picture
	out     [1]*yuv.Picture
}

// Decode decodes a frame. One that is not shown, which only later frames
// predict from, completes no picture.
func (d *vp8Decoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	d.dec.FrameSizeLimit = vp8MaxPixels
	p, err := d.dec.DecodeFrame(packet)
	if err != nil || p == nil {
		return nil, err
	}
	d.picture = yuv.Picture{
		Width: p.Width, Height: p.Height, Y: p.Y, Cb: p.U, Cr: p.V,
		StrideY: p.YStride, StrideC: p.UVStride, ChromaX: 1, ChromaY: 1, PTS: pts,
	}
	d.out[0] = &d.picture
	return d.out[:], nil
}

// Flush is nothing: VP8 codes its frames in display order.
func (d *vp8Decoder) Flush() []*yuv.Picture { return nil }

// Reset does nothing: a keyframe replaces every reference.
func (d *vp8Decoder) Reset() {}
