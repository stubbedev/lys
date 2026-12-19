package onehtml

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/encoding"
)

// processMode applies the rules of one insertion mode to the current token.
// It reports true when the token must be reprocessed in the (new) current
// mode.
func (p *parser) processMode(m insMode) bool {
	switch m {
	case imInitial:
		return p.mInitial()
	case imBeforeHTML:
		return p.mBeforeHTML()
	case imBeforeHead:
		return p.mBeforeHead()
	case imInHead:
		return p.mInHead()
	case imInHeadNoscript:
		return p.mInHeadNoscript()
	case imAfterHead:
		return p.mAfterHead()
	case imInBody:
		return p.mInBody()
	case imText:
		return p.mText()
	case imInTable:
		return p.mInTable()
	case imInTableText:
		return p.mInTableText()
	case imInCaption:
		return p.mInCaption()
	case imInColumnGroup:
		return p.mInColumnGroup()
	case imInTableBody:
		return p.mInTableBody()
	case imInRow:
		return p.mInRow()
	case imInCell:
		return p.mInCell()
	case imInTemplate:
		return p.mInTemplate()
	case imAfterBody:
		return p.mAfterBody()
	case imInFrameset:
		return p.mInFrameset()
	case imAfterFrameset:
		return p.mAfterFrameset()
	case imAfterAfterBody:
		return p.mAfterAfterBody()
	}
	return p.mAfterAfterFrameset()
}

func (p *parser) insertRun() { p.insertChars(p.cdata, p.cstart, p.cend, p.craw) }

// stackHasTemplate reports whether a template element is on the stack of open
// elements.
func (p *parser) stackHasTemplate() bool {
	for i := len(p.stack) - 1; i >= 0; i-- {
		if p.isHTML(p.stack[i], atom.Template) {
			return true
		}
	}
	return false
}

// hasTemplate reports whether the parser is parsing template contents: a
// template is open, or it is the fragment context element.
func (p *parser) hasTemplate() bool {
	if p.ctx >= 0 && p.isHTML(p.ctx, atom.Template) {
		return true
	}
	for i := len(p.stack) - 1; i >= 0; i-- {
		if p.isHTML(p.stack[i], atom.Template) {
			return true
		}
	}
	return false
}

// --- initial, before html, before head ---

func (p *parser) mInitial() bool {
	switch p.kind {
	case tokChars:
		if p.cclass == clsSpace {
			return false
		}
	case tokComment:
		p.insertComment(0)
		return false
	case tokPI:
		p.insertPI(0)
		return false
	case tokDoctype:
		p.doDoctype()
		p.mode = imBeforeHTML
		return false
	}
	p.perr("unexpected-token")
	p.doc.quirks = Quirks
	p.mode = imBeforeHTML
	return true
}

func (p *parser) doDoctype() {
	d := p.doc
	t := p.tok
	if string(t.name) != "html" || t.hasPublic || (t.hasSystem && string(t.system) != "about:legacy-compat") {
		p.perr("unexpected-doctype")
	}
	n := p.newNode(DoctypeNode)
	rec := doctypeRec{forceQuirks: t.forceQuirks, hasPublic: t.hasPublic, hasSystem: t.hasSystem}
	if len(t.name) > 0 {
		rec.name = d.materialise(t.name)
	}
	if len(t.public) > 0 {
		rec.public = d.materialise(t.public)
	}
	if len(t.system) > 0 {
		rec.system = d.materialise(t.system)
	}
	d.doctypes = append(d.doctypes, rec)
	r := &d.nodes[n]
	r.aux = int32(len(d.doctypes) - 1)
	r.start, r.end = int32(t.start), int32(t.end)
	hasEl := false
	for c := d.nodes[0].first; c >= 0; c = d.nodes[c].next {
		if k := d.nodes[c].kind; k == DoctypeNode || k == ElementNode {
			hasEl = true
		}
	}
	if !hasEl {
		d.appendChild(0, n)
	}
	d.quirks = quirksFor(t)
}

// quirksFor applies the doctype conditions of 13.2.6.4.1.
func quirksFor(t *token) QuirksMode {
	pub := foldBytes(t.public)
	sys := foldBytes(t.system)
	if t.forceQuirks || string(t.name) != "html" {
		return Quirks
	}
	if t.hasPublic {
		for _, s := range quirksPublicExact {
			if pub == s {
				return Quirks
			}
		}
		for _, s := range quirksPublicPrefix {
			if len(pub) >= len(s) && pub[:len(s)] == s {
				return Quirks
			}
		}
	}
	if t.hasSystem {
		for _, s := range quirksSystemExact {
			if sys == s {
				return Quirks
			}
		}
	}
	hasPrefix := func(s string) bool { return t.hasPublic && len(pub) >= len(s) && pub[:len(s)] == s }
	if hasPrefix("-//w3c//dtd html 4.01 frameset//") || hasPrefix("-//w3c//dtd html 4.01 transitional//") {
		if !t.hasSystem || len(t.system) == 0 {
			return Quirks
		}
		return LimitedQuirks
	}
	if hasPrefix("-//w3c//dtd xhtml 1.0 frameset//") || hasPrefix("-//w3c//dtd xhtml 1.0 transitional//") {
		return LimitedQuirks
	}
	return NoQuirks
}

func foldBytes(b []byte) string {
	out := make([]byte, len(b))
	for i, c := range b {
		out[i] = lowerASCII(c)
	}
	return string(out)
}

// insertRootHTML creates the html element as a child of the document.
func (p *parser) insertRootHTML(fromToken bool) {
	var n int32
	if fromToken {
		n = p.makeElement(HTML, atom.Html, adjNone, false)
	} else {
		n = p.newNode(ElementNode)
		r := &p.doc.nodes[n]
		r.ns, r.name = HTML, atom.Html
		r.flags |= flagSynthetic
		p.doc.noteOrigin(n, provImplied, int32(p.tokStart()), int32(p.tokStart()))
	}
	p.doc.appendChild(0, n)
	p.push(n)
}

func (p *parser) mBeforeHTML() bool {
	switch p.kind {
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokComment:
		p.insertComment(0)
		return false
	case tokPI:
		p.insertPI(0)
		return false
	case tokChars:
		if p.cclass == clsSpace {
			return false
		}
	case tokStart:
		if p.tag == atom.Html {
			p.insertRootHTML(true)
			p.mode = imBeforeHead
			return false
		}
	case tokEnd:
		switch p.tag {
		case atom.Head, atom.Body, atom.Html, atom.Br:
		default:
			p.perr("unexpected-end-tag")
			return false
		}
	}
	p.insertRootHTML(false)
	p.mode = imBeforeHead
	return true
}

func (p *parser) mBeforeHead() bool {
	switch p.kind {
	case tokChars:
		if p.cclass == clsSpace {
			return false
		}
	case tokComment:
		p.insertComment(-1)
		return false
	case tokPI:
		p.insertPI(-1)
		return false
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokStart:
		switch p.tag {
		case atom.Html:
			return p.mInBody()
		case atom.Head:
			p.head = p.insertHTML()
			p.mode = imInHead
			return false
		}
	case tokEnd:
		switch p.tag {
		case atom.Head, atom.Body, atom.Html, atom.Br:
		default:
			p.perr("unexpected-end-tag")
			return false
		}
	}
	p.head = p.insertHTMLNamed(atom.Head)
	p.mode = imInHead
	return true
}

// --- in head ---

// genericText follows the generic raw text and RCDATA element parsing
// algorithms (13.2.6.2).
func (p *parser) genericText(state tkState) {
	p.insertHTML()
	p.tk.state = state
	p.origMode = p.mode
	p.mode = imText
}

func (p *parser) mInHead() bool {
	switch p.kind {
	case tokChars:
		if p.cclass == clsSpace {
			p.insertRun()
			return false
		}
	case tokComment:
		p.insertComment(-1)
		return false
	case tokPI:
		p.insertPI(-1)
		return false
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokStart:
		switch p.tag {
		case atom.Html:
			return p.mInBody()
		case atom.Base, atom.Basefont, atom.Bgsound, atom.Link:
			p.insertHTML()
			p.pop()
			return false
		case atom.Meta:
			p.insertHTML()
			p.pop()
			p.metaEncoding()
			return false
		case atom.Title:
			p.genericText(stRCDATA)
			return false
		case atom.Noscript:
			if p.cfg.scripting {
				p.genericText(stRAWTEXT)
			} else {
				p.insertHTML()
				p.mode = imInHeadNoscript
			}
			return false
		case atom.Noframes, atom.Style:
			p.genericText(stRAWTEXT)
			return false
		case atom.Script:
			p.genericText(stScriptData)
			return false
		case atom.Template:
			p.afeMarker()
			p.framesetOK = false
			p.mode = imInTemplate
			p.tmplModes = append(p.tmplModes, imInTemplate)
			p.insertTemplate()
			return false
		case atom.Head:
			p.perr("unexpected-start-tag")
			return false
		}
	case tokEnd:
		switch p.tag {
		case atom.Head:
			p.pop()
			p.mode = imAfterHead
			return false
		case atom.Body, atom.Html, atom.Br:
		case atom.Template:
			if !p.stackHasTemplate() {
				p.perr("unexpected-end-tag")
				return false
			}
			p.generateImpliedThoroughly()
			if !p.curIs(atom.Template) {
				p.perr("unexpected-end-tag")
			}
			p.popUntil(atom.Template)
			p.afeClearToMarker()
			p.tmplModes = p.tmplModes[:len(p.tmplModes)-1]
			p.resetMode()
			return false
		default:
			p.perr("unexpected-end-tag")
			return false
		}
	}
	p.pop()
	p.mode = imAfterHead
	return true
}

// metaEncoding applies the encoding a <meta> declares to a tentative
// encoding (13.2.6.4.4 and "changing the encoding while parsing").
func (p *parser) metaEncoding() {
	if !p.tentative {
		return
	}
	var enc encoding.Encoding
	found := false
	var charset, equiv, content []byte
	var hasCharset, hasEquiv, hasContent bool
	for i := range p.tok.attrs {
		a := &p.tok.attrs[i]
		if a.dup {
			continue
		}
		switch string(a.name) {
		case "charset":
			charset, hasCharset = a.value, true
		case "http-equiv":
			equiv, hasEquiv = a.value, true
		case "content":
			content, hasContent = a.value, true
		}
	}
	if hasCharset {
		enc, found = encoding.ForLabel(string(charset))
	}
	if !found && hasEquiv && hasContent && equalFoldBytes(equiv, "content-type") {
		enc, found = encoding.ExtractFromContent(string(content))
	}
	if !found {
		return
	}
	if enc == encoding.Utf16be || enc == encoding.Utf16le {
		enc = encoding.Utf8
	}
	if enc == encoding.XUserDefined {
		enc = encoding.Windows1252
	}
	p.tentative = false
	if enc == p.curEnc || p.curEnc == encoding.Utf16be || p.curEnc == encoding.Utf16le {
		return
	}
	p.restart, p.wantEnc = enc, true
	p.stopped = true
}

func (p *parser) mInHeadNoscript() bool {
	switch p.kind {
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokStart:
		switch p.tag {
		case atom.Html:
			return p.mInBody()
		case atom.Basefont, atom.Bgsound, atom.Link, atom.Meta, atom.Noframes, atom.Style:
			return p.mInHead()
		case atom.Head, atom.Noscript:
			p.perr("unexpected-start-tag")
			return false
		}
	case tokEnd:
		switch p.tag {
		case atom.Noscript:
			p.pop()
			p.mode = imInHead
			return false
		case atom.Br:
		default:
			p.perr("unexpected-end-tag")
			return false
		}
	case tokChars:
		if p.cclass == clsSpace {
			return p.mInHead()
		}
	case tokComment, tokPI:
		return p.mInHead()
	}
	p.perr("unexpected-token")
	p.pop()
	p.mode = imInHead
	return true
}

func (p *parser) mAfterHead() bool {
	switch p.kind {
	case tokChars:
		if p.cclass == clsSpace {
			p.insertRun()
			return false
		}
	case tokComment:
		p.insertComment(-1)
		return false
	case tokPI:
		p.insertPI(-1)
		return false
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokStart:
		switch p.tag {
		case atom.Html:
			return p.mInBody()
		case atom.Body:
			p.insertHTML()
			p.framesetOK = false
			p.mode = imInBody
			return false
		case atom.Frameset:
			p.insertHTML()
			p.mode = imInFrameset
			return false
		case atom.Base, atom.Basefont, atom.Bgsound, atom.Link, atom.Meta, atom.Noframes, atom.Script,
			atom.Style, atom.Template, atom.Title:
			p.perr("unexpected-start-tag")
			p.stack = append(p.stack, p.head)
			p.markOpen(p.head)
			re := p.mInHead()
			p.removeFromStack(p.head)
			return re
		case atom.Head:
			p.perr("unexpected-start-tag")
			return false
		}
	case tokEnd:
		switch p.tag {
		case atom.Template:
			return p.mInHead()
		case atom.Body, atom.Html, atom.Br:
		default:
			p.perr("unexpected-end-tag")
			return false
		}
	}
	p.insertHTMLNamed(atom.Body)
	p.framesetOK = true
	p.mode = imInBody
	return true
}

// --- in body ---

func (p *parser) mInBody() bool {
	switch p.kind {
	case tokChars:
		switch p.cclass {
		case clsNUL:
			p.perr("unexpected-null-character")
		case clsSpace:
			p.reconstruct()
			p.insertRun()
		default:
			p.reconstruct()
			p.insertRun()
			p.framesetOK = false
		}
		return false
	case tokComment:
		p.insertComment(-1)
		return false
	case tokPI:
		p.insertPI(-1)
		return false
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokStart:
		return p.bodyStart()
	case tokEnd:
		return p.bodyEnd()
	}
	// end of file
	if len(p.tmplModes) > 0 {
		return p.mInTemplate()
	}
	for _, n := range p.stack {
		r := &p.doc.nodes[n]
		if r.ns != HTML || !setBodyEOF.has(r.name) {
			p.perr("unexpected-eof")
			break
		}
	}
	p.stopped = true
	return false
}

// mergeAttrs adds the token's attributes that the element does not have.
func (p *parser) mergeAttrs(n int32) {
	d := p.doc
	// Many attributes on both sides would make the lookup quadratic: index the
	// element's names then.
	var have map[string]struct{}
	if len(p.tok.attrs) > 16 && d.nodes[n].nattr > 16 {
		have = make(map[string]struct{}, d.nodes[n].nattr)
		r := &d.nodes[n]
		for j := int32(0); j < int32(r.nattr); j++ {
			if a := &d.attrs[r.attr+j]; a.ns == NoNamespace {
				have[d.atomString(a.name)] = struct{}{}
			}
		}
	}
	for i := range p.tok.attrs {
		ta := &p.tok.attrs[i]
		if ta.dup {
			continue
		}
		r := &d.nodes[n]
		has := false
		if have != nil {
			_, has = have[string(ta.name)]
			have[string(ta.name)] = struct{}{}
		} else {
			for j := int32(0); j < int32(r.nattr); j++ {
				a := &d.attrs[r.attr+j]
				if a.ns == NoNamespace && d.atomString(a.name) == string(ta.name) {
					has = true
					break
				}
			}
		}
		if has {
			continue
		}
		ar := attrRec{name: d.intern(ta.name), quote: ta.quote, hasVal: ta.hasVal,
			start: int32(ta.start), end: int32(ta.end), vstart: int32(ta.vstart), vend: int32(ta.vend)}
		if ta.raw {
			ar.value = srcRef(ta.vstart, ta.vend)
		} else if len(ta.value) > 0 {
			ar.value = d.materialise(ta.value)
		}
		// An element's attributes are contiguous, so one that gains an
		// attribute moves them to the end of the table.
		first := int32(len(d.attrs))
		for j := int32(0); j < int32(r.nattr); j++ {
			d.attrs = append(d.attrs, d.attrs[r.attr+j])
		}
		d.attrs = append(d.attrs, ar)
		r = &d.nodes[n]
		r.attr = first
		r.nattr++
		d.noteOrigin(n, provAttrsMerged, -1, -1)
	}
}

func (p *parser) tokAttr(name string) ([]byte, bool) {
	for i := range p.tok.attrs {
		a := &p.tok.attrs[i]
		if !a.dup && string(a.name) == name {
			return a.value, true
		}
	}
	return nil, false
}

func (p *parser) bodyStart() bool {
	d := p.doc
	switch p.tag {
	case atom.Html:
		p.perr("unexpected-start-tag")
		if p.stackHasTemplate() {
			return false
		}
		p.mergeAttrs(p.stack[0])
		return false
	case atom.Base, atom.Basefont, atom.Bgsound, atom.Link, atom.Meta, atom.Noframes, atom.Script,
		atom.Style, atom.Template, atom.Title:
		return p.mInHead()
	case atom.Body:
		p.perr("unexpected-start-tag")
		if len(p.stack) == 1 || !p.isHTML(p.stack[1], atom.Body) || p.stackHasTemplate() {
			return false
		}
		p.framesetOK = false
		p.mergeAttrs(p.stack[1])
		return false
	case atom.Frameset:
		p.perr("unexpected-start-tag")
		if len(p.stack) == 1 || !p.isHTML(p.stack[1], atom.Body) || !p.framesetOK {
			return false
		}
		d.detach(p.stack[1])
		for len(p.stack) > 1 {
			p.pop()
		}
		p.insertHTML()
		p.mode = imInFrameset
		return false
	case atom.Address, atom.Article, atom.Aside, atom.Blockquote, atom.Center, atom.Details, atom.Dialog,
		atom.Dir, atom.Div, atom.Dl, atom.Fieldset, atom.Figcaption, atom.Figure, atom.Footer, atom.Header,
		atom.Hgroup, atom.Main, atom.Menu, atom.Nav, atom.Ol, atom.P, atom.Search, atom.Section, atom.Summary, atom.Ul:
		p.closePIfInButtonScope()
		p.insertHTML()
		return false
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		p.closePIfInButtonScope()
		if r := &d.nodes[p.cur()]; r.ns == HTML && setHeadings.has(r.name) {
			p.perr("unexpected-start-tag")
			p.pop()
		}
		p.insertHTML()
		return false
	case atom.Pre, atom.Listing:
		p.closePIfInButtonScope()
		p.insertHTML()
		p.skipLF = true
		p.framesetOK = false
		return false
	case atom.Form:
		if p.form >= 0 && !p.hasTemplate() {
			p.perr("unexpected-start-tag")
			return false
		}
		p.closePIfInButtonScope()
		n := p.insertHTML()
		if !p.hasTemplate() {
			p.form = n
		}
		return false
	case atom.Li:
		p.framesetOK = false
		p.listItem(nil)
		return false
	case atom.Dd, atom.Dt:
		p.framesetOK = false
		p.listItem(setDdDt)
		return false
	case atom.Plaintext:
		p.closePIfInButtonScope()
		p.insertHTML()
		p.tk.state = stPLAINTEXT
		return false
	case atom.Button:
		if p.inScope(atom.Button, scopeDefault) {
			p.perr("unexpected-start-tag")
			p.generateImplied(0)
			p.popUntil(atom.Button)
		}
		p.reconstruct()
		p.insertHTML()
		p.framesetOK = false
		return false
	case atom.A:
		for i := len(p.afe) - 1; i >= 0; i-- {
			e := p.afe[i].node
			if e < 0 {
				break
			}
			if p.isHTML(e, atom.A) {
				p.perr("misnested-tag")
				if !p.adoptionAgency(atom.A) {
					p.anyOtherEnd()
				}
				if j := p.afeIndex(e); j >= 0 {
					p.afeRemove(j)
				}
				p.removeFromStack(e)
				break
			}
		}
		p.reconstruct()
		n := p.insertHTML()
		p.afePush(n)
		return false
	case atom.B, atom.Big, atom.Code, atom.Em, atom.Font, atom.I, atom.S, atom.Small, atom.Strike,
		atom.Strong, atom.Tt, atom.U:
		p.reconstruct()
		n := p.insertHTML()
		p.afePush(n)
		return false
	case atom.Nobr:
		p.reconstruct()
		if p.inScope(atom.Nobr, scopeDefault) {
			p.perr("misnested-tag")
			if !p.adoptionAgency(atom.Nobr) {
				p.anyOtherEnd()
			}
			p.reconstruct()
		}
		n := p.insertHTML()
		p.afePush(n)
		return false
	case atom.Applet, atom.Marquee, atom.Object:
		p.reconstruct()
		p.insertHTML()
		p.afeMarker()
		p.framesetOK = false
		return false
	case atom.Table:
		if d.quirks != Quirks {
			p.closePIfInButtonScope()
		}
		p.insertHTML()
		p.framesetOK = false
		p.mode = imInTable
		return false
	case atom.Area, atom.Br, atom.Embed, atom.Img, atom.Keygen, atom.Wbr:
		p.reconstruct()
		p.insertHTML()
		p.pop()
		p.framesetOK = false
		return false
	case atom.Input:
		if p.ctx >= 0 && p.isHTML(p.ctx, atom.Select) {
			p.perr("unexpected-start-tag")
			return false
		}
		if p.inScope(atom.Select, scopeDefault) {
			p.perr("unexpected-start-tag")
			p.popUntil(atom.Select)
		}
		p.reconstruct()
		p.insertHTML()
		p.pop()
		if v, ok := p.tokAttr("type"); !ok || !equalFoldBytes(v, "hidden") {
			p.framesetOK = false
		}
		return false
	case atom.Param, atom.Source, atom.Track:
		p.insertHTML()
		p.pop()
		return false
	case atom.Hr:
		p.closePIfInButtonScope()
		if p.inScope(atom.Select, scopeDefault) {
			p.generateImplied(0)
			if p.inScope(atom.Option, scopeDefault) || p.inScope(atom.Optgroup, scopeDefault) {
				p.perr("unexpected-start-tag")
			}
		}
		p.insertHTML()
		p.pop()
		p.framesetOK = false
		return false
	case atom.Image:
		p.perr("unexpected-start-tag")
		p.tag = atom.Img
		return true
	case atom.Textarea:
		p.insertHTML()
		p.skipLF = true
		p.tk.state = stRCDATA
		p.origMode = p.mode
		p.framesetOK = false
		p.mode = imText
		return false
	case atom.Xmp:
		p.closePIfInButtonScope()
		p.reconstruct()
		p.framesetOK = false
		p.genericText(stRAWTEXT)
		return false
	case atom.Iframe:
		p.framesetOK = false
		p.genericText(stRAWTEXT)
		return false
	case atom.Noembed:
		p.genericText(stRAWTEXT)
		return false
	case atom.Noscript:
		if p.cfg.scripting {
			p.genericText(stRAWTEXT)
			return false
		}
	case atom.Select:
		if p.ctx >= 0 && p.isHTML(p.ctx, atom.Select) {
			p.perr("unexpected-start-tag")
			return false
		}
		if p.inScope(atom.Select, scopeDefault) {
			p.perr("unexpected-start-tag")
			p.popUntil(atom.Select)
			return false
		}
		p.reconstruct()
		p.insertHTML()
		p.framesetOK = false
		return false
	case atom.Option:
		if p.inScope(atom.Select, scopeDefault) {
			p.generateImplied(atom.Optgroup)
			if p.inScope(atom.Option, scopeDefault) {
				p.perr("unexpected-start-tag")
			}
		} else if p.curIs(atom.Option) {
			p.pop()
		}
		p.reconstruct()
		p.insertHTML()
		return false
	case atom.Optgroup:
		if p.inScope(atom.Select, scopeDefault) {
			p.generateImplied(0)
			if p.inScope(atom.Option, scopeDefault) || p.inScope(atom.Optgroup, scopeDefault) {
				p.perr("unexpected-start-tag")
			}
		} else if p.curIs(atom.Option) {
			p.pop()
		}
		p.reconstruct()
		p.insertHTML()
		return false
	case atom.Rb, atom.Rtc:
		if p.inScope(atom.Ruby, scopeDefault) {
			p.generateImplied(0)
			if !p.curIs(atom.Ruby) {
				p.perr("unexpected-start-tag")
			}
		}
		p.insertHTML()
		return false
	case atom.Rp, atom.Rt:
		if p.inScope(atom.Ruby, scopeDefault) {
			p.generateImplied(atom.Rtc)
			if !p.curIs(atom.Rtc) && !p.curIs(atom.Ruby) {
				p.perr("unexpected-start-tag")
			}
		}
		p.insertHTML()
		return false
	case atom.Math:
		p.reconstruct()
		p.insertForeign(MathML, atom.Math)
		return false
	case atom.Svg:
		p.reconstruct()
		p.insertForeign(SVG, atom.Svg)
		return false
	case atom.Caption, atom.Col, atom.Colgroup, atom.Frame, atom.Head, atom.Tbody, atom.Td, atom.Tfoot,
		atom.Th, atom.Thead, atom.Tr:
		p.perr("unexpected-start-tag")
		return false
	}
	p.reconstruct()
	p.insertHTML()
	return false
}

var setDdDt = mkset(atom.Dd, atom.Dt)

// insertForeign inserts a foreign element for the current start tag in
// namespace ns (the "math" and "svg" start tags of "in body") and honours a
// self-closing flag.
func (p *parser) insertForeign(ns Namespace, name atom.Atom) {
	adj := adjMathML
	if ns == SVG {
		adj = adjSVG
	}
	n := p.makeElement(ns, name, adj, true)
	p.insertNode(n, -1)
	p.push(n)
	if p.tok.selfClosing {
		p.pop()
	}
}

// listItem implements the li, dd and dt start tag loop: a match ends the
// loop. For li, set is nil and only li matches.
func (p *parser) listItem(set *aset) {
	d := p.doc
	for i := len(p.stack) - 1; i >= 0; i-- {
		n := p.stack[i]
		r := &d.nodes[n]
		matched := false
		if r.ns == HTML {
			if set == nil {
				matched = r.name == atom.Li
			} else {
				matched = set.has(r.name)
			}
		}
		if matched {
			name := r.name
			p.generateImplied(name)
			if !p.isHTML(p.cur(), name) {
				p.perr("unexpected-start-tag")
			}
			p.popUntil(name)
			break
		}
		if p.isSpecial(n) && !(r.ns == HTML && (r.name == atom.Address || r.name == atom.Div || r.name == atom.P)) {
			break
		}
	}
	p.closePIfInButtonScope()
	p.insertHTML()
}

// nameMatches reports whether element n is an HTML element named like the
// current end tag.
func (p *parser) nameMatches(n int32) bool {
	r := &p.doc.nodes[n]
	if r.ns != HTML {
		return false
	}
	if p.tag != 0 {
		return r.name == p.tag
	}
	return r.name >= atom.Count && p.doc.atomString(r.name) == string(p.tok.name)
}

// anyOtherEnd implements the "any other end tag" entry of "in body".
func (p *parser) anyOtherEnd() {
	for i := len(p.stack) - 1; i >= 0; i-- {
		n := p.stack[i]
		if p.nameMatches(n) {
			p.generateImplied(p.tag)
			if n != p.cur() {
				p.perr("unexpected-end-tag")
			}
			for len(p.stack) > i {
				p.pop()
			}
			return
		}
		if p.isSpecial(n) {
			p.perr("unexpected-end-tag")
			return
		}
	}
}

func (p *parser) bodyEnd() bool {
	switch p.tag {
	case atom.Template:
		return p.mInHead()
	case atom.Body, atom.Html:
		if !p.inScope(atom.Body, scopeDefault) {
			p.perr("unexpected-end-tag")
			return false
		}
		for _, n := range p.stack {
			r := &p.doc.nodes[n]
			if r.ns != HTML || !setBodyEOF.has(r.name) {
				p.perr("unexpected-end-tag")
				break
			}
		}
		// The element stays open (the tree builder goes on in "after body"),
		// but the end tag is its end tag: record where it is.
		for _, n := range p.stack {
			r := &p.doc.nodes[n]
			if r.ns == HTML && r.name == p.tag && r.end < 0 && r.start >= 0 {
				r.closeStart, r.end = int32(p.tok.start), int32(p.tok.end)
				r.flags |= flagHasEndTag
			}
		}
		p.mode = imAfterBody
		return p.tag == atom.Html
	case atom.Address, atom.Article, atom.Aside, atom.Blockquote, atom.Button, atom.Center, atom.Details,
		atom.Dialog, atom.Dir, atom.Div, atom.Dl, atom.Fieldset, atom.Figcaption, atom.Figure, atom.Footer,
		atom.Header, atom.Hgroup, atom.Listing, atom.Main, atom.Menu, atom.Nav, atom.Ol, atom.Pre, atom.Search,
		atom.Section, atom.Select, atom.Summary, atom.Ul:
		if !p.inScope(p.tag, scopeDefault) {
			p.perr("unexpected-end-tag")
			return false
		}
		p.generateImplied(0)
		if !p.curIs(p.tag) {
			p.perr("unexpected-end-tag")
		}
		p.popUntil(p.tag)
		return false
	case atom.Form:
		if !p.hasTemplate() {
			node := p.form
			p.form = -1
			if node < 0 || !p.inScopeNode(node, scopeDefault) {
				p.perr("unexpected-end-tag")
				return false
			}
			p.generateImplied(0)
			if p.cur() != node {
				p.perr("unexpected-end-tag")
			}
			p.removeFromStack(node)
			return false
		}
		if !p.inScope(atom.Form, scopeDefault) {
			p.perr("unexpected-end-tag")
			return false
		}
		p.generateImplied(0)
		if !p.curIs(atom.Form) {
			p.perr("unexpected-end-tag")
		}
		p.popUntil(atom.Form)
		return false
	case atom.P:
		if !p.inScope(atom.P, scopeButton) {
			p.perr("unexpected-end-tag")
			p.insertHTMLNamed(atom.P)
		}
		p.closeP()
		return false
	case atom.Li:
		if !p.inScope(atom.Li, scopeListItem) {
			p.perr("unexpected-end-tag")
			return false
		}
		p.generateImplied(atom.Li)
		if !p.curIs(atom.Li) {
			p.perr("unexpected-end-tag")
		}
		p.popUntil(atom.Li)
		return false
	case atom.Dd, atom.Dt:
		if !p.inScope(p.tag, scopeDefault) {
			p.perr("unexpected-end-tag")
			return false
		}
		p.generateImplied(p.tag)
		if !p.curIs(p.tag) {
			p.perr("unexpected-end-tag")
		}
		p.popUntil(p.tag)
		return false
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		if !p.inScopeSet(setHeadings, scopeDefault) {
			p.perr("unexpected-end-tag")
			return false
		}
		p.generateImplied(0)
		if !p.curIs(p.tag) {
			p.perr("unexpected-end-tag")
		}
		p.popUntilSet(setHeadings)
		return false
	case atom.A, atom.B, atom.Big, atom.Code, atom.Em, atom.Font, atom.I, atom.Nobr, atom.S, atom.Small,
		atom.Strike, atom.Strong, atom.Tt, atom.U:
		if !p.adoptionAgency(p.tag) {
			p.anyOtherEnd()
		}
		return false
	case atom.Applet, atom.Marquee, atom.Object:
		if !p.inScope(p.tag, scopeDefault) {
			p.perr("unexpected-end-tag")
			return false
		}
		p.generateImplied(0)
		if !p.curIs(p.tag) {
			p.perr("unexpected-end-tag")
		}
		p.popUntil(p.tag)
		p.afeClearToMarker()
		return false
	case atom.Br:
		p.perr("unexpected-end-tag")
		p.kind = tokStart
		p.tok.attrs = p.tok.attrs[:0]
		p.tok.selfClosing = false
		p.brFromEnd = true
		defer func() { p.brFromEnd = false }()
		return p.bodyStart()
	}
	p.anyOtherEnd()
	return false
}

// --- text ---

func (p *parser) mText() bool {
	switch p.kind {
	case tokChars:
		p.insertRun()
		return false
	case tokEOF:
		p.perr("unexpected-eof")
		p.pop()
		p.mode = p.origMode
		return true
	case tokEnd:
		p.pop()
		p.mode = p.origMode
		return false
	}
	return false
}

// --- tables ---

// clearToContext pops until the current node is a table, template or html
// element.
func (p *parser) clearToContext() {
	for len(p.stack) > 0 {
		r := &p.doc.nodes[p.cur()]
		if r.ns == HTML && (r.name == atom.Table || r.name == atom.Template || r.name == atom.Html) {
			return
		}
		p.pop()
	}
}

func (p *parser) anythingElseInTable() bool {
	p.perr("unexpected-token")
	p.foster = true
	re := p.mInBody()
	p.foster = false
	return re
}

func (p *parser) mInTable() bool {
	switch p.kind {
	case tokChars:
		r := &p.doc.nodes[p.cur()]
		if r.ns == HTML && (r.name == atom.Table || r.name == atom.Tbody || r.name == atom.Template || r.name == atom.Tfoot ||
			r.name == atom.Thead || r.name == atom.Tr) {
			p.pend = p.pend[:0]
			p.pendNonWS = false
			p.origMode = p.mode
			p.mode = imInTableText
			return true
		}
		return p.anythingElseInTable()
	case tokComment:
		p.insertComment(-1)
		return false
	case tokPI:
		p.insertPI(-1)
		return false
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokStart:
		switch p.tag {
		case atom.Caption:
			p.clearToContext()
			p.afeMarker()
			p.insertHTML()
			p.mode = imInCaption
			return false
		case atom.Colgroup:
			p.clearToContext()
			p.insertHTML()
			p.mode = imInColumnGroup
			return false
		case atom.Col:
			p.clearToContext()
			p.insertHTMLNamed(atom.Colgroup)
			p.mode = imInColumnGroup
			return true
		case atom.Tbody, atom.Tfoot, atom.Thead:
			p.clearToContext()
			p.insertHTML()
			p.mode = imInTableBody
			return false
		case atom.Td, atom.Th, atom.Tr:
			p.clearToContext()
			p.insertHTMLNamed(atom.Tbody)
			p.mode = imInTableBody
			return true
		case atom.Table:
			p.perr("unexpected-start-tag")
			if !p.inScope(atom.Table, scopeTable) {
				return false
			}
			p.popUntil(atom.Table)
			p.resetMode()
			return true
		case atom.Style, atom.Script, atom.Template:
			return p.mInHead()
		case atom.Input:
			if v, ok := p.tokAttr("type"); ok && equalFoldBytes(v, "hidden") {
				p.perr("unexpected-start-tag")
				p.insertHTML()
				p.pop()
				return false
			}
		case atom.Form:
			p.perr("unexpected-start-tag")
			if p.form >= 0 && !p.hasTemplate() {
				return false
			}
			n := p.insertHTML()
			if !p.hasTemplate() {
				p.form = n
			}
			p.pop()
			return false
		}
	case tokEnd:
		switch p.tag {
		case atom.Table:
			if !p.inScope(atom.Table, scopeTable) {
				p.perr("unexpected-end-tag")
				return false
			}
			p.popUntil(atom.Table)
			p.resetMode()
			return false
		case atom.Body, atom.Caption, atom.Col, atom.Colgroup, atom.Html, atom.Tbody, atom.Td, atom.Tfoot,
			atom.Th, atom.Thead, atom.Tr:
			p.perr("unexpected-end-tag")
			return false
		case atom.Template:
			return p.mInHead()
		}
	case tokEOF:
		return p.mInBody()
	}
	return p.anythingElseInTable()
}

func (p *parser) mInTableText() bool {
	if p.kind == tokChars {
		if p.cclass == clsNUL {
			p.perr("unexpected-null-character")
			return false
		}
		if p.cclass == clsOther {
			p.pendNonWS = true
		}
		switch {
		case len(p.pend) == 0:
			p.pendStart, p.pendEnd, p.pendRaw = p.cstart, p.cend, p.craw
		case p.pendRaw && p.craw && p.cstart == p.pendEnd:
			p.pendEnd = p.cend
		default:
			p.pendRaw = false
			p.pendEnd = p.cend
		}
		p.pend = append(p.pend, p.cdata...)
		return false
	}
	if len(p.pend) > 0 {
		if p.pendNonWS {
			p.perr("unexpected-character")
			p.foster = true
			p.reconstruct()
			p.insertChars(p.pend, p.pendStart, p.pendEnd, p.pendRaw)
			p.framesetOK = false
			p.foster = false
		} else {
			p.insertChars(p.pend, p.pendStart, p.pendEnd, p.pendRaw)
		}
		p.pend = p.pend[:0]
	}
	p.mode = p.origMode
	return true
}

func (p *parser) mInCaption() bool {
	switch p.kind {
	case tokStart:
		switch p.tag {
		case atom.Caption, atom.Col, atom.Colgroup, atom.Tbody, atom.Td, atom.Tfoot, atom.Th, atom.Thead, atom.Tr:
			return p.closeCaption(true)
		}
	case tokEnd:
		switch p.tag {
		case atom.Caption:
			return p.closeCaption(false)
		case atom.Table:
			return p.closeCaption(true)
		case atom.Body, atom.Col, atom.Colgroup, atom.Html, atom.Tbody, atom.Td, atom.Tfoot, atom.Th, atom.Thead, atom.Tr:
			p.perr("unexpected-end-tag")
			return false
		}
	}
	return p.mInBody()
}

func (p *parser) closeCaption(reprocess bool) bool {
	if !p.inScope(atom.Caption, scopeTable) {
		p.perr("unexpected-end-tag")
		return false
	}
	p.generateImplied(0)
	if !p.curIs(atom.Caption) {
		p.perr("unexpected-end-tag")
	}
	p.popUntil(atom.Caption)
	p.afeClearToMarker()
	p.mode = imInTable
	return reprocess
}

func (p *parser) mInColumnGroup() bool {
	switch p.kind {
	case tokChars:
		if p.cclass == clsSpace {
			p.insertRun()
			return false
		}
	case tokComment:
		p.insertComment(-1)
		return false
	case tokPI:
		p.insertPI(-1)
		return false
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokStart:
		switch p.tag {
		case atom.Html:
			return p.mInBody()
		case atom.Col:
			p.insertHTML()
			p.pop()
			return false
		case atom.Template:
			return p.mInHead()
		}
	case tokEnd:
		switch p.tag {
		case atom.Colgroup:
			if !p.curIs(atom.Colgroup) {
				p.perr("unexpected-end-tag")
				return false
			}
			p.pop()
			p.mode = imInTable
			return false
		case atom.Col:
			p.perr("unexpected-end-tag")
			return false
		case atom.Template:
			return p.mInHead()
		}
	case tokEOF:
		return p.mInBody()
	}
	if !p.curIs(atom.Colgroup) {
		p.perr("unexpected-token")
		return false
	}
	p.pop()
	p.mode = imInTable
	return true
}

func (p *parser) clearToBodyContext() {
	for len(p.stack) > 0 {
		r := &p.doc.nodes[p.cur()]
		if r.ns == HTML && (r.name == atom.Tbody || r.name == atom.Tfoot || r.name == atom.Thead || r.name == atom.Template || r.name == atom.Html) {
			return
		}
		p.pop()
	}
}

func (p *parser) clearToRowContext() {
	for len(p.stack) > 0 {
		r := &p.doc.nodes[p.cur()]
		if r.ns == HTML && (r.name == atom.Tr || r.name == atom.Template || r.name == atom.Html) {
			return
		}
		p.pop()
	}
}

var setTableSection = mkset(atom.Tbody, atom.Tfoot, atom.Thead)

func (p *parser) mInTableBody() bool {
	switch p.kind {
	case tokStart:
		switch p.tag {
		case atom.Tr:
			p.clearToBodyContext()
			p.insertHTML()
			p.mode = imInRow
			return false
		case atom.Th, atom.Td:
			p.perr("unexpected-start-tag")
			p.clearToBodyContext()
			p.insertHTMLNamed(atom.Tr)
			p.mode = imInRow
			return true
		case atom.Caption, atom.Col, atom.Colgroup, atom.Tbody, atom.Tfoot, atom.Thead:
			return p.closeTableSection()
		}
	case tokEnd:
		switch p.tag {
		case atom.Tbody, atom.Tfoot, atom.Thead:
			if !p.inScope(p.tag, scopeTable) {
				p.perr("unexpected-end-tag")
				return false
			}
			p.clearToBodyContext()
			p.pop()
			p.mode = imInTable
			return false
		case atom.Table:
			return p.closeTableSection()
		case atom.Body, atom.Caption, atom.Col, atom.Colgroup, atom.Html, atom.Td, atom.Th, atom.Tr:
			p.perr("unexpected-end-tag")
			return false
		}
	}
	return p.mInTable()
}

func (p *parser) closeTableSection() bool {
	if !p.inScopeSet(setTableSection, scopeTable) {
		p.perr("unexpected-token")
		return false
	}
	p.clearToBodyContext()
	p.pop()
	p.mode = imInTable
	return true
}

func (p *parser) mInRow() bool {
	switch p.kind {
	case tokStart:
		switch p.tag {
		case atom.Th, atom.Td:
			p.clearToRowContext()
			p.insertHTML()
			p.mode = imInCell
			p.afeMarker()
			return false
		case atom.Caption, atom.Col, atom.Colgroup, atom.Tbody, atom.Tfoot, atom.Thead, atom.Tr:
			return p.closeRow()
		}
	case tokEnd:
		switch p.tag {
		case atom.Tr:
			if !p.inScope(atom.Tr, scopeTable) {
				p.perr("unexpected-end-tag")
				return false
			}
			p.clearToRowContext()
			p.pop()
			p.mode = imInTableBody
			return false
		case atom.Table:
			return p.closeRow()
		case atom.Tbody, atom.Tfoot, atom.Thead:
			if !p.inScope(p.tag, scopeTable) {
				p.perr("unexpected-end-tag")
				return false
			}
			return p.closeRow()
		case atom.Body, atom.Caption, atom.Col, atom.Colgroup, atom.Html, atom.Td, atom.Th:
			p.perr("unexpected-end-tag")
			return false
		}
	}
	return p.mInTable()
}

func (p *parser) closeRow() bool {
	if !p.inScope(atom.Tr, scopeTable) {
		p.perr("unexpected-token")
		return false
	}
	p.clearToRowContext()
	p.pop()
	p.mode = imInTableBody
	return true
}

var setCell = mkset(atom.Td, atom.Th)

func (p *parser) closeCell() {
	p.generateImplied(0)
	if r := &p.doc.nodes[p.cur()]; !(r.ns == HTML && (r.name == atom.Td || r.name == atom.Th)) {
		p.perr("unexpected-end-tag")
	}
	p.popUntilSet(setCell)
	p.afeClearToMarker()
	p.mode = imInRow
}

func (p *parser) mInCell() bool {
	switch p.kind {
	case tokEnd:
		switch p.tag {
		case atom.Td, atom.Th:
			if !p.inScope(p.tag, scopeTable) {
				p.perr("unexpected-end-tag")
				return false
			}
			p.generateImplied(0)
			if !p.curIs(p.tag) {
				p.perr("unexpected-end-tag")
			}
			p.popUntil(p.tag)
			p.afeClearToMarker()
			p.mode = imInRow
			return false
		case atom.Body, atom.Caption, atom.Col, atom.Colgroup, atom.Html:
			p.perr("unexpected-end-tag")
			return false
		case atom.Table, atom.Tbody, atom.Tfoot, atom.Thead, atom.Tr:
			if !p.inScope(p.tag, scopeTable) {
				p.perr("unexpected-end-tag")
				return false
			}
			p.closeCell()
			return true
		}
	case tokStart:
		switch p.tag {
		case atom.Caption, atom.Col, atom.Colgroup, atom.Tbody, atom.Td, atom.Tfoot, atom.Th, atom.Thead, atom.Tr:
			if !p.inScopeSet(setCell, scopeTable) {
				p.perr("unexpected-start-tag")
				return false
			}
			p.closeCell()
			return true
		}
	}
	return p.mInBody()
}

func (p *parser) mInTemplate() bool {
	switch p.kind {
	case tokChars, tokComment, tokPI, tokDoctype:
		return p.mInBody()
	case tokStart:
		switch p.tag {
		case atom.Base, atom.Basefont, atom.Bgsound, atom.Link, atom.Meta, atom.Noframes, atom.Script, atom.Style,
			atom.Template, atom.Title:
			return p.mInHead()
		case atom.Caption, atom.Colgroup, atom.Tbody, atom.Tfoot, atom.Thead:
			return p.switchTemplate(imInTable)
		case atom.Col:
			return p.switchTemplate(imInColumnGroup)
		case atom.Tr:
			return p.switchTemplate(imInTableBody)
		case atom.Td, atom.Th:
			return p.switchTemplate(imInRow)
		}
		return p.switchTemplate(imInBody)
	case tokEnd:
		if p.tag == atom.Template {
			return p.mInHead()
		}
		p.perr("unexpected-end-tag")
		return false
	}
	// end of file
	if !p.stackHasTemplate() {
		p.stopped = true
		return false
	}
	p.perr("unexpected-eof")
	p.popUntil(atom.Template)
	p.afeClearToMarker()
	p.tmplModes = p.tmplModes[:len(p.tmplModes)-1]
	p.resetMode()
	return true
}

func (p *parser) switchTemplate(m insMode) bool {
	p.tmplModes[len(p.tmplModes)-1] = m
	p.mode = m
	return true
}

// --- after body, frameset ---

func (p *parser) mAfterBody() bool {
	switch p.kind {
	case tokChars:
		if p.cclass == clsSpace {
			return p.mInBody()
		}
	case tokComment:
		p.insertComment(p.stack[0])
		return false
	case tokPI:
		p.insertPI(p.stack[0])
		return false
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokStart:
		if p.tag == atom.Html {
			return p.mInBody()
		}
	case tokEnd:
		if p.tag == atom.Html {
			if p.ctx >= 0 {
				p.perr("unexpected-end-tag")
				return false
			}
			// The element stays open until the end of the input, but the end
			// tag is its end tag: record where it is.
			if r := &p.doc.nodes[p.stack[0]]; r.end < 0 && r.start >= 0 {
				r.closeStart, r.end = int32(p.tok.start), int32(p.tok.end)
				r.flags |= flagHasEndTag
			}
			p.mode = imAfterAfterBody
			return false
		}
	case tokEOF:
		p.stopped = true
		return false
	}
	p.perr("unexpected-token")
	p.mode = imInBody
	return true
}

func (p *parser) mInFrameset() bool {
	switch p.kind {
	case tokChars:
		if p.cclass == clsSpace {
			p.insertRun()
			return false
		}
	case tokComment:
		p.insertComment(-1)
		return false
	case tokPI:
		p.insertPI(-1)
		return false
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokStart:
		switch p.tag {
		case atom.Html:
			return p.mInBody()
		case atom.Frameset:
			p.insertHTML()
			return false
		case atom.Frame:
			p.insertHTML()
			p.pop()
			return false
		case atom.Noframes:
			return p.mInHead()
		}
	case tokEnd:
		if p.tag == atom.Frameset {
			if len(p.stack) == 1 {
				p.perr("unexpected-end-tag")
				return false
			}
			p.pop()
			if p.ctx < 0 && !p.curIs(atom.Frameset) {
				p.mode = imAfterFrameset
			}
			return false
		}
	case tokEOF:
		if len(p.stack) != 1 {
			p.perr("unexpected-eof")
		}
		p.stopped = true
		return false
	}
	p.perr("unexpected-token")
	return false
}

func (p *parser) mAfterFrameset() bool {
	switch p.kind {
	case tokChars:
		if p.cclass == clsSpace {
			p.insertRun()
			return false
		}
	case tokComment:
		p.insertComment(-1)
		return false
	case tokPI:
		p.insertPI(-1)
		return false
	case tokDoctype:
		p.perr("unexpected-doctype")
		return false
	case tokStart:
		switch p.tag {
		case atom.Html:
			return p.mInBody()
		case atom.Noframes:
			return p.mInHead()
		}
	case tokEnd:
		if p.tag == atom.Html {
			p.mode = imAfterAfterFrameset
			return false
		}
	case tokEOF:
		p.stopped = true
		return false
	}
	p.perr("unexpected-token")
	return false
}

func (p *parser) mAfterAfterBody() bool {
	switch p.kind {
	case tokComment:
		p.insertComment(0)
		return false
	case tokPI:
		p.insertPI(0)
		return false
	case tokDoctype:
		return p.mInBody()
	case tokChars:
		if p.cclass == clsSpace {
			return p.mInBody()
		}
	case tokStart:
		if p.tag == atom.Html {
			return p.mInBody()
		}
	case tokEOF:
		p.stopped = true
		return false
	}
	p.perr("unexpected-token")
	p.mode = imInBody
	return true
}

func (p *parser) mAfterAfterFrameset() bool {
	switch p.kind {
	case tokComment:
		p.insertComment(0)
		return false
	case tokPI:
		p.insertPI(0)
		return false
	case tokDoctype:
		return p.mInBody()
	case tokChars:
		if p.cclass == clsSpace {
			return p.mInBody()
		}
	case tokStart:
		switch p.tag {
		case atom.Html:
			return p.mInBody()
		case atom.Noframes:
			return p.mInHead()
		}
	case tokEOF:
		p.stopped = true
		return false
	}
	p.perr("unexpected-token")
	return false
}
