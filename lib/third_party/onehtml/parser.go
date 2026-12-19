package onehtml

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/encoding"
)

// insMode is a tree construction insertion mode (13.2.4.1).
type insMode uint8

const (
	imInitial insMode = iota
	imBeforeHTML
	imBeforeHead
	imInHead
	imInHeadNoscript
	imAfterHead
	imInBody
	imText
	imInTable
	imInTableText
	imInCaption
	imInColumnGroup
	imInTableBody
	imInRow
	imInCell
	imInTemplate
	imAfterBody
	imInFrameset
	imAfterFrameset
	imAfterAfterBody
	imAfterAfterFrameset
)

// aset is a set of static atoms.
type aset [(atom.Count + 63) / 64]uint64

func mkset(as ...atom.Atom) *aset {
	var s aset
	for _, a := range as {
		s[a/64] |= 1 << (a % 64)
	}
	return &s
}

func (s *aset) has(a atom.Atom) bool { return a < atom.Count && s[a/64]&(1<<(a%64)) != 0 }

// afe is an entry of the list of active formatting elements; node < 0 is a
// marker.
type afeEntry struct {
	node int32
	hash uint64 // of the element's namespace, name and attributes, in any order
}

// charClass classifies a run of character data for the tree builder.
type charClass uint8

const (
	clsSpace charClass = iota // tab, LF, FF, CR, space
	clsNUL
	clsOther
)

type parser struct {
	doc *Document
	tk  *tokenizer
	cfg *config

	mode, origMode insMode
	stack          []int32
	// openHTML counts the HTML elements on the stack by static name atom, so
	// a scope check for an element that is not open at all answers at once
	// instead of walking a deep stack.
	openHTML   [atom.Count]int32
	afe        []afeEntry
	tmplModes  []insMode
	head, form int32
	ctx        int32 // fragment context element, or -1
	framesetOK bool
	foster     bool
	skipLF     bool
	stopped    bool

	// the token being processed
	kind   tokKind
	tok    *token
	tag    atom.Atom // static atom of a tag name, or 0
	cdata  []byte
	cstart int
	cend   int
	craw   bool
	cclass charClass

	// pending character tokens of "in table text"
	pend      []byte
	pendNonWS bool
	pendRaw   bool
	pendStart int
	pendEnd   int

	errs   errSink
	limit  error
	nroots int // shadow roots attached

	// encoding change requested by a <meta> while the encoding is tentative
	tentative bool
	brFromEnd bool // making the br element for an end tag "br"
	restart   encoding.Encoding
	wantEnc   bool
	curEnc    encoding.Encoding
}

func (p *parser) perr(code string) {
	off := p.tokStart()
	p.errs.addErr(code, off, true)
}

func (p *parser) tokStart() int {
	if p.kind == tokChars {
		return p.cstart
	}
	if p.tok != nil {
		return p.tok.start
	}
	return 0
}

// --- element and node helpers ---

func (p *parser) isHTML(n int32, a atom.Atom) bool {
	r := &p.doc.nodes[n]
	return r.ns == HTML && r.name == a
}

func (p *parser) cur() int32 { return p.stack[len(p.stack)-1] }

func (p *parser) curIs(a atom.Atom) bool {
	return len(p.stack) > 0 && p.isHTML(p.cur(), a)
}

func (p *parser) adjustedCurrent() int32 {
	if p.ctx >= 0 && len(p.stack) == 1 {
		return p.ctx
	}
	return p.cur()
}

func (p *parser) newNode(kind NodeKind) int32 {
	d := p.doc
	if p.cfg.maxNodes >= 0 && len(d.nodes) >= p.cfg.maxNodes && p.limit == nil {
		p.limit = &LimitError{LimitNodes, p.cfg.maxNodes}
		p.stopped = true
	}
	return d.newNode(kind)
}

// place computes the appropriate place for inserting a node (13.2.6.1) and
// returns the parent and the child to insert before (-1 to append).
func (p *parser) place(override int32) (parent, before int32) {
	d := p.doc
	target := override
	if target < 0 {
		target = p.cur()
	}
	if p.foster {
		r := &d.nodes[target]
		if r.ns == HTML && (r.name == atom.Table || r.name == atom.Tbody || r.name == atom.Tfoot || r.name == atom.Thead || r.name == atom.Tr) {
			lt, tb := -1, -1
			for i := len(p.stack) - 1; i >= 0; i-- {
				n := d.nodes[p.stack[i]]
				if n.ns != HTML {
					continue
				}
				if n.name == atom.Template && lt < 0 {
					lt = i
				}
				if n.name == atom.Table && tb < 0 {
					tb = i
				}
				if lt >= 0 && tb >= 0 {
					break
				}
			}
			switch {
			case lt < 0 && tb < 0:
				return p.stack[0], -1
			case lt >= 0 && lt > tb:
				target = p.stack[lt]
			default:
				t := p.stack[tb]
				if d.nodes[t].parent >= 0 {
					return d.nodes[t].parent, t
				}
				return p.stack[tb-1], -1
			}
		}
	}
	r := &d.nodes[target]
	if r.ns == HTML && r.name == atom.Template && r.kind == ElementNode && r.aux >= 0 {
		return r.aux, -1
	}
	return target, -1
}

// insertNode links n at the appropriate place and flags it when foster
// parenting moved it.
func (p *parser) insertNode(n int32, override int32) {
	parent, before := p.place(override)
	if p.doc.nodes[parent].kind == DocumentNode && p.doc.nodes[n].kind == TextNode {
		return
	}
	if before >= 0 || (override < 0 && parent != p.cur()) && p.doc.nodes[parent].kind != FragmentNode && p.doc.nodes[parent].kind != ShadowRootNode {
		p.doc.nodes[n].flags |= flagReparented
	}
	p.doc.insertBefore(parent, n, before)
}

// insertChars inserts character data at the appropriate place, joining the
// previous text node when there is one.
func (p *parser) insertChars(data []byte, start, end int, raw bool) {
	if len(data) == 0 {
		return
	}
	d := p.doc
	parent, before := p.place(-1)
	if d.nodes[parent].kind == DocumentNode {
		return
	}
	prev := d.nodes[parent].last
	if before >= 0 {
		prev = d.nodes[before].prev
	}
	srcStart := -1
	if raw {
		srcStart = start
	}
	if prev >= 0 && d.nodes[prev].kind == TextNode {
		r := &d.nodes[prev]
		if int32(start) != r.end {
			r.flags |= flagMergedText // the pieces are not contiguous in the source
		}
		r.data = d.appendStr(r.data, data, srcStart, end)
		if int32(end) > r.end {
			r.end = int32(end)
		}
		return
	}
	n := p.newNode(TextNode)
	r := &d.nodes[n]
	if raw {
		r.data = srcRef(start, end)
	} else {
		r.data = d.materialise(data)
	}
	r.start, r.end = int32(start), int32(end)
	if before >= 0 || (parent != p.cur() && d.nodes[parent].kind != FragmentNode && d.nodes[parent].kind != ShadowRootNode) {
		r.flags |= flagReparented
	}
	d.insertBefore(parent, n, before)
}

// insertComment inserts a comment at the appropriate place, or in parent.
func (p *parser) insertComment(parent int32) {
	d := p.doc
	n := p.newNode(CommentNode)
	r := &d.nodes[n]
	tok := p.tok
	if len(tok.data) > 0 {
		r.data = d.materialise(tok.data)
	}
	r.start, r.end = int32(tok.start), int32(tok.end)
	p.insertNode(n, parent)
}

func (p *parser) insertPI(parent int32) {
	d := p.doc
	n := p.newNode(ProcessingInstructionNode)
	r := &d.nodes[n]
	tok := p.tok
	r.name = d.intern(tok.name)
	if len(tok.data) > 0 {
		r.data = d.materialise(tok.data)
	}
	r.start, r.end = int32(tok.start), int32(tok.end)
	p.insertNode(n, parent)
}

// makeElement creates an element from the current start tag token. ns and
// name give its identity; adj selects the attribute adjustments.
type attrAdjust uint8

const (
	adjNone attrAdjust = iota
	adjMathML
	adjSVG
)

func (p *parser) makeElement(ns Namespace, name atom.Atom, adj attrAdjust, foreignAttrs bool) int32 {
	d := p.doc
	n := p.newNode(ElementNode)
	tok := p.tok
	r := &d.nodes[n]
	r.ns, r.name = ns, name
	r.start, r.openEnd = int32(tok.start), int32(tok.end)
	if p.brFromEnd {
		// "</br>" acts as "<br>" with no attributes (13.2.6.4.7): the element has
		// no start tag of its own, only the place of the end tag.
		r.start, r.openEnd = -1, -1
		r.flags |= flagSynthetic
		d.noteOrigin(n, provImplied, int32(tok.start), int32(tok.start))
	}
	if tok.selfClosing {
		r.flags |= flagSelfClosing
	}
	first := int32(len(d.attrs))
	for i := range tok.attrs {
		ta := &tok.attrs[i]
		if ta.dup {
			continue
		}
		ar := attrRec{ns: NoNamespace, quote: ta.quote, hasVal: ta.hasVal,
			start: int32(ta.start), end: int32(ta.end), vstart: int32(ta.vstart), vend: int32(ta.vend)}
		nm := ta.name
		switch adj {
		case adjMathML:
			if string(nm) == "definitionurl" {
				ar.name = d.internString("definitionURL")
			}
		case adjSVG:
			if v, ok := svgAttrAdjust[string(nm)]; ok {
				ar.name = d.internString(v)
			}
		}
		if ar.name == 0 {
			if foreignAttrs {
				if a, ns, ok := foreignAttr(d, nm); ok {
					ar.name, ar.ns = a, ns
				}
			}
			if ar.name == 0 {
				ar.name = d.intern(nm)
			}
		}
		if foreignAttrs && ar.ns == NoNamespace {
			if a, ns, ok := foreignAttr(d, nm); ok {
				ar.name, ar.ns = a, ns
			}
		}
		if ta.raw {
			ar.value = srcRef(ta.vstart, ta.vend)
		} else if len(ta.value) > 0 {
			ar.value = d.materialise(ta.value)
		}
		d.attrs = append(d.attrs, ar)
	}
	if len(d.attrs) > int(first) {
		r.attr = first
		r.nattr = uint16(len(d.attrs) - int(first))
		p.checkTotalAttrs()
	}
	if ns == HTML && name == atom.Template {
		c := p.newNode(FragmentNode)
		d.nodes[n].aux = c
	}
	return n
}

// foreignAttr implements "adjust foreign attributes" for one attribute name.
func foreignAttr(d *Document, nm []byte) (atom.Atom, Namespace, bool) {
	switch string(nm) {
	case "xlink:actuate", "xlink:arcrole", "xlink:href", "xlink:role", "xlink:show", "xlink:title", "xlink:type":
		return d.intern(nm[6:]), XLink, true
	case "xml:lang", "xml:space":
		return d.intern(nm[4:]), XML, true
	case "xmlns":
		return d.internString("xmlns"), XMLNS, true
	case "xmlns:xlink":
		return d.internString("xlink"), XMLNS, true
	}
	return 0, 0, false
}

// tagNameAtom returns the atom naming the current tag: its static atom, or a
// dynamic one.
func (p *parser) tagNameAtom() atom.Atom {
	if p.tag != 0 {
		return p.tag
	}
	return p.doc.intern(p.tok.name)
}

// insertHTML inserts an HTML element for the current start tag token and
// pushes it on the stack of open elements.
func (p *parser) insertHTML() int32 {
	n := p.makeElement(HTML, p.tagNameAtom(), adjNone, false)
	p.insertNode(n, -1)
	p.push(n)
	return n
}

// insertHTMLNamed inserts an HTML element for a synthetic start tag with no
// attributes.
func (p *parser) insertHTMLNamed(name atom.Atom) int32 {
	d := p.doc
	n := p.newNode(ElementNode)
	r := &d.nodes[n]
	r.ns, r.name = HTML, name
	r.flags |= flagSynthetic
	d.noteOrigin(n, provImplied, int32(p.tokStart()), int32(p.tokStart()))
	if name == atom.Template {
		c := p.newNode(FragmentNode)
		d.nodes[n].aux = c
	}
	p.insertNode(n, -1)
	p.push(n)
	return n
}

// cloneElement creates a copy of element old with the same attributes, for
// reconstructing formatting elements and the adoption agency algorithm.
func (p *parser) cloneElement(old int32) int32 {
	d := p.doc
	n := p.newNode(ElementNode)
	o := d.nodes[old]
	r := &d.nodes[n]
	r.ns, r.name = o.ns, o.name
	r.flags = flagSynthetic
	s, e := o.start, o.openEnd
	if s < 0 {
		// A clone of a clone points at the same start tag.
		if pr, ok := d.prov[old]; ok {
			s, e = pr.start, pr.end
		}
	}
	d.noteOrigin(n, provCloned, s, e)
	if o.nattr > 0 {
		first := int32(len(d.attrs))
		for i := int32(0); i < int32(o.nattr); i++ {
			a := d.attrs[o.attr+i]
			a.start, a.end, a.vstart, a.vend = -1, -1, -1, -1
			d.attrs = append(d.attrs, a)
		}
		r.attr, r.nattr = first, o.nattr
		p.checkTotalAttrs()
	}
	if o.ns == HTML && o.name == atom.Template {
		c := p.newNode(FragmentNode)
		d.nodes[n].aux = c
	}
	return n
}

// checkTotalAttrs stops the parse once the document's attributes, the copies
// made for reconstructed formatting elements included, pass the limit. The
// check follows every batch of attributes, so a hostile page cannot make the
// copies multiply unbounded.
func (p *parser) checkTotalAttrs() {
	if p.cfg.maxTotalAttrs >= 0 && len(p.doc.attrs) > p.cfg.maxTotalAttrs && p.limit == nil {
		p.limit = &LimitError{LimitTotalAttributes, p.cfg.maxTotalAttrs}
		p.stopped = true
	}
}

func (p *parser) push(n int32) {
	if p.cfg.maxDepth >= 0 && len(p.stack) >= p.cfg.maxDepth && p.limit == nil {
		p.limit = &LimitError{LimitDepth, p.cfg.maxDepth}
		p.stopped = true
	}
	p.stack = append(p.stack, n)
	p.markOpen(n)
}

// closeSpan records where element n ends once it leaves the stack.
func (p *parser) closeSpan(n int32) {
	r := &p.doc.nodes[n]
	if r.end >= 0 || r.start < 0 {
		return
	}
	switch {
	case p.kind == tokEnd && r.ns == HTML && (p.tag != 0 && r.name == p.tag || p.tag == 0 && equalFold(p.doc.atomString(r.name), string(p.tok.name))):
		r.closeStart, r.end = int32(p.tok.start), int32(p.tok.end)
		r.flags |= flagHasEndTag
	case p.kind == tokEnd && r.ns != HTML && r.closeStart < 0 && equalFold(p.doc.atomString(r.name), string(p.tok.name)):
		r.closeStart, r.end = int32(p.tok.start), int32(p.tok.end)
		r.flags |= flagHasEndTag
	case p.kind == tokStart && r.start == int32(p.tok.start):
		r.end = r.openEnd
	default:
		r.end = int32(p.tokStart())
		if p.kind == tokEOF {
			r.end = int32(len(p.doc.text))
		}
	}
	if r.ns == HTML && r.name == atom.Template && r.aux > 0 {
		// A declarative shadow root has the extent of its template.
		if sr := &p.doc.nodes[r.aux]; sr.kind == ShadowRootNode {
			sr.start, sr.openEnd, sr.closeStart, sr.end = r.start, r.openEnd, r.closeStart, r.end
		}
	}
}

// pop removes the current node from the stack of open elements.
func (p *parser) pop() int32 {
	n := p.stack[len(p.stack)-1]
	p.stack = p.stack[:len(p.stack)-1]
	p.markClosed(n)
	p.closeSpan(n)
	return n
}

// popUntil pops until an HTML element named a has been popped.
func (p *parser) popUntil(a atom.Atom) {
	for len(p.stack) > 0 {
		n := p.pop()
		if p.isHTML(n, a) {
			return
		}
	}
}

func (p *parser) popUntilSet(s *aset) {
	for len(p.stack) > 0 {
		n := p.pop()
		r := &p.doc.nodes[n]
		if r.ns == HTML && s.has(r.name) {
			return
		}
	}
}

func (p *parser) removeFromStack(n int32) {
	for i := len(p.stack) - 1; i >= 0; i-- {
		if p.stack[i] == n {
			copy(p.stack[i:], p.stack[i+1:])
			p.stack = p.stack[:len(p.stack)-1]
			p.markClosed(n)
			p.closeSpan(n)
			return
		}
	}
}

// markOpen and markClosed record that n entered or left the stack of open
// elements.
func (p *parser) markOpen(n int32) {
	r := &p.doc.nodes[n]
	r.flags |= flagOpen
	if r.ns == HTML && r.name < atom.Count {
		p.openHTML[r.name]++
	}
}

func (p *parser) markClosed(n int32) {
	r := &p.doc.nodes[n]
	r.flags &^= flagOpen
	if r.ns == HTML && r.name < atom.Count {
		p.openHTML[r.name]--
	}
}

func (p *parser) inStack(n int32) bool { return p.doc.nodes[n].flags&flagOpen != 0 }

// --- element categories ---

var (
	setSpecial = mkset(atom.Address, atom.Applet, atom.Area, atom.Article, atom.Aside, atom.Base, atom.Basefont,
		atom.Bgsound, atom.Blockquote, atom.Body, atom.Br, atom.Button, atom.Caption, atom.Center, atom.Col,
		atom.Colgroup, atom.Dd, atom.Details, atom.Dir, atom.Div, atom.Dl, atom.Dt, atom.Embed, atom.Fieldset,
		atom.Figcaption, atom.Figure, atom.Footer, atom.Form, atom.Frame, atom.Frameset, atom.H1, atom.H2, atom.H3,
		atom.H4, atom.H5, atom.H6, atom.Head, atom.Header, atom.Hgroup, atom.Hr, atom.Html, atom.Iframe, atom.Img,
		atom.Input, atom.Keygen, atom.Li, atom.Link, atom.Listing, atom.Main, atom.Marquee, atom.Menu, atom.Meta,
		atom.Nav, atom.Noembed, atom.Noframes, atom.Noscript, atom.Object, atom.Ol, atom.P, atom.Param,
		atom.Plaintext, atom.Pre, atom.Script, atom.Search, atom.Section, atom.Select, atom.Source, atom.Style,
		atom.Summary, atom.Table, atom.Tbody, atom.Td, atom.Template, atom.Textarea, atom.Tfoot, atom.Th,
		atom.Thead, atom.Title, atom.Tr, atom.Track, atom.Ul, atom.Wbr, atom.Xmp)
	setImplied  = mkset(atom.Dd, atom.Dt, atom.Li, atom.Optgroup, atom.Option, atom.P, atom.Rb, atom.Rp, atom.Rt, atom.Rtc)
	setThorough = mkset(atom.Caption, atom.Colgroup, atom.Dd, atom.Dt, atom.Li, atom.Optgroup, atom.Option, atom.P,
		atom.Rb, atom.Rp, atom.Rt, atom.Rtc, atom.Tbody, atom.Td, atom.Tfoot, atom.Th, atom.Thead, atom.Tr)
	setHeadings = mkset(atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6)
	setBodyEOF  = mkset(atom.Dd, atom.Dt, atom.Li, atom.Optgroup, atom.Option, atom.P, atom.Rb, atom.Rp, atom.Rt, atom.Rtc, atom.Tbody, atom.Td, atom.Tfoot, atom.Th, atom.Thead, atom.Tr, atom.Body, atom.Html)
)

func (p *parser) isSpecial(n int32) bool {
	r := &p.doc.nodes[n]
	switch r.ns {
	case HTML:
		return setSpecial.has(r.name)
	case MathML:
		switch r.name {
		case atom.Mi, atom.Mo, atom.Mn, atom.Ms, atom.Mtext, atom.AnnotationXml:
			return true
		}
	case SVG:
		switch r.name {
		case atom.ForeignObject, atom.Desc, atom.Title:
			return true
		}
	}
	return false
}

type scopeKind uint8

const (
	scopeDefault scopeKind = iota
	scopeListItem
	scopeButton
	scopeTable
)

func (p *parser) boundary(n int32, k scopeKind) bool {
	r := &p.doc.nodes[n]
	if k == scopeTable {
		return r.ns == HTML && (r.name == atom.Html || r.name == atom.Table || r.name == atom.Template)
	}
	switch r.ns {
	case HTML:
		switch r.name {
		case atom.Applet, atom.Caption, atom.Html, atom.Table, atom.Td, atom.Th, atom.Marquee, atom.Object, atom.Select, atom.Template:
			return true
		case atom.Ol, atom.Ul:
			return k == scopeListItem
		case atom.Button:
			return k == scopeButton
		}
	case MathML:
		switch r.name {
		case atom.Mi, atom.Mo, atom.Mn, atom.Ms, atom.Mtext, atom.AnnotationXml:
			return true
		}
	case SVG:
		switch r.name {
		case atom.ForeignObject, atom.Desc, atom.Title:
			return true
		}
	}
	return false
}

// inScope implements "has an element in scope" for an HTML element named a.
func (p *parser) inScope(a atom.Atom, k scopeKind) bool {
	if a < atom.Count && p.openHTML[a] == 0 {
		return false
	}
	for i := len(p.stack) - 1; i >= 0; i-- {
		n := p.stack[i]
		if p.isHTML(n, a) {
			return true
		}
		if p.boundary(n, k) {
			return false
		}
	}
	return false
}

// inScopeSet is inScope for any HTML element whose name is in s.
func (p *parser) inScopeSet(s *aset, k scopeKind) bool {
	for i := len(p.stack) - 1; i >= 0; i-- {
		n := p.stack[i]
		r := &p.doc.nodes[n]
		if r.ns == HTML && s.has(r.name) {
			return true
		}
		if p.boundary(n, k) {
			return false
		}
	}
	return false
}

// inScopeNode reports whether the given node is in scope.
func (p *parser) inScopeNode(t int32, k scopeKind) bool {
	for i := len(p.stack) - 1; i >= 0; i-- {
		n := p.stack[i]
		if n == t {
			return true
		}
		if p.boundary(n, k) {
			return false
		}
	}
	return false
}

// generateImplied generates implied end tags, except for the HTML element
// named except (0 for none).
func (p *parser) generateImplied(except atom.Atom) {
	for len(p.stack) > 0 {
		r := &p.doc.nodes[p.cur()]
		if r.ns != HTML || !setImplied.has(r.name) || r.name == except {
			return
		}
		p.pop()
	}
}

func (p *parser) generateImpliedThoroughly() {
	for len(p.stack) > 0 {
		r := &p.doc.nodes[p.cur()]
		if r.ns != HTML || !setThorough.has(r.name) {
			return
		}
		p.pop()
	}
}

// closeP closes a p element (13.2.6.4.7).
func (p *parser) closeP() {
	p.generateImplied(atom.P)
	if !p.curIs(atom.P) {
		p.perr("unexpected-end-tag")
	}
	p.popUntil(atom.P)
}

func (p *parser) closePIfInButtonScope() {
	if p.inScope(atom.P, scopeButton) {
		p.closeP()
	}
}

// --- active formatting elements ---

func (p *parser) afeMarker() { p.afe = append(p.afe, afeEntry{node: -1}) }

func (p *parser) afeClearToMarker() {
	for len(p.afe) > 0 {
		e := p.afe[len(p.afe)-1]
		p.afe = p.afe[:len(p.afe)-1]
		if e.node < 0 {
			return
		}
	}
}

func (p *parser) afeIndex(n int32) int {
	for i := len(p.afe) - 1; i >= 0; i-- {
		if p.afe[i].node == n {
			return i
		}
	}
	return -1
}

func (p *parser) afeRemove(i int) {
	copy(p.afe[i:], p.afe[i+1:])
	p.afe = p.afe[:len(p.afe)-1]
}

func (p *parser) afeInsert(i int, n int32, hash uint64) {
	p.afe = append(p.afe, afeEntry{})
	copy(p.afe[i+1:], p.afe[i:])
	p.afe[i] = afeEntry{n, hash}
}

func fnv(h uint64, b []byte) uint64 {
	for _, c := range b {
		h = (h ^ uint64(c)) * 1099511628211
	}
	return h
}

// elementHash hashes what the Noah's Ark clause compares, so that entries
// that differ are told apart without comparing their attributes.
func (p *parser) elementHash(n int32) uint64 {
	d := p.doc
	r := &d.nodes[n]
	h := uint64(r.ns)<<32 | uint64(r.name)
	h = (h ^ 14695981039346656037) * 1099511628211
	var sum uint64
	for i := int32(0); i < int32(r.nattr); i++ {
		a := &d.attrs[r.attr+i]
		x := fnv(14695981039346656037^uint64(a.name)<<8^uint64(a.ns), d.strBytes(a.value))
		sum += x * (x | 1)
	}
	return h ^ sum
}

// sameElement reports whether two elements have the same namespace, name and
// attributes (the Noah's Ark clause compares them in any order).
func (p *parser) sameElement(a, b int32) bool {
	d := p.doc
	x, y := &d.nodes[a], &d.nodes[b]
	if x.ns != y.ns || x.name != y.name || x.nattr != y.nattr {
		return false
	}
	for i := int32(0); i < int32(x.nattr); i++ {
		ax := &d.attrs[x.attr+i]
		found := false
		for j := int32(0); j < int32(y.nattr); j++ {
			ay := &d.attrs[y.attr+j]
			if ax.name == ay.name && ax.ns == ay.ns && string(d.strBytes(ax.value)) == string(d.strBytes(ay.value)) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// afePush adds an element to the list, applying the clause that keeps at
// most three identical entries after the last marker.
func (p *parser) afePush(n int32) {
	h := p.elementHash(n)
	count := 0
	earliest := -1
	for i := len(p.afe) - 1; i >= 0; i-- {
		e := p.afe[i]
		if e.node < 0 {
			break
		}
		if e.hash == h && p.sameElement(e.node, n) {
			count++
			earliest = i
			if count == 3 {
				break
			}
		}
	}
	if count >= 3 {
		p.afeRemove(earliest)
	}
	if p.cfg.maxFormat >= 0 && len(p.afe) >= p.cfg.maxFormat && p.limit == nil {
		// A list this long is far past what real markup needs; bounding it
		// bounds the work of every scan of the list.
		p.limit = &LimitError{LimitFormatting, p.cfg.maxFormat}
		p.stopped = true
	}
	p.afe = append(p.afe, afeEntry{n, h})
}

// reconstruct reconstructs the active formatting elements, if any.
func (p *parser) reconstruct() {
	if len(p.afe) == 0 {
		return
	}
	i := len(p.afe) - 1
	if p.afe[i].node < 0 || p.inStack(p.afe[i].node) {
		return
	}
	for i > 0 {
		i--
		if p.afe[i].node < 0 || p.inStack(p.afe[i].node) {
			i++
			break
		}
	}
	for ; i < len(p.afe); i++ {
		if p.stopped {
			return
		}
		old := p.afe[i].node
		n := p.cloneElement(old)
		p.insertNode(n, -1)
		p.push(n)
		p.afe[i].node = n
	}
}

// adoptionAgency runs the adoption agency algorithm (13.2.6.4.7) for the
// current end tag token. It reports false when the algorithm says to act as
// "any other end tag".
func (p *parser) adoptionAgency(subject atom.Atom) bool {
	d := p.doc
	if len(p.stack) > 0 && p.isHTML(p.cur(), subject) && p.afeIndex(p.cur()) < 0 {
		p.pop()
		return true
	}
	for outer := 0; outer < 8; outer++ {
		// formatting element: the last entry after the last marker with this name
		fi := -1
		for i := len(p.afe) - 1; i >= 0; i-- {
			e := p.afe[i].node
			if e < 0 {
				break
			}
			if p.isHTML(e, subject) {
				fi = i
				break
			}
		}
		if fi < 0 {
			return false
		}
		fe := p.afe[fi].node
		feHash := p.afe[fi].hash
		if !p.inStack(fe) {
			p.perr("misnested-tag")
			p.afeRemove(fi)
			return true
		}
		if !p.inScopeNode(fe, scopeDefault) {
			p.perr("misnested-tag")
			return true
		}
		if fe != p.cur() {
			p.perr("misnested-tag")
		}
		// furthest block: the topmost special element below fe in the stack
		fei := -1
		for i := len(p.stack) - 1; i >= 0; i-- {
			if p.stack[i] == fe {
				fei = i
				break
			}
		}
		fb := int32(-1)
		fbi := -1
		for i := fei + 1; i < len(p.stack); i++ {
			if p.isSpecial(p.stack[i]) {
				fb, fbi = p.stack[i], i
				break
			}
		}
		if fb < 0 {
			for len(p.stack) > fei {
				p.pop()
			}
			if i := p.afeIndex(fe); i >= 0 {
				p.afeRemove(i)
			}
			return true
		}
		common := p.stack[fei-1]
		bookmark := fi
		node, last := fb, fb
		ni := fbi
		inner := 0
		for {
			inner++
			ni--
			node = p.stack[ni]
			if node == fe {
				break
			}
			ai := p.afeIndex(node)
			if inner > 3 && ai >= 0 {
				p.afeRemove(ai)
				if ai < bookmark {
					bookmark--
				}
				ai = -1
			}
			if ai < 0 {
				// remove from the stack; ni now refers to the element above
				copy(p.stack[ni:], p.stack[ni+1:])
				p.stack = p.stack[:len(p.stack)-1]
				p.markClosed(node)
				p.closeSpan(node)
				continue
			}
			nn := p.cloneElement(node)
			p.afe[ai].node = nn
			p.markClosed(node)
			p.markOpen(nn)
			p.stack[ni] = nn
			node = nn
			if last == fb {
				bookmark = ai + 1
			}
			d.detach(last)
			d.nodes[last].flags |= flagReparented
			d.appendChild(node, last)
			last = node
		}
		// insert last at the appropriate place with common as the override target
		d.detach(last)
		pl, before := p.place(common)
		d.nodes[last].flags |= flagReparented
		d.insertBefore(pl, last, before)
		// new element for the formatting element
		ne := p.cloneElement(fe)
		d.nodes[ne].flags |= flagReparented
		for c := d.nodes[fb].first; c >= 0; {
			nx := d.nodes[c].next
			d.detach(c)
			d.appendChild(ne, c)
			c = nx
		}
		d.appendChild(fb, ne)
		if i := p.afeIndex(fe); i >= 0 {
			p.afeRemove(i)
			if i < bookmark {
				bookmark--
			}
		}
		if bookmark > len(p.afe) {
			bookmark = len(p.afe)
		}
		p.afeInsert(bookmark, ne, feHash)
		// replace fe in the stack by ne, just below fb
		for i, s := range p.stack {
			if s == fe {
				copy(p.stack[i:], p.stack[i+1:])
				p.stack = p.stack[:len(p.stack)-1]
				p.markClosed(fe)
				p.closeSpan(fe)
				break
			}
		}
		for i, s := range p.stack {
			if s == fb {
				p.stack = append(p.stack, 0)
				copy(p.stack[i+2:], p.stack[i+1:])
				p.stack[i+1] = ne
				p.markOpen(ne)
				break
			}
		}
		if p.stopped {
			return true
		}
	}
	return true
}

// --- insertion mode reset ---

func (p *parser) resetMode() {
	last := false
	for i := len(p.stack) - 1; i >= 0; i-- {
		n := p.stack[i]
		if i == 0 {
			last = true
			if p.ctx >= 0 {
				n = p.ctx
			}
		}
		r := &p.doc.nodes[n]
		if r.ns != HTML {
			if last {
				p.mode = imInBody
				return
			}
			continue
		}
		switch r.name {
		case atom.Td, atom.Th:
			if !last {
				p.mode = imInCell
				return
			}
		case atom.Tr:
			p.mode = imInRow
			return
		case atom.Tbody, atom.Thead, atom.Tfoot:
			p.mode = imInTableBody
			return
		case atom.Caption:
			p.mode = imInCaption
			return
		case atom.Colgroup:
			p.mode = imInColumnGroup
			return
		case atom.Table:
			p.mode = imInTable
			return
		case atom.Template:
			p.mode = p.tmplModes[len(p.tmplModes)-1]
			return
		case atom.Head:
			if !last {
				p.mode = imInHead
				return
			}
		case atom.Body:
			p.mode = imInBody
			return
		case atom.Frameset:
			p.mode = imInFrameset
			return
		case atom.Html:
			if p.head < 0 {
				p.mode = imBeforeHead
			} else {
				p.mode = imAfterHead
			}
			return
		}
		if last {
			p.mode = imInBody
			return
		}
	}
	p.mode = imInBody
}
