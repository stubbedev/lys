package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/internal/inspect"
	"github.com/stubbedev/lys/ui/internal/repaint"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// inspector is the running inspector of an application: a view of every
// window and popover, each drawn on a plane above its surface, and a
// panel of text on another above each window. Planes are surfaces of
// their own, so the surfaces under inspection lay out, damage and draw
// what they would without it.
type inspector struct {
	open func(parent *wl.Surface) (inspectPlane, error)
	// wake has the loop make another pass at once.
	wake     func()
	surfaces []*inspectedSurface
	picking  bool
	// at is the surface a pick points into.
	at *inspectedSurface
}

// inspectable is a surface the inspector can follow.
type inspectable interface {
	HostSurface() *wl.Surface
	// inspectName names the surface in the panel.
	inspectName() string
	inspectExtent() surfaceExtent
	inspectRouter() *widget.Router
	// inspectRoots are the application's trees on the surface, without the
	// plumbing they hang in.
	inspectRoots() []widget.Widget
	// inspectShown reports whether the surface has shown a frame.
	inspectShown() bool
	// watch has o hear the surface's passes, nil no one.
	watch(o repaint.Observer)
	// oweState has the surface commit its state, which is what places the
	// planes above it, without drawing a frame.
	oweState()
}

// surfaceExtent is a surface's size in logical pixels and its scale.
type surfaceExtent struct {
	size    widget.Size
	frac120 uint32
}

type inspectedSurface struct {
	on   inspectable
	view *inspect.View
	// over is the plane the view is drawn on.
	over planeSlot
	// board is the window's text, nil on a popover: window's shows it.
	board  *inspectBoard
	window *inspectedSurface
}

// inspectBoard is the panel above a window and the view that reported to
// it last, the window's own or that of a popover over it.
type inspectBoard struct {
	panel  *inspect.Panel
	slot   planeSlot
	latest *inspect.View
}

// planeSlot is a plane, where it was last placed, and whether it has yet
// to show what it should.
type planeSlot struct {
	plane inspectPlane
	at    render.Rect
	owed  bool
}

// show draws on the plane of s at r, having the surface under it commit
// where the plane stands when that moved.
func (i *inspector) show(s *planeSlot, on inspectable, r render.Rect, frac120 uint32, paint func(cv *render.Canvas)) error {
	placed := s.at
	s.at = r
	drawn, err := s.plane.draw(r, frac120, paint)
	if err != nil {
		return err
	}
	if placed.Empty() || placed.X != r.X || placed.Y != r.Y {
		on.oweState()
		i.wake()
	}
	s.owed = !drawn
	return nil
}

// follow makes on, the surfaces there are, a window before the popovers
// over it, the ones inspected: views begin for the new and end for those
// that went.
func (i *inspector) follow(on []inspectable) error {
	i.surfaces = slices.DeleteFunc(i.surfaces, func(s *inspectedSurface) bool {
		if slices.Contains(on, s.on) {
			return false
		}
		i.drop(s)
		return true
	})
	for _, o := range on {
		if i.of(o) != nil {
			continue
		}
		if err := i.add(o); err != nil {
			return fmt.Errorf("app: inspect the %s: %w", o.inspectName(), err)
		}
	}
	return nil
}

func (i *inspector) of(o inspectable) *inspectedSurface {
	for _, s := range i.surfaces {
		if s.on == o {
			return s
		}
	}
	return nil
}

func (i *inspector) add(o inspectable) error {
	s := &inspectedSurface{on: o}
	plane, err := i.open(o.HostSurface())
	if err != nil {
		return err
	}
	s.over = planeSlot{plane: plane, owed: true}
	s.view = inspect.NewView(o.inspectName(), o.inspectRouter(), o.inspectRoots, func() { i.changed(s) })
	if op, ok := o.(*openPopover); ok {
		s.window = i.windowUnder(op)
	} else {
		if plane, err = i.open(o.HostSurface()); err != nil {
			s.over.plane.close()
			s.view.End()
			return err
		}
		s.board = &inspectBoard{panel: inspect.NewPanel(), slot: planeSlot{plane: plane, owed: true}, latest: s.view}
		s.window = s
	}
	if o.inspectShown() {
		s.view.Begin()
	}
	o.watch(s)
	i.surfaces = append(i.surfaces, s)
	return nil
}

// windowUnder is the window op opened over; nil when it is not one of the
// application's.
func (i *inspector) windowUnder(op *openPopover) *inspectedSurface {
	for _, s := range i.surfaces {
		if w, ok := s.on.(*hostWindow); ok && w.hosts(op.host) {
			return s
		}
	}
	return nil
}

func (i *inspector) drop(s *inspectedSurface) {
	s.on.watch(nil)
	s.view.End()
	s.over.plane.close()
	if s.board != nil {
		s.board.slot.plane.close()
	}
	if i.at == s {
		i.at = nil
	}
	if w := s.window; w != nil && w != s {
		w.board.slot.owed = true
		if w.board.latest == s.view {
			w.board.latest = w.view
		}
	}
}

func (i *inspector) close() {
	for _, s := range i.surfaces {
		i.drop(s)
	}
	i.surfaces = nil
}

// Painting implements repaint.Observer.
func (s *inspectedSurface) Painting() { s.view.Painting() }

// Passed implements repaint.Observer: a pass with something to tell is
// what the window's panel tells of.
func (s *inspectedSurface) Passed(p repaint.Pass) {
	if s.view.Pass(p) && s.window != nil {
		s.window.board.latest = s.view
	}
}

// changed owes the redraw of what s shows, on its own plane and in its
// window's panel.
func (i *inspector) changed(s *inspectedSurface) {
	s.over.owed = true
	if s.window != nil {
		s.window.board.slot.owed = true
	}
}

// draw shows what changed, as far as the compositor has taken what was
// drawn before.
func (i *inspector) draw() error {
	for _, s := range i.surfaces {
		ext := s.on.inspectExtent()
		if ext.size.W <= 0 || ext.size.H <= 0 {
			continue
		}
		if s.over.owed {
			if err := i.show(&s.over, s.on, render.Rect{W: ext.size.W, H: ext.size.H}, ext.frac120, s.view.Paint); err != nil {
				return err
			}
		}
		if s.board != nil && s.board.slot.owed {
			if err := i.drawBoard(s, ext); err != nil {
				return err
			}
		}
	}
	return nil
}

func (i *inspector) drawBoard(s *inspectedSurface, ext surfaceExtent) error {
	room, inside := inspect.Room(ext.size)
	b := s.board
	size := b.panel.Show(i.rows(s, inspect.Columns(room)), room)
	at := inspect.Place(ext.size, size, inside, panelSide(s.on), i.avoided(s))
	return i.show(&b.slot, s.on, at, ext.frac120, b.panel.Paint)
}

// rows is what the panel of s says: how to pick while a pick is armed,
// the frame reported last, and the selection.
func (i *inspector) rows(s *inspectedSurface, columns int) []inspect.Row {
	var rows []inspect.Row
	if i.picking {
		rows = inspect.PickHint()
	}
	rows = append(rows, s.board.latest.FrameRows(columns)...)
	if sel := i.selected(); sel != nil && sel.window == s {
		rows = append(rows, sel.view.SelectionRows(columns)...)
	}
	return rows
}

// avoided is what the panel of s keeps clear of: the widgets a pick is
// over or selected, and the popovers.
func (i *inspector) avoided(s *inspectedSurface) []render.Rect {
	var rects []render.Rect
	for _, o := range i.surfaces {
		if o == s {
			rects = append(rects, o.view.Marked()...)
			continue
		}
		if op, ok := o.on.(*openPopover); ok && o.window == s && op.placed {
			size := o.on.inspectExtent().size
			rects = append(rects, render.Rect{X: op.origin.X, Y: op.origin.Y, W: size.W, H: size.H})
		}
	}
	return rects
}

// selected is the surface that holds the selected widget, nil without
// one.
func (i *inspector) selected() *inspectedSurface {
	for _, s := range i.surfaces {
		if s.view.Selected() != nil {
			return s
		}
	}
	return nil
}

// selectionText is all there is to tell of the selected widget, "" without
// one.
func (i *inspector) selectionText() string {
	s := i.selected()
	if s == nil {
		return ""
	}
	var b strings.Builder
	for _, row := range s.view.SelectionRows(dumpColumns) {
		b.WriteString(row.Text + "\n")
	}
	return b.String()
}

// point moves the pick to p of s, nil for nowhere.
func (i *inspector) point(s *inspectedSurface, p widget.Point) {
	i.into(s)
	if s != nil {
		s.view.PointAt(p)
	}
}

// into makes s the surface the pick points into.
func (i *inspector) into(s *inspectedSurface) {
	if i.at != nil && i.at != s {
		i.at.view.PointAway()
	}
	i.at = s
}

// choose selects what the pick points at, in place of what was selected.
func (i *inspector) choose() {
	if i.at == nil || !i.at.view.Select() {
		return
	}
	for _, s := range i.surfaces {
		if s != i.at {
			s.view.Deselect()
		}
	}
}

// pickSteps are the keys that walk the tree while a pick is armed.
var pickSteps = map[widget.KeyAction]inspect.Step{
	widget.KeyUp: inspect.StepParent, widget.KeyDown: inspect.StepChild,
	widget.KeyLeft: inspect.StepPrevious, widget.KeyRight: inspect.StepNext,
}

// pickKey takes a key press while a pick is armed; from is the surface
// the keyboard is on. It reports whether the key ends the pick.
func (i *inspector) pickKey(sym xkb.Keysym, from *inspectedSurface) (ends bool) {
	act, ok := widget.KeyActionForSym(sym)
	if ok && act == widget.KeyDismiss {
		return true
	}
	if i.at == nil {
		i.into(from)
	}
	step, walks := pickSteps[act]
	switch {
	case i.at == nil:
	case sym == xkb.KeyTab:
		next := (slices.Index(i.surfaces, i.at) + 1) % len(i.surfaces)
		i.into(i.surfaces[next])
		i.at.view.Walk(inspect.StepParent)
	case !ok:
	case act == widget.KeyEnter:
		i.choose()
	case walks:
		i.at.view.Walk(step)
	}
	return false
}

// arm begins a pick, or ends it.
func (i *inspector) arm(on bool) {
	i.picking = on
	if !on {
		i.into(nil)
	}
	for _, s := range i.surfaces {
		if s.board != nil {
			s.board.slot.owed = true
		}
	}
}

// pickInput receives, while a pick is armed, the input of the surface it
// stands for, on is nil for one that is not inspected.
type pickInput struct {
	i  *inspector
	on *inspectedSurface
}

func (p pickInput) to(x, y float64) { p.i.point(p.on, widget.Point{X: int(x), Y: int(y)}) }

func (p pickInput) HandlePointerEnter(x, y float64)  { p.to(x, y) }
func (p pickInput) HandlePointerMotion(x, y float64) { p.to(x, y) }
func (p pickInput) HandlePointerLeave()              { p.i.point(nil, widget.Point{}) }

func (p pickInput) HandlePointerButton(button, state, _ uint32, _ time.Duration) {
	if button == evdev.BTNLeft && state == 1 {
		p.i.choose()
	}
}

func (pickInput) HandlePointerAxis(float64, float64) {}

func (p pickInput) HandleTouchDown(d wlsession.TouchDown) {
	p.to(d.X, d.Y)
	p.i.choose()
}

func (p pickInput) HandleTouchMotion(int32, float64, float64) {}
func (p pickInput) HandleTouchUp(int32, time.Duration)        {}
func (p pickInput) HandleTouchCancel()                        {}

func (p pickInput) HandleTabletFrame(t wlsession.TabletSample) {
	if t.ProximityOut {
		p.HandlePointerLeave()
		return
	}
	p.to(t.X, t.Y)
	if t.Down {
		p.i.choose()
	}
}

// setPicking arms the pick or ends it. While it is armed the inspector
// holds the pointer of every surface: the widgets keep the state they are
// in, menus stay open, and nothing is hovered, pressed or focused by it.
func (a *Application) setPicking(on bool) {
	i := a.inspector
	if i == nil || i.picking == on {
		return
	}
	if on {
		if a.followSurfaces(); a.inspector != i {
			return
		}
	}
	i.arm(on)
	var err error
	if on {
		err = a.sess.GrabInput(xcursor.ShapeCrosshair, func(surf *wl.Surface) wlsession.SurfacePointerHandler {
			for _, s := range i.surfaces {
				if s.on.HostSurface() == surf {
					return pickInput{i, s}
				}
			}
			return pickInput{i, nil}
		})
	} else {
		err = a.sess.ReleaseInput()
	}
	if err != nil {
		logutil.L().Error("app: the inspector's pick", "err", err)
	}
}

// inspectables are the surfaces there are to inspect.
func (a *Application) inspectables() []inspectable {
	var on []inspectable
	for _, w := range a.windows {
		on = append(on, w)
	}
	for _, op := range a.openPopovers {
		if !op.released {
			on = append(on, op)
		}
	}
	return on
}

// followSurfaces has the inspector, if it is on, take in the surfaces
// that opened and closed since the last pass, before they draw.
func (a *Application) followSurfaces() {
	if a.inspector != nil {
		a.inspectOr(a.inspector.follow(a.inspectables()))
	}
}

// leaveInspected has the inspector, if it is on, let go of every surface,
// a pick with them, as the session they are on goes; it takes in those of
// the next.
func (a *Application) leaveInspected() {
	if a.inspector != nil {
		a.inspector.arm(false)
		a.inspector.close()
	}
}

// drawInspector shows what the passes changed of what the inspector, if
// it is on, has to say.
func (a *Application) drawInspector() {
	if a.inspector != nil && !a.stalled {
		a.inspectOr(a.inspector.draw())
	}
}

// inspectOr turns the inspector off when err keeps it from showing.
func (a *Application) inspectOr(err error) {
	if err == nil {
		return
	}
	logutil.L().Error("app: the inspector cannot draw and is off", "err", err)
	a.setInspect(false)
}

func (w *hostWindow) HostSurface() *wl.Surface { return w.host.HostSurface() }

func (w *hostWindow) inspectName() string { return "window" }

func (w *hostWindow) inspectExtent() surfaceExtent {
	return surfaceExtent{size: widget.Size{W: w.lastW, H: w.lastH}, frac120: w.frac120}
}

func (w *hostWindow) inspectRouter() *widget.Router { return w.router }

func (w *hostWindow) inspectRoots() []widget.Widget {
	roots := []widget.Widget{w.styleRoot}
	if l, ok := w.router.Root.(*toastLayer); ok {
		for _, t := range l.slots {
			roots = append(roots, t)
		}
	}
	return roots
}

func (w *hostWindow) inspectShown() bool { return w.shown }

func (w *hostWindow) watch(o repaint.Observer) { w.watcher = o }

func (w *hostWindow) oweState() { w.stateOwed, w.dirty = true, true }

// HostSurface is the popover's own surface.
func (op *openPopover) HostSurface() *wl.Surface { return op.pop.HostSurface() }

func (op *openPopover) inspectName() string { return "popover" }

func (op *openPopover) inspectExtent() surfaceExtent {
	w, h := op.pop.Size()
	return surfaceExtent{size: widget.Size{W: w, H: h}, frac120: op.frac}
}

func (op *openPopover) inspectRouter() *widget.Router { return op.router }

func (op *openPopover) inspectRoots() []widget.Widget { return []widget.Widget{op.keyRoot.content} }

func (op *openPopover) inspectShown() bool { return op.painter.Shown() }

func (op *openPopover) watch(o repaint.Observer) { op.painter.Watch(o) }

func (op *openPopover) oweState() { op.painter.OweState() }

// panelSide is the side of a surface its panel stands on when the surface
// is too small to hold it: away from the edge a layer surface is anchored
// to.
func panelSide(on inspectable) inspect.Side {
	w, ok := on.(*hostWindow)
	if !ok || w.layer == nil {
		return inspect.SideBelow
	}
	anchor := w.layer.cfg.Anchor
	alone := func(edge, opposite Anchor) bool { return anchor&edge != 0 && anchor&opposite == 0 }
	switch {
	case alone(AnchorTop, AnchorBottom):
		return inspect.SideBelow
	case alone(AnchorBottom, AnchorTop):
		return inspect.SideAbove
	case alone(AnchorLeft, AnchorRight):
		return inspect.SideRight
	case alone(AnchorRight, AnchorLeft):
		return inspect.SideLeft
	}
	return inspect.SideBelow
}
