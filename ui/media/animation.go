package media

import (
	"fmt"
	"image"
	"io"
	"sort"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// animationClock is an animation's frames in time: when each starts,
// and which is read next.
type animationClock struct {
	size   image.Point
	starts []time.Duration
	total  time.Duration
	next   int
}

func newAnimationClock(a *render.Animation) animationClock {
	c := animationClock{size: a.Bounds().Size(), starts: make([]time.Duration, a.Len())}
	for i := range c.starts {
		c.starts[i] = c.total
		c.total += a.Delay(i)
	}
	return c
}

// advance is the frame to read and when it starts, io.EOF past the last.
func (c *animationClock) advance() (int, time.Duration, error) {
	if c.next >= len(c.starts) {
		return 0, 0, io.EOF
	}
	i := c.next
	c.next++
	return i, c.starts[i], nil
}

func (c *animationClock) Info() Info {
	return Info{Width: c.size.X, Height: c.size.Y, Duration: c.total}
}

func (c *animationClock) Seek(t time.Duration) error {
	c.next = max(sort.Search(len(c.starts), func(i int) bool { return c.starts[i] > t })-1, 0)
	return nil
}

func (c *animationClock) Close() error { return nil }

// NewAnimation plays a decoded GIF or APNG (render.DecodeImage) as a
// seekable source; the image's own loop count is left to the Stream's
// SetLoop.
func NewAnimation(a *render.Animation) Source {
	clock := newAnimationClock(a)
	if frames := a.Frames(); frames != nil {
		return Frames(&heldAnimation{animationClock: clock, frames: frames})
	}
	s := &encodedAnimation{animationClock: clock, frames: a.Decoder(), pictures: make([]render.ImageID, a.Len())}
	for i := range s.pictures {
		s.pictures[i] = render.NewImageID()
	}
	return Frames(s)
}

// heldAnimation is an animation holding every frame: it shows them as
// they are.
type heldAnimation struct {
	animationClock
	frames []render.StillImage
}

func (s *heldAnimation) ReadStill() (render.StillImage, time.Duration, error) {
	i, pts, err := s.advance()
	if err != nil {
		return render.StillImage{}, 0, err
	}
	return s.frames[i], pts, nil
}

func (s *heldAnimation) ReadFrame(dst *image.RGBA) (time.Duration, error) {
	frame, pts, err := s.ReadStill()
	if err != nil {
		return 0, err
	}
	return pts, copyFrame(dst, frame.RGBA)
}

// encodedAnimation is an animation compositing its frames as they are
// read.
type encodedAnimation struct {
	animationClock
	frames   *render.AnimationDecoder
	pictures []render.ImageID
	last     render.ImageID
}

func (s *encodedAnimation) ReadFrame(dst *image.RGBA) (time.Duration, error) {
	i, pts, err := s.advance()
	if err != nil {
		return 0, err
	}
	frame, err := s.frames.Frame(i)
	if err != nil {
		return 0, fmt.Errorf("media: %w", err)
	}
	s.last = s.pictures[i]
	return pts, copyFrame(dst, frame)
}

func (s *encodedAnimation) Picture() render.ImageID { return s.last }

// copyFrame copies a frame into a FrameSource's buffer.
func copyFrame(dst, frame *image.RGBA) error {
	if dst.Rect.Size() != frame.Rect.Size() {
		return fmt.Errorf("media: still frame is %v, the buffer %v", frame.Rect.Size(), dst.Rect.Size())
	}
	for y := range frame.Rect.Dy() {
		copy(dst.Pix[y*dst.Stride:y*dst.Stride+4*frame.Rect.Dx()], frame.Pix[frame.PixOffset(frame.Rect.Min.X, frame.Rect.Min.Y+y):])
	}
	return nil
}
