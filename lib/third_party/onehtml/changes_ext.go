package onehtml

import (
	"fmt"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// Classes lists the class tokens a change added and removed, in the order
// they appear in the new and the old value of the class attribute. Both are
// empty unless the change has [ChangeAttributes] and the class token set
// differs (a change of white space only is none).
func (c Change) Classes() (added, removed []string) {
	for _, a := range c.Attrs {
		if a.Namespace != NoNamespace || a.Name != "class" {
			continue
		}
		var oldT, newT []string
		if a.HadOld {
			oldT = classSet(a.Old)
		}
		if a.HasNew {
			newT = classSet(a.New)
		}
		for _, t := range newT {
			if !containsString(oldT, t) {
				added = append(added, t)
			}
		}
		for _, t := range oldT {
			if !containsString(newT, t) {
				removed = append(removed, t)
			}
		}
	}
	return added, removed
}

// StyleDelta is one property of an element's style attribute whose declared
// value differs between two snapshots.
type StyleDelta struct {
	// Property is the property name: lower case for a standard property,
	// as written for a custom one.
	Property string
	// Old and New are the declared values, with " !important" appended when
	// important. HadOld and HasNew say whether the property was declared
	// before and after.
	Old, New       string
	HadOld, HasNew bool
}

// InlineStyle lists the properties of the element's style attribute whose
// declared value changed, found by parsing the old and the new attribute
// value (the last declaration of a property wins; invalid declarations are
// ignored). Properties are listed in the order of the new value, then those
// only the old one declared. It is empty unless the change has
// [ChangeAttributes] and the style attribute changed.
func (c Change) InlineStyle() []StyleDelta {
	for _, a := range c.Attrs {
		if a.Namespace != NoNamespace || a.Name != "style" {
			continue
		}
		var oldD, newD []styleProp
		if a.HadOld {
			oldD = inlineProps(a.Old, c.Node.doc.dialect())
		}
		if a.HasNew {
			newD = inlineProps(a.New, c.Node.doc.dialect())
		}
		var out []StyleDelta
		for _, n := range newD {
			d := StyleDelta{Property: n.name, New: n.value, HasNew: true}
			for _, o := range oldD {
				if o.name == n.name {
					d.Old, d.HadOld = o.value, true
				}
			}
			if !d.HadOld || d.Old != d.New {
				out = append(out, d)
			}
		}
		for _, o := range oldD {
			found := false
			for _, n := range newD {
				found = found || n.name == o.name
			}
			if !found {
				out = append(out, StyleDelta{Property: o.name, Old: o.value, HadOld: true})
			}
		}
		return out
	}
	return nil
}

type styleProp struct{ name, value string }

// inlineProps parses a style attribute into one entry per property: the last
// valid declaration of it, in order of first appearance.
func inlineProps(src string, dialect style.Dialect) []styleProp {
	var out []styleProp
	for _, d := range style.ParseInline(src, dialect) {
		v := d.Text()
		if d.Important {
			v += " !important"
		}
		found := false
		for i := range out {
			if out[i].name == d.Name() {
				out[i].value, found = v, true
			}
		}
		if !found {
			out = append(out, styleProp{d.Name(), v})
		}
	}
	return out
}

// StyleImpact is a set of bits saying which kinds of work a commit gives a
// style consumer.
type StyleImpact uint8

// The kinds of change in a [StyleImpact].
const (
	// ImpactAttributes: an element's attributes changed.
	ImpactAttributes StyleImpact = 1 << iota
	// ImpactStructure: a subtree was inserted, removed or moved, or a child
	// list changed.
	ImpactStructure
	// ImpactText: character data changed.
	ImpactText
	// ImpactStyleSheets: a style, link or base element, or the doctype, was
	// inserted, removed or moved, or had its attributes, text or children
	// changed, so the sheets or the quirks mode may differ.
	ImpactStyleSheets
)

// Has reports whether s includes every bit of k.
func (s StyleImpact) Has(k StyleImpact) bool { return s&k == k }

// String lists the bits, for example "attributes|structure"; "none" for the
// empty set.
func (s StyleImpact) String() string {
	var p []string
	for _, x := range []struct {
		b StyleImpact
		n string
	}{{ImpactAttributes, "attributes"}, {ImpactStructure, "structure"}, {ImpactText, "text"}, {ImpactStyleSheets, "style-sheets"}} {
		if s.Has(x.b) {
			p = append(p, x.n)
		}
	}
	if len(p) == 0 {
		return "none"
	}
	return strings.Join(p, "|")
}

// sheetNode reports whether node id of d is one whose change can change the
// sheets that apply: a style, link or base element, or a doctype.
func sheetNode(d *Document, id int32) bool {
	r := &d.nodes[id]
	switch r.kind {
	case DoctypeNode:
		return true
	case ElementNode:
		return r.ns == HTML && (r.name == atom.Style || r.name == atom.Link || r.name == atom.Base)
	}
	return false
}

// holdsSheetNode reports whether the subtree at id has a sheet node.
func holdsSheetNode(d *Document, id int32) bool {
	stack := []int32{id}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if sheetNode(d, x) {
			return true
		}
		for c := d.nodes[content(d, x)].first; c >= 0; c = d.nodes[c].next {
			stack = append(stack, c)
		}
	}
	return false
}

// Impact says which kinds of work the commit gives a style consumer. A nil
// or empty set has none, and so has one that only changed the inert contents
// of templates.
func (c *ChangeSet) Impact() StyleImpact {
	var s StyleImpact
	if c == nil {
		return s
	}
	for _, ch := range c.Changes {
		if ch.InTemplate() {
			continue
		}
		d := ch.Node.doc
		id := ch.Node.id
		if ch.Kind&ChangeAttributes != 0 {
			s |= ImpactAttributes
			if sheetNode(d, id) {
				s |= ImpactStyleSheets
			}
		}
		if ch.Kind&(ChangeAdded|ChangeRemoved|ChangeMoved|ChangeChildren) != 0 {
			s |= ImpactStructure
			if ch.Kind&ChangeChildren != 0 && d.nodes[id].kind == ElementNode && sheetNode(d, id) {
				s |= ImpactStyleSheets
			}
			if ch.Kind&(ChangeAdded|ChangeRemoved|ChangeMoved) != 0 && s&ImpactStyleSheets == 0 && holdsSheetNode(d, id) {
				s |= ImpactStyleSheets
			}
		}
		if ch.Kind&ChangeText != 0 {
			s |= ImpactText
			if p := d.nodes[id].parent; p >= 0 && sheetNode(d, p) {
				s |= ImpactStyleSheets
			}
		}
	}
	return s
}

// Merge returns the net effect of two consecutive commits as one change set,
// from c.Old to next.New: a node inserted by one and removed by the other is
// not listed, several changes to one attribute are one with the first old and
// the last new value, a node removed and put back in place is not moved.
// Either set may be nil or empty. It fails with [ErrStaleChanges] when next
// does not start where c ends.
func (c *ChangeSet) Merge(next *ChangeSet) (*ChangeSet, error) {
	switch {
	case c == nil:
		return next, nil
	case next == nil:
		return c, nil
	case c.New == nil || next.Old == nil || c.New != next.Old || c.Old == nil || next.New == nil || c.Old.lin != next.New.lin:
		return nil, fmt.Errorf("%w: the second change set does not start where the first ends", ErrStaleChanges)
	}
	// Mark each node with what either commit did to it, so that the diff
	// checks only that: a node whose neighbour moved is not itself moved.
	marks := make(map[int32]uint8, len(c.Changes)+len(next.Changes))
	for _, set := range []*ChangeSet{c, next} {
		for _, ch := range set.Changes {
			var m uint8
			if ch.Kind&(ChangeAdded|ChangeRemoved|ChangeMoved) != 0 {
				m |= mInserted | mDetached | mChildren
			}
			if ch.Kind&ChangeChildren != 0 {
				m |= mChildren
			}
			if ch.Kind&ChangeAttributes != 0 {
				m |= mAttrs
			}
			if ch.Kind&ChangeText != 0 {
				m |= mText
			}
			marks[ch.Node.id] |= m
		}
	}
	return diffSnapshots(c.Old, next.New, marks, int32(len(c.Old.nodes))), nil
}
