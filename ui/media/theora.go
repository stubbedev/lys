package media

import (
	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/theora"
)

var theoraCodec = pictureCodec{
	open: func(t demux.Track) (pictureDecoder, error) {
		id, comment, setup, err := demux.XiphHeaders(t.Config)
		if err != nil {
			return nil, err
		}
		return theora.NewDecoder(id, comment, setup)
	},
	maxWidth:  theora.MaxWidth,
	maxHeight: theora.MaxHeight,
	maxPixels: theora.MaxPixels,
}
