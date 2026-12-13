package widget

import (
	"image"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
)

// imagePlayback steps an animated source (a GIF or APNG decoded to a
// render.Animation) on the animation clock: each frame holds for its
// delay on one anim.Timer, which parks the clock until it is due and
// allocates nothing per frame, and repaints only its widget's rect. It
// plays only while the widget is on screen, stops after the
// animation's loop count on its last frame, and under reduced motion
// shows the first frame still. Image and ImageView both step their
// animations through it, binding it once at construction.
type imagePlayback struct {
	frame int
	plays int
	next  anim.Timer
}

type animatedImage interface {
	Widget
	animation() *render.Animation
}

func (p *imagePlayback) bind(w animatedImage) {
	p.next.Bind(nodeOf(w), func() { p.advance(w) })
}

func (p *imagePlayback) restart(w animatedImage) {
	p.next.Stop()
	p.frame, p.plays = 0, 0
	p.sync(w)
}

func (p *imagePlayback) stop() { p.next.Stop() }

// sync holds the shown frame for its delay while w shows its animation,
// and stops otherwise.
func (p *imagePlayback) sync(w animatedImage) {
	a := w.animation()
	if a == nil || !anim.MotionOf(nodeOf(w)).Travels() || a.Loops > 0 && p.plays >= a.Loops {
		p.next.Stop()
		return
	}
	if !onScreen(w) {
		p.next.Stop()
		nodeOf(w).parkUnseen()
		return
	}
	if !p.next.Pending() {
		p.next.Restart(a.Frames[p.frame].Delay)
	}
}

func (p *imagePlayback) advance(w animatedImage) {
	if !onScreen(w) {
		nodeOf(w).parkUnseen()
		return
	}
	a := w.animation()
	next := p.frame + 1
	if next == len(a.Frames) {
		p.plays++
		if a.Loops > 0 && p.plays >= a.Loops {
			return
		}
		next = 0
	}
	p.frame = next
	nodeOf(w).Invalidate()
	p.sync(w)
}

func frameOf(img image.Image, i int) (image.Image, int) {
	if a := animationOf(img); a != nil {
		return a.Frames[i].Image, i
	}
	return img, 0
}

func animationOf(img image.Image) *render.Animation {
	if a, ok := img.(*render.Animation); ok && len(a.Frames) > 1 {
		return a
	}
	return nil
}

// animation is the source's animation when it has more than one frame.
func (im *Image) animation() *render.Animation { return animationOf(im.img) }

// currentFrame is the image to paint and its frame index.
func (im *Image) currentFrame() (image.Image, int) { return frameOf(im.img, im.play.frame) }

// Frame reports the frame an animated source shows (0 for a still).
func (im *Image) Frame() int { return im.play.frame }

// Arrange records the rect and starts or stops playback with
// visibility.
func (im *Image) Arrange(r render.Rect) {
	if im.animation() != nil {
		im.scratch().volatility++
	}
	im.node.Arrange(r)
	im.syncPlayback()
}

// restartPlayback rewinds for a new source.
func (im *Image) restartPlayback() { im.play.restart(im) }

// syncPlayback schedules the next frame when the image should be
// playing, and stops it otherwise.
func (im *Image) syncPlayback() { im.play.sync(im) }

func (im *Image) resumeSeen() { im.syncPlayback() }
