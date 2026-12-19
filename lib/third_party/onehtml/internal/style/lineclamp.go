package style

import (
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// line-clamp and -webkit-line-clamp (CSS Overflow 4, sections 5.1 and 5.1.1)
// are two shorthands of max-lines, block-ellipsis and continue. Both expand,
// so the one later in the cascade order decides all three longhands.

// maxLinesValue computes max-lines: [ <integer [1,inf]> || auto ].
func maxLinesValue(v value) (string, bool) {
	n, auto, ok := parseMaxLines(v.cursor())
	if !ok {
		return "", false
	}
	switch {
	case n > 0 && auto:
		return strconv.Itoa(n) + " auto", true
	case n > 0:
		return strconv.Itoa(n), true
	}
	return "auto", true
}

func parseMaxLines(c *cur) (n int, auto, ok bool) {
	for !c.done() {
		switch c.kind() {
		case css.Number:
			f := c.t.Number(c.i)
			if n > 0 || !c.t.IsInteger(c.i) || f < 1 || f > 1<<30 {
				return 0, false, false
			}
			n = int(f)
			c.i++
		case css.Ident:
			id, _ := c.ident()
			if id != "auto" || auto {
				return 0, false, false
			}
			auto = true
		default:
			return 0, false, false
		}
	}
	return n, auto, n > 0 || auto
}

// blockEllipsisValue computes block-ellipsis: no-ellipsis | ellipsis | <string>.
func blockEllipsisValue(v value) (string, bool) {
	c := v.cursor()
	c.ws()
	switch c.kind() {
	case css.String:
		out := serializeTokens(v.t, c.i, c.i+1)
		c.i++
		return out, c.done()
	case css.Ident:
		id, _ := c.ident()
		return id, (id == "no-ellipsis" || id == "ellipsis") && c.done()
	}
	return "", false
}

// expandLineClamp expands line-clamp:
//
//	none | [ <integer [1,inf]> || auto || <'block-ellipsis'> ] -webkit-legacy?
//
// and -webkit-line-clamp: none | <integer [1,inf]>.
func expandLineClamp(p Prop, v value) ([]longval, bool) {
	comps := components(v)
	if len(comps) == 0 {
		return nil, false
	}
	pl, pb, pc := mustProp("max-lines"), mustProp("block-ellipsis"), mustProp("continue")
	mk := func(lines, ellipsis, cont string) ([]longval, bool) {
		var out []longval
		for _, x := range []struct {
			p Prop
			s string
		}{{pl, lines}, {pb, ellipsis}, {pc, cont}} {
			tv, ok := textValue(x.s)
			if !ok {
				return nil, false
			}
			out = append(out, longval{x.p, tv})
		}
		return out, true
	}
	legacy := p.Name() == "-webkit-line-clamp"
	if len(comps) == 1 {
		pv := pieceValue(v, comps[0][0], comps[0][1])
		if identIn(pv, "none") {
			return mk("auto", "no-ellipsis", "normal")
		}
	}
	if legacy {
		if len(comps) != 1 || v.t.Kind(comps[0][0]) != css.Number {
			return nil, false
		}
		n, auto, ok := parseMaxLines(pieceValue(v, comps[0][0], comps[0][1]).cursor())
		if !ok || auto {
			return nil, false
		}
		return mk(strconv.Itoa(n), "ellipsis", "-webkit-legacy")
	}
	cont := "collapse"
	if last := comps[len(comps)-1]; len(comps) > 1 && v.t.Kind(last[0]) == css.Ident && asciiLower(v.t.Value(last[0])) == "-webkit-legacy" {
		cont = "-webkit-legacy"
		comps = comps[:len(comps)-1]
	}
	var n int
	var auto, haveEll bool
	ell := "ellipsis"
	for _, c := range comps {
		pv := pieceValue(v, c[0], c[1])
		switch k := v.t.Kind(c[0]); {
		case k == css.Number:
			m, a, ok := parseMaxLines(pv.cursor())
			if !ok || a || n > 0 {
				return nil, false
			}
			n = m
		case k == css.Ident && identIn(pv, "auto"):
			if auto {
				return nil, false
			}
			auto = true
		default:
			e, ok := blockEllipsisValue(pv)
			if !ok || haveEll {
				return nil, false
			}
			ell, haveEll = e, true
		}
	}
	lines := "auto"
	switch {
	case n > 0 && auto:
		lines = strconv.Itoa(n) + " auto"
	case n > 0:
		lines = strconv.Itoa(n)
	}
	return mk(lines, ell, cont)
}

// lineClampString serializes a line-clamp shorthand from its longhands, or
// gives "" when they hold a combination the shorthand cannot say (CSSOM
// serialization of shorthands; Overflow 4 section 5.1.1 for the legacy form).
func lineClampString(webkit bool, lines, ellipsis, cont string) string {
	if lines == "auto" && ellipsis == "no-ellipsis" && cont == "normal" {
		return "none"
	}
	if webkit {
		if cont == "-webkit-legacy" && ellipsis == "ellipsis" {
			if _, err := strconv.Atoi(lines); err == nil {
				return lines
			}
		}
		return ""
	}
	if cont != "collapse" && cont != "-webkit-legacy" {
		return ""
	}
	out := lines
	if ellipsis != "ellipsis" {
		out += " " + ellipsis
	}
	if cont == "-webkit-legacy" {
		out += " -webkit-legacy"
	}
	return out
}
