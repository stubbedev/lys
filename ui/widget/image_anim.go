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
// animations through it, binding it once at construction, and draw the
// frames its player hands out until release.
type imagePlayback struct {
	frame int
	plays int
	next  anim.Timer
	// player hands out the frames of playing, and ahead is the frame it
	// last composited ahead, 0 for none.
	player  *render.AnimationPlayer
	playing *render.Animation
	ahead   int
}

type animatedImage interface {
	Widget
	animation() *render.Animation
}

func (p *imagePlayback) bind(w animatedImage) {
	p.next.Bind(nodeOf(w), func() { p.advance(w) })
}

func (p *imagePlayback) restart(w animatedImage) {
	p.stop()
	p.frame, p.plays = 0, 0
	p.sync(w)
}

func (p *imagePlayback) stop() {
	p.next.Stop()
	p.release()
}

// release lets go of the frames composited; the next painted starts
// from none.
func (p *imagePlayback) release() { p.player, p.playing, p.ahead = nil, nil, 0 }

func (p *imagePlayback) playerOf(a *render.Animation) *render.AnimationPlayer {
	if p.playing != a {
		p.player, p.playing, p.ahead = a.Player(), a, 0
	}
	return p.player
}

// picture is the frame of a on show.
func (p *imagePlayback) picture(a *render.Animation) (image.Image, error) {
	return p.playerOf(a).Frame(p.frame)
}

// readAhead composites the frame after the one shown on a goroutine of
// its own while this one holds, unless lacks says the next paint has all
// it draws of it already.
func (p *imagePlayback) readAhead(a *render.Animation, lacks func(frame int) bool) {
	if !p.next.Pending() || currentLoop() == nil || a.Frames() != nil {
		return
	}
	player, next := p.playerOf(a), (p.frame+1)%a.Len()
	if next == p.ahead {
		return
	}
	p.ahead = 0
	if next != 0 && lacks(next) {
		p.ahead = next
		go player.Prepare(next)()
	}
}

// sync holds the shown frame for its delay while w shows its animation,
// and stops otherwise.
func (p *imagePlayback) sync(w animatedImage) {
	a := w.animation()
	if a == nil || !anim.MotionOf(nodeOf(w)).Travels() || a.Loops() > 0 && p.plays >= a.Loops() {
		p.next.Stop()
		return
	}
	if !onScreen(w) {
		p.next.Stop()
		nodeOf(w).parkUnseen()
		return
	}
	if !p.next.Pending() {
		p.next.Restart(a.Delay(p.frame))
	}
}

func (p *imagePlayback) advance(w animatedImage) {
	if !onScreen(w) {
		nodeOf(w).parkUnseen()
		return
	}
	a := w.animation()
	next := p.frame + 1
	if next == a.Len() {
		p.plays++
		if a.Loops() > 0 && p.plays >= a.Loops() {
			return
		}
		next = 0
	}
	p.frame = next
	nodeOf(w).Invalidate()
	p.sync(w)
}

func animationOf(img image.Image) *render.Animation {
	if a, ok := img.(*render.Animation); ok && a.Len() > 1 {
		return a
	}
	return nil
}

// animation is the source's animation when it has more than one frame.
func (im *Image) animation() *render.Animation { return animationOf(im.img) }

// picture is the image to paint: the frame an animated source shows.
func (im *Image) picture() (image.Image, error) {
	if a := im.animation(); a != nil {
		return im.play.picture(a)
	}
	return im.img, nil
}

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
