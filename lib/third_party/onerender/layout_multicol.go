package onerender

import (
	"math"
)

// Multi-column layout (CSS Multi-column 1). The container's content is laid
// out as a strip at the column width, then cut into columns by the
// fragmentation engine.

// maxColumns bounds the columns of one row.
const maxColumns = 10000

// multicolApplies reports whether a box lays its content out in columns.
func multicolApplies(b *Box) bool {
	if b.Kind != BoxBlock || !b.Style.isMulticol() {
		return false
	}
	switch b.Style.Display {
	case DisplayFlex, DisplayInlineFlex, DisplayGrid, DisplayInlineGrid, DisplayTable, DisplayInlineTable:
		return false
	}
	return true
}

// maxSpannerScan bounds the boxes one container looks at for spanners nested
// in plain blocks, and maxSpannerDepth how deep it looks.
const (
	maxSpannerScan  = 4096
	maxSpannerDepth = 16
)

// isSpanner reports whether a box is a column spanner: an in-flow block-level
// box with column-span: all (CSS Multi-column 1 section 6.1).
func isSpanner(ch *Box) bool {
	return ch.Style.ColumnSpanAll && !ch.OutOfFlow && !ch.Atomic && (ch.Kind == BoxBlock || ch.Kind == BoxReplaced && ch.Style.IsBlockLevel())
}

// splittable reports whether a column spanner inside the box still belongs to
// the columns: the box is a plain block that does not make a formatting
// context of its own, is not floated, does not itself lay out in columns and
// is no containing block for fixed boxes (a transform, for one): a spanner
// inside such a box is not created (CSS Multi-column 2 section 6.1).
func splittable(b *Box) bool {
	return b.Kind == BoxBlock && b.Style.Display != DisplayNone && b.Style.Float == FloatNone && !isBFCRoot(b, false) && !b.Style.isMulticol() && !isFixedContainingBlock(b.Style)
}

// hasPaintedExtent reports whether anything inside f has a size: content of
// a segment with no height of its own still shows where it hangs out above
// its start (a negative margin, say).
func hasPaintedExtent(f *Fragment, maxDepth int) bool {
	type item struct {
		f *Fragment
		d int
	}
	st := []item{{f, 0}}
	for n := 0; len(st) > 0 && n < maxSpannerScan*4; n++ {
		it := st[len(st)-1]
		st = st[:len(st)-1]
		if it.f != f && it.f.Kind == FragBox && it.f.H > 0 && it.f.W > 0 {
			return true
		}
		if it.d < maxDepth {
			for _, k := range it.f.Children {
				st = append(st, item{k, it.d + 1})
			}
		}
	}
	return false
}

// hasNestedSpanner reports whether a spanner lies inside b through plain
// blocks only, looking at no more than the budget of boxes.
func hasNestedSpanner(b *Box, depth int, budget *int) bool {
	if depth >= maxSpannerDepth || !splittable(b) {
		return false
	}
	for _, ch := range b.Children {
		if *budget--; *budget < 0 {
			return false
		}
		if ch.Style.Display == DisplayNone {
			continue
		}
		if isSpanner(ch) || hasNestedSpanner(ch, depth+1, budget) {
			return true
		}
	}
	return false
}

// splitAroundSpanners cuts a plain block that contains spanners into the
// spanners and the pieces of the block between them. A piece is a box of its
// own for the same element: the first keeps the block's top margin, border and
// padding, the last its bottom ones, as when a box breaks across fragmentainers
// (CSS Fragmentation 3 section 5.1, box-decoration-break: slice).
func (c *layoutCtx) splitAroundSpanners(b *Box, depth int) []*Box {
	var out []*Box
	var run []*Box
	var pieces []int // indexes in out of the pieces of b
	flush := func(force bool) {
		if len(run) == 0 && !force {
			return
		}
		pieces = append(pieces, len(out))
		out = append(out, &Box{Kind: b.Kind, Node: b.Node, Style: b.Style, Parent: b.Parent, Children: run, Anonymous: b.Anonymous, built: true, Continuation: len(pieces) > 1})
		run = nil
	}
	// The block's own start and end edges belong to pieces even when a
	// spanner is its first or last content.
	started := false
	for _, ch := range b.Children {
		if !started && ch.Style.Display != DisplayNone {
			started = true
			if isSpanner(ch) {
				flush(true)
			}
		}
		switch {
		case ch.Style.Display == DisplayNone:
			run = append(run, ch)
		case isSpanner(ch):
			flush(false)
			out = append(out, ch)
		case depth+1 < maxSpannerDepth && splittable(ch) && containsSpanner(ch, depth+1):
			sub := c.splitAroundSpanners(ch, depth+1)
			for k, pc := range sub {
				if isSpanner(pc) {
					flush(k == 0 && len(run) == 0 && len(pieces) == 0)
					out = append(out, pc)
				} else {
					run = append(run, pc)
				}
			}
		default:
			run = append(run, ch)
		}
	}
	if len(out) > 0 && isSpanner(out[len(out)-1]) {
		flush(true)
	} else {
		flush(false)
	}
	share := &distShare{total: b.Style.Height.Px}
	for k, i := range pieces {
		st := *b.Style
		clearEdge := func(st *Style, e Edge) {
			st.Margin[e], st.Padding[e] = PxLength(0), PxLength(0)
			st.BorderWidth[e], st.BorderStyle[e] = 0, BorderNone
		}
		var ph *Style
		if b.phys != nil {
			// The style is a view of the computed one in a logical frame:
			// the computed copy loses the same edges, on their physical
			// sides, and takes over when the layout is done.
			p := *b.phys
			ph = &p
		}
		ps, pe := blockEdges(c.frame)
		if k > 0 {
			clearEdge(&st, EdgeTop)
			if ph != nil {
				clearEdge(ph, ps)
			}
		}
		if k < len(pieces)-1 {
			clearEdge(&st, EdgeBottom)
			if ph != nil {
				clearEdge(ph, pe)
			}
		}
		bare := true
		for _, j := range pieces[:max(k, 0)] {
			bare = bare && len(out[j].Children) == 0
		}
		if k == len(pieces)-1 && len(pieces) > 1 && bare && st.Height.Kind == LengthPx && st.BoxSizing == BoxSizingContent {
			// When nothing but spanners comes before it, the block's height
			// stays with its last piece, so what follows the spanners still
			// fills it (observed in browsers). Other heights are left to the
			// content.
			st.MinHeight = Length{Kind: LengthAuto}
		} else {
			st.Height, st.MinHeight = Length{Kind: LengthAuto}, Length{Kind: LengthAuto}
		}
		if b.Style.Height.Kind == LengthPx && b.Style.BoxSizing == BoxSizingContent && len(pieces) > 1 {
			if c.splitDist == nil {
				c.splitDist = map[*Box]*pieceDist{}
			}
			if len(c.splitDist) < maxSpannerScan {
				c.splitDist[out[i]] = &pieceDist{share: share, last: k == len(pieces)-1}
			}
		}
		out[i].Style, out[i].phys = &st, ph
		if ph != nil {
			ph.Height, ph.MinHeight = st.Height, st.MinHeight
			c.pieceBoxes = append(c.pieceBoxes, out[i])
		}
	}
	// The pieces stand in for the block, which is never laid out itself. Its
	// marks are consumed here: left set, they would stop later changes below
	// it from marking the boxes above it, and those would be reused stale.
	b.dirty, b.sub = false, false
	return out
}

// pieceDist is the height a block with a set height shares among the pieces a
// column spanner cuts it into: each piece takes the room its content needs,
// and the last one what is left (CSS Multi-column 1 section 6.1: the height
// is distributed to hold the content of the pieces in turn).
type pieceDist struct {
	share *distShare
	last  bool
}

// distShare is what the pieces of one block share: its height and what the
// pieces laid out so far took.
type distShare struct{ total, used float64 }

func containsSpanner(b *Box, depth int) bool {
	budget := maxSpannerScan
	return hasNestedSpanner(b, depth, &budget)
}

// colGeom is the used column count, width and spacing of a container.
type colGeom struct {
	n      int
	w      float64 // column width
	gap    float64
	stride float64 // distance between column starts, before snapping
}

// floor64 and round64 snap to 1/64 px, the unit browsers lay out in.
func floor64(v float64) float64 { return math.Floor(v*64) / 64 }
func round64(v float64) float64 { return float64(math.Round(v*64) / 64) }

// multicolGeometry resolves the used values of column-count, column-width and
// column-gap against a container content width W (CSS Multi-column 1
// section 3.4).
func multicolGeometry(st *Style, W float64) colGeom {
	gap := st.FontSize
	if st.ColumnGap.Kind != LengthAuto {
		gap = math.Max(0, st.ColumnGap.Resolve(W))
	}
	n := 1
	switch {
	case st.ColumnCount > 0 && !st.ColumnWidthSet:
		n = st.ColumnCount
	case st.ColumnWidthSet:
		w := st.ColumnWidth
		n = 1
		if w+gap > 0 {
			n = int(math.Max(1, math.Floor((W+gap)/(w+gap)+1e-9)))
		}
		if st.ColumnCount > 0 && st.ColumnCount < n {
			n = st.ColumnCount
		}
	}
	if n > maxColumns {
		n = maxColumns
	}
	w := math.Max(0, (W-float64(float64(n-1)*gap))/float64(n))
	g := colGeom{n: n, gap: gap, stride: w + gap}
	g.w = floor64(w)
	return g
}

// mcResult is what the container's content came to.
type mcResult struct {
	kids   []*Fragment
	height float64
	any    bool
	// retry says a nested container needs the room its outer column leaves
	// it, which only the cuts of this pass tell; the container lays out again
	// with those hints.
	retry bool
	// hasBase says the content has baselines: base0 is the first and base1
	// the last, from the top of the container's content box.
	hasBase      bool
	base0, base1 float64
}

// mcHint is the room an outer fragmentainer leaves a nested multi-column
// container: first is what remains of the outer column below the container's
// content top, rest the block size of the outer columns that follow (CSS
// Multi-column 1 section 8; CSS Fragmentation 3 section 4: a fragmented box
// takes the space left in its fragmentainer and carries on in the next).
type mcHint struct {
	first, rest float64
	// push says the container's first row is empty because its content
	// cannot break and does not fit the room first: the container starts
	// the next fragmentainer, which is not a change of the room.
	push bool
	// hardRows says the rows of a column-wrap container do not fit the room,
	// so they end fragmentainers like the rows of a page-bound container.
	hardRows bool
}

// maxMulticolPasses bounds how often a container lays out its columns again
// for the hints of nested containers, and maxMulticolRetries how many such
// extra passes one layout makes in all, so that nesting cannot multiply them.
const (
	maxMulticolPasses  = 4
	maxMulticolRetries = 48
)

// layoutMulticol lays out a multi-column container. A container with nested
// multi-column containers cuts its columns, tells each nested one how much
// room its column leaves, and lays out again until the hints settle: the
// nested container then breaks across the outer columns row by row.
func (c *layoutCtx) layoutMulticol(b *Box, boxFrag *Fragment, e *edgeSet, contentW, avail float64, definite bool, dir Direction, top float64) mcResult {
	saved := c.hintGen
	savedPar := c.parFloats
	defer func() { c.parFloats = savedPar }()
	var own []*Box
	pend0 := c.pendLens()
	var res mcResult
	for pass := 0; ; pass++ {
		res = c.layoutMulticolPass(b, boxFrag, e, contentW, avail, definite, dir, top, pass < maxMulticolPasses-1 && c.retries < maxMulticolRetries, &own)
		if !res.retry {
			break
		}
		for i := range pend0 {
			if i < len(c.pend) && len(c.pend[i]) > pend0[i] {
				c.pend[i] = c.pend[i][:pend0[i]]
			}
		}
		c.retries++
		c.p.mcGen++
		c.hintGen = c.p.mcGen
	}
	for _, nb := range own {
		delete(c.hints, nb)
	}
	c.hintGen = saved
	return res
}

// layoutMulticolPass lays out the children of a multi-column container b whose
// content box is contentW wide. Fragments are placed in the content box's
// own coordinates (absX, absY). avail is the block size the container may
// fill (+Inf when unconstrained); definite says the height is specified, so
// the last row fills exactly that.
func (c *layoutCtx) layoutMulticolPass(b *Box, boxFrag *Fragment, e *edgeSet, contentW, avail float64, definite bool, dir Direction, top float64, mayRetry bool, own *[]*Box) mcResult {
	st := b.Style
	hint, hinted := c.hints[b]
	if ps := c.p.paged; !hinted && ps != nil && c.inCols == 0 {
		hint, hinted = ps.hints[b]
	}
	g := multicolGeometry(st, contentW)
	mark := len(c.pieceBoxes)
	oldDist := c.splitDist
	c.splitDist = nil
	defer func() {
		c.splitDist = oldDist
		for _, pb := range c.pieceBoxes[mark:] {
			pb.Style, pb.phys = pb.phys, nil
		}
		c.pieceBoxes = c.pieceBoxes[:mark]
	}()
	var res mcResult
	// Split the children into rows separated by spanners (CSS Multi-column 1
	// section 6.1: a block-level in-flow child with column-span: all).
	type row struct {
		kids    []*Box
		spanner *Box
	}
	var rows []row
	cur := row{}
	budget := maxSpannerScan
	kids := b.Children
	for _, ch := range kids {
		if ch.Style.Display == DisplayNone {
			continue
		}
		if isSpanner(ch) {
			rows = append(rows, cur, row{spanner: ch})
			cur = row{}
			continue
		}
		if budget > 0 && ch.Kind == BoxBlock && hasNestedSpanner(ch, 0, &budget) {
			// A spanner inside plain blocks still spans: the blocks are
			// split around it (CSS Multi-column 1 section 6.1).
			for _, pc := range c.splitAroundSpanners(ch, 0) {
				if isSpanner(pc) {
					rows = append(rows, cur, row{spanner: pc})
					cur = row{}
				} else {
					cur.kids = append(cur.kids, pc)
				}
			}
			continue
		}
		cur.kids = append(cur.kids, ch)
	}
	rows = append(rows, cur)
	lastStrip := -1
	for i, r := range rows {
		if r.spanner == nil && len(r.kids) > 0 {
			lastStrip = i
		}
	}

	// Percentage heights of what the columns hold resolve against the height
	// of the container when it has one (CSS Multi-column 1 section 4).
	pctH, pctDef := 0.0, false
	if definite && !math.IsInf(avail, 1) {
		pctH, pctDef = avail, true
	}
	y := 0.0
	adjacent, adjBot, adjStrut := false, 0.0, marginStrut{}
	segStyle := anonStyle(st, DisplayBlock)
	// With a column height that wraps, rows lie on a grid a row height plus a
	// row gap apart; what follows a spanner starts on the next row it has not
	// reached into (CSS Multi-column 2 section 4).
	period := 0.0
	if st.ColumnHeightSet && st.ColumnHeight > 0 && (st.ColumnWrap == ColumnWrapWrap || st.ColumnWrap == ColumnWrapAuto) {
		period = st.ColumnHeight
		if rg := st.Flex.RowGap; rg.Kind != LengthAuto {
			period += math.Max(0, rg.Resolve(0))
		}
	}
	snap := func(v float64) float64 {
		if period <= 0 || v <= fragEps {
			return v
		}
		return math.Ceil(v/period-1e-9) * period
	}
	spannerSeen, contentSeen := false, false
	// discarded is set once a row of a continue: discard container has
	// overflowed its columns; nothing after that point is shown.
	discarded := false
	for i, r := range rows {
		if discarded {
			break
		}
		// firstH is the room a row that starts below a spanner has left of the
		// column height; the rows after it have the full height.
		firstH := 0.0
		if r.spanner == nil && spannerSeen && len(r.kids) > 0 {
			if next := snap(y); period > 0 && next-y > fragEps {
				rg := period - st.ColumnHeight
				if rest := next - rg - y; rest > fragEps {
					firstH = rest
				}
			}
			if firstH <= 0 {
				y = snap(y)
			}
		}
		if r.spanner != nil {
			in := flowIn{bfc: &bfcState{}, cbX: 0, cbW: contentW, cbH: pctH, cbHDef: pctDef, y: y, dir: dir}
			// margin-trim on the container removes the margin of a spanner at
			// its first or last edge (CSS Box 4 section 3.3).
			if mt := st.MarginTrim.sides(st); mt&(sideTop|sideBottom) != 0 && !st.WritingMode.Vertical() {
				if !contentSeen {
					in.mtrim |= mt & sideTop
				}
				end := true
				for _, later := range rows[i+1:] {
					for _, k := range later.kids {
						end = end && (k.OutOfFlow || k.Style.Display == DisplayNone)
					}
					end = end && later.spanner == nil
				}
				if end {
					in.mtrim |= mt & sideBottom
				}
			}
			contentSeen = true
			if adjacent {
				// The margins of spanners with nothing between them collapse
				// (CSS Multi-column 1 section 6.1).
				in.y, in.strut = adjBot, adjStrut
			}
			before := c.pendLens()
			out := c.layoutBlock(r.spanner, in)
			if period > 0 && in.y > fragEps {
				// With rows of a set height a spanner that does not fit in what
				// is left of the row its content ended in moves to the start of
				// the next row (CSS Multi-column 2 section 4).
				slot := float64(math.Floor(in.y/period+1e-9) * period)
				if in.y-slot > fragEps && out.botY > slot+st.ColumnHeight+fragEps || in.y >= slot+st.ColumnHeight-fragEps {
					for i, n := range before {
						if i < len(c.pend) && len(c.pend[i]) > n {
							c.pend[i] = c.pend[i][:n]
						}
					}
					in.y = slot + period
					out = c.layoutBlock(r.spanner, in)
				}
			}
			spannerSeen = true
			adjacent, adjBot, adjStrut = true, out.botY, out.endStrut
			out.frag.absX, out.frag.absY = out.x, out.topY
			res.kids = append(res.kids, out.frag)
			res.any = true
			if c.inCols > 0 {
				// What a spanner of a container inside columns holds breaks
				// across the outer columns like any block (CSS Multi-column 1
				// section 8).
				boxFrag.pagedRows = true
			}
			y = out.botY + out.endStrut.sum()
			tail := true
			for _, later := range rows[i+1:] {
				for _, k := range later.kids {
					tail = tail && (k.OutOfFlow || k.Style.Display == DisplayNone)
				}
				tail = tail && later.spanner == nil
			}
			if tail {
				// A spanner that ends the container has its bottom margin
				// collapse through the end of the container (observed in
				// browsers).
				y = out.botY
			}
			continue
		}
		if len(r.kids) == 0 {
			continue
		}
		// A segment between two spanners, however short, keeps their margins
		// apart.
		adjacent = false
		contentSeen = true
		for _, k := range r.kids {
			if d := c.splitDist[k]; d != nil && d.last {
				// The last piece takes what the others left of the height.
				rem := math.Max(d.share.total-d.share.used, 0)
				k.Style.Height, k.Style.MinHeight = PxLength(rem), Length{Kind: LengthAuto}
				if k.phys != nil {
					k.phys.Height, k.phys.MinHeight = k.Style.Height, k.Style.MinHeight
				}
			}
		}
		seg := &Box{Kind: BoxBlock, Anonymous: true, Style: segStyle, Children: r.kids, built: true}
		before := c.pendLens()
		c.inCols++
		out := c.layoutBlock(seg, flowIn{bfc: &bfcState{}, cbX: 0, cbW: g.w, cbH: pctH, cbHDef: pctDef, hasFixedW: true, fixedW: g.w, dir: dir, forceNewBFC: true})
		c.inCols--
		root := out.frag
		if len(c.splitDist) > 0 {
			for _, f := range root.Children {
				if d := c.splitDist[f.Box]; d != nil && f.Box != nil {
					d.share.used += math.Max(f.H-resolveEdges(f.Box.Style, g.w).bpV(), 0)
				}
			}
		}
		if len(root.Children) == 0 && !hasAbsEntries(c, before) || root.H <= 0 && !hasAbsEntries(c, before) && flowReach(root, c.lim.MaxBoxDepth) <= 0 && !new(colSpace).hasAbs(root, c.lim.MaxBoxDepth) && !hasPaintedExtent(root, c.lim.MaxBoxDepth) {
			continue
		}
		if i == lastStrip && definite && st.ColumnFill == ColumnFillAuto && !math.IsInf(avail, 1) && c.inCols == 0 {
			c.parallelFlows(root, math.Max(avail-y, 0))
		}
		fr := CollectBreaks(root, FragmentColumns, c.lim.MaxBoxDepth)
		fr.parSkip = c.parFloats
		fr.collectFloats(root, c.lim.MaxBoxDepth)
		if c.inCols > 0 {
			// Columns inside columns have fragmentainers of differing sizes, which
			// the repeated table sections do not follow.
			kept := fr.repeats[:0]
			for _, r := range fr.repeats {
				if !r.table {
					kept = append(kept, r)
				}
			}
			fr.repeats = kept
		}
		if r := subtreeReach(root, c.lim.MaxBoxDepth); r > fr.length+fragEps && i == lastStrip {
			boxFrag.overReach = y + r
		}
		// The in-flow content of a box with a set height runs on past its end,
		// into the columns that follow, overflow columns included (CSS
		// Fragmentation 3 section 4.1: fragmentation continues until the
		// content is laid out).
		spannerBelow := false
		for _, later := range rows[i+1:] {
			spannerBelow = spannerBelow || later.spanner != nil
		}
		reach := flowReachAbs(root, c.lim.MaxBoxDepth, !definite || spannerBelow)
		if reach <= 0 {
			// With no in-flow extent the positioned boxes are all there is to size
			// the columns by.
			reach = flowReach(root, c.lim.MaxBoxDepth)
		}
		if reach > fr.length {
			fr.length = reach
		}
		// The margin below the last child sits at the end of the last column,
		// where a margin next to a fragmentainer edge is truncated (CSS
		// Fragmentation 3 section 5.2; observed in browsers), so it does not
		// count toward the height the columns balance to.
		bottom := 0.0
		for _, ch := range root.Children {
			v := ch.Y + ch.H
			if ch.Box != nil && ch.Box.Style.Float != FloatNone {
				// A float's margin is not a margin of the flow and keeps
				// its room at the column end.
				v += resolveEdges(ch.Box.Style, g.w).mb
			}
			bottom = math.Max(bottom, v)
		}
		if trail := root.H - bottom; trail > 0 && bottom > 0 && trail < fr.length {
			fr.length -= trail
			fr.trail = trail
		}
		if len(fr.par) > 0 && fr.length > fr.flowEnd+fragEps {
			// Floats that flow apart from the content take no room in its columns.
			fr.length = fr.flowEnd
		}
		final := i == lastStrip
		limit := math.Inf(1)
		if final || definite {
			// Columns before a spanner are no taller than the container's
			// height leaves room for; what does not fit makes more columns
			// (CSS Multi-column 1 section 7).
			limit = math.Max(avail-y, 0)
		}
		var h float64
		spanAfter := false
		for _, later := range rows[i+1:] {
			spanAfter = spanAfter || later.spanner != nil
		}
		if final && st.ColumnFill == ColumnFillAuto && !spanAfter {
			// Columns before a spanner balance whatever column-fill says
			// (CSS Multi-column 1 section 7.1).
			if definite {
				h = limit
			} else {
				cuts := fr.Slice(func(int) float64 { return math.Inf(1) }, 1<<20)
				for _, ct := range cuts {
					h = math.Max(h, ct.End-ct.Start)
				}
				h = math.Min(h, limit)
			}
		} else {
			fr.balanced = true
			h = fr.Balance(g.n, limit)

		}
		if h < 1 {
			h = math.Min(math.Max(root.H, 0), limit)
		}
		var rowGap, lastH float64
		breakRows := false
		wrapRows := false
		// rowsFixed: this strip lays out in rows of the set column height. The
		// last strip always does; one before a spanner does when the rows wrap
		// (CSS Multi-column 2 section 4).
		rowsFixed := final || period > 0
		if rowsFixed && st.ColumnHeightSet {
			// column-height gives every row its height, wherever the
			// container's own height ends (CSS Multi-column 2 section 3).
			h = st.ColumnHeight
		}
		if !(rowsFixed && st.ColumnHeightSet && (st.ColumnWrap == ColumnWrapWrap || st.ColumnWrap == ColumnWrapAuto)) {
			firstH = 0
		}
		if period > 0 && (st.ColumnFill != ColumnFillAuto || !final) && firstH == 0 && !st.WritingMode.Vertical() {
			// A strip that fits one row balances its columns inside the row;
			// the row keeps its height only as the place the next row, or a
			// spanner that does not fit below the content, starts from.
			if one := fr.Slice(func(int) float64 { return st.ColumnHeight }, g.n+1); len(one) <= g.n {
				if hb := fr.Balance(g.n, st.ColumnHeight); hb >= 1 && hb < h-fragEps {
					h = hb
				}
			}
		}
		colHeight := func(k int) float64 {
			if firstH > 0 && k < g.n {
				return firstH
			}
			return h
		}
		var cuts []Cut
		var fr2 *Fragmenter
		var trimTop, trimBottom []float64
		var tlines []colTrimLine
		if final && !spanAfter && definite && st.ColumnFill == ColumnFillAuto && c.inCols == 0 && !hinted && firstH == 0 && !st.ColumnHeightSet && !math.IsInf(h, 1) && !st.WritingMode.Vertical() {
			tlines = c.trimLines(root, st)
		}
		if len(tlines) > 0 {
			cuts, trimTop, trimBottom = c.sliceTrimmed(fr, tlines, h, maxColumns)
			fr2 = fr
		} else {
			cuts, fr2 = fr.SliceConsumed(colHeight, maxColumns)
		}
		if fr2 != fr {
			// Boxes with a set height that a break cut early left less of it
			// for the columns after.
			fr, root = fr2, fr2.root
		}
		perRow := len(cuts) // columns on one row; one row unless the page makes more
		rowH := []float64{colHeight(0)}
		if rowsFixed && (final && (st.ColumnWrap == ColumnWrapWrap || st.ColumnWrap == ColumnWrapAuto && st.ColumnHeightSet) || period > 0) {
			// Rows of g.n columns, a row gap apart (CSS Multi-column 2
			// section 4).
			if rg := st.Flex.RowGap; rg.Kind != LengthAuto {
				rowGap = math.Max(0, rg.Resolve(0))
			}
			if !st.ColumnHeightSet && math.IsInf(avail, 1) {
				// No height constrains the rows, so forced breaks alone make
				// them, each as tall as its tallest column.
				if forced := fr.Slice(func(int) float64 { return math.Inf(1) }, maxColumns); len(forced) > g.n {
					cuts = forced
				}
			}
			if len(cuts) > g.n {
				wrapRows = true
				perRow = g.n
				if (st.ColumnFill != ColumnFillAuto || !final) && !math.IsInf(h, 1) && len(cuts) < maxColumns {
					// The last row balances its columns like a container of
					// its own (CSS Multi-column 2 section 4).
					k := (len(cuts) - 1) / perRow * perRow
					if k > 0 && !(st.ColumnHeightSet && cuts[k-1].Forced) {
						// A row that a forced break starts keeps the column it
						// starts; only a row the content ran into balances.
						if lh := fr.balanceFrom(cuts[k].Start, perRow, h, false); lh < h-fragEps {
							if rest := fr.sliceFrom(cuts[k].Start, func(int) float64 { return lh }, perRow+1); len(rest) <= perRow {
								lastH = lh
								cuts = append(cuts[:k:k], rest...)
							}
						}
					}
				}
				rowH = rowH[:0]
				for k := 0; k < len(cuts); k += perRow {
					rh := colHeight(k)
					if lastH > 0 && k+perRow >= len(cuts) {
						rh = lastH
					}
					if !st.ColumnHeightSet {
						rh = 0
						for _, ct := range cuts[k:min(k+perRow, len(cuts))] {
							rh = math.Max(rh, ct.End-ct.Start)
						}
					}
					rowH = append(rowH, rh)
				}
			}
		}
		pagedCols := final && !wrapRows && c.pagedColumns(b, len(rows), definite, avail)
		if pagedCols {
			if ps := c.p.paged; ps.columns == nil {
				ps.columns = map[*Box]bool{b: true}
			} else {
				ps.columns[b] = true
			}
		}
		if pagedCols && !hinted {
			if rc, rh, ok := c.pageRows(fr, g.n, top+y, h, len(cuts)); ok {
				cuts, rowH, perRow = rc, rh, g.n
				breakRows = true
			}
		}
		if hinted && final && !wrapRows && (c.inCols > 0 || pagedCols) {
			// A nested container fills the room its outer column leaves and
			// carries on in the columns after it (CSS Multi-column 1 section
			// 8; CSS Fragmentation 3 section 4).
			before := y
			first := hint.first - before
			if before > 0 {
				if first < 1 {
					first = hint.rest - math.Mod(before-hint.first, math.Max(hint.rest, 1))
				}
			}
			total := math.Inf(1)
			if definite {
				total = math.Max(avail-y, 0)
			}
			if rc, rh, ok := c.fragRows(fr, g.n, first, hint.rest, total, st.ColumnFill == ColumnFillAuto, h, len(cuts), !avoidsBreakBefore(b)); ok {
				cuts, rowH, perRow = rc, rh, g.n
				breakRows = true
				if len(rh) > 1 && rh[0] == 0 && !hint.push {
					hint.push = true
					c.hints[b] = hint
				}
			}
		}
		if wrapRows {
			breakRows = true
		}
		heightOf := func(k int) float64 { return rowH[min(k/perRow, len(rowH)-1)] }
		if mayRetry && c.nestedHints(root, cuts, heightOf, own) {
			res.retry = true
			return res
		}
		var moved map[*Box]float64
		if final && !fr.balanced && !breakRows && !wrapRows && c.inCols == 0 {
			// A float that a column end pushed to the next column while content
			// after it carries on in the column it was in flows in parallel with
			// that content: the content is laid out as if the float were not
			// there, and the float starts the next column (CSS Fragmentation 3
			// section 3.2).
			if mayRetry {
				var add []floatSpan
				for k := 0; k+1 < len(cuts); k++ {
					if !cuts[k].Pushed {
						continue
					}
					// Floats that start the same column go together: if the content
					// after them has to clear one, none flows apart.
					// The floats that follow in the column they are pushed to stay
					// behind the first: a float is never placed above an earlier one
					// (CSS 2.2 section 9.5.1 rule 5).
					var group []floatSpan
					ok := true
					for _, f := range fr.floats {
						if f.box == nil || f.top < cuts[k].End-fragEps || f.top >= cuts[k].End+heightOf(k+1)-fragEps && math.Abs(f.top-cuts[k].End) >= fragEps {
							continue
						}
						if len(group) > 0 {
							f.anchor = group[0].box
						} else {
							f.anchor = f.box
						}
						group = append(group, f)
						ok = ok && !f.held && fr.flowEnd > f.top+fragEps && c.parFloats[f.box] == nil && !clearsAfter(fr.clearTops, f.top, f.box.Style.Float)
					}
					if ok {
						add = append(add, group...)
					}
				}
				if len(add) > 0 {
					m := make(map[*Box]*Box, len(c.parFloats)+len(add))
					for k, a := range c.parFloats {
						m[k] = a
					}
					for _, k := range add {
						m[k.box] = k.anchor
					}
					c.parFloats = m
					res.retry = true
					return res
				}
			}
			for _, pf := range fr.par {
				// The floats of a group keep their offsets from its first float,
				// which starts the column.
				at, off := pf.top, 0.0
				for _, a := range fr.par {
					if a.box == pf.anchor {
						at, off = a.top, pf.top-a.top
						break
					}
				}
				j := 0
				for k := range cuts {
					if cuts[k].Start <= at+fragEps {
						j = k
					}
				}
				if j+1 == len(cuts) && len(cuts) < maxColumns {
					// The column the float starts begins where the flow ends.
					end := math.Max(cuts[len(cuts)-1].End, fr.flowEnd)
					cuts[len(cuts)-1].End = end
					cuts = append(cuts, Cut{Start: end, End: end})
					perRow = len(cuts)
				}
				if j+1 < len(cuts) {
					if moved == nil {
						moved = make(map[*Box]float64)
					}
					moved[pf.box] = cuts[j+1].Start + off
				}
			}
		}
		if !breakRows && !wrapRows && len(cuts) < maxColumns {
			// Absolutely positioned boxes placed past the last column make
			// columns of their own (CSS Multi-column 1 section 5.1).
			cs := newColSpace(cuts, heightOf)
			if r := absReach(root, cs, c.lim.MaxBoxDepth); r > cs.base[len(cuts)]+fragEps {
				// These columns hold no in-flow content, so they start well past the
				// end of the strip.
				end := math.Max(cuts[len(cuts)-1].End, fr.length) + 1e6
				for len(cuts) < maxColumns && r > cs.base[len(cuts)]+fragEps {
					cs.base = append(cs.base, cs.base[len(cuts)]+math.Max(h, 1))
					cuts = append(cuts, Cut{Start: end, End: end})
				}
				perRow = len(cuts)
			}
		}
		pieces := applyCutsMoved(root, cuts, heightOf, c.lim.MaxBoxDepth, definite || hinted || st.ColumnFill == ColumnFillAuto && final, moved)
		if len(trimTop) == len(cuts) && !breakRows && !wrapRows {
			for k := range cuts {
				trimColumn(pieces[k], trimTop[k], trimBottom[k], c.lim.MaxBoxDepth)
			}
		}
		rowTop := make([]float64, len(rowH))
		yy := y
		for i := range rowH {
			rowTop[i] = yy
			yy += rowH[i] + rowGap
		}
		space := newColSpace(cuts, heightOf)
		space.shifts = fr.shifts
		c.retargetPending(before, root, boxFrag, cuts, g, e, contentW, rowTop, perRow, h, dir, space)
		if root.hasBase {
			// Lines placed straight in the container have no box of their
			// own in a column to carry their baseline: it follows from where
			// the strip is cut.
			mapBase := func(v float64) float64 {
				k := 0
				for j := range cuts {
					if cuts[j].Start <= v+fragEps {
						k = j
					}
				}
				return rowTop[k/perRow] + v - cuts[k].Start
			}
			if !res.hasBase {
				res.base0 = mapBase(root.baseline)
			}
			res.hasBase, res.base1 = true, mapBase(root.lastBase)
		}
		if st.Continue == ContinueDiscard && !definite && !breakRows && !wrapRows && len(cuts) > g.n && len(rowH) > 0 {
			// Without a height of its own the container ends where the columns
			// that stay do, not where the discarded content would have gone.
			kept := 0.0
			for k := 0; k < g.n; k++ {
				for _, pc := range pieces[k] {
					kept = math.Max(kept, pc.Y+pc.H)
				}
			}
			if last := len(rowH) - 1; kept > 0 && kept < rowH[last] {
				rowH[last] = kept
			}
		}
		for k := range cuts {
			if st.Continue == ContinueDiscard && !breakRows && !wrapRows && k >= g.n {
				// Content that would make overflow columns is discarded, and so
				// is everything after it (CSS Overflow 4 section 5.3: continue:
				// discard).
				discarded = true
				break
			}
			ch := heightOf(k)
			col := &Fragment{Kind: FragColumn, Box: b, Node: NoNode, W: g.w, H: ch}
			col.Children = pieces[k]
			for _, ch := range col.Children {
				ch.parent = col
			}
			off := round64(float64(k%perRow) * g.stride)
			if dir == DirectionRTL {
				col.absX = contentW - g.w - off
			} else {
				col.absX = off
			}
			col.absY = rowTop[k/perRow]
			col.contW, col.contH = g.w, ch
			col.rowBreak = breakRows && k > 0 && k%perRow == 0
			res.kids = append(res.kids, col)
		}
		if len(rowH) > 1 || hinted {
			boxFrag.pagedRows = true
			// Rows that column-wrap makes in a container inside columns are
			// breakable between rows, not page ends: they stay together while
			// the outer column has room.
			boxFrag.softRows = wrapRows && c.inCols > 0 && !hint.hardRows
		}
		res.any = true
		y = rowTop[len(rowTop)-1] + rowH[len(rowH)-1]
		if final && period > 0 && (firstH == 0 || len(rowH) > 1) {
			// The last row of the container keeps the set column height as
			// empty space after its balanced content (CSS Multi-column 2
			// section 4).
			y = math.Max(y, rowTop[len(rowTop)-1]+st.ColumnHeight)
		}
	}
	res.height = y
	return res
}

// pendLens records how many absolutely positioned boxes wait in each open
// containing block's list.
func (c *layoutCtx) pendLens() []int {
	l := make([]int, len(c.pend))
	for i := range c.pend {
		l[i] = len(c.pend[i])
	}
	return l
}

func hasAbsEntries(c *layoutCtx, before []int) bool {
	for i := range c.pend {
		if i < len(before) && len(c.pend[i]) > before[i] {
			return true
		}
	}
	return false
}

// retargetPending moves the absolutely positioned boxes the strip left
// waiting for a containing block outside the container onto the container:
// their static position becomes the place in the column their strip offset
// falls in.
func (c *layoutCtx) retargetPending(before []int, root, holder *Fragment, cuts []Cut, g colGeom, e *edgeSet, contentW float64, rowTop []float64, perRow int, colH float64, dir Direction, cs *colSpace) {
	for li := range c.pend {
		if li >= len(before) {
			continue
		}
		list := c.pend[li]
		for k := before[li]; k < len(list); k++ {
			pd := &list[k]
			hx, hy := fragOffsetWithin(pd.holder, root)
			sx, sy := hx+pd.relX, hy+pd.relY
			if len(cs.shifts) > 0 && staticBlockPos(pd.box.Style) {
				// A box left where it would be in the flow moves up with the content
				// that a break let a box with a set size give back.
				for _, sh := range cs.shifts {
					if sy > sh.at+fragEps {
						sy -= sh.d
					}
				}
			}
			if h := pd.box.Style.Height; pd.sy.set && h.Kind == LengthPx && pd.box.Style.BoxSizing == BoxSizingContent {
				// A box a flex container aligns at the end of its main axis has
				// its static position where that puts it, which decides the
				// column it stands in.
				sy += pd.sy.offset(h.Px + resolveEdges(pd.box.Style, g.w).bpV())
				pd.sy = staticAlign{}
			}
			if g := pd.grid; g != nil && !g.flow && !g.yDone && !g.area.hasY0 && !g.area.hasY1 && pd.holder != nil && pd.holder.Box != nil &&
				pd.holder.Box.Style.IsGridContainer() && !pd.holder.Box.Style.WritingMode.Vertical() && !c.frame.Vertical() {
				// A box a grid container aligns inside its content box has its static
				// position where that puts it along the whole container, which
				// decides the column it stands in (CSS Grid 2 section 9.4).
				ng := *g
				bs := pd.box.Style
				if h := bs.Height; h.Kind == LengthPx && bs.BoxSizing == BoxSizingContent {
					free := pd.holder.contH - h.Px - resolveEdges(bs, pd.holder.contW).bpV()
					sy += alignShift(g.sy, free, false, false, false)
					ng.yDone = true
				}
				if w := bs.Width; w.Kind == LengthPx && bs.BoxSizing == BoxSizingContent && dir != DirectionRTL {
					free := pd.holder.contW - w.Px - resolveEdges(bs, pd.holder.contW).bpH()
					sx += alignShift(g.sx, free, false, false, true)
					ng.xDone = true
				}
				pd.grid = &ng
			}
			if ay, ok := c.absColumnPos(pd, root, cs); ok {
				// The static position lies inside an absolutely positioned box,
				// which the columns fragment by column-space offsets, not by
				// where the strip has it (CSS Position 3 section 3.1).
				k := 0
				for k+1 < len(cs.cuts) && cs.base[k+1] <= ay.y+fragEps {
					k++
				}
				if ay.atEnd && k > 0 && cs.base[k] >= ay.y-fragEps {
					k--
				}
				off := round64(float64(k%perRow) * g.stride)
				colX := off
				if dir == DirectionRTL {
					colX = contentW - g.w - off
				}
				pd.relX = colX + sx + e.bl + e.pl
				pd.relY = rowTop[k/perRow] + (ay.y - cs.base[k]) + e.bt + e.pt
				pd.holder = holder
				continue
			}
			ci := 0
			for j := range cuts {
				if sy >= cuts[j].Start-fragEps {
					ci = j
				}
			}
			if ci > 0 && sy < cuts[ci].Start+fragEps && cuts[ci-1].End-cuts[ci-1].Start < colH-fragEps {
				// A box whose static position is a break that ended its
				// column early stays at the end of that column: only what
				// follows moves on (CSS Fragmentation 3 section 4.4).
				ci--
			}
			off := round64(float64(ci%perRow) * g.stride)
			colX := off
			if dir == DirectionRTL {
				colX = contentW - g.w - off
			}
			pd.relX = colX + sx + e.bl + e.pl
			pd.relY = rowTop[ci/perRow] + (sy - cuts[ci].Start) + e.bt + e.pt
			pd.holder = holder
		}
	}
}

// absColumnY is a static position in the column space; atEnd says it was
// clamped to where the absolutely positioned box ends.
type absColumnY struct {
	y     float64
	atEnd bool
}

// absColumnPos finds the column-space offset of a pending box's static
// position when an absolutely positioned box lies between the strip's root
// and the position's holder. Such a box is placed in the column space, and
// its static position is the same point of it, clamped to where the box's
// last fragment ends (CSS Position 3 section 3.1; CSS Fragmentation 3
// section 4.1). ok is false when no such box is above the holder.
func (c *layoutCtx) absColumnPos(pd *pendingPos, root *Fragment, cs *colSpace) (res absColumnY, ok bool) {
	var chain []*Fragment
	for cur := pd.holder; cur != nil && cur != root; cur = cur.parent {
		if len(chain) > c.lim.MaxBoxDepth {
			return res, false
		}
		chain = append(chain, cur)
	}
	top, parentH, inAbs, end := 0.0, root.H, false, 0.0
	for i := len(chain) - 1; i >= 0; i-- {
		a := chain[i]
		if a.Kind == FragBox && a.Box != nil && absLike(a.Box.Style) {
			at, e := absSpan(a, parentH, top, cs, inAbs)
			top, end, inAbs = at, e, true
		} else {
			top += a.Y
		}
		parentH = a.H
	}
	if !inAbs {
		return res, false
	}
	res.y = top + pd.relY
	if res.y >= end-fragEps {
		res.y, res.atEnd = end, true
	}
	return res, true
}

// pagedColumns reports whether a multi-column container lays its columns out
// as rows of the page: in paged media, in a flow of plain blocks, with an
// automatic height and no column spanner (CSS Multi-column 1 section 9: in
// paged media, columns that overflow the page continue on the next one).
func (c *layoutCtx) pagedColumns(b *Box, rowGroups int, definite bool, avail float64) bool {
	if c.p.paged == nil || c.inCols > 0 || rowGroups != 1 || definite || !math.IsInf(avail, 1) || c.vh < 1 {
		return false
	}
	for a, depth := b.Parent, 0; a != nil; a, depth = a.Parent, depth+1 {
		if depth > 256 {
			return false
		}
		st := a.Style
		if a.Kind != BoxBlock || a.Atomic || a.OutOfFlow || st.Display != DisplayBlock && st.Display != DisplayFlowRoot && st.Display != DisplayListItem ||
			st.isMulticol() || st.Contain&ContainSize != 0 {
			return false
		}
		if st.OverflowX != OverflowVisible && st.OverflowX != OverflowClip && st.OverflowX != OverflowHidden ||
			st.OverflowY != OverflowVisible && st.OverflowY != OverflowClip && st.OverflowY != OverflowHidden {
			return false
		}
	}
	return true
}

// pageRows cuts the columns of a container into rows that follow the pages:
// every row but the last fills what is left of its page and the last is
// balanced (CSS Multi-column 1 section 7 and 9). top is where the content
// starts in the flow, from which the room left on the first page follows.
// ok is false when the columns fit the first page as one row.
func (c *layoutCtx) pageRows(fr *Fragmenter, n int, top, balanced float64, cols int) (cuts []Cut, heights []float64, ok bool) {
	room := c.vh - math.Mod(math.Max(top, 0), c.vh)
	if room < 1 {
		room = c.vh
	}
	return c.fragRows(fr, n, room, c.vh, math.Inf(1), false, balanced, cols, false)
}

// fragRows cuts the columns of a container into rows, one per fragmentainer
// of the flow around it: the first row has room block size, the following
// ones rest, every row but the last is filled, and the last is balanced
// (or, with fillAuto, as tall as its tallest column). total bounds the sum of
// the rows, +Inf when the container's height is automatic; past it the
// columns overflow sideways. balanced is the height the columns come to
// without rows and cols their number; ok is false when they fit the first
// room as one row.
func (c *layoutCtx) fragRows(fr *Fragmenter, n int, room, rest, total float64, fillAuto bool, balanced float64, cols int, mayPush bool) (cuts []Cut, heights []float64, ok bool) {
	if cols <= n && balanced <= room+fragEps && !(fillAuto && math.IsInf(total, 1) && fr.length > room+fragEps) {
		// Filled in order, content of a container with no height of its own
		// that is longer than the room runs into the next column even when
		// balancing would have fitted it in the first row.
		return nil, nil, false
	}
	start, consumed := 0.0, 0.0
	limit := maxFragmentainers/n - 1
	for len(heights) < limit {
		if mayPush && len(heights) == 0 && room < rest-fragEps && room < total-fragEps {
			// Content that cannot break and does not fit what the first
			// fragmentainer has left starts the next one instead, where it
			// fits (CSS Fragmentation 3 section 4.4: avoid overflowing a
			// fragmentainer when the next has room).
			first := fr.sliceFrom(0, func(int) float64 { return room }, 2)
			if len(first) >= 1 && (first[0].Overflow || first[0].Level >= BreakLevelAvoid) && first[0].End-first[0].Start <= rest+fragEps {
				for range n {
					cuts = append(cuts, Cut{})
				}
				heights = append(heights, 0)
				room = rest
			}
		}
		rh := math.Min(room, total-consumed)
		last := total-consumed <= room+fragEps
		all := fr.sliceFrom(start, func(int) float64 { return rh }, n+1)
		// A column that would start with content that cannot break and sticks
		// out of the row, but fits the rows that follow, leaves the rest of the
		// row empty and starts the next one (CSS Fragmentation 3 section 4.4).
		if mayPush && rest > rh+fragEps {
			moved := false
			for j := 1; j < n && j < len(all); j++ {
				// The piece that cannot break runs through every cut whose end
				// broke it against its break rules.
				k := j
				for k+1 < len(all) && (all[k].Overflow || all[k].Level >= BreakLevelAvoid) {
					k++
				}
				if k > j && !all[j-1].Forced && all[k].End-all[j].Start <= rest+fragEps {
					cuts = append(cuts, all[:j]...)
					for k := j; k < n; k++ {
						cuts = append(cuts, Cut{Start: all[j].Start, End: all[j].Start})
					}
					heights = append(heights, rh)
					start = all[j].Start
					consumed += rh
					room = rest
					moved = true
					break
				}
			}
			if moved {
				continue
			}
		}
		if len(all) <= n || last && len(heights) > 0 {
			var h float64
			switch {
			case !math.IsInf(total, 1) && fillAuto:
				h = rh
			case fillAuto:
				for _, ct := range all[:min(len(all), n)] {
					h = math.Max(h, ct.End-ct.Start)
				}
				// A column that ended where its room did, not where the content
				// ran out, is as tall as the room.
				if len(all) > 1 {
					full := true
					for _, ct := range all[:len(all)-1] {
						full = full && !ct.Forced
					}
					if full {
						h = rh
					}
				}
			default:
				h = fr.balanceFrom(start, n, rh, true)
			}
			if h < 1 {
				h = math.Min(rh, math.Max(fr.length-start, 1))
			}
			all = fr.sliceFrom(start, func(int) float64 { return h }, n)
			cuts = append(cuts, all...)
			heights = append(heights, h)
			return cuts, heights, true
		}
		cuts = append(cuts, all[:n]...)
		heights = append(heights, rh)
		start = all[n].Start
		consumed += rh
		room = rest
	}
	return cuts, heights, true
}

// nestedHints finds the multi-column containers directly in the strip root
// and tells each the room its outer column leaves, from the cuts of this
// pass (CSS Multi-column 1 section 8). It reports whether a container now
// needs to lay out again: one that does not fit that room, or whose room
// changed.
func (c *layoutCtx) nestedHints(root *Fragment, cuts []Cut, heightOf func(int) float64, own *[]*Box) bool {
	changed := false
	var stack []*Fragment
	stack = append(stack, root)
	budget := maxNestedScan
	for len(stack) > 0 && budget > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range f.Children {
			budget--
			if ch.Kind != FragBox || ch.Box == nil {
				continue
			}
			if multicolApplies(ch.Box) {
				if c.hintFor(ch, root, cuts, heightOf, own) {
					changed = true
				}
				continue
			}
			stack = append(stack, ch)
		}
	}
	return changed
}

// maxNestedScan bounds the fragments looked at for nested containers.
const maxNestedScan = 1 << 16

// hintFor sets the hint of one nested container and reports whether it
// calls for another pass.
func (c *layoutCtx) hintFor(n, root *Fragment, cuts []Cut, heightOf func(int) float64, own *[]*Box) bool {
	h, ok := roomFor(n, root, cuts, heightOf, c.hints[n.Box])
	if !ok {
		return false
	}
	old, had := c.hints[n.Box]
	if had && h == old {
		return false
	}
	if c.hints == nil {
		c.hints = map[*Box]mcHint{}
	}
	if !had {
		*own = append(*own, n.Box)
	}
	c.hints[n.Box] = h
	return true
}

// roomFor works out the room the cuts of root leave the multi-column
// container n: where its content top falls in the fragmentainers, and how
// much of the one it starts in remains (CSS Multi-column 1 section 8).
// A container that fits where it is needs no hint (ok is false), unless it
// already breaks across them, when the hint it has is kept up to date.
func roomFor(n, root *Fragment, cuts []Cut, heightOf func(int) float64, old mcHint) (h mcHint, ok bool) {
	y := 0.0
	cur := n
	for ; cur != nil && cur != root; cur = cur.parent {
		y += cur.Y
	}
	if cur != root || len(cuts) == 0 {
		return h, false
	}
	ny := y + n.padT
	j := 0
	for k := range cuts {
		if cuts[k].Start <= ny+fragEps {
			j = k
		}
	}
	if old.push && j > 0 && math.Abs(cuts[j].Start-ny) <= fragEps && cuts[j-1].Forced {
		return old, true
	}
	if j > 0 && math.Abs(cuts[j].Start-ny) <= fragEps && !cuts[j-1].Forced &&
		cuts[j-1].End <= ny+fragEps && cuts[j-1].End+fragEps < cuts[j-1].Start+heightOf(j-1) {
		// The container did not fit the room left in the column before and
		// was moved whole to the next one.
		j--
	}
	end := cuts[j].Start + heightOf(j)
	first := end - ny
	rest := heightOf(min(j+1, len(cuts)-1))
	if first < 1 || rest < 1 {
		return h, false
	}
	if (!n.pagedRows || n.softRows) && y+n.H <= end+fragEps && (n.overReach == 0 || ny+n.overReach <= end+fragEps) {
		// It fits where it is.
		return h, false
	}
	if old.first != 0 && math.Abs(old.first-first) < 0.01 && math.Abs(old.rest-rest) < 0.01 {
		return old, true
	}
	return mcHint{first: first, rest: rest, hardRows: n.softRows || old.hardRows}, true
}

// flowReach is how far the content of a strip extends below its top edge,
// overflow of boxes with a set height included. A box with no extent of its
// own and nothing visible below it reaches nowhere, so an empty positioned
// box sitting far below does not make columns of its own.
func flowReach(f *Fragment, maxDepth int) float64 { return flowReachAbs(f, maxDepth, true) }

// flowReachAbs is flowReach with the absolutely positioned boxes counted only
// when withAbs is set. Such a box carries on in the columns after the flow's
// own end on its own account (CSS Position 3 section 3.1 in a fragmented
// context), so it gives the flow no break of its own.
func flowReachAbs(f *Fragment, maxDepth int, withAbs bool) float64 {
	r := math.Max(f.H, 0)
	if maxDepth <= 0 || f.Box != nil && f.Box.Style.OverflowY != OverflowVisible {
		return r
	}
	for _, c := range f.Children {
		if c.Kind != FragBox && c.Kind != FragLine || c.Box != nil && (c.Box.Style.Position == PositionFixed || !withAbs && c.Box.Style.Position == PositionAbsolute) {
			continue
		}
		if cr := flowReachAbs(c, maxDepth-1, withAbs); cr > 0 {
			r = math.Max(r, c.Y+cr)
		}
	}
	return r
}

// avoidsBreakBefore reports whether the box asks that no column break fall
// before it, by its own break-before or the break-after of the sibling above
// (CSS Fragmentation 3 section 3.1).
func avoidsBreakBefore(b *Box) bool {
	if isAvoidBreak(b.Style.BreakBefore, FragmentColumns) {
		return true
	}
	if p := b.Parent; p != nil {
		var prev *Box
		for _, ch := range p.Children {
			if ch == b {
				break
			}
			if ch.Style.Display != DisplayNone {
				prev = ch
			}
		}
		return prev != nil && isAvoidBreak(prev.Style.BreakAfter, FragmentColumns)
	}
	return false
}

// clearsAfter reports whether a box that clears the side of a float starts at
// or below y: it has to be placed below that float, which a float flowing apart
// from the content would not give it.
func clearsAfter(tops []clearAt, y float64, side Float) bool {
	for _, t := range tops {
		if t.top >= y-fragEps && (t.clear == ClearBoth || t.clear == ClearLeft && side == FloatLeft || t.clear == ClearRight && side == FloatRight) {
			return true
		}
	}
	return false
}
