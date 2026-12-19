package onehtml

import "strings"

// EditKind classifies why an [*EditError] refused an edit, using the DOM's
// error names.
type EditKind uint8

// The kinds of refused edit.
const (
	// EditKindOther is any other refusal: a target of the wrong kind, a
	// namespace that does not fit a name, a node or editor that is not usable.
	EditKindOther EditKind = iota
	// EditKindHierarchy is a placement the DOM's tree rules forbid: a node into
	// itself or its descendant, text under a document, a second document
	// element, a child under a node that cannot have children.
	EditKindHierarchy
	// EditKindNotFound is a reference node, or a node to remove or replace, that
	// is not a child of the parent given.
	EditKindNotFound
	// EditKindInvalidCharacter is a name that is not an XML Name, or a class
	// token that is empty or holds white space.
	EditKindInvalidCharacter
	// EditKindWrongDocument is a node of another document or of a snapshot the
	// editor no longer works on.
	EditKindWrongDocument
	// EditKindLimit is an edit that would exceed one of the editor's limits; the
	// error's Err is a [*LimitError].
	EditKindLimit
)

// String returns the DOM-style name of the kind, for example "hierarchy-request".
func (k EditKind) String() string {
	switch k {
	case EditKindHierarchy:
		return "hierarchy-request"
	case EditKindNotFound:
		return "not-found"
	case EditKindInvalidCharacter:
		return "invalid-character"
	case EditKindWrongDocument:
		return "wrong-document"
	case EditKindLimit:
		return "limit-exceeded"
	}
	return "invalid"
}

// Names of the limits an [Editor] adds to the ones of [LimitError].
const (
	// LimitValue is the length in bytes of one attribute value or one text
	// node ([EditorLimits.MaxValueLength]).
	LimitValue = "value length"
	// LimitNames is the number of distinct element and attribute names the
	// document holds ([EditorLimits.MaxNames]).
	LimitNames = "names"
)

const maxInt = int(^uint(0) >> 1)

// EditorLimits bound what an [Editor] accepts. A zero field selects the
// default; a negative field removes the limit. A refused edit is an
// [*EditError] of kind [EditKindLimit] whose Err is a [*LimitError].
type EditorLimits struct {
	// MaxNodes is the most nodes the document may hold, detached ones and
	// template contents included. Default 4 Mi.
	MaxNodes int
	// MaxAttributes is the most attributes one element may have. Default 4096.
	MaxAttributes int
	// MaxTotalAttributes is the most attributes the whole document may hold.
	// Default: none.
	MaxTotalAttributes int
	// MaxDepth is the deepest nesting an edit may make. Default 1024.
	MaxDepth int
	// MaxValueLength is the longest attribute value or text node, in bytes.
	// Default 1 GiB less one byte.
	MaxValueLength int
	// MaxNames is the most distinct names (beyond the standard ones) the
	// document may hold. Default: none.
	MaxNames int
}

type editorLimits struct {
	maxNodes, maxAttrs, maxTotal, maxDepth, maxValue, maxNames int
}

func (l EditorLimits) resolve() editorLimits {
	get := func(v, def int) int {
		switch {
		case v == 0:
			return def
		case v < 0:
			return maxInt
		}
		return v
	}
	return editorLimits{
		maxNodes: get(l.MaxNodes, defaultMaxNodes),
		maxAttrs: get(l.MaxAttributes, defaultMaxAttrs),
		maxTotal: get(l.MaxTotalAttributes, maxInt),
		maxDepth: get(l.MaxDepth, defaultMaxDepth),
		maxValue: get(l.MaxValueLength, editMaxPool),
		maxNames: get(l.MaxNames, maxInt),
	}
}

type editorConfig struct{ limits EditorLimits }

// EditorOption configures an [Editor]; see [Document.Edit].
type EditorOption func(*editorConfig)

// WithEditorLimits sets the editor's limits. Fields left zero keep their
// defaults.
func WithEditorLimits(l EditorLimits) EditorOption {
	return func(c *editorConfig) { c.limits = l }
}

// CreateFragment makes an empty detached document fragment. Inserting it
// with [Editor.AppendChild] and the like inserts its children and leaves it
// empty.
func (e *Editor) CreateFragment() (Node, error) {
	const op = "createFragment"
	if !e.usable() {
		return Node{}, editErr(op, "the editor has no document; make one with Document.Edit")
	}
	if err := e.checkRoom(op, 1); err != nil {
		return Node{}, err
	}
	w := e.begin()
	id := w.newNode(FragmentNode)
	w.nodes[id].flags = flagSynthetic
	w.nodes[id].aux = standaloneFragment
	return Node{w, id}, nil
}

// Clone copies n, or n and everything below it when deep is true, as
// detached nodes of the editor's document and returns the copy. n must belong
// to the editor, pending edits included. The copy has no source text; a
// template's contents are copied only when deep is true. Documents cannot be
// cloned. [Editor.Import] is the same for nodes of other documents.
func (e *Editor) Clone(n Node, deep bool) (Node, error) {
	const op = "clone"
	if _, err := e.resolve(op, n); err != nil {
		return Node{}, err
	}
	return e.copyNode(op, n, deep, true)
}

// ParseFragment parses html with the fragment parsing algorithm in the
// context of the element ctx and returns a detached fragment node holding
// the result, ready to insert. Markup that parses to nothing gives an empty
// fragment.
func (e *Editor) ParseFragment(html string, ctx Node) (Node, error) {
	const op = "parseFragment"
	id, err := e.resolve(op, ctx)
	if err != nil {
		return Node{}, err
	}
	if k := e.Pending().nodes[id].kind; k != ElementNode && k != FragmentNode {
		return Node{}, editErr(op, "the context is a %s, not an element", k)
	}
	nodes, err := e.parseMarkup(op, id, html)
	if err != nil {
		return Node{}, err
	}
	f, err := e.CreateFragment()
	if err != nil {
		return Node{}, err
	}
	w := e.begin()
	e.placeAll(f.id, nodes, -1)
	return Node{w, f.id}, nil
}

// SetInnerHTML replaces the children of an element (those of the contents,
// for a template) with the nodes html parses to in the element's context, as
// the DOM's innerHTML setter does. The old children are detached. Markup the
// parser limits refuse changes nothing.
func (e *Editor) SetInnerHTML(el Node, html string) error {
	const op = "setInnerHTML"
	id, err := e.resolve(op, el)
	if err != nil {
		return err
	}
	if k := e.Pending().nodes[id].kind; k != ElementNode && k != FragmentNode {
		return editErr(op, "target is a %s, not an element", k)
	}
	c := content(e.Pending(), id)
	nodes, err := e.parseMarkup(op, c, html)
	if err != nil {
		return err
	}
	w := e.begin()
	for ch := w.nodes[c].first; ch >= 0; {
		nx := w.nodes[ch].next
		e.detachNode(w, ch)
		ch = nx
	}
	e.placeAll(c, nodes, -1)
	return nil
}

// --- classes ---

// classSet splits s at ASCII white space into an ordered set.
func classSet(s string) []string {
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
			t := s[i:j]
			dup := false
			for _, o := range out {
				if o == t {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, t)
			}
		}
		i = j
	}
	return out
}

func validClassToken(t string) bool {
	if t == "" {
		return false
	}
	for i := 0; i < len(t); i++ {
		if isASCIISpace(t[i]) {
			return false
		}
	}
	return true
}

// classTarget returns the element id and its class tokens.
func (e *Editor) classTarget(op string, el Node, tokens []string) (int32, []string, bool, error) {
	id, err := e.resolve(op, el)
	if err != nil {
		return 0, nil, false, err
	}
	d := e.Pending()
	r := &d.nodes[id]
	if r.kind != ElementNode {
		return 0, nil, false, editErr(op, "target is a %s, not an element", r.kind)
	}
	for _, t := range tokens {
		if !validClassToken(t) {
			return 0, nil, false, editErrK(EditKindInvalidCharacter, op, "invalid class token %q", t)
		}
	}
	i := d.findAttr(r, "class", NoNamespace)
	if i < 0 {
		return id, nil, false, nil
	}
	return id, classSet(d.str(d.attrs[r.attr+int32(i)].value)), true, nil
}

func (e *Editor) writeClass(op string, id int32, tokens []string) error {
	return e.setAttr(op, id, "class", NoNamespace, strings.Join(tokens, " "))
}

// AddClass adds class tokens to an element's class attribute, in order,
// skipping tokens it has, as the DOM's classList.add does. The attribute is
// rewritten, single-spaced, only when a token was added; with no tokens
// nothing happens. A token that is empty or holds ASCII white space refuses
// the whole call with an [EditKindInvalidCharacter] error.
func (e *Editor) AddClass(el Node, tokens ...string) error {
	const op = "addClass"
	id, cur, _, err := e.classTarget(op, el, tokens)
	if err != nil {
		return err
	}
	changed := false
	for _, t := range tokens {
		if !containsString(cur, t) {
			cur = append(cur, t)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return e.writeClass(op, id, cur)
}

// RemoveClass removes class tokens from an element's class attribute, as the
// DOM's classList.remove does. The attribute is rewritten, single-spaced,
// only when a token was removed; it stays, possibly empty, when the last one
// goes. Invalid tokens are refused as for [Editor.AddClass].
func (e *Editor) RemoveClass(el Node, tokens ...string) error {
	const op = "removeClass"
	id, cur, _, err := e.classTarget(op, el, tokens)
	if err != nil {
		return err
	}
	changed := false
	out := cur[:0:0]
	for _, c := range cur {
		if containsString(tokens, c) {
			changed = true
			continue
		}
		out = append(out, c)
	}
	if !changed {
		return nil
	}
	return e.writeClass(op, id, out)
}

// ToggleClass toggles a class token as the DOM's classList.toggle does:
// without force it removes the token when present and adds it when not; with
// force it adds (true) or removes (false) it. It reports whether the element
// has the token afterwards. Invalid tokens are refused as for
// [Editor.AddClass].
func (e *Editor) ToggleClass(el Node, token string, force ...bool) (bool, error) {
	const op = "toggleClass"
	id, cur, _, err := e.classTarget(op, el, []string{token})
	if err != nil {
		return false, err
	}
	has := containsString(cur, token)
	want := !has
	if len(force) > 0 {
		want = force[0]
	}
	switch {
	case want && !has:
		return true, e.writeClass(op, id, append(cur, token))
	case !want && has:
		out := cur[:0:0]
		for _, c := range cur {
			if c != token {
				out = append(out, c)
			}
		}
		return false, e.writeClass(op, id, out)
	}
	return want, nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// SetStyle sets a property in the element's style attribute, editing only
// that declaration; see the package-level [SetStyle].
func (e *Editor) SetStyle(el Node, property, value string, important bool) error {
	return SetStyle(el, property, value, important).Apply(e)
}

// RemoveStyle removes every declaration of the property from the element's
// style attribute; see the package-level [RemoveStyle].
func (e *Editor) RemoveStyle(el Node, property string) error {
	return RemoveStyle(el, property).Apply(e)
}
