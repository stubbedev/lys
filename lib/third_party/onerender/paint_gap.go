package onerender

import (
	"math"
	"sort"
)

// paintGapDecorations draws the decoration of the gutters of a grid or flex
// container (CSS Gap Decorations 1). It is painted like a border: above the
// container's background and border, below its content.
func (q *painter) paintGapDecorations(f *Fragment, geo *gapGeom, ox, oy float64) {
	gs := f.Box.Style.gap
	if fl := f.Box.Style.WritingMode.flow(); geo != nil && fl != flowHorizontal {
		g := *geo
		g.vert, g.cw, g.ch = fl, f.contH, f.contW
		geo = &g
	}
	if gs == nil || geo == nil || f.ghost {
		return
	}
	// rule-overlap: the later axis paints over the earlier one.
	order := [2]int{gapCol, gapRow}
	if gs.columnOverRow {
		order = [2]int{gapRow, gapCol}
	}
	cx, cy := ox+f.padL, oy+f.padT
	// A piece of a container cut by a column or page break shows the part of
	// the decoration inside it; the cut ends a segment like the edge of the
	// container does.
	win := [2]float64{math.Inf(-1), math.Inf(1)}
	if f.sliced {
		cy = oy + f.origPad - f.sliceS
		if f.Resumed {
			win[0] = f.sliceS - f.origPad
		}
		if f.Continued {
			win[1] = f.sliceS + f.H - f.origPad
		}
	}
	n := 0
	if f.clipX || f.clipY {
		// A container that clips shows the decoration only inside its padding box.
		st := f.Box.Style
		r := Rect{ox + borderUsed(st, EdgeLeft), oy + borderUsed(st, EdgeTop), f.W - borderUsed(st, EdgeLeft) - borderUsed(st, EdgeRight), f.H - borderUsed(st, EdgeTop) - borderUsed(st, EdgeBottom)}
		if !f.clipX {
			r.X, r.W = -ListMaxCoordinate/2, ListMaxCoordinate
		}
		if !f.clipY {
			r.Y, r.H = -ListMaxCoordinate/2, ListMaxCoordinate
		}
		q.l.SetNode(f.Node)
		if q.l.PushClipRect(q.uid(f.Node, partClip, 162), q.snapRect(r.X, r.Y, r.W, r.H)) == nil {
			defer q.l.PopClip()
		}
	}
	for _, a := range order {
		ax := &gs.axis[a]
		if !ax.visible() {
			continue
		}
		for si := range geo.strips[a] {
			s := &geo.strips[a][si]
			cy, win := cy, win
			if s.span && f.sliced {
				cy = oy + f.origPad - f.sliceE
				if f.Resumed {
					win[0] = f.sliceE - f.origPad
				}
				if f.Continued {
					win[1] = f.sliceE + f.H - f.origPad
				}
			}
			if a == gapRow && s.after != nil && f.sliced && geo.vert == flowHorizontal {
				// A break may have moved the item below the strip (a gap that
				// meets the end of a fragmentainer is truncated): the strip
				// stays against it.
				found := false
				for _, k := range f.Children {
					if k.Box == s.after && k.Kind == FragBox {
						found = true
						moved := *s
						d := k.Y - boxMargin(k, f.W, EdgeTop) + f.sliceS - f.origPad - s.hi
						moved.lo, moved.hi = s.lo+d, s.hi+d
						s = &moved
						break
					}
				}
				if !found && f.Continued {
					// The item below is in the next fragmentainer: the gap lies
					// at the break and carries no rule.
					continue
				}
			}
			if a == gapRow && (s.lo+s.hi)/2 < win[0] || a == gapRow && (s.lo+s.hi)/2 >= win[1] {
				continue
			}
			if a == gapRow && f.sliced && (f.Continued && s.hi >= win[1]-1e-6 || f.Resumed && s.lo <= win[0]+1e-6) {
				// A gap that ends where the box breaks is cut off by the break
				// (CSS Fragmentation 3 section 5.2) and carries no rule.
				continue
			}
			if s.free && f.sliced {
				// A fragmented flex container decorates only gaps that were set
				// (observed in browsers).
				continue
			}
			tot := geo.total[a]
			if s.total > 0 {
				tot = s.total
			}
			w := ax.widthAt(s.idx, tot)
			style := ax.styleAt(s.idx, tot)
			if style == BorderNone || style == BorderHidden || !(w > 0) {
				continue
			}
			col := ax.colorAt(s.idx, tot)
			for _, seg := range gapSegments(gs, geo, a, s, win) {
				if !(seg.e > seg.s) || n >= 1<<16 {
					continue
				}
				mid := float64((s.lo + s.hi) / 2)
				// the rule in the frame the geometry was recorded in
				var lx, ly, lw, lh float64
				if a == gapCol {
					lx, ly, lw, lh = mid-float64(w/2), seg.s, w, seg.e-seg.s
				} else {
					lx, ly, lw, lh = seg.s, mid-float64(w/2), seg.e-seg.s, w
				}
				tall := a == gapCol
				if geo.vert != flowHorizontal {
					lx, ly, lw, lh = geo.physical(lx, ly, lw, lh)
					tall = !tall
				}
				r := q.snapRect(cx+lx, cy+ly, lw, lh)
				if tall {
					r.W = w
				} else {
					r.H = w
				}
				q.l.SetNode(f.Node)
				id := q.uid(f.Node, partGapRule, a<<14|n&0x3fff)
				n++
				if style == BorderSolid {
					q.l.FillRect(id, r, SolidPaint(col))
					continue
				}
				// Gap decorations follow the collapsing border model: inset
				// draws as ridge and outset as groove.
				switch style {
				case BorderInset:
					style = BorderRidge
				case BorderOutset:
					style = BorderGroove
				}
				side := BorderSide{Style: style, Width: w, Color: col}
				if tall {
					q.l.DrawBorder(id, r, Radii{}, [4]BorderSide{{}, {}, {}, side})
				} else {
					q.l.DrawBorder(id, r, Radii{}, [4]BorderSide{{}, {}, side, {}})
				}
			}
		}
	}
}

// gapEnd is a segment endpoint while segments are formed: where it lies, and
// the join it sits at (nil at the bounds of the run).
type gapEnd struct {
	at   float64
	join *gapJoin
}

// gapBehaviour resolves rule-break and rule-visibility-items for the axis of a
// container of the given kind (CSS Gap Decorations 1 sections 3.2 and 3.4).
func gapBehaviour(ax *gapAxis, geo *gapGeom, a int) (brk, vis uint8) {
	kind := geo.kind
	brk, vis = ax.brk, ax.vis
	switch kind {
	case gapFlex:
		if brk == gapBreakNormal {
			brk = gapBreakNone
		}
		vis = gapVisAll
	case gapMulticol:
		if brk == gapBreakNormal {
			brk = gapBreakNone
			if a == gapCol {
				brk = gapBreakIntersection
			}
		}
		if vis == gapVisNormal {
			vis = gapVisAll
			if a == gapCol {
				vis = gapVisBetween
			}
		}
	default:
		if vis == gapVisNormal {
			vis = gapVisAll
		}
	}
	return brk, vis
}

// gapCellPainted says whether the decoration shows along a cell: not where an
// item crosses the gutter (unless nothing breaks the decoration), and where the
// items next to it satisfy rule-visibility-items.
func gapCellPainted(brk, vis uint8, c *gapCell) bool {
	if c.span && brk != gapBreakNone {
		return false
	}
	switch vis {
	case gapVisAround:
		return c.occ[0] || c.occ[1]
	case gapVisBetween:
		return c.occ[0] && c.occ[1]
	}
	return true
}

// gapSegments forms the decoration segments of a strip (CSS Gap Decorations 1
// section 3.1.2): runs of painted cells, cut at joins where the break
// behaviour says so, then moved by the insets.
func gapSegments(gs *gapStyle, geo *gapGeom, a int, s *gapStrip, win [2]float64) []gapSegment {
	ax := &gs.axis[a]
	cross := &gs.axis[1-a]
	if len(s.cells) == 0 {
		return nil
	}
	brk, vis := gapBehaviour(ax, geo, a)
	painted := func(c *gapCell) bool { return gapCellPainted(brk, vis, c) }
	// In a grid lanes container the visibility of the items is judged over
	// a whole segment unless the rule breaks at every intersection.
	wholeSeg := geo.kind == gapLanes && brk != gapBreakIntersection && vis != gapVisAll && vis != gapVisNormal
	if wholeSeg {
		painted = func(c *gapCell) bool { return gapCellPainted(brk, gapVisAll, c) }
	}
	// crossed says another decoration segment is present at a join: the
	// crossing gutter has a painted cell next to it.
	crossed := func(j *gapJoin) bool {
		if j == nil || !(j.cross[0] || j.cross[1]) {
			return false
		}
		if geo.kind != gapGrid {
			return true
		}
		strips := geo.strips[1-a]
		if j.idx < 0 || j.idx >= len(strips) {
			return false
		}
		cs := &strips[j.idx]
		cb, cv := gapBehaviour(cross, geo, 1-a)
		k := s.idx
		if geo.rev[1-a] {
			k = len(cs.cells) - 2 - k
		}
		for _, i := range [2]int{k, k + 1} {
			if i >= 0 && i < len(cs.cells) && gapCellPainted(cb, cv, &cs.cells[i]) {
				return true
			}
		}
		return false
	}
	var out []gapSegment
	n := len(s.cells)
	for i := 0; i < n; i++ {
		if !painted(&s.cells[i]) {
			continue
		}
		start := i
		// Without breaks a decoration runs on through every join between
		// painted cells.
		for i+1 < n && painted(&s.cells[i+1]) && !(brk == gapBreakIntersection && (s.joins[i].cross[0] || s.joins[i].cross[1])) {
			i++
		}
		if wholeSeg {
			shown := false
			for k := start; k <= i; k++ {
				shown = shown || gapCellPainted(brk, vis, &s.cells[k])
			}
			if !shown {
				continue
			}
		}
		sj, ej := s.edge[0], s.edge[1]
		if start > 0 {
			sj = &s.joins[start-1]
		}
		if i+1 < n {
			ej = &s.joins[i]
		}
		lowE := gapEnd{at: s.cells[start].a, join: sj}
		highE := gapEnd{at: s.cells[i].b, join: ej}
		lowX, highX := crossed(sj), crossed(ej)
		if a == gapCol {
			if lowE.at >= win[1] || highE.at <= win[0] {
				continue
			}
			// a cut ends the segment as a cap
			if lowE.at < win[0] {
				lowE, lowX = gapEnd{at: win[0]}, false
			}
			if highE.at > win[1] {
				highE, highX = gapEnd{at: win[1]}, false
			} else if geo.kind == gapGrid && ej != nil && ej.a <= win[1]+1e-6 && ej.b > win[1]+1e-6 && !math.IsInf(win[1], 1) {
				// The break falls inside the gap that ends the segment: the
				// segment runs on to the break.
				highE, highX = gapEnd{at: win[1]}, false
			}
			if geo.kind == gapGrid && lowE.at >= win[0] && sj != nil && sj.b >= win[0]-1e-6 && sj.a < win[0]-1e-6 && !math.IsInf(win[0], -1) {
				lowE, lowX = gapEnd{at: win[0]}, false
			}
		}
		low := apply(ax, cross, geo.total[1-a], geo.rev[a], lowE, lowX, true)
		high := apply(ax, cross, geo.total[1-a], geo.rev[a], highE, highX, false)
		out = append(out, gapSegment{low, high})
	}
	if geo.kind == gapFlex && len(out) > 1 {
		// Segments of a flex container that overlap after their insets are
		// painted as one, so a translucent decoration shows no seam.
		sort.Slice(out, func(i, j int) bool { return out[i].s < out[j].s })
		m := out[:1]
		for _, g := range out[1:] {
			if last := &m[len(m)-1]; g.s <= last.e {
				last.e = math.Max(last.e, g.e)
			} else {
				m = append(m, g)
			}
		}
		out = m
	}
	return out
}

// apply moves a segment endpoint by the inset that applies to it. An endpoint
// at a join where another decoration is present is a junction endpoint, any
// other a cap (section 3.3).
func apply(ax, cross *gapAxis, crossN int, rev bool, e gapEnd, junction, isLow bool) float64 {
	// the run starts at its low end unless it is reversed
	isStart := isLow != rev
	if !ax.hasInsets {
		return e.at
	}
	var in gapInset
	switch {
	case isStart && junction:
		in = ax.inset[insetJunctionStart]
	case isStart:
		in = ax.inset[insetCapStart]
	case junction:
		in = ax.inset[insetJunctionEnd]
	default:
		in = ax.inset[insetCapEnd]
	}
	crossW := 0.0
	if e.join != nil {
		crossW = e.join.b - e.join.a
	}
	var d float64
	switch {
	case in.join:
		if junction {
			d = -(float64(crossW/2) + float64(crossRuleWidth(cross, e.join, crossN)/2))
		}
	default:
		d = in.l.Resolve(crossW)
		if math.IsNaN(d) {
			d = 0
		}
	}
	// a positive inset moves the endpoint towards the other end
	if isLow {
		return e.at + d
	}
	return e.at - d
}

// crossRuleWidth is the width of the decoration of the gutter crossing at a
// join, 0 when there is none.
func crossRuleWidth(cross *gapAxis, j *gapJoin, n int) float64 {
	if j == nil || j.idx < 0 {
		return 0
	}
	if j.n > 0 {
		n = j.n
	}
	return cross.widthAt(j.idx, n)
}
