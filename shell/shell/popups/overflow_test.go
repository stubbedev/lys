package popups

import (
	"strconv"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// overflowOutputH is the height of the output the overflow tests map
// on: shorter than tallStack's cards unfolded.
const overflowOutputH = 480

// tallStack is how many cards of one app the overflow tests post.
const tallStack = 8

// mappedSurface is a surface mapped through a fake on an output
// outputH tall, as the shell maps it: the tree the window shows, capped
// by the output, laid out as the layer surface lays it out, within the
// output.
func mappedSurface(t *testing.T, ncfg config.NotificationConfig, outputH int32) *surface {
	t.Helper()
	p, svc, clock := newClockedPopups(t, ncfg)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p.sheet = apptheme.New(p.cfg).Sheet
	p.cfg.Animations.Enabled = false
	t.Cleanup(anim.SetInstant(true))
	p.outputs = func() []*app.Output { return []*app.Output{{Name: "DP-1", LogicalW: surfaceW, LogicalH: outputH}} }
	p.open = func(app.LayerConfig) (window, error) { return &fakeWindow{}, nil }
	p.host, p.list = p.newHost()
	s := &surface{t: t, p: p, svc: svc, clock: clock, host: p.host, r: &widget.Router{Root: p.host}}
	widget.SetRemovedHook(s.r.Forget)
	t.Cleanup(func() { widget.SetRemovedHook(nil) })
	return s
}

// layoutWithin lays the surface out within an output outputH tall, as
// the layer surface follows its root's natural size there, again while
// a layout leaves another pending as a frame does.
func (s *surface) layoutWithin(outputH int) {
	for range layoutPasses {
		sz := widget.SizeWithin(s.host, widget.Size{W: surfaceW, H: outputH})
		s.host.Arrange(render.Rect{W: sz.W, H: sz.H})
		if !widget.LayoutPending(s.host) {
			return
		}
	}
	s.t.Fatalf("the surface's layout did not settle in %d passes", layoutPasses)
}

// layoutPasses bounds the passes a frame lays a tree out in.
const layoutPasses = 4

// tall posts n cards of one app and syncs them into one stack.
func (s *surface) tall(n int) *stack {
	s.t.Helper()
	var id uint32
	for i := range n {
		id = s.notify("mail", "Mail "+strconv.Itoa(i), "default", "Open", "reply", "Reply")
	}
	s.p.sync()
	s.layoutWithin(overflowOutputH)
	return s.stackOf(id)
}

// unfold rests the pointer on the stack's front card and lays the
// surface out again; the pointer's motion reaches the popups as the
// window's OnPointerMove does.
func (s *surface) unfold(st *stack) {
	s.t.Helper()
	s.moveTo(point(st.front().Summary))
	if !st.expanded() {
		s.t.Fatal("the pointer on the front card did not unfold the stack")
	}
}

func (s *surface) moveTo(at widget.Point) {
	s.r.Move(at)
	s.p.pointerMoved()
	s.layoutWithin(overflowOutputH)
}

// wheel scrolls one wheel step down over the resting pointer and lays
// the surface out again, rehovering as the next frame does.
func (s *surface) wheel(steps int) {
	s.r.Axis(0, float64(steps), 0)
	s.layoutWithin(overflowOutputH)
	s.r.Rehover()
	s.layoutWithin(overflowOutputH)
}

// shows reports whether w lies whole on the surface.
func (s *surface) shows(w widget.Boundser) bool {
	view, b := s.host.Bounds(), w.Bounds()
	return b.Intersect(view) == b
}

// listCap is the most of an output outputH tall the list may take: all
// of it but popup-margin-y at either end.
func (s *surface) listCap(outputH int) int {
	m := popupMargins(s.p.cfg.Notification, float64(s.p.cfg.Styling.Scale))
	return outputH - 2*int(m.Top+m.Bottom)
}

func overflowConfig() config.NotificationConfig {
	cfg := config.DefaultsNotification()
	cfg.PopupMaxVisible = tallStack
	cfg.PopupMarginY = config.Px(20)
	return cfg
}

// An unfolded stack taller than its output is held to the output's
// height less popup-margin-y at either end, and the wheel over it
// scrolls it down to its last card, the stack unfolded throughout; a
// touchpad's pixels scroll it as well (#886).
func TestATallStackStaysWithinItsOutputAndScrollsToItsLastCard(t *testing.T) {
	s := mappedSurface(t, overflowConfig(), overflowOutputH)
	st := s.tall(tallStack)
	width, cardW := s.host.Bounds().W, st.front().Root.Bounds().W
	s.unfold(st)
	limit := s.listCap(overflowOutputH)
	natural := widget.SizeWithin(s.p.list, widget.Size{W: surfaceW, H: 1 << 20}).H
	if natural <= limit {
		t.Fatalf("the unfolded stack is %dpx tall, no taller than the %dpx it is held to: the test shows nothing", natural, limit)
	}
	if h := s.host.Bounds().H; h > limit {
		t.Fatalf("the surface is %dpx tall on a %dpx output, want at most %d", h, overflowOutputH, limit)
	}
	if w, cw := s.host.Bounds().W, st.front().Root.Bounds().W; w != width || cw != cardW {
		t.Errorf("scrolling, the surface is %dpx wide and the card %d, want %d and %d as folded: the bar takes no room", w, cw, width, cardW)
	}
	last := st.cards[len(st.cards)-1]
	if s.shows(last.swipe) {
		t.Fatal("the last card shows before any scroll")
	}
	for range 50 {
		if s.shows(last.swipe) {
			break
		}
		s.wheel(1)
		if !st.expanded() {
			t.Fatal("scrolling the stack folded it")
		}
	}
	if !s.shows(last.swipe) {
		t.Fatalf("the last card %v never scrolled onto the surface %v", last.swipe.Bounds(), s.host.Bounds())
	}
	before := last.swipe.Bounds().Y
	s.r.AxisPixels(0, -60, 0)
	s.layoutWithin(overflowOutputH)
	if got := last.swipe.Bounds().Y; got != before+60 {
		t.Errorf("60px of touchpad up moved the last card from y %d to %d, want %d", before, got, before+60)
	}
	if !st.expanded() {
		t.Error("the touchpad scroll folded the stack")
	}
}

// A stack that fits lies exactly as it would on an output with room
// to spare: the cap leaves it alone, the wheel moves nothing, and the
// scroll around the list clips none of what it paints past its edges,
// the cards' shadows.
func TestAShortStackLiesAsWithoutTheCap(t *testing.T) {
	capped := mappedSurface(t, overflowConfig(), overflowOutputH)
	free := mappedSurface(t, overflowConfig(), surfaceH)
	var bounds [2][]render.Rect
	for i, s := range []*surface{capped, free} {
		st := s.tall(2)
		s.unfold(st)
		s.wheel(3)
		if host, list := widget.PaintReach(s.host), widget.PaintReach(s.p.list); host != list {
			t.Errorf("the surface paints %+v past its edges, the list %+v: the scroll clipped it", host, list)
		}
		bounds[i] = append(bounds[i], s.host.Bounds(), s.p.list.Bounds())
		for _, c := range st.cards {
			bounds[i] = append(bounds[i], c.Root.Bounds())
		}
	}
	if len(bounds[0]) != len(bounds[1]) {
		t.Fatalf("%d rects capped, %d free", len(bounds[0]), len(bounds[1]))
	}
	for i := range bounds[0] {
		if bounds[0][i] != bounds[1][i] {
			t.Errorf("rect %d is %v under the cap, %v without", i, bounds[0][i], bounds[1][i])
		}
	}
}

// Folding a scrolled stack clamps the offset back to the content, which
// then fits and lies as it did before the scroll, and cards leaving a
// hovered stack keep the offset within what is left, no blank past the
// list's end, the card under the pointer in view.
func TestFoldingAndLeavingCardsClampTheOffset(t *testing.T) {
	s := mappedSurface(t, overflowConfig(), overflowOutputH)
	st := s.tall(tallStack)
	folded := []render.Rect{s.host.Bounds(), st.front().Root.Bounds()}
	s.unfold(st)
	for range 50 {
		s.wheel(1)
	}
	if s.p.list.Bounds().Y >= 0 {
		t.Fatalf("the unfolded stack did not scroll: the list at %v", s.p.list.Bounds())
	}
	s.leave()
	s.layoutWithin(overflowOutputH)
	if st.expanded() {
		t.Fatal("the stack stayed unfolded with the pointer gone")
	}
	if got := []render.Rect{s.host.Bounds(), st.front().Root.Bounds()}; got[0] != folded[0] || got[1] != folded[1] {
		t.Errorf("folded after the scroll the surface and the front card are %v, want %v as before it", got, folded)
	}

	s.unfold(st)
	hovered := st.cards[tallStack-3]
	for range 50 {
		if s.shows(hovered.swipe) {
			break
		}
		s.wheel(1)
	}
	s.moveTo(point(hovered.Summary))
	if !hovered.swipe.HoverWithin() || !st.expanded() {
		t.Fatal("the pointer on the card does not hover it")
	}
	gone := st.cards[:3]
	for _, c := range gone {
		if c.swipe.Bounds().Y+c.swipe.Bounds().H > s.host.Bounds().Y {
			t.Fatalf("card %d is on the surface: the test needs the cards leaving above it", c.id)
		}
		s.svc.DismissPopup(c.id)
	}
	s.p.sync()
	s.layoutWithin(overflowOutputH)
	host, list := s.host.Bounds(), s.p.list.Bounds()
	if list.Y > host.Y || list.Y+list.H < host.Y+host.H {
		t.Errorf("after %d cards left the list spans %v of the surface %v, want it covering it", len(gone), list, host)
	}
	if !s.shows(hovered.swipe) {
		t.Errorf("the card under the pointer %v left the surface %v", hovered.swipe.Bounds(), host)
	}
}

// What a scroll brings under the resting pointer takes its hover only
// once the pointer moves: a stack scrolled under it stays folded and
// the hovered one unfolded until then, and the pointer's next motion
// over the other stack unfolds it in place of the first.
func TestAScrollHoldsTheHoverUntilThePointerMoves(t *testing.T) {
	cfg := overflowConfig()
	cfg.PopupMaxVisible = tallStack + 1
	s := mappedSurface(t, cfg, overflowOutputH)
	s.notify("chat", "Chat")
	upper := s.tall(tallStack)
	lower := s.p.stacks[1]
	if s.p.stacks[0] != upper {
		t.Fatal("the newest stack is not on top")
	}
	s.unfold(upper)
	view := s.host.Bounds()
	s.moveTo(widget.Point{X: view.X + view.W/2, Y: view.Y + view.H - 10})
	if !upper.root.HoverWithin() {
		t.Fatal("the pointer at the foot of the viewport left the unfolded stack")
	}
	for range 50 {
		s.wheel(1)
		if lower.root.HoverWithin() {
			break
		}
	}
	if !lower.root.HoverWithin() {
		t.Fatal("no scroll brought the other stack under the pointer")
	}
	if !upper.expanded() || lower.expanded() {
		t.Fatalf("a scroll moved the hover: the hovered stack unfolded %v, the one scrolled under the pointer %v", upper.expanded(), lower.expanded())
	}
	shown := lower.root.Bounds().Intersect(s.host.Bounds())
	s.moveTo(widget.Point{X: shown.X + shown.W/2, Y: shown.Y + shown.H/2})
	if upper.expanded() || !lower.expanded() {
		t.Errorf("the pointer moved onto the other stack: the first unfolded %v, the other %v", upper.expanded(), lower.expanded())
	}
}

// Leaving a stack for the list's edge, where its scrollbar runs, keeps
// it unfolded: only leaving the surface folds it.
func TestTheListsEdgeKeepsTheStackUnfolded(t *testing.T) {
	s := mappedSurface(t, overflowConfig(), overflowOutputH)
	st := s.tall(tallStack)
	s.unfold(st)
	view := s.host.Bounds()
	s.moveTo(widget.Point{X: view.X + view.W - 2, Y: view.Y + view.H/2})
	if st.root.HoverWithin() {
		t.Fatal("the list's edge is inside the stack")
	}
	if !st.expanded() {
		t.Error("moving onto the list's edge folded the stack")
	}
	s.leave()
	if st.expanded() {
		t.Error("leaving the surface kept the stack unfolded")
	}
}

// Scrolling a tall unfolded stack copies the list's pixels and paints
// only the band the move exposed and the scrollbar's strip, within an
// allocation budget; at rest it paints nothing. It counts work, never
// time.
func TestScrollingATallStackCopiesItsPixels(t *testing.T) {
	treetest.PinFrameClock(t)
	s := mappedSurface(t, overflowConfig(), overflowOutputH)
	st := s.tall(tallStack)
	s.unfold(st)
	size := widget.SizeWithin(s.host, widget.Size{W: surfaceW, H: overflowOutputH})
	d := treetest.NewFrames(treetest.DrawRecorded)
	d.Start(t, s.host, size.W, size.H, treetest.ReportSizes[0].Num, render.Color(0))
	d.Settle(t, 4)
	d.SettleIdle(t, 200)
	const stepPx = 12
	frames := d.Run(t, "scroll", 8, func(int) { s.r.AxisPixels(0, stepPx, 0) })
	view := d.DeviceRect(s.host.Bounds())
	band := d.DeviceRect(render.Rect{W: s.host.Bounds().W, H: stepPx + 2})
	strip := d.DeviceRect(render.Rect{W: scrollbarStrip, H: s.host.Bounds().H})
	budget := view.W*band.H + strip.W*view.H
	for i, f := range frames.Frames {
		if f.Copied == 0 {
			t.Errorf("scroll frame %d copied nothing", i)
		}
		if f.Painted > budget {
			t.Errorf("scroll frame %d painted %d device px, want at most the exposed band and the bar's strip, %d", i, f.Painted, budget)
		}
	}
	if got := treetest.Median(frames, func(f treetest.FrameStat) uint64 { return f.Allocs }); testbuild.AllocBudgetsHold && got > scrollFrameAllocs {
		t.Errorf("a scroll frame allocates %d times at the median, budget %d", got, scrollFrameAllocs)
	}
	d.SettleIdle(t, 200)
	rest := d.Run(t, "at rest", 4, nil)
	if got := treetest.Max(rest, func(f treetest.FrameStat) int { return f.Painted }); got != 0 {
		t.Errorf("the scrolled stack at rest paints %d device px in a frame, want none", got)
	}
	d.CheckWhole(t)
}

// scrollbarStrip is the width of the strip a scroll's bar paints in.
const scrollbarStrip = 8

// scrollFrameAllocs is a scroll frame's allocation budget: a frame
// cutting into the cards the move exposed allocates their piles' card
// lists and the frame driver's copy of its damage; 4 at the median.
const scrollFrameAllocs = 6

// usableBar is the thickness of a bar reserving the top of the output.
const usableBar = 30

// A bar's exclusive zone shrinks the list's cap by the zone: before the
// compositor reports the usable area the output's height caps it, a
// report of the output whole leaves that cap, and a report of the room
// beside a 30px bar caps the list 30px shorter.
func TestABarShrinksTheCapByItsZone(t *testing.T) {
	s := mappedSurface(t, overflowConfig(), overflowOutputH)
	var report func(widget.Size)
	var watched *app.Output
	s.p.watchUsable = func(out *app.Output, fn func(widget.Size)) (func(), error) {
		watched, report = out, fn
		return func() {}, nil
	}
	st := s.tall(tallStack)
	s.unfold(st)
	if watched == nil || watched.Name != "DP-1" {
		t.Fatalf("the popups follow the usable area of %v, want the output they map on", watched)
	}
	limit := s.listCap(overflowOutputH)
	if h := s.host.Bounds().H; h != limit {
		t.Fatalf("before a report the surface is %dpx tall, want the output's cap %d", h, limit)
	}
	report(widget.Size{W: surfaceW, H: overflowOutputH})
	s.layoutWithin(overflowOutputH)
	if h := s.host.Bounds().H; h != limit {
		t.Errorf("with no zone reserved the surface is %dpx tall, want %d", h, limit)
	}
	report(widget.Size{W: surfaceW, H: overflowOutputH - usableBar})
	s.layoutWithin(overflowOutputH)
	if h := s.host.Bounds().H; h != limit-usableBar {
		t.Errorf("beside a %dpx bar the surface is %dpx tall, want %d", usableBar, h, limit-usableBar)
	}
}
