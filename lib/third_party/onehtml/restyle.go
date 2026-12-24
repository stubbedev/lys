package onehtml

import (
	"errors"
	"maps"
	"slices"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
)

// ErrStaleChanges is returned by [Styles.Restyle] for a change set that does
// not start from the snapshot the styles were computed for.
var ErrStaleChanges = errors.New("onehtml: the change set does not start from the document of these styles")

// maxDirty bounds the elements one restyle marks one by one. Past it the work
// of finding them costs more than computing the styles again on demand, so
// every style is dropped instead.
const maxDirty = 4096

// Restyle returns the styles of the snapshot a commit produced, given the
// change set of that commit. Computed styles of elements the edit cannot have
// reached are kept; the others are computed again when they are read. Every
// style it gives is the one a fresh [Document.Style] on the new snapshot
// would give.
//
// What an edit reaches depends on what the style rules read. A class, id or
// attribute change reaches the element, and from there only as far as some
// selector looks: ancestors' descendants, following siblings, or the elements
// a :has() is on. An inserted, removed or moved node reaches the siblings and
// parent that structural pseudo-classes (:nth-child(), :first-child, :empty,
// the + and ~ combinators, :has()) can see. A change to a <style>, <link> or
// <base> element, or to the text of a <style>, gathers the style sources again;
// so does passing options, which replace those of the original call. When the
// reach is too wide to follow, all styles are dropped, which is always correct.
//
// The interaction state (focus, hover, active) carries over: the nodes the
// context names are looked up in the new snapshot, and if one is gone or the
// elements it affects differ, styles are computed again from scratch.
//
// Pseudo-element styles ([Styles.PseudoStyle]) are never cached: each is built
// from the rules of the new snapshot and the element's style, so they follow
// the element and are always the ones a fresh call would give.
//
// The receiver stays valid and keeps describing the old snapshot. Restyle
// returns [ErrStaleChanges] when cs does not start at that snapshot.
func (s *Styles) Restyle(cs *ChangeSet, opts ...StyleOption) (*Styles, error) {
	if !s.ok() || cs == nil || cs.Old != s.doc {
		return nil, ErrStaleChanges
	}
	d := cs.New
	if d == s.doc {
		return s, nil
	}
	ctx := s.ctx
	ctx.Focus, ctx.Hover, ctx.Active = s.carry(ctx.Focus, d), s.carry(ctx.Hover, d), s.carry(ctx.Active, d)
	if d.slots != nil || s.doc.slots != nil {
		// Slot assignment and the flat tree decide who inherits from whom, and
		// the sensitivity map follows the light tree only: restyle in full.
		return d.styleWith(ctx, s.eng.cfg), nil
	}
	if len(opts) > 0 {
		cfg := &styleConfig{}
		for _, f := range opts {
			if f != nil {
				f(cfg)
			}
		}
		return d.styleWith(ctx, cfg), nil
	}
	if sheetsChanged(cs) {
		return d.styleWith(ctx, s.eng.cfg), nil
	}
	ns := newStyles(d, ctx, s.eng)
	if s.eng.cq {
		// A container's type and name decide which @container rules reach
		// the elements below it, and the sensitivity map does not follow them.
		return ns, nil
	}
	if !sameIDs(ns.focusWithin, s.focusWithin) || !sameIDs(ns.hover, s.hover) || !sameIDs(ns.active, s.active) {
		return ns, nil
	}
	dirty := &dirtySet{d: d, old: s.doc, sens: s.eng.engineSens()}
	for i := range cs.Changes {
		dirty.change(&cs.Changes[i])
		if dirty.full {
			return ns, nil
		}
	}
	ns.carryOver(s, dirty, nil)
	return ns, nil
}

func (ns *Styles) carryOver(s *Styles, dirty *dirtySet, touched []int32) []int32 {
	d := ns.doc
	s.mu.Lock()
	copy(ns.styles, s.styles)
	s.mu.Unlock()
	// Everything an edit removed or placed anew starts over.
	for _, id := range dirty.tree {
		touched = ns.dropSubtree(id, touched)
	}
	// What recomputes to the very same style leaves its descendants alone,
	// because the table hands out one style for one parent and one set of
	// winning declarations.
	own := make([]int32, 0, len(dirty.self))
	for id := range dirty.self {
		own = append(own, id)
	}
	slices.SortFunc(own, func(a, b int32) int { return cmp32(int32(d.depth(a)), int32(d.depth(b))) })
	ns.mu.Lock()
	defer ns.mu.Unlock()
	for _, id := range own {
		touched = append(touched, id)
		old := ns.styles[id]
		if old == nil {
			continue // never computed, or dropped with an ancestor: nothing below it is kept either
		}
		ns.styles[id] = nil
		if ns.get(id) != old {
			touched = ns.dropBelow(id, touched)
		}
	}
	return touched
}

// WithInteraction returns the styles for ctx, a context that differs from
// the receiver's in its interaction state alone (Focus, FocusSource, Hover,
// Active), and the elements whose computed style may differ from the
// receiver's, each once, in document order. Every other element keeps the
// style the receiver computed. all is true where any element may differ: ctx
// differs in more than the interaction state, or the rules read the state
// further than the elements it moved between can be followed; touched is
// then nil.
//
// Which elements the state reaches is what [Styles.Restyle] follows for an
// attribute: the elements whose state changed, and as far from them as a
// selector reading that state looks.
func (s *Styles) WithInteraction(ctx StyleContext) (ns *Styles, touched []Node, all bool) {
	if !s.ok() {
		return nil, nil, true
	}
	if !s.ctx.sameBesidesInteraction(ctx) || s.doc.slots != nil || s.eng.cq {
		return s.WithContext(ctx), nil, true
	}
	ns = newStyles(s.doc, ctx, s.eng)
	dirty := &dirtySet{d: s.doc, old: s.doc, sens: s.eng.engineSens()}
	dirty.flipped(s.hover, ns.hover, StateHover)
	dirty.flipped(s.active, ns.active, StateActive)
	dirty.flipped(s.focusWithin, ns.focusWithin, StateFocusWithin)
	if from, to := s.focused(), ns.focused(); from != to {
		for _, st := range [...]InteractionState{StateFocus, StateFocusVisible} {
			dirty.flip(from, st)
			dirty.flip(to, st)
		}
	} else if s.ctx.FocusSource != ctx.FocusSource {
		dirty.flip(to, StateFocusVisible)
	}
	if dirty.full {
		return ns, nil, true
	}
	ids := ns.carryOver(s, dirty, nil)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	touched = make([]Node, 0, len(ids))
	for _, id := range ids {
		if s.doc.nodes[id].kind == ElementNode {
			touched = append(touched, Node{s.doc, id})
		}
	}
	return ns, touched, false
}

func (c StyleContext) sameBesidesInteraction(o StyleContext) bool {
	if c.Containers != nil || o.Containers != nil || !c.Forms.equal(o.Forms) {
		return false
	}
	c.Focus, c.FocusSource, c.Hover, c.Active, c.Forms = Node{}, 0, Node{}, Node{}, FormStates{}
	o.Focus, o.FocusSource, o.Hover, o.Active, o.Forms = Node{}, 0, Node{}, Node{}, FormStates{}
	return c == o
}

func (s *Styles) focused() int32 {
	if s.ctx.Focus.doc != s.doc || s.ctx.Focus.Kind() != ElementNode {
		return -1
	}
	return s.ctx.Focus.id
}

func (ds *dirtySet) flipped(from, to map[int32]bool, st InteractionState) {
	for id := range from {
		if !to[id] {
			ds.flip(id, st)
		}
	}
	for id := range to {
		if !from[id] {
			ds.flip(id, st)
		}
	}
}

func (ds *dirtySet) flip(id int32, st InteractionState) {
	m := ds.sens.state[st]
	if id < 0 || m == nil {
		return
	}
	ds.addSelf(id)
	ds.reach(id, *m)
}

// carry finds an element named by the interaction state in the new snapshot.
func (s *Styles) carry(n Node, d *Document) Node {
	if n.doc == nil || n.doc == d {
		return n
	}
	if n.doc != s.doc || int(n.id) >= len(d.nodes) || d.nodes[n.id].kind != ElementNode {
		return Node{}
	}
	var own map[int32]int32
	if !isAttached(d, n.id, &own) {
		return Node{}
	}
	return Node{d, n.id}
}

func sameIDs(a, b map[int32]bool) bool {
	return maps.Equal(a, b)
}

// depth counts the ancestors of id.
func (d *Document) depth(id int32) int {
	n := 0
	for p := d.nodes[id].parent; p >= 0 && n <= len(d.nodes); p = d.nodes[p].parent {
		n++
	}
	return n
}

// dropSubtree forgets the styles of id and everything below it, appending
// them to dropped.
func (s *Styles) dropSubtree(id int32, dropped []int32) []int32 {
	if int(id) >= len(s.styles) {
		return dropped
	}
	s.styles[id] = nil
	return s.dropBelow(id, append(dropped, id))
}

// dropBelow forgets the styles of everything below id, walking the subtree
// without recursion, appending them to dropped.
func (s *Styles) dropBelow(id int32, dropped []int32) []int32 {
	d := s.doc
	for c := d.nodes[id].first; c >= 0; {
		if int(c) < len(s.styles) {
			s.styles[c] = nil
			dropped = append(dropped, c)
		}
		if f := d.nodes[c].first; f >= 0 {
			c = f
			continue
		}
		for c >= 0 && c != id && d.nodes[c].next < 0 {
			c = d.nodes[c].parent
		}
		if c < 0 || c == id {
			return dropped
		}
		c = d.nodes[c].next
	}
	return dropped
}

// sheetsChanged reports whether a commit touched what the style sources are
// gathered from: a <style>, <link> or <base> element, or the text of a <style>.
func sheetsChanged(cs *ChangeSet) bool {
	for i := range cs.Changes {
		ch := &cs.Changes[i]
		n := ch.Node
		r := n.rec()
		switch {
		case ch.Kind&ChangeAttributes != 0 && isSheetSource(n):
			return true
		case ch.Kind&ChangeChildren != 0 && r.kind == ElementNode && r.name == atom.Style:
			return true
		case ch.Kind&ChangeText != 0:
			if p := r.parent; p >= 0 && n.doc.nodes[p].kind == ElementNode && n.doc.nodes[p].name == atom.Style {
				return true
			}
		case ch.Kind&(ChangeAdded|ChangeRemoved|ChangeMoved) != 0:
			if p := r.parent; p >= 0 && n.doc.nodes[p].kind == ElementNode && n.doc.nodes[p].name == atom.Style {
				return true
			}
			if hasSheetSource(n) {
				return true
			}
		}
	}
	return false
}

func isSheetSource(n Node) bool {
	r := n.rec()
	return r.kind == ElementNode && (r.name == atom.Style || (r.ns == HTML && (r.name == atom.Link || r.name == atom.Base)))
}

// hasSheetSource reports whether n or anything below it is a style source.
func hasSheetSource(n Node) bool {
	if isSheetSource(n) {
		return true
	}
	for c := range n.Descendants() {
		if isSheetSource(c) {
			return true
		}
	}
	return false
}

// dirtySet collects the elements an edit can have reached: self for those
// whose rule matching or declarations may differ, tree for subtrees to forget
// whole.
type dirtySet struct {
	d, old *Document
	sens   *sensitivity
	self   map[int32]struct{}
	tree   []int32
	full   bool
}

func (ds *dirtySet) addSelf(id int32) {
	if id < 0 || ds.d.nodes[id].kind != ElementNode {
		return
	}
	if ds.self == nil {
		ds.self = map[int32]struct{}{}
	}
	ds.self[id] = struct{}{}
	ds.check()
}

func (ds *dirtySet) addTree(id int32) {
	if id < 0 || int(id) >= len(ds.d.nodes) {
		return
	}
	ds.tree = append(ds.tree, id)
	ds.check()
}

func (ds *dirtySet) check() {
	if len(ds.self)+len(ds.tree) > maxDirty {
		ds.full = true
	}
}

func (ds *dirtySet) mark(id int32, sub bool) {
	if sub {
		ds.addTree(id)
	} else {
		ds.addSelf(id)
	}
}

// elemNext and elemPrev find the neighbouring element of a node, or -1.
func elemNext(d *Document, id int32) int32 {
	for x := d.nodes[id].next; x >= 0; x = d.nodes[x].next {
		if d.nodes[x].kind == ElementNode {
			return x
		}
	}
	return -1
}

func elemPrev(d *Document, id int32) int32 {
	for x := d.nodes[id].prev; x >= 0; x = d.nodes[x].prev {
		if d.nodes[x].kind == ElementNode {
			return x
		}
	}
	return -1
}

// attachedIn reports whether id is an element of d under parent p.
func (ds *dirtySet) under(id, p int32) bool {
	return id >= 0 && int(id) < len(ds.d.nodes) && ds.d.nodes[id].parent == p && ds.d.nodes[id].kind == ElementNode
}

func (ds *dirtySet) change(ch *Change) {
	d := ds.d
	switch {
	case ch.Kind&ChangeRemoved != 0:
		n := ch.Node // of the old snapshot
		ds.addTree(n.id)
		ds.structure(ds.old, n.id, ds.old.nodes[n.id].parent)
	case ch.Kind&ChangeAdded != 0:
		ds.addTree(ch.Node.id)
		ds.structure(d, ch.Node.id, d.nodes[ch.Node.id].parent)
	default:
		id := ch.Node.id
		if ch.Kind&ChangeMoved != 0 {
			ds.addTree(id)
			ds.structure(d, id, d.nodes[id].parent)
			// Where it was: the old neighbours and parent.
			ds.structure(ds.old, id, ds.old.nodes[id].parent)
		}
		if ch.Kind&ChangeText != 0 {
			ds.textChange(id)
		}
		if ch.Kind&ChangeAttributes != 0 {
			ds.attributes(id, ch)
		}
	}
}

// attributes handles an element whose attributes changed.
func (ds *dirtySet) attributes(id int32, ch *Change) {
	s := ds.sens
	if s.fullAny {
		ds.full = true
		return
	}
	ds.addSelf(id) // its own rules, style attribute and presentational hints
	var reach mention
	note := func(m *mention) {
		if m == nil {
			return
		}
		reach.sub = reach.sub || m.sub
		reach.sib = reach.sib || m.sib
		reach.sibAll = reach.sibAll || m.sibAll
		reach.has = reach.has || m.has
	}
	for _, a := range ch.Attrs {
		if a.Namespace != NoNamespace && a.Namespace != XML {
			continue
		}
		name := asciiLowerString(a.Name)
		note(s.attr[name])
		switch name {
		case "class":
			for _, tok := range changedTokens(a.Old, a.New) {
				note(s.class[tok])
			}
		case "id":
			if a.HadOld {
				note(s.id[asciiLowerString(a.Old)])
			}
			if a.HasNew {
				note(s.id[asciiLowerString(a.New)])
			}
		case "border", "bordercolor":
			// The cells take hints from both ([Node.PlainBorders]).
			reach.sub = reach.sub || ds.d.h(id).Is("table")
		}
	}
	ds.reach(id, reach)
}

// reach marks what the change of a class, id or attribute read by a selector
// at the given places can affect around element id.
func (ds *dirtySet) reach(id int32, m mention) {
	d := ds.d
	if m.sub {
		ds.addTree(id)
	}
	if m.sib {
		for f := elemNext(d, id); f >= 0; f = elemNext(d, f) {
			ds.mark(f, m.sub)
		}
	}
	if m.sibAll {
		p := d.nodes[id].parent
		if p >= 0 {
			for c := d.nodes[p].first; c >= 0; c = d.nodes[c].next {
				if d.nodes[c].kind == ElementNode {
					ds.mark(c, m.sub)
				}
			}
		}
	}
	if m.has {
		ds.hasReach(id)
	}
}

// hasReach marks the elements a :has() can look at element id from: its
// ancestors, and with sibling combinators inside, the preceding siblings of it
// and of them.
func (ds *dirtySet) hasReach(id int32) {
	if ds.sens.hasOuter {
		ds.full = true
		return
	}
	d := ds.d
	for x := id; x >= 0 && d.nodes[x].kind == ElementNode && !ds.full; x = d.nodes[x].parent {
		if x != id {
			ds.addSelf(x)
		}
		if ds.sens.hasSibling {
			for f := elemPrev(d, x); f >= 0; f = elemPrev(d, f) {
				ds.addSelf(f)
			}
		}
	}
}

// hasFrom is hasReach for a change among the children of p: p itself can see
// it, and with sibling combinators inside :has(), so can p's children before it.
func (ds *dirtySet) hasFrom(p int32) {
	if ds.sens.hasOuter {
		ds.full = true
		return
	}
	d := ds.d
	ds.addSelf(p)
	if ds.sens.hasSibling {
		for c := d.nodes[p].first; c >= 0; c = d.nodes[c].next {
			ds.addSelf(c)
		}
	}
	ds.hasReach(p)
}

// textChange handles a text node whose data changed: only :empty, :has() and
// :dir() can notice.
func (ds *dirtySet) textChange(id int32) {
	ds.parentChange(ds.d.nodes[id].parent)
}

// structure handles a node that came, went or moved under parent p in the
// snapshot doc. Neighbours are looked up in the snapshot the position is from.
func (ds *dirtySet) structure(doc *Document, id, p int32) {
	if p < 0 {
		return
	}
	d := ds.d
	s := ds.sens
	if s.fullAny {
		ds.full = true
		return
	}
	if d.nodes[p].kind == DocumentNode && doc.nodes[id].kind == ElementNode {
		ds.full = true // the root element came or went
		return
	}
	isElem := doc.nodes[id].kind == ElementNode
	ds.parentChange(p)
	if !isElem || ds.full {
		return
	}
	// Siblings, as seen by the new snapshot around the position.
	nextN, prevN := int32(-1), int32(-1)
	if x := elemNext(doc, id); x >= 0 && ds.under(x, p) {
		nextN = x
	}
	if x := elemPrev(doc, id); x >= 0 && ds.under(x, p) {
		prevN = x
	}
	if s.nth.on {
		for c := d.nodes[p].first; c >= 0; c = d.nodes[c].next {
			if d.nodes[c].kind == ElementNode {
				ds.mark(c, s.nth.sub)
			}
		}
	}
	if s.firstEnd.on {
		first, last := int32(-1), int32(-1)
		for c := d.nodes[p].first; c >= 0; c = d.nodes[c].next {
			if d.nodes[c].kind == ElementNode {
				first = c
				break
			}
		}
		for c := d.nodes[p].last; c >= 0; c = d.nodes[c].prev {
			if d.nodes[c].kind == ElementNode {
				last = c
				break
			}
		}
		for _, x := range []int32{first, elemNext0(d, first), last, elemPrev0(d, last), prevN, nextN} {
			ds.mark(x, s.firstEnd.sub)
		}
		if s.firstEnd.sib {
			for c := d.nodes[p].first; c >= 0; c = d.nodes[c].next {
				if d.nodes[c].kind == ElementNode {
					ds.mark(c, s.firstEnd.sub)
				}
			}
		}
	}
	if s.sibAdj.on {
		ds.mark(nextN, s.sibAdj.sub)
	}
	if s.sibGen.on || s.sibAdj.sib || s.sibGen.sib {
		sub := s.sibGen.sub || s.sibAdj.sub
		for f := nextN; f >= 0; f = elemNext(d, f) {
			ds.mark(f, sub)
		}
	}
}

func elemNext0(d *Document, id int32) int32 {
	if id < 0 {
		return -1
	}
	return elemNext(d, id)
}

func elemPrev0(d *Document, id int32) int32 {
	if id < 0 {
		return -1
	}
	return elemPrev(d, id)
}

// parentChange is what a change among the children of p (or in the text of
// one) means for the elements that read the children: p for :empty, the
// ancestors for :has(), elements whose direction follows their text for
// :dir(), and a fieldset, which looks for its first legend.
func (ds *dirtySet) parentChange(p int32) {
	d := ds.d
	s := ds.sens
	if p < 0 || d.nodes[p].kind != ElementNode {
		return
	}
	if s.empty.on {
		ds.mark(p, s.empty.sub)
	}
	if s.usesHas {
		ds.hasFrom(p)
	}
	if s.usesDir {
		for x := p; x >= 0 && d.nodes[x].kind == ElementNode; x = d.nodes[x].parent {
			if d.nodes[x].name == atom.Bdi {
				ds.addTree(x)
				continue
			}
			if v, ok := d.h(x).Get("dir"); ok && asciiLowerString(v) == "auto" {
				ds.addTree(x)
			}
		}
	}
	if s.usesFieldse && d.nodes[p].name == atom.Fieldset {
		ds.addTree(p)
	}
}

// changedTokens lists the class names that are in only one of two class
// attribute values, ASCII lower-cased.
func changedTokens(a, b string) []string {
	ta, tb := splitClasses(a), splitClasses(b)
	var out []string
	for _, x := range ta {
		if !slices.Contains(tb, x) {
			out = append(out, x)
		}
	}
	for _, x := range tb {
		if !slices.Contains(ta, x) {
			out = append(out, x)
		}
	}
	return out
}

func splitClasses(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		for i < len(s) && isASCIISpace(s[i]) {
			i++
		}
		j := i
		for j < len(s) && !isASCIISpace(s[j]) {
			j++
		}
		if j > i {
			out = append(out, asciiLowerString(s[i:j]))
		}
		i = j
	}
	return out
}
