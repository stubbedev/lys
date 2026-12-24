// Package style is the value half of the CSS cascade: the property table,
// declarations and shorthand expansion, custom properties with var()
// substitution, the CSS-wide keywords, typed computed values (lengths, colors,
// math functions, fonts, display and the other properties the accessibility
// tree reads) and their CSSOM serialization.
//
// It knows nothing about documents. A caller (the cascade) hands it an
// element's winning declarations in ascending precedence and the parent's
// computed style, and reads values back by property. Values are held as token
// ranges until first read; typed values are built on demand and cached.
//
// Nothing recurses on input depth: math functions, var() substitution and
// custom-property cycle detection use explicit stacks, and every expansion is
// bounded by the limits in Limits.
package style

import "sort"

// propInfo is one row of the generated property table.
type propInfo struct {
	name      string
	inherited uint8 // 0 no, 1 yes, 2 not stated
	initial   string
	alias     string // legacy alias of this property, if any
	longhands string // space-separated longhands of a shorthand
	reset     string // space-separated reset-only longhands
	kws       string // space-separated keywords, when the value syntax is only keywords
	logical   string // logical property group, e.g. "margin"
}

// Prop identifies a known CSS property (not a custom property). The zero value
// is "no property". Legacy aliases such as -webkit-align-items resolve to the
// property they alias.
type Prop uint16

// specLonghands keeps the longhands the table lists for the two properties
// that are read as longhands, for the property probe.
var specLonghands = map[string]string{}

func init() {
	// Browsers treat text-align and vertical-align as longhands and report
	// them under their own names ("start", "baseline"), though CSS Text 4 and
	// CSS Inline 3 turned them into shorthands of text-align-all and
	// text-align-last, and of alignment-baseline, baseline-shift and
	// baseline-source. Reading them as longhands gives the values pages see.
	for i := range propTable {
		switch propTable[i].name {
		case "text-align", "vertical-align":
			specLonghands[propTable[i].name] = propTable[i].longhands
		}
		switch propTable[i].name {
		case "font-synthesis":
			// Fonts 4 section 7 names four longhands; the generated row lacks
			// the position one.
			propTable[i].longhands = "font-synthesis-weight font-synthesis-style font-synthesis-small-caps font-synthesis-position"
		case "column-width":
			// Multicol 1 gives auto; the generated row carries no value.
			propTable[i].initial = "auto"
		case "text-align":
			propTable[i].longhands = ""
			propTable[i].kws = "start end left right center justify match-parent justify-all -webkit-left -webkit-right -webkit-center -internal-center -internal-table"
		case "vertical-align":
			propTable[i].longhands = ""
		}
	}
}

// NumProps is one more than the largest Prop value, for arrays indexed by Prop.
var NumProps = len(propTable) + 1

// asciiLower returns s with ASCII upper-case letters folded; s is returned
// unchanged (no allocation) when it has none.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; 'A' <= c && c <= 'Z' {
			b := []byte(s)
			for ; i < len(b); i++ {
				if 'A' <= b[i] && b[i] <= 'Z' {
					b[i] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

func asciiEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// Lookup finds a property by name, ASCII case-insensitively. A legacy alias
// resolves to the property it stands for. Custom properties and unknown names
// report false.
func Lookup(name string) (Prop, bool) {
	name = asciiLower(name)
	i := sort.Search(len(propTable), func(i int) bool { return propTable[i].name >= name })
	if i == len(propTable) || propTable[i].name != name {
		return 0, false
	}
	if a := propTable[i].alias; a != "" {
		return Lookup(a)
	}
	return Prop(i + 1), true
}

// mustProp is Lookup for names known to be in the table.
func mustProp(name string) Prop {
	p, ok := Lookup(name)
	if !ok {
		panic("style: property missing from table: " + name)
	}
	return p
}

func (p Prop) info() *propInfo { return &propTable[p-1] }

// Name returns the property's name in lower case.
func (p Prop) Name() string { return p.info().name }

// Inherited reports whether the property inherits by default. A property whose
// source does not say is taken as not inherited.
func (p Prop) Inherited() bool { return p.info().inherited == 1 }

// Initial returns the initial value as the specification writes it. For a
// shorthand, and for the few properties whose initial value depends on the
// user agent, it is prose; use Style.Get for a usable value.
func (p Prop) Initial() string { return p.info().initial }

// IsShorthand reports whether the property sets other properties.
func (p Prop) IsShorthand() bool { return p.info().longhands != "" }

// Longhands returns the properties a shorthand names directly (nested
// shorthands stay as they are), followed by its reset-only longhands.
func (p Prop) Longhands() []Prop {
	in := p.info()
	if in.longhands == "" {
		return nil
	}
	var out []Prop
	for _, l := range splitSpace(in.longhands) {
		if q, ok := Lookup(l); ok {
			out = append(out, q)
		}
	}
	for _, l := range splitSpace(in.reset) {
		if q, ok := Lookup(l); ok {
			out = append(out, q)
		}
	}
	return out
}

// leaves appends the leaf longhands of p (p itself for a longhand), reset-only
// ones included, in table order, each once.
func (p Prop) leaves(dst []Prop) []Prop {
	if !p.IsShorthand() {
		return append(dst, p)
	}
	stack := []Prop{p}
	seen := map[Prop]bool{p: true}
	var out []Prop
	for len(stack) > 0 {
		q := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !q.IsShorthand() {
			out = append(out, q)
			continue
		}
		ls := q.Longhands()
		for i := len(ls) - 1; i >= 0; i-- {
			if !seen[ls[i]] {
				seen[ls[i]] = true
				stack = append(stack, ls[i])
			}
		}
	}
	return append(dst, out...)
}

func splitSpace(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		j := i
		for j < len(s) && s[j] != ' ' {
			j++
		}
		if j > i {
			out = append(out, s[i:j])
		}
		i = j + 1
	}
	return out
}
