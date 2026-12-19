package onerender

import "github.com/stubbedev/lys/lib/third_party/onehtml"

// An auto outline takes the accent colour when its outline-color is auto
// (CSS UI 4 section 3.2). The cascade turns an inherited auto into the colour
// it draws in, so the keyword is recovered from what the author wrote.

// maxOutlineInherit bounds the walk up the ancestors for inherit chains.
const maxOutlineInherit = 64

// outlineColorIsAuto reports whether the author's outline-color for n comes
// out as the keyword auto: written as such, left at the initial value, or
// inherited from an element for which that holds.
func outlineColorIsAuto(styles *onehtml.Styles, n onehtml.Node) bool {
	for depth := 0; n.Valid() && depth < maxOutlineInherit; depth++ {
		verdict, inherit := 0, false // 0: nothing written, 1: auto, 2: a colour
		visit := func(name, value string) {
			v := asciiLower(value)
			switch name {
			case "outline-color":
				switch v {
				case "inherit":
					verdict, inherit = 0, true
				case "auto", "initial", "unset":
					verdict, inherit = 1, false
				default:
					verdict, inherit = 2, false
				}
			case "outline":
				switch {
				case v == "inherit":
					verdict, inherit = 0, true
				case outlineShorthandHasColor(v):
					verdict, inherit = 2, false
				default:
					verdict, inherit = 1, false
				}
			}
		}
		for _, r := range styles.MatchedRules(n) {
			if r.Origin != onehtml.OriginAuthor {
				continue
			}
			for _, d := range r.Declarations {
				visit(asciiLower(d.Name), trimSpace(d.Value))
			}
		}
		if a, has := n.Attribute("style"); has {
			for _, d := range splitDeclarations(a.Value()) {
				visit(d.name, trimSpace(d.value))
			}
		}
		if !inherit {
			return verdict != 2
		}
		n = n.Parent()
	}
	return false
}

// outlineShorthandHasColor reports whether an outline shorthand value names
// a colour.
func outlineShorthandHasColor(v string) bool {
	for i := 0; i < len(v); i++ {
		if v[i] == '(' || v[i] == '#' {
			return true
		}
	}
	start := 0
	for i := 0; i <= len(v); i++ {
		if i == len(v) || v[i] == ' ' {
			if i > start && isColorWord(v[start:i], Color{0, 0, 0, 1}) {
				return true
			}
			start = i + 1
		}
	}
	return false
}

// applyOutlineAccent gives an auto outline its accent colour.
func applyOutlineAccent(st *Style, cs *onehtml.ComputedStyle, n onehtml.Node, styles *onehtml.Styles) {
	if !st.Paint.Outline.Auto || st.Paint.Outline.Style == BorderNone {
		return
	}
	ac := cs.Get("accent-color")
	if ac == "" || ac == "auto" {
		return
	}
	if c, ok := cssColor(ac, st.Color); ok && outlineColorIsAuto(styles, n) {
		st.Paint.Outline.Color = c
	}
}
