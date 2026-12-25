package onerender

import (
	"math"

	"recursiveai.org/go/onefont"
)

// isMarker reports whether f is the box of a marker.
func (t *Tree) isMarker(f *Fragment) bool {
	return f.Node != NoNode && t.nodes[f.Node].pseudo == PseudoMarker || f.Box != nil && f.Box.summaryMarker
}

// paintMarkerShape draws the shape of a list marker whose type is a symbol
// (disc, circle, square, disclosure-open, disclosure-closed). Text and image
// markers are ordinary content of the marker box and paint through it.
//
// The geometry is what browsers draw (observed in browsers): with the rounded
// ascent A of the marker's font, the shape is (2A/3+1)/2 px wide, sits A/2+4 px
// before the content edge of the item, and its top is A/2 above the first
// baseline, all in whole device pixels.
func (q *painter) paintMarkerShape(f *Fragment, x, y float64) {
	t := q.p.tree
	if f.parent == nil {
		return
	}
	// The default summary of a details element has no ::marker node: its
	// marker box says what it is.
	if !f.Box.summaryMarker {
		owner, which := t.PseudoOf(f.Node)
		if which != PseudoMarker || f.Node != t.PseudoNode(owner, PseudoMarker) {
			return
		}
	}
	item := f.parent
	if item.Box == nil || len(f.Children) > 0 {
		return
	}
	ist := item.Box.Style
	typ := ist.ListStyleType
	if !isSymbolStyle(typ) || f.Box.Style.Display == DisplayNone {
		return
	}
	if c := trimSpace(f.Box.Style.Content); c != "" && c != "normal" {
		return
	}
	mst := f.Box.Style
	ms := q.p.fonts.resolve(mst).metrics(mst.FontSize)
	a := int(ms.ascent)
	d := float64((a*2/3 + 1) / 2)
	if d <= 0 {
		return
	}
	gap := float64(a/2 + 4)

	// The first baseline of the item, in the item's own coordinates.
	itemY := y - f.Y
	base, ok := firstLineBaseline(item, f)
	if ist.Display == DisplayInlineListItem {
		// An inline list item's marker is an inline-block with no lines of
		// its own: its bottom margin edge sits on the baseline of the line
		// it is in (CSS 2.2 section 10.8.1).
		base, ok = f.Y+f.H, true
	}
	if !ok {
		lh := lineHeightOf(ist, ms)
		up, _ := leadingAD(ms, lh)
		base = item.padT + up
	}
	left := x + f.W - gap - d
	if ist.Direction == DirectionRTL {
		left = x + gap
	}
	top := itemY + base - float64(a/2)
	r := Rect{X: q.snap(left), Y: q.snap(top), W: d, H: d}
	col := f.Box.Style.Color
	if f.Box.Style.HasTextFill {
		col = f.Box.Style.TextFill
	}
	p := SolidPaint(col)
	node := f.Node
	q.l.SetNode(node)
	switch typ {
	case "disc":
		q.l.FillRoundedRect(q.uid(node, partMarker, 0), r, Radii{d / 2, d / 2, d / 2, d / 2, d / 2, d / 2, d / 2, d / 2}, p)
	case "square":
		q.l.FillRect(q.uid(node, partMarker, 0), r, p)
	case "circle":
		// A one px ring centred on the shape's edge.
		o := Rect{X: r.X - 0.75, Y: r.Y - 0.75, W: d + 1.5, H: d + 1.5}
		h := o.W / 2
		s := BorderSide{Style: BorderSolid, Width: 1, Color: col}
		q.l.DrawBorder(q.uid(node, partMarker, 0), o, Radii{h, h, h, h, h, h, h, h}, [4]BorderSide{s, s, s, s})
	default:
		var b PathBuilder
		if typ == "disclosure-open" {
			b.MoveTo(r.X, r.Y+float64(d*0.25))
			b.LineTo(r.X+d, r.Y+float64(d*0.25))
			b.LineTo(r.X+float64(d/2), r.Y+float64(d*0.9))
		} else {
			b.MoveTo(r.X+float64(d*0.15), r.Y)
			b.LineTo(r.X+float64(d*0.85), r.Y+float64(d/2))
			b.LineTo(r.X+float64(d*0.15), r.Y+d)
		}
		b.Close()
		q.l.FillPath(q.uid(node, partMarker, 0), b.P, FillNonZero, p)
	}
}

// firstLineBaseline returns the first baseline inside an item fragment, below
// its border-box top, skipping the marker. ok is false when the item has no
// line box (an empty item). The walk is iterative and visits a bounded number
// of fragments.
func firstLineBaseline(item, skip *Fragment) (float64, bool) {
	type frame struct {
		f   *Fragment
		off float64
	}
	stack := []frame{{item, 0}}
	for visited := 0; len(stack) > 0 && visited < 4096; visited++ {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := fr.f
		if c == skip {
			continue
		}
		if c.Kind == FragLine {
			return fr.off + c.baseline, true
		}
		// The columns of a multi-column item hold its lines.
		if c != item && c.Kind != FragColumn && (c.Kind != FragBox || c.Box == nil || c.Box.Style.Position != PositionStatic || c.Box.Style.Float != FloatNone) {
			continue
		}
		for i := len(c.Children) - 1; i >= 0; i-- {
			k := c.Children[i]
			stack = append(stack, frame{k, fr.off + k.Y})
		}
	}
	return 0, false
}

// paintColumnRules draws the rules between the columns of a multi-column
// container (CSS Multi-column 1 section 4.1). A rule sits in the middle of
// the gap between two adjacent columns of one row of columns and is as tall
// as the columns; no rule is drawn beside an empty column. The rule is
// painted like a border on the container, above its background and below its
// content.
func (q *painter) paintColumnRules(f *Fragment, ox, oy float64) {
	st := f.Box.Style
	if st.ColumnRuleStyle == BorderNone || st.ColumnRuleStyle == BorderHidden || !(st.ColumnRuleWidth > 0) {
		return
	}
	w := math.Max(math.Floor(float64(st.ColumnRuleWidth*q.dpr)), 1) / q.dpr
	// With a definite height the last row of columns reaches the bottom of
	// the content box (observed in browsers), however far balancing filled.
	last := 0.0
	for _, c := range f.Children {
		if c.Kind == FragColumn {
			last = math.Max(last, c.Y+c.H)
		}
	}
	var prev *Fragment
	n := 0
	for _, c := range f.Children {
		if c.Kind != FragColumn {
			continue
		}
		if prev != nil && prev.Y == c.Y && len(prev.Children) > 0 && len(c.Children) > 0 && n < 4096 {
			lo, hi := prev, c
			if lo.X > hi.X {
				lo, hi = hi, lo
			}
			mid := ox + float64((lo.X+lo.W+hi.X)/2)
			h := c.H
			if f.contHDef && c.Y+c.H == last {
				h = math.Max(h, f.padT+f.contH-c.Y)
			}
			r := q.snapRect(mid-float64(w/2), oy+c.Y, w, h)
			r.W = w
			q.l.SetNode(f.Node)
			col := st.ColumnRuleColor
			if st.ColumnRuleStyle == BorderSolid {
				q.l.FillRect(q.uid(f.Node, partColumnRule, n), r, SolidPaint(col))
			} else {
				// Rules follow the collapsing border model (CSS Multi-column 1
				// section 4.2).
				side := BorderSide{Style: st.ColumnRuleStyle.shared(), Width: w, Color: col}
				q.l.DrawBorder(q.uid(f.Node, partColumnRule, n), r, Radii{}, [4]BorderSide{{}, {}, {}, side})
			}
			n++
		}
		prev = c
	}
}

// appendGlyphPath adds a glyph outline, scaled by k and moved to the pen
// position (x, y) on the baseline; font units run up, the page runs down.
func appendGlyphPath(pb *PathBuilder, p onefont.Path, x, y, k float64) {
	pt := func(q onefont.Point) (float64, float64) {
		return x + float64(float64(q.X)*k), y - float64(float64(q.Y)*k)
	}
	for _, s := range p.Segments {
		switch s.Kind {
		case onefont.PathMove:
			px, py := pt(s.Pts[0])
			pb.MoveTo(px, py)
		case onefont.PathLine:
			px, py := pt(s.Pts[0])
			pb.LineTo(px, py)
		case onefont.PathQuad:
			cx, cy := pt(s.Pts[0])
			px, py := pt(s.Pts[1])
			pb.QuadTo(cx, cy, px, py)
		case onefont.PathCubic:
			c1x, c1y := pt(s.Pts[0])
			c2x, c2y := pt(s.Pts[1])
			px, py := pt(s.Pts[2])
			pb.CubicTo(c1x, c1y, c2x, c2y, px, py)
		case onefont.PathClose:
			pb.Close()
		}
	}
}

func onefontGlyph(g uint16) onefont.GlyphID { return onefont.GlyphID(g) }
