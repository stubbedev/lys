package onerender

import (
	"errors"
	"iter"
)

// Errors returned by a [Builder].
var (
	// ErrBadNode is returned for a handle that names no live node: the zero
	// handle, a node that was removed, or a handle of another builder.
	ErrBadNode = errors.New("onerender: no such node")
	// ErrBadTag is returned for an element name that is empty or not made of
	// letters, digits, "-", "_", "." and ":", starting with a letter.
	ErrBadTag = errors.New("onerender: invalid element name")
	// ErrTreeLimit is returned when a node, its depth or its text would pass the
	// tree limits in [Limits]. The node is dropped and the tree is unchanged.
	// It matches [ErrLimit].
	ErrTreeLimit error = &limitError{"onerender: tree limit reached"}
	// ErrCycle is returned by [Builder.Move] when the new parent is the node
	// itself or lies inside it.
	ErrCycle = errors.New("onerender: a node cannot move into itself")
	// ErrNotElement is returned when an operation needs an element and got a
	// text node.
	ErrNotElement = errors.New("onerender: not an element")
)

// BuildNode is a handle to a node of a [Builder]. The zero value names no
// node. A handle stays valid until its node is removed; the slot is then
// reused, but a stale handle is never mistaken for the new node.
type BuildNode struct {
	idx int32
	gen uint32
}

// NodeStates is a set of element states a builder node can be in. A node in
// a state takes the style declared for that state on top of its own
// declaration, in the order focus, hover, active: active wins.
type NodeStates uint8

// The element states.
const (
	StateFocus NodeStates = 1 << iota
	StateHover
	StateActive
)

// Has reports whether every state of o is in s.
func (s NodeStates) Has(o NodeStates) bool { return s&o == o }

// ControlKind says which native form control a builder element is.
type ControlKind uint8

// The control kinds. The part kinds ([ControlRangeThumb], [ControlSelectPopup])
// mark nodes a markup page draws inside the control: they take part in the
// tree and its paths but make no box of their own.
const (
	ControlNone ControlKind = iota
	ControlTextField
	ControlPassword
	ControlButtonInput
	ControlCheckbox
	ControlRadio
	ControlRange
	ControlTextarea
	ControlButton
	ControlSelectMenu
	ControlSelectList
	ControlProgress
	ControlMeter
	ControlOption
	ControlFieldset
	ControlLegend
	ControlRangeThumb
	ControlSelectPopup
)

var controlKindNames = [...]string{"", "textfield", "password", "button-input", "checkbox", "radio", "range", "textarea",
	"button", "select-menu", "select-list", "progress", "meter", "option", "fieldset", "legend", "range-thumb", "select-popup"}

// String returns the kind's name ("textfield", "select-menu", ...), "" for
// [ControlNone].
func (k ControlKind) String() string {
	if int(k) < len(controlKindNames) {
		return controlKindNames[k]
	}
	return ""
}

// ParseControlKind is the inverse of [ControlKind.String].
func ParseControlKind(s string) (ControlKind, bool) {
	for i, n := range controlKindNames {
		if n == s && i > 0 {
			return ControlKind(i), true
		}
	}
	return ControlNone, false
}

// ControlStates is a set of states a control is in.
type ControlStates uint16

// The control states.
const (
	ControlChecked ControlStates = 1 << iota
	ControlIndeterminate
	ControlDisabled
	ControlReadOnly
	ControlMeterSuboptimum
	ControlMeterBad
	ControlPressed
	ControlOpen
)

var controlStateNames = [...]string{"checked", "indeterminate", "disabled", "read-only", "meter-suboptimum", "meter-bad", "pressed", "open"}

// String lists the set states, separated by spaces.
func (s ControlStates) String() string {
	out := ""
	for i, n := range controlStateNames {
		if s&(1<<i) != 0 {
			if out != "" {
				out += " "
			}
			out += n
		}
	}
	return out
}

// ParseControlState returns the state a name ("checked", "read-only", ...)
// stands for.
func ParseControlState(s string) (ControlStates, bool) {
	for i, n := range controlStateNames {
		if n == s {
			return 1 << i, true
		}
	}
	return 0, false
}

// Control describes the native control an element is. The element's tag
// decides what the control is made of (input, textarea, select, ...);
// the kind says what it is for.
type Control struct {
	Kind   ControlKind
	States ControlStates
	// Fraction, between 0 and 1, is the value of a range, progress or meter.
	Fraction float64
	// MaxLength, when above zero, is the most UTF-16 units the user can type
	// into a text field or textarea (the HTML maxlength attribute).
	MaxLength int
}

type bnode struct {
	gen    uint32
	live   bool
	isText bool
	tag    string
	text   string
	parent int32
	kids   []int32
	depth  int32

	decl       Declaration
	states     NodeStates
	stateStyle [3]*Declaration

	ctl        Control
	spanCols   int32
	spanRows   int32
	hasSpans   bool
	src        string
	hasSrc     bool
	natW, natH float64
	hasNatural bool
	name       string

	// what the document holds for this node
	dom      int32 // index in the shadow document, -1 for none
	applied  []declProp
	dirty    bool // attributes or text to bring up to date
	kidsDirt bool // the child list to bring up to date
	queued   bool
	synth    []int32 // document children made for the node alone (a select's options)
}

// A Builder holds a styled tree built without HTML, and the [Page] that shows
// it.
//
// It fills the engine's styled tree without HTML: where
// [Page.LoadDocument] reads a parsed document, a program builds the tree here
// with nodes, [Declaration]s, element states and native controls, edits it,
// and calls [Builder.Flush] to lay it out. Both front ends produce the same
// styled nodes, so a tree and the HTML it corresponds to lay out and paint
// alike.
//
// A tree has no user-agent style sheet: every element has the initial style
// ("display: inline") until a declaration says otherwise, so a block must say
// "display: block" and a table part its table display. The page's
// Options.NoUserAgentStyles is therefore always set.
//
// Edits are collected and applied by Flush, which restyles and relays out
// only what changed; the result equals building the final tree from scratch.
// A Builder is not safe for concurrent use. The zero Builder is not usable;
// make one with [NewBuilder].
type Builder struct {
	page   *Page
	nodes  []bnode
	free   []int32
	root   int32
	live   int
	text   int
	names  map[string]BuildNode
	queue  []int32
	moved  bool // a node moved since the last flush
	shadow shadow
}

// NewBuilder returns an empty builder whose page takes opts. The page's
// NoUserAgentStyles is set.
func NewBuilder(opts Options) *Builder {
	opts.NoUserAgentStyles, opts.keepFormLook = true, true
	b := &Builder{page: NewPage(opts), root: -1}
	b.page.owned = true
	b.nodes = make([]bnode, 1, 64) // slot 0 is never a node
	return b
}

// Page returns the page that shows the tree. It lays out and answers queries
// after [Builder.Flush]; the page's own document and tree methods belong to
// the builder, which reads and replaces them: [Page.LoadDocument] and
// [Page.Update] return [ErrOwned], and edits made to the page's [Tree] are
// not supported (the next flush may discard them).
func (b *Builder) Page() *Page { return b.page }

// note records, once, that a limit cut something off, in the page's
// diagnostics ([Page.Diagnostics]).
func (b *Builder) note(what string) { b.page.limitHit(what) }

// Count returns the number of live nodes.
func (b *Builder) Count() int { return b.live }

func (b *Builder) get(n BuildNode) *bnode {
	if n.idx <= 0 || int(n.idx) >= len(b.nodes) {
		return nil
	}
	x := &b.nodes[n.idx]
	if !x.live || x.gen != n.gen {
		return nil
	}
	return x
}

func (b *Builder) handle(idx int32) BuildNode { return BuildNode{idx, b.nodes[idx].gen} }

// Valid reports whether n names a live node of this builder.
func (b *Builder) Valid(n BuildNode) bool { return b.get(n) != nil }

func (b *Builder) alloc(x bnode) (int32, error) {
	if b.live >= b.page.limits.MaxTreeNodes {
		b.note("tree nodes")
		return 0, ErrTreeLimit
	}
	x.live, x.dom = true, -1
	x.dirty, x.kidsDirt = true, true
	if k := len(b.free); k > 0 {
		idx := b.free[k-1]
		b.free = b.free[:k-1]
		x.gen = b.nodes[idx].gen + 1
		b.nodes[idx] = x
		b.live++
		return idx, nil
	}
	x.gen = 1
	b.nodes = append(b.nodes, x)
	b.live++
	return int32(len(b.nodes) - 1), nil
}

func (b *Builder) queueNode(idx int32) {
	x := &b.nodes[idx]
	if !x.queued {
		x.queued = true
		b.queue = append(b.queue, idx)
	}
}

func (b *Builder) markAttrs(idx int32) {
	b.nodes[idx].dirty = true
	b.queueNode(idx)
}

func (b *Builder) markKids(idx int32) {
	b.nodes[idx].kidsDirt = true
	b.queueNode(idx)
}

// validTag reports whether s can name an element.
func validTag(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == ':'):
		default:
			return false
		}
	}
	return true
}

// AddRoot starts a new tree with root element tag, dropping the nodes there
// were. The root is usually "html" with "head" and "body" as its first two
// children, so that element paths equal those of the HTML page. Handles to
// the dropped nodes are stale.
func (b *Builder) AddRoot(tag string) (BuildNode, error) {
	if !validTag(tag) {
		return BuildNode{}, ErrBadTag
	}
	b.Clear()
	idx, err := b.alloc(bnode{tag: asciiLower(tag), parent: -1, depth: 1})
	if err != nil {
		return BuildNode{}, err
	}
	b.root = idx
	b.markAttrs(idx)
	b.shadow.rootDirty = true
	return b.handle(idx), nil
}

// Clear drops every node. The next tree starts with [Builder.AddRoot].
func (b *Builder) Clear() {
	for i := 1; i < len(b.nodes); i++ {
		x := &b.nodes[i]
		if x.live {
			gen := x.gen
			*x = bnode{gen: gen}
			b.free = append(b.free, int32(i))
		}
	}
	b.live, b.text, b.root = 0, 0, -1
	b.names = nil
	b.queue = b.queue[:0]
	b.shadow.reset = true
	b.shadow.rootDirty = true
}

// Root returns the root element, or the zero handle.
func (b *Builder) Root() BuildNode {
	if b.root <= 0 {
		return BuildNode{}
	}
	return b.handle(b.root)
}

func (b *Builder) addNode(parent, before BuildNode, x bnode) (BuildNode, error) {
	p := b.get(parent)
	if p == nil {
		return BuildNode{}, ErrBadNode
	}
	if p.isText {
		return BuildNode{}, ErrNotElement
	}
	at := len(p.kids)
	if before != (BuildNode{}) {
		if b.get(before) == nil || b.nodes[before.idx].parent != parent.idx {
			return BuildNode{}, ErrBadNode
		}
		at = b.indexIn(p, before.idx)
	}
	if int(p.depth)+1 > b.page.limits.MaxTreeDepth {
		b.note("tree depth")
		return BuildNode{}, ErrTreeLimit
	}
	if x.isText && b.text+len(x.text) > b.page.limits.MaxTreeText {
		b.note("tree text")
		return BuildNode{}, ErrTreeLimit
	}
	x.parent, x.depth = parent.idx, p.depth+1
	idx, err := b.alloc(x)
	if err != nil {
		return BuildNode{}, err
	}
	p = &b.nodes[parent.idx]
	p.kids = append(p.kids, 0)
	copy(p.kids[at+1:], p.kids[at:])
	p.kids[at] = idx
	if x.isText {
		b.text += len(x.text)
	}
	b.markKids(parent.idx)
	b.markAttrs(idx)
	b.refreshControlHost(parent.idx)
	return b.handle(idx), nil
}

func (b *Builder) indexIn(p *bnode, idx int32) int {
	for i, k := range p.kids {
		if k == idx {
			return i
		}
	}
	return len(p.kids)
}

// AddElement appends an element with the given tag (lower-cased) to parent's
// children.
func (b *Builder) AddElement(parent BuildNode, tag string) (BuildNode, error) {
	return b.InsertElement(parent, BuildNode{}, tag)
}

// InsertElement inserts an element before the child named by before, which
// must be a child of parent; the zero handle appends.
func (b *Builder) InsertElement(parent, before BuildNode, tag string) (BuildNode, error) {
	if !validTag(tag) {
		return BuildNode{}, ErrBadTag
	}
	return b.addNode(parent, before, bnode{tag: asciiLower(tag)})
}

// AddText appends a text node. Its style is its parent's.
func (b *Builder) AddText(parent BuildNode, text string) (BuildNode, error) {
	return b.InsertText(parent, BuildNode{}, text)
}

// InsertText inserts a text node before the child named by before.
func (b *Builder) InsertText(parent, before BuildNode, text string) (BuildNode, error) {
	return b.addNode(parent, before, bnode{isText: true, text: text})
}

// Move takes n out of its parent and puts it under parent before the child
// named by before (the zero handle appends). The root cannot move.
func (b *Builder) Move(n, parent, before BuildNode) error {
	x, p := b.get(n), b.get(parent)
	if x == nil || p == nil {
		return ErrBadNode
	}
	if p.isText {
		return ErrNotElement
	}
	if n.idx == b.root || x.parent < 0 {
		return ErrBadNode
	}
	for a := parent.idx; a >= 0; a = b.nodes[a].parent {
		if a == n.idx {
			return ErrCycle
		}
	}
	if before != (BuildNode{}) && (b.get(before) == nil || b.nodes[before.idx].parent != parent.idx || before == n) {
		return ErrBadNode
	}
	if int(p.depth)+b.height(n.idx) > b.page.limits.MaxTreeDepth {
		b.note("tree depth")
		return ErrTreeLimit
	}
	b.moved = true
	old := x.parent
	op := &b.nodes[old]
	op.kids = removeInt32(op.kids, n.idx)
	b.markKids(old)
	b.refreshControlHost(old)
	p = &b.nodes[parent.idx]
	at := len(p.kids)
	if before != (BuildNode{}) {
		at = b.indexIn(p, before.idx)
	}
	p.kids = append(p.kids, 0)
	copy(p.kids[at+1:], p.kids[at:])
	p.kids[at] = n.idx
	b.nodes[n.idx].parent = parent.idx
	b.setDepths(n.idx, p.depth+1)
	b.markKids(parent.idx)
	b.refreshControlHost(parent.idx)
	return nil
}

func removeInt32(s []int32, v int32) []int32 {
	for i, k := range s {
		if k == v {
			return append(s[:i], s[i+1:]...)
		}
	}
	return s
}

// height returns the number of levels of the subtree at idx, itself included.
func (b *Builder) height(idx int32) int {
	type fr struct {
		idx int32
		d   int
	}
	best := 0
	st := []fr{{idx, 1}}
	for len(st) > 0 {
		f := st[len(st)-1]
		st = st[:len(st)-1]
		if f.d > best {
			best = f.d
		}
		for _, k := range b.nodes[f.idx].kids {
			st = append(st, fr{k, f.d + 1})
		}
	}
	return best
}

func (b *Builder) setDepths(idx, d int32) {
	type fr struct{ idx, d int32 }
	st := []fr{{idx, d}}
	for len(st) > 0 {
		f := st[len(st)-1]
		st = st[:len(st)-1]
		b.nodes[f.idx].depth = f.d
		for _, k := range b.nodes[f.idx].kids {
			st = append(st, fr{k, f.d + 1})
		}
	}
}

// Remove takes n and everything below it out of the tree and frees their
// slots. Their names are forgotten. Removing the root empties the tree.
func (b *Builder) Remove(n BuildNode) error {
	x := b.get(n)
	if x == nil {
		return ErrBadNode
	}
	if n.idx == b.root {
		b.Clear()
		return nil
	}
	old := x.parent
	op := &b.nodes[old]
	op.kids = removeInt32(op.kids, n.idx)
	b.markKids(old)
	b.refreshControlHost(old)
	st := []int32{n.idx}
	for len(st) > 0 {
		i := st[len(st)-1]
		st = st[:len(st)-1]
		y := &b.nodes[i]
		st = append(st, y.kids...)
		if y.isText {
			b.text -= len(y.text)
		}
		if y.name != "" && b.names[y.name] == b.handle(i) {
			delete(b.names, y.name)
		}
		b.shadow.drop(y.dom)
		gen := y.gen
		*y = bnode{gen: gen}
		b.free = append(b.free, i)
		b.live--
	}
	return nil
}

// Parent returns the parent of n, or the zero handle for the root and for a
// stale handle.
func (b *Builder) Parent(n BuildNode) BuildNode {
	x := b.get(n)
	if x == nil || x.parent < 0 {
		return BuildNode{}
	}
	return b.handle(x.parent)
}

// Children iterates the children of n, elements and text, in order. The
// sequence is a snapshot: the tree may change while it runs.
func (b *Builder) Children(n BuildNode) iter.Seq[BuildNode] {
	return func(yield func(BuildNode) bool) {
		x := b.get(n)
		if x == nil {
			return
		}
		kids := append([]int32(nil), x.kids...)
		for _, k := range kids {
			if !yield(b.handle(k)) {
				return
			}
		}
	}
}

// Tag returns the element name of n, "" for a text node or a stale handle.
func (b *Builder) Tag(n BuildNode) string {
	if x := b.get(n); x != nil {
		return x.tag
	}
	return ""
}

// IsText reports whether n is a live text node.
func (b *Builder) IsText(n BuildNode) bool {
	x := b.get(n)
	return x != nil && x.isText
}

// Text returns the text of a text node.
func (b *Builder) Text(n BuildNode) string {
	if x := b.get(n); x != nil {
		return x.text
	}
	return ""
}

// SetText replaces the text of a text node.
func (b *Builder) SetText(n BuildNode, text string) error {
	x := b.get(n)
	if x == nil {
		return ErrBadNode
	}
	if !x.isText {
		return ErrNotElement
	}
	if nt := b.text - len(x.text) + len(text); nt > b.page.limits.MaxTreeText {
		b.note("tree text")
		return ErrTreeLimit
	}
	b.text += len(text) - len(x.text)
	x.text = text
	b.markAttrs(n.idx)
	b.refreshControlHost(x.parent)
	return nil
}

// SetName gives n a name, which [Builder.FindByName] finds. A name is
// unique: it moves from its previous holder. The empty name clears it.
func (b *Builder) SetName(n BuildNode, name string) {
	x := b.get(n)
	if x == nil {
		return
	}
	if x.name != "" && b.names[x.name] == n {
		delete(b.names, x.name)
	}
	x.name = name
	if name == "" {
		return
	}
	if b.names == nil {
		b.names = map[string]BuildNode{}
	}
	if prev, ok := b.names[name]; ok {
		if px := b.get(prev); px != nil {
			px.name = ""
		}
	}
	b.names[name] = n
}

// Name returns the name of n, or "".
func (b *Builder) Name(n BuildNode) string {
	if x := b.get(n); x != nil {
		return x.name
	}
	return ""
}

// FindByName returns the live node with the name.
func (b *Builder) FindByName(name string) (BuildNode, bool) {
	n, ok := b.names[name]
	if !ok || b.get(n) == nil {
		return BuildNode{}, false
	}
	return n, true
}

// SetDeclaration replaces the declaration of an element with a copy of d.
func (b *Builder) SetDeclaration(n BuildNode, d Declaration) {
	if x := b.get(n); x != nil && !x.isText {
		x.decl = d.Clone()
		b.markAttrs(n.idx)
	}
}

// declaration returns the live declaration of an element, nil for a text node
// or a stale handle. Edits through it must be followed by markAttrs.
func (b *Builder) declaration(n BuildNode) *Declaration {
	x := b.get(n)
	if x == nil || x.isText {
		return nil
	}
	return &x.decl
}

// EditDeclaration calls edit with the live declaration of an element and then
// marks the node changed, so that it is restyled by the next flush. The
// pointer is valid only during the call. A text node or a stale handle is
// left alone and edit is not called.
func (b *Builder) EditDeclaration(n BuildNode, edit func(*Declaration)) {
	if d := b.declaration(n); d != nil {
		edit(d)
		b.markAttrs(n.idx)
	}
}

// SetProperty declares one property on an element's declaration and reports
// whether the value was accepted; a rejected value changes nothing.
func (b *Builder) SetProperty(n BuildNode, property, value string) bool {
	x := b.get(n)
	if x == nil || x.isText {
		return false
	}
	ok := x.decl.TrySet(property, value)
	if ok {
		b.markAttrs(n.idx)
	}
	return ok
}

// SetStates sets the states n is in. See [NodeStates].
func (b *Builder) SetStates(n BuildNode, s NodeStates) {
	if x := b.get(n); x != nil && !x.isText {
		x.states = s & (StateFocus | StateHover | StateActive)
		b.markAttrs(n.idx)
	}
}

// States returns the states n is in.
func (b *Builder) States(n BuildNode) NodeStates {
	if x := b.get(n); x != nil {
		return x.states
	}
	return 0
}

func stateIndex(s NodeStates) int {
	switch s {
	case StateFocus:
		return 0
	case StateHover:
		return 1
	case StateActive:
		return 2
	}
	return -1
}

// SetStateStyle sets the declaration layered on n's own while it is in the
// state, which is one of [StateFocus], [StateHover] and [StateActive].
func (b *Builder) SetStateStyle(n BuildNode, state NodeStates, d Declaration) {
	x := b.get(n)
	i := stateIndex(state)
	if x == nil || x.isText || i < 0 {
		return
	}
	c := d.Clone()
	x.stateStyle[i] = &c
	b.markAttrs(n.idx)
}

// EditStateStyle calls edit with the declaration layered on n's own while it
// is in the state (an empty one when none was set) and then marks the node
// changed. The pointer is valid only during the call. A text node, a stale
// handle or a state that is not one of [StateFocus], [StateHover] and
// [StateActive] is left alone and edit is not called.
func (b *Builder) EditStateStyle(n BuildNode, state NodeStates, edit func(*Declaration)) {
	x := b.get(n)
	i := stateIndex(state)
	if x == nil || x.isText || i < 0 {
		return
	}
	if x.stateStyle[i] == nil {
		x.stateStyle[i] = new(Declaration)
	}
	edit(x.stateStyle[i])
	b.markAttrs(n.idx)
}

// SetControl makes an element a native control (or, with [ControlNone], an
// ordinary element again).
func (b *Builder) SetControl(n BuildNode, c Control) {
	x := b.get(n)
	if x == nil || x.isText {
		return
	}
	if c.Fraction < 0 || c.Fraction != c.Fraction {
		c.Fraction = 0
	} else if c.Fraction > 1 {
		c.Fraction = 1
	}
	x.ctl = c
	b.markAttrs(n.idx)
	b.markKids(n.idx)
	b.refreshControlHost(x.parent)
}

// Control returns the control n is.
func (b *Builder) Control(n BuildNode) Control {
	if x := b.get(n); x != nil {
		return x.ctl
	}
	return Control{}
}

// SetSpans sets the spans of a table cell (columns and rows; rows 0 reach the
// end of the row group), or the span of a col or colgroup (columns). Values
// below 1 count as 1 for columns; spans are capped at 1000 columns and 65534
// rows as in HTML.
func (b *Builder) SetSpans(n BuildNode, columns, rows int) {
	x := b.get(n)
	if x == nil || x.isText {
		return
	}
	x.spanCols, x.spanRows, x.hasSpans = int32(clampSpan(columns, 0, 1000)), int32(clampSpan(rows, 0, 65534)), true
	b.markAttrs(n.idx)
}

func clampSpan(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// SetSource sets the address of a replaced element's content (the src of an
// img). The page's resource resolver supplies the bytes.
func (b *Builder) SetSource(n BuildNode, src string) {
	if x := b.get(n); x != nil && !x.isText {
		x.src, x.hasSrc = src, true
		b.markAttrs(n.idx)
	}
}

// SetNaturalSize sets the natural size of a replaced element in px,
// overriding what its content would give. Non-positive or non-finite values
// clear it.
func (b *Builder) SetNaturalSize(n BuildNode, w, h float64) {
	x := b.get(n)
	if x == nil || x.isText {
		return
	}
	if !(w > 0 && h > 0) || w > 1e9 || h > 1e9 {
		x.natW, x.natH, x.hasNatural = 0, 0, false
	} else {
		x.natW, x.natH, x.hasNatural = w, h, true
	}
	b.markAttrs(n.idx)
}
