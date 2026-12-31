package popups

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/service/notifications/notifymodel"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/notifyview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/notifytest"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

func testFont(t *testing.T) render.Font { return treetest.Font(t) }

func newTestPopups(t *testing.T, ncfg config.NotificationConfig) (*Popups, *notifications.Service) {
	t.Helper()
	p, svc, _ := newClockedPopups(t, ncfg)
	return p, svc
}

// newClockedPopups is a popup host whose service and card ages keep
// time by the returned fake clock: countdowns run out only when it is
// advanced. Headless its loop never turns, so nothing posted to it from
// another goroutine, a decoded file icon, touches the tree.
func newClockedPopups(t *testing.T, ncfg config.NotificationConfig) (*Popups, *notifications.Service, *fakeclock.Clock) {
	t.Helper()
	return newPopupsAhead(t, ncfg, 0)
}

// newPopupsAhead is newClockedPopups with the cards' ages read ahead of
// the service's clock by ahead.
func newPopupsAhead(t *testing.T, ncfg config.NotificationConfig, ahead time.Duration) (*Popups, *notifications.Service, *fakeclock.Clock) {
	t.Helper()
	svc := notifytest.NewService(t)
	clock := fakeclock.New()
	svc.UseClock(clock)
	cfg := config.Defaults()
	cfg.Notification = ncfg
	p := New(Deps{Notifications: svc, Config: cfg, Font: testFont(t), Now: func() time.Time { return clock.Now().Add(ahead) }, FileIcons: widgets.NewFileIcons(func(func()) {})})
	p.post = func(func()) {}
	return p, svc, clock
}

// surface is a popup host mounted in the tree its window shows, the
// shell's stylesheet at its priority attached, under a router: the
// real input path, hit testing and the hover chain included, on a
// clock that runs no motion.
type surface struct {
	t     *testing.T
	p     *Popups
	svc   *notifications.Service
	clock *fakeclock.Clock
	host  *widget.Box
	r     *widget.Router
}

// surfaceW and surfaceH bound the test surface, which takes its
// content's size within them.
const (
	surfaceW = 400
	surfaceH = 3000
)

func newSurface(t *testing.T, ncfg config.NotificationConfig) *surface {
	t.Helper()
	p, svc, clock := newClockedPopups(t, ncfg)
	t.Setenv(xdg.ConfigHomeEnv, t.TempDir())
	p.sheet = apptheme.New(p.cfg).Sheet
	p.cfg.Animations.Enabled = false
	s := &surface{t: t, p: p, svc: svc, clock: clock}
	s.mount()
	return s
}

// hostStill hosts root on a clock that runs no motion, as a shell
// started without motion hosts its windows: every frame shows the
// laid-out state.
func hostStill(t *testing.T, root widget.Widget) {
	t.Helper()
	clock := anim.NewClock(time.Now)
	clock.SetMotion(anim.MotionNone)
	t.Cleanup(widget.Host(root, clock))
}

// mount builds the window's tree for the host, as a newly mapped
// surface does.
func (s *surface) mount() {
	host, list := s.p.newHost()
	hostStill(s.t, host)
	s.p.root = list
	s.p.layout()
	s.host = host
	s.r = &widget.Router{Root: host}
	r := s.r
	widget.SetRemovedHook(r.Forget)
	s.t.Cleanup(func() { widget.SetRemovedHook(nil) })
	s.layout()
}

// notify posts a notification a millisecond after the last, so ages
// order the burst.
func (s *surface) notify(appName, summary string, actions ...string) uint32 {
	s.clock.Advance(time.Millisecond)
	return s.svc.Receive(notifications.Request{AppName: appName, Summary: summary, Body: "body of " + summary, Actions: actions, ExpireTimeout: -1})
}

func (s *surface) sync() {
	s.p.sync()
	s.layout()
}

// layout sizes the surface to its content, as the layer surface
// follows its root's natural size.
func (s *surface) layout() {
	sz := widget.SizeWithin(s.host, widget.Size{W: surfaceW, H: surfaceH})
	s.host.Arrange(render.Rect{W: sz.W, H: sz.H})
}

// point is the centre of w.
func point(w widget.Boundser) widget.Point {
	b := w.Bounds()
	return widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
}

// hover moves the pointer onto w and lays the surface out again, as
// the next frame does.
func (s *surface) hover(w widget.Boundser) {
	s.t.Helper()
	s.r.Move(point(w))
	s.layout()
}

// click presses and releases on w where the pointer is moved first.
func (s *surface) click(w widget.Boundser) {
	s.t.Helper()
	s.hover(w)
	at := point(w)
	s.r.Press(evdev.BTNLeft, at, 0, widget.NoInputTime)
	s.r.Release(evdev.BTNLeft, at, widget.NoInputTime)
	s.layout()
}

func (s *surface) leave() {
	s.r.Leave()
	s.layout()
}

// stackOf is the stack holding the card for id.
func (s *surface) stackOf(id uint32) *stack {
	s.t.Helper()
	for _, st := range s.p.stacks {
		for _, c := range st.cards {
			if c.id == id && !c.leaving {
				return st
			}
		}
	}
	s.t.Fatalf("no stack holds %d", id)
	return nil
}

func (s *surface) card(id uint32) *card {
	s.t.Helper()
	c, ok := s.p.cards[id]
	if !ok {
		s.t.Fatalf("no card for %d", id)
	}
	return c
}

// front is the stack's front card that is not leaving.
func (st *stack) front() *card {
	for _, c := range st.cards {
		if !c.leaving {
			return c
		}
	}
	return nil
}

// expanded is whether the stack's pile lays its cards out as a list.
func (st *stack) expanded() bool { return st.pile.Expanded() }

// within reports whether w is root or inside it.
func within(root, w widget.Widget) bool {
	found := false
	treetest.Walk(root, func(x widget.Widget) { found = found || x == w })
	return found
}

// fill is the color the card paints its plate in, read just under its
// top edge, clear of its urgency bar, its text, and the cards peeking
// out behind it: straight RGBA.
func (s *surface) fill(c *card) [4]byte {
	s.t.Helper()
	b := c.Root.Bounds()
	return s.pixel(b.X+b.W/2, b.Y+4)
}

// pixel is the surface's color at (x, y) as it paints now: RGBA.
func (s *surface) pixel(x, y int) [4]byte {
	data := s.paint()
	i := y*render.Stride(surfaceW) + x*4
	return [4]byte{data[i+2], data[i+1], data[i], data[i+3]}
}

// paint is one full paint of the surface, premultiplied BGRA rows of
// render.Stride(surfaceW) bytes.
func (s *surface) paint() []byte {
	data := make([]byte, render.Stride(surfaceW)*surfaceH)
	s.host.Paint(render.NewScaled(data, render.Stride(surfaceW), surfaceW, surfaceH, render.DeviceScale{Num: 1, Denom: 1}))
	return data
}

// burst posts six notifications from two apps, alternating, and
// returns their ids per app, oldest first.
func (s *surface) burst() (mail, chat []uint32) {
	for i := range 3 {
		mail = append(mail, s.notify("mail", "Mail "+strconv.Itoa(i), "default", "Open", "reply", "Reply"))
		chat = append(chat, s.notify("chat", "Chat "+strconv.Itoa(i)))
	}
	s.sync()
	return mail, chat
}

// A burst of six notifications from two apps renders as two compact
// stacks, the app with the newest notification on top, each its newest
// card in front with the count of the ones behind it; every card rests
// compact, its body clamped and its actions hidden.
func TestBurstCollapsesIntoAStackPerApp(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupMaxVisible = 6
	s := newSurface(t, cfg)
	mail, chat := s.burst()
	want := [][]uint32{{chat[2], chat[1], chat[0]}, {mail[2], mail[1], mail[0]}}
	if got := s.p.stackOrder(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("stacks = %v, want %v", got, want)
	}
	for _, id := range []uint32{mail[2], chat[2]} {
		st := s.stackOf(id)
		if st.expanded() || !st.front().Count.Visible() || st.front().Count.Text() != "+2" || st.clear.Visible() {
			t.Errorf("stack of %d: expanded %v, count %q shown %v, clear shown %v; want collapsed with +2", id, st.expanded(), st.front().Count.Text(), st.front().Count.Visible(), st.clear.Visible())
		}
	}
	c := s.card(mail[2])
	if c.Actions.Visible() || c.Body.MaxLines() != notifyview.BodyLines || c.Summary.MaxLines() != 1 {
		t.Errorf("a resting card: actions shown %v, body lines %d, summary lines %d", c.Actions.Visible(), c.Body.MaxLines(), c.Summary.MaxLines())
	}

	// A new notification brings its app's stack to the top, in front.
	late := s.notify("mail", "Late")
	s.sync()
	if got := s.p.stackOrder(); len(got) != 2 || got[0][0] != late {
		t.Errorf("after a late mail: stacks %v, want the mail stack on top with %d in front", got, late)
	}
}

// Collapsed, a stack shows its front card whole with the next two
// peeking out past the edge away from the screen edge, each narrower
// and further out, the rest buried; only the front takes the pointer.
// Expanded, the cards lay out as a list from the front's end.
func TestCollapsedStackPeeks(t *testing.T) {
	for _, tc := range []struct {
		position config.ScreenPosition
		down     bool
	}{
		{config.ScreenTopRight, true},
		{config.ScreenBottomRight, false},
	} {
		cfg := config.DefaultsNotification()
		cfg.PopupPosition = tc.position
		s := newSurface(t, cfg)
		var ids []uint32
		for i := range 4 {
			ids = append(ids, s.notify("mail", "Mail "+strconv.Itoa(i)))
		}
		s.sync()
		front, peek, deeper, buried := s.card(ids[3]), s.card(ids[2]), s.card(ids[1]), s.card(ids[0])
		f, pk, d := front.Root.Bounds(), peek.Root.Bounds(), deeper.Root.Bounds()
		if !front.swipe.HasClass("front") || !peek.swipe.HasClass("peek") || !deeper.swipe.HasClass("peek") || !buried.swipe.HasClass("buried") {
			t.Errorf("%s: classes front %v peek %v %v buried %v", tc.position, front.swipe.Classes(), peek.swipe.Classes(), deeper.swipe.Classes(), buried.swipe.Classes())
		}
		if pk.W >= f.W || d.W >= pk.W {
			t.Errorf("%s: widths front %d peek %d deeper %d, want each deeper card narrower", tc.position, f.W, pk.W, d.W)
		}
		for _, b := range []render.Rect{pk, d} {
			if b.X <= f.X || b.X+b.W >= f.X+f.W {
				t.Errorf("%s: a peek spans x %d..%d, want it inside the front's %d..%d", tc.position, b.X, b.X+b.W, f.X, f.X+f.W)
			}
		}
		if out := pk.Y > f.Y && d.Y > pk.Y; out != tc.down {
			t.Errorf("%s: tops front %d peek %d deeper %d, want the peeks out past the far edge", tc.position, f.Y, pk.Y, d.Y)
		}
		edge := widget.Point{X: pk.X + pk.W/2, Y: pk.Y + pk.H - 2}
		if !tc.down {
			edge.Y = pk.Y + 2
		}
		if hit := s.host.HitTest(edge); hit != nil && within(peek.Root, hit) {
			t.Errorf("%s: a peeking card's edge takes the pointer", tc.position)
		}

		s.hover(front.Summary)
		f, pk = front.Root.Bounds(), peek.Root.Bounds()
		if pk.W != f.W || (pk.Y > f.Y) != tc.down || pk.Y == f.Y {
			t.Errorf("%s expanded: front %+v peek %+v, want a list of full-width cards from the front's end", tc.position, f, pk)
		}
	}
}

// A card mid-swipe darkens nothing outside itself: the frosted cards
// below it paint exactly as they do with the swiped card at rest, its
// fade and its backdrop blur staying on its own box.
func TestASwipedCardLeavesTheOthersAlone(t *testing.T) {
	s := newSurface(t, config.DefaultsNotification())
	for range 3 {
		s.notify("chat", "Chat")
	}
	s.sync()
	ids := s.p.stacks[0].liveIDs()
	swiped := s.card(ids[0])
	s.hover(swiped.Summary)
	from := point(swiped.Body)
	s.r.Move(from)
	s.r.Press(evdev.BTNLeft, from, 0, widget.NoInputTime)
	at := from
	for i := 1; i <= 6; i++ {
		time.Sleep(20 * time.Millisecond)
		at = widget.Point{X: from.X + 7*i, Y: from.Y}
		s.r.Move(at)
		s.layout()
	}
	if swiped.swipe.Offset() == 0 {
		t.Fatal("the card did not follow the drag")
	}
	dragged := s.paint()
	s.r.Release(evdev.BTNLeft, at, widget.NoInputTime)
	s.layout()
	if swiped.swipe.Offset() != 0 {
		t.Fatalf("a 42px swipe left the card at %v, want it back at rest", swiped.swipe.Offset())
	}
	rest := s.paint()
	stride := render.Stride(surfaceW)
	for _, id := range ids[1:] {
		b := s.card(id).Root.Bounds()
		for y := b.Y; y < b.Y+b.H; y++ {
			row := y*stride + b.X*4
			if !bytes.Equal(dragged[row:row+b.W*4], rest[row:row+b.W*4]) {
				t.Errorf("card %d's row %d paints differently while the card above it is swiped", id, y-b.Y)
				break
			}
		}
	}
}

// Swiping a card sideways past the threshold dismisses it under
// popup-close-behavior and leaves the rest of its stack; a short swipe
// springs back and a drag up or down dismisses nothing. The drags take
// real time, as the swipe reads its speed off the animation clock: a
// short one made at once would be a fling.
func TestSwipeDismissesACard(t *testing.T) {
	s := newSurface(t, config.DefaultsNotification())
	older := s.notify("mail", "Older")
	id := s.notify("mail", "Swipe me")
	s.sync()
	c := s.card(id)
	drag := func(dx, dy int) {
		s.layout()
		from := point(c.Body)
		s.r.Move(from)
		s.r.Press(evdev.BTNLeft, from, 0, widget.NoInputTime)
		at := from
		for i := 1; i <= 5; i++ {
			time.Sleep(25 * time.Millisecond)
			at = widget.Point{X: from.X + dx*i/5, Y: from.Y + dy*i/5}
			s.r.Move(at)
		}
		s.r.Release(evdev.BTNLeft, at, widget.NoInputTime)
		s.p.sync()
		s.layout()
	}
	drag(60, 0)
	if c.swipe.Offset() != 0 || len(s.svc.Popups()) != 2 {
		t.Fatalf("a 60px swipe: offset %v, popups %d; want it back and both up", c.swipe.Offset(), len(s.svc.Popups()))
	}
	drag(0, 200)
	if len(s.svc.Popups()) != 2 {
		t.Fatalf("a vertical drag dismissed: popups %d", len(s.svc.Popups()))
	}
	drag(250, 0)
	popups := s.svc.Popups()
	if len(popups) != 1 || popups[0].ID != older {
		t.Fatalf("a 250px swipe: popups %v, want only %d", popups, older)
	}
	if len(notifytest.History(t, s.svc)) != 2 {
		t.Errorf("history = %d, want the swiped card dismissed into it", len(notifytest.History(t, s.svc)))
	}
}

// popup-stack all puts every popup in one stack; off gives each its own
// card, ordered as popup-stacking-order says, without a count.
func TestStackModes(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupMaxVisible = 6
	cfg.PopupStack = config.PopupStackAll
	s := newSurface(t, cfg)
	mail, chat := s.burst()
	if got := s.p.stackOrder(); len(got) != 1 || len(got[0]) != 6 || got[0][0] != chat[2] {
		t.Errorf("popup-stack all: stacks %v, want one of six with the newest in front", got)
	}
	if st := s.stackOf(mail[0]); st.front().Count.Text() != "+5" {
		t.Errorf("popup-stack all: count %q, want +5", st.front().Count.Text())
	}

	cfg.PopupStack = config.PopupStackOff
	s = newSurface(t, cfg)
	mail, chat = s.burst()
	want := [][]uint32{{chat[2]}, {mail[2]}, {chat[1]}, {mail[1]}, {chat[0]}, {mail[0]}}
	if got := s.p.stackOrder(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("popup-stack off: stacks %v, want %v", got, want)
	}
	if st := s.stackOf(mail[0]); st.front().Count.Visible() {
		t.Error("a stack of one shows a count")
	}

	cfg.PopupStackingOrder = config.StackingOrderOldestFirst
	s = newSurface(t, cfg)
	mail, chat = s.burst()
	want = [][]uint32{{mail[0]}, {chat[0]}, {mail[1]}, {chat[1]}, {mail[2]}, {chat[2]}}
	if got := s.p.stackOrder(); !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("oldest-first: stacks %v, want %v", got, want)
	}
}

// Hovering a stack expands it: its cards show whole with their actions,
// the clear-all button replaces the count, and the card under the
// pointer turns opaque while the rest stay frosted. The other stack
// stays as it was, and leaving restores the stack.
func TestHoverExpandsTheStackAndLeavingRestoresIt(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupMaxVisible = 6
	s := newSurface(t, cfg)
	mail, chat := s.burst()
	front := s.card(mail[2])
	behind := s.card(mail[1])
	rest := s.fill(front)
	if rest[3] == 0xff || rest[3] == 0 {
		t.Fatalf("a resting card's plate %v, want frosted", rest)
	}

	s.hover(front.Summary)
	st, other := s.stackOf(mail[2]), s.stackOf(chat[2])
	if !st.expanded() || st.front().Count.Visible() || !st.clear.Visible() {
		t.Errorf("hovered stack: expanded %v, count shown %v, clear shown %v", st.expanded(), st.front().Count.Visible(), st.clear.Visible())
	}
	for _, id := range mail {
		if c := s.card(id); !c.Actions.Visible() || c.Body.MaxLines() != 0 || c.Summary.MaxLines() != 0 {
			t.Errorf("card %d in a hovered stack: actions shown %v, body lines %d, summary lines %d", id, c.Actions.Visible(), c.Body.MaxLines(), c.Summary.MaxLines())
		}
	}
	if other.expanded() || !other.front().Count.Visible() {
		t.Error("hovering one stack expanded the other")
	}
	s.hover(front.Summary)
	if got := s.fill(front); got[3] != 0xff {
		t.Errorf("the hovered card's plate alpha %#02x, want opaque", got[3])
	}
	if got := s.fill(behind); got[3] == 0xff {
		t.Error("a card the pointer is not over turned opaque")
	}

	s.leave()
	if st.expanded() || !st.front().Count.Visible() || st.clear.Visible() || front.Actions.Visible() || front.Body.MaxLines() != notifyview.BodyLines {
		t.Errorf("after leaving: expanded %v, count shown %v, clear shown %v, actions shown %v", st.expanded(), st.front().Count.Visible(), st.clear.Visible(), front.Actions.Visible())
	}
	if got := s.fill(front); got != rest {
		t.Errorf("after leaving the plate is %v, want the resting %v", got, rest)
	}
}

func (s *surface) plate(w widget.Boundser) [4]byte {
	s.t.Helper()
	b := w.Bounds()
	return s.pixel(b.X+b.W/2, b.Y+1)
}

func TestTheClearAllButtonIsFrostedAtRestAndOpaqueUnderThePointer(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupMaxVisible = 6
	s := newSurface(t, cfg)
	mail, _ := s.burst()
	s.hover(s.card(mail[2]).Summary)
	st := s.stackOf(mail[2])
	if !st.clear.Visible() {
		t.Fatal("the hovered stack shows no clear-all button")
	}
	rest := s.plate(st.clear)
	if rest[3] == 0 || rest[3] == 0xff {
		t.Errorf("clear all at rest has plate %v, want frosted like the cards", rest)
	}
	s.hover(st.clear)
	if hovered := s.plate(st.clear); hovered[3] != 0xff {
		t.Errorf("clear all under the pointer has plate %v, want opaque", hovered)
	}
}

// The stacks keep popup-gap from every edge of the surface, as from
// each other, so no card or clear-all button touches the screen edge
// the surface is anchored to; the gap follows popup-gap.
func TestStacksInsetFromTheSurfaceEdges(t *testing.T) {
	for _, gap := range []config.Size{config.Scale(1), config.Px(20)} {
		cfg := config.DefaultsNotification()
		cfg.PopupGap = gap
		s := newSurface(t, cfg)
		mail, chat := s.burst()
		inset := int(gap.ResolvePx(popupGapBasePx, float64(s.p.cfg.Styling.Scale)))
		host := s.host.Bounds()
		top, bottom := s.stackOf(chat[2]).root.Bounds(), s.stackOf(mail[2]).root.Bounds()
		if top.Y != inset || host.H-(bottom.Y+bottom.H) != inset {
			t.Errorf("gap %v: stacks span %d..%d of a %dpx surface, want %dpx from the top and the bottom", gap, top.Y, bottom.Y+bottom.H, host.H, inset)
		}
		for _, id := range []uint32{mail[2], chat[2]} {
			b := s.card(id).Root.Bounds()
			if b.X != inset || host.W-(b.X+b.W) != inset {
				t.Errorf("gap %v: card %d spans x %d..%d of a %dpx surface, want %dpx from either side", gap, id, b.X, b.X+b.W, host.W, inset)
			}
		}
		s.hover(s.card(mail[2]).Summary)
		host = s.host.Bounds()
		clear := s.stackOf(mail[2]).clear.Bounds()
		card := s.card(mail[2]).Root.Bounds()
		if right := host.W - (clear.X + clear.W); right != inset || clear.X+clear.W != card.X+card.W {
			t.Errorf("gap %v: clear all ends %dpx from the edge at %d, the card at %d; want both %dpx in", gap, right, clear.X+clear.W, card.X+card.W, inset)
		}
	}
}

// The count of the cards behind a collapsed stack's front sits inline
// in that card's top row, inside the card and the surface; no other
// card shows one.
func TestCountSitsInsideTheFrontCard(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupMaxVisible = 6
	s := newSurface(t, cfg)
	mail, _ := s.burst()
	front := s.card(mail[2])
	b, c, host := front.Count.Bounds(), front.Root.Bounds(), s.host.Bounds()
	if !front.Count.Visible() || b.W == 0 {
		t.Fatal("the front card shows no count")
	}
	if b.X < c.X || b.Y < c.Y || b.X+b.W > c.X+c.W || b.Y+b.H > c.Y+c.H {
		t.Errorf("count %+v leaves its card %+v", b, c)
	}
	if b.X < 0 || b.Y < 0 || b.X+b.W > host.W || b.Y+b.H > host.H {
		t.Errorf("count %+v leaves the %dx%d surface", b, host.W, host.H)
	}
	if !within(front.Head, front.Count) {
		t.Error("the count is not in the front card's top row")
	}
	for _, id := range mail[:2] {
		if s.card(id).Count.Visible() {
			t.Errorf("card %d behind the front shows a count", id)
		}
	}
}

// The urgency bar runs down the card's left edge, inside its border,
// and nothing of it shows along the top edge.
func TestUrgencyBarRunsDownTheLeftEdge(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupUrgencyBar = config.UrgencyBarThresholdLow
	s := newSurface(t, cfg)
	id := s.notify("mail", "Urgent")
	s.sync()
	c := s.card(id)
	if !c.Root.HasClass("urgency-bar") {
		t.Fatal("a normal card under the low threshold has no urgency bar")
	}
	accent, _ := apptheme.New(s.p.cfg).RenderPalette().Token(config.TokenAccent)
	want := accent.Straight()
	near := func(px [4]byte) bool {
		for i := range 3 {
			if d := int(px[i]) - int(want[i]); d < -12 || d > 12 {
				return false
			}
		}
		return px[3] == 0xff
	}
	b := c.Root.Bounds()
	for _, y := range []int{b.Y + b.H/3, b.Y + b.H/2, b.Y + 2*b.H/3} {
		if px := s.pixel(b.X+1, y); !near(px) {
			t.Errorf("left edge at y %d paints %v, want the accent %v", y, px, want)
		}
	}
	for _, x := range []int{b.X + b.W/3, b.X + b.W/2, b.X + 2*b.W/3} {
		if px := s.pixel(x, b.Y+1); near(px) {
			t.Errorf("top edge at x %d paints the accent %v", x, px)
		}
	}
}

// Without compositor blur the frosted cards rest opaque: what is behind
// them would show through unblurred.
func TestCardsRestOpaqueWithoutBlur(t *testing.T) {
	s := newSurface(t, config.DefaultsNotification())
	id := s.notify("mail", "One")
	s.sync()
	s.host.AddClass(css.BlurUnavailable)
	s.layout()
	if got := s.fill(s.card(id)); got[3] != 0xff {
		t.Errorf("without blur the plate alpha is %#02x, want opaque", got[3])
	}
}

// Hovering a stack pauses the countdowns of all its cards, a card
// arriving meanwhile included, while the other stack keeps counting;
// leaving resumes each with the time it had left.
func TestHoverPausesTheStacksCountdown(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupDurationMS = 40
	s := newSurface(t, cfg)
	a := s.notify("mail", "A")
	b := s.notify("mail", "B")
	other := s.notify("chat", "C")
	s.sync()
	s.clock.Advance(10 * time.Millisecond)
	s.hover(s.card(b).Summary)
	late := s.notify("mail", "Late")
	s.sync()
	s.clock.Advance(time.Hour)
	live := map[uint32]bool{}
	for _, n := range s.svc.Popups() {
		live[n.ID] = true
	}
	if !live[a] || !live[b] || !live[late] {
		t.Fatalf("the hovered stack's cards timed out: live %v", live)
	}
	if live[other] {
		t.Error("the stack not hovered stopped counting")
	}
	s.leave()
	s.clock.Advance(27 * time.Millisecond)
	if got := len(s.svc.Popups()); got != 3 {
		t.Fatalf("the leave restarted short of the 28ms the oldest had left: popups = %d", got)
	}
	s.clock.Advance(13 * time.Millisecond)
	if got := len(s.svc.Popups()); got != 0 {
		t.Fatalf("the stack survived the leave: popups = %d", got)
	}
}

// A popup arriving for another stack leaves the hovered stack as it
// is: still under the pointer, expanded, its countdowns paused.
func TestSyncKeepsTheHoveredStackOpen(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupDurationMS = 40
	s := newSurface(t, cfg)
	a := s.notify("mail", "A")
	b := s.notify("mail", "B")
	s.sync()
	s.hover(s.card(b).Summary)
	s.notify("chat", "C")
	s.sync()
	if st := s.stackOf(a); !st.expanded() {
		t.Error("a sync collapsed the hovered stack")
	}
	s.clock.Advance(time.Hour)
	live := map[uint32]bool{}
	for _, n := range s.svc.Popups() {
		live[n.ID] = true
	}
	if !live[a] || !live[b] {
		t.Errorf("a sync resumed the hovered stack's countdowns: live %v", live)
	}
}

// A stack whose last card goes while the pointer is on it leaves the
// surface, the hover leaving with it, and the surface takes the next
// popup as before.
func TestStackLeavingUnderThePointer(t *testing.T) {
	s := newSurface(t, config.DefaultsNotification())
	id := s.notify("mail", "Only")
	s.sync()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c := s.card(id)
		s.hover(c.Summary)
		s.click(c.Close)
		s.sync()
	}()
	waittest.For(t, done, "closing the hovered stack's last card to leave the surface running")
	if got := s.p.stackOrder(); len(got) != 0 {
		t.Fatalf("stacks after closing the last card: %v", got)
	}
	next := s.notify("chat", "Next")
	s.sync()
	if st := s.stackOf(next); st.expanded() {
		t.Error("a new stack opened expanded with the pointer gone")
	}
}

// With popup-hover-pause off a hovered stack still expands but keeps
// counting down.
func TestHoverPauseOffKeepsCounting(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupHoverPause = false
	cfg.PopupDurationMS = 30
	s := newSurface(t, cfg)
	id := s.notify("app", "Bare")
	s.sync()
	s.hover(s.card(id).Summary)
	if !s.stackOf(id).expanded() {
		t.Error("a hovered stack did not expand with hover-pause off")
	}
	s.clock.Advance(30 * time.Millisecond)
	if got := len(s.svc.Popups()); got != 0 {
		t.Fatalf("a hovered card paused with hover-pause off: popups = %d", got)
	}
}

// A reload while a stack is hovered resumes its countdowns: the pointer
// leaves with the surface, and no stack is left to hear it.
func TestReloadReleasesAHoveredStack(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupDurationMS = 40
	s := newSurface(t, cfg)
	id := s.notify("mail", "A")
	s.sync()
	s.hover(s.card(id).Summary)
	next := config.Defaults()
	next.Notification = cfg
	s.p.SetConfig(next, config.ChangesOf(""))
	s.clock.Advance(40 * time.Millisecond)
	if got := len(s.svc.Popups()); got != 0 {
		t.Fatalf("a popup hovered across a reload never timed out: popups = %d", got)
	}
}

// Clear all on an expanded stack takes every notification of its group
// off the screen, out of the history and out of the store, the ones
// popup-max-visible keeps off screen included, whatever the close
// button's behavior, and only those; a collapsed stack or a stack of
// one offers no clear all. The clear runs off the loop, yet the first
// flush of the service after the click has its write.
func TestClearAllRemovesTheStacksNotifications(t *testing.T) {
	for _, behavior := range []config.PopupCloseBehavior{config.PopupCloseBehaviorDismiss, config.PopupCloseBehaviorRemove} {
		cfg := config.DefaultsNotification()
		cfg.PopupCloseBehavior = behavior
		s := newSurface(t, cfg)
		st := notifytest.AttachStore(t, s.svc)
		mail, chat := s.burst()
		single := s.notify("calendar", "Meeting")
		s.sync()
		s.hover(s.card(single).Summary)
		if s.stackOf(single).clear.Visible() {
			t.Errorf("%s: a stack of one offers clear all", behavior)
		}
		stack := s.stackOf(mail[2])
		if stack.clear.Visible() {
			t.Errorf("%s: a collapsed stack offers clear all", behavior)
		}
		s.hover(s.card(mail[2]).Summary)
		s.click(stack.clear)
		onDisk := notifytest.IDs(st.Stored(t))
		s.p.sync()
		up, kept := notifytest.IDs(s.svc.Popups()), notifytest.IDs(notifytest.History(t, s.svc))
		for _, id := range mail {
			if up[id] || kept[id] || onDisk[id] {
				t.Errorf("%s: clear all left mail %d: popped %v, in history %v, stored %v", behavior, id, up[id], kept[id], onDisk[id])
			}
		}
		for _, id := range append(chat, single) {
			if !kept[id] || !onDisk[id] {
				t.Errorf("%s: clear all on the mail stack took %d: in history %v, stored %v", behavior, id, kept[id], onDisk[id])
			}
		}
		for _, id := range chat[1:] {
			if !up[id] {
				t.Errorf("%s: clear all on the mail stack took chat %d off the screen", behavior, id)
			}
		}
		if s.svc.Count() != len(chat)+1 {
			t.Errorf("%s: count = %d, want %d", behavior, s.svc.Count(), len(chat)+1)
		}
	}
}

// Clear all leaves the loop free however long the bus takes, and each
// of the stack's apps still gets its closed signal, no other's.
func TestClearAllDoesNotWaitForTheBus(t *testing.T) {
	s := newSurface(t, config.DefaultsNotification())
	mail, _ := s.burst()
	stack := s.stackOf(mail[2])
	s.hover(s.card(mail[2]).Summary)
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unblock)
	var closed sync.Map
	s.svc.SetEmitter(func(signal string, args ...any) {
		<-release
		if signal == fdnotify.Interface+".NotificationClosed" {
			closed.Store(args[0], true)
		}
	})
	clicked := make(chan struct{})
	go func() {
		defer close(clicked)
		s.click(stack.clear)
	}()
	waittest.For(t, clicked, "the click to end without waiting for the bus")
	waittest.Until(t, func() bool { return len(s.svc.Popups()) == 3 }, "the popups leaving while the bus blocks")
	unblock()
	count := func() int {
		n := 0
		closed.Range(func(_, _ any) bool { n++; return true })
		return n
	}
	waittest.Until(t, func() bool { return count() == len(mail) }, "the mail stack's closed signals")
	for _, id := range mail {
		if _, ok := closed.Load(id); !ok {
			t.Errorf("mail %d got no closed signal", id)
		}
	}
}

func TestSyncTracksPopupSet(t *testing.T) {
	p, svc := newTestPopups(t, config.DefaultsNotification())
	svc.Receive(notifications.Request{AppName: "app", Summary: "One", Body: "body"})
	p.sync()
	if got := p.Visible(); got != 1 {
		t.Fatalf("visible = %d, want 1", got)
	}
	// DND keeps new cards off; the one already up stays.
	svc.SetDND(true)
	svc.Receive(notifications.Request{AppName: "app", Summary: "Two"})
	p.sync()
	if got := p.Visible(); got != 1 {
		t.Fatalf("under dnd = %d, want only the card shown before", got)
	}
	svc.SetDND(false)
	// Dismissal drops the card.
	svc.DismissAll()
	p.sync()
	if got := p.Visible(); got != 0 {
		t.Fatalf("after dismiss all = %d", got)
	}
}

// popup-max-visible caps the cards across all stacks, the oldest off
// first.
func TestSyncCapsAtMaxVisible(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupMaxVisible = 2
	p, svc := newTestPopups(t, cfg)
	svc.Receive(notifications.Request{AppName: "app", Summary: "One"})
	b := svc.Receive(notifications.Request{AppName: "other", Summary: "Two"})
	c := svc.Receive(notifications.Request{AppName: "app", Summary: "Three"})
	p.sync()
	if got := p.Visible(); got != 2 {
		t.Fatalf("visible = %d, want the 2 cap", got)
	}
	if got := p.stackOrder(); !slices.EqualFunc(got, [][]uint32{{c}, {b}}, slices.Equal) {
		t.Errorf("stacks = %v, want the oldest capped off", got)
	}
}

// TestCardsPlayTheirExit pins the exit: a dismissed card leaves the
// live set at once but stays in its stack, in its place, until its
// transition lands; the stack goes with its last card, and with
// animations off at once.
func TestCardsPlayTheirExit(t *testing.T) {
	p, svc := newTestPopups(t, config.DefaultsNotification())
	a := svc.Receive(notifications.Request{AppName: "app", Summary: "First"})
	b := svc.Receive(notifications.Request{AppName: "app", Summary: "Second"})
	p.sync()
	if rev := cardOf(t, p, b).rev; !rev.Revealed() || rev.Transition() != widget.RevealSlideLeft {
		t.Errorf("a new card: revealed %v, transition %v; want entering with the configured slide from the right", rev.Revealed(), rev.Transition())
	}
	leaving := cardOf(t, p, b)
	svc.DismissPopup(b)
	p.sync()
	if got := p.Visible(); got != 1 {
		t.Errorf("live cards = %d, want the dismissed one gone from the live set", got)
	}
	if got := p.stackOrder(); !slices.EqualFunc(got, [][]uint32{{b, a}}, slices.Equal) {
		t.Fatalf("stack mid-exit = %v, want the leaving card still in its place", got)
	}
	if leaving.rev.Revealed() {
		t.Error("the dismissed card is not exiting")
	}
	if got := leaving.rev.Transition(); got != widget.RevealLift {
		t.Errorf("the dismissed card leaves by %v, want the default lift", got)
	}
	leaving.rev.Finish()
	if got := p.stackOrder(); !slices.EqualFunc(got, [][]uint32{{a}}, slices.Equal) {
		t.Errorf("stack after the exit = %v, want [[%d]]", got, a)
	}

	// Disabled animations snap: the card and its stack go with the sync.
	p.cfg.Animations.Enabled = false
	svc.DismissPopup(a)
	p.sync()
	if got := p.stackOrder(); len(got) != 0 {
		t.Errorf("stacks with animations off = %v, want none at once", got)
	}
}

func TestCardTransitionFollowsConfig(t *testing.T) {
	ncfg := config.DefaultsNotification()
	ncfg.PopupPosition = config.ScreenTopCenter
	p, svc := newTestPopups(t, ncfg)
	enter, exit := config.AnimationGenie, config.AnimationSlideRight
	p.cfg.Animations.Notifications.Enter = &enter
	p.cfg.Animations.Notifications.Exit = &exit
	id := svc.Receive(notifications.Request{AppName: "app", Summary: "One"})
	p.sync()
	rev := cardOf(t, p, id).rev
	if rev.Transition() != widget.RevealGenie {
		t.Errorf("enter transition = %v, want the per-surface genie", rev.Transition())
	}
	svc.DismissPopup(id)
	p.sync()
	if rev.Transition() != widget.RevealSlideRight {
		t.Errorf("exit transition = %v, want the per-surface slide-right", rev.Transition())
	}
	if !popupAtTop(config.ScreenTopCenter) || popupAtTop(config.ScreenCenterLeft) {
		t.Error("genie edge: top positions collapse up, the rest down")
	}
}

// cardOf is the built card for id, laid out on its own and expanded,
// as its hovered stack shows it.
func cardOf(t *testing.T, p *Popups, id uint32) *card {
	t.Helper()
	c, ok := p.cards[id]
	if !ok {
		t.Fatalf("no card for %d", id)
	}
	c.SetFull(true)
	widget.SizeWithin(c.Root, widget.Size{W: testCardWidth, H: 600})
	c.Root.Arrange(render.Rect{W: testCardWidth, H: 600})
	return c
}

// click presses and releases at the center of w through a router over
// the card.
func click(c *card, w widget.Boundser) {
	at := point(w)
	r := &widget.Router{Root: c.Root}
	r.Move(at)
	r.Press(evdev.BTNLeft, at, 0, widget.NoInputTime)
	r.Release(evdev.BTNLeft, at, widget.NoInputTime)
}

// signals records the service's D-Bus emissions.
type signals struct {
	mu   sync.Mutex
	seen []string
}

func (s *signals) emit(member string, args ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = append(s.seen, strings.TrimPrefix(member, fdnotify.Interface+".")+fmt.Sprint(args...))
}

func (s *signals) count(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, m := range s.seen {
		if strings.HasPrefix(m, prefix) {
			n++
		}
	}
	return n
}

// A card's top row is the app icon, the app name and the age, the
// summary sits under it in heading weight, and the body under that in
// muted text.
func TestCardContent(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.IconSource = config.IconSourceMapped
	cfg.PopupUrgencyBar = config.UrgencyBarThresholdCritical
	p, svc, _ := newPopupsAhead(t, cfg, 5*time.Minute+time.Second)
	full := svc.Receive(notifications.Request{AppName: "firefox", Summary: "Download done", Body: "a &amp; <b>b</b>", Hints: map[string]dbus.Variant{"urgency": dbus.MakeVariant(byte(2))}})
	bare := svc.Receive(notifications.Request{Summary: "No app"})
	p.sync()
	c := cardOf(t, p, full)
	if c.appLabel().Text() != "firefox" || c.Summary.Text() != "Download done" || c.Body.Text() != "a & b" || !c.Body.Visible() {
		t.Errorf("card = %q / %q / %q", c.appLabel().Text(), c.Summary.Text(), c.Body.Text())
	}
	if !c.Summary.HasClass(css.Heading) || !c.Body.HasClass(css.DimLabel) {
		t.Errorf("summary classes %v, body classes %v; want heading and muted", c.Summary.Classes(), c.Body.Classes())
	}
	if c.Time.Text() != shelllocale.T("notification-popup-time-minutes-ago", i18n.Str("minutes", "5")) {
		t.Errorf("time = %q", c.Time.Text())
	}
	if treetest.WithClass(c.Head, "notification-popup-icon") == nil || treetest.WithClass(c.Head, "notification-popup-time") == nil {
		t.Error("the top row lacks the icon or the age")
	}
	if !c.Root.HasClass("critical") || !c.Root.HasClass("urgency-bar") || !c.Root.HasClass("notification-popup-card") || !c.Root.HasClass(css.BlurBehind) {
		t.Errorf("classes = %v", c.Root.Classes())
	}
	if c.Root.HasClass("shadow") != cfg.PopupShadow {
		t.Error("the shadow class does not follow popup-shadow")
	}
	if c.Actions.Visible() {
		t.Error("an action row without actions")
	}
	b := cardOf(t, p, bare)
	if b.appLabel().Text() != shelllocale.T("notification-popup-unknown-app") || b.Body.Visible() {
		t.Errorf("bare card: app %q body visible %v", b.appLabel().Text(), b.Body.Visible())
	}
	if b.Root.HasClass("urgency-bar") || !b.Root.HasClass("normal") {
		t.Errorf("a normal card under the default threshold: %v", b.Root.Classes())
	}

	cfg.PopupShadow = !cfg.PopupShadow
	cfg.PopupUrgencyBar = config.UrgencyBarThresholdNone
	next := config.Defaults()
	next.Notification = cfg
	p.SetConfig(next, config.ChangesOf(""))
	if c := cardOf(t, p, full); c.Root.HasClass("shadow") != cfg.PopupShadow || c.Root.HasClass("urgency-bar") {
		t.Errorf("after a reload: %v", c.Root.Classes())
	}
}

func TestCardCloseBehavior(t *testing.T) {
	for _, tc := range []struct {
		behavior    config.PopupCloseBehavior
		keepHistory bool
	}{
		{config.PopupCloseBehaviorDismiss, true},
		{config.PopupCloseBehaviorRemove, false},
	} {
		cfg := config.DefaultsNotification()
		cfg.PopupCloseBehavior = tc.behavior
		s := newSurface(t, cfg)
		id := s.svc.Receive(notifications.Request{AppName: "app", Summary: "Close me", Actions: []string{"default", "Open"}})
		var sig signals
		s.svc.SetEmitter(sig.emit)
		s.sync()
		c := s.card(id)
		s.hover(c.Summary)
		s.click(c.Close)
		if len(s.svc.Popups()) != 0 {
			t.Errorf("%s: the popup stayed", tc.behavior)
		}
		if kept := len(notifytest.History(t, s.svc)) == 1; kept != tc.keepHistory {
			t.Errorf("%s: in history %v, want %v", tc.behavior, kept, tc.keepHistory)
		}
		if sig.count("ActionInvoked") != 0 {
			t.Errorf("%s: the close button invoked the default action", tc.behavior)
		}
		// The default action reaches the app under either behavior: it is
		// invoked before the close can take the notification away.
		open := s.svc.Receive(notifications.Request{AppName: "app", Summary: "Open me", Actions: []string{"default", "Open"}})
		s.sync()
		s.click(s.card(open).Summary)
		if sig.count("ActionInvoked"+fmt.Sprint(open, notifymodel.DefaultActionID)) != 1 {
			t.Errorf("%s: default action not invoked: %v", tc.behavior, sig.seen)
		}
	}
}

func TestCardActionsAndDefault(t *testing.T) {
	p, svc := newTestPopups(t, config.DefaultsNotification())
	id := svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Actions: []string{
		"default", "Open", "a", "One", "b", "Two", "c", "Three", "d", "Four",
	}})
	plain := svc.Receive(notifications.Request{AppName: "chat", Summary: "No default"})
	var sig signals
	svc.SetEmitter(sig.emit)
	p.sync()
	c := cardOf(t, p, id)
	rows := c.Actions.Children()
	if !c.Actions.Visible() || len(rows) != 2 || len(rows[0].(*widget.Box).Children()) != 3 || len(rows[1].(*widget.Box).Children()) != 1 {
		t.Fatalf("action rows = %d, want 3 + 1 without the default", len(rows))
	}
	// A click on plain text invokes the default action.
	click(c, c.Summary)
	if sig.count("ActionInvoked"+fmt.Sprint(id, notifymodel.DefaultActionID)) != 1 || len(svc.Popups()) != 1 {
		t.Errorf("default: %v, popups %d", sig.seen, len(svc.Popups()))
	}
	// No default action: a click on the card does nothing.
	pc := cardOf(t, p, plain)
	click(pc, pc.Summary)
	if sig.count("ActionInvoked"+strconv.FormatUint(uint64(plain), 10)) != 0 {
		t.Error("a card without a default action invoked one")
	}

	// An action button invokes its action and dismisses.
	other := svc.Receive(notifications.Request{AppName: "chat", Summary: "Reply", Actions: []string{"reply", "Reply"}})
	p.sync()
	oc := cardOf(t, p, other)
	btn := oc.Actions.Children()[0].(*widget.Box).Children()[0].(*widget.Button)
	click(oc, btn)
	if sig.count("ActionInvoked"+fmt.Sprint(other, "reply")) != 1 {
		t.Errorf("action: %v", sig.seen)
	}
	for _, n := range notifytest.History(t, svc) {
		if n.ID == other {
			t.Error("an invoked notification stayed in the history")
		}
	}
}

// A click on a card's body opens it as a click on its title does; with
// no default action it opens nothing.
func TestACardOpensFromAClickOnItsBody(t *testing.T) {
	p, svc := newTestPopups(t, config.DefaultsNotification())
	id := svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Body: "are you there?", Actions: []string{"default", "Open"}})
	plain := svc.Receive(notifications.Request{AppName: "chat", Summary: "No default", Body: "nothing to open"})
	var sig signals
	svc.SetEmitter(sig.emit)
	p.sync()
	c := cardOf(t, p, id)
	click(c, c.Body)
	if got := sig.count("ActionInvoked" + fmt.Sprint(id, notifymodel.DefaultActionID)); got != 1 {
		t.Errorf("a click on the body invoked the default action %d times, want 1: %v", got, sig.seen)
	}
	pc := cardOf(t, p, plain)
	click(pc, pc.Body)
	if got := sig.count("ActionInvoked" + strconv.FormatUint(uint64(plain), 10)); got != 0 {
		t.Errorf("a click on the body of a card without a default action invoked %d actions", got)
	}
}

// tokenMinter answers every token request with token and err.
type tokenMinter struct {
	token string
	err   error
}

func (m tokenMinter) RequestActivationToken(done func(string, error)) { done(m.token, m.err) }

// A press on the card or an action button mints a token, which goes
// out as ActivationToken right before the ActionInvoked; on a
// compositor without xdg-activation the action goes alone.
func TestActionPressesCarryTheirToken(t *testing.T) {
	p, svc := newTestPopups(t, config.DefaultsNotification())
	p.minter = tokenMinter{token: "tok-9"}
	var sig signals
	svc.SetEmitter(sig.emit)
	id := svc.Receive(notifications.Request{AppName: "chat", Summary: "Ping", Actions: []string{"default", "Open", "reply", "Reply"}})
	p.sync()
	c := cardOf(t, p, id)
	click(c, c.Summary)
	other := svc.Receive(notifications.Request{AppName: "chat", Summary: "Again", Actions: []string{"reply", "Reply"}})
	p.sync()
	oc := cardOf(t, p, other)
	click(oc, oc.Actions.Children()[0].(*widget.Box).Children()[0].(*widget.Button))
	sig.mu.Lock()
	seen := slices.DeleteFunc(slices.Clone(sig.seen), func(m string) bool { return strings.HasPrefix(m, "NotificationClosed") })
	sig.mu.Unlock()
	want := []string{
		"ActivationToken" + fmt.Sprint(id, "tok-9"), "ActionInvoked" + fmt.Sprint(id, notifymodel.DefaultActionID),
		"ActivationToken" + fmt.Sprint(other, "tok-9"), "ActionInvoked" + fmt.Sprint(other, "reply"),
	}
	if !slices.Equal(seen, want) {
		t.Errorf("signals = %q, want %q", seen, want)
	}

	p.minter = tokenMinter{err: app.ErrActivationUnavailable}
	last := svc.Receive(notifications.Request{AppName: "chat", Summary: "Last", Actions: []string{"default", "Open"}})
	p.sync()
	lc := cardOf(t, p, last)
	click(lc, lc.Summary)
	if sig.count("ActivationToken"+strconv.FormatUint(uint64(last), 10)) != 0 || sig.count("ActionInvoked"+fmt.Sprint(last, notifymodel.DefaultActionID)) != 1 {
		t.Errorf("without xdg-activation: %v", sig.seen)
	}
}

func TestPopupMargins(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupMarginX = config.Scale(1)
	cfg.PopupMarginY = config.Px(20)
	cfg.PopupPosition = config.ScreenTopRight
	if got := popupMargins(cfg, 2); got != (app.Margins{Top: 20, Right: 24}) {
		t.Errorf("top-right = %+v, want y 20px on top, x 1x12x2 on the right", got)
	}
	cfg.PopupPosition = config.ScreenBottomCenter
	if got := popupMargins(cfg, 1); got != (app.Margins{Bottom: 20}) {
		t.Errorf("bottom-center = %+v, want only the bottom", got)
	}
	cfg.PopupPosition = config.ScreenCenterLeft
	if got := popupMargins(cfg, 1); got != (app.Margins{Left: 12}) {
		t.Errorf("center-left = %+v, want only the left", got)
	}
}

func TestZeroPopupDurationSticks(t *testing.T) {
	cfg := config.DefaultsNotification()
	cfg.PopupDurationMS = 0
	p, svc := newTestPopups(t, cfg)
	svc.Receive(notifications.Request{AppName: "app", Summary: "Sticky"})
	p.sync()
	if got := p.Visible(); got != 1 {
		t.Fatalf("visible = %d", got)
	}
}

func TestSetConfigRebuildsTheStacksWithTheNewLimits(t *testing.T) {
	cfg := config.DefaultsNotification()
	p, svc := newTestPopups(t, cfg)
	for range 3 {
		svc.Receive(notifications.Request{AppName: "app", Summary: "hi"})
	}
	p.sync()
	if got := p.Visible(); got != 3 {
		t.Fatalf("visible = %d, want 3 under the default limit", got)
	}
	cfg.PopupMaxVisible = 1
	next := config.Defaults()
	next.Notification = cfg
	p.SetConfig(next, config.ChangesOf(""))
	if got := p.Visible(); got != 1 {
		t.Errorf("after a reload with popup-max-visible = 1: visible = %d", got)
	}
	cfg.PopupMaxVisible = 5
	cfg.PopupStack = config.PopupStackOff
	next = config.Defaults()
	next.Notification = cfg
	p.SetConfig(next, config.ChangesOf(""))
	if got := p.stackOrder(); len(got) != 3 {
		t.Errorf("after a reload with popup-stack off: stacks %v, want one per card", got)
	}
}

// testCardWidth is the width the card tests lay a card out at.
const testCardWidth = 380

// The card is lys-ui's card, its top row an Item, its actions small
// outline buttons in one homogeneous row; the labels take their ink
// from the stylesheet, and only a default action brings the pointer.
func TestCardIsAnItemInACard(t *testing.T) {
	p, svc := newTestPopups(t, config.DefaultsNotification())
	plain := svc.Receive(notifications.Request{AppName: "app", Summary: "Plain"})
	acting := svc.Receive(notifications.Request{AppName: "app", Summary: "Acting", Body: "body", Actions: []string{"default", "Open", "a", "A", "b", "B"}})
	p.sync()
	c := cardOf(t, p, acting)
	if !c.Root.HasClass(css.Card) {
		t.Error("the card is not lys-ui's card")
	}
	for _, l := range treetest.All[*widget.Label](c.Root) {
		if l.Color() != 0 {
			t.Errorf("label %q pins ink %#08x over the stylesheet", l.Text(), uint32(l.Color()))
		}
	}
	rows := treetest.WithClass(c.Root, "notification-popup-action-row")
	if len(rows) != 1 || !rows[0].(*widget.Box).Homogeneous() {
		t.Errorf("action rows %v, want one homogeneous row", rows)
	}
	buttons := treetest.WithClass(c.Root, "notification-popup-action-btn")
	if len(buttons) != 2 || !widget.HasClass(buttons[0], css.Outline) {
		t.Errorf("%d action buttons, want the two non-default actions as outline buttons", len(buttons))
	}
	if widget.CursorNameOf(c.Root) != xcursor.ShapePointer {
		t.Error("a card with a default action shows the pointer")
	}
	if widget.CursorNameOf(cardOf(t, p, plain).Root) != "" {
		t.Error("a card without a default action shows the pointer")
	}
}

// appLabel is the card's app name, its top row Item's title.
func (c *card) appLabel() *widget.Label {
	return treetest.WithClass(c.Head, "title")[0].(*widget.Label)
}

// A stack is the configured card width whatever room the surface
// offers: the Items inside fill only their cards.
func TestStackKeepsItsWidth(t *testing.T) {
	p, svc := newTestPopups(t, config.DefaultsNotification())
	id := svc.Receive(notifications.Request{AppName: "app", Summary: "Ping", Body: "body"})
	p.sync()
	st := p.stacks[0]
	sz := widget.SizeWithinAsChild(st.root, widget.Size{W: 1920, H: 1080})
	want := notifyview.Width(float64(p.cfg.Styling.Scale))
	if sz.W != want {
		t.Errorf("the stack of %d measures %dpx wide in a 1920px surface, want %d", id, sz.W, want)
	}
}

func TestRunEndsWithItsLife(t *testing.T) {
	p, _ := newTestPopups(t, config.Defaults().Notification)
	life, end := context.WithCancel(t.Context())
	ran := make(chan struct{})
	go func() {
		defer close(ran)
		p.Run(life)
	}()
	end()
	waittest.For(t, ran, "Run to end with its life")
}

func TestABurstOfEventsSyncsOnce(t *testing.T) {
	p, svc := newTestPopups(t, config.DefaultsNotification())
	var posted []func()
	post := func(fn func()) { posted = append(posted, fn) }
	burst := make(chan notifications.Event, 20)
	for i := range 20 {
		id := svc.Receive(notifications.Request{AppName: "app", Summary: fmt.Sprintf("Ping %d", i), Body: "body"})
		burst <- notifications.Event{Kind: notifications.EventAdd, ID: id}
	}
	close(burst)
	p.follow(t.Context(), burst, post)
	if len(posted) != 1 {
		t.Fatalf("20 events before the loop turned queued %d syncs, want 1", len(posted))
	}
	posted[0]()
	if want := min(20, int(p.cfg.Notification.PopupMaxVisible)); len(p.cards) != want {
		t.Errorf("the one sync showed %d popups, want %d", len(p.cards), want)
	}
}

func TestFollowEndsWithItsEvents(t *testing.T) {
	p, _ := newTestPopups(t, config.DefaultsNotification())
	var posted int
	events := make(chan notifications.Event)
	close(events)
	p.follow(t.Context(), events, func(func()) { posted++ })
	if posted != 0 {
		t.Errorf("a feed that closed without events queued %d syncs", posted)
	}
}
