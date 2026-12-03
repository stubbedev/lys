package widget

import (
	"time"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// lazyState is where a lazy column's child stands: not yet placed by a
// measure, held back past its scroll's reach, or laid out for good.
type lazyState uint8

const (
	lazyUndecided lazyState = iota
	lazyDeferred
	lazyLaid
)

// lazyPass is the reach of the Scroll laying its content out: how far
// down from the top of the widget being measured its layout must be
// exact, the view and scrollOverscan past it, or as far as its idle
// frames got. A lazy column holds back the children starting past it.
type lazyPass struct {
	scroll *Scroll
	reach  int
}

// SetLazy makes a column lay out only the children from its top through
// its Scroll's view and a little past it, the rest held back at the
// mean height of those laid out and laid out a view at a time over the
// frames that follow, from the top down, so nothing above the view ever
// moves and the scroll's extent settles as they land. A child held back
// is neither styled nor arranged and has no bounds until it is laid
// out; RevealRect, which a Tab onto one runs, lays it out first.
//
// It holds back only inside a Scroll that scrolls up and down alone
// (VerticalOnly), asks for no height of its own and is in a tree a
// clock hosts, which runs the frames after; anywhere else, and
// for a row, a homogeneous box or a stylesheet layout, every child is
// laid out. Across, a lazy column asks for what its laid-out children
// need, so it suits a column stretched across its scroll, as a page's.
func (b *Box) SetLazy(on bool) {
	if b.lazy == on {
		return
	}
	b.lazy = on
	b.layAll()
	b.InvalidateLayout()
}

// Lazy reports whether the column holds back the children past its
// scroll's reach.
func (b *Box) Lazy() bool { return b.lazy }

func (b *Box) lazyBox() *Box { return b }

// lazyHost is a container whose children a lazy column lays out: a Box,
// or a type embedding one.
type lazyHost interface{ lazyBox() *Box }

// holdsBack reports whether the box may hold children back now: a lazy
// column in its own box layout.
func (b *Box) holdsBack() bool {
	return b.lazy && b.axis == Column && !b.homogeneous && layoutModeOf(b.style(b)) == modeBox
}

// relay measures and arranges the box again with the next layout,
// whatever rect it then gets.
func (b *Box) relay() {
	b.dropLayout()
	b.arrangeStale = true
}

// layAll lays every child held back out with the next layout, building
// the places among them: the box no longer holds any back.
func (b *Box) layAll() {
	if b.deferred == 0 {
		return
	}
	for _, c := range b.child {
		if n := nodeOf(c.w); n != nil && n.lazyKid == lazyDeferred {
			b.lay(n, c.w)
		}
	}
	b.deferred = 0
}

// lay marks the child w laid out from now on, building it when it is a
// place the layout has yet to reach.
func (b *Box) lay(n *node, w Widget) {
	if n.lazyKid == lazyDeferred {
		b.deferred--
	}
	n.lazyKid = lazyLaid
	landPlace(w)
}

// holdBack marks the child held back, linking its subtree to its
// containers as laying it out would, for the style reads that reach
// into it (a shared column width) to inherit through.
func (b *Box) holdBack(w Widget, n *node) {
	if n.lazyKid == lazyDeferred {
		return
	}
	n.lazyKid = lazyDeferred
	b.deferred++
	withKidStack(func(s *kidStack) { linkBelow(s, w) })
}

// decide places the in-flow child w, starting at along the column, as
// a measure of the box meets it in pass p: laid out when the box holds
// none back, when it is the first, when it starts within the reach or
// was laid out before; held back otherwise. It reports whether w is
// held back.
func (b *Box) decide(p *lazyPass, w Widget, first bool, at int) bool {
	n := nodeOf(w)
	if n == nil || n.lazyKid == lazyLaid {
		return false
	}
	if b.mayHold(p, w, first, at) {
		b.holdBack(w, n)
		p.note(b)
		return true
	}
	b.lay(n, w)
	p.note(b)
	return false
}

// mayHold reports whether a pass may hold the child w back at at: the
// decision decide takes, before any style read, so a pass holding a
// child back computes no cascade for a widget no layout reaches.
func (b *Box) mayHold(p *lazyPass, w Widget, first bool, at int) bool {
	n := nodeOf(w)
	if n == nil || n.lazyKid == lazyLaid {
		return false
	}
	return p != nil && !first && at >= p.reach && (n.lazyKid != lazyUndecided || n.unlaid())
}

// heldFlow is flowOf for a child of a lazy column's the pass holds back
// or has yet to reach: no layout lays it out, so nothing reads its
// cascade for the flow it takes. Without a display or position
// declaration in a loaded sheet or in the child's own inline style, that
// flow is the child's Visible() alone — and a child styled before this
// pass answers display: none from what it holds.
func heldFlow(w Widget) flow {
	n := nodeOf(w)
	if n != nil && (cascadeOf().sens.flows || n.inline.Flows()) {
		return flowOf(w)
	}
	if v, ok := w.(interface{ Visible() bool }); ok && !v.Visible() {
		return flowGone
	}
	if n != nil {
		if v := n.lastStyle(); v.Has(style.PropDisplay) && v.Layout.Display == style.DisplayNone {
			return flowGone
		}
	}
	return flowIn
}

// laid reports whether the child w takes part in the box's layout as a
// child laid out: in a box holding none back every child does, and
// outside a pass every child held back is laid out now.
func (b *Box) laid(p *lazyPass, w Widget) bool {
	n := nodeOf(w)
	if n == nil || n.lazyKid == lazyLaid || !b.holdsBack() {
		return true
	}
	if p == nil || b.laidOut(w) {
		b.lay(n, w)
		return true
	}
	return false
}

// laidOut reports whether the box's child k was laid out, or will be
// whatever reach the next measure has.
func (b *Box) laidOut(k Widget) bool {
	n := nodeOf(k)
	return n == nil || n.lazyKid == lazyLaid || n.lazyKid == lazyUndecided && !n.unlaid()
}

// heldBack reports whether w is a lazy column's child held back.
func heldBack(w Widget) bool {
	n := nodeOf(w)
	return n != nil && n.lazyKid == lazyDeferred
}

// passOf is the pass a measure or arrange of the box runs in, nil when
// it holds none back.
func (b *Box) passOf(t *treeState) *lazyPass {
	if !b.holdsBack() {
		return nil
	}
	return t.lazy
}

// at measures with the reach moved to a child starting at along the
// column.
func (p *lazyPass) at(at int, measure func() Sizes) Sizes {
	if p == nil {
		return measure()
	}
	reach := p.reach
	p.reach -= at
	defer func() { p.reach = reach }()
	return measure()
}

// note records b on the pass's scroll as a box whose children a
// following frame lays out further, or measures again for what it laid
// out.
func (p *lazyPass) note(b *Box) {
	if p == nil || b.lazyNoted == p.scroll {
		return
	}
	b.lazyNoted = p.scroll
	p.scroll.lazyBoxes = append(p.scroll.lazyBoxes, b)
}

// lazyReach is how far down the content a pass of the scroll over a
// view h tall reaches: the view and scrollOverscan past it, or as far
// as its idle frames got; zero when the scroll lays its content out
// whole, as one in a tree no clock hosts does, which runs no frames
// after.
func (s *Scroll) lazyReach(h int) int {
	if !s.VerticalOnly || s.PropagateNaturalHeight || !s.hosted() {
		return 0
	}
	return max(s.offY+h+scrollOverscan, s.idleReach)
}

// hosted reports whether a clock hosts the node's tree.
func (n *node) hosted() bool {
	t := lookupTop(topKey(n))
	return t != nil && t.host.Load() != nil
}

// beginLazy opens the scroll's pass for a measure or arrange over a
// view h tall, returning the pass it replaces. An arrange reaching past
// the last one measures the columns holding children back again.
func (s *Scroll) beginLazy(t *treeState, h int, arrange bool) *lazyPass {
	prev := t.lazy
	reach := s.lazyReach(h)
	if reach == 0 {
		s.reached = 0
		s.relayLazy()
		t.lazy = nil
		return prev
	}
	if arrange && reach > s.reached {
		s.reached = reach
		s.relayLazy()
	}
	s.pass = lazyPass{scroll: s, reach: reach}
	t.lazy = &s.pass
	return prev
}

// relayLazy drops the layout of the columns that held children back or
// laid some out, for the next measure to place them again.
func (s *Scroll) relayLazy() {
	for _, b := range s.lazyBoxes {
		b.lazyNoted = nil
		b.relay()
	}
	s.lazyBoxes = s.lazyBoxes[:0]
}

// awaitLazy runs the frames that lay out what the columns held back, a
// view further each, while any is left.
func (s *Scroll) awaitLazy() {
	if len(s.lazyBoxes) == 0 || s.cancelLazy != nil {
		return
	}
	s.cancelLazy = anim.Drive(s, func(time.Time) bool {
		if len(s.lazyBoxes) == 0 {
			s.cancelLazy = nil
			return false
		}
		s.idleReach = max(s.idleReach, s.reached) + max(s.viewH, scrollOverscan)
		s.relayLazy()
		return true
	})
}

// revealLaid scrolls w into view once a layout laid it out: the
// columns above it lay it out, and every child before it on the way,
// with the next layout, after which its scroll reveals it. It reports
// whether w waits for that layout.
func revealLaid(w Widget) bool {
	waits := false
	for k := w; k != nil; k = parentOf(k) {
		h, ok := parentOf(k).(lazyHost)
		if !ok {
			continue
		}
		if b := h.lazyBox(); b.layThrough(k) {
			waits = true
		}
	}
	if !waits {
		return false
	}
	for p := parentOf(w); p != nil; p = parentOf(p) {
		if s, ok := asScroll(p); ok {
			s.revealing = w
			return true
		}
	}
	return true
}

// layThrough lays out with the next layout the child k and every child
// before it that a lazy column has not laid out, reporting whether there
// was one.
func (b *Box) layThrough(k Widget) bool {
	if !b.lazy {
		return false
	}
	changed := false
	for _, c := range b.child {
		if n := nodeOf(c.w); n != nil && n.lazyKid != lazyLaid {
			changed = changed || n.lazyKid == lazyDeferred || n.unlaid()
			b.lay(n, c.w)
		}
		if c.w == k {
			break
		}
	}
	if changed {
		b.relay()
	}
	return changed
}

// forget clears what the box kept of a child leaving it.
func (b *Box) forget(w Widget) {
	n := nodeOf(w)
	if n == nil {
		return
	}
	if n.lazyKid == lazyDeferred {
		b.deferred--
	}
	n.lazyKid = lazyUndecided
}
