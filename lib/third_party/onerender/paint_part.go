package onerender

import (
	"math"
	"slices"
	"sort"
)

// inkSpan is how far up and down a fragment and all that hangs from it paint,
// in CSS px below the top edge of the fragment.
type inkSpan struct{ top, bottom float64 }

// everywhere is the span of what is painted whatever part is asked for: what
// it draws does not lie where its fragment does.
var everywhere = inkSpan{math.Inf(-1), math.Inf(1)}

func (s inkSpan) union(o inkSpan, y float64) inkSpan {
	return inkSpan{min(s.top, y+o.top), max(s.bottom, y+o.bottom)}
}

// paintFacts are what painting needs to know of the whole document. They hold
// until a layout or a change of paint styles.
type paintFacts struct {
	layouts  int
	repaints uint64
	// rank and blends are made when they are first asked for (see treeRank
	// and blendsInside).
	rank   []int32
	blends []bool
	// spanned says that the ink of the fragments is known, and partial that a
	// part of the document can be told from the rest by it.
	spanned, partial bool
}

// factsOf are the facts of the document as it is laid out and styled now.
// With animations the styles move with the clock, and in paged output the
// fragments change by the page.
func (p *Page) factsOf() *paintFacts {
	f := &p.facts
	if f.layouts != p.layouts || f.repaints != p.repaints || p.anim != nil || p.paged != nil {
		*f = paintFacts{layouts: p.layouts, repaints: p.repaints, rank: f.rank[:0], blends: f.blends[:0]}
	}
	return f
}

// spans finds the ink of every fragment, once for the facts, and reports
// whether a part of the document can be painted by it. It can of a page shown
// whole, which holds nothing in place while it scrolls.
func (p *Page) spans(f *paintFacts) bool {
	if f.spanned {
		return f.partial
	}
	w := inkWalk{tree: p.tree, seen: make([]bool, p.tree.Len()+1), partial: p.opts.Whole && p.anim == nil && p.paged == nil}
	if w.partial {
		w.span(p.root, 0)
	}
	f.spanned, f.partial = true, w.partial
	p.walked += w.walked
	return f.partial
}

// InkBottom is how far down a page shown whole paints beside its canvas, in CSS
// px from its top: infinitely where what it paints is not known to end.
func (p *Page) InkBottom() float64 {
	p.Layout()
	if p.root == nil || !p.spans(p.factsOf()) {
		return math.Inf(1)
	}
	f, y, canvas := p.root, p.root.Y, p.canvasSource()
	if f.isBare(canvas) && len(f.Children) == 1 {
		// The body, which may be made as tall as the viewport.
		f = f.Children[0]
		y += f.Y
	}
	if f.isBare(canvas) {
		return y + f.Children[len(f.Children)-1].among.bottom
	}
	return y + f.ink.bottom
}

// isBare reports whether f, the root or the body, paints nothing of its own but
// the background of the canvas, which comes from the element canvas.
func (f *Fragment) isBare(canvas NodeID) bool {
	if f.Kind != FragBox || len(f.Children) == 0 || paintsAnywhere(f.Box) {
		return false
	}
	st := f.Box.Style
	return st.BorderWidth == [4]float64{} && st.gap == nil && st.Paint.Outline.Style == BorderNone && len(st.Paint.BoxShadow) == 0 &&
		(f.Node == canvas || !hasBackground(st))
}

type inkWalk struct {
	tree *Tree
	// seen are the inline boxes a piece of which came before.
	seen    []bool
	partial bool
	walked  int
}

// span finds the ink of f and of all that hangs from it, whose text has the
// decorations of the boxes around f, and the ellipsis that ends its line, as
// far as deco from where it lies.
func (w *inkWalk) span(f *Fragment, deco float64) inkSpan {
	w.walked++
	if f.Kind == FragText {
		f.ink = f.textInk(deco)
		return f.ink
	}
	s := inkSpan{0, f.H}
	if f.firstBG.A > 0 {
		s = s.union(inkSpan{f.firstTop, f.firstTop + f.firstH}, 0)
	}
	anywhere := false
	if f.Box != nil {
		st := f.Box.Style
		if len(st.Paint.Backdrop) > 0 || w.joinsDeeperContext(f) {
			w.partial = false
		}
		anywhere = paintsAnywhere(f.Box)
		if d := &st.Paint.Deco; d.Lines != 0 {
			deco = max(deco, decoReach(d, decoFontSize(f.Box)))
		}
	}
	if f.Kind == FragInline {
		f.leads = !w.seen[f.Node]
		w.seen[f.Node] = true
	}
	if f.Box != nil {
		s = boxInk(f.Box, s)
	}
	if w.tree.isMarker(f) {
		s = s.union(inkSpan{-f.Box.Style.FontSize, f.H + f.Box.Style.FontSize}, 0)
	}
	if f.Kind == FragLine && f.Box.Style.Paint.TextOverflow != "" {
		deco = max(deco, f.Box.Style.FontSize)
	}
	if f.clampLine != nil {
		deco = max(deco, f.clampLine.Box.Style.FontSize)
	}
	content := s
	// The pieces of a line are painted together: a decoration of one lies on
	// the line of another.
	line := f.Kind == FragLine || f.Kind == FragInline
	top, bottom := math.Inf(1), math.Inf(-1)
	for _, c := range f.Children {
		ink, legend := w.span(c, deco), f.drawsLegend() && c.Box == f.legend.box
		content = content.union(ink, c.Y)
		if legend {
			// It neither scrolls nor is clipped with what it stands beside.
			s = s.union(ink, c.Y)
		}
		if line || legend {
			c.ink = everywhere
		}
		bottom = max(bottom, c.Y+c.ink.bottom)
		c.among.bottom = bottom
	}
	for _, c := range slices.Backward(f.Children) {
		top = min(top, c.Y+c.ink.top)
		c.among.top = top
	}
	if !f.clipY || f.Box.Style.Paint.ClipMargin != 0 {
		s = content
		if f.Box != nil && f.Box.Style.Paint.Outline.Auto {
			// It rings what overflows the box too.
			s = boxInk(f.Box, content)
		}
	}
	if anywhere {
		s = everywhere
	}
	f.ink = s
	return s
}

// joinsDeeperContext reports whether f is painted in a stacking context
// between its element and the box it hangs from, which is then painted for it
// wherever it lies itself (see painter.deferred).
func (w *inkWalk) joinsDeeperContext(f *Fragment) bool {
	if f.parent == nil || f.Kind != FragBox && f.Kind != FragInline || f.Box.Style.Position == PositionStatic && !boxEstablishesStackingContext(f.Box) {
		return false
	}
	host := f.parent
	for host.Kind != FragBox && host.parent != nil {
		host = host.parent
	}
	for a := f.Box.Parent; a != nil && a != host.Box; a = a.Parent {
		if a.Style != nil && boxEstablishesStackingContext(a) {
			return true
		}
	}
	return false
}

// paintsAnywhere reports whether what a box paints is moved from where its
// fragment lies, or reaches as far from it as its content says.
func paintsAnywhere(b *Box) bool {
	ps := &b.Style.Paint
	return b.Style.Transform != "" || b.Style.SVGOverflowShown ||
		len(ps.Filter) > 0 || ps.FilterRef != "" || ps.BorderImage != nil || ps.BorderShape != nil
}

// boxInk is s, the ink of a box, with what the box draws around that.
func boxInk(b *Box, s inkSpan) inkSpan {
	ps := &b.Style.Paint
	var up, down float64
	if o := &ps.Outline; o.Style != BorderNone {
		up = o.Width + math.Abs(o.Offset)
		down = up
	}
	for i := range ps.BoxShadow {
		if sh := &ps.BoxShadow[i]; !sh.Inset {
			reach := shadowReach(sh)
			up, down = max(up, reach-sh.Y), max(down, reach+sh.Y)
		}
	}
	if cb := b.collB; cb != nil {
		reach := slices.Max(cb.half[:])
		up, down = max(up, reach), max(down, reach+cb.gapBelow)
	}
	return inkSpan{s.top - up, s.bottom + down}
}

// shadowReach is how far a shadow reaches beside what casts it, before its
// offset.
func shadowReach(s *ShadowSpec) float64 { return math.Abs(s.Spread) + 2*s.Blur }

// textInk is how far a text fragment paints, whose glyphs lie on its line,
// with decorations as far as deco from that.
func (f *Fragment) textInk(deco float64) inkSpan {
	up, down := deco, deco
	if f.Box == nil {
		return inkSpan{-up, f.H + down}
	}
	st := f.Box.Style
	for i := range st.Paint.TextShadow {
		sh := &st.Paint.TextShadow[i]
		up, down = max(up, deco+shadowReach(sh)-sh.Y), max(down, deco+shadowReach(sh)+sh.Y)
	}
	if st.Emph.Mark != "" {
		up += rubyAnnotationExtent(f, false)
		down += rubyAnnotationExtent(f, true)
	}
	return inkSpan{-up, f.H + down}
}

// decoReach is how far from the line of its text a decoration may lie, size
// the font size it follows.
func decoReach(d *DecorationSpec, size float64) float64 {
	reach := 2*size + float64(4*math.Abs(d.Thickness))
	if !math.IsNaN(d.Offset) {
		reach += math.Abs(d.Offset)
	}
	return reach
}

// shows reports whether f, whose parent's top edge is at y, may paint in the
// part painted.
func (q *painter) shows(f *Fragment, y float64) bool {
	return !q.culls || y+f.Y+f.ink.bottom >= 0 && y+f.Y+f.ink.top <= q.part.H
}

// showing are the children of f less those at either end that paint above and
// below the part. y is where f's top edge is, moved by how far f is scrolled.
func (q *painter) showing(f *Fragment, y float64) []*Fragment {
	kids := f.Children
	if q.culls {
		kids = kids[sort.Search(len(kids), func(i int) bool { return y+kids[i].among.bottom >= 0 }):]
		kids = kids[:sort.Search(len(kids), func(i int) bool { return y+kids[i].among.top > q.part.H })]
	}
	return kids
}
