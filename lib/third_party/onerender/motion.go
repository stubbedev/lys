package onerender

import (
	"math"
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// This file implements CSS Motion Path 1: offset-path, offset-distance,
// offset-position, offset-anchor and offset-rotate. The offset transform is a
// translation that puts the box's anchor point on the path, followed by a
// rotation (section 2.7). It sits in the transform list after translate,
// rotate and scale and before transform (CSS Transforms 2 current
// transformation matrix); the computed transform text carries a motionToken
// at that place and the matrix is filled in once the box has a position.

// motionToken stands for the offset transform in a computed transform list.
const motionToken = "motion()"

type motionKind uint8

const (
	motionNone motionKind = iota
	motionRay
	motionShape // a basic shape, path() or shape()
	motionBox   // a coord-box alone: the box edge of the containing block
	motionURL   // a url() reference to an SVG shape; an empty path when it names none
)

type rayExtent uint8

const (
	rayClosestSide rayExtent = iota
	rayClosestCorner
	rayFarthestSide
	rayFarthestCorner
	raySides
)

// motionSpec is the parsed offset-* properties of a box that has an offset
// path.
type motionSpec struct {
	kind  motionKind
	shape *ClipShape // the shape of motionShape, with its coord-box in shape.Box
	box   Area       // the coord-box
	// hasAt records that a circle() or ellipse() names its own centre.
	hasAt bool

	rayDeg     float64 // bearing: 0 is up, positive turns clockwise
	rayKw      rayExtent
	rayContain bool
	rayAt      bool
	rayX, rayY Length

	// urlID is the id a url() path names. urlSubs is the outline of the SVG
	// shape with that id in its user space, read when the style is built.
	urlID   string
	urlSubs []mpSub
	// urlSmooth marks an outline sampled from a curve, whose vertices are not
	// corners.
	urlSmooth bool

	dist Length

	rotAuto, rotReverse bool
	rotDeg              float64

	anchorAuto       bool
	anchorX, anchorY Length

	posKind    uint8 // 0 normal, 1 auto, 2 a position
	posX, posY Length
}

// parseMotionStyle reads the offset-* properties. It returns the transform
// token to put between the individual transform properties and transform
// ("" when the box has no offset path) and stores the spec in st.
func parseMotionStyle(st *Style, get, getPx func(string) string) string {
	st.motion = nil
	if sh := trimSpace(get("offset")); sh != "" {
		// The cascade keeps the offset shorthand as written. Its parts stand
		// in for the longhands that are still at their initial values.
		exp := expandOffset(sh)
		initial := map[string]string{"offset-position": "normal", "offset-path": "none", "offset-distance": "0", "offset-rotate": "auto", "offset-anchor": "auto"}
		inner := get
		get = func(n string) string {
			v := inner(n)
			if e, ok := exp[n]; ok && (trimSpace(v) == "" || trimSpace(v) == initial[n]) {
				return e
			}
			return v
		}
		pxInner := getPx
		getPx = func(n string) string {
			v := pxInner(n)
			if e, ok := exp[n]; ok && (trimSpace(v) == "" || trimSpace(v) == initial[n]) {
				return e
			}
			return v
		}
	}
	op := trimSpace(get("offset-path"))
	if op == "" || op == "none" {
		return ""
	}
	m := &motionSpec{anchorAuto: true, rotAuto: true, posKind: 0, box: AreaBorder}
	if !parseOffsetPath(m, op) {
		return ""
	}
	if d, ok := ParseLength(trimSpace(getPx("offset-distance"))); ok {
		m.dist = d
	}
	hasAuto := false
	for _, w := range fieldsTop(trimSpace(get("offset-rotate"))) {
		switch w {
		case "auto":
			hasAuto = true
		case "reverse":
			hasAuto, m.rotReverse = true, true
		default:
			if a, ok := angleOf(w); ok {
				m.rotDeg = a * 180 / math.Pi
			} else {
				hasAuto = true
			}
		}
	}
	// An angle alone replaces auto; after auto or reverse it is added to the
	// direction of the path (section 2.5).
	m.rotAuto = hasAuto || trimSpace(get("offset-rotate")) == ""
	if v := trimSpace(getPx("offset-anchor")); v != "" && v != "auto" {
		m.anchorAuto = false
		m.anchorX, m.anchorY = parsePosPair(fieldsTop(v))
	}
	switch v := trimSpace(getPx("offset-position")); v {
	case "", "normal":
	case "auto":
		m.posKind = 1
	default:
		m.posKind = 2
		m.posX, m.posY = parsePosPair(fieldsTop(v))
	}
	st.motion = m
	return motionToken
}

// expandOffset splits the offset shorthand (CSS Motion Path 1 section 6):
// [<offset-position>]? [<offset-path> [<offset-distance> || <offset-rotate>]?]?
// [/ <offset-anchor>]?. It returns the longhand values it names; a malformed
// value names none.
func expandOffset(s string) map[string]string {
	out := map[string]string{}
	left, anchor := s, ""
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == '/' && depth == 0:
			left, anchor = s[:i], trimSpace(s[i+1:])
			i = len(s)
		}
	}
	if anchor != "" {
		out["offset-anchor"] = anchor
	} else if left != s {
		return map[string]string{}
	}
	words := fieldsTop(trimSpace(left))
	i := 0
	isPathStart := func(w string) bool {
		if w == "none" {
			return true
		}
		if _, ok := coordBoxOf(w); ok {
			return true
		}
		return len(w) > 0 && w[len(w)-1] == ')' && indexOf(w, "(") > 0
	}
	for i < len(words) && !isPathStart(words[i]) {
		i++
	}
	if i > 0 {
		out["offset-position"] = joinSpaceStrings(words[:i])
	}
	j := i
	for j < len(words) && (j == i || isPathStart(words[j])) {
		j++
	}
	if j > i {
		out["offset-path"] = joinSpaceStrings(words[i:j])
	}
	var dist, rot []string
	for _, w := range words[j:] {
		if _, ok := angleOf(w); (ok && w != "0") || w == "auto" || w == "reverse" {
			rot = append(rot, w)
		} else {
			dist = append(dist, w)
		}
	}
	if len(dist) > 0 {
		out["offset-distance"] = joinSpaceStrings(dist)
	}
	if len(rot) > 0 {
		out["offset-rotate"] = joinSpaceStrings(rot)
	}
	return out
}

// coordBoxOf names the coord-box a word stands for. In CSS contexts fill-box
// is the content box and stroke-box and view-box are the border box (CSS Box
// Model 4 section 3 on <coord-box>).
func coordBoxOf(w string) (Area, bool) {
	switch w {
	case "border-box", "stroke-box", "view-box":
		return AreaBorder, true
	case "padding-box":
		return AreaPadding, true
	case "content-box", "fill-box":
		return AreaContent, true
	}
	return 0, false
}

func parseOffsetPath(m *motionSpec, s string) bool {
	words := fieldsTop(s)
	var rest []string
	for _, w := range words {
		if a, ok := coordBoxOf(w); ok {
			m.box = a
			continue
		}
		if hasPrefix(w, "ray(") && w[len(w)-1] == ')' {
			if !parseRay(m, w[4:len(w)-1]) {
				return false
			}
			continue
		}
		rest = append(rest, w)
	}
	if m.kind == motionRay {
		return len(rest) == 0
	}
	if len(rest) == 0 {
		m.kind = motionBox
		return true
	}
	if len(rest) == 1 && hasPrefix(rest[0], "url(") {
		// A url() that names no SVG shape behaves as path("m 0 0") (Motion
		// Path 1 section 2.1).
		m.kind = motionURL
		m.urlID = urlFragmentID(rest[0])
		return true
	}
	c := parseClipPath(joinSpace(rest))
	if c == nil || c.Kind == ClipShapeBox || c.Kind == ClipShapeURL || c.Kind == ClipShapeNone {
		return false
	}
	m.kind, m.shape = motionShape, c
	for _, w := range rest {
		if (hasPrefix(w, "circle(") || hasPrefix(w, "ellipse(")) && (indexOf(w, " at ") >= 0 || indexOf(w, "(at ") >= 0) {
			m.hasAt = true
		}
	}
	return true
}

func parseRay(m *motionSpec, arg string) bool {
	m.kind = motionRay
	m.rayKw = rayClosestSide
	haveAngle := false
	fs := fieldsTop(arg)
	for i := 0; i < len(fs); i++ {
		switch w := fs[i]; w {
		case "closest-side":
			m.rayKw = rayClosestSide
		case "closest-corner":
			m.rayKw = rayClosestCorner
		case "farthest-side":
			m.rayKw = rayFarthestSide
		case "farthest-corner":
			m.rayKw = rayFarthestCorner
		case "sides":
			m.rayKw = raySides
		case "contain":
			m.rayContain = true
		case "at":
			m.rayAt = true
			m.rayX, m.rayY = parsePosPair(fs[i+1:])
			i = len(fs)
		default:
			a, ok := angleOf(w)
			if !ok || haveAngle || math.IsNaN(a) || math.IsInf(a, 0) {
				return false
			}
			haveAngle = true
			m.rayDeg = math.Mod(a*180/math.Pi, 360)
		}
	}
	return haveAngle
}

// ---- resolution ----

// mpSub is one flattened subpath.
type mpSub struct {
	pts    []shapePt
	closed bool
}

// motionMaxSegments bounds the segments a motion path is flattened into.
const motionMaxSegments = 1 << 16

// motionContainer finds the element that establishes the containing block of
// f and the position of f's border box in that element's border box.
func motionContainer(f *Fragment) (cb *Fragment, bx, by float64) {
	st := f.Box.Style
	x, y := 0.0, 0.0
	cur := f
	for steps := 0; cur != nil && steps < 1<<16; steps++ {
		x, y = x+cur.X, y+cur.Y
		p := cur.parent
		if p == nil {
			return nil, 0, 0
		}
		// cur's offsets are relative to p; p is the containing block when it
		// is the right kind of element.
		if p.Kind == FragBox && p.Box != nil && p.Node != NoNode {
			ps := p.Box.Style
			ok := false
			switch st.Position {
			case PositionAbsolute:
				ok = p.parent == nil || ps.Position != PositionStatic || isFixedContainingBlock(ps)
			case PositionFixed:
				ok = p.parent == nil || isFixedContainingBlock(ps)
			default:
				ok = !isInlineKind(ps)
			}
			if ok {
				return p, x, y
			}
		}
		cur = p
	}
	return nil, 0, 0
}

func isInlineKind(st *Style) bool {
	return st.Display == DisplayInline
}

// motionRefRect is the rectangle of a coord-box of the containing block cb, in
// cb's border-box coordinates, with the insets that make shapeContour trace
// that box's edge.
func motionRefRect(cb *Fragment, box Area) (Rect, [4]float64) {
	st := cb.Box.Style
	W, H := cb.W, cb.H
	bt, br, bb, bl := borderUsed(st, EdgeTop), borderUsed(st, EdgeRight), borderUsed(st, EdgeBottom), borderUsed(st, EdgeLeft)
	switch box {
	case AreaPadding:
		return Rect{bl, bt, W - bl - br, H - bt - bb}, [4]float64{bt, br, bb, bl}
	case AreaContent:
		in := [4]float64{cb.padT, W - cb.padL - cb.contW, H - cb.padT - cb.contH, cb.padL}
		return Rect{in[3], in[0], cb.contW, cb.contH}, in
	case AreaMargin:
		m := func(e Edge) float64 {
			if l := st.Margin[e]; l.Kind == LengthPx {
				return l.Px
			}
			return 0
		}
		in := [4]float64{-m(EdgeTop), -m(EdgeRight), -m(EdgeBottom), -m(EdgeLeft)}
		return Rect{in[3], in[0], W - in[3] - in[1], H - in[0] - in[2]}, in
	}
	return Rect{0, 0, W, H}, [4]float64{}
}

// fitRadii scales corner radii down together until neighbouring corners no
// longer overlap on a w by h box (CSS Backgrounds 3 section 5.5).
func fitRadii(r Radii, w, h float64) Radii {
	f := 1.0
	lim := func(sum, side float64) {
		if sum > side && sum > 0 {
			f = math.Min(f, side/sum)
		}
	}
	lim(r[0]+r[2], w)
	lim(r[6]+r[4], w)
	lim(r[1]+r[7], h)
	lim(r[3]+r[5], h)
	if f < 1 {
		for i := range r {
			r[i] *= f
		}
	}
	return r
}

// motionFlatten turns a path into polylines. Curves are cut by their control
// polygon length.
func motionFlatten(p Path, out []mpSub) []mpSub {
	var cur *mpSub
	var cx, cy, sx, sy float64
	ci := 0
	segs := 0
	start := func(x, y float64) {
		out = append(out, mpSub{pts: []shapePt{{x, y}}})
		cur = &out[len(out)-1]
		sx, sy = x, y
	}
	for _, v := range p.Verbs {
		if segs > motionMaxSegments {
			break
		}
		switch v {
		case VerbMove:
			cx, cy = p.Coords[ci], p.Coords[ci+1]
			ci += 2
			start(cx, cy)
		case VerbLine:
			if cur == nil {
				start(cx, cy)
			}
			cx, cy = p.Coords[ci], p.Coords[ci+1]
			ci += 2
			cur.pts = append(cur.pts, shapePt{cx, cy})
			segs++
		case VerbQuad, VerbCubic:
			if cur == nil {
				start(cx, cy)
			}
			var c [4]shapePt
			c[0] = shapePt{cx, cy}
			if v == VerbQuad {
				q1 := shapePt{p.Coords[ci], p.Coords[ci+1]}
				e := shapePt{p.Coords[ci+2], p.Coords[ci+3]}
				ci += 4
				c[1] = c[0].add(q1.sub(c[0]).scale(2.0 / 3))
				c[2] = e.add(q1.sub(e).scale(2.0 / 3))
				c[3] = e
			} else {
				c[1] = shapePt{p.Coords[ci], p.Coords[ci+1]}
				c[2] = shapePt{p.Coords[ci+2], p.Coords[ci+3]}
				c[3] = shapePt{p.Coords[ci+4], p.Coords[ci+5]}
				ci += 6
			}
			ln := gomath.Hypot(c[1].x-c[0].x, c[1].y-c[0].y) + gomath.Hypot(c[2].x-c[1].x, c[2].y-c[1].y) + gomath.Hypot(c[3].x-c[2].x, c[3].y-c[2].y)
			n := int(math.Min(math.Max(math.Ceil(ln/2), 8), 400))
			for i := 1; i <= n; i++ {
				cur.pts = append(cur.pts, cubicPt(c, float64(i)/float64(n)))
			}
			segs += n
			cx, cy = c[3].x, c[3].y
		case VerbClose:
			if cur != nil {
				cur.closed = true
				cx, cy = sx, sy
				// a later segment without a move starts a new subpath at
				// the start of this one
				cur = nil
			}
		}
	}
	return out
}

// rotateToStart reorders the vertices of a closed polygon so that it starts at
// the first vertex for which pick is true, and drops repeated vertices.
func rotateToStart(pts []shapePt, pick func(shapePt) bool) []shapePt {
	n := len(pts)
	k := 0
	for i, p := range pts {
		if pick(p) {
			k = i
			break
		}
	}
	out := make([]shapePt, 0, n)
	for i := 0; i < n; i++ {
		p := pts[(k+i)%n]
		if len(out) == 0 || p != out[len(out)-1] {
			out = append(out, p)
		}
	}
	return out
}

// motionPathOf builds the equivalent path (Motion Path 1 section 3) of the
// box's offset path in the border-box coordinates of the containing block cb.
// (bx, by) is the box's own position there. It reports the polylines and
// whether the path is an unbounded ray.
func motionPathOf(m *motionSpec, cb *Fragment, bx, by float64, ref Rect, ins [4]float64, f *Fragment) (subs []mpSub, ray bool, rayLen float64, rayDir shapePt, ok bool) {
	// The start position of offset-position, used by rays and by shapes that
	// give no centre of their own.
	startX, startY := ref.X+float64(ref.W/2), ref.Y+float64(ref.H/2)
	hasStart := false
	switch m.posKind {
	case 1:
		startX, startY, hasStart = bx, by, true
	case 2:
		startX, startY, hasStart = ref.X+m.posX.Resolve(ref.W), ref.Y+m.posY.Resolve(ref.H), true
	}
	switch m.kind {
	case motionRay:
		sx, sy := startX, startY
		if m.rayAt {
			sx, sy = ref.X+m.rayX.Resolve(ref.W), ref.Y+m.rayY.Resolve(ref.H)
		}
		a := m.rayDeg * math.Pi / 180
		dir := shapePt{gomath.Sin(a), -gomath.Cos(a)}
		l := rayLength(m, ref, sx, sy, dir)
		if m.rayContain {
			l = math.Max(l-float64(math.Max(f.W, f.H)/2), 0)
		}
		pts := []shapePt{{sx, sy}, {sx + float64(dir.x*l), sy + float64(dir.y*l)}}
		return []mpSub{{pts: pts}}, !m.rayContain, l, dir, true
	case motionBox:
		var pb PathBuilder
		st := cb.Box.Style
		rad := outerRadii(st, cb.W, cb.H)
		ks := [4]float64{1, 1, 1, 1}
		if st.Paint.CornerShaped {
			ks = st.Paint.CornerShape
		}
		if ins == ([4]float64{}) {
			shapeContour(&pb, Rect{0, 0, cb.W, cb.H}, rad, ks, ins)
		} else {
			// Chrome traces the padding and content boxes with the border
			// box's radii as they are, not reduced by the borders and padding
			// (observed with Chrome 156), scaled down only to fit.
			shapeContour(&pb, ref, fitRadii(rad, ref.W, ref.H), ks, [4]float64{})
		}
		subs = motionFlatten(pb.P, nil)
		if len(subs) == 0 {
			return nil, false, 0, shapePt{}, false
		}
		minY := math.Inf(1)
		for _, p := range subs[0].pts {
			minY = math.Min(minY, p.y)
		}
		subs[0].pts = rotateToStart(subs[0].pts, func(p shapePt) bool { return p.y <= minY+1e-9 })
		subs[0].closed = true
		return subs, false, 0, shapePt{}, true
	case motionURL:
		if len(m.urlSubs) == 0 {
			return []mpSub{{pts: []shapePt{{bx, by}}}}, false, 0, shapePt{}, true
		}
		// The outline is in the user space of the SVG element, whose origin is
		// the corner of the coord-box (Motion Path 1 section 2.1).
		subs = make([]mpSub, len(m.urlSubs))
		for i, s := range m.urlSubs {
			pts := make([]shapePt, len(s.pts))
			for k, q := range s.pts {
				pts[k] = shapePt{q.x + ref.X, q.y + ref.Y}
			}
			subs[i] = mpSub{pts: pts, closed: s.closed}
		}
		return subs, false, 0, shapePt{}, true
	}
	c := *m.shape
	switch c.Kind {
	case ClipShapeCircle, ClipShapeEllipse:
		if !m.hasAt && hasStart {
			c.PosX, c.PosY = PxLength(startX-ref.X), PxLength(startY-ref.Y)
		}
		cx, cy, rx, ry := clipEllipse(&c, ref)
		if !(rx > 0 || ry > 0) {
			return []mpSub{{pts: []shapePt{{cx + rx, cy}}, closed: true}}, false, 0, shapePt{}, true
		}
		const n = 4 * 90
		pts := make([]shapePt, 0, n)
		for i := 0; i < n; i++ {
			t := 2 * math.Pi * float64(i) / n
			pts = append(pts, shapePt{cx + float64(rx*gomath.Cos(t)), cy + float64(ry*gomath.Sin(t))})
		}
		return []mpSub{{pts: pts, closed: true}}, false, 0, shapePt{}, true
	case ClipShapePath, ClipShapeShape:
		var pb PathBuilder
		// shape() coordinates count from the reference box's corner, but
		// path() ones from the box's own corner, whatever offset-position
		// says (observed with Chrome 156).
		r := ref
		if c.Kind == ClipShapePath {
			r = Rect{bx, by, ref.W, ref.H}
		}
		if c.Kind == ClipShapeShape {
			if !shapeFunctionPathOpen(&pb, c.PathData, r, false) {
				return nil, false, 0, shapePt{}, false
			}
		} else if !clipShapePath(&pb, &c, r) {
			return nil, false, 0, shapePt{}, false
		}
		subs = motionFlatten(pb.P, nil)
		// A path is a closed loop only when its last command closes it.
		if n := len(pb.P.Verbs); n > 0 && pb.P.Verbs[n-1] != VerbClose {
			for i := range subs {
				subs[i].closed = false
			}
		}
		return subs, false, 0, shapePt{}, len(subs) > 0
	}
	var pb PathBuilder
	if !clipShapePath(&pb, &c, ref) {
		return nil, false, 0, shapePt{}, false
	}
	subs = motionFlatten(pb.P, nil)
	if len(subs) == 0 || len(subs[0].pts) == 0 {
		return nil, false, 0, shapePt{}, false
	}
	// inset(), rect() and xywh() start at the left end of the top edge and
	// polygon() at its first point.
	if c.Kind == ClipShapeInset {
		minY := math.Inf(1)
		for _, p := range subs[0].pts {
			minY = math.Min(minY, p.y)
		}
		subs[0].pts = rotateToStart(subs[0].pts, func(p shapePt) bool { return p.y <= minY+1e-9 })
	}
	for i := range subs {
		subs[i].closed = true
	}
	return subs, false, 0, shapePt{}, true
}

// rayLength is the length of a ray() against the containing block's box ref
// (Motion Path 1 section 2.1.1).
func rayLength(m *motionSpec, ref Rect, sx, sy float64, dir shapePt) float64 {
	l, r, t, b := sx-ref.X, ref.X+ref.W-sx, sy-ref.Y, ref.Y+ref.H-sy
	inside := l >= 0 && r >= 0 && t >= 0 && b >= 0
	switch m.rayKw {
	case rayClosestSide:
		if inside {
			return math.Min(math.Min(l, r), math.Min(t, b))
		}
		// outside: the sides extend to infinity
		return math.Min(math.Min(math.Abs(l), math.Abs(r)), math.Min(math.Abs(t), math.Abs(b)))
	case rayFarthestSide:
		if inside {
			return math.Max(math.Max(l, r), math.Max(t, b))
		}
		return math.Max(math.Max(math.Abs(l), math.Abs(r)), math.Max(math.Abs(t), math.Abs(b)))
	case rayClosestCorner, rayFarthestCorner:
		dx0, dx1 := math.Abs(l), math.Abs(r)
		dy0, dy1 := math.Abs(t), math.Abs(b)
		if m.rayKw == rayClosestCorner {
			return gomath.Hypot(math.Min(dx0, dx1), math.Min(dy0, dy1))
		}
		return gomath.Hypot(math.Max(dx0, dx1), math.Max(dy0, dy1))
	}
	// sides: where the ray leaves the box; nothing when it starts outside. A
	// start on the boundary counts as inside, so a ray that begins on the left
	// edge and heads right still crosses the box.
	if !inside {
		return 0
	}
	best := math.Inf(1)
	if dir.x > 1e-12 {
		best = math.Min(best, r/dir.x)
	} else if dir.x < -1e-12 {
		best = math.Min(best, l/-dir.x)
	}
	if dir.y > 1e-12 {
		best = math.Min(best, b/dir.y)
	} else if dir.y < -1e-12 {
		best = math.Min(best, t/-dir.y)
	}
	if math.IsInf(best, 1) {
		return 0
	}
	return best
}

// motionPoint finds the point at distance d along the polylines and the path
// direction there. The direction at a join between segments is the bisector
// of the two (SVG 2 section 9.4 path directionality).
//
// With joins set, a point at a vertex takes the bisector of the two segments
// that meet there; otherwise it takes the direction of the segment that
// follows, as a path element's tangent does.
func motionPoint(subs []mpSub, d float64, joins bool) (p, dir shapePt) {
	type seg struct{ a, b shapePt }
	var segs []seg
	closedAll := len(subs) == 1 && subs[0].closed
	for _, s := range subs {
		for i := 0; i+1 < len(s.pts); i++ {
			segs = append(segs, seg{s.pts[i], s.pts[i+1]})
		}
		if s.closed && len(s.pts) > 1 {
			segs = append(segs, seg{s.pts[len(s.pts)-1], s.pts[0]})
		}
	}
	// zero-length segments carry no direction
	k := 0
	for _, s := range segs {
		if s.a != s.b {
			segs[k] = s
			k++
		}
	}
	segs = segs[:k]
	if len(segs) == 0 {
		if len(subs) > 0 && len(subs[0].pts) > 0 {
			return subs[0].pts[0], shapePt{1, 0}
		}
		return shapePt{}, shapePt{1, 0}
	}
	unit := func(s seg) shapePt { return s.b.sub(s.a).norm() }
	const eps = 1e-7
	acc := 0.0
	for i, s := range segs {
		l := gomath.Hypot(s.b.x-s.a.x, s.b.y-s.a.y)
		if d <= acc+l+eps || i == len(segs)-1 {
			t := math.Min(math.Max((d-acc)/l, 0), 1)
			p = s.a.add(s.b.sub(s.a).scale(t))
			dir = unit(s)
			join := func(u, v shapePt) shapePt {
				sum := u.add(v)
				if gomath.Hypot(sum.x, sum.y) < 1e-9 {
					return v
				}
				return sum.norm()
			}
			if !joins {
				if acc+l-d < eps && i < len(segs)-1 {
					dir = unit(segs[i+1])
				}
			} else if d-acc < eps && (i > 0 || closedAll) {
				prev := segs[(i+len(segs)-1)%len(segs)]
				dir = join(unit(prev), dir)
			} else if acc+l-d < eps && (i < len(segs)-1 || closedAll) {
				dir = join(dir, unit(segs[(i+1)%len(segs)]))
			}
			return p, dir
		}
		acc += l
	}
	return shapePt{}, shapePt{1, 0}
}

func polyLength(subs []mpSub) float64 {
	total := 0.0
	for _, s := range subs {
		for i := 0; i+1 < len(s.pts); i++ {
			total += gomath.Hypot(s.pts[i+1].x-s.pts[i].x, s.pts[i+1].y-s.pts[i].y)
		}
		if s.closed && len(s.pts) > 1 {
			total += gomath.Hypot(s.pts[0].x-s.pts[len(s.pts)-1].x, s.pts[0].y-s.pts[len(s.pts)-1].y)
		}
	}
	return total
}

// motionAffine is the offset transform of f in the coordinates of its border
// box, already conjugated for the transform origin (ox, oy) given from the
// border box's corner: the caller wraps the whole list in the origin shift.
func motionAffine(f *Fragment, m *motionSpec, rx, ry, rw, rh float64) affine {
	cb, bx, by := motionContainer(f)
	if cb == nil || cb.Box == nil {
		return identityAffine
	}
	ref, ins := motionRefRect(cb, m.box)
	subs, isRay, rayLen, rayDir, ok := motionPathOf(m, cb, bx, by, ref, ins, f)
	if !ok {
		return identityAffine
	}
	st := f.Box.Style
	total := polyLength(subs)
	if m.kind == motionRay {
		total = rayLen
	}
	dist := m.dist.Resolve(total)
	switch {
	case isRay:
	case m.kind == motionRay: // ray with contain: an unclosed interval
		dist = math.Min(math.Max(dist, 0), total)
	case len(subs) == 1 && !subs[0].closed || len(subs) > 1 && !subs[len(subs)-1].closed:
		dist = math.Min(math.Max(dist, 0), total)
	default:
		if total > 0 {
			dist = math.Mod(dist, total)
			if dist < 0 {
				dist += total
			}
		} else {
			dist = 0
		}
	}
	var p, dir shapePt
	if m.kind == motionRay {
		p = subs[0].pts[0].add(rayDir.scale(dist))
		dir = rayDir
	} else {
		p, dir = motionPoint(subs, dist, m.kind != motionURL || m.urlSmooth)
	}
	ox := rx + st.TransformOrigin[0].Resolve(rw)
	oy := ry + st.TransformOrigin[1].Resolve(rh)
	ax, ay := ox, oy
	if !m.anchorAuto {
		ax, ay = rx+m.anchorX.Resolve(rw), ry+m.anchorY.Resolve(rh)
	}
	ang := m.rotDeg
	if m.rotAuto {
		ang += gomath.Atan2(dir.y, dir.x) * 180 / math.Pi
		if m.rotReverse {
			ang += 180
		}
	}
	r := ang * math.Pi / 180
	rot := affine{gomath.Cos(r), gomath.Sin(r), -gomath.Sin(r), gomath.Cos(r), 0, 0}
	tr := func(x, y float64) affine { return affine{1, 0, 0, 1, x, y} }
	// translate(P - A) puts the anchor on the point; the rotation turns the
	// box about the anchor.
	d := tr(p.x-(bx+ax), p.y-(by+ay))
	return d.mul(tr(ax-ox, ay-oy)).mul(rot).mul(tr(ox-ax, oy-ay))
}

// motionResolve returns the computed transform text of f with the offset
// transform written out as a matrix.
func motionResolve(f *Fragment, st *Style, rx, ry, rw, rh float64) string {
	i := indexOf(st.Transform, motionToken)
	if i < 0 {
		return st.Transform
	}
	a := identityAffine
	if st.motion != nil {
		a = motionAffine(f, st.motion, rx, ry, rw, rh)
	}
	b := make([]byte, 0, len(st.Transform)+96)
	b = append(b, st.Transform[:i]...)
	b = append(b, "matrix("...)
	for k, v := range a {
		if k > 0 {
			b = append(b, ',')
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0
		}
		b = strconv.AppendFloat(b, v, 'g', -1, 64)
	}
	b = append(b, ')')
	b = append(b, st.Transform[i+len(motionToken):]...)
	return string(b)
}
