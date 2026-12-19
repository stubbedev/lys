package onehtml

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
)

// Foreign content (13.2.6.5) and the tree construction dispatcher
// (13.2.6).

func (p *parser) mathTextIP(n int32) bool {
	r := &p.doc.nodes[n]
	if r.ns != MathML {
		return false
	}
	switch r.name {
	case atom.Mi, atom.Mo, atom.Mn, atom.Ms, atom.Mtext:
		return true
	}
	return false
}

// attrValue returns the value of the attribute with no namespace and the given
// name on element n.
func (p *parser) attrValue(n int32, name string) (string, bool) {
	d := p.doc
	r := &d.nodes[n]
	for i := int32(0); i < int32(r.nattr); i++ {
		a := &d.attrs[r.attr+i]
		if a.ns == NoNamespace && d.atomString(a.name) == name {
			return d.str(a.value), true
		}
	}
	return "", false
}

func (p *parser) htmlIP(n int32) bool {
	r := &p.doc.nodes[n]
	switch r.ns {
	case MathML:
		if r.name == atom.AnnotationXml {
			v, ok := p.attrValue(n, "encoding")
			return ok && (equalFold(v, "text/html") || equalFold(v, "application/xhtml+xml"))
		}
	case SVG:
		switch r.name {
		case atom.ForeignObject, atom.Desc, atom.Title:
			return true
		}
	}
	return false
}

// useForeign is the tree construction dispatcher's choice between the rules
// for HTML content and for foreign content.
func (p *parser) useForeign() bool {
	if len(p.stack) == 0 || p.kind == tokEOF {
		return false
	}
	cur := p.adjustedCurrent()
	r := &p.doc.nodes[cur]
	if r.ns == HTML {
		return false
	}
	if p.mathTextIP(cur) {
		if p.kind == tokStart && p.tag != atom.Mglyph && p.tag != atom.Malignmark {
			return false
		}
		if p.kind == tokChars {
			return false
		}
	}
	if r.ns == MathML && r.name == atom.AnnotationXml && p.kind == tokStart && p.tag == atom.Svg {
		return false
	}
	if p.htmlIP(cur) && (p.kind == tokStart || p.kind == tokChars) {
		return false
	}
	return true
}

// feed processes the current token with the rules the dispatcher selects.
func (p *parser) feed() {
	for !p.stopped {
		if p.useForeign() {
			p.foreign()
			return
		}
		if !p.processMode(p.mode) {
			return
		}
	}
}

// reprocessHTML processes the current token by the rules of the current
// insertion mode.
func (p *parser) reprocessHTML() {
	for !p.stopped && p.processMode(p.mode) {
	}
}

var setBreakout = mkset(atom.B, atom.Big, atom.Blockquote, atom.Body, atom.Br, atom.Center, atom.Code, atom.Dd,
	atom.Div, atom.Dl, atom.Dt, atom.Em, atom.Embed, atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6,
	atom.Head, atom.Hr, atom.I, atom.Img, atom.Li, atom.Listing, atom.Menu, atom.Meta, atom.Nobr, atom.Ol,
	atom.P, atom.Pre, atom.Ruby, atom.S, atom.Small, atom.Span, atom.Strong, atom.Strike, atom.Sub, atom.Sup,
	atom.Table, atom.Tt, atom.U, atom.Ul, atom.Var)

func (p *parser) breakout() {
	p.perr("unexpected-start-tag")
	for len(p.stack) > 1 {
		c := p.cur()
		if p.doc.nodes[c].ns == HTML || p.mathTextIP(c) || p.htmlIP(c) {
			break
		}
		p.pop()
	}
	p.reprocessHTML()
}

func (p *parser) foreign() {
	d := p.doc
	switch p.kind {
	case tokChars:
		switch p.cclass {
		case clsNUL:
			p.perr("unexpected-null-character")
			p.insertChars([]byte("\uFFFD"), p.cstart, p.cend, false)
		case clsSpace:
			p.insertRun()
		default:
			p.insertRun()
			p.framesetOK = false
		}
	case tokComment:
		p.insertComment(-1)
	case tokPI:
		p.insertPI(-1)
	case tokDoctype:
		p.perr("unexpected-doctype")
	case tokStart:
		if setBreakout.has(p.tag) {
			p.breakout()
			return
		}
		if p.tag == atom.Font {
			if _, ok := p.tokAttr("color"); ok {
				p.breakout()
				return
			}
			if _, ok := p.tokAttr("face"); ok {
				p.breakout()
				return
			}
			if _, ok := p.tokAttr("size"); ok {
				p.breakout()
				return
			}
		}
		ns := d.nodes[p.adjustedCurrent()].ns
		var name atom.Atom
		adj := adjMathML
		if ns == SVG {
			adj = adjSVG
			if v, ok := svgTagAdjust[string(p.tok.name)]; ok {
				name = d.internString(v)
			}
		}
		if name == 0 {
			name = p.tagNameAtom()
		}
		n := p.makeElement(ns, name, adj, true)
		p.insertNode(n, -1)
		p.push(n)
		if p.tok.selfClosing {
			p.pop()
		}
	case tokEnd:
		if p.tag == atom.Br || p.tag == atom.P {
			p.perr("unexpected-end-tag")
			for len(p.stack) > 1 {
				c := p.cur()
				if p.doc.nodes[c].ns == HTML || p.mathTextIP(c) || p.htmlIP(c) {
					break
				}
				p.pop()
			}
			p.reprocessHTML()
			return
		}
		if r := &d.nodes[p.cur()]; p.tag == atom.Script && r.ns == SVG && r.name == atom.Script {
			p.pop()
			return
		}
		name := string(p.tok.name)
		i := len(p.stack) - 1
		if !equalFold(d.atomString(d.nodes[p.stack[i]].name), name) {
			p.perr("unexpected-end-tag")
		}
		for {
			if i == 0 {
				return
			}
			if equalFold(d.atomString(d.nodes[p.stack[i]].name), name) {
				for len(p.stack) > i {
					p.pop()
				}
				return
			}
			i--
			if d.nodes[p.stack[i]].ns == HTML {
				p.reprocessHTML()
				return
			}
		}
	}
}
