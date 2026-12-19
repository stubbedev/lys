package onerender

import "strings"

// The cascade keeps the mask and border-image shorthands as text without
// setting their longhands. getComputedStyle answers the longhands, so the
// declarations that name them are replayed in order, as the grid shorthands
// are, and the longhand asked for is read from the result (CSS Masking 1
// section 6.1, CSS Backgrounds 3 section 6.7).

// shorthandLonghand returns the longhand name as the declared mask or
// border-image shorthands leave it; ok is false when no such shorthand is
// declared, so the cascade's own value stands.
func shorthandLonghand(name string, c fixCtx) (string, bool) {
	if c.styles == nil || !c.n.Valid() {
		return "", false
	}
	short := "mask"
	if hasPrefix(name, "border-image") {
		short = "border-image"
	}
	decls := declaredWhere(c.styles, c.n, func(n string) bool { return n == short || hasPrefix(n, short+"-") })
	has := false
	for _, d := range decls {
		if d.name == short {
			has = true
		}
	}
	if !has {
		return "", false
	}
	var vals map[string]string
	for _, d := range decls {
		if d.name == short {
			if short == "mask" {
				vals = maskLonghands(d.value)
			} else {
				vals = borderImageLonghands(d.value)
			}
			if vals == nil {
				return "", false
			}
		} else if vals != nil {
			vals[d.name] = d.value
		}
	}
	v, ok := vals[name]
	return v, ok
}

// maskLonghands expands a mask shorthand layer list into one value per
// longhand, a comma list with one item per layer.
func maskLonghands(short string) map[string]string {
	short = trimSpace(short)
	if asciiLower(short) == "none" {
		short = "none"
	}
	layers := paintSplit(short, ',')
	if len(layers) == 0 || len(layers) > 64 {
		return nil
	}
	cols := map[string][]string{}
	add := func(k, v string) { cols[k] = append(cols[k], v) }
	for _, layer := range layers {
		img, mode, rep, comp := "none", "match-source", "repeat", "add"
		var pos, size, boxes, reps []string
		afterSlash := false
		for _, w := range fieldsTop(spaceSlashes(layer)) {
			lw := asciiLower(w)
			switch {
			case w == "/":
				afterSlash = true
			case lw == "alpha" || lw == "luminance" || lw == "match-source":
				mode = lw
			case lw == "add" || lw == "subtract" || lw == "intersect" || lw == "exclude":
				comp = lw
			case lw == "repeat" || lw == "no-repeat" || lw == "repeat-x" || lw == "repeat-y" || lw == "space" || lw == "round":
				reps = append(reps, lw)
			case lw == "border-box" || lw == "padding-box" || lw == "content-box" || lw == "fill-box" || lw == "stroke-box" || lw == "view-box" || lw == "no-clip":
				boxes = append(boxes, lw)
			case lw == "none" || hasPrefix(lw, "url(") || indexOf(lw, "gradient(") >= 0 || hasPrefix(lw, "image-set(") || hasPrefix(lw, "src(") || hasPrefix(lw, "element(") || hasPrefix(lw, "cross-fade("):
				img = w
			case afterSlash:
				size = append(size, w)
			default:
				pos = append(pos, w)
			}
		}
		origin, clip := "border-box", "border-box"
		switch len(boxes) {
		case 1:
			origin = boxes[0]
			clip = boxes[0]
		case 2:
			origin, clip = boxes[0], boxes[1]
		}
		if origin == "no-clip" {
			origin = "border-box"
		}
		if len(reps) > 0 {
			rep = strings.Join(reps, " ")
		}
		add("mask-image", img)
		add("mask-mode", mode)
		add("mask-repeat", rep)
		add("mask-position", maskPositionText(pos))
		add("mask-size", maskSizeText(size))
		add("mask-origin", origin)
		add("mask-clip", clip)
		add("mask-composite", comp)
	}
	out := make(map[string]string, len(cols))
	for k, v := range cols {
		out[k] = strings.Join(v, ", ")
	}
	return out
}

// maskSizeText writes the words after the slash: one length is the width
// with an automatic height.
func maskSizeText(w []string) string {
	switch len(w) {
	case 0:
		return "auto"
	case 1:
		if k := asciiLower(w[0]); k == "cover" || k == "contain" || k == "auto" {
			return k
		}
		return w[0] + " auto"
	}
	return strings.Join(w, " ")
}

// maskPositionText writes a <position> of one or two components with its
// keywords as percentages, as a computed value; longer forms are kept as
// written.
func maskPositionText(w []string) string {
	switch len(w) {
	case 0:
		return "0% 0%"
	case 1:
		switch asciiLower(w[0]) {
		case "top":
			return "50% 0%"
		case "bottom":
			return "50% 100%"
		case "center":
			return "50% 50%"
		}
		return positionKeyword(asciiLower(w[0])) + " 50%"
	case 2:
		a, b := asciiLower(w[0]), asciiLower(w[1])
		if a == "top" || a == "bottom" || b == "left" || b == "right" {
			a, b = b, a
		}
		return positionKeyword(a) + " " + positionKeyword(b)
	}
	return strings.Join(w, " ")
}

// borderImageLonghands expands <source> || <slice> [/ <width> [/ <outset>]]
// || <repeat> into the longhands.
func borderImageLonghands(short string) map[string]string {
	short = trimSpace(short)
	out := map[string]string{
		"border-image-source": "none", "border-image-slice": "100%", "border-image-width": "1",
		"border-image-outset": "0", "border-image-repeat": "stretch",
	}
	secs := paintSplit(short, '/')
	if len(secs) == 0 || len(secs) > 3 {
		return nil
	}
	var slice, width, outset, reps []string
	fill := false
	for i, sec := range secs {
		for _, w := range fieldsTop(sec) {
			lw := asciiLower(w)
			switch {
			case i == 0 && (lw == "none" || hasPrefix(lw, "url(") || indexOf(lw, "gradient(") >= 0 || hasPrefix(lw, "image-set(")):
				out["border-image-source"] = w
			case lw == "stretch" || lw == "repeat" || lw == "round" || lw == "space":
				reps = append(reps, lw)
			case lw == "fill":
				fill = true
			case i == 0:
				slice = append(slice, w)
			case i == 1:
				width = append(width, w)
			default:
				outset = append(outset, w)
			}
		}
	}
	if len(slice) > 0 || fill {
		s := strings.Join(slice, " ")
		if fill {
			if s != "" {
				s += " "
			}
			s += "fill"
		}
		out["border-image-slice"] = s
	}
	if len(width) > 0 {
		out["border-image-width"] = strings.Join(width, " ")
	}
	if len(outset) > 0 {
		out["border-image-outset"] = strings.Join(outset, " ")
	}
	if len(reps) == 2 && reps[0] != reps[1] {
		out["border-image-repeat"] = reps[0] + " " + reps[1]
	} else if len(reps) > 0 {
		out["border-image-repeat"] = reps[0]
	}
	return out
}
