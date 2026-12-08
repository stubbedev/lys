package html

import (
	"strings"
	"unicode"
)

// mathZone writes an Office Math zone (m:oMath) as markup in its line:
// its structures built of inline blocks, a letter in italic as Word sets
// a variable.
func (c *docx) mathZone(n *xnode) string {
	return `<span class="math">` + c.mathOf(n, 0) + `</span>`
}

// mathPara writes a display equation (m:oMathPara): its zones each on a
// line of their own, centred.
func (c *docx) mathPara(n *xnode) string {
	var b strings.Builder
	b.WriteString(`<span class="math-para">`)
	for _, z := range n.all("oMath") {
		b.WriteString(`<span class="math-line">` + c.mathOf(z, 0) + `</span>`)
	}
	b.WriteString(`</span>`)
	return b.String()
}

// mathSheet styles the markup equations are written as.
const mathSheet = ".math{white-space:nowrap}\n" +
	".math-para{display:block;text-align:center}\n.math-line{display:block}\n" +
	".m-stack{display:inline-block;vertical-align:middle;text-align:center}\n.m-stack>span{display:block}\n.m-on-base{vertical-align:baseline}\n" +
	".m-small{font-size:70%}\n.m-big{font-size:150%}\n" +
	".m-num{border-bottom:0.06em solid;padding:0 0.15em}\n.m-den{padding:0 0.15em}\n" +
	".m-sup{display:inline-block;vertical-align:super;font-size:70%}\n.m-sub{display:inline-block;vertical-align:sub;font-size:70%}\n" +
	".m-scripts{display:inline-block;vertical-align:middle;font-size:70%;text-align:left}\n.m-scripts>span{display:block}\n" +
	".m-root{display:inline-block;border-top:0.06em solid;padding:0.05em 0.1em 0 0.05em}\n" +
	".m-over{display:inline-block;border-top:0.06em solid}\n.m-under{display:inline-block;border-bottom:0.06em solid}\n" +
	".m-box{display:inline-block;border:0.06em solid;padding:0 0.1em}\n" +
	".m-matrix{display:inline-block;vertical-align:middle}\n.m-table{display:table}\n.m-row{display:table-row}\n" +
	".m-cell{display:table-cell;padding:0 0.4em;text-align:center}\n"

// mathOf writes the content of a math element: its runs and the
// structures in it, in order.
func (c *docx) mathOf(n *xnode, depth int) string {
	if n == nil || depth > ooxmlMaxDepth {
		return ""
	}
	var b strings.Builder
	arg := func(k *xnode, name string) string { return c.mathOf(k.child(name), depth+1) }
	for _, k := range n.kids {
		k = chosen(k)
		switch k.name {
		case "r":
			b.WriteString(c.mathRun(k))
		case "f":
			b.WriteString(mathFraction(k.child("fPr").prop("type"), arg(k, "num"), arg(k, "den")))
		case "sSup":
			b.WriteString(arg(k, "e") + `<span class="m-sup">` + arg(k, "sup") + `</span>`)
		case "sSub":
			b.WriteString(arg(k, "e") + `<span class="m-sub">` + arg(k, "sub") + `</span>`)
		case "sSubSup":
			b.WriteString(arg(k, "e") + mathScripts(arg(k, "sup"), arg(k, "sub")))
		case "sPre":
			b.WriteString(mathScripts(arg(k, "sup"), arg(k, "sub")) + arg(k, "e"))
		case "rad":
			deg := ""
			if !k.child("radPr").on("degHide") {
				if d := arg(k, "deg"); d != "" {
					deg = `<span class="m-sup">` + d + `</span>`
				}
			}
			b.WriteString(deg + "√" + `<span class="m-root">` + arg(k, "e") + `</span>`)
		case "nary":
			b.WriteString(c.mathNary(k, depth))
		case "d":
			b.WriteString(c.mathDelimited(k, depth))
		case "m":
			b.WriteString(c.mathMatrix(k, depth))
		case "acc":
			b.WriteString(mathStack(mathAccent(mathChar(k.child("accPr"), "̂")), arg(k, "e"), "", true))
		case "bar":
			class := "m-under"
			if k.child("barPr").prop("pos") == "top" {
				class = "m-over"
			}
			b.WriteString(`<span class="` + class + `">` + arg(k, "e") + `</span>`)
		case "func":
			b.WriteString(arg(k, "fName") + " " + arg(k, "e"))
		case "limLow":
			b.WriteString(mathStack("", arg(k, "e"), arg(k, "lim"), true))
		case "limUpp":
			b.WriteString(mathStack(arg(k, "lim"), arg(k, "e"), "", true))
		case "groupChr":
			ch := mathChar(k.child("groupChrPr"), "⏟")
			if k.child("groupChrPr").prop("pos") == "top" {
				b.WriteString(mathStack(ch, arg(k, "e"), "", false))
			} else {
				b.WriteString(mathStack("", arg(k, "e"), ch, false))
			}
		case "borderBox":
			b.WriteString(`<span class="m-box">` + arg(k, "e") + `</span>`)
		case "box", "phant":
			b.WriteString(arg(k, "e"))
		case "eqArr":
			b.WriteString(`<span class="m-stack">`)
			for _, e := range k.all("e") {
				b.WriteString(`<span>` + c.mathOf(e, depth+1) + `</span>`)
			}
			b.WriteString(`</span>`)
		case "e", "oMath":
			b.WriteString(c.mathOf(k, depth+1))
		}
	}
	return b.String()
}

// prop is the value of an element's property, "" for none.
func (n *xnode) prop(name string) string {
	v, _ := n.val(name)
	return v
}

// mathChar is the character a structure's properties give it (m:chr),
// def when they give none; an empty one is none.
func mathChar(pr *xnode, def string) string {
	if ch := pr.child("chr"); ch != nil {
		return ch.at("val")
	}
	return def
}

// mathAccents are the spacing characters combining accents draw as over
// a base of their own.
var mathAccents = map[string]string{
	"̀": "`", "́": "´", "̂": "ˆ", "̃": "˜", "̄": "¯", "̅": "¯",
	"̆": "˘", "̇": "˙", "̈": "¨", "̌": "ˇ", "⃗": "→", "⃖": "←", "⃡": "↔",
}

// mathAccent is an accent as the character drawn over its base.
func mathAccent(ch string) string {
	if v, ok := mathAccents[ch]; ok {
		return v
	}
	return ch
}

// mathFraction writes a fraction: stacked over a bar, stacked without
// one (noBar), or in line with a slash (lin, skw).
func mathFraction(kind, num, den string) string {
	switch kind {
	case "lin", "skw":
		return num + "/" + den
	case "noBar":
		return mathStack(num, "", den, false)
	}
	return `<span class="m-stack"><span class="m-num">` + num + `</span><span class="m-den">` + den + `</span></span>`
}

// mathStack writes what lies over, at and under a line, centred on one
// another, the over and under parts small when small is set; with
// nothing under it, its line stays on the baseline.
func mathStack(over, mid, under string, small bool) string {
	var b strings.Builder
	if under == "" {
		b.WriteString(`<span class="m-stack m-on-base">`)
	} else {
		b.WriteString(`<span class="m-stack">`)
	}
	part := func(s string, little bool) {
		if s == "" {
			return
		}
		if little {
			s = `<span class="m-small">` + s + `</span>`
		}
		b.WriteString(`<span>` + s + `</span>`)
	}
	part(over, small)
	part(mid, false)
	part(under, small)
	b.WriteString(`</span>`)
	return b.String()
}

// mathScripts writes a superscript over a subscript, beside a base.
func mathScripts(sup, sub string) string {
	return `<span class="m-scripts"><span>` + sup + `</span><span>` + sub + `</span></span>`
}

// mathNary writes an n-ary operator (∫ by default, ∑, ∏ and the rest)
// with its limits under and over it, or as scripts beside it, as its
// properties say (by default beside an integral and under and over
// anything else), and what it operates on.
func (c *docx) mathNary(k *xnode, depth int) string {
	pr := k.child("naryPr")
	op := mathChar(pr, "∫")
	var sub, sup string
	if !pr.on("subHide") {
		sub = c.mathOf(k.child("sub"), depth+1)
	}
	if !pr.on("supHide") {
		sup = c.mathOf(k.child("sup"), depth+1)
	}
	loc := pr.prop("limLoc")
	if loc == "" {
		loc = "undOvr"
		if strings.ContainsAny(op, "∫∬∭∮∯∰") {
			loc = "subSup"
		}
	}
	big := `<span class="m-big">` + op + `</span>`
	e := c.mathOf(k.child("e"), depth+1)
	if loc == "subSup" {
		if sub == "" && sup == "" {
			return big + e
		}
		return big + mathScripts(sup, sub) + e
	}
	return mathStack(sup, big, sub, true) + e
}

// mathDelimited writes its arguments between its opening and closing
// characters, parentheses by default, apart by its separator, a bar by
// default.
func (c *docx) mathDelimited(k *xnode, depth int) string {
	pr := k.child("dPr")
	beg, end, sep := "(", ")", "|"
	if ch := pr.child("begChr"); ch != nil {
		beg = ch.at("val")
	}
	if ch := pr.child("endChr"); ch != nil {
		end = ch.at("val")
	}
	if ch := pr.child("sepChr"); ch != nil {
		sep = ch.at("val")
	}
	var parts []string
	for _, e := range k.all("e") {
		parts = append(parts, c.mathOf(e, depth+1))
	}
	return beg + strings.Join(parts, sep) + end
}

// mathMatrix writes a matrix as a table of its rows' cells.
func (c *docx) mathMatrix(k *xnode, depth int) string {
	var b strings.Builder
	b.WriteString(`<span class="m-matrix"><span class="m-table">`)
	for _, row := range k.all("mr") {
		b.WriteString(`<span class="m-row">`)
		for _, e := range row.all("e") {
			b.WriteString(`<span class="m-cell">` + c.mathOf(e, depth+1) + `</span>`)
		}
		b.WriteString(`</span>`)
	}
	b.WriteString(`</span></span>`)
	return b.String()
}

// mathRun writes a math run's text: its letters in italic unless its
// math style is plain (sty p), normal text (nor) or bold, its digits and
// operators upright, in its Word run properties.
func (c *docx) mathRun(r *xnode) string {
	var text strings.Builder
	for _, t := range r.all("t") {
		text.WriteString(t.text)
	}
	if text.Len() == 0 {
		return ""
	}
	var mrPr, wrPr *xnode
	for _, p := range r.all("rPr") {
		if mathProps(p) {
			mrPr = p
		} else {
			wrPr = p
		}
	}
	italic := !mrPr.on("nor")
	switch mrPr.prop("sty") {
	case "p", "b":
		italic = false
	}
	var b strings.Builder
	open := false
	for _, ch := range text.String() {
		letter := italic && unicode.IsLetter(ch)
		if letter != open {
			if open {
				b.WriteString("</i>")
			} else {
				b.WriteString("<i>")
			}
			open = letter
		}
		b.WriteString(esc(string(ch)))
	}
	if open {
		b.WriteString("</i>")
	}
	out := b.String()
	if mrPr.prop("sty") == "b" || mrPr.prop("sty") == "bi" {
		out = "<b>" + out + "</b>"
	}
	if v := c.rules(nil, wrPr); v != "" {
		out = `<span style="` + v + `">` + out + `</span>`
	}
	return out
}

// mathProps reports a run's math properties (m:rPr) rather than its
// Word ones (w:rPr), which share its local name: by what they hold.
func mathProps(p *xnode) bool {
	for _, k := range p.kids {
		switch k.name {
		case "sty", "nor", "scr", "lit", "brk", "aln":
			return true
		}
	}
	return false
}
