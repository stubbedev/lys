package onerender

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// fixMathFontSize gives font-size its value when the cascade drops a math
// function that mixes a percentage with lengths (CSS Values 4 section 10.1:
// the percentage resolves against the parent's font size). inherited selects
// the other half: an element that inherits its size from a parent whose size
// was fixed this way takes the parent's size (CSS Fonts 4 section 2.5); that
// half runs before the monospace rule, the declared half after it.
func fixMathFontSize(st *Style, cs *onehtml.ComputedStyle, parent *Style, styles *onehtml.Styles, n onehtml.Node, inherited bool) {
	if parent == nil || styles == nil {
		return
	}
	src, ok := cs.Source("font-size")
	if !ok || (!src.Inherited && !src.Initial) {
		return
	}
	size := st.FontSize
	px, dropped := droppedMathFontSize(styles, n, parent.FontSize)
	switch {
	case dropped && !inherited:
		size = px
	case !dropped && inherited && src.Inherited && parent.FontSize > 0:
		size = parent.FontSize
	}
	if size == st.FontSize {
		return
	}
	old := st.FontSize
	st.FontSize = size
	reSizeDependents(st, cs, styles, n, old)
}

// reSizeDependents recomputes what the cascade worked out against a font size
// it had wrong: em lengths and a numeric line-height.
func reSizeDependents(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, old float64) {
	reResolveEm(st, cs, styles, n, old)
	if !st.LineHeightNormal && st.LineHeightNumber > 0 {
		st.LineHeight = float64(st.LineHeightNumber * st.FontSize)
	}
}

// droppedMathFontSize evaluates the last font-size declaration of n when it
// is a math function with a percentage, against the parent's size.
func droppedMathFontSize(styles *onehtml.Styles, n onehtml.Node, parent float64) (float64, bool) {
	ds := declaredWhere(styles, n, func(x string) bool { return x == "font-size" })
	if len(ds) == 0 {
		return 0, false
	}
	text := trimSpace(ds[len(ds)-1].value)
	if !strings.Contains(text, "(") || !strings.Contains(text, "%") {
		return 0, false
	}
	m, ok := evalMathPct(text, unitCtx{fs: parent, rootFs: 16}, parent, true)
	if !ok || m.dim != dimLength || m.v < 0 {
		return 0, false
	}
	return m.v, true
}

// droppedLetterSpacingPercent returns the percentage of a letter-spacing
// declaration the cascade dropped (CSS Text 4 section 5.2 takes a percentage
// of the font size; the cascade only knows lengths and normal).
func droppedLetterSpacingPercent(styles *onehtml.Styles, n onehtml.Node, cs *onehtml.ComputedStyle) (float64, bool) {
	if styles == nil {
		return 0, false
	}
	if src, ok := cs.Source("letter-spacing"); !ok || (!src.Initial && !src.Inherited) {
		return 0, false
	}
	ds := declaredWhere(styles, n, func(x string) bool { return x == "letter-spacing" })
	if len(ds) == 0 {
		return 0, false
	}
	text := trimSpace(ds[len(ds)-1].value)
	if len(text) < 2 || text[len(text)-1] != '%' {
		return 0, false
	}
	return parseNum(text[:len(text)-1])
}

// droppedMathIndent reads a text-indent that is a min(), max() or clamp()
// mixing a percentage with lengths, which the cascade drops (CSS Text 3
// section 7.1 takes a length-percentage; CSS Values 4 section 10.1).
func droppedMathIndent(styles *onehtml.Styles, n onehtml.Node, cs *onehtml.ComputedStyle, u unitCtx) (Length, bool) {
	if styles == nil {
		return Length{}, false
	}
	if src, ok := cs.Source("text-indent"); !ok || (!src.Initial && !src.Inherited) {
		return Length{}, false
	}
	ds := declaredWhere(styles, n, func(x string) bool { return x == "text-indent" })
	if len(ds) == 0 {
		return Length{}, false
	}
	text := trimSpace(ds[len(ds)-1].value)
	if !strings.Contains(text, "(") || !strings.Contains(text, "%") {
		return Length{}, false
	}
	l, ok := ParseLength(pxify(text, u, true))
	return l, ok && l.IsLengthPercentage()
}

// mathArgsText writes a min(), max() or clamp() with its lengths in px and
// its percentages as written, the computed form of a length-percentage
// math function (CSS Values 4 section 10.1).
func mathArgsText(text string, u unitCtx) (string, bool) {
	text = trimSpace(text)
	k := strings.IndexByte(text, '(')
	if k <= 0 || text[len(text)-1] != ')' {
		return "", false
	}
	switch asciiLower(text[:k]) {
	case "min", "max", "clamp":
	default:
		return "", false
	}
	args := splitTopCommas(text[k+1 : len(text)-1])
	for i, a := range args {
		a = trimSpace(a)
		if strings.ContainsAny(a, "(+*/") || a == "" {
			return "", false
		}
		args[i] = pxify(a, u, true)
	}
	return asciiLower(text[:k]) + "(" + strings.Join(args, ", ") + ")", true
}

// dropsMath reports whether a declaration is one the cascade drops and this
// package re-reads from its text: a font-size or text-indent that is a math
// function with a percentage, or a letter-spacing percentage.
func dropsMath(name, value string) bool {
	if anchorDecl(name, value) {
		return true
	}
	switch asciiLower(name) {
	case "math-depth", "math-style":
		return true
	case "font-size", "text-indent":
		if asciiLower(trimSpace(stripImportant(value))) == "math" {
			return true
		}
		return strings.Contains(value, "%") && strings.Contains(value, "(")
	case "clip":
		return clipBareZero(value)
	case "letter-spacing":
		return strings.HasSuffix(trimSpace(stripImportant(value)), "%")
	}
	return false
}

// docDropsMath reports whether any declaration of the document is one
// dropsMath names. Elements of such a document do not share style classes,
// because the class key is built from what the cascade kept.
func docDropsMath(doc *onehtml.Document) bool {
	for _, sh := range doc.Stylesheets() {
		for r := range sh.Rules() {
			for d := range r.Declarations() {
				if dropsMath(d.Name, d.Value) {
					return true
				}
			}
		}
	}
	root := doc.DocumentElement()
	return root.Valid() && subtreeDropsMath(root)
}

func subtreeDropsMath(root onehtml.Node) bool {
	check := func(n onehtml.Node) bool {
		if n.Kind() != onehtml.ElementNode {
			return false
		}
		if a, ok := n.Attribute("style"); ok {
			return attrDropsMath(a.Value())
		}
		return false
	}
	if check(root) {
		return true
	}
	for n := range scanNodes(root) {
		if check(n) {
			return true
		}
	}
	return false
}

func attrDropsMath(s string) bool {
	for _, d := range splitDeclarations(s) {
		if dropsMath(d.name, d.value) {
			return true
		}
	}
	return false
}

// noteDropDep records whether an edit can add a declaration dropsMath names.
// Once a document has one it stays marked.
func (p *Page) noteDropDep(cs *onehtml.ChangeSet) {
	p.noteAnchorDep(cs)
	if cs.Impact()&onehtml.ImpactStyleSheets != 0 {
		p.dropRules = collectDroppedClips(p.doc)
	}
	if p.dropDep {
		return
	}
	if cs.Impact()&onehtml.ImpactStyleSheets != 0 {
		p.dropDep = docDropsMath(p.doc)
		return
	}
	for _, ch := range cs.Changes {
		if ch.Kind&onehtml.ChangeAttributes != 0 {
			for _, a := range ch.Attrs {
				if a.HasNew && a.Name == "style" && attrDropsMath(a.New) {
					p.dropDep = true
				}
			}
		}
		if ch.Kind&onehtml.ChangeAdded != 0 && ch.Node.Kind() == onehtml.ElementNode && subtreeDropsMath(ch.Node) {
			p.dropDep = true
		}
	}
}

// fixDroppedSpacing applies the text-indent and letter-spacing declarations
// the cascade drops (see dropsMath) to the typed style.
func fixDroppedSpacing(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node) {
	if l, ok := droppedMathIndent(styles, n, cs, unitCtx{fs: st.FontSize, rootFs: 16}); ok {
		st.TextIndent = l
	}
	if f, ok := droppedLetterSpacingPercent(styles, n, cs); ok {
		st.LetterSpacing = float64(f*st.FontSize) / 100
	}
}

// mathScriptScale is the font-size factor of one math-depth step when the font
// has no MATH table (MathML Core, the font-size property).
const mathScriptScale = 0.71

// fixMathDepth works out the inherited math-depth and math-style of st from
// their declarations and sizes `font-size: math` by the change of depth since
// the parent (MathML Core, the math-depth, math-style and font-size
// properties). The font's own script scale-down percentage is not read.
func fixMathDepth(st *Style, parent *Style, styles *onehtml.Styles, n onehtml.Node) {
	var pd int
	var pc bool
	if parent != nil {
		pd, pc = parent.MathDepth, parent.MathCompact
	}
	st.MathDepth, st.MathCompact = pd, pc
	if styles == nil {
		return
	}
	ds := declaredWhere(styles, n, func(x string) bool { return x == "math-depth" || x == "math-style" || x == "font-size" })
	size := ""
	for _, d := range ds {
		v := asciiLower(trimSpace(d.value))
		switch d.name {
		case "math-style":
			switch v {
			case "compact":
				st.MathCompact = true
			case "normal", "initial":
				st.MathCompact = false
			case "inherit", "unset":
				st.MathCompact = pc
			}
		case "math-depth":
			switch {
			case v == "initial":
				st.MathDepth = 0
			case v == "inherit" || v == "unset":
				st.MathDepth = pd
			case v == "auto-add":
				// compact style inherited from the parent adds one level
				st.MathDepth = pd
				if pc {
					st.MathDepth++
				}
			case strings.HasPrefix(v, "add(") && strings.HasSuffix(v, ")"):
				if k, ok := parseSmallInt(v[4 : len(v)-1]); ok {
					st.MathDepth = pd + k
				}
			default:
				if k, ok := parseSmallInt(v); ok {
					st.MathDepth = k
				}
			}
		case "font-size":
			size = v
		}
	}
	if size != "math" || parent == nil {
		return
	}
	f := parent.FontSize
	delta := st.MathDepth - pd
	if delta > maxMathDepth {
		delta = maxMathDepth
	} else if delta < -maxMathDepth {
		delta = -maxMathDepth
	}
	for ; delta > 0; delta-- {
		f = float64(f * mathScriptScale)
	}
	for ; delta < 0; delta++ {
		f = float64(f / mathScriptScale)
	}
	st.FontSize = f
}

// parseSmallInt reads an optionally signed integer of at most six digits.
func parseSmallInt(s string) (int, bool) {
	s = trimSpace(s)
	neg := false
	if s != "" && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	if s == "" || len(s) > 6 {
		return 0, false
	}
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	if neg {
		n = -n
	}
	return n, true
}
