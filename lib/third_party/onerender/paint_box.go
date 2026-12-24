package onerender

import (
	"errors"
	"math"
	"sort"
)

// boxGeom is the geometry of a painted box: the border, padding and content
// boxes snapped to device pixels, and the radii of each edge.
type boxGeom struct {
	bb, pb, cb Rect
	rb, rp, rc Radii
	bw         [4]float64
	pad        [4]float64
	// collapsed is set for a box whose borders a collapsing table paints
	// through its cells: the table, its rows, groups and columns.
	collapsed bool
	// frag and fx, fy are the box's fragment and border-box origin, for
	// background-clip: text.
	frag   *Fragment
	fx, fy float64
	// loc is the area background-attachment: local positions against: the
	// padding box grown to the scrollable overflow and moved with the scroll
	// offset; valid when hasLoc.
	loc    Rect
	hasLoc bool
	// shp is the shaped outline of a box with border-shape or corner-shape,
	// nil for a plain box.
	shp *shapeGeom
	// cut is set for a box cut by a column or page that slices its
	// decoration: the edge at the cut (start, end) paints no shadow.
	cutStart, cutEnd     bool
	blockStart, blockEnd Edge
}

// collapsedBorders reports whether a table, row group, row or column box
// belongs to a table that collapses borders.
func collapsedBorders(b *Box) bool {
	switch b.Style.Display {
	case DisplayTable:
		return b.collapsedTable
	case DisplayTableRowGroup, DisplayTableHeaderGroup, DisplayTableFooterGroup, DisplayTableRow, DisplayTableColumn, DisplayTableColumnGroup:
		for p, n := b.Parent, 0; p != nil && n < 4; p, n = p.Parent, n+1 {
			if p.Style != nil && p.Style.Display == DisplayTable {
				return p.collapsedTable
			}
		}
	}
	return false
}

// shrinkRadii returns the radii of the inner edge of a ring whose sides are
// t, rt, b and l wide (CSS Backgrounds 3 section 5.2).
func shrinkRadii(r Radii, t, rt, b, l float64) Radii {
	var o Radii
	hx := [4]float64{l, rt, rt, l}
	vy := [4]float64{t, t, b, b}
	for i := 0; i < 4; i++ {
		rx, ry := r[2*i]-hx[i], r[2*i+1]-vy[i]
		if rx > 0 && ry > 0 {
			o[2*i], o[2*i+1] = rx, ry
		}
	}
	return o
}

// outerRadii resolves the border radii of a style against the border box and
// limits them (CSS Backgrounds 3 section 5.5).
func outerRadii(st *Style, w, h float64) Radii {
	var r Radii
	for i := 0; i < 4; i++ {
		r[2*i] = st.BorderRadius[i][0].Resolve(w)
		r[2*i+1] = st.BorderRadius[i][1].Resolve(h)
	}
	return r.Limit(w, h)
}

func (q *painter) geomOf(f *Fragment, x, y float64) boxGeom {
	// Captions lie outside the table box's background and borders.
	return q.geomIn(f, x, y, Rect{0, f.capT, f.W, math.Max(0, f.H-f.capT-f.capB)})
}

// decorGeomOf is geomOf for the background and borders of f. Those of a
// fieldset start where its border does, below the top of a taller legend.
func (q *painter) decorGeomOf(f *Fragment, x, y float64) boxGeom {
	if !f.drawsLegend() || f.legend.rise == 0 {
		return q.geomOf(f, x, y)
	}
	box, d := Rect{0, 0, f.W, f.H}, f.legend.rise
	switch bs, _ := blockEdges(f.Box.Style.WritingMode); bs {
	case EdgeTop:
		box.Y, box.H = d, box.H-d
	case EdgeLeft:
		box.X, box.W = d, box.W-d
	case EdgeRight:
		box.W -= d
	case EdgeBottom:
		box.H -= d
	}
	return q.geomIn(f, x, y, box)
}

// geomIn is the geometry of f with its border box at box, which is relative to
// the fragment's corner.
func (q *painter) geomIn(f *Fragment, x, y float64, box Rect) boxGeom {
	st := f.Box.Style
	var g boxGeom
	g.bb = q.snapRect(x+box.X, y+box.Y, box.W, box.H)
	for i := 0; i < 4; i++ {
		g.bw[i] = borderUsed(st, Edge(i))
	}
	g.collapsed = collapsedBorders(f.Box)
	g.frag, g.fx, g.fy = f, x, y
	if f.scr != nil {
		sx, sy := q.p.scrollShift(f)
		g.loc = Rect{x + f.scr.cx + sx, y + f.scr.cy + sy, math.Max(f.scr.cw, f.scr.sw), math.Max(f.scr.ch, f.scr.sh)}
		g.hasLoc = true
	}
	switch {
	case f.Box.collB != nil:
		// A cell of a collapsing table paints the inner half of the border
		// that won along each side (CSS 2.2 section 17.6.2).
		cb := f.Box.collB.physical()
		for i := 0; i < 4; i++ {
			g.bw[i] = 0
			if cb.style[i] != BorderNone && cb.style[i] != BorderHidden {
				g.bw[i] = math.Max(math.Floor(float64(cb.half[i]*q.dpr)+0.5), 0) / q.dpr
			}
		}
	case g.collapsed:
		g.bw = [4]float64{}
	case isTableRowGroup(st.Display) || st.Display == DisplayTableRow || st.Display == DisplayTableColumn || st.Display == DisplayTableColumnGroup:
		// Borders of rows, row groups and columns apply only when the table
		// collapses borders (CSS 2.2 section 17.6.1).
		g.bw = [4]float64{}
	}
	sliceCut := false
	if f.Kind == FragBox && (!st.BoxDecorationClone || f.carried) {
		// A box cut by a page or column has no border where it was cut or
		// where it resumes (box-decoration-break: slice, CSS Fragmentation 3
		// section 5.3).
		bs, be := blockEdges(st.WritingMode)
		// A table's piece that holds the start or the end of its grid keeps
		// that border even where the table as a whole continues, because the
		// captions are what carries on.
		resumed, continued := f.Resumed && f.capT == 0, f.Continued && f.capB == 0
		if resumed {
			g.bw[bs] = 0
		}
		if continued {
			g.bw[be] = 0
		}
		sliceCut = resumed || continued
		g.cutStart, g.cutEnd, g.blockStart, g.blockEnd = resumed, continued, bs, be
	}
	g.pb = Rect{g.bb.X + g.bw[EdgeLeft], g.bb.Y + g.bw[EdgeTop], g.bb.W - g.bw[EdgeLeft] - g.bw[EdgeRight], g.bb.H - g.bw[EdgeTop] - g.bw[EdgeBottom]}
	g.cb = q.snapRect(x+f.padL, y+f.padT, f.contW, f.contH)
	if f.Box.collapsedTable && f.capT == 0 && f.capB == 0 {
		// A collapsing table has no padding, and the half of each outer
		// collapsed border that lies inside its box is its border (CSS 2.2
		// section 17.6.2), so the padding box that backgrounds position in is
		// the content box.
		g.pb = g.cb
	}
	g.pad = [4]float64{g.cb.Y - g.pb.Y, g.pb.X + g.pb.W - g.cb.X - g.cb.W, g.pb.Y + g.pb.H - g.cb.Y - g.cb.H, g.cb.X - g.pb.X}
	g.rb = outerRadii(st, box.W, box.H)
	if sliceCut && !g.rb.IsZero() {
		// The corners at a cut are square; the others keep the radii of the
		// unfragmented box (CSS Fragmentation 3 section 5.3).
		var r Radii
		for i := 0; i < 4; i++ {
			r[2*i] = st.BorderRadius[i][0].Resolve(box.W)
			r[2*i+1] = st.BorderRadius[i][1].Resolve(box.H)
		}
		bs, be := blockEdges(st.WritingMode)
		if f.Resumed {
			zeroEdgeCorners(&r, bs)
		}
		if f.Continued {
			zeroEdgeCorners(&r, be)
		}
		g.rb = r.Limit(box.W, box.H)
	}
	g.rp = shrinkRadii(g.rb, g.bw[EdgeTop], g.bw[EdgeRight], g.bw[EdgeBottom], g.bw[EdgeLeft])
	g.rc = shrinkRadii(g.rp, g.pad[EdgeTop], g.pad[EdgeRight], g.pad[EdgeBottom], g.pad[EdgeLeft])
	if shapedBox(st) {
		q.buildShape(f, st, &g)
	}
	return g
}

// paddingRadii returns the radii of the padding box of a clipping box.
func (q *painter) paddingRadii(f *Fragment) Radii {
	st := f.Box.Style
	rb := outerRadii(st, f.W, f.H)
	if rb.IsZero() {
		return rb
	}
	return shrinkRadii(rb, borderUsed(st, EdgeTop), borderUsed(st, EdgeRight), borderUsed(st, EdgeBottom), borderUsed(st, EdgeLeft))
}

func (q *painter) fillBox(owner NodeID, part, sub int, r Rect, rad Radii, p Paint) {
	q.fillBoxBleed(owner, part, sub, r, rad, 0, p)
}

// fillBoxBleed is fillBox for a fill whose edge is pulled in by bleed under
// the border painted over it.
func (q *painter) fillBoxBleed(owner NodeID, part, sub int, r Rect, rad Radii, bleed float64, p Paint) {
	if !(r.W > 0 && r.H > 0) {
		return
	}
	q.l.SetNode(owner)
	id := q.uid(owner, part, sub)
	if rad.IsZero() {
		q.l.FillRect(id, r, p)
	} else {
		q.l.FillRoundedRectBleed(id, r, rad, bleed, p)
	}
}

// paintBoxOp paints the decoration of a block-level box.
func (q *painter) paintBoxOp(op *paintOp) {
	f := op.f
	st := f.Box.Style
	if skipVisible(st) || f.Kind != FragBox {
		return
	}
	g := q.decorGeomOf(f, op.x, op.y)
	if cells, ok := q.tablePartCells(f, op.x, op.y); ok {
		// Rows, row groups and columns paint their background through the
		// cells they hold, so the spacing between cells shows what is behind
		// the table (CSS 2.2 section 17.5.1). A row's own outer shadows
		// follow its box, not its cells (CSS Backgrounds 3 section 7.1).
		if st.Display == DisplayTableRow {
			q.l.SetNode(f.Node)
			for i := len(st.Paint.BoxShadow) - 1; i >= 0; i-- {
				if s := st.Paint.BoxShadow[i]; !s.Inset {
					q.l.DrawShadow(q.uid(f.Node, partShadow, i), g.bb, g.rb, ShadowData{Color: s.Color, Offset: [2]float64{s.X, s.Y}, Blur: s.Blur, Spread: s.Spread})
				}
			}
		}
		for _, c := range cells {
			q.l.SetNode(f.Node)
			if pushed := q.l.PushClipRect(q.uid(f.Node, partClip, 160), c) == nil; pushed {
				gc := g
				if st.Display == DisplayTableColumn || st.Display == DisplayTableColumnGroup {
					// A cell that spans on past its column is covered by the
					// column's background, positioned against the column
					// (observed in browsers).
					gc.bb = unionRect(gc.bb, c)
				}
				bst := st
				if st.Display == DisplayTableRow && st.BackgroundColor.A > 0 && c.H > f.H+0.5 {
					// A cell that spans rows gets the row's colour over its
					// whole box, though the images stay positioned against the
					// row (observed in browsers).
					q.fillBox(f.Node, partBackground, 0, c, Radii{}, SolidPaint(st.BackgroundColor))
					cp := *st
					cp.BackgroundColor = Color{}
					bst = &cp
				}
				q.paintBackground(f.Node, bst, &gc, false)
				q.l.PopClip()
			}
		}
		return
	}
	if st.Display == DisplayTableCell && st.Table.EmptyCellsHide && !st.Table.Collapse && cellIsEmpty(f) {
		// CSS 2.2 section 17.6.1.1: an empty cell shows no borders or
		// background when empty-cells is hide, in the separated borders model.
		return
	}
	if !q.paintNative(f, &g, st) {
		q.skipCollBorder = op.late
		q.paintDecor(f.Node, st, &g, f.Node != NoNode && f.Node == q.canvasFrom, f.Box.collB)
		q.skipCollBorder = false
	}
	q.paintNativeAfter(f, &g, st)
	if len(f.Children) > 0 && f.Children[0].Kind == FragColumn {
		if st.gap != nil {
			q.paintGapDecorations(f, multicolGaps(f), op.x, op.y)
		} else {
			q.paintColumnRules(f, op.x, op.y)
		}
	} else if st.gap != nil && f.Box.gapGeo != nil {
		q.paintGapDecorations(f, f.Box.gapGeo, op.x, op.y)
	}
	if f.Node != NoNode && q.p.tree.nodes[f.Node].pseudo == PseudoMarker || f.Box != nil && f.Box.summaryMarker {
		q.paintMarkerShape(f, op.x, op.y)
	}
}

func (q *painter) paintInlineBox(op *paintOp) {
	f := op.f
	st := f.Box.Style
	if f.lineSt != nil {
		st = f.lineSt
	}
	if skipVisible(st) {
		return
	}
	g := q.geomOf(f, op.x, op.y)
	// Only the first piece of a split inline box has the start edge and only
	// the last the end edge (box-decoration-break: slice). The corners of a
	// removed edge are square before the radii are scaled to the piece, as if
	// the box had been written without them.
	first, last := op.first, op.last
	if f.edgeOwn&edgeOwnSet != 0 {
		// Bidi reordering cut the box on this line: the edges belong to the
		// stretches that hold the box's logical start and end (CSS 2.2
		// section 9.10).
		first, last = f.edgeOwn&edgeOwnStart != 0, f.edgeOwn&edgeOwnEnd != 0
	}
	if !st.BoxDecorationClone && (!first || !last) {
		is, ie := inlineEdges(st.WritingMode)
		if st.Direction == DirectionRTL {
			// The start of a right-to-left box is its right side, or its
			// bottom in a vertical mode (Writing Modes 4 section 2.1).
			is, ie = ie, is
		}
		var r Radii
		for i := 0; i < 4; i++ {
			r[2*i] = st.BorderRadius[i][0].Resolve(f.W)
			r[2*i+1] = st.BorderRadius[i][1].Resolve(f.H)
		}
		if !first {
			g.bw[is] = 0
			zeroEdgeCorners(&r, is)
		}
		if !last {
			g.bw[ie] = 0
			zeroEdgeCorners(&r, ie)
		}
		g.rb = r.Limit(f.W, f.H)
	}
	g.pb = Rect{g.bb.X + g.bw[EdgeLeft], g.bb.Y + g.bw[EdgeTop], g.bb.W - g.bw[EdgeLeft] - g.bw[EdgeRight], g.bb.H - g.bw[EdgeTop] - g.bw[EdgeBottom]}
	g.cb = g.pb
	g.rp = shrinkRadii(g.rb, g.bw[EdgeTop], g.bw[EdgeRight], g.bw[EdgeBottom], g.bw[EdgeLeft])
	g.rc = g.rp
	q.paintDecor(f.Node, st, &g, false, nil)
}

// paintDecor paints backdrop filter, outer shadows, background, inset shadows
// and border, in that order (CSS Backgrounds 3 sections 3, 4 and 7).
func (q *painter) paintDecor(node NodeID, st *Style, g *boxGeom, skipBG bool, cb *collBorders) {
	if g.shp != nil && cb == nil {
		q.paintDecorShaped(node, st, g, skipBG)
		return
	}
	ps := &st.Paint
	l := q.l
	l.SetNode(node)
	// Filter Effects 2 section 2: the root element has no backdrop image, so
	// its backdrop-filter changes nothing.
	if len(ps.Backdrop) > 0 && node != q.rootFrag().Node {
		l.DrawBackdropFilter(q.uid(node, partBackdrop, 0), g.bb, g.rb, ps.Backdrop)
	}
	poppable := q.pushCutShadowClip(node, st, g)
	for i := len(ps.BoxShadow) - 1; i >= 0; i-- {
		if s := ps.BoxShadow[i]; !s.Inset {
			l.DrawShadow(q.uid(node, partShadow, i), g.bb, g.rb, ShadowData{Color: s.Color, Offset: [2]float64{s.X, s.Y}, Blur: s.Blur, Spread: s.Spread})
		}
	}
	if poppable {
		l.PopClip()
	}
	if !skipBG {
		q.paintBackground(node, st, g, false)
	}
	for i := len(ps.BoxShadow) - 1; i >= 0; i-- {
		if s := ps.BoxShadow[i]; s.Inset {
			l.DrawShadow(q.uid(node, partInset, i), g.pb, g.rp, ShadowData{Color: s.Color, Offset: [2]float64{s.X, s.Y}, Blur: s.Blur, Spread: s.Spread, Inset: true})
		}
	}
	q.paintBorder(node, st, g, cb)
}

// pushCutShadowClip clips the outer shadows of a box cut by a column or page
// so none reaches past the cut (CSS Backgrounds 3 section 7.1: a slice paints
// as one box), and reports whether it pushed a clip.
func (q *painter) pushCutShadowClip(node NodeID, st *Style, g *boxGeom) bool {
	if !g.cutStart && !g.cutEnd {
		return false
	}
	has := false
	for _, s := range st.Paint.BoxShadow {
		has = has || !s.Inset
	}
	if !has {
		return false
	}
	const reach = 1 << 14
	r := Rect{X: g.bb.X - reach, Y: g.bb.Y - reach, W: g.bb.W + 2*reach, H: g.bb.H + 2*reach}
	cut := func(e Edge, at bool) {
		if !at {
			return
		}
		switch e {
		case EdgeTop:
			r.H -= g.bb.Y - r.Y
			r.Y = g.bb.Y
		case EdgeBottom:
			r.H = g.bb.Y + g.bb.H - r.Y
		case EdgeLeft:
			r.W -= g.bb.X - r.X
			r.X = g.bb.X
		case EdgeRight:
			r.W = g.bb.X + g.bb.W - r.X
		}
	}
	cut(g.blockStart, g.cutStart)
	cut(g.blockEnd, g.cutEnd)
	return q.l.PushClipRect(q.uid(node, partClip, 161), r) == nil
}

// paintShadows paints the outer box shadows only; a native control face
// replaces the rest of the decoration.
func (q *painter) paintShadows(node NodeID, st *Style, g *boxGeom) {
	ps := &st.Paint
	q.l.SetNode(node)
	if q.pushCutShadowClip(node, st, g) {
		defer q.l.PopClip()
	}
	for i := len(ps.BoxShadow) - 1; i >= 0; i-- {
		if s := ps.BoxShadow[i]; !s.Inset {
			q.l.DrawShadow(q.uid(node, partShadow, i), g.bb, g.rb, ShadowData{Color: s.Color, Offset: [2]float64{s.X, s.Y}, Blur: s.Blur, Spread: s.Spread})
		}
	}
}

// paintCollBorderOp paints the collapsed borders of a table cell, which come
// after the table's block-level descendants.
func (q *painter) paintCollBorderOp(op *paintOp) {
	f := op.f
	if skipVisible(f.Box.Style) || f.Kind != FragBox || f.Box.collB == nil {
		return
	}
	if st := f.Box.Style; st.Display == DisplayTableCell && st.Table.EmptyCellsHide && !st.Table.Collapse && cellIsEmpty(f) {
		return
	}
	g := q.geomOf(f, op.x, op.y)
	q.paintBorder(f.Node, f.Box.Style, &g, f.Box.collB)
}

func (q *painter) paintBorder(node NodeID, st *Style, g *boxGeom, cb *collBorders) {
	if q.skipCollBorder {
		return
	}
	if cb != nil {
		q.paintCollapsedBorder(node, g, cb)
		return
	}
	if g.collapsed {
		return
	}
	any := false
	var sides [4]BorderSide
	for i := 0; i < 4; i++ {
		if w := g.bw[i]; w > 0 && st.BorderStyle[i] != BorderNone && st.BorderStyle[i] != BorderHidden {
			sides[i] = BorderSide{Style: st.BorderStyle[i], Width: w, Color: st.BorderColor[i]}
			any = true
		}
	}
	bi := st.Paint.BorderImage
	if (any || bi != nil) && q.pushLegendGap(node, g) {
		defer q.l.PopClip()
	}
	if bi != nil && q.paintBorderImage(node, st, g, bi) {
		return
	}
	if any {
		q.l.SetNode(node)
		q.l.DrawBorder(q.uid(node, partBorder, 0), g.bb, g.rb, sides)
	}
}

// pushLegendGap clips the borders of a fieldset to what its legend leaves of
// them, and reports whether it pushed a clip.
func (q *painter) pushLegendGap(node NodeID, g *boxGeom) bool {
	if g.frag == nil || !g.frag.drawsLegend() {
		return false
	}
	gap := g.frag.legend.gap
	gap = intersectRect(q.snapRect(g.fx+gap.X, g.fy+gap.Y, gap.W, gap.H), g.bb)
	if !(gap.W > 0 && gap.H > 0) {
		return false
	}
	var pb PathBuilder
	for _, r := range [...]Rect{g.bb, gap} {
		pb.MoveTo(r.X, r.Y)
		pb.LineTo(r.X+r.W, r.Y)
		pb.LineTo(r.X+r.W, r.Y+r.H)
		pb.LineTo(r.X, r.Y+r.H)
		pb.Close()
	}
	return q.l.PushClipPath(q.uid(node, partClip, 163), pb.P, FillEvenOdd) == nil
}

// paintOutline paints an outline as a ring around the border box (CSS UI 4
// section 3.1); it follows the border radii.
func (q *painter) paintOutline(op *paintOp) {
	f := op.f
	st := f.Box.Style
	o := &st.Paint.Outline
	if skipVisible(st) || o.Style == BorderNone || o.Width <= 0 || o.Color.A <= 0 {
		return
	}
	// Table columns and column groups generate no box of their own to ring
	// (CSS 2.2 section 17.3: only their cells are affected by them).
	if (st.Display == DisplayTableColumn || st.Display == DisplayTableColumnGroup) && f.Box.Kind != BoxReplaced {
		return
	}
	g := q.geomOf(f, op.x, op.y)
	w := math.Max(math.Floor(float64(o.Width*q.dpr))/q.dpr, 1/q.dpr)
	grow := o.Offset + w
	if o.Auto {
		// As observed in browsers, an auto outline is a two px ring that
		// reaches one px beyond the border edge.
		w, grow = math.Max(2/q.dpr, 1/q.dpr), o.Offset+1
	}
	bb := g.bb
	grown := false
	if o.Auto && f.Kind == FragBox {
		// An auto outline rings the box together with the in-flow boxes and
		// text that overflow it (CSS UI 4 section 3.1: it may follow the
		// shape of the element's boxes), as observed in browsers. Line boxes
		// add nothing of their own and a clipped axis adds nothing.
		if in := outlineExtent(f); in.ok {
			l, t, rt, bt := math.Max(0, -in.x0), math.Max(0, -in.y0), math.Max(0, in.x1-f.W), math.Max(0, in.y1-f.H)
			if f.clipX {
				l, rt = 0, 0
			}
			if f.clipY {
				t, bt = 0, 0
			}
			if l+t+rt+bt > 0 {
				bb = Rect{bb.X - l, bb.Y - t, bb.W + l + rt, bb.H + t + bt}
				grown = true
			}
		}
	}
	r := Rect{bb.X - grow, bb.Y - grow, bb.W + 2*grow, bb.H + 2*grow}
	// CSS UI 3 section 5.1: a negative offset never makes the outer edge of
	// the outline smaller than twice the outline width; the ring then closes
	// to a filled shape centred on the box.
	if r.W < 2*w {
		r.X, r.W = r.X+float64((r.W-2*w)/2), 2*w
	}
	if r.H < 2*w {
		r.Y, r.H = r.Y+float64((r.H-2*w)/2), 2*w
	}
	if !(r.W > 0 && r.H > 0) {
		return
	}
	if g.shp != nil && (o.Style == BorderSolid || o.Style == BorderDouble) && q.paintShapedOutline(f, &g, st, w, grow) {
		return
	}
	var rad Radii
	for i := 0; i < 8 && !grown; i += 2 {
		if g.rb[i] > 0 && g.rb[i+1] > 0 {
			rad[i], rad[i+1] = math.Max(g.rb[i]+grow, 0), math.Max(g.rb[i+1]+grow, 0)
		}
	}
	s := BorderSide{Style: o.Style, Width: w, Color: o.Color}
	q.l.SetNode(f.Node)
	q.l.DrawBorder(q.uid(f.Node, partOutline, 0), r, rad, [4]BorderSide{s, s, s, s})
}

// ---- backgrounds ----

func (q *painter) areaRect(g *boxGeom, a Area) (Rect, Radii) {
	switch a {
	case AreaPadding:
		return g.pb, g.rp
	case AreaContent:
		return g.cb, g.rc
	}
	return g.bb, g.rb
}

// bordersHideEdge reports whether the borders are opaque, solid and at least
// a device pixel wide on every side, with no border image: the case where
// the background edge can be pulled in under them.
func (q *painter) bordersHideEdge(st *Style, g *boxGeom) bool {
	return q.bordersHideEdgeStyles(st, g, false)
}

// bordersHideEdgeStyles is bordersHideEdge that, with bevels, also accepts
// inset, outset, groove and ridge borders, whose shades are opaque too.
func (q *painter) bordersHideEdgeStyles(st *Style, g *boxGeom, bevels bool) bool {
	if st.Paint.BorderImage != nil {
		return false
	}
	for i := 0; i < 4; i++ {
		bs := st.BorderStyle[i]
		if bevels && bs.bevelled() {
			bs = BorderSolid
		}
		if g.bw[i] < 1/q.dpr || bs != BorderSolid || st.BorderColor[i].A < 1 {
			return false
		}
	}
	return true
}

// bleedAmount is how far the border-box edge of a background is pulled in,
// in CSS px, when an opaque solid border on every side hides it, so the
// anti-aliased fringe of a rounded outline shows the border's colour and
// nothing of the background beneath it (what browsers do to avoid background
// bleed; CSS Backgrounds 3 section 5.3 lets the border cover the background
// edge). It is a device pixel for a rounded box and 0 for any other.
func (q *painter) bleedAmount(st *Style, g *boxGeom, r Rect, rr Radii) float64 {
	if rr.IsZero() {
		// The mitred joins of bevelled borders are anti-aliased, so the
		// background must not reach them; plain borders have square joins.
		if !q.bordersHideEdgeStyles(st, g, true) || q.bordersHideEdge(st, g) {
			return 0
		}
	} else if !q.bordersHideEdge(st, g) {
		return 0
	}
	d := 1 / q.dpr
	if r.W <= 2*d || r.H <= 2*d {
		return 0
	}
	return d
}

// bleedAvoid shrinks a border-box clip by bleedAmount.
func (q *painter) bleedAvoid(st *Style, g *boxGeom, r Rect, rr Radii) (Rect, Radii) {
	d := q.bleedAmount(st, g, r, rr)
	if d == 0 {
		return r, rr
	}
	return Rect{r.X + d, r.Y + d, r.W - 2*d, r.H - 2*d}, shrinkRadii(rr, d, d, d, d)
}

// paintBackground paints the colour and image layers of a box (CSS
// Backgrounds 3 section 3), bottom layer first.
func (q *painter) paintBackground(node NodeID, st *Style, g *boxGeom, canvas bool) {
	ps := &st.Paint
	l := q.l
	l.SetNode(node)
	blend := false
	for i := range ps.Layers {
		if ps.Layers[i].Blend != BlendNormal {
			blend = true
		}
	}
	grouped := blend && l.PushGroup(q.uid(node, partBackground, 1), 1, BlendNormal) == nil
	if st.BackgroundColor.A > 0 {
		clip := AreaBorder
		if n := len(ps.Layers); n > 0 && (canvas || !ps.Layers[n-1].Clip.isShapeClip()) {
			clip = ps.Layers[n-1].Clip
		}
		r, rr := q.areaRect(g, clip)
		bleed := 0.0
		if canvas {
			r, rr = g.bb, Radii{}
		} else if clip == AreaBorder {
			bleed = q.bleedAmount(st, g, r, rr)
			if bleed > 0 && rr.IsZero() {
				r, bleed = Rect{r.X + bleed, r.Y + bleed, r.W - 2*bleed, r.H - 2*bleed}, 0
			}
		}
		if n := len(ps.Layers); n > 0 && !canvas && ps.Layers[n-1].Clip.isShapeClip() {
			q.withShapeClip(node, st, g, 90, ps.Layers[n-1].Clip, func() { q.fillBox(node, partBackground, 0, r, rr, SolidPaint(st.BackgroundColor)) })
		} else {
			q.fillBoxBleed(node, partBackground, 0, r, rr, bleed, SolidPaint(st.BackgroundColor))
		}
	}
	for i := len(ps.Layers) - 1; i >= 0; i-- {
		ly := &ps.Layers[i]
		switch {
		case ly.Image.IsNone():
		case ly.Clip.isShapeClip() && !canvas:
			q.withShapeClip(node, st, g, i, ly.Clip, func() { q.paintFadedLayer(node, st, g, ly, i, canvas) })
		default:
			q.paintFadedLayer(node, st, g, ly, i, canvas)
		}
	}
	if grouped {
		l.PopGroup()
	}
}

// layerSize resolves the tile size of a layer (CSS Backgrounds 3 section
// 3.9).
func layerSize(ly *BgLayer, area Rect, nat naturalDims) (w, h float64) {
	if ly.SizeKw == SizeCover || ly.SizeKw == SizeContain {
		if nat.ratio > 0 {
			return fitRatio(nat.ratio, area.W, area.H, ly.SizeKw == SizeCover)
		}
		// With no ratio there is nothing to preserve: the image takes the
		// whole area, whatever natural width or height it has.
		return area.W, area.H
	}
	wAuto, hAuto := ly.SizeW.IsAuto(), ly.SizeH.IsAuto()
	if !wAuto {
		w = ly.SizeW.Resolve(area.W)
	}
	if !hAuto {
		h = ly.SizeH.Resolve(area.H)
	}
	switch {
	case wAuto && hAuto:
		return nat.defaultSize(area.W, area.H)
	case wAuto:
		switch {
		case nat.ratio > 0:
			return h * nat.ratio, h
		case nat.hasW:
			return nat.w, h
		}
		return area.W, h
	case hAuto:
		switch {
		case nat.ratio > 0:
			return w, w / nat.ratio
		case nat.hasH:
			return w, nat.h
		}
		return w, area.H
	}
	return w, h
}

// tileAxis places the tiles of one axis: the position of the first tile, the
// tile size and the gap between tiles (CSS Backgrounds 3 sections 3.4 to 3.6).
func tileAxis(origin, avail, size float64, pos BgPos, rep Repeat) (start, sz, gap float64) {
	sz = size
	switch rep {
	case RepeatRound:
		if size > 0 {
			sz = avail / math.Max(1, math.Round(avail/size))
		}
	case RepeatSpace:
		if size > 0 {
			if n := math.Floor(avail / size); n >= 2 {
				return origin, size, (avail - float64(n*size)) / (n - 1)
			}
		}
	}
	return origin + float64(avail-sz)*pos.Pct/100 + pos.Px, sz, 0
}

// paintFadedLayer paints a layer, mixing the images of a cross-fade() into one:
// each is drawn over the ones before it with the share it adds to the running
// total, so the result is their weighted mean; the group as a whole takes the
// total share, which is below one when the percentages leave room for what is
// beneath (CSS Images 4 section 2.6.1).
func (q *painter) paintFadedLayer(node NodeID, st *Style, g *boxGeom, ly *BgLayer, idx int, canvas bool) {
	cf := ly.Image.Fade
	if cf == nil {
		q.paintLayer(node, st, g, ly, idx, canvas)
		return
	}
	var total float64
	for _, w := range cf.Weights {
		total += w
	}
	if !(total > 0) {
		return
	}
	l := q.l
	outer := l.PushGroup(q.uid(node, partLayer, 160+min(idx, 100)), math.Min(total, 1), BlendNormal) == nil
	var cum float64
	for k := range cf.Images {
		w := cf.Weights[k]
		if !(w > 0) {
			continue
		}
		cum += w
		sub := *ly
		sub.Image = cf.Images[k]
		inner := l.PushGroup(q.uid(node, partLayer, 280+min(k, 15)*8+min(idx, 7)), w/cum, BlendNormal) == nil
		q.paintLayer(node, st, g, &sub, idx, canvas)
		if inner {
			l.PopGroup()
		}
	}
	if outer {
		l.PopGroup()
	}
}

func (q *painter) paintLayer(node NodeID, st *Style, g *boxGeom, ly *BgLayer, idx int, canvas bool) {
	clipR, clipRad := q.areaRect(g, ly.Clip)
	orgR, _ := q.areaRect(g, ly.Origin)
	if canvas {
		clipR, orgR, clipRad = g.bb, g.bb, Radii{}
		if q.hasCanvasRoot {
			orgR, _ = q.areaRect(&q.canvasRoot, ly.Origin)
		}
	} else if ly.NoClip {
		// CSS Masking 1 section 7.4: no-clip paints the layer without cutting it
		// to a box, so tiles reach out as far as the canvas does.
		w, h := q.canvasExtent()
		clipR, clipRad = Rect{-q.sx, -q.sy, w, h}, Radii{}
	} else if ly.Clip == AreaBorder {
		clipR, clipRad = q.bleedAvoid(st, g, clipR, clipRad)
	}
	if ly.AttachFixed {
		orgR = Rect{-q.part.X, -q.part.Y, q.vpW, q.vpH}
	} else if ly.AttachLocal && g.hasLoc && !canvas {
		orgR = g.loc
	}
	if !(clipR.W > 0 && clipR.H > 0) {
		return
	}
	l := q.l
	if idx > 100 {
		idx = 100
	}
	if u := ly.Image.URL; len(u) > 1 && u[0] == '#' && !canvas {
		q.paintMaskRef(node, u[1:], orgR, clipR, clipRad, idx)
		return
	}
	var nat naturalDims
	var handle ImageHandle
	var rawW, rawH float64
	if ly.Image.URL != "" {
		h, n, ok := q.p.imageNamed(ly.Image.URL, st.ImageOrientationNone)
		if !ok {
			return
		}
		if n.empty {
			return
		}
		handle, nat = h, n
		rawW, rawH = n.w, n.h
		if d := ly.Image.Density; d > 0 && d != 1 {
			// An image-set() option of density d has d image pixels per CSS px.
			nat.w, nat.h = nat.w/d, nat.h/d
		}
		if z := st.effZoom(); z != 1 {
			// The natural size of an image is zoomed with its element (CSS
			// Viewport zoom).
			nat.w, nat.h = float64(nat.w*z), float64(nat.h*z)
		}
	}
	tw, th := layerSize(ly, orgR, nat)
	if !(tw > 0 && th > 0) {
		return
	}
	// nw and nh are the size of the image the handle names, in the units the
	// source rectangle uses.
	nw, nh := rawW, rawH
	if handle != 0 {
		if fh, sw, sh, fitted := q.p.imageFitted(handle, tw, th); fitted {
			handle, nw, nh = fh, sw, sh
		}
	}
	// Round in one axis only, with the other size auto: the other axis
	// follows so the image keeps its proportions (CSS Backgrounds 3 section
	// 3.5).
	if ly.SizeKw != SizeCover && ly.SizeKw != SizeContain {
		if ly.RepeatX == RepeatRound && ly.RepeatY != RepeatRound && ly.SizeH.IsAuto() && tw > 0 {
			th *= (orgR.W / math.Max(1, math.Round(orgR.W/tw))) / tw
		} else if ly.RepeatY == RepeatRound && ly.RepeatX != RepeatRound && ly.SizeW.IsAuto() && th > 0 {
			tw *= (orgR.H / math.Max(1, math.Round(orgR.H/th))) / th
		}
	}
	x0, tw, gx := tileAxis(orgR.X, orgR.W, tw, ly.PosX, ly.RepeatX)
	y0, th, gy := tileAxis(orgR.Y, orgR.H, th, ly.PosY, ly.RepeatY)
	pushed := !clipRad.IsZero() && l.PushClipRoundedRect(q.uid(node, partClip, 100+idx), clipR, clipRad) == nil
	blendG := ly.Blend != BlendNormal && l.PushGroup(q.uid(node, partLayer, 120+idx), 1, ly.Blend) == nil
	// With room for fewer than two whole tiles, space draws a single tile
	// where background-position puts it (CSS Backgrounds 3 section 3.4).
	repX := ly.RepeatX != RepeatNone && !(ly.RepeatX == RepeatSpace && gx == 0 && math.Floor(orgR.W/tw) < 2)
	repY := ly.RepeatY != RepeatNone && !(ly.RepeatY == RepeatSpace && gy == 0 && math.Floor(orgR.H/th) < 2)
	part := partLayer
	if ly.Image.URL != "" {
		smooth := SampleSmooth
		if st.Paint.Pixelated {
			smooth = SamplePixelated
		}
		if !repX && !repY {
			dst := Rect{x0, y0, tw, th}
			if vis := intersectRect(dst, clipR); vis.W > 0 && vis.H > 0 {
				src := Rect{(vis.X - dst.X) * nw / dst.W, (vis.Y - dst.Y) * nh / dst.H, vis.W * nw / dst.W, vis.H * nh / dst.H}
				l.DrawImage(q.uid(node, part, idx), ImageData{Image: handle, Host: q.p.hostHandle(handle), Src: src, Sampling: smooth}, vis)
			}
		} else {
			area := clipR
			if !repX {
				area = intersectRect(area, Rect{x0, area.Y, tw, area.H})
			}
			if !repY {
				area = intersectRect(area, Rect{area.X, y0, area.W, th})
			}
			if area.W > 0 && area.H > 0 {
				l.DrawImage(q.uid(node, part, idx), ImageData{Image: handle, Host: q.p.hostHandle(handle), Src: Rect{0, 0, nw, nh}, Sampling: smooth, Tiled: true, TileArea: area, Gap: [2]float64{gx, gy}}, Rect{x0, y0, tw, th})
			}
		}
	} else if gr := ly.Image.Gradient; gr != nil {
		count := 0
		stepX, stepY := tw+gx, th+gy
		i0, i1, j0, j1 := 0, 0, 0, 0
		if repX {
			i0 = int(math.Floor((clipR.X - x0) / stepX))
			i1 = int(math.Ceil((clipR.X+clipR.W-x0)/stepX)) - 1
		}
		if repY {
			j0 = int(math.Floor((clipR.Y - y0) / stepY))
			j1 = int(math.Ceil((clipR.Y+clipR.H-y0)/stepY)) - 1
		}
	tiles:
		for j := j0; j <= j1; j++ {
			for i := i0; i <= i1; i++ {
				// Tile edges snap like box edges so neighbours share an edge.
				tile := q.snapRect(x0+float64(float64(i)*stepX), y0+float64(float64(j)*stepY), tw, th)
				vis := intersectRect(tile, clipR)
				if !(vis.W > 0 && vis.H > 0) {
					continue
				}
				if count++; count > 4096 {
					q.p.limitHit("background gradient tiles (4096)")
					break tiles
				}
				if paint, ok := q.gradientPaint(gr, tile, st); ok {
					l.FillRect(q.uid(node, part, idx), vis, paint)
				}
			}
		}
	}
	if blendG {
		l.PopGroup()
	}
	if pushed {
		l.PopClip()
	}
}

// gradientPaint resolves a gradient for the box it paints into a paint of
// the list.
func (q *painter) gradientPaint(g *GradientSpec, box Rect, st *Style) (Paint, bool) {
	gd, stops, ok := resolveGradient(g, box)
	if !ok {
		return Paint{}, false
	}
	p, err := q.l.AddGradient(gd, stops)
	if errors.Is(err, ErrListRange) && len(stops) > 0 {
		// A centre or radius too far away to name leaves the box at one
		// position of the colour line: the start of a repeating gradient
		// and the end of any other.
		c := stops[len(stops)-1].Color
		if gd.Repeating {
			c = stops[0].Color
		}
		return SolidPaint(c), true
	}
	return p, err == nil
}

// ---- replaced content ----

// paintReplaced draws the image of an img element into its content box with
// object-fit and object-position (CSS Images 3 section 5).
func (q *painter) paintReplaced(op *paintOp) {
	f := op.f
	st := f.Box.Style
	t := q.p.tree
	if skipVisible(st) || f.Node == NoNode || t.Kind(f.Node) != NodeElement {
		return
	}
	if t.nodes[f.Node].tag == "svg" {
		q.paintSVG(f, op)
		return
	}
	if isFrameTag(t.nodes[f.Node].tag) && q.paintFrame(f, op) {
		return
	}
	src, density := q.p.imgSource(f.Node)
	if src == "" {
		return
	}
	// An image document in a frame always follows its orientation data,
	// whatever image-orientation says (CSS Images 3 section 5.2).
	h, nat, ok := q.p.imageNamed(src, st.ImageOrientationNone && !isFrameTag(t.nodes[f.Node].tag))
	if !ok || nat.empty {
		return
	}
	// pw and ph are the image pixels; the natural size in CSS px is that
	// over the density.
	pw, ph := nat.w, nat.h
	cnat := nat
	cnat.w, cnat.h = nat.w/density, nat.h/density
	g := q.geomOf(f, op.x, op.y)
	box := g.cb
	if !(box.W > 0 && box.H > 0) {
		return
	}
	ps := &st.Paint
	// The concrete object size (CSS Images 3 section 5.3 and the object-fit
	// property): a dimension the image lacks, and an image with only a ratio,
	// take the content box as the default object size.
	none := func() (float64, float64) { return cnat.defaultSize(box.W, box.H) }
	contain := func(cover bool) (float64, float64) {
		if cnat.ratio > 0 {
			return fitRatio(cnat.ratio, box.W, box.H, cover)
		}
		return box.W, box.H
	}
	dw, dh := box.W, box.H
	switch ps.ObjectFit {
	case 1:
		dw, dh = contain(false)
	case 2:
		dw, dh = contain(true)
	case 3:
		dw, dh = none()
	case 4:
		nw, nh := none()
		cw, ch := contain(false)
		dw, dh = nw, nh
		if cw*ch < nw*nh {
			dw, dh = cw, ch
		}
	}
	if !(dw > 0 && dh > 0) {
		return
	}
	dst := Rect{box.X + float64(box.W-dw)*ps.ObjectPos[0].Pct/100 + ps.ObjectPos[0].Px, box.Y + float64(box.H-dh)*ps.ObjectPos[1].Pct/100 + ps.ObjectPos[1].Px, dw, dh}
	vis := intersectRect(dst, box)
	if st.SVGOverflowShown {
		// The author let the picture overflow the content box.
		vis = dst
	}
	if !(vis.W > 0 && vis.H > 0) {
		return
	}
	if fh, sw, sh, fitted := q.p.imageFitted(h, dw, dh); fitted {
		h, pw, ph = fh, sw, sh
	}
	srcR := Rect{(vis.X - dst.X) * pw / dst.W, (vis.Y - dst.Y) * ph / dst.H, vis.W * pw / dst.W, vis.H * ph / dst.H}
	smooth := SampleSmooth
	if ps.Pixelated {
		smooth = SamplePixelated
	}
	q.l.SetNode(f.Node)
	if g.shp != nil && (g.shp.corners || st.OverflowX != OverflowVisible && st.OverflowY != OverflowVisible) {
		// A replaced box with a shaped border clips its content to the
		// shape's padding edge (CSS Borders 4 section 7.5.3).
		if q.l.PushClipPath(q.uid(f.Node, partClip, 392), g.shp.clipPath(true), FillNonZero) == nil {
			outer := g.shp.corners && q.l.PushClipPath(q.uid(f.Node, partClip, 394), g.shp.outer, FillNonZero) == nil
			q.l.DrawImage(q.uid(f.Node, partImage, 0), ImageData{Image: h, Host: q.p.hostHandle(h), Src: srcR, Sampling: smooth}, vis)
			if outer {
				q.l.PopClip()
			}
			q.l.PopClip()
			return
		}
	}
	if !g.rc.IsZero() && !st.SVGOverflowShown {
		// The picture of a replaced element is trimmed to the curve of its
		// content edge, the inner radii of the rounded border (CSS Backgrounds 3
		// section 5.4, corner clipping of replaced content).
		if q.l.PushClipRoundedRect(q.uid(f.Node, partClip, 396), box, g.rc) == nil {
			q.l.DrawImage(q.uid(f.Node, partImage, 0), ImageData{Image: h, Host: q.p.hostHandle(h), Src: srcR, Sampling: smooth}, vis)
			q.l.PopClip()
			return
		}
	}
	q.l.DrawImage(q.uid(f.Node, partImage, 0), ImageData{Image: h, Host: q.p.hostHandle(h), Src: srcR, Sampling: smooth}, vis)
}

// paintCollapsedBorder draws the borders of a cell in a collapsing table. A
// collapsed border lies centred on the grid line between two cells (CSS 2.2
// section 17.6.2), so the cell draws the whole border along each side as a
// ring centred on the edges of its box; its neighbour draws the same pixels
// from the other side, and a border of one device pixel stays one pixel
// wide instead of growing to two.
func (q *painter) paintCollapsedBorder(node NodeID, g *boxGeom, cb *collBorders) {
	cb = cb.physical()
	var in [4]BorderSide
	var hv [4]float64
	var anyIn bool
	var grow [4]float64
	for i := 0; i < 4; i++ {
		if cb.style[i] == BorderNone || cb.style[i] == BorderHidden || cb.half[i] <= 0 {
			continue
		}
		if cb.style[i] == BorderDouble {
			// The two lines of a double border lie across both halves of
			// the collapsed border, so the whole border is drawn from each
			// side of the grid line (the two draws are the same pixels).
			w := math.Max(math.Floor(float64(cb.half[i]*q.dpr)+0.5), 0) / q.dpr
			if w > 0 {
				var one [4]BorderSide
				one[i] = BorderSide{Style: BorderDouble, Width: 2 * w, Color: cb.color[i]}
				r := g.bb
				switch Edge(i) {
				case EdgeTop:
					r.Y, r.H = r.Y-w, r.H+w
				case EdgeRight:
					r.W += w
				case EdgeBottom:
					r.H += w
				case EdgeLeft:
					r.X, r.W = r.X-w, r.W+w
				}
				q.l.SetNode(node)
				q.l.DrawBorder(q.uid(node, partBorder, 2+i), r, Radii{}, one)
			}
			continue
		}
		w := math.Floor(float64(2*cb.half[i]*q.dpr)+1e-6) / q.dpr
		if w <= 0 {
			w = 1 / q.dpr
		}
		in[i] = BorderSide{Style: cb.style[i].shared(), Width: w, Color: cb.color[i]}
		hv[i] = cb.half[i]
		anyIn = true
		if cb.outer[i] {
			grow[i] = math.Max(math.Floor(float64(cb.half[i]*q.dpr)+0.5), 0) / q.dpr
		}
	}
	q.l.SetNode(node)
	if anyIn && g.frag != nil {
		f := g.frag
		r := q.snapRect(g.fx-hv[EdgeLeft], g.fy-hv[EdgeTop], f.W+hv[EdgeLeft]+hv[EdgeRight], f.H+hv[EdgeTop]+hv[EdgeBottom])
		q.l.DrawBorder(q.uid(node, partBorder, 0), r, Radii{}, in)
	}
	if cb.gapBelow > 0 {
		gap := Rect{g.bb.X - grow[EdgeLeft], g.bb.Y + g.bb.H, g.bb.W + grow[EdgeLeft] + grow[EdgeRight], cb.gapBelow}
		var one [4]BorderSide
		one[EdgeBottom] = BorderSide{Style: BorderSolid, Width: cb.gapBelow, Color: cb.color[EdgeBottom]}
		q.l.DrawBorder(q.uid(node, partBorder, 6), gap, Radii{}, one)
	}
}

// tablePartCells returns the border boxes of the cells a row, row group,
// column or column group paints its background through, in the table's
// separated-borders model; ok is false for any other box.
func (q *painter) tablePartCells(f *Fragment, x, y float64) (cells []Rect, ok bool) {
	var table *Fragment
	switch f.Box.Style.Display {
	case DisplayTableRow, DisplayTableRowGroup, DisplayTableHeaderGroup, DisplayTableFooterGroup:
		for p := f.parent; p != nil; p = p.parent {
			if p.Box != nil && p.Box.Style.Display == DisplayTable {
				table = p
				break
			}
		}
	case DisplayTableColumn, DisplayTableColumnGroup:
		table = f.parent
	default:
		return nil, false
	}
	if table == nil || table.Box == nil || table.Box.Style.Display != DisplayTable || table.Box.collapsedTable || !hasBackground(f.Box.Style) {
		return nil, false
	}
	byColumn := f.Box.Style.Display == DisplayTableColumn || f.Box.Style.Display == DisplayTableColumnGroup
	// Walk the cells of the table (or of the part) in order, with a bound.
	type frame struct {
		f    *Fragment
		x, y float64
	}
	root, rx, ry := f, x, y
	if byColumn {
		// columns sit beside the row groups, so the cells are the table's
		root, rx, ry = table, x-f.X, y-f.Y
	}
	stack := []frame{{root, rx, ry}}
	visited := 0
	for len(stack) > 0 && visited < 1<<16 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		visited++
		for i := len(fr.f.Children) - 1; i >= 0; i-- {
			c := fr.f.Children[i]
			if c.Kind != FragBox || c.Box == nil {
				continue
			}
			cx, cy := fr.x+c.X, fr.y+c.Y
			switch c.Box.Style.Display {
			case DisplayTableCell:
				r := q.snapRect(cx, cy, c.W, c.H)
				if byColumn {
					// A cell belongs to the column it starts in, however
					// many columns it spans (observed in browsers).
					// In a vertical table the columns run down the page and
					// the inline start is the top, or the bottom when right
					// to left.
					rtl := table.Box.Style.Direction == DirectionRTL
					if table.Box.Style.WritingMode.Vertical() {
						// sideways-lr runs its inline axis upward, so its
						// inline start is the bottom (CSS Writing Modes 4
						// section 3.1).
						if table.Box.Style.WritingMode == WritingModeSidewaysLr {
							rtl = !rtl
						}
						edge := r.Y
						if rtl {
							edge = r.Y + r.H
						}
						if edge < y-0.5 || edge > y+f.H+0.5 {
							continue
						}
					} else {
						edge := r.X
						if rtl {
							edge = r.X + r.W
						}
						if edge < x-0.5 || edge > x+f.W+0.5 {
							continue
						}
					}
				}
				cells = append(cells, r)
			case DisplayTableRow, DisplayTableRowGroup, DisplayTableHeaderGroup, DisplayTableFooterGroup:
				stack = append(stack, frame{c, cx, cy})
			}
		}
	}
	// Cells come out in row-major order: by top edge, then left edge.
	sort.SliceStable(cells, func(i, j int) bool {
		if cells[i].Y != cells[j].Y {
			return cells[i].Y < cells[j].Y
		}
		return cells[i].X < cells[j].X
	})
	return cells, true
}

// withTextClip runs paint with everything cut to the glyph outlines of the
// box's text, for background-clip: text (CSS Backgrounds 4 section 3.5). A box
// with no text paints nothing.
// isShapeClip reports whether a background-clip is a shape rather than a box.
func (a Area) isShapeClip() bool {
	return a == AreaText || a == AreaBorderArea || a == AreaBorderAreaText
}

// withShapeClip paints through the shape background-clip names: the glyphs,
// the stroke of the border, or both (painted once through each, which is the
// union for the opaque fills such a clip is used with).
func (q *painter) withShapeClip(node NodeID, st *Style, g *boxGeom, idx int, a Area, paint func()) {
	if a == AreaText || a == AreaBorderAreaText {
		q.withTextClip(node, g, idx, paint)
	}
	if a == AreaBorderArea || a == AreaBorderAreaText {
		q.withBorderAreaClip(node, st, g, idx, paint)
	}
}

// withBorderAreaClip clips to the area the border paints: the ring between
// the border and padding edges, and for a double border only its outer and
// inner thirds (CSS Backgrounds 4 section 3.7).
func (q *painter) withBorderAreaClip(node NodeID, st *Style, g *boxGeom, idx int, paint func()) {
	rad, ks := g.rb, [4]float64{1, 1, 1, 1}
	if g.shp != nil {
		ks = g.shp.ks
		if g.shp.corners {
			rad = g.shp.rad
		}
	}
	if g.shp != nil && !g.shp.corners {
		// A border-shape paints its border as the ring between its contours,
		// or as the stroke of its one shape, and that is the border area.
		ring, rule := g.shp.borderRing()
		if q.l.PushClipPath(q.uid(node, partClip, 320+idx), ring, rule) != nil {
			return
		}
		paint()
		q.l.PopClip()
		return
	}
	if st != nil && g.shp == nil && borderAreaNeedsMask(st) {
		// Dashes, dots and a double line beside other styles cover only part
		// of the ring, so the border is drawn as the mask the background shows
		// through (CSS Backgrounds 4 section 3.7: the border area is what the
		// border paints).
		var sides [4]BorderSide
		for i := 0; i < 4; i++ {
			if w := g.bw[i]; w > 0 && st.BorderStyle[i] != BorderNone && st.BorderStyle[i] != BorderHidden {
				sides[i] = BorderSide{Style: st.BorderStyle[i], Width: w, Color: Color{A: 1}}
			}
		}
		if q.l.PushMask(q.uid(node, partMask, 320+idx)) != nil {
			return
		}
		if q.l.PushMaskLayer(q.uid(node, partMask, 340+idx), MaskAlpha, MaskCompositeAdd) == nil {
			q.l.DrawBorder(q.uid(node, partMask, 360+idx), g.bb, g.rb, sides)
			q.l.PopMaskLayer()
		}
		paint()
		q.l.PopMask()
		return
	}
	bw := [4]float64{g.bw[EdgeTop], g.bw[EdgeRight], g.bw[EdgeBottom], g.bw[EdgeLeft]}
	double := st != nil && st.BorderStyle[EdgeTop] == BorderDouble && st.BorderStyle[EdgeRight] == BorderDouble && st.BorderStyle[EdgeBottom] == BorderDouble && st.BorderStyle[EdgeLeft] == BorderDouble
	var pb PathBuilder
	// The two lines of a double border are whole device pixels wide, a third
	// of the width rounded, as the border itself is drawn.
	dpr := q.dpr
	var inner, outer [4]float64
	for i := range bw {
		d := bw[i] * dpr
		if d < 3 {
			// A double border thinner than three device pixels draws solid.
			double = false
			break
		}
		t := math.Max(math.Floor(d/3+0.5), 1) / d
		inner[i], outer[i] = bw[i]*(1-t), bw[i]*t
	}
	shapeContour(&pb, g.bb, rad, ks, [4]float64{})
	if double {
		shapeContour(&pb, g.bb, rad, ks, outer)
		shapeContour(&pb, g.bb, rad, ks, inner)
	}
	shapeContour(&pb, g.bb, rad, ks, bw)
	if q.l.PushClipPath(q.uid(node, partClip, 320+idx), pb.P, FillEvenOdd) != nil {
		return
	}
	paint()
	q.l.PopClip()
}

// borderAreaNeedsMask reports whether the border of st leaves gaps in its
// ring that a single clip shape cannot describe: a dashed or dotted side, or
// double sides beside others that are not.
func borderAreaNeedsMask(st *Style) bool {
	doubles := 0
	for i := 0; i < 4; i++ {
		switch st.BorderStyle[i] {
		case BorderDashed, BorderDotted:
			return true
		case BorderDouble:
			doubles++
		}
	}
	return doubles != 0 && doubles != 4
}

func (q *painter) withTextClip(node NodeID, g *boxGeom, idx int, paint func()) {
	if g.frag == nil {
		return
	}
	p, ok := q.textOutline(g.frag, g.fx, g.fy)
	if !ok || len(p.Verbs) == 0 {
		return
	}
	if q.l.PushClipPath(q.uid(node, partClip, 300+idx), p, FillNonZero) != nil {
		return
	}
	paint()
	q.l.PopClip()
}

// textOutline collects the outlines of all glyphs of the text fragments under
// f, in the space the fragment is painted in. ok is false when the outline
// would be larger than the bound.
func (q *painter) textOutline(f *Fragment, x, y float64) (Path, bool) {
	const maxCoords = 1 << 20
	var pb PathBuilder
	type frame struct {
		f    *Fragment
		x, y float64
	}
	stack := []frame{{f, x, y}}
	for len(stack) > 0 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := fr.f
		if c.Kind == FragText && c.Box != nil {
			met := q.p.fonts.resolve(c.Box.Style).metrics(c.Box.Style.FontSize)
			base := fr.y + met.ascent
			pen := fr.x
			for _, r := range c.Runs {
				if r.Face == nil {
					continue
				}
				k := r.Face.scale(r.Size)
				for i, gid := range r.Glyphs {
					gp, err := r.Face.OutlineFont().GlyphPath(onefontGlyph(gid))
					if err != nil {
						pen += r.Advances[i]
						continue
					}
					gx, gy := pen, base
					if r.OffsetX != nil {
						gx += r.OffsetX[i]
						gy += r.OffsetY[i]
					}
					appendGlyphPath(&pb, gp, gx, gy, k)
					pen += r.Advances[i]
					if len(pb.P.Coords) > maxCoords {
						return Path{}, false
					}
				}
			}
		}
		for i := len(c.Children) - 1; i >= 0; i-- {
			ch := c.Children[i]
			stack = append(stack, frame{ch, fr.x + ch.X, fr.y + ch.Y})
		}
	}
	return pb.P, true
}

// cellIsEmpty reports whether a table cell holds nothing visible: no box, no
// replaced content and no text beyond collapsible spaces (CSS 2.2 section
// 17.6.1.1).
func cellIsEmpty(f *Fragment) bool {
	stack := []*Fragment{f}
	for n := 0; len(stack) > 0 && n < 4096; n++ {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range cur.Children {
			switch ch.Kind {
			case FragText:
				for _, r := range ch.Text {
					if r != ' ' && r != '\t' && r != '\n' && r != '\r' && r != '\f' {
						return false
					}
				}
			case FragBox:
				return false
			default:
				stack = append(stack, ch)
			}
		}
	}
	return len(stack) == 0
}

// maxOutlineWalk bounds how many fragments an auto outline looks at.
const maxOutlineWalk = 1 << 16

// outlineExtent returns, in f's own coordinates, the union of the border
// boxes of the in-flow boxes, inline pieces and text below f. Positioned
// descendants and floats are rings of their own and are left out, and a
// box that clips its content hides what is inside it.
func outlineExtent(f *Fragment) rectSet {
	type item struct {
		f      *Fragment
		ox, oy float64
	}
	var r rectSet
	stack := []item{{f, 0, 0}}
	for n := 0; len(stack) > 0 && n < maxOutlineWalk; n++ {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range cur.f.Children {
			x, y := cur.ox+ch.X, cur.oy+ch.Y
			switch ch.Kind {
			case FragLine, FragColumn:
				// Not boxes of their own: only what they hold counts.
			case FragText:
				if ch.W > 0 && ch.H > 0 {
					r.add(x, y, x+ch.W, y+ch.H)
				}
				continue
			default:
				if st := ch.boxStyle(); st != nil && (st.Position == PositionAbsolute || st.Position == PositionFixed) {
					continue
				}
				r.add(x, y, x+ch.W, y+ch.H)
				if clipsContent(ch) {
					continue
				}
			}
			stack = append(stack, item{ch, x, y})
		}
	}
	return r
}
