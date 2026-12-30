// Package app owns the shared event loop: buffer pooling, input routing
// into the widget tree, frame-callback pacing, and idle dispatch. A Host
// abstracts over layer surfaces and toplevel windows so either can carry
// a widget tree.
//
// Threading: all widget and callback work runs on the loop goroutine;
// other goroutines reach the loop only through Application.Invoke and
// Application.Every. The contract and the relm4 mapping are in
// docs/ui/threading.md.
package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/internal/clipboard"
	"github.com/stubbedev/lys/ui/internal/compose"
	"github.com/stubbedev/lys/ui/internal/dragdrop"
	"github.com/stubbedev/lys/ui/internal/touchinput"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// ErrClosed reports that the surface ended and the loop exited. Callers
// that treat a plain close as success can match it with errors.Is.
var ErrClosed = errors.New("app: surface closed")

// Ended is Run's outcome for an app process: nil when the application
// ended as it should (ErrClosed: the last window closed or Quit), else
// the error that stopped it.
func Ended(err error) error {
	if errors.Is(err, ErrClosed) {
		return nil
	}
	return err
}

// Host is the piece of the shell a widget tree is hosted on: a layer
// surface or a toplevel window. Both types implement it.
type Host interface {
	// EnsureUsable gates drawing until the first configure completed.
	EnsureUsable() error
	// Closed reports whether the compositor or user ended the surface.
	Closed() bool
	// Size returns the current size in surface (logical) pixels.
	Size() (int, int)
	// HostSurface returns the underlying wl_surface.
	HostSurface() *wl.Surface
}

// surfaceOwner is a Host whose surface the loop owns: Close is the raw
// wire teardown an exit lands into, and as the loop drops the window,
// DestroySurface takes what is left of the surface off the wire, its
// role and then the wl_surface, and HostSurface is nil afterwards.
type surfaceOwner interface {
	Host
	Close()
	DestroySurface()
}

// surfaceInput routes one host surface's pointer events into the
// widget tree: hover tracking, press/release with click detection,
// drags, scroll, cursor shapes, and tooltip state. It implements
// wlsession.SurfacePointerHandler, so events arrive only when the
// compositor's pointer focus (or an active grab) belongs to this
// surface. Pointer coordinates are logical pixels and route into the
// widget tree unchanged - the device scale lives entirely in the paint
// pipeline.
type surfaceInput struct {
	// Input routes touch and touchpad gestures (internal/touchinput);
	// the surface itself is its TouchPointer.
	touchinput.Input
	sess    *wlsession.Session
	surf    *wl.Surface
	router  *widget.Router
	tip     *tooltipCtl
	onPress func(button uint32, over widget.Widget)
	// dismissPopover closes the autohide popover open over this
	// surface's window and reports whether it did.
	dismissPopover func() bool
	onMove         func(x, y float64)
	// onRelative hears the pointer's relative motion (OnRelativeMotion).
	onRelative func(dx, dy, rawDX, rawDY float64)
	// dnd, when set, starts drags from press+motion gestures and
	// receives this surface's data-device events (dragdrop.Target).
	dnd dragController
	// transferError hears a failed primary paste or drop
	// (Application.OnTransferError).
	transferError func(error)
	// frac reports the host window's current 120-based device scale,
	// for one-shot surfaces created from this input (drag icons).
	frac func() uint32
	// resizeAt maps a pointer position to the xdg_toplevel.resize_edge
	// bits under it (0 when interior); set only for toplevel windows.
	resizeAt func(x, y float64) uint32
	// startResize engages the compositor's resize grab; while both are
	// set, an edge press belongs to the window frame, not the widgets.
	startResize func(edges uint32, serial uint32)
	// startMove engages the compositor's xdg_toplevel.move grab for a
	// press on a WindowMover widget (a CSD header bar); set only for
	// toplevel windows. lastPress* feeds the double-click detection
	// that rides the same grab.
	startMove              func(serial uint32)
	lastPressAt            widget.InputTime
	lastPressX, lastPressY float64
	// primary carries the primary-selection behavior (middle-click
	// paste, copy-on-select) shared by the application's windows.
	primary *primarySelection

	x, y float64
	// motion is a motion to x, y the tree has not seen: it routes once
	// a frame, and before any other pointer, touch or key event.
	motion     touchinput.Motion
	inside     bool
	entered    func()
	lastCursor string
	// cursorPin, when set, overrides the hover-derived shape for the
	// life of a gesture: edge resize and chrome drags pin a shape by
	// name ("resize_e", "grabbing") and clear the pin with "".
	cursorPin      string
	pressX, pressY float64
	pressSerial    uint32
	dragStarted    bool
	// request schedules a repaint; installed by Run once the redraw
	// channel exists.
	request func()
	// blocked suppresses all pointer input while a modal dialog is
	// open over this window.
	blocked func() bool
}

// dropInput reports whether a modal dialog over this window currently
// owns the pointer.
func (in *surfaceInput) dropInput() bool { return in.blocked != nil && in.blocked() }

// HandlePointerEnter implements wlsession.SurfacePointerHandler.
func (in *surfaceInput) HandlePointerEnter(x, y float64) {
	in.inside = true
	if in.entered != nil {
		in.entered()
	}
	if in.dropInput() {
		// The position still tracks while blocked: the block owns
		// routing, not bookkeeping, so a press that arrives after the
		// block lifts routes where the pointer actually is — never
		// where it sat when the block began.
		in.x, in.y = x, y
		return
	}
	in.move(x, y)
}

// HandlePointerMotion implements wlsession.SurfacePointerHandler: the
// position is kept and routed by flushMotion, so the motions a frame
// gathers cost one hit test, and widgets the pointer only crossed
// between two frames never turn hovered. A press on a drag source
// routes each motion until the drag starts: start_drag must reach the
// compositor while the press's grab lasts, not at a frame after the
// release.
func (in *surfaceInput) HandlePointerMotion(x, y float64) {
	in.x, in.y = x, y
	if in.dropInput() {
		return
	}
	in.motion.Note()
	if _, armed := in.dragSource(); armed {
		in.flushMotion()
		return
	}
	in.request()
}

// flushMotion routes the motion the tree has not seen yet, at the
// position the pointer reached. A modal dialog that opened since owns
// the pointer, and the motion goes nowhere.
func (in *surfaceInput) flushMotion() {
	if !in.motion.Take() || in.dropInput() {
		return
	}
	in.move(in.x, in.y)
}

// HandleRelativeMotion implements wlsession.SurfaceRelativeHandler.
func (in *surfaceInput) HandleRelativeMotion(dx, dy, rawDX, rawDY float64) {
	if in.dropInput() || in.onRelative == nil {
		return
	}
	in.onRelative(dx, dy, rawDX, rawDY)
	in.request()
}

// TouchMove implements widget.TouchPointer: an emulating contact
// moves the pointer through the same path as a real one.
func (in *surfaceInput) TouchMove(p widget.Point) {
	in.flushMotion()
	in.move(float64(p.X), float64(p.Y))
}

// TouchPress implements widget.TouchPointer: the contact's down is a
// left press - window-frame grabs and drag sources included - with the
// touch-down serial.
func (in *surfaceInput) TouchPress(p widget.Point, at widget.InputTime) {
	in.flushMotion()
	in.move(float64(p.X), float64(p.Y))
	in.HandlePointerButton(evdev.BTNLeft, 1, in.Serial, time.Duration(at))
}

// TouchRelease implements widget.TouchPointer: the lift releases, and
// the finger leaves - it does not hover.
func (in *surfaceInput) TouchRelease(_ widget.Point, at widget.InputTime) {
	in.flushMotion()
	in.HandlePointerButton(evdev.BTNLeft, 0, in.Serial, time.Duration(at))
	in.router.Leave()
	in.request()
}

// TouchCancel implements widget.TouchPointer: a gesture took the
// contact; the press ends without a click.
func (in *surfaceInput) TouchCancel() {
	in.flushMotion()
	in.router.CancelPress()
	in.router.Leave()
	in.request()
}

// shift moves the pointer's position on the surface by d on both axes,
// where the content moved within the surface as the surface moved the
// other way on screen (a layer's paint gutter): the pointer rests on the
// same point of the screen and of the content, and the rehover that
// follows finds there what it hovered, not what the move brought under
// its old surface position, until the compositor's next motion says
// where it is. The positions its presses started at move with it, so a
// drag or a double click measures from the same point of the content.
func (in *surfaceInput) shift(d int) {
	f := float64(d)
	in.x, in.y = in.x+f, in.y+f
	in.pressX, in.pressY = in.pressX+f, in.pressY+f
	in.lastPressX, in.lastPressY = in.lastPressX+f, in.lastPressY+f
	in.router.Shift(widget.Point{X: d, Y: d})
}

// rehover re-picks the hovered widget after a frame's layout moved
// the tree under a resting pointer, and the cursor shape with it.
func (in *surfaceInput) rehover() {
	if in.dropInput() || !in.router.Rehover() {
		return
	}
	debug.Log("input", "rehover (%.1f,%.1f) hit %T", in.x, in.y, in.router.Hovered())
	in.applyCursorShape()
}

// move feeds one pointer position to the router and updates the
// cursor shape, hover bookkeeping, and the drag gesture. The position
// is logical surface coordinates; the tree is laid out in the same
// space, so it routes 1:1 at every device scale.
func (in *surfaceInput) move(x, y float64) {
	in.x, in.y = x, y
	in.router.HoldMods(in.mods())
	in.router.Move(widget.Point{X: int(x), Y: int(y)})
	in.startDrag()
	debug.Log("input", "route move (%.1f,%.1f) hit %T", x, y, in.router.Hovered())
	if debug.Enabled {
		if bs, ok := in.router.Hovered().(widget.Boundser); ok {
			fb := bs.Bounds()
			debug.Log("input", "hit bounds (%d,%d)+%dx%d", fb.X, fb.Y, fb.W, fb.H)
		}
	}
	in.applyCursorShape()
	if in.onMove != nil {
		in.onMove(x, y)
	}
	in.request()
}

// cursorAt resolves the pointer shape at a position: a resize handle's
// resize_* shape wins over the hovered widget's own request - the frame
// owns the edges.
func (in *surfaceInput) cursorAt(x, y float64) string {
	if in.resizeAt != nil {
		if shape := resizeCursor(in.resizeAt(x, y)); shape != "" {
			return shape
		}
	}
	return widget.HoverCursor(in.router.Hovered())
}

// HandlePointerButton implements wlsession.SurfacePointerHandler.
func (in *surfaceInput) HandlePointerButton(button, state, serial uint32, t time.Duration) {
	in.flushMotion()
	if in.dropInput() {
		return
	}
	p := widget.Point{X: int(in.x), Y: int(in.y)}
	at := widget.InputTime(t)
	debug.Log("input", "route button %d %s at (%.1f,%.1f) over %T",
		button, buttonStateName(state), in.x, in.y, in.router.Hovered())
	if state == 1 {
		if in.tip != nil {
			in.tip.press(in.router.Hovered())
		}
		if in.dismissPopover != nil && in.dismissPopover() {
			debug.Log("input", "press dismissed the open popover")
			return
		}
		// A press on a resize handle belongs to the window frame: the
		// xdg_toplevel.resize grab replaces the widget press entirely.
		if in.startResize != nil && in.resizeAt != nil {
			if edges := in.resizeAt(in.x, in.y); edges != 0 {
				debug.Log("input", "edge %d grabbed for resize (serial %d)", edges, serial)
				in.startResize(edges, serial)
				in.request()
				return
			}
		}
		// A press on a CSD drag handle belongs to the window frame like
		// an edge press: the xdg_toplevel.move grab replaces the widget
		// press, and a double press maximizes - the GTK header contract.
		if in.startMove != nil && button == evdev.BTNLeft {
			if mover, ok := in.router.Hovered().(widget.WindowMover); ok && mover.WindowMoveGrab() {
				sameSpot := in.x-in.lastPressX < widget.DoubleClickSlop && in.lastPressX-in.x < widget.DoubleClickSlop &&
					in.y-in.lastPressY < widget.DoubleClickSlop && in.lastPressY-in.y < widget.DoubleClickSlop
				double := at.WithinDoubleClick(in.lastPressAt) && sameSpot
				in.lastPressAt, in.lastPressX, in.lastPressY = at, in.x, in.y
				if double {
					debug.Log("input", "header double press (serial %d)", serial)
					if clickable, ok := mover.(widget.WindowDoubleClickable); ok {
						clickable.WindowDoubleClick()
					}
				} else {
					debug.Log("input", "header grabbed for move (serial %d)", serial)
					in.startMove(serial)
				}
				in.request()
				return
			}
		}
		// Middle-click pastes the primary selection at the caret (X11
		// refugees): the router ignores non-left presses, so this is
		// the whole handling a middle press gets.
		if button == evdev.BTNMiddle {
			in.primary.pasteAt(in.router, in.reportTransfer)
		}
		if l, ok := in.router.Root.(*toastLayer); ok {
			l.pressed(p)
		}
		in.router.Press(button, p, in.mods(), at)
		// Remember the press for the drag gesture: the threshold is
		// measured from here and start_drag wants this serial.
		in.pressX, in.pressY = in.x, in.y
		in.pressSerial = serial
		in.dragStarted = false
		if in.onPress != nil {
			in.onPress(button, in.router.Hovered())
		}
	} else {
		in.router.Release(button, p, at)
		// A finished left-button selection is what copy-on-select
		// mirrors into the primary selection.
		if button == evdev.BTNLeft {
			in.primary.copyAfterRelease(in.router, serial)
		}
	}
	in.request()
}

// HandlePointerAxis implements wlsession.SurfacePointerHandler: dx
// from the horizontal axis, dy from the vertical, both positive
// downward/rightward.
func (in *surfaceInput) HandlePointerAxis(dx, dy float64) {
	in.flushMotion()
	if in.dropInput() {
		return
	}
	dxSteps, dySteps := wlsession.AxisSteps(dx), wlsession.AxisSteps(dy)
	debug.Log("input", "route axis dx=%.1f dy=%.1f steps=%d,%d hover %T", dx, dy, dxSteps, dySteps, in.router.Hovered())
	in.router.Axis(float64(dxSteps), float64(dySteps), in.mods())
	in.request()
}

// HandlePointerLeave implements wlsession.SurfacePointerHandler. The
// session reports a leave only when the pointer truly left or the
// grabbing input device went away, so this ends every pointer-derived
// gesture: hover clears and an in-flight press/drag is cancelled
// without a click, since its release will never arrive. The shape
// cache reset above makes the next enter re-apply the cursor.
func (in *surfaceInput) HandlePointerLeave() {
	in.flushMotion()
	// Forget the shape even while a modal blocks this window: the
	// session restores the default arrow on leave, and a stale cache
	// would skip the next re-apply on re-entry.
	in.lastCursor = ""
	in.inside = false
	if in.dropInput() {
		return
	}
	debug.Log("input", "route leave")
	in.router.PointerLost()
	in.request()
}

// cursorShape is the shape this surface asks for right now: the
// pinned gesture shape while one lasts, else the position's shape -
// a resize edge wins, then the hovered widget's request.
func (in *surfaceInput) cursorShape() string {
	if in.cursorPin != "" {
		return in.cursorPin
	}
	return in.cursorAt(in.x, in.y)
}

// mods are the keyboard modifiers held; none without a session.
func (in *surfaceInput) mods() widget.Mods {
	if in.sess == nil {
		return 0
	}
	return widget.Mods(in.sess.Mods())
}

// applyCursorShape pushes the shape to the session when it changed.
// A failed apply forgets the cache so the next motion retries.
func (in *surfaceInput) applyCursorShape() {
	shape := in.cursorShape()
	if shape == in.lastCursor {
		return
	}
	in.lastCursor = shape
	if in.sess == nil {
		return
	}
	if err := in.sess.SetCursor(shape); err != nil {
		in.lastCursor = ""
	}
}

// pinCursor overrides the hover-derived cursor shape for a gesture:
// a resize interaction pins "resize_e" while the edge drag runs, a
// chrome drag can pin "grabbing". While pinned, hover changes do not
// clobber the shape, and the pin survives pointer leave so an active
// grab keeps its cursor. Clear the pin with "" when the gesture
// ends; the hovered widget's shape - or the default arrow - returns.
func (in *surfaceInput) pinCursor(shape string) {
	in.cursorPin = shape
	in.applyCursorShape()
}

// nextWake computes the earliest timer deadline the parked loop must
// wake for; the zero time means nothing is pending and the loop may
// sleep until the next compositor event. animFrame is the animation clock's next
// tick deadline while tweens run; timers is the earliest Every poller
// deadline. A repeat already due wakes at once, since the next pass
// asks the compositor to confirm it. Other deadlines already
// due give none: the next loop iteration handles them, and parking
// for zero duration would only burn a cycle.
func nextWake(repeat, animFrame, windowNext, timers, now time.Time) time.Time {
	if !repeat.IsZero() && !repeat.After(now) {
		return now
	}
	var wake time.Time
	consider := func(t time.Time) {
		if t.IsZero() || !t.After(now) {
			return
		}
		if wake.IsZero() || t.Before(wake) {
			wake = t
		}
	}
	consider(repeat)
	consider(animFrame)
	consider(windowNext)
	consider(timers)
	return wake
}

// shouldDraw reports whether a dirty window may paint this iteration.
// A configure-driven resize always repaints: compositors hold the
// surface's frame callback until it commits at the configured size, so
// a resize repaint gated on pacing would deadlock the resize - a
// liveness requirement, not politeness. That holds until the new size is
// committed: a frame of it that was put off (no buffer free, refused, its
// content not there yet) is not gated either. Otherwise the previous
// frame's callback must have returned (frameOwed), and the frame waits
// until its pacer's start before the next vblank (framepace.Pacer.Waits).
func shouldDraw(w *hostWindow, now time.Time) bool {
	if !w.dirty {
		return false
	}
	if w.resized {
		return true
	}
	if !w.frameOwed() {
		return false
	}
	return !w.pacing.Pacer.Waits(now)
}

// paceDeadline is when a window holding its owed frame for the pacer,
// or a GPUArea of it holding the frame its callback granted, starts it.
func paceDeadline(w *hostWindow) (time.Time, bool) {
	var at time.Time
	held := false
	consider := func(t time.Time, ok bool) {
		if ok && (!held || t.Before(at)) {
			at, held = t, true
		}
	}
	if w.dirty && w.frameOwed() {
		consider(w.pacing.Pacer.Armed())
	}
	for _, s := range w.gpu {
		consider(s.heldUntil())
	}
	return at, held
}

// offerGPUFrames hands each GPUArea of w the frame it held for its
// pacer, once that frame's start came.
func offerGPUFrames(w *hostWindow, now time.Time) {
	for _, s := range w.gpu {
		if s.held {
			s.offer(now)
		}
	}
}

// buttonStateName renders a wl_pointer.button state for traces.
func buttonStateName(state uint32) string {
	if state == 1 {
		return "press"
	}
	return "release"
}

// ctrl reports whether ctrl is held.
func ctrl(m wlsession.Mods) bool { return m&wlsession.ModCtrl != 0 }

// keyTranslator is the keymap-facing slice of the session.
type keyTranslator interface {
	KeyUTF8(code uint32) string
	KeySym(code uint32) xkb.Keysym
}

// composeFeeder is the dead-key compose half of the key translator:
// the seat's compose state machine (internal/compose, wired by
// wlsession). Translators without one — test stubs, or a machine with
// no compose file — simply do not implement it, and routeKey's text
// path runs unchanged.
type composeFeeder interface {
	ComposePending() bool
	FeedCompose(sym xkb.Keysym) (compose.Result, string)
	ComposeBackspace() bool
}

// feedCompose feeds one keysym to the translator's compose machine,
// reporting none for translators without one.
func feedCompose(sess keyTranslator, sym xkb.Keysym) (compose.Result, string) {
	cf, ok := sess.(composeFeeder)
	if !ok {
		return compose.None, ""
	}
	return cf.FeedCompose(sym)
}

// primarySelectionSource is the clipboard-facing slice the
// primary-selection behavior needs: read the current primary
// selection, delivered on the loop, and claim it with the triggering
// event's serial. *clipboard.Clipboard implements it; tests stub it,
// mirroring keyTranslator.
type primarySelectionSource interface {
	ReadPrimary(done func(string, error))
	WritePrimary(text string, serial uint32) error
}

// keyPress is one key press: its keycode and the modifiers held.
type keyPress struct {
	code uint32
	mods wlsession.Mods
}

// keyBindings is what a key press may reach beside the focused widget:
// the clipboard's built-in combos, the accelerators, and extra, which
// observes every press. Each may be nil.
type keyBindings struct {
	clip   *editClipboard
	accels *accelTable
	extra  func(*widget.Router, uint32, wlsession.Mods)
}

// routeKey turns one key press into text or a widget action through the
// compositor's keymap, then gives the app the raw event for any custom
// bindings. The precedence is fixed:
//
//  1. built-in widget handling: the edits widget.EditCommandFor binds
//     (clipboard, select-all, undo/redo), each chord matched exactly so
//     every other combo stays free for accelerators — clipboard edits
//     only with a clipboard, undo and redo only while an undoable
//     widget holds focus — and Tab focus movement;
//  2. accelerators, per-widget for the focused widget first, then
//     app-wide; a fired accelerator consumes the event;
//  3. text routing: typed characters and remaining editing keysyms
//     into the focused widget. Alt is never text; ctrl combos skip
//     text and still act on editing keys. Dead-key compose sits at
//     this edge: keysyms feeding a sequence reach nothing else, the
//     committed string lands when the sequence completes (X11 style,
//     no preedit), and backspace unwinds a level instead of deleting;
//  4. extra (OnKey), which observes every press either way.
//
// A focused widget that reads the keyboard itself (widget.KeyTaker) is
// asked before all of it, and what it takes goes nowhere else.
func routeKey(sess keyTranslator, router *widget.Router, key keyPress, to keyBindings) {
	keycode, mods := key.code, key.mods
	clip, accels, extra := to.clip, to.accels, to.extra
	sym := sess.KeySym(keycode)
	if takeKey(sess, router, sym, mods) {
		return
	}
	isCtrl := ctrl(mods)
	noShift := mods&wlsession.ModShift == 0
	handled := false
	edit, isEdit := widget.EditCommandFor(sym, widget.Mods(mods))
	switch {
	case isEdit:
		handled = runEdit(router, clip, edit, widget.Mods(mods))
	case !isCtrl && !noShift && sym == xkb.KeyF10:
		// Shift+F10 opens the focused widget's context menu, as the
		// Menu key does (GTK's binding).
		router.KeyAction(widget.KeyContextMenu, widget.Mods(mods))
		handled = true
	case !isCtrl && mods&(wlsession.ModAlt|wlsession.ModSuper) == 0 && widget.AccelKeysym(sym) == xkb.KeyTab:
		// Tab and Shift+Tab (ISO_Left_Tab, as xkb gives it) traverse
		// the focus, through a focused TabTrapper first. Alt and Super
		// chords are accelerators, never traversal.
		router.Tab(tabDirection(newAccel(sym, mods)))
		handled = true
	}
	// Accelerators beat text routing: a ctrl+P binding must fire and
	// insert nothing, while an unbound plain p still types.
	if !handled && accels.fire(router, sym, mods) {
		if extra != nil {
			extra(router, keycode, mods)
		}
		return
	}
	if !handled {
		// Ctrl, Alt and Super chords are shortcuts, never text.
		if !isCtrl && mods&(wlsession.ModAlt|wlsession.ModSuper) == 0 {
			// Compose consumes backspace ONLY while a sequence is in
			// flight (one level per press); every other time backspace
			// falls through to the widget's delete action below.
			if cf, ok := sess.(composeFeeder); ok && sym == xkb.KeyBackSpace && cf.ComposePending() {
				cf.ComposeBackspace()
			} else if res, text := feedCompose(sess, sym); res == compose.Pending {
				// Mid-sequence: nothing is emitted yet. Compose commits
				// on completion only, like most X11 apps.
			} else if res == compose.Done {
				insertText(router, text)
			} else if txt := sess.KeyUTF8(keycode); txt != "" {
				if r, _ := utf8.DecodeRuneInString(txt); r != utf8.RuneError && r != 0 {
					router.Type(r)
				}
			} else if a, ok := actionForSym(sym); ok {
				router.KeyAction(a, widget.Mods(mods))
			}
		} else if a, ok := actionForSym(sym); ok {
			router.KeyAction(a, widget.Mods(mods))
		}
	}
	if extra != nil {
		extra(router, keycode, mods)
	}
}

// takeKey offers a press to a focused widget that reads the keyboard
// itself, but for the Backspace that unwinds a dead-key sequence.
func takeKey(sess keyTranslator, router *widget.Router, sym xkb.Keysym, mods wlsession.Mods) bool {
	taker, ok := router.Focused().(widget.KeyTaker)
	if !ok {
		return false
	}
	if cf, ok := sess.(composeFeeder); ok && sym == xkb.KeyBackSpace && cf.ComposePending() {
		return false
	}
	return taker.TakeKey(sym, widget.Mods(mods))
}

// tabDirection is the way a Tab press moves the focus: backward with
// Shift held, forward otherwise.
func tabDirection(tab Accel) widget.FocusDirection {
	if tab.Mods&wlsession.ModShift != 0 {
		return widget.FocusBackward
	}
	return widget.FocusForward
}

// runEdit runs the built-in edit cmd on the focused widget and reports
// whether the press is spent: a clipboard edit without a clipboard, or
// an undo or redo nothing focused takes, leaves it to accelerators.
func runEdit(router *widget.Router, clip *editClipboard, cmd widget.EditCommand, mods widget.Mods) bool {
	switch cmd {
	case widget.EditCopy:
		if clip == nil {
			return false
		}
		copySelection(router, clip)
		return true
	case widget.EditCut:
		if clip == nil {
			return false
		}
		if copySelection(router, clip) {
			router.KeyAction(widget.KeyDelete, mods)
		}
		return true
	case widget.EditPaste:
		if clip == nil {
			return false
		}
		clip.paste(router)
		return true
	case widget.EditSelectAll:
		router.SelectAll()
		return true
	case widget.EditUndo:
		return undoFocused(router)
	case widget.EditRedo:
		return redoFocused(router)
	}
	panic(fmt.Sprintf("app: edit command %d has no handling", cmd))
}

// copySelection puts the focused widget's selection on the clipboard
// and reports whether it landed there.
func copySelection(router *widget.Router, clip *editClipboard) bool {
	t, ok := router.Focused().(widget.SelectedTexter)
	return ok && widget.CopySelection(t, clip)
}

// copySelectionPrimary claims the primary selection with the focused
// widget's selection, X11 style. serial is the triggering event's
// serial, which the protocol wants with the claim.
func copySelectionPrimary(router *widget.Router, src primarySelectionSource, serial uint32) bool {
	text, ok := focusedSelection(router)
	if !ok {
		return false
	}
	return src.WritePrimary(text, serial) == nil
}

// focusedSelection returns the focused widget's selected text, or ok
// false when nothing is focused or selected.
func focusedSelection(router *widget.Router) (string, bool) {
	f := router.Focused()
	if f == nil {
		return "", false
	}
	sel, ok := f.(widget.SelectedTexter)
	if !ok {
		return "", false
	}
	return sel.SelectedText()
}

// textSource is the slice of the seat's clipboard the built-in edits
// use. *clipboard.Clipboard implements it; tests stub it.
type textSource interface {
	WriteText(s string) error
	Write(content transfer.Content) error
	ReadText(done func(string, error))
	Read(prefs []string, done func(data []byte, mime string, err error))
	Offers(mime string) bool
}

// editClipboard is the clipboard the built-in edit keys and the text
// menu (widget.TextClipboard) copy to and paste from, with where a
// failed transfer is told.
type editClipboard struct {
	clip   textSource
	report func(error)
}

// CopyText implements widget.TextClipboard.
func (k *editClipboard) CopyText(s string) bool { return k.copied("text", k.clip.WriteText(s)) }

// CopyContent implements widget.TextClipboard.
func (k *editClipboard) CopyContent(c transfer.Content) bool {
	return k.copied(strings.Join(c.Mimes, ", "), k.clip.Write(c))
}

// copied reports whether a copy of what landed, reporting one that did not.
func (k *editClipboard) copied(what string, err error) bool {
	if err != nil {
		k.report(fmt.Errorf("app: copy %s to the clipboard: %w", what, err))
	}
	return err == nil
}

// PasteText implements widget.TextClipboard.
func (k *editClipboard) PasteText(paste func(string)) {
	k.clip.ReadText(func(text string, err error) {
		if err != nil {
			k.report(err)
			return
		}
		paste(text)
	})
}

// Holds implements widget.TextClipboard.
func (k *editClipboard) Holds(mimes []string) bool {
	return slices.ContainsFunc(mimes, k.clip.Offers)
}

// PasteContent implements widget.TextClipboard.
func (k *editClipboard) PasteContent(p widget.ContentPaster) {
	k.clip.Read(p.PasteMimes(), func(data []byte, mime string, err error) {
		if err != nil {
			k.report(err)
			return
		}
		p.PasteContent(mime, data)
	})
}

// paste starts putting the clipboard payload where the focused widget
// wants it: a ContentPaster takes the best of its own mimes (an image
// view decodes image bytes off the loop goroutine); everything else
// takes text — Entry and TextArea are text-only by design. The transfer
// runs off the loop, and the payload lands in the widget that held focus
// at the press, wherever focus went meanwhile: what a user typed in the
// wait stays before it, as in GTK. A plain widget that takes runes gets
// them only while it still holds focus.
//
// Every error rejects the paste. A failure worth telling the user - a
// hostile peer's payload past xfer.MaxPayload, one that stalls past
// the transfer deadline, a broken pipe - goes to report
// (Application.OnTransferError); an empty selection pastes nothing
// quietly.
func (k *editClipboard) paste(router *widget.Router) {
	focused := router.Focused()
	if paster, ok := focused.(widget.ContentPaster); ok {
		k.PasteContent(paster)
		return
	}
	k.PasteText(func(text string) {
		if ins, ok := focused.(widget.TextInserter); ok {
			ins.Insert(text)
			return
		}
		if router.Focused() == focused {
			insertText(router, text)
		}
	})
}

// transferFailure keeps the transfer errors worth reporting: nothing
// to paste (an empty selection, none in a usable type) is not one.
func transferFailure(err error) error {
	if errors.Is(err, clipboard.ErrUnavailable) || errors.Is(err, dragdrop.ErrNoPayload) {
		return nil
	}
	return err
}

// reportTransfer hands a failed primary paste or drop to the
// application's hook.
func (in *surfaceInput) reportTransfer(err error) {
	if err = transferFailure(err); err != nil && in.transferError != nil {
		in.transferError(err)
	}
}

// insertText puts text at the focused widget's cursor — one Insert, so
// a paste or a multi-rune compose result lands as one undo entry.
// Widgets that cannot take a bulk insert fall back to typed runes.
func insertText(router *widget.Router, text string) {
	if ins, ok := router.Focused().(widget.TextInserter); ok {
		ins.Insert(text)
		return
	}
	for _, r := range text {
		router.Type(r)
	}
}

// undoFocused undoes the focused widget's last edit, reporting whether
// anything changed; false when nothing undoable holds focus.
func undoFocused(router *widget.Router) bool {
	u, ok := router.Focused().(widget.Undoer)
	return ok && u.Undo()
}

// redoFocused reapplies the focused widget's most recently undone
// edit, reporting whether anything changed.
func redoFocused(router *widget.Router) bool {
	u, ok := router.Focused().(widget.Undoer)
	return ok && u.Redo()
}

// actionForSym maps editing keysyms to widget actions.
func actionForSym(sym xkb.Keysym) (widget.KeyAction, bool) {
	return widget.KeyActionForSym(sym)
}

// repeatInfo reports the compositor's key repeat as its latest
// repeat_info gave it, the way Session.RepeatInfo does.
type repeatInfo func() (rate, delayMs uint32, advertised bool)

// keyRepeats reports whether the keymap says holding the key repeats,
// the way Session.KeyRepeats does.
type keyRepeats func(code uint32) bool

// The repeat a seat that advertises none gets.
const (
	fallbackRepeatRate    = 20
	fallbackRepeatDelayMs = 400
)

// keyRepeater synthesizes repeat presses for a held key, on the
// compositor's schedule as it stands at the press: one repeat after the
// initial delay, then one every period. A repeat that comes due asks
// the compositor first, through a display sync, and fires only when its
// answer finds the key still held. The answer follows every event the
// compositor sent before it, so a release it had sent lifts the key
// first, and a compositor that stalls between a press and its release
// answers only once it runs again: the client never types on its own
// clock while the compositor cannot say the key came up.
type keyRepeater struct {
	info    repeatInfo
	repeats keyRepeats
	// sync runs its func once the compositor has answered a display
	// sync sent now (Session.AfterSync).
	sync          func(func()) error
	period, delay time.Duration
	held          *heldKey
	next          time.Time
	// hold counts the holds: each press, release of the held key and
	// stop begins a new one, so an answer to a sync sent for an earlier
	// hold confirms nothing.
	hold uint64
	// asked is the hold the sync in flight was sent for; asking is
	// whether one is.
	asked  uint64
	asking bool
	// confirmed is the answer that found the key still held, the
	// repeat it lets fire not yet delivered.
	confirmed bool
	answer    func()
	now       func() time.Time
}

type heldKey struct {
	code uint32
	mods wlsession.Mods
}

// newKeyRepeater builds a repeater that reads the compositor's repeat
// info and its keymap at every press, so a repeat_info sent after the
// application started, or after a compositor reload, applies to the
// next key held, that confirms each repeat through sync, and that
// times repeats by now.
func newKeyRepeater(now func() time.Time, info repeatInfo, repeats keyRepeats, sync func(func()) error) *keyRepeater {
	r := &keyRepeater{info: info, repeats: repeats, sync: sync, now: now}
	r.answer = r.answered
	return r
}

// press records the key now held; a new press replaces and re-arms the
// previous one, matching physical repeat behavior. Nothing is held under
// a repeat rate of 0, the compositor turning repeat off, or for a key the
// keymap says never repeats, which is every modifier.
func (r *keyRepeater) press(code uint32, mods wlsession.Mods) {
	r.letGo()
	rate, delayMs, advertised := r.info()
	if !advertised {
		rate, delayMs = fallbackRepeatRate, fallbackRepeatDelayMs
	}
	if rate == 0 || !r.repeats(code) {
		return
	}
	r.period = time.Second / time.Duration(rate)
	r.delay = time.Duration(delayMs) * time.Millisecond
	r.held = &heldKey{code: code, mods: mods}
	r.next = r.now().Add(r.delay)
}

// release stops repeating when the held key comes up.
func (r *keyRepeater) release(code uint32) {
	if r.held != nil && r.held.code == code {
		r.letGo()
	}
}

// stop ends the repeat of whatever key is held: keyboard focus moved,
// and the key's release goes wherever it went.
func (r *keyRepeater) stop() { r.letGo() }

// letGo lets go of the held key and begins a new hold.
func (r *keyRepeater) letGo() {
	r.held = nil
	r.hold++
	r.confirmed = false
}

// answered is the compositor's answer to the sync sent for hold asked.
func (r *keyRepeater) answered() {
	r.asking = false
	r.confirmed = r.held != nil && r.asked == r.hold
}

// tick asks the compositor about a repeat that came due, and fires the
// one its answer confirmed: it reports whether a key press should be
// delivered. The next deadline follows the previous one, so handling
// time does not slow the rate; repeats that fell behind are skipped
// rather than delivered in a burst. The error is the sync's that could
// not be sent.
func (r *keyRepeater) tick() (code uint32, mods wlsession.Mods, ok bool, err error) {
	if r.held == nil {
		return 0, 0, false, nil
	}
	now := r.now()
	if !r.asking && !r.confirmed && !now.Before(r.next) {
		r.asking, r.asked = true, r.hold
		if err := r.sync(r.answer); err != nil {
			r.asking = false
			return 0, 0, false, fmt.Errorf("app: ask the compositor whether key %d is still held: %w", r.held.code, err)
		}
	}
	if !r.confirmed {
		return 0, 0, false, nil
	}
	r.confirmed = false
	r.next = r.next.Add(r.period)
	if !r.next.After(now) {
		r.next = r.next.Add((now.Sub(r.next)/r.period + 1) * r.period)
	}
	return r.held.code, r.held.mods, true, nil
}

// nextDeadline reports when the loop must next ask the compositor about
// the held key's repeat; false when no key is held, or while the
// compositor's answer is awaited or the repeat it confirmed is still to
// fire: that answer's dispatch wakes the loop.
func (r *keyRepeater) nextDeadline() (time.Time, bool) {
	if r.held == nil || r.asking || r.confirmed {
		return time.Time{}, false
	}
	return r.next, true
}

// HandlePointerScrollPixels implements wlsession.SurfacePreciseScroller:
// touchpad scrolling by the pixels the fingers moved.
func (in *surfaceInput) HandlePointerScrollPixels(dx, dy float64) {
	in.flushMotion()
	if in.dropInput() {
		return
	}
	debug.Log("input", "route precise scroll (%.1f,%.1f)", dx, dy)
	in.router.AxisPixels(dx, dy, in.mods())
	in.request()
}

// HandlePointerScrollEnd implements wlsession.SurfaceScrollEnder: the
// fingers lifted; a kinetic scroller glides on.
func (in *surfaceInput) HandlePointerScrollEnd() {
	in.flushMotion()
	if in.dropInput() {
		return
	}
	debug.Log("input", "route scroll end")
	in.router.AxisEnd()
	in.request()
}
