package media

import (
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg/msmpeg4"
)

var msmpeg4Codec = pictureCodec{
	open: func(t demux.Track) (pictureDecoder, error) {
		d, err := msmpeg4.NewDecoder(t.CodecName, t.Config, t.Width, t.Height)
		if err != nil {
			return nil, err
		}
		return d, nil
	},
	maxWidth:  msmpeg4.MaxWidth,
	maxHeight: msmpeg4.MaxHeight,
	maxPixels: msmpeg4.MaxPixels,
}
