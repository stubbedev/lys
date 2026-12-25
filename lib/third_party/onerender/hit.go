package onerender

import (
	"math"
	"slices"
	"sort"
	"strings"
)

// hit testing (CSS 2.2 section 9.9.1 and Appendix E; CSS UI 4 pointer-events;
// CSS Transforms 1 section 4).

type affine [6]float64 // a b c d e f: x' = a*x + c*y + e, y' = b*x + d*y + f

var identityAffine = affine{1, 0, 0, 1, 0, 0}

func (m affine) mul(n affine) affine { // m * n: apply n first, then m
	return affine{
		float64(m[0]*n[0]) + float64(m[2]*n[1]), float64(m[1]*n[0]) + float64(m[3]*n[1]),
		float64(m[0]*n[2]) + float64(m[2]*n[3]), float64(m[1]*n[2]) + float64(m[3]*n[3]),
		float64(m[0]*n[4]) + float64(m[2]*n[5]) + m[4], float64(m[1]*n[4]) + float64(m[3]*n[5]) + m[5],
	}
}

func (m affine) invert() (affine, bool) {
	det := float64(m[0]*m[3]) - float64(m[1]*m[2])
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return affine{}, false
	}
	id := 1 / det
	return affine{
		m[3] * id, -m[1] * id, -m[2] * id, m[0] * id,
		(float64(m[2]*m[5]) - float64(m[3]*m[4])) * id, (float64(m[1]*m[4]) - float64(m[0]*m[5])) * id,
	}, true
}

// bounds returns the bounding box of r after the transform.
func (m affine) bounds(r Rect) Rect {
	if m == identityAffine {
		return r
	}
	x0, y0 := m.apply(r.X, r.Y)
	x1, y1 := m.apply(r.X+r.W, r.Y)
	x2, y2 := m.apply(r.X, r.Y+r.H)
	x3, y3 := m.apply(r.X+r.W, r.Y+r.H)
	lo := func(a, b, c, d float64) float64 { return math.Min(math.Min(a, b), math.Min(c, d)) }
	hi := func(a, b, c, d float64) float64 { return math.Max(math.Max(a, b), math.Max(c, d)) }
	ax, ay := lo(x0, x1, x2, x3), lo(y0, y1, y2, y3)
	return Rect{ax, ay, hi(x0, x1, x2, x3) - ax, hi(y0, y1, y2, y3) - ay}
}

func (m affine) apply(x, y float64) (float64, float64) {
	return float64(m[0]*x) + float64(m[2]*y) + m[4], float64(m[1]*x) + float64(m[3]*y) + m[5]
}

type hitClip struct {
	r   Rect
	rad [4][2]float64
	inv affine // from the page to the space r lives in
	// shape, when set, is a clip-path outline as polylines in the same space
	// as r; a point outside it does not hit the clipped box or its
	// descendants (CSS Masking 1 section 5.1).
	shape   [][]shapePt
	evenOdd bool
}

type hitItem struct {
	node  NodeID
	r     Rect
	rad   [4][2]float64
	inv   affine
	clips []int // indexes into hitList.clips
	skip  bool
	text  bool // a piece of text, node its element
}

type hitList struct {
	items []hitItem
	clips []hitClip
}

// scLists holds the descendants a stacking context paints by z-index.
type scLists struct{ neg, zero, pos []scEntry }

type scEntry struct {
	pseudo bool       // positioned with z-index auto: painted atomically, no context of its own
	items  []hitItem  // the items of a pseudo entry, built when it was found
	hp     *[]hitItem // the pooled holder of items
	f      *Fragment
	ox, oy float64 // abs origin of f's parent in the context's local space
	z      int
	order  int
	clips  []int
}

// hitWalk carries state of one traversal.
type hitWalk struct {
	p     *Page
	pool  *hitPool
	list  hitList
	depth int
	order int // tree order of the fragments visited so far
	at    hitKey
	facts *paintFacts
	// culls says that a fragment whose ink the point is not in is left out.
	culls bool
}

// hitKey is what the items of a walk were found for. What styles change without
// a layout, colours and what is drawn around a box, is not hit.
type hitKey struct {
	x, y      float64
	layouts   int
	scrollGen uint64
}

// ElementFromPoint lays the page out when it is dirty and returns the
// element under a point given in viewport
// coordinates, as document.elementFromPoint does: the topmost box in paint
// order that covers the point (CSS 2.2 section 9.9.1), honouring
// pointer-events, visibility, overflow clips, transforms and rounded
// corners. A point over the canvas that no box covers answers the root
// element. It returns NoNode for points outside the viewport.
func (p *Page) ElementFromPoint(x, y float64) NodeID {
	el, _ := p.topmost(x, y)
	return el
}

// inViewport reports whether a point is one hit testing answers for. Points
// convert to whole pixels first, so 1279.5 is outside a 1280 wide viewport
// (observed in browsers).
func (p *Page) inViewport(x, y float64) bool {
	return x >= 0 && y >= 0 && (p.opts.Whole || math.Round(x) < p.opts.Width && math.Round(y) < p.opts.Height)
}

// ElementsFromPoint returns every element under a point in viewport
// coordinates, topmost first, ending with the root element.
func (p *Page) ElementsFromPoint(x, y float64) []NodeID {
	p.Layout()
	if p.root == nil || !p.inViewport(x, y) {
		return nil
	}
	w := p.hitItems(x, y)
	defer p.hit.put(w)
	var out []NodeID
	for i := range slices.Backward(w.list.items) {
		if it := &w.list.items[i]; !it.skip && it.node != NoNode && !slices.Contains(out, it.node) && w.hits(it, x, y) {
			out = append(out, it.node)
		}
	}
	if root := p.tree.root; root != NoNode && !slices.Contains(out, root) {
		out = append(out, root)
	}
	return out
}

// hitItems is a walk with the hit items the point may be in: the last one
// while nothing moved since, which every question about one input shares. It
// goes back to the pool when it was read.
func (p *Page) hitItems(x, y float64) *hitWalk {
	facts := p.factsOf()
	at := hitKey{x, y, facts.layouts, p.scrollGen}
	if w := p.hit.walk; w != nil && w.at == at && p.anim == nil && p.paged == nil {
		p.hit.walk = nil
		return w
	}
	p.hit.walks++
	w := p.hit.get(p)
	w.at, w.facts, w.culls = at, facts, p.spans(facts)
	w.buildContext(p.root, 0, 0, identityAffine, nil, &w.list.items, nil)
	return w
}

// HitTestCount is how many times the page was searched for what lies at a
// point: questions about the point asked of last take no search until a layout or a
// scroll.
func (p *Page) HitTestCount() int { return p.hit.walks }

// topmost is the topmost element at a point in viewport coordinates, NoNode
// outside the viewport, and whether it is there with a piece of its text.
func (p *Page) topmost(x, y float64) (el NodeID, text bool) {
	p.Layout()
	if p.root == nil || !p.inViewport(x, y) {
		return NoNode, false
	}
	w := p.hitItems(x, y)
	defer p.hit.put(w)
	for i := range slices.Backward(w.list.items) {
		if it := &w.list.items[i]; !it.skip && it.node != NoNode && w.hits(it, x, y) {
			return it.node, it.text
		}
	}
	return p.tree.root, false
}

// Tag returns the lower-case tag name of an element node.
func (p *Page) Tag(id NodeID) string { return p.tree.Tag(id) }

func (w *hitWalk) hits(it *hitItem, x, y float64) bool {
	for _, ci := range it.clips {
		c := &w.list.clips[ci]
		lx, ly := c.inv.apply(x, y)
		if c.shape != nil {
			if !inShape(c.shape, c.evenOdd, lx, ly) {
				return false
			}
			continue
		}
		if !inRoundedRect(c.r, c.rad, lx, ly) {
			return false
		}
	}
	lx, ly := it.inv.apply(x, y)
	return inRoundedRect(it.r, it.rad, lx, ly)
}

func inRoundedRect(r Rect, rad [4][2]float64, x, y float64) bool {
	if x < r.X || y < r.Y || x >= r.X+r.W || y >= r.Y+r.H {
		return false
	}
	// corners: tl, tr, br, bl
	type corner struct {
		cx, cy, rx, ry float64
		in             bool
	}
	cs := [4]corner{
		{r.X + rad[0][0], r.Y + rad[0][1], rad[0][0], rad[0][1], x < r.X+rad[0][0] && y < r.Y+rad[0][1]},
		{r.X + r.W - rad[1][0], r.Y + rad[1][1], rad[1][0], rad[1][1], x > r.X+r.W-rad[1][0] && y < r.Y+rad[1][1]},
		{r.X + r.W - rad[2][0], r.Y + r.H - rad[2][1], rad[2][0], rad[2][1], x > r.X+r.W-rad[2][0] && y > r.Y+r.H-rad[2][1]},
		{r.X + rad[3][0], r.Y + r.H - rad[3][1], rad[3][0], rad[3][1], x < r.X+rad[3][0] && y > r.Y+r.H-rad[3][1]},
	}
	for _, c := range cs {
		if c.in && c.rx > 0 && c.ry > 0 {
			dx, dy := (x-c.cx)/c.rx, (y-c.cy)/c.ry
			if float64(dx*dx)+float64(dy*dy) > 1 {
				return false
			}
		}
	}
	return true
}

// boxEstablishesStackingContext adds to establishesStackingContext what only
// the box tree knows: a flex or grid item with a z-index other than auto makes
// a stacking context even when it is not positioned (CSS Flexbox 1 section
// 4.3, CSS Grid 2 section 6.1).
func boxEstablishesStackingContext(b *Box) bool {
	if establishesStackingContextC(b.Style, false, b.Kind != BoxInline) {
		return true
	}
	if (b.Style.ZIndexSet || b.Style.WillChangeZ) && b.Parent != nil && b.Parent.Style != nil {
		switch b.Parent.Style.Display {
		case DisplayFlex, DisplayInlineFlex, DisplayGrid, DisplayInlineGrid:
			return true
		}
	}
	return false
}

// zIndexApplies reports whether the z-index of b orders it: only a positioned
// box or a flex or grid item has a z-index (CSS 2.2 section 9.9.1; Flexbox 1
// section 4.3). Any other box, a transformed one included, stacks at level 0.
func zIndexApplies(b *Box) bool {
	if b.Style.Position != PositionStatic {
		return true
	}
	if b.Parent != nil && b.Parent.Style != nil {
		switch b.Parent.Style.Display {
		case DisplayFlex, DisplayInlineFlex, DisplayGrid, DisplayInlineGrid:
			return true
		}
	}
	return false
}

// establishesStackingContext reports whether an element makes a stacking
// context (CSS 2.2 section 9.9.1; Compositing 1; Transforms 1).
func establishesStackingContext(st *Style, isRoot bool) bool {
	return establishesStackingContextC(st, isRoot, true)
}

// establishesStackingContextC is establishesStackingContext with the choice
// of letting containment count: it does not apply to a non-atomic inline box.
func establishesStackingContextC(st *Style, isRoot, contain bool) bool {
	if isRoot {
		return true
	}
	if st.Position == PositionFixed || st.Position == PositionSticky {
		return true
	}
	if st.Position != PositionStatic && (st.ZIndexSet || st.WillChangeZ) {
		return true
	}
	// Layout and paint containment make a stacking context (CSS Containment 2
	// sections 3.2 and 3.3).
	if contain && (st.Contain&(ContainLayout|ContainPaint) != 0 || st.WillChangeContain) {
		return true
	}
	// will-change naming a property that makes a stacking context makes one
	// too (CSS Will Change 1 section 3).
	if st.Opacity < 1 || st.Transform != "" || st.Paint.Preserve3D || st.Isolation || clipPathStacks(st.ClipPath) || st.BackdropRoot {
		return true
	}
	if p := &st.Paint; len(p.Filter) > 0 || p.FilterRef != "" || len(p.Backdrop) > 0 || len(p.Masks) > 0 || p.Blend != BlendNormal || p.HasHostScope {
		return true
	}
	return false
}

func (w *hitWalk) radii(f *Fragment) [4][2]float64 {
	var rad [4][2]float64
	st := f.Box.Style
	any := false
	for i := range rad {
		rx := st.BorderRadius[i][0].Resolve(f.W)
		ry := st.BorderRadius[i][1].Resolve(f.H)
		if rx > 0 && ry > 0 {
			rad[i] = [2]float64{rx, ry}
			any = true
		}
	}
	if !any {
		return rad
	}
	// scale down when adjacent radii overflow (CSS Backgrounds 3 section 5.5)
	fscale := 1.0
	sum := func(a, b, l float64) {
		if a+b > l && a+b > 0 {
			if s := l / (a + b); s < fscale {
				fscale = s
			}
		}
	}
	sum(rad[0][0], rad[1][0], f.W)
	sum(rad[3][0], rad[2][0], f.W)
	sum(rad[0][1], rad[3][1], f.H)
	sum(rad[1][1], rad[2][1], f.H)
	if fscale < 1 {
		for i := range rad {
			rad[i][0] *= fscale
			rad[i][1] *= fscale
		}
	}
	return rad
}

// buildContext appends to dst the hit items of the stacking context rooted
// at f in paint order (CSS 2.2 Appendix E): the box itself, negative z-index
// contexts, in-flow blocks, floats, inline content, then z-index 0/auto and
// positive contexts. (ox, oy) is the origin of f's parent in the space
// mat maps to the page.
func (w *hitWalk) buildContext(f *Fragment, ox, oy float64, mat affine, clips []int, dst *[]hitItem, outer *scLists) {
	if w.depth > 256 {
		return
	}
	w.depth++
	defer func() { w.depth-- }()
	x, y := ox+f.X, oy+f.Y
	isRoot := f == w.p.root
	if f.Box != nil && f.Kind == FragBox && f.Box.Style.Transform != "" && !isRoot {
		mat = mat.mul(w.transformFor(f, x, y))
	}
	inv, ok := mat.invert()
	if !ok {
		return // a singular transform has no hit area
	}
	_, at := inv.apply(w.at.x, w.at.y)
	// A box that paints as if it made a stacking context without making one
	// (positioned with z-index auto, a float, an inline-block) hands its
	// positioned and context-making descendants to the context around it
	// (CSS 2.2 Appendix E, steps 5 to 8).
	pl := w.pool
	blocks, floats, inlines := pl.getItems(), pl.getItems(), pl.getItems()
	var own *scLists
	ls := outer
	if outer == nil {
		own = pl.getLists()
		ls = own
	}
	mk := func(node NodeID, r Rect, rad [4][2]float64, cl []int, skip bool) hitItem {
		return hitItem{node: node, r: r, rad: rad, inv: inv, clips: cl, skip: skip}
	}
	skipOf := func(st *Style) bool { return st.Pointer == PointerEventsNone || st.Visible != VisibilityVisible }
	*dst = append(*dst, mk(f.Node, Rect{x, y, f.W, f.H}, w.radii(f), clips, f.Box != nil && skipOf(f.Box.Style)))
	ownClips := clips
	if f.Box != nil && !isRoot && f.Kind == FragBox {
		// clip-path clips the box itself too, so its own item is added after
		// the clip joins the chain.
		if cl := w.addShapeClip(f, x, y, inv, clips); len(cl) != len(clips) {
			clips, ownClips = cl, cl
			(*dst)[len(*dst)-1].clips = cl
		}
	}
	if f.Box != nil && clipsContent(f) && !isRoot {
		ownClips = w.addClip(f, x, y, inv, clips)
	}
	stack := pl.getFrames()
	push := func(p *Fragment, px, py float64, cl []int) {
		sx, sy := w.p.scrollShift(p)
		kids := p.Children
		if w.culls {
			kids = among(kids, py+sy-at, 0)
		}
		w.pool.walked += len(kids)
		for _, ch := range slices.Backward(kids) {
			dx, dy := sx, sy
			if p.parent == nil && ch.Kind == FragBox && ch.Box != nil && ch.Box.Style.Position == PositionFixed {
				// a fixed box sits where the viewport shows it, whatever the scroll
				dx, dy = 0, 0
			}
			if ch.Kind == FragBox && ch.Box != nil && ch.Box.Style.Position == PositionSticky {
				ssx, ssy := w.p.stickyShift(ch)
				dx += ssx
				dy += ssy
			}
			if w.culls && !ch.reaches(py+dy-at, 0) {
				continue
			}
			stack = append(stack, hitFrame{ch, px + dx, py + dy, cl})
		}
	}
	push(f, x, y, ownClips)
	for len(stack) > 0 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := fr.f
		cx, cy := fr.x+c.X, fr.y+c.Y
		w.order++
		switch c.Kind {
		case FragLine, FragColumn:
			push(c, cx, cy, fr.clips)
			continue
		case FragText:
			if par := w.p.tree.Parent(c.Node); par != NoNode {
				skip := false
				if st := w.p.tree.Style(par); st != nil {
					skip = skipOf(st)
				}
				it := mk(par, Rect{cx, cy, c.W, c.H}, [4][2]float64{}, fr.clips, skip)
				it.text = true
				inlines = append(inlines, it)
			}
			continue
		}
		cb := c.Box
		if cb == nil {
			continue
		}
		st := cb.Style
		if c.anchorHidden {
			continue
		}
		sc := boxEstablishesStackingContext(cb)
		if sc || st.Position != PositionStatic {
			e := scEntry{f: c, ox: fr.x, oy: fr.y, z: st.ZIndex, order: w.order, clips: fr.clips, pseudo: !sc}
			if !st.ZIndexSet || !sc || !zIndexApplies(cb) {
				e.z = 0
			}
			if !sc {
				ip := pl.getHolder()
				w.buildContext(c, fr.x, fr.y, mat, fr.clips, ip, ls)
				e.items, e.hp = *ip, ip
			}
			switch {
			case e.z < 0:
				ls.neg = append(ls.neg, e)
			case e.z > 0:
				ls.pos = append(ls.pos, e)
			default:
				ls.zero = append(ls.zero, e)
			}
			continue
		}
		if c.Kind == FragBox && (cb.Style.Float != FloatNone || cb.Atomic) {
			sp := pl.getHolder()
			w.buildContext(c, fr.x, fr.y, mat, fr.clips, sp, ls)
			if cb.Atomic {
				inlines = append(inlines, *sp...)
			} else {
				floats = append(floats, *sp...)
			}
			pl.putHolder(sp)
			continue
		}
		if c.Kind == FragInline {
			inlines = append(inlines, mk(c.Node, Rect{cx, cy, c.W, c.H}, [4][2]float64{}, fr.clips, skipOf(st)))
			push(c, cx, cy, fr.clips)
			continue
		}
		blocks = append(blocks, mk(c.Node, Rect{cx, cy, c.W, c.H}, w.radii(c), fr.clips, skipOf(st)))
		cc := fr.clips
		if clipsContent(c) {
			cc = w.addClip(c, cx, cy, inv, fr.clips)
		}
		push(c, cx, cy, cc)
	}
	pl.putFrames(stack)
	if outer != nil {
		*dst = append(*dst, blocks...)
		*dst = append(*dst, floats...)
		*dst = append(*dst, inlines...)
		pl.putItems(blocks)
		pl.putItems(floats)
		pl.putItems(inlines)
		return
	}
	sortSC := func(a []scEntry) {
		if len(a) > 1 {
			rank := w.p.treeRank(w.facts)
			key := func(e *scEntry) int {
				if n := e.f.Node; n > 0 && int(n) < len(rank) && rank[n] > 0 {
					return int(rank[n])
				}
				return e.order
			}
			slices.SortStableFunc(a, func(x, y scEntry) int {
				if x.z != y.z {
					return x.z - y.z
				}
				return key(&x) - key(&y)
			})
		}
	}
	sortSC(own.neg)
	sortSC(own.zero)
	sortSC(own.pos)
	emit := func(e *scEntry) {
		if e.pseudo {
			*dst = append(*dst, e.items...)
			return
		}
		w.buildContext(e.f, e.ox, e.oy, mat, e.clips, dst, nil)
	}
	for i := range own.neg {
		emit(&own.neg[i])
	}
	*dst = append(*dst, blocks...)
	*dst = append(*dst, floats...)
	*dst = append(*dst, inlines...)
	for i := range own.zero {
		emit(&own.zero[i])
	}
	for i := range own.pos {
		emit(&own.pos[i])
	}
	pl.putItems(blocks)
	pl.putItems(floats)
	pl.putItems(inlines)
	pl.putLists(own)
}

func clipsContent(f *Fragment) bool { return f.clipX || f.clipY }

// addClip adds the padding box of a clipping box (overflow other than
// visible) to the clip list and returns the extended chain.
func (w *hitWalk) addClip(f *Fragment, x, y float64, inv affine, chain []int) []int {
	st := f.Box.Style
	r := Rect{x + borderUsed(st, EdgeLeft), y + borderUsed(st, EdgeTop), f.W - borderUsed(st, EdgeLeft) - borderUsed(st, EdgeRight), f.H - borderUsed(st, EdgeTop) - borderUsed(st, EdgeBottom)}
	if !f.clipX {
		r.X, r.W = -1e9, 2e9
	}
	if !f.clipY {
		r.Y, r.H = -1e9, 2e9
	}
	if f.scr != nil {
		// The scrollport excludes the scrollbars.
		if f.clipX {
			r.X, r.W = x+f.scr.cx, f.scr.cw
		}
		if f.clipY {
			r.Y, r.H = y+f.scr.cy, f.scr.ch
		}
	}
	w.list.clips = append(w.list.clips, hitClip{r: r, rad: w.radii(f), inv: inv})
	out := make([]int, len(chain)+1)
	copy(out, chain)
	out[len(chain)] = len(w.list.clips) - 1
	return out
}

// transformFor returns the matrix of a box's transform about its
// transform-origin, in the space of the box's context.
func (w *hitWalk) transformFor(f *Fragment, x, y float64) affine { return boxTransform(f, x, y) }

// boxTransform is the matrix of a box's transform about its transform-origin
// for a border box at (x, y), in the space the box is in.
func boxTransform(f *Fragment, x, y float64) affine {
	st := f.Box.Style
	rx, ry, rw, rh := boxTransformRef(f)
	m, ok := parseTransform(motionResolve(f, st, rx, ry, rw, rh), rw, rh)
	if !ok {
		return identityAffine
	}
	return boxTransformWith(f, x, y, m)
}

// boxTransformRef is the box transform-box names, as an origin offset and
// size: the border box for HTML elements (CSS Transforms 1 section 6).
func boxTransformRef(f *Fragment) (rx, ry, rw, rh float64) {
	st := f.Box.Style
	rx, ry, rw, rh = 0.0, 0.0, f.W, f.H
	switch st.Paint.TransformBox {
	case AreaContent:
		rx, ry, rw, rh = f.padL, f.padT, f.contW, f.contH
	case AreaPadding:
		l, t := borderUsed(st, EdgeLeft), borderUsed(st, EdgeTop)
		rx, ry, rw, rh = l, t, f.W-l-borderUsed(st, EdgeRight), f.H-t-borderUsed(st, EdgeBottom)
	}
	return
}

// boxTransformWith wraps m, a transform list's matrix, about the box's
// transform-origin for a border box at (x, y).
func boxTransformWith(f *Fragment, x, y float64, m affine) affine {
	st := f.Box.Style
	rx, ry, rw, rh := boxTransformRef(f)
	ox := rx + st.TransformOrigin[0].Resolve(rw)
	oy := ry + st.TransformOrigin[1].Resolve(rh)
	t1 := affine{1, 0, 0, 1, x + ox, y + oy}
	t2 := affine{1, 0, 0, 1, -(x + ox), -(y + oy)}
	return t1.mul(m).mul(t2)
}

// Caret is a caret position: a point in a text node, or just an element.
type Caret struct {
	// Element is the element the position is in (the text node's parent for
	// InText).
	Element NodeID
	// InText is true when the position is inside a text node.
	InText bool
	// Text is the text node and Offset the UTF-16 offset into its data.
	Text   NodeID
	Offset int
}

// CaretFromPoint is document.caretPositionFromPoint for a point in viewport
// coordinates. ok is false for a point outside the viewport. A point over the
// text of a line, or beside or beyond a line of the element under it, answers
// the caret position nearest to it (observed in browsers); a point over an
// element with no text of its own answers the element.
func (p *Page) CaretFromPoint(x, y float64) (Caret, bool) {
	el := p.ElementFromPoint(x, y)
	if el == NoNode {
		return Caret{}, false
	}
	gx, gy := x, y
	// The element under the point decides the text unless it has none of its
	// own, as the body does when the point lies beside or between paragraphs:
	// then the block child whose margin box reaches the point (the last one
	// past the end) is searched in turn, the point's x playing no part in the
	// choice (observed in browsers).
	text := el
	best := p.nearestText(text, gx, gy)
	for depth := 0; best.f == nil && depth < 64; depth++ {
		next := p.blockChildAt(text, gy)
		if next == NoNode {
			break
		}
		text = next
		best = p.nearestText(text, gx, gy)
	}
	if best.f == nil {
		return Caret{Element: el}, true
	}
	return p.caretInLine(best, gx, gy), true
}

// nearestText finds the text fragment of an element's own lines nearest to a
// point: the closest line first, then the closest piece along it.
func (p *Page) nearestText(el NodeID, gx, gy float64) caretCand {
	if !p.spans(p.factsOf()) || p.tree.nodes[el].style.WritingMode.Vertical() {
		best, _ := p.nearestTextWithin(el, gx, gy, math.Inf(1))
		return best
	}
	// Among the lines at the point first, then those as near as the first
	// found is, with any beside it that are nearer.
	const step = 64
	best, all := p.nearestTextWithin(el, gx, gy, 0)
	for reach := float64(step); best.f == nil && !all; reach *= 4 {
		best, all = p.nearestTextWithin(el, gx, gy, reach)
	}
	if best.f != nil && best.dy > 0 && !all {
		best, _ = p.nearestTextWithin(el, gx, gy, best.dy)
	}
	return best
}

// nearestTextWithin is nearestText among the lines that may have text no
// further than reach above or below the point, and whether that is all.
func (p *Page) nearestTextWithin(el NodeID, gx, gy, reach float64) (caretCand, bool) {
	best, all := caretCand{dy: math.Inf(1), dx: math.Inf(1)}, true
	if int(el) >= len(p.fragIndex()) {
		return best, all
	}
	type fr struct {
		f      *Fragment
		ax, ay float64
		depth  int
	}
	var stack []fr
	for _, r := range p.fragIndex()[el] {
		if !r.text && (r.f.Kind == FragBox || r.f.Kind == FragInline) {
			sdx, sdy := p.fragShift(r.f)
			stack = append(stack, fr{r.f, r.r.X + sdx, r.r.Y + sdy, 0})
		}
	}
	visited := 0
	for len(stack) > 0 && visited < 1<<16 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		visited++
		kids := cur.f.Children
		if !math.IsInf(reach, 1) {
			kids = among(kids, cur.ay-gy+reach, 2*reach)
			all = all && len(kids) == len(cur.f.Children)
		}
		p.hit.walked += len(kids)
		for _, c := range kids {
			cx, cy := cur.ax+c.X, cur.ay+c.Y
			switch c.Kind {
			case FragText:
				dy := 0.0
				if gy < cy {
					dy = cy - gy
				} else if gy >= cy+c.H {
					dy = gy - (cy + c.H)
				}
				dx := 0.0
				if gx < cx {
					dx = cx - gx
				} else if gx > cx+c.W {
					dx = gx - (cx + c.W)
				}
				if c.Box != nil && c.Box.Style.WritingMode.Vertical() {
					// Lines stack along x here, so the line comes first.
					dx, dy = dy, dx
				}
				if dy < best.dy || dy == best.dy && dx < best.dx {
					best = caretCand{f: c, ax: cx, ay: cy, dy: dy, dx: dx}
				}
			case FragLine, FragInline:
				if cur.depth < 64 {
					stack = append(stack, fr{c, cx, cy, cur.depth + 1})
				}
			}
		}
	}
	return best, all
}

// blockChildAt returns the in-flow block child of an element whose margin box
// reaches y, the last child when y lies below them all and the first above
// them; NoNode when the element has no block children.
func (p *Page) blockChildAt(el NodeID, y float64) NodeID {
	if int(el) >= len(p.fragIndex()) {
		return NoNode
	}
	for _, r := range p.fragIndex()[el] {
		if r.text || r.f.Kind != FragBox {
			continue
		}
		sdx, sdy := p.fragShift(r.f)
		ay := r.r.Y + sdy
		_ = sdx
		pick := NoNode
		stack := []*Fragment{r.f}
		offs := []float64{ay}
		for len(stack) > 0 {
			f, fy := stack[len(stack)-1], offs[len(offs)-1]
			stack, offs = stack[:len(stack)-1], offs[:len(offs)-1]
			for _, c := range f.Children {
				if c.Kind == FragColumn {
					stack = append(stack, c)
					offs = append(offs, fy+c.Y)
					continue
				}
				if c.Kind != FragBox || c.Node == NoNode || c.Box == nil {
					continue
				}
				st := c.Box.Style
				if st.Float != FloatNone || st.Position == PositionAbsolute || st.Position == PositionFixed {
					continue
				}
				top, bot := fy+c.Y, fy+c.Y+c.H
				if m := st.Margin[EdgeTop]; m.Kind == LengthPx {
					top -= m.Px
				}
				if m := st.Margin[EdgeBottom]; m.Kind == LengthPx {
					bot += m.Px
				}
				if pick == NoNode {
					pick = c.Node
				} else if y >= top {
					pick = c.Node
				}
				if y < bot {
					return pick
				}
			}
		}
		return pick
	}
	return NoNode
}

// caretInLine maps a point to a caret in the line of its nearest text piece.
// A point beyond the visual ends of the line gets the logical start or end
// of the line's text, whichever the paragraph's direction puts on that side;
// within the line it is the nearest character boundary of the nearest piece.
func (p *Page) caretInLine(best caretCand, gx, gy float64) Caret {
	line := best.f.parent
	lx, ly := best.ax-best.f.X, best.ay-best.f.Y
	for line != nil && line.Kind != FragLine {
		lx -= line.X
		ly -= line.Y
		line = line.parent
	}
	one := func() Caret { return p.caretInText(best.f, textAlong(best.f, gx-best.ax, gy-best.ay)) }
	if line == nil || best.f.Box == nil || best.f.Box.Style.WritingMode.Vertical() {
		return one()
	}
	// The visual extent of the line's text and the pieces at its two ends.
	type leaf struct {
		f  *Fragment
		ax float64
	}
	var leaves []leaf
	type ent struct {
		f  *Fragment
		ax float64
	}
	stack := []ent{{line, lx}}
	for len(stack) > 0 && len(leaves) < 1<<14 {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, c := range e.f.Children {
			switch c.Kind {
			case FragText:
				leaves = append(leaves, leaf{c, e.ax + c.X})
			case FragInline:
				stack = append(stack, ent{c, e.ax + c.X})
			}
		}
	}
	if len(leaves) == 0 {
		return one()
	}
	minX, maxX := math.Inf(1), math.Inf(-1)
	for _, l := range leaves {
		minX = math.Min(minX, l.ax)
		maxX = math.Max(maxX, l.ax+l.f.W)
	}
	left := gx < minX
	above, below := gy < ly, gy >= ly+line.H
	if !left && gx <= maxX && !above && !below {
		return one()
	}
	rtl := best.f.Box.Style.Direction == DirectionRTL
	// The logical end is at the right edge of a left-to-right line and the
	// left edge of a right-to-left one. A point above the first line is at the
	// start of the text and one below the last line at its end.
	wantEnd := left == rtl
	if above || below {
		wantEnd = below
	}
	var pick Caret
	have := false
	for _, l := range leaves {
		if l.f.Box == nil || l.f.Box.Style == nil {
			continue
		}
		for _, edge := range [2]float64{0, l.f.W} {
			c := p.caretInText(l.f, edge)
			if !c.InText {
				continue
			}
			if !have || wantEnd && caretAfter(c, pick) || !wantEnd && caretAfter(pick, c) {
				pick, have = c, true
			}
		}
	}
	if !have {
		return one()
	}
	return pick
}

// caretAfter reports whether caret a comes after b in document order.
func caretAfter(a, b Caret) bool {
	if a.Text != b.Text {
		return a.Text > b.Text
	}
	return a.Offset > b.Offset
}

type caretCand struct {
	f      *Fragment
	ax, ay float64
	dy, dx float64
}

// caretInText finds the caret boundary of a text fragment nearest to the
// x offset (from the fragment's left edge) and maps it to an offset in the
// text node's data.
func (p *Page) caretInText(f *Fragment, px float64) Caret {
	type bound struct {
		x   float64
		off int // byte offset in f.Text
	}
	var bounds []bound
	// cluster ends: the next larger cluster offset, or the end of the text
	var cls []int
	for _, r := range f.Runs {
		cls = append(cls, r.Clusters...)
	}
	sort.Ints(cls)
	endOf := func(c int) int {
		i := sort.SearchInts(cls, c+1)
		if i < len(cls) {
			return cls[i]
		}
		return len(f.Text)
	}
	// A tab's glyph has the advance of a space; the tab itself reaches the
	// next tab stop, so the extra width of the fragment belongs to its tabs
	// (CSS Text 3 section 4.2; observed in browsers, a caret in a tab takes
	// the nearer of the tab's two ends).
	tabExtra := 0.0
	if tabs := strings.Count(f.Text, "\t"); tabs > 0 {
		sum := 0.0
		for _, r := range f.Runs {
			for _, a := range r.Advances {
				sum += a
			}
		}
		if f.W > sum+1e-6 {
			tabExtra = (f.W - sum) / float64(tabs)
		}
	}
	x := 0.0
	for _, r := range f.Runs {
		for i, adv := range r.Advances {
			c0 := r.Clusters[i]
			c1 := endOf(c0)
			if tabExtra > 0 && c0 < len(f.Text) && f.Text[c0] == '\t' {
				adv += tabExtra
			}
			if r.RTL {
				bounds = append(bounds, bound{x, c1}, bound{x + adv, c0})
			} else {
				bounds = append(bounds, bound{x, c0}, bound{x + adv, c1})
			}
			x += adv
		}
	}
	if n := len(bounds); n > 1 && f.Box != nil && f.Box.Style != nil {
		// At the two visual ends of a text fragment the caret takes the
		// logical start or end the line's direction puts there, whatever the
		// direction of the run itself: in a right-to-left line the left end of
		// a left-to-right run is its logical end, so the caret there is next
		// to the text that follows it (observed in browsers; only runs whose
		// direction differs from the line's change).
		lo, hi := bounds[0].off, bounds[0].off
		for _, b := range bounds {
			lo, hi = min(lo, b.off), max(hi, b.off)
		}
		if f.Box.Style.Direction == DirectionRTL {
			bounds[0].off, bounds[n-1].off = hi, lo
		} else {
			bounds[0].off, bounds[n-1].off = lo, hi
		}
	}
	off := 0
	if len(bounds) > 0 {
		best, bd := bounds[0], math.Abs(bounds[0].x-px)
		for _, b := range bounds[1:] {
			if d := math.Abs(b.x - px); d < bd-1e-9 {
				best, bd = b, d
			}
		}
		off = best.off
	}
	node := f.Node
	if f.Box == nil || f.Box.Style == nil {
		return Caret{Element: p.tree.Parent(node)}
	}
	c := Caret{Element: p.tree.Parent(node), InText: true, Text: node}
	m := p.sourceMap(f)
	i := f.psOff + off
	if i >= len(m) {
		i = len(m) - 1
	}
	if i < 0 {
		i = 0
	}
	c.Offset = int(m[i])
	return c
}

// hitFrame is one pending fragment of a hit walk.
type hitFrame struct {
	f     *Fragment
	x, y  float64
	clips []int
}

// hitPool keeps the working memory of hit testing between queries.
type hitPool struct {
	walk   *hitWalk
	items  [][]hitItem
	frames [][]hitFrame
	lists  []*scLists
	hold   []*[]hitItem
	// walks is how many walks were made, and walked how many fragments they
	// went over.
	walks, walked int
}

// getHolder returns a pointer to an empty pooled item slice for a nested walk
// to append to; a pointer that lives in the pool costs no allocation.
func (hp *hitPool) getHolder() *[]hitItem {
	if n := len(hp.hold); n > 0 {
		h := hp.hold[n-1]
		hp.hold = hp.hold[:n-1]
		*h = (*h)[:0]
		return h
	}
	return new([]hitItem)
}

func (hp *hitPool) putHolder(h *[]hitItem) { hp.hold = append(hp.hold, h) }

// get returns a walk for page p that reuses the memory of the last one. A
// walk in use (a query started from inside another) is not shared.
func (hp *hitPool) get(p *Page) *hitWalk {
	w := hp.walk
	hp.walk = nil
	if w == nil {
		w = &hitWalk{pool: hp}
	}
	w.p, w.depth, w.order = p, 0, 0
	w.list.items, w.list.clips = w.list.items[:0], w.list.clips[:0]
	return w
}

func (hp *hitPool) put(w *hitWalk) { hp.walk = w }

func (hp *hitPool) getItems() []hitItem {
	if n := len(hp.items); n > 0 {
		s := hp.items[n-1]
		hp.items = hp.items[:n-1]
		return s[:0]
	}
	return nil
}

func (hp *hitPool) putItems(s []hitItem) {
	if cap(s) > 0 {
		hp.items = append(hp.items, s[:0])
	}
}

func (hp *hitPool) getFrames() []hitFrame {
	if n := len(hp.frames); n > 0 {
		s := hp.frames[n-1]
		hp.frames = hp.frames[:n-1]
		return s[:0]
	}
	return nil
}

func (hp *hitPool) putFrames(s []hitFrame) {
	if cap(s) > 0 {
		hp.frames = append(hp.frames, s[:0])
	}
}

func (hp *hitPool) getLists() *scLists {
	if n := len(hp.lists); n > 0 {
		l := hp.lists[n-1]
		hp.lists = hp.lists[:n-1]
		return l
	}
	return &scLists{}
}

// putLists takes back a context's lists; the items of its pseudo entries go
// back to the pool too.
func (hp *hitPool) putLists(l *scLists) {
	for _, tier := range [3][]scEntry{l.neg, l.zero, l.pos} {
		for i := range tier {
			if h := tier[i].hp; h != nil {
				hp.putHolder(h)
			}
			tier[i] = scEntry{}
		}
	}
	l.neg, l.zero, l.pos = l.neg[:0], l.zero[:0], l.pos[:0]
	hp.lists = append(hp.lists, l)
}

// addShapeClip adds the clip-path of a box to the clip chain: the outline of
// an inset(), circle(), ellipse(), polygon(), path() or shape() against its
// reference box, or the reference box itself. A reference to an SVG clipPath
// does not clip hits.
func (w *hitWalk) addShapeClip(f *Fragment, x, y float64, inv affine, chain []int) []int {
	c := f.Box.Style.Paint.Clip
	if c == nil || c.Kind == ClipShapeNone || c.Kind == ClipShapeURL {
		return chain
	}
	st := f.Box.Style
	ref := Rect{x, y, f.W, f.H}
	switch c.Box {
	case AreaPadding:
		l, t := borderUsed(st, EdgeLeft), borderUsed(st, EdgeTop)
		ref = Rect{x + l, y + t, f.W - l - borderUsed(st, EdgeRight), f.H - t - borderUsed(st, EdgeBottom)}
	case AreaContent:
		ref = Rect{x + f.padL, y + f.padT, f.contW, f.contH}
	}
	var pb PathBuilder
	if c.Kind == ClipShapeBox {
		pb.MoveTo(ref.X, ref.Y)
		pb.LineTo(ref.X+ref.W, ref.Y)
		pb.LineTo(ref.X+ref.W, ref.Y+ref.H)
		pb.LineTo(ref.X, ref.Y+ref.H)
		pb.Close()
	} else if !clipShapePath(&pb, c, ref) {
		return chain
	}
	figs, _ := flattenPath(pb.P)
	hc := hitClip{r: pb.P.Bounds(), inv: inv, shape: figs, evenOdd: c.EvenOdd}
	if hc.shape == nil {
		hc.shape = [][]shapePt{}
	}
	w.list.clips = append(w.list.clips, hc)
	out := make([]int, len(chain)+1)
	copy(out, chain)
	out[len(chain)] = len(w.list.clips) - 1
	return out
}

// inShape reports whether a point lies inside polylines under the non-zero or
// even-odd winding rule. Every figure is closed implicitly.
func inShape(figs [][]shapePt, evenOdd bool, x, y float64) bool {
	wind := 0
	for _, fig := range figs {
		n := len(fig)
		for i := 0; i < n; i++ {
			a, b := fig[i], fig[(i+1)%n]
			if (a.y <= y) == (b.y <= y) {
				continue
			}
			t := (y - a.y) / (b.y - a.y)
			if a.x+float64(t*(b.x-a.x)) > x {
				if b.y > a.y {
					wind++
				} else {
					wind--
				}
			}
		}
	}
	if evenOdd {
		return wind&1 != 0
	}
	return wind != 0
}

// clipPathStacks reports whether the clipping a style records is the
// clip-path property rather than the clip property, which carries a "clip "
// prefix.
func clipPathStacks(cp string) bool { return cp != "" && !hasPrefix(cp, "clip ") }
