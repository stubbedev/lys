package onerender

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// transform-box: view-box (CSS Transforms 1 section 6) takes the reference
// box of a transform from the nearest SVG viewport: the view box when the
// svg element has one, else the box its width and height make at the origin.
// Percentages in the transform-origin and in translate() resolve against that
// box. The SVG renderer reads the box from the element instead, so the
// transform is written out here in user units around the resolved origin.

// svgViewBox returns the reference box of the nearest svg element at or above
// id: its origin and size in user units.
func svgViewBox(t *Tree, id NodeID) (x, y, w, h float64, ok bool) {
	for n := id; n != NoNode; n = t.nodes[n].parent {
		nd := &t.nodes[n]
		if nd.kind != NodeElement || nd.tag != "svg" {
			continue
		}
		if vb, has := t.Attr(n, "viewBox"); has {
			f := parseNumbers(vb, 4)
			if len(f) == 4 && f[2] > 0 && f[3] > 0 {
				return f[0], f[1], f[2], f[3], true
			}
		}
		wv, _ := t.Attr(n, "width")
		hv, _ := t.Attr(n, "height")
		wf, ok1 := parseNum(strings.TrimSuffix(trimSpace(wv), "px"))
		hf, ok2 := parseNum(strings.TrimSuffix(trimSpace(hv), "px"))
		if ok1 && ok2 && wf > 0 && hf > 0 {
			return 0, 0, wf, hf, true
		}
		return 0, 0, 0, 0, false
	}
	return 0, 0, 0, 0, false
}

// viewBoxTransform returns the transform attribute that stands for the CSS
// transform xf with the origin origin against the box, or "" when a part of
// it is not understood (the caller then leaves the declarations as they are).
func viewBoxTransform(xf, origin string, bx, by, bw, bh float64) string {
	ox, oy := bx, by
	if f := strings.Fields(origin); len(f) > 0 {
		var okx, oky bool
		ox, okx = viewBoxOffset(f[0], bw, true)
		oy, oky = by, true
		if len(f) > 1 {
			oy, oky = viewBoxOffset(f[1], bh, false)
		}
		if !okx || !oky {
			return ""
		}
		ox += bx
		oy += by
	}
	body, ok := viewBoxPercents(xf, bw, bh)
	if !ok {
		return ""
	}
	num := func(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }
	return "translate(" + num(ox) + " " + num(oy) + ") " + svgTransformAttr(body) + " translate(" + num(-ox) + " " + num(-oy) + ")"
}

// viewBoxOffset resolves one transform-origin component against a box side.
func viewBoxOffset(s string, side float64, horizontal bool) (float64, bool) {
	switch asciiLower(s) {
	case "left", "top":
		return 0, true
	case "center":
		return side / 2, true
	case "right", "bottom":
		return side, true
	}
	if strings.HasSuffix(s, "%") {
		f, ok := parseNum(s[:len(s)-1])
		return float64(f*side) / 100, ok
	}
	f, ok := parseNum(strings.TrimSuffix(s, "px"))
	return f, ok
}

// viewBoxPercents rewrites the percentage arguments of translate(),
// translateX() and translateY() in a transform list to user units.
func viewBoxPercents(v string, bw, bh float64) (string, bool) {
	var out strings.Builder
	for i := 0; i < len(v); {
		open := strings.IndexByte(v[i:], '(')
		if open < 0 {
			out.WriteString(v[i:])
			break
		}
		closeAt := strings.IndexByte(v[i+open:], ')')
		if closeAt < 0 {
			return "", false
		}
		name := asciiLower(trimSpace(v[i : i+open]))
		args := v[i+open+1 : i+open+closeAt]
		out.WriteString(v[i : i+open+1])
		if name == "translate" || name == "translatex" || name == "translatey" {
			parts := strings.FieldsFunc(args, func(r rune) bool { return r == ',' || r == ' ' })
			for k, a := range parts {
				side := bw
				if name == "translatey" || (name == "translate" && k == 1) {
					side = bh
				}
				if strings.HasSuffix(a, "%") {
					f, ok := parseNum(a[:len(a)-1])
					if !ok {
						return "", false
					}
					a = strconv.FormatFloat(float64(f*side)/100, 'f', -1, 64)
				}
				if k > 0 {
					out.WriteByte(',')
				}
				out.WriteString(a)
			}
		} else {
			out.WriteString(args)
		}
		out.WriteByte(')')
		i += open + closeAt + 1
	}
	return out.String(), true
}

// svgViewBoxTransform is the view-box case of svgCascade: it returns the
// transform attribute for an element a rule gave transform-box: view-box and a
// transform, and whether it applied.
func (p *Page) svgViewBoxTransform(id NodeID, cs *onehtml.ComputedStyle, xf string) (string, bool) {
	if xf == "" || xf == "none" {
		return "", false
	}
	if src, ok := cs.Source("transform-box"); !ok || src.Initial || src.Inherited || trimSpace(cs.Get("transform-box")) != "view-box" {
		return "", false
	}
	bx, by, bw, bh, ok := svgViewBox(p.tree, id)
	if !ok {
		return "", false
	}
	origin := "0 0" // the initial origin of an SVG element without a CSS layout box
	if src, ok := cs.Source("transform-origin"); ok && !src.Initial && !src.Inherited {
		origin = cs.Get("transform-origin")
	}
	out := viewBoxTransform(xf, origin, bx, by, bw, bh)
	return out, out != ""
}
