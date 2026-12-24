package app

import (
	"errors"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/popup"
	"github.com/stubbedev/lys/ui/internal/repaint"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// fakePopSurface records the loop's calls on a popover's popup.
type fakePopSurface struct {
	destroyed, dismissed bool
	frames               int
	// w, h is the requested size; resizes records each Resize.
	w, h    int
	resizes [][2]int
	// x, y is the placed position, side the side placed on, and holds
	// each Hold.
	x, y     int
	side     Gravity
	holds    []popup.Hold
	catchAll bool
	surf     wl.Surface
}

func (f *fakePopSurface) Size() (int, int)         { return f.w, f.h }
func (f *fakePopSurface) HostSurface() *wl.Surface { return &f.surf }

func (f *fakePopSurface) Hold(h popup.Hold) { f.holds = append(f.holds, h) }
func (f *fakePopSurface) Side() Gravity     { return f.side }
func (f *fakePopSurface) CatchAll(on bool)  { f.catchAll = on }

func (f *fakePopSurface) Destroyed() bool            { return f.destroyed }
func (f *fakePopSurface) EnsureUsable() error        { return nil }
func (f *fakePopSurface) Dismissed() bool            { return f.dismissed }
func (f *fakePopSurface) MarkFrame()                 { f.frames++ }
func (f *fakePopSurface) RequestedSize() (int, int)  { return f.w, f.h }
func (f *fakePopSurface) Gutter() int                { return 2 }
func (f *fakePopSurface) Position() (int, int, bool) { return f.x, f.y, true }
func (f *fakePopSurface) Resize(w, h int) bool {
	f.resizes = append(f.resizes, [2]int{w, h})
	f.w, f.h = w, h
	return true
}

// fakePopPainter records passes and drains its content's damage as the
// real painter does.
type fakePopPainter struct {
	root           widget.Widget
	passes, closes int
	err            error
	// canFade is whether the compositor takes a content fade, and fades
	// what it was handed.
	canFade bool
	fades   []float64
	// streamed is how many passes were told the size streams, streaming
	// what the last one was told.
	streamed  int
	streaming bool
	// watcher hears the passes, and states counts the state it was asked
	// to commit.
	watcher repaint.Observer
	states  int
}

func (f *fakePopPainter) Watch(o repaint.Observer) { f.watcher = o }
func (f *fakePopPainter) OweState()                { f.states++ }

func (f *fakePopPainter) SetStreaming(on bool) {
	f.streaming = on
	if on {
		f.streamed++
	}
}

func (f *fakePopPainter) Collect() bool {
	_, damaged := widget.CollectDamage(f.root)
	return damaged
}
func (f *fakePopPainter) Pass(time.Time) (bool, error)    { f.passes++; return true, f.err }
func (f *fakePopPainter) Deadline() (time.Time, bool)     { return time.Time{}, false }
func (f *fakePopPainter) TakeFrame() (uint32, bool, bool) { return 0, false, false }
func (f *fakePopPainter) Close()                          { f.closes++ }
func (f *fakePopPainter) Shown() bool                     { return false }
func (f *fakePopPainter) SetContentFade(alpha float64) bool {
	if f.canFade {
		f.fades = append(f.fades, alpha)
	}
	return f.canFade
}

func newLoopPopover(content widget.Widget) (*openPopover, *fakePopSurface, *fakePopPainter, *int) {
	surf := &fakePopSurface{}
	root := &popoverKeyRoot{onDismiss: func() {}, content: content}
	painter := &fakePopPainter{root: root}
	closed := 0
	op := &openPopover{
		host: &fakeHost{w: 100, h: 100}, pop: surf, painter: painter,
		router: &widget.Router{Root: root}, keyRoot: root, unhost: func() {},
		popover: &Popover{}, detach: func() {}, fireClosed: func() { closed++ }, unanchor: func() {},
	}
	return op, surf, painter, &closed
}

func TestDrivePopoversPaintsOnDamageAndReapsDestroyed(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	label := widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "a", render.RGB(255, 255, 255))
	op, surf, painter, closed := newLoopPopover(label)
	op.keyRoot.Arrange(render.Rect{W: 100, H: 30})
	widget.CollectDamage(op.keyRoot)
	a := &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{op}}
	a.popovers.openOrReplace(op.host, op.popover)

	// Nothing changed: a pass, no repaint request.
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if painter.passes != 1 || surf.frames != 0 {
		t.Fatalf("idle: passes %d frames %d", painter.passes, surf.frames)
	}
	// Loop work ran (an Invoke): the content changed, so it repaints.
	label.SetText("b")
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if surf.frames != 1 {
		t.Errorf("damaged content: frames %d, want a repaint", surf.frames)
	}
	// A pass with nothing damaged (loop work that left the content
	// alone, a timer elsewhere) repaints nothing (#327).
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if surf.frames != 1 {
		t.Errorf("undamaged pass: frames %d, want no repaint", surf.frames)
	}
	// The exit tween landed: reaped, closed once, registry cleared.
	surf.destroyed = true
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(a.openPopovers) != 0 || painter.closes != 1 || *closed != 1 || a.popovers.get(op.host) != nil {
		t.Errorf("reap: %d open, %d closes, %d closed, registry %v", len(a.openPopovers), painter.closes, *closed, a.popovers.get(op.host))
	}
	if err := a.drivePopovers(time.Now()); err != nil || painter.passes != 3 {
		t.Errorf("a reaped popover was driven again: %d passes", painter.passes)
	}
}

func TestDrivePopoversSurfacesPaintErrors(t *testing.T) {
	op, _, painter, _ := newLoopPopover(widget.NewSpacer(1, 1))
	painter.err = errors.New("wire")
	a := &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{op}}
	if err := a.drivePopovers(time.Now()); err == nil {
		t.Error("a paint failure was swallowed")
	}
}

// A focused Entry inside a popover takes typed text and editing keys;
// Esc dismisses anyway; without focus, actions reach the content.
func TestPopoverKeysReachAFocusedEntry(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	entry := widget.NewEntry(widget.TextFace{Font: face, Px: 13}, render.RGB(255, 255, 255))
	op, surf, _, _ := newLoopPopover(entry)
	dismissed := 0
	op.keyRoot.onDismiss = func() { dismissed++ }
	op.keyRoot.Arrange(render.Rect{W: 200, H: 30})
	tr := &fakeTranslator{
		text: map[uint32]string{30: "a", 48: "b"},
		syms: map[uint32]xkb.Keysym{30: xkb.Keysym('a'), 48: xkb.Keysym('b'), 14: xkb.KeyBackSpace, 1: xkb.KeyEscape},
	}
	a := &Application{anim: anim.NewClock(time.Now), accels: newAccelTable(time.Now)}

	// Unfocused: a printable key does not type.
	a.deliverPopoverKey(tr, op, 30, 0)
	if entry.Text() != "" {
		t.Fatalf("unfocused entry got %q", entry.Text())
	}
	// Click to focus, then type and edit.
	at := widget.Point{X: entry.Bounds().X + 5, Y: entry.Bounds().Y + 5}
	op.router.Press(evdev.BTNLeft, at, 0, widget.NoInputTime)
	op.router.Release(evdev.BTNLeft, at, widget.NoInputTime)
	a.deliverPopoverKey(tr, op, 30, 0)
	a.deliverPopoverKey(tr, op, 48, 0)
	a.deliverPopoverKey(tr, op, 14, 0)
	if entry.Text() != "a" {
		t.Errorf("typed text = %q, want a", entry.Text())
	}
	if surf.frames < 3 {
		t.Errorf("keys did not request repaints: %d", surf.frames)
	}
	a.deliverPopoverKey(tr, op, 1, 0)
	if dismissed != 1 {
		t.Errorf("Esc with a focused entry: dismissed %d", dismissed)
	}
}

// A focused search field in a popover takes Esc while it holds a query,
// clearing it; Esc on the empty field dismisses as before.
func TestPopoverEscClearsAFocusedSearchFirst(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	search := widget.NewSearchEntry(widget.TextFace{Font: face, Px: 13}, "")
	op, _, _, _ := newLoopPopover(search)
	dismissed := 0
	op.keyRoot.onDismiss = func() { dismissed++ }
	op.keyRoot.Arrange(render.Rect{W: 200, H: 30})
	if err := op.router.SetFocus(search); err != nil {
		t.Fatal(err)
	}
	search.SetText("feat")
	tr := &fakeTranslator{syms: map[uint32]xkb.Keysym{1: xkb.KeyEscape}}
	a := &Application{anim: anim.NewClock(time.Now), accels: newAccelTable(time.Now)}
	a.deliverPopoverKey(tr, op, 1, 0)
	if search.Text() != "" || dismissed != 0 {
		t.Fatalf("Esc on a query: text %q, dismissed %d, want it cleared and the popover open", search.Text(), dismissed)
	}
	a.deliverPopoverKey(tr, op, 1, 0)
	if dismissed != 1 {
		t.Errorf("Esc on the empty search: dismissed %d, want 1", dismissed)
	}
}

func TestKeyPopoverIsTheNewestLiveOne(t *testing.T) {
	older, oldSurf, _, _ := newLoopPopover(widget.NewSpacer(1, 1))
	newer, newSurf, _, _ := newLoopPopover(widget.NewSpacer(1, 1))
	a := &Application{anim: anim.NewClock(time.Now)}
	if a.keyPopover() != nil {
		t.Error("no popovers: a key target")
	}
	a.openPopovers = []*openPopover{older, newer}
	if a.keyPopover() != newer {
		t.Error("the newest popover does not hold the keyboard")
	}
	newSurf.dismissed = true
	if a.keyPopover() != older {
		t.Error("a dismissing popover still takes keys")
	}
	oldSurf.dismissed = true
	if a.keyPopover() != nil {
		t.Error("all dismissing: still a key target")
	}
}

func TestPumpReportsWork(t *testing.T) {
	a := testApp(nil)
	if a.pump(time.Now()) {
		t.Error("an empty pump reported work")
	}
	a.Invoke(func() {})
	if !a.pump(time.Now()) {
		t.Error("an Invoke did not report work")
	}
}

func TestPopoverSetFocusRoutesThroughItsRouter(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	a, b := widget.NewEntry(widget.TextFace{Font: face, Px: 13}, 0), widget.NewEntry(widget.TextFace{Font: face, Px: 13}, 0)
	content := widget.NewBox(widget.Column, 0, 0)
	content.Append(a, false)
	content.Append(b, false)
	op, surf, _, _ := newLoopPopover(content)
	p := op.popover
	p.focus = func(w widget.Widget) error {
		if err := op.router.SetFocus(w); err != nil {
			return err
		}
		op.pop.MarkFrame()
		return nil
	}
	p.SetFocus(b)
	if op.router.Focused() != b || surf.frames != 1 {
		t.Errorf("focused %v frames %d, want b and a repaint", op.router.Focused(), surf.frames)
	}
	p.markClosed()
	p.SetFocus(a)
	if op.router.Focused() != b {
		t.Error("a closed popover moved focus")
	}
	var none *Popover
	none.SetFocus(a) // nil-safe
}

// TestPopoverClickReachesTheWidgetUnderThePointer pins the popover's
// pointer routing: a press and release over a button inside the
// content click that button. Regression: the root's hit test answered
// the whole content, so no widget inside any popover ever got a click.
func TestPopoverClickReachesTheWidgetUnderThePointer(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	clicks := 0
	button := widget.NewButton(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "go", render.RGB(255, 255, 255)), 4, 4)
	button.OnClick = func() { clicks++ }
	content := widget.NewBox(widget.Column, 0, 10)
	content.Append(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "title", render.RGB(255, 255, 255)), false)
	content.Append(button, false)
	op, _, _, _ := newLoopPopover(content)
	widget.SizeWithin(op.keyRoot, widget.Size{W: 200, H: 200})
	op.keyRoot.Arrange(render.Rect{W: 200, H: 200})

	b := button.Bounds()
	at := widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	if hit := op.keyRoot.HitTest(at); hit != widget.Widget(button) {
		t.Fatalf("hit %T, want the button", hit)
	}
	op.router.Move(at)
	op.router.Press(evdev.BTNLeft, at, 0, widget.NoInputTime)
	op.router.Release(evdev.BTNLeft, at, widget.NoInputTime)
	if clicks != 1 {
		t.Errorf("clicks = %d, want the button clicked once", clicks)
	}
	// Off the button: nothing clicks; off the content, the root answers.
	op.router.Press(evdev.BTNLeft, widget.Point{X: 2, Y: 2}, 0, widget.NoInputTime)
	op.router.Release(evdev.BTNLeft, widget.Point{X: 2, Y: 2}, widget.NoInputTime)
	if clicks != 1 {
		t.Error("a press off the button clicked it")
	}
	if hit := op.keyRoot.HitTest(widget.Point{X: 500, Y: 500}); hit != widget.Widget(op.keyRoot) {
		t.Errorf("off-content hit = %T, want the root", hit)
	}
}

// TestNestedPopoverChain pins the chain bookkeeping: a parent's close
// tears its children down deepest first through their own teardown, a
// child that closes on its own leaves the parent's list, and Root and
// Child walk the links.
func TestNestedPopoverChain(t *testing.T) {
	var order []string
	mk := func(name string, parent *Popover) *Popover {
		p := &Popover{parent: parent}
		p.teardown = func() {
			order = append(order, name)
			p.closeChildren()
		}
		if parent != nil {
			parent.children = append(parent.children, p)
		}
		return p
	}
	root := mk("root", nil)
	mid := mk("mid", root)
	leaf := mk("leaf", mid)
	if leaf.Root() != root || root.Child() != mid || mid.Child() != leaf || leaf.Child() != nil || mid.Parent() != root {
		t.Fatal("chain links")
	}
	root.closeChildren()
	if len(order) != 2 || order[0] != "mid" || order[1] != "leaf" || root.Child() != nil {
		t.Errorf("teardown order = %v", order)
	}
	// A child closing on its own leaves its parent alone.
	other := mk("other", root)
	root.dropChild(other)
	if root.Child() != nil {
		t.Error("a closed child stayed listed")
	}
}

// TestDrivePopoversReapsChildrenFirst pins the wire order: a nested
// popover destroyed in the same pass as its parent goes first, so the
// parent never leaves while a child of it is still mapped.
func TestDrivePopoversReapsChildrenFirst(t *testing.T) {
	var order []string
	mk := func(name string) *openPopover {
		op, surf, _, _ := newLoopPopover(widget.NewBox(widget.Column, 0, 0))
		surf.destroyed = true
		op.fireClosed = func() { order = append(order, name) }
		return op
	}
	parent, child := mk("parent"), mk("child")
	a := &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{parent, child}}
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "child" || order[1] != "parent" || len(a.openPopovers) != 0 {
		t.Errorf("reaped %v", order)
	}
	// Survivors keep their order.
	keep1, _, _, _ := newLoopPopover(widget.NewBox(widget.Column, 0, 0))
	keep2, _, _, _ := newLoopPopover(widget.NewBox(widget.Column, 0, 0))
	a.openPopovers = []*openPopover{keep1, keep2}
	_ = a.drivePopovers(time.Now())
	if a.openPopovers[0] != keep1 || a.openPopovers[1] != keep2 {
		t.Error("live popovers were reordered")
	}
}

// TestHeldModsReadsTheSession pins HeldMods to the session's keyboard
// state: nothing held is no modifiers.
func TestHeldModsReadsTheSession(t *testing.T) {
	a := &Application{anim: anim.NewClock(time.Now), sess: wlsession.Unconnected()}
	if a.HeldMods() != 0 {
		t.Errorf("held = %v with no keyboard state", a.HeldMods())
	}
}

// TestDrivePopoversFitsGrowingContent pins the resize: content whose
// natural size changed (a menu re-published with more rows) asks the
// popup for the new size plus its gutter, once; unchanged content and
// a dismissed popover ask nothing.
func TestDrivePopoversFitsGrowingContent(t *testing.T) {
	box := widget.NewBox(widget.Column, 0, 0)
	box.Append(widget.NewSpacer(40, 20), false)
	op, surf, _, _ := newLoopPopover(box)
	surf.w, surf.h = 44, 24 // 40x20 plus the gutter
	op.keyRoot.Arrange(render.Rect{W: 40, H: 20})
	widget.CollectDamage(op.keyRoot)
	a := &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{op}}

	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(surf.resizes) != 0 {
		t.Fatalf("unchanged content resized: %v", surf.resizes)
	}
	box.Append(widget.NewSpacer(60, 30), false)
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(surf.resizes) != 1 || surf.resizes[0] != [2]int{64, 54} {
		t.Fatalf("grown content: resizes %v, want one to 64x54", surf.resizes)
	}
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(surf.resizes) != 1 {
		t.Errorf("the same size was asked for again: %v", surf.resizes)
	}
	surf.dismissed = true
	box.Append(widget.NewSpacer(10, 10), false)
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(surf.resizes) != 1 {
		t.Errorf("a dismissed popover resized: %v", surf.resizes)
	}
}

// The content's own size request floors the popover, as GTK honors a
// popover's width and height requests: content smaller than the
// request fits the request, and content that outgrows it grows past.
func TestPopoverFitHonorsTheContentsSizeRequest(t *testing.T) {
	box := widget.NewBox(widget.Column, 0, 0)
	box.Append(widget.NewSpacer(40, 20), false)
	op, surf, _, _ := newLoopPopover(box)
	surf.w, surf.h = 44, 24
	op.keyRoot.Arrange(render.Rect{W: 40, H: 20})
	widget.CollectDamage(op.keyRoot)
	a := &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{op}}
	box.SetSizeRequest(100, 80)
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	// The fake surface's gutter is 2px a side.
	if got := surf.resizes[len(surf.resizes)-1]; got != [2]int{104, 84} {
		t.Errorf("small content fits %v, want the 100x80 request plus the gutter", got)
	}
	op.keyRoot.Arrange(render.Rect{W: 100, H: 80})
	widget.CollectDamage(op.keyRoot)
	// The fake host's 100px caps the width; the height grows past the
	// request.
	box.Append(widget.NewSpacer(90, 100), false)
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := surf.resizes[len(surf.resizes)-1]; got != [2]int{104, 124} {
		t.Errorf("grown content fits %v, want 100x120 plus the gutter", got)
	}
}

// A shrinking popover keeps its surface while the content's layout
// motion carries it down, then resizes once to the final size; a
// growing one grows at once (#225).
func TestPopoverShrinkWaitsForTheContent(t *testing.T) {
	now := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return now })
	content := widget.NewBox(widget.Column, 0, 0)
	content.SetLayoutMotion(widget.LayoutMotionSmooth)
	content.Append(widget.NewSpacer(50, 60), false)
	op, surf, _, _ := newLoopPopover(content)
	t.Cleanup(widget.Host(content, clock))
	surf.w, surf.h = 54, 64
	a := &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{op}}
	a.popovers.openOrReplace(op.host, op.popover)
	buf := make([]byte, render.Stride(100)*100)
	cv := render.New(buf, render.Stride(100), 100, 100)
	frame := func() {
		t.Helper()
		if err := a.drivePopovers(time.Now()); err != nil {
			t.Fatal(err)
		}
		op.keyRoot.Arrange(render.Rect{X: 2, Y: 2, W: surf.w - 4, H: surf.h - 4})
		widget.AttachAnimations(clock)
		widget.CollectDamage(op.keyRoot)
		op.keyRoot.Paint(cv)
	}
	frame()
	frame()
	content.Clear()
	content.Append(widget.NewSpacer(50, 20), false)
	frame()
	if len(surf.resizes) != 0 {
		t.Fatalf("the surface resized at once to %v", surf.resizes)
	}
	for range 60 {
		now = now.Add(anim.FrameInterval)
		clock.Tick(now)
		frame()
		if widget.ShownRect(content).H > 20 && len(surf.resizes) != 0 {
			t.Fatalf("the surface resized to %v while the content was still shown %v", surf.resizes, widget.ShownRect(content))
		}
	}
	if len(surf.resizes) != 1 || surf.resizes[0] != [2]int{54, 24} {
		t.Errorf("resizes %v, want one, to 54x24, after the content landed", surf.resizes)
	}
	content.Append(widget.NewSpacer(50, 40), false)
	frame()
	if last := surf.resizes[len(surf.resizes)-1]; last != [2]int{54, 64} {
		t.Errorf("growing resized to %v, want 54x64 at once", last)
	}
}

func TestAPopoverOpenedFromACloseHookSurvivesThePass(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	old, surf, _, _ := newLoopPopover(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "old", render.RGB(255, 255, 255)))
	next, _, _, _ := newLoopPopover(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "next", render.RGB(255, 255, 255)))
	a := &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{old}}
	old.fireClosed = func() { a.openPopovers = append(a.openPopovers, next) }
	surf.destroyed = true
	if err := a.drivePopovers(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(a.openPopovers) != 1 || a.openPopovers[0] != next {
		t.Fatalf("open popovers after the pass: %d, want the one the hook opened", len(a.openPopovers))
	}
}

type quietPopPainter struct{ fakePopPainter }

func (*quietPopPainter) Collect() bool { return false }

func TestAllocBudgetDrivePopovers(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	op, _, _, _ := newLoopPopover(widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "a", render.RGB(255, 255, 255)))
	op.keyRoot.Arrange(render.Rect{W: 100, H: 30})
	op.painter = &quietPopPainter{}
	a := &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{op}}
	if allocs := testing.AllocsPerRun(100, func() {
		if err := a.drivePopovers(time.Now()); err != nil {
			t.Fatal(err)
		}
	}); allocs != 0 {
		t.Errorf("a popover pass allocates %v", allocs)
	}
}

// A popover whose content is a revealer fades through its surface: each
// frame of the revealer's fade out goes to the compositor, down to
// hidden, so a blur behind the popover fades with it. Where the
// compositor cannot fade the surface the revealer is told so and paints
// its fade, and a revealer inside the content is no surface's root.
func TestAPopoversRevealerFadesThroughItsSurface(t *testing.T) {
	now := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return now })
	card := widget.NewBox(widget.Column, 0, 0)
	inner := widget.NewRevealer(widget.NewSpacer(50, 20))
	card.Append(inner, false)
	rev := widget.NewRevealer(card)
	rev.SetDuration(100 * time.Millisecond)
	op, _, painter, _ := newLoopPopover(rev)
	painter.canFade = true
	a := &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{op}}
	t.Cleanup(widget.SetSurfaceFade(a.fadeSurface))
	t.Cleanup(widget.Host(rev, clock))
	op.keyRoot.Arrange(render.Rect{W: 50, H: 20})
	rev.SetRevealed(true)
	rev.Finish()
	painter.fades = nil

	rev.SetRevealed(false)
	for range 20 {
		widget.AttachAnimations(clock)
		now = now.Add(anim.FrameInterval)
		clock.Tick(now)
	}
	if len(painter.fades) < 3 {
		t.Fatalf("the fade out handed the compositor %v, want a step per frame", painter.fades)
	}
	for i := 1; i < len(painter.fades); i++ {
		if painter.fades[i] >= painter.fades[i-1] {
			t.Fatalf("the fade out went %v, want it falling every frame", painter.fades)
		}
	}
	if last := painter.fades[len(painter.fades)-1]; last != 0 {
		t.Errorf("the fade out ended at %v, want hidden", last)
	}

	if a.fadeSurface(inner, 0.5) {
		t.Error("a revealer inside the content faded the popover's surface")
	}
	painter.canFade = false
	if a.fadeSurface(rev, 0.5) {
		t.Error("a compositor that cannot fade the popover was reported fading it")
	}
}

// The blur behind a popover whose revealer zooms out shrinks with the
// card instead of staying the card's rectangle until the popover
// closes: the shape the painter publishes is the revealer's frame.
func TestAPopoversBlurShrinksWithItsZoomingCard(t *testing.T) {
	now := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return now })
	rev := widget.NewRevealer(widget.NewSpacer(100, 60))
	rev.SetTransition(widget.RevealZoom)
	rev.SetDuration(100 * time.Millisecond)
	op, _, _, _ := newLoopPopover(rev)
	t.Cleanup(widget.Host(rev, clock))
	op.keyRoot.Arrange(render.Rect{W: 100, H: 60})
	rev.SetRevealed(true)
	rev.Finish()
	area := func() int {
		a := 0
		for _, r := range op.keyRoot.BackdropRegion() {
			a += r.W * r.H
		}
		return a
	}
	if got := area(); got != 100*60 {
		t.Fatalf("at rest the popover blurs %d px, want its 6000", got)
	}
	rev.SetRevealed(false)
	for range 3 {
		widget.AttachAnimations(clock)
		now = now.Add(anim.FrameInterval)
		clock.Tick(now)
	}
	if got := area(); got <= 0 || got >= 100*60*3/4 {
		t.Errorf("zooming out the popover blurs %d px, want a shrinking part of its 6000", got)
	}
}

// A popover whose content's size transitions keeps up with it in steps,
// not frames: growing, the surface asks for a popoverGrowStep beyond the
// content when the content outgrows it, shrinking it holds, and either
// way it takes the content's exact size once the transition lands. The
// card follows the transition frame by frame, placed where a surface of
// its own size would show it, and each frame arranges a widget once.
func TestAPopoverFollowsASizeTransitionInSteps(t *testing.T) {
	now := time.Unix(1750000000, 0)
	clock := anim.NewClock(func() time.Time { return now })
	stack := widget.NewStack().Add("short", widget.NewSpacer(200, 80)).Add("tall", widget.NewSpacer(320, 300))
	stack.SetHomogeneous(false)
	stack.SetInterpolateSize(true)
	stack.SetTransition(widget.StackCrossfade, 200*time.Millisecond)
	card := widget.NewBox(widget.Column, 0, 0)
	card.SetLayoutMotion(widget.LayoutMotionSmooth)
	card.Append(stack, false)
	op, surf, painter, _ := newLoopPopover(card)
	t.Cleanup(widget.Host(card, clock))
	surf.w, surf.h = 204, 84
	a := &Application{anim: anim.NewClock(time.Now), openPopovers: []*openPopover{op}}
	a.popovers.openOrReplace(op.host, op.popover)
	buf := make([]byte, render.Stride(600)*600)
	cv := render.New(buf, render.Stride(600), 600, 600)
	widgets := widget.CountWidgets(card)
	frame := func() {
		t.Helper()
		if err := a.drivePopovers(time.Now()); err != nil {
			t.Fatal(err)
		}
		op.keyRoot.Arrange(render.Rect{X: 2, Y: 2, W: surf.w - 4, H: surf.h - 4})
		widget.AttachAnimations(clock)
		widget.CollectDamage(op.keyRoot)
		op.keyRoot.Paint(cv)
	}
	frame()
	frame()
	for _, sw := range []struct {
		page    string
		resizes int
		rest    [2]int
	}{{"tall", 3, [2]int{324, 304}}, {"short", 1, [2]int{204, 84}}} {
		surf.resizes = nil
		stack.Show(sw.page)
		frame()
		frames := 0
		for ; clock.Active() && frames < 60; frames++ {
			now = now.Add(anim.FrameInterval)
			clock.Tick(now)
			arranged := widget.ArrangeCount(card)
			frame()
			if n := widget.ArrangeCount(card) - arranged; n > widgets {
				t.Errorf("%s, frame %d: %d arranges of %d widgets", sw.page, frames, n, widgets)
			}
			shown, laid := widget.ShownRect(card), card.Bounds()
			if shown != laid {
				t.Fatalf("%s, frame %d: the card shows at %v, laid out at %v", sw.page, frames, shown, laid)
			}
			area := render.Rect{X: 2, Y: 2, W: surf.w - 4, H: surf.h - 4}
			if want := anchorIn(area, widget.Size{W: laid.W, H: laid.H}, GravityBottom, PopoverCentered); laid != want {
				t.Fatalf("%s, frame %d: the card lies at %v in a %v surface, want %v", sw.page, frames, laid, area, want)
			}
		}
		if len(surf.resizes) > sw.resizes || len(surf.resizes) == 0 {
			t.Errorf("to %s the surface resized %d times in %d frames: %v, want at most %d", sw.page, len(surf.resizes), frames, surf.resizes, sw.resizes)
		}
		if got := [2]int{surf.w, surf.h}; got != sw.rest {
			t.Errorf("to %s the surface rests at %v, want the content's %v", sw.page, got, sw.rest)
		}
		if painter.streamed < frames/2 || painter.streaming {
			t.Errorf("to %s the painter heard of a streaming size on %d of %d frames, streaming %v at rest; want it through the transition, and not at rest", sw.page, painter.streamed, frames, painter.streaming)
		}
		painter.streamed = 0
	}
}

func TestAnchorInPlacesContentWhereItsOwnSizeWould(t *testing.T) {
	area := render.Rect{X: 2, Y: 2, W: 100, H: 60}
	size := widget.Size{W: 40, H: 20}
	for _, c := range []struct {
		side  Gravity
		align PopoverAlign
		want  render.Rect
	}{
		{GravityBottom, PopoverCentered, render.Rect{X: 32, Y: 2, W: 40, H: 20}},
		{GravityBottom, PopoverStart, render.Rect{X: 2, Y: 2, W: 40, H: 20}},
		{GravityBottom, PopoverEnd, render.Rect{X: 62, Y: 2, W: 40, H: 20}},
		{GravityTop, PopoverCentered, render.Rect{X: 32, Y: 42, W: 40, H: 20}},
		{GravityRight, PopoverCentered, render.Rect{X: 2, Y: 22, W: 40, H: 20}},
		{GravityLeft, PopoverEnd, render.Rect{X: 62, Y: 42, W: 40, H: 20}},
	} {
		if got := anchorIn(area, size, c.side, c.align); got != c.want {
			t.Errorf("side %d align %d: %v, want %v", c.side, c.align, got, c.want)
		}
	}
	if got := anchorIn(area, widget.Size{W: 100, H: 60}, GravityTop, PopoverEnd); got != area {
		t.Errorf("content filling the surface lies at %v, want %v", got, area)
	}
}
