package widget

import (
	"reflect"
	"slices"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/ui/internal/style"
)

// A change of layout inside a widget stops at the first widget above it
// that answers every measure it was asked as it did before.
//
// A mark (InvalidateLayout) tells only the widget it is on: the widget
// keeps the answers it gave its parent, and everything above it is in
// doubt (node.measureDoubt), its own answers standing. The next measure
// or arrange settles the doubt from below: a changed widget asks itself
// what its parent asked it, and tells the parent when an answer differs,
// which then asks itself in turn. The widget the telling stopped at is
// arranged again in the place it has (node.subArrange, arrangeBelow),
// and nothing above it measures or arranges anything.
//
// A widget that cannot vouch for its answers (vouches) tells its parent
// at the mark, as does a change of what a parent reads of a child
// besides them (placeChanged).

// vouches reports whether the widget still holds every answer its parent
// has of it, and the answers are all its parent reads: none was dropped,
// no baseline was read, and the Measure asked is the one that kept them,
// which a type embedding the widget outside the kit may have replaced.
func (n *node) vouches() bool {
	return n.measureFresh && !n.measureLost && !n.baselineRead && n.parentNode != nil && inKit(n.self)
}

var kitPath = reflect.TypeFor[node]().PkgPath()

// inKit reports whether w's type is one of this package.
func inKit(w Widget) bool {
	if w == nil {
		return false
	}
	t := reflect.TypeOf(w)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.PkgPath() == kitPath
}

// markMeasures marks the widget's own measure and arrangement stale,
// reporting whether it vouches for the answers it keeps for the settling
// to compare; else it drops them, and its parent is to be told.
func (n *node) markMeasures() (vouched bool) {
	n.measureDirty, n.arrangeStale, n.relayout = true, true, true
	if n.vouches() {
		return true
	}
	n.forgetMeasures()
	return false
}

// forgetMeasures drops the answers the widget gave its parent, which
// was told, or is about to be.
func (n *node) forgetMeasures() {
	n.dropMeasureCache()
	n.measureLost, n.baselineRead = false, false
	n.layout.dropExpand()
}

// tellAbove marks the parent and each container above it until one
// vouches for its answers, and returns the ones left: they are in doubt
// at most. A lazy column measures inside its scroll's pass alone, so all
// up to the scroll are told, which asks them inside one.
func (n *node) tellAbove() (rest Widget) {
	lazy := isLazy(n.self)
	p := n.parent
	for vouched := false; p != nil && !vouched; p = parentOf(p) {
		m, ok := p.(interface{ markMeasureDirty() bool })
		if !ok {
			continue
		}
		vouched = m.markMeasureDirty()
		if _, ok := asScroll(p); ok {
			lazy = false
		}
		lazy = lazy || isLazy(p)
		vouched = vouched && !lazy
	}
	return p
}

func isLazy(w Widget) bool {
	h, ok := w.(lazyHost)
	return ok && h.lazyBox().lazy
}

// markMeasureDirty hears that a widget below changed what it measures;
// it reports whether the widget vouches for its own answers.
func (n *node) markMeasureDirty() bool { return n.markMeasures() }

// told reports whether the widget heard of a change below since it last
// measured and arranged: it asks its children anew by itself.
func (n *node) told() bool { return n.measureDirty && n.arrangeStale }

// placeChanged marks a change of what the parent reads of the widget
// besides its measures: whether it shows, its alignment, margin, size
// bounds and expand, its CSS box. The parent lays it out anew whatever
// it measures.
func (n *node) placeChanged() {
	n.forgetMeasures()
	n.InvalidateLayout()
}

// layoutOwed reports whether the widget or one below it owes the next
// layout a measure or an arrange.
func (n *node) layoutOwed() bool {
	return n.measureDoubt || n.measureDirty || n.arrangeStale || n.subArrange
}

// settleMeasures settles what the marks since the last layout left open
// below the widget, and its own measure: its parent is told when an
// answer it has of the widget no longer holds.
func (n *node) settleMeasures() {
	if !n.measureDoubt && (!n.measureDirty || !n.measureFresh) {
		return
	}
	if debug.Enabled {
		defer verifyStanding(doubted(n, nil))
	}
	withKidStack(n.settleThrough)
}

func (n *node) settleThrough(s *kidStack) {
	n.settleBelow(s)
	if n.measureDirty && n.measureFresh {
		n.resolveMeasures()
	}
}

// settleBelow settles every widget below that a mark reached. A child it
// does not list can tell it nothing, so a doubt no child explains counts
// as a change.
func (n *node) settleBelow(s *kidStack) {
	for n.measureDoubt {
		n.measureDoubt = false
		explained := false
		if n.self != nil {
			s.each(func(kids []Widget) []Widget { return appendStyleKids(n.self, kids) }, func(k Widget) {
				kn := nodeOf(k)
				if kn == nil || !kn.layoutOwed() {
					return
				}
				explained = true
				if kn.self == nil {
					kn.self = k
				}
				if heldBack(k) || !settledVisible(k) {
					return
				}
				kn.settleThrough(s)
				n.subArrange = n.subArrange || kn.arrangeStale || kn.subArrange
			})
		}
		if !explained && !n.told() && !n.markMeasures() {
			n.tellAbove()
		}
	}
}

// resolveMeasures asks the widget again what its parent asked it, across
// first and then the oldest question before the later ones it led to, as
// a layout does, and tells the parent when an answer differs. A parent
// told already asks anew by itself.
func (n *node) resolveMeasures() {
	if n.parentNode == nil || n.parentNode.told() {
		n.forgetMeasures()
		return
	}
	was, lay := n.measures, n.layout
	n.dropMeasureCache()
	n.measureDirty, n.measureLost = false, false
	n.layout.dropExpand()
	if !n.answers(was) || lay.expandValid && (WantsExpand(n.self, Row) != lay.expandH || WantsExpand(n.self, Column) != lay.expandV) {
		n.tellAbove()
	}
}

// answers reports whether the widget answers each measure of was as it
// did.
func (n *node) answers(was [4]measureEntry) bool {
	for _, axis := range [...]Axis{Row, Column} {
		for _, e := range slices.Backward(was[:]) {
			if !e.ok || e.axis != axis {
				continue
			}
			measureOwn(n.self, axis, e.forSize)
			now, ok := n.cachedMeasure(axis, e.forSize)
			if !ok || n.seen(axis, now) != n.seen(axis, e.out) {
				return false
			}
		}
	}
	return true
}

func (n *node) cachedMeasure(axis Axis, forSize int) (Sizes, bool) {
	for _, e := range n.measures {
		if e.ok && e.axis == axis && e.forSize == forSize {
			return e.out, true
		}
	}
	return Sizes{}, false
}

// bareMeasurer is a container that asks a child for its own measure, not
// for one held to the child's size bounds.
type bareMeasurer interface{ measuresBare() }

// seen is what the parent sees of the widget's answer s along axis: s
// held to the size request, maximum and CSS sizes. Sizes that follow
// the containing block or the content hold nothing here.
func (n *node) seen(axis Axis, s Sizes) Sizes {
	if _, bare := n.parent.(bareMeasurer); bare || !inKit(n.parent) {
		return s
	}
	v := n.style(n.self)
	if !cssSized(v) {
		return n.layout.hold(axis, s)
	}
	for _, z := range sizings(&v.Layout, axis) {
		if z.Kind > style.SizingLength || z.Kind == style.SizingLength && z.Len.Relative() {
			return s
		}
	}
	bounds := resolveAxis(n.self, v, axis, indefinite)
	s = n.layout.hold(axis, s).grow(insetsAlong(n.layout.margin, axis))
	return Sizes{Min: bounds.clamp(s.Min), Nat: bounds.clamp(s.Nat)}
}

func sizings(l *style.Layout, a Axis) [3]style.Sizing {
	size, lo, hi := sizingOn(l, a)
	return [...]style.Sizing{size, lo, hi}
}

// arrangeBelow arranges the widgets below w that a layout stopped at,
// each in the place it has. It reports false when only an arrange of w
// can place one: a part w places without a slot of its own, or one w
// does not list.
func (n *node) arrangeBelow(w Widget) bool {
	n.subArrange = false
	found, placed := false, true
	withKidStack(func(s *kidStack) {
		s.each(func(kids []Widget) []Widget { return appendStyleKids(w, kids) }, func(k Widget) {
			kn := nodeOf(k)
			if kn == nil || !kn.arrangeStale && !kn.subArrange || !placed {
				return
			}
			found = true
			if heldBack(k) || !settledVisible(k) {
				return
			}
			if !kn.slotSet {
				placed = false
				return
			}
			kn.settleLag()
			arrangeSlot(k, kn.slot)
		})
	})
	return found && placed
}
