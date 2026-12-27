package media

import (
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/media/demux"
	"github.com/stubbedev/lys/lib/media/screenvideo"
	"github.com/stubbedev/lys/lib/media/screenvideo/screenhead"
)

// The codecs of Flash's screen captures.
var (
	screenVideoCodec  = screenCodec(screenvideo.NewDecoder)
	screenVideo2Codec = screenCodec(screenvideo.NewDecoder2)
)

func screenCodec(decoder func() *screenvideo.Decoder) cpuCodec {
	return cpuCodec{
		open:      func(demux.Track) (packetDecoder, error) { return screenDecoder{decoder()}, nil },
		maxWidth:  screenhead.MaxSide,
		maxHeight: screenhead.MaxSide,
		maxPixels: screenhead.MaxSide * screenhead.MaxSide,
	}
}

type screenDecoder struct{ d *screenvideo.Decoder }

func (s screenDecoder) decode(dst *image.RGBA, frame codedFrame) error {
	if err := s.d.Decode(frame.data, frame.key); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidFrame, err)
	}
	p := s.d.Picture()
	if err := checkFrameBuffer(dst, p.Rect.Dx(), p.Rect.Dy()); err != nil {
		return err
	}
	row := 4 * p.Rect.Dx()
	for y := range p.Rect.Dy() {
		copy(dst.Pix[y*dst.Stride:][:row], p.Pix[y*p.Stride:])
	}
	return nil
}
