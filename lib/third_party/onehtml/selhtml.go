package onehtml

import (
	"regexp"
	"strings"
	"unicode"
	u8 "unicode/utf8"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
)

// htmlFacts caches answers that need a pass over the document: radio groups,
// the selected option of a select and the document's default language.
type htmlFacts struct {
	radios    map[radioKey]int32
	radioDone bool
	selected  map[int32]int32
	pragma    string
	pragmaOK  bool
	patterns  map[string]*regexp.Regexp
}

type radioKey struct {
	root, owner int32
	name        string
}

func (m *matcher) f() *htmlFacts {
	if m.facts == nil {
		m.facts = &htmlFacts{}
	}
	return m.facts
}

func (m *matcher) name(id int32) string { return m.d.atomString(m.d.nodes[id].name) }

func (m *matcher) isHTML(id int32, name string) bool {
	r := &m.d.nodes[id]
	return r.kind == ElementNode && r.ns == HTML && m.d.atomString(r.name) == name
}

// inputType returns the input's type state, the lower-case keyword.
func (m *matcher) inputType(id int32) string {
	v, _ := m.attrStr(&m.d.nodes[id], "type")
	v = asciiLowerString(v)
	switch v {
	case "hidden", "text", "search", "tel", "url", "email", "password", "date", "month", "week", "time",
		"datetime-local", "number", "range", "color", "checkbox", "radio", "file", "submit", "image",
		"reset", "button":
		return v
	}
	return "text"
}

// --- disabled ---

// disabledAttr is the element's own disabled flag: the disabled attribute,
// unless a form-state override says otherwise.
func (m *matcher) disabledAttr(id int32) bool {
	if v, ok := m.override(id, FormDisabled); ok {
		return v
	}
	return m.hasAttr(&m.d.nodes[id], "disabled")
}

// disabled reports whether the element (one that can be disabled) is.
func (m *matcher) disabled(id int32) bool {
	d := m.d
	r := &d.nodes[id]
	switch d.atomString(r.name) {
	case "optgroup":
		return m.disabledAttr(id)
	case "option":
		if m.disabledAttr(id) {
			return true
		}
		p := r.parent
		return p >= 0 && m.isHTML(p, "optgroup") && m.disabledAttr(p)
	}
	if m.disabledAttr(id) {
		return true
	}
	// HTML, "disabled fieldset": a descendant of a disabled fieldset is
	// disabled unless it is inside that fieldset's first legend child.
	child := id
	for p := r.parent; p >= 0 && d.nodes[p].kind == ElementNode; child, p = p, d.nodes[p].parent {
		if m.isHTML(p, "fieldset") && m.disabledAttr(p) {
			legend := int32(-1)
			for c := d.nodes[p].first; c >= 0; c = d.nodes[c].next {
				if m.isHTML(c, "legend") {
					legend = c
					break
				}
			}
			if child != legend {
				return true
			}
		}
	}
	return false
}

// --- checked, default, indeterminate ---

func (m *matcher) checked(id int32) bool {
	r := &m.d.nodes[id]
	switch m.name(id) {
	case "input":
		switch m.inputType(id) {
		case "checkbox":
			if v, ok := m.override(id, FormChecked); ok {
				return v
			}
			return m.hasAttr(r, "checked")
		case "radio":
			return m.radioChecked(id)
		}
	case "option":
		return m.optionSelected(id)
	}
	return false
}

// optionSelected is the option's selectedness after the select's reset
// algorithm (HTML, "selectedness setting algorithm").
func (m *matcher) optionSelected(id int32) bool {
	d := m.d
	sel := m.selectOf(id)
	if sel < 0 {
		return m.optionFlag(id)
	}
	f := m.f()
	if w, ok := f.selected[sel]; ok {
		if w == -2 { // multiple
			return m.optionFlag(id)
		}
		return w == id
	}
	if f.selected == nil {
		f.selected = map[int32]int32{}
	}
	sr := &d.nodes[sel]
	if m.hasAttr(sr, "multiple") {
		f.selected[sel] = -2
		return m.optionFlag(id)
	}
	size := 1
	if v, ok := m.attrStr(sr, "size"); ok {
		if n, ok := parseNonNegInt(v); ok && n > 0 {
			size = n
		}
	}
	winner, first := int32(-1), int32(-1)
	m.eachOption(sel, func(o int32) {
		if m.optionFlag(o) {
			winner = o
		}
		if first < 0 && !m.disabled(o) {
			first = o
		}
	})
	if winner < 0 && size == 1 {
		winner = first
	}
	f.selected[sel] = winner
	return winner == id
}

// optionFlag is the option's own selectedness before the select resets it:
// the selected attribute, unless a form-state override says otherwise.
func (m *matcher) optionFlag(id int32) bool {
	if v, ok := m.override(id, FormChecked); ok {
		return v
	}
	return m.hasAttr(&m.d.nodes[id], "selected")
}

// selectOf returns the select an option belongs to: its parent, or the parent
// of its optgroup parent.
func (m *matcher) selectOf(id int32) int32 {
	d := m.d
	p := d.nodes[id].parent
	if p >= 0 && m.isHTML(p, "optgroup") {
		p = d.nodes[p].parent
	}
	if p >= 0 && m.isHTML(p, "select") {
		return p
	}
	return -1
}

// eachOption visits the options of a select in tree order: its option
// children and those of its optgroup children.
func (m *matcher) eachOption(sel int32, f func(int32)) {
	d := m.d
	for c := d.nodes[sel].first; c >= 0; c = d.nodes[c].next {
		switch {
		case m.isHTML(c, "option"):
			f(c)
		case m.isHTML(c, "optgroup"):
			for o := d.nodes[c].first; o >= 0; o = d.nodes[o].next {
				if m.isHTML(o, "option") {
					f(o)
				}
			}
		}
	}
}

func (m *matcher) rootOf(id int32) int32 {
	nodes := m.d.nodes
	for nodes[id].parent >= 0 {
		id = nodes[id].parent
	}
	return id
}

// formOwner is the form element a control belongs to, or -1: the one its
// form attribute names, else its nearest form ancestor.
func (m *matcher) formOwner(id int32) int32 {
	d := m.d
	r := &d.nodes[id]
	if v, ok := m.attrStr(r, "form"); ok {
		for n := range d.h(m.rootOf(id)).Descendants() {
			if n.rec().kind == ElementNode {
				if iv, ok := m.attrStr(n.rec(), "id"); ok && iv == v {
					if m.isHTML(n.id, "form") {
						return n.id
					}
					return -1
				}
			}
		}
		return -1
	}
	for p := r.parent; p >= 0 && d.nodes[p].kind == ElementNode; p = d.nodes[p].parent {
		if m.isHTML(p, "form") {
			return p
		}
	}
	return -1
}

func (m *matcher) radioKeyOf(id int32) radioKey {
	name, _ := m.attrStr(&m.d.nodes[id], "name")
	return radioKey{m.rootOf(id), m.formOwner(id), name}
}

// radioFlag is a radio button's own checkedness before its group's
// exclusivity applies: the checked attribute, unless overridden.
func (m *matcher) radioFlag(id int32) bool {
	if v, ok := m.override(id, FormChecked); ok {
		return v
	}
	return m.hasAttr(&m.d.nodes[id], "checked")
}

// radioIndex records, for each radio button group, the last button in tree
// order whose checked attribute is set: inserting a checked radio unchecks
// the others of its group.
func (m *matcher) radioIndex() map[radioKey]int32 {
	f := m.f()
	if f.radioDone {
		return f.radios
	}
	f.radioDone = true
	f.radios = map[radioKey]int32{}
	d := m.d
	for r := range d.nodes {
		if d.nodes[r].parent >= 0 {
			continue
		}
		for n := range d.h(int32(r)).Descendants() {
			rec := n.rec()
			if rec.kind != ElementNode || rec.ns != HTML || rec.name != atom.Input {
				continue
			}
			if m.inputType(n.id) != "radio" || !m.radioFlag(n.id) {
				continue
			}
			if k := m.radioKeyOf(n.id); k.name != "" {
				f.radios[k] = n.id
			}
		}
	}
	return f.radios
}

func (m *matcher) radioChecked(id int32) bool {
	if !m.radioFlag(id) {
		return false
	}
	k := m.radioKeyOf(id)
	if k.name == "" {
		return true
	}
	return m.radioIndex()[k] == id
}

func (m *matcher) indeterminate(id int32) bool {
	r := &m.d.nodes[id]
	switch m.name(id) {
	case "progress":
		if v, ok := m.override(id, FormIndeterminate); ok {
			return v
		}
		return !m.hasAttr(r, "value")
	case "input":
		t := m.inputType(id)
		if t != "radio" && t != "checkbox" {
			return false
		}
		if v, ok := m.override(id, FormIndeterminate); ok {
			return v
		}
		// The indeterminate IDL attribute cannot be set in markup, so a
		// checkbox never is; a radio button is when its group has no checked button.
		if t != "radio" {
			return false
		}
		k := m.radioKeyOf(id)
		if k.name == "" {
			return !m.radioFlag(id)
		}
		_, any := m.radioIndex()[k]
		return !any
	}
	return false
}

func (m *matcher) isSubmitButton(id int32) bool {
	switch m.name(id) {
	case "button":
		v, _ := m.attrStr(&m.d.nodes[id], "type")
		v = asciiLowerString(v)
		return v != "reset" && v != "button"
	case "input":
		t := m.inputType(id)
		return t == "submit" || t == "image"
	}
	return false
}

func (m *matcher) isDefault(id int32) bool {
	d := m.d
	r := &d.nodes[id]
	switch m.name(id) {
	case "input":
		switch m.inputType(id) {
		case "checkbox", "radio":
			return m.hasAttr(r, "checked")
		}
	case "option":
		return m.hasAttr(r, "selected")
	}
	if !m.isSubmitButton(id) {
		return false
	}
	form := m.formOwner(id)
	if form < 0 {
		return false
	}
	// The default button is the first submit button the form owns.
	for n := range d.h(m.rootOf(form)).Descendants() {
		if n.rec().kind == ElementNode && m.isSubmitButton(n.id) && m.formOwner(n.id) == form {
			return n.id == id
		}
	}
	return false
}

// --- required, read-write, placeholder ---

func (m *matcher) requirable(id int32) bool {
	switch m.name(id) {
	case "select", "textarea":
		return true
	case "input":
		switch m.inputType(id) {
		case "hidden", "range", "color", "submit", "image", "reset", "button":
			return false
		}
		return true
	}
	return false
}

func (m *matcher) readWrite(id int32) bool {
	r := &m.d.nodes[id]
	switch m.name(id) {
	case "textarea":
		return !m.hasAttr(r, "readonly") && !m.disabled(id)
	case "input":
		switch m.inputType(id) {
		case "text", "search", "tel", "url", "email", "password", "date", "month", "week", "time", "datetime-local", "number":
			return !m.hasAttr(r, "readonly") && !m.disabled(id)
		}
		return false
	}
	return m.editable(id)
}

// editable follows contenteditable up the ancestors: the nearest element with
// a recognised value decides.
func (m *matcher) editable(id int32) bool {
	d := m.d
	for p := id; p >= 0 && d.nodes[p].kind == ElementNode; p = d.nodes[p].parent {
		if d.nodes[p].ns != HTML {
			continue
		}
		if v, ok := m.attrStr(&d.nodes[p], "contenteditable"); ok {
			switch asciiLowerString(v) {
			case "", "true", "plaintext-only":
				return true
			case "false":
				return false
			}
		}
	}
	return false
}

func (m *matcher) placeholderShown(id int32) bool {
	r := &m.d.nodes[id]
	ph, ok := m.attrStr(r, "placeholder")
	if !ok || ph == "" {
		return false
	}
	switch m.name(id) {
	case "textarea":
		for c := r.first; c >= 0; c = m.d.nodes[c].next {
			if m.d.nodes[c].kind == TextNode && m.d.nodes[c].data.n > 0 {
				return false
			}
		}
		return true
	case "input":
		switch m.inputType(id) {
		case "text", "search", "tel", "url", "email", "password", "number":
			v, _ := m.attrStr(r, "value")
			return v == ""
		}
	}
	return false
}

// --- :lang and :dir ---

// language returns the language of an element (HTML, "language"): the lang
// attribute of the nearest ancestor-or-self that has one, else the
// document's content-language pragma.
func (m *matcher) language(id int32) (string, bool) {
	d := m.d
	for p := id; p >= 0 && d.nodes[p].kind == ElementNode; p = d.nodes[p].parent {
		r := &d.nodes[p]
		if v, ok := m.attrStr(r, "lang"); ok {
			return v, true
		}
		if r.ns != HTML {
			for i := int32(0); i < int32(r.nattr); i++ {
				if at := &d.attrs[r.attr+i]; at.ns == XML && localPart(d.atomString(at.name)) == "lang" {
					return d.str(at.value), true
				}
			}
		}
	}
	f := m.f()
	if !f.pragmaOK {
		f.pragmaOK = true
		for n := range d.Root().Descendants() {
			if n.rec().kind != ElementNode || !n.Is("meta") {
				continue
			}
			if he, _ := m.attrStr(n.rec(), "http-equiv"); equalFold(he, "content-language") {
				if c, ok := m.attrStr(n.rec(), "content"); ok && !strings.Contains(c, ",") {
					f.pragma = strings.Trim(c, " \t\n\f\r")
					break
				}
			}
		}
	}
	if f.pragma != "" {
		return f.pragma, true
	}
	return "", false
}

func (m *matcher) langMatches(s *cSimple, id int32) bool {
	lang, ok := m.language(id)
	for _, a := range s.Args {
		if langRangeMatches(a.Value, lang, ok) {
			return true
		}
	}
	return false
}

// langRangeMatches is extended filtering of RFC 4647, section 3.3.2, with
// the wildcard rules of Selectors 4. An element with no language, or with
// the empty language, matches only the empty range.
func langRangeMatches(rng, tag string, known bool) bool {
	if rng == "" {
		return !known || tag == ""
	}
	if !known || tag == "" {
		return false
	}
	rs := strings.Split(asciiLowerString(rng), "-")
	ts := strings.Split(asciiLowerString(tag), "-")
	if rs[0] != "*" && rs[0] != ts[0] {
		return false
	}
	ti := 1
	for ri := 1; ri < len(rs); ri++ {
		if rs[ri] == "*" {
			continue
		}
		matched := false
		for ti < len(ts) {
			if ts[ti] == rs[ri] {
				ti++
				matched = true
				break
			}
			if len(ts[ti]) == 1 {
				return false
			}
			ti++
		}
		if !matched {
			return false
		}
	}
	return true
}

// direction returns "ltr" or "rtl" (HTML, "the directionality of an element").
func (m *matcher) direction(id int32) string {
	d := m.d
	for p := id; p >= 0 && d.nodes[p].kind == ElementNode; p = d.nodes[p].parent {
		r := &d.nodes[p]
		if r.ns != HTML {
			continue
		}
		v, _ := m.attrStr(r, "dir")
		switch asciiLowerString(v) {
		case "ltr":
			return "ltr"
		case "rtl":
			return "rtl"
		case "auto":
			return m.autoDirection(p)
		}
		switch d.atomString(r.name) {
		case "bdi":
			return m.autoDirection(p)
		case "input":
			if m.inputType(p) == "tel" {
				return "ltr"
			}
		}
	}
	return "ltr"
}

// autoDirection finds the first strong character in the element's text,
// skipping bdi, script, style and textarea descendants and those with their
// own dir attribute, and answers ltr when there is none.
func (m *matcher) autoDirection(id int32) string {
	d := m.d
	r := &d.nodes[id]
	if d.atomString(r.name) == "input" {
		v, _ := m.attrStr(r, "value")
		if s := strongDirection(v); s != "" {
			return s
		}
		return "ltr"
	}
	x := r.first
	for x >= 0 {
		n := &d.nodes[x]
		skip := false
		switch n.kind {
		case TextNode:
			if dir := strongDirection(d.str(n.data)); dir != "" {
				return dir
			}
		case ElementNode:
			if n.ns == HTML {
				switch d.atomString(n.name) {
				case "bdi", "script", "style", "textarea":
					skip = true
				}
				if v, ok := m.attrStr(n, "dir"); ok {
					switch asciiLowerString(v) {
					case "ltr", "rtl", "auto":
						skip = true
					}
				}
			}
		}
		if !skip && n.first >= 0 {
			x = n.first
			continue
		}
		for x >= 0 && x != id && d.nodes[x].next < 0 {
			x = d.nodes[x].parent
		}
		if x < 0 || x == id {
			break
		}
		x = d.nodes[x].next
	}
	return "ltr"
}

// strongDirection returns the direction of the first strong character of s,
// or "" when it has none.
func strongDirection(s string) string {
	for i := 0; i < len(s); {
		c, n := u8.DecodeRuneInString(s[i:])
		i += n
		switch {
		case c == 0x200F:
			return "rtl"
		case c == 0x200E:
			return "ltr"
		case !unicode.IsLetter(c):
		case c >= 0x0590 && c <= 0x08FF, c >= 0xFB1D && c <= 0xFDFF, c >= 0xFE70 && c <= 0xFEFF,
			c >= 0x10800 && c <= 0x10FFF, c >= 0x1E800 && c <= 0x1EFFF:
			return "rtl"
		default:
			return "ltr"
		}
	}
	return ""
}
