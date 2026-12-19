package onehtml

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
)

// pseudo matches a pseudo-class against element id. Pseudo-classes that
// depend on state a static document cannot have (playback, fullscreen,
// user history) never match.
func (m *matcher) pseudo(s *cSimple, id int32) bool {
	d := m.d
	r := &d.nodes[id]
	switch s.Class {
	case selector.PseudoIs, selector.PseudoWhere:
		return m.list(s.sub, id)
	case selector.PseudoNot:
		return !m.list(s.sub, id)
	case selector.PseudoHas:
		return m.has(s, id)
	case selector.PseudoHost, selector.PseudoHostContext:
		return m.hostPseudo(s, id)
	case selector.PseudoHasSlotted:
		return m.hasSlotted(s, id)

	case selector.PseudoAnyLink, selector.PseudoLink:
		// HTML, "Pseudo-classes": a and area elements that have an href.
		return r.ns == HTML && (r.name == atom.A || d.atomString(r.name) == "area") && m.hasAttr(r, "href")
	case selector.PseudoBorderAttr:
		// HTML, "Rendering", tables: a border attribute whose value is not
		// equivalent to zero. A value that does not parse as a number counts
		// as a border of 1.
		v, ok := m.attrStr(r, "border")
		if !ok {
			return false
		}
		digits, ok := nonNegativeInteger(v)
		return !ok || digits != "0"
	case selector.PseudoListBox:
		// HTML, "Rendering", the select element: a select with multiple, or
		// whose display size (a size attribute that parses to a positive
		// integer, otherwise 1) is above 1, renders as a list box.
		if r.ns != HTML || d.atomString(r.name) != "select" {
			return false
		}
		if m.hasAttr(r, "multiple") {
			return true
		}
		v, ok := m.attrStr(r, "size")
		if !ok {
			return false
		}
		digits, ok := nonNegativeInteger(v)
		return ok && digits != "0" && digits != "1"
	case selector.PseudoTarget:
		return id == m.targetEl()
	case selector.PseudoTargetWithin:
		t := m.targetEl()
		for ; t >= 0; t = d.nodes[t].parent {
			if t == id {
				return true
			}
		}
		return false
	case selector.PseudoScope:
		return id == m.scope

	case selector.PseudoHover:
		return m.interaction(id, StateHover)
	case selector.PseudoActive:
		return m.interaction(id, StateActive)
	case selector.PseudoFocus:
		return m.interaction(id, StateFocus)
	case selector.PseudoFocusVisible:
		return m.interaction(id, StateFocusVisible)
	case selector.PseudoFocusWithin:
		return m.interaction(id, StateFocusWithin)

	case selector.PseudoRoot:
		p := r.parent
		return p >= 0 && d.nodes[p].kind == DocumentNode
	case selector.PseudoEmpty:
		for c := r.first; c >= 0; c = d.nodes[c].next {
			switch d.nodes[c].kind {
			case ElementNode:
				return false
			case TextNode:
				if d.nodes[c].data.n > 0 {
					return false
				}
			}
		}
		return true

	case selector.PseudoFirstChild, selector.PseudoFirstOfType:
		return m.position(id, s.ntype, false, nil) == 1
	case selector.PseudoLastChild, selector.PseudoLastOfType:
		return m.position(id, s.ntype, true, nil) == 1
	case selector.PseudoOnlyChild, selector.PseudoOnlyOfType:
		return m.position(id, s.ntype, false, nil) == 1 && m.position(id, s.ntype, true, nil) == 1
	case selector.PseudoNthChild, selector.PseudoNthOfType:
		if s.sub != nil && !m.list(s.sub, id) {
			return false
		}
		return nthMatches(s.A, s.B, m.position(id, s.ntype, false, s.sub))
	case selector.PseudoNthLastChild, selector.PseudoNthLastOfType:
		if s.sub != nil && !m.list(s.sub, id) {
			return false
		}
		return nthMatches(s.A, s.B, m.position(id, s.ntype, true, s.sub))

	case selector.PseudoDefined:
		return !(r.ns == HTML && validCustomElementName(d.atomString(r.name)))
	case selector.PseudoLang:
		return m.langMatches(s, id)
	case selector.PseudoDir:
		return len(s.Args) == 1 && m.direction(id) == s.Args[0].Value
	case selector.PseudoHeading:
		if r.ns != HTML {
			return false
		}
		n := d.atomString(r.name)
		if len(n) != 2 || n[0] != 'h' || n[1] < '1' || n[1] > '6' {
			return false
		}
		if len(s.Args) == 0 {
			return true
		}
		for _, a := range s.Args {
			if a.Int == int(n[1]-'0') {
				return true
			}
		}
		return false
	case selector.PseudoOpen, selector.PseudoClosed:
		if r.ns != HTML {
			return false
		}
		n := d.atomString(r.name)
		if n != "details" && n != "dialog" {
			return false
		}
		return m.hasAttr(r, "open") == (s.Class == selector.PseudoOpen)

	case selector.PseudoEnabled, selector.PseudoDisabled:
		if r.ns != HTML {
			return false
		}
		switch d.atomString(r.name) {
		case "button", "input", "select", "textarea", "fieldset", "optgroup", "option":
			return m.disabled(id) == (s.Class == selector.PseudoDisabled)
		}
		return false
	case selector.PseudoChecked:
		return r.ns == HTML && m.checked(id)
	case selector.PseudoDefault:
		return r.ns == HTML && m.isDefault(id)
	case selector.PseudoIndeterminate:
		return r.ns == HTML && m.indeterminate(id)
	case selector.PseudoRequired, selector.PseudoOptional:
		if r.ns != HTML || !m.requirable(id) {
			return false
		}
		return m.hasAttr(r, "required") == (s.Class == selector.PseudoRequired)
	case selector.PseudoReadWrite:
		return r.ns == HTML && m.readWrite(id)
	case selector.PseudoReadOnly:
		return r.ns == HTML && !m.readWrite(id)
	case selector.PseudoPlaceholderShown:
		return r.ns == HTML && m.placeholderShown(id)
	case selector.PseudoValid, selector.PseudoInvalid:
		v, ok := m.validity(id)
		return ok && v == (s.Class == selector.PseudoValid)
	case selector.PseudoInRange, selector.PseudoOutOfRange:
		v, ok := m.rangeState(id)
		return ok && v == (s.Class == selector.PseudoInRange)
	}
	// :visited, :local-link, :current, :past, :future, media and fullscreen
	// states and the rest need state a parsed document lacks.
	return false
}

func (m *matcher) interaction(id int32, st InteractionState) bool {
	return m.cfg.state != nil && m.cfg.state(m.d.h(id), st)
}

func (m *matcher) hasAttr(r *node, name string) bool {
	_, ok := m.attrStr(r, name)
	return ok
}

// attrStr returns the value of the no-namespace attribute with the given
// lower-case name. HTML parsing has already folded HTML attribute names.
func (m *matcher) attrStr(r *node, name string) (string, bool) {
	d := m.d
	for i := int32(0); i < int32(r.nattr); i++ {
		at := &d.attrs[r.attr+i]
		if at.ns == NoNamespace && d.atomString(at.name) == name {
			return d.str(at.value), true
		}
	}
	return "", false
}

// --- position ---

func nthMatches(a, b, pos int) bool {
	if a == 0 {
		return pos == b
	}
	diff := int64(pos) - int64(b)
	if diff%int64(a) != 0 {
		return false
	}
	return diff/int64(a) >= 0
}

type typeKey struct {
	name atom.Atom
	ns   Namespace
}

// posCache holds sibling positions for whole parents, filled when a matcher
// finds that walking siblings per element is costing it too much. Positions
// are 1-based; zero means not yet filled.
type posCache struct {
	fwd, bwd, tfwd, tbwd []int32
}

func (m *matcher) position(id int32, ofType, fromEnd bool, of *cList) int {
	d := m.d
	nodes := d.nodes
	if of == nil && m.slow && nodes[id].parent >= 0 {
		pc := m.pos
		if pc == nil {
			n := len(nodes)
			pc = &posCache{make([]int32, n), make([]int32, n), make([]int32, n), make([]int32, n)}
			m.pos = pc
		}
		if pc.fwd[id] == 0 {
			m.fillPositions(nodes[id].parent)
		}
		switch {
		case ofType && fromEnd:
			return int(pc.tbwd[id])
		case ofType:
			return int(pc.tfwd[id])
		case fromEnd:
			return int(pc.bwd[id])
		}
		return int(pc.fwd[id])
	}
	n := 1
	r := &nodes[id]
	step := func(s int32) int32 {
		if fromEnd {
			return nodes[s].next
		}
		return nodes[s].prev
	}
	for s := step(id); s >= 0; s = step(s) {
		sn := &nodes[s]
		if sn.kind != ElementNode {
			continue
		}
		m.work++
		if ofType && (sn.name != r.name || sn.ns != r.ns) {
			continue
		}
		if of != nil && !m.list(of, s) {
			continue
		}
		n++
	}
	return n
}

// fillPositions numbers the element children of parent: from the start and
// the end, among all siblings and among siblings of the same type.
func (m *matcher) fillPositions(parent int32) {
	nodes := m.d.nodes
	pc := m.pos
	// Most parents have a handful of distinct element types, so the counts
	// live in a small array searched linearly; a parent with more spills into
	// a map.
	type count struct {
		k typeKey
		n int32
	}
	var small [16]count
	nsmall := 0
	var spill map[typeKey]int32
	counter := func(k typeKey) *int32 {
		for i := 0; i < nsmall; i++ {
			if small[i].k == k {
				return &small[i].n
			}
		}
		if nsmall < len(small) {
			small[nsmall] = count{k: k}
			nsmall++
			return &small[nsmall-1].n
		}
		return nil
	}
	n := int32(0)
	for c := nodes[parent].first; c >= 0; c = nodes[c].next {
		if nodes[c].kind != ElementNode {
			continue
		}
		n++
		k := typeKey{nodes[c].name, nodes[c].ns}
		pc.fwd[c] = n
		if p := counter(k); p != nil {
			*p++
			pc.tfwd[c] = *p
		} else {
			if spill == nil {
				spill = make(map[typeKey]int32)
			}
			spill[k]++
			pc.tfwd[c] = spill[k]
		}
	}
	for c := nodes[parent].first; c >= 0; c = nodes[c].next {
		if nodes[c].kind != ElementNode {
			continue
		}
		k := typeKey{nodes[c].name, nodes[c].ns}
		total := spill[k]
		if p := counter(k); p != nil {
			total = *p
		}
		pc.bwd[c] = n - pc.fwd[c] + 1
		pc.tbwd[c] = total - pc.tfwd[c] + 1
	}
}

// --- :target ---

func (m *matcher) targetEl() int32 {
	if m.targetOK {
		return m.target
	}
	m.targetOK = true
	m.target = -1
	if !m.cfg.hasFragment || m.cfg.fragment == "" {
		return -1
	}
	frag := m.cfg.fragment
	if t := m.findFragment(frag); t >= 0 {
		m.target = t
	} else if dec, ok := percentDecode(frag); ok && dec != frag {
		m.target = m.findFragment(dec)
	}
	return m.target
}

// findFragment is the HTML "find a potential indicated element": the first
// element with that id, else the first a element with that name.
func (m *matcher) findFragment(f string) int32 {
	d := m.d
	nameHit := int32(-1)
	for n := range d.Root().Descendants() {
		r := n.rec()
		if r.kind != ElementNode {
			continue
		}
		if v, ok := m.attrStr(r, "id"); ok && v == f {
			return n.id
		}
		if nameHit < 0 && r.ns == HTML && r.name == atom.A {
			if v, ok := m.attrStr(r, "name"); ok && v == f {
				nameHit = n.id
			}
		}
	}
	return nameHit
}

func percentDecode(s string) (string, bool) {
	if !strings.Contains(s, "%") {
		return s, false
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && isHex(s[i+1]) && isHex(s[i+2]) {
			b = append(b, unhex(s[i+1])<<4|unhex(s[i+2]))
			i += 2
			continue
		}
		b = append(b, s[i])
	}
	return string(b), true
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c <= '9':
		return c - '0'
	case c >= 'a':
		return c - 'a' + 10
	}
	return c - 'A' + 10
}

// validCustomElementName is the HTML "valid custom element name" production.
// Such an element is not :defined: no script upgrades it.
func validCustomElementName(n string) bool {
	if len(n) < 2 || n[0] < 'a' || n[0] > 'z' || !strings.Contains(n, "-") {
		return false
	}
	switch n {
	case "annotation-xml", "color-profile", "font-face", "font-face-src", "font-face-uri",
		"font-face-format", "font-face-name", "missing-glyph":
		return false
	}
	for _, c := range n {
		switch {
		case c == '-' || c == '.' || c == '_' || c == 0xB7 || '0' <= c && c <= '9' || 'a' <= c && c <= 'z':
		case 0xC0 <= c && c <= 0xD6, 0xD8 <= c && c <= 0xF6, 0xF8 <= c && c <= 0x37D,
			0x37F <= c && c <= 0x1FFF, 0x200C <= c && c <= 0x200D, 0x203F <= c && c <= 0x2040,
			0x2070 <= c && c <= 0x218F, 0x2C00 <= c && c <= 0x2FEF, 0x3001 <= c && c <= 0xD7FF,
			0xF900 <= c && c <= 0xFDCF, 0xFDF0 <= c && c <= 0xFFFD, 0x10000 <= c && c <= 0xEFFFF:
		default:
			return false
		}
	}
	return true
}
