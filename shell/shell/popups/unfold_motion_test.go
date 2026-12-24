package popups

import (
	"strconv"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget"
)

// motionOutputH is the height of the output the motion stage's surface
// hangs on, and motionFrame the frame period its clock ticks at.
const (
	motionOutputH = 1000
	motionFrame   = 16 * time.Millisecond
	// motionFrames bounds the frames a motion takes to settle.
	motionFrames = 240
)

// motionStage is a popup surface on a clock the test ticks, laid out
// each frame as the layer surface fits its content and painted, with a
// pointer resting at one point of the screen: the surface's growing or
// shrinking moves it under the pointer as a compositor does.
type motionStage struct {
	t        *testing.T
	p        *Popups
	position config.ScreenPosition
	host     *widget.Box
	r        *widget.Router
	clock    *anim.Clock
	now      time.Time
	size     widget.Size
	// pointer is where the pointer rests on the screen, the surface's
	// top-left corner its origin when it hangs from the top; on is
	// whether it rests on the screen at all.
	pointer widget.Point
	on      bool
	// unfolds counts the frames the stack turned unfolded on.
	unfolds  int
	unfolded bool
}

func newMotionStage(t *testing.T, position config.ScreenPosition) *motionStage {
	t.Helper()
	cfg := config.DefaultsNotification()
	cfg.PopupPosition = position
	p, svc, fc := newClockedPopups(t, cfg)
	t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
	p.sheet = apptheme.New(p.cfg).Sheet
	s := &motionStage{t: t, p: p, position: position, now: time.Unix(1750000000, 0)}
	s.clock = anim.NewClock(func() time.Time { return s.now })
	s.host, p.root = p.newHost()
	t.Cleanup(widget.Host(s.host, s.clock))
	s.r = &widget.Router{Root: s.host}
	widget.SetRemovedHook(s.r.Forget)
	t.Cleanup(func() { widget.SetRemovedHook(nil) })
	for i := range 3 {
		fc.Advance(time.Millisecond)
		svc.Receive(notifications.Request{AppName: "mail", Summary: "Mail " + strconv.Itoa(i), Body: "body of mail " + strconv.Itoa(i), Actions: []string{"default", "Open"}, ExpireTimeout: -1})
	}
	p.sync()
	s.frame()
	return s
}

// atBottom is whether the surface stands on the bottom of the output.
func (s *motionStage) atBottom() bool { return !popupAtTop(s.position) }

// shift is the surface's top on the screen.
func (s *motionStage) shift() int {
	if s.atBottom() {
		return motionOutputH - s.size.H
	}
	return 0
}

// frame ticks the clock one frame on, fits the surface to its content,
// routes the resting pointer to where the surface now lies under it, and
// paints.
func (s *motionStage) frame() {
	s.t.Helper()
	s.now = s.now.Add(motionFrame)
	s.clock.Tick(s.now)
	for range layoutPasses {
		s.size = widget.SizeWithin(s.host, widget.Size{W: surfaceW, H: motionOutputH})
		s.host.Arrange(render.Rect{W: s.size.W, H: s.size.H})
		if !widget.LayoutPending(s.host) {
			break
		}
	}
	widget.AttachAnimations(s.clock)
	if at := (widget.Point{X: s.pointer.X, Y: s.pointer.Y - s.shift()}); s.on && at.Y >= 0 && at.Y < s.size.H {
		s.r.Move(at)
	} else {
		s.r.Leave()
	}
	widget.CollectDamage(s.host)
	data := make([]byte, render.Stride(surfaceW)*motionOutputH)
	s.host.Paint(render.New(data, render.Stride(surfaceW), surfaceW, motionOutputH))
	st := s.stack()
	if st.expanded() && !s.unfolded {
		s.unfolds++
	}
	s.unfolded = st.expanded()
}

func (s *motionStage) stack() *stack { return s.p.stacks[0] }

// rest puts the pointer on the screen at the middle of the front card,
// where the next frame finds it.
func (s *motionStage) rest() {
	b := s.stack().front().Root.Bounds()
	s.pointer, s.on = widget.Point{X: b.X + b.W/2, Y: s.shift() + b.Y + b.H/2}, true
}

// depths are how far each card of the stack shows from the screen edge
// the surface hangs from: what grows as the stack unfolds away from it.
func (s *motionStage) depths() []int {
	cards := s.stack().cards
	out := make([]int, len(cards))
	for i, c := range cards {
		r := widget.ShownRect(c.swipe)
		out[i] = s.shift() + r.Y
		if s.atBottom() {
			out[i] = motionOutputH - (s.shift() + r.Y + r.H)
		}
	}
	return out
}

// settled reports every card shown where it is laid out and the clock
// with nothing left to run.
func (s *motionStage) settled() bool {
	for _, c := range s.stack().cards {
		if widget.ShownRect(c.swipe) != c.swipe.Bounds() {
			return false
		}
	}
	_, next := s.clock.Next(anim.PaceTimer)
	return !s.clock.Active() && !next
}

// play runs frames until the stack settles, failing when a card moves
// back toward the edge the stack hangs from while it unfolds (away
// true) or away from it while it folds, a motion that starts over, or
// when the front card moves at all: it stays at that edge, under the
// pointer, as the cards behind it fan out and gather.
func (s *motionStage) play(what string, away bool) {
	s.t.Helper()
	last := s.depths()
	front := last[0]
	for range motionFrames {
		s.frame()
		now := s.depths()
		if now[0] != front {
			s.t.Fatalf("%s: the front card went from %d to %d px off the edge the stack hangs from", what, front, now[0])
		}
		for i := range now {
			if back := now[i] < last[i]; back == away && now[i] != last[i] {
				s.t.Fatalf("%s: card %d went from %d to %d px off the edge the stack hangs from, against its motion", what, i, last[i], now[i])
			}
		}
		last = now
		if s.settled() {
			return
		}
	}
	s.t.Fatalf("%s: the stack did not settle in %d frames", what, motionFrames)
}

// Hovering a stack while its cards still play their arrival unfolds it
// once, the front card staying where it is and every other card moving
// away from the edge the popups hang from and never back, and it
// settles unfolded; leaving folds it the same way, and hovering it
// again unfolds it once more.
func TestHoveringAnArrivingStackUnfoldsItOnceAndSettles(t *testing.T) {
	for _, position := range []config.ScreenPosition{config.ScreenTopRight, config.ScreenBottomRight} {
		t.Run(string(position), func(t *testing.T) {
			s := newMotionStage(t, position)
			front := s.stack().front()
			s.frame()
			if p := front.rev.Progress(); p <= 0 || p >= 1 {
				t.Fatalf("the front card's arrival is %v through before the pointer comes, want partway", p)
			}
			s.rest()
			s.play("unfolding during the arrival", true)
			if !s.stack().hovered || !s.stack().expanded() || s.unfolds != 1 || front.rev.Progress() != 1 {
				t.Fatalf("after the unfold: hovered %v, unfolded %v, unfolded %d times, arrival at %v; want it unfolded once and arrived", s.stack().hovered, s.stack().expanded(), s.unfolds, front.rev.Progress())
			}

			s.on = false
			s.play("folding", false)
			if s.stack().hovered || s.stack().expanded() {
				t.Fatal("the stack stayed unfolded with the pointer gone")
			}

			s.rest()
			s.play("unfolding again", true)
			if !s.stack().expanded() || s.unfolds != 2 {
				t.Fatalf("the pointer back: unfolded %v, %d unfolds in all, want 2", s.stack().expanded(), s.unfolds)
			}
		})
	}
}
