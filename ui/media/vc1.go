package media

import (
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/vc1"
)

var vc1Codec = pictureCodec{
	open: func(t demux.Track) (pictureDecoder, error) {
		d, err := vc1.NewDecoder(t.CodecName, t.Config, t.Width, t.Height)
		if err != nil {
			return nil, err
		}
		return &reorderedDecoder{pictureDecoder: d}, nil
	},
	maxWidth:  vc1.MaxWidth,
	maxHeight: vc1.MaxHeight,
	maxPixels: vc1.MaxPixels,
	hdBT709:   true,
}
