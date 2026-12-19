package onerender

import "github.com/stubbedev/lys/lib/third_party/onehtml"

// fixRelativeUnits reads again the properties whose computed text the cascade
// leaves in font-relative, root-relative or viewport units (CSS Values 4
// section 6.1: a length in such a unit computes to the absolute length it
// stands for), now that the element's font size, the root's and the viewport
// are known. The first read in parseComputed knows neither the root font
// size nor the viewport, and the corner radii, the clip shapes, border-image
// widths and outsets and the masks did not convert at all. Properties without
// a relative unit are left as the first read set them, so the common case
// costs one scan of each value.
func fixRelativeUnits(st *Style, cs *onehtml.ComputedStyle, u unitCtx, parent *Style) {
	get := func(name string) string {
		v := cs.Get(name)
		if hasScaledUnit(v) {
			uu := u
			// A transform taken with inherit is the parent's computed value:
			// its font-relative lengths were already absolute there (CSS
			// Transforms 1 sections 6 and 8).
			if parent != nil && (name == "transform" || name == "translate" || name == "transform-origin") {
				if src, ok := cs.Source(name); ok && src.Inherited {
					uu.fs = parent.FontSize
				}
			}
			return pxify(v, uu, false)
		}
		return v
	}
	// CSS Backgrounds 3 section 5.1: each corner takes one or two
	// <length-percentage> values.
	for i, c := range cornerProps {
		if v := cs.Get(c); hasScaledUnit(v) {
			st.BorderRadius[i] = parseRadius(pxify(v, u, false))
		}
	}
	ps := &st.Paint
	cur := st.Color
	if v := cs.Get("box-shadow"); hasScaledUnit(v) {
		ps.BoxShadow = parseShadows(get("box-shadow"), cur, false)
	}
	if v := cs.Get("text-shadow"); hasScaledUnit(v) {
		ps.TextShadow = parseShadows(get("text-shadow"), cur, true)
	}
	if ps.Outline.Style != BorderNone {
		// CSS UI 4 section 3: outline-width and outline-offset.
		if v := cs.Get("outline-width"); hasScaledUnit(v) {
			ps.Outline.Width = pxOr(get("outline-width"), 3)
		}
		if v := cs.Get("outline-offset"); hasScaledUnit(v) {
			ps.Outline.Offset = pxOr(get("outline-offset"), 0)
		}
	}
	if v := cs.Get("contain-intrinsic-width"); hasScaledUnit(v) {
		st.ContainIntrinsicW = containIntrinsicPx(get("contain-intrinsic-width"))
	}
	if v := cs.Get("contain-intrinsic-height"); hasScaledUnit(v) {
		st.ContainIntrinsicH = containIntrinsicPx(get("contain-intrinsic-height"))
	}
	if v := cs.Get("perspective"); hasScaledUnit(v) {
		ps.Perspective = 0
		if l, ok := ParseLength(get("perspective")); ok && l.Kind == LengthPx && l.Px >= 0 {
			ps.Perspective = max(l.Px, 1)
		}
	}
	if v := cs.Get("perspective-origin"); hasScaledUnit(v) {
		var buf [4]string
		ps.PerspectiveOrigin[0], ps.PerspectiveOrigin[1] = parseOriginPair(appendSpaces(buf[:0], get("perspective-origin")), PercentLength(50), PercentLength(50))
	}
	// CSS Transforms 1 section 2: lengths in transform and translate may use
	// any unit, the viewport's included.
	if hasScaledUnit(cs.Get("transform")) || hasScaledUnit(cs.Get("translate")) {
		mo := ""
		if indexOf(st.Transform, motionToken) >= 0 {
			mo = motionToken
		}
		st.Transform = composeTransform(get("translate"), cs.Get("rotate"), cs.Get("scale"), mo, get("transform"))
	}
	if v := cs.Get("transform-origin"); hasScaledUnit(v) {
		var buf [4]string
		of := appendSpaces(buf[:0], get("transform-origin"))
		st.TransformOrigin[0], st.TransformOrigin[1] = parseOriginPair(of, st.TransformOrigin[0], st.TransformOrigin[1])
		st.TransformOriginZ = originZ(of)
	}
	if v := cs.Get("border-spacing"); hasScaledUnit(v) {
		var buf [4]string
		switch f := appendSpaces(buf[:0], get("border-spacing")); len(f) {
		case 1:
			st.Table.SpacingH = nonNegPx(f[0])
			st.Table.SpacingV = st.Table.SpacingH
		case 2:
			st.Table.SpacingH, st.Table.SpacingV = nonNegPx(f[0]), nonNegPx(f[1])
		}
	}
	if m := st.motion; m != nil {
		if v := cs.Get("offset-distance"); hasScaledUnit(v) {
			// The spec is shared with the style class it came from.
			c := *m
			if d, ok := ParseLength(trimSpace(get("offset-distance"))); ok {
				c.dist = d
			}
			st.motion = &c
		}
	}
	// CSS Shapes 1 section 3 and CSS Masking 1 section 5.1: basic shapes.
	if st.ClipPath != "" && !hasPrefix(st.ClipPath, "clip ") {
		if v := cs.Get("clip-path"); hasScaledUnit(v) {
			ps.Clip = parseClipPath(get("clip-path"))
		}
	}
	// CSS Backgrounds 3 section 6.1: border-image-width and -outset take
	// lengths as well as numbers.
	if ps.BorderImage != nil {
		for _, n := range [...]string{"border-image", "border-image-width", "border-image-outset"} {
			if hasScaledUnit(cs.Get(n)) {
				ps.BorderImage = parseBorderImage(func(name string) string {
					if name == "border-image-source" {
						return cs.Get(name)
					}
					return get(name)
				}, cur)
				break
			}
		}
	}
	if len(ps.Masks) > 0 {
		for _, n := range [...]string{"mask", "mask-position", "mask-size"} {
			if hasScaledUnit(cs.Get(n)) {
				ps.Masks = nil
				parseMasks(ps, get, cur)
				break
			}
		}
	}
}

// hasScaledUnit reports whether s holds a dimension in a length unit other
// than px (em, rem, vw, cm, ...), which pxify would rewrite.
func hasScaledUnit(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			if c != '.' || i+1 >= len(s) || s[i+1] < '0' || s[i+1] > '9' {
				continue
			}
		}
		if i > 0 && (isAlpha(s[i-1]) || s[i-1] == '-' && i > 1 && isAlpha(s[i-2]) || s[i-1] == '_') {
			// Digits inside an identifier.
			continue
		}
		j := i
		for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
			j++
		}
		k := j
		for k < len(s) && isAlpha(s[k]) {
			k++
		}
		if k > j {
			if unit := s[j:k]; asciiLower(unit) != "px" {
				if _, ok := unitScale(unit, 1, 1, 1, 1, 1, 1); ok {
					return true
				}
			}
		}
		i = k - 1
		if k == j {
			i = j - 1
		}
	}
	return false
}
