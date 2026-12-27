package media

import (
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/vp6"
	"github.com/stubbedev/lys/lib/media/vp6/vp6head"
	"github.com/stubbedev/lys/lib/media/yuv"
)

var vp6Codec = pictureCodec{
	open: func(t demux.Track) (pictureDecoder, error) {
		flavour, ok := vp6head.FlavourOf(t.CodecName)
		if !ok {
			return nil, fmt.Errorf("VP6 stored as %q: %w", t.CodecName, errors.ErrUnsupported)
		}
		return &vp6Decoder{Decoder: vp6.NewDecoder(flavour), width: t.Width, height: t.Height}, nil
	},
	maxWidth:  vp6.MaxWidth,
	maxHeight: vp6.MaxHeight,
	maxPixels: vp6.MaxPixels,
}

// vp6Decoder cuts the pictures, which are whole macroblocks, to the size
// the container gives.
type vp6Decoder struct {
	*vp6.Decoder
	width, height int
}

func (d *vp6Decoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	pictures, err := d.Decoder.Decode(packet, pts)
	for _, p := range pictures {
		p.Width, p.Height = min(p.Width, d.width), min(p.Height, d.height)
	}
	return pictures, err
}
