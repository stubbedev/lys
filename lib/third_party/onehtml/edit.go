package onehtml

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	u8 "unicode/utf8"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
)

// ErrEdit is matched by [errors.Is] for every [*EditError].
var ErrEdit = errors.New("onehtml: invalid edit")

// EditError reports an edit that cannot be made: a node of another
// document, a target of the wrong kind, a hierarchy the DOM forbids, an
// invalid name, or markup that does not fit the target. The document is
// unchanged.
type EditError struct {
	// Kind classifies the refusal; see [EditKind].
	Kind EditKind
	// Index is the position of the edit in the list given to
	// [Document.Apply], or -1 for an edit made through an [Editor].
	Index int
	// Op names the operation, for example "setAttribute".
	Op string
	// Reason says why the edit was refused.
	Reason string
	// Err is the underlying error when there is one, such as a
	// [*LimitError].
	Err error
}

// Error describes the refused edit.
func (e *EditError) Error() string {
	s := "onehtml: " + e.Op + ": " + e.Reason
	if e.Index >= 0 {
		s = fmt.Sprintf("onehtml: edit %d: %s: %s", e.Index, e.Op, e.Reason)
	}
	if e.Err != nil {
		s += ": " + e.Err.Error()
	}
	return s
}

// Is reports a match with [ErrEdit].
func (e *EditError) Is(target error) bool { return target == ErrEdit }

// Unwrap returns the underlying error, if any.
func (e *EditError) Unwrap() error { return e.Err }

func editErr(op, format string, args ...any) error {
	return &EditError{Index: -1, Op: op, Reason: fmt.Sprintf(format, args...)}
}

// editErrK is editErr with a kind.
func editErrK(k EditKind, op, format string, args ...any) error {
	return &EditError{Kind: k, Index: -1, Op: op, Reason: fmt.Sprintf(format, args...)}
}

// limitErr refuses an edit because a limit would be exceeded.
func editLimit(op, reason, limit string, max int) error {
	return &EditError{Kind: EditKindLimit, Index: -1, Op: op, Reason: reason, Err: &LimitError{limit, max}}
}

// lineage is what every snapshot of one parse shares. Attribute records and
// pooled text only ever grow, so a snapshot may append to the shared backing
// arrays when it is the newest owner of them, and then costs nothing to
// create beyond the node records.
type lineage struct {
	mu                sync.Mutex
	init              bool
	busy              bool
	attrsTip, poolTip int
}

// claim reports whether an editor starting from d may append in place.
func (l *lineage) claim(d *Document) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.init {
		l.attrsTip, l.poolTip, l.init = len(d.attrs), len(d.pool), true
	}
	if l.busy || l.attrsTip != len(d.attrs) || l.poolTip != len(d.pool) {
		return false
	}
	l.busy = true
	return true
}

// release ends a claim; a committed snapshot becomes the new tip.
func (l *lineage) release(committed *Document) {
	l.mu.Lock()
	if committed != nil {
		l.attrsTip, l.poolTip = len(committed.attrs), len(committed.pool)
	}
	l.busy = false
	l.mu.Unlock()
}

// Marks recorded for the nodes an edit touched; the change set is computed
// from them and from the difference between the two snapshots.
const (
	mInserted uint8 = 1 << iota // placed under a parent by an edit
	mDetached                   // taken from its parent by an edit
	mAttrs                      // attributes edited
	mText                       // character data edited
	mChildren                   // child list edited
)

// Limits for edits; they match the parser's defaults.
const (
	editMaxPool = 1<<30 - 1
)

// Editor makes edits to a document and commits them as new snapshots. It is
// the mutating face of the snapshot model: the document it was made from is
// never changed, and each [Editor.Commit] produces a new [Document] that
// shares the text, source map and attribute storage of the old one and has a
// copy of the node records (a single memory copy).
//
// Every method validates before it changes anything and returns an
// [*EditError] (or a [*LimitError]) when it refuses; a refused call leaves
// the pending edits as they were. Nodes passed in must belong to the
// editor's current document (the one it started from, or the latest commit)
// or be nodes the editor created; nodes of other snapshots are refused, and
// [Document.NodeAt] finds the same node in the current one. Reads of the
// pending state through a [Node] obtained from [Editor.Pending] see the edits
// made so far.
//
// Make one with [Document.Edit]; the zero Editor and a nil *Editor have no
// document and refuse every edit. An Editor is for one goroutine at a time.
// The documents it commits are safe for concurrent reads.
type Editor struct {
	base    *Document
	work    *Document // pending snapshot; nil until the first edit that changes something
	own     bool      // the work snapshot may append to the shared arrays
	baseLen int32
	marks   map[int32]uint8
	dynCopy bool // work has its own dynamic-name table
	lim     editorLimits
	// attrTotal is the number of attribute records in the pending snapshot,
	// kept only while MaxTotalAttributes is finite; -1 means not counted.
	attrTotal int
}

// Edit returns an [Editor] that starts from d. For a nil or zero Document the
// editor has nothing to edit: every edit through it is refused.
//
// Options set the editor's limits; see [WithEditorLimits].
func (d *Document) Edit(opts ...EditorOption) *Editor {
	if d.empty() {
		return &Editor{}
	}
	var c editorConfig
	for _, o := range opts {
		if o != nil {
			o(&c)
		}
	}
	return &Editor{base: d, lim: c.limits.resolve(), attrTotal: -1}
}

// usable reports whether e is an editor that has a document.
func (e *Editor) usable() bool { return e != nil && e.base != nil }

// Document returns the latest committed snapshot: the document the editor
// started from until the first [Editor.Commit]. It is nil for an editor that
// has none.
func (e *Editor) Document() *Document {
	if e == nil {
		return nil
	}
	return e.base
}

// Pending returns the document with the pending edits applied. It is the
// snapshot the next commit publishes; do not read it while editing from
// another goroutine, and do not keep reading it after further edits.
// Without pending edits it is [Editor.Document].
func (e *Editor) Pending() *Document {
	if e == nil {
		return nil
	}
	if e.work != nil {
		return e.work
	}
	return e.base
}

// HasPending reports whether edits have been made since the last commit.
func (e *Editor) HasPending() bool { return e != nil && e.work != nil }

// Discard drops the pending edits.
func (e *Editor) Discard() {
	if e == nil {
		return
	}
	if e.work != nil {
		e.base.lin.release(nil)
	}
	e.work, e.marks, e.dynCopy, e.attrTotal = nil, nil, false, -1
}

// begin makes the pending snapshot on the first change.
func (e *Editor) begin() *Document {
	if e.work != nil {
		return e.work
	}
	b := e.base
	w := new(Document)
	*w = *b
	w.gen = b.gen + 1
	if b.slots != nil {
		w.slots = &slotCell{}
	}
	w.nodes = make([]node, len(b.nodes), len(b.nodes)+len(b.nodes)/8+16)
	copy(w.nodes, b.nodes)
	e.own = b.lin.claim(b)
	if !e.own {
		w.attrs = append(make([]attrRec, 0, len(b.attrs)+len(b.attrs)/4+16), b.attrs...)
		w.pool = append(make([]byte, 0, len(b.pool)+len(b.pool)/4+64), b.pool...)
	}
	e.work = w
	e.baseLen = int32(len(b.nodes))
	e.dynCopy = false
	return w
}

func (e *Editor) mark(id int32, m uint8) {
	if e.marks == nil {
		e.marks = make(map[int32]uint8)
	}
	e.marks[id] |= m
}

// resolve checks that n belongs to the editor and returns its index.
func (e *Editor) resolve(op string, n Node) (int32, error) {
	if !e.usable() {
		return -1, editErr(op, "the editor has no document; make one with Document.Edit")
	}
	if n.doc == nil {
		return -1, editErr(op, "invalid node")
	}
	if n.doc != e.base && n.doc != e.work {
		return -1, editErrK(EditKindWrongDocument, op, "node belongs to another document or snapshot")
	}
	return n.id, nil
}

// --- strings, names ---

// pooled stores s in the pool and returns its reference.
func (e *Editor) pooled(op, s string) (strRef, error) {
	if len(s) > e.lim.maxValue {
		return strRef{}, editLimit(op, "value too long", LimitValue, e.lim.maxValue)
	}
	w := e.begin()
	if len(w.pool)+len(s) > editMaxPool {
		return strRef{}, editLimit(op, "text limit exceeded", LimitText, editMaxPool)
	}
	s = validUTF8(s)
	o := len(w.pool)
	w.pool = append(w.pool, s...)
	return strRef{uint32(o) | poolBit, uint32(len(s))}, nil
}

func validUTF8(s string) string {
	if u8.ValidString(s) {
		return s
	}
	return strings.ToValidUTF8(s, "\uFFFD")
}

// checkName refuses a name the document does not know yet when the limit on
// distinct names is reached.
func (e *Editor) checkName(op, name string) error {
	if atom.LookupString(name) != 0 {
		return nil
	}
	w := e.Pending()
	if _, ok := w.dynIndex[name]; ok {
		return nil
	}
	if len(w.dynNames) >= e.lim.maxNames {
		return editLimit(op, "too many distinct names", LimitNames, e.lim.maxNames)
	}
	return nil
}

// intern returns the atom for name in the pending snapshot. The base's
// dynamic name table is shared, so the first new name copies it.
func (e *Editor) intern(name string) atom.Atom {
	if a := atom.LookupString(name); a != 0 {
		return a
	}
	w := e.begin()
	if a, ok := w.dynIndex[name]; ok {
		return a
	}
	if !e.dynCopy {
		names := append(make([]string, 0, len(w.dynNames)+8), w.dynNames...)
		idx := make(map[string]atom.Atom, len(w.dynIndex)+8)
		for k, v := range w.dynIndex {
			idx[k] = v
		}
		w.dynNames, w.dynIndex, e.dynCopy = names, idx, true
	}
	return w.addDyn(name)
}

// validName reports whether s is acceptable as an element or attribute
// name: the shape of an XML Name, which is what the DOM requires of
// createElement and setAttribute, and always survives serialization.
func validName(s string) bool {
	if s == "" || !u8.ValidString(s) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 0x80, c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_', c == ':':
		case i > 0 && (c >= '0' && c <= '9' || c == '-' || c == '.'):
		default:
			return false
		}
	}
	return true
}

// splitAttrName maps a prefixed name on a foreign element to the namespace
// the parser would have given it ("xlink:href" is local name "href" in the
// XLink namespace).
func splitAttrName(elNS Namespace, name string) (string, Namespace) {
	if elNS == HTML {
		return name, NoNamespace
	}
	switch {
	case name == "xmlns":
		return name, XMLNS
	case strings.HasPrefix(name, "xlink:") && len(name) > 6:
		return name[6:], XLink
	case strings.HasPrefix(name, "xml:") && len(name) > 4:
		return name[4:], XML
	case strings.HasPrefix(name, "xmlns:") && len(name) > 6:
		return name[6:], XMLNS
	}
	return name, NoNamespace
}

// --- structure ---

// content returns the node that holds the children of id: a template's
// contents fragment, or id itself.
func content(d *Document, id int32) int32 {
	r := &d.nodes[id]
	if r.kind == ElementNode && r.ns == HTML && r.name == atom.Template && r.aux > 0 {
		return r.aux
	}
	return id
}

// owners maps each template contents fragment to its template element.
func owners(d *Document) map[int32]int32 {
	m := make(map[int32]int32)
	for i := range d.nodes {
		r := &d.nodes[i]
		if r.kind == ElementNode && r.ns == HTML && r.name == atom.Template && r.aux > 0 {
			m[r.aux] = int32(i)
		}
	}
	return m
}

// standaloneFragment marks, in a fragment's aux field, that it is not the
// contents of a template, so finding its owner needs no search.
const standaloneFragment = -2

// up returns the parent of id, crossing from a template's contents to the
// template element; -1 at the top.
func up(d *Document, id int32, own *map[int32]int32) int32 {
	if p := d.nodes[id].parent; p >= 0 {
		return p
	}
	if d.nodes[id].kind == ShadowRootNode {
		return d.nodes[id].aux
	}
	// A fragment an edit made (aux -2) is nobody's template contents.
	if d.nodes[id].kind == FragmentNode && id != 0 && d.nodes[id].aux != standaloneFragment {
		if *own == nil {
			*own = owners(d)
		}
		if o, ok := (*own)[id]; ok {
			return o
		}
	}
	return -1
}

// isAttached reports whether id is reachable from the root of d.
func isAttached(d *Document, id int32, own *map[int32]int32) bool {
	for steps := len(d.nodes) + 1; steps > 0; steps-- {
		if id == 0 {
			return true
		}
		id = up(d, id, own)
		if id < 0 {
			return false
		}
	}
	return false
}

// depthOf counts the ancestors of id.
func depthOf(d *Document, id int32) int {
	var own map[int32]int32
	n := 0
	for steps := len(d.nodes) + 1; steps > 0; steps-- {
		id = up(d, id, &own)
		if id < 0 {
			return n
		}
		n++
	}
	return n
}

// height returns the number of levels of the subtree at id, the node
// itself counting as one, without recursion.
func height(d *Document, id int32) int {
	type item struct {
		id int32
		h  int
	}
	best := 0
	stack := []item{{id, 1}}
	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if it.h > best {
			best = it.h
		}
		for c := d.nodes[content(d, it.id)].first; c >= 0; c = d.nodes[c].next {
			stack = append(stack, item{c, it.h + 1})
		}
	}
	return best
}

// subtreeSize counts the nodes under id, itself included, template contents
// included.
func subtreeSize(d *Document, id int32) int {
	n := 0
	stack := []int32{id}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n++
		if r := &d.nodes[x]; r.kind == ElementNode && content(d, x) != x {
			n++ // the contents fragment
		}
		for c := d.nodes[content(d, x)].first; c >= 0; c = d.nodes[c].next {
			stack = append(stack, c)
		}
	}
	return n
}

func (e *Editor) checkRoom(op string, extra int) error {
	if len(e.Pending().nodes)+extra > e.lim.maxNodes {
		return editLimit(op, "too many nodes", LimitNodes, e.lim.maxNodes)
	}
	return nil
}

func (e *Editor) checkDepth(op string, parent int32, h int) error {
	if depthOf(e.Pending(), parent)+1+h > e.lim.maxDepth+1 {
		return editLimit(op, "too deep", LimitDepth, e.lim.maxDepth)
	}
	return nil
}

// --- creating nodes ---

// CreateElement makes a detached element. For [HTML] the name is folded to
// ASCII lower case; for [SVG] and [MathML] it is used as given. The name
// must look like an XML name (a letter, underscore, colon or non-ASCII
// character, then those or digits, hyphen or period). A template element
// comes with an empty contents fragment.
func (e *Editor) CreateElement(name string, ns Namespace) (Node, error) {
	const op = "createElement"
	if !e.usable() {
		return Node{}, editErr(op, "the editor has no document; make one with Document.Edit")
	}
	if ns != HTML && ns != SVG && ns != MathML {
		return Node{}, editErr(op, "namespace must be HTML, SVG or MathML")
	}
	if !validName(name) {
		return Node{}, editErrK(EditKindInvalidCharacter, op, "invalid element name %q", name)
	}
	if err := e.checkRoom(op, 2); err != nil {
		return Node{}, err
	}
	name = foldName(name, ns)
	if err := e.checkName(op, name); err != nil {
		return Node{}, err
	}
	a := e.intern(name)
	w := e.begin()
	id := w.newNode(ElementNode)
	w.nodes[id].ns, w.nodes[id].name = ns, a
	w.nodes[id].flags = flagSynthetic
	if ns == HTML && a == atom.Template {
		f := w.newNode(FragmentNode)
		w.nodes[id].aux = f
	}
	return Node{w, id}, nil
}

// CreateText makes a detached text node. Invalid UTF-8 is replaced by
// U+FFFD.
func (e *Editor) CreateText(data string) (Node, error) {
	return e.createData("createText", TextNode, data)
}

// CreateComment makes a detached comment node.
func (e *Editor) CreateComment(data string) (Node, error) {
	return e.createData("createComment", CommentNode, data)
}

func (e *Editor) createData(op string, kind NodeKind, data string) (Node, error) {
	if !e.usable() {
		return Node{}, editErr(op, "the editor has no document; make one with Document.Edit")
	}
	if err := e.checkRoom(op, 1); err != nil {
		return Node{}, err
	}
	ref, err := e.pooled(op, data)
	if err != nil {
		return Node{}, err
	}
	w := e.begin()
	id := w.newNode(kind)
	w.nodes[id].data = ref
	w.nodes[id].flags = flagSynthetic
	return Node{w, id}, nil
}

// Import copies n, or n and everything below it when deep is true, into the
// editor's document as detached nodes, and returns the copy. n may belong to
// any document. The copy has no source text. A template's contents are
// copied only when deep is true. Doctypes can be imported from the editor's
// own document only.
func (e *Editor) Import(n Node, deep bool) (Node, error) {
	return e.copyNode("import", n, deep, false)
}

// copyNode is Import and Clone: a fragment is copyable only when allowFrag.
func (e *Editor) copyNode(op string, n Node, deep, allowFrag bool) (Node, error) {
	if !e.usable() {
		return Node{}, editErr(op, "the editor has no document; make one with Document.Edit")
	}
	if n.doc == nil {
		return Node{}, editErr(op, "invalid node")
	}
	r := &n.doc.nodes[n.id]
	switch r.kind {
	case DocumentNode:
		return Node{}, editErr(op, "cannot copy a %s node", r.kind)
	case FragmentNode:
		if !allowFrag {
			return Node{}, editErr(op, "cannot copy a %s node", r.kind)
		}
	case DoctypeNode:
		if n.doc != e.base && n.doc != e.work {
			return Node{}, editErrK(EditKindWrongDocument, op, "a doctype can be imported only from the editor's own document")
		}
	}
	size := 1
	if deep {
		size = subtreeSize(n.doc, n.id)
	}
	if err := e.checkRoom(op, size+1); err != nil {
		return Node{}, err
	}
	id, err := e.importTree(op, n.doc, n.id, deep)
	if err != nil {
		return Node{}, err
	}
	return Node{e.work, id}, nil
}

// importTree copies the subtree at src.nodes[id] into the pending snapshot
// as a detached tree and returns its root. The copy keeps no source ranges.
func (e *Editor) importTree(op string, src *Document, id int32, deep bool) (int32, error) {
	w := e.begin()
	shared := src == e.base || src == w
	type pair struct{ from, to int32 }
	var failed error
	copyOne := func(from int32) int32 {
		o := src.nodes[from]
		to := w.newNode(o.kind)
		r := &w.nodes[to]
		r.ns, r.flags = o.ns, flagSynthetic
		if o.kind == FragmentNode {
			r.aux = standaloneFragment
		}
		if o.kind == ElementNode || o.kind == ProcessingInstructionNode {
			if shared {
				r.name = o.name
			} else if err := e.checkName(op, src.atomString(o.name)); err != nil {
				failed = err
			} else {
				r.name = e.intern(src.atomString(o.name))
			}
		}
		if o.kind == DoctypeNode {
			r.aux = o.aux
		}
		switch o.kind {
		case TextNode, CommentNode, ProcessingInstructionNode:
			if shared {
				r.data = o.data
			} else {
				ref, err := e.pooled(op, string(src.strBytes(o.data)))
				if err != nil {
					failed = err
				}
				w.nodes[to].data = ref
			}
		}
		if o.nattr > 0 {
			first := int32(len(w.attrs))
			for i := int32(0); i < int32(o.nattr); i++ {
				a := src.attrs[o.attr+i]
				a.start, a.end, a.vstart, a.vend = -1, -1, -1, -1
				if !shared {
					if err := e.checkName(op, src.atomString(a.name)); err != nil {
						failed = err
					}
					a.name = e.intern(src.atomString(a.name))
					ref, err := e.pooled(op, string(src.strBytes(a.value)))
					if err != nil {
						failed = err
					}
					a.value = ref
				}
				w.attrs = append(w.attrs, a)
			}
			w.nodes[to].attr, w.nodes[to].nattr = first, o.nattr
			if e.attrTotal >= 0 {
				e.attrTotal += int(o.nattr)
			}
		}
		return to
	}
	root := copyOne(id)
	stack := []pair{{id, root}}
	for len(stack) > 0 && failed == nil {
		pr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !deep && pr.from != id {
			continue
		}
		fromKids, toKids := pr.from, pr.to
		if o := &src.nodes[pr.from]; o.kind == ElementNode && o.ns == HTML && o.name == atom.Template && o.aux > 0 {
			if !deep {
				continue
			}
			f := w.newNode(FragmentNode)
			w.nodes[toKids].aux = f
			fromKids, toKids = o.aux, f
		}
		if !deep {
			continue
		}
		for c := src.nodes[fromKids].first; c >= 0; c = src.nodes[c].next {
			cc := copyOne(c)
			w.appendChild(toKids, cc)
			stack = append(stack, pair{c, cc})
		}
	}
	if failed != nil {
		return -1, failed
	}
	// A template cloned shallowly still needs its (empty) contents.
	if o := &src.nodes[id]; o.kind == ElementNode && o.ns == HTML && o.name == atom.Template && w.nodes[root].aux <= 0 {
		f := w.newNode(FragmentNode)
		w.nodes[root].aux = f
	}
	return root, nil
}

// --- inserting and removing ---

// detachNode takes id from its parent, if it has one.
func (e *Editor) detachNode(w *Document, id int32) {
	if p := w.nodes[id].parent; p >= 0 {
		e.mark(p, mChildren)
		w.detach(id)
	}
	e.mark(id, mDetached)
}

// checkInsert validates placing child under container before ref by the
// DOM's pre-insertion rules. A fragment stands for its children. When old is
// not negative it is a child of container that the insertion replaces. The
// checks run in the order the DOM gives them, so a refusal carries the kind
// the DOM would throw.
func (e *Editor) checkInsert(op string, container, child, ref, old int32) error {
	d := e.Pending()
	ck := d.nodes[container].kind
	switch ck {
	case DocumentNode, FragmentNode, ElementNode:
	default:
		return editErrK(EditKindHierarchy, op, "a %s cannot have children", ck)
	}
	r := &d.nodes[child]
	switch r.kind {
	case ElementNode, TextNode, CommentNode, ProcessingInstructionNode, DoctypeNode:
	case FragmentNode:
		if child == 0 {
			return editErrK(EditKindHierarchy, op, "the root of a document cannot be inserted")
		}
	default:
		return editErrK(EditKindHierarchy, op, "a %s cannot be inserted", r.kind)
	}
	// No cycles: child must not be container or one of its ancestors, the
	// owner of a template contents fragment included.
	if r.kind == ElementNode || r.kind == FragmentNode {
		var own map[int32]int32
		for x, steps := container, len(d.nodes)+1; x >= 0 && steps > 0; steps-- {
			if x == child {
				return editErrK(EditKindHierarchy, op, "cannot insert a node into itself or its descendant")
			}
			x = up(d, x, &own)
		}
	}
	if ref >= 0 && d.nodes[ref].parent != container {
		return editErrK(EditKindNotFound, op, "reference node is not a child of the parent")
	}
	// The nodes that will be inserted.
	ins := []int32{child}
	if r.kind == FragmentNode {
		ins = ins[:0]
		for c := r.first; c >= 0; c = d.nodes[c].next {
			ins = append(ins, c)
		}
	}
	for _, c := range ins {
		switch k := d.nodes[c].kind; {
		case k == TextNode && ck == DocumentNode:
			return editErrK(EditKindHierarchy, op, "text cannot be a child of a document")
		case k == DoctypeNode && ck != DocumentNode:
			return editErrK(EditKindHierarchy, op, "a doctype can only be a child of a document")
		}
	}
	if ck == DocumentNode {
		// At most one element and one doctype, and the doctype first. Check
		// the order the children will have once the nodes are in place.
		doctype, element, i := -1, -1, 0
		note := func(k NodeKind) error {
			switch k {
			case DoctypeNode:
				if doctype >= 0 {
					return editErrK(EditKindHierarchy, op, "a document can have only one doctype child")
				}
				doctype = i
			case ElementNode:
				if element >= 0 {
					return editErrK(EditKindHierarchy, op, "a document can have only one element child")
				}
				element = i
			}
			i++
			return nil
		}
		placed := false
		place := func() error {
			placed = true
			for _, c := range ins {
				if err := note(d.nodes[c].kind); err != nil {
					return err
				}
			}
			return nil
		}
		for c := d.nodes[container].first; c >= 0; c = d.nodes[c].next {
			if c == child || c == old {
				continue
			}
			if c == ref {
				if err := place(); err != nil {
					return err
				}
			}
			if err := note(d.nodes[c].kind); err != nil {
				return err
			}
		}
		if !placed {
			if err := place(); err != nil {
				return err
			}
		}
		if doctype >= 0 && element >= 0 && doctype > element {
			return editErrK(EditKindHierarchy, op, "the doctype must precede the element")
		}
	}
	h := 1
	for _, c := range ins {
		if d.nodes[c].kind == ElementNode {
			h = max(h, height(d, c))
		}
	}
	return e.checkDepth(op, container, h)
}

// place puts child under container before ref (ref < 0 appends). The caller
// has validated it. A fragment gives its children and stays empty.
func (e *Editor) place(w *Document, container, child, ref int32) {
	if w.nodes[child].kind == FragmentNode {
		for c := w.nodes[child].first; c >= 0; {
			nx := w.nodes[c].next
			e.place(w, container, c, ref)
			c = nx
		}
		return
	}
	if p := w.nodes[child].parent; (p >= 0 && w.nodes[p].kind != FragmentNode) || w.nodes[child].start >= 0 {
		w.nodes[child].flags |= flagMoved
	}
	e.detachNode(w, child)
	w.insertBefore(container, child, ref)
	e.mark(child, mInserted)
	e.mark(container, mChildren)
}

// AppendChild makes child the last child of parent, moving it from its
// current place if it has one. For a template element the parent is its
// contents. The DOM's rules apply: text under a document, a second document
// element, or inserting a node into itself is refused with an
// [EditKindHierarchy] error. A fragment node gives its children and is left
// empty.
func (e *Editor) AppendChild(parent, child Node) error {
	return e.insertChild("appendChild", parent, child, Node{}, false)
}

// PrependChild makes child the first child of parent; see
// [Editor.AppendChild].
func (e *Editor) PrependChild(parent, child Node) error {
	return e.insertChild("prependChild", parent, child, Node{}, true)
}

// InsertBefore places child under parent before ref, moving child from its
// current place if it has one. A zero ref appends. A ref that is not a child
// of parent is an [EditKindNotFound] error; see [Editor.AppendChild] for the
// rest.
func (e *Editor) InsertBefore(parent, child, ref Node) error {
	return e.insertChild("insertBefore", parent, child, ref, false)
}

func (e *Editor) insertChild(op string, parent, child, ref Node, first bool) error {
	p, err := e.resolve(op, parent)
	if err != nil {
		return err
	}
	c, err := e.resolve(op, child)
	if err != nil {
		return err
	}
	r := int32(-1)
	if ref.Valid() {
		if r, err = e.resolve(op, ref); err != nil {
			return err
		}
	}
	d := e.Pending()
	p = content(d, p)
	if first {
		r = d.nodes[p].first
	}
	if r >= 0 && r == c {
		// The DOM inserts before the node's next sibling instead.
		r = d.nodes[c].next
	}
	if err := e.checkInsert(op, p, c, r, -1); err != nil {
		return err
	}
	w := e.begin()
	e.place(w, p, c, r)
	return nil
}

// RemoveChild removes child from parent. A child that is not a child of
// parent is an [EditKindNotFound] error. For a template the parent is its
// contents.
func (e *Editor) RemoveChild(parent, child Node) error {
	const op = "removeChild"
	p, err := e.resolve(op, parent)
	if err != nil {
		return err
	}
	c, err := e.resolve(op, child)
	if err != nil {
		return err
	}
	d := e.Pending()
	if d.nodes[c].parent != content(d, p) {
		return editErrK(EditKindNotFound, op, "the node is not a child of the parent")
	}
	w := e.begin()
	e.detachNode(w, c)
	return nil
}

// ReplaceChild puts child in the place of old, a child of parent, and returns
// with old detached. A fragment gives its children. An old that is not a
// child of parent is an [EditKindNotFound] error; see [Editor.AppendChild] for
// the rest. Nothing changes when it is refused.
func (e *Editor) ReplaceChild(parent, child, old Node) error {
	const op = "replaceChild"
	p, err := e.resolve(op, parent)
	if err != nil {
		return err
	}
	c, err := e.resolve(op, child)
	if err != nil {
		return err
	}
	o, err := e.resolve(op, old)
	if err != nil {
		return err
	}
	d := e.Pending()
	p = content(d, p)
	if d.nodes[o].parent != p {
		return editErrK(EditKindNotFound, op, "the old node is not a child of the parent")
	}
	if c == o {
		return nil
	}
	ref := d.nodes[o].next
	if ref == c {
		ref = d.nodes[c].next
	}
	if err := e.checkInsert(op, p, c, ref, o); err != nil {
		return err
	}
	w := e.begin()
	e.detachNode(w, o)
	e.place(w, p, c, ref)
	return nil
}

// ReplaceChildren replaces all the children of parent (those of the contents,
// for a template) with nodes, in order; fragments give their children. It is
// all or nothing: when any node cannot be placed, nothing changes. A node
// that is a child of parent now is moved, a node listed twice is placed once,
// at its last position. A document is refused with [EditKindHierarchy].
func (e *Editor) ReplaceChildren(parent Node, nodes ...Node) error {
	const op = "replaceChildren"
	p, err := e.resolve(op, parent)
	if err != nil {
		return err
	}
	ids := make([]int32, 0, len(nodes))
	for _, n := range nodes {
		id, err := e.resolve(op, n)
		if err != nil {
			return err
		}
		ids = append(ids, id)
	}
	d := e.Pending()
	p = content(d, p)
	switch d.nodes[p].kind {
	case ElementNode, FragmentNode:
	default:
		return editErrK(EditKindHierarchy, op, "a %s cannot have its children replaced", d.nodes[p].kind)
	}
	var list []int32
	seen := map[int32]bool{}
	for i := len(ids) - 1; i >= 0; i-- {
		id := ids[i]
		if seen[id] {
			continue
		}
		seen[id] = true
		// Each node must be insertable under p on its own; the children p
		// has now are leaving, so they cannot be the reference.
		if err := e.checkInsert(op, p, id, -1, -1); err != nil {
			return err
		}
		if d.nodes[id].kind == FragmentNode {
			var kids []int32
			for c := d.nodes[id].first; c >= 0; c = d.nodes[c].next {
				if !seen[c] {
					seen[c] = true
					kids = append(kids, c)
				}
			}
			for j := len(kids) - 1; j >= 0; j-- {
				list = append(list, kids[j])
			}
			continue
		}
		list = append(list, id)
	}
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	w := e.begin()
	for c := w.nodes[p].first; c >= 0; {
		nx := w.nodes[c].next
		e.detachNode(w, c)
		c = nx
	}
	for _, id := range list {
		e.place(w, p, id, -1)
	}
	return nil
}

// Remove detaches n, with everything below it, from its parent. The nodes
// stay readable through handles of the snapshots they were in. A document
// or fragment root cannot be removed.
func (e *Editor) Remove(n Node) error {
	const op = "remove"
	id, err := e.resolve(op, n)
	if err != nil {
		return err
	}
	d := e.Pending()
	if d.nodes[id].parent < 0 {
		if k := d.nodes[id].kind; k == DocumentNode || k == FragmentNode {
			return editErrK(EditKindHierarchy, op, "cannot remove a %s", k)
		}
		return nil // already detached
	}
	w := e.begin()
	e.detachNode(w, id)
	return nil
}

// --- attributes and text ---

// SetAttribute sets the attribute name of an element to value, replacing an
// existing attribute of that name in place (it keeps its position) or
// adding one at the end. On an HTML element the name is folded to ASCII lower
// case and matched without regard to case. On an SVG or MathML element
// "xlink:", "xml:" and "xmlns:" prefixes select the namespaces the parser
// gives those attributes. The name must look like an XML name, or the edit
// is refused with an [EditKindInvalidCharacter] error. Setting an attribute to
// the value it has is not an edit.
func (e *Editor) SetAttribute(el Node, name, value string) error {
	const op = "setAttribute"
	id, err := e.resolve(op, el)
	if err != nil {
		return err
	}
	d := e.Pending()
	r := &d.nodes[id]
	if r.kind != ElementNode {
		return editErr(op, "target is a %s, not an element", r.kind)
	}
	if !validName(name) {
		return editErrK(EditKindInvalidCharacter, op, "invalid attribute name %q", name)
	}
	local, ns := e.attrKey(r, name)
	return e.setAttr(op, id, local, ns, value)
}

// attrKey maps the name an edit gives to the local name and namespace the
// element stores.
func (e *Editor) attrKey(r *node, name string) (string, Namespace) {
	if r.ns == HTML {
		name = foldName(name, HTML)
	} else {
		name = adjustForeignAttr(r.ns, name)
	}
	return splitAttrName(r.ns, name)
}

// SetAttributeNS sets the attribute with the qualified name qname in the
// namespace ns, which is [NoNamespace], [XLink], [XML] or [XMLNS]. The
// stored name is the part after the prefix. Names are not case-folded, and
// the DOM's namespace rules apply: a prefix needs a namespace, "xml" goes
// with [XML], "xmlns" with [XMLNS], and [XMLNS] with nothing else. A
// violation is an [EditKindOther] error, a name that is not an XML Name an
// [EditKindInvalidCharacter] one.
func (e *Editor) SetAttributeNS(el Node, ns Namespace, qname, value string) error {
	const op = "setAttributeNS"
	id, err := e.resolve(op, el)
	if err != nil {
		return err
	}
	d := e.Pending()
	if k := d.nodes[id].kind; k != ElementNode {
		return editErr(op, "target is a %s, not an element", k)
	}
	if !validName(qname) {
		return editErrK(EditKindInvalidCharacter, op, "invalid attribute name %q", qname)
	}
	switch ns {
	case NoNamespace, XLink, XML, XMLNS:
	default:
		return editErr(op, "namespace %s is not an attribute namespace", ns)
	}
	prefix, local := "", qname
	if i := strings.IndexByte(qname, ':'); i >= 0 {
		prefix, local = qname[:i], qname[i+1:]
		if prefix == "" || local == "" || strings.IndexByte(local, ':') >= 0 {
			return editErrK(EditKindInvalidCharacter, op, "invalid attribute name %q", qname)
		}
	}
	switch {
	case prefix != "" && ns == NoNamespace,
		prefix == "xml" && ns != XML,
		(prefix == "xmlns" || qname == "xmlns") && ns != XMLNS,
		ns == XMLNS && prefix != "xmlns" && qname != "xmlns":
		return editErr(op, "the name %q does not fit the namespace", qname)
	}
	return e.setAttr(op, id, local, ns, value)
}

// setAttr sets the attribute (local, ns) of element id.
func (e *Editor) setAttr(op string, id int32, local string, ns Namespace, value string) error {
	d := e.Pending()
	r := &d.nodes[id]
	idx := d.findAttr(r, local, ns)
	if idx >= 0 {
		a := &d.attrs[r.attr+int32(idx)]
		if a.hasVal && string(d.strBytes(a.value)) == validUTF8(value) {
			return nil
		}
	} else {
		if int(r.nattr) >= e.lim.maxAttrs {
			return editLimit(op, "too many attributes", LimitAttributes, e.lim.maxAttrs)
		}
		if e.lim.maxTotal < maxInt && e.totalAttrs()+1 > e.lim.maxTotal {
			return editLimit(op, "too many attributes in the document", LimitTotalAttributes, e.lim.maxTotal)
		}
		if err := e.checkName(op, local); err != nil {
			return err
		}
	}
	ref, err := e.pooled(op, value)
	if err != nil {
		return err
	}
	w := e.begin()
	r = &w.nodes[id]
	rec := attrRec{ns: ns, hasVal: true, value: ref, start: -1, end: -1, vstart: -1, vend: -1}
	var list []attrRec
	if idx >= 0 {
		// The attribute keeps its place, name, quote and source ranges; only
		// the value is new, which attrEdited records.
		old := w.attrs[r.attr+int32(idx)]
		old.value, old.hasVal, old.quote = ref, true, old.quote|attrEdited
		list = append(list, w.attrsOf(r)...)
		list[idx] = old
	} else {
		rec.name = e.intern(local)
		w = e.work
		r = &w.nodes[id]
		list = append(list, w.attrsOf(r)...)
		list = append(list, rec)
	}
	e.setAttrList(w, id, list)
	return nil
}

// totalAttrs counts the attribute records of the pending snapshot, once; the
// editor keeps the count up to date after that.
func (e *Editor) totalAttrs() int {
	if e.attrTotal < 0 {
		n := 0
		for i := range e.Pending().nodes {
			n += int(e.Pending().nodes[i].nattr)
		}
		e.attrTotal = n
	}
	return e.attrTotal
}

// RemoveAttribute removes the attribute name from an element, matching as
// [Editor.SetAttribute] does. Removing an attribute the element lacks is not
// an edit.
func (e *Editor) RemoveAttribute(el Node, name string) error {
	const op = "removeAttribute"
	id, err := e.resolve(op, el)
	if err != nil {
		return err
	}
	d := e.Pending()
	r := &d.nodes[id]
	if r.kind != ElementNode {
		return editErr(op, "target is a %s, not an element", r.kind)
	}
	local, ns := e.attrKey(r, name)
	e.removeAttr(id, local, ns)
	return nil
}

// removeAttr removes the attribute (local, ns) of element id if it has one.
func (e *Editor) removeAttr(id int32, local string, ns Namespace) {
	d := e.Pending()
	r := &d.nodes[id]
	idx := d.findAttr(r, local, ns)
	if idx < 0 {
		return
	}
	w := e.begin()
	r = &w.nodes[id]
	list := append([]attrRec(nil), w.attrsOf(r)...)
	list = append(list[:idx], list[idx+1:]...)
	e.setAttrList(w, id, list)
}

// ToggleAttribute toggles the attribute name of an element as the DOM's
// toggleAttribute does: without force it removes the attribute when the
// element has it and adds it, empty, when it does not; with force it adds
// (true) or removes (false) it. It reports whether the element has the
// attribute afterwards. The name must look like an XML name, as for
// [Editor.SetAttribute].
func (e *Editor) ToggleAttribute(el Node, name string, force ...bool) (bool, error) {
	const op = "toggleAttribute"
	id, err := e.resolve(op, el)
	if err != nil {
		return false, err
	}
	d := e.Pending()
	r := &d.nodes[id]
	if r.kind != ElementNode {
		return false, editErr(op, "target is a %s, not an element", r.kind)
	}
	if !validName(name) {
		return false, editErrK(EditKindInvalidCharacter, op, "invalid attribute name %q", name)
	}
	local, ns := e.attrKey(r, name)
	has := d.findAttr(r, local, ns) >= 0
	want := !has
	if len(force) > 0 {
		want = force[0]
	}
	switch {
	case want && !has:
		if err := e.setAttr(op, id, local, ns, ""); err != nil {
			return false, err
		}
	case !want && has:
		e.removeAttr(id, local, ns)
	}
	return want, nil
}

// attrEdited marks, in an attribute's quote field, that an edit gave it a new
// value while it kept its place and source ranges.
const attrEdited = 0x80

// adjustForeignAttr gives an attribute of an SVG or MathML element the case
// the parser would have given it ("viewbox" is "viewBox"), so that setting an
// attribute by its lower-case name works on foreign elements as on HTML ones.
func adjustForeignAttr(ns Namespace, name string) string {
	switch ns {
	case SVG:
		if v, ok := svgAttrAdjust[asciiLower(name)]; ok {
			return v
		}
	case MathML:
		if asciiLower(name) == "definitionurl" {
			return "definitionURL"
		}
	}
	return name
}

// attrsOf returns the attribute records of r.
func (d *Document) attrsOf(r *node) []attrRec {
	if r.nattr == 0 {
		return nil
	}
	return d.attrs[r.attr : r.attr+int32(r.nattr)]
}

// findAttr returns the position of the attribute among r's, or -1.
func (d *Document) findAttr(r *node, local string, ns Namespace) int {
	for i := 0; i < int(r.nattr); i++ {
		a := &d.attrs[r.attr+int32(i)]
		if a.ns == ns && d.atomString(a.name) == local {
			return i
		}
	}
	return -1
}

// setAttrList gives element id a fresh attribute range holding list.
// Attribute ranges are contiguous and shared snapshots read the old one, so
// the new range goes at the end of the shared records.
func (e *Editor) setAttrList(w *Document, id int32, list []attrRec) {
	r := &w.nodes[id]
	if e.attrTotal >= 0 {
		e.attrTotal += len(list) - int(r.nattr)
	}
	if len(list) == 0 {
		r.attr, r.nattr = -1, 0
	} else {
		r.attr = int32(len(w.attrs))
		r.nattr = uint16(len(list))
		w.attrs = append(w.attrs, list...)
	}
	r.flags |= flagEdited
	e.mark(id, mAttrs)
}

// ReplaceText sets the character data of a text or comment node. For an
// element (a template's contents, for a template) it replaces all the
// children, elements and comments included, with one text node holding text,
// or with none when text is empty, as the DOM's textContent setter does. A
// text node keeps its place in the source;
// [Node.Edited] reports the change.
func (e *Editor) ReplaceText(n Node, text string) error {
	const op = "replaceText"
	id, err := e.resolve(op, n)
	if err != nil {
		return err
	}
	d := e.Pending()
	switch d.nodes[id].kind {
	case TextNode, CommentNode:
		if string(d.strBytes(d.nodes[id].data)) == validUTF8(text) {
			return nil
		}
		ref, err := e.pooled(op, text)
		if err != nil {
			return err
		}
		w := e.begin()
		w.nodes[id].data = ref
		w.nodes[id].flags |= flagEdited
		e.mark(id, mText)
		return nil
	case ElementNode:
	default:
		return editErr(op, "target is a %s", d.nodes[id].kind)
	}
	c := content(d, id)
	if d.nodes[c].first < 0 && text == "" {
		return nil
	}
	if err := e.checkRoom(op, 1); err != nil {
		return err
	}
	var t Node
	if text != "" {
		if t, err = e.CreateText(text); err != nil {
			return err
		}
	}
	w := e.begin()
	for ch := w.nodes[c].first; ch >= 0; {
		nx := w.nodes[ch].next
		e.detachNode(w, ch)
		ch = nx
	}
	if text != "" {
		e.place(w, c, t.id, -1)
	}
	return nil
}

// --- markup ---

// fragmentContext returns the context element for parsing markup placed in
// container, or false when container is a document.
func fragmentContext(d *Document, container int32) (FragmentContext, bool) {
	r := &d.nodes[container]
	switch r.kind {
	case ElementNode:
		return FragmentContext{Namespace: r.ns, Name: d.atomString(r.name)}, true
	case FragmentNode:
		// Only a template's contents have a fragment node below the root of
		// a document; a template accepts any markup.
		return FragmentContext{Namespace: HTML, Name: "template"}, true
	}
	return FragmentContext{}, false
}

// parseMarkup parses html in the context of container and imports the
// resulting nodes, detached, into the pending snapshot.
func (e *Editor) parseMarkup(op string, container int32, html string) ([]int32, error) {
	d := e.Pending()
	ctx, ok := fragmentContext(d, container)
	if !ok {
		return nil, editErrK(EditKindHierarchy, op, "markup cannot be inserted directly into a document")
	}
	frag, err := ParseFragmentBytes([]byte(html), ctx, WithScripting(d.scripting), WithXML(d.xml), WithDeclarativeShadowRoots(false))
	if err != nil {
		k := EditKindOther
		if errors.Is(err, ErrLimit) {
			k = EditKindLimit
		}
		return nil, &EditError{Kind: k, Index: -1, Op: op, Reason: "markup rejected", Err: err}
	}
	var kids []int32
	size, hmax := 0, 0
	for c := frag.nodes[0].first; c >= 0; c = frag.nodes[c].next {
		kids = append(kids, c)
		size += subtreeSize(frag, c)
		if h := height(frag, c); h > hmax {
			hmax = h
		}
	}
	if len(kids) == 0 {
		return nil, nil
	}
	if err := e.checkRoom(op, size+1); err != nil {
		return nil, err
	}
	if err := e.checkDepth(op, container, hmax); err != nil {
		return nil, err
	}
	out := make([]int32, 0, len(kids))
	for _, k := range kids {
		id, err := e.importTree(op, frag, k, true)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// placeAll places the detached nodes under container before ref, in order.
func (e *Editor) placeAll(container int32, nodes []int32, ref int32) {
	w := e.begin()
	for _, id := range nodes {
		e.place(w, container, id, ref)
	}
}

// parentFor returns the real parent of a node for the operations that act
// beside it, refusing roots and the children of a document.
func (e *Editor) parentFor(op string, id int32) (int32, error) {
	d := e.Pending()
	p := d.nodes[id].parent
	if p < 0 {
		return -1, editErr(op, "the node has no parent")
	}
	if d.nodes[p].kind == DocumentNode {
		return -1, editErr(op, "markup edits beside a document's own children are not supported")
	}
	return p, nil
}

// InsertHTMLBefore parses html in the context of n's parent and inserts the
// nodes before n. Markup that parses to nothing is not an edit.
func (e *Editor) InsertHTMLBefore(n Node, html string) error {
	const op = "insertBefore"
	id, err := e.resolve(op, n)
	if err != nil {
		return err
	}
	p, err := e.parentFor(op, id)
	if err != nil {
		return err
	}
	nodes, err := e.parseMarkup(op, p, html)
	if err != nil || len(nodes) == 0 {
		return err
	}
	e.placeAll(p, nodes, id)
	return nil
}

// InsertHTMLAfter parses html in the context of n's parent and inserts the
// nodes after n.
func (e *Editor) InsertHTMLAfter(n Node, html string) error {
	const op = "insertAfter"
	id, err := e.resolve(op, n)
	if err != nil {
		return err
	}
	p, err := e.parentFor(op, id)
	if err != nil {
		return err
	}
	nodes, err := e.parseMarkup(op, p, html)
	if err != nil || len(nodes) == 0 {
		return err
	}
	e.placeAll(p, nodes, e.Pending().nodes[id].next)
	return nil
}

// PrependHTML parses html in the context of the element and inserts the
// nodes as its first children (those of the contents, for a template).
func (e *Editor) PrependHTML(el Node, html string) error {
	return e.insertInto("prepend", el, html, true)
}

// AppendHTML parses html in the context of the element and inserts the nodes
// as its last children (those of the contents, for a template).
func (e *Editor) AppendHTML(el Node, html string) error {
	return e.insertInto("append", el, html, false)
}

func (e *Editor) insertInto(op string, el Node, html string, first bool) error {
	id, err := e.resolve(op, el)
	if err != nil {
		return err
	}
	if k := e.Pending().nodes[id].kind; k != ElementNode && k != FragmentNode {
		return editErr(op, "target is a %s, not an element", k)
	}
	c := content(e.Pending(), id)
	nodes, err := e.parseMarkup(op, c, html)
	if err != nil || len(nodes) == 0 {
		return err
	}
	ref := int32(-1)
	if first {
		ref = e.Pending().nodes[c].first
	}
	e.placeAll(c, nodes, ref)
	return nil
}

// ReplaceWithHTML parses html in the context of n's parent and puts the
// nodes in n's place; n is removed. Empty markup removes n.
func (e *Editor) ReplaceWithHTML(n Node, html string) error {
	const op = "replace"
	id, err := e.resolve(op, n)
	if err != nil {
		return err
	}
	p, err := e.parentFor(op, id)
	if err != nil {
		return err
	}
	nodes, err := e.parseMarkup(op, p, html)
	if err != nil {
		return err
	}
	w := e.begin()
	e.placeAll(p, nodes, id)
	e.detachNode(w, id)
	return nil
}

// WrapHTML parses html, which must hold exactly one element (and nothing
// but white space around it), and puts that element where n is. The count
// siblings from n on (n alone when count is 1) become its last children.
// A void wrapper is refused.
func (e *Editor) WrapHTML(n Node, count int, html string) error {
	const op = "wrap"
	id, err := e.resolve(op, n)
	if err != nil {
		return err
	}
	if count < 1 {
		return editErr(op, "count must be at least 1")
	}
	p, err := e.parentFor(op, id)
	if err != nil {
		return err
	}
	d := e.Pending()
	run := make([]int32, 0, min(count, 16))
	for c := id; c >= 0 && len(run) < count; c = d.nodes[c].next {
		run = append(run, c)
	}
	if len(run) < count {
		return editErr(op, "only %d siblings from the target on, %d wanted", len(run), count)
	}
	nodes, err := e.parseMarkup(op, p, html)
	if err != nil {
		return err
	}
	w := e.begin()
	wrapper := int32(-1)
	for _, c := range nodes {
		switch k := w.nodes[c].kind; {
		case k == ElementNode && wrapper < 0:
			wrapper = c
		case k == TextNode && isAllASCIISpace(w.strBytes(w.nodes[c].data)):
		default:
			return editErr(op, "the wrapper markup must be exactly one element")
		}
	}
	if wrapper < 0 {
		return editErr(op, "the wrapper markup must be exactly one element")
	}
	if w.nodes[wrapper].ns == HTML && serializesAsVoid(w.nodes[wrapper].name) {
		return editErr(op, "a void element cannot wrap content")
	}
	into := content(w, wrapper)
	if err := e.checkDepth(op, p, height(w, wrapper)+maxHeight(w, run)); err != nil {
		return err
	}
	e.place(w, p, wrapper, id)
	for _, c := range run {
		e.place(w, into, c, -1)
	}
	return nil
}

func maxHeight(d *Document, ids []int32) int {
	m := 0
	for _, id := range ids {
		if h := height(d, id); h > m {
			m = h
		}
	}
	return m
}

func isAllASCIISpace(b []byte) bool {
	for _, c := range b {
		if c != ' ' && c != '\t' && c != '\n' && c != '\f' && c != '\r' {
			return false
		}
	}
	return true
}

// Unwrap replaces an element with its children (those of the contents, for
// a template), in order. The element is removed.
func (e *Editor) Unwrap(el Node) error {
	const op = "unwrap"
	id, err := e.resolve(op, el)
	if err != nil {
		return err
	}
	d := e.Pending()
	if d.nodes[id].kind != ElementNode {
		return editErr(op, "target is a %s, not an element", d.nodes[id].kind)
	}
	p, err := e.parentFor(op, id)
	if err != nil {
		return err
	}
	c := content(d, id)
	w := e.begin()
	for ch := w.nodes[c].first; ch >= 0; {
		nx := w.nodes[ch].next
		e.place(w, p, ch, id)
		ch = nx
	}
	e.detachNode(w, id)
	return nil
}

// editStyle makes a setStyle or removeStyle edit by rewriting the style
// attribute.
func (e *Editor) editStyle(x Edit) error {
	const op = "setStyle"
	id, err := e.resolve(op, x.target)
	if err != nil {
		return err
	}
	d := e.Pending()
	r := &d.nodes[id]
	if r.kind != ElementNode {
		return editErr(op, "target is a %s, not an element", r.kind)
	}
	old, has := "", false
	if i := d.findAttr(r, "style", NoNamespace); i >= 0 {
		old, has = d.str(d.attrs[r.attr+int32(i)].value), true
	}
	nv, f := styleValue(old, has, &x)
	if f != nil {
		return editErr(op, "%s", f.reason)
	}
	if has && nv == old {
		return nil
	}
	if !has && x.op == opRemoveStyle {
		return nil
	}
	return e.SetAttribute(x.target, "style", nv)
}
