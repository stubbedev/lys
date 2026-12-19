package onerender

import (
	"math"
	"sort"
)

// The fragmentation engine (CSS Fragmentation 3). A fragmented flow is first
// laid out as one tall strip at the fragmentainers' inline size, which the
// block and inline engines already do. The engine then finds the places
// where the strip may break, chooses breaks for fragmentainers of given
// block sizes, and rewrites the strip into one fragment tree per
// fragmentainer. Multi-column layout uses it with columns; paged media uses
// it with pages whose sizes may differ.

// FragmentationKind says what a flow is fragmented into.
type FragmentationKind uint8

// The kinds of fragmentainer.
const (
	// FragmentColumns breaks a flow into columns: column and always force
	// breaks, avoid and avoid-column discourage them.
	FragmentColumns FragmentationKind = iota
	// FragmentPages breaks a flow into pages: page, left, right, recto,
	// verso and always force breaks, avoid and avoid-page discourage them.
	FragmentPages
)

// BreakLevel says what a break violates. The zero value is nothing.
type BreakLevel uint8

// The break levels, from best to worst.
const (
	// BreakLevelNone violates nothing.
	BreakLevelNone BreakLevel = iota
	// BreakLevelOrphansWidows breaks only the orphans and widows counts.
	BreakLevelOrphansWidows
	// BreakLevelAvoid breaks an avoid value.
	BreakLevelAvoid
)

// BreakPoint is a place between two pieces of content where a strip may be
// cut. Positions are block offsets from the top of the strip.
type BreakPoint struct {
	// End is where the content above the break ends and Start where the
	// content below resumes in the next fragmentainer; the margin between
	// them is dropped at the break.
	End, Start float64
	// Forced marks a break the style demands.
	Forced bool
	// Level says what the break violates (CSS Fragmentation 3 section 4.4).
	Level BreakLevel
	// grp, k, n, orph and wid describe a break between lines: the lines of
	// the block are group grp (1-based into Fragmenter.groups), the break
	// follows line k of n. Orphans and widows count the lines in the
	// fragmentainer the break would end, so the level is decided when the
	// strip is cut.
	grp, k, n, orph, wid int32
	// Side carries the page side a forced break asks for (left, right,
	// recto or verso) for the page layer to act on; BreakAuto otherwise.
	Side BreakValue

	// name is the used page name of the content after the break and next
	// the first box below it, both set only when page names are tracked.
	name string
	next *Box
	// la and lb are the innermost boxes on either side of a forced break
	// between blocks; two forced breaks between the same pair are one.
	la, lb *Box
	// afterBox marks a forced break the box above it asks for (break-after),
	// as opposed to one only the box below asks for.
	afterBox bool
	// abs marks a break inside an absolutely positioned box.
	abs bool
	// need is set on the break right after a table's repeated header: the
	// height a page needs to hold that header, the row below it and the
	// repeated footer. A page cannot do better by breaking here when the
	// row does not fit even then.
	need float64
}

// span is the strip extent of a monolithic box, overflow included.
type span struct{ top, bottom float64 }

// room is empty block space inside a box that may be cut anywhere when it
// is what does not fit.
type room struct {
	lo, hi float64
	avoid  bool
	// closed says a cut may also fall at hi: the content that follows
	// starts there and nothing is cut off it.
	closed bool
	// over says the room is overflow of a box with a block size of its own: a
	// cut falls in it only where no room of the flow does.
	over bool
	// auto says the box the room is in has no block size of its own: a break
	// beside an unbreakable box makes it grow, so the room is no place to cut
	// there. A box with a set block size carries on across the break instead.
	auto bool
	// row says the room is inside an item of a row flex container: the items
	// of a line break together, so a cut through an avoid box in one of them
	// is no cleaner for the room another item has there.
	row bool
}

// Fragmenter holds the break points of one strip.
type Fragmenter struct {
	kind   FragmentationKind
	points []BreakPoint
	rooms  []room
	// length is the block size of the strip.
	length float64
	// cutShort is set by the last nextRaw call when it kept more content on
	// the last allowed fragmentainer than fits there.
	cutShort bool
	// contentEnd is where the last box or line of the strip ends, when
	// sliceOverflow is set: a box that nothing breaks carries on in the next
	// fragmentainers only as far as there is content.
	contentEnd    float64
	sliceOverflow bool
	// trail is margin below the last box that Balance counts toward its
	// first guess but not toward what has to fit.
	trail float64
	// floats holds the strip extents of the floats in a columns strip, by
	// top, so a cut can move a float that crosses a column end to the next.
	floats []floatSpan
	// parSkip names the floats that flow in parallel with the content around
	// them: they are no part of the cuts, and par lists their strip extents.
	parSkip map[*Box]*Box
	// preferPoints says a clean break point is cut in preference to a cut through
	// the overflow of a box with a block size of its own: the strip is one line
	// of a flex container that breaks on its own.
	preferPoints bool
	// overLo is where the overflow room that roomAt last found starts.
	overLo float64
	// flowEnd is where the in-flow content of the strip ends, floats left out.
	flowEnd float64
	// clearTops are the strip offsets of the boxes that clear floats, with
	// the sides they clear.
	clearTops []clearAt
	par       []floatSpan

	// groups holds the top offsets of the lines of each block that has
	// break points between its lines.
	groups [][]float64
	// pageFlexLines are the flex lines of row flex containers that hold several
	// items, by top; lineReach[i] is the largest bottom among pageFlexLines[0..i].
	pageFlexLines []pageFlexLine
	lineReach     []float64
	dynamic       bool // some point's level depends on where the cut starts

	repeats []tableRepeat
	fullH   float64 // the full block size of the fragmentainer being filled
	// headRoom is what the box edges drawn again at the top of the fragmentainer
	// being filled (a cloned border, a repeated table header) take from it.
	headRoom  float64
	spans     []span // strip extents of the monolithic boxes, by top
	spanReach []float64
	// monos are the strip extents of the boxes in columns that cannot break:
	// a cut through empty room beside one of them would cut it.
	monos []span
	reach []float64 // reach[i] is the largest hi among rooms[0..i]
	// shifts lists the moves of content that SliceConsumed made, in order.
	shifts     []shiftRec
	nextForced []int32 // index of the first forced point at or after i
	prevL0     []int32 // index of the last level-0 point at or before i
	prevL1     []int32 // index of the last level 0 or 1 point at or before i
	// unbreakable is the block size of the tallest line or monolithic box of
	// a columns strip, which no column can be shorter than.
	unbreakable float64
	// balanced says the columns are balanced, whose heights ignore the margins
	// below floats.
	balanced bool

	// root and maxDepth say what the strip is, so a break that makes a
	// box's remaining size shorter can cut a new strip from it.
	root     *Fragment
	maxDepth int
	// hangs says some box of a columns strip has an in-flow child that
	// reaches below the box's own end.
	hangs bool
	// flexLines says a row flex container with several items is in a columns
	// strip.
	flexLines bool
}

// Limits of the engine on hostile input.
const (
	maxFragmentainers = 100000
	fragEps           = 1e-4
)

// Length returns the block size of the strip.
func (fr *Fragmenter) Length() float64 { return fr.length }

// Points returns the break points in strip order.
func (fr *Fragmenter) Points() []BreakPoint { return fr.points }

// isMonolithicIn reports whether a box fragment cannot be broken inside a
// fragmentainer of the given kind (CSS Fragmentation 3 section 4.1):
// replaced boxes, scroll containers, markers, nested multi-column
// containers and, in columns, boxes laid out by their own formatting model.
// Pages break through flex and grid containers and tables, between their lines,
// rows and tracks, and through boxes that only clip their overflow
// (CSS Fragmentation 3 section 4.1 leaves it to the layout model; observed
// in browsers).
func isMonolithicIn(f *Fragment, kind FragmentationKind) bool {
	b := f.Box
	if b == nil {
		return false
	}
	if b.Kind == BoxReplaced || b.Atomic || b.Anonymous && b.Node != NoNode {
		return true
	}
	st := b.Style
	scroll := func(o Overflow) bool {
		return o != OverflowVisible && o != OverflowClip && (kind != FragmentPages || o != OverflowHidden)
	}
	// overflow does not apply to table rows and row groups (CSS 2.2 section
	// 11.1.1), so they stay breakable whatever it says.
	if d := st.Display; (scroll(st.OverflowX) || scroll(st.OverflowY)) && d != DisplayTableRow && !isTableRowGroup(d) {
		return true
	}
	if st.isMulticol() {
		// Columns that make several rows follow the pages: the rows are
		// what a page break falls between (CSS Multi-column 1 section 9).
		return !f.pagedRows
	}
	// A box with size containment lays out as if empty, so its pieces cannot
	// be told apart across a break (observed in browsers; CSS Containment 2
	// section 3.1).
	return st.Contain&ContainSize != 0
}

// blocksInOrder reports whether fragments are in top-to-bottom order.
func blocksInOrder(b []*Fragment) bool {
	for i := 1; i < len(b); i++ {
		if b[i].Y < b[i-1].Y {
			return false
		}
	}
	return true
}

func isHeaderOrFooter(f *Fragment) bool {
	if f.Box == nil {
		return false
	}
	d := f.Box.Style.Display
	return d == DisplayTableHeaderGroup || d == DisplayTableFooterGroup
}

// isTableSection reports whether a fragment is a row group or a row, whose
// pieces end where their last row ends rather than at the page's edge
// (observed in browsers).
func isTableSection(f *Fragment) bool {
	if f.Box == nil {
		return false
	}
	switch f.Box.Style.Display {
	case DisplayTableRow, DisplayTableRowGroup, DisplayTableHeaderGroup, DisplayTableFooterGroup:
		return true
	}
	return false
}

// isTrackContainer reports whether a box lays its children out in lines,
// tracks or rows that side-by-side children share.
func isTrackContainer(f *Fragment) bool {
	if f.Box == nil {
		return false
	}
	switch f.Box.Style.Display {
	case DisplayFlex, DisplayInlineFlex, DisplayGrid, DisplayInlineGrid, DisplayTable, DisplayInlineTable, DisplayTableRow,
		DisplayTableRowGroup, DisplayTableHeaderGroup, DisplayTableFooterGroup:
		return true
	}
	return false
}

// isColumnFlex reports whether a fragment is a flex container that lays its
// items out along the block axis.
func isColumnFlex(f *Fragment) bool {
	if f.Box == nil || f.Box.Style.Display != DisplayFlex && f.Box.Style.Display != DisplayInlineFlex {
		return false
	}
	d := f.Box.Style.Flex.Direction
	return (d == FlexColumn || d == FlexColumnReverse) && !f.Box.Style.WritingMode.Vertical()
}

func isForcedBreak(v BreakValue, kind FragmentationKind) bool {
	switch v {
	case BreakAlways:
		return true
	case BreakColumn:
		return kind == FragmentColumns
	case BreakPage, BreakLeft, BreakRight, BreakRecto, BreakVerso:
		return kind == FragmentPages
	}
	return false
}

func isAvoidBreak(v BreakValue, kind FragmentationKind) bool {
	switch v {
	case BreakAvoid:
		return true
	case BreakAvoidColumn:
		return kind == FragmentColumns
	case BreakAvoidPage:
		return kind == FragmentPages
	}
	return false
}

func isInFlowBlock(f *Fragment) bool {
	return f.Kind == FragBox && f.Box != nil && !f.Box.OutOfFlow
}

// edgeBreakValue returns the break value that applies at the start (first
// true) or end of a box, taking it from the box or, when nothing separates
// the box's edge from its first or last child, from that child (CSS
// Fragmentation 3 section 3.1: break values propagate to the parent).
func edgeBreakValue(f *Fragment, first bool, kind FragmentationKind, frame WritingMode) (BreakValue, int) {
	var val BreakValue
	for depth := 0; f != nil && depth < 64; depth++ {
		st := f.Box.Style
		v := st.BreakAfter
		if first {
			v = st.BreakBefore
		}
		if val == BreakAuto || isForcedBreak(v, kind) {
			if v != BreakAuto {
				val = v
			}
		}
		if isForcedBreak(val, kind) {
			return val, depth
		}
		if f.Box.Style.Display == DisplayTableRow {
			// The cells of a row share its edges: a forced break before or
			// after any of them is one before or after the row (CSS
			// Fragmentation 3 section 3.1).
			for _, c := range f.Children {
				if c.Kind == FragBox && c.Box != nil {
					if v, d := edgeBreakValue(c, first, kind, frame); isForcedBreak(v, kind) {
						return v, depth + 1 + d
					} else if val == BreakAuto && isAvoidBreak(v, kind) {
						// An avoid in any cell asks the row not to be broken
						// from its neighbour (observed in browsers).
						val = v
					}
				}
			}
		}
		// A box with size containment lays out as if it were empty: what it
		// holds has no say at its edges (CSS Containment 2 section 3.1;
		// observed in browsers).
		if f.Box.Style.Contain&ContainSize != 0 {
			break
		}
		// Descend only when the box's edge touches the child's.
		// A flex container passes the break values of its items on whatever
		// its own border and padding (CSS Flexbox 1 section 12; observed in
		// browsers).
		flex := f.Box.Style.Display == DisplayFlex || f.Box.Style.Display == DisplayInlineFlex
		bw0, bs0 := fragBlockBorder(f, true, frame)
		if bs0 == BorderNone {
			bw0 = 0 // a border with no style is no border (CSS Backgrounds 3 section 4.2)
		}
		// The edge of a multi-column container does not stop a spanner's
		// break value: the container moves as a whole (observed in browsers).
		mcEdge := first && f.Box.Style.isMulticol()
		if !flex && !mcEdge && (f.padT > 0 && first || bw0 > 0 && first) {
			break
		}
		var next *Fragment
		if first {
			for _, c := range f.Children {
				if c.Kind == FragColumn {
					// Columns come first: a spanner after them is not the
					// first child.
					break
				}
				if isInFlowBlock(c) {
					next = c
					break
				}
			}
		} else {
			for i := len(f.Children) - 1; i >= 0; i-- {
				if f.Children[i].Kind == FragColumn {
					break
				}
				if isInFlowBlock(f.Children[i]) {
					next = f.Children[i]
					break
				}
			}
			if bw1, bs1 := fragBlockBorder(f, false, frame); !flex && bw1 > 0 && bs1 != BorderNone && !f.Box.Style.isMulticol() {
				break
			}
		}
		if next == nil {
			break
		}
		if flex {
			// A reversed flex container, or one that reorders its items,
			// begins and ends with the items that come first and last on
			// screen, whatever their order in the source (CSS Flexbox 1
			// section 12).
			if edge := visualEdgeItems(f, first); len(edge) > 0 {
				if v := unitEdgeValue(edge, first, kind, frame); isForcedBreak(v, kind) {
					return v, depth + 1
				}
				next = edge[0]
			}
		}
		if first && flex && val == BreakAuto && isColumnFlex(f) && f.Box.Style.Flex.Wrap != FlexWrapNowrap {
			// The first item of every line of a multi-line column flex container
			// starts the container's flow in its own stack: an avoid on it is
			// one on the container's start (observed in browsers).
			for _, c := range f.Children {
				if isInFlowBlock(c) && math.Abs(c.Y-next.Y) < fragEps {
					if v, _ := edgeBreakValue(c, true, kind, frame); isAvoidBreak(v, kind) {
						val = v
						break
					}
				}
			}
		}
		if fx, gridCols := flexRowOf(f), kind == FragmentColumns && f.Box.Style.IsGridContainer(); fx != nil || gridCols {
			// A forced break on any item of the first or last flex line is a
			// break before or after the line: breaks do not fall between
			// items that share one (CSS Flexbox 1 section 12; observed in
			// browsers).
			var blocks []*Fragment
			for _, c := range f.Children {
				if isInFlowBlock(c) {
					blocks = append(blocks, c)
				}
			}
			if units := blockUnits(blocks, kind, true, fx, false, gridCols); len(units) > 0 {
				u := units[len(units)-1]
				if first {
					u = units[0]
				}
				if len(u.frags) > 1 {
					if v := unitEdgeValue(u.frags, first, kind, frame); isForcedBreak(v, kind) {
						return v, depth + 1
					} else if val == BreakAuto && isAvoidBreak(v, kind) {
						// An avoid on any item of the line is one on the line.
						val = v
					}
				}
			}
		}
		f = next
	}
	return val, 0
}

// CollectBreaks finds the break points and cuttable rooms of a strip. root
// is the strip's top fragment; offsets of its descendants add up from its
// top, which is strip offset zero. The walk uses an explicit stack, so
// depth costs no recursion.
func CollectBreaks(root *Fragment, kind FragmentationKind, maxDepth int) *Fragmenter {
	return collectBreaks(root, kind, maxDepth, nil, WritingModeHorizontalTb, nil)
}

// collectBreaks is CollectBreaks with page names: when names is not nil it
// gives the used page name of a box, and a change of name between two
// blocks forces a break (CSS Paged Media 3 section 7.2).
func collectBreaks(root *Fragment, kind FragmentationKind, maxDepth int, names func(*Box) string, wm WritingMode, hoisted map[*Fragment]bool) *Fragmenter {
	fr := &Fragmenter{kind: kind, length: root.H, root: root, maxDepth: maxDepth}
	type frame struct {
		f     *Fragment
		y0    float64
		avoid bool
		depth int
		abs   bool
		// sized says a box above has a block size of its own, which a repeated
		// table header or footer below it would have to share.
		sized bool
		// end is where the nearest box above with a block size of its own ends:
		// what hangs out below it is overflow, which is no place to break while
		// the flow has one.
		end float64
		// row says the box is inside an item of a row flex container.
		row bool
	}
	stack := []frame{{root, 0, isAvoidInside(root, kind), 0, false, false, math.Inf(1), false}}
	inflowEnd := 0.0
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		f, y0 := cur.f, cur.y0
		if cur.depth >= maxDepth || isMonolithicIn(f, kind) && f != root {
			if kind == FragmentColumns && !cur.abs && f.H > 0 && f.Box != nil && !f.Box.OutOfFlow && !f.Box.Style.isMulticol() {
				fr.unbreakable = math.Max(fr.unbreakable, f.H)
				fr.monos = append(fr.monos, span{y0, y0 + f.H})
			}
			if kind == FragmentPages && !cur.abs && f.H > 0 && f != root {
				fr.spans = append(fr.spans, span{y0, y0 + math.Max(f.H, subtreeReach(f, maxDepth))})
			}
			continue
		}
		if f.parFlows && f != root && kind == FragmentColumns {
			// The lines of this container were cut apart already: the strip
			// may be cut anywhere inside it, at the ends of its columns.
			if f.H > 0 && !cur.abs {
				fr.rooms = append(fr.rooms, room{y0, y0 + f.H, cur.avoid, false, false, false, false})
			}
			continue
		}
		var blocks, lines []*Fragment
		for _, c := range f.Children {
			switch {
			case c.Kind == FragLine:
				lines = append(lines, c)
			case isInFlowBlock(c):
				blocks = append(blocks, c)
			}
		}
		if kind == FragmentColumns && !cur.abs && !fr.hangs && f != root && f.H > 0 && f.Box != nil && f.Box.Style.OverflowY == OverflowVisible {
			for _, c := range blocks {
				if c.Y+c.H > f.H+fragEps {
					fr.hangs = true
					break
				}
			}
		}
		if kind == FragmentColumns && !cur.abs && f != root && f.H > 0 && isAvoidInside(f, kind) && !f.Box.OutOfFlow {
			// Balanced columns are not made shorter than a box that asks not
			// to be broken (CSS Multi-column 1 section 7.1, CSS Fragmentation 3
			// section 3.2).
			fr.unbreakable = math.Max(fr.unbreakable, f.H)
		}
		if !cur.abs {
			for _, c := range blocks {
				inflowEnd = math.Max(inflowEnd, y0+c.Y+c.H)
			}
			for _, c := range lines {
				inflowEnd = math.Max(inflowEnd, y0+c.Y+c.H)
				if kind == FragmentColumns {
					fr.unbreakable = math.Max(fr.unbreakable, c.H)
				}
			}
		}
		if f.pagedRows {
			// Each row of columns ends a page: the columns that did not fit
			// the row go to the next one (CSS Multi-column 1 section 9).
			var prev, lastBlock, rowEnd *Fragment
			for _, c := range f.Children {
				if isInFlowBlock(c) {
					if rowEnd != nil {
						// A forced break before a spanner that follows a row of
						// columns.
						if v, _ := edgeBreakValue(c, true, kind, wm); isForcedBreak(v, kind) {
							p := BreakPoint{End: y0 + rowEnd.Y + rowEnd.H, Start: y0 + c.Y, Forced: true}
							p.Start = math.Max(p.Start, p.End)
							p.abs = cur.abs
							fr.points = append(fr.points, p)
						}
						rowEnd = nil
					}
					lastBlock = c
					prev = nil
				}
				if c.Kind != FragColumn {
					continue
				}
				if prev == nil && lastBlock != nil {
					// A forced break after a spanner (or any block) that
					// comes before a row of columns.
					if v, _ := edgeBreakValue(lastBlock, false, kind, wm); isForcedBreak(v, kind) {
						p := BreakPoint{End: y0 + lastBlock.Y + lastBlock.H, Start: y0 + c.Y, Forced: true, afterBox: true}
						p.Start = math.Max(p.Start, p.End)
						p.abs = cur.abs
						fr.points = append(fr.points, p)
					}
					lastBlock = nil
				}
				if prev != nil && c.rowBreak && (c.Y > prev.Y+fragEps || prev.H <= 0) {
					p := BreakPoint{End: y0 + prev.Y + prev.H, Start: y0 + c.Y, Forced: !f.softRows}
					if names != nil {
						p.name = names(f.Box)
					}
					p.abs = cur.abs
					fr.points = append(fr.points, p)
				}
				prev = c
				if rowEnd == nil || c.Y+c.H > rowEnd.Y+rowEnd.H {
					rowEnd = c
				}
			}
		}
		// Between lines (class B).
		if n := len(lines); n > 1 {
			orph, wid := f.Box.Style.Orphans, f.Box.Style.Widows
			if orph < 1 {
				orph = 1
			}
			if wid < 1 {
				wid = 1
			}
			tops := make([]float64, n)
			for k := range lines {
				tops[k] = y0 + lines[k].Y
			}
			fr.groups = append(fr.groups, tops)
			for k := 1; k < n; k++ {
				a, b := lines[k-1], lines[k]
				p := BreakPoint{End: y0 + a.Y + a.H, Start: y0 + b.Y}
				if names != nil {
					p.name = names(f.Box)
				}
				switch {
				case cur.avoid:
					p.Level = BreakLevelAvoid
				case n < orph+wid && (k < orph || n-k < wid):
					p.Level = BreakLevelAvoid
				default:
					p.grp, p.k, p.n, p.orph, p.wid = int32(len(fr.groups)), int32(k), int32(n), int32(orph), int32(wid)
				}
				if p.Start < p.End {
					p.Start = p.End
				}
				p.abs = cur.abs
				fr.points = append(fr.points, p)
			}
		}
		if f != root && f.Box != nil && f.Box.Style.BoxDecorationClone && f.H > 0 {
			// box-decoration-break: clone draws a box's top border and
			// padding again on a page that resumes it, and its bottom ones
			// where it is cut (CSS Fragmentation 3 section 5.3), so those
			// take room on each page.
			top := f.repeatTop()
			bottom := math.Max(0, f.H-f.padT-f.contH)
			if top > 0 || bottom > 0 {
				fr.repeats = append(fr.repeats, tableRepeat{t0: y0, t1: y0 + f.H, hh: top, hf: bottom})
			}
		}
		var repHead *Fragment
		var repFoot float64
		if (kind == FragmentPages || kind == FragmentColumns && !cur.sized) && f.Box != nil && (f.Box.Style.Display == DisplayTable || f.Box.Style.Display == DisplayInlineTable) {
			var hd, ft *Fragment
			for _, c := range blocks {
				switch c.Box.Style.Display {
				case DisplayTableHeaderGroup:
					if hd == nil && repeatsOnPages(c) {
						hd = c
					}
				case DisplayTableFooterGroup:
					if ft == nil && repeatsOnPages(c) {
						ft = c
					}
				}
			}
			if hd != nil || ft != nil {
				r := tableRepeat{t0: y0, t1: y0 + f.H, table: true}
				if hd != nil {
					repHead, repFoot = hd, 0
				}
				if ft != nil {
					repFoot = ft.H
				}
				if hd != nil {
					r.hh = hd.H
				}
				if ft != nil {
					r.hf, r.t1 = ft.H, y0+ft.Y
				}
				fr.repeats = append(fr.repeats, r)
			}
		}
		// Between blocks (class A). Children that share a line, row or
		// track of a flex, grid or table box form one unit that only breaks
		// as a whole.
		if f.Box != nil && (f.Box.Style.Display == DisplayFlex || f.Box.Style.Display == DisplayInlineFlex || f.Box.Style.IsGridContainer() || f.Box.Style.Display == DisplayTable || f.Box.Style.Display == DisplayInlineTable) && !blocksInOrder(blocks) {
			// A reversed flex container (or one that reorders its items)
			// breaks in visual order (CSS Flexbox 1 section 12), and so does a
			// table, whose header and footer groups come before its rows in the
			// box tree (CSS Tables 3 section 3.2).
			sorted := append([]*Fragment(nil), blocks...)
			sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Y < sorted[j].Y })
			blocks = sorted
		}
		units := blockUnits(blocks, kind, isTrackContainer(f), flexRowOf(f), kind == FragmentColumns && (isColumnFlex(f) || f.Box != nil && f.Box.Style.Display == DisplayTableRow), f.Box != nil && f.Box.Style.IsGridContainer())
		if kind == FragmentColumns && !cur.abs && len(blocks) > 1 && flexRowOf(f) != nil {
			fr.flexLines = true
		}
		if fx := flexRowOf(f); fx != nil && kind == FragmentPages && !cur.abs {
			for _, u := range units {
				if len(u.frags) > 1 {
					fr.pageFlexLines = append(fr.pageFlexLines, newFlexLine(fx, y0, u.frags))
				}
			}
		}
		if len(blocks) > 0 && f != root && !cur.abs {
			// Clearance leaves a gap above the first in-flow child that a
			// float fills: the end of the float is a class C break point
			// there, between the floats and the box that clears them (CSS
			// Fragmentation 3 section 4.1).
			if b0 := blocks[0]; b0.Box != nil && b0.Box.Style.Clear != ClearNone && !b0.Box.OutOfFlow &&
				b0.Y > f.padT+math.Max(0, boxMargin(b0, f.W, EdgeTop))+fragEps {
				p := BreakPoint{End: y0 + b0.Y, Start: y0 + b0.Y, abs: cur.abs}
				if cur.avoid || isAvoidBreak(unitEdgeValue([]*Fragment{b0}, true, kind, wm), kind) {
					p.Level = BreakLevelAvoid
				}
				fr.points = append(fr.points, p)
				// The gap itself may be cut anywhere: what is left of it in the
				// next fragmentainer is dropped with the break.
				if y0+b0.Y > y0+f.padT+fragEps {
					fr.rooms = append(fr.rooms, room{y0 + f.padT, y0 + b0.Y, cur.avoid, false, false, false, false})
				}
			}
		}
		for k := 1; k < len(units); k++ {
			a, b := units[k-1], units[k]
			// What hangs below a box of a set height is overflow, a poor place
			// to break when the flow has better ones, once a monolithic box has been
			// passed.
			overflowBreak := kind == FragmentColumns && f != root && f.H > 0 && b.top >= f.H-fragEps && f.Box != nil && f.Box.Style.Height.Kind != LengthAuto && isMonolithicIn(a.frags[len(a.frags)-1], kind)

			p := BreakPoint{End: y0 + a.bottom, Start: y0 + b.top}
			if repHead != nil && a.frags[0] == repHead {
				// Breaking right after a repeated header only helps if the
				// row below fits a page of its own with the header and
				// footer drawn again (CSS Tables 3 section 3.2; observed in
				// browsers).
				p.need = repHead.H + (b.bottom - b.top) + repFoot
			}
			if (kind == FragmentPages || kind == FragmentColumns && !cur.sized) && (isHeaderOrFooter(a.frags[0]) || isHeaderOrFooter(b.frags[0])) {
				// A header stays with the first row and a footer with the
				// last.
				p.Level = BreakLevelAvoid
			}
			va := unitEdgeValue(a.frags, false, kind, wm)
			vb := unitEdgeValue(b.frags, true, kind, wm)
			nameChange := false
			if names != nil {
				p.name, p.next = edgeName(b.frags[0], true, names), b.frags[0].Box
				nameChange = edgeName(a.frags[len(a.frags)-1], false, names) != p.name
			}
			switch {
			case nameChange || isForcedBreak(va, kind) || isForcedBreak(vb, kind):
				p.Forced = true
				p.Side = pageSide(va, vb)
				p.la, p.lb = edgeLeaf(a.frags[len(a.frags)-1], false), edgeLeaf(b.frags[0], true)
				p.afterBox = isForcedBreak(va, kind)
				if kind == FragmentColumns && isColumnFlex(f) && f.Box != nil && !cur.abs {
					// Margins of flex items do not collapse: the margin after a
					// forced break stays and the item's own margin above it and the
					// gap between items are dropped (CSS Fragmentation 3 section 5.2).
					p.Start = p.End
					if bb := b.frags[0].Box; bb != nil && !bb.Style.IsGridContainer() {
						mt := math.Max(0, bb.Style.Margin[EdgeTop].Resolve(b.frags[0].W))
						p.Start = math.Max(p.End, y0+b.top-mt)
						if y0+b.top > p.Start+fragEps {
							// The margin that stays is empty room: it fills fragmentainers
							// of its own when it is taller than one.
							fr.rooms = append(fr.rooms, room{lo: p.Start, hi: y0 + b.top, closed: true})
						}
					}
				} else if kind == FragmentPages || kind == FragmentColumns && f.Box != nil && !f.Box.Style.IsFlexContainer() && !f.Box.Style.IsGridContainer() {
					// Margins at a forced break are kept (gaps of flex and grid
					// containers are not margins and are dropped in columns) (observed in
					// browsers; they are truncated only at unforced breaks).
					// What the margin above the break contributed stays
					// above it: the next page begins with the margin of the
					// box below only.
					p.Start = p.End
					if ba, bb := a.frags[len(a.frags)-1].Box, b.frags[0].Box; ba != nil && bb != nil && !bb.Style.IsGridContainer() {
						mb, mt := ba.Style.Margin[EdgeBottom].Resolve(b.frags[0].W), bb.Style.Margin[EdgeTop].Resolve(b.frags[0].W)
						if gap := y0 + b.top - p.End; mb > mt && mt >= 0 && math.Abs(gap-mb) < fragEps {
							p.Start = y0 + b.top - mt
						}
					}
				}
			case cur.avoid || isAvoidBreak(va, kind) || isAvoidBreak(vb, kind):
				p.Level = BreakLevelAvoid
			}
			if overflowBreak && !p.Forced {
				p.Level = BreakLevelAvoid
			}
			if kind == FragmentPages && !p.Forced && b.frags[0].Box != nil && b.frags[0].Box.Style.IsGridContainer() {
				// The margin before a grid container pushed whole onto the next
				// page stays (observed in browsers).
				p.Start = p.End
			}
			if p.Start < p.End {
				p.Start = p.End
			}
			p.abs = cur.abs
			fr.points = append(fr.points, p)
			if kind == FragmentPages && p.Start > p.End+fragEps && !p.Forced && isColumnFlex(f) {
				// The gap and margins between the items of a column flex
				// container are not dropped at a break: what the page has no
				// room for starts the next one (CSS Flexbox 1 section 12;
				// observed in browsers).
				fr.rooms = append(fr.rooms, room{p.End, p.Start, cur.avoid, false, false, false, false})
			}
		}
		// Room below the last child (class C) and empty boxes.
		if len(blocks) == 0 && len(lines) == 0 && f != root && f.H > 0 && !cur.abs {
			lo, hi := y0, y0+f.H
			if kind == FragmentColumns && !f.Box.Style.BoxDecorationClone {
				// A break never falls inside a border (CSS Fragmentation 3
				// section 5.1; observed in browsers).
				bt, _ := fragBlockBorder(f, true, wm)
				bb, _ := fragBlockBorder(f, false, wm)
				lo, hi = lo+bt, hi-bb
			}
			if hi > lo {
				fr.rooms = append(fr.rooms, room{lo, hi, cur.avoid, false, hi > cur.end+fragEps, f.Box.Style.Height.Kind == LengthAuto, cur.row})
			}
		} else {
			bottom := math.Inf(-1)
			for _, c := range blocks {
				bottom = math.Max(bottom, c.Y+c.H)
			}
			for _, c := range lines {
				bottom = math.Max(bottom, c.Y+c.H)
			}
			if !math.IsInf(bottom, -1) && kind == FragmentPages && f.Box != nil && f.Box.Style.Display == DisplayTableCell {
				// A cell breaks as if its content sat at the top: the space
				// that vertical-align adds above it is free to cut, too
				// (CSS Tables 3 section 3.2; observed in browsers).
				top := math.Inf(1)
				for _, c := range blocks {
					top = math.Min(top, c.Y)
				}
				for _, c := range lines {
					top = math.Min(top, c.Y)
				}
				if shift := top - f.padT; shift > fragEps {
					bottom -= shift
				}
			}
			if !math.IsInf(bottom, -1) && f.H-bottom > fragEps && f != root {
				hi := y0 + f.H
				if kind == FragmentColumns && !f.Box.Style.BoxDecorationClone {
					bb, _ := fragBlockBorder(f, false, wm)
					hi -= bb
					if !wm.Vertical() && f.parent != nil && f.Box != nil {
						// Nor does one fall between the last line and the
						// bottom padding, which stays with what is above it
						// (CSS Fragmentation 3 section 4.1, class C break
						// points; observed in browsers).
						hi -= resolveEdges(f.Box.Style, f.parent.W).pb
					}
				}
				if hi > y0+bottom {
					fr.rooms = append(fr.rooms, room{y0 + bottom, hi, cur.avoid, false, false, false, false})
				}
			}
		}
		if kind == FragmentColumns && len(blocks) > 0 && (isColumnFlex(f) || flexRowOf(f) != nil) && f != root && !cur.abs {
			// Space a column flex container leaves above its first item (an
			// auto margin, justify-content) is free to cut, like the space
			// between items (CSS Flexbox 1 section 12).
			top := math.Inf(1)
			for _, c := range blocks {
				top = math.Min(top, c.Y-math.Max(0, boxMargin(c, f.W, EdgeTop)))
			}
			if lo := y0 + f.padT; y0+top > lo+fragEps {
				fr.rooms = append(fr.rooms, room{lo, y0 + top, cur.avoid, true, false, false, false})
			}
		}
		lineAvoid := rowLineAvoid(f, blocks, kind)
		for i := len(blocks) - 1; i >= 0; i-- {
			c := blocks[i]
			end := cur.end
			if f != root && f.Box != nil && setBlockSize(f) {
				end = math.Min(end, y0+f.H)
			}
			stack = append(stack, frame{c, y0 + c.Y, cur.avoid || isAvoidInside(c, kind) || lineAvoid != nil && lineAvoid[i], cur.depth + 1, cur.abs, cur.sized || f != root && f.Box != nil && setBlockSize(f), end, cur.row || flexRowOf(f) != nil})
		}
		if kind == FragmentPages {
			// An absolutely positioned box is fragmented along with the pages
			// it spans: the breaks inside it cut the strip like the breaks of
			// in-flow content (CSS Position 3 section 3.1 in a fragmented
			// context; CSS Fragmentation 3 section 3).
			for i := len(f.Children) - 1; i >= 0; i-- {
				if c := f.Children[i]; c.Kind == FragBox && c.Box != nil && c.Box.Style.Position == PositionAbsolute && !hoisted[c] {
					stack = append(stack, frame{c, y0 + c.Y, isAvoidInside(c, kind), cur.depth + 1, true, true, math.Inf(1), false})
				}
			}
		}
	}
	// The breaks inside an absolutely positioned box cut the strip, so they
	// are used only below the in-flow content: beside it, the box would have
	// to break on its own, apart from the flow it overlaps.
	kept := fr.points[:0]
	for _, p := range fr.points {
		if !p.abs || p.End >= inflowEnd-fragEps {
			kept = append(kept, p)
		}
	}
	fr.points = kept
	fr.flowEnd = inflowEnd
	sort.SliceStable(fr.points, func(i, j int) bool {
		if fr.points[i].End != fr.points[j].End {
			return fr.points[i].End < fr.points[j].End
		}
		return fr.points[i].Start < fr.points[j].Start
	})
	// Forced breaks between the same two boxes, found at several levels of
	// nesting, are one break.
	out := fr.points[:0]
	for _, p := range fr.points {
		if n := len(out); n > 0 && p.Forced && out[n-1].Forced && p.la != nil && p.la == out[n-1].la && p.lb == out[n-1].lb {
			if p.Side != BreakAuto {
				out[n-1].Side = p.Side
			}
			continue
		}
		out = append(out, p)
	}
	fr.points = out
	sort.SliceStable(fr.rooms, func(i, j int) bool { return fr.rooms[i].lo < fr.rooms[j].lo })
	fr.reach = make([]float64, len(fr.rooms))
	m := math.Inf(-1)
	for i, r := range fr.rooms {
		if r.closed {
			m = math.Max(m, r.hi+2*fragEps)
		} else {
			m = math.Max(m, r.hi)
		}
		fr.reach[i] = m
	}
	sort.SliceStable(fr.spans, func(i, j int) bool { return fr.spans[i].top < fr.spans[j].top })
	fr.spanReach = make([]float64, len(fr.spans))
	m = math.Inf(-1)
	for i, sp := range fr.spans {
		m = math.Max(m, sp.bottom)
		fr.spanReach[i] = m
	}
	fr.index()
	sort.SliceStable(fr.pageFlexLines, func(i, j int) bool { return fr.pageFlexLines[i].top < fr.pageFlexLines[j].top })
	fr.lineReach = make([]float64, len(fr.pageFlexLines))
	m = math.Inf(-1)
	for i, l := range fr.pageFlexLines {
		m = math.Max(m, l.bottom)
		fr.lineReach[i] = m
	}
	return fr
}

// shiftRec says that content below y moved up by d when a strip was cut
// anew for a box that a break left room in.
type shiftRec struct{ at, d float64 }

// maxConsumedShifts bounds how often one strip is cut anew because boxes
// with a set size use up the room a break leaves.
const maxConsumedShifts = 48

// SliceConsumed is Slice for columns, with the block size that a box
// broken early has used up: a box with a set block size that a break cuts
// before the end of the fragmentainer fills that fragmentainer, so what is
// left of its size is what it had less everything up to the fragmentainer's
// end, and the content below it moves up by the room the break left unused
// (CSS Fragmentation 3 section 4.4). It returns the cuts and the strip they
// cut, which is fr unless such a box was found.
func (fr *Fragmenter) SliceConsumed(size func(i int) float64, maxN int) ([]Cut, *Fragmenter) {
	if maxN <= 0 || maxN > maxFragmentainers {
		maxN = maxFragmentainers
	}
	cur, root := fr, fr.root
	var cuts []Cut
	start := 0.0
	shifts := 0
	cursor := cur.firstCursor(0)
	rebuild := func(nr *Fragment) {
		nf := collectBreaks(nr, cur.kind, cur.maxDepth, nil, WritingModeHorizontalTb, nil)
		nf.parSkip = cur.parSkip
		nf.preferPoints = cur.preferPoints
		nf.collectFloats(nr, cur.maxDepth)
		nf.length, nf.trail, nf.balanced = math.Max(nr.H, flowReach(nr, cur.maxDepth)), cur.trail, cur.balanced
		cur, root = nf, nr
	}
	for i := 0; ; i++ {
		h := size(i)
		if cur.flexLines && cur.kind == FragmentColumns && root != nil && !math.IsInf(h, 1) {
			// The items of a flex line break each at their own place, with
			// the same cut in all of them (CSS Flexbox 1 section 12).
			limit := start + math.Max(h, 1)
			for n := 0; n < 4 && shifts < maxConsumedShifts; n++ {
				hit, ok := findFlexLine(root, limit, cur.maxDepth)
				if !ok {
					break
				}
				nr, ok := alignFlexLine(root, hit, start, limit, cur.maxDepth)
				if !ok {
					break
				}
				shifts++
				rebuild(nr)
			}
		}
		cut, next, done, c := cur.nextFrom(start, h, i >= maxN-1, cursor)
		cursor = c
		cuts = append(cuts, cut)
		if done {
			return cuts, cur
		}
		if shifts < maxConsumedShifts && !cut.Overflow && cur.kind == FragmentColumns && root != nil && !math.IsInf(h, 1) {
			if d := start + math.Max(h, 1) - cut.Head - cut.Foot - cut.End; d > fragEps || cut.Head+cut.Foot > fragEps {
				if cut.Forced && next > cut.End {
					// What the break drops between the cut and the next fragmentainer
					// (a margin, a gap) is not content that moves up.
					d -= next - cut.End
				}
				stop := false
				if cut.Head+cut.Foot > fragEps && d <= fragEps {
					d, stop = cut.Head+cut.Foot, true
				}
				nr, ok, used := consumedShift(root, cut.End, d, cur.maxDepth, stop, cut.Forced)
				if !ok && cur.hangs && !stop {
					nr, ok = hangingShift(root, cut.End, d, cur.maxDepth)
				}
				if ok {
					shifts++
					nf := collectBreaks(nr, cur.kind, cur.maxDepth, nil, WritingModeHorizontalTb, nil)
					nf.parSkip = cur.parSkip
					nf.preferPoints = cur.preferPoints
					nf.collectFloats(nr, cur.maxDepth)
					nf.length, nf.trail, nf.balanced = math.Max(nr.H, flowReach(nr, cur.maxDepth)), cur.trail, cur.balanced
					if ok && used > fragEps && len(cur.shifts) < maxConsumedShifts {
						nf.shifts = append(append([]shiftRec(nil), cur.shifts...), shiftRec{cut.End, used})
					} else {
						nf.shifts = cur.shifts
					}
					cur, root = nf, nr
					if cut.Head+cut.Foot > fragEps && nf.length <= cut.End+fragEps {
						// What the repeated header used up was the last of the box.
						return cuts, cur
					}
				}
			}
		}
		if shifts < maxConsumedShifts && !cut.Forced && !cut.Overflow && cur.kind == FragmentColumns && root != nil && !math.IsInf(h, 1) && next > cut.End+fragEps {
			// The break dropped free space that a flex container spread between
			// its items; the container keeps its block size, so what is dropped
			// is added at its end.
			if nr, ok := growDroppedSpace(root, cut.End, next-cut.End, cur.maxDepth); ok {
				shifts++
				nf := collectBreaks(nr, cur.kind, cur.maxDepth, nil, WritingModeHorizontalTb, nil)
				nf.parSkip = cur.parSkip
				nf.preferPoints = cur.preferPoints
				nf.collectFloats(nr, cur.maxDepth)
				nf.length, nf.trail, nf.balanced = math.Max(nr.H, flowReach(nr, cur.maxDepth)), cur.trail, cur.balanced
				nf.shifts = cur.shifts
				cur, root = nf, nr
			}
		}
		if shifts < maxConsumedShifts && !cut.Forced && !cut.Overflow && cur.kind == FragmentColumns && root != nil && !math.IsInf(h, 1) && next > start+fragEps && next <= cut.End+fragEps {
			if nr, ok := marginShift(root, cut.End, cur.maxDepth); ok {
				shifts++
				nf := collectBreaks(nr, cur.kind, cur.maxDepth, nil, WritingModeHorizontalTb, nil)
				nf.parSkip = cur.parSkip
				nf.preferPoints = cur.preferPoints
				nf.collectFloats(nr, cur.maxDepth)
				nf.length, nf.trail, nf.balanced = math.Max(nr.H, flowReach(nr, cur.maxDepth)), cur.trail, cur.balanced
				cur, root = nf, nr
			}
		}
		start = next
	}
}

// growDroppedSpace adds g at the end of the innermost flex container with a
// block size of its own that holds y and spreads its free space (space-between,
// space-around, space-evenly): a break at y drops g of that space, and the
// container is no shorter for it. What follows the container moves down by g.
// It reports false when no such container holds y.
func growDroppedSpace(root *Fragment, y, g float64, maxDepth int) (*Fragment, bool) {
	type step struct {
		f   *Fragment
		idx int
	}
	var path []step
	f, top := root, 0.0
	bestDepth := -1
	for depth := 0; depth < maxDepth; depth++ {
		next := -1
		for i, c := range f.Children {
			if c.Kind != FragBox || c.Box == nil || c.Box.OutOfFlow {
				continue
			}
			if ct := top + c.Y; ct < y-fragEps && ct+c.H > y+fragEps {
				next = i
				break
			}
		}
		if next < 0 {
			break
		}
		c := f.Children[next]
		path = append(path, step{f, next})
		top += c.Y
		f = c
		if setBlockSize(c) && distributesSpace(c) {
			bestDepth = len(path)
		}
	}
	if bestDepth < 0 || g <= fragEps {
		return nil, false
	}
	newRoot := new(Fragment)
	*newRoot = *root
	root.shared = true
	newRoot.H += g
	newRoot.contH += g
	cur := newRoot
	for k := 0; k < bestDepth; k++ {
		st := path[k]
		kids := make([]*Fragment, len(cur.Children))
		copy(kids, cur.Children)
		for j := st.idx + 1; j < len(kids); j++ {
			c := kids[j]
			if c.Box != nil && (c.Box.Style.Position == PositionAbsolute || c.Box.Style.Position == PositionFixed) && !staticBlockPos(c.Box.Style) {
				continue
			}
			cc := new(Fragment)
			*cc = *c
			c.shared = true
			cc.Y += g
			kids[j] = cc
		}
		old := kids[st.idx]
		nc := new(Fragment)
		*nc = *old
		old.shared = true
		if k < bestDepth {
			nc.H += g
			nc.contH += g
		}
		kids[st.idx] = nc
		cur.Children = kids
		cur = nc
	}
	return newRoot, true
}

// marginShift cuts a strip anew for a break at y that falls inside the top
// margin of a block whose previous sibling ended above y: a margin that
// meets the end of a fragmentainer is truncated, so that block starts the
// next one and everything below it moves up (CSS Fragmentation 3 section
// 5.2). It reports false when no such block exists.
func marginShift(root *Fragment, y float64, maxDepth int) (*Fragment, bool) {
	type step struct {
		f   *Fragment
		idx int
	}
	var path []step
	f, top := root, 0.0
	for depth := 0; depth < maxDepth; depth++ {
		var prev *Fragment
		prevBottom := 0.0
		next := -1
		for i, c := range f.Children {
			if c.Kind != FragBox || c.Box == nil || c.Box.OutOfFlow || c.Box.Style.Float != FloatNone {
				continue
			}
			ct := top + c.Y
			if prev != nil && prevBottom < y-fragEps && ct > y+fragEps {
				// The margin of c (or of its first descendants, collapsed
				// through) spans y.
				m, g := 0.0, c
				for k := 0; k < maxDepth && g != nil && g.Box != nil; k++ {
					m = math.Max(m, boxMargin(g, f.W, EdgeTop))
					if g.padT > 0 || len(g.Children) == 0 || g.Children[0].Kind != FragBox {
						break
					}
					g = g.Children[0]
				}
				if m >= ct-prevBottom-fragEps {
					d := ct - y
					parents := make([]*Fragment, len(path))
					idxs := make([]int, len(path))
					for k, st := range path {
						parents[k], idxs[k] = st.f, st.idx
					}
					return shiftSiblings(root, parents, idxs, i, d), true
				}
			}
			prev, prevBottom = c, ct+c.H
			if ct < y+fragEps && ct+c.H > y+fragEps && next < 0 {
				next = i
			}
		}
		if next < 0 {
			break
		}
		path = append(path, step{f, next})
		top += f.Children[next].Y
		f = f.Children[next]
	}
	return nil, false
}

// shiftSiblings copies the path from root down through parents (with the
// child taken at each level in idxs) and moves the children of the last box
// from index from on up by d; each box on the path ends d sooner and the
// siblings below it move up too.
func shiftSiblings(root *Fragment, parents []*Fragment, idxs []int, from int, d float64) *Fragment {
	shift := func(c *Fragment) *Fragment {
		if c.Box != nil && (c.Box.Style.Position == PositionAbsolute || c.Box.Style.Position == PositionFixed) {
			return c
		}
		cc := new(Fragment)
		*cc = *c
		c.shared = true
		cc.Y -= d
		return cc
	}
	newRoot := new(Fragment)
	*newRoot = *root
	root.shared = true
	cur := newRoot
	for k := 0; ; k++ {
		cur.H -= d
		cur.contH = math.Max(0, cur.contH-d)
		kids := make([]*Fragment, len(cur.Children))
		copy(kids, cur.Children)
		if k == len(parents) {
			for j := from; j < len(kids); j++ {
				kids[j] = shift(kids[j])
			}
			cur.Children = kids
			return newRoot
		}
		for j := idxs[k] + 1; j < len(kids); j++ {
			kids[j] = shift(kids[j])
		}
		old := kids[idxs[k]]
		nc := new(Fragment)
		*nc = *old
		old.shared = true
		kids[idxs[k]] = nc
		cur.Children = kids
		cur = nc
	}
}

// setBlockSize reports whether a box's block size comes from its style rather
// than its content: a height, or a max-height that the content ran into.
func setBlockSize(c *Fragment) bool {
	st := c.Box.Style
	if st.Height.Kind != LengthAuto {
		return true
	}
	return st.MaxHeight.Kind == LengthPx && c.H >= st.MaxHeight.Px-fragEps
}

// staticBlockPos reports whether an out-of-flow box sits where it would have
// in the flow along the block axis: neither block-axis inset is set, so it
// moves with the content around it.
func staticBlockPos(st *Style) bool {
	return st.Position == PositionAbsolute && st.Inset[EdgeTop].Kind == LengthAuto && st.Inset[EdgeBottom].Kind == LengthAuto
}

// consumedShift cuts a strip anew for a break at y that leaves d of its
// fragmentainer unused inside a box with a set block size: that box ends
// where it has room left and everything below moves up (forced says a forced
// break made the cut). It reports false
// when no box with a set size holds y.
func consumedShift(root *Fragment, y, d float64, maxDepth int, stopTable, forced bool) (*Fragment, bool, float64) {
	type step struct {
		f   *Fragment
		idx int // the child that holds y
	}
	var path []step
	f, top := root, 0.0
	var best *Fragment
	bestDepth := -1
	for depth := 0; depth < maxDepth; depth++ {
		next := -1
		for i, c := range f.Children {
			if c.Kind != FragBox || c.Box == nil || c.Box.OutOfFlow {
				continue
			}
			if ct := top + c.Y; ct < y-fragEps && ct+c.H > y+fragEps {
				next = i
				break
			}
		}
		if next < 0 {
			break
		}
		c := f.Children[next]
		if c.Box.Style.BoxDecorationClone {
			// A cloned edge takes room at the break itself.
			return nil, false, 0
		}
		path = append(path, step{f, next})
		top += c.Y
		f = c
		if setBlockSize(c) && !isMonolithicIn(c, FragmentColumns) {
			best, bestDepth = c, len(path)
		}
		if stopTable && c.Box.Style.Display == DisplayTable {
			// A repeated header is room inside the table: only the boxes around
			// the table use it up, not what lies below the header.
			break
		}
	}
	if best == nil || forced && (isColumnFlex(best) || len(best.Children) == 0) {
		// The items of a column flex container place themselves by lines
		// across the forced breaks, and a forced break only falls inside a box
		// that has content to break between.
		return nil, false, 0
	}
	// The box cannot end above the break.
	bt := 0.0
	for _, st := range path[:bestDepth] {
		bt += st.f.Children[st.idx].Y
	}
	if room := bt + best.H - y; room < d {
		if forced {
			// A box that a forced break cuts keeps what is left of its size for
			// the next fragmentainer only when it would fill this one; one that
			// ends inside it is used up here.
			return nil, false, 0
		}
		d = room
	}
	if d <= fragEps {
		return nil, false, 0
	}
	// Copy the path from the root down to the box; later siblings at each
	// level move up, and each box on the path gets shorter.
	newRoot := new(Fragment)
	*newRoot = *root
	root.shared = true
	newRoot.H -= d
	newRoot.contH = math.Max(0, newRoot.contH-d)
	cur := newRoot
	for k := 0; k < bestDepth; k++ {
		st := path[k]
		kids := make([]*Fragment, len(cur.Children))
		copy(kids, cur.Children)
		for j := st.idx + 1; j < len(kids); j++ {
			c := kids[j]
			if c.Box != nil && (c.Box.Style.Position == PositionAbsolute || c.Box.Style.Position == PositionFixed) && !staticBlockPos(c.Box.Style) {
				continue
			}
			cc := new(Fragment)
			*cc = *c
			c.shared = true
			cc.Y -= d
			kids[j] = cc
		}
		old := kids[st.idx]
		nc := new(Fragment)
		*nc = *old
		old.shared = true
		nc.H -= d
		nc.contH = math.Max(0, nc.contH-d)
		if forced && k == bestDepth-1 {
			// It ends at the break but fills the fragmentainer the break ends.
			nc.fillCut = true
		}
		kids[st.idx] = nc
		cur.Children = kids
		cur = nc
	}
	return newRoot, true, d
}

// hangingShift is consumedShift for a box with a set block size that hangs
// out below its parent: a break above the box's end leaves d of the
// fragmentainer unused, and the box, which fills the fragmentainer it is cut
// in, has that much less left for the next one. Nothing around it moves,
// because its parent does not hold it (CSS Fragmentation 3 section 4.4).
func hangingShift(root *Fragment, y, d float64, maxDepth int) (*Fragment, bool) {
	type step struct {
		f   *Fragment
		idx int
	}
	var path []step
	f, top := root, 0.0
	for depth := 0; depth < maxDepth; depth++ {
		next := -1
		for i, c := range f.Children {
			if c.Kind != FragBox || c.Box == nil || c.Box.OutOfFlow {
				continue
			}
			ct := top + c.Y
			if ct >= y-fragEps || ct+subtreeReach(c, maxDepth-depth) <= y+fragEps {
				continue
			}
			if ct+c.H > y+fragEps && f != root && top+f.H <= y+fragEps && setBlockSize(c) && !isMonolithicIn(c, FragmentColumns) && !c.Box.Style.BoxDecorationClone {
				// c holds y but its parent ended above it.
				room := ct + c.H - y
				if room < d {
					d = room
				}
				parents := make([]*Fragment, len(path))
				idxs := make([]int, len(path))
				for k, st := range path {
					parents[k], idxs[k] = st.f, st.idx
				}
				return copyHanging(root, parents, idxs, i, d)
			}
			next = i
			break
		}
		if next < 0 {
			break
		}
		path = append(path, step{f, next})
		top += f.Children[next].Y
		f = f.Children[next]
	}
	return nil, false
}

// copyHanging copies the path from root through parents (taking child idxs)
// down to the last parent, and shortens that box's child i by d.
func copyHanging(root *Fragment, parents []*Fragment, idxs []int, i int, d float64) (*Fragment, bool) {
	if d <= fragEps {
		return nil, false
	}
	newRoot := new(Fragment)
	*newRoot = *root
	root.shared = true
	cur := newRoot
	for k := range parents {
		kids := make([]*Fragment, len(cur.Children))
		copy(kids, cur.Children)
		old := kids[idxs[k]]
		nc := new(Fragment)
		*nc = *old
		old.shared = true
		kids[idxs[k]] = nc
		cur.Children = kids
		cur = nc
	}
	kids := make([]*Fragment, len(cur.Children))
	copy(kids, cur.Children)
	old := kids[i]
	nc := new(Fragment)
	*nc = *old
	old.shared = true
	nc.H -= d
	nc.contH = math.Max(0, nc.contH-d)
	nc.fillCut = true
	kids[i] = nc
	cur.Children = kids
	return newRoot, true
}

// carryEnd is where the monolithic box that a fragmentainer starting at y
// is in the middle of ends, or 0 when it starts clear of any: that box's
// overflow carries on at the top of the fragmentainer (CSS Fragmentation 3
// section 4.1).
func (fr *Fragmenter) carryEnd(y float64) float64 {
	k := sort.Search(len(fr.spans), func(i int) bool { return fr.spans[i].top >= y-fragEps }) - 1
	end := 0.0
	for ; k >= 0 && fr.spanReach[k] > y+fragEps; k-- {
		if b := fr.spans[k].bottom; b > y+fragEps && b > end {
			end = b
		}
	}
	return end
}

// edgeName returns the used page name at the start or end of a box: the
// name of its first or last in-flow block descendant.
func edgeName(f *Fragment, first bool, names func(*Box) string) string {
	for depth := 0; depth < 64; depth++ {
		var next *Fragment
		if st := f.Box; st != nil && st.Style != nil && (st.Style.IsFlexContainer() || st.Style.IsGridContainer()) {
			// The name of a flex or grid container is its own: its items are not
			// blocks of the page flow (CSS Paged Media 3 section 7.1).
			break
		}
		if first {
			for _, c := range f.Children {
				if isInFlowBlock(c) {
					next = c
					break
				}
			}
		} else {
			for i := len(f.Children) - 1; i >= 0; i-- {
				if isInFlowBlock(f.Children[i]) {
					next = f.Children[i]
					break
				}
			}
		}
		if next == nil {
			break
		}
		f = next
	}
	return names(f.Box)
}

// blockUnit is a run of block children that break together.
type blockUnit struct {
	frags       []*Fragment
	top, bottom float64
}

// blockUnits groups block children: one unit per child, except in track
// containers where children that overlap along the block axis share one.
func blockUnits(blocks []*Fragment, kind FragmentationKind, tracks bool, flexRow *Fragment, columnFlex, grid bool) []blockUnit {
	if flexRow != nil && kind != FragmentPages {
		// Items with vertical margins sit at different places in their line, so
		// their margins decide where each breaks; only lines of plain items are
		// treated as units in columns.
		for _, c := range blocks {
			if boxMargin(c, flexRow.W, EdgeTop) != 0 || boxMargin(c, flexRow.W, EdgeBottom) != 0 {
				flexRow = nil
				break
			}
		}
	}
	units := make([]blockUnit, 0, len(blocks))
	mtop := func(c *Fragment) float64 { return c.Y }
	mbot := func(c *Fragment) float64 { return c.Y + c.H }
	if flexRow != nil {
		// The items of a flex line share it by their margin boxes: an item
		// pushed down by a margin still belongs to the line its neighbours are
		// in (CSS Flexbox 1 section 9.3).
		mtop = func(c *Fragment) float64 { return c.Y - math.Max(0, boxMargin(c, flexRow.W, EdgeTop)) }
		mbot = func(c *Fragment) float64 { return c.Y + c.H + math.Max(0, boxMargin(c, flexRow.W, EdgeBottom)) }
		blocks = append([]*Fragment(nil), blocks...)
		sort.SliceStable(blocks, func(i, j int) bool { return mtop(blocks[i]) < mtop(blocks[j]) })
	}
	mb := 0.0
	for _, c := range blocks {
		if tracks && (kind == FragmentPages || columnFlex || flexRow != nil || grid) && len(units) > 0 {
			u := &units[len(units)-1]
			// Lines of a column flex container share a unit only where their
			// items line up exactly; staggered lines break independently.
			if columnFlex && (math.Abs(c.Y-u.top) > fragEps || math.Abs(c.Y+c.H-u.bottom) > fragEps) {
			} else if mtop(c) < math.Max(u.bottom, mb)-fragEps {
				u.frags = append(u.frags, c)
				u.bottom = math.Max(u.bottom, c.Y+c.H)
				u.top = math.Min(u.top, c.Y)
				mb = math.Max(mb, mbot(c))
				continue
			}
		}
		units = append(units, blockUnit{[]*Fragment{c}, c.Y, c.Y + c.H})
		mb = mbot(c)
	}
	return units
}

// flexRowOf returns f when it is a flex container that lays its items out in
// rows, nil otherwise.
func flexRowOf(f *Fragment) *Fragment {
	if f.Box == nil || f.Box.Style.Display != DisplayFlex && f.Box.Style.Display != DisplayInlineFlex {
		return nil
	}
	if isColumnFlex(f) || f.Box.Style.WritingMode.Vertical() {
		return nil
	}
	return f
}

// boxMargin resolves a margin of a fragment's box against its parent's width.
func boxMargin(c *Fragment, w float64, e Edge) float64 {
	if c.Box == nil {
		return 0
	}
	return c.Box.Style.Margin[e].Resolve(w)
}

// unitEdgeValue is edgeBreakValue for a unit: the strongest value among its
// members, a forced break winning over an avoid.
func unitEdgeValue(frags []*Fragment, first bool, kind FragmentationKind, frame WritingMode) BreakValue {
	var val BreakValue
	for _, f := range frags {
		v, _ := edgeBreakValue(f, first, kind, frame)
		if isForcedBreak(v, kind) && !isForcedBreak(val, kind) || val == BreakAuto {
			val = v
		}
	}
	return val
}

// rowLineAvoid says, for each item of a row flex container that columns
// break, whether its line must not be broken: a line moves as a whole when any
// item on it may not break inside (CSS Flexbox 1 section 12). It is nil for
// anything else.
func rowLineAvoid(f *Fragment, blocks []*Fragment, kind FragmentationKind) []bool {
	if kind != FragmentColumns || len(blocks) < 2 || flexRowOf(f) == nil {
		return nil
	}
	var out []bool
	for _, c := range blocks {
		// An avoid on the start of any item is one on the start of its line,
		// which a cut through the line's items would only get around
		// (observed in browsers).
		if v, _ := edgeBreakValue(c, true, kind, 0); !isAvoidInside(c, kind) && !isAvoidBreak(v, kind) {
			continue
		}
		if out == nil {
			out = make([]bool, len(blocks))
		}
		for j, o := range blocks {
			if math.Abs(o.Y-c.Y) < fragEps {
				out[j] = true
			}
		}
	}
	return out
}

// visualEdgeItems returns the in-flow items of a flex container that lie on
// its first (or last) row of the block axis, or nil when the items are in
// visual order already, so the source order is the edge order.
func visualEdgeItems(f *Fragment, first bool) []*Fragment {
	var blocks []*Fragment
	for _, c := range f.Children {
		if isInFlowBlock(c) {
			blocks = append(blocks, c)
		}
	}
	if len(blocks) < 2 || blocksInOrder(blocks) {
		return nil
	}
	best := blocks[0]
	for _, c := range blocks[1:] {
		if first && c.Y < best.Y || !first && c.Y+c.H > best.Y+best.H {
			best = c
		}
	}
	var edge []*Fragment
	for _, c := range blocks {
		if first && c.Y < best.Y+fragEps || !first && c.Y+c.H > best.Y+best.H-fragEps {
			edge = append(edge, c)
		}
	}
	return edge
}

// edgeLeaf returns the box at the very start or end of a box, the last or
// first in-flow block found by descending.
func edgeLeaf(f *Fragment, first bool) *Box {
	return edgeFragment(f, first).Box
}

func edgeFragment(f *Fragment, first bool) *Fragment {
	for depth := 0; depth < 64; depth++ {
		var next *Fragment
		if first {
			for _, c := range f.Children {
				if isInFlowBlock(c) {
					next = c
					break
				}
			}
		} else {
			for i := len(f.Children) - 1; i >= 0; i-- {
				if isInFlowBlock(f.Children[i]) {
					next = f.Children[i]
					break
				}
			}
		}
		if next == nil {
			break
		}
		f = next
	}
	return f
}

func isAvoidInside(f *Fragment, kind FragmentationKind) bool {
	if f.Box == nil {
		return false
	}
	return isAvoidBreak(f.Box.Style.BreakInside, kind)
}

func pageSide(a, b BreakValue) BreakValue {
	for _, v := range [...]BreakValue{b, a} {
		switch v {
		case BreakLeft, BreakRight, BreakRecto, BreakVerso:
			return v
		}
	}
	return BreakAuto
}

// index builds the tables that make choosing a break logarithmic.
func (fr *Fragmenter) index() {
	n := len(fr.points)
	fr.nextForced = make([]int32, n+1)
	fr.prevL0 = make([]int32, n)
	fr.prevL1 = make([]int32, n)
	fr.nextForced[n] = int32(n)
	for i := n - 1; i >= 0; i-- {
		if fr.points[i].Forced {
			fr.nextForced[i] = int32(i)
		} else {
			fr.nextForced[i] = fr.nextForced[i+1]
		}
	}
	l0, l1 := int32(-1), int32(-1)
	for i := 0; i < n; i++ {
		p := &fr.points[i]
		if p.grp != 0 {
			fr.dynamic = true
		}
		if !p.Forced && p.Level == BreakLevelNone {
			l0 = int32(i)
		}
		if !p.Forced && p.Level <= BreakLevelOrphansWidows {
			l1 = int32(i)
		}
		fr.prevL0[i], fr.prevL1[i] = l0, l1
	}
}

// Cut is one fragmentainer's share of a strip: content from Start up to End,
// then the break before the next fragmentainer's content.
type Cut struct {
	// Start and End bound the strip content the fragmentainer shows.
	Start, End float64
	// Forced is true when a forced break ended the fragmentainer.
	Forced bool
	// Side is the page side the forced break asked for.
	Side BreakValue
	// Level is the level of the break that ended it (2 when the content
	// overflowed because nothing could break).
	Level BreakLevel
	// Overflow is true when content stuck out past the fragmentainer.
	Overflow bool
	// Pushed is true when the cut falls before a float that did not fit
	// in the room the fragmentainer had left, so the float starts the next
	// one (CSS Fragmentation 3 section 3.2: a float that does not fit moves
	// to the next fragmentainer).
	Pushed bool
	// Carry is where the monolithic box that the fragmentainer starts in the
	// middle of ends, or 0; CarryOut is the same for the one its end cuts
	// through.
	Carry, CarryOut float64
	// Head is the height of the table header that the fragmentainer shows
	// again above what carries on in it, which takes room from the content.
	Head float64
	// Foot is the same for a repeated table footer below it.
	Foot float64
}

// sliceEnv says where the fragmentainer being cut meets monolithic boxes:
// in is the strip offset where the box it starts inside ends and out the
// same for the box its end cuts through, 0 for none. hoisted holds the
// absolutely positioned boxes that the pages place themselves.
type sliceEnv struct {
	// head is the height of the repeated table header the fragmentainer shows
	// above a table that carries on in it.
	head, foot float64
	in, out    float64
	hoisted    map[*Fragment]bool
	// pages are the fragmentainers of the strip, by start, so a float can be
	// placed on the one its top falls in.
	pages []pageRange
	// cols and col place absolutely positioned boxes in columns: cols is
	// the column space of the strip and col the index of the column being
	// cut. inAbs says top and lo are already column-space offsets, inside
	// an absolutely positioned box.
	cols  *colSpace
	col   int
	inAbs bool
	// clip is the column-space offset where a box that clips its overflow
	// ends, which the absolutely positioned boxes below it do not pass;
	// clipped says there is one.
	clip    float64
	clipped bool
	// inClone says the box being cut lies inside one that clones its edges.
	inClone bool
	// prevEnd is the strip offset where the fragmentainer before this one
	// ended when that was short of the offset this one's content starts at.
	prevEnd float64
	hasPrev bool
	// moved places floats that flow apart from the content around them: the
	// strip offset where such a float starts, which is the top of the column
	// it was pushed to.
	moved map[*Box]float64
}

// colSpace is the block axis of a run of columns laid end to end, each as
// tall as it is, with nothing between them and no part of a column left
// unused: the space an absolutely positioned box is placed in when its
// containing block breaks across the columns (CSS Fragmentation 3 section
// 5.1: a fragmentainer that is broken is filled to its end by the box).
type colSpace struct {
	// shifts are the moves of content the strip went through, in order.
	shifts []shiftRec
	cuts   []Cut
	// base[i] is the offset where column i starts in the column space and
	// base[len(cuts)] where the last ends.
	base []float64
	// holds memoizes hasAbs: whether an absolutely positioned box lies in a
	// fragment's subtree.
	holds map[*Fragment]bool
}

// absLike reports whether a box is placed by an absolute-position offset
// from its containing block: absolutely positioned boxes, and fixed ones,
// whose containing block inside a strip is a transformed or contained
// ancestor rather than the viewport (CSS Position 3 sections 3.1 and 3.2).
func absLike(st *Style) bool {
	return st.Position == PositionAbsolute || st.Position == PositionFixed
}

// hasAbs reports whether an absolutely positioned box lies below f, looking
// no deeper than maxDepth.
func (cs *colSpace) hasAbs(f *Fragment, maxDepth int) bool {
	if v, ok := cs.holds[f]; ok {
		return v
	}
	v := false
	if maxDepth > 0 {
		for _, c := range f.Children {
			if c.Kind != FragBox || c.Box == nil {
				continue
			}
			if absLike(c.Box.Style) || cs.hasAbs(c, maxDepth-1) {
				v = true
				break
			}
		}
	}
	if cs.holds == nil {
		cs.holds = make(map[*Fragment]bool)
	}
	cs.holds[f] = v
	return v
}

func newColSpace(cuts []Cut, size func(i int) float64) *colSpace {
	cs := &colSpace{cuts: cuts, base: make([]float64, len(cuts)+1)}
	for i := range cuts {
		cs.base[i+1] = cs.base[i] + math.Max(size(i), 1)
	}
	return cs
}

// at converts a strip offset into the column space.
func (cs *colSpace) at(y float64) float64 {
	j := sort.Search(len(cs.cuts), func(i int) bool { return cs.cuts[i].Start > y+fragEps }) - 1
	if j < 0 {
		j = 0
	}
	return cs.base[j] + y - cs.cuts[j].Start
}

// pageRange is where a fragmentainer of a strip starts and the end of the
// room it has.
type pageRange struct{ lo, fill float64 }

// Slice chooses the breaks for fragmentainers whose block sizes size(i)
// gives, from the top of the strip until its end or maxN fragmentainers
// (CSS Fragmentation 3 section 4.4). Past maxN the rest stays in the last.
func (fr *Fragmenter) Slice(size func(i int) float64, maxN int) []Cut {
	return fr.sliceFrom(0, size, maxN)
}

// sliceFrom is Slice for the part of the strip from offset start on.
func (fr *Fragmenter) sliceFrom(start float64, size func(i int) float64, maxN int) []Cut {
	if maxN <= 0 || maxN > maxFragmentainers {
		maxN = maxFragmentainers
	}
	var cuts []Cut
	cursor := fr.firstCursor(start)
	for i := 0; ; i++ {
		cut, next, done, c := fr.nextFrom(start, size(i), i >= maxN-1, cursor)
		cursor = c
		cuts = append(cuts, cut)
		if done {
			return cuts
		}
		start = next
	}
}

// Next chooses the break that ends one fragmentainer of block size h whose
// content starts at strip offset start. It returns the cut and the offset
// where the next fragmentainer starts; done is true when the cut holds the
// rest of the strip. last forces everything that remains into this
// fragmentainer. Slice is Next in a loop; paged media calls it directly
// because the size of a page depends on how many pages came before.
func (fr *Fragmenter) Next(start, h float64, last bool) (cut Cut, next float64, done bool) {
	cut, next, done, _ = fr.nextFrom(start, h, last, -1)
	return
}

// firstCursor is the point a loop over Next starts with at offset start: a
// forced break at the very start of the strip (an empty box with a break after
// it) still ends the first fragmentainer.
func (fr *Fragmenter) firstCursor(start float64) int {
	if start <= fragEps && len(fr.points) > 0 && fr.points[0].Forced && fr.points[0].afterBox && fr.points[0].End <= fragEps {
		return 0
	}
	return -1
}

// nextFrom is Next resuming after the forced break the cursor names, which it
// returns for the following call (-1 when the cut was not at a forced break).
func (fr *Fragmenter) nextFrom(start, h float64, last bool, from int) (cut Cut, next float64, done bool, cursor int) {
	cut, next, done, cursor = fr.nextCursor(start, h, last, from)
	if done && !last && fr.kind == FragmentColumns {
		// A float that starts where the flow ends, below the room of this
		// column, is not part of it: it gets a column of its own (CSS
		// Fragmentation 3 section 3.2).
		limit := start + math.Max(h, 1)
		for _, f := range fr.floats {
			// A float held by a block around it hangs out of the flow, so it may
			// start exactly where the flow ends.
			if f.top >= limit-fragEps && f.top <= cut.End+fragEps && f.bottom > f.top && f.top > start+fragEps {
				cut.End, cut.Level = limit, BreakLevelNone
				return cut, limit, false, -1
			}
		}
	}
	if len(fr.floats) > 0 && fr.kind == FragmentColumns && !fr.balanced {
		// A float whose border box fits but whose margin box does not
		// starts the next column as well.
		if c2, n2 := fr.pushMarginFloat(cut, next, start, start+math.Max(h, 1), done); c2.Pushed && !last {
			cut, next, done = c2, n2, false
		}
	}
	if !last && len(fr.floats) > 0 && fr.kind == FragmentColumns {
		// A float that starts after the flow has ended but does not fit in the
		// room left moves to the next column as well, while the flow before it
		// stays where it is.
		if c2, n2 := fr.pushFloat(cut, next, start, start+math.Max(h, 1)); c2.Pushed {
			cut, next, done = c2, n2, false
		}
	}
	if (cut.Overflow || done && !last) && len(fr.floats) > 0 && fr.kind == FragmentColumns {
		cut, next, done = fr.cutTallFloat(cut, next, done, start, math.Max(h-fr.headRoom, 1))
	}
	if !cut.Forced {
		cursor = -1
	}
	return
}

// cutTallFloat ends a column that overflowed at its own end, or that holds the
// rest of the flow, when a float taller than a column crosses that end: such a
// float breaks across columns like any box (CSS Fragmentation 3 section 3.2),
// so the column is full, not overflowing, and the rest of the float starts the
// next one.
func (fr *Fragmenter) cutTallFloat(cut Cut, next float64, done bool, start, h float64) (Cut, float64, bool) {
	end := start + h
	for _, f := range fr.floats {
		if f.top >= end-fragEps {
			break
		}
		if f.bottom-f.top > h+fragEps && f.top < end-fragEps && f.bottom > end+fragEps && f.top <= cut.End+fragEps {
			cut.End, cut.Overflow, cut.Forced, cut.Level = end, false, false, BreakLevelNone
			return cut, end, false
		}
	}
	return cut, next, done
}

// clearAt is a box that clears floats, at a strip offset.
type clearAt struct {
	top   float64
	clear Clear
}

// floatSpan is the strip extent of one float.
type floatSpan struct {
	top, bottom, margin float64
	box                 *Box
	// held says a box around the float reaches below it, so the float is part
	// of what that box contains.
	held bool
	// anchor is the first float of the group a float flowing apart belongs
	// to; nil for floats that flow with the content.
	anchor *Box
	// first is the top of the outermost box the float is the first in-flow
	// content of: pushing the float to the next fragmentainer would leave that
	// box empty where it starts, which makes no progress.
	first float64
}

// pushFloat moves the cut up to the first float that starts inside the
// fragmentainer but reaches past its end: the float does not fit in the
// room left, so it and what follows start the next fragmentainer (CSS
// Fragmentation 3 section 3.2; CSS Multi-column 1 section 5).
func (fr *Fragmenter) pushFloat(cut Cut, next, start, limit float64) (Cut, float64) {
	i := sort.Search(len(fr.floats), func(i int) bool { return fr.floats[i].top > start+fragEps })
	reach := math.Max(cut.End, next)
	for ; i < len(fr.floats) && fr.floats[i].top < reach-fragEps; i++ {
		f := fr.floats[i]
		if f.bottom > limit+fragEps && f.top < limit-fragEps && f.bottom-f.top <= limit-start+fragEps && f.first > start+fragEps {
			// A float taller than the fragmentainer would not fit the next one
			// either, so it breaks where it stands instead.
			cut.End, cut.Pushed, cut.Forced, cut.Overflow = f.top, true, false, false
			return cut, f.top
		}
	}
	return cut, next
}

// pushMarginFloat moves the cut up to a float whose border box fits the page
// but whose bottom margin does not: the margin box has to fit, so the float
// starts the next page (CSS Fragmentation 3 section 3.2; observed in
// browsers). Floats taller than the page are cut instead.
func (fr *Fragmenter) pushMarginFloat(cut Cut, next, start, limit float64, last bool) (Cut, float64) {
	i := sort.Search(len(fr.floats), func(i int) bool { return fr.floats[i].top > start+fragEps })
	for ; i < len(fr.floats) && fr.floats[i].top < limit-fragEps; i++ {
		f := fr.floats[i]
		if f.bottom <= limit+fragEps && f.margin > limit+fragEps && (last || f.top < cut.End-fragEps) && f.top > start+fragEps {
			cut.End, cut.Pushed, cut.Forced, cut.Overflow = f.top, true, false, false
			return cut, f.top
		}
	}
	return cut, next
}

// collectFloats records the strip extents of the floats under root, by top.
// The walk is bounded by maxDepth.
func (fr *Fragmenter) collectFloats(root *Fragment, maxDepth int) {
	type item struct {
		f     *Fragment
		top   float64
		depth int
		// reach is the lowest bottom edge among the boxes between the strip
		// and f, f included unless it is the strip: a box that reaches below a
		// float it holds is a formatting context root that contains the float.
		reach float64
		// first is the top of the outermost box that f is the first in-flow
		// content of, f included.
		first float64
	}
	stack := []item{{root, 0, 0, math.Inf(-1), 0}}
	budget := 1 << 20
	for len(stack) > 0 && budget > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		seenFlow := false
		for _, c := range it.f.Children {
			budget--
			ct := it.top + c.Y
			first := ct
			if !seenFlow {
				first = it.first
			}
			if c.Kind == FragLine || c.Kind == FragBox && c.Box != nil && c.H > 0 && c.Box.Style.Float == FloatNone && !c.Box.OutOfFlow {
				seenFlow = true
			}
			if c.Kind == FragBox && c.Box != nil && c.Box.Style.Clear != ClearNone {
				fr.clearTops = append(fr.clearTops, clearAt{ct, c.Box.Style.Clear})
			}
			if c.Kind == FragBox && c.Box != nil && c.Box.Style.Float != FloatNone && c.Box.Style.Position != PositionAbsolute && c.H > 0 {
				if a := fr.parSkip[c.Box]; a != nil {
					fr.par = append(fr.par, floatSpan{ct, ct + c.H, ct + c.H, c.Box, it.reach >= ct+c.H-fragEps, a, first})
					continue
				}
				if fr.kind == FragmentColumns && (isMonolithicIn(c, fr.kind) || isAvoidInside(c, fr.kind)) {
					// Balanced columns are no shorter than a float that
					// cannot or should not be broken.
					fr.unbreakable = math.Max(fr.unbreakable, c.H)
				}
				if fr.kind == FragmentColumns {
					// No column is shorter than the tallest line a float holds:
					// lines do not break.
					fr.unbreakable = math.Max(fr.unbreakable, tallestLine(c, maxDepth))
				}
				fr.floats = append(fr.floats, floatSpan{ct, ct + c.H, ct + c.H + math.Max(0, c.Box.Style.Margin[EdgeBottom].Resolve(it.f.W)), c.Box, it.reach >= ct+c.H-fragEps, nil, first})
				continue
			}
			if it.depth < maxDepth && len(c.Children) > 0 {
				reach := it.reach
				if c.Box != nil && c.Box.Style.Height.Kind == LengthAuto && (c.Box.Style.Float != FloatNone || isBFCRoot(c.Box, false)) {
					// Only a formatting context root contains a float; any other
					// box reaching below one is held open by the content after it
					// (CSS 2.2 section 10.6.7).
					reach = math.Max(reach, ct+c.H)
				}
				stack = append(stack, item{c, ct, it.depth + 1, reach, first})
			}
		}
	}
	sort.SliceStable(fr.floats, func(i, j int) bool { return fr.floats[i].top < fr.floats[j].top })
}

// tallestLine returns the height of the tallest line box under f, looking at
// most maxDepth levels down and a bounded number of fragments.
func tallestLine(f *Fragment, maxDepth int) float64 {
	type item struct {
		f     *Fragment
		depth int
	}
	stack := []item{{f, 0}}
	best := 0.0
	for budget := 1 << 14; len(stack) > 0 && budget > 0; budget-- {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if it.f.Kind == FragLine {
			best = math.Max(best, it.f.H)
			continue
		}
		if it.depth < maxDepth {
			for _, c := range it.f.Children {
				stack = append(stack, item{c, it.depth + 1})
			}
		}
	}
	return best
}

// nextCursor is Next with a cursor: points before index from have already ended a
// fragmentainer, so a forced break that lies at the same offset as the one
// before it (an empty box that asks for a break) still makes a page. It
// returns the cursor for the following call (-1 when none is needed).
func (fr *Fragmenter) nextRaw(start, h float64, last bool, from int) (cut Cut, next float64, done bool, cursor int) {
	n := len(fr.points)
	cursor = -1
	fr.cutShort = false
	{
		h = math.Max(h, 1)
		limit := start + h
		// A forced break before a box that already starts the fragmentainer
		// breaks nothing (CSS Fragmentation 3 section 3.1).
		for from >= 0 && from < n && fr.kind == FragmentColumns && fr.points[from].Forced && !fr.points[from].afterBox && fr.points[from].End <= start+fragEps {
			from++
		}
		// First point that makes progress, and last one that fits.
		lo := sort.Search(n, func(k int) bool { return fr.points[k].Start > start+fragEps })
		if from >= 0 && from < lo && from < n && fr.points[from].End >= start-fragEps {
			lo = from
		}
		hi := sort.Search(n, func(k int) bool { return fr.points[k].End > limit+fragEps }) - 1
		cut = Cut{Start: start}
		forcedAhead := int(fr.nextForced[min(lo, n)]) < n
		if f := int(fr.nextForced[min(lo, n)]); f < n && f <= hi && !last {
			p := fr.points[f]
			cut.End, next, cut.Forced, cut.Side = p.End, p.Start, true, p.Side
			cursor = f + 1
		} else if fr.length <= limit+fragEps || last {
			if fr.sliceOverflow && !last && fr.contentEnd > limit+fragEps {
				// The flow is over but boxes hang below it: the next
				// fragmentainers show the rest.
				return Cut{Start: start, End: limit, Overflow: true}, limit, false, 0
			}
			fr.cutShort = last && (fr.length > limit+fragEps || forcedAhead)
			return Cut{Start: start, End: math.Max(math.Max(fr.length, fr.contentEnd), start)}, 0, true, 0
		} else {
			bestIdx, bestLevel := -1, BreakLevel(3)
			for {
				bestIdx, bestLevel = -1, BreakLevel(3)
				if hi >= lo && lo < n && fr.dynamic {
					// Lines break rules depend on where the fragmentainer starts.
					first1 := -1
					for k := hi; k >= lo; k-- {
						if fr.points[k].Forced {
							continue
						}
						switch fr.levelAt(k, start) {
						case 0:
							bestIdx, bestLevel = k, 0
						case 1:
							if first1 < 0 {
								first1 = k
							}
						}
						if bestIdx >= 0 {
							break
						}
					}
					if bestIdx < 0 && first1 >= 0 {
						bestIdx, bestLevel = first1, 1
					}
					if bestIdx < 0 {
						for k := hi; k >= lo; k-- {
							if !fr.points[k].Forced {
								bestIdx, bestLevel = k, 2
								break
							}
						}
					}
				} else if hi >= lo && lo < n {
					if k := int(fr.prevL0[hi]); k >= lo {
						bestIdx, bestLevel = k, 0
					} else if k := int(fr.prevL1[hi]); k >= lo {
						bestIdx, bestLevel = k, 1
					} else {
						// Latest point of any level that is not forced.
						for k := hi; k >= lo; k-- {
							if !fr.points[k].Forced {
								bestIdx, bestLevel = k, 2
								break
							}
						}
					}
				}
				if bestIdx >= 0 && fr.points[bestIdx].need > fr.fullH+fragEps {
					// A break that leaves the next page just as overfull
					// makes no progress.
					hi = bestIdx - 1
					continue
				}
				break
			}
			inside, insideLevel, overOnly := fr.roomAt(limit, start)
			if inside && overOnly && fr.preferPoints && bestIdx >= 0 && bestLevel == 0 && fr.overLo > fr.points[bestIdx].Start+fragEps {
				// The overflow starts past other content that follows the break
				// point: the break point is the clean place to cut.
				inside = false
			}
			switch {
			case inside && (insideLevel <= bestLevel):
				// What overflows a box with a block size of its own does not
				// fragment with it: a clean break point in the flow is preferred
				// to a cut through that overflow (observed in browsers).
				cut.End, next, cut.Level = limit, limit, insideLevel
			case bestIdx >= 0:
				p := fr.points[bestIdx]
				cut.End, next, cut.Level = p.End, p.Start, bestLevel
			default:
				// Nothing fits.
				if !fr.sliceOverflow {
					// Break at the first point after the limit and let the
					// content stick out.
					k := hi + 1
					for k < n && fr.points[k].Start <= start+fragEps {
						k++
					}
					if k >= n {
						return Cut{Start: start, End: fr.length, Overflow: fr.length > limit+fragEps}, 0, true, 0
					}
					p := fr.points[k]
					cut.End, next, cut.Level, cut.Overflow = p.End, p.Start, BreakLevelAvoid, true
					if y, ok := fr.roomEndingBefore(limit, p.Start, start); ok {
						// An unbreakable box sticks out and the block holding it has
						// block size left below it: the fragmentainer ends where the
						// box does and the block carries on in the next one.
						cut.End, next = y, y
					}
					return cut, next, false, cursor
				}
				if limit >= fr.contentEnd-fragEps {
					return Cut{Start: start, End: math.Max(fr.length, fr.contentEnd), Overflow: fr.length > limit+fragEps}, 0, true, 0
				}
				// A box taller than the fragmentainer carries on in the next
				// ones: the cut falls at the fragmentainer's end and the
				// overflow shows on the pages it reaches (CSS Fragmentation 3
				// section 4.1; observed in browsers). Content after the box
				// moves to a fragmentainer of its own.
				cut.End, next, cut.Level, cut.Overflow = limit, limit, BreakLevelAvoid, true
			}
		}
		if next <= start+fragEps && !(cut.Forced && cursor >= 0) {
			next = start + h
		}
		return cut, next, false, cursor
	}
}

func (fr *Fragmenter) nextCursor(start, h float64, last bool, from int) (Cut, float64, bool, int) {
	hh := 0.0
	carry := fr.carryEnd(start)
	if rep := fr.repeatAt(start); rep != nil {
		// A box carried over from the page before runs under the repeated
		// header; only what is left of the header below it takes room.
		hh = math.Max(0, rep.hh-math.Max(0, carry-start))
	}
	fr.fullH = h
	fr.headRoom = hh
	foot := 0.0
	cut, next, done, cur := fr.nextRaw(start, h-hh, last, from)
	if !done && !(cut.Overflow && cut.End >= start+h-hh-fragEps) {
		// A page that a box carried over from the page before fills to its
		// end shows the footer over it, which takes no room.
		if rep := fr.tableAround(cut.End); rep != nil && rep.hf > 0 {
			cut, next, done, cur = fr.nextRaw(start, h-hh-rep.hf, last, from)
			if !done && rep.table {
				foot = rep.hf
			}
		}
	}
	if rep := fr.repeatAt(start); rep != nil && rep.table {
		cut.Head = hh
	}
	cut.Foot = foot
	if carry > start+fragEps {
		cut.Carry = carry
	}
	if !done {
		if out := fr.carryEnd(cut.End); out > cut.End+fragEps {
			cut.CarryOut = out
		}
	}
	return cut, next, done, cur
}

// rowBrokenInside reports whether the last row of a table piece carries on
// in the next fragmentainer, as opposed to the break falling between rows.
func rowBrokenInside(p *Fragment) bool {
	last := func(f *Fragment) *Fragment {
		for i := len(f.Children) - 1; i >= 0; i-- {
			if c := f.Children[i]; c.Kind == FragBox && c.Box != nil {
				return c
			}
		}
		return nil
	}
	f := last(p)
	for depth := 0; f != nil && depth < 4 && isTableRowGroup(f.Box.Style.Display); depth++ {
		f = last(f)
	}
	return f != nil && f.Box.Style.Display == DisplayTableRow && f.Continued
}

// repeatsOnPages reports whether a header or footer group is drawn again on
// every page its table spans: the thead and tfoot elements are, and a group
// made with display alone is when it asks not to break inside (CSS Tables 3
// section 3.2; observed in browsers, whose style sheet gives thead and tfoot
// break-inside: avoid).
func repeatsOnPages(c *Fragment) bool {
	return c.Box.repeats || c.Box.Style.BreakInside == BreakAvoid || c.Box.Style.BreakInside == BreakAvoidPage
}

// tableRepeat is a table whose header and footer groups repeat on every page
// it spans (CSS Tables 3 section 3.2, HTML Standard rendering: thead and
// tfoot repeat when a table is paginated). t0 is where the table starts, t1
// where its footer would sit, hh and hf the heights of header and footer.
type tableRepeat struct {
	t0, t1, hh, hf float64
	// table is set for the repeated sections of a table, not for the edges
	// a cloned box draws again.
	table bool
}

// repeatAt returns the table, if any, that a fragmentainer starting at y
// continues, so its header is drawn again.
func (fr *Fragmenter) repeatAt(y float64) *tableRepeat {
	var best *tableRepeat
	for i := range fr.repeats {
		r := &fr.repeats[i]
		if y > r.t0+fragEps && y < r.t1-fragEps && (best == nil || r.t0 > best.t0) {
			best = r
		}
	}
	return best
}

// tableAround returns the table whose body a cut at y falls in.
func (fr *Fragmenter) tableAround(y float64) *tableRepeat {
	var best *tableRepeat
	for i := range fr.repeats {
		r := &fr.repeats[i]
		if y > r.t0+fragEps && y < r.t1-fragEps && (best == nil || r.t0 > best.t0) {
			best = r
		}
	}
	return best
}

// levelAt returns the level of point k for a fragmentainer that starts at
// start: lines before the break within it and lines after it count against
// orphans and widows (CSS Fragmentation 3 section 3.3).
func (fr *Fragmenter) levelAt(k int, start float64) BreakLevel {
	p := &fr.points[k]
	if p.grp == 0 {
		return p.Level
	}
	tops := fr.groups[p.grp-1]
	first := sort.Search(len(tops), func(i int) bool { return tops[i] >= start-fragEps })
	before := int(p.k) - first
	if before < int(p.orph) || int(p.n-p.k) < int(p.wid) {
		return 1
	}
	return 0
}

// roomAt reports whether the strip may be cut at y inside empty space, and
// how bad that is (0 clean, 2 inside an avoid box).
func (fr *Fragmenter) roomAt(y, start float64) (inside bool, level BreakLevel, overOnly bool) {
	k := sort.Search(len(fr.rooms), func(i int) bool { return fr.rooms[i].lo >= y }) - 1
	// Rooms of side-by-side boxes overlap; walk back while an earlier room
	// can still reach y.
	found := false
	fr.overLo = math.Inf(-1)
	level = BreakLevelAvoid
	allAuto := true
	overFound, overLevel := false, BreakLevelAvoid
	sawAvoid := false
	for ; k >= 0 && fr.reach[k] > y+fragEps; k-- {
		r := fr.rooms[k]
		if y > r.lo+fragEps && (y < r.hi-fragEps || r.closed && y < r.hi+fragEps) && y > start+fragEps {
			if r.over {
				overFound = true
				fr.overLo = math.Max(fr.overLo, r.lo)
				if !r.avoid {
					overLevel = 0
				}
				continue
			}
			found = true
			allAuto = allAuto && r.auto
			if !r.avoid && !sawAvoid {
				level = 0
			}
			if r.avoid && r.row {
				sawAvoid, level = true, BreakLevelAvoid
			}
		}
	}
	if found && allAuto {
		// Room beside a box that cannot break is no place to cut while the
		// box fits a fragmentainer: it would be cut in two.
		for _, m := range fr.monos {
			if m.top < y-fragEps && m.bottom > y+fragEps && m.bottom-m.top <= fr.fullH+fragEps {
				return false, BreakLevelAvoid, false
			}
		}
	}
	if !found {
		return overFound, overLevel, true
	}
	return true, level, false
}

// roomEndingBefore returns the start of the first room of a box with a block
// size of its own that begins past limit and before stop: where the content
// that overflows a fragmentainer ends, with empty block size below it.
func (fr *Fragmenter) roomEndingBefore(limit, stop, start float64) (float64, bool) {
	best, found := 0.0, false
	k := sort.Search(len(fr.rooms), func(i int) bool { return fr.rooms[i].lo > math.Max(limit, start)+fragEps })
	for ; k < len(fr.rooms) && fr.rooms[k].lo < stop-fragEps; k++ {
		r := fr.rooms[k]
		if r.over || r.auto || r.avoid || r.row {
			continue
		}
		// Rooms are ordered by their top, so the first one that qualifies is the nearest.
		return r.lo, true
	}
	return best, found
}

// Balance finds the smallest column height, in steps of 1/64 px, at which
// the strip fits in n fragmentainers without breaking a rule, up to limit.
// It gives limit when nothing smaller works (CSS Multi-column 1 section 7).
func (fr *Fragmenter) Balance(n int, limit float64) float64 {
	return fr.balanceFrom(0, n, limit, false)
}

// balanceFrom is Balance for the part of the strip from offset start on.
func (fr *Fragmenter) balanceFrom(start float64, n int, limit float64, rulesFirst bool) float64 {
	length := fr.length - start
	if length <= 0 {
		return 0
	}
	if n <= 1 {
		// Forced breaks make overflow columns even for one column; they are
		// as tall as the tallest stretch between forced breaks.
		if cuts := fr.sliceFrom(start, func(int) float64 { return math.Inf(1) }, maxColumns); len(cuts) > 1 {
			h := 0.0
			for _, c := range cuts {
				h = math.Max(h, c.End-c.Start)
			}
			if h > 0 {
				return math.Min(h, limit)
			}
		}
		return math.Min(length, limit)
	}
	unit := 1.0 / 64
	// The first guess shares the whole strip, trailing margin included, among
	// the columns (observed in browsers); the fit test ignores that margin.
	loU := math.Ceil((length + fr.trail) / float64(n) / unit)
	// No column is shorter than the tallest line or monolithic box.
	loU = math.Max(loU, math.Ceil(math.Min(fr.unbreakable, limit)/unit))
	if loU*unit > limit {
		return limit
	}
	hiU := math.Ceil(math.Min(length, limit) / unit)
	if hiU < loU {
		hiU = loU
	}
	fits := func(h float64, strict bool) bool {
		cuts := fr.sliceFrom(start, func(int) float64 { return h }, n+1)
		if len(cuts) > n {
			return false
		}
		if strict {
			for _, c := range cuts {
				if c.Overflow || (!c.Forced && c.Level > BreakLevelNone) {
					return false
				}
			}
		}
		return true
	}
	for _, strict := range [...]bool{true, false} {
		if !fits(hiU*unit, strict) {
			if strict && rulesFirst {
				// Something has to break a rule however tall the columns are
				// (an unbreakable block taller than they can be): they keep
				// the height they have rather than shrink around the
				// violation.
				return math.Min(hiU*unit, limit)
			}
			continue
		}
		lo, hi := loU, hiU
		// Past 2^53 units a float has no neighbour at distance one, so the
		// search stops when it has no midpoint left (a strip that tall
		// carries a huge length, e.g. a line pushed by a giant
		// vertical-align), and in at most 128 rounds. hi always fits.
		for iter := 0; lo < hi; iter++ {
			mid := lo + math.Floor((hi-lo)/2)
			if mid <= lo || mid >= hi || iter >= 128 {
				if fits(lo*unit, strict) {
					hi = lo
				} else {
					lo = hi
				}
				break
			}
			if fits(mid*unit, strict) {
				hi = mid
			} else {
				lo = mid + 1
			}
		}
		if start > 0 {
			return lo * unit
		}
		return fr.stretchPastPushed(lo*unit, n, limit)
	}
	// Forced breaks alone make more columns than there are: the columns are
	// as tall as the tallest stretch between forced breaks (CSS Multi-column
	// 1 section 7: the overflow columns are as tall as the others).
	if cuts := fr.sliceFrom(start, func(int) float64 { return math.Inf(1) }, maxColumns); len(cuts) > n {
		h := 0.0
		for _, c := range cuts {
			h = math.Max(h, c.End-c.Start)
		}
		if h > 0 {
			return math.Min(h, limit)
		}
	}
	return math.Min(hiU*unit, limit)
}

// stretchPastPushed grows a balanced height while a float is pushed to the
// next column, by the smallest amount that moves some column end past the
// next break point or the float, as browsers stretch columns by the least
// space shortage (CSS Multi-column 1 section 7). The result never exceeds
// limit.
func (fr *Fragmenter) stretchPastPushed(h float64, n int, limit float64) float64 {
	if len(fr.floats) == 0 {
		return h
	}
	for range 64 {
		cuts := fr.Slice(func(int) float64 { return h }, n+1)
		pushed := false
		for _, c := range cuts {
			pushed = pushed || c.Pushed
		}
		if !pushed {
			return h
		}
		step := math.Inf(1)
		for _, c := range cuts {
			colLimit := c.Start + h
			if c.Pushed {
				for _, f := range fr.floats {
					if f.top >= c.Start && f.top < colLimit && f.bottom > colLimit+fragEps {
						step = math.Min(step, f.bottom-colLimit)
					}
				}
			}
			k := sort.Search(len(fr.points), func(i int) bool { return fr.points[i].End > colLimit+fragEps })
			if k < len(fr.points) {
				step = math.Min(step, fr.points[k].End-colLimit)
			}
		}
		if math.IsInf(step, 1) || step <= 0 {
			return h
		}
		step = float64(math.Ceil(step*64) / 64)
		if h+step > limit {
			return h
		}
		h += step
	}
	return h
}

// ApplyCuts rewrites a strip into one fragment list per cut: the children of
// each returned slice belong in that fragmentainer. Fragments that cross a
// cut are copied piece by piece, with Continued set on all but the last and
// Resumed on all but the first; lines, text, floats and monolithic boxes go
// whole to the fragmentainer their top lies in. Positions are relative to
// the fragmentainer's top. The strip's whole fragments are reparented and
// moved; boxes that cross a cut are copied.
func ApplyCuts(root *Fragment, cuts []Cut, size func(i int) float64, maxDepth int) [][]*Fragment {
	return applyCuts(root, cuts, size, maxDepth, false)
}

// applyCuts is ApplyCuts; stretch says the fragmentainers have a set block
// size, which the boxes a forced break cuts then fill like any box that
// carries on (CSS Fragmentation 3 section 5.1: with no set size the
// fragmentainer is as tall as its content, so a forced break ends the
// boxes at the break; observed in browsers).
func applyCuts(root *Fragment, cuts []Cut, size func(i int) float64, maxDepth int, stretch bool) [][]*Fragment {
	return applyCutsMoved(root, cuts, size, maxDepth, stretch, nil)
}

// applyCutsMoved is applyCuts with the floats of moved placed at the strip
// offsets it gives.
func applyCutsMoved(root *Fragment, cuts []Cut, size func(i int) float64, maxDepth int, stretch bool, moved map[*Box]float64) [][]*Fragment {
	out := make([][]*Fragment, len(cuts))
	cs := newColSpace(cuts, size)
	for i, c := range cuts {
		hi := math.Inf(1)
		if i+1 < len(cuts) {
			hi = cuts[i+1].Start
		}
		lo := c.Start
		if i == 0 {
			// Content pulled above the first fragmentainer's top, as
			// text-box-trim does to a first line, still belongs to it.
			lo = math.Inf(-1)
		}
		fill := c.Start + math.Max(size(i), 1)
		if !stretch && c.Forced && c.End > c.Start && c.End < fill {
			// A forced break ends the boxes it cuts where it falls; only an
			// overflow break leaves them filling the column (CSS
			// Fragmentation 3 section 5.1; observed in browsers).
			fill = c.End
		}
		env := sliceEnv{cols: cs, col: i, head: c.Head, foot: c.Foot, moved: moved}
		if i > 0 {
			// The fragmentainer before ended at its own bottom edge, short of
			// where this one's content starts when the break dropped a gap:
			// gap decorations run on from that edge.
			if e := cuts[i-1].Start + math.Max(size(i-1), 1); e < c.Start && e >= cuts[i-1].End {
				env.prevEnd, env.hasPrev = e, true
			}
		}
		out[i], _ = sliceChildrenGrow(root, 0, lo, hi, fill, maxDepth, 0, FragmentColumns, nil, env)
	}
	return out
}

// sliceChildrenGrow returns the children of f clipped to the window [lo, hi)
// of the strip, positioned relative to the top of the clipped f, and how far the content
// grew because repeated table headers were drawn above it; boxes after the
// header move down by that much and the pieces that contain it grow.
func sliceChildrenGrow(f *Fragment, top, lo, hi, fill float64, maxDepth, depth int, kind FragmentationKind, ends []float64, carry sliceEnv) ([]*Fragment, float64) {
	var out []*Fragment
	cloneTop := math.Min(math.Max(top, lo), math.Max(hi, lo))
	acc := 0.0
	if carry.cols != nil && f.Box != nil && f.Box.Style.OverflowY != OverflowVisible {
		// What a box that clips its overflow holds is cut off at its end,
		// absolutely positioned boxes included.
		e := top + f.H
		if !carry.inAbs {
			e = carry.cols.at(top+f.H-2*fragEps) + 2*fragEps
		}
		if !carry.clipped || e < carry.clip {
			carry.clip, carry.clipped = e, true
		}
	}
	kids, sorted := f.Children, false
	if len(kids) >= childIndexMin {
		// A long list is cut once per fragmentainer: skip the children that
		// ended well above this one, and stop at the first that starts below
		// it, instead of looking at every child every time.
		if ix := f.childIndex(maxDepth); (carry.cols == nil || !ix.hasAbs) && len(carry.moved) == 0 {
			// Absolutely positioned children of columns are placed by
			// column space, not by where the strip has them, so a box
			// with such children is always walked whole.
			start := sort.Search(len(kids), func(i int) bool { return top+ix.reach[i] >= lo-fragEps })
			kids, sorted = kids[start:], ix.sorted
		}
	}
	for _, c := range kids {
		ct := top + c.Y
		if v, ok := carry.moved[c.Box]; ok && c.Box != nil && c.Kind == FragBox {
			ct = v
		}
		if sorted && ct >= hi-fragEps {
			break
		}
		if c.Kind == FragBox && c.Box != nil && c.H <= 0 && len(c.Children) == 0 && f.Box != nil && f.Box.marker == c.Box {
			// The shape of an outside marker is painted at the item's first
			// line, so it belongs to the fragmentainer that line is in
			// (CSS Lists 3 section 3.1; CSS Fragmentation 3 section 4.1).
			if base, ok := firstLineBaseline(f, c); ok {
				ct = top + base
			}
		}
		cb := ct + c.H
		if c.Kind == FragBox && c.Box != nil && absLike(c.Box.Style) {
		}
		if carry.cols != nil && c.Kind == FragBox && c.Box != nil && absLike(c.Box.Style) && depth < maxDepth && (c.H > 0 || carry.cols.hasAbs(c, maxDepth-depth)) {
			// An absolutely positioned box keeps its offset from the
			// containing block in the column space, so it lands in the
			// column that offset falls in whatever the in-flow breaks left
			// unused above it (CSS Position 3 section 3.1).
			if p := sliceAbs(c, f.H, top, cloneTop, fill, maxDepth, depth, kind, ends, carry); p != nil {
				out = append(out, p)
			}
			continue
		}
		in := ct >= lo-fragEps && ct < hi-fragEps
		if kind == FragmentPages && c.Kind == FragBox && c.Box != nil && (c.Box.Style.Position == PositionFixed || carry.hoisted[c]) {
			continue // fixed boxes repeat on every page and the page layer places positioned ones
		}
		if !in && ct < lo-fragEps && cb <= lo+fragEps && ct < hi-fragEps &&
			c.Kind == FragBox && c.Box != nil &&
			(!c.Box.OutOfFlow || absLike(c.Box.Style)) && depth < maxDepth && !isMonolithicIn(c, kind) && ct+subtreeReach(c, maxDepth) > lo+fragEps &&
			(cb < lo-fragEps || cb <= lo+fragEps && cb >= lo-fragEps && (kind == FragmentColumns || hasFloatBelow(c, lo-ct))) {
			// The box ended on an earlier page but something of it hangs
			// below its end: that carries on here without the box itself
			// (CSS Fragmentation 3 section 4.1, overflow; observed in
			// browsers). The stand-in has no extent, so it paints nothing.
			g := new(Fragment)
			*g = *c
			c.shared = true
			g.Y, g.H, g.contH, g.padT = lo-cloneTop+acc, 0, 0, 0
			g.settleRel()
			g.Resumed, g.Continued, g.ghost = true, false, true
			g.Children, _ = sliceChildrenGrow(c, ct, lo, hi, fill, maxDepth, depth+1, kind, ends, carry)
			for _, k := range g.Children {
				k.parent = g
			}
			out = append(out, g)
			continue
		}
		if carry.cols != nil && c.Kind == FragBox && c.Box != nil && !absLike(c.Box.Style) && depth < maxDepth &&
			(c.H <= 0 && len(c.Children) > 0 || cb <= lo+fragEps || ct >= hi-fragEps) && (c.H <= 0 || carry.cols.hasAbs(c, maxDepth-depth)) {
			// A box that does not reach this column still stands in it for
			// the absolutely positioned boxes below it that do: it has no
			// extent here and paints nothing.
			g := new(Fragment)
			*g = *c
			c.shared = true
			g.Y, g.H, g.contH, g.padT = math.Max(math.Min(ct, hi), lo)-cloneTop+acc, 0, 0, 0
			g.settleRel()
			g.Resumed, g.Continued, g.ghost = true, false, true
			// A box with no piece in this column clips nothing here: its
			// positioned descendants reach the column through the column
			// space, not through the box.
			g.clipX, g.clipY = false, false
			g.Children, _ = sliceChildrenGrow(c, ct, lo, hi, fill, maxDepth, depth+1, kind, ends, carry)
			if len(g.Children) > 0 {
				for _, k := range g.Children {
					k.parent = g
				}
				out = append(out, g)
				continue
			}
			if ct < lo-fragEps || ct >= hi-fragEps || c.H > 0 || carry.cols.hasAbs(c, maxDepth-depth) {
				continue
			}
			// An empty box in this column shows as it is.
		}
		floatPiece := c.Kind == FragBox && c.Box != nil && c.Box.Style.Float != FloatNone && c.Box.Style.Position != PositionAbsolute
		if floatPiece && kind == FragmentColumns && c.H <= fill-math.Max(lo, 0)+fragEps {
			// A float that fits a column stays whole (CSS Fragmentation 3
			// section 3.2); one taller than a column breaks across them
			// like any box.
			floatPiece = false
		}
		if floatPiece && len(carry.pages) > 0 && c.H > 0 && depth < maxDepth {
			// A float that fits the page its top falls on is not cut where a
			// forced break ends the in-flow content beside it: it stays whole
			// on that page and shows on no other (CSS Fragmentation 3 section
			// 3.2; observed in browsers).
			// The float belongs to the fragmentainer its margin box starts in,
			// even where the in-flow content ended sooner, and stays there if
			// the margin box fits.
			mt := c.Box.Style.Margin[EdgeTop].Resolve(f.W)
			mb := math.Max(0, c.Box.Style.Margin[EdgeBottom].Resolve(f.W))
			k := sort.Search(len(carry.pages), func(i int) bool { return carry.pages[i].lo > ct-mt+fragEps }) - 1
			if k < 0 && cb+mb-(ct-mt) <= carry.pages[0].fill-carry.pages[0].lo+fragEps {
				// It began on a page before the first this strip has, and
				// fitted there.
				continue
			}
			if k >= 0 && cb+mb <= carry.pages[k].fill+fragEps {
				if math.Abs(carry.pages[k].lo-lo) < fragEps {
					cc := copyFragment(c)
					cc.Y = ct - cloneTop + acc
					cc.settleRel()
					out = append(out, cc)
				}
				continue
			}
		}
		// An absolutely positioned box whose containing block is inside the
		// columns is fragmented with them (CSS Position 3 section 3.1 in a
		// fragmented context; CSS Multicol 1 section 4).
		absPiece := c.Kind == FragBox && c.Box != nil && absLike(c.Box.Style)
		if c.Kind != FragBox || c.Box == nil || c.Box.OutOfFlow && !floatPiece && !absPiece || c.H <= 0 || depth >= maxDepth || isMonolithicIn(c, kind) {
			// A monolithic box taller than a fragmentainer shows on every
			// one it reaches: it is whole, and the fragmentainer's clip
			// cuts it (CSS Fragmentation 3 section 4.1).
			if !in && kind == FragmentPages && c.Kind == FragBox && c.Box != nil && c.H > 0 &&
				ct < lo-fragEps && (c.Box.OutOfFlow || isMonolithicIn(c, kind)) && ct+subtreeReach(c, maxDepth) > lo+fragEps && ct < hi-fragEps {
				// What a monolithic box holds below its own bottom edge
				// continues in the pages after it, too.
				in = true
			}
			// A line taller than the pages is not broken: what it holds,
			// inline-blocks and glyphs alike, carries on in the pages after
			// the one it starts on, cut by their clip.
			if !in && kind == FragmentPages && c.Kind == FragLine && c.H > 0 && ct < lo-fragEps && cb > lo+fragEps {
				in = true
			}
			if in {
				cc := copyFragmentSkip(c, carry.hoisted)
				cc.Y = ct - cloneTop + acc
				cc.settleRel()
				out = append(out, cc)
			}
			continue
		}
		if cb <= lo+fragEps || ct >= hi-fragEps {
			continue
		}
		p := new(Fragment)
		*p = *c
		c.shared = true
		pt, pb := math.Max(ct, lo), math.Min(cb, hi)
		p.Y = pt - cloneTop + acc
		p.settleRel()
		p.H = pb - pt
		p.Continued = cb > hi+fragEps || c.cutPre && c.Continued
		if (p.Continued || c.fillCut && cb <= hi+fragEps && !math.IsInf(hi, 1)) && !(kind == FragmentPages && isTableSection(c)) {
			// A piece that carries on fills the rest of its fragmentainer.
			p.H = math.Max(fill-pt, p.H)
		}
		p.Resumed = ct < lo-fragEps || c.cutPre && c.Resumed
		if p.Resumed && !p.Continued && kind == FragmentColumns && flexRowOf(c) != nil && c.Box.Style.Flex.Wrap != FlexWrapNowrap {
			// The last fragment of a wrapping row flex container is as tall as
			// its lines that a break pushed on need, even when the container's
			// own block size has less left (CSS Flexbox 1 section 12).
			for _, k := range c.Children {
				if k.Kind == FragBox && k.Box != nil && isInFlowBlock(k) && ct+k.Y >= lo-fragEps && ct+k.Y < hi-fragEps {
					p.H = math.Max(p.H, ct+k.Y+k.H-pt)
				}
			}
		}
		if c.Box.gapGeo != nil {
			p.sliced, p.sliceS, p.origPad = true, pt-ct, c.padT
			p.sliceE = p.sliceS
			if carry.hasPrev && p.Resumed && carry.prevEnd < pt && carry.prevEnd > ct {
				// A gutter that runs the whole length of the container carries
				// on from the edge the fragmentainer before ended at, not
				// from the content that the break left for this one.
				p.sliceE = carry.prevEnd - ct
			}
			if c.sliced {
				p.sliceS, p.sliceE, p.origPad = c.sliceS+pt-ct, c.sliceE+pt-ct, c.origPad
			}
		}
		if c.endEdge != 0 {
			p.endEdge = c.endEdge
		} else {
			p.endEdge = math.Max(0, c.H-c.padT-c.contH)
		}
		if p.Resumed {
			p.padT = 0
		}
		if c.capT != 0 || c.capB != 0 {
			// The captions of a table lie above and below its grid (CSS 2.2
			// section 17.4), which is what the table's borders and
			// background surround; each piece keeps the part of the captions
			// it holds, and a piece with only captions holds no grid.
			gridTop, gridBottom := ct+c.capT, cb-c.capB
			p.capT, p.capB = 0, 0
			switch {
			case gridTop >= pb-fragEps && c.capT > 0:
				p.capT = p.H
			case gridBottom <= pt+fragEps && c.capB > 0:
				p.capB = p.H
			default:
				if gridTop > pt+fragEps {
					p.capT = gridTop - pt
				}
				if gridBottom < pb-fragEps {
					p.capB = p.H - (gridBottom - pt)
				}
			}
		}
		p.contH = math.Max(0, p.H-p.padT)
		var g float64
		childFill := fill
		if (c.Box.Style.Display == DisplayTable || c.Box.Style.Display == DisplayInlineTable) && p.Continued {
			if p.Resumed {
				childFill -= carry.head
			}
			childFill -= carry.foot
		} else if carry.head > 0 && p.Resumed && (c.Box.Style.Display == DisplayTable || c.Box.Style.Display == DisplayInlineTable) {
			childFill -= carry.head
		}
		// A box that the pages cut only because a monolithic box inside it
		// runs on is not broken between its parts, so it keeps no copy of its
		// edges (CSS Fragmentation 3 section 5.3; observed in browsers).
		clone := c.Box.Style.BoxDecorationClone
		if clone && (p.Resumed && carry.in > lo+fragEps || p.Continued && carry.out > hi+fragEps) {
			clone, p.carried = false, true
		}
		if clone {
			// A cloned box draws its bottom border and padding where it is
			// cut, so what continues inside it stops short of them.
			childFill -= math.Max(0, c.H-c.padT-c.contH)
			if p.Resumed {
				childFill -= c.repeatTop() // the top edge drawn again pushes them down
			}
		}
		childCarry := carry
		if clone {
			// The room a cloned box leaves its content is not where the
			// column ends, so what hangs below it is not clamped there.
			childCarry.inClone = true
		}
		p.Children, g = sliceChildrenGrow(c, ct, lo, hi, childFill, maxDepth, depth+1, kind, ends, childCarry)
		if (kind == FragmentPages || kind == FragmentColumns && (carry.head > 0 || carry.foot > 0)) && (c.Box.Style.Display == DisplayTable || c.Box.Style.Display == DisplayInlineTable) {
			g += repeatTableParts(p, c, math.Max(0, carry.in-lo), fill-pt)
		}
		if clone {
			if p.Resumed {
				// The top border and padding are drawn again.
				for _, k := range p.Children {
					k.Y += c.repeatTop()
				}
				g += c.repeatTop()
				p.padT = c.repeatTop()
			}
		}
		if p.Continued && kind == FragmentColumns && !carry.inAbs && !carry.inClone && p.H > fill-pt+fragEps && hi > fill+fragEps && !clone {
			// A margin at the break may have put the next box below the end of
			// the column: the box that carries on still ends where the column
			// does, unless something of it hangs lower.
			low := 0.0
			for _, k := range p.Children {
				low = math.Max(low, k.Y+k.H)
			}
			if low <= fill-pt+fragEps {
				p.H = math.Max(fill-pt, 0)
				p.contH = math.Max(0, p.H-p.padT)
			}
		}
		if g > 0 && !p.Continued {
			p.H += g
			acc += g
		}
		for _, k := range p.Children {
			k.parent = p
		}
		out = append(out, p)
	}
	return out, acc
}

// copyFragment copies a fragment subtree. Fragments of unchanged boxes are
// cached and shared between layouts, so the engine never moves one in place.
func copyFragment(f *Fragment) *Fragment { return copyFragmentSkip(f, nil) }

// copyFragmentSkip is copyFragment leaving out the descendants in skip: the
// positioned boxes that the page layer places itself.
func copyFragmentSkip(f *Fragment, skip map[*Fragment]bool) *Fragment {
	root := new(Fragment)
	*root = *f
	f.shared = true
	type pair struct{ src, dst *Fragment }
	stack := []pair{{f, root}}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if len(p.src.Children) == 0 {
			continue
		}
		kids := make([]*Fragment, 0, len(p.src.Children))
		for _, c := range p.src.Children {
			if skip[c] {
				continue
			}
			d := new(Fragment)
			*d = *c
			d.settleRel()
			c.shared = true
			d.parent = p.dst
			kids = append(kids, d)
			stack = append(stack, pair{c, d})
		}
		p.dst.Children = kids
	}
	return root
}

// repeatTableParts draws a table's header group again at the top of a piece
// that resumes it and its footer group again below the last row of a piece
// that carries on (CSS Tables 3 section 3.2).
func repeatTableParts(p, strip *Fragment, carryLen, below float64) (grow float64) {
	var hd, ft *Fragment
	firstBody := math.Inf(1)
	for _, c := range strip.Children {
		if c.Kind != FragBox || c.Box == nil {
			continue
		}
		switch c.Box.Style.Display {
		case DisplayTableHeaderGroup:
			if hd == nil && repeatsOnPages(c) {
				hd = c
			}
		case DisplayTableFooterGroup:
			if ft == nil && repeatsOnPages(c) {
				ft = c
			}
		default:
			if c.Box.Style.Display != DisplayTableCaption {
				firstBody = math.Min(firstBody, c.Y)
			}
		}
	}
	if hd != nil && p.Resumed {
		gap := 0.0
		if !math.IsInf(firstBody, 1) && firstBody >= hd.Y+hd.H {
			gap = firstBody - (hd.Y + hd.H)
		}
		// What a box carried over from the page before still holds stays
		// under the header; the rows after it start below the header, or
		// after the carried part when that reaches lower.
		minY := math.Inf(1)
		for _, k := range p.Children {
			if k.Y >= carryLen-fragEps {
				minY = math.Min(minY, k.Y)
			}
		}
		if math.IsInf(minY, 1) {
			minY = 0
		}
		delta := hd.Y + hd.H + gap - minY
		if carryLen > 0 {
			delta = math.Max(0, delta)
		}
		for _, k := range p.Children {
			if k.Y >= carryLen-fragEps {
				k.Y += delta
			}
		}
		cp := copyFragment(hd)
		cp.Y = hd.Y
		cp.settleRelTree()
		if tb := strip.Box; tb != nil && !tb.Style.Table.Collapse && carryLen == 0 {
			// The border spacing above the first row group is drawn once, at
			// the top of the table, not again above a repeated header
			// (observed in browsers).
			sv := math.Min(tb.Style.Table.SpacingV, cp.Y)
			cp.Y -= sv
			delta -= sv
			for _, k := range p.Children {
				if k.Y >= carryLen-fragEps {
					k.Y -= sv
				}
			}
		}
		cp.Resumed, cp.Continued = false, false
		p.Children = append([]*Fragment{cp}, p.Children...)
		grow = delta
	}
	if ft != nil && p.Continued {
		bottom := 0.0
		for _, k := range p.Children {
			if k.Kind == FragBox {
				bottom = math.Max(bottom, k.Y+k.H)
			}
		}
		gap := 0.0
		for _, c := range strip.Children {
			if c.Kind == FragBox && c.Box != nil && c.Box.Style.Display != DisplayTableCaption && c != ft && c != hd {
				gap = math.Max(gap, ft.Y-(c.Y+c.H))
			}
		}
		cp := copyFragment(ft)
		cp.Y = bottom + math.Max(0, gap)
		cp.settleRelTree()
		if below > 0 {
			// Where the table's last row runs past the page, a box carried
			// over from the page before fills it or the last row is broken
			// inside, the footer sits at the page's end (observed in browsers).
			if carryLen > 0 || rowBrokenInside(p) {
				cp.Y = below - ft.H
			} else {
				cp.Y = math.Min(cp.Y, below-ft.H)
			}
		}
		cp.Resumed, cp.Continued = false, false
		p.Children = append(p.Children, cp)
	}
	return grow
}

// subtreeReach is how far a fragment's subtree extends below the fragment's
// top edge: its own height, or further when a descendant hangs out of it. A
// box that clips its overflow reaches no further than itself. The answer is
// kept on the fragment, which is the same whichever layout it is shared
// with.
func subtreeReach(f *Fragment, maxDepth int) float64 {
	if f.reachOK {
		return f.reach
	}
	r := math.Max(f.H, 0)
	if maxDepth > 0 && !(f.Box != nil && (f.Box.Style.OverflowY != OverflowVisible)) {
		for _, c := range f.Children {
			if c.Kind != FragBox && c.Kind != FragLine {
				continue
			}
			if c.Box != nil && c.Box.Style.Position == PositionFixed {
				continue
			}
			r = math.Max(r, c.Y+subtreeReach(c, maxDepth-1))
		}
	}
	f.reach, f.reachOK = r, true
	return r
}

// childIndexMin is the child count from which slicing indexes a child list.
var childIndexMin = 64

// childIndex is what slicing needs to find the children of a long list that
// meet a fragmentainer without visiting the others.
type childIndex struct {
	// reach[i] is the furthest below its parent's top any of children 0..i
	// reaches, subtree overflow included.
	reach []float64
	// sorted is set when the children's tops never decrease, so the ones
	// after the first that starts below a fragmentainer all do.
	sorted bool
	// first is the first child the index was built for. A fragment copied
	// with its index and given other children fails the check in childIndex
	// and gets a new one.
	first *Fragment
	// hasAbs is set when a child is absolutely positioned.
	hasAbs bool
}

// childIndex returns the index of f's children, built on first use. The
// fragments of a layout are never changed once made, so the index stays
// right for as long as they are shared.
func (f *Fragment) childIndex(maxDepth int) *childIndex {
	if f.kids != nil && len(f.kids.reach) == len(f.Children) && f.kids.first == f.Children[0] {
		return f.kids
	}
	ix := &childIndex{reach: make([]float64, len(f.Children)), sorted: true, first: f.Children[0]}
	r := math.Inf(-1)
	for i, c := range f.Children {
		reach := math.Max(c.H, 0)
		if c.Kind == FragBox || c.Kind == FragLine {
			reach = subtreeReach(c, maxDepth)
		}
		r = math.Max(r, c.Y+reach)
		ix.reach[i] = r
		if c.Kind == FragBox && c.Box != nil && absLike(c.Box.Style) {
			ix.hasAbs = true
		}
		if i > 0 && c.Y < f.Children[i-1].Y {
			ix.sorted = false
		}
	}
	f.kids = ix
	return ix
}

// hasFloatBelow reports whether a float that is a child of f starts at or
// below y, its offset from f's top: a float that hangs out of a box that ended
// where the page did carries on in the next page.
func hasFloatBelow(f *Fragment, y float64) bool {
	for _, c := range f.Children {
		if c.Kind == FragBox && c.Box != nil && c.Box.Style.Float != FloatNone && c.Box.Style.Position != PositionAbsolute && c.Y >= y-fragEps {
			return true
		}
	}
	return false
}

// sliceAbs returns the piece of the absolutely positioned box c that shows in
// the column carry.col, or nil. top is the strip offset of c's parent (its
// containing block) and cloneTop the strip offset where that parent's piece
// in this column starts. The box is placed in the column space at the offset
// its parent starts in plus its own, and cut by the columns' extents.
func sliceAbs(c *Fragment, parentH, top, cloneTop, fill float64, maxDepth, depth int, kind FragmentationKind, ends []float64, carry sliceEnv) *Fragment {
	cs := carry.cols
	at, end := absSpan(c, parentH, top, cs, carry.inAbs)
	if carry.clipped && end > carry.clip {
		end = math.Max(carry.clip, at)
	}
	lo, hi := cs.base[carry.col], cs.base[carry.col+1]
	if carry.col+1 == len(cs.cuts) {
		hi = math.Inf(1) // what the last column holds runs on below it
	}
	// What hangs out of the box below its end carries on in the columns that
	// follow, as it does for a box in the flow (CSS Fragmentation 3
	// section 4.1, overflow).
	over := at + subtreeReach(c, maxDepth-depth)
	if carry.clipped {
		over = math.Min(over, math.Max(carry.clip, at))
	}
	if c.H <= 0 || end <= lo+fragEps && at < hi && (cs.hasAbs(c, maxDepth-depth) || over > lo+fragEps) {
		// A box with no extent, or one that ended in an earlier column,
		// stands in each column that holds an absolutely positioned box
		// or overflow of it.
		g := new(Fragment)
		*g = *c
		c.shared = true
		g.Y, g.H, g.contH, g.padT = math.Max(math.Min(at, hi), lo)-absParentTop(top, lo, hi, cs, carry), 0, 0, 0
		g.settleRel()
		g.Resumed, g.Continued, g.ghost = at < lo, false, true
		env := carry
		env.inAbs = true
		g.Children, _ = sliceChildrenGrow(c, at, lo, hi, math.Min(hi, cs.base[carry.col+1]), maxDepth, depth+1, kind, ends, env)
		if len(g.Children) == 0 {
			return nil
		}
		for _, k := range g.Children {
			k.parent = g
		}
		return g
	}
	if end <= lo+fragEps && !(carry.col == 0 && end <= lo+fragEps && at < hi) || at >= hi-fragEps {
		return nil
	}
	parentTop := absParentTop(top, lo, hi, cs, carry)
	if carry.col == 0 && at < lo-fragEps {
		// Nothing comes before the first column: what hangs out above it is
		// not the carried-over part of a box from an earlier one.
		lo = at
	}
	p := new(Fragment)
	*p = *c
	c.shared = true
	pt, pb := math.Max(at, lo), math.Min(end, hi)
	if end > hi+fragEps && pb-pt <= 1.0/64+fragEps && at >= lo-fragEps && c.H > 1 {
		// A box that starts one layout unit above the end of a column shows
		// nothing there: the unit is below what a browser keeps as a piece.
		return nil
	}
	p.Y = pt - parentTop
	p.settleRel()
	p.H = pb - pt
	p.Continued = end > hi+fragEps
	if p.Continued {
		p.H = math.Max(lo+(cs.base[carry.col+1]-lo)-pt, p.H)
	}
	p.Resumed = at < lo-fragEps
	if p.Resumed {
		p.padT, p.capT = 0, 0
	}
	if p.Continued {
		p.capB = 0
	}
	p.contH = math.Max(0, p.H-p.padT)
	env := carry
	env.inAbs = true
	p.Children, _ = sliceChildrenGrow(c, at, lo, hi, math.Min(hi, cs.base[carry.col+1]), maxDepth, depth+1, kind, ends, env)
	for _, k := range p.Children {
		k.parent = p
	}
	return p
}

// absSpan is where the absolutely positioned box c, a child of a box that is
// parentH tall and starts at strip offset top (a column-space offset when
// inAbs), lies in the column space.
func absSpan(c *Fragment, parentH, top float64, cs *colSpace, inAbs bool) (at, end float64) {
	colTop := top
	if !inAbs {
		colTop = cs.at(top)
	}
	at = colTop + c.Y
	st := c.Box.Style
	anchoredBottom := st.Inset[EdgeTop].Kind == LengthAuto && st.Inset[EdgeBottom].Kind != LengthAuto
	if !anchoredBottom && st.Inset[EdgeTop].Kind == LengthAuto && st.Inset[EdgeBottom].Kind == LengthAuto {
		// The static position inside a flex or grid container whose alignment
		// puts the box at the container's end follows that end, not the start
		// (CSS Flexbox 1 section 4.1; CSS Grid 2 section 9), so it keeps its
		// distance from where the container ends in the column space.
		if p := c.parent; p != nil && p.Box != nil && (p.Box.Style.IsFlexContainer() || p.Box.Style.IsGridContainer()) {
			contEnd := parentH - math.Max(0, p.H-p.padT-p.contH)
			anchoredBottom = c.Y > p.padT+fragEps && math.Abs(c.Y+c.H-contEnd) < fragEps
		}
	}
	if !anchoredBottom && !inAbs {
		if p := c.parent; p != nil && p.Box != nil && p.Box.Style.IsGridContainer() && (st.Grid.RowStart.Kind != GridLineAuto || st.Grid.RowEnd.Kind != GridLineAuto) {
			// A box placed in a grid area has the area for its containing
			// block, which breaks with the rows: its offset from the area
			// is kept below wherever the breaks put the area (CSS Grid 2
			// section 9; CSS Fragmentation 3 section 5.1).
			at = cs.at(top + c.Y)
		}
	}
	if anchoredBottom {
		// A box placed from the bottom edge keeps its distance from where
		// the containing block ends in the column space.
		colEnd := top + parentH
		if !inAbs {
			colEnd = cs.at(top+parentH-2*fragEps) + 2*fragEps
		}
		at = colEnd - (parentH - c.Y - c.H) - c.H
	}
	return at, at + c.H
}

// absReach returns how far below the top of the column space the absolutely
// positioned boxes of a strip reach, which may be past the columns the
// in-flow content fills: boxes that start in or past an overflow column make
// columns of their own. The walk is bounded by maxDepth.
func absReach(root *Fragment, cs *colSpace, maxDepth int) float64 {
	type item struct {
		f     *Fragment
		top   float64
		inAbs bool
		depth int
		clip  float64
	}
	reach := 0.0
	stack := []item{{root, 0, false, 0, math.Inf(1)}}
	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if it.depth >= maxDepth {
			continue
		}
		clip := it.clip
		if st := it.f.Box; st != nil && st.Style.OverflowY != OverflowVisible {
			e := it.top + it.f.H
			if !it.inAbs {
				e = cs.at(it.top+it.f.H-2*fragEps) + 2*fragEps
			}
			clip = math.Min(clip, e)
		}
		for _, c := range it.f.Children {
			if c.Kind != FragBox || c.Box == nil {
				continue
			}
			if absLike(c.Box.Style) {
				at, end := absSpan(c, it.f.H, it.top, cs, it.inAbs)
				if c.H > 0 {
					over := math.Max(end, at+subtreeReach(c, maxDepth-it.depth))
					reach = math.Max(reach, math.Min(over, math.Max(clip, at)))
				}
				stack = append(stack, item{c, at, true, it.depth + 1, clip})
				continue
			}
			stack = append(stack, item{c, it.top + c.Y, it.inAbs, it.depth + 1, clip})
		}
	}
	return reach
}

// absParentTop is the column-space offset where the piece of an absolutely
// positioned box's parent starts in the column that starts at lo.
func absParentTop(top, lo, hi float64, cs *colSpace, carry sliceEnv) float64 {
	if carry.inAbs {
		return math.Min(math.Max(top, lo), hi)
	}
	// The parent's piece starts at the column's top when the parent starts
	// before or after the column's share of the strip.
	s0, s1 := cs.cuts[carry.col].Start, math.Inf(1)
	if carry.col+1 < len(cs.cuts) {
		s1 = cs.cuts[carry.col+1].Start
	}
	if top >= s0-fragEps && top < s1-fragEps {
		return lo + math.Max(top-s0, 0)
	}
	if top >= s1-fragEps && !math.IsInf(s1, 1) {
		// A parent below the column stands in it at the column's end.
		return lo + math.Max(s1-s0, 0)
	}
	return lo
}

// distributesSpace reports whether f is a flex container whose free space
// along the block axis is spread between its items (a column flex container)
// or lines (a wrapping row flex container) by a space-between, space-around
// or space-evenly distribution.
func distributesSpace(f *Fragment) bool {
	if f.Box == nil || f.Box.Style == nil {
		return false
	}
	fs := &f.Box.Style.Flex
	var a Alignment
	switch {
	case isColumnFlex(f):
		a = fs.JustifyContent
	case flexRowOf(f) != nil && fs.Wrap != FlexWrapNowrap:
		a = fs.AlignContent
	default:
		return false
	}
	return a.Kind == AlignSpaceBetween || a.Kind == AlignSpaceAround || a.Kind == AlignSpaceEvenly
}
