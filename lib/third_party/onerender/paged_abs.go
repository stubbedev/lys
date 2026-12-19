package onerender

import (
	"math"
	"sort"
)

// Absolutely positioned boxes in paged media follow the pages, not the cuts
// of the in-flow content. The pages of a document stack into one tall space
// in which page k starts where page k-1's block size ends; a box is placed
// in that space relative to where its containing block began, and is
// fragmented along the pages it reaches on its own (CSS Position 3 section
// 3.1 and CSS Fragmentation 3 section 3: a positioned box is fragmented
// with its containing block; observed in browsers, which lay out
// out-of-flow boxes independently of where in-flow content breaks).

// absBox is an absolutely positioned box of a strip and where its parent
// stands: x is the parent's left edge in the strip's frame and top its strip
// offset.
type absBox struct {
	f      *Fragment
	x, top float64
}

// hasPageEffects reports whether a box does something to its descendants'
// painting that taking an absolutely positioned one out of it would lose:
// a transform or other containing block for fixed boxes, a clip, or a
// group.
func hasPageEffects(st *Style) bool {
	return isFixedContainingBlock(st) || st.ClipPath != "" || st.Opacity != 1 ||
		st.OverflowX != OverflowVisible || st.OverflowY != OverflowVisible
}

// findAbs lists the absolutely positioned boxes of a strip that pages can
// place themselves: those whose ancestors, the root excepted, neither
// transform, clip nor group. The walk is bounded by maxDepth and does not
// enter monolithic boxes, which are copied whole.
func findAbs(strip *Fragment, maxDepth int) []absBox {
	type item struct {
		f      *Fragment
		x, top float64
		depth  int
	}
	var out []absBox
	stack := []item{{strip, strip.X, 0, 0}}
	budget := 1 << 20
	for len(stack) > 0 && budget > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, c := range it.f.Children {
			budget--
			if c.Kind != FragBox || c.Box == nil {
				continue
			}
			st := c.Box.Style
			switch {
			case st.Position == PositionFixed:
			case st.Position == PositionAbsolute:
				out = append(out, absBox{c, it.x, it.top})
			case it.depth < maxDepth && !isMonolithicIn(c, FragmentPages) && !hasPageEffects(st):
				stack = append(stack, item{c, it.x + c.X, it.top + c.Y, it.depth + 1})
			}
		}
	}
	return out
}

// absPlacement is what placing the boxes of one strip on its pages needs:
// the strip offset each page starts at, its block size, where the root piece
// sits in it and the offset the page has in the stacked space.
type absPlacement struct {
	lo, size, rootY, base []float64
	// limit is the most pages the strip's group may grow to.
	limit int
	// breaks are the break points of the strip.
	breaks []BreakPoint
}

// precedesBreak reports whether box a sits, in the document, between the
// two in-flow blocks of the forced break that starts page m.
func (ap *absPlacement) precedesBreak(a *Fragment, m int) bool {
	if a.Box == nil || a.Box.Parent == nil {
		return false
	}
	var pt *BreakPoint
	for i := range ap.breaks {
		if b := &ap.breaks[i]; b.Forced && b.la != nil && b.lb != nil && math.Abs(b.Start-ap.lo[m]) < fragEps {
			pt = b
			break
		}
	}
	if pt == nil {
		return false
	}
	sibs := a.Box.Parent.Children
	idx := -1
	for i, c := range sibs {
		if c == a.Box {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	var prev, next *Box
	for i := idx - 1; i >= 0 && prev == nil; i-- {
		if !sibs[i].OutOfFlow {
			prev = sibs[i]
		}
	}
	for i := idx + 1; i < len(sibs) && next == nil; i++ {
		if !sibs[i].OutOfFlow {
			next = sibs[i]
		}
	}
	return prev != nil && next != nil && boxWithin(pt.la, prev) && boxWithin(pt.lb, next)
}

// boxWithin reports whether b is box anc or lies inside it.
func boxWithin(b, anc *Box) bool {
	for depth := 0; b != nil && depth < 4096; depth, b = depth+1, b.Parent {
		if b == anc {
			return true
		}
	}
	return false
}

// sizeAt, baseAt and rootAt give the block size, stacked offset and root
// offset of page m; pages past the last one the strip has repeat its size
// and have no root piece.
func (ap *absPlacement) sizeAt(m int) float64 { return ap.size[min(m, len(ap.size)-1)] }

func (ap *absPlacement) baseAt(m int) float64 {
	if n := len(ap.base); m >= n {
		return ap.base[n-1] + float64(float64(m-n+1)*ap.size[n-1])
	}
	return ap.base[m]
}

func (ap *absPlacement) rootAt(m int) float64 {
	if m >= len(ap.rootY) {
		return 0
	}
	return ap.rootY[m]
}

// virtual maps a strip offset to the stacked space.
func (ap *absPlacement) virtual(s float64) float64 {
	k := sort.Search(len(ap.lo), func(i int) bool { return ap.lo[i] > s+fragEps }) - 1
	if k < 0 {
		k = 0
	}
	return ap.base[k] + ap.rootY[k] + s - ap.lo[k]
}

// pageAt returns the page of the stacked space that holds v: the last page
// when v lies below all of them, -1 above the first.
func (ap *absPlacement) pageAt(v float64) int {
	if v < ap.base[0]-fragEps {
		return -1
	}
	if n := len(ap.base); v >= ap.base[n-1]+ap.size[n-1]-fragEps {
		// Below the pages there are: pages of the same size would hold it.
		return min(n-1+int((v-ap.base[n-1])/math.Max(ap.size[n-1], 1)), ap.limit-1)
	}
	k := sort.Search(len(ap.base), func(i int) bool { return ap.base[i] > v+fragEps }) - 1
	return max(k, 0)
}

// pieces cuts the boxes into the pages they reach. Piece i of the result
// belongs to page i of the placement; each is positioned in the page area's
// frame less rootY (the offset of the page's root piece). Unplaced boxes
// give nothing.
func (pg *paginator) absPieces(boxes []absBox, ap *absPlacement, shX float64) [][]*Fragment {
	n := len(ap.lo)
	out := make([][]*Fragment, n)
	grow := func(m int) {
		for len(out) <= m {
			out = append(out, nil)
		}
	}
	maxDepth := pg.p.limits.MaxBoxDepth
	for _, ab := range boxes {
		a := ab.f
		// A box with an offset along the block axis sits where that offset puts
		// it from its containing block's first fragment; one without keeps the
		// place where it would have been in the flow.
		v := ap.virtual(ab.top) + a.Y
		if st := a.Box.Style; st.Inset[EdgeTop].IsAuto() && st.Inset[EdgeBottom].IsAuto() {
			v = ap.virtual(ab.top + a.Y)
		}
		reach := math.Max(a.H, subtreeReach(a, maxDepth))
		m0 := ap.pageAt(v)
		if m0 > 0 && m0 < len(ap.lo) && v == ap.virtual(ab.top+a.Y) && ap.precedesBreak(a, m0) {
			// Between the two blocks a forced break parts, the box stays with the
			// block above: its static position is where that page's flow ends,
			// not where the next page's flow begins.
			m0--
			v = ap.base[m0] + ap.rootY[m0] + ab.top + a.Y - ap.lo[m0]
		}
		if m0 < 0 {
			// Starts above the first page: only what reaches into it shows.
			if v+reach <= ap.base[0]+fragEps {
				continue
			}
			m0 = 0
		}
		x := ab.x + a.X - shX
		if isMonolithicIn(a, FragmentPages) || a.H <= 0 {
			// A box that does not break shows whole on every page it reaches,
			// cut by the page.
			for m := m0; m < ap.limit && ap.baseAt(m) < v+reach-fragEps; m++ {
				grow(m)
				cc := copyFragment(a)
				cc.X, cc.Y = x, v-ap.baseAt(m)-ap.rootAt(m)
				out[m] = append(out[m], cc)
				if a.H <= 0 {
					break
				}
			}
			continue
		}
		fr := collectBreaks(a, FragmentPages, maxDepth, pg.nameFn, WritingModeHorizontalTb, nil)
		fr.contentEnd, fr.sliceOverflow = reach, true
		start := 0.0
		for j, m := 0, m0; m < ap.limit; j, m = j+1, m+1 {
			grow(m)
			h := ap.sizeAt(m)
			y := 0.0
			if j == 0 {
				if v > ap.baseAt(m) {
					y = v - ap.baseAt(m)
				}
				h -= y
			}
			if v < ap.baseAt(m)-fragEps && j == 0 {
				// The box began above this page; its first piece shows what
				// lies below the page's top.
				start = ap.baseAt(m) - v
			}
			cut, next, done := fr.Next(start, math.Max(h, 1), m == ap.limit-1)
			p := new(Fragment)
			*p = *a
			a.shared = true
			p.X, p.Y = x, y-ap.rootAt(m)
			p.H = math.Max(cut.End-cut.Start, 0)
			p.Resumed, p.Continued = cut.Start > fragEps, !done
			if p.Continued {
				p.H = math.Max(h, p.H)
			}
			if p.Resumed {
				p.padT = 0
			}
			p.contH = math.Max(0, p.H-p.padT)
			p.Children, _ = sliceChildrenGrow(a, 0, cut.Start, cut.End, cut.Start+math.Max(h, 1), maxDepth, 0, FragmentPages, nil, sliceEnv{in: cut.Carry, out: cut.CarryOut})
			for _, k := range p.Children {
				k.parent = p
			}
			out[m] = append(out[m], p)
			if done {
				break
			}
			start = next
		}
	}
	return out
}
