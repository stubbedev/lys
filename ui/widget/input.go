package widget

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/doubleclick"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/internal/style"
	"github.com/stubbedev/lys/ui/transfer"
)

// DoubleClickSlop is how far, in surface pixels along either axis, the
// pointer may land from the first press of a double press on a window
// header and still pair with it.
const DoubleClickSlop = 6

// InputTime is when an input event happened, on the compositor's input
// clock: a duration since an arbitrary base, comparable only with the
// times of other events from the same seat. NoInputTime, the zero
// value, is an event that carries no timestamp (a synthesized press);
// it never pairs into a double click.
type InputTime time.Duration

// NoInputTime is the time of an event that carries none.
const NoInputTime InputTime = 0

// WithinDoubleClick reports whether an event at t follows one at prev
// closely enough to pair into a double click. An event without a
// timestamp on either side never does.
func (t InputTime) WithinDoubleClick(prev InputTime) bool {
	if t == NoInputTime || prev == NoInputTime {
		return false
	}
	return doubleclick.Pairs(time.Duration(prev), time.Duration(t))
}

// ContentPaster takes ctrl+v content in formats of its own instead of
// text: PasteMimes lists the mimes it reads, best first, and
// PasteContent receives the best one the clipboard offers. widget.Image
// reads images (decoding off the loop goroutine); a file list would
// read transfer.MimeURIList. Holding this interface is what makes a
// widget a non-text paste target.
type ContentPaster interface {
	PasteMimes() []string
	PasteContent(mime string, data []byte)
}

// TooltipMarkupper is a widget whose tooltip may be RichLabel markup;
// every node is one (SetTooltipMarkup).
type TooltipMarkupper interface {
	TooltipMarkup() (markup string, ok bool)
}

// HoverSetter receives hover tracking from the Router.
type HoverSetter interface {
	SetHovered(on bool)
}

// PressSetter receives press tracking from the Router.
type PressSetter interface {
	SetPressed(on bool)
}

// PressAter receives where a press landed, right after SetPressed(true):
// a slider warps its value there (gtk-primary-button-warps-slider).
type PressAter interface {
	PressAt(p Point)
}

// Clicker is invoked when a press and release land on the same widget.
// p is the release point in root coordinates.
type Clicker interface {
	ClickAt(p Point)
}

// ClickDecliner is a Clicker that takes only some of its clicks: one it
// declines goes on to the nearest SetOnClickWithin hook above it, as if
// it were no Clicker there. Where it declines it takes no press or drag
// either, so a selectable container around it keeps the press.
type ClickDecliner interface {
	TakesClickAt(p Point) bool
}

// DragMover receives pointer motion while the widget is pressed. A
// window routes motion once a frame, so a drag hears the position the
// frame's motions reached, not each of them.
type DragMover interface {
	DragMove(p Point)
}

// PressEnder receives the end of a press gesture: the release (after
// any click), a cancelled press (the gesture became a data-device
// drag), or pointer loss (the device went away mid-gesture). Widgets
// that accumulate gesture state across DragMove calls — a list's
// rubber-band selection, say — settle and flush it here, so a gesture
// that ends off-widget still concludes exactly once.
type PressEnder interface {
	PressEnd()
}

// DragInterceptor is an ancestor that may take over a press in its
// subtree once the pointer moves: a swipe-to-dismiss card takes a
// sideways drag from the button the press landed on. It sees every move
// of a press it has not taken; true takes the gesture. The pressed
// widget's press then ends without a click, and the interceptor
// receives the rest: its DragMove for each move, and PressEnd at the
// release.
type DragInterceptor interface {
	InterceptDrag(from, at Point) bool
}

// PixelClaimer is a widget that may take a finger scroll before the
// scrollers beneath it: a swipe-to-dismiss card takes a sideways one.
// It is offered the first deltas of a gesture no scroller holds yet;
// true takes them, and then the rest of the gesture (ClaimPixels) and
// its end (ScrollEnder).
type PixelClaimer interface {
	ClaimPixels(dx, dy float64) bool
}

const cursorText = "xterm"

// CursorNamer lets a widget request a pointer shape while hovered,
// using xcursor names. An empty name asks for none, which is how a
// Clicker only clickable in part keeps the arrow elsewhere.
type CursorNamer interface {
	// CursorName returns the xcursor shape for the hovered widget.
	CursorName() string
}

// HoverCursor resolves the pointer shape over hover: the stylesheet
// first, then the widget's own request, then the hand wherever a
// release would click something, exactly as Release routes it.
func HoverCursor(hover Widget) string {
	if css := CSSCursorOf(hover); css != "" {
		return css
	}
	namer, shaped := hover.(CursorNamer)
	if shaped {
		if name := namer.CursorName(); name != "" {
			return name
		}
	}
	if name := CursorNameOf(hover); name != "" {
		return name
	}
	if _, clicks := hover.(Clicker); clicks && !shaped {
		return xcursor.ShapePointer
	}
	if clickWithinOf(hover) != nil {
		return xcursor.ShapePointer
	}
	return ""
}

// TooltipTexter exposes a widget's hover tooltip text.
type TooltipTexter interface {
	// TooltipText returns the tooltip, empty when none is set.
	TooltipText() string
}

// TooltipAnchorer is a widget whose tooltip belongs to a part of it,
// a calendar's hovered day: the tooltip centers under that rect, in the
// tree's coordinates, rather than under the widget's bounds.
type TooltipAnchorer interface {
	TooltipAnchor() render.Rect
}

// IsInteractive reports whether a press that hits w at p is taken by w
// or an ancestor: buttons, sliders, toggles, text inputs, scroll areas,
// and any widget the router hands a press, a drag or a click to. Hit
// tests return the deepest widget, often a plain label inside a
// control, so apps checking "was this chrome?" must walk up. Parents
// are recorded during Arrange, so call it on an arranged tree. Enabled
// state does not change the answer: a disabled button is still
// interactive — it consumes the press and swallows it — never chrome.
func IsInteractive(w Widget, p Point) bool { return interactiveWithin(w, nil, p) }

// interactiveWithin is IsInteractive's walk stopped at stop (exclusive):
// whether a press at p on w is taken by a widget at or below stop - a
// selectable container's item asks it to leave controls inside the
// item their input.
func interactiveWithin(w, stop Widget, p Point) bool {
	for ; w != nil && w != stop; w = parentOf(w) {
		if takesPointer(w, p) {
			return true
		}
	}
	return false
}

// takesPointer reports whether w itself takes a press at p, by the
// rules Press, Move and Release route one with: it hears the press
// (PressSetter, PressAter), the drag that follows (DragMover,
// DragSource) or the click (a Clicker, or a SetOnClickWithin hook). A
// ClickDecliner that declines p takes none of them there.
func takesPointer(w Widget, p Point) bool {
	if takesClickAt(w, p) {
		switch w.(type) {
		case Clicker, PressSetter, PressAter, DragMover, DragSource:
			return true
		}
	}
	return ownClickWithin(w) != nil
}

// IsEnabled reports whether w accepts input: its own flag AND every
// ancestor's, so disabling a container disables its subtree by query
// (see node.SetEnabled for why propagation is a walk, not a rewrite).
// Widgets that carry no enable state — third-party Widget
// implementations without an Enabled method — read as enabled, and so
// does nil (nothing there to block). Parents are recorded during
// Arrange, so call it on an arranged tree.
func IsEnabled(w Widget) bool {
	for w != nil {
		if !ownEnabled(w) {
			return false
		}
		p, ok := w.(interface{ Parent() Widget })
		if !ok {
			return true
		}
		w = p.Parent()
	}
	return true
}

func ownEnabled(w Widget) bool {
	e, ok := w.(interface{ Enabled() bool })
	return !ok || e.Enabled()
}

// HoverMover receives pointer motion while the widget is hovered, even
// without a press: menus highlight rows with it.
type HoverMover interface {
	HoverMove(p Point)
}

// ScrollHandler receives scroll deltas in 40px steps: dx from the
// horizontal axis (tilt wheels, trackpads), dy from the vertical.
type ScrollHandler interface {
	ScrollBy(dx, dy int)
}

// DragContent is the payload a drag carries - mime types best first
// with a writer, the actions offered (copy unless set), and the
// source's feedback and completion hooks; see transfer.Drag.
type DragContent = transfer.Drag

// DragSource lets a widget start a drag-and-drop: a press on it plus
// motion past the app's drag threshold offers DragContent through the
// wl_data_device. Return nil to decline this particular press.
type DragSource interface {
	// DragContent returns the offered payload, or nil to not drag.
	DragContent() *DragContent
}

// DragIconer is a DragSource that names the widget its drag icon
// renders, instead of itself: a list dragging several rows shows a
// stack of them.
type DragIconer interface {
	DragIcon() Widget
}

// DragEnterer decides whether a widget accepts a drag hovering it,
// by mime. mimes lists the offered types best first; return the mime
// to receive on drop, or "" to reject the drag.
type DragEnterer interface {
	DragEnter(mimes []string, p Point) string
}

// DragHoverer receives drag movement while a drag hovers the widget,
// for position-aware feedback (drop indicators, insertion gaps).
type DragHoverer interface {
	DragHover(p Point)
}

// DragLeaver receives a drag that left the widget without dropping.
type DragLeaver interface {
	DragLeave()
}

// DropActionChooser is a drop target that picks the action from those
// the source offers - a file view moving within one disk, copying
// across. Without it a drop prefers copy.
type DropActionChooser interface {
	DropAction(offered transfer.Action) transfer.Action
}

// Dropper receives a drop: the accepted mime, its bytes, and the
// drop point in root coordinates.
type Dropper interface {
	Drop(mime string, data []byte, p Point)
}

// Dropped is how a drop finished: the action the compositor negotiated
// with the drag's source (an ask settled by the target, copy where the
// compositor negotiates none), and whether the drag is this process's
// own, whose source holds the seat's keyboard and so its modifiers.
type Dropped struct {
	Action transfer.Action
	Own    bool
}

// ActionDropper is a drop target that acts on how the drop finished:
// it receives the drop in place of Dropper, with its Dropped.
type ActionDropper interface {
	DropAs(mime string, data []byte, p Point, how Dropped)
}

// DragOverSetter receives drag-hover tracking from the Router, the
// highlight bit while a drag sits over the widget — the drop-target
// counterpart of HoverSetter.
type DragOverSetter interface {
	SetDragOver(on bool)
}

// Axis routes vertical and horizontal scrolling to the hovered widget
// or the nearest ancestor that handles scrolling, mods held. A scroll
// hook (SetOnScroll) on the way sees the step first and consumes it
// only when it says so; a disabled ScrollHandler stops the walk: the
// wheel never scrolls through an inert viewport to an outer one.
func (r *Router) Axis(dx, dy float64, mods Mods) {
	for target := r.hover; target != nil; target = parentOf(target) {
		if r.claimScroll(target, int(dx), int(dy), mods) {
			return
		}
		if sc, ok := target.(ScrollHandler); ok {
			if IsEnabled(target) {
				sc.ScrollBy(int(dx), int(dy))
			}
			return
		}
	}
}

// PixelScroller is a ScrollHandler that takes exact pixel deltas
// (touchpads, continuous devices) as well as wheel steps.
type PixelScroller interface {
	ScrollPixels(dx, dy float64)
}

// ScrollEnder is a PixelScroller told when a finger scroll ends (the
// fingers lifted): Scroll glides on from the gesture's velocity.
type ScrollEnder interface {
	ScrollEnd()
}

// ScrollStepPx is one wheel step in pixels at scale 1.
const ScrollStepPx = 40

// scrollStep is one wheel step in pixels at the theme's interface
// scale, the factor every built-in ScrollHandler applies to ScrollBy's
// steps.
func scrollStep() int { return atScale(ScrollStepPx) }

// AxisPixels routes exact scroll deltas like Axis routes steps: to the
// nearest scrolling widget under the pointer, which takes the pixels
// when it is a PixelScroller; any other, and a scroll hook on the way,
// gets whole steps as the pixels add up to them.
func (r *Router) AxisPixels(dx, dy float64, mods Mods) {
	gateTouchAxis(r.hover, &dx, &dy)
	if dx == 0 && dy == 0 && r.pixelTarget == nil {
		return
	}
	if c, ok := r.pixelTarget.(PixelClaimer); ok && r.pixelClaimed {
		c.ClaimPixels(dx, dy)
		return
	}
	if r.pixelTarget == nil {
		for w := r.hover; w != nil; w = parentOf(w) {
			if c, ok := w.(PixelClaimer); ok && IsEnabled(w) && c.ClaimPixels(dx, dy) {
				r.pixelTarget, r.pixelClaimed = w, true
				return
			}
		}
	}
	var steps [2]int
	stepped := false
	step := func() [2]int {
		if !stepped {
			steps, stepped = r.pixelSteps(dx, dy), true
		}
		return steps
	}
	for target := r.hover; target != nil; target = parentOf(target) {
		if c, ok := target.(scrollClaimer); ok && c.listensScroll() {
			if s := step(); s != [2]int{} && r.claimScroll(target, s[0], s[1], mods) {
				return
			}
		}
		if sc, ok := target.(ScrollHandler); ok {
			if !IsEnabled(target) {
				return
			}
			if p, ok := target.(PixelScroller); ok {
				p.ScrollPixels(dx, dy)
				r.pixelTarget = target
				return
			}
			if s := step(); s != [2]int{} {
				sc.ScrollBy(s[0], s[1])
			}
			return
		}
	}
}

// claimScroll offers a step to target's scroll hook, an enabled one
// that listens, and reports whether it consumed the step.
func (r *Router) claimScroll(target Widget, dx, dy int, mods Mods) bool {
	c, ok := target.(scrollClaimer)
	if !ok || !c.listensScroll() || !IsEnabled(target) {
		return false
	}
	return c.claimScroll(ScrollEvent{DX: dx, DY: dy, Mods: mods, At: r.pointer})
}

// AxisEnd ends a finger scroll: the PixelScroller that took the
// gesture's pixels hears it (ScrollEnder) even when the pointer has
// since moved off it.
func (r *Router) AxisEnd() {
	t := r.pixelTarget
	r.pixelTarget, r.pixelClaimed = nil, false
	if e, ok := t.(ScrollEnder); ok && IsEnabled(t) {
		e.ScrollEnd()
	}
}

// pixelSteps adds pixel deltas to the router's remainder and takes the
// whole wheel steps out of it.
func (r *Router) pixelSteps(dx, dy float64) [2]int {
	r.pxRemainder[0] += dx
	r.pxRemainder[1] += dy
	var out [2]int
	step := scrollStep()
	for i := range out {
		out[i] = int(r.pxRemainder[i] / float64(step))
		r.pxRemainder[i] -= float64(out[i] * step)
	}
	return out
}

// Mods is a bitmask of held keyboard modifiers.
type Mods uint8

// Modifier bits, xkb's core modifier indices.
const (
	ModShift Mods = 1 << iota
	ModCapsLock
	ModCtrl
	ModAlt
	// ModSuper is the logo key (Mod4).
	ModSuper Mods = 1 << 6
)

// FocusDirection is the way a Tab press moves the keyboard focus
// through the Tab order: Tab forward, Shift+Tab backward.
type FocusDirection int8

// The directions of a Tab press, each valued as the step it takes
// through the Tab order.
const (
	FocusForward  FocusDirection = 1
	FocusBackward FocusDirection = -1
)

// TabTrapper lets a focused widget take a Tab press itself: indent
// text, or step through stops of its own. When TrapTab returns true
// the focus stays; when it returns false the press moves the focus
// one Tab stop in dir.
type TabTrapper interface {
	TrapTab(dir FocusDirection) bool
}

// KeyAction is an editing or activation action derived from a keyboard
// event.
type KeyAction uint8

// Editing and activation actions, derived from keysyms by
// KeyActionForSym. KeyBackspace is zero, so the zero KeyAction is the
// common delete-backward edit.
const (
	KeyBackspace KeyAction = iota
	KeyDelete
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyHome
	KeyEnd
	KeyEnter
	KeyPriorPage
	KeyNextPage
	KeyDismiss
	KeySpace
	// KeyContextMenu opens the focused widget's context menu: the Menu
	// key, or Shift+F10.
	KeyContextMenu
)

// KeyActionForSym maps a keysym to an editing or activation action.
// Popup hosts use it to route seat keyboard events into popup-local
// widget trees without importing the app package.
func KeyActionForSym(sym xkb.Keysym) (KeyAction, bool) {
	for _, k := range keyActionSyms {
		if k.sym == sym {
			return k.action, true
		}
	}
	return 0, false
}

// keySymOf is the first keysym KeyActionForSym maps onto a.
func keySymOf(a KeyAction) xkb.Keysym {
	for _, k := range keyActionSyms {
		if k.action == a {
			return k.sym
		}
	}
	panic(fmt.Sprintf("widget: no keysym runs key action %d", a))
}

// keyActionSyms are the keysyms the actions run from.
var keyActionSyms = [...]struct {
	sym    xkb.Keysym
	action KeyAction
}{
	{xkb.KeyBackSpace, KeyBackspace},
	{xkb.KeyDelete, KeyDelete},
	{xkb.KeyLeft, KeyLeft},
	{xkb.KeyRight, KeyRight},
	{xkb.KeyUp, KeyUp},
	{xkb.KeyDown, KeyDown},
	{xkb.KeyHome, KeyHome},
	{xkb.KeyEnd, KeyEnd},
	{xkb.KeyReturn, KeyEnter},
	{xkb.KeyKPEnter, KeyEnter},
	{xkb.KeyPrior, KeyPriorPage},
	{xkb.KeyNext, KeyNextPage},
	{xkb.KeyEscape, KeyDismiss},
	{xkb.KeySpace, KeySpace},
	{xkb.KeyKPSpace, KeySpace},
	{xkb.KeyMenu, KeyContextMenu},
}

// KeyActionHandler receives editing and activation actions with the
// modifiers held at the time.
type KeyActionHandler interface {
	KeyAction(a KeyAction, mods Mods)
}

// EscapeConsumer is a focused widget that may take Esc for itself
// before the surface holding it closes on Esc (a popover): a search
// field clearing its query. ConsumeEscape reports whether it did.
type EscapeConsumer interface {
	ConsumeEscape() bool
}

// RawKeyHandler sees the key presses the action translation does not
// cover — letters and other keysyms that carry no KeyAction — while
// its tree holds the keyboard (a popup menu under a grab, say).
// Returning true consumes the press; a false return hands nothing on
// (the host decides what, if anything, happens next). Mnemonics and
// accelerators ride this path.
type RawKeyHandler interface {
	// RawKey reports whether the press was consumed. code is the
	// evdev keycode, sym its keysym, mods the held modifiers.
	RawKey(code uint32, mods Mods, sym xkb.Keysym) bool
}

// KeyTaker is a focused widget that reads the keyboard itself, as a
// terminal does: each press reaches it before the built-in edits, Tab's
// focus movement and the accelerators. TakeKey reports whether it took
// the press; one it leaves goes its usual way, text and dead keys
// included.
type KeyTaker interface {
	TakeKey(sym xkb.Keysym, mods Mods) bool
}

// MnemonicActivator is implemented by widgets whose rows carry
// Alt-letter mnemonics (Menu): ActivateMnemonic fires the row bound
// to sym, case-insensitively, and reports whether one fired.
type MnemonicActivator interface {
	ActivateMnemonic(sym xkb.Keysym) bool
}

// ActivateMnemonic fires the first mnemonic bound to sym at or below
// w, in paint order, and reports whether one fired. Hosts that hold
// raw keys for a tree (a popover's key root) route Alt-letter presses
// through here.
func ActivateMnemonic(w Widget, sym xkb.Keysym) bool {
	if w == nil {
		return false
	}
	if ma, ok := w.(MnemonicActivator); ok && ma.ActivateMnemonic(sym) {
		return true
	}
	if c, ok := w.(childser); ok {
		for _, k := range c.Children() {
			if ActivateMnemonic(k, sym) {
				return true
			}
		}
	}
	return false
}

// RuneHandler receives typed characters.
type RuneHandler interface {
	InsertRune(r rune)
}

// Router turns pointer and keyboard input into widget state changes: hover
// tracking, press/release with click detection, drags, scroll bubbling,
// and focus for keyboard text.
//
// The Router is not safe for concurrent use; call it from the same
// goroutine that dispatches the wayland connection.
type Router struct {
	// Root is the widget tree inputs route through.
	Root Widget

	hover, pressed, focus Widget
	// marks counts the focus moves this router made: every one, and
	// the Tab traversals among them (FocusMark).
	marks struct{ moves, steps uint64 }
	// chained is the widget whose ancestry holds :hover: the hovered
	// widget, or over the surface's empty space the root.
	chained  Widget
	dragging bool
	// pressAt is where the press began; intercepted marks a press a
	// DragInterceptor took over.
	pressAt     Point
	intercepted bool
	// pixelClaimed marks a finger scroll a PixelClaimer (pixelTarget)
	// took.
	pixelClaimed bool
	// pointer is where the pointer rests while pointerIn, for Rehover.
	pointer   Point
	pointerIn bool
	// pxRemainder holds pixel scrolling not yet a whole step for a
	// step-only scroller (AxisPixels).
	pxRemainder [2]float64
	// mods are the modifiers held at the last press or HoldMods.
	mods Mods
	// pixelTarget is the PixelScroller the current finger scroll feeds,
	// told when it ends (AxisEnd).
	pixelTarget Widget
	// gestureTarget claimed the gesture in progress (Gesture).
	gestureTarget   Widget
	lastClick       InputTime
	lastClickWidget Widget
	// lastPress is the last press, for PointerEvent.Clicks.
	lastPress struct {
		w      Widget
		button uint32
		at     InputTime
		count  int
	}

	// drop-target state during a wl_data_device drag: the widget the
	// drag is over, the offered mimes, and the mime it accepted.
	dragTarget Widget
	dragMimes  []string
	dragMime   string
}

// Move updates hover state and feeds drags and in-widget hover
// tracking. p is in root coordinates. A hit inside a disabled subtree
// hovers nothing: an inert control shows no hover shade.
func (r *Router) Move(p Point) {
	if r.pressed != nil {
		defer r.touchCaret()
	}
	r.pointer, r.pointerIn = p, true
	hit := r.hitAt(p)
	if r.hover != hit {
		if h, ok := r.hover.(HoverSetter); ok {
			h.SetHovered(false)
		}
		r.hover = hit
		if h, ok := hit.(HoverSetter); ok {
			h.SetHovered(true)
		}
	}
	r.rechain(hit)
	if h, ok := r.hover.(HoverMover); ok {
		h.HoverMove(p)
	}
	if r.dragging {
		r.intercept(p)
		if d, ok := r.pressed.(DragMover); ok {
			d.DragMove(p)
		}
	}
}

// ModsFollower is a widget whose drags follow the modifiers held while
// they last: a calendar's copies an event with Alt.
type ModsFollower interface {
	HoldMods(mods Mods)
}

// HoldMods records the modifiers held now, a press in progress hearing
// them when they changed. A host calls it before Move.
func (r *Router) HoldMods(mods Mods) {
	if mods == r.mods {
		return
	}
	r.mods = mods
	if f, ok := r.pressed.(ModsFollower); ok {
		f.HoldMods(mods)
	}
}

// intercept offers a move of a press no interceptor holds yet to the
// pressed widget and its ancestors, nearest first; an ancestor that
// takes it ends the pressed widget's press without a click and becomes
// the pressed widget for the rest of the gesture.
func (r *Router) intercept(p Point) {
	if r.intercepted {
		return
	}
	for w := r.pressed; w != nil; w = parentOf(w) {
		di, ok := w.(DragInterceptor)
		if !ok || !IsEnabled(w) || !di.InterceptDrag(r.pressAt, p) {
			continue
		}
		if w == r.pressed {
			r.intercepted = true
			return
		}
		if pr, ok := r.pressed.(PressSetter); ok {
			pr.SetPressed(false)
		}
		if pe, ok := r.pressed.(PressEnder); ok {
			pe.PressEnd()
		}
		r.pressed, r.intercepted = w, true
		return
	}
}

// rechain moves the :hover chain to w's ancestry; with w nil while the
// pointer is inside the root's bounds, to the root's, which the pointer
// still hovers: a gap between widgets leaves the root's chain as it was
// instead of flipping the whole tree's :hover off and back. Outside the
// root (a popover's shadow gutter) nothing is hovered.
func (r *Router) rechain(w Widget) {
	if w == nil && r.pointerIn && boundsOf(r.Root).Contains(r.pointer.X, r.pointer.Y) {
		w = r.Root
	}
	setHoverChain(r.chained, w)
	r.chained = w
}

// hitAt is the enabled widget at p, or nil.
func (r *Router) hitAt(p Point) Widget {
	if hit := r.Root.HitTest(p); IsEnabled(hit) {
		return hit
	}
	return nil
}

// Shift moves where the pointer rests, and where a press in progress
// began, by d in root coordinates, routing nothing: the root's content
// moved by d under a pointer that stayed on the same point of it (a
// surface moving its content within itself as it moves on screen). A
// Rehover then finds what the pointer hovered.
func (r *Router) Shift(d Point) {
	r.pointer = Point{X: r.pointer.X + d.X, Y: r.pointer.Y + d.Y}
	r.pressAt = Point{X: r.pressAt.X + d.X, Y: r.pressAt.Y + d.Y}
}

// Rehover re-picks the hovered widget under the resting pointer after
// a layout moved the tree beneath it (a scroll, a reflow, a removal):
// hover follows what is under the pointer now, not what was there when
// it last moved. A press in progress keeps its target. Reports whether
// the hover changed.
func (r *Router) Rehover() bool {
	if !r.pointerIn || r.pressed != nil || r.hitAt(r.pointer) == r.hover {
		return false
	}
	r.Move(r.pointer)
	return true
}

// Press records a pointer button press, mods held, at the event's time
// at. p is in root coordinates. A pointer hook (SetOnPointer) sees it first and may
// consume it. A press on a disabled widget is swallowed whole: no
// pressed shade, no drag, and no focus move — focus stays where it
// was, exactly like a press on empty space outside any control leaves
// a text field alone.
func (r *Router) Press(button uint32, p Point, mods Mods, at InputTime) {
	defer r.touchCaret()
	hit := r.Root.HitTest(p)
	if hit != nil && !IsEnabled(hit) {
		return
	}
	if claimPointer(hit, PointerEvent{Button: button, Clicks: r.pressCount(hit, button, at), Mods: mods, At: p}) {
		return
	}
	if button != evdev.BTNLeft {
		if o := contextMenuOpener(hit); button == evdev.BTNRight && o != nil {
			o.OpenContextMenu(p)
		}
		return
	}
	if n := nodeOf(hit); n == nil || !n.noFocusOnClick() {
		setFocusStyle(r.focus, hit, false)
		r.focusLanded(hit, false)
	}
	r.pressed, r.pressAt, r.intercepted = hit, p, false
	r.dragging = hit != nil
	r.mods = mods
	if f, ok := hit.(ModsFollower); ok {
		f.HoldMods(mods)
	}
	if pr, ok := hit.(PressSetter); ok {
		pr.SetPressed(true)
	}
	if pa, ok := hit.(PressAter); ok {
		pa.PressAt(p)
	}
}

// setFocusStyle flips the :focus style bits between the old and new
// focus and restyles both — the router is the one writer of focus, so
// the bits stay in step with r.focus by construction. visible marks a
// keyboard-driven focus (:focus-visible); the :focus-within count moves
// along both ancestor chains, onto the new chain before off the old, so
// the ancestors the two share keep their bit and restyle nothing.
func setFocusStyle(old, new Widget, visible bool) {
	if old == new {
		if n := nodeOf(new); n != nil && n.focused && n.focusVisible != visible {
			n.focusVisible = visible
			n.invalidateState(style.FocusVisible)
		}
		return
	}
	off := nodeOf(old)
	if off != nil && !off.focused {
		off = nil
	}
	on := nodeOf(new)
	if on != nil && on.focused {
		on = nil
	}
	if off != nil {
		off.focused, off.focusVisible = false, false
		if b, ok := old.(CaretBlinker); ok {
			b.StopBlink()
		}
		off.invalidateState(style.Focus | style.FocusVisible)
	}
	if on != nil {
		on.focused, on.focusVisible = true, visible
		if b, ok := new.(CaretBlinker); ok {
			b.RestartBlink()
		}
		on.invalidateState(style.Focus | style.FocusVisible)
		shiftFocusWithin(new, 1)
	}
	if off != nil {
		shiftFocusWithin(old, -1)
		if off.rare != nil && off.rare.onFocus != nil {
			off.rare.onFocus(false)
		}
	}
	if on != nil && on.rare != nil && on.rare.onFocus != nil {
		on.rare.onFocus(true)
	}
	notifyFocusObservers(old, new)
}

// FocusObserver is an ancestor that hears the keyboard focus move
// into, out of or within its subtree: a form validating the field the
// focus just left.
type FocusObserver interface {
	FocusMoved(from, to Widget)
}

// notifyFocusObservers tells every FocusObserver above from or to,
// once each, that the focus moved from from to to.
func notifyFocusObservers(from, to Widget) {
	var told []FocusObserver
	for _, w := range [...]Widget{from, to} {
		for p := w; p != nil; p = parentOf(p) {
			if ob, ok := p.(FocusObserver); ok && !slices.Contains(told, ob) {
				told = append(told, ob)
				ob.FocusMoved(from, to)
			}
		}
	}
}

// shiftFocusWithin moves the :focus-within count of w and every
// ancestor by delta, restyling the ones whose bit flipped.
func shiftFocusWithin(w Widget, delta int) {
	for ; w != nil; w = parentOf(w) {
		n := nodeOf(w)
		if n == nil {
			continue
		}
		was := n.focusWithin > 0
		n.focusWithin = max(0, n.focusWithin+delta)
		if was != (n.focusWithin > 0) {
			n.restyleState(style.FocusWithin)
		}
	}
}

// Release finishes a press at the event's time at: a release over the
// pressed widget clicks it — unless the widget was disabled between
// press and release, in which case the click dies with the gesture. A
// click on the widget the last one clicked, within the double-click
// window of it by event time, double-clicks a DoubleClicker instead.
func (r *Router) Release(button uint32, p Point, at InputTime) {
	defer r.touchCaret()
	if button != evdev.BTNLeft || r.pressed == nil {
		return
	}
	if pr, ok := r.pressed.(PressSetter); ok {
		pr.SetPressed(false)
	}
	hit := r.Root.HitTest(p)
	if !r.intercepted && hit == r.pressed && IsEnabled(hit) {
		handled := false
		if hit == r.lastClickWidget && at.WithinDoubleClick(r.lastClick) {
			// Only widgets with a double-click behavior consume the
			// second click; everything else treats each release as
			// its own click (two rapid clicks toggle twice).
			if dc, ok := hit.(DoubleClicker); ok {
				dc.DoubleClickAt(p)
				handled = true
			}
		}
		if !handled {
			click(hit, p)
		}
		r.lastClick = at
		r.lastClickWidget = hit
	}
	if pe, ok := r.pressed.(PressEnder); ok {
		pe.PressEnd()
	}
	r.pressed, r.intercepted = nil, false
	r.dragging = false
}

// Leave clears hover state when the pointer leaves the surface.
func (r *Router) Leave() {
	r.pointerIn = false
	if h, ok := r.hover.(HoverSetter); ok {
		h.SetHovered(false)
	}
	r.hover = nil
	r.rechain(nil)
}

// Pressed returns the widget an implicit press is active on, or nil.
func (r *Router) Pressed() Widget { return r.pressed }

// CancelPress drops the active press without a click: a gesture that
// became a data-device drag must not fire the widget on release.
func (r *Router) CancelPress() {
	if pr, ok := r.pressed.(PressSetter); ok {
		pr.SetPressed(false)
	}
	if pe, ok := r.pressed.(PressEnder); ok {
		pe.PressEnd()
	}
	r.pressed, r.intercepted = nil, false
	r.dragging = false
}

// PointerLost ends every pointer-derived state because the pointer
// stopped delivering events: the device went away (wl_seat capability
// loss) or the compositor ended the grab that kept it here. The active
// press is cancelled without a click — its release will never arrive —
// and hover clears, so nothing stays highlighted or half-pressed for a
// device that is gone.
func (r *Router) PointerLost() {
	r.CancelPress()
	r.Leave()
}

// Forget drops every piece of router state that points at w or into
// w's subtree — the widget-removal counterpart of PointerLost. Hover
// clears, so no hover shade or tooltip dwell outlives a removed
// widget; the press is cancelled without a click (its release must
// never click a ghost); the drop target clears, so a drop cannot land
// on detached content; and focus — including a focus on a descendant —
// moves to the next focusable widget in paint order, exactly like
// focusAfter, or nowhere when none follows. Containers fire this
// through the removal hook (SetRemovedHook); descent is decided from
// the parent links the last Arrange recorded, the same bookkeeping
// markSub walks.
func (r *Router) Forget(w Widget) {
	if w == nil {
		return
	}
	if inSubtree(r.hover, w) {
		if h, ok := r.hover.(HoverSetter); ok {
			h.SetHovered(false)
		}
		r.hover = nil
		r.rechain(nil)
	}
	if inSubtree(r.pressed, w) {
		r.CancelPress()
	}
	if inSubtree(r.pixelTarget, w) {
		r.pixelTarget = nil
	}
	if inSubtree(r.gestureTarget, w) {
		r.gestureTarget = nil
	}
	if inSubtree(r.focus, w) {
		// The focus moves on as visible as it was: a pointer-given focus
		// keeps no ring, a keyboard one keeps it.
		visible := false
		if n := nodeOf(r.focus); n != nil {
			visible = n.focusVisible
		}
		setFocusStyle(r.focus, nil, false)
		r.focusLanded(r.focusAfter(w), false)
		setFocusStyle(nil, r.focus, visible)
	}
	if inSubtree(r.dragTarget, w) {
		r.applyDragTarget(nil, false)
		r.dragMime = ""
	}
}

// inSubtree reports whether w sits at or below root along the parent
// links the last Arrange recorded.
func inSubtree(w, root Widget) bool {
	if w == nil || root == nil {
		return false
	}
	for c := w; c != nil; c = parentOf(c) {
		if c == root {
			return true
		}
	}
	return false
}

// dragHandlerAt walks up from the widget at p to the nearest ancestor
// that decides drag acceptance. Hit tests return the deepest widget —
// a label inside a row — so drop targets are found on the parent
// chain, the same way Axis finds the scroll handler.
func (r *Router) dragHandlerAt(p Point) Widget {
	for w := r.Root.HitTest(p); w != nil; w = parentOf(w) {
		if _, ok := w.(DragEnterer); ok {
			return w
		}
	}
	return nil
}

// DragEnter routes a drag entering the tree: find the drop target at
// p, ask it for a decision by mime, and highlight it only when it
// accepted. Returns the accepted mime ("" rejects).
func (r *Router) DragEnter(mimes []string, p Point) string {
	r.dragMimes = mimes
	w := r.dragHandlerAt(p)
	mime := ""
	if d, ok := w.(DragEnterer); ok {
		mime = d.DragEnter(mimes, p)
	}
	r.applyDragTarget(w, mime != "")
	r.dragMime = mime
	return mime
}

// DragHover routes drag movement within the tree. The compositor only
// sends enter on surface changes, so crossing between targets inside
// one surface retargets here, with the mimes from the enter.
func (r *Router) DragHover(p Point) string {
	w := r.dragHandlerAt(p)
	if w != r.dragTarget {
		return r.DragEnter(r.dragMimes, p)
	}
	if h, ok := w.(DragHoverer); ok {
		h.DragHover(p)
	}
	return r.dragMime
}

// DragLeave clears the drop target after the drag left the surface or
// ended without a drop.
func (r *Router) DragLeave() {
	r.applyDragTarget(nil, false)
	r.dragMime = ""
}

// Drop delivers the drop to the current drop target and clears the
// hover state. data carries the payload bytes the app fetched from
// the offer — or through the same-process shortcut.
func (r *Router) Drop(mime string, data []byte, p Point, how Dropped) {
	r.BeginDrop()(mime, data, p, how)
}

// BeginDrop clears the hover state and returns what hands the current
// drop target its payload once the bytes are in: the target stays the
// one under the drop, whatever drags come through while they travel.
// An ActionDropper hears how the drop finished; a Dropper the payload
// alone.
func (r *Router) BeginDrop() func(mime string, data []byte, p Point, how Dropped) {
	w := r.dragTarget
	r.applyDragTarget(nil, false)
	r.dragMime = ""
	return func(mime string, data []byte, p Point, how Dropped) {
		switch d := w.(type) {
		case ActionDropper:
			d.DropAs(mime, data, p, how)
		case Dropper:
			d.Drop(mime, data, p)
		}
	}
}

// DragMime returns the mime the current drop target accepted, empty
// while nothing is accepted; the payload is fetched for it on drop.
func (r *Router) DragMime() string { return r.dragMime }

// DragAction is the current drop target's pick among offered
// (DropActionChooser), ActionNone to leave the choice to the default.
func (r *Router) DragAction(offered transfer.Action) transfer.Action {
	if c, ok := r.dragTarget.(DropActionChooser); ok && r.dragMime != "" {
		return c.DropAction(offered)
	}
	return transfer.ActionNone
}

// applyDragTarget swaps the drop target, clearing the old one's
// highlight and notifying it of the departure; the new one is
// highlighted only when it accepted the drag.
func (r *Router) applyDragTarget(w Widget, accepted bool) {
	if old := r.dragTarget; old != nil {
		if s, ok := old.(DragOverSetter); ok {
			s.SetDragOver(false)
		}
		if l, ok := old.(DragLeaver); ok {
			l.DragLeave()
		}
	}
	r.dragTarget = w
	if w == nil || !accepted {
		return
	}
	if s, ok := w.(DragOverSetter); ok {
		s.SetDragOver(true)
	}
}

// Axis routes vertical scrolling to the hovered widget or the nearest
// ancestor that handles it.

// KeyAction delivers an editing or activation action to the focused
// widget — never to one that went disabled since it took focus; see
// keyboardTarget. An ancestor KeyInterceptor sees the action first
// (GTK's key controller on a parent), and an ancestor FocusNavigator
// may move focus instead.
func (r *Router) KeyAction(a KeyAction, mods Mods) {
	defer r.touchCaret()
	target := r.keyboardTarget()
	if o := contextMenuOpener(target); a == KeyContextMenu && o != nil {
		at := Point{}
		if p, ok := target.(ContextMenuPointer); ok {
			at = p.ContextMenuPoint()
		} else if b, ok := target.(Boundser); ok {
			rect := b.Bounds()
			at = Point{X: rect.X + rect.W/2, Y: rect.Y + rect.H/2}
		}
		o.OpenContextMenu(at)
		return
	}
	for w := target; w != nil; w = parentOf(w) {
		if ic, ok := w.(KeyInterceptor); ok && ic.InterceptKey(target, a, mods) {
			return
		}
		if nav, ok := w.(FocusNavigator); ok {
			if next := nav.NavigateFocus(target, a); next != nil {
				if err := r.SetFocus(next); err != nil {
					panic(fmt.Sprintf("widget: %T.NavigateFocus broke the FocusNavigator contract: %v", nav, err))
				}
				return
			}
		}
	}
	if h, ok := target.(KeyActionHandler); ok {
		h.KeyAction(a, mods)
	}
}

// KeyInterceptor is an ancestor that pre-empts a focused widget's key
// actions (GTK's KeyControllerKeyPressed on a parent). target is the
// focused widget the action was headed for; InterceptKey returns true
// when it consumed the action.
type KeyInterceptor interface {
	InterceptKey(target Widget, a KeyAction, mods Mods) bool
}

// SetFocusOnClick decides whether a press on the widget moves the
// keyboard focus to it (GTK's focus-on-click, on by default): a
// command palette's rows leave it in the search entry.
func (n *node) SetFocusOnClick(on bool) { n.setNoFocusOnClick(!on) }

// ContextMenuOpener is a widget that opens a context menu for itself
// and its descendants: a right click on one of them, a long press, or
// the Menu key (Shift+F10) while one has the focus. at is where the
// menu opens, the pointer or the focused widget's center.
type ContextMenuOpener interface {
	OpenContextMenu(at Point)
}

// ContextMenuPointer is a widget the Menu key opens the context menu of at a
// place of its own, as a caret, instead of its center.
type ContextMenuPointer interface {
	ContextMenuPoint() Point
}

// contextMenuOpener is w's or its nearest ancestor's context menu, nil
// for none.
func contextMenuOpener(w Widget) ContextMenuOpener {
	for ; w != nil; w = parentOf(w) {
		if o, ok := w.(ContextMenuOpener); ok && IsEnabled(w) {
			return o
		}
	}
	return nil
}

// FocusNavigator is an ancestor that moves focus among its own
// focusable descendants on navigation keys: the roving focus of an
// accordion's triggers. NavigateFocus returns the widget to focus for
// action a headed for target, or nil to let the action through.
type FocusNavigator interface {
	NavigateFocus(target Widget, a KeyAction) Widget
}

// SelectedTexter exposes the widget's active selection as it may leave
// the widget: the clipboard's copy and cut, the primary selection.
type SelectedTexter interface {
	// SelectedText returns the selected text and whether a non-empty
	// selection exists that the widget gives out; a masked Entry (a
	// password) gives none.
	SelectedText() (string, bool)
}

// SelectionController holds one selection across the parts a view
// shows, as a document holds one across its rows: a part forwards the
// pointer's press, drag and click to it and reads its selected text
// through it.
type SelectionController interface {
	// SelectPress starts a selection at the pressed point.
	SelectPress(p Point)
	// SelectDrag extends the selection to the dragged point.
	SelectDrag(p Point)
	// SelectClick settles a press without a drag at the clicked point.
	SelectClick(p Point)
	// SelectedText returns the controlled selection's text.
	SelectedText() (string, bool)
}

// RuneAtter maps a point to a rune offset in the text the widget shows,
// for a view selecting across the text its parts show.
type RuneAtter interface {
	// RuneAt returns the rune offset nearest p, clamped to the text.
	RuneAt(p Point) int
}

// TextInserter is an editable text widget that accepts pasted text:
// Insert places s at the caret, replacing any active selection, and
// reports the change through OnChanged. Entry, TextArea and InputOTP
// implement it; primary-selection pastes (middle click) target it.
type TextInserter interface {
	// Insert inserts s at the caret, replacing the selection.
	Insert(s string)
}

// Editable reports whether w takes typed text: what holds the keyboard
// for typing rather than for navigation.
func Editable(w Widget) bool {
	_, ok := w.(TextInserter)
	return ok
}

// Type delivers a typed character to the focused widget, honoring a
// disable-during-focus just like KeyAction.
func (r *Router) Type(ch rune) {
	defer r.touchCaret()
	if h, ok := r.keyboardTarget().(RuneHandler); ok {
		h.InsertRune(ch)
	}
}

// DoubleClicker is invoked on the second click of a double-click; p is
// the release point in root coordinates.
type DoubleClicker interface {
	DoubleClickAt(p Point)
}

// SelectAller clears or sets a full selection on the focused widget.
type SelectAller interface {
	SelectAll()
}

// SelectAll asks the focused widget to select its entire content,
// honoring a disable-during-focus just like KeyAction.
func (r *Router) SelectAll() {
	defer r.touchCaret()
	if s, ok := r.keyboardTarget().(SelectAller); ok {
		s.SelectAll()
	}
}

// Hovered returns the widget currently under the pointer.
func (r *Router) Hovered() Widget { return r.hover }

// Focused returns the widget receiving keyboard input.
func (r *Router) Focused() Widget { return r.focus }

// focusWalker visits the tree in paint order for focus traversal.
func focusWalker(w Widget, fn func(Widget)) {
	walkTree(w, func(w Widget, _ int) { fn(w) })
}

// walkTree visits w and every descendant in paint order (pre-order),
// passing each widget's nesting depth; the root is depth 0. The same
// Children walk focus traversal, the damage collector, and the a11y
// snapshot use. The walk iterates a Children snapshot per container,
// so mutating the tree from the callback sees the pre-mutation set.
func walkTree(w Widget, fn func(Widget, int)) {
	withKidStack(func(s *kidStack) { walkBelow(s, w, 0, fn) })
}

func walkBelow(s *kidStack, w Widget, depth int, fn func(Widget, int)) {
	if w == nil {
		return
	}
	fn(w, depth)
	s.each(func(kids []Widget) []Widget { return appendKids(w, kids) }, func(k Widget) {
		walkBelow(s, k, depth+1, fn)
	})
}

// ErrNotFocusable is SetFocus refusing a widget that cannot take
// focus: it has no KeyActionHandler, opted out, or is disabled or
// hidden.
var ErrNotFocusable = errors.New("widget: not focusable")

// ErrNotInTree is SetFocus refusing a widget outside the router's tree.
var ErrNotInTree = errors.New("widget: not in the focused tree")

// SetFocus moves keyboard focus to w, the programmatic counterpart of
// clicking it: a search entry that should take typing the moment its
// surface maps is focused this way. A w that cannot take focus fails
// with ErrNotFocusable and one outside this router's tree with
// ErrNotInTree, leaving focus where it was; nil clears focus.
func (r *Router) SetFocus(w Widget) error { return r.setFocus(w, false) }

// ClearFocus leaves no widget focused.
func (r *Router) ClearFocus() {
	setFocusStyle(r.focus, nil, false)
	r.focusLanded(nil, false)
}

// HeldFocus is a focus HoldFocus set aside: the widget that had it and
// whether it showed its ring.
type HeldFocus struct {
	widget Widget
	ringed bool
}

// HoldFocus leaves no widget focused, for what covers the tree to take
// the keys, and returns the focus there was for ReturnFocus.
func (r *Router) HoldFocus() HeldFocus {
	held := HeldFocus{widget: r.focus, ringed: FocusVisible(r.focus)}
	r.ClearFocus()
	return held
}

// ReturnFocus gives a held focus back with the ring it showed. A widget
// that can take none by now leaves none focused.
func (r *Router) ReturnFocus(held HeldFocus) {
	if err := r.setFocus(held.widget, held.ringed); err != nil {
		r.ClearFocus()
	}
}

// SetFocusLike moves keyboard focus to w as SetFocus does, showing its
// ring (:focus-visible) when from shows one: focus a program moves on
// from a keyboard-focused widget stays keyboard focus, as browsers
// decide :focus-visible, so a popover opened from a ringed button
// rings its first control at once.
func (r *Router) SetFocusLike(w, from Widget) error {
	return r.setFocus(w, FocusVisible(from))
}

func (r *Router) setFocus(w Widget, visible bool) error {
	if w == nil {
		r.ClearFocus()
		return nil
	}
	if !isFocusable(w) {
		return fmt.Errorf("widget: focus %T: %w", w, ErrNotFocusable)
	}
	if !inTree(r.Root, w) {
		return fmt.Errorf("widget: focus %T: %w", w, ErrNotInTree)
	}
	setFocusStyle(r.focus, w, visible)
	r.focusLanded(w, false)
	return nil
}

// focusLanded makes w the focused widget and marks the move, a step
// when Tab traversal made it: the router is the one writer of r.focus,
// so the marks stay in step with the focus by construction, and a
// caller can tell the traversal it made itself from the focus a
// widget's action moved on its own (FocusMark).
func (r *Router) focusLanded(w Widget, step bool) {
	if w != r.focus {
		MarkA11yChanged()
		r.marks.moves++
		if step {
			r.marks.steps++
		}
	}
	r.focus = w
}

// FocusMark reports how far this router's focus has moved: moves
// counts the focus changes, steps those Tab traversal (FocusNext,
// FocusPrev) made. Read before and after dispatching one key, the two
// tell the caller's own traversal from a focus the key's action
// moved, such as an activation that hands the keyboard to the widget
// it opened.
func (r *Router) FocusMark() (moves, steps uint64) { return r.marks.moves, r.marks.steps }

// inTree reports whether w is root or sits below it in paint order.
func inTree(root, w Widget) bool {
	found := false
	focusWalker(root, func(x Widget) {
		if x == w {
			found = true
		}
	})
	return found
}

// Tab routes a Tab press in dir: a focused TabTrapper takes it first,
// and when it declines the focus moves one Tab stop in dir.
func (r *Router) Tab(dir FocusDirection) {
	if tt, ok := r.focus.(TabTrapper); ok && tt.TrapTab(dir) {
		return
	}
	r.focusStep(dir)
}

// FocusNext moves focus to the next focusable widget in paint order,
// wrapping around; with no focus it takes the first.
func (r *Router) FocusNext() { r.focusStep(FocusForward) }

// FocusPrev moves focus to the previous focusable widget.
func (r *Router) FocusPrev() { r.focusStep(FocusBackward) }

// focusStep lands on the Tab stop after the focus in paint order, or
// before it backward, wrapping around, counting from the widget the
// focus stands for (tabAnchor). Disabled and hidden widgets never join
// the order, so Tab cannot land on one; a focus that went unfocusable
// since it was set moves to the next focusable first.
func (r *Router) focusStep(dir FocusDirection) {
	r.dropUnfocusable()
	next := tabStopsAround(r.focusScope(), tabAnchor(r.focus)).step(int(dir))
	if next == nil {
		return
	}
	setFocusStyle(r.focus, next, true)
	r.focusLanded(next, true)
	// Keyboard focus scrolls into view (GtkViewport scroll-to-focus).
	RevealRect(r.focus, boundsOf(r.focus))
}

// touchCaret restarts the focused field's caret blink: every input it
// takes (a key, typed text, a press or a drag) shows the caret solid
// again, as GTK's does.
func (r *Router) touchCaret() {
	if b, ok := r.focus.(CaretBlinker); ok {
		b.RestartBlink()
	}
}

// focusGroup is a widget whose focusable descendants are one Tab stop
// with it: a List keeps the keyboard on its rows and moves it with the
// arrows, so Tab passes its rows by, as GTK's list views do.
type focusGroup interface{ focusGroup() }

// groupOf is the outermost focus group above w, nil when none is.
func groupOf(w Widget) Widget {
	var g Widget
	for p := parentOf(w); p != nil; p = parentOf(p) {
		if _, ok := p.(focusGroup); ok {
			g = p
		}
	}
	return g
}

// tabAnchor is the widget Tab counts from while w holds the focus: the
// outermost focus group above w, else the widget w stands for
// (tabStandIn), else w. One that is no stop steps from where it sits
// in paint order.
func tabAnchor(w Widget) Widget {
	if g := groupOf(w); g != nil {
		return g
	}
	if s := tabStandIn(w); s != nil {
		return s
	}
	return w
}

// tabStop reports whether Tab lands on w: focusable, not passed by
// (skipsTab), and not inside a focus group, which is its rows' one stop.
func tabStop(w Widget) bool { return isFocusable(w) && !skipsTab(w) && groupOf(w) == nil }

// tabWalk is the Tab stops of a tree in paint order (tabStop) and
// where anchor sits among them: before is how many stops precede it,
// isStop whether it is one itself.
type tabWalk struct {
	s      *kidStack
	anchor Widget
	stops  []Widget
	before int
	found  bool
	isStop bool
}

// tabStopsAround walks scope's tree for its Tab stops and anchor's
// place among them. A hidden or disabled container hides or disables
// its whole subtree, so the walk skips one without visiting it, and
// each widget is tested once rather than with all its ancestors, and
// only when it could be a stop or holds children.
func tabStopsAround(scope, anchor Widget) tabWalk {
	t := tabWalk{anchor: anchor}
	if p := parentOf(scope); p != nil && (!IsEnabled(p) || !IsVisible(p)) {
		return t
	}
	withKidStack(func(s *kidStack) {
		t.s = s
		t.visit(scope, groupOf(scope) != nil)
		t.s = nil
	})
	return t
}

func (t *tabWalk) visit(w Widget, inGroup bool) {
	checked, open := false, false
	passes := func() bool {
		if !checked {
			checked, open = true, ownEnabled(w) && ownVisible(w)
		}
		return open
	}
	stop := !inGroup && takesFocus(w) && !skipsTab(w) && passes() && shown(w)
	if w == t.anchor {
		t.before, t.found, t.isStop = len(t.stops), true, stop
	}
	if stop {
		t.stops = append(t.stops, w)
	}
	_, group := w.(focusGroup)
	t.s.each(func(kids []Widget) []Widget { return appendKids(w, kids) }, func(k Widget) {
		if passes() {
			t.visit(k, inGroup || group)
		}
	})
}

// step is the stop Tab reaches from the anchor, Shift+Tab for a
// negative dir, wrapping around: from no anchor in the tree, the first
// stop or the last. Nil when the tree has no stop.
func (t tabWalk) step(dir int) Widget {
	n := len(t.stops)
	if n == 0 {
		return nil
	}
	var idx int
	switch {
	case !t.found && dir < 0:
		idx = n - 1
	case !t.found:
		idx = 0
	case dir < 0:
		idx = t.before - 1
	case t.isStop:
		idx = t.before + 1
	default:
		idx = t.before
	}
	return t.stops[(idx+n)%n]
}

// FocusTrapper is a widget that can hold Tab traversal inside a part
// of itself: a modal sheet over the content. FocusTrap returns that
// part while it traps, nil otherwise.
type FocusTrapper interface {
	FocusTrap() Widget
}

// focusScope is the subtree Tab traverses: the last active trap in
// paint order - the topmost - or the whole tree.
func (r *Router) focusScope() Widget {
	scope := r.Root
	focusWalker(r.Root, func(w Widget) {
		if ft, ok := w.(FocusTrapper); ok {
			if trap := ft.FocusTrap(); trap != nil {
				scope = trap
			}
		}
	})
	return scope
}

// dropUnfocusable moves focus off a widget that stopped accepting it
// since it took it (disabled or hidden, directly or through a
// container): focus falls to the next focusable widget in paint order,
// or nowhere when there is none. Delivery paths (KeyAction, Type,
// SelectAll) and traversal (focusStep) call it before touching
// r.focus, so keys are never fed into a dead control.
func (r *Router) dropUnfocusable() {
	if r.focus == nil || isFocusable(r.focus) {
		return
	}
	next := r.focusAfter(r.focus)
	setFocusStyle(r.focus, next, true)
	r.focusLanded(next, false)
}

// focusAfter returns the first focusable widget after skip
// in paint order (wrapping), or nil when traversal has nowhere to go.
// Nothing at or below skip qualifies — a container detached from the
// tree takes its whole subtree out of the traversal order.
func (r *Router) focusAfter(skip Widget) Widget {
	var order []Widget
	focusWalker(r.Root, func(w Widget) { order = append(order, w) })
	start := 0
	for i, w := range order {
		if w == skip {
			start = i + 1
			break
		}
	}
	for i := range order {
		w := order[(start+i)%len(order)]
		if tabStop(w) && !inSubtree(w, skip) {
			return w
		}
	}
	return nil
}

// keyboardTarget returns the widget keyboard input should reach,
// dropping a focus that went disabled or hidden since it was set.
func (r *Router) keyboardTarget() Widget {
	r.dropUnfocusable()
	return r.focus
}

// Boundser exposes a widget's arranged rect; the app draws the focus
// ring around whatever widget.Boundser the router focuses.
type Boundser interface {
	Bounds() render.Rect
}

// click routes a release that clicks hit at p: to hit's own click when
// it is a Clicker that takes it, else to the nearest SetOnClickWithin
// hook above it.
func click(hit Widget, p Point) {
	c, within := clickTarget(hit, p)
	if c != nil {
		c.ClickAt(p)
		return
	}
	if within != nil {
		within()
	}
}

// clickTarget is what a release that hits w at p clicks: w itself when
// it is a Clicker that takes the click, else the nearest
// SetOnClickWithin hook above it; both nil when the click reaches
// nothing.
func clickTarget(w Widget, p Point) (Clicker, func()) {
	if c, ok := w.(Clicker); ok && takesClickAt(w, p) {
		return c, nil
	}
	return nil, clickWithinOf(w)
}

func takesClickAt(w Widget, p Point) bool {
	d, ok := w.(ClickDecliner)
	return !ok || d.TakesClickAt(p)
}

// clickWithinOf is the nearest SetOnClickWithin hook at or above w, nil
// when no enabled ancestor registered one. A clicking widget on the way
// up stops the walk: its own click is the one that counts, so a label
// inside a button never bubbles past the button.
func clickWithinOf(w Widget) func() {
	for at := w; at != nil; at = parentOf(at) {
		if at != w {
			if _, ok := at.(Clicker); ok {
				return nil
			}
		}
		if fn := ownClickWithin(at); fn != nil {
			if !IsEnabled(at) {
				return nil
			}
			return fn
		}
	}
	return nil
}

// ownClickWithin is the SetOnClickWithin hook w itself registered, nil
// when it has none.
func ownClickWithin(w Widget) func() {
	cw, ok := w.(interface{ clickWithin() func() })
	if !ok {
		return nil
	}
	return cw.clickWithin()
}

// FocusVisible reports whether w holds a focus that should show
// (:focus-visible): one that arrived by keyboard traversal, or by
// SetFocusLike from a ringed widget, not by a pointer press or SetFocus.
func FocusVisible(w Widget) bool {
	n := nodeOf(w)
	return n != nil && n.focused && n.focusVisible
}
