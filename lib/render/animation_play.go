package render

import (
	"bufio"
	"fmt"
	"image"
	"image/draw"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
)

const (
	// playingCanvases is the most canvases an animation that composites
	// its frames as they show holds while one Player plays it: its first
	// frame, the frame shown, the next one, and one a recording still
	// draws.
	playingCanvases = 4
	// smallAnimationBytes is what an animation's composited frames may
	// take together and always be kept: below it, compositing each frame
	// again every time it shows costs more than it saves.
	smallAnimationBytes = 512 << 10
)

// disposal is what becomes of a frame's rect before the next is drawn.
type disposal uint8

const (
	disposeNone disposal = iota
	disposeBackground
	disposePrevious
)

// animationStep is one encoded frame: where it draws on the canvas, what
// becomes of it, how long it shows, and whether it covers every pixel
// of the canvas whatever was there.
type animationStep struct {
	rect    image.Rectangle
	dispose disposal
	delay   time.Duration
	covers  bool
	// fresh is a frame that composites the same on a blank canvas as
	// after the frame before it: playing can start there.
	fresh bool
}

// animationLayout is what an animation's file says of it before any
// pixel is decoded. decodeBytes is what decoding one frame takes.
type animationLayout struct {
	canvas      image.Point
	loops       int
	steps       []animationStep
	decodeBytes uint64
}

func (l *animationLayout) canvasBytes() uint64 {
	return intconv.MulSat(intconv.MulSat(4, intconv.Must[uint64](l.canvas.X)), intconv.Must[uint64](l.canvas.Y))
}

// keepsEveryFrame reports whether an animation of a file of fileBytes
// holds its frames composited: when they are small, or take no more than
// the file and the canvases playing it from there holds.
func (l *animationLayout) keepsEveryFrame(fileBytes int) bool {
	canvas := l.canvasBytes()
	playing := intconv.AddSat(intconv.Must[uint64](fileBytes), intconv.MulSat(playingCanvases, canvas))
	return intconv.MulSat(intconv.Must[uint64](len(l.steps)), canvas) <= max(smallAnimationBytes, playing)
}

// markFresh finds the frames playing can start at. A frame drawn on a
// blank canvas that restores what it covered restores blank: it clears
// its rect.
func (l *animationLayout) markFresh() {
	canvas := image.Rectangle{Max: l.canvas}
	blank := true
	for i := range l.steps {
		s := &l.steps[i]
		s.rect = s.rect.Intersect(canvas)
		whole := s.rect == canvas
		s.covers = s.covers && whole
		if blank && s.dispose == disposePrevious {
			s.dispose = disposeBackground
		}
		s.fresh = blank || s.covers && s.dispose != disposePrevious
		blank = s.dispose == disposeBackground && (whole || blank)
	}
}

// encodedFrames are an animation's frames as its file, of fileBytes,
// holds them, decoded by a painter of each reader's own.
type encodedFrames struct {
	animationLayout
	fileBytes int
	painter   func() framePainter
}

// framePainter decodes an animation's frames for one Decoder at a time.
type framePainter interface {
	// paintFrame draws frame i, decoded, over dst, the canvas.
	paintFrame(dst *image.RGBA, i int) error
}

// animation is the animation f describes. Every frame is decoded once,
// so a file with a broken one is an error here and never while it plays.
func (f *encodedFrames) animation() (*Animation, error) {
	a, err := f.open()
	if err != nil {
		return nil, err
	}
	if f.keepsEveryFrame(f.fileBytes) {
		return a, a.hold()
	}
	return a, a.check()
}

// open is the animation f describes with its first frame decoded.
func (f *encodedFrames) open() (*Animation, error) {
	if len(f.steps) < 2 {
		return nil, ErrNotAnimation
	}
	f.markFresh()
	first := image.NewRGBA(image.Rectangle{Max: f.canvas})
	if err := f.painter().paintFrame(first, 0); err != nil {
		return nil, fmt.Errorf("render: animation frame 0: %w", err)
	}
	a := &Animation{loops: f.loops, first: NewStillImage(first), delays: make([]time.Duration, len(f.steps)), encoded: f}
	for i, s := range f.steps {
		a.delays[i] = s.delay
	}
	return a, nil
}

// check decodes every frame past the first and keeps none.
func (a *Animation) check() error {
	d := a.Decoder()
	for i := 1; i < a.Len(); i++ {
		if _, err := d.Frame(i); err != nil {
			return err
		}
	}
	return nil
}

// hold composites every frame and lets go of the file.
func (a *Animation) hold() error {
	d := a.Decoder()
	frames := make([]StillImage, a.Len())
	frames[0] = a.first
	for i := 1; i < len(frames); i++ {
		img := image.NewRGBA(a.first.Rect)
		if err := d.composite(img, i); err != nil {
			return err
		}
		frames[i] = NewStillImage(img)
	}
	a.frames, a.encoded = frames, nil
	return nil
}

// AnimationDecoder composites an animation's frames one after another on
// one canvas. A step forward decodes one frame; a seek decodes the ones
// whose pixels are left in the frame it goes to, from the nearest that
// needs none before it. It is for one goroutine at a time.
type AnimationDecoder struct {
	a       *Animation
	painter framePainter
	// img shows frame at, nil before the first composite and after a
	// failed one.
	img *image.RGBA
	at  int
	// under is what the frame shown covered, when it restores that, and
	// touched all that changed since the caller last cleared it.
	under   *image.RGBA
	touched image.Rectangle
	decoded int
}

// Decoder is a new decoder of the animation's frames.
func (a *Animation) Decoder() *AnimationDecoder {
	d := &AnimationDecoder{a: a}
	if a.encoded != nil {
		d.painter = a.encoded.painter()
	}
	return d
}

// Decoded is how many frames the decoder has decoded, counting one again
// each time.
func (d *AnimationDecoder) Decoded() int { return d.decoded }

// Frame is frame i composited, to read until the next call.
func (d *AnimationDecoder) Frame(i int) (*image.RGBA, error) {
	switch {
	case d.a.encoded == nil:
		return d.a.frames[i].RGBA, nil
	case i == 0:
		return d.a.first.RGBA, nil
	}
	dst := d.img
	if dst == nil {
		dst = image.NewRGBA(d.a.first.Rect)
	}
	if err := d.composite(dst, i); err != nil {
		return nil, err
	}
	return dst, nil
}

// composite makes dst, a raster of the canvas's size, show frame i of an
// encoded animation, past the first, going on from the frame the decoder
// shows when that is nearer than starting again. A frame between that
// leaves nothing of itself is not decoded. dst is the raster the decoder
// shows from then on; the one before it, when another, is left as it
// was.
func (d *AnimationDecoder) composite(dst *image.RGBA, i int) error {
	from, at := d.img, d.at
	d.img = nil
	steps := d.a.encoded.steps
	start := i
	for !steps[start].fresh {
		start--
	}
	var shown *animationStep
	next := at + 1
	switch {
	case from != nil && at <= i && start <= next:
		if from != dst {
			copy(dst.Pix, from.Pix)
		}
		shown = &steps[at]
	case start == 0:
		copy(dst.Pix, d.a.first.Pix)
		d.touched = dst.Rect
		shown, next = &steps[0], 1
	default:
		clear(dst.Pix)
		d.touched = dst.Rect
		next = start
	}
	for ; next <= i; next++ {
		s := &steps[next]
		if next < i && s.dispose == disposePrevious {
			continue
		}
		if shown != nil {
			d.dispose(dst, shown)
		}
		shown = s
		if next < i && s.dispose == disposeBackground {
			continue
		}
		if err := d.paint(dst, next); err != nil {
			return err
		}
	}
	d.img, d.at = dst, i
	return nil
}

// dispose leaves dst as the frame after s, the one it shows, draws on.
func (d *AnimationDecoder) dispose(dst *image.RGBA, s *animationStep) {
	switch s.dispose {
	case disposeNone:
		return
	case disposeBackground:
		draw.Draw(dst, s.rect, image.Transparent, image.Point{}, draw.Src)
	case disposePrevious:
		copyRect(dst, d.under, s.rect)
	}
	d.touched = d.touched.Union(s.rect)
}

func (d *AnimationDecoder) paint(dst *image.RGBA, i int) error {
	s := d.a.encoded.steps[i]
	if s.dispose == disposePrevious {
		if d.under == nil {
			d.under = image.NewRGBA(dst.Rect)
		}
		copyRect(d.under, dst, s.rect)
	}
	d.decoded++
	d.touched = d.touched.Union(s.rect)
	if err := d.painter.paintFrame(dst, i); err != nil {
		return fmt.Errorf("render: animation frame %d: %w", i, err)
	}
	return nil
}

// copyRect copies the pixels of r, within both, from src to dst.
func copyRect(dst, src *image.RGBA, r image.Rectangle) {
	n := 4 * r.Dx()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		at := src.PixOffset(r.Min.X, y)
		copy(dst.Pix[dst.PixOffset(r.Min.X, y):], src.Pix[at:at+n])
	}
}

// AnimationPlayer hands one painter an animation's frames to draw. A
// frame it composites is a raster of its own until every recording that
// might draw it has ended (Retire), so playing holds a few canvases and
// allocates no other; a GPU renderer keeps one texture for them all and
// uploads what a frame changed.
type AnimationPlayer struct {
	// ahead is the frame Prepare asked for last, 0 once a Frame call came
	// or it is composited.
	ahead atomic.Int64
	mu    sync.Mutex
	d     *AnimationDecoder
	// view is frame at as handed out, nil before the first, and shown
	// its raster when the player composited it.
	view  image.Image
	at    int
	shown *image.RGBA
	// id and version name the composited frames' pixels.
	id      ImageID
	version uint64
	spare   chan *image.RGBA
}

// Player is a new player of the animation.
func (a *Animation) Player() *AnimationPlayer {
	return &AnimationPlayer{d: a.Decoder(), id: NewImageID(), spare: make(chan *image.RGBA, playingCanvases-1)}
}

// Decoded is how many frames the player has decoded, counting one again
// each time.
func (p *AnimationPlayer) Decoded() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.d.Decoded()
}

// Prepare returns the work of compositing frame i ahead of the next
// Frame call, which is to show it: the work runs on any goroutine, and
// does nothing once that call, or another Prepare, has come first. A
// failure is the Frame call's to report.
func (p *AnimationPlayer) Prepare(i int) (work func()) {
	ahead := int64(i)
	p.ahead.Store(ahead)
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.ahead.CompareAndSwap(ahead, 0) {
			_ = p.composite(i)
		}
	}
}

// composite makes the decoder show frame i on a raster nothing else
// draws, unless the animation holds the frame.
func (p *AnimationPlayer) composite(i int) error {
	if p.d.a.encoded == nil || i == 0 || p.d.img != nil && p.d.at == i {
		return nil
	}
	dst := p.d.img
	if dst == nil || dst == p.shown {
		select {
		case dst = <-p.spare:
		default:
			dst = image.NewRGBA(p.d.a.first.Rect)
		}
	}
	return p.d.composite(dst, i)
}

// Frame is frame i as an image to draw: a still image the animation
// holds, or a versioned one the player composited, whose pixels stay as
// they are until every recording started before the next Frame call has
// ended.
func (p *AnimationPlayer) Frame(i int) (image.Image, error) {
	p.ahead.Store(0)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.view != nil && p.at == i {
		return p.view, nil
	}
	if err := p.composite(i); err != nil {
		return nil, err
	}
	switch {
	case i == 0:
		p.show(nil, p.d.a.first)
	case p.d.a.encoded == nil:
		p.show(nil, p.d.a.frames[i])
	default:
		p.version++
		p.show(p.d.img, VersionedImage{RGBA: p.d.img, ID: p.id, Version: p.version, DirtySince: p.version - 1, Dirty: p.d.touched})
		p.d.touched = image.Rectangle{}
	}
	p.at = i
	return p.view, nil
}

// show hands out view, over raster when the player composited it, and
// takes the raster shown before back for a later frame.
func (p *AnimationPlayer) show(raster *image.RGBA, view image.Image) {
	old := p.shown
	p.shown, p.view = raster, view
	if old == nil {
		return
	}
	if p.d.img == old {
		p.d.img = nil
	}
	Retire(func() {
		select {
		case p.spare <- old:
		default:
		}
	})
}

// fileScanner reads an animated file's structure, counting its way.
type fileScanner struct {
	r   *bufio.Reader
	at  int
	buf [256]byte
}

// next is the file's next n bytes, at most 256, to read until the next
// call.
func (s *fileScanner) next(n int) ([]byte, error) {
	b := s.buf[:n]
	if _, err := io.ReadFull(s.r, b); err != nil {
		return nil, err
	}
	s.at += n
	return b, nil
}

func (s *fileScanner) skip(n int) error {
	skipped, err := s.r.Discard(n)
	s.at += skipped
	return err
}
