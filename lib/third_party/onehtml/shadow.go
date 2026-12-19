package onehtml

import (
	"iter"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
)

// ShadowMode is the mode of a shadow root.
type ShadowMode uint8

// The modes a declarative shadow root can have.
const (
	// ShadowOpen is the "open" mode.
	ShadowOpen ShadowMode = iota + 1
	// ShadowClosed is the "closed" mode. The library is the user agent, so a
	// closed root is as navigable as an open one; the mode is reported only.
	ShadowClosed
)

// String returns "open" or "closed", and "" for no mode.
func (m ShadowMode) String() string {
	switch m {
	case ShadowOpen:
		return "open"
	case ShadowClosed:
		return "closed"
	}
	return ""
}

// ShadowRootInfo describes a shadow root: the settings its template's
// attributes gave it (DOM Standard, "attach a shadow root").
type ShadowRootInfo struct {
	Mode ShadowMode
	// DelegatesFocus is the shadowrootdelegatesfocus attribute.
	DelegatesFocus bool
	// Clonable is the shadowrootclonable attribute.
	Clonable bool
	// Serializable is the shadowrootserializable attribute.
	Serializable bool
	// ManualSlots is true when shadowrootslotassignment is "manual": no slot
	// takes nodes by name, and nothing is assigned until a script asks, which
	// a static document never does.
	ManualSlots bool
}

// Shadow root settings, kept in the nattr column of a root, which has no
// attributes.
const (
	rootClosed uint16 = 1 << iota
	rootDelegatesFocus
	rootClonable
	rootSerializable
	rootManual
)

// --- parser ---

// insertTemplate handles the start tag "template" in "in head" (13.2.6.4.4).
// When the tag asks for a declarative shadow root and the current node can
// host one, the template element is made and pushed on the stack of open
// elements but not inserted: its contents are the new shadow root, so the
// nodes the parser inserts inside it become the root's children. Otherwise
// it is an ordinary template element.
func (p *parser) insertTemplate() {
	d := p.doc
	host := p.cur()
	mode := p.declarativeMode(host)
	if mode == 0 {
		p.insertHTML()
		return
	}
	n := p.makeElement(HTML, atom.Template, adjNone, false)
	root := d.nodes[n].aux // the contents fragment made with the element
	rr := &d.nodes[root]
	rr.kind = ShadowRootNode
	rr.aux = host
	tn := Node{d, n}
	flags := uint16(0)
	if mode == ShadowClosed {
		flags |= rootClosed
	}
	if tn.Has("shadowrootdelegatesfocus") {
		flags |= rootDelegatesFocus
	}
	if tn.Has("shadowrootclonable") {
		flags |= rootClonable
	}
	if tn.Has("shadowrootserializable") {
		flags |= rootSerializable
	}
	if v, _ := tn.Get("shadowrootslotassignment"); equalFold(v, "manual") {
		flags |= rootManual
	}
	rr.nattr = flags
	rr.start, rr.openEnd = d.nodes[n].start, d.nodes[n].openEnd
	d.nodes[host].aux = root
	p.nroots++
	p.push(n)
}

// declarativeMode returns the mode of the shadow root the current start tag
// asks for on host, or 0 for an ordinary template.
func (p *parser) declarativeMode(host int32) ShadowMode {
	if p.cfg.noDeclShadow || len(p.stack) == 0 || host == p.stack[0] {
		return 0
	}
	var mode ShadowMode
	for i := range p.tok.attrs {
		a := &p.tok.attrs[i]
		if a.dup || string(a.name) != "shadowrootmode" {
			continue
		}
		v := p.tagAttrValue(a)
		switch {
		case equalFold(v, "open"):
			mode = ShadowOpen
		case equalFold(v, "closed"):
			mode = ShadowClosed
		}
		break
	}
	if mode == 0 {
		return 0
	}
	h := &p.doc.nodes[host]
	if h.kind != ElementNode || h.ns != HTML || h.aux > 0 || !validShadowHost(p.doc.atomString(h.name)) {
		return 0
	}
	return mode
}

// tagAttrValue returns the decoded value of a start tag attribute.
func (p *parser) tagAttrValue(a *tokAttr) string {
	if a.raw {
		return string(p.doc.text[a.vstart:a.vend])
	}
	return string(a.value)
}

// validShadowHost reports whether an HTML element of this local name can have
// a shadow root (DOM Standard, "attach a shadow root"; HTML Standard, "valid
// shadow host name").
func validShadowHost(name string) bool {
	switch name {
	case "article", "aside", "blockquote", "body", "div", "footer", "h1", "h2", "h3", "h4", "h5", "h6",
		"header", "main", "nav", "p", "section", "span":
		return true
	}
	return validCustomElementName(name)
}

// --- reading shadow roots ---

// rootID returns the shadow root of element id, or -1.
func (d *Document) rootID(id int32) int32 {
	r := &d.nodes[id]
	if r.kind != ElementNode || r.aux <= 0 || r.name == atom.Template && r.ns == HTML {
		return -1
	}
	if d.nodes[r.aux].kind != ShadowRootNode {
		return -1
	}
	return r.aux
}

// ShadowRoot returns the shadow root an element hosts, or the zero Node. It
// answers for closed roots too. The root's children are the top level of the
// shadow tree; they have the root as their parent, and the root has no
// parent.
func (n Node) ShadowRoot() Node {
	if n.Kind() != ElementNode {
		return Node{}
	}
	return n.doc.h(n.doc.rootID(n.id))
}

// Host returns the element that holds a shadow root, and the zero Node for
// any other node.
func (n Node) Host() Node {
	if n.Kind() != ShadowRootNode {
		return Node{}
	}
	return n.doc.h(n.rec().aux)
}

// ShadowRootInfo returns the settings of a shadow root, and false for any
// other node.
func (n Node) ShadowRootInfo() (ShadowRootInfo, bool) {
	if n.Kind() != ShadowRootNode {
		return ShadowRootInfo{}, false
	}
	f := n.rec().nattr
	info := ShadowRootInfo{Mode: ShadowOpen, DelegatesFocus: f&rootDelegatesFocus != 0,
		Clonable: f&rootClonable != 0, Serializable: f&rootSerializable != 0, ManualSlots: f&rootManual != 0}
	if f&rootClosed != 0 {
		info.Mode = ShadowClosed
	}
	return info, true
}

// ContainingShadowRoot returns the shadow root of the tree n is in, and the
// zero Node for a node of the document, a fragment or template contents. A
// shadow root contains itself.
func (n Node) ContainingShadowRoot() Node {
	if n.doc == nil {
		return Node{}
	}
	id := n.id
	for {
		r := &n.doc.nodes[id]
		if r.parent < 0 {
			if r.kind == ShadowRootNode {
				return n.doc.h(id)
			}
			return Node{}
		}
		id = r.parent
	}
}

// HasShadowRoots reports whether any element of the document hosts a shadow
// root.
func (d *Document) HasShadowRoots() bool { return d != nil && d.slots != nil }

// ShadowRoots iterates over the shadow roots of the document in the order
// their templates appear in the source.
func (d *Document) ShadowRoots() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if d == nil || d.slots == nil {
			return
		}
		for i := range d.nodes {
			if d.nodes[i].kind == ShadowRootNode && !yield(Node{d, int32(i)}) {
				return
			}
		}
	}
}

// --- slots and assignment (DOM Standard 4.2.2) ---

type slotCell struct {
	once sync.Once
	t    *slotTable
}

type slotTable struct {
	assigned map[int32][]int32 // slot -> its assigned nodes, in host child order
	slotOf   map[int32]int32   // assigned node -> slot
	pos      map[int32]int32   // assigned node -> its index in assigned[slot]
}

func (d *Document) slotTab() *slotTable {
	if d == nil || d.slots == nil {
		return nil
	}
	c := d.slots
	c.once.Do(func() { c.t = d.computeSlots() })
	return c.t
}

// computeSlots runs "assign slottables for a tree" for every named-mode root:
// a slottable, an element or text child of the host, goes to the first slot
// of the root, in tree order, whose name equals the slottable's name.
func (d *Document) computeSlots() *slotTable {
	t := &slotTable{assigned: map[int32][]int32{}, slotOf: map[int32]int32{}, pos: map[int32]int32{}}
	for i := range d.nodes {
		root := &d.nodes[i]
		if root.kind != ShadowRootNode || root.nattr&rootManual != 0 {
			continue
		}
		host := root.aux
		var slots []int32 // first slot of each name, in tree order
		names := map[string]int32{}
		for s := range (Node{d, int32(i)}).Descendants() {
			if s.isSlotElement() {
				nm, _ := s.Get("name")
				if _, dup := names[nm]; !dup {
					names[nm] = s.id
					slots = append(slots, s.id)
				}
			}
		}
		if len(slots) == 0 {
			continue
		}
		for c := d.nodes[host].first; c >= 0; c = d.nodes[c].next {
			var nm string
			switch d.nodes[c].kind {
			case ElementNode:
				nm, _ = (Node{d, c}).Get("slot")
			case TextNode:
			default:
				continue
			}
			if s, ok := names[nm]; ok {
				t.pos[c] = int32(len(t.assigned[s]))
				t.assigned[s] = append(t.assigned[s], c)
				t.slotOf[c] = s
			}
		}
	}
	return t
}

func (n Node) isSlotElement() bool {
	r := n.rec()
	return r.kind == ElementNode && r.ns == HTML && r.name == atom.Slot
}

// IsSlot reports whether n is an HTML slot element that is in a shadow tree,
// so that it takes assigned nodes. A slot anywhere else is an ordinary
// element.
func (n Node) IsSlot() bool {
	return n.Kind() == ElementNode && n.isSlotElement() && n.ContainingShadowRoot().Valid()
}

// AssignedSlot returns the slot an element or text node is assigned to, and
// the zero Node when it has none (DOM Standard, "find a slot" with the open
// flag unset: a closed root's slots count).
func (n Node) AssignedSlot() Node {
	if n.doc == nil {
		return Node{}
	}
	t := n.doc.slotTab()
	if t == nil {
		return Node{}
	}
	if s, ok := t.slotOf[n.id]; ok {
		return Node{n.doc, s}
	}
	return Node{}
}

// AssignedNodes iterates over the nodes assigned to a slot, elements and
// text, in the order of the host's children. With flatten (DOM Standard,
// "find flattened slottables") a slot with nothing assigned yields its own
// slottable children instead, and an assigned slot is replaced by its
// flattened nodes. A node that is not a slot in a shadow tree yields nothing.
// The walk uses no recursion.
func (n Node) AssignedNodes(flatten bool) iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if !n.IsSlot() {
			return
		}
		d := n.doc
		t := d.slotTab()
		if !flatten {
			for _, c := range t.assigned[n.id] {
				if !yield(Node{d, c}) {
					return
				}
			}
			return
		}
		type cur struct {
			list []int32 // assigned nodes, or nil to walk children
			i    int
			next int32
		}
		var stack []cur
		push := func(slot int32) {
			if l := t.assigned[slot]; len(l) > 0 {
				stack = append(stack, cur{list: l})
				return
			}
			stack = append(stack, cur{next: d.nodes[slot].first})
		}
		push(n.id)
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			var c int32 = -1
			if top.list != nil {
				if top.i >= len(top.list) {
					stack = stack[:len(stack)-1]
					continue
				}
				c = top.list[top.i]
				top.i++
			} else {
				for top.next >= 0 {
					k := d.nodes[top.next].kind
					if k == ElementNode || k == TextNode {
						c = top.next
						top.next = d.nodes[c].next
						break
					}
					top.next = d.nodes[top.next].next
				}
				if c < 0 {
					stack = stack[:len(stack)-1]
					continue
				}
			}
			if cn := (Node{d, c}); cn.IsSlot() {
				if len(stack) > maxFlatDepth {
					return
				}
				push(c)
				continue
			}
			if !yield(Node{d, c}) {
				return
			}
		}
	}
}

// maxFlatDepth bounds how many slots deep AssignedNodes follows slots
// assigned to slots, so a hostile page cannot make the stack grow with its
// depth.
const maxFlatDepth = 1 << 16

// --- the flat tree (CSS Shadow 1, flattening the DOM) ---

// FlatParent returns the parent of n in the flat tree, which rendering and
// inheritance use: the host for a child of a shadow root, the slot for an
// assigned node, and otherwise the parent. It is the zero Node for the root
// of the tree, for a shadow root, and for a node the flat tree leaves out:
// a light child of a host that no slot takes, and the fallback content of a
// slot that has assigned nodes.
func (n Node) FlatParent() Node {
	if n.doc == nil {
		return Node{}
	}
	d := n.doc
	r := n.rec()
	if r.kind == ShadowRootNode {
		return Node{}
	}
	p := r.parent
	if p < 0 {
		return Node{}
	}
	pr := &d.nodes[p]
	switch {
	case pr.kind == ShadowRootNode:
		return d.h(pr.aux)
	case pr.kind != ElementNode || d.slots == nil:
		return d.h(p)
	}
	if d.rootID(p) >= 0 {
		// A light child of a host: in the flat tree only through a slot.
		return n.AssignedSlot()
	}
	if (Node{d, p}).IsSlot() {
		if t := d.slotTab(); len(t.assigned[p]) > 0 {
			return Node{}
		}
	}
	return d.h(p)
}

// FlatNextSibling returns the node after n among its flat parent's children,
// and the zero Node when n is the last or is not in the flat tree. It takes
// constant time, so a walk that steps by sibling stays linear.
func (n Node) FlatNextSibling() Node { return n.flatSibling(true) }

// FlatPrevSibling returns the node before n among its flat parent's children,
// and the zero Node when n is the first or is not in the flat tree.
func (n Node) FlatPrevSibling() Node { return n.flatSibling(false) }

func (n Node) flatSibling(next bool) Node {
	f := n.FlatParent()
	if !f.Valid() {
		return Node{}
	}
	d := n.doc
	if t := d.slotTab(); t != nil && t.slotOf[n.id] == f.id && d.nodes[n.id].parent != f.id {
		l, i := t.assigned[f.id], int(t.pos[n.id])
		if next {
			i++
		} else {
			i--
		}
		if i < 0 || i >= len(l) {
			return Node{}
		}
		return d.h(l[i])
	}
	if next {
		return d.h(d.nodes[n.id].next)
	}
	return d.h(d.nodes[n.id].prev)
}

// FlatChildren iterates over the children of n in the flat tree: a host's
// shadow root children (its light children are not its flat children), a
// slot's assigned nodes, or its own children when none are assigned, and for
// any other node its children. Text, comments and elements all appear; a
// consumer that renders skips what it does not draw.
func (n Node) FlatChildren() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if n.doc == nil {
			return
		}
		list, first := n.flatKids()
		if list != nil {
			for _, c := range list {
				if !yield(Node{n.doc, c}) {
					return
				}
			}
			return
		}
		for c := first; c >= 0; c = n.doc.nodes[c].next {
			if !yield(Node{n.doc, c}) {
				return
			}
		}
	}
}

// flatKids returns the flat children of n as either a list (assigned nodes)
// or the head of a sibling chain.
func (n Node) flatKids() (list []int32, first int32) {
	d := n.doc
	r := n.rec()
	if d.slots != nil && r.kind == ElementNode {
		if root := d.rootID(n.id); root >= 0 {
			return nil, d.nodes[root].first
		}
		if n.IsSlot() {
			if l := d.slotTab().assigned[n.id]; len(l) > 0 {
				return l, -1
			}
		}
	}
	return nil, r.first
}

// FlatDescendants iterates over the descendants of n in the flat tree in
// pre-order, not including n. It keeps its own stack, so depth costs memory
// proportional to the deepest flat path and never recursion.
func (n Node) FlatDescendants() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if n.doc == nil {
			return
		}
		type cur struct {
			list []int32
			i    int
			next int32
		}
		d := n.doc
		var stack []cur
		open := func(x Node) {
			l, f := x.flatKids()
			stack = append(stack, cur{list: l, next: f})
		}
		open(n)
		for len(stack) > 0 {
			top := &stack[len(stack)-1]
			var c int32 = -1
			if top.list != nil {
				if top.i >= len(top.list) {
					stack = stack[:len(stack)-1]
					continue
				}
				c = top.list[top.i]
				top.i++
			} else {
				if top.next < 0 {
					stack = stack[:len(stack)-1]
					continue
				}
				c = top.next
				top.next = d.nodes[c].next
			}
			cn := Node{d, c}
			if !yield(cn) {
				return
			}
			if d.nodes[c].kind == ElementNode {
				open(cn)
			}
		}
	}
}
