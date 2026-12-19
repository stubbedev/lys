package onerender

import (
	"math"
	"strconv"
)

// areaHalfBorder is the half-border-box geometry box of border-shape: the
// line half way between the border edge and the padding edge (CSS Borders 4
// section 7.3).
const areaHalfBorder Area = 254

// BorderShapeSpec is a computed border-shape (CSS Borders 4 section 7). One
// shape strokes the border along its path (Stroke is true); two shapes fill
// the area between them.
type BorderShapeSpec struct {
	// Stroke is true when one shape was written: it strokes the border along
	// its path. When false, Outer and Inner bound the filled area.
	Stroke bool
	// Outer is the outer shape (the only one in stroke mode).
	Outer ClipShape
	// Inner is the inner shape; it is the zero value in stroke mode.
	Inner ClipShape
	// OuterBox and InnerBox are the geometry boxes the shapes refer to, with
	// the defaults of section 7.3 already applied. InnerBox is the zero value
	// in stroke mode.
	OuterBox, InnerBox Area
}

// parseCornerShapeValue reads one <corner-shape-value> (CSS Borders 4 section
// 3.7) as its superellipse parameter. ok is false for anything else.
func parseCornerShapeValue(s string) (k float64, ok bool) {
	s = trimSpace(s)
	switch s {
	case "round":
		return 1, true
	case "squircle":
		return 2, true
	case "square":
		return math.Inf(1), true
	case "bevel":
		return 0, true
	case "scoop":
		return -1, true
	case "notch":
		return math.Inf(-1), true
	}
	if hasPrefix(s, "superellipse(") && len(s) > 14 && s[len(s)-1] == ')' {
		a := trimSpace(s[13 : len(s)-1])
		switch a {
		case "infinity":
			return math.Inf(1), true
		case "-infinity":
			return math.Inf(-1), true
		}
		if v, err := strconv.ParseFloat(a, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v, true
		}
	}
	return 0, false
}

// cornerShapeLonghands lists the physical corner-shape longhands in the order
// top-left, top-right, bottom-right, bottom-left.
var cornerShapeLonghands = [4]string{"corner-top-left-shape", "corner-top-right-shape", "corner-bottom-right-shape", "corner-bottom-left-shape"}

// parseShapeStyle reads corner-shape and border-shape into the paint style.
// The corner-shape shorthand reaches us unexpanded, so it is read here: one to
// four values for the top-left, top-right, bottom-right and bottom-left
// corners, a missing one copying the corner opposite it (CSS Borders 4
// section 3.8.2). A written longhand that is not round wins over it.
func parseShapeStyle(ps *PaintStyle, get func(string) string) {
	ps.CornerShaped = false
	ks := [4]float64{1, 1, 1, 1}
	var buf [4]string
	if fs := appendSpaces(buf[:0], get("corner-shape")); len(fs) >= 1 && len(fs) <= 4 {
		var vs [4]float64
		ok := true
		for i, f := range fs {
			vs[i], ok = parseCornerShapeValue(f)
			if !ok {
				break
			}
		}
		if ok {
			switch len(fs) {
			case 1:
				vs[1], vs[2], vs[3] = vs[0], vs[0], vs[0]
			case 2:
				vs[2], vs[3] = vs[0], vs[1]
			case 3:
				vs[3] = vs[1]
			}
			ks = vs
		}
	}
	for i, name := range cornerShapeLonghands {
		if k, ok := parseCornerShapeValue(get(name)); ok && k != 1 {
			ks[i] = k
		}
		if ks[i] != 1 {
			ps.CornerShaped = true
		}
	}
	ps.CornerShape = ks
	ps.BorderShape = parseBorderShape(get("border-shape"))
}

// parseBorderShape reads border-shape: none | [ <basic-shape> <geometry-box>? ]{1,2}.
func parseBorderShape(s string) *BorderShapeSpec {
	s = trimSpace(s)
	if s == "" || s == "none" {
		return nil
	}
	var shapes [2]ClipShape
	var boxes [2]Area
	n := 0
	fs := fieldsTop(s)
	for i := 0; i < len(fs); {
		if n == 2 {
			return nil
		}
		shape := fs[i]
		i++
		box := areaUnset
		if i < len(fs) {
			switch fs[i] {
			case "border-box":
				box = AreaBorder
			case "padding-box":
				box = AreaPadding
			case "content-box":
				box = AreaContent
			case "margin-box":
				box = AreaMargin
			case "half-border-box":
				box = areaHalfBorder
			}
			if box != areaUnset {
				i++
			}
		}
		c := parseClipPath(shape)
		if c == nil || c.Kind == ClipShapeBox || c.Kind == ClipShapeURL {
			return nil
		}
		shapes[n] = *c
		boxes[n] = box
		n++
	}
	if n == 0 {
		return nil
	}
	for i := 0; i < n; i++ {
		if boxes[i] != areaUnset {
			continue
		}
		switch {
		case n == 1:
			boxes[i] = areaHalfBorder
		case i == 0:
			boxes[i] = AreaBorder
		default:
			boxes[i] = AreaPadding
		}
	}
	spec := &BorderShapeSpec{Stroke: n == 1, Outer: shapes[0], OuterBox: boxes[0]}
	if n == 2 {
		spec.Inner, spec.InnerBox = shapes[1], boxes[1]
	}
	return spec
}
