package widget

import (
	"cmp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

// Work is what widgets cost between two readings: the measures their
// caches could not answer, the arranges, the restyles and the paints.
type Work struct {
	Measures, Arranges, Restyles, Paints int
}

// Plus is both costs together.
func (w Work) Plus(o Work) Work {
	return Work{
		Measures: w.Measures + o.Measures, Arranges: w.Arranges + o.Arranges,
		Restyles: w.Restyles + o.Restyles, Paints: w.Paints + o.Paints,
	}
}

func (w Work) minus(o Work) Work {
	return Work{
		Measures: w.Measures - o.Measures, Arranges: w.Arranges - o.Arranges,
		Restyles: w.Restyles - o.Restyles, Paints: w.Paints - o.Paints,
	}
}

// Inspected is one widget of an inspected tree as its last pass left it.
type Inspected struct {
	Widget Widget
	// Depth is the nesting level; a root is 0.
	Depth int
	// Bounds is where the widget is laid out, and Shown the part of it
	// the clips above let through: empty for a widget not on screen.
	Bounds, Shown render.Rect
	// Work is what the widget cost since the reading before.
	Work Work
}

// Inspection reads trees for the inspector: which widgets are on screen
// and where, and which did the work since the last reading. It takes in
// the widgets a container keeps out of the Children walks (a TabView's
// other pages), and reads the counters the frame gates read, so a tree is
// charged nothing for being inspected and holds nothing for it. Reading
// neither settles, restyles nor lays anything out.
//
// It is for one loop goroutine, as the trees are.
type Inspection struct {
	roots []Widget
	// seen is each widget's counters at the last reading. A widget not in
	// it is new, and charged all it ever did.
	seen, next map[*node]Work
	paints     paintCounts
	list       []Inspected
}

// paintCounts counts paints by widget: a tree holds one while it is
// inspected.
type paintCounts map[*node]int

// notePaint counts a paint of n's in its tree's log.
func (n *node) notePaint() {
	if t := n.knownTree(); t != nil && t.paints != nil {
		t.paints[n]++
	}
}

// Inspect starts inspecting the trees under roots. The first reading
// charges them everything they ever did.
func Inspect(roots ...Widget) *Inspection {
	i := &Inspection{seen: map[*node]Work{}, next: map[*node]Work{}, paints: paintCounts{}}
	i.follow(roots)
	return i
}

// End stops inspecting: the trees count their paints no more.
func (i *Inspection) End() { i.follow(nil) }

// follow makes roots the trees whose paints the log counts.
func (i *Inspection) follow(roots []Widget) {
	for _, r := range i.roots {
		if n := nodeOf(r); n != nil {
			n.scratch().paints = nil
		}
	}
	i.roots = append(i.roots[:0], roots...)
	for _, r := range i.roots {
		if n := nodeOf(r); n != nil {
			n.scratch().paints = i.paints
		}
	}
}

// Painting forgets the paints counted so far: a pass about to paint
// starts anew, one that was refused having shown nothing.
func (i *Inspection) Painting() { clear(i.paints) }

// Read is every widget of the trees under roots in paint order, each with
// its work since the last reading. The list is the inspection's, valid
// until its next reading.
func (i *Inspection) Read(roots ...Widget) []Inspected {
	if !slices.EqualFunc(i.roots, roots, sameWidget) {
		i.follow(roots)
	}
	clear(i.next)
	clear(i.list)
	i.list = i.list[:0]
	withKidStack(func(s *kidStack) {
		for _, r := range roots {
			i.read(s, r, inspectedPlace{shown: true})
		}
	})
	i.seen, i.next = i.next, i.seen
	clear(i.paints)
	return i.list
}

// Uncounted runs do, a read of the trees that may lay out what a scroll
// left waiting, and charges what it cost them to no one.
func (i *Inspection) Uncounted(do func()) {
	before := i.counters()
	do()
	for n, after := range i.counters() {
		if was, known := i.seen[n]; known {
			i.seen[n] = was.Plus(after.minus(before[n]))
		}
	}
}

func (i *Inspection) counters() map[*node]Work {
	all := make(map[*node]Work, len(i.seen))
	withKidStack(func(s *kidStack) {
		for _, r := range i.roots {
			countBelow(s, r, all)
		}
	})
	return all
}

func countBelow(s *kidStack, w Widget, all map[*node]Work) {
	if n := nodeOf(w); n != nil {
		all[n] = n.workDone()
	}
	s.each(func(kids []Widget) []Widget { return appendStyleKids(w, kids) }, func(k Widget) {
		if k != nil {
			countBelow(s, k, all)
		}
	})
}

// workDone is what n's counters hold.
func (n *node) workDone() Work {
	return Work{Measures: n.measureMisses, Arranges: n.arranges, Restyles: n.restyles}
}

// inspectedPlace is what the containers above a widget make of its place:
// how deep it is, whether they show it, the clip they hold it in, and how
// far scrolls moved it since its bounds were recorded.
type inspectedPlace struct {
	depth   int
	shown   bool
	clip    render.Rect
	clipped bool
	shift   viewShift
}

func (at inspectedPlace) visible(r render.Rect) render.Rect {
	switch {
	case !at.shown:
		return render.Rect{}
	case at.clipped:
		return r.Intersect(at.clip)
	}
	return r
}

func (i *Inspection) read(s *kidStack, w Widget, at inspectedPlace) {
	n := nodeOf(w)
	under := at
	if n != nil {
		under = i.readNode(n, w, at)
	}
	shower, picks := w.(childShower)
	s.each(func(kids []Widget) []Widget { return appendPaintKids(w, kids) }, func(k Widget) {
		if k == nil {
			return
		}
		below := under
		below.shown = below.shown && !heldBack(k) && (!picks || shower.showsChild(k))
		i.read(s, k, below)
	})
}

// readNode records w at its place and returns the place of its children.
func (i *Inspection) readNode(n *node, w Widget, at inspectedPlace) inspectedPlace {
	lag, _ := n.lag()
	at.shift.dx += lag.dx
	at.shift.dy += lag.dy
	v := n.lastStyle()
	at.shown = at.shown && !turnedInvisible(w) && displays(v) && !n.culled
	bounds := n.bounds.Shifted(at.shift.dx, at.shift.dy)
	shown := render.Rect{}
	if v.Layout.Visibility == style.VisibilityVisible {
		shown = at.visible(bounds)
	} else if _, contents := w.(contentsHost); !contents {
		at.shown = false
	}
	done := n.workDone()
	work := done.minus(i.seen[n])
	work.Paints = i.paints[n]
	i.next[n] = done
	i.list = append(i.list, Inspected{Widget: outerOf(w), Depth: at.depth, Bounds: bounds, Shown: shown, Work: work})
	at.depth++
	if dc, ok := w.(damageClipper); ok && at.shown {
		if clip, clips, _ := dc.damageClip(); clips {
			clip = clip.Shifted(at.shift.dx, at.shift.dy)
			at.clip, at.clipped = at.visible(clip), true
		}
	}
	return at
}

// paintOrderer is a container that stacks its children in an order other
// than the tree's.
type paintOrderer interface {
	// appendPaintOrder appends the children, the one painted last last.
	appendPaintOrder(buf []Widget) []Widget
}

// appendPaintKids appends every widget hanging off w onto buf in the
// order they paint.
func appendPaintKids(w Widget, buf []Widget) []Widget {
	if o, ok := w.(paintOrderer); ok {
		return o.appendPaintOrder(buf)
	}
	return appendStyleKids(w, buf)
}

// PickInspected is the index in list, a reading's, of the topmost widget
// showing at p, the deepest of those painted over one another; -1 when
// none does. It goes by what is on screen alone, so it finds a widget
// input passes through or by, a disabled one or a Button's label, and
// asks no widget.
func PickInspected(list []Inspected, p Point) int {
	for i, in := range slices.Backward(list) {
		if in.Shown.Contains(p.X, p.Y) && !cutOut(in.Widget, p) {
			return i
		}
	}
	return -1
}

// cutOut is clippedOut by the styles the widgets last computed.
func cutOut(w Widget, p Point) bool {
	for ; w != nil; w = parentOf(w) {
		if n := nodeOf(w); n != nil && n.clipsOut(n.lastStyle(), p) {
			return true
		}
	}
	return false
}

// CSSNode is w as a selector names it: its element, `#id` and classes.
func CSSNode(w Widget) string {
	n := nodeOf(w)
	if n == nil {
		return ""
	}
	var node strings.Builder
	node.WriteString(cmp.Or(n.elementOf(w), "*"))
	if n.id != "" {
		node.WriteString("#" + n.id)
	}
	for _, class := range n.classes.list() {
		node.WriteString("." + class)
	}
	return node.String()
}

// Measured is one request a widget answers from its cache: along Axis
// with the other axis at ForSize, Unknown when it was not given.
type Measured struct {
	Axis    Axis
	ForSize int
	Sizes   Sizes
}

// CachedMeasures is the requests w answers without measuring again, the
// last asked for first.
func CachedMeasures(w Widget) []Measured {
	n := nodeOf(w)
	if n == nil || !n.measureFresh {
		return nil
	}
	var out []Measured
	for _, e := range n.measures {
		if e.ok {
			out = append(out, Measured{Axis: e.axis, ForSize: e.forSize, Sizes: e.out})
		}
	}
	return out
}

// ComputedStyle is w's style as it last computed: the properties its own
// rules declared, and those it inherited.
func ComputedStyle(w Widget) (own, inherited []style.Computed) {
	n := nodeOf(w)
	if n == nil {
		return nil, nil
	}
	v := n.lastStyle()
	mine := v.Set.And(v.Own)
	return v.Listing(mine), v.Listing(v.Set.AndNot(mine))
}
