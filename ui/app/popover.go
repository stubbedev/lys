package app

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/third_party/wayland/xdg"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/popup"
	"github.com/stubbedev/lys/ui/internal/repaint"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Gravity is the side of its anchor a popover opens on.
type Gravity = popup.Gravity

// Popover gravities; the compositor flips to the opposite side when
// there is no room on the asked-for one.
const (
	GravityBottom = popup.GravityBottom
	GravityTop    = popup.GravityTop
	GravityRight  = popup.GravityRight
	GravityLeft   = popup.GravityLeft
)

// PopoverAlign is where a popover sits along its anchor across the
// side it opens on.
type PopoverAlign = popup.Align

// Popover alignments.
const (
	// PopoverCentered centres the popover on its anchor.
	PopoverCentered = popup.AlignCenter
	// PopoverStart lines the card's start edge up with the anchor's,
	// as a dropdown's list hangs under its face.
	PopoverStart = popup.AlignStart
	// PopoverEnd lines the card's end edge up with the anchor's.
	PopoverEnd = popup.AlignEnd
)

// PopoverConfig declares a popover anchored to a widget.
type PopoverConfig struct {
	// Anchor is the widget to open beside; its Bounds must be current
	// (any arranged widget qualifies). AnchorAt and AnchorRect anchor
	// to a point or a rect instead - a context menu at the pointer.
	Anchor widget.Boundser
	// Gravity picks the side; zero opens below the anchor.
	Gravity Gravity
	// Gap is the distance between the anchor and the popover, kept
	// on whichever side the compositor places it.
	Gap int
	// Align is where the card sits along the anchor across Gravity's
	// side; zero centres it.
	Align PopoverAlign
	// Content is the popover's widget tree (a Menu is the common
	// case), the card the stylesheet's `popover` element styles. A
	// Revealer around the card is the card's own motion (OwnMotion):
	// its child is the card, so the card's whole look - fill, border
	// and shadow - moves with the transition. In a popover that enters
	// or exits in motion, a card that sets no layout motion of its own
	// gets a smooth one, so when it grows while open the popover springs
	// to the new size: the surface grows at once, the visible box
	// follows. In an instant one it takes the new size at once.
	Content widget.Widget
	// OnClosed runs exactly once when the popover goes away, whatever
	// the cause.
	OnClosed func()
	// Focus, when set, is the widget inside Content that takes keyboard
	// focus as the popover opens (a form's first Entry, as GTK focuses
	// a popover's first input): typing then reaches it without a click.
	// It shows its focus ring when the anchor shows one, so a popover
	// opened from the keyboard is still walked by keyboard.
	Focus widget.Widget
	// Parent, when set, nests the popover under that open popover (an
	// xdg_popup child of its surface, GTK's nested PopoverMenu): Anchor
	// is a widget inside the parent, the host argument is ignored, and
	// the popover closes with its parent. A parent holds one child at a
	// time: opening another closes the one before.
	Parent *Popover
	// Dismissal is how a click elsewhere treats the popover. A nested
	// popover grabs exactly when its parent does.
	Dismissal PopoverDismissal
	// Exit, when set, plays the popover's way out whatever closes it
	// (Esc, a click away, Dismiss): its input and keyboard go at once,
	// and the surface stays up until Exit calls done. A popover closed
	// before its first frame closes at once, without Exit. Nil closes
	// through the popup's own exit tween.
	Exit func(done func())
	// OwnMotion is a popover whose content plays its own enter and exit
	// (Exit), so the toolkit adds none, whatever SetPopoverMotion says:
	// the surface maps at rest and closes at once. Content must be a
	// Revealer around the card, so the card moves whole. Like every
	// popover's content motion, it starts with the first frame the
	// popover commits, after any wait for its icons.
	OwnMotion bool
	// MaxWidth and MaxHeight cap the content when measured, in place
	// of the default ceiling, the largest output's size - a list held
	// shorter than the output; a wide one wrapping its text. Zero keeps
	// the default.
	MaxWidth, MaxHeight int
	// BackgroundBlur asks the compositor to blur what is behind the
	// popover's content, its translucent background showing the desktop
	// behind it, which a backdrop-filter in the content cannot see. Where
	// no blur is in effect Content carries the blur-unavailable class, so
	// its style can turn opaque; the region and class are out by the
	// popover's first paint.
	BackgroundBlur bool
	// Resize, when set, lets the user resize the popover by its free
	// edge; nil keeps it at its content's size.
	Resize *PopoverResize
	// joined lays the card's edge against the anchor's whichever side of
	// it the popover opens on, left or right (joinedAnchor): a submenu
	// beside its parent menu's card.
	joined bool
	// styledBy is the anchor whose widget the card styles under, Anchor
	// where nil: a submenu takes its look from what its root menu opened
	// from.
	styledBy widget.Boundser
}

// PopoverDismissal is how a popover treats a click elsewhere, and with
// it who holds the keyboard while it is open.
type PopoverDismissal uint8

const (
	// PopoverGrabs takes the seat grab: a click elsewhere closes the
	// popover, which holds the keyboard until it closes. For menus.
	PopoverGrabs PopoverDismissal = iota
	// PopoverClickAway closes on a click elsewhere with no seat grab:
	// keys stay with the focused window, and a press into the popover
	// takes them only when it focuses an input (widget.Editable) and
	// gives them back when it focuses anything else; Focus naming a
	// widget takes them from the start. Esc reaches
	// it while it holds them, and beside them on a compositor offering
	// lys_escape_v1 (lys-wm). It needs layer shell and wp_viewporter.
	PopoverClickAway
	// PopoverSticky is GTK's autohide=false: no seat grab, and only
	// Dismiss closes it (a re-click on its button, a click in its own
	// empty area).
	PopoverSticky
	// PopoverPassive is a tooltip's way: no seat grab, no click catcher
	// and never the keyboard, so a click elsewhere reaches its target and
	// the focused window keeps its keys. Only Dismiss closes it (the
	// pointer leaving, a timeout); its own content still takes the
	// pointer. For hover previews; it takes no Focus.
	PopoverPassive
)

// autohides reports whether a press anywhere else closes the popover.
func (d PopoverDismissal) autohides() bool { return d == PopoverGrabs || d == PopoverClickAway }

// popoverKeyboard is the keyboard mode a bar-style host holds as a root
// popover opens: exclusive when the popover must have the keys from the
// start (a grab's Esc and menus, a Focus widget, sticky or not: an
// on-demand layer gets the keys only at a click into it on lys-wm), on
// demand when sticky, and none for a click-away popover: a compositor
// may focus an on-demand layer the moment it asks (sway does), so that
// one asks at the press. A passive popover never holds it.
func popoverKeyboard(cfg PopoverConfig) KeyboardMode {
	switch {
	case cfg.Dismissal == PopoverPassive:
		return KeyboardNone
	case cfg.Focus != nil, cfg.Dismissal == PopoverGrabs:
		return KeyboardExclusive
	case cfg.Dismissal == PopoverSticky:
		return KeyboardOnDemand
	}
	return KeyboardNone
}

// focusKeys is the keyboard a popover holds after SetFocus moved its
// focus to focused, and whether it changes: an input holds the keys, so
// a form shown in it takes typing wherever the pointer is; no focus
// gives them back to rest, the mode the popover holds with nothing to
// type into; any other widget leaves them as they are, so focus moved
// along a keyboard walk keeps the keys.
func focusKeys(focused widget.Widget, rest KeyboardMode) (KeyboardMode, bool) {
	switch {
	case widget.Editable(focused):
		return KeyboardExclusive, true
	case focused == nil:
		return rest, true
	}
	return 0, false
}

// clickAwayKeys is the keyboard a click-away popover holds after a
// press into it: the keys while the press left an input focused, so it
// takes typing, and none otherwise, so the focused window keeps them.
func clickAwayKeys(focused widget.Widget) KeyboardMode {
	if widget.Editable(focused) {
		return KeyboardExclusive
	}
	return KeyboardNone
}

// AnchorAt is an anchor at a point in the host's coordinates - a
// context menu at the pointer, a popover over a canvas position.
func AnchorAt(x, y int) widget.Boundser { return AnchorRect(render.Rect{X: x, Y: y, W: 1, H: 1}) }

// AnchorRect is an anchor on a rect in the host's coordinates - a
// text range, a cell of a custom-drawn grid.
func AnchorRect(r render.Rect) widget.Boundser { return rectAnchor(r) }

// rectAnchor is a fixed rect standing in for an anchor widget.
type rectAnchor render.Rect

func (r rectAnchor) Bounds() render.Rect { return render.Rect(r) }

// Popover is a widget-anchored transient popup. It closes on a click
// away (PopoverDismissal), Esc, or Dismiss; OnClosed fires exactly once.
type Popover struct {
	mu      sync.Mutex
	closed  bool
	closeFn func()
	// focus moves the open popover's keyboard focus (loop only).
	focus func(w widget.Widget) error
	// keyRoot holds the content and its ceilings (loop only).
	keyRoot *popoverKeyRoot

	// host is the window the popover (or its root) opened over, pop its
	// surface, teardown its no-tween close; parent and children link a
	// nested chain (loop only).
	host     Host
	frac     uint32
	pop      *popup.Popup
	teardown func()
	parent   *Popover
	children []*Popover
	// autohide closes the popover on a press anywhere else, the parent
	// window included (PopoverDismissal.autohides).
	autohide bool
	// noGrab is a popover without the seat grab: keys reach it only
	// while the compositor focuses its surfaces or its host's.
	noGrab bool
	// exiting is an Exit under way; away is the root's click catchers;
	// takeKeys settles a click-away chain's keyboard after a press into
	// it: held while the press left an input focused, given back to the
	// focused window otherwise; nil where it has nothing to take (loop
	// only).
	exiting  bool
	away     *clickAway
	takeKeys func(focused widget.Widget)
	// settleKeys settles the chain's keyboard after SetFocus (focusKeys);
	// nil where the host's keyboard is not the popover's to hold (loop
	// only).
	settleKeys func(focused widget.Widget)
	// passive is a passive chain, which never takes the keyboard.
	passive bool
	// resizing is a resize drag under way in the chain, which holds its
	// auto-hide off (root only, loop only).
	resizing bool
}

// Parent is the popover this one is nested under, nil for a root.
func (p *Popover) Parent() *Popover { return p.parent }

// Child is the open popover nested under this one, nil without one.
func (p *Popover) Child() *Popover {
	if p == nil || len(p.children) == 0 {
		return nil
	}
	return p.children[len(p.children)-1]
}

// Root is the outermost popover of the chain.
func (p *Popover) Root() *Popover {
	for p != nil && p.parent != nil {
		p = p.parent
	}
	return p
}

// closeChildren tears every nested popover down on the spot, deepest
// first through each one's own close: a child surface must be gone
// before its parent's (xdg_popup's topmost rule), and an exit tween
// would outlive the parent's.
func (p *Popover) closeChildren() {
	for len(p.children) > 0 {
		child := p.children[len(p.children)-1]
		p.children = p.children[:len(p.children)-1]
		if child.teardown != nil {
			child.teardown()
		}
	}
}

// settle is a popover's close bookkeeping, whatever closed it: the
// first call flips it closed, closes what nests under it, and leaves
// its parent's list, reporting true; later calls report false.
func (p *Popover) settle() bool {
	if !p.markClosed() {
		return false
	}
	widget.MarkA11yChanged()
	p.closeChildren()
	if p.parent != nil {
		p.parent.dropChild(p)
	}
	return true
}

// dropChild forgets a child that closed on its own.
func (p *Popover) dropChild(child *Popover) {
	p.children = slices.DeleteFunc(p.children, func(c *Popover) bool { return c == child })
}

// SetFocus moves keyboard focus to w inside the open popover - a form
// that appears in it takes typing at once (GTK's grab_focus), its layer
// holding the keys from the focused window wherever the pointer is.
// Nil clears focus and gives the keys back to what the popover holds
// with nothing focused; any other widget leaves the keyboard as it is.
// It fails as widget.Router.SetFocus does, with ErrClosed once the
// popover is gone, and for an input in a passive popover, which never
// takes the keyboard. Loop goroutine only.
func (p *Popover) SetFocus(w widget.Widget) error {
	if p == nil || p.focus == nil || p.Closed() {
		return fmt.Errorf("app: focus %T: %w", w, ErrClosed)
	}
	if p.passive && widget.Editable(w) {
		return fmt.Errorf("app: focus %T: a passive popover never takes the keyboard", w)
	}
	if err := p.focus(w); err != nil {
		return err
	}
	if p.settleKeys != nil {
		p.settleKeys(w)
	}
	return nil
}

// SetMaxSize caps the open popover's content at size in the stead of its
// MaxWidth and MaxHeight, zero as in those, and fits the popover to what
// the content takes within it. It does nothing to a closed one. Loop
// goroutine only.
func (p *Popover) SetMaxSize(size widget.Size) {
	if p == nil || p.keyRoot == nil || p.Closed() || size == (widget.Size{W: p.keyRoot.maxW, H: p.keyRoot.maxH}) {
		return
	}
	p.keyRoot.setCeiling(size)
}

// Dismiss closes the popover programmatically, through its Exit if it
// has one; OnClosed still fires exactly once.
func (p *Popover) Dismiss() {
	if p != nil && p.closeFn != nil {
		p.closeFn()
	}
}

// Close closes the popover at once, skipping any exit: its content is
// needed elsewhere this instant. OnClosed still fires exactly once.
func (p *Popover) Close() {
	if p != nil && p.teardown != nil {
		p.teardown()
	}
}

// taking reports whether the popover still takes input: open, and not
// on its way out.
func (p *Popover) taking() bool { return !p.Closed() && !p.exiting }

// hasKeys reports whether the popover takes the keys while the compositor
// focuses the surface focus.
func (p *Popover) hasKeys(focus *wl.Surface) bool {
	return !p.noGrab || !p.passive && p.holdsFocus(focus)
}

// holdsFocus reports whether s, the compositor's keyboard focus, is one
// of the popover's surfaces or its chain's host. A compositor may focus
// either after a click into a popup of an on-demand layer.
func (p *Popover) holdsFocus(s *wl.Surface) bool {
	if s == nil {
		return false
	}
	for q := p; q != nil; q = q.parent {
		if q.pop != nil && q.pop.HostSurface() == s {
			return true
		}
		if q.parent == nil && q.host != nil && q.host.HostSurface() == s {
			return true
		}
	}
	return false
}

// dismissAway closes the popover for a press elsewhere, unless a
// resize drag holds it.
func (p *Popover) dismissAway() {
	if p.Root().resizing {
		return
	}
	p.Dismiss()
}

// dropCatchers ends the click-away catchers, if any.
func (p *Popover) dropCatchers() {
	if p.away != nil {
		p.away.close()
	}
}

// Reveal is how far the popover has entered: 0 until its first frame,
// 1 at rest, between while its enter plays
// (SetPopoverMotion). Loop goroutine only.
func (p *Popover) Reveal() float64 { return p.pop.Reveal() }

// Closed reports whether the popover has gone away.
func (p *Popover) Closed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

// markClosed flips the closed flag and reports whether this call is
// the first, so OnClosed hooks fire exactly once.
func (p *Popover) markClosed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	p.closed = true
	return true
}

// popoverRegistry tracks the one open popover per host; opening a new
// one on the same host re-anchors by closing the previous. Hosts are
// keyed by their surface, so an *app.Window and the raw host it wraps
// name the same entry.
type popoverRegistry struct {
	open map[*wl.Surface]*Popover
}

// openOrReplace registers p for host and returns the popover it
// replaced, if any; the caller closes it.
func (r *popoverRegistry) openOrReplace(h Host, p *Popover) *Popover {
	if r.open == nil {
		r.open = make(map[*wl.Surface]*Popover)
	}
	prev := r.open[h.HostSurface()]
	r.open[h.HostSurface()] = p
	return prev
}

// get returns the popover registered for host, nil without one.
func (r *popoverRegistry) get(h Host) *Popover { return r.open[h.HostSurface()] }

// dismissAutohide closes the autohide popover open over host, if any,
// and reports whether it did. Compositors deliver a press on the
// popover's own client through the popup grab without a popup_done
// (sway does), so the parent window's press path closes it here: the
// press is the click away, and it goes nowhere else.
func (a *Application) dismissAutohide(h Host) bool {
	p := a.popovers.get(h)
	if p == nil || !p.autohide || !p.taking() || p.Root().resizing {
		return false
	}
	p.Dismiss()
	return true
}

// take removes and returns the popover registered for host.
func (r *popoverRegistry) take(h Host) *Popover {
	p := r.open[h.HostSurface()]
	delete(r.open, h.HostSurface())
	return p
}

// popoverKeyRoot wraps popover content with Esc dismissal and the
// raw-key routes a popup owes: Alt-letter presses activate the
// content's mnemonics first (an open menu owns its Alt-letters), then
// application-wide accelerators fire from the very table the main
// routeKey path uses — so a combo fires exactly once whichever path
// sees it, and the two can never disagree.
type popoverKeyRoot struct {
	widget.Nodeless
	onDismiss func()
	content   widget.Widget
	// maxW and maxH cap the content at (re)fit: the open's ceilings
	// (popoverCeiling; zero is the default), then the size a resize
	// drag asked for, or what SetMaxSize gives.
	maxW, maxH int
	// fireAccel fires the application's accelerators for one raw key,
	// reporting whether one fired.
	fireAccel func(sym xkb.Keysym, mods wlsession.Mods) bool
	// outputs is the session's outputs, the largest of which bounds the
	// content where maxW and maxH do not.
	outputs func() []*wlsession.Output
	// bounds is the surface's content area; contentRect is where the
	// content was last arranged in it, margin what the content keeps
	// around its card there, and shown where the card showed.
	bounds      render.Rect
	contentRect render.Rect
	margin      render.Insets
	shown       render.Rect
	// grip is a resizable popover's edge handle; nil for one that is not.
	grip *popoverGrip
	// placement is where the surface stands by its anchor, as the last
	// pass read it: a surface larger than the content shows it where a
	// surface of its own size would.
	placement popup.Placement
}

// Measure measures the content as its container would, so the
// content's own size request (GtkPopover's width and height requests)
// floors the popover.
func (r *popoverKeyRoot) Measure(axis widget.Axis, forSize int) widget.Sizes {
	return widget.MeasureAsChild(r.content, axis, forSize)
}

// ceiling is the largest size the content takes.
func (r *popoverKeyRoot) ceiling() widget.Size {
	return popoverCeiling(r.outputs(), r.maxW, r.maxH)
}

// setCeiling caps the content at size and has it laid out within it.
func (r *popoverKeyRoot) setCeiling(size widget.Size) {
	r.maxW, r.maxH = size.W, size.H
	if l, ok := r.content.(interface{ InvalidateLayout() }); ok {
		l.InvalidateLayout()
	}
}

// contentSize is the size the popover's content takes within its ceiling:
// what its surface is fitted to.
func (r *popoverKeyRoot) contentSize() widget.Size { return widget.SizeWithin(r, r.ceiling()) }

// settledSize is the size the content takes in the surface as it is: its
// contentSize where that fits, and what it makes of the room there is
// where it does not.
func (r *popoverKeyRoot) settledSize() widget.Size {
	hi := r.ceiling()
	size := widget.SizeWithin(r, widget.Size{W: min(r.bounds.W, hi.W), H: min(r.bounds.H, hi.H)})
	return widget.Size{W: min(r.bounds.W, size.W), H: min(r.bounds.H, size.H)}
}

// Arrange lays the content out at the size it settles at, in the place a
// surface of that size would have, which is the whole surface unless the
// popover holds one larger than the content (fitContent).
func (r *popoverKeyRoot) Arrange(rect render.Rect) {
	r.bounds = rect
	r.contentRect = r.stand(r.settledSize())
	widget.ArrangeAsChild(r.content, r.contentRect)
	card, ok := popoverCard(r.content).(paintingCard)
	if !ok {
		return
	}
	at := card.Bounds()
	r.margin = render.Insets{
		Top: at.Y - r.contentRect.Y, Left: at.X - r.contentRect.X,
		Bottom: r.contentRect.Y + r.contentRect.H - at.Y - at.H, Right: r.contentRect.X + r.contentRect.W - at.X - at.W,
	}
	was := r.shown
	r.shown = widget.ShownRect(card)
	if r.shown != was && r.shown != at {
		card.InvalidateRect(was.Union(r.shown))
	}
}

// paintingCard is a card whose layout motion the surface can move under
// it, which owes the repaint its own layout does not see.
type paintingCard interface {
	widget.Widget
	Bounds() render.Rect
	InvalidateRect(r render.Rect)
}

// stand is where content of size stands in the surface: by the anchor, or
// against the edges a resize holds.
func (r *popoverKeyRoot) stand(size widget.Size) render.Rect {
	if r.grip.holds() {
		return r.grip.align(r.bounds, size)
	}
	return r.placement.Within(r.bounds, size)
}

// PlaceShown keeps the card by the anchor while its layout motion takes it
// from one size to the next.
func (r *popoverKeyRoot) PlaceShown(size widget.Size) render.Rect {
	whole := r.margin.Grow(render.Rect{W: size.W, H: size.H})
	return r.margin.Shrink(r.stand(widget.Size{W: min(r.bounds.W, whole.W), H: min(r.bounds.H, whole.H)}))
}

// springing reports whether the card's layout motion still carries it to
// the size the content settles at.
func (r *popoverKeyRoot) springing() bool {
	shown, ok := widget.LayoutShownSize(popoverCard(r.content))
	if !ok {
		return false
	}
	whole := r.margin.Grow(render.Rect{W: shown.W, H: shown.H})
	return widget.Size{W: whole.W, H: whole.H} != r.settledSize()
}

func (r *popoverKeyRoot) Paint(cv *render.Canvas) { widget.PaintChild(cv, r.content) }

// ShownRect reports the card's shown rect, so the popup's plate and
// shadow follow the card through a layout motion.
func (r *popoverKeyRoot) ShownRect() render.Rect { return widget.ShownRect(popoverCard(r.content)) }

// BackdropRegion is the content's, the surface's blur shape at rest.
func (r *popoverKeyRoot) BackdropRegion() []render.Rect { return widget.BackdropRegion(r.content) }

// Children exposes the content to the tree walks (damage, focus).
func (r *popoverKeyRoot) Children() []widget.Widget { return r.AppendChildren(nil) }

// AppendChildren appends the children onto buf, the buffered tree walks' form.
func (r *popoverKeyRoot) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, r.content)
}

// HitTest is the content's own hit, so the widget under the pointer
// (a button, an entry) takes the press, and the root itself off the
// content.
func (r *popoverKeyRoot) HitTest(p widget.Point) widget.Widget {
	if r.grip != nil && r.grip.hit(p) {
		return r.grip
	}
	if hit := r.content.HitTest(p); hit != nil {
		return hit
	}
	return r
}

func (r *popoverKeyRoot) KeyAction(a widget.KeyAction, mods widget.Mods) {
	if a == widget.KeyDismiss {
		r.onDismiss()
		return
	}
	if h, ok := r.content.(widget.KeyActionHandler); ok {
		h.KeyAction(a, mods)
	}
}

// RawKey implements widget.RawKeyHandler: the popover's mnemonics and
// accelerators, in that order.
func (r *popoverKeyRoot) RawKey(code uint32, mods widget.Mods, sym xkb.Keysym) bool {
	if mods&widget.ModAlt != 0 && mods&widget.ModCtrl == 0 {
		if widget.ActivateMnemonic(r.content, sym) {
			return true
		}
	}
	return r.fireAccel != nil && r.fireAccel(sym, wlsession.Mods(mods))
}

// LayerSurfacer is implemented by layer-shell hosts so popovers can
// parent to the layer surface, which has no xdg_surface of its own.
type LayerSurfacer interface {
	// LayerPopupSurface returns the layer surface popups attach to.
	LayerPopupSurface() *wlr.ZwlrLayerSurfaceV1
}

// popoverCard is the card of a popover's content: the child of a
// Revealer the content plays its own motion through, else the content
// itself.
func popoverCard(content widget.Widget) widget.Widget {
	if r, ok := content.(*widget.Revealer); ok && r.Child() != nil {
		return r.Child()
	}
	return content
}

// styleAnchorOf is the widget that what opens from anchor over host styles
// under: that of anchor, and the root of the window for a place that is no
// widget, as a word of a text, so the sheets of the window reach it.
func (a *Application) styleAnchorOf(host Host, anchor widget.Boundser) widget.Widget {
	if w := widget.AnchorWidget(anchor); w != nil {
		return w
	}
	if hw := a.hostWindowOf(host); hw != nil {
		return hw.styleRoot
	}
	return nil
}

// popoverMotion is a popover's animation profile: the popover one,
// unless its content plays its own.
func popoverMotion(cfg PopoverConfig) surfx.Kind {
	if cfg.OwnMotion {
		return surfx.KindStill
	}
	return surfx.KindMenu
}

// popoverAnimates reports whether a popover moves as it opens or closes:
// its content by its own revealer (OwnMotion), else its surface.
func popoverAnimates(motion *surfx.Profile, cfg PopoverConfig) bool {
	if rev, ok := cfg.Content.(*widget.Revealer); ok && cfg.OwnMotion {
		return rev.Animates()
	}
	return motion.Plan(popoverMotion(cfg), anim.MotionFull).Moves()
}

// seamOverlap is how far, in logical pixels, one card reaches over
// another it is laid against at a device scale of frac 120ths. At a whole
// scale the two edges are one. At any other the compositor rounds each
// surface to the device's pixels by itself, which can part them by one, so
// the cards overlap by the least that covers it.
func seamOverlap(frac uint32) int {
	if frac%render.FractionalDenom == 0 {
		return 0
	}
	return int((render.FractionalDenom + frac - 1) / frac)
}

// joinedAnchor is the rect a popover of size, its card standing at card
// inside it, opens beside for the card to reach overlap over anchor's
// edge: the card's margin on the side that faces the anchor lies over the
// anchor, on both sides, as the compositor picks one.
func joinedAnchor(anchor render.Rect, size widget.Size, card render.Rect, overlap int) render.Rect {
	left, right := card.X+overlap, size.W-card.X-card.W+overlap
	return render.Rect{X: anchor.X + right, Y: anchor.Y, W: max(1, anchor.W-left-right), H: anchor.H}
}

// popoverGutter is the room a popover reserves around its content of
// size: the theme's shadow under the plate, and the reach of the
// content's own paint (a stylesheet box-shadow with its offset, the
// transitions a Revealer around the card plays) through every frame of
// the popover's enter and exit, so neither the elevation nor the
// motion meets the surface's edge.
func popoverGutter(motion *surfx.Profile, cfg PopoverConfig, size widget.Size) int {
	widget.ArrangeAsChild(cfg.Content, render.Rect{W: size.W, H: size.H})
	reach := popup.MotionOutset(motion, popoverMotion(cfg), cfg.Gravity, size, widget.PaintReach(cfg.Content))
	return max(widget.Current().ShadowGutter(), reach.Max())
}

// OpenPopover opens content beside anchor on the given host, on the
// side gravity asks for, flipping inside the host when the anchor sits
// near an edge. Opening a second popover on the same host re-anchors:
// the previous popover closes first. The popover's own key router
// dismisses on Esc and forwards everything else to the content. A
// grabbing popover anchors its grab to the latest input event, the
// click or key that opened it; opened before any input event it fails.
func (a *Application) OpenPopover(host Host, cfg PopoverConfig) (*Popover, error) {
	if cfg.Anchor == nil || cfg.Content == nil {
		return nil, errors.New("app: popover needs an anchor and content")
	}
	if _, ok := cfg.Content.(*widget.Revealer); cfg.OwnMotion && !ok {
		return nil, fmt.Errorf("app: a popover with its own motion plays it through a *widget.Revealer around its card, not a %T", cfg.Content)
	}
	if cfg.Dismissal == PopoverPassive && cfg.Focus != nil {
		return nil, errors.New("app: a passive popover never takes the keyboard, so it takes no Focus")
	}
	if cfg.Resize != nil {
		if err := cfg.Resize.validate(); err != nil {
			return nil, err
		}
	}
	card := popoverCard(cfg.Content)
	if m, ok := card.(layoutMover); ok && m.LayoutMotion() == widget.LayoutMotionNone && popoverAnimates(&a.surfaces, cfg) {
		m.SetLayoutMotion(widget.LayoutMotionSmooth)
	}
	parent := cfg.Parent
	if parent != nil {
		if parent.Closed() || parent.pop == nil {
			return nil, errors.New("app: the parent popover is closed")
		}
		host = parent.host
		parent.closeChildren()
	} else if prev := a.popovers.take(host); prev != nil {
		prev.Dismiss()
	}

	if hw := a.hostWindowOf(host); hw != nil && parent == nil {
		hw.settleLayout()
	}
	anchor := cfg.Anchor.Bounds()
	// The popover's card styles as the `popover` element (css.md) with
	// GtkPopover's .background class, and the content as a child of the
	// widget it opens from, like GTK's popover CSS node: it inherits
	// that window's fonts and colors and its selectors see the anchor's
	// ancestry. Anchored before the measure, which reads the inherited
	// font.
	nameSurfaceElement(card, elemPopover)
	if c, ok := card.(interface{ AddClass(...string) }); ok {
		c.AddClass(css.Background)
	}
	styleAnchor := a.styleAnchorOf(host, cmp.Or(cfg.styledBy, cfg.Anchor))
	if styleAnchor != nil {
		widget.SetStyleAnchor(cfg.Content, styleAnchor)
	}
	unanchor := func() {
		if styleAnchor != nil && widget.StyleAnchor(cfg.Content) == styleAnchor {
			widget.SetStyleAnchor(cfg.Content, nil)
		}
	}
	size := widget.SizeWithinAsChild(cfg.Content, popoverCeiling(a.outputs(), cfg.MaxWidth, cfg.MaxHeight))
	gutter := popoverGutter(&a.surfaces, cfg, size)
	frac := a.fracFor(host)
	if b, ok := card.(widget.Boundser); ok && cfg.joined {
		anchor = joinedAnchor(anchor, size, b.Bounds(), seamOverlap(frac))
	}
	// The positioner anchors to the anchor widget's rect on the gravity
	// side and the compositor flips or slides it against the output (a
	// bar is never tall enough to judge room by). The gutter rides on
	// the surface outside its window geometry: the compositor places
	// and constrains the content alone, so only the output's edge cuts
	// the gutter. With the theme's shadow off and content that does not
	// move past itself, it collapses to the exact pre-shadow geometry.
	debug.Log("input", "popover anchor %+v size %dx%d gravity %d gutter %d", anchor, size.W, size.H, cfg.Gravity, gutter)

	noGrab := cfg.Dismissal != PopoverGrabs
	if parent != nil {
		noGrab = parent.noGrab
	}
	passive := cfg.Dismissal == PopoverPassive
	if parent != nil {
		passive = parent.passive
	}
	p := &Popover{host: host, parent: parent, autohide: cfg.Dismissal.autohides(), noGrab: noGrab, passive: passive}
	keyRoot := &popoverKeyRoot{
		onDismiss: p.Dismiss,
		content:   cfg.Content,
		maxW:      cfg.MaxWidth,
		maxH:      cfg.MaxHeight,
		outputs:   a.outputs,
		fireAccel: func(sym xkb.Keysym, mods wlsession.Mods) bool {
			// App-wide bindings only: the popup holds the keyboard, so
			// there is no focused widget whose bindings could own the
			// combo — exactly the GTK rule that an open menu fires the
			// accelerator group and nothing else.
			return a.accels.fire(nil, sym, mods)
		},
	}
	p.keyRoot = keyRoot

	pcfg := popup.Config{
		AnchorRect: anchor,
		Width:      size.W + 2*gutter, Height: size.H + 2*gutter,
		Gutter:  gutter,
		Gravity: cfg.Gravity,
		Gap:     cfg.Gap,
		Align:   cfg.Align,
		NoGrab:  noGrab,
		// The theme's plate yields to a stylesheet that styles the
		// popover's background, as GTK leaves a popover's look to CSS.
		NoPlate:        widget.StylesBackground(card),
		BackgroundBlur: cfg.BackgroundBlur,
		BlurRoot:       card,
	}
	switch {
	case parent != nil:
		pcfg.Parent, pcfg.ParentMargin = parent.pop.XdgSurface, parent.pop.Gutter()
	default:
		from, ok := popupParentOf(host)
		if !ok {
			return nil, errors.New("app: host cannot carry popups")
		}
		pcfg.Parent, pcfg.LayerParent, pcfg.ParentMargin = from.xdg, from.layer, from.margin
	}

	// A bar-style layer declines the keyboard; a popover needs it (Esc,
	// menus, a form's Entry), so the layer holds it in popoverKeyboard's
	// mode while the popover is open. On a v4 layer shell on-demand
	// focuses only on a click into the layer, which a popover opened
	// from a key or a hover never gets, so what must have the keys from
	// the start holds them exclusively. A nested popover rides on its
	// root's.
	restoreKeys := func() {}
	if km, ok := host.(keyboardModer); ok && parent == nil && km.KeyboardMode() == KeyboardNone {
		hold := func(mode KeyboardMode) {
			if err := km.holdKeyboard(mode); err != nil {
				a.reportPopup(fmt.Errorf("app: popover keyboard: %w", err))
			}
		}
		hold(popoverKeyboard(cfg))
		restoreKeys = sync.OnceFunc(func() { hold(KeyboardNone) })
		rest := popoverKeyboard(PopoverConfig{Dismissal: cfg.Dismissal})
		p.settleKeys = func(focused widget.Widget) {
			if mode, ok := focusKeys(focused, rest); ok && p.taking() {
				hold(mode)
			}
		}
		if cfg.Dismissal == PopoverClickAway {
			p.takeKeys = func(focused widget.Widget) {
				if !p.taking() {
					return
				}
				hold(clickAwayKeys(focused))
			}
		}
	}
	if parent != nil {
		p.takeKeys, p.settleKeys = parent.takeKeys, parent.settleKeys
	}
	// A tagged widget in the content that last showed on a placed
	// surface morphs out of it; that morph carries the opening, so the
	// popup skips its own enter tween (#200's anchor reveal). It needs
	// this popup placed too, so a nested popover under an unplaced
	// parent keeps the reveal.
	basePlaced := true
	if parent != nil {
		_, basePlaced = a.originOf(parent)
	}
	pcfg.NoEnter = basePlaced && widget.SharedMorphPending(cfg.Content, a.anim)
	pcfg.Kind = popoverMotion(cfg)
	pop, err := popup.New(a.sess, a.anim, &a.surfaces, pcfg)
	if err != nil {
		restoreKeys()
		unanchor()
		return nil, err
	}
	router := &widget.Router{Root: keyRoot}
	if cfg.Focus != nil {
		if err := router.SetFocusLike(cfg.Focus, styleAnchor); err != nil {
			pop.Close()
			restoreKeys()
			unanchor()
			return nil, fmt.Errorf("app: popover focus: %w", err)
		}
	}
	if parent == nil && cfg.Dismissal == PopoverClickAway {
		p.away, err = newClickAway(wireClickAway(a.sess), a.outputs(), p.dismissAway)
		if err == nil {
			err = p.away.ignore(pop.HostSurface(), host.HostSurface())
		}
	} else if root := p.Root(); root.away != nil {
		err = root.away.ignore(pop.HostSurface())
	}
	if err != nil {
		if p.away != nil {
			p.away.close()
		}
		pop.Close()
		restoreKeys()
		unanchor()
		return nil, err
	}
	// Dismiss, not Close: the programmatic path takes the same two-
	// phase route as outside-clicks and Esc — input seals, OnClosed
	// fires, and the surface runs its exit tween before the wire
	// teardown.
	p.closeFn = pop.Dismiss
	var op *openPopover
	if cfg.Exit != nil {
		p.closeFn = p.exitThrough(cfg.Exit, pop, restoreKeys, func() bool { return op != nil && op.painter.Shown() })
	}
	p.teardown = pop.Close
	p.pop = pop
	fireClosed := func() {
		if op != nil {
			op.tip.close()
		}
		p.dropCatchers()
		// Whatever closed this popover (Esc, a click away, the
		// compositor's popup_done, Dismiss) closes what nests under it.
		if !p.settle() {
			return
		}
		restoreKeys()
		if cfg.OnClosed != nil {
			cfg.OnClosed()
		}
	}
	pop.SetOnClosed(fireClosed)

	if parent != nil {
		parent.children = append(parent.children, p)
	} else {
		a.popovers.openOrReplace(host, p)
	}
	// The application loop drives the popover like any of its windows:
	// one painter pass per loop pass, pointer input through a Router on
	// the loop goroutine, keys through the same Router once a widget
	// holds focus. Content the app mutates from Invoke repaints on the
	// next pass, and nothing paints from a second goroutine.
	widget.SetSurfaceHost(cfg.Content, surfaceHost{a: a, host: host, parent: p, router: router})
	p.frac = frac
	widget.SetDeviceScale(cfg.Content, render.FractionalScale(int(p.frac)))
	op = &openPopover{
		host:       host,
		pop:        pop,
		tipSurface: pop.XdgSurface,
		frac:       p.frac,
		painter:    pop.NewPainter(a.sess, a.popupRenderer(), p.frac, keyRoot, widget.Current().Surface),
		router:     router,
		keyRoot:    keyRoot,
		popover:    p,
		fireClosed: fireClosed,
		unanchor: func() {
			unanchor()
			widget.UnsetLayoutPlacer(card, keyRoot)
		},
		at: anchor,
	}
	if !cfg.joined {
		op.anchor = cfg.Anchor
	}
	widget.SetLayoutPlacer(card, keyRoot)
	if cfg.Resize != nil {
		keyRoot.grip = newPopoverGrip(op, *cfg.Resize)
	}
	p.focus = func(w widget.Widget) error {
		if err := router.SetFocus(w); err != nil {
			return err
		}
		op.pop.MarkFrame()
		return nil
	}
	op.detach, op.pointer = pop.AttachInput(a.sess, router, func() {
		op.tip.press(router.Hovered())
		if p.takeKeys != nil {
			p.takeKeys(router.Focused())
		}
	})
	a.openPopovers = append(a.openPopovers, op)
	return p, nil
}

type exitingSurface interface {
	SealInput()
	Close()
}

// exitThrough is the close of a popover whose content plays its own
// way out: once shown, input and keyboard go at once and exit plays
// before surf closes; before its first frame, surf closes at once.
func (p *Popover) exitThrough(exit func(done func()), surf exitingSurface, restoreKeys func(), shown func() bool) func() {
	return func() {
		if !p.taking() {
			return
		}
		if !shown() {
			surf.Close()
			return
		}
		p.exiting = true
		widget.MarkA11yChanged()
		p.dropCatchers()
		restoreKeys()
		surf.SealInput()
		exit(surf.Close)
	}
}

// fracFor returns host's current 120-based device scale, so popups and
// other one-shot surfaces match the window they open over; 120 (1x)
// before the first rescale or for unknown hosts.
func (a *Application) fracFor(host Host) uint32 {
	if w := a.hostWindowOf(host); w != nil {
		return w.frac120
	}
	return render.FractionalDenom
}

// EnsureUsable implements Host for the toplevel handle.
func (w *Window) EnsureUsable() error { return w.win.EnsureUsable() }

// Size implements Host for the toplevel handle.
func (w *Window) Size() (int, int) { return w.win.Size() }

// HostSurface implements Host for the toplevel handle.
func (w *Window) HostSurface() *wl.Surface { return w.win.HostSurface() }

// EnsureUsable implements Host for the layer handle.
func (l *LayerWindow) EnsureUsable() error { return l.ls.EnsureUsable() }

// Size implements Host for the layer handle.
func (l *LayerWindow) Size() (int, int) { return l.ls.Size() }

// HostSurface implements Host for the layer handle.
func (l *LayerWindow) HostSurface() *wl.Surface { return l.ls.HostSurface() }

// LayerPopupSurface implements LayerSurfacer for the layer handle.
func (l *LayerWindow) LayerPopupSurface() *wlr.ZwlrLayerSurfaceV1 {
	return l.ls.LayerPopupSurface()
}

// popSurface is the popup half the loop drives (a *popup.Popup).
type popSurface interface {
	Destroyed() bool
	Dismissed() bool
	EnsureUsable() error
	MarkFrame()
	// RequestedSize, Gutter and Refit fit the surface to its content and
	// its anchor.
	RequestedSize() (int, int)
	// Size is the size it has, on HostSurface.
	Size() (int, int)
	HostSurface() *wl.Surface
	// Position is where the compositor placed the surface relative to
	// its parent, false before it did.
	Position() (x, y int, ok bool)
	Gutter() int
	Refit(anchor render.Rect, w, h int) bool
	// Hold keeps an edge across the opening axis through resizes, Side is
	// the side of its anchor the surface was placed on, and Placement
	// where it stands by it.
	Hold(popup.Hold)
	Side() Gravity
	Placement() popup.Placement
	// CatchAll takes input on the whole surface while a drag runs.
	CatchAll(on bool)
}

// popPainter is the frame pipeline half (a *popup.Painter).
type popPainter interface {
	Collect() bool
	// SetStreaming says whether the surface's size moves from frame to
	// frame.
	SetStreaming(on bool)
	Pass(now time.Time) error
	Deadline() (time.Time, bool)
	TakeFrame() (ms uint32, arrived, pending bool)
	// SetContentFade hands the compositor the content's own fade,
	// false where it cannot fade the surface.
	SetContentFade(alpha float64) bool
	Shown() bool
	// Watch has o hear the surface's frame passes, nil no one, and
	// OweState has it commit state it was sent though nothing repaints.
	Watch(o repaint.Observer)
	OweState()
	Close()
}

// openPopover is one popover the application loop drives.
type openPopover struct {
	host       Host
	pop        popSurface
	painter    popPainter
	released   bool
	router     *widget.Router
	keyRoot    *popoverKeyRoot
	unhost     func()
	popover    *Popover
	detach     func()
	fireClosed func()
	// unanchor ends the content's style anchoring, unless a newer open
	// re-anchored it.
	unanchor   func()
	tip        tooltipCtl
	tipSurface *xdg.Surface
	frac       uint32
	pointer    func() widget.Point
	// origin is where the popup's surface sits in its toplevel's
	// coordinates (placePopovers), placed once the compositor placed it and its parent
	// is placed too (shared-element morphs cross surfaces through it).
	origin     widget.Point
	placed     bool
	firstFrame widget.AssetHold
	// anchor is what the popover stands by, nil for one that stays where
	// it opened, and at the rect of it the surface was last fitted to.
	anchor widget.Boundser
	at     render.Rect
}

// anchorRect is where the popover's anchor is now. One out of sight, laid
// out no more or scrolled away, leaves the popover where it stands, and so
// does any while the surface is not on screen to be moved.
func (op *openPopover) anchorRect() render.Rect {
	if op.anchor == nil || !op.painter.Shown() || !op.taking() {
		return op.at
	}
	w, h := op.host.Size()
	if parent := op.popover.parent; parent != nil {
		w, h = parent.pop.Size()
	}
	at := op.anchor.Bounds()
	if at.Intersect(render.Rect{W: w, H: h}).Empty() {
		return op.at
	}
	return at
}

// popoverAt is the open popover whose content is root, nil when root
// heads no popover.
func (a *Application) popoverAt(root widget.Widget) *openPopover {
	for _, op := range a.openPopovers {
		if op.keyRoot.content == root {
			return op
		}
	}
	return nil
}

// popoverOf is the open popover whose tree holds w, nil when none does.
func (a *Application) popoverOf(w widget.Widget) *openPopover { return a.popoverAt(widget.RootOf(w)) }

// openPopoverOf is what the loop drives of p, nil once p is gone.
func (a *Application) openPopoverOf(p *Popover) *openPopover {
	for _, op := range a.openPopovers {
		if op.popover == p {
			return op
		}
	}
	return nil
}

// originOf is where the open popover p's surface sits in its
// toplevel's coordinates, false while it is not placed.
func (a *Application) originOf(p *Popover) (widget.Point, bool) {
	if op := a.openPopoverOf(p); op != nil {
		return op.origin, op.placed
	}
	return widget.Point{}, false
}

// surfaceOrigin is the widget package's surface placement
// (widget.SetSurfaceOriginResolver): a window's or layer's tree sits at
// its own origin, a popover's where the compositor placed it.
func (a *Application) surfaceOrigin(root widget.Widget) (widget.Point, bool) {
	for _, op := range a.openPopovers {
		if widget.RootOf(op.keyRoot.content) == root {
			return op.origin, op.placed
		}
	}
	for _, hw := range a.windows {
		if widget.RootOf(hw.router.Root) == root {
			return widget.Point{}, true
		}
	}
	return widget.Point{}, false
}

// release frees what the open popover holds once its surface is gone:
// the painter, the input, the content's style anchor, and what its
// tree held for being on screen (widget.Detach).
func (op *openPopover) release() {
	if op.popover != nil {
		op.popover.dropCatchers()
	}
	op.tip.close()
	op.painter.Close()
	op.detach()
	op.unanchor()
	if op.unhost != nil {
		op.unhost()
	}
	widget.Detach(op.keyRoot)
}

// holdsFirstFrame reports whether the popover's first frame waits for
// the assets its content owes, under the rule a window's first frame
// waits under (widget.AssetHold).
func (op *openPopover) holdsFirstFrame(now time.Time) bool {
	if op.painter.Shown() || op.pop.EnsureUsable() != nil {
		return false
	}
	return op.firstFrame.Holding(now, widget.TreeAssetsOwed(op.keyRoot.content))
}

func (op *openPopover) firstFrameDeadline() (time.Time, bool) {
	if op.painter.Shown() {
		return time.Time{}, false
	}
	return op.firstFrame.Deadline(widget.TreeAssetsOwed(op.keyRoot.content))
}

// hostForFirstFrame hosts the content's tree as its first frame is
// due, as a window hosts its tree as it draws: what the content
// launched before (its Revealer's enter) starts with that frame, so the
// whole motion plays on screen however long the configure or a held
// first frame took.
func (op *openPopover) hostForFirstFrame(clock *anim.Clock) {
	if op.unhost != nil || op.pop.EnsureUsable() != nil {
		return
	}
	op.unhost = widget.Host(op.keyRoot.content, clock)
}

// placePopovers keeps each origin where the compositor has the popover: a
// resize can move one that opens upward. A parent stands before what nests
// in it, so a nested one follows it in the same pass.
func (a *Application) placePopovers() {
	for _, op := range a.openPopovers {
		x, y, ok := op.pop.Position()
		if !ok {
			continue
		}
		base, basePlaced := widget.Point{}, true
		if op.popover != nil && op.popover.parent != nil {
			base, basePlaced = a.originOf(op.popover.parent)
		}
		at := widget.Point{X: base.X + x, Y: base.Y + y}
		if !basePlaced || op.placed && op.origin == at {
			continue
		}
		op.origin, op.placed = at, true
		widget.MarkA11yChanged()
	}
}

// drivePopovers runs one loop pass over the open popovers: a destroyed
// one (its exit tween landed) releases its painter and input and fires
// its close; a live one refits and repaints when its content drained
// damage or its anchor moved, as a window draws only what changed, and
// paints at most one frame.
func (a *Application) drivePopovers(now time.Time) error {
	a.placePopovers()
	// Newest first: a nested popover destroyed in the same pass as its
	// parent must leave the wire before it (xdg_popup's topmost rule).
	closed := false
	for _, op := range slices.Backward(a.openPopovers) {
		if op.pop.Destroyed() {
			op.release()
			op.released = true
			closed = true
			if a.popovers.get(op.host) == op.popover {
				a.popovers.take(op.host)
			}
			op.fireClosed()
			continue
		}
		if op.popover != nil && op.popover.away != nil {
			if err := op.popover.away.sync(a.outputs()); err != nil {
				a.reportPopup(err)
			}
		}
		transitioning := widget.SizeTransitioning(op.keyRoot.content)
		op.painter.SetStreaming(transitioning)
		if op.painter.Collect() || op.anchorRect() != op.at {
			op.fitContent(transitioning)
			op.pop.MarkFrame()
		}
		op.keyRoot.placement = op.pop.Placement()
		if !a.stalled && !op.holdsFirstFrame(now) {
			op.hostForFirstFrame(a.anim)
			if err := op.painter.Pass(now); err != nil {
				return fmt.Errorf("app: popover paint: %w", err)
			}
		}
	}
	if closed {
		a.openPopovers = slices.DeleteFunc(a.openPopovers, func(op *openPopover) bool { return op.released })
	}
	return nil
}

// fitContent grows (or shrinks) an open popover to its content's
// natural size when that changed - a tray menu re-publishing more rows
// - measured as at open, against the same ceiling (popoverCeiling),
// with room beyond it while a resize drag runs (dragSlack), and takes it
// along when its anchor moved.
// Growing, the surface grows at once and the content springs into it;
// shrinking, the surface keeps its size while the content's layout
// motion carries it down, and takes the final size, one reposition,
// when the motion lands. While a size transition inside the content
// runs (transitioning, widget.SizeTransitioning) its size moves every
// frame: the
// surface holds while it shrinks and grows in popoverGrowStep steps
// (stepGrowth), and takes the exact size once it lands, so the
// transition costs a configure per step, not per frame, and on the GPU
// its steps reuse the buffers (popup.Painter.SetStreaming).
func (op *openPopover) fitContent(transitioning bool) {
	if op.pop.Dismissed() {
		return
	}
	size, at := op.keyRoot.contentSize(), op.anchorRect()
	moved := at != op.at
	moved = op.keyRoot.grip.letGo(size, moved) || moved
	g := op.pop.Gutter()
	sw, sh := dragSlack(op.keyRoot.grip.dragging())
	w, h := size.W+2*g+sw, size.H+2*g+sh
	rw, rh := op.pop.RequestedSize()
	if transitioning {
		ceil := op.keyRoot.ceiling()
		w, h = stepGrowth(rw, w, ceil.W+2*g+sw), stepGrowth(rh, h, ceil.H+2*g+sh)
	} else if op.keyRoot.springing() {
		w, h = max(w, rw), max(h, rh)
	}
	if moved || rw != w || rh != h {
		op.at = at
		op.pop.Refit(at, w, h)
	}
}

// popoverGrowStep is how far past a transitioning content's size, in
// logical pixels, its popover's surface grows at a time.
const popoverGrowStep = 128

// stepGrowth is one extent of a popover's surface, cur now, for content
// wanting want while a size transition runs: cur while want fits in it,
// else want and a popoverGrowStep more, within limit.
func stepGrowth(cur, want, limit int) int {
	if want <= cur {
		return cur
	}
	return max(want, min(want+popoverGrowStep, limit))
}

// taking reports whether the popover still takes input: open, and not on
// its way out.
func (op *openPopover) taking() bool {
	return !op.pop.Dismissed() && op.popover.taking()
}

// keyPopover is the popover holding the keyboard: the newest one still
// taking input that has it. A grabbing popover has it whatever the
// seat says; one without the grab only while the compositor focuses it,
// so a window of this client keeps its keys beside an open dropdown; a
// passive one never.
func (a *Application) keyPopover() *openPopover {
	for _, op := range slices.Backward(a.openPopovers) {
		if !op.taking() {
			continue
		}
		if op.popover.hasKeys(a.keyboardFocus()) {
			return op
		}
	}
	return nil
}

// keyboardFocus is the surface holding the seat's keyboard; a wireless
// application (tests) has none.
func (a *Application) keyboardFocus() *wl.Surface {
	if a.sess == nil {
		return nil
	}
	return a.sess.KeyboardFocus()
}

// deliverPopoverKey routes one press inside a popover. Esc dismisses
// unless the focused widget takes it first (an EscapeConsumer: a search
// field clearing its query, an entry closing its completion list). With
// a focused widget — an
// Entry the user clicked — the press takes the windows' full key path
// (editing, clipboard, focus traversal, text); without one, the
// actions and raw keys go to the popover root, which forwards them to
// the content (a menu's arrows, mnemonics, accelerators).
func (a *Application) deliverPopoverKey(tr keyTranslator, op *openPopover, keycode uint32, mods wlsession.Mods) {
	defer op.pop.MarkFrame()
	sym := tr.KeySym(keycode)
	act, isAction := widget.KeyActionForSym(sym)
	debug.Log("input", "popover key code=%d sym=%v action=%v focused=%T", keycode, sym, isAction, op.router.Focused())
	if isAction && act == widget.KeyDismiss {
		if c, ok := op.router.Focused().(widget.EscapeConsumer); ok && c.ConsumeEscape() {
			return
		}
		op.keyRoot.onDismiss()
		return
	}
	if op.router.Focused() != nil {
		routeKey(tr, op.router, keyPress{code: keycode, mods: mods}, keyBindings{clip: a.editClip, accels: a.accels})
		return
	}
	if isAction {
		op.keyRoot.KeyAction(act, widget.Mods(mods))
		return
	}
	_ = op.keyRoot.RawKey(keycode, widget.Mods(mods), sym)
}

// keyboardModer is a host whose keyboard interactivity a popover can
// raise while open (*LayerWindow).
type keyboardModer interface {
	KeyboardMode() KeyboardMode
	// holdKeyboard changes the mode for the popover's lifetime only:
	// the surface's declared mode (what a rebuild restores) stays.
	holdKeyboard(KeyboardMode) error
}

// outputs is the session's outputs; a wireless application (tests)
// has none.
func (a *Application) outputs() []*wlsession.Output {
	if a.sess == nil {
		return nil
	}
	return a.sess.Outputs()
}

// popoverCeiling is the content's measure ceiling: maxW and maxH, or
// where unset the largest output's size (fitBounds) - the one rule the
// open and every refit share. A popup may outgrow the window it hangs
// from; the positioner keeps it on its output, resizing it where the
// room left is shorter, and its content scrolls inside.
func popoverCeiling(outputs []*wlsession.Output, maxW, maxH int) widget.Size {
	bound := fitBounds(nil, outputs)
	if maxW <= 0 {
		maxW = bound.W
	}
	if maxH <= 0 {
		maxH = bound.H
	}
	return widget.Size{W: maxW, H: maxH}
}

type popupParent struct {
	xdg    *xdg.Surface
	layer  *wlr.ZwlrLayerSurfaceV1
	margin int
}

// popupParentOf is the surface a popup on host hangs from: a layer's
// layer surface, a toplevel's (Window or internal host) xdg surface,
// with the margin its window lies inside, which a popup's anchor is
// placed past.
func popupParentOf(host Host) (popupParent, bool) {
	switch h := host.(type) {
	case LayerSurfacer:
		return popupParent{layer: h.LayerPopupSurface()}, true
	case *Window:
		if h.win != nil && h.win.XdgSurface != nil {
			return popupParent{xdg: h.win.XdgSurface, margin: h.win.Margin()}, true
		}
	case tooltipSurfacer:
		from := popupParent{xdg: h.TooltipSurface()}
		if m, ok := host.(margined); ok {
			from.margin = m.Margin()
		}
		return from, true
	}
	return popupParent{}, false
}

func (op *openPopover) tooltipParent() (tooltipParent, bool) {
	w, h := op.pop.RequestedSize()
	return tooltipParent{popupParent{xdg: op.tipSurface, margin: op.pop.Gutter()}, w, h}, op.tipSurface != nil
}
