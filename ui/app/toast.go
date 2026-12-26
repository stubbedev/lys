package app

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/repaint"
	"github.com/stubbedev/lys/ui/internal/sysfont"
	"github.com/stubbedev/lys/ui/widget"
)

// ToastPosition picks the window edge a toast stack hugs.
type ToastPosition uint8

const (
	// ToastBottom stacks toasts above the bottom edge; zero, the
	// default.
	ToastBottom ToastPosition = iota
	// ToastTop stacks toasts below the top edge.
	ToastTop
)

const (
	// toastMargin keeps the stack off the window edge by default, and
	// toastSpacing separates stacked cards.
	toastMargin  = 16
	toastSpacing = 8
	// toastMaxStack caps the stack: a burst of toasts drops its oldest
	// members instead of burying the window.
	toastMaxStack = 3
	// toastMaxWidth clamps a card's width so a long line cannot span
	// the window.
	toastMaxWidth = 420
)

// ToastLife is how long a toast stays that says what was done and can
// be undone from it.
const ToastLife = 5 * time.Second

// ToastConfig declares a toast's placement: which window hosts it, the
// edge the stack hugs, the stack cap, and the text face.
type ToastConfig struct {
	// Host picks the window; nil shows the toast on the focused
	// window, or the first one.
	Host Host
	// Position picks the edge; zero is the bottom.
	Position ToastPosition
	// Margin keeps the stack off the edge; zero uses the default.
	Margin int
	// MaxStack caps simultaneous toasts, oldest dropping first; zero
	// uses the default.
	MaxStack int
	// Face renders the text; nil falls back to the tooltip face, then
	// the default sans face.
	Face *render.Typeface
	// Over centres the stack on that widget of the window, hugging its
	// edge, as on a content pane beside a sidebar; nil centres it on the
	// window.
	Over widget.Boundser
	// CloseOnPress fades the toast out on the next press in the window
	// outside it, as well as at the timeout: feedback, such as an undo,
	// that the user's next action makes moot.
	CloseOnPress bool
}

// Toast errors: ShowToast had nowhere to show the toast.
var (
	ErrNoToastWindow = errors.New("app: toast dropped: no window to show it on")
	ErrNoToastFace   = errors.New("app: toast dropped: no text face available")
)

// ShowToast shows a transient feedback card over a window: bottom-
// centered by default (ToastConfig moves it), auto-dismissed after
// timeout, hover-pausable, optionally actionable through the returned
// toast (widget.Toast.SetAction). Toasts stack on the host window up
// to the cap, the oldest dropping first; when the last one goes, the
// window's tree is back to exactly what it was. A host window that
// closes hands its live toasts to the window toasts go to next, so a
// toast outlives the dialog it was raised from. A nil config uses the
// defaults. With no window or no font to show it, the toast is
// dropped and the error says why.
func (a *Application) ShowToast(text string, timeout time.Duration, cfg *ToastConfig) (*widget.Toast, error) {
	if cfg == nil {
		cfg = &ToastConfig{}
	}
	hw := a.windowForToast(cfg.Host)
	if hw == nil {
		return nil, ErrNoToastWindow
	}
	face := a.resolveFace(cfg.Face)
	if face == nil {
		return nil, ErrNoToastFace
	}
	t := widget.NewToast(face, text, timeout)
	a.hostToast(hw, t, toastPlacement{
		pos:    cfg.Position,
		margin: orDefault(max(cfg.Margin, 0), toastMargin),
		max:    orDefault(max(cfg.MaxStack, 0), toastMaxStack),
		over:   cfg.Over,
	}, toastDismissalOf(cfg))
	widget.Announce(t, t.Text(), widget.LiveRegion(t))
	return t, nil
}

// SetToastHost names the window toasts go to when their config names
// none (nil: the focused window, then the first) - a main window that
// collects every dialog's feedback.
func (a *Application) SetToastHost(h Host) { a.toastHost = h }

// toastPlacement is a stack's geometry: its edge, margin and cap, and
// the widget it centres on, nil for the window.
type toastPlacement struct {
	pos         ToastPosition
	margin, max int
	over        widget.Boundser
}

// toastDismissal is what ends a toast besides its timeout.
type toastDismissal uint8

const (
	// dismissAtTimeout ends it at its timeout only.
	dismissAtTimeout toastDismissal = iota
	// dismissOnPress ends it too on a press in the window outside it.
	dismissOnPress
)

func toastDismissalOf(cfg *ToastConfig) toastDismissal {
	if cfg.CloseOnPress {
		return dismissOnPress
	}
	return dismissAtTimeout
}

// hostToast stacks t on hw's toast layer, wrapping the window's tree
// with the layer on the first toast.
func (a *Application) hostToast(hw *hostWindow, t *widget.Toast, pl toastPlacement, d toastDismissal) {
	layer := a.toasts.layerFor(hw.host, func() *toastLayer {
		l := &toastLayer{hw: hw, root: hw.router.Root, clock: hw.anim, owe: hw.owe}
		// The first toast wraps the window's tree; the last removal
		// unwraps it.
		hw.setRoot(l)
		return l
	})
	layer.pos, layer.margin, layer.max, layer.over = pl.pos, pl.margin, pl.max, pl.over
	t.SetMotionProfile(&a.surfaces)
	t.OnDismissed = func() { layer.remove(t) }
	layer.add(t, d)
}

// rehostToasts moves toasts a closed window carried onto the window
// toasts go to now, centred on it, the widget they centred on gone with
// the closed one; with none left they stop.
func (a *Application) rehostToasts(moved []movedToasts) {
	for _, m := range moved {
		m.placement.over = nil
		hw := a.windowForToast(nil)
		for _, t := range m.toasts {
			if hw == nil {
				t.Close()
				continue
			}
			a.hostToast(hw, t, m.placement, m.dismissal[t])
		}
	}
}

// movedToasts are one closed window's live toasts and their stack's
// geometry.
type movedToasts struct {
	toasts    []*widget.Toast
	placement toastPlacement
	dismissal map[*widget.Toast]toastDismissal
}

// resolveFace resolves the text face for app-provided widget text:
// the asked-for face, else the configured tooltip face, else the
// default sans face. It can return nil when the system has no usable
// fonts; callers then skip the text surface (log and drop) rather
// than hand a nil face into a widget constructor, which would panic.
func (a *Application) resolveFace(asked *render.Typeface) *render.Typeface {
	if asked != nil {
		return asked
	}
	if a.tooltipFace != nil {
		return a.tooltipFace
	}
	f, err := sysfont.UI()
	if err != nil {
		debug.Log("input", "ui face: %v", err)
		return nil
	}
	return f
}

// windowForToast resolves the hosting window: the one asked for, else
// the application's toast host while it is open, else the focused
// window, else the first.
func (a *Application) windowForToast(h Host) *hostWindow {
	if h != nil {
		return a.hostWindowOf(h)
	}
	if a.toastHost != nil {
		if hw := a.hostWindowOf(a.toastHost); hw != nil && !a.toastHost.Closed() {
			return hw
		}
	}
	if len(a.windows) == 0 {
		return nil
	}
	return a.focused()
}

// toastRegistry tracks each host's toast layer.
type toastRegistry struct {
	mu   sync.Mutex
	open map[Host]*toastLayer
}

// layerFor returns the host's layer, building it with mk on first use.
func (r *toastRegistry) layerFor(h Host, mk func() *toastLayer) *toastLayer {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.open == nil {
		r.open = make(map[Host]*toastLayer)
	}
	if l := r.open[h]; l != nil {
		return l
	}
	l := mk()
	r.open[h] = l
	return l
}

// closeHost tears down a closing window's toast layer: its toasts
// stop holding timers, so the animation clock parks after the surface
// they painted on is gone.
func (r *toastRegistry) closeHost(h Host) {
	r.mu.Lock()
	l := r.open[h]
	delete(r.open, h)
	r.mu.Unlock()
	if l != nil {
		l.close()
	}
}

// takeHost detaches a closing window's toast layer without stopping
// its toasts, for rehosting: the window gets its bare tree back.
func (r *toastRegistry) takeHost(h Host) (movedToasts, bool) {
	r.mu.Lock()
	l := r.open[h]
	delete(r.open, h)
	r.mu.Unlock()
	if l == nil || len(l.slots) == 0 {
		return movedToasts{}, false
	}
	m := movedToasts{toasts: l.slots, placement: toastPlacement{pos: l.pos, margin: l.margin, max: l.max, over: l.over}, dismissal: l.dismissal}
	l.slots, l.dismissal = nil, nil
	l.close()
	return m, true
}

// toastLayer hosts one window's toast stack: the wrapped root keeps
// the whole window rect and the toasts lay out at the configured
// edge, newest toward the interior. It is a hand-rolled
// widget.Widget — app-side trees cannot embed widget.node — so its
// structural changes repaint through the window's dirty flag, while
// each toast invalidates its own pixels through the damage collector
// (which descends through Children).
type toastLayer struct {
	widget.Nodeless
	hw      *hostWindow
	root    widget.Widget
	clock   *anim.Clock
	unhosts map[*widget.Toast]func()
	pos     ToastPosition
	// margin, max and over are the stack geometry; add refreshes them
	// from the latest toast's config.
	margin, max int
	over        widget.Boundser
	slots       []*widget.Toast
	// dismissal holds what ends each toast besides its timeout.
	dismissal map[*widget.Toast]toastDismissal
	// children is the cached Children() view over root and slots,
	// rebuilt on add/remove so the damage walk borrows it for free.
	children []widget.Widget
	// inks is floating's storage, reused frame to frame.
	inks []render.Rect
	// owe owes the window a rect to repaint: where a toast that left the
	// layer painted, which no drain of the tree reaches once it is gone.
	owe func(render.Rect)
}

// Children exposes the wrapped root and the live toasts in paint
// order, so damage collection and focus traversal descend. The view
// is cached and rebuilt only on structural change; a never-built one
// is built here, so layers constructed bare stay correct.
func (l *toastLayer) Children() []widget.Widget {
	if l.children == nil && l.root != nil {
		l.syncChildren()
	}
	return l.children
}

// AppendChildren appends Children onto buf, the buffered tree walks'
// form.
func (l *toastLayer) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, l.Children()...)
}

// syncChildren rebuilds the cached children view after a structural
// change.
func (l *toastLayer) syncChildren() {
	l.children = append(l.children[:0], l.root)
	for _, t := range l.slots {
		l.children = append(l.children, t)
	}
	widget.MarkA11yChanged()
}

// Measure passes through to the wrapped root: the toasts float, the
// window's natural size is unchanged.
func (l *toastLayer) Measure(axis widget.Axis, forSize int) widget.Sizes {
	return l.root.Measure(axis, forSize)
}

// Arrange lays the root over the whole rect and stacks the toasts at
// the configured edge of the widget they centre on, or of the window,
// centered along it: the newest card hugs the edge, older ones grow
// toward the interior.
func (l *toastLayer) Arrange(win render.Rect) {
	widget.ArrangeOwn(l.root, win)
	if len(l.slots) == 0 {
		return
	}
	r := win
	if l.over != nil {
		if b := l.over.Bounds().Intersect(win); !b.Empty() {
			r = b
		}
	}
	maxW := min(max(0, r.W-2*l.margin), toastMaxWidth)
	avail := widget.Size{W: maxW, H: max(0, r.H/2)}
	if l.pos == ToastTop {
		y := r.Y + l.margin
		for _, t := range slices.Backward(l.slots) {
			rect := l.slotRect(t, avail, r, y)
			widget.ArrangeOwn(t, rect)
			y += rect.H + toastSpacing
		}
		return
	}
	y := r.Y + r.H - l.margin
	for _, t := range slices.Backward(l.slots) {
		rect := l.slotRect(t, avail, r, y)
		rect.Y -= rect.H
		widget.ArrangeOwn(t, rect)
		y -= rect.H + toastSpacing
	}
}

// slotRect sizes one toast within avail, the stack's room, and centers
// it horizontally at baseline y (the card's top edge for a top stack;
// the caller flips it for a bottom stack).
func (l *toastLayer) slotRect(t *widget.Toast, avail widget.Size, r render.Rect, y int) render.Rect {
	nat := widget.SizeWithin(t, avail)
	return render.Rect{
		X: r.X + max(0, (r.W-nat.W)/2),
		Y: y,
		W: min(nat.W, max(0, r.W-2*l.margin)),
		H: nat.H,
	}
}

// Paint draws the wrapped root, then the toasts on top.
func (l *toastLayer) Paint(cv *render.Canvas) {
	widget.PaintRoot(cv, l.root)
	for _, t := range l.slots {
		widget.PaintRoot(cv, t)
	}
}

// collectWindowDamage drains root's invalidations into r, clipped to
// bounds, as repaint.Region.Collect does, a scrolled view beneath a
// toast owed whole rather than copied. It reports whether root owed
// anything.
func collectWindowDamage(r *repaint.Region, root widget.Widget, bounds render.Rect) bool {
	owed := r.Collect(root, bounds)
	if l, ok := root.(*toastLayer); ok {
		r.Unmove(bounds, l.floating())
	}
	return owed
}

// floating is the rects the toasts paint over the wrapped root, whose
// scrolled views must repaint rather than copy beneath them.
func (l *toastLayer) floating() []render.Rect {
	l.inks = l.inks[:0]
	for _, t := range l.slots {
		l.inks = append(l.inks, widget.InkRect(t))
	}
	return l.inks
}

// HitTest resolves toasts first (they float above the root), then the
// wrapped root.
func (l *toastLayer) HitTest(p widget.Point) widget.Widget {
	for _, t := range slices.Backward(l.slots) {
		if hit := t.HitTest(p); hit != nil {
			return hit
		}
	}
	return l.root.HitTest(p)
}

// pressed fades out the toasts that close on a press, but for one the
// press at p, in root coordinates, lands on.
func (l *toastLayer) pressed(p widget.Point) {
	for _, t := range l.slots {
		if l.dismissal[t] == dismissOnPress && !t.Bounds().Contains(p.X, p.Y) {
			t.Dismiss()
		}
	}
}

// add appends a toast that d ends, dropping — and thereby closing —
// the oldest past the cap. Structural changes repaint through the
// window flag.
func (l *toastLayer) add(t *widget.Toast, d toastDismissal) {
	for len(l.slots) >= l.max && len(l.slots) > 0 {
		oldest := l.slots[0]
		l.left(oldest)
		l.slots = l.slots[1:]
		delete(l.dismissal, oldest)
		l.unhost(oldest)
		oldest.Close()
		l.markDirty()
	}
	if l.dismissal == nil {
		l.dismissal = make(map[*widget.Toast]toastDismissal)
	}
	l.dismissal[t] = d
	l.slots = append(l.slots, t)
	if l.unhosts == nil {
		l.unhosts = make(map[*widget.Toast]func())
	}
	l.unhosts[t] = widget.Host(t, l.clock)
	l.syncChildren()
	l.markDirty()
}

// left owes the window the pixels t painted as it leaves the stack.
func (l *toastLayer) left(t *widget.Toast) {
	if l.owe != nil {
		l.owe(widget.InkRect(t))
	}
}

func (l *toastLayer) unhost(t *widget.Toast) {
	if unhost, ok := l.unhosts[t]; ok {
		unhost()
		delete(l.unhosts, t)
	}
}

// remove detaches a toast whose exit fade landed (or that the stack
// dropped); the last removal unwraps the layer, handing the window
// its bare tree back.
func (l *toastLayer) remove(t *widget.Toast) {
	for i, s := range l.slots {
		if s == t {
			l.left(t)
			l.slots = append(l.slots[:i], l.slots[i+1:]...)
			break
		}
	}
	delete(l.dismissal, t)
	l.unhost(t)
	t.Close()
	l.syncChildren()
	l.markDirty()
	if len(l.slots) == 0 {
		l.close()
	}
}

// close tears the layer down — toasts stop, the wrapped root is
// restored — and detaches it from its window.
func (l *toastLayer) close() {
	for _, s := range l.slots {
		s.Close()
	}
	for _, unhost := range l.unhosts {
		unhost()
	}
	l.unhosts = nil
	l.slots = nil
	l.syncChildren()
	if l.hw != nil {
		l.hw.unwrap(l, l.root)
	}
	l.hw = nil
}

func (l *toastLayer) setRoot(root widget.Widget) {
	l.root = root
	l.syncChildren()
}

// markDirty schedules a full repaint: structural toast changes are
// rare, and the window flag is the one invalidation an app-side
// wrapper owns.
func (l *toastLayer) markDirty() {
	if l.hw != nil {
		l.hw.dirty = true
	}
}
