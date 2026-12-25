package onerender

import "math"

// 3D rendering contexts (CSS Transforms 2 section 8.2 and section 3D
// Rendering Contexts). An element with transform-style: preserve-3d that does
// not flatten its children by another property roots a context. Its children
// that make stacking contexts join it, and so do theirs where they preserve 3D
// too. Every member is a plane: the member's own painting, without the members
// below it, drawn flat in its own plane under the matrix accumulated down the
// chain. The planes are put in depth order, splitting the ones that cross, and
// painted back to front as siblings.

const (
	// maxPlanes3D bounds the members of one context; members past it paint
	// flat inside the plane above them.
	maxPlanes3D = 256
	// maxPieces3D bounds the pieces planes are cut into.
	maxPieces3D = 1024
	// eps3D is the distance, in px after the perspective divide, within which
	// two points count as on one plane.
	eps3D = 1e-6
	// wEps keeps points on the eye's side of the viewer: a plane is cut where
	// it reaches the viewer's own plane.
	wEps = 1e-6
)

// preserves3D reports whether the element's children join its 3D rendering
// context: transform-style is preserve-3d and nothing that groups (overflow
// other than visible or clip, opacity, filters, masks, clipping, blending,
// isolation, paint containment) forces the used value to flat.
func preserves3D(st *Style) bool {
	ps := &st.Paint
	if !ps.Preserve3D {
		return false
	}
	if st.Display == DisplayInline {
		return false
	}
	if (st.OverflowX != OverflowVisible && st.OverflowX != OverflowClip) || (st.OverflowY != OverflowVisible && st.OverflowY != OverflowClip) {
		return false
	}
	if st.Opacity < 1 || st.Isolation || clipPathStacks(st.ClipPath) || st.Contain&ContainPaint != 0 {
		return false
	}
	return len(ps.Filter) == 0 && len(ps.Masks) == 0 && ps.Clip == nil && ps.Blend == BlendNormal
}

// ctx3D collects the members of the context being built.
type ctx3D struct {
	kids  []kid3D
	count int
}

// kid3D is a stacking context found under a plane whose element preserves 3D.
type kid3D struct {
	f      *Fragment
	ox, oy float64
	sc     *scopeNode
}

// vert3 is a corner of a plane's polygon: its place in the plane (u, v, in
// the plane's own layout space) and its homogeneous place in the context.
// Both are linear in the plane, so they interpolate together exactly.
type vert3 struct {
	u, v float64
	h    [4]float64
}

// plane3D is one member of a context, with its content built and waiting to
// be painted.
type plane3D struct {
	f      *Fragment
	ox, oy float64
	sc     *scopeNode
	m      mat4
	ops    []paintOp
	own    *scLists2
	hidden bool
	// n and d are the plane's equation after the perspective divide, with n
	// pointing at the viewer; poly is the plane's polygon in front of the eye.
	n    [3]float64
	d    float64
	poly []vert3
}

// piece is a part of a plane in depth order; cut says the plane was split, so
// the piece paints only where its polygon is.
type piece3D struct {
	pl   int
	poly []vert3
	cut  bool
}

// participant reports whether the stacking context c joins the 3D context of
// the element above it.
func (q *painter) participant(c *Fragment) bool {
	if c.Kind != FragBox || c.Box == nil || c.Node == NoNode {
		return false
	}
	// A block inside an inline element is a child of that inline, which is
	// not a box that preserves 3D: it flattens its content (CSS Transforms 2
	// section 8, transform-style).
	if t := q.p.tree; t != nil {
		if pn := t.Parent(c.Node); pn != NoNode && int(pn) < len(t.nodes) {
			if ps := t.nodes[pn].style; ps != nil && ps.Display == DisplayInline {
				return false
			}
		}
	}
	for a := c.Box.Parent; a != nil; a = a.Parent {
		if a.Node == NoNode || a.Style == nil {
			continue
		}
		return preserves3D(a.Style)
	}
	return false
}

// paint3D paints the context rooted at f.
func (q *painter) paint3D(f *Fragment, ox, oy float64, sc *scopeNode) {
	type seed struct {
		f      *Fragment
		ox, oy float64
		sc     *scopeNode
		parent int
	}
	saveFloor, saveBase, saveCtx, saveP3, savePlane, saveCulls := q.floor, q.base, q.ctxNode, q.p3, q.planeNode, q.culls
	q.culls = false
	p3 := &ctx3D{count: 1}
	q.p3 = p3
	var planes []*plane3D
	work := []seed{{f, ox, oy, sc, -1}}
	for len(work) > 0 && q.err == nil {
		s := work[len(work)-1]
		work = work[:len(work)-1]
		x, y := s.ox+s.f.X, s.oy+s.f.Y
		m, _ := boxMatrix(s.f, x, y)
		if s.parent >= 0 {
			m = planes[s.parent].m.mul(m)
		}
		p3.kids = p3.kids[:0]
		q.floor, q.base, q.ctxNode, q.planeNode = len(q.open), s.sc, s.f.Node, s.f.Node
		ops, own := q.pool.getOps(), q.pool.getLists()
		q.buildContext(s.f, s.ox, s.oy, s.sc, &ops, nil, own, true)
		pl := &plane3D{f: s.f, ox: s.ox, oy: s.oy, sc: s.sc, m: m, ops: ops, own: own}
		planes = append(planes, pl)
		for i := len(p3.kids) - 1; i >= 0; i-- {
			k := p3.kids[i]
			work = append(work, seed{k.f, k.ox, k.oy, k.sc, len(planes) - 1})
		}
	}
	q.p3, q.ctxNode, q.planeNode = saveP3, saveCtx, savePlane
	q.floor, q.base = saveFloor, saveBase
	pieces := q.sortPlanes(planes)
	for _, pc := range pieces {
		if q.err != nil {
			break
		}
		pl := planes[pc.pl]
		q.floor, q.base = saveFloor, saveBase
		q.chainPlanes = planes
		q.setChain(pl.sc)
		q.chainPlanes = nil
		var cut []vert3
		if pc.cut {
			cut = pc.poly
		}
		q.paintCtx(pl.f, pl.ox, pl.oy, pl.sc, pl, cut)
		q.floor, q.base = saveFloor, saveBase
	}
	q.setChain(nil)
	q.culls = saveCulls
	for _, pl := range planes {
		q.pool.putOps(pl.ops)
		q.pool.putLists(pl.own)
	}
}

// sortPlanes puts the planes in back to front order (CSS Transforms 2
// section 3D Rendering Contexts): the planes are sorted by depth along the
// viewing direction, and a plane another one passes through is cut along
// the crossing.
func (q *painter) sortPlanes(planes []*plane3D) []piece3D {
	var ps []piece3D
	for i, pl := range planes {
		x, y := pl.ox+pl.f.X, pl.oy+pl.f.Y
		st := pl.f.Box.Style
		if st.Paint.BackfaceHidden && backFacing(pl.m, x, y, pl.f.W, pl.f.H) {
			pl.hidden = true
			continue
		}
		w, h := math.Max(pl.f.W, 1), math.Max(pl.f.H, 1)
		corners := [4][2]float64{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
		poly := make([]vert3, 4)
		for k, c := range corners {
			poly[k] = pl.m.vert(c[0], c[1])
		}
		poly = clipFront(poly)
		if len(poly) < 3 {
			pl.hidden = true
			continue
		}
		if q.paintsNothing(pl) {
			// A plane with nothing to paint has no depth to order: cutting
			// the planes that cross it would only leave seams in them.
			pl.poly = nil
			ps = append(ps, piece3D{pl: i})
			continue
		}
		if !pl.fitPlane(poly) {
			// A plane seen edge on has no area to order; it keeps its place.
			pl.poly = nil
			ps = append(ps, piece3D{pl: i})
			continue
		}
		ps = append(ps, piece3D{pl: i, poly: poly})
	}
	// Planes without a polygon stay in tree order ahead of the sorted ones.
	var out, sortable []piece3D
	for _, p := range ps {
		if p.poly == nil {
			out = append(out, p)
		} else {
			sortable = append(sortable, p)
		}
	}
	b := &bsp3D{planes: planes, limit: maxPieces3D, count: len(sortable)}
	root := b.build(sortable)
	b.walk(root, &out)
	return out
}

// vert maps a plane point through m.
func (m mat4) vert(x, y float64) vert3 {
	return vert3{u: x, v: y, h: [4]float64{
		float64(m[0]*x) + float64(m[4]*y) + m[12],
		float64(m[1]*x) + float64(m[5]*y) + m[13],
		float64(m[2]*x) + float64(m[6]*y) + m[14],
		float64(m[3]*x) + float64(m[7]*y) + m[15],
	}}
}

// ndc returns the point after the perspective divide.
func (v vert3) ndc() [3]float64 {
	w := v.h[3]
	return [3]float64{v.h[0] / w, v.h[1] / w, v.h[2] / w}
}

func lerp3(a, b vert3, t float64) vert3 {
	o := vert3{u: a.u + float64(t*(b.u-a.u)), v: a.v + float64(t*(b.v-a.v))}
	for i := range o.h {
		o.h[i] = a.h[i] + float64(t*(b.h[i]-a.h[i]))
	}
	return o
}

// clipFront cuts the polygon to the points in front of the viewer (w > wEps).
func clipFront(poly []vert3) []vert3 {
	var out []vert3
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		da, db := a.h[3]-wEps, b.h[3]-wEps
		if da >= 0 {
			out = append(out, a)
		}
		if (da >= 0) != (db >= 0) {
			out = append(out, lerp3(a, b, da/(da-db)))
		}
	}
	return out
}

// fitPlane computes the plane's equation from its polygon (Newell's
// method in the divided space), oriented to face the viewer; false when the
// polygon has no area.
func (pl *plane3D) fitPlane(poly []vert3) bool {
	var n [3]float64
	var c [3]float64
	pts := make([][3]float64, len(poly))
	for i, v := range poly {
		pts[i] = v.ndc()
	}
	for i, a := range pts {
		b := pts[(i+1)%len(pts)]
		n[0] += float64((a[1] - b[1]) * (a[2] + b[2]))
		n[1] += float64((a[2] - b[2]) * (a[0] + b[0]))
		n[2] += float64((a[0] - b[0]) * (a[1] + b[1]))
		for k := range c {
			c[k] += a[k]
		}
	}
	l := math.Sqrt(float64(n[0]*n[0]) + float64(n[1]*n[1]) + float64(n[2]*n[2]))
	if !(l > 1e-9) || math.IsInf(l, 0) {
		return false
	}
	for k := range n {
		n[k] /= l
		c[k] /= float64(len(pts))
	}
	if n[2] < 0 {
		for k := range n {
			n[k] = -n[k]
		}
	}
	pl.n = n
	pl.d = -(float64(n[0]*c[0]) + float64(n[1]*c[1]) + float64(n[2]*c[2]))
	pl.poly = poly
	return true
}

// side classifies a vertex against a plane: +1 in front, -1 behind, 0 on it.
func side3(n [3]float64, d float64, v vert3) int {
	p := v.ndc()
	s := float64(n[0]*p[0]) + float64(n[1]*p[1]) + float64(n[2]*p[2]) + d
	switch {
	case s > eps3D:
		return 1
	case s < -eps3D:
		return -1
	}
	return 0
}

// splitAt cuts the polygon by the plane. The equation n.p + d = 0 is linear in
// the homogeneous coordinates (n.xyz + d*w), so edges are cut there exactly.
func splitAt(poly []vert3, n [3]float64, d float64) (front, back []vert3) {
	sv := func(v vert3) float64 {
		return float64(n[0]*v.h[0]) + float64(n[1]*v.h[1]) + float64(n[2]*v.h[2]) + float64(d*v.h[3])
	}
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		sa, sb := sv(a), sv(b)
		ka, kb := side3(n, d, a), side3(n, d, b)
		if ka >= 0 {
			front = append(front, a)
		}
		if ka <= 0 {
			back = append(back, a)
		}
		if ka*kb < 0 {
			x := lerp3(a, b, sa/(sa-sb))
			front = append(front, x)
			back = append(back, x)
		}
	}
	return
}

// bsp3D is a binary space partition of the pieces, built in tree order so
// coplanar pieces and ties keep the order of the document.
type bsp3D struct {
	planes []*plane3D
	limit  int
	count  int
}

type bspNode struct {
	on          []piece3D
	front, back *bspNode
}

func (b *bsp3D) build(ps []piece3D) *bspNode {
	if len(ps) == 0 {
		return nil
	}
	sp := b.planes[ps[0].pl]
	n := &bspNode{on: []piece3D{ps[0]}}
	var fr, bk []piece3D
	for _, p := range ps[1:] {
		if p.pl == ps[0].pl {
			n.on = append(n.on, p)
			continue
		}
		var nf, nb int
		for _, v := range p.poly {
			switch side3(sp.n, sp.d, v) {
			case 1:
				nf++
			case -1:
				nb++
			}
		}
		switch {
		case nf == 0 && nb == 0:
			n.on = append(n.on, p)
		case nb == 0:
			fr = append(fr, p)
		case nf == 0:
			bk = append(bk, p)
		case b.count < b.limit:
			f, k := splitAt(p.poly, sp.n, sp.d)
			if len(f) >= 3 && len(k) >= 3 {
				fr = append(fr, piece3D{pl: p.pl, poly: f, cut: true})
				bk = append(bk, piece3D{pl: p.pl, poly: k, cut: true})
				b.count++
			} else if len(f) >= 3 {
				fr = append(fr, p)
			} else {
				bk = append(bk, p)
			}
		default:
			// Past the limit a crossing plane stays whole, in front.
			fr = append(fr, p)
		}
	}
	n.front, n.back = b.build(fr), b.build(bk)
	return n
}

// walk lists the pieces from the far side of every plane to the near one;
// the viewer looks along -z in the divided space.
func (b *bsp3D) walk(n *bspNode, out *[]piece3D) {
	if n == nil {
		return
	}
	b.walk(n.back, out)
	*out = append(*out, n.on...)
	b.walk(n.front, out)
}

// clipPolygon is the outline of a cut piece in its plane's space.
func clipPolygon(poly []vert3) Path {
	var pb PathBuilder
	for i, v := range poly {
		if i == 0 {
			pb.MoveTo(v.u, v.v)
		} else {
			pb.LineTo(v.u, v.v)
		}
	}
	pb.Close()
	return pb.P
}

// planeClip returns the clip s as it stands in root space, when s was made in
// the content space of a member of the rendering context being painted: the
// clips that enclose a plane are opened outside its transform, so a clip of
// an element with its own transform has to go through that transform
// itself (CSS Transforms 2 section 3D rendering contexts; the clip is planar
// in its member's plane, so projecting its outline is exact). It returns nil
// when the clip is already in root space.
func (q *painter) planeClip(s *scopeNode) *scopeNode {
	var m *mat4
	for _, pl := range q.chainPlanes {
		if pl.f.Node == s.plane {
			m = &pl.m
			break
		}
	}
	if m == nil || *m == identity4 {
		return nil
	}
	var src Path
	if s.shape != nil {
		src = *s.shape
	} else {
		var pb PathBuilder
		shapeContour(&pb, s.r, s.rad, [4]float64{1, 1, 1, 1}, [4]float64{})
		src = pb.P
	}
	out := Path{Verbs: append([]PathVerb(nil), src.Verbs...), Coords: make([]float64, len(src.Coords))}
	for i := 0; i+1 < len(src.Coords); i += 2 {
		v := m.vert(src.Coords[i], src.Coords[i+1])
		if !(v.h[3] > wEps) {
			return nil
		}
		out.Coords[i], out.Coords[i+1] = v.h[0]/v.h[3], v.h[1]/v.h[3]
	}
	c := *s
	c.shape = &out
	return &c
}

// paintsNothing reports whether a plane is a plain box with no background,
// border, shadow or outline of its own and nothing else in its plane.
func (q *painter) paintsNothing(pl *plane3D) bool {
	if len(pl.own.neg)+len(pl.own.zero)+len(pl.own.pos)+len(pl.own.out) != 0 || len(pl.ops) > 1 {
		return false
	}
	if len(pl.ops) == 0 {
		return true
	}
	op := pl.ops[0]
	st := pl.f.Box.Style
	if op.kind != opBox || op.f != pl.f || pl.f.Kind != FragBox || pl.f.Node == NoNode || st.Display != DisplayBlock {
		return false
	}
	return !hasBackground(st) && len(st.Paint.BoxShadow) == 0 && st.Paint.Outline.Style <= BorderHidden &&
		borderUsed(st, EdgeLeft) == 0 && borderUsed(st, EdgeRight) == 0 && borderUsed(st, EdgeTop) == 0 && borderUsed(st, EdgeBottom) == 0 &&
		len(st.Paint.Filter) == 0 && q.p.control(pl.f.Node) == nil
}
