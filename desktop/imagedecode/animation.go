package imagedecode

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"time"

	"github.com/stubbedev/lys/lib/avif"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
)

// AnimationBytes is how many bytes the animated GIF, APNG, AVIF or HEIF
// r holds from its start takes, decoded as DecodeAnimation decodes it:
// for a GIF or APNG what it holds beside its file while it plays
// (render.AnimationBytes); for an AVIF or HEIF sequence every frame and
// what dav1d or the HEVC decoder decodes them through. It is
// read from the GIF's blocks, the PNG's chunks or the AVIF's or HEIF's
// container before any pixel is. A picture of one frame, a file of any
// other format, and one whose structure does not follow to its end are
// not an animation (false): they decode as their first frame, as
// DecodeAnimation decodes them. Only a read that fails is an error.
func AnimationBytes(r io.Reader) (int64, bool, error) {
	br := bufio.NewReader(r)
	magic, err := br.Peek(avifSniffBytes)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, false, fmt.Errorf("imagedecode: reading the header: %w", err)
	}
	var n uint64
	switch {
	case avif.Is(magic):
		n, err = avifAnimationBytes(br)
	case isHEIF(magic):
		n, err = heifAnimationBytes(br)
	default:
		n, err = render.AnimationBytes(br)
	}
	switch {
	case errors.Is(err, render.ErrNotAnimation), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return 0, false, nil
	case err != nil:
		return 0, false, fmt.Errorf("imagedecode: reading an animation: %w", err)
	}
	return int64(min(n, math.MaxInt64)), true, nil
}

// avifSequenceWorkBytes is what decoding an AVIF sequence holds a pixel
// besides its frames: dav1d's reference frames and the frame converting.
const avifSequenceWorkBytes = 64

// avifAnimationBytes probes an AVIF file's container for its sequence:
// its frames, each stored as an RGBA raster, what decoding them holds a
// pixel, and each of its tracks' decoder.
func avifAnimationBytes(br *bufio.Reader) (uint64, error) {
	data, err := io.ReadAll(br)
	if err != nil {
		return 0, err
	}
	info, err := avif.Probe(data)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", render.ErrNotAnimation, err)
	}
	if info.Frames < 2 {
		return 0, render.ErrNotAnimation
	}
	px := intconv.MulSat(intconv.Must[uint64](info.Width), intconv.Must[uint64](info.Height))
	frames := intconv.AddSat(intconv.MulSat(intconv.MulSat(intconv.Must[uint64](info.Frames), px), 4), intconv.MulSat(px, avifSequenceWorkBytes))
	return intconv.AddSat(frames, intconv.MulSat(intconv.Must[uint64](info.Streams), avifStreamBytes)), nil
}

// animationMinDelay floors an AVIF or HEIF frame's display time, as
// render floors an APNG's: a frame of no duration plays as fast as
// that.
const animationMinDelay = 10 * time.Millisecond

// DecodeAnimation decodes image bytes as render.DecodeImage does, an
// animated GIF or APNG to a *render.Animation and anything else to a
// still image, and an AVIF or HEIF image sequence to a
// *render.Animation of its frames too.
func DecodeAnimation(data []byte) (image.Image, error) {
	head := data[:min(len(data), avifSniffBytes)]
	switch {
	case avif.Is(head):
		return decodeAVIFAnimation(data)
	case isHEIF(head):
		return decodeHEIFAnimation(data)
	}
	return render.DecodeImage(data)
}

// decodeAVIFAnimation decodes an AVIF file's image sequence to a
// *render.Animation of its frames, and an AVIF file of one picture to
// that picture.
func decodeAVIFAnimation(data []byte) (image.Image, error) {
	a, err := avif.DecodeAnimation(data)
	if err != nil {
		return nil, err
	}
	if len(a.Frames) == 1 {
		return a.Frames[0].Image, nil
	}
	frames := make([]render.AnimFrame, len(a.Frames))
	for i, f := range a.Frames {
		frames[i] = render.AnimFrame{Image: render.NewStillImage(asRGBA(f.Image)), Delay: max(f.Duration, animationMinDelay)}
	}
	return render.NewAnimation(frames, a.Loops)
}

// asRGBA is img as an *image.RGBA: itself when it is one, else drawn
// into one, its alpha premultiplied and its depth cut to 8 bits.
func asRGBA(img image.Image) *image.RGBA {
	if m, ok := img.(*image.RGBA); ok {
		return m
	}
	m := image.NewRGBA(img.Bounds())
	draw.Draw(m, m.Rect, img, img.Bounds().Min, draw.Src)
	return m
}
