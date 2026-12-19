package style

import (
	"math"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Containers (CSS Containment 3): the container-name and container-type
// properties, the container shorthand, the container query units, and the
// style() query a container answers.

// CQAxis is an axis of a query container that a container query unit measures:
// the physical width or height, or the inline or block axis of the container's
// own writing mode.
type CQAxis uint8

// The axes of a query container.
const (
	CQWidth CQAxis = iota
	CQHeight
	CQInline
	CQBlock
)

// ContainerFunc gives the content-box size in px of the nearest query container
// of an element that can answer for the axis. It reports false when there is
// none, or its size is not known, and the unit falls back to the small viewport
// (Containment 3, "Container Relative Lengths").
type ContainerFunc func(axis CQAxis) (px float64, ok bool)

// UsesContainers reports whether any declaration can read a container size: it
// has a container query unit, or a substitution that may bring one in.
func UsesContainers(decls []*Declaration) bool {
	for _, d := range decls {
		if d.usesCQ {
			return true
		}
	}
	return false
}

// UsesContainerUnits reports whether the declaration has a container query
// unit in its value, directly or, for an unregistered custom property, as
// text that elements using it will measure.
func (d *Declaration) UsesContainerUnits() bool { return d.usesCQ }

// scanContainerUnits sets usesCQ from the tokens of a value.
func (d *Declaration) scanContainerUnits(t *css.Tokens, lo, hi int) {
	for i := lo; i < hi; i++ {
		if t.Kind(i) != css.Dimension {
			continue
		}
		if u := t.Unit(i); len(u) >= 3 && (u[0] == 'c' || u[0] == 'C') && (u[1] == 'q' || u[1] == 'Q') {
			d.usesCQ = true
			return
		}
	}
}

// cqUnit is the length of 1% of the container along an axis: the unit with
// the suffix w, h, i, b, min or max after "cq". Each axis falls back, on its
// own, to the small viewport when no container answers (Containment 3).
func (c *lenCtx) cqUnit(rest string) (dimKind, float64, bool) {
	if !c.cq {
		return 0, 0, false
	}
	sw, sh := def(c.smallW, c.viewW), def(c.smallH, c.viewH)
	w, h := def(c.contW, sw), def(c.contH, sh)
	inline, block := w, h
	if c.vertical {
		inline, block = h, w
	}
	fallback := [4]float64{w, h, inline, block}
	get := func(axis CQAxis) float64 {
		if c.cqf != nil {
			if px, ok := c.cqf(axis); ok && !math.IsNaN(px) && !math.IsInf(px, 0) {
				return px
			}
		}
		return fallback[axis]
	}
	switch rest {
	case "w":
		return dkLen, get(CQWidth) / 100, true
	case "h":
		return dkLen, get(CQHeight) / 100, true
	case "i":
		return dkLen, get(CQInline) / 100, true
	case "b":
		return dkLen, get(CQBlock) / 100, true
	case "min":
		return dkLen, math.Min(get(CQInline), get(CQBlock)) / 100, true
	case "max":
		return dkLen, math.Max(get(CQInline), get(CQBlock)) / 100, true
	}
	return 0, 0, false
}

// expandContainer expands container: <'container-name'> [ / <'container-type'> ]?
func expandContainer(p Prop, v value) ([]longval, bool) {
	slash := -1
	for i := v.lo; i < v.hi; i = v.t.Next(i) {
		if v.t.IsDelim(i, '/') {
			slash = i
			break
		}
	}
	end := v.hi
	if slash >= 0 {
		end = slash
	}
	pn, pt := mustProp("container-name"), mustProp("container-type")
	name := pieceValue(v, v.lo, end)
	if name.empty() || name.kw != wideNone || !accepts(pn, name) {
		return nil, false
	}
	typ, _ := textValue("normal")
	if slash >= 0 {
		typ = pieceValue(v, slash+1, v.hi)
		if typ.empty() || typ.kw != wideNone || !accepts(pt, typ) {
			return nil, false
		}
	}
	return []longval{{pn, name}, {pt, typ}}, true
}

// containerNameValue computes container-name: none, or one or more custom
// identifiers (Containment 3). none, and, or, not and the CSS-wide keywords
// are not names.
func containerNameValue(v value) (string, bool) {
	c := v.cursor()
	var names []string
	for !c.done() {
		c.ws()
		if c.kind() != css.Ident {
			return "", false
		}
		raw := c.t.Value(c.i)
		c.i++
		switch asciiLower(raw) {
		case "and", "or", "not", "initial", "inherit", "unset", "revert", "revert-layer", "default":
			return "", false
		case "none":
			if len(names) == 0 && c.done() {
				return "none", true
			}
			return "", false
		}
		names = append(names, css.SerializeIdent(raw))
	}
	if len(names) == 0 {
		return "", false
	}
	return strings.Join(names, " "), true
}

// containerTypeValue computes container-type: normal, or size or inline-size
// and scroll-state in either order (Containment 3).
func containerTypeValue(v value) (string, bool) {
	c := v.cursor()
	axis, scroll := "", false
	n := 0
	for !c.done() {
		id, ok := c.ident()
		if !ok {
			return "", false
		}
		n++
		switch id {
		case "normal":
			if n == 1 && c.done() {
				return "normal", true
			}
			return "", false
		case "size", "inline-size":
			if axis != "" {
				return "", false
			}
			axis = id
		case "scroll-state":
			if scroll {
				return "", false
			}
			scroll = true
		default:
			return "", false
		}
	}
	switch {
	case axis != "" && scroll:
		return axis + " scroll-state", true
	case axis != "":
		return axis, true
	case scroll:
		return "scroll-state", true
	}
	return "", false
}

// StyleFeature evaluates one feature of a style() container query against this
// style, the style of the container: "--name: value" is true when the custom
// property's computed value equals the value, "--name" when it has a value, and
// "property: value" when the container's computed value of the property equals
// the one the declaration would give. ok is false for a feature that is not
// valid, which makes the query unknown.
func (s *Style) StyleFeature(t *css.Tokens, lo, hi int) (match, ok bool) {
	lo, hi = t.TrimWS(lo, hi)
	if lo >= hi || t.Kind(lo) != css.Ident {
		return false, false
	}
	name := t.Value(lo)
	custom := len(name) > 2 && name[0] == '-' && name[1] == '-'
	if !custom && len(name) >= 2 && name[0] == '-' && name[1] == '-' {
		return false, false // "--" alone is no property name
	}
	j := t.SkipWS(lo+1, hi)
	if j >= hi { // boolean form
		if !custom {
			return false, false
		}
		return s.HasCustom(name), true
	}
	if t.Kind(j) != css.Colon {
		return false, false
	}
	a, b := t.TrimWS(j+1, hi)
	// A trailing !important is not part of the value.
	if a >= b {
		if custom {
			return s.Custom(name) == "" && s.HasCustom(name), true
		}
		return false, false
	}
	if custom {
		have := s.Custom(name)
		if !s.HasCustom(name) {
			return false, true
		}
		want := serializeTokens(t, a, b)
		if s.ctx != nil {
			if reg := s.ctx.Registered[name]; reg != nil {
				c, good := reg.compute(s, want)
				return good && c == have, true
			}
		}
		if hv, good := textValue(have); good {
			have = serializeTokens(hv.t, hv.lo, hv.hi)
		}
		return have == want, true
	}
	d, good := NewDeclaration(name, t, a, b, false)
	if !good || d.Prop == 0 || d.Prop.IsShorthand() {
		return false, false
	}
	q := Compute(s.ctx, s.parent, []*Declaration{d})
	return q.Get(name) == s.Get(name), true
}
