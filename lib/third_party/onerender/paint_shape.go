package onerender

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// shapeGeom is the shaped outline of a box: what border-shape or a shaped
// corner (corner-shape) makes of its border edge and padding edge.
type shapeGeom struct {
	// outer and inner are the border edge and the padding edge. In stroke
	// mode of border-shape there is no inner edge: outer is the path the
	// border is stroked along.
	outer, inner Path
	hasInner     bool
	// stroke is set for a border-shape with one shape.
	stroke bool
	// strokeW is the width of that stroke.
	strokeW float64
	// corners is set for corner-shape: the contour can be rebuilt for another
	// edge (shadow spread, outline).
	corners bool
	rad     Radii
	ks      [4]float64
	bb      Rect
	// oRect and oRad describe the outer edge when it is a plain rounded
	// rectangle (a circle, ellipse or inset shape), which the rectangle
	// primitives draw exactly; iRect and iRad the inner edge likewise.
	oRect, iRect Rect
	oRad, iRad   Radii
	oR, iR       bool
}

// shapedBox reports whether the style asks for a shaped outline.
func shapedBox(st *Style) bool {
	return st.Paint.BorderShape != nil || st.Paint.CornerShaped
}

// buildShape computes the shaped outline of the box g describes and, when it
// has one, makes g paint through paths: the radii of the plain rounded box
// are dropped, because the contour stands for them.
func (q *painter) buildShape(f *Fragment, st *Style, g *boxGeom) {
	ps := &st.Paint
	if bs := ps.BorderShape; bs != nil {
		// CSS Borders 4 section 7.5.1: border-radius and corner-shape are
		// ignored when border-shape is set.
		sg := &shapeGeom{stroke: bs.Stroke, bb: g.bb}
		var pb PathBuilder
		if !q.borderShapePath(&pb, &bs.Outer, bs.OuterBox, f, st, g) {
			return
		}
		sg.outer = pb.P
		sg.oRect, sg.oRad, sg.oR = q.borderShapeRRect(&bs.Outer, bs.OuterBox, f, st, g)
		if !bs.Stroke {
			var ib PathBuilder
			if !q.borderShapePath(&ib, &bs.Inner, bs.InnerBox, f, st, g) {
				return
			}
			sg.inner, sg.hasInner = ib.P, true
			sg.iRect, sg.iRad, sg.iR = q.borderShapeRRect(&bs.Inner, bs.InnerBox, f, st, g)
		} else {
			side := relevantBorderSide(st)
			if st.BorderStyle[side] != BorderNone && st.BorderStyle[side] != BorderHidden {
				sg.strokeW = g.bw[side]
			}
		}
		g.shp = sg
		g.rb, g.rp, g.rc = Radii{}, Radii{}, Radii{}
		return
	}
	if g.rb.IsZero() {
		return
	}
	sg := &shapeGeom{corners: true, rad: g.rb, ks: ps.CornerShape, bb: g.bb, hasInner: true}
	var ob, ib PathBuilder
	shapeContour(&ob, g.bb, g.rb, ps.CornerShape, [4]float64{})
	shapeContour(&ib, g.bb, g.rb, ps.CornerShape, [4]float64{g.bw[EdgeTop], g.bw[EdgeRight], g.bw[EdgeBottom], g.bw[EdgeLeft]})
	sg.outer, sg.inner = ob.P, ib.P
	g.shp = sg
	g.rb, g.rp, g.rc = Radii{}, Radii{}, Radii{}
}

// borderShapeRRect reports the rounded rectangle a circle, ellipse or inset
// shape of a border-shape stands for.
func (q *painter) borderShapeRRect(c *ClipShape, box Area, f *Fragment, st *Style, g *boxGeom) (Rect, Radii, bool) {
	if c.Kind != ClipShapeInset && c.Kind != ClipShapeCircle && c.Kind != ClipShapeEllipse {
		return Rect{}, Radii{}, false
	}
	ref := q.borderShapeRef(box, st, g)
	W, H := ref.W, ref.H
	if c.Kind == ClipShapeInset {
		t, r, b, l := c.Args[0].Resolve(H), c.Args[1].Resolve(W), c.Args[2].Resolve(H), c.Args[3].Resolve(W)
		rect := Rect{ref.X + l, ref.Y + t, W - l - r, H - t - b}
		var rad Radii
		for i := 0; i < 4; i++ {
			rad[2*i], rad[2*i+1] = c.Round[2*i].Resolve(W), c.Round[2*i+1].Resolve(H)
		}
		return rect, rad.Limit(rect.W, rect.H), rect.W > 0 && rect.H > 0
	}
	cx, cy, rx, ry := clipEllipse(c, ref)
	return Rect{cx - rx, cy - ry, 2 * rx, 2 * ry}, Radii{rx, ry, rx, ry, rx, ry, rx, ry}, rx > 0 && ry > 0
}

// borderShapePath builds one basic shape of a border-shape against its
// geometry box.
func (q *painter) borderShapePath(pb *PathBuilder, c *ClipShape, box Area, f *Fragment, st *Style, g *boxGeom) bool {
	return clipShapePath(pb, c, q.borderShapeRef(box, st, g))
}

// borderShapeRef is the rectangle of a geometry box.
func (q *painter) borderShapeRef(box Area, st *Style, g *boxGeom) Rect {
	var ref Rect
	switch box {
	case AreaPadding:
		ref = g.pb
	case AreaContent:
		ref = g.cb
	case AreaMargin:
		m := func(e Edge) float64 {
			if l := st.Margin[e]; l.Kind == LengthPx {
				return l.Px
			}
			return 0
		}
		ref = Rect{g.bb.X - m(EdgeLeft), g.bb.Y - m(EdgeTop), g.bb.W + m(EdgeLeft) + m(EdgeRight), g.bb.H + m(EdgeTop) + m(EdgeBottom)}
	case areaHalfBorder:
		ref = Rect{g.bb.X + float64(g.bw[EdgeLeft]/2), g.bb.Y + float64(g.bw[EdgeTop]/2), g.bb.W - float64((g.bw[EdgeLeft]+g.bw[EdgeRight])/2), g.bb.H - float64((g.bw[EdgeTop]+g.bw[EdgeBottom])/2)}
	default:
		ref = g.bb
	}
	return ref
}

// clipShapePath builds the path of an inset(), circle(), ellipse(),
// polygon() or path() against its reference box. It reports false for a
// shape it cannot build.
func clipShapePath(pb *PathBuilder, c *ClipShape, ref Rect) bool {
	W, H := ref.W, ref.H
	round := [4]float64{1, 1, 1, 1}
	switch c.Kind {
	case ClipShapeInset:
		t, r, b, l := c.Args[0].Resolve(H), c.Args[1].Resolve(W), c.Args[2].Resolve(H), c.Args[3].Resolve(W)
		rect := Rect{ref.X + l, ref.Y + t, W - l - r, H - t - b}
		if !(rect.W > 0 && rect.H > 0) {
			// the insets leave nothing: an empty shape
			pb.MoveTo(ref.X, ref.Y)
			pb.LineTo(ref.X, ref.Y)
			pb.Close()
			return true
		}
		var rad Radii
		for i := 0; i < 4; i++ {
			rad[2*i], rad[2*i+1] = c.Round[2*i].Resolve(W), c.Round[2*i+1].Resolve(H)
		}
		shapeContour(pb, rect, rad.Limit(rect.W, rect.H), round, [4]float64{})
		return true
	case ClipShapeCircle, ClipShapeEllipse:
		cx, cy, rx, ry := clipEllipse(c, ref)
		rect := Rect{cx - rx, cy - ry, 2 * rx, 2 * ry}
		shapeContour(pb, rect, Radii{rx, ry, rx, ry, rx, ry, rx, ry}, round, [4]float64{})
		return true
	case ClipShapePolygon:
		if c.PolyRound.Resolve(0) > 0 && len(c.Pts) >= 6 {
			roundedPolygon(pb, c, ref)
			return true
		}
		for i := 0; i+1 < len(c.Pts); i += 2 {
			px, py := ref.X+c.Pts[i].Resolve(W), ref.Y+c.Pts[i+1].Resolve(H)
			if i == 0 {
				pb.MoveTo(px, py)
			} else {
				pb.LineTo(px, py)
			}
		}
		pb.Close()
		return len(c.Pts) >= 2
	case ClipShapeShape:
		return shapeFunctionPath(pb, c.PathData, ref)
	case ClipShapePath:
		return parseSVGPath(c.PathData, ref.X, ref.Y, pb)
	}
	return false
}

// clipRegion returns the path the background, and what an overflow clip,
// keeps: the border edge, or the padding edge when inner is set.
func (sg *shapeGeom) clipPath(inner bool) Path {
	if inner && sg.hasInner {
		return sg.inner
	}
	if inner && sg.stroke && sg.strokeW > 0 {
		// The inner edge of a stroked border is half its width inside the
		// path.
		return sg.growPath(-sg.strokeW / 2)
	}
	return sg.outer
}

// ringPath returns the area between two paths as one even-odd path.
func ringPath(outer, inner Path) Path {
	var pb PathBuilder
	pb.P.Verbs = append(pb.P.Verbs, outer.Verbs...)
	pb.P.Coords = append(pb.P.Coords, outer.Coords...)
	pb.P.Verbs = append(pb.P.Verbs, inner.Verbs...)
	pb.P.Coords = append(pb.P.Coords, inner.Coords...)
	return pb.P
}

// translatePath returns p moved by (dx, dy).
func translatePath(p Path, dx, dy float64) Path {
	o := Path{Verbs: append([]PathVerb(nil), p.Verbs...), Coords: make([]float64, len(p.Coords))}
	for i := 0; i+1 < len(p.Coords); i += 2 {
		o.Coords[i], o.Coords[i+1] = p.Coords[i]+dx, p.Coords[i+1]+dy
	}
	return o
}

// growPath returns p moved out by d on every side: a shaped corner is
// rebuilt as an expanded contour (CSS Borders 4 section 3.9.4: shadows and
// clip margins use the contour at an inset); any other path is scaled about
// the centre of its bounds.
func (sg *shapeGeom) growPath(d float64) Path {
	if sg.corners {
		var pb PathBuilder
		shapeContour(&pb, sg.bb, sg.rad, sg.ks, [4]float64{-d, -d, -d, -d})
		return pb.P
	}
	if sg.oR && sg.oRect.W > 0 && sg.oRect.H > 0 {
		// A rounded rectangle, circle or ellipse grows by its own radii, not by
		// scaling, which would stretch the corners (CSS Borders 4 section 3).
		var pb PathBuilder
		shapeContour(&pb, sg.oRect, sg.oRad, [4]float64{1, 1, 1, 1}, [4]float64{-d, -d, -d, -d})
		return pb.P
	}
	if o, ok := offsetPolygon(sg.outer, d); ok {
		return o
	}
	b := sg.outer.Bounds()
	if !(b.W > 0 && b.H > 0) {
		return sg.outer
	}
	sx, sy := (b.W+2*d)/b.W, (b.H+2*d)/b.H
	cx, cy := b.X+float64(b.W/2), b.Y+float64(b.H/2)
	o := Path{Verbs: append([]PathVerb(nil), sg.outer.Verbs...), Coords: make([]float64, len(sg.outer.Coords))}
	for i := 0; i+1 < len(o.Coords); i += 2 {
		o.Coords[i] = cx + float64((sg.outer.Coords[i]-cx)*sx)
		o.Coords[i+1] = cy + float64((sg.outer.Coords[i+1]-cy)*sy)
	}
	return o
}

// borderRing returns the path the border fills: the area between the
// contours, or the stroke of a border-shape with one shape.
func (sg *shapeGeom) borderRing() (Path, FillRule) {
	if sg.stroke {
		return strokePath(sg.outer, sg.strokeW), FillNonZero
	}
	return ringPath(sg.outer, sg.inner), FillEvenOdd
}

// paintDecorShaped paints the decoration of a box with a shaped outline
// (CSS Borders 4 sections 3.9.4 and 7.5): shadows, background and border
// follow the contours.
func (q *painter) paintDecorShaped(node NodeID, st *Style, g *boxGeom, skipBG bool) {
	ps := &st.Paint
	l := q.l
	sg := g.shp
	l.SetNode(node)
	if len(ps.Backdrop) > 0 && node != q.rootFrag().Node {
		var rp PathBuilder
		rp.P = sg.outer
		if l.PushClipPath(q.uid(node, partClip, 390), sg.outer, FillNonZero) == nil {
			l.DrawBackdropFilter(q.uid(node, partBackdrop, 0), g.bb, Radii{}, ps.Backdrop)
			l.PopClip()
		}
	}
	for i := len(ps.BoxShadow) - 1; i >= 0; i-- {
		if s := ps.BoxShadow[i]; !s.Inset {
			q.shapedOuterShadow(node, i, s, g)
		}
	}
	if !skipBG {
		// As observed in browsers, a border-shape with two shapes keeps the
		// background inside the inner shape; the border covers the rest.
		inner := sg.hasInner && !sg.corners
		if n := len(ps.Layers); n > 0 && ps.Layers[n-1].Clip == AreaPadding && sg.hasInner {
			inner = true
		}
		pushed := false
		borderArea := false
		for i := range ps.Layers {
			if c := ps.Layers[i].Clip; c == AreaBorderArea || c == AreaBorderAreaText {
				borderArea = true
			}
		}
		if borderArea && sg.stroke && !inner {
			// The border area of a stroked shape reaches half the stroke
			// outside the path, so a layer clipped to it must not be kept
			// inside the path first (CSS Backgrounds 4 section 3.7).
			pushed = l.PushClipPath(q.uid(node, partClip, 391), sg.outerEdge(), FillNonZero) == nil
		} else if r, rad, ok := sg.rrectEdge(inner); ok {
			// a plain rounded rectangle clips exactly, without a polygon
			pushed = l.PushClipRoundedRect(q.uid(node, partClip, 391), r, rad) == nil
		} else {
			cp := sg.clipPath(inner)
			if !inner && sg.corners && sg.ks[0] >= 0 && sg.ks[1] >= 0 && sg.ks[2] >= 0 && sg.ks[3] >= 0 && q.bordersHideEdge(st, g) {
				// Pull the background edge in under the border (see bleedAvoid); a
				// concave corner has no outer edge to pull in.
				cp = sg.growPath(-1 / q.dpr)
			}
			pushed = l.PushClipPath(q.uid(node, partClip, 391), cp, FillNonZero) == nil
		}
		if pushed {
			q.paintBackground(node, st, g, false)
			l.PopClip()
		} else {
			q.paintBackground(node, st, g, false)
		}
	}
	for i := len(ps.BoxShadow) - 1; i >= 0; i-- {
		if s := ps.BoxShadow[i]; s.Inset {
			q.shapedInsetShadow(node, i, s, g)
		}
	}
	q.paintShapedBorder(node, st, g)
}

// shapedOuterShadow casts an outer box shadow from the outer contour: as if
// the shape were opaque, spread, offset and blurred, and kept outside the
// shape (CSS Borders 4 section 7.5.2; CSS Backgrounds 3 section 7.1).
func (q *painter) shapedOuterShadow(node NodeID, i int, s ShadowSpec, g *boxGeom) {
	if s.Color.A <= 0 {
		return
	}
	l := q.l
	sg := g.shp
	if sg.oR {
		r, rad := sg.oRect, sg.oRad
		if h := float64(sg.strokeW / 2); sg.stroke && h > 0 {
			// the border edge of a stroked border is half the stroke outside the path
			r = Rect{r.X - h, r.Y - h, r.W + 2*h, r.H + 2*h}
			for k := range rad {
				if rad[k] > 0 {
					rad[k] += h
				}
			}
		}
		l.DrawShadow(q.uid(node, partShadow, i), r, rad, ShadowData{Color: s.Color, Offset: [2]float64{s.X, s.Y}, Blur: s.Blur, Spread: s.Spread})
		return
	}
	edge := sg.outerEdge()
	reach := float64(3*s.Blur) + math.Abs(s.X) + math.Abs(s.Y) + math.Abs(s.Spread) + 8
	b := edge.Bounds()
	big := Rect{b.X - reach, b.Y - reach, b.W + 2*reach, b.H + 2*reach}
	var pb PathBuilder
	pb.MoveTo(big.X, big.Y)
	pb.LineTo(big.X+big.W, big.Y)
	pb.LineTo(big.X+big.W, big.Y+big.H)
	pb.LineTo(big.X, big.Y+big.H)
	pb.Close()
	region := ringPath(pb.P, edge)
	if l.PushClipPath(q.uid(node, partShadow, 100+i), region, FillEvenOdd) != nil {
		return
	}
	filtered := s.Blur > 0 && l.PushFilter(q.uid(node, partShadow, 140+i), []FilterOp{{Kind: FilterBlur, A: s.Blur / 2}}) == nil
	p := edge
	if s.Spread != 0 {
		p = sg.growPath(s.Spread + float64(sg.strokeW/2))
	}
	l.FillPath(q.uid(node, partShadow, 180+i), translatePath(p, s.X, s.Y), FillNonZero, SolidPaint(s.Color))
	if filtered {
		l.PopFilter()
	}
	l.PopClip()
}

// shapedInsetShadow casts an inner shadow as if everything outside the
// padding edge were opaque.
func (q *painter) shapedInsetShadow(node NodeID, i int, s ShadowSpec, g *boxGeom) {
	if s.Color.A <= 0 {
		return
	}
	l := q.l
	sg := g.shp
	if sg.hasInner && sg.iR {
		l.DrawShadow(q.uid(node, partInset, i), sg.iRect, sg.iRad, ShadowData{Color: s.Color, Offset: [2]float64{s.X, s.Y}, Blur: s.Blur, Spread: s.Spread, Inset: true})
		return
	}
	if sg.stroke && sg.oR {
		// the padding edge of a stroked border: half the stroke inside the shape
		h := float64(sg.strokeW / 2)
		r := Rect{sg.oRect.X + h, sg.oRect.Y + h, sg.oRect.W - 2*h, sg.oRect.H - 2*h}
		var rad Radii
		for k := range rad {
			rad[k] = math.Max(sg.oRad[k]-h, 0)
		}
		if r.W > 0 && r.H > 0 {
			l.DrawShadow(q.uid(node, partInset, i), r, rad, ShadowData{Color: s.Color, Offset: [2]float64{s.X, s.Y}, Blur: s.Blur, Spread: s.Spread, Inset: true})
		}
		return
	}
	edge := sg.clipPath(true)
	if l.PushClipPath(q.uid(node, partInset, 100+i), edge, FillNonZero) != nil {
		return
	}
	reach := float64(3*s.Blur) + math.Abs(s.X) + math.Abs(s.Y) + math.Abs(s.Spread) + 8
	b := edge.Bounds()
	big := Rect{b.X - reach, b.Y - reach, b.W + 2*reach, b.H + 2*reach}
	var pb PathBuilder
	pb.MoveTo(big.X, big.Y)
	pb.LineTo(big.X+big.W, big.Y)
	pb.LineTo(big.X+big.W, big.Y+big.H)
	pb.LineTo(big.X, big.Y+big.H)
	pb.Close()
	hole := translatePath(edge, s.X, s.Y)
	if s.Spread != 0 {
		hole = translatePath((&shapeGeom{outer: edge, bb: b}).growPath(-s.Spread), s.X, s.Y)
	}
	filtered := s.Blur > 0 && l.PushFilter(q.uid(node, partInset, 140+i), []FilterOp{{Kind: FilterBlur, A: s.Blur / 2}}) == nil
	l.FillPath(q.uid(node, partInset, 180+i), ringPath(pb.P, hole), FillEvenOdd, SolidPaint(s.Color))
	if filtered {
		l.PopFilter()
	}
	l.PopClip()
}

// paintShapedBorder fills the border area between the contours. Every side
// is drawn solid: dashes and dots follow straight edges only.
func (q *painter) paintShapedBorder(node NodeID, st *Style, g *boxGeom) {
	sg := g.shp
	l := q.l
	if bi := st.Paint.BorderImage; bi != nil && q.paintBorderImage(node, st, g, bi) {
		return
	}
	if sg.hasInner && !sg.stroke && !sg.corners {
		// Two shapes: the border is the area between them, in the colour of
		// the relevant side, whatever the border style and widths say (CSS
		// Borders 4 section 7.2).
		c := st.BorderColor[relevantBorderSide(st)]
		if c.A > 0 {
			ring, rule := sg.borderRing()
			l.SetNode(node)
			l.FillPath(q.uid(node, partBorder, 0), ring, rule, SolidPaint(c))
		}
		return
	}
	var drawn [4]bool
	n := 0
	for i := 0; i < 4; i++ {
		if g.bw[i] > 0 && st.BorderStyle[i] != BorderNone && st.BorderStyle[i] != BorderHidden && st.BorderColor[i].A > 0 {
			drawn[i] = true
			n++
		}
	}
	if sg.stroke && sg.strokeW <= 0 {
		return
	}
	if n == 0 {
		return
	}
	ring, rule := sg.borderRing()
	same := true
	first := -1
	for i := 0; i < 4; i++ {
		if !drawn[i] {
			continue
		}
		if first < 0 {
			first = i
		} else if st.BorderColor[i] != st.BorderColor[first] {
			same = false
		}
	}
	l.SetNode(node)
	if same && sg.stroke && sg.oR && !sg.corners && sg.oRect.W > 0 && sg.oRect.H > 0 {
		// The stroke of a rounded rectangle, circle or ellipse is a rounded
		// border centred on the path, which the drawer fills exactly.
		h := float64(sg.strokeW / 2)
		r := Rect{sg.oRect.X - h, sg.oRect.Y - h, sg.oRect.W + 2*h, sg.oRect.H + 2*h}
		var rad Radii
		for i := 0; i < 8; i += 2 {
			if sg.oRad[i] > 0 && sg.oRad[i+1] > 0 {
				rad[i], rad[i+1] = sg.oRad[i]+h, sg.oRad[i+1]+h
			}
		}
		side := BorderSide{Style: BorderSolid, Width: sg.strokeW, Color: st.BorderColor[first]}
		if l.DrawBorder(q.uid(node, partBorder, 0), r, rad, [4]BorderSide{side, side, side, side}) == nil {
			return
		}
	}
	if same && (n == 4 || sg.stroke) {
		l.FillPath(q.uid(node, partBorder, 0), ring, rule, SolidPaint(st.BorderColor[first]))
		return
	}
	// Different colours: each side owns the part of the ring on its side of
	// the diagonals through the corners.
	bb, pb := g.bb, g.pb
	if sg.stroke {
		pb = Rect{bb.X + float64(bb.W/2), bb.Y + float64(bb.H/2), 0, 0}
	}
	corners := [4][4]shapePt{
		EdgeTop:    {{bb.X, bb.Y}, {bb.X + bb.W, bb.Y}, {pb.X + pb.W, pb.Y}, {pb.X, pb.Y}},
		EdgeRight:  {{bb.X + bb.W, bb.Y}, {bb.X + bb.W, bb.Y + bb.H}, {pb.X + pb.W, pb.Y + pb.H}, {pb.X + pb.W, pb.Y}},
		EdgeBottom: {{bb.X + bb.W, bb.Y + bb.H}, {bb.X, bb.Y + bb.H}, {pb.X, pb.Y + pb.H}, {pb.X + pb.W, pb.Y + pb.H}},
		EdgeLeft:   {{bb.X, bb.Y + bb.H}, {bb.X, bb.Y}, {pb.X, pb.Y}, {pb.X, pb.Y + pb.H}},
	}
	for i := 0; i < 4; i++ {
		if !drawn[i] {
			continue
		}
		var cp PathBuilder
		for j, p := range corners[i] {
			if j == 0 {
				cp.MoveTo(p.x, p.y)
			} else {
				cp.LineTo(p.x, p.y)
			}
		}
		cp.Close()
		if l.PushClipPath(q.uid(node, partBorder, 10+i), cp.P, FillNonZero) == nil {
			l.FillPath(q.uid(node, partBorder, 20+i), ring, rule, SolidPaint(st.BorderColor[i]))
			l.PopClip()
		}
	}
}

// paintShapedOutline paints an outline around a shaped box: a ring that
// follows the border contour, offset by outline-offset and as wide as the
// outline (CSS Borders 4 section 3.9.4; CSS UI 4 section 3.1).
func (q *painter) paintShapedOutline(f *Fragment, g *boxGeom, st *Style, w, grow float64) bool {
	sg := g.shp
	o := &st.Paint.Outline
	var outerP, innerP Path
	if !sg.corners && sg.oR && sg.oRect.W > 0 && sg.oRect.H > 0 {
		// A rounded rectangle, circle or ellipse is outlined as a rounded
		// border, which the drawer fills exactly.
		d := grow
		if sg.stroke {
			d += float64(sg.strokeW / 2)
		}
		r := Rect{sg.oRect.X - d, sg.oRect.Y - d, sg.oRect.W + 2*d, sg.oRect.H + 2*d}
		var rad Radii
		for i := 0; i < 8; i += 2 {
			if sg.oRad[i] > 0 && sg.oRad[i+1] > 0 {
				rad[i], rad[i+1] = math.Max(sg.oRad[i]+d, 0), math.Max(sg.oRad[i+1]+d, 0)
			}
		}
		side := BorderSide{Style: o.Style, Width: w, Color: o.Color}
		q.l.SetNode(f.Node)
		return q.l.DrawBorder(q.uid(f.Node, partOutline, 0), r, rad, [4]BorderSide{side, side, side, side}) == nil
	}
	// A double outline is two rings of a third of the width with a gap of a
	// third between them (CSS Backgrounds 3 section 4.2).
	ring := func(from, to float64) (Path, Path) {
		if sg.corners {
			var ob, ib PathBuilder
			shapeContour(&ob, g.bb, sg.rad, sg.ks, [4]float64{-from, -from, -from, -from})
			shapeContour(&ib, g.bb, sg.rad, sg.ks, [4]float64{-to, -to, -to, -to})
			return ob.P, ib.P
		}
		edge := 0.0
		// A stroked border-shape has its border edge half a stroke outside
		// the path, and the outline grows from that edge.
		if sg.stroke {
			edge = sg.strokeW / 2
		}
		return sg.growPath(from + edge), sg.growPath(to + edge)
	}
	if o.Style == BorderDouble {
		t := w / 3
		o1, i1 := ring(grow, grow-t)
		o2, i2 := ring(grow-2*t, grow-w)
		q.l.SetNode(f.Node)
		paint := SolidPaint(o.Color)
		return q.l.FillPath(q.uid(f.Node, partOutline, 0), ringPath(o1, i1), FillEvenOdd, paint) == nil &&
			q.l.FillPath(q.uid(f.Node, partOutline, 1), ringPath(o2, i2), FillEvenOdd, paint) == nil
	}
	if sg.corners {
		var ob, ib PathBuilder
		d := grow
		shapeContour(&ob, g.bb, sg.rad, sg.ks, [4]float64{-d, -d, -d, -d})
		shapeContour(&ib, g.bb, sg.rad, sg.ks, [4]float64{-(d - w), -(d - w), -(d - w), -(d - w)})
		outerP, innerP = ob.P, ib.P
	} else {
		// A stroked border-shape has its border edge half a stroke outside
		// the path, and the outline grows from that edge.
		if sg.stroke {
			grow += float64(sg.strokeW / 2)
		}
		outerP, innerP = sg.growPath(grow), sg.growPath(grow-w)
	}
	q.l.SetNode(f.Node)
	return q.l.FillPath(q.uid(f.Node, partOutline, 0), ringPath(outerP, innerP), FillEvenOdd, SolidPaint(o.Color)) == nil
}

// ---- stroking ----

// flattenPath cuts a path into polylines; closed says whether each figure was
// closed.
func flattenPath(p Path) (figs [][]shapePt, closed []bool) {
	figs, closed, _ = flattenPathTangents(p)
	return figs, closed
}

// pathTangent holds the exact directions a curve leaves its first vertex and
// arrives at its last; a zero vector means "use the chord", as for lines and
// interior vertices.
type pathTangent struct{ in, out shapePt }

// flattenPathTangents is flattenPath that also returns, for every vertex, the
// exact end tangents of the curve that starts or ends there. SVG joins curves
// by those tangents, not by the first or last chord of the flattening.
func flattenPathTangents(p Path) (figs [][]shapePt, closed []bool, tans [][]pathTangent) {
	var cur []shapePt
	var curT []pathTangent
	ci := 0
	flush := func(c bool) {
		if len(cur) > 1 {
			figs = append(figs, cur)
			closed = append(closed, c)
			tans = append(tans, curT)
		}
		cur, curT = nil, nil
	}
	// dir is the first non-degenerate direction among the points after a.
	dir := func(a shapePt, rest ...shapePt) shapePt {
		for _, q := range rest {
			if d := q.sub(a); gomath.Hypot(d.x, d.y) > 1e-9 {
				return d
			}
		}
		return shapePt{}
	}
	var last shapePt
	for _, v := range p.Verbs {
		switch v {
		case VerbMove:
			flush(false)
			last = shapePt{p.Coords[ci], p.Coords[ci+1]}
			cur = append(cur, last)
			curT = append(curT, pathTangent{})
			ci += 2
		case VerbLine:
			last = shapePt{p.Coords[ci], p.Coords[ci+1]}
			cur = append(cur, last)
			curT = append(curT, pathTangent{})
			ci += 2
		case VerbQuad:
			c := shapePt{p.Coords[ci], p.Coords[ci+1]}
			e := shapePt{p.Coords[ci+2], p.Coords[ci+3]}
			if len(curT) > 0 {
				curT[len(curT)-1].out = dir(last, c, e)
			}
			for i := 1; i <= 16; i++ {
				t := float64(float64(i) / 16)
				u := 1 - t
				cur = append(cur, shapePt{float64(u*u*last.x) + float64(2*u*t*c.x) + float64(t*t*e.x), float64(u*u*last.y) + float64(2*u*t*c.y) + float64(t*t*e.y)})
				curT = append(curT, pathTangent{})
			}
			if d := dir(e, c, last); d != (shapePt{}) {
				curT[len(curT)-1].in = shapePt{-d.x, -d.y}
			}
			last = e
			ci += 4
		case VerbCubic:
			c1 := shapePt{p.Coords[ci], p.Coords[ci+1]}
			c2 := shapePt{p.Coords[ci+2], p.Coords[ci+3]}
			e := shapePt{p.Coords[ci+4], p.Coords[ci+5]}
			if len(curT) > 0 {
				curT[len(curT)-1].out = dir(last, c1, c2, e)
			}
			for i := 1; i <= 24; i++ {
				t := float64(i) / 24
				u := 1 - t
				cur = append(cur, shapePt{
					float64(u*u*u*last.x) + float64(3*u*u*t*c1.x) + float64(3*u*t*t*c2.x) + float64(t*t*t*e.x),
					float64(u*u*u*last.y) + float64(3*u*u*t*c1.y) + float64(3*u*t*t*c2.y) + float64(t*t*t*e.y)})
				curT = append(curT, pathTangent{})
			}
			if d := dir(e, c2, c1, last); d != (shapePt{}) {
				curT[len(curT)-1].in = shapePt{-d.x, -d.y}
			}
			last = e
			ci += 6
		case VerbClose:
			flush(true)
		}
	}
	flush(false)
	return figs, closed, tans
}

// strokeMiterLimit is the miter limit of border-shape strokes (the initial
// value of SVG's stroke-miterlimit).
const strokeMiterLimit = 4

// strokePath returns the area a stroke of width w covers along p, with miter
// joins, as a path to fill non-zero: every segment and join is its own
// positively wound polygon.
func strokePath(p Path, w float64) Path {
	var pb PathBuilder
	h := w / 2
	poly := func(pts ...shapePt) {
		a := 0.0
		for i := range pts {
			j := (i + 1) % len(pts)
			a += float64(pts[i].x*pts[j].y) - float64(pts[j].x*pts[i].y)
		}
		if a < 0 {
			for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
				pts[i], pts[j] = pts[j], pts[i]
			}
		}
		for i, q := range pts {
			if i == 0 {
				pb.MoveTo(q.x, q.y)
			} else {
				pb.LineTo(q.x, q.y)
			}
		}
		pb.Close()
	}
	if !(w > 0) {
		return pb.P
	}
	figs, closed, tans := flattenPathTangents(p)
	for fi, pts := range figs {
		// drop repeats, and the closing repeat of a closed figure
		clean := pts[:0:0]
		ct := make([]pathTangent, 0, len(pts))
		for k, q := range pts {
			t := tans[fi][k]
			if len(clean) == 0 || gomath.Hypot(q.x-clean[len(clean)-1].x, q.y-clean[len(clean)-1].y) > 1e-9 {
				clean = append(clean, q)
				ct = append(ct, t)
			} else if t.in != (shapePt{}) {
				ct[len(ct)-1].in = t.in
			}
		}
		if closed[fi] && len(clean) > 2 && gomath.Hypot(clean[0].x-clean[len(clean)-1].x, clean[0].y-clean[len(clean)-1].y) < 1e-9 {
			// the figure's last arrival joins its first departure
			if ct[len(ct)-1].in != (shapePt{}) {
				ct[0].in = ct[len(ct)-1].in
			}
			clean = clean[:len(clean)-1]
			ct = ct[:len(ct)-1]
		}
		n := len(clean)
		if n < 2 {
			continue
		}
		segs := n - 1
		if closed[fi] {
			segs = n
		}
		for i := 0; i < segs; i++ {
			a, b := clean[i], clean[(i+1)%n]
			d := b.sub(a).norm()
			nv := d.perp().scale(h)
			poly(a.add(nv), b.add(nv), b.sub(nv), a.sub(nv))
		}
		for i := 0; i < n; i++ {
			if !closed[fi] && (i == 0 || i == n-1) {
				continue
			}
			prev, v, next := clean[(i+n-1)%n], clean[i], clean[(i+1)%n]
			d1, d2 := v.sub(prev).norm(), next.sub(v).norm()
			// SVG joins curves by their exact end tangents.
			if t := ct[i].in; t != (shapePt{}) {
				d1 = t.norm()
			}
			if t := ct[i].out; t != (shapePt{}) {
				d2 = t.norm()
			}
			cross := float64(d1.x*d2.y) - float64(d1.y*d2.x)
			if math.Abs(cross) < 1e-9 {
				continue
			}
			s := 1.0
			if cross > 0 {
				s = -1 // the outer side of a clockwise (y down) turn is the right-hand side
			}
			n1, n2 := d1.perp().scale(h*s), d2.perp().scale(h*s)
			cosHalf := math.Sqrt(math.Max((1+d1.dot(d2))/2, 0))
			if cosHalf > 1e-9 && 1/cosHalf <= strokeMiterLimit {
				m := n1.add(n2).norm().scale(h / cosHalf)
				poly(v, v.add(n1), v.add(m), v.add(n2))
			} else {
				poly(v, v.add(n1), v.add(n2))
			}
		}
	}
	return pb.P
}

// relevantBorderSide is the relevant side of CSS Borders 4 section 7.6: the
// first of top, left, bottom and right with a border style, or the top.
func relevantBorderSide(st *Style) Edge {
	for _, e := range [4]Edge{EdgeTop, EdgeLeft, EdgeBottom, EdgeRight} {
		if st.BorderStyle[e] != BorderNone {
			return e
		}
	}
	return EdgeTop
}

// outerEdge is the border edge: the outer shape, or for a stroked border half
// the stroke outside the path.
func (sg *shapeGeom) outerEdge() Path {
	if sg.stroke && sg.strokeW > 0 {
		return sg.growPath(sg.strokeW / 2)
	}
	return sg.outer
}

// rrectEdge returns the border edge, or the padding edge when inner is set, as
// a rounded rectangle when it is one.
func (sg *shapeGeom) rrectEdge(inner bool) (Rect, Radii, bool) {
	if inner && sg.hasInner {
		return sg.iRect, sg.iRad, sg.iR
	}
	if inner && sg.stroke {
		return Rect{}, Radii{}, false
	}
	return sg.oRect, sg.oRad, sg.oR
}

// roundedPolygon appends polygon(round r, ...) (CSS Shapes 1 section 3.1.5):
// every corner is rounded by an arc tangent to both edges. The radius at a
// corner never exceeds tan(angle/2) * edge / 2 for either edge, so the arcs
// of neighbouring corners never overlap along an edge.
func roundedPolygon(pb *PathBuilder, c *ClipShape, ref Rect) {
	n := len(c.Pts) / 2
	pts := make([]shapePt, n)
	for i := range pts {
		pts[i] = shapePt{ref.X + c.Pts[2*i].Resolve(ref.W), ref.Y + c.Pts[2*i+1].Resolve(ref.H)}
	}
	r0 := c.PolyRound.Resolve(0)
	type corner struct {
		a, b, v shapePt
		r       float64
	}
	cs := make([]corner, n)
	for i := range pts {
		v, p, q := pts[i], pts[(i+n-1)%n], pts[(i+1)%n]
		d1, d2 := p.sub(v), q.sub(v)
		l1, l2 := gomath.Hypot(d1.x, d1.y), gomath.Hypot(d2.x, d2.y)
		cs[i] = corner{a: v, b: v, v: v}
		if l1 == 0 || l2 == 0 {
			continue
		}
		u1, u2 := d1.scale(1/l1), d2.scale(1/l2)
		cos := math.Max(-1, math.Min(1, u1.dot(u2)))
		ang := gomath.Acos(cos)
		if ang < 1e-6 || math.Pi-ang < 1e-6 {
			continue // a degenerate or straight corner
		}
		half := gomath.Tan(ang / 2)
		r := math.Min(r0, half*math.Min(l1, l2)/2)
		t := r / half
		cs[i] = corner{a: v.add(u1.scale(t)), b: v.add(u2.scale(t)), v: v, r: r}
	}
	for i, k := range cs {
		if i == 0 {
			pb.MoveTo(k.a.x, k.a.y)
		} else {
			pb.LineTo(k.a.x, k.a.y)
		}
		if k.r > 0 {
			// A cubic arc: the control points sit 4/3 tan(sweep/4) radii out
			// along the tangents, and the sweep is pi minus the corner angle.
			u1, u2 := k.a.sub(k.v), k.b.sub(k.v)
			t := gomath.Hypot(u1.x, u1.y)
			ang := 2 * gomath.Atan2(k.r, t) // interior angle at the corner
			sweep := math.Pi - ang
			h := 4.0 / 3 * gomath.Tan(sweep/4) * k.r
			d1, d2 := u1.scale(1/t), u2.scale(1/t)
			c1 := k.a.add(d1.scale(-1).scale(h))
			c2 := k.b.add(d2.scale(-1).scale(h))
			pb.CubicTo(c1.x, c1.y, c2.x, c2.y, k.b.x, k.b.y)
		} else {
			pb.LineTo(k.b.x, k.b.y)
		}
	}
	pb.Close()
}

// miterLimit bounds how far a sharp corner of an offset polygon reaches, as a
// multiple of the offset; past it the corner is cut square.
const miterLimit = 4

// offsetPolygon moves every edge of a closed polygon (one subpath of straight
// lines) out by d, or in when d is negative, and joins the moved edges with
// mitres, so a border-shape polygon's padding edge and shadows sit a true
// distance from it rather than a scaled one (CSS Borders 4 section 3.9.4). ok
// is false for any other path, and for a polygon an inward offset turns
// inside out; the caller then scales instead.
func offsetPolygon(p Path, d float64) (Path, bool) {
	var pts [][2]float64
	ci := 0
	closed := false
	for _, v := range p.Verbs {
		switch v {
		case VerbMove:
			if len(pts) > 0 {
				return Path{}, false
			}
			pts = append(pts, [2]float64{p.Coords[ci], p.Coords[ci+1]})
			ci += 2
		case VerbLine:
			if len(pts) == 0 || closed {
				return Path{}, false
			}
			pts = append(pts, [2]float64{p.Coords[ci], p.Coords[ci+1]})
			ci += 2
		case VerbClose:
			closed = true
		default:
			return Path{}, false
		}
	}
	// Drop repeated points, including a last point that closes the loop.
	u := pts[:0:0]
	for _, q := range pts {
		if len(u) == 0 || q != u[len(u)-1] {
			u = append(u, q)
		}
	}
	if len(u) > 1 && u[0] == u[len(u)-1] {
		u = u[:len(u)-1]
	}
	n := len(u)
	if n < 3 || d == 0 {
		return Path{}, false
	}
	area := 0.0
	for i := range u {
		j := (i + 1) % n
		area += float64(u[i][0]*u[j][1]) - float64(u[j][0]*u[i][1])
	}
	if area == 0 {
		return Path{}, false
	}
	sgn := 1.0
	if area < 0 {
		sgn = -1
	}
	// norm[i] is the outward unit normal of the edge from u[i] to u[i+1].
	norm := make([][2]float64, n)
	for i := range u {
		j := (i + 1) % n
		dx, dy := u[j][0]-u[i][0], u[j][1]-u[i][1]
		l := gomath.Hypot(dx, dy)
		norm[i] = [2]float64{sgn * dy / l, -sgn * dx / l}
	}
	var pb PathBuilder
	var out [][2]float64
	first, last := make([]int, n), make([]int, n)
	emit := func(x, y float64) {
		if len(out) == 0 {
			pb.MoveTo(x, y)
		} else {
			pb.LineTo(x, y)
		}
		out = append(out, [2]float64{x, y})
	}
	for i := range u {
		a, b := norm[(i+n-1)%n], norm[i]
		den := 1 + float64(a[0]*b[0]) + float64(a[1]*b[1])
		mx, my := (a[0]+b[0])/den, (a[1]+b[1])/den
		first[i] = len(out)
		if den < 1e-9 || gomath.Hypot(mx, my) > miterLimit {
			emit(u[i][0]+float64(d*a[0]), u[i][1]+float64(d*a[1]))
			emit(u[i][0]+float64(d*b[0]), u[i][1]+float64(d*b[1]))
		} else {
			emit(u[i][0]+float64(d*mx), u[i][1]+float64(d*my))
		}
		last[i] = len(out) - 1
	}
	pb.Close()
	// An inward offset past the polygon's inradius turns an edge round.
	if d < 0 {
		for i := range u {
			j := (i + 1) % n
			p, q := out[last[i]], out[first[j]]
			if float64((q[0]-p[0])*(u[j][0]-u[i][0]))+float64((q[1]-p[1])*(u[j][1]-u[i][1])) <= 0 {
				return Path{}, false
			}
		}
	}
	return pb.P, true
}
