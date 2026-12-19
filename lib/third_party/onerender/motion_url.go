package onerender

import (
	"math"
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/onehtml"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// urlFragmentID returns the id of a same-document url(#id) reference, or "".
func urlFragmentID(w string) string {
	if !hasPrefix(w, "url(") || w[len(w)-1] != ')' {
		return ""
	}
	v := trimSpace(w[4 : len(w)-1])
	if n := len(v); n >= 2 && (v[0] == '"' || v[0] == '\'') && v[n-1] == v[0] {
		v = v[1 : n-1]
	}
	if len(v) < 2 || v[0] != '#' {
		return ""
	}
	return v[1:]
}

// resolveMotionURL reads the SVG shape that offset-path: url() names into the
// style, so the motion path follows its outline (Motion Path 1 section 2.1:
// url() refers to an SVG basic shape or path element). A reference to anything
// else leaves the empty path.
func (p *Page) resolveMotionURL(st *Style) {
	m := st.motion
	if m == nil || m.kind != motionURL || m.urlID == "" || p.doc == nil {
		return
	}
	n := p.doc.ElementByID(m.urlID)
	if !n.Valid() {
		return
	}
	subs, ok := svgOutline(n)
	smooth := n.Name() == "circle" || n.Name() == "ellipse"
	if !ok {
		return
	}
	// Styles are shared between boxes: replace the spec rather than edit it.
	cp := *m
	cp.urlSubs, cp.urlSmooth = subs, smooth
	st.motion = &cp
}

// svgOutline flattens the outline of an SVG shape element in its own user
// space. Rectangles start at their top-left corner and ellipses at their
// rightmost point, both running clockwise (SVG 2 sections 10.2 and 10.3).
func svgOutline(n onehtml.Node) ([]mpSub, bool) {
	num := func(name string) float64 {
		a, ok := n.Attribute(name)
		if !ok {
			return 0
		}
		v := trimSpace(a.Value())
		if k := len(v); k > 2 && asciiLower(v[k-2:]) == "px" {
			v = v[:k-2]
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0
		}
		return f
	}
	switch n.Name() {
	case "rect":
		x, y, w, h := num("x"), num("y"), num("width"), num("height")
		if !(w > 0 && h > 0) {
			return nil, false
		}
		rx, ry := num("rx"), num("ry")
		if rx <= 0 && ry > 0 {
			rx = ry
		}
		if ry <= 0 && rx > 0 {
			ry = rx
		}
		rx, ry = math.Min(math.Max(rx, 0), w/2), math.Min(math.Max(ry, 0), h/2)
		if rx == 0 || ry == 0 {
			return []mpSub{{pts: []shapePt{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, closed: true}}, true
		}
		var pts []shapePt
		arc := func(cx, cy, from float64) {
			const steps = 45
			for i := 0; i <= steps; i++ {
				a := (from + 90*float64(i)/steps) * math.Pi / 180
				pts = append(pts, shapePt{cx + float64(rx*gomath.Cos(a)), cy + float64(ry*gomath.Sin(a))})
			}
		}
		arc(x+w-rx, y+ry, -90)
		arc(x+w-rx, y+h-ry, 0)
		arc(x+rx, y+h-ry, 90)
		arc(x+rx, y+ry, 180)
		// The top edge's start sits at the first point of the top-right arc's
		// predecessor, the left end of the straight top edge.
		pts = append([]shapePt{{x + rx, y}}, pts...)
		return []mpSub{{pts: pts, closed: true}}, true
	case "circle", "ellipse":
		cx, cy, rx, ry := num("cx"), num("cy"), num("r"), num("r")
		if n.Name() == "ellipse" {
			rx, ry = num("rx"), num("ry")
		}
		if !(rx > 0 && ry > 0) {
			return nil, false
		}
		const steps = 720
		pts := make([]shapePt, 0, steps)
		for i := 0; i < steps; i++ {
			a := 2 * math.Pi * float64(i) / steps
			pts = append(pts, shapePt{cx + float64(rx*gomath.Cos(a)), cy + float64(ry*gomath.Sin(a))})
		}
		return []mpSub{{pts: pts, closed: true}}, true
	case "line":
		return []mpSub{{pts: []shapePt{{num("x1"), num("y1")}, {num("x2"), num("y2")}}}}, true
	case "polyline", "polygon":
		a, _ := n.Attribute("points")
		var v []float64
		cur := ""
		flush := func() {
			if cur != "" {
				if f, err := strconv.ParseFloat(cur, 64); err == nil {
					v = append(v, f)
				}
				cur = ""
			}
		}
		s := a.Value()
		for i := 0; i < len(s) && len(v) < 1<<16; i++ {
			switch c := s[i]; {
			case c == ' ' || c == ',' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
				flush()
			case (c == '-' || c == '+') && cur != "" && cur[len(cur)-1] != 'e' && cur[len(cur)-1] != 'E':
				flush()
				cur = string(c)
			default:
				cur += string(c)
			}
		}
		flush()
		if len(v) < 4 {
			return nil, false
		}
		pts := make([]shapePt, 0, len(v)/2)
		for i := 0; i+1 < len(v); i += 2 {
			pts = append(pts, shapePt{v[i], v[i+1]})
		}
		return []mpSub{{pts: pts, closed: n.Name() == "polygon"}}, true
	case "path":
		a, ok := n.Attribute("d")
		if !ok {
			return nil, false
		}
		var pb PathBuilder
		if !parseSVGPath(a.Value(), 0, 0, &pb) || len(pb.P.Verbs) == 0 {
			return nil, false
		}
		subs := motionFlatten(pb.P, nil)
		if last := pb.P.Verbs[len(pb.P.Verbs)-1]; last != VerbClose {
			for i := range subs {
				subs[i].closed = false
			}
		}
		return subs, len(subs) > 0
	}
	return nil, false
}
