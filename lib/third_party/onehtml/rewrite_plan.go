package onehtml

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/encoding"
)

// Planning of the splices of one document edit: which bytes of the original
// change, and what the same edit does to the expected tree.

type planner struct {
	d     *Document
	st    localStyle
	haveS bool
	enc   encoding.Encoding
}

func (p *planner) style() *localStyle {
	if !p.haveS {
		p.st, p.haveS = p.d.inferStyle(), true
	}
	return &p.st
}

// plan is the result of planning one edit.
type plan struct {
	splices []splice
	wedits  []Edit // what makes the expected tree; nil means the edit itself
	home    int32  // element whose children a fallback rewrites, -1 if none
	widen   bool   // the edit cannot be spliced finely at all
	fail    *editFail
}

func (p *planner) writer() *markupWriter {
	return &markupWriter{st: *p.style(), enc: p.enc}
}

func (p *planner) hasTag(r *node) bool {
	return r.kind == ElementNode && r.start >= 0 && r.openEnd > r.start && r.flags&flagSynthetic == 0
}

func (p *planner) hasSource(r *node) bool { return r.start >= 0 && r.end >= r.start }

// childrenEnd is where an element's content ends in the source: at its end tag,
// or where parsing closed it.
func childrenEnd(r *node) int32 {
	if r.closeStart >= 0 {
		return r.closeStart
	}
	return r.end
}

// lineIndentBefore returns the indentation of the line pos is on when only
// spaces and tabs lie between the line's start and pos.
func (p *planner) lineIndentBefore(pos int32) (string, bool) {
	t := p.d.text
	i := int(pos)
	for i > 0 && (t[i-1] == ' ' || t[i-1] == '\t') {
		i--
	}
	if i == 0 || t[i-1] == '\n' || t[i-1] == '\r' {
		return string(t[i:pos]), i > 0
	}
	return "", false
}

// newlineAfter reports whether only spaces and tabs separate pos from a line
// break.
func (p *planner) newlineAfter(pos int32) bool {
	t := p.d.text
	i := int(pos)
	for i < len(t) && (t[i] == ' ' || t[i] == '\t') {
		i++
	}
	return i < len(t) && (t[i] == '\n' || t[i] == '\r')
}

func (p *planner) isWSText(id int32) bool {
	r := &p.d.nodes[id]
	return r.kind == TextNode && isAllASCIISpace(p.d.strBytes(r.data))
}

// parseMarkup parses html in the context of container and writes each
// top-level node in the local style.
func (p *planner) pieces(container int32, html string) (frag *Document, pieces []string, f *editFail) {
	ctx, ok := fragmentContext(p.d, container)
	if !ok {
		return nil, nil, invalidf("markup cannot be inserted directly into a document")
	}
	frag, err := ParseFragmentBytes([]byte(html), ctx, WithScripting(p.d.scripting), WithDeclarativeShadowRoots(false))
	if err != nil {
		return nil, nil, &editFail{EditFailed, "markup rejected: " + err.Error()}
	}
	for c := frag.nodes[0].first; c >= 0; c = frag.nodes[c].next {
		w := p.writer()
		w.src = frag
		w.node(c)
		if w.err != nil {
			return nil, nil, w.err
		}
		pieces = append(pieces, string(w.out))
	}
	return frag, pieces, nil
}

func (p *planner) encodable(s string) bool {
	_, ok := encodeText(p.enc, []byte(s))
	return ok
}

// planNode plans an edit of a document node.
func (p *planner) planNode(e *Edit) plan {
	d := p.d
	if e.target.doc != d {
		return plan{fail: invalidf("the target belongs to another document"), home: -1}
	}
	id := e.target.id
	r := &d.nodes[id]
	pl := plan{home: -1}
	parent := r.parent
	// The contents of a selectedcontent element are a clone the parser
	// keeps in step with the selected option; an edit of them would be
	// undone by the next update, so the edit goes to the option instead.
	if p.inSelectedContent(id, e.op) {
		pl.fail = invalidf("the target is a synthesized copy inside selectedcontent; edit the selected option instead")
		return pl
	}
	switch e.op {
	case opSetAttribute, opRemoveAttribute, opSetStyle, opRemoveStyle:
		pl.home = parent
		if r.kind != ElementNode {
			pl.fail = invalidf("the target is not an element")
		}
		return pl // attribute splices come from the final tree
	case opReplaceText:
		return p.planReplaceText(e, id)
	case opInsertBefore, opInsertAfter, opReplace, opRemove, opWrap, opUnwrap:
		pl.home = parent
		if parent < 0 {
			pl.fail = invalidf("the target has no parent")
			return pl
		}
	case opPrepend, opAppend:
		pl.home = id
	}
	switch e.op {
	case opRemove:
		if !p.hasSource(r) {
			pl.widen = true
			return pl
		}
		pl.splices = []splice{{start: int(r.start), end: int(r.end)}}
	case opUnwrap:
		if r.kind != ElementNode {
			pl.fail = invalidf("unwrap needs an element")
			return pl
		}
		if r.ns == HTML && r.name == atom.Template {
			pl.fail = invalidf("a template cannot be unwrapped")
			return pl
		}
		if d.nodes[parent].kind == DocumentNode {
			pl.fail = invalidf("an element directly under the document cannot be unwrapped")
			return pl
		}
		if !p.hasTag(r) {
			pl.widen = true
			return pl
		}
		pl.splices = []splice{{start: int(r.start), end: int(r.openEnd)}}
		if r.closeStart >= 0 && r.end > r.closeStart {
			pl.splices = append(pl.splices, splice{start: int(r.closeStart), end: int(r.end)})
		}
	case opReplace:
		_, pieces, f := p.pieces(parent, e.text)
		if f != nil {
			pl.fail = f
			return pl
		}
		if !p.hasSource(r) {
			pl.widen = true
			return pl
		}
		pl.splices = []splice{{start: int(r.start), end: int(r.end), text: strings.Join(pieces, "")}}
	case opInsertBefore, opInsertAfter:
		p.planSiblingInsert(e, &pl, id)
	case opPrepend, opAppend:
		p.planChildInsert(e, &pl, id)
	case opWrap:
		p.planWrap(e, &pl, id)
	}
	if pl.fail == nil && !pl.widen {
		for _, s := range pl.splices {
			if !p.encodable(s.text) {
				pl.fail = invalidf("the markup cannot be written in the document's encoding")
				break
			}
		}
	}
	return pl
}

func (p *planner) planSiblingInsert(e *Edit, pl *plan, id int32) {
	d := p.d
	r := &d.nodes[id]
	parent := d.nodes[id].parent
	if d.nodes[parent].kind == DocumentNode {
		pl.fail = invalidf("markup cannot be inserted next to a document's own children")
		return
	}
	_, pieces, f := p.pieces(parent, e.text)
	if f != nil {
		pl.fail = f
		return
	}
	if !p.hasSource(r) {
		pl.widen = true
		return
	}
	nl := p.style().nl
	before := e.op == opInsertBefore
	pos := r.start
	if !before {
		pos = r.end
	}
	if indent, ok := p.lineIndentBefore(r.start); ok && p.newlineAfter(r.end) {
		var kept []string
		for _, s := range pieces {
			if strings.TrimLeft(s, " \t\r\n\f") != "" {
				kept = append(kept, s)
			}
		}
		if len(kept) > 0 {
			var m strings.Builder
			for _, s := range kept {
				if before {
					m.WriteString(s + nl + indent)
				} else {
					m.WriteString(nl + indent + s)
				}
			}
			pl.splices = []splice{{start: int(pos), end: int(pos), text: m.String()}}
			if before {
				pl.wedits = []Edit{InsertHTMLBefore(e.target, m.String())}
			} else {
				pl.wedits = []Edit{InsertHTMLAfter(e.target, m.String())}
			}
			return
		}
	}
	pl.splices = []splice{{start: int(pos), end: int(pos), text: strings.Join(pieces, "")}}
}

func (p *planner) planChildInsert(e *Edit, pl *plan, id int32) {
	d := p.d
	r := &d.nodes[id]
	if r.kind != ElementNode {
		pl.fail = invalidf("the target is not an element")
		return
	}
	if r.ns == HTML && serializesAsVoid(r.name) {
		pl.fail = invalidf("a void element has no content")
		return
	}
	c := content(d, id)
	_, pieces, f := p.pieces(c, e.text)
	if f != nil {
		pl.fail = f
		return
	}
	if !p.hasTag(r) || (e.op == opAppend && childrenEnd(r) < 0) {
		pl.widen = true
		return
	}
	nl := p.style().nl
	// Line mode: the neighbouring child sits on its own line.
	var first, last int32 = -1, -1
	for ch := d.nodes[c].first; ch >= 0; ch = d.nodes[ch].next {
		if p.isWSText(ch) {
			continue
		}
		if first < 0 {
			first = ch
		}
		last = ch
	}
	if first >= 0 && !(r.ns == HTML && (r.name == atom.Pre || r.name == atom.Listing || r.name == atom.Textarea)) {
		// (White space is content in pre, listing and textarea: no line mode.)
		ref := first
		if e.op == opAppend {
			ref = last
		}
		rr := &d.nodes[ref]
		if p.hasSource(rr) {
			if indent, ok := p.lineIndentBefore(rr.start); ok && (e.op == opPrepend || p.newlineAfter(rr.end)) {
				var kept []string
				for _, s := range pieces {
					if strings.TrimLeft(s, " \t\r\n\f") != "" {
						kept = append(kept, s)
					}
				}
				if len(kept) > 0 {
					var m strings.Builder
					for _, s := range kept {
						if e.op == opPrepend {
							m.WriteString(s + nl + indent)
						} else {
							m.WriteString(nl + indent + s)
						}
					}
					at := rr.start
					wn := Node{d, ref}
					if e.op == opAppend {
						at = rr.end
						pl.wedits = []Edit{InsertHTMLAfter(wn, m.String())}
					} else {
						pl.wedits = []Edit{InsertHTMLBefore(wn, m.String())}
					}
					pl.splices = []splice{{start: int(at), end: int(at), text: m.String()}}
					return
				}
			}
		}
	}
	at := r.openEnd
	if e.op == opAppend {
		at = childrenEnd(r)
	} else if r.ns == HTML && (r.name == atom.Pre || r.name == atom.Listing || r.name == atom.Textarea) {
		// "Tree construction": a line feed right after the start tag of pre,
		// listing or textarea is dropped by the parser. Keep it first, so it is
		// still dropped and the new content does not inherit it.
		t := d.text
		if i := int(at); i < len(t) && t[i] == '\r' {
			at++
			if i+1 < len(t) && t[i+1] == '\n' {
				at++
			}
		} else if i < len(t) && t[i] == '\n' {
			at++
		}
	}
	pl.splices = []splice{{start: int(at), end: int(at), text: strings.Join(pieces, "")}}
}

func (p *planner) planWrap(e *Edit, pl *plan, id int32) {
	d := p.d
	parent := d.nodes[id].parent
	if d.nodes[parent].kind == DocumentNode {
		pl.fail = invalidf("a document's own children cannot be wrapped")
		return
	}
	if e.count < 1 {
		pl.fail = invalidf("count must be at least 1")
		return
	}
	last := id
	for k := 1; k < e.count; k++ {
		last = d.nodes[last].next
		if last < 0 {
			pl.fail = invalidf("there are not that many siblings to wrap")
			return
		}
	}
	frag, _, f := p.pieces(parent, e.text)
	if f != nil {
		pl.fail = f
		return
	}
	wrapper := int32(-1)
	for c := frag.nodes[0].first; c >= 0; c = frag.nodes[c].next {
		switch {
		case frag.nodes[c].kind == ElementNode && wrapper < 0:
			wrapper = c
		case frag.nodes[c].kind == TextNode && isAllASCIISpace(frag.strBytes(frag.nodes[c].data)):
		default:
			pl.fail = invalidf("the wrapper markup must be exactly one element")
			return
		}
	}
	if wrapper < 0 {
		pl.fail = invalidf("the wrapper markup must be exactly one element")
		return
	}
	wr := &frag.nodes[wrapper]
	if wr.ns == HTML && serializesAsVoid(wr.name) {
		pl.fail = invalidf("a void element cannot wrap content")
		return
	}
	if !p.hasSource(&d.nodes[id]) || !p.hasSource(&d.nodes[last]) {
		pl.widen = true
		return
	}
	w := p.writer()
	w.src = frag
	w.startTag(wr)
	// Content that the wrapper has of its own goes before what it wraps.
	for ch := frag.nodes[content(frag, wrapper)].first; ch >= 0; ch = frag.nodes[ch].next {
		w.node(ch)
	}
	startPart := string(w.out)
	w.out = w.out[:0]
	w.endTag(wr)
	if w.err != nil {
		pl.fail = w.err
		return
	}
	pl.splices = []splice{
		{start: int(d.nodes[id].start), end: int(d.nodes[id].start), text: startPart},
		{start: int(d.nodes[last].end), end: int(d.nodes[last].end), text: string(w.out), prio: prioAfterRule},
	}
}

func (p *planner) planReplaceText(e *Edit, id int32) plan {
	d := p.d
	r := &d.nodes[id]
	pl := plan{home: r.parent}
	if strings.ContainsRune(e.text, 0) {
		pl.fail = invalidf("NUL cannot be written")
		return pl
	}
	switch r.kind {
	case TextNode:
		if !p.hasSource(r) {
			pl.widen = true
			return pl
		}
		parent := &d.nodes[r.parent]
		w := p.writer()
		if parent.kind == ElementNode && parent.ns == HTML && r.prev < 0 && e.text != "" && e.text[0] == '\n' {
			switch parent.name {
			case atom.Pre, atom.Listing, atom.Textarea:
				w.out = append(w.out, '\n')
			}
		}
		w.text(e.text, false, 0, rawParentName(parent, d.scripting))
		if w.err != nil {
			pl.fail = w.err
			return pl
		}
		pl.splices = []splice{{start: int(r.start), end: int(r.end), text: string(w.out)}}
	case CommentNode:
		if !p.hasSource(r) {
			pl.widen = true
			return pl
		}
		pl.splices = []splice{{start: int(r.start), end: int(r.end), text: "<!--" + e.text + "-->"}}
	case ElementNode:
		pl.home = id
		if r.ns == HTML && serializesAsVoid(r.name) {
			pl.fail = invalidf("a void element has no content")
			return pl
		}
		c := content(d, id)
		if d.nodes[c].first < 0 && e.text == "" {
			return pl
		}
		if !p.hasTag(r) || childrenEnd(r) < 0 {
			pl.widen = true
			return pl
		}
		w := p.writer()
		if r.ns == HTML && e.text != "" && e.text[0] == '\n' {
			switch r.name {
			case atom.Pre, atom.Listing, atom.Textarea:
				w.out = append(w.out, '\n')
			}
		}
		w.text(e.text, false, 0, rawParentName(r, d.scripting))
		if w.err != nil {
			pl.fail = w.err
			return pl
		}
		pl.splices = []splice{{start: int(r.openEnd), end: int(childrenEnd(r)), text: string(w.out)}}
	default:
		pl.fail = invalidf("the target is not a text node or element")
		return pl
	}
	if pl.fail == nil && len(pl.splices) > 0 && !p.encodable(pl.splices[0].text) {
		pl.fail = invalidf("the text cannot be written in the document's encoding")
	}
	return pl
}

// attrSplices returns the splices that turn the start tag of element id in the
// base document into the one the expected tree has. ok is false when the tag
// has no source to splice.
func (p *planner) attrSplices(w *Document, id int32) (sp []splice, ok bool, f *editFail) {
	d := p.d
	br, wr := &d.nodes[id], &w.nodes[id]
	if !p.hasTag(br) {
		return nil, false, nil
	}
	st := p.style()
	type baseAttr struct {
		rec  *attrRec
		kept bool
	}
	var base []baseAttr
	for i := int32(0); i < int32(br.nattr); i++ {
		base = append(base, baseAttr{rec: &d.attrs[br.attr+i]})
	}
	byStart := func(start int32) *baseAttr {
		for i := range base {
			if base[i].rec.start == start {
				return &base[i]
			}
		}
		return nil
	}
	var added strings.Builder
	for i := int32(0); i < int32(wr.nattr); i++ {
		a := &w.attrs[wr.attr+i]
		if a.start >= 0 {
			b := byStart(a.start)
			if b == nil {
				return nil, false, nil
			}
			b.kept = true
			if a.quote&attrEdited == 0 {
				continue
			}
			s, f := p.valueSplice(b.rec, w.str(a.value))
			if f != nil {
				return nil, false, f
			}
			sp = append(sp, s)
			continue
		}
		// a new attribute, written in the local style
		name := w.atomString(a.name)
		switch a.ns {
		case XML:
			name = "xml:" + name
		case XMLNS:
			if name != "xmlns" {
				name = "xmlns:" + name
			}
		case XLink:
			name = "xlink:" + name
		}
		if wr.ns == HTML && st.upperAttr {
			name = upperASCII(name)
		}
		mw := p.writer()
		mw.out = append(mw.out, ' ')
		mw.out = append(mw.out, name...)
		if a.hasVal {
			mw.out = append(mw.out, '=', st.quote)
			mw.text(w.str(a.value), true, st.quote, false)
			mw.out = append(mw.out, st.quote)
		}
		if mw.err != nil {
			return nil, false, mw.err
		}
		added.Write(mw.out)
	}
	// removed attributes take the white space before them
	t := d.text
	var after int32 = -1
	for i := range base {
		b := base[i].rec
		if b.end > after {
			after = b.end
		}
		if base[i].kept {
			continue
		}
		s := b.start
		for s > br.start && isASCIIWS(t[s-1]) {
			s--
		}
		sp = append(sp, splice{start: int(s), end: int(b.end)})
	}
	if added.Len() > 0 {
		pos := after
		if pos < 0 {
			pos = br.start + 1
			for pos < br.openEnd && !isASCIIWS(t[pos]) && t[pos] != '/' && t[pos] != '>' {
				pos++
			}
		}
		sp = append(sp, splice{start: int(pos), end: int(pos), text: added.String(), prio: prioAfterRule})
	}
	for _, s := range sp {
		if !p.encodable(s.text) {
			return nil, false, invalidf("the attribute cannot be written in the document's encoding")
		}
	}
	return sp, true, nil
}

// valueSplice writes a new value for an attribute that has source: inside its
// quotes when it has them, in the same bare form when that is safe, else in
// quotes of the local style; a bare name gets a value.
func (p *planner) valueSplice(b *attrRec, v string) (splice, *editFail) {
	st := p.style()
	w := p.writer()
	q := b.quote &^ attrEdited
	switch {
	case !b.hasVal:
		w.out = append(w.out, '=', st.quote)
		w.text(v, true, st.quote, false)
		w.out = append(w.out, st.quote)
		return splice{start: int(b.end), end: int(b.end), text: string(w.out)}, w.err
	case q != 0:
		w.text(v, true, q, false)
		return splice{start: int(b.vstart), end: int(b.vend), text: string(w.out)}, w.err
	}
	if bareSafe(v) && p.encodable(v) {
		w.out = append(w.out, v...)
	} else {
		w.out = append(w.out, st.quote)
		w.text(v, true, st.quote, false)
		w.out = append(w.out, st.quote)
	}
	return splice{start: int(b.vstart), end: int(b.vend), text: string(w.out)}, w.err
}

// bareSafe reports whether v can be written as an unquoted attribute value.
func bareSafe(v string) bool {
	if v == "" || v[len(v)-1] == '/' {
		return false
	}
	for i := 0; i < len(v); i++ {
		switch c := v[i]; {
		case c <= ' ', c == '"', c == '\'', c == '=', c == '<', c == '>', c == '`', c == '&', c >= 0x80:
			return false
		}
	}
	return true
}

// inSelectedContent reports whether an edit changes what a selectedcontent
// element holds: its target lies inside one, or is one and the edit rewrites
// its children.
func (p *planner) inSelectedContent(id int32, op editOp) bool {
	d := p.d
	isSC := func(x int32) bool { return d.isHTMLEl(x, atom.Selectedcontent) }
	for a := d.nodes[id].parent; a >= 0; a = d.nodes[a].parent {
		if isSC(a) {
			return true
		}
	}
	if !isSC(id) {
		return false
	}
	switch op {
	case opReplaceText, opPrepend, opAppend, opUnwrap:
		return true
	}
	return false
}
