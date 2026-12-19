package onehtml

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
)

var (
	atomID    = atom.LookupString("id")
	atomClass = atom.LookupString("class")
)

// slowAfter is how much matching work one matcher does before it starts to
// keep caches. Small queries never pay for them; a large document soon does.
const slowAfter = 2048

type memoKey struct {
	c       *cComplex
	i       int32
	id      int32
	forward bool
}

// matcher holds the state of matching against one document. Nothing here
// recurses on the depth of the document: ancestors and siblings are walked
// with loops, and the only recursion follows the selector, whose size the
// parser limits.
type matcher struct {
	d        *Document
	cfg      *queryConfig
	scope    int32
	quirks   bool
	work     int
	slow     bool
	memo     map[memoKey]struct{}
	pos      *posCache
	fastHas  map[*cComplex][]uint8
	target   int32
	targetOK bool
	facts    *htmlFacts
	// treeRoot is the shadow root whose style sheet the selector comes from,
	// or -1. Inside that tree the shadow host takes the place of the root: it
	// is the parent of the root's children, and only the host forms
	// (:host, :host(), :host-context()) can match it.
	treeRoot int32
}

func (m *matcher) bind(d *Document, cfg *queryConfig) {
	if m.d == d && m.cfg == cfg {
		return
	}
	*m = matcher{d: d, cfg: cfg, scope: -1, quirks: d.quirks == Quirks, treeRoot: -1}
	if cfg.hasScope {
		if cfg.scope.doc == d {
			switch cfg.scope.rec().kind {
			case ElementNode:
				m.scope = cfg.scope.id
			case DocumentNode:
				if de := d.DocumentElement(); de.Valid() {
					m.scope = de.id
				}
			}
		}
	} else if de := d.DocumentElement(); de.Valid() {
		m.scope = de.id
	}
}

// top matches one complex selector against element id.
func (m *matcher) top(c *cComplex, id int32) bool {
	if c.never {
		return false
	}
	if len(m.memo) > 0 {
		clear(m.memo)
	}
	return m.complex(c, len(c.comps)-1, id)
}

func (m *matcher) list(l *cList, id int32) bool {
	for _, c := range l.items {
		if !c.never && m.complex(c, len(c.comps)-1, id) {
			return true
		}
	}
	return false
}

func (m *matcher) failed(c *cComplex, i int, id int32, forward bool) bool {
	_, ok := m.memo[memoKey{c, int32(i), id, forward}]
	return ok
}

func (m *matcher) fail(c *cComplex, i int, id int32, forward bool) {
	if m.memo == nil {
		m.memo = make(map[memoKey]struct{})
	}
	m.memo[memoKey{c, int32(i), id, forward}] = struct{}{}
}

// complex matches compounds [0, i] of c with the last of them on element id,
// working right to left. A failed (compound, element) pair is remembered once
// the matcher is in slow mode, so backtracking over descendant and sibling
// combinators stays polynomial.
func (m *matcher) complex(c *cComplex, i int, id int32) bool {
	if !m.compound(&c.comps[i], id) {
		return false
	}
	if i == 0 {
		return true
	}
	nodes := m.d.nodes
	memo := i > 1
	switch c.comps[i].comb {
	case selector.CombChild:
		p := nodes[id].parent
		if p >= 0 && p == m.treeRoot {
			return m.hostAncestor(c, i-1, nodes[p].aux)
		}
		return p >= 0 && nodes[p].kind == ElementNode && m.complex(c, i-1, p)
	case selector.CombDescendant:
		p := nodes[id].parent
		for ; p >= 0 && nodes[p].kind == ElementNode; p = nodes[p].parent {
			if memo && m.slow && m.failed(c, i-1, p, false) {
				continue
			}
			if m.complex(c, i-1, p) {
				return true
			}
			if memo && m.slow {
				m.fail(c, i-1, p, false)
			}
		}
		if p >= 0 && p == m.treeRoot {
			return m.hostAncestor(c, i-1, nodes[p].aux)
		}
	case selector.CombNextSibling:
		for s := nodes[id].prev; s >= 0; s = nodes[s].prev {
			if nodes[s].kind == ElementNode {
				return m.complex(c, i-1, s)
			}
		}
	case selector.CombSubsequentSibling:
		for s := nodes[id].prev; s >= 0; s = nodes[s].prev {
			if nodes[s].kind != ElementNode {
				continue
			}
			m.work++
			if memo && m.slow && m.failed(c, i-1, s, false) {
				continue
			}
			if m.complex(c, i-1, s) {
				return true
			}
			if memo && m.slow {
				m.fail(c, i-1, s, false)
			}
		}
	}
	return false
}

// rel matches the relative selector c from compound i on, looking for
// elements related to anchor by the combinator of compound i. It is :has()'s
// forward search.
func (m *matcher) rel(c *cComplex, i int, anchor int32) bool {
	nodes := m.d.nodes
	switch c.comps[i].comb {
	case selector.CombChild:
		for x := nodes[anchor].first; x >= 0; x = nodes[x].next {
			if nodes[x].kind == ElementNode && m.relTry(c, i, x) {
				return true
			}
		}
	case selector.CombNextSibling:
		for x := nodes[anchor].next; x >= 0; x = nodes[x].next {
			if nodes[x].kind == ElementNode {
				return m.relTry(c, i, x)
			}
		}
	case selector.CombSubsequentSibling:
		for x := nodes[anchor].next; x >= 0; x = nodes[x].next {
			if nodes[x].kind == ElementNode && m.relTry(c, i, x) {
				return true
			}
		}
	default: // descendant
		x := nodes[anchor].first
		for x >= 0 {
			if nodes[x].kind == ElementNode && m.relTry(c, i, x) {
				return true
			}
			if f := nodes[x].first; f >= 0 {
				x = f
				continue
			}
			for x >= 0 && x != anchor && nodes[x].next < 0 {
				x = nodes[x].parent
			}
			if x < 0 || x == anchor {
				break
			}
			x = nodes[x].next
		}
	}
	return false
}

func (m *matcher) relTry(c *cComplex, i int, x int32) bool {
	if m.slow && m.failed(c, i, x, true) {
		return false
	}
	if !m.compound(&c.comps[i], x) {
		return false
	}
	if i == len(c.comps)-1 || m.rel(c, i+1, x) {
		return true
	}
	if m.slow {
		m.fail(c, i, x, true)
	}
	return false
}

func (m *matcher) has(s *cSimple, id int32) bool {
	for _, c := range s.sub.items {
		if c.never {
			continue
		}
		if c.fast != fastNone && !c.scoped {
			m.work += 4
			if m.slow {
				if m.hasFast(c)[id]&1 != 0 {
					return true
				}
				continue
			}
		}
		if m.rel(c, 0, id) {
			return true
		}
	}
	return false
}

// hasFast computes, for every node at once, whether a descendant (or a later
// sibling) matches the single compound of c. :has() of such a selector would
// otherwise rescan a subtree for every element, which is quadratic on deep
// or wide documents.
func (m *matcher) hasFast(c *cComplex) []uint8 {
	if arr, ok := m.fastHas[c]; ok {
		return arr
	}
	nodes := m.d.nodes
	arr := make([]uint8, len(nodes))
	// Preorder of every tree in the arena (the document, template contents,
	// detached subtrees); children come after their parents, so the reverse is
	// a valid bottom-up order.
	order := make([]int32, 0, len(nodes))
	var stack []int32
	for r := range nodes {
		if nodes[r].parent >= 0 {
			continue
		}
		stack = append(stack[:0], int32(r))
		for len(stack) > 0 {
			x := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			order = append(order, x)
			for ch := nodes[x].last; ch >= 0; ch = nodes[ch].prev {
				stack = append(stack, ch)
			}
		}
	}
	comp := &c.comps[0]
	for k := len(order) - 1; k >= 0; k-- {
		x := order[k]
		if nodes[x].kind != ElementNode {
			continue
		}
		if !(m.compound(comp, x) || arr[x]&1 != 0) {
			continue
		}
		if c.fast == fastDesc {
			if p := nodes[x].parent; p >= 0 {
				arr[p] |= 1
			}
			continue
		}
		for p := nodes[x].prev; p >= 0; p = nodes[p].prev {
			if nodes[p].kind == ElementNode {
				arr[p] |= 1
				break
			}
		}
	}
	if m.fastHas == nil {
		m.fastHas = make(map[*cComplex][]uint8)
	}
	m.fastHas[c] = arr
	return arr
}

func (m *matcher) compound(c *cCompound, id int32) bool {
	m.work++
	if m.work > slowAfter {
		m.slow = true
	}
	if m.treeRoot >= 0 && id == m.d.nodes[m.treeRoot].aux {
		return m.featureless(c, id)
	}
	for i := range c.simples {
		if !m.simple(&c.simples[i], id) {
			return false
		}
	}
	return true
}

func (m *matcher) simple(s *cSimple, id int32) bool {
	d := m.d
	r := &d.nodes[id]
	switch s.Kind {
	case selector.KindUniversal:
		return m.nsMatches(s, r.ns)
	case selector.KindType:
		want, wa := s.Name, s.atom
		if r.ns == HTML {
			want, wa = s.lname, s.latom
		}
		if wa != 0 {
			if r.name != wa {
				return false
			}
		} else if r.name < atom.Count || d.atomString(r.name) != want {
			return false
		}
		return m.nsMatches(s, r.ns)
	case selector.KindID:
		v, ok := m.attrByName(r, atomID, "id")
		if !ok {
			return false
		}
		if m.quirks {
			return eqBytes(v, s.lname, true)
		}
		return eqBytes(v, s.Name, false)
	case selector.KindClass:
		v, ok := m.attrByName(r, atomClass, "class")
		if !ok {
			return false
		}
		if m.quirks {
			return m.hasClass(v, s.lname)
		}
		return m.hasClass(v, s.Name)
	case selector.KindAttribute:
		return m.attribute(s, r)
	case selector.KindNesting:
		return id == m.scope
	case selector.KindPseudoClass:
		return m.pseudo(s, id)
	}
	return false
}

func (m *matcher) nsMatches(s *cSimple, ns Namespace) bool {
	switch s.NSKind {
	case selector.NSDefault:
		return s.NS == "" || ns.URI() == s.NS
	case selector.NSAny:
		return true
	case selector.NSNone:
		return ns == NoNamespace
	}
	return ns.URI() == s.NS
}

// attrByName finds the no-namespace attribute with the given name. a is the
// name's static atom, or 0.
func (m *matcher) attrByName(r *node, a atom.Atom, name string) ([]byte, bool) {
	d := m.d
	for i := int32(0); i < int32(r.nattr); i++ {
		at := &d.attrs[r.attr+i]
		if at.ns != NoNamespace {
			continue
		}
		if a != 0 {
			if at.name != a {
				continue
			}
		} else if at.name < atom.Count || d.atomString(at.name) != name {
			continue
		}
		return d.strBytes(at.value), true
	}
	return nil, false
}

func (m *matcher) hasClass(v []byte, name string) bool {
	for i := 0; i < len(v); {
		for i < len(v) && isASCIISpace(v[i]) {
			i++
		}
		j := i
		for j < len(v) && !isASCIISpace(v[j]) {
			j++
		}
		if j > i {
			if eqBytes(v[i:j], name, m.quirks) {
				return true
			}
		}
		i = j
	}
	return false
}

func isASCIISpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

// htmlInsensitiveAttrs is the list of attributes whose values HTML compares
// ASCII case-insensitively in selectors (HTML, "Case-sensitivity of selectors").
var htmlInsensitiveAttrs = map[string]bool{
	"accept": true, "accept-charset": true, "align": true, "alink": true, "axis": true, "bgcolor": true,
	"charset": true, "checked": true, "clear": true, "codetype": true, "color": true, "compact": true,
	"declare": true, "defer": true, "dir": true, "direction": true, "disabled": true, "enctype": true,
	"face": true, "frame": true, "hreflang": true, "http-equiv": true, "lang": true, "language": true,
	"link": true, "media": true, "method": true, "multiple": true, "nohref": true, "noresize": true,
	"noshade": true, "nowrap": true, "readonly": true, "rel": true, "rev": true, "rules": true,
	"scope": true, "scrolling": true, "selected": true, "shape": true, "target": true, "text": true,
	"type": true, "valign": true, "valuetype": true, "vlink": true,
}

func (m *matcher) attribute(s *cSimple, r *node) bool {
	d := m.d
	html := r.ns == HTML && !d.xml
	want, wa := s.Name, s.atom
	if html {
		want, wa = s.lname, s.latom
	}
	for i := int32(0); i < int32(r.nattr); i++ {
		at := &d.attrs[r.attr+i]
		switch s.NSKind {
		case selector.NSDefault, selector.NSNone:
			if at.ns != NoNamespace {
				continue
			}
		case selector.NSNamed:
			if at.ns.URI() != s.NS {
				continue
			}
		}
		if wa != 0 && at.ns == NoNamespace {
			if at.name != wa {
				continue
			}
		} else {
			n := d.atomString(at.name)
			if at.ns != NoNamespace {
				n = localPart(n)
			}
			if n != want {
				continue
			}
		}
		if s.AttrOp == selector.AttrExists {
			return true
		}
		fold := false
		switch s.Case {
		case selector.CaseInsensitive:
			fold = true
		case selector.CaseDefault:
			fold = html && at.ns == NoNamespace && htmlInsensitiveAttrs[want]
		}
		if attrValueMatches(s, d.strBytes(at.value), fold) {
			return true
		}
	}
	return false
}

// localPart strips the prefix the parser keeps on namespaced foreign attributes.
func localPart(n string) string {
	if i := strings.IndexByte(n, ':'); i >= 0 {
		return n[i+1:]
	}
	return n
}

// eqBytes compares v with w, which must already be lower case when fold is
// set. Working on the bytes keeps the hot path from copying attribute values.
func eqBytes(v []byte, w string, fold bool) bool {
	if len(v) != len(w) {
		return false
	}
	for i := range v {
		c := v[i]
		if fold {
			c = lowerASCII(c)
		}
		if c != w[i] {
			return false
		}
	}
	return true
}

// attrValueMatches applies the attribute matcher of s to a value; with fold
// set the comparison is ASCII case-insensitive.
func attrValueMatches(s *cSimple, v []byte, fold bool) bool {
	w := s.Value
	if fold {
		w = s.lvalue
	}
	switch s.AttrOp {
	case selector.AttrEquals:
		return eqBytes(v, w, fold)
	case selector.AttrIncludes:
		if w == "" {
			return false
		}
		for i := 0; i < len(w); i++ {
			if isASCIISpace(w[i]) {
				return false
			}
		}
		for i := 0; i < len(v); {
			for i < len(v) && isASCIISpace(v[i]) {
				i++
			}
			j := i
			for j < len(v) && !isASCIISpace(v[j]) {
				j++
			}
			if j > i && eqBytes(v[i:j], w, fold) {
				return true
			}
			i = j
		}
		return false
	case selector.AttrDashMatch:
		return eqBytes(v, w, fold) || (len(v) > len(w) && eqBytes(v[:len(w)], w, fold) && v[len(w)] == '-')
	case selector.AttrPrefix:
		return w != "" && len(v) >= len(w) && eqBytes(v[:len(w)], w, fold)
	case selector.AttrSuffix:
		return w != "" && len(v) >= len(w) && eqBytes(v[len(v)-len(w):], w, fold)
	case selector.AttrSubstring:
		if w == "" {
			return false
		}
		for i := 0; i+len(w) <= len(v); i++ {
			if eqBytes(v[i:i+len(w)], w, fold) {
				return true
			}
		}
	}
	return false
}
