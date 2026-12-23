package render

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"  // still-image decoders for DecodeImage
	_ "image/jpeg" // (GIF, JPEG, PNG)
	_ "image/png"
	"time"

	_ "golang.org/x/image/webp" // still WebP (lossy and lossless)

	"github.com/stubbedev/lys/lib/intconv"
)

// Animation is an animated image (GIF, APNG, or a sequence a caller
// decoded): its frames as they show, composited over the canvas, how
// long each shows, and how many times the sequence plays (0: forever).
// It is an image.Image as its first frame, so every still-image path -
// sizing, a static paint, a cache - takes it unchanged; a painter
// steps through the frames with a Player of its own, a reader copying
// them out with a Decoder.
//
// It never changes, and any number of painters share it. A small one
// holds every frame composited, each a still image with its own
// identity, so a GPU renderer keeps one texture per frame however many
// widgets show it. One whose frames would take more than its file and
// a few canvases holds the file and its first frame,
// and each Player and Decoder composites the others as they show.
type Animation struct {
	loops   int
	delays  []time.Duration
	first   StillImage
	frames  []StillImage
	encoded *encodedFrames
}

// AnimFrame is one decoded frame of an animation: its picture and how
// long it shows.
type AnimFrame struct {
	Image StillImage
	Delay time.Duration
}

// NewAnimation is the animation of frames, each composited already and
// shown for more than no time, played loops times (0: forever).
func NewAnimation(frames []AnimFrame, loops int) (*Animation, error) {
	if len(frames) == 0 {
		return nil, errors.New("render: an animation has no frames")
	}
	a := &Animation{loops: loops, first: frames[0].Image, frames: make([]StillImage, len(frames)), delays: make([]time.Duration, len(frames))}
	for i, f := range frames {
		if f.Delay <= 0 {
			return nil, fmt.Errorf("render: animation frame %d has delay %v", i, f.Delay)
		}
		a.frames[i], a.delays[i] = f.Image, f.Delay
	}
	return a, nil
}

// ColorModel implements image.Image (the first frame's).
func (a *Animation) ColorModel() color.Model { return color.RGBAModel }

// Bounds implements image.Image: the canvas.
func (a *Animation) Bounds() image.Rectangle { return a.first.Bounds() }

// At implements image.Image: the first frame.
func (a *Animation) At(x, y int) color.Color { return a.first.At(x, y) }

// Len is how many frames the animation has.
func (a *Animation) Len() int { return len(a.delays) }

// Loops is how many times the animation plays, 0 for ever.
func (a *Animation) Loops() int { return a.loops }

// Delay is how long frame i shows.
func (a *Animation) Delay(i int) time.Duration { return a.delays[i] }

// First is the first frame.
func (a *Animation) First() StillImage { return a.first }

// Frames are the composited frames of an animation that holds them all,
// nil for one that composites them as they show.
func (a *Animation) Frames() []StillImage { return a.frames }

// PixelBytes is what the animation holds, its composited frames or its
// first one and the encoded file: what a byte-budget cache charges for
// it.
func (a *Animation) PixelBytes() int {
	if a.encoded != nil {
		return len(a.first.Pix) + a.encoded.fileBytes
	}
	n := 0
	for _, f := range a.frames {
		n += len(f.Pix)
	}
	return n
}

// minFrameDelay floors a frame's display time: a zero or near-zero
// delay means "as fast as you like" in the formats, which browsers
// render at 100 ms for GIF; APNG keeps its delays above 10 ms.
const (
	gifMinDelay  = 20 * time.Millisecond
	gifZeroDelay = 100 * time.Millisecond
	apngMinDelay = 10 * time.Millisecond
)

// ErrNotAnimation is a file AnimationBytes finds no animation in.
var ErrNotAnimation = errors.New("render: not an animation")

// PNGMagic is what every PNG file, an APNG among them, starts with.
const PNGMagic = "\x89PNG\r\n\x1a\n"

// DecodeImage decodes image bytes: an animated GIF or APNG to an
// *Animation, which may read data for as long as it lives, anything
// else (PNG, JPEG, GIF, still WebP) to a still image. Animated WebP is
// not decoded: golang.org/x/image/webp, the pure-Go decoder, reads
// still images only.
func DecodeImage(data []byte) (image.Image, error) {
	if frames, err := openAnimation(data); err == nil {
		if a, err := frames.animation(); err == nil {
			return a, nil
		}
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// openAnimation is the frames of the animated GIF or APNG data.
func openAnimation(data []byte) (*encodedFrames, error) {
	switch {
	case bytes.HasPrefix(data, []byte("GIF8")):
		return openGIF(data)
	case bytes.HasPrefix(data, []byte("\x89PNG")) && bytes.Contains(data[:min(len(data), 4096)], []byte("acTL")):
		return openAPNG(data)
	}
	return nil, ErrNotAnimation
}

// AnimationBytes is what the animated GIF or APNG r holds from its start
// takes beside its file, decoded by DecodeImage and playing in one
// view, read from its blocks or chunks before any pixel is. A file of
// any other format, of one frame, or whose structure does not follow
// to its end is ErrNotAnimation.
func AnimationBytes(r *bufio.Reader) (uint64, error) {
	magic, err := r.Peek(len(PNGMagic))
	if err != nil {
		return 0, err
	}
	scan := &fileScanner{r: r}
	var layout animationLayout
	switch {
	case bytes.HasPrefix(magic, []byte("GIF8")):
		var g *gifFile
		if g, err = scanGIF(scan); err == nil {
			layout = g.animationLayout
		}
	case string(magic) == PNGMagic:
		var p *apngFile
		if p, err = scanAPNG(scan); err == nil {
			layout = p.animationLayout
		}
	default:
		err = ErrNotAnimation
	}
	if err != nil {
		return 0, err
	}
	if len(layout.steps) < 2 {
		return 0, ErrNotAnimation
	}
	canvas := layout.canvasBytes()
	held := uint64(playingCanvases)
	if layout.keepsEveryFrame(scan.at) {
		held = intconv.Must[uint64](len(layout.steps))
	}
	return intconv.AddSat(intconv.MulSat(held+1, canvas), layout.decodeBytes), nil
}
