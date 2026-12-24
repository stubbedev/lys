package onerender

import "math"

// Fragment is a node of the fragment tree: the laid-out geometry of a box,
// a line or a piece of text. Offsets are relative to the border-box origin of
// the parent fragment; the root fragment is positioned in the document.
// A fragment is valid until the next layout that changes the page: that
// layout may reuse the fragments of subtrees that did not change and reclaim
// the others, so a *Fragment (and the [Box] and [Style] it points to) must
// not be kept past the next [Page.Layout] or [Page.Update]. Copy the values
// you keep.
type Fragment struct {
	// Kind says what the fragment is.
	Kind FragmentKind
	// Node is the styled node the fragment belongs to (NoNode for anonymous
	// boxes and line boxes). For text fragments it is the text node.
	Node NodeID
	// Box is the box the fragment was made from.
	Box *Box
	// X, Y, W, H are the border box relative to the parent fragment's
	// border box origin, in CSS px.
	X, Y, W, H float64
	// Children are the child fragments in paint-neutral tree order: the order
	// of the box tree, lines in order, inline pieces in visual order.
	Children []*Fragment
	// Text is the text of a text fragment (source characters as laid out,
	// after white-space collapsing and text-transform).
	Text string
	// Continued is true when a later fragment of the same node follows
	// (a wrapped inline box, a box split by a column or page).
	Continued bool
	// Resumed is true when an earlier fragment of the same node precedes
	// this one: it carries on from a column or page break, so its start
	// has no border or padding (box-decoration-break: slice).
	Resumed bool
	// edgeOwn says which logical edges of an inline box a fragment holds when
	// bidi reordering cut the box into several stretches on one line (zero
	// otherwise: the box's pieces then follow their order across lines).
	edgeOwn uint8
	// Runs holds the shaped glyphs of a text fragment, one run per font.
	Runs []*GlyphRun

	// text fragments: where Text starts in its text item's collapsed string,
	// and the item's state for mapping offsets back to the node's data
	psOff   int
	psFlags uint8

	// clampLine is the last line a line-clamped container shows, clampY the
	// bottom of that line below the container's border-box top, and clampText
	// the ellipsis that ends it. Everything below clampY is not painted.
	// textColor is the colour of a text fragment that the ::first-line style
	// sets, when hasTextColor is set (CSS Pseudo-Elements 4 section 3.1).
	// textSt is the style the text is laid out in when that is not its
	// box's own (the ::first-letter and ::first-line styles); nil otherwise.
	// Painting takes the font metrics from it so the baseline matches layout.
	textSt       *Style
	textColor    Color
	hasTextColor bool
	// lineSt is the style an inline box has on the first line when the
	// ::first-line style changed what its paint reads; nil otherwise.
	lineSt *Style
	// firstBG is the ::first-line background of a first line box; transparent
	// for any other fragment.
	firstBG Color
	// firstTop and firstH place that background vertically: the content area
	// of the ::first-line font, from the line's top.
	firstTop, firstH float64
	clampLine        *Fragment
	clampY           float64
	clampText        string
	// clampSet marks a container that is cut at clampY even when no line ends
	// there.
	clampSet bool
	// anchorHidden is set on an anchor-positioned box that position-visibility
	// hides: neither it nor anything inside it paints or takes hits.
	anchorHidden bool

	parent *Fragment
	// ink is how far the fragment and what hangs from it paint, and among how
	// low it and its siblings before it do, and how high it and those after
	// it, below the top edge of their parent. leads says it is the first piece
	// of its inline box (see Page.spans).
	ink, among inkSpan
	leads      bool
	// glyphs is how far the glyphs of a text fragment paint below its top
	// edge, zero until it is asked for (see Page.glyphSpan).
	glyphs inkSpan
	// lineRTL is set on a line fragment whose paragraph resolved to
	// right-to-left, which for unicode-bidi: plaintext need not be the box's
	// direction.
	lineRTL    bool
	absX, absY float64 // scratch used while laying out: position in the formatting context
	seq        int32   // scratch: paint order among the children of a line
	baseline   float64 // distance of the first baseline below the border-box top
	lastBase   float64
	// islBase is, on a box of the other writing mode mapped into its
	// container's frame, how far its first baseline lies from the side its
	// blocks start at (left in vertical-lr, right in vertical-rl); hasIslBase
	// says it is set. Along the container's inline axis that is the baseline
	// the box aligns by.
	islBase    float64
	hasIslBase bool
	// inlBase is the baseline an inline-level grid lanes container sits on
	// when hasInl is set.
	inlBase float64
	hasInl  bool
	// rubyOver and rubyUnder are how far ruby annotations reach above and
	// below the box, which adds to the height of the line it sits in.
	rubyOver, rubyUnder float64
	hasBase             bool
	padL, padT          float64 // border + padding on the start sides (content box offset)
	// legend is set on a fieldset with a rendered legend.
	legend *legendGeom
	// capT and capB are the heights of the captions above and below the
	// grid of a table fragment: the table box proper, which carries the
	// background and borders, lies between them (CSS 2.2 section 17.4).
	capT, capB float64
	contW      float64
	contH      float64
	contHDef   bool // the content height was specified, so percentages of it resolve

	// ovf is the scrollable overflow in the fragment's own coordinates, valid
	// when ovfOK; clipX and clipY say the box clips that axis; scr is set on
	// scroll containers and on the root fragment (the viewport).
	ovf          Rect
	ovfOK        bool
	clipX, clipY bool
	scr          *scrollData

	// reach is how far the fragment's subtree extends below its top edge,
	// valid when reachOK (see subtreeReach); ghost marks a stand-in a page
	// holds for a box that ended on an earlier page and whose overflow
	// carries on here.
	reach   float64
	reachOK bool
	ghost   bool
	// fillCut says a box whose size a break shortened (it hung out of its
	// parent and the fragmentainer it started in had room left) still fills
	// that fragmentainer to its end where it is cut.
	fillCut bool
	// relDX and relDY are the offset of a relatively positioned box inside a
	// column strip. Fragmentation cuts the strip first and the pieces move
	// afterwards (CSS Positioned Layout 3 section 3.1: the offset applies
	// after the box has been fragmented).
	relDX, relDY float64
	// relShiftX and relShiftY are the offset position: relative moved the box
	// by, which the end padding of a flex container's scrollable overflow
	// does not follow.
	relShiftX, relShiftY float64
	// hangEnd is where, in a line's own coordinates, the content that does
	// not hang ends when preserved spaces hang past it (hangs): the hung
	// part adds nothing to scrollable overflow (CSS Text 3 section 4.1.3).
	hangEnd float64
	hangs   bool
	// carried marks a piece of a box that cloned its edges, cut only because
	// a monolithic box inside it runs on: it is painted as an ordinary slice.
	carried bool
	// pagedRows is set on a multi-column container in paged media whose
	// columns make several rows, one or more per page.
	pagedRows bool
	// softRows makes the row boundaries of pagedRows opportunities to break
	// rather than forced breaks.
	softRows bool
	// overReach is, on a multi-column container, how far in-flow content runs
	// past the end of its columns' flow (a box with a set height holding more
	// than it), relative to the content top; 0 when nothing does.
	overReach float64
	// rowBreak marks a column that starts a row of its container's columns
	// in the next fragmentainer of the flow around the container: a break
	// falls before it.
	rowBreak bool
	// sliced marks a piece of a box with gap decorations; sliceS is how far
	// into the whole box the piece begins and origPad the whole box's top
	// padding offset, which place the decoration in the piece.
	sliced          bool
	sliceS, origPad float64
	// endEdge is the border and padding below the content of the whole box a
	// piece was cut from, which the last piece ends with; 0 for a whole box.
	endEdge float64
	// sliceE is sliceS for the gutters that run the whole length of the
	// container: it is where the fragmentainer before ended when the break
	// dropped a gap.
	sliceE float64
	// kids indexes a long child list for slicing (see childIndex); it is
	// only ever read on the fragments a layout made, never on the pieces a
	// slice makes of them.
	kids *childIndex

	// pooled marks a fragment that lives in the page's slabs; mk is the sweep
	// that last reached it; ownKids says Children is a list of the pool that
	// no other fragment shares; spareRuns keeps the run list of a freed
	// fragment for the next one.
	// parFlows marks a flex container whose lines were cut apart and set one
	// column after the other, and cutPre a piece of such a line that already
	// is the part of its box in one column.
	parFlows, cutPre bool

	pooled    bool
	shared    bool // a copy points at this fragment's lists, which stay out of the pool
	ownKids   bool
	mk        uint32
	spareRuns []*GlyphRun
}

// FragmentKind is the kind of a [Fragment].
type FragmentKind uint8

// The fragment kinds.
const (
	// FragBox is a block-level or atomic box.
	FragBox FragmentKind = iota
	// FragLine is a line box.
	FragLine
	// FragInline is one line's piece of an inline box.
	FragInline
	// FragText is a run of text on one line.
	FragText
	// FragColumn is one column of a multi-column container, in which the
	// container's content is laid out. It has no node of its own.
	FragColumn
)

// GlyphRun is a run of shaped glyphs of one face at one size. Positions
// are along the baseline, in CSS px from the start of the fragment.
type GlyphRun struct {
	Face     *FontFace
	Size     float64
	Glyphs   []uint16
	Advances []float64 // px, per glyph, in visual order
	Clusters []int     // byte offset into the fragment's Text per glyph
	// OffsetX and OffsetY move each glyph from its pen position, in px, y
	// down (pair kerning and mark placement); nil when no glyph moves.
	OffsetX, OffsetY []float64
	RTL              bool
	// upright marks a run of a vertical line that stays upright instead of
	// turning with the line (see writing_mode.go).
	upright bool
	// tcy is the compression of a text-combine-upright cell (see piece.tcy);
	// 0 for ordinary text. A combined run is upright by construction.
	tcy float64
}

type marginStrut struct{ pos, neg float64 }

func (m marginStrut) add(v float64) marginStrut {
	if v >= 0 {
		if v > m.pos {
			m.pos = v
		}
	} else if v < m.neg {
		m.neg = v
	}
	return m
}

func (m marginStrut) sum() float64 { return m.pos + m.neg }

// floatRec is the margin box of a float in the coordinates of its block
// formatting context.
type floatRec struct {
	side           Float
	x0, x1, y0, y1 float64
	// initial marks the exclusion of an initial letter, which clear does not
	// reach.
	initial bool
	// shape is the float area of a float with shape-outside; nil means the
	// margin box. Only line boxes wrap by it (see bfcState.lineEdges).
	shape *floatShape
}

// move translates the float, and its shape, by (dx, dy). A shape is shared by
// the copies of a cached float, so it is copied rather than changed.
func (r *floatRec) move(dx, dy float64) {
	r.x0, r.x1, r.y0, r.y1 = r.x0+dx, r.x1+dx, r.y0+dy, r.y1+dy
	if r.shape != nil {
		r.shape = r.shape.translated(dx, dy)
	}
}

// bfcState holds the floats of one block formatting context.
type bfcState struct {
	floats     []floatRec
	shaped     int // floats with a shape
	shapeSegs  int // outline segments of those shapes
	lastTop    float64
	hasLastTop bool
	// aside holds the floats that flow apart from the content (see
	// layoutCtx.parFloats); the content does not wrap around them.
	aside *bfcState
}

const maxFloatsPerBFC = 4096

func (f *bfcState) add(r floatRec) {
	if r.shape != nil {
		f.shaped++
		f.shapeSegs += r.shape.size()
	}
	f.floats = append(f.floats, r)
	f.lastTop, f.hasLastTop = r.y0, true
}

// edges returns the free space [l, r] in [cbL, cbR] over the vertical span
// [y0, y1) (CSS 2.2 section 9.5).
func (f *bfcState) edges(cbL, cbR, y0, y1 float64) (l, r float64) {
	l, r = cbL, cbR
	for i := range f.floats {
		fl := &f.floats[i]
		if fl.y1 <= y0 || fl.y0 >= y1 && !(fl.y0 == y0 && y1 == y0) || fl.y0 >= y1 {
			if !(y1 == y0 && fl.y0 <= y0 && fl.y1 > y0) {
				continue
			}
		}
		if fl.side == FloatLeft {
			if fl.x1 > l {
				l = fl.x1
			}
		} else if fl.x0 < r {
			r = fl.x0
		}
	}
	return
}

// shiftInitial moves the exclusion of an initial letter down by dy.
func (f *bfcState) shiftInitial(dy float64) {
	for i := range f.floats {
		if f.floats[i].initial {
			f.floats[i].move(0, dy)
		}
	}
}

// clear returns the lowest bottom edge of the floats a clear value names, or
// -Inf.
func (f *bfcState) clearY(c Clear) float64 {
	y := math.Inf(-1)
	for i := range f.floats {
		fl := &f.floats[i]
		if fl.initial {
			continue
		}
		if (fl.side == FloatLeft && (c == ClearLeft || c == ClearBoth)) || (fl.side == FloatRight && (c == ClearRight || c == ClearBoth)) {
			if fl.y1 > y {
				y = fl.y1
			}
		}
	}
	return y
}

// nextFloatBottom returns the smallest float bottom edge below y that
// intrudes into [cbL, cbR], or +Inf.
func (f *bfcState) nextBottom(y float64) float64 {
	n := math.Inf(1)
	for i := range f.floats {
		if b := f.floats[i].y1; b > y && b < n {
			n = b
		}
	}
	return n
}

// place finds the position of a float (CSS 2.2 section 9.5.1 rules 1 to 9)
// whose margin box is w by h, wanting to start at y within [cbL, cbR].
func (f *bfcState) place(side Float, w, h, y, cbL, cbR float64) (x, py float64) {
	if f.hasLastTop && y < f.lastTop {
		y = f.lastTop
	}
	if len(f.floats) >= maxFloatsPerBFC {
		if side == FloatLeft {
			return cbL, y
		}
		return cbR - w, y
	}
	for iter := 0; iter < len(f.floats)+2; iter++ {
		l, r := f.edges(cbL, cbR, y, y+math.Max(h, 0.0001))
		if f.fits(side, w, y, y+math.Max(h, 0.0001), cbL, cbR) || len(f.floats) == 0 {
			if side == FloatLeft {
				return l, y
			}
			return r - w, y
		}
		nb := f.nextBottom(y)
		if math.IsInf(nb, 1) {
			if side == FloatLeft {
				return l, y
			}
			return r - w, y
		}
		y = nb
	}
	l, r := f.edges(cbL, cbR, y, y+math.Max(h, 0.0001))
	if side == FloatLeft {
		return l, y
	}
	return r - w, y
}

// fits reports whether a float of outer width w fits over [y0, y1) next to
// the floats there (CSS 2.2 section 9.5.1). A left float may not reach past
// the left edge of a right float, wherever that float is; and when another
// left float is beside it, it may not reach past the containing block's right
// edge either (rules 3 and 7). Right floats are the mirror image. With no
// float over the span it always fits: it overflows a narrow block as it must.
func (f *bfcState) fits(side Float, w, y0, y1, cbL, cbR float64) bool {
	l, r := cbL, cbR
	other, same := math.Inf(1), false
	if side != FloatLeft {
		other = math.Inf(-1)
	}
	over := false
	for i := range f.floats {
		fl := &f.floats[i]
		if fl.y1 <= y0 || fl.y0 >= y1 {
			continue
		}
		over = true
		switch {
		case fl.side == FloatLeft && side == FloatLeft:
			same = true
			if fl.x1 > l {
				l = fl.x1
			}
		case fl.side == FloatLeft:
			if fl.x1 > other {
				other = fl.x1
			}
		case side == FloatLeft:
			if fl.x0 < other {
				other = fl.x0
			}
		default:
			same = true
			if fl.x0 < r {
				r = fl.x0
			}
		}
	}
	if !over {
		return true
	}
	if side == FloatLeft {
		limit := other
		if same && cbR < limit {
			limit = cbR
		}
		return l+w <= limit+1e-9
	}
	limit := other
	if same && cbL > limit {
		limit = cbL
	}
	return r-w >= limit-1e-9
}

// Bits of [Fragment.edgeOwn].
const (
	edgeOwnSet   = 1 << 0 // the stretch is one of several on its line
	edgeOwnStart = 1 << 1 // holds the box's start edge
	edgeOwnEnd   = 1 << 2 // holds the box's end edge
)

// settleRel moves a fragmented piece by the relative offset its box was
// given in the column strip and clears it.
func (f *Fragment) settleRel() {
	f.X += f.relDX
	f.Y += f.relDY
	f.relDX, f.relDY = 0, 0
}

// repeatTop is the border and padding at the start of a box that a
// box-decoration-break: clone box draws again where a break resumes it. A
// fieldset's legend is drawn once, in the first fragment (HTML Standard
// section 15.5.12), so the space it makes is not repeated.
func (f *Fragment) repeatTop() float64 {
	if f.legend == nil {
		return f.padT
	}
	return f.padT - f.legend.extra
}

// drawsLegend reports whether f is the piece of a fieldset its legend is in.
func (f *Fragment) drawsLegend() bool { return f.legend != nil && !f.Resumed }

// legendGeom is what the legend of a fieldset changes about its box: the
// legend sits in the block-start border, which runs through its middle and is
// interrupted behind it (HTML Standard section 15.3.13; the middle is what
// browsers draw).
type legendGeom struct {
	box *Box // the legend
	// extra is how far the legend pushed the content box below the border: it
	// sits in the first fragment only.
	extra float64
	// rise is how far the legend stands out above the border.
	rise float64
	// gap is the stretch of the border the legend interrupts, from the
	// fieldset's own corner.
	gap Rect
}

// settleRelTree applies the pending relative offsets of f and everything
// under it, as slicing does for the pieces of a strip. A repeated table
// section is a copy of the strip's own, which still holds them. Only the
// copy is touched, and only to a bounded number of fragments.
func (f *Fragment) settleRelTree() {
	stack := []*Fragment{f}
	for n := 0; len(stack) > 0 && n < 1<<16; n++ {
		g := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		g.settleRel()
		stack = append(stack, g.Children...)
	}
}
