package imagedecode

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/lys/lib/render"
)

// Moving composites the frames of a picture a document carries, one at a time
// on a canvas of its own. It is for one goroutine at a time.
type Moving struct {
	of     Encoded
	frames *render.Animation
	canvas *render.AnimationDecoder
	conv   *icc.Converter
}

// MovingBytes is about what the picture holds beside its file as it plays, 0
// for one that stands still. It decodes none of its pixels.
func (e Encoded) MovingBytes() int64 {
	holds, err := render.AnimationBytes(bufio.NewReader(bytes.NewReader(e.data)))
	if err != nil {
		return 0
	}
	return int64(min(holds, math.MaxInt64))
}

// errStill is a picture that does not move.
var errStill = errors.New("it does not move")

// Moving is how the picture moves, for one that does (MovingBytes). Each of its
// frames is decoded once, so that none fails as it plays.
func (e Encoded) Moving() (*Moving, error) {
	img, err := render.DecodeImage(e.data)
	if err != nil {
		return nil, fmt.Errorf("imagedecode: reading the frames of %s: %w", nameOf(e.data), err)
	}
	a, ok := img.(*render.Animation)
	if !ok {
		return nil, fmt.Errorf("imagedecode: reading the frames of %s: %w", nameOf(e.data), errStill)
	}
	conv, err := converterBefore(bytes.NewReader(e.data), nameOf(e.data))
	if err != nil && !errors.Is(err, ErrNeedsHelper) {
		return nil, err
	}
	return &Moving{of: e, frames: a, canvas: a.Decoder(), conv: conv}, nil
}

// Len is how many frames there are.
func (m *Moving) Len() int { return m.frames.Len() }

// Loops is how many times they play, 0 for ever.
func (m *Moving) Loops() int { return m.frames.Loops() }

// Hold is how long frame i shows.
func (m *Moving) Hold(i int) time.Duration { return m.frames.Delay(i) }

// Decode is frame i as Encoded.Decode decodes the picture.
func (m *Moving) Decode(mem *memory.Shared, i int, o exif.Orientation, size image.Point) (Decoded, *image.NRGBA, error) {
	least, err := m.of.asStored(o, size)
	if err != nil {
		return Decoded{}, nil, err
	}
	frame, err := m.canvas.Frame(i)
	if err != nil {
		return Decoded{}, nil, fmt.Errorf("imagedecode: frame %d of %s: %w", i, nameOf(m.of.data), err)
	}
	return m.of.finished(mem, Decoded{Image: frame}, m.conv, o, least)
}
