package onehtml

import (
	"bytes"
	"encoding/json"
)

// editOp names an operation of the edit list.
type editOp uint8

const (
	opSetAttribute editOp = iota + 1
	opRemoveAttribute
	opReplaceText
	opInsertBefore
	opInsertAfter
	opPrepend
	opAppend
	opWrap
	opUnwrap
	opReplace
	opRemove
	opSetStyle
	opRemoveStyle
	opSetDeclaration
	opRemoveDeclaration
	opInsertRuleBefore
	opInsertRuleAfter
	opInsertRuleEndOf
	opAppendRule
	opRemoveRule
	opReplaceRule
)

// Edit is one operation on one node of a snapshot, made with one of the
// constructors below and applied, with others, by [Document.Apply]. The
// operations are those of the family's edit list: edits of the tree and of
// style attributes ([SetStyle], [RemoveStyle]) apply through [Document.Apply],
// an [Editor] or [Rewrite]; edits of stylesheet rules and declarations
// ([SetDeclaration], [InsertRuleAfter], [RemoveRule] and the like) change a
// stylesheet's text, which has no tree, so only [Rewrite] makes them and
// [Document.Apply] refuses them with an [*EditError]. The zero Edit does
// nothing and is refused.
type Edit struct {
	op     editOp
	target Node
	name   string // attribute name
	text   string // attribute value, text, markup, css or a property value
	count  int

	prop      string // property of a style or declaration edit
	important bool
	// keepImportant leaves the importance an existing declaration has.
	keepImportant bool
	meta          json.RawMessage
	rule          Rule        // target of a stylesheet edit
	sheet         *Stylesheet // stylesheet of AppendRule
}

// SetAttribute sets an attribute of an element; see [Editor.SetAttribute].
func SetAttribute(el Node, name, value string) Edit {
	return Edit{op: opSetAttribute, target: el, name: name, text: value}
}

// RemoveAttribute removes an attribute of an element; see
// [Editor.RemoveAttribute].
func RemoveAttribute(el Node, name string) Edit {
	return Edit{op: opRemoveAttribute, target: el, name: name}
}

// ReplaceText replaces the data of a text or comment node, or all the
// children of an element with one text node; see [Editor.ReplaceText].
func ReplaceText(n Node, text string) Edit { return Edit{op: opReplaceText, target: n, text: text} }

// InsertHTMLBefore inserts parsed markup before n; see
// [Editor.InsertHTMLBefore].
func InsertHTMLBefore(n Node, html string) Edit {
	return Edit{op: opInsertBefore, target: n, text: html}
}

// InsertHTMLAfter inserts parsed markup after n; see [Editor.InsertHTMLAfter].
func InsertHTMLAfter(n Node, html string) Edit {
	return Edit{op: opInsertAfter, target: n, text: html}
}

// PrependHTML inserts parsed markup as the first children of an element; see
// [Editor.PrependHTML].
func PrependHTML(el Node, html string) Edit { return Edit{op: opPrepend, target: el, text: html} }

// AppendHTML inserts parsed markup as the last children of an element; see
// [Editor.AppendHTML].
func AppendHTML(el Node, html string) Edit { return Edit{op: opAppend, target: el, text: html} }

// WrapHTML wraps count siblings from n in the one element html describes;
// see [Editor.WrapHTML].
func WrapHTML(n Node, count int, html string) Edit {
	return Edit{op: opWrap, target: n, count: count, text: html}
}

// Unwrap replaces an element with its children; see [Editor.Unwrap].
func Unwrap(el Node) Edit { return Edit{op: opUnwrap, target: el} }

// ReplaceWithHTML replaces n with parsed markup; see [Editor.ReplaceWithHTML].
func ReplaceWithHTML(n Node, html string) Edit {
	return Edit{op: opReplace, target: n, text: html}
}

// RemoveNode removes n from the tree; see [Editor.Remove].
func RemoveNode(n Node) Edit { return Edit{op: opRemove, target: n} }

// SetStyle sets a property in the style attribute of an element, editing
// only that declaration: it replaces the value of the last declaration of the
// property or appends one. !important is kept only when important is true.
func SetStyle(el Node, property, value string, important bool) Edit {
	return Edit{op: opSetStyle, target: el, prop: property, text: value, important: important}
}

// SetStyleKeepImportant is [SetStyle] for a declaration whose importance is
// not being decided: an existing declaration keeps its !important or lack of
// it, and a new one is not important. It is what a saved setStyle edit with
// no "important" member does.
func SetStyleKeepImportant(el Node, property, value string) Edit {
	return Edit{op: opSetStyle, target: el, prop: property, text: value, keepImportant: true}
}

// WithMeta returns the edit carrying an opaque meta value, valid JSON that
// the library stores and never reads: [NewEditFile] writes it as the saved
// edit's "meta" member, compact, and [ReplayDetail.Meta] returns it. JSON
// that does not parse, and null, leave the edit without meta.
func (x Edit) WithMeta(meta json.RawMessage) Edit {
	var b bytes.Buffer
	if json.Compact(&b, meta) != nil || b.String() == "null" {
		x.meta = nil
		return x
	}
	x.meta = b.Bytes()
	return x
}

// RemoveStyle removes every declaration of the property from the style
// attribute of an element; it changes nothing when there is none.
func RemoveStyle(el Node, property string) Edit {
	return Edit{op: opRemoveStyle, target: el, prop: property}
}

// Apply makes the edit through e. Stylesheet edits are for [Rewrite].
func (x Edit) Apply(e *Editor) error {
	switch x.op {
	case opSetStyle, opRemoveStyle:
		return e.editStyle(x)
	case opSetAttribute:
		return e.SetAttribute(x.target, x.name, x.text)
	case opRemoveAttribute:
		return e.RemoveAttribute(x.target, x.name)
	case opReplaceText:
		return e.ReplaceText(x.target, x.text)
	case opInsertBefore:
		return e.InsertHTMLBefore(x.target, x.text)
	case opInsertAfter:
		return e.InsertHTMLAfter(x.target, x.text)
	case opPrepend:
		return e.PrependHTML(x.target, x.text)
	case opAppend:
		return e.AppendHTML(x.target, x.text)
	case opWrap:
		return e.WrapHTML(x.target, x.count, x.text)
	case opUnwrap:
		return e.Unwrap(x.target)
	case opReplace:
		return e.ReplaceWithHTML(x.target, x.text)
	case opRemove:
		return e.Remove(x.target)
	}
	return editErr("edit", "the zero Edit does nothing; use a constructor")
}

// Apply makes the edits in order on a copy of d and returns the new
// snapshot with the net [ChangeSet]. All of them apply or none does: on the
// first refusal it returns an [*EditError] carrying the index of the edit,
// and d, which is never changed in any case, is all there is. Targets are
// nodes of d; edits that build on nodes an earlier edit made go through an
// [Editor]. With no net change the new document is d itself.
func (d *Document) Apply(edits ...Edit) (*Document, *ChangeSet, error) {
	if d.empty() {
		return nil, nil, &EditError{Index: -1, Op: "apply", Reason: "the document is nil or zero; make one with Parse"}
	}
	ed := d.Edit()
	for i, x := range edits {
		if err := x.Apply(ed); err != nil {
			ed.Discard()
			if ee, ok := err.(*EditError); ok {
				ee.Index = i
			} else {
				err = &EditError{Index: i, Op: "edit", Reason: "failed", Err: err}
			}
			return nil, nil, err
		}
	}
	cs := ed.Commit()
	return cs.New, cs, nil
}

// NodeAt returns the node with the given [Node.Index] in d, or the zero Node
// when there is none. It finds a node again in a later snapshot, since a
// surviving node keeps its index across commits.
func (d *Document) NodeAt(index int) Node {
	if d.empty() || index < 0 || index >= len(d.nodes) {
		return Node{}
	}
	return Node{d, int32(index)}
}

// Generation returns the number of commits behind this snapshot: 0 for a
// parsed document.
func (d *Document) Generation() int {
	if d == nil {
		return 0
	}
	return d.gen
}

// Edited reports whether an edit changed the node's own attributes or
// character data since the parse. Source ranges of an edited node still
// describe the original text; an edited element's attributes without a
// [Attr.Span] are the ones the edits wrote.
func (n Node) Edited() bool { return n.doc != nil && n.rec().flags&flagEdited != 0 }

// Moved reports whether an edit placed the node, which has source text,
// under a parent: its source range is where it was in the original input,
// not where it is in the tree. Nodes an edit created have no source and are
// not reported.
func (n Node) Moved() bool { return n.doc != nil && n.rec().flags&flagMoved != 0 }
