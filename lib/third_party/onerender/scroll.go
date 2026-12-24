package onerender

import (
	"math"
	"sync"
)

// ScrollbarMode says how scrollbars take part in layout.
type ScrollbarMode uint8

// The scrollbar modes.
const (
	// ScrollbarsHidden gives boxes no scrollbars and no room for them: the
	// viewport and scroll containers lay out as if the bars were overlays.
	// It is the default.
	ScrollbarsHidden ScrollbarMode = iota
	// ScrollbarsClassic gives the viewport and every scroll container a
	// 15 px bar (10 px for scrollbar-width: thin, none for none) that takes
	// room from the padding box. Containers with overflow: scroll always have
	// their bars; with overflow: auto a bar appears when the content
	// overflows that axis (CSS Overflow 3 section 3; CSS Scrollbars 1).
	ScrollbarsClassic
)

const (
	classicBarWidth = 15.0
	thinBarWidth    = 10.0
	// scrollEps is the slack with which content counts as overflowing: browsers
	// measure in 1/64 px.
	scrollEps = 1.0 / 64
)

// barThickness is the width of a classic scrollbar for a style.
func barThickness(st *Style, mode ScrollbarMode) float64 {
	if mode != ScrollbarsClassic {
		return 0
	}
	switch st.ScrollbarWidth {
	case ScrollbarWidthNone:
		return 0
	case ScrollbarWidthThin:
		return thinBarWidth
	}
	return classicBarWidth
}

// barSet says which scrollbars a box shows.
type barSet struct{ v, h bool }

// barRoom is the room scrollbars and reserved gutters take from the padding
// box of a scroll container.
type barRoom struct{ l, r, bottom float64 }

// userScrolls reports whether the user can scroll an axis with the value:
// overflow hidden scrolls only from script (CSS Overflow 3 section 3.1).
func userScrolls(o Overflow) bool { return o == OverflowScroll || o == OverflowAuto }

func scrollsAxis(o Overflow) bool {
	return o == OverflowHidden || o == OverflowScroll || o == OverflowAuto
}

// barRoomFor returns the room a box gives its bars: the vertical bar (or the
// gutter reserved for it by scrollbar-gutter) on the inline-end side, and
// on both sides for both-edges (CSS Overflow 4 section 3).
func barRoomFor(st *Style, oy Overflow, bars barSet, mode ScrollbarMode) barRoom {
	var rm barRoom
	t := barThickness(st, mode)
	if t == 0 {
		return rm
	}
	stable := st.ScrollbarGutter&ScrollbarGutterStable != 0 && scrollsAxis(oy)
	if bars.v || stable {
		both := stable && st.ScrollbarGutter&ScrollbarGutterBothEdges != 0
		if st.Direction == DirectionRTL {
			rm.l = t
			if both {
				rm.r = t
			}
		} else {
			rm.r = t
			if both {
				rm.l = t
			}
		}
	}
	if bars.h {
		rm.bottom = t
	}
	return rm
}

// forcedBars returns the bars a box always shows (overflow: scroll) and
// which ones it may show (overflow: auto).
func forcedBars(ox, oy Overflow) (forced, auto barSet) {
	forced = barSet{v: oy == OverflowScroll, h: ox == OverflowScroll}
	auto = barSet{v: oy == OverflowAuto, h: ox == OverflowAuto}
	return
}

// scrollData describes the scrolling of a scroll container or of the
// viewport. All rectangles are in the coordinates of the fragment's children
// (relative to its border-box origin).
type scrollData struct {
	// cx, cy, cw, ch: the scrollport (the padding box without scrollbars).
	cx, cy, cw, ch float64
	// sw, sh: the scrollable overflow extent measured from the scrollport's
	// origin (scrollWidth and scrollHeight).
	sw, sh float64
	// Scroll offsets run from loX to hiX and loY to hiY.
	loX, hiX, loY, hiY float64
	canX, canY         bool
	userX, userY       bool // the user can scroll the axis: overflow scroll or auto
	needV, needH       bool
	bars               barSet
	room               barRoom
}

// growBlock changes the height of the scrollport by d after the box was
// stretched, and with it the scroll range: content that filled the old
// scrollport fills the new one.
func (s *scrollData) growBlock(d float64) {
	if d == 0 {
		return
	}
	fit := s.sh <= s.ch+scrollEps
	s.ch = math.Max(0, s.ch+d)
	if fit || s.sh < s.ch {
		s.sh = s.ch
	}
	if s.canY {
		s.hiY = math.Max(0, s.sh-s.ch)
	}
	s.needV = s.sh > s.ch+scrollEps
}

func (s *scrollData) clampX(v float64) float64 { return math.Min(math.Max(v, s.loX), s.hiX) }
func (s *scrollData) clampY(v float64) float64 { return math.Min(math.Max(v, s.loY), s.hiY) }

// rectSet accumulates the union of rectangles.
type rectSet struct {
	ok             bool
	x0, y0, x1, y1 float64
}

func (r *rectSet) add(x0, y0, x1, y1 float64) {
	if !r.ok {
		r.ok, r.x0, r.y0, r.x1, r.y1 = true, x0, y0, x1, y1
		return
	}
	r.x0, r.y0 = math.Min(r.x0, x0), math.Min(r.y0, y0)
	r.x1, r.y1 = math.Max(r.x1, x1), math.Max(r.y1, y1)
}

func (r *rectSet) addSet(o rectSet) {
	if o.ok {
		r.add(o.x0, o.y0, o.x1, o.y1)
	}
}

func (r rectSet) rect() Rect { return Rect{r.x0, r.y0, r.x1 - r.x0, r.y1 - r.y0} }

// childOverflow returns the scrollable overflow a box fragment adds to its
// parent, in the parent's coordinates (CSS Overflow 3 section 2.2): its own
// overflow, cut to its border box on the clipped axes, and moved by its
// transform.
func childOverflow(ch *Fragment) Rect {
	r := fragOverflow(ch)
	if ch.clipX {
		r.X, r.W = clipAxisOverflow(r.X, r.W, ch.W, ch.padL, ch.W-ch.padL-ch.contW, ch.Box, false)
	}
	if ch.clipY {
		r.Y, r.H = clipAxisOverflow(r.Y, r.H, ch.H, ch.padT, ch.H-ch.padT-ch.contH, ch.Box, true)
	}
	r.X += ch.X
	r.Y += ch.Y
	if ch.Box != nil && ch.Box.Style.Transform != "" {
		r = boxTransform(ch, ch.X, ch.Y).bounds(r)
	}
	return r
}

// clipAxisOverflow cuts the overflow of a clipping box on one axis, from lo
// and extent n, to its border box of size size. Where overflow: clip has an
// overflow-clip-margin the content shown out to the clip edge counts too
// (CSS Overflow 4 section 3.2); startPad and endPad are the distances from
// the border edge to the content edge.
func clipAxisOverflow(lo, n, size, startPad, endPad float64, b *Box, vert bool) (float64, float64) {
	if b == nil || b.Style.Paint.ClipMargin <= 0 {
		return 0, size
	}
	o := b.Style.OverflowX
	if vert {
		o = b.Style.OverflowY
	}
	if !clipsLikeClip(b.Style, o) {
		return 0, size
	}
	var bs, be float64 // border edges to the origin box edges
	switch b.Style.Paint.ClipMarginBox {
	case AreaBorder:
	case AreaContent:
		bs, be = startPad, endPad
	default:
		if vert {
			bs, be = borderUsed(b.Style, EdgeTop), borderUsed(b.Style, EdgeBottom)
		} else {
			bs, be = borderUsed(b.Style, EdgeLeft), borderUsed(b.Style, EdgeRight)
		}
	}
	m := b.Style.Paint.ClipMargin
	e0, e1 := bs-m, size-be+m
	hi := math.Min(lo+n, e1)
	lo = math.Max(lo, e0)
	return math.Min(lo, 0), math.Max(hi, size) - math.Min(lo, 0)
}

// collectOverflow gathers what the children of f add to its scrollable
// overflow: in-flow content, absolutely positioned boxes, and, when wantM is
// set, in-flow content with the end margins of block-level boxes and floats
// (browsers count those in a scroll container).
func collectOverflow(f *Fragment, wantM bool) (in, oof, inM rectSet) {
	type fr = ovfFr
	root := f.parent == nil
	rtl := f.Box != nil && f.Box.Style.Direction == DirectionRTL
	sp := ovfFrPool.Get().(*[]ovfFr)
	stack := append((*sp)[:0], fr{f, 0, 0, 0, false})
	defer func() { *sp = stack[:0]; ovfFrPool.Put(sp) }()
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range cur.f.Children {
			x, y := cur.ox+ch.X, cur.oy+ch.Y
			if ch.Kind == FragBox {
				if ch.Box != nil && root && ch.Box.Style.Position == PositionFixed {
					continue // fixed boxes belong to the viewport, not the document
				}
				r := childOverflow(ch)
				r.X += cur.ox
				r.Y += cur.oy
				if ch.Box != nil && ch.Box.OutOfFlow && ch.Box.Style.Float == FloatNone {
					oof.add(r.X, r.Y, r.X+r.W, r.Y+r.H)
					continue
				}
				if r.W <= 0 || r.H <= 0 {
					// A box with no area, shifted or not, adds nothing to the
					// scrollable overflow (observed in browsers).
					continue
				}
				in.add(r.X, r.Y, r.X+r.W, r.Y+r.H)
				if wantM {
					x0, y0, x1, y1 := r.X, r.Y, r.X+r.W, r.Y+r.H
					if cur.f == f && ch.Box != nil && !ch.Box.Atomic {
						me := resolveEdges(ch.Box.Style, f.contW)
						if me.mb < 0 && y1 <= y+ch.H+scrollEps {
							// The end padding follows the margin edge of the
							// last block, which a negative margin pulls
							// inside its border box; the border box itself
							// still counts without that padding (observed
							// in browsers).
							y1 = y + ch.H + me.mb
						} else {
							y1 = math.Max(y1, y+ch.H+math.Max(me.mb, 0))
						}
						if rtl {
							x0 = math.Min(x0, x-math.Max(me.ml, 0))
						} else {
							x1 = math.Max(x1, x+ch.W+math.Max(me.mr, 0))
						}
					}
					if cur.f == f && f.Box != nil && f.Box.Style.IsFlexContainer() && (ch.relShiftX != 0 || ch.relShiftY != 0) {
						// The end padding follows the item where layout put it, not
						// where position: relative moved it, which extends the
						// overflow by itself (observed in browsers).
						oof.add(r.X, r.Y, r.X+r.W, r.Y+r.H)
						x0, y0, x1, y1 = x0-ch.relShiftX, y0-ch.relShiftY, x1-ch.relShiftX, y1-ch.relShiftY
					}
					inM.add(x0, y0, x1, y1)
				}
				continue
			}
			capX, hasCap := cur.capX, cur.hasCap
			if ch.hangs {
				capX, hasCap = x+ch.hangEnd, true
			}
			x1 := x + ch.W
			if hasCap {
				x1 = math.Max(math.Min(x1, capX), x)
			}
			in.add(x, y, x1, y+ch.H)
			if wantM {
				inM.add(x, y, x1, y+ch.H)
			}
			if len(ch.Children) > 0 {
				stack = append(stack, fr{ch, x, y, capX, hasCap})
			}
		}
	}
	return
}

// fragOverflow returns the scrollable overflow of a box fragment in its own
// coordinates: its border box and what its descendants add (CSS Overflow 3
// section 2.2). The result is kept on the fragment.
func fragOverflow(f *Fragment) Rect {
	if f.ovfOK {
		return f.ovf
	}
	sc := ovfScratchPool.Get().(*ovfScratch)
	defer ovfScratchPool.Put(sc)
	stack := append(sc.stack[:0], ovfSt{f, false})
	defer func() { sc.stack = stack[:0] }()
	for len(stack) > 0 {
		i := len(stack) - 1
		cur := stack[i].f
		if cur.ovfOK {
			stack = stack[:i]
			continue
		}
		if !stack[i].expanded {
			stack[i].expanded = true
			// Box descendants reached through lines and inline pieces.
			walk := append(sc.walk[:0], cur)
			for len(walk) > 0 {
				w := walk[len(walk)-1]
				walk = walk[:len(walk)-1]
				for _, ch := range w.Children {
					if ch.Kind == FragBox {
						if !ch.ovfOK {
							stack = append(stack, ovfSt{ch, false})
						}
					} else if len(ch.Children) > 0 {
						walk = append(walk, ch)
					}
				}
			}
			sc.walk = walk[:0]
			continue
		}
		var r rectSet
		r.add(0, 0, cur.W, cur.H)
		if bs := cur.boxStyle(); bs != nil && bs.Contain&ContainLayout != 0 && (bs.OverflowX == OverflowVisible || bs.OverflowX == OverflowClip) && (bs.OverflowY == OverflowVisible || bs.OverflowY == OverflowClip) {
			// Layout containment makes the overflow of a box that does not
			// scroll ink overflow only: it adds nothing to the scrollable
			// overflow of its ancestors (CSS Containment 2 section 3.3).
			cur.ovf, cur.ovfOK = r.rect(), true
			stack = stack[:i]
			continue
		}
		in, oof, _ := collectOverflow(cur, false)
		r.addSet(in)
		r.addSet(oof)
		cur.ovf, cur.ovfOK = r.rect(), true
		stack = stack[:i]
	}
	return f.ovf
}

// ovfFr is a fragment and its offset in collectOverflow's walk.
type ovfFr struct {
	f      *Fragment
	ox, oy float64
	// capX limits the right edge the fragment's text adds to scrollable
	// overflow where spaces hang past the end of a line (hasCap).
	capX   float64
	hasCap bool
}

var ovfFrPool = sync.Pool{New: func() any { s := make([]ovfFr, 0, 64); return &s }}

type ovfSt struct {
	f        *Fragment
	expanded bool
}

// ovfScratch is the working memory of fragOverflow.
type ovfScratch struct {
	stack []ovfSt
	walk  []*Fragment
}

var ovfScratchPool = sync.Pool{New: func() any { return new(ovfScratch) }}

// makeScrollData measures a scroll container whose children are in place:
// the scrollport, the scrollable overflow extent and the scroll ranges (CSS
// Overflow 3 section 2.2; CSSOM View, Element scrolling members).
func makeScrollData(pl *fragPool, f *Fragment, e *edgeSet, room barRoom, bars barSet, ox, oy Overflow) *scrollData {
	return makeScrollDataDir(pl, f, e, room, bars, ox, oy, f.Box != nil && f.Box.Style.Direction == DirectionRTL)
}

// makeScrollDataDir is makeScrollData with the direction the content starts
// from given: leftward puts the scroll origin at the right edge.
func makeScrollDataDir(pl *fragPool, f *Fragment, e *edgeSet, room barRoom, bars barSet, ox, oy Overflow, rtl bool) *scrollData {
	sd := pl.newScroll()
	*sd = scrollData{bars: bars, room: room, canX: scrollsAxis(ox), canY: scrollsAxis(oy), userX: userScrolls(ox), userY: userScrolls(oy)}
	sd.cx = e.bl + room.l
	sd.cy = e.bt
	sd.cw = math.Max(0, f.W-e.bl-e.br-room.l-room.r)
	sd.ch = math.Max(0, f.H-e.bt-e.bb-room.bottom)
	in, oof, inM := collectOverflow(f, true)
	// The end padding follows in-flow content (CSS Overflow 3 section 2.2).
	right, left := sd.cx+sd.cw, sd.cx
	bottom := sd.cy + sd.ch
	if inM.ok {
		right = math.Max(right, inM.x1+e.pr)
		left = math.Min(left, inM.x0-e.pl)
		bottom = math.Max(bottom, inM.y1+e.pb)
	}
	if in.ok {
		bottom = math.Max(bottom, in.y1)
	}
	lanesLTR := false
	if b := f.Box; rtl && b != nil && b.Style.Grid.Lanes && (b.Style.Grid.TrackReverse || b.Style.Grid.FillReverse) {
		lanesLTR = true
	}
	if b := f.Box; b != nil && b.gridUsed != nil && b.Style.IsGridContainer() && !b.Style.WritingMode.Vertical() {
		// The tracks of a grid container are scrollable overflow even when
		// no item reaches them (CSS Grid 2 section 12.1, as the grid area
		// is the item's containing block); the end padding follows them.
		right = math.Max(right, sd.cx+e.pl+b.gridEnd[gCol]+e.pr)
		bottom = math.Max(bottom, sd.cy+e.pt+b.gridEnd[gRow]+e.pb)
		if rtl && !lanesLTR {
			left = math.Min(left, sd.cx+sd.cw-e.pr-b.gridEnd[gCol]-e.pl)
		}
	}
	if oof.ok {
		right = math.Max(right, oof.x1)
		left = math.Min(left, oof.x0)
		bottom = math.Max(bottom, oof.y1)
	}
	if lanesLTR && right > sd.cx+sd.cw+scrollEps {
		// A grid lanes container whose tracks or lanes are filled against the
		// inline direction overflows past its inline-start edge; that side is
		// scrollable too, from the left edge, instead of being lost (CSS Grid
		// 3 section 6.4).
		rtl = false
	}
	if rtl {
		sd.sw = sd.cx + sd.cw - left
		sd.loX = -math.Max(0, sd.sw-sd.cw)
	} else {
		sd.sw = right - sd.cx
		sd.hiX = math.Max(0, sd.sw-sd.cw)
	}
	sd.sh = bottom - sd.cy
	sd.hiY = math.Max(0, sd.sh-sd.ch)
	if !sd.canX {
		sd.loX, sd.hiX = 0, 0
	}
	if !sd.canY {
		sd.loY, sd.hiY = 0, 0
	}
	sd.needV = sd.sh > sd.ch+scrollEps
	sd.needH = sd.sw > sd.cw+scrollEps
	return sd
}

// ScrollMetrics are the CSSOM View scrolling members of an element: the
// padding box without scrollbars (clientWidth, clientHeight), the scrollable
// overflow extent (scrollWidth, scrollHeight) and the scroll offsets with
// their ranges. Sizes are rounded to whole pixels as CSSOM View does.
type ScrollMetrics struct {
	ScrollWidth, ScrollHeight int
	ClientWidth, ClientHeight int
	// ScrollLeft and ScrollTop are the current offsets, clamped to their
	// ranges. In a right-to-left scroll container ScrollLeft runs from
	// -(ScrollWidth-ClientWidth) to 0.
	ScrollLeft, ScrollTop float64
	// MinScrollLeft, MaxScrollLeft, MinScrollTop and MaxScrollTop bound the
	// offsets (all zero for a box that cannot scroll).
	MinScrollLeft, MaxScrollLeft, MinScrollTop, MaxScrollTop float64
	// Scrollable is true for the viewport (the root element) and for boxes
	// whose overflow is hidden, scroll or auto on an axis: boxes a script or
	// the host can scroll. VerticalBar and HorizontalBar say which classic
	// scrollbars the box shows.
	Scrollable, VerticalBar, HorizontalBar bool
}

func roundPx(v float64) int { return int(math.Round(v)) }

// ScrollMetrics returns the scrolling members of an element after layout. The
// root element answers for the viewport. An element without a box answers
// false. For an element that is not a scroll container the client size is its
// padding box and the scroll size the extent of its content, as for any
// element in CSSOM View.
func (p *Page) ScrollMetrics(id NodeID) (ScrollMetrics, bool) {
	p.Layout()
	f := p.boxFragment(id)
	if f == nil {
		return ScrollMetrics{}, false
	}
	var m ScrollMetrics
	if f.scr != nil {
		sd := f.scr
		m.ScrollWidth, m.ScrollHeight = roundPx(sd.sw), roundPx(sd.sh)
		m.ClientWidth, m.ClientHeight = roundPx(sd.cw), roundPx(sd.ch)
		m.MinScrollLeft, m.MaxScrollLeft, m.MinScrollTop, m.MaxScrollTop = sd.loX, sd.hiX, sd.loY, sd.hiY
		m.ScrollLeft, m.ScrollTop = p.scrollOf(id, sd)
		m.Scrollable = true
		m.VerticalBar, m.HorizontalBar = sd.bars.v, sd.bars.h
		return m, true
	}
	st := f.Box.Style
	bl, br, bt, bb := borderUsed(st, EdgeLeft), borderUsed(st, EdgeRight), borderUsed(st, EdgeTop), borderUsed(st, EdgeBottom)
	cw, ch := math.Max(0, f.W-bl-br), math.Max(0, f.H-bt-bb)
	ovf := fragOverflow(f)
	m.ClientWidth, m.ClientHeight = roundPx(cw), roundPx(ch)
	// The box's own border is not scrollable overflow: content must reach
	// past the border box before it adds to the scroll size.
	sw, sh := cw, ch
	if ovf.X+ovf.W > f.W {
		sw = math.Max(cw, ovf.X+ovf.W-bl)
	}
	if ovf.Y+ovf.H > f.H {
		sh = math.Max(ch, ovf.Y+ovf.H-bt)
	}
	m.ScrollWidth, m.ScrollHeight = roundPx(sw), roundPx(sh)
	return m, true
}

// boxFragment returns the first box fragment of an element.
func (p *Page) boxFragment(id NodeID) *Fragment {
	if id <= 0 || int(id) >= len(p.fragIndex()) {
		return nil
	}
	for _, fr := range p.fragIndex()[id] {
		if !fr.text && fr.f.Kind == FragBox {
			return fr.f
		}
	}
	return nil
}

// scrollOf returns the clamped scroll offsets of a scroller.
func (p *Page) scrollOf(id NodeID, sd *scrollData) (x, y float64) {
	if int(id) < len(p.scrolls) {
		s := p.scrolls[id]
		return sd.clampX(s[0]), sd.clampY(s[1])
	}
	return 0, 0
}

// ScrollOffset returns the scroll offsets of an element, clamped to what its
// content allows: scrollLeft and scrollTop. The root element is the
// viewport. Elements that cannot scroll answer zero.
func (p *Page) ScrollOffset(id NodeID) (x, y float64) {
	p.Layout()
	if f := p.boxFragment(id); f != nil && f.scr != nil {
		return p.scrollOf(id, f.scr)
	}
	return 0, 0
}

// ScrollTo sets the scroll offsets of a scroll container or of the viewport
// (the root element), clamped to its range, and reports whether they changed.
// A scroll container with scroll-snap-type settles on the nearest snap
// position (CSS Scroll Snap 1 section 6). Scrolling moves no box: geometry, the fragment tree and the display of
// fixed and sticky boxes follow the offsets without a new layout. A NaN
// offset leaves its axis alone. An element that cannot scroll is left as it
// is.
func (p *Page) ScrollTo(id NodeID, x, y float64) bool {
	before := p.scrollGen
	p.scrollToRaw(id, x, y)
	p.snapAfterScroll(id, 0, 0, false)
	return p.scrollGen != before
}

// scrollToRaw sets the offsets without settling on a snap position.
func (p *Page) scrollToRaw(id NodeID, x, y float64) bool {
	p.Layout()
	f := p.boxFragment(id)
	if f == nil || f.scr == nil || p.opts.Whole && id == p.tree.root {
		return false
	}
	ox, oy := p.scrollOf(id, f.scr)
	nx, ny := ox, oy
	if !math.IsNaN(x) {
		nx = f.scr.clampX(x)
	}
	if !math.IsNaN(y) {
		ny = f.scr.clampY(y)
	}
	if nx == ox && ny == oy {
		return false
	}
	for len(p.scrolls) <= int(id) {
		p.scrolls = append(p.scrolls, [2]float64{})
	}
	p.scrolls[id] = [2]float64{nx, ny}
	if id == p.tree.root {
		p.scrollX, p.scrollY = nx, ny
	}
	p.scrollGen++
	p.queueScroll(id)
	return true
}

// ScrollBy scrolls by a delta from the current offsets (see [Page.ScrollTo]).
func (p *Page) ScrollBy(id NodeID, dx, dy float64) bool {
	x, y := p.ScrollOffset(id)
	return p.ScrollTo(id, x+dx, y+dy)
}

// SetScroll sets the viewport's scroll offset. It is ScrollTo on the root
// element.
func (p *Page) SetScroll(x, y float64) { p.ScrollTo(p.tree.root, x, y) }

// ScrollGeneration counts the scroll changes made so far. A host that
// repaints on change compares it with the value it last drew.
func (p *Page) ScrollGeneration() uint64 { return p.scrollGen }

// scrollShift returns the offsets by which the children of a fragment are
// displaced: the negative of its scroll offsets.
func (p *Page) scrollShift(f *Fragment) (dx, dy float64) {
	if f.scr == nil || f.Node == NoNode || int(f.Node) >= len(p.scrolls) {
		return 0, 0
	}
	x, y := p.scrollOf(f.Node, f.scr)
	return -x, -y
}

// stickyShift returns how far a sticky box sits from its layout position at
// the current scroll offsets (CSS Position 3 section 3.4): it keeps the
// offsets its insets name from the scrollport of the nearest scroll
// container, without leaving its containing block.
func (p *Page) stickyShift(f *Fragment) (dx, dy float64) {
	if f.Kind != FragBox || f.Box == nil || f.Box.Style.Position != PositionSticky || f.parent == nil {
		return 0, 0
	}
	// A sticky box inside another sticky box moves with it: the shifts of the
	// ancestors up to the scroll container are applied first, outermost first.
	var chain []*Fragment
	for a := f.parent; a != nil && a.scr == nil; a = a.parent {
		chain = append(chain, a)
	}
	ax, ay := 0.0, 0.0
	for i := len(chain) - 1; i >= 0; i-- {
		a := chain[i]
		if a.Kind == FragBox && a.Box != nil && a.Box.Style.Position == PositionSticky && a.parent != nil {
			sx, sy := p.stickyShiftAt(a, ax, ay)
			ax, ay = ax+sx, ay+sy
		}
	}
	return p.stickyShiftAt(f, ax, ay)
}

// stickyShiftAt is stickyShift for a box whose ancestors are already shifted
// by (ax, ay) from their layout positions.
func (p *Page) stickyShiftAt(f *Fragment, ax, ay float64) (dx, dy float64) {
	st := f.Box.Style
	// The nearest scroll container above and the box's position within its
	// children's coordinates.
	bx, by := f.X, f.Y
	var sc *Fragment
	for a := f.parent; a != nil; a = a.parent {
		if a.scr != nil {
			sc = a
			break
		}
		bx += a.X
		by += a.Y
	}
	if sc == nil {
		return 0, 0
	}
	sd := sc.scr
	ox, oy := p.scrollOf(sc.Node, sd)
	// Scrollport in the scroller's children coordinates.
	px0, py0 := sd.cx+ox, sd.cy+oy
	px1, py1 := px0+sd.cw, py0+sd.ch
	// Containing block: the parent's content box.
	par := f.parent
	cbx0, cby0 := par.padL, par.padT
	cbx1, cby1 := cbx0+par.contW, cby0+par.contH
	// Parent's position is part of bx, by already when par is not the
	// scroller; shift the containing block into the same space.
	bx, by = bx+ax, by+ay
	if par != sc {
		cbx0, cby0, cbx1, cby1 = cbx0+bx-f.X, cby0+by-f.Y, cbx1+bx-f.X, cby1+by-f.Y
	} else {
		// A child of the scroll container itself may stick anywhere in the
		// container's scrollable overflow, which is larger than its content
		// box when the content overflows (observed in browsers).
		cbx0, cby0 = sd.cx, sd.cy
		cbx1, cby1 = sd.cx+math.Max(sd.cw, sd.sw), sd.cy+math.Max(sd.ch, sd.sh)
	}
	me := resolveEdges(st, par.contW)
	axis := func(start, size, mstart, mend float64, lo, hi Length, v0, v1, c0, c1 float64, basis float64) float64 {
		top := start - mstart
		span := size + mstart + mend
		pos := top
		if !hi.IsAuto() {
			if lim := v1 - hi.Resolve(basis) - span; pos > lim {
				pos = lim
			}
		}
		if !lo.IsAuto() {
			if lim := v0 + lo.Resolve(basis); pos < lim {
				pos = lim
			}
		}
		// The shift never takes the box out of its containing block, but a
		// box that already lies outside it is not pulled in: only the
		// displacement the insets cause is limited (CSS Position 3 section
		// 3.4.1; observed in browsers).
		if pos > top {
			pos = math.Min(pos, math.Max(c1-span, top))
		} else if pos < top {
			pos = math.Max(pos, math.Min(c0, top))
		}
		return pos - top
	}
	var l, r, t, b Length = st.Inset[EdgeLeft], st.Inset[EdgeRight], st.Inset[EdgeTop], st.Inset[EdgeBottom]
	dx = axis(bx, f.W, me.ml, me.mr, l, r, px0, px1, cbx0, cbx1, sd.cw)
	dy = axis(by, f.H, me.mt, me.mb, t, b, py0, py1, cby0, cby1, sd.ch)
	return
}

// fragShift returns the displacement of a fragment from its layout position
// caused by scrolling and sticky positioning: the scroll offsets of its
// ancestor scroll containers (fixed boxes of the viewport excepted) and the
// sticky shifts of itself and its ancestors.
func (p *Page) fragShift(f *Fragment) (dx, dy float64) {
	for cur := f; cur != nil; cur = cur.parent {
		sx, sy := p.stickyShift(cur)
		dx += sx
		dy += sy
		par := cur.parent
		if par == nil {
			break
		}
		if par.parent == nil && cur.Kind == FragBox && cur.Box != nil && cur.Box.Style.Position == PositionFixed {
			continue
		}
		px, py := p.scrollShift(par)
		dx += px
		dy += py
	}
	return
}

// boxStyle returns the style of the box a fragment was made for, nil for a
// fragment with no box.
func (f *Fragment) boxStyle() *Style {
	if f.Box == nil {
		return nil
	}
	return f.Box.Style
}
