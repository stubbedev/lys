package app

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/internal/inspect"
	"github.com/stubbedev/lys/ui/internal/repaint"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

const chordMods = wlsession.ModCtrl | wlsession.ModShift

// fakeInspectPlane records what an inspector draws over parent.
type fakeInspectPlane struct {
	parent *wl.Surface
	at     []render.Rect
	busy   bool
	closed bool
	err    error
}

func (p *fakeInspectPlane) draw(r render.Rect, frac120 uint32, paint func(cv *render.Canvas)) (bool, error) {
	if p.err != nil {
		return false, p.err
	}
	if p.busy {
		return false, nil
	}
	paint(render.NewScaled(make([]byte, render.Stride(r.W)*r.H), render.Stride(r.W), r.W, r.H, render.FractionalScale(render.FractionalDenom)))
	p.at = append(p.at, r)
	return true, nil
}

func (p *fakeInspectPlane) close() { p.closed = true }

// inspectRig is an application with one window, its inspector drawing on
// planes the rig records.
type inspectRig struct {
	app    *Application
	win    *paintHarness
	tr     *fakeTranslator
	planes []*fakeInspectPlane
	// wakes counts the passes the inspector asked the loop for.
	wakes int
	out   strings.Builder
}

func newInspectRig(t *testing.T, root widget.Widget, w, h int) *inspectRig {
	t.Helper()
	r := &inspectRig{win: newPaintHarness(root, w, h), tr: &fakeTranslator{syms: map[uint32]xkb.Keysym{
		evdev.KeyC: 'c', evdev.KeyD: 'd', evdev.KeyEsc: xkb.KeyEscape, evdev.KeyEnter: xkb.KeyReturn,
		evdev.KeyUp: xkb.KeyUp, evdev.KeyDown: xkb.KeyDown, evdev.KeyLeft: xkb.KeyLeft, evdev.KeyTab: xkb.KeyTab,
	}}}
	r.app = NewTestApplication(t, wlsession.Unconnected(), withStdout(&r.out))
	r.app.windows = []*hostWindow{r.win.wnd}
	r.win.wnd.frac120 = render.FractionalDenom
	in := r.win.wnd.input
	in.sess, in.tip = r.app.sess, r.win.wnd.tip
	in.request, in.blocked = func() {}, func() bool { return false }
	r.app.sess.SetSurfaceInput(r.surface(), in)
	return r
}

func (r *inspectRig) surface() *wl.Surface { return r.win.wnd.host.HostSurface() }

// inspect turns the inspector on, onto recorded planes.
func (r *inspectRig) inspect() {
	r.app.SetInspect(true)
	r.app.inspector.wake = func() { r.wakes++ }
	r.app.inspector.open = func(parent *wl.Surface) (inspectPlane, error) {
		p := &fakeInspectPlane{parent: parent}
		r.planes = append(r.planes, p)
		return p, nil
	}
}

// frame is a loop pass with the window's frame in it.
func (r *inspectRig) frame() (int, []render.Rect) {
	r.app.followSurfaces()
	painted, damage := r.win.frame()
	r.win.wnd.shown = true
	r.win.wnd.takeFrame()
	r.app.drawInspector()
	return painted, damage
}

func (r *inspectRig) press(code uint32, mods wlsession.Mods) { r.app.deliverKey(r.tr, code, mods) }

func (r *inspectRig) moveTo(p widget.Point) {
	r.app.sess.HandlePointerMotion(wl.PointerMotionEvent{SurfaceX: float32(p.X), SurfaceY: float32(p.Y)})
}

func (r *inspectRig) click() {
	for _, state := range []uint32{1, 0} {
		r.app.sess.HandlePointerButton(wl.PointerButtonEvent{Button: evdev.BTNLeft, State: state})
	}
}

func (r *inspectRig) shown() int {
	n := 0
	for _, p := range r.planes {
		n += len(p.at)
	}
	return n
}

// selected is the selected widget, nil without one.
func (r *inspectRig) selected() widget.Widget {
	if s := r.app.inspector.selected(); s != nil {
		return s.view.Selected()
	}
	return nil
}

func (r *inspectRig) panel(t *testing.T) string {
	t.Helper()
	for _, s := range r.app.inspector.surfaces {
		if s.board != nil {
			var text []string
			for _, row := range r.app.inspector.rows(s, 40) {
				text = append(text, row.Text)
			}
			return strings.Join(text, "\n")
		}
	}
	t.Fatal("no window has a panel")
	return ""
}

func centerOf(w widget.Boundser) widget.Point {
	b := w.Bounds()
	return widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
}

func mustFont(t *testing.T) *render.Typeface {
	t.Helper()
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return face
}

// clickForm is a button that counts its clicks above an entry.
type clickForm struct {
	root    *widget.Box
	button  *widget.Button
	label   *widget.Label
	entry   *widget.Entry
	clicked int
}

func newClickForm(t *testing.T) *clickForm {
	t.Helper()
	root, entry := chordTree(t)
	f := &clickForm{root: root.(*widget.Box), entry: entry}
	f.label = widget.NewLabel(widget.TextFace{Font: mustFont(t), Px: 14}, "Save the file", render.RGB(255, 255, 255))
	f.button = widget.NewButton(f.label, 10, 4)
	f.button.OnClick = func() { f.clicked++ }
	f.root.Append(f.button, false)
	return f
}

type frameCost struct {
	painted                      int
	damage                       []render.Rect
	measures, arranges, restyles int
}

// The frames of a window cost the same with the inspector on as off: a
// change, a scroll step, whose pixels move, and a frame after no change.
func TestTheInspectorChangesNoFrameItReports(t *testing.T) {
	run := func(on bool) (costs []frameCost) {
		h, sc, labels := scrollWindow(t)
		r := newInspectRig(t, h.content, 400, 300)
		r.frame()
		if on {
			r.inspect()
		}
		y := 0
		for range 4 {
			y += 10
			sc.SetOffset(0, y)
			r.frame()
		}
		for _, change := range []func(){
			func() { labels[3].SetText("changed") },
			func() { sc.SetOffset(0, y+10) },
			func() {},
		} {
			was := [3]int{widget.MeasureCount(h.content), widget.ArrangeCount(h.content), widget.RestyleCount(h.content)}
			change()
			painted, damage := r.frame()
			costs = append(costs, frameCost{
				painted: painted, damage: slices.Clone(damage),
				measures: widget.MeasureCount(h.content) - was[0],
				arranges: widget.ArrangeCount(h.content) - was[1],
				restyles: widget.RestyleCount(h.content) - was[2],
			})
		}
		if on && r.shown() == 0 {
			t.Error("the inspector drew nothing")
		}
		return costs
	}
	off, on := run(false), run(true)
	for i := range off {
		if !slices.Equal(off[i].damage, on[i].damage) || off[i].painted != on[i].painted ||
			off[i].measures != on[i].measures || off[i].arranges != on[i].arranges || off[i].restyles != on[i].restyles {
			t.Errorf("frame %d costs %+v with the inspector off, %+v with it on", i, off[i], on[i])
		}
	}
}

// Turning the inspector on commits the window's state to place its
// planes, and from there a still window commits and the planes draw
// nothing more; a change draws the overlay and the panel once.
func TestAStillWindowUnderTheInspectorStaysStill(t *testing.T) {
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	r.frame()
	r.inspect()
	r.frame()
	r.frame()
	commits, shown, wakes := r.win.surf.commits, r.shown(), r.wakes
	if wakes == 0 {
		t.Error("nothing wakes the loop to commit where the planes stand")
	}
	if shown != 2 {
		t.Fatalf("turning the inspector on drew %d planes, want the overlay and the panel", shown)
	}
	for range 5 {
		r.win.wnd.dirty = false
		r.app.followSurfaces()
		r.app.drawInspector()
		if r.win.wnd.dirty {
			t.Fatal("the inspector keeps a still window dirty")
		}
		r.frame()
	}
	if r.win.surf.commits != commits || r.shown() != shown || r.wakes != wakes {
		t.Errorf("a still window committed %d times, the planes drew %d and the loop was woken %d", r.win.surf.commits-commits, r.shown()-shown, r.wakes-wakes)
	}
	f.label.SetText("Save")
	r.frame()
	if got := r.shown() - shown; got != 2 {
		t.Errorf("a change drew %d planes, want the overlay and the panel once each", got)
	}
}

// A plane the compositor has not taken yet draws when it has.
func TestABusyPlaneDrawsLater(t *testing.T) {
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	r.inspect()
	r.frame()
	shown := r.shown()
	for _, p := range r.planes {
		p.busy = true
	}
	f.label.SetText("Save")
	r.frame()
	if r.shown() != shown {
		t.Fatal("a busy plane drew")
	}
	for _, p := range r.planes {
		p.busy = false
	}
	r.app.drawInspector()
	if r.shown() != shown+2 {
		t.Errorf("%d planes drew once they could, want both", r.shown()-shown)
	}
}

// Off, the inspector costs a pass nothing, whether it never was on or is
// no more.
func TestTheInspectorOffCostsNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	r.frame()
	idle := func() float64 {
		return testbuild.AllocsPerRun(50, func() { r.app.followSurfaces(); r.app.drawInspector() })
	}
	if got := idle(); got != 0 {
		t.Errorf("a pass allocates %v times for an inspector never on", got)
	}
	r.inspect()
	r.frame()
	r.app.SetInspect(false)
	if r.app.Inspect() || r.win.wnd.watcher != nil {
		t.Error("the window is still watched")
	}
	for _, p := range r.planes {
		if !p.closed {
			t.Error("a plane stays open")
		}
	}
	shown := r.shown()
	f.label.SetText("Save")
	r.frame()
	if got := idle(); got != 0 || r.shown() != shown {
		t.Errorf("off again a pass allocates %v times and drew %d planes", got, r.shown()-shown)
	}
}

// Picking by pointer: the chord arms it, the pointer and its click reach
// no widget, Escape ends it, and the widgets have their input again.
func TestAClickPicksAWidgetThatDoesNotSeeIt(t *testing.T) {
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	r.frame()
	r.inspect()
	r.frame()
	router := r.win.wnd.router
	if err := router.SetFocus(f.entry); err != nil {
		t.Fatal(err)
	}
	r.app.sess.HandlePointerEnter(wl.PointerEnterEvent{Surface: r.surface(), SurfaceX: 390, SurfaceY: 290})
	r.press(evdev.KeyC, chordMods)
	r.moveTo(centerOf(f.label))
	r.click()
	r.frame()
	if got := r.selected(); got != widget.Widget(f.label) {
		t.Fatalf("the click selected %T, want the button's label", got)
	}
	if f.clicked != 0 || router.Focused() != widget.Widget(f.entry) || router.Pressed() != nil || router.Hovered() == widget.Widget(f.button) {
		t.Errorf("the pick reached the widgets: %d clicks, focus %T, press %T, hover %T",
			f.clicked, router.Focused(), router.Pressed(), router.Hovered())
	}
	if text := r.panel(t); !strings.Contains(text, "selected Label") || !strings.Contains(text, "picking") {
		t.Errorf("the panel does not show the selection and the pick:\n%s", text)
	}

	r.press(evdev.KeyEsc, 0)
	r.frame()
	if r.app.inspector.picking || strings.Contains(r.panel(t), "picking") {
		t.Error("Escape did not end the pick")
	}
	if r.selected() == nil {
		t.Error("ending the pick dropped the selection")
	}
	if router.Hovered() != widget.Widget(f.button) {
		t.Errorf("after the pick %T is hovered, want the button the pointer is on", router.Hovered())
	}
	r.click()
	if f.clicked != 1 {
		t.Errorf("a click after the pick activated the button %d times, want once", f.clicked)
	}
}

// Picking by keyboard: the arrows walk from the focused widget, Enter
// selects, the chord ends it, and no key reaches the application until
// then.
func TestTheKeyboardPicksWithoutTheWidgetsSeeingAKey(t *testing.T) {
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	var heard []uint32
	r.win.wnd.cfg.onKey = func(_ *widget.Router, code uint32, _ wlsession.Mods) { heard = append(heard, code) }
	r.frame()
	r.inspect()
	r.frame()
	if err := r.win.wnd.router.SetFocus(f.button); err != nil {
		t.Fatal(err)
	}
	r.press(evdev.KeyC, chordMods)
	for _, code := range []uint32{evdev.KeyDown, evdev.KeyDown, evdev.KeyEnter} {
		r.press(code, 0)
	}
	if got := r.selected(); got != widget.Widget(f.label) {
		t.Errorf("focus, inside, Enter selected %T, want the button's label", got)
	}
	r.press(evdev.KeyUp, 0)
	r.press(evdev.KeyLeft, 0)
	r.press(evdev.KeyEnter, 0)
	if got := r.selected(); got != widget.Widget(f.entry) {
		t.Errorf("out, before, Enter selected %T, want the entry", got)
	}
	if len(heard) != 0 || f.clicked != 0 || r.win.wnd.router.Focused() != widget.Widget(f.button) {
		t.Errorf("the application heard keys %v, %d clicks, focus on %T", heard, f.clicked, r.win.wnd.router.Focused())
	}
	r.press(evdev.KeyC, chordMods)
	r.press(evdev.KeyEnter, 0)
	if f.clicked != 1 {
		t.Errorf("Enter after the pick activated the button %d times, want once", f.clicked)
	}
}

// A menu open when the pick begins stays open, is picked in like the
// window under it, by pointer and by Tab, and is told of in the window's
// panel; once it closes the window's own frame shows again.
func TestAPickReachesAnOpenPopover(t *testing.T) {
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	item := widget.NewLabel(widget.TextFace{Font: mustFont(t), Px: 14}, "Copy", 0)
	op, surf, painter, _ := newLoopPopover(item)
	op.host, op.popover.autohide = r.win.wnd.host, true
	surf.w, surf.h = 100, 40
	op.keyRoot.Arrange(render.Rect{W: 100, H: 40})
	r.app.openPopovers = []*openPopover{op}
	dismissed := 0
	op.keyRoot.onDismiss = func() { dismissed++ }
	r.frame()
	r.inspect()
	r.frame()
	painter.watcher.Painting()
	item.SetText("Copy it")
	op.keyRoot.Arrange(render.Rect{W: 100, H: 40})
	painter.watcher.Passed(repaint.Pass{Drawn: true})
	if text := r.panel(t); !strings.Contains(text, "popover: frame 1") {
		t.Errorf("the window's panel does not tell of the popover's frame:\n%s", text)
	}
	if painter.states == 0 {
		t.Error("the popover was not told to place the plane above it")
	}

	r.app.sess.HandlePointerEnter(wl.PointerEnterEvent{Surface: r.surface(), SurfaceX: 5, SurfaceY: 5})
	r.press(evdev.KeyC, chordMods)
	r.app.sess.HandlePointerLeave(wl.PointerLeaveEvent{Surface: r.surface()})
	at := centerOf(item)
	r.app.sess.HandlePointerEnter(wl.PointerEnterEvent{Surface: op.HostSurface(), SurfaceX: float32(at.X), SurfaceY: float32(at.Y)})
	r.click()
	if got := r.selected(); got != widget.Widget(item) {
		t.Errorf("%T selected in the popover, want its label", got)
	}
	if text := r.panel(t); !strings.Contains(text, "selected Label") {
		t.Errorf("the window's panel does not show the popover's selection:\n%s", text)
	}
	r.press(evdev.KeyTab, 0)
	r.press(evdev.KeyEnter, 0)
	if s := r.app.inspector.selected(); s == nil || s.on != inspectable(r.win.wnd) {
		t.Error("Tab did not take the pick to the window")
	}
	r.press(evdev.KeyEsc, 0)
	if dismissed != 0 || surf.dismissed {
		t.Error("the pick closed the popover")
	}
	op.released = true
	r.app.openPopovers = nil
	r.frame()
	if text := r.panel(t); !strings.Contains(text, "window: frame") || len(r.app.inspector.surfaces) != 1 {
		t.Errorf("the closed popover is still told of:\n%s", text)
	}
}

// The toasts over a window are inspected with it, the layer that holds
// them is not.
func TestToastsAreInspectedWithTheirWindow(t *testing.T) {
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	toast := widget.NewToast(mustFont(t), "Saved", time.Second)
	layer := &toastLayer{hw: r.win.wnd, root: r.win.wnd.router.Root, slots: []*widget.Toast{toast}}
	r.win.wnd.router.Root = layer
	roots := r.win.wnd.inspectRoots()
	if len(roots) != 2 || roots[0] != widget.Widget(f.root) || roots[1] != widget.Widget(toast) {
		t.Errorf("the window's trees are %v, want its root and the toast", roots)
	}
}

// The dump holds the selection in full and charges the tree nothing.
func TestTheDumpTellsTheSelection(t *testing.T) {
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	r.frame()
	r.inspect()
	r.press(evdev.KeyD, chordMods)
	if strings.Contains(r.out.String(), "selected") {
		t.Error("a dump without a selection tells of one")
	}
	r.frame()
	r.press(evdev.KeyC, chordMods)
	r.press(evdev.KeyEnter, 0)
	r.press(evdev.KeyDown, 0)
	r.press(evdev.KeyEnter, 0)
	r.press(evdev.KeyD, chordMods)
	if out := r.out.String(); !strings.Contains(out, inspect.Dump(f.root, r.win.wnd.router)) || !strings.Contains(out, "selected ") {
		t.Errorf("the dump lacks the tree or the selection:\n%s", out)
	}
}

// Where the inspector cannot draw it goes off, a pick with it, and the
// application has its input back.
func TestAnInspectorThatCannotDrawGoesOff(t *testing.T) {
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	r.frame()
	r.app.SetInspect(true)
	r.frame()
	if r.app.Inspect() {
		t.Error("the inspector stays on without subsurfaces to draw on")
	}
	r.inspect()
	r.frame()
	r.app.sess.HandlePointerEnter(wl.PointerEnterEvent{Surface: r.surface(), SurfaceX: 390, SurfaceY: 290})
	r.press(evdev.KeyC, chordMods)
	r.planes[0].err = errors.New("no more planes")
	f.label.SetText("Save")
	r.frame()
	if r.app.Inspect() {
		t.Fatal("the inspector stays on though its plane failed")
	}
	r.moveTo(centerOf(f.button))
	r.click()
	if f.clicked != 1 {
		t.Errorf("a click activated the button %d times, want once", f.clicked)
	}
}

// A pick that begins or is under way where no plane opens ends with the
// inspector, and the input is the widgets' again.
func TestAPickEndsWithAnInspectorThatCannotFollow(t *testing.T) {
	for name, fails := range map[string]func(r *inspectRig){
		"as it begins": func(r *inspectRig) {
			r.app.inspectArmed = true
			r.press(evdev.KeyC, chordMods)
		},
		"over a new window": func(r *inspectRig) {
			r.inspect()
			r.press(evdev.KeyC, chordMods)
			r.app.inspector.open = func(*wl.Surface) (inspectPlane, error) { return nil, ErrNoSubsurfaces }
			r.app.windows = append(r.app.windows, newPaintHarness(widget.NewSpacer(10, 10), 10, 10).wnd)
			r.app.followSurfaces()
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newClickForm(t)
			r := newInspectRig(t, f.root, 400, 300)
			r.frame()
			r.app.sess.HandlePointerEnter(wl.PointerEnterEvent{Surface: r.surface(), SurfaceX: 390, SurfaceY: 290})
			fails(r)
			if r.app.Inspect() {
				t.Fatal("the inspector stays on")
			}
			r.moveTo(centerOf(f.button))
			r.click()
			if f.clicked != 1 {
				t.Errorf("a click activated the button %d times, want once", f.clicked)
			}
		})
	}
}

// A session that goes takes the planes and the pick with it; the
// inspector stays on and follows the windows of the next.
func TestTheInspectorLeavesALostSession(t *testing.T) {
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	r.frame()
	r.inspect()
	r.frame()
	r.press(evdev.KeyC, chordMods)
	r.app.planRebuild()
	if slices.ContainsFunc(r.planes, func(p *fakeInspectPlane) bool { return !p.closed }) || r.app.inspector.picking {
		t.Error("a plane or the pick outlives the session")
	}
	planes := len(r.planes)
	r.frame()
	if len(r.planes) != planes+2 {
		t.Errorf("%d planes opened after the session was lost, want two", len(r.planes)-planes)
	}
}

// Unarmed, the application keeps the chords.
func TestAnUnarmedInspectorTakesNoKey(t *testing.T) {
	f := newClickForm(t)
	r := newInspectRig(t, f.root, 400, 300)
	heard := 0
	r.win.wnd.cfg.onKey = func(*widget.Router, uint32, wlsession.Mods) { heard++ }
	r.frame()
	r.press(evdev.KeyC, chordMods)
	if heard != 1 || r.app.Inspect() {
		t.Errorf("the application heard %d presses of the chord, inspector on %v", heard, r.app.Inspect())
	}
}

// A window too small for the panel has it beside it, away from the edge a
// bar is anchored to.
func TestABarHasItsPanelBesideIt(t *testing.T) {
	for _, c := range []struct {
		anchor Anchor
		off    func(r render.Rect) bool
	}{
		{AnchorTop | AnchorLeft | AnchorRight, func(r render.Rect) bool { return r.Y >= 32 }},
		{AnchorBottom | AnchorLeft | AnchorRight, func(r render.Rect) bool { return r.Y+r.H <= 0 }},
	} {
		f := newClickForm(t)
		r := newInspectRig(t, f.root, 400, 32)
		r.win.wnd.layer = &LayerWindow{cfg: LayerConfig{Anchor: c.anchor}}
		r.inspect()
		r.app.followSurfaces()
		r.app.drawInspector()
		if at := r.planes[1].at; len(at) != 1 || !c.off(at[0]) {
			t.Errorf("anchored %v the panel is at %v", c.anchor, at)
		}
	}
}
