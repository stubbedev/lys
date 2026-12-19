package onehtml

import (
	"bytes"
	"iter"
	"slices"
)

// ChangeKind is a set of bits saying how a node changed in a commit.
type ChangeKind uint8

// The ways a node can change. A [Change] holds a union of them.
const (
	// ChangeAdded marks the root of a subtree that is in the new snapshot
	// and was not in the old one (inserted, or re-attached after being
	// detached). The nodes below it are implied.
	ChangeAdded ChangeKind = 1 << iota
	// ChangeRemoved marks the root of a subtree that was in the old
	// snapshot and is not in the new one. Its [Change.Node] belongs to the
	// old snapshot. The nodes below it are implied.
	ChangeRemoved
	// ChangeMoved marks a node that is in both snapshots and was placed
	// under another parent or after another sibling by an edit.
	ChangeMoved
	// ChangeChildren marks a node that is in both snapshots and whose list
	// of children differs.
	ChangeChildren
	// ChangeAttributes marks an element whose attributes differ; the
	// differences are in [Change.Attrs].
	ChangeAttributes
	// ChangeText marks a text or comment node whose data differs.
	ChangeText
)

// AttrChange is one attribute that differs between two snapshots.
type AttrChange struct {
	// Name is the attribute's local name, and Namespace its namespace.
	Name      string
	Namespace Namespace
	// Old and New are the values; HadOld and HasNew say whether the
	// attribute existed before and after.
	Old, New       string
	HadOld, HasNew bool
}

// Change describes the net effect of a commit on one node.
type Change struct {
	// Node is the node: in the new snapshot, except for [ChangeRemoved],
	// where it belongs to the old one.
	Node Node
	// Kind is the union of the ways the node changed.
	Kind ChangeKind
	// Attrs lists the attributes that differ, when Kind has
	// [ChangeAttributes]: first those present in the new snapshot in their
	// order, then those only the old one had.
	Attrs []AttrChange
}

// Has reports whether the change includes every bit of k.
func (c Change) Has(k ChangeKind) bool { return c.Kind&k == k }

// AttrChanged reports whether the attribute with the given local name (no
// namespace) differs. For an HTML element the name is compared ASCII
// case-insensitively.
func (c Change) AttrChanged(name string) bool {
	for _, a := range c.Attrs {
		if a.Namespace == NoNamespace && (a.Name == name || equalFold(a.Name, name)) {
			return true
		}
	}
	return false
}

// ChangeSet is the net effect of one commit, as the cascade needs it to
// update incrementally ([Styles.Restyle]): precise about which nodes and
// attributes differ, with no entry for a node that ends where it began. A nil
// ChangeSet is empty.
//
// Old and New are the snapshots before and after. Changes list nodes in
// index order. A subtree that was added or removed has one entry at its
// root; the nodes below are implied. A node that only has new children, or
// whose attributes or text changed, has an entry with the matching bits;
// whatever else the change reaches (descendants for inherited style,
// siblings for selectors such as :has(), + and ~) is for the consumer to
// derive from the tree, which it can read in both snapshots.
type ChangeSet struct {
	Old, New *Document
	// Changes holds one entry per changed node, ordered by node index.
	Changes []Change
	// Affected lists the byte ranges of the original input (see
	// [Document.Source]) that the commit makes stale: the ranges of removed
	// and moved subtrees, of changed text nodes, and of the start tags of
	// elements whose attributes changed. It is sorted, and ranges that
	// overlap or touch are merged. Added content has no source and adds no
	// range; where it goes is in the tree.
	Affected []Span
}

// Empty reports whether the commit changed nothing.
func (c *ChangeSet) Empty() bool { return c == nil || len(c.Changes) == 0 }

// With iterates over the changes that include any bit of kind.
func (c *ChangeSet) With(kind ChangeKind) iter.Seq[Change] {
	return func(yield func(Change) bool) {
		if c == nil {
			return
		}
		for _, ch := range c.Changes {
			if ch.Kind&kind != 0 && !yield(ch) {
				return
			}
		}
	}
}

// Commit publishes the pending edits as a new snapshot and describes them.
// The snapshot is [Editor.Document] afterwards, and the editor goes on from
// it. With no net change and no node made it returns an empty set whose Old
// and New are the same document, and publishes nothing. Nodes made and left
// detached are published (the set is then empty with a New of its own), so
// that their handles stay usable.
func (e *Editor) Commit() *ChangeSet {
	if e == nil {
		return &ChangeSet{}
	}
	if e.work == nil {
		return &ChangeSet{Old: e.base, New: e.base}
	}
	b, w := e.base, e.work
	cs := diffSnapshots(b, w, e.marks, e.baseLen)
	baseLen := e.baseLen
	e.work, e.marks, e.dynCopy = nil, nil, false
	if len(cs.Changes) == 0 && len(w.nodes) == int(baseLen) {
		e.attrTotal = -1
		b.lin.release(nil)
		return &ChangeSet{Old: b, New: b}
	}
	// With changes, or with detached nodes made (their handles belong to w and
	// must stay usable), the pending snapshot is published.
	b.lin.release(w)
	e.base = w
	return cs
}

// diffSnapshots compares two snapshots of one lineage over the touched nodes:
// marks says what was done to each, and baseLen is the number of nodes b had.
func diffSnapshots(b, w *Document, marks map[int32]uint8, baseLen int32) *ChangeSet {
	cs := &ChangeSet{Old: b, New: w}
	ids := make([]int32, 0, len(marks))
	for id := range marks {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var ownB, ownW map[int32]int32
	baseAtt := func(id int32) bool {
		return id < baseLen && isAttached(b, id, &ownB)
	}
	var spans []Span
	addSpan := func(s Span) {
		if s.Valid() && s.End >= s.Start {
			spans = append(spans, s)
		}
	}
	for _, id := range ids {
		m := marks[id]
		inBase := baseAtt(id)
		inWork := isAttached(w, id, &ownW)
		switch {
		case inBase && !inWork:
			if bp := b.nodes[id].parent; bp >= 0 && isAttached(w, bp, &ownW) {
				cs.Changes = append(cs.Changes, Change{Node: Node{b, id}, Kind: ChangeRemoved})
				addSpan(Node{b, id}.Span())
			}
		case !inBase && inWork:
			if p := w.nodes[id].parent; p >= 0 && baseAtt(p) {
				cs.Changes = append(cs.Changes, Change{Node: Node{w, id}, Kind: ChangeAdded})
			}
		case inBase && inWork:
			var ch Change
			ch.Node = Node{w, id}
			bn, wn := &b.nodes[id], &w.nodes[id]
			if m&mInserted != 0 && (bn.parent != wn.parent || bn.prev != wn.prev) {
				ch.Kind |= ChangeMoved
				addSpan(Node{b, id}.Span())
			}
			if m&mChildren != 0 && !sameChildren(b, w, id) {
				ch.Kind |= ChangeChildren
			}
			if m&mText != 0 && !bytes.Equal(b.strBytes(bn.data), w.strBytes(wn.data)) {
				ch.Kind |= ChangeText
				addSpan(Node{b, id}.Span())
			}
			if m&mAttrs != 0 {
				if ch.Attrs = diffAttrs(b, w, id); len(ch.Attrs) > 0 {
					ch.Kind |= ChangeAttributes
					addSpan(Node{b, id}.StartTagSpan())
				}
			}
			if ch.Kind != 0 {
				cs.Changes = append(cs.Changes, ch)
			}
		}
	}
	cs.Affected = mergeSpans(spans)
	return cs
}

// InTemplate reports whether the changed node is inside a template's contents.
// That content is inert: it is not part of the document's tree, so style and
// accessibility consumers can skip it (see [ChangeSet.Impact]).
func (c Change) InTemplate() bool {
	d, id := c.Node.doc, c.Node.id
	if d == nil {
		return false
	}
	for steps := len(d.nodes) + 1; steps > 0; steps-- {
		p := d.nodes[id].parent
		if p < 0 {
			return id != 0 && d.nodes[id].kind == FragmentNode
		}
		id = p
	}
	return false
}

// sameChildren reports whether node id has the same children in a and b.
func sameChildren(a, b *Document, id int32) bool {
	x, y := a.nodes[id].first, b.nodes[id].first
	for x >= 0 && y >= 0 {
		if x != y {
			return false
		}
		x, y = a.nodes[x].next, b.nodes[y].next
	}
	return x < 0 && y < 0
}

// diffAttrs lists the attributes of element id that differ between a and b.
func diffAttrs(a, b *Document, id int32) []AttrChange {
	var out []AttrChange
	ar, br := &a.nodes[id], &b.nodes[id]
	find := func(d *Document, r *node, name string, ns Namespace) *attrRec {
		for i := int32(0); i < int32(r.nattr); i++ {
			x := &d.attrs[r.attr+i]
			if x.ns == ns && d.atomString(x.name) == name {
				return x
			}
		}
		return nil
	}
	for i := int32(0); i < int32(br.nattr); i++ {
		nw := &b.attrs[br.attr+i]
		name := b.atomString(nw.name)
		old := find(a, ar, name, nw.ns)
		c := AttrChange{Name: name, Namespace: nw.ns, New: b.str(nw.value), HasNew: true}
		if old != nil {
			c.Old, c.HadOld = a.str(old.value), true
			if c.Old == c.New && old.hasVal == nw.hasVal {
				continue
			}
		}
		out = append(out, c)
	}
	for i := int32(0); i < int32(ar.nattr); i++ {
		old := &a.attrs[ar.attr+i]
		name := a.atomString(old.name)
		if find(b, br, name, old.ns) == nil {
			out = append(out, AttrChange{Name: name, Namespace: old.ns, Old: a.str(old.value), HadOld: true})
		}
	}
	return out
}

// mergeSpans sorts spans and merges those that overlap or touch.
func mergeSpans(s []Span) []Span {
	if len(s) == 0 {
		return nil
	}
	slices.SortFunc(s, func(x, y Span) int {
		if x.Start != y.Start {
			return x.Start - y.Start
		}
		return x.End - y.End
	})
	out := s[:1]
	for _, x := range s[1:] {
		last := &out[len(out)-1]
		if x.Start <= last.End {
			last.End = max(last.End, x.End)
		} else {
			out = append(out, x)
		}
	}
	return out
}
