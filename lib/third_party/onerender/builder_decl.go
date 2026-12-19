package onerender

import (
	"iter"
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
)

// A Declaration is an ordered list of CSS property declarations: the style a
// node of a [Builder] is given, written without a style sheet.
//
// Values are CSS text exactly as they would follow the colon in a style
// attribute ("1px solid red", "calc(100% - 2em)", "var(--gap)"), or numbers
// in px through [Declaration.SetPx]. A declaration the CSS grammar rejects for
// its property is ignored, as a browser ignores it in a style attribute: the
// earlier value of the property stays. [Declaration.TrySet] reports whether
// the declaration was accepted. A later declaration of a property replaces an
// earlier one, and a shorthand set after a longhand overrides it, as in a
// style attribute.
//
// The zero Declaration is empty and ready to use. A Declaration is a plain
// value with no link to any node: [Builder.SetDeclaration] copies it in.
type Declaration struct {
	props []declProp
}

type declProp struct{ name, value string }

// hostScopeProperty is the custom property that tags a subtree with a host
// number in the display list.
const hostScopeProperty = "--host-scope"

// Set declares property as value. A property name is matched without regard
// to ASCII case, except for custom properties ("--x"), whose names are exact.
// A declaration that does not parse for the property, an empty value and a
// name that is not a CSS identifier are ignored; use [Declaration.TrySet] to
// learn which.
func (d *Declaration) Set(property, value string) { d.TrySet(property, value) }

// TrySet is [Declaration.Set] reporting whether the declaration was accepted.
// A rejected declaration changes nothing.
func (d *Declaration) TrySet(property, value string) bool {
	name, ok := declName(property)
	if !ok {
		return false
	}
	value = strings.TrimSpace(value)
	if value == "" || !declValueOK(name, value) {
		return false
	}
	d.put(name, value)
	return true
}

// SetPx declares property as a length of px CSS pixels. A value that is not a
// finite number is ignored.
func (d *Declaration) SetPx(property string, px float64) {
	if math.IsNaN(px) || math.IsInf(px, 0) {
		return
	}
	d.Set(property, pxText(px))
}

// SetHostScope tags the node and what is below it with a host number: the
// display list brackets its contents in a host scope carrying v, and the node
// paints as a unit as if it had isolation: isolate. It has no effect on
// geometry. A host scope set on a descendant nests inside this one.
func (d *Declaration) SetHostScope(v int) {
	d.put(hostScopeProperty, strconv.Itoa(v))
}

// HostScope returns the host number set by [Declaration.SetHostScope] or by
// the --host-scope custom property.
func (d *Declaration) HostScope() (v int, ok bool) {
	s, ok := d.Get(hostScopeProperty)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// Get returns the value declared for property and whether there is one.
func (d *Declaration) Get(property string) (string, bool) {
	name, ok := declName(property)
	if !ok {
		return "", false
	}
	for i := len(d.props) - 1; i >= 0; i-- {
		if d.props[i].name == name {
			return d.props[i].value, true
		}
	}
	return "", false
}

// Remove forgets the declaration of property, if there is one.
func (d *Declaration) Remove(property string) {
	name, ok := declName(property)
	if !ok {
		return
	}
	d.drop(name)
}

// Clear forgets every declaration.
func (d *Declaration) Clear() { d.props = d.props[:0] }

// Len returns the number of declared properties.
func (d *Declaration) Len() int { return len(d.props) }

// All iterates the declarations in cascade order: a property declared twice
// shows once, at the place of its last declaration.
func (d *Declaration) All() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, p := range d.props {
			if !yield(p.name, p.value) {
				return
			}
		}
	}
}

// Clone returns a copy that shares nothing with d.
func (d *Declaration) Clone() Declaration {
	return Declaration{props: append([]declProp(nil), d.props...)}
}

// String writes the declaration as the text of a style attribute.
func (d *Declaration) String() string {
	var b strings.Builder
	d.write(&b)
	return b.String()
}

func (d *Declaration) write(b *strings.Builder) {
	for i, p := range d.props {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(p.name)
		b.WriteByte(':')
		b.WriteString(p.value)
	}
}

func (d *Declaration) put(name, value string) {
	d.drop(name)
	d.props = append(d.props, declProp{name, value})
}

func (d *Declaration) drop(name string) {
	for i, p := range d.props {
		if p.name == name {
			d.props = append(d.props[:i], d.props[i+1:]...)
			return
		}
	}
}

// declName normalizes a property name; ok is false for text that is not a
// CSS identifier.
func declName(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 256 {
		return "", false
	}
	custom := len(s) > 2 && s[0] == '-' && s[1] == '-'
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c >= 0x80:
		case c >= 'A' && c <= 'Z':
		default:
			return "", false
		}
	}
	if custom {
		return s, true
	}
	return asciiLower(s), true
}

// declValueOK reports whether a value can stand alone as the value of name.
func declValueOK(name, value string) bool {
	if len(value) > 1<<20 {
		return false
	}
	if len(name) > 2 && name[0] == '-' && name[1] == '-' {
		// A custom property takes any balanced token stream, but a top-level
		// semicolon would end the declaration.
		return balancedValue(value)
	}
	if !balancedValue(value) {
		return false
	}
	return css.ValidDeclaration(name, value)
}

// balancedValue reports whether value has no top-level ";" or "}" and closes
// every string and bracket it opens, so that it cannot end its declaration
// early when written into a style attribute.
func balancedValue(v string) bool {
	depth := 0
	var quote byte
	for i := 0; i < len(v); i++ {
		c := v[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			} else if c == '\n' {
				return false
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '\\':
			i++
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
			if depth < 0 {
				return false
			}
		case c == ';' && depth == 0:
			return false
		}
	}
	return depth == 0 && quote == 0
}

// pxText writes px as a CSS length, rounded to four decimals.
func pxText(px float64) string {
	v := math.Round(px*1e4) / 1e4
	if v == 0 {
		return "0px"
	}
	return strconv.FormatFloat(v, 'f', -1, 64) + "px"
}
