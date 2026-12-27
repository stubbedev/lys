package media

import (
	"image"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/mjpeg"
)

// mjpegCodec decodes Motion JPEG up to the decoder's bounds.
var mjpegCodec = cpuCodec{
	open:      func(demux.Track) (packetDecoder, error) { return &mjpegDecoder{}, nil },
	maxWidth:  mjpeg.MaxWidth,
	maxHeight: mjpeg.MaxHeight,
	maxPixels: mjpeg.MaxPixels,
}

// mjpegDecoder decodes Motion JPEG frames, every one a keyframe.
type mjpegDecoder struct{ mjpeg.Decoder }

func (d *mjpegDecoder) decode(dst *image.RGBA, frame codedFrame) error {
	return d.Decode(dst, frame.data)
}
