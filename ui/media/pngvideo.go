package media

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	stdpng "image/png"

	"github.com/stubbedev/lys/lib/media/demux"
)

// pngVideoCodec decodes PNG video sample entries ("png "), each packet
// a complete PNG picture.
var pngVideoCodec = cpuCodec{
	open:      func(demux.Track) (packetDecoder, error) { return &pngVideoDecoder{}, nil },
	maxWidth:  qtMaxWidth,
	maxHeight: qtMaxHeight,
	maxPixels: qtMaxPixels,
}

type pngVideoDecoder struct{}

func (d *pngVideoDecoder) decode(dst *image.RGBA, frame codedFrame) error {
	cfg, err := stdpng.DecodeConfig(bytes.NewReader(frame.data))
	if err != nil {
		return fmt.Errorf("%w: PNG: %w", ErrInvalidFrame, err)
	}
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	if cfg.Width != w || cfg.Height != h {
		return fmt.Errorf("%w: a %dx%d PNG in a %dx%d track", ErrInvalidFrame, cfg.Width, cfg.Height, w, h)
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > qtMaxWidth || cfg.Height > qtMaxHeight || cfg.Width*cfg.Height > qtMaxPixels {
		return fmt.Errorf("%w: a %dx%d PNG past the decoder's bound", ErrInvalidFrame, cfg.Width, cfg.Height)
	}
	pic, err := stdpng.Decode(bytes.NewReader(frame.data))
	if err != nil {
		return fmt.Errorf("%w: PNG: %w", ErrInvalidFrame, err)
	}
	if pic.Bounds().Dx() != w || pic.Bounds().Dy() != h {
		return fmt.Errorf("%w: a %dx%d PNG in a %dx%d track", ErrInvalidFrame, pic.Bounds().Dx(), pic.Bounds().Dy(), w, h)
	}
	draw.Draw(dst, dst.Rect, pic, pic.Bounds().Min, draw.Src)
	return nil
}
