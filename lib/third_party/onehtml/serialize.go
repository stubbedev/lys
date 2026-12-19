package onehtml

import (
	"io"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
)

// OuterHTML returns the HTML serialization of n itself and everything below
// it, by the standard's HTML fragment serialization algorithm. A document or
// fragment node has no tag of its own, so its outer and inner HTML agree.
// A template element's contents are serialized in place of its children.
func (n Node) OuterHTML() string { return string(n.AppendOuterHTML(nil)) }

// InnerHTML returns the HTML serialization of the children of n (of the
// contents, for a template element). It is "" for a void element and for
// nodes that have no children.
func (n Node) InnerHTML() string { return string(n.AppendInnerHTML(nil)) }

// AppendOuterHTML appends the serialization [Node.OuterHTML] returns to dst.
func (n Node) AppendOuterHTML(dst []byte) []byte {
	if n.doc == nil {
		return dst
	}
	s := serializer{doc: n.doc, out: dst}
	s.run(n.id, true)
	return s.out
}

// AppendInnerHTML appends the serialization [Node.InnerHTML] returns to dst.
func (n Node) AppendInnerHTML(dst []byte) []byte {
	if n.doc == nil {
		return dst
	}
	s := serializer{doc: n.doc, out: dst}
	s.run(n.id, false)
	return s.out
}

// WriteHTML writes the outer HTML of n to w. It returns the first error w
// reports.
func (n Node) WriteHTML(w io.Writer) error {
	_, err := w.Write(n.AppendOuterHTML(nil))
	return err
}

type serializer struct {
	doc *Document
	out []byte
	// closers holds the elements whose end tag is still to be written. An
	// explicit stack keeps the depth of the tree from becoming recursion.
	closers []int32
}

// serializesAsVoid reports whether an element gets no end tag and no
// content: the void elements plus basefont, bgsound, frame, keygen and param
// (13.3).
func serializesAsVoid(a atom.Atom) bool {
	switch a {
	case atom.Area, atom.Base, atom.Basefont, atom.Bgsound, atom.Br, atom.Col, atom.Embed,
		atom.Frame, atom.Hr, atom.Img, atom.Input, atom.Keygen, atom.Link, atom.Meta,
		atom.Param, atom.Source, atom.Track, atom.Wbr:
		return true
	}
	return false
}

// rawTextParent reports whether text directly inside the element is written
// without escaping (13.3, text nodes).
func (s *serializer) rawTextParent(r *node) bool {
	if r.ns != HTML {
		return false
	}
	switch r.name {
	case atom.Style, atom.Script, atom.Xmp, atom.Iframe, atom.Noembed, atom.Noframes, atom.Plaintext:
		return true
	case atom.Noscript:
		return s.doc.scripting
	}
	return false
}

// contentOf returns the node whose children are the content of id: the
// template contents for a template element, else id itself.
func (s *serializer) contentOf(id int32) int32 {
	r := &s.doc.nodes[id]
	if r.kind == ElementNode && r.ns == HTML && r.name == atom.Template && r.aux > 0 {
		return r.aux
	}
	return id
}

func (s *serializer) run(root int32, outer bool) {
	d := s.doc
	rr := &d.nodes[root]
	if !outer {
		if rr.kind == ElementNode && rr.ns == HTML && serializesAsVoid(rr.name) {
			return
		}
		s.children(root)
		return
	}
	switch rr.kind {
	case DocumentNode, FragmentNode:
		s.children(root)
	default:
		if s.emit(root) {
			s.children(root)
			s.endTag(root)
		}
	}
}

// children serializes the children of parent (after template substitution).
func (s *serializer) children(parent int32) {
	d := s.doc
	base := len(s.closers)
	first := d.nodes[s.contentOf(parent)].first
	s.walk(first, base)
}

// walk serializes the siblings starting at first and everything below them,
// returning when the closers stack is back to base and no sibling is left.
func (s *serializer) walk(first int32, base int) {
	d := s.doc
	cur := first
	// pending siblings are found through next links; the stack records the
	// parent elements so end tags are written when their last child is done.
	for {
		for cur >= 0 {
			next := d.nodes[cur].next
			if s.emit(cur) {
				// Descend: remember where to resume after this element.
				c := s.contentOf(cur)
				if d.nodes[c].first >= 0 {
					s.closers = append(s.closers, cur)
					cur = d.nodes[c].first
					continue
				}
				s.endTag(cur)
			}
			cur = next
		}
		if len(s.closers) <= base {
			return
		}
		top := s.closers[len(s.closers)-1]
		s.closers = s.closers[:len(s.closers)-1]
		s.endTag(top)
		cur = d.nodes[top].next
	}
}

func (s *serializer) endTag(id int32) {
	r := &s.doc.nodes[id]
	s.out = append(s.out, '<', '/')
	s.out = append(s.out, s.tagName(r)...)
	s.out = append(s.out, '>')
}

func (s *serializer) tagName(r *node) string { return s.doc.atomString(r.name) }

// emit writes the opening of one node. For an element it returns true when
// the element may have content and needs an end tag (not void).
func (s *serializer) emit(id int32) bool {
	d := s.doc
	r := &d.nodes[id]
	switch r.kind {
	case ElementNode:
		s.out = append(s.out, '<')
		s.out = append(s.out, s.tagName(r)...)
		for i := int32(0); i < int32(r.nattr); i++ {
			a := &d.attrs[r.attr+i]
			s.out = append(s.out, ' ')
			switch a.ns {
			case XML:
				s.out = append(s.out, "xml:"...)
			case XMLNS:
				if d.atomString(a.name) != "xmlns" {
					s.out = append(s.out, "xmlns:"...)
				}
			case XLink:
				s.out = append(s.out, "xlink:"...)
			}
			s.out = append(s.out, d.atomString(a.name)...)
			s.out = append(s.out, '=', '"')
			s.escape(d.strBytes(a.value), true)
			s.out = append(s.out, '"')
		}
		s.out = append(s.out, '>')
		if r.ns == HTML && serializesAsVoid(r.name) {
			return false
		}
		return true
	case TextNode:
		p := &d.nodes[r.parent]
		if p.kind == ElementNode && s.rawTextParent(p) {
			s.out = append(s.out, d.strBytes(r.data)...)
		} else {
			s.escape(d.strBytes(r.data), false)
		}
	case CommentNode:
		s.out = append(s.out, "<!--"...)
		s.out = append(s.out, d.strBytes(r.data)...)
		s.out = append(s.out, "-->"...)
	case ProcessingInstructionNode:
		s.out = append(s.out, "<?"...)
		s.out = append(s.out, d.atomString(r.name)...)
		s.out = append(s.out, ' ')
		s.out = append(s.out, d.strBytes(r.data)...)
		s.out = append(s.out, "?>"...)
	case DoctypeNode:
		s.out = append(s.out, "<!DOCTYPE "...)
		s.out = append(s.out, d.str(d.doctypes[r.aux].name)...)
		s.out = append(s.out, '>')
	}
	return false
}

// escape writes text escaped as 13.3 says: & and the no-break space always,
// < and > in text, and the double quote in attribute values (< and > are
// escaped there too, as the current standard has it).
func (s *serializer) escape(b []byte, attr bool) {
	start := 0
	for i := 0; i < len(b); i++ {
		var rep string
		switch b[i] {
		case '&':
			rep = "&amp;"
		case '<':
			rep = "&lt;"
		case '>':
			rep = "&gt;"
		case '"':
			if !attr {
				continue
			}
			rep = "&quot;"
		case 0xC2:
			if i+1 >= len(b) || b[i+1] != 0xA0 {
				continue
			}
			s.out = append(s.out, b[start:i]...)
			s.out = append(s.out, "&nbsp;"...)
			i++
			start = i + 1
			continue
		default:
			continue
		}
		s.out = append(s.out, b[start:i]...)
		s.out = append(s.out, rep...)
		start = i + 1
	}
	s.out = append(s.out, b[start:]...)
}
