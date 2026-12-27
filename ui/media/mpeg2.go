package media

import (
	"bytes"
	"time"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/mpeg2"
	"github.com/stubbedev/lys/lib/media/yuv"
)

var mpeg2Codec = pictureCodec{
	open: func(t demux.Track) (pictureDecoder, error) {
		return &reorderedDecoder{pictureDecoder: &mpeg2Decoder{Decoder: mpeg2.NewDecoder(), config: t.Config}}, nil
	},
	maxWidth:  mpeg2.MaxWidth,
	maxHeight: mpeg2.MaxHeight,
	maxPixels: mpeg2.MaxPixels,
	hdBT709:   true,
}

// mpeg2Decoder decodes the packets of a container that may store the
// sequence header apart from them.
type mpeg2Decoder struct {
	*mpeg2.Decoder
	config []byte
}

var mpeg2SequenceHeader = []byte{0, 0, 1, 0xb3}

func (d *mpeg2Decoder) Decode(packet []byte, pts time.Duration) ([]*yuv.Picture, error) {
	if config := d.config; len(config) > 0 {
		d.config = nil
		if !bytes.HasPrefix(packet, mpeg2SequenceHeader) {
			packet = append(bytes.Clone(config), packet...)
		}
	}
	return d.Decoder.Decode(packet, pts)
}
