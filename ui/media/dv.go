package media

import (
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/dv"
)

var dvCodec = cpuCodec{
	open:         func(demux.Track) (packetDecoder, error) { return &dvDecoder{}, nil },
	maxWidth:     dv.MaxWidth,
	maxHeight:    dv.MaxHeight,
	maxPixels:    dv.MaxPixels,
	appendFrames: dv.AppendVideoFrames,
	aspect:       dv.Aspect,
}

type dvDecoder struct{ dv.Decoder }

func (d *dvDecoder) decode(dst *image.RGBA, frame codedFrame) error {
	f, err := d.Decode(frame.data)
	if err != nil {
		return err
	}
	p := f.Picture
	if p.Rect.Size() != dst.Rect.Size() {
		return fmt.Errorf("a %v frame in a %v track: %w", p.Rect.Size(), dst.Rect.Size(), dv.ErrInvalidFrame)
	}
	layout := planeLayout{width: p.Rect.Dx(), height: p.Rect.Dy(), xs: 1}
	switch p.SubsampleRatio {
	case image.YCbCrSubsampleRatio411:
		layout.xs = 2
	case image.YCbCrSubsampleRatio420:
		layout.ys = 1
	}
	yuvToRGBA(dst, p.Y, p.Cb, p.Cr, layout)
	return nil
}
