package onehtml

import (
	"fmt"
	u8 "unicode/utf8"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/encoding"
)

// localStyle is how a document writes markup, inferred from a bounded sample
// of its elements, so that inserted markup looks like what is already there.
type localStyle struct {
	quote     byte // '"' or '\''
	upperTag  bool
	upperAttr bool
	voidForm  int // 0 "<br>", 1 "<br/>", 2 "<br />"
	nl        string
}

const styleSample = 5000

func (d *Document) inferStyle() localStyle {
	st := localStyle{quote: '"', nl: "\n"}
	var single, double, upperT, lowerT, upperA, lowerA int
	var forms [3]int
	seen := 0
	for n := range d.Nodes() {
		if n.Kind() != ElementNode {
			continue
		}
		if seen++; seen > styleSample {
			break
		}
		r := n.rec()
		if r.start < 0 || r.openEnd <= r.start || r.flags&flagSynthetic != 0 {
			continue
		}
		tag := d.text[r.start:r.openEnd]
		// the raw name
		i := 1
		for i < len(tag) && !isASCIIWS(tag[i]) && tag[i] != '/' && tag[i] != '>' {
			i++
		}
		switch caseOf(tag[1:i]) {
		case 1:
			upperT++
		case -1:
			lowerT++
		}
		for a := range n.Attrs() {
			ar := a.rec()
			if ar.start < 0 || ar.end <= ar.start {
				continue
			}
			raw := d.text[ar.start:ar.end]
			j := 0
			for j < len(raw) && raw[j] != '=' && !isASCIIWS(raw[j]) {
				j++
			}
			switch caseOf(raw[:j]) {
			case 1:
				upperA++
			case -1:
				lowerA++
			}
			switch ar.quote &^ attrEdited {
			case '\'':
				single++
			case '"':
				double++
			}
		}
		if r.ns == HTML && serializesAsVoid(r.name) {
			switch {
			case len(tag) >= 3 && tag[len(tag)-2] == '/' && isASCIIWS(tag[len(tag)-3]):
				forms[2]++
			case len(tag) >= 2 && tag[len(tag)-2] == '/':
				forms[1]++
			default:
				forms[0]++
			}
		}
	}
	if single > double {
		st.quote = '\''
	}
	st.upperTag = upperT > lowerT
	st.upperAttr = upperA > lowerA
	switch {
	case forms[2] > forms[0] && forms[2] >= forms[1]:
		st.voidForm = 2
	case forms[1] > forms[0]:
		st.voidForm = 1
	}
	st.nl = detectNewline(d.text)
	return st
}

// caseOf reports 1 for a name with letters that are all upper case, -1 when it
// has a lower-case letter, 0 for no letters.
func caseOf(b []byte) int {
	up, low := false, false
	for _, c := range b {
		switch {
		case c >= 'A' && c <= 'Z':
			up = true
		case c >= 'a' && c <= 'z':
			low = true
		}
	}
	switch {
	case low:
		return -1
	case up:
		return 1
	}
	return 0
}

func detectNewline(t []byte) string {
	crlf, lf := 0, 0
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case '\r':
			if i+1 < len(t) && t[i+1] == '\n' {
				crlf++
				i++
			}
		case '\n':
			lf++
		}
	}
	if crlf > lf {
		return "\r\n"
	}
	return "\n"
}

// markupWriter serializes nodes of a parsed fragment in the document's local
// style and in its encoding.
type markupWriter struct {
	src *Document
	st  localStyle
	enc encoding.Encoding
	out []byte
	err *editFail
}

func (w *markupWriter) fail(format string, args ...any) {
	if w.err == nil {
		w.err = invalidf(fmt.Sprintf(format, args...))
	}
}

// canEncode reports whether the encoding can write r directly.
func canEncode(enc encoding.Encoding, r rune) bool {
	if r < 0x80 && enc != encoding.Utf16le && enc != encoding.Utf16be {
		return true
	}
	_, ok := enc.AppendRune(nil, r)
	return ok
}

// text appends s as character data (or attribute data), using references for
// what must be escaped and for what the encoding cannot write. In raw text
// there are no references, so such a character is an error.
func (w *markupWriter) text(s string, attr bool, quote byte, raw bool) {
	for i := 0; i < len(s); {
		r, n := u8.DecodeRuneInString(s[i:])
		if r == u8.RuneError && n <= 1 {
			r = 0xFFFD
		}
		i += n
		if r == 0 {
			w.fail("NUL cannot be written")
			return
		}
		if raw {
			if !canEncode(w.enc, r) {
				w.fail("U+%04X cannot be written in %s inside raw text", r, w.enc.Name())
				return
			}
			w.out = u8.AppendRune(w.out, r)
			continue
		}
		switch {
		case r == '&':
			w.out = append(w.out, "&amp;"...)
		case r == 0xA0:
			w.out = append(w.out, "&nbsp;"...)
		case r == '\r':
			w.out = append(w.out, "&#13;"...)
		case !attr && r == '<':
			w.out = append(w.out, "&lt;"...)
		case !attr && r == '>':
			w.out = append(w.out, "&gt;"...)
		case attr && r == rune(quote) && quote == '"':
			w.out = append(w.out, "&quot;"...)
		case attr && r == rune(quote) && quote == '\'':
			w.out = append(w.out, "&#39;"...)
		case !canEncode(w.enc, r):
			w.out = append(w.out, fmt.Sprintf("&#x%X;", r)...)
		default:
			w.out = u8.AppendRune(w.out, r)
		}
	}
}

func upperASCII(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'a' && c <= 'z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'a' && b[j] <= 'z' {
					b[j] -= 32
				}
			}
			return string(b)
		}
	}
	return s
}

func (w *markupWriter) tagName(r *node) string {
	n := w.src.atomString(r.name)
	if r.ns == HTML && w.st.upperTag {
		return upperASCII(n)
	}
	return n
}

func (w *markupWriter) attrName(r *node, a *attrRec) string {
	n := w.src.atomString(a.name)
	switch a.ns {
	case XML:
		n = "xml:" + n
	case XMLNS:
		if n != "xmlns" {
			n = "xmlns:" + n
		}
	case XLink:
		n = "xlink:" + n
	}
	if r.ns == HTML && w.st.upperAttr {
		return upperASCII(n)
	}
	return n
}

// rawParent reports whether text inside the element is written without
// references.
func rawParentName(r *node, scripting bool) bool {
	if r.kind != ElementNode || r.ns != HTML {
		return false
	}
	switch r.name {
	case atom.Style, atom.Script, atom.Xmp, atom.Iframe, atom.Noembed, atom.Noframes, atom.Plaintext:
		return true
	case atom.Noscript:
		return scripting
	}
	return false
}

// startTag appends the start tag of element r.
func (w *markupWriter) startTag(r *node) {
	w.out = append(w.out, '<')
	w.out = append(w.out, w.tagName(r)...)
	for i := int32(0); i < int32(r.nattr); i++ {
		a := &w.src.attrs[r.attr+i]
		w.out = append(w.out, ' ')
		w.out = append(w.out, w.attrName(r, a)...)
		if a.hasVal {
			q := w.st.quote
			w.out = append(w.out, '=', q)
			w.text(w.src.str(a.value), true, q, false)
			w.out = append(w.out, q)
		}
	}
	switch {
	case r.ns == HTML && serializesAsVoid(r.name):
		w.out = append(w.out, [...]string{">", "/>", " />"}[w.st.voidForm]...)
	case r.ns != HTML && r.flags&flagSelfClosing != 0:
		w.out = append(w.out, [...]string{"/>", "/>", " />"}[w.st.voidForm]...)
	default:
		w.out = append(w.out, '>')
	}
}

func (w *markupWriter) endTag(r *node) {
	if r.ns == HTML && serializesAsVoid(r.name) || r.ns != HTML && r.flags&flagSelfClosing != 0 && r.first < 0 {
		return
	}
	w.out = append(w.out, '<', '/')
	w.out = append(w.out, w.tagName(r)...)
	w.out = append(w.out, '>')
}

// node appends the node at id and everything below it. leadingLF says the
// node is the first child of a pre, listing or textarea: a text starting with a
// line feed gets an extra one, which the parser drops.
func (w *markupWriter) node(id int32) {
	d := w.src
	type frame struct {
		id   int32
		next int32 // next child to write
		kids bool
	}
	var stack []frame
	write := func(id int32, parent *node, first bool) {
		r := &d.nodes[id]
		switch r.kind {
		case ElementNode:
			w.startTag(r)
			if r.ns == HTML && serializesAsVoid(r.name) {
				return
			}
			c := content(d, id)
			stack = append(stack, frame{id: id, next: d.nodes[c].first, kids: true})
		case TextNode:
			s := d.str(r.data)
			if parent != nil && parent.kind == ElementNode && parent.ns == HTML && first {
				switch parent.name {
				case atom.Pre, atom.Listing, atom.Textarea:
					if len(s) > 0 && s[0] == '\n' {
						w.out = append(w.out, '\n')
					}
				}
			}
			w.text(s, false, 0, parent != nil && rawParentName(parent, d.scripting))
		case CommentNode:
			w.out = append(w.out, "<!--"...)
			w.out = append(w.out, d.strBytes(r.data)...)
			w.out = append(w.out, "-->"...)
		case ProcessingInstructionNode:
			w.out = append(w.out, "<?"...)
			w.out = append(w.out, d.atomString(r.name)...)
			w.out = append(w.out, ' ')
			w.out = append(w.out, d.strBytes(r.data)...)
			w.out = append(w.out, "?>"...)
		}
	}
	var parent *node
	if p := d.nodes[id].parent; p >= 0 {
		parent = &d.nodes[p]
	}
	write(id, parent, d.nodes[id].prev < 0)
	for len(stack) > 0 && w.err == nil {
		top := &stack[len(stack)-1]
		if top.next < 0 {
			w.endTag(&d.nodes[top.id])
			stack = stack[:len(stack)-1]
			continue
		}
		c := top.next
		top.next = d.nodes[c].next
		write(c, &d.nodes[top.id], d.nodes[c].prev < 0)
	}
}

// encode converts UTF-8 text to the document's encoding. Text from the writer
// has references for what the encoding cannot write; what is left (names a
// caller supplied) is an error.
func encodeText(enc encoding.Encoding, s []byte) ([]byte, bool) {
	if enc == encoding.Utf8 {
		return s, true
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		r, n := u8.DecodeRune(s[i:])
		i += n
		var ok bool
		if out, ok = enc.AppendRune(out, r); !ok {
			return nil, false
		}
	}
	return out, true
}
