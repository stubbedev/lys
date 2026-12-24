package widget

import (
	"math"
	"reflect"
	"runtime"
	"sync"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

type inkBounder interface {
	ownInk() (owner Widget, reach render.Insets, closed bool)
}

type inkClipper interface{ clipsInk() bool }

type inkOverhanger interface {
	inkOverhang() (reach render.Insets, known bool)
}

func (l *Label) inkOverhang() (render.Insets, bool) {
	ascii := true
	for _, r := range l.shown() {
		if r >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return render.Insets{}, true
	}
	reach, known := l.shaped.InkOverhang()
	if short := l.shaped.LineHeight() - l.bounds.H; short > 0 {
		reach.Top += short
		reach.Bottom += short
	}
	return reach, known
}

//nolint:unparam
func (b *Box) ownInk() (Widget, render.Insets, bool) {
	return b, render.Insets{}, len(b.departing) == 0
}

func (b *Box) clipsInk() bool {
	v := b.style(b)
	return v.Has(style.PropOverflowX) && v.Layout.OverflowX.Clips() && v.Has(style.PropOverflowY) && v.Layout.OverflowY.Clips()
}

func (s *Scroll) ownInk() (Widget, render.Insets, bool) { return s, render.Insets{}, true }
func (s *Scroll) clipsInk() bool {
	axes := s.clipAxes()
	return axes[0] && axes[1]
}

func (l *List) ownInk() (Widget, render.Insets, bool) { return l, render.Insets{}, true }
func (l *List) clipsInk() bool                        { return true }

func (r *listRow) ownInk() (Widget, render.Insets, bool) { return r, render.Insets{}, true }

func (s *Separator) ownInk() (Widget, render.Insets, bool) { return s, render.Insets{}, true }

func (s *Spinner) ownInk() (Widget, render.Insets, bool) { return s, render.Insets{}, true }

func (b *Button) ownInk() (Widget, render.Insets, bool) { return b, render.Insets{}, true }

func (g *Grid) ownInk() (Widget, render.Insets, bool) { return g, render.Insets{}, true }

func (f *FlowBox) ownInk() (Widget, render.Insets, bool) { return f, render.Insets{}, true }

func (c *FlowBoxChild) ownInk() (Widget, render.Insets, bool) { return c, render.Insets{}, true }

func (l *ListBox) ownInk() (Widget, render.Insets, bool) { return l, render.Insets{}, true }

func (r *ListBoxRow) ownInk() (Widget, render.Insets, bool) { return r, render.Insets{}, true }

func (c *composite) ownInk() (Widget, render.Insets, bool) { return c, render.Insets{}, true }

func (l *itemLine) ownInk() (Widget, render.Insets, bool) { return l, render.Insets{}, true }

func (o *Overlay) ownInk() (Widget, render.Insets, bool) { return o, render.Insets{}, true }

func (s *Stack) ownInk() (Widget, render.Insets, bool) { return s, render.Insets{}, true }

func (d *DrawingArea) ownInk() (Widget, render.Insets, bool) { return d, render.Insets{}, true }

func (s *Spacer) ownInk() (Widget, render.Insets, bool) { return s, render.Insets{}, true }

func (s *ColorSwatch) ownInk() (Widget, render.Insets, bool) { return s, render.Insets{}, true }

// ownInk of a switch reaches as far as its knob's shadow and outline
// would from the track's edge, wherever the knob slides. A part's
// style is read as it last settled: ink settles inside a restyle, and a
// part's restyle settles its owner's ink again.
func (s *Switch) ownInk() (Widget, render.Insets, bool) {
	return s, inkOf(s.knob.lastStyle()), true
}

func (s *Symbol) ownInk() (Widget, render.Insets, bool) {
	return s, symbolReach(s.bounds, s.size), true
}

// symbolReach is how far paintSymbol's strokes in b, at most size wide,
// may pass b's edges: they keep within 2.2 times the glyph's radius of
// its center and the stroke's antialiasing, symbolInkPad at scale 1,
// and the radius is a third of b's shorter side or less.
func symbolReach(b render.Rect, size int) render.Insets {
	return render.UniformInsets(min(b.W, b.H, size)/3 + atScale(symbolInkPad))
}

// symbolInkPad is the antialiasing a symbol's stroke adds past its
// radius at scale 1.
const symbolInkPad = 2

// ownInk of a closed dropdown is its face: the face button's box with
// its shadow and outline, the selection's glyphs, and the chevron. An
// open one stays unbounded while its list shows.
func (d *Dropdown) ownInk() (Widget, render.Insets, bool) {
	reach := inkOf(d.faceBtn.lastStyle()).Union(render.UniformInsets(int(math.Ceil(d.sizePx))))
	return d, reach, !d.Opened()
}

// ownInk of an entry is its field, which clips its text, selection and
// caret to the field, while no completion list hangs below it.
//
//nolint:unparam
func (e *Entry) ownInk() (Widget, render.Insets, bool) {
	return e, render.Insets{}, !e.completionOpen()
}

func (b *CenterBox) ownInk() (Widget, render.Insets, bool) { return b, render.Insets{}, true }

// ownInk of a sheet is its content's while no panel shows over it; a
// showing panel slides in from past its edge.
//
//nolint:unparam
func (s *Sheet) ownInk() (Widget, render.Insets, bool) { return s, render.Insets{}, !s.showing() }

// ownInk of a segment indicator reaches as far as its drop's shadow and
// outline, read from the drop's settled style, inside the indicator.
func (s *SegmentIndicator) ownInk() (Widget, render.Insets, bool) {
	var reach render.Insets
	if s.drop != nil {
		reach = inkOf(s.drop.lastStyle())
	}
	return s, reach, true
}

// ownInk of a chip box is its chips' while no drag shows its drop
// indicator, which may sit in the gap before the first chip.
//
//nolint:unparam
func (b *ChipBox) ownInk() (Widget, render.Insets, bool) { return b, render.Insets{}, b.dropAt < 0 }

// ownInk of a revealer is its slot's while it paints the child there:
// at rest, fading, collapsing or sliding, which clips to the slot. A
// transform that scales, turns or swings the child leaves it unbounded.
//
//nolint:unparam
func (r *Revealer) ownInk() (Widget, render.Insets, bool) {
	return r, render.Insets{}, r.paintsInSlot()
}

func (r *Revealer) paintsInSlot() bool {
	t := r.shownTransition()
	switch {
	case r.child == nil, !r.shows(), t == RevealNone, t == RevealFade, r.progress >= 1, r.collapses():
		return true
	}
	switch t {
	case RevealSlideUp, RevealSlideDown, RevealSlideLeft, RevealSlideRight:
		return true
	}
	return false
}

// ownInk of a rich label reaches as far as its runs, as its last
// layout placed them, pass its box.
func (l *RichLabel) ownInk() (Widget, render.Insets, bool) {
	return l, reachPast(l.runsInk, l.bounds), true
}

// reachPast is how far r reaches past each edge of box.
func reachPast(r, box render.Rect) render.Insets {
	if r.Empty() {
		return render.Insets{}
	}
	return render.Insets{
		Top: max(0, box.Y-r.Y), Left: max(0, box.X-r.X),
		Bottom: max(0, r.Y+r.H-box.Y-box.H), Right: max(0, r.X+r.W-box.X-box.W),
	}
}

func (i *Icon) ownInk() (Widget, render.Insets, bool) {
	v := i.style(i)
	if v.Has(style.PropIconTransform) && v.IconXform.M != render.Identity {
		return i, render.Insets{}, false
	}
	nat := i.natural()
	over := max(nat.W-i.bounds.W, nat.H-i.bounds.H, 0)/2 + 1
	return i, render.UniformInsets(over), true
}

func (l *Label) ownInk() (Widget, render.Insets, bool) {
	v := l.style(l)
	if l.pseudo != nil || v.TextShadow.N > 0 || l.shaped == nil || hasCombiningMark(l.shown()) || !l.textFits(v) {
		return l, render.Insets{}, false
	}
	return l, render.UniformInsets(2 * int(math.Ceil(fontPx(v, l.sizePx)))), true
}

// textFits reports whether the text's rows stay inside the label: a
// single line no wider than its bounds, wrapped rows no wider than its
// content box and no more than it holds.
func (l *Label) textFits(v *style.Values) bool {
	if !l.multiline(v) {
		return l.shaped.Advance() <= float64(l.bounds.W)
	}
	b := boxOf(v, render.Insets{})
	content := b.padding.Shrink(b.border.Shrink(l.bounds))
	lines := l.wrapped(float64(content.W))
	if len(lines)*l.lineBox(v) > content.H {
		return false
	}
	face, px := l.effStyleIn(v)
	indent := l.indentOf(v)
	for i, ln := range lines {
		adv := face.Shape(ln, px).Advance()
		if i == 0 {
			adv += indent
		}
		if adv > float64(content.W) {
			return false
		}
	}
	return true
}

// paintsAs reports whether self paints exactly as owner, a widget it
// embeds: no type on the way down from self to owner's declares a Paint
// of its own, so self.Paint is owner's, and so is its ink. An app's
// widget built on a kit widget is the usual case. The answer is per pair
// of types, kept once found.
func paintsAs(self, owner Widget) bool {
	key := [2]reflect.Type{reflect.TypeOf(self), reflect.TypeOf(owner)}
	paintPromotion.mu.Lock()
	defer paintPromotion.mu.Unlock()
	ok, known := paintPromotion.of[key]
	if !known {
		ok = embedsPaintOf(key[0], key[1])
		paintPromotion.of[key] = ok
	}
	return ok
}

var paintPromotion = struct {
	mu sync.Mutex
	of map[[2]reflect.Type]bool
}{of: map[[2]reflect.Type]bool{}}

// embedsPaintOf reports whether t, a struct or a pointer to one,
// reaches owner through embedded fields whose types, like t, only
// promote Paint.
func embedsPaintOf(t, owner reflect.Type) bool {
	if t == owner {
		return true
	}
	st := t
	if st.Kind() == reflect.Pointer {
		st = st.Elem()
	}
	if st.Kind() != reflect.Struct || !promotesPaint(t) {
		return false
	}
	for f := range st.Fields() {
		if !f.Anonymous {
			continue
		}
		ft := f.Type
		if ft.Kind() == reflect.Struct {
			ft = reflect.PointerTo(ft)
		}
		if embedsPaintOf(ft, owner) {
			return true
		}
	}
	return false
}

// promotesPaint reports whether t's Paint is one the compiler promoted
// from an embedded field rather than one t declares: a promoted method
// is a generated wrapper, which has no source file.
func promotesPaint(t reflect.Type) bool {
	m, ok := t.MethodByName("Paint")
	if !ok {
		return false
	}
	pc := m.Func.Pointer()
	file, _ := runtime.FuncForPC(pc).FileLine(pc)
	return file == "<autogenerated>"
}

// focusInk is the reach of a focus ring past its owner's border box.
func focusInk() render.Insets { return render.UniformInsets(atScale(FocusRingWidth)) }

// computeInk derives the node's own ink from its bounds. A hidden
// widget paints nothing, and a plain style part's ink is its owner's,
// which paints it: both are closed with no ink at all. A part type with
// a Paint of its own (a slider's trough) is a widget like any other.
func (n *node) computeInk() {
	n.inkClosed = false
	n.setInkClips(false)
	self := n.self
	if _, part := self.(*stylePart); part || n.inkHidden() {
		n.inkClosed, n.inkBox, n.solidBox = true, render.Rect{}, render.Rect{}
		return
	}
	b, ok := self.(inkBounder)
	if !ok || n.inkNodeless() || n.opensInk(self) {
		return
	}
	owner, reach, closed := b.ownInk()
	if !closed || owner != self && !paintsAs(self, owner) {
		return
	}
	n.inkClosed = true
	n.inkBox = focusInk().Grow(n.ink.Grow(reach.Grow(n.bounds)))
	n.solidBox = n.ink.Grow(n.bounds)
	if t, ok := self.(inkOverhanger); ok {
		if reach, known := t.inkOverhang(); known {
			n.solidBox = n.ink.Grow(reach.Grow(n.bounds))
		} else {
			n.solidBox = n.inkBox
		}
	}
	if c, ok := self.(inkClipper); ok {
		n.setInkClips(c.clipsInk())
	}
}

// inkHidden reports a node hidden by SetVisible or by the display: none
// it last computed, read without computing its style: ink settles in
// the middle of a restyle and an arrange.
func (n *node) inkHidden() bool {
	v := n.lastStyle()
	return n.hidden || v.Has(style.PropDisplay) && v.Layout.Display == style.DisplayNone
}

func (n *node) opensInk(self Widget) bool {
	if n.sharedTagOf() != "" || n.motion() != nil || n.anims != nil || n.transitioning() || n.pseudo != nil {
		return true
	}
	v := n.style(self)
	return v.Has(style.PropTransform) || v.Has(style.PropBackdropFilter) || n.effLayoutMotion(self) != LayoutMotionNone
}

// settleInk derives the node's ink and carries it up. An Arrange
// settles this way: the children it arranges next carry theirs up.
func (n *node) settleInk() {
	n.computeInk()
	n.bubbleInk()
}

// resettleInk is settleInk for a change no arrange of the children
// follows, a restyle, a show or a state the ink reads: the ink the
// children carried up stays. It is in the node's last ink, which the new
// one keeps; a node that held none, shown again or settled for the
// first time, or was unbounded, which a child or its own paint may have
// made it, folds the children's in from where they last settled. A
// node no layout has read yet holds no ink to settle, and reads no
// style for it: its first arrange settles it. One it bounds again owes
// the branch a damage walk, which may bound what it had unbounded above
// it (closeInk).
func (n *node) resettleInk() {
	if n.cs == nil && n.unlaid() {
		return
	}
	was, box, solid := n.inkClosed, n.inkBox, n.solidBox
	n.computeInk()
	switch {
	case !n.inkClosed || n.inkBox.Empty():
	case box.Empty() || !was:
		n.foldKidsInk()
	default:
		n.inkBox = n.inkBox.Union(box)
		n.solidBox = n.solidBox.Union(solid)
	}
	if n.inkClosed && !was && n.arranges > 0 {
		n.markBranchDamaged()
	}
	n.bubbleInk()
}

// closeInk bounds an unbounded ink again once what unbounded it is
// over: a fade that ended, on n or below it. No arrange follows a
// repaint, so the damage walk asks every unbounded widget it leaves,
// its children before it: those the walk visits have been asked, those
// n hides from it (a stack's page not on show) are asked here.
func (n *node) closeInk() {
	n.computeInk()
	if !n.inkClosed {
		return
	}
	withKidStack(func(s *kidStack) {
		s.each(func(kids []Widget) []Widget { return appendStyleKids(n.self, kids) }, func(k Widget) {
			if kn := nodeOf(k); kn != nil && kn != n && !kn.inkClosed && kn.damageStale && kn.arranges > 0 {
				kn.closeInk()
			}
		})
	})
	n.foldKidsInk()
}

// foldKidsInk takes the ink of the widgets n arranges into its own,
// bounded so far.
func (n *node) foldKidsInk() {
	if !n.inkClosed || n.inkBox.Empty() {
		return
	}
	self := n.self
	withKidStack(func(s *kidStack) {
		s.each(func(kids []Widget) []Widget { return appendStyleKids(self, kids) }, func(k Widget) {
			kn := nodeOf(k)
			if !n.inkClosed || kn == nil || kn == n || kn.inkHidden() || heldBack(k) {
				return
			}
			kn.settleLag()
			switch {
			case !kn.inkClosed:
				n.inkClosed = false
			case !n.inkClips():
				n.inkBox = n.inkBox.Union(kn.inkBox)
				n.solidBox = n.solidBox.Union(kn.solidBox)
			}
		})
	})
	if s, ok := self.(inkNoter); ok && n.inkClosed {
		s.renoteKidInk()
	}
}

func (n *node) bubbleInk() {
	if n.inkHidden() {
		return
	}
	box, solid, closed := n.inkBox, n.solidBox, n.inkClosed
	noteKidInk(n.parent, n)
	for p := n.parent; p != nil; p = parentOf(p) {
		pn := nodeOf(p)
		switch {
		case pn == nil:
		case pn.inkHidden():
			return
		case !closed && !pn.inkClosed:
			return
		case !closed:
			pn.inkClosed = false
			noteKidInk(parentOf(p), pn)
		case pn.inkClips() || !pn.inkClosed || (box.Intersect(pn.inkBox) == box && solid.Intersect(pn.solidBox) == solid):
			return
		default:
			pn.inkBox = pn.inkBox.Union(box)
			pn.solidBox = pn.solidBox.Union(solid)
			noteKidInk(parentOf(p), pn)
		}
	}
}

func inkOutsideClip(cv *render.Canvas, n *node) bool {
	if !n.inkClosed || !n.culls() {
		return false
	}
	clip := cv.Clip()
	return cv.MapRect(n.inkBox).Intersect(clip).Empty()
}
