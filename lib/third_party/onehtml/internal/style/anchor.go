package style

import "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"

// Anchor functions (CSS Anchor Positioning 1, sections 3.2 and 5.1):
//
//	anchor()      = anchor( <anchor-name>? && <anchor-side>, <length-percentage>? )
//	anchor-size() = anchor( [ <anchor-name> || <anchor-size> ]?, <length-percentage>? )
//
// Their result depends on layout, so the cascade cannot fold them. They are
// valid wherever the specification puts them (anchor() in the inset
// properties, anchor-size() in the sizing, inset and margin properties),
// also as an operand of calc() and its siblings; the computed value keeps
// the function as normalized text for the layout engine to resolve.

// Which anchor functions a property accepts.
const (
	anchorFn   = 1 << iota // anchor()
	anchorSize             // anchor-size()
)

var anchorSides = " inside outside top left right bottom start end self-start self-end center "
var anchorSizes = " width height block inline self-block self-inline "

func isAnchorFn(name string) (kind uint8, ok bool) {
	switch asciiLower(name) {
	case "anchor":
		return anchorFn, true
	case "anchor-size":
		return anchorSize, true
	}
	return 0, false
}

// maxAnchorNesting is how many anchor functions may sit inside one another;
// a deeper one is invalid.
const maxAnchorNesting = 8

// fallback computes the fallback length of an anchor function.
func (m *mathCtx) fallback(fb value) (string, bool) {
	if m.anchorDepth+1 >= maxAnchorNesting {
		return "", false
	}
	c := fb.cursor()
	c.ws()
	if c.kind() == css.Number && c.t.Number(c.i) == 0 {
		c.i++
		if !c.done() {
			return "", false
		}
		return "0px", true
	}
	r, ok, _ := m.sty.numericAD(c, m.anchors, m.anchorDepth+1)
	if !ok || !c.done() || r.kind != dkLen && !r.pctOnly() {
		return "", false
	}
	return lengthString(r), true
}

// anchorOperand validates the anchor function at token i and returns it as an
// opaque length term of the enclosing calculation.
func (m *mathCtx) anchorOperand(t *css.Tokens, i int) (cv, int, bool) {
	kind, _ := isAnchorFn(t.Value(i))
	if m.anchors&kind == 0 {
		return cv{}, 0, false
	}
	lo, hi := t.Inner(i)
	comma := hi
	for j := lo; j < hi; j = t.Next(j) {
		if t.Kind(j) == css.Comma {
			comma = j
			break
		}
	}
	name, key := "", ""
	for j := lo; j < comma; j = t.Next(j) {
		switch t.Kind(j) {
		case css.Whitespace:
		case css.Ident:
			v := t.Value(j)
			lv := asciiLower(v)
			switch {
			case len(v) > 2 && v[0] == '-' && v[1] == '-':
				if name != "" {
					return cv{}, 0, false
				}
				name = v
			case key != "":
				return cv{}, 0, false
			case kind == anchorFn && identWord(anchorSides, lv), kind == anchorSize && identWord(anchorSizes, lv):
				key = lv
			default:
				return cv{}, 0, false
			}
		case css.Percentage:
			if kind != anchorFn || key != "" {
				return cv{}, 0, false
			}
			key = fmtNum(t.Number(j)) + "%"
		default:
			return cv{}, 0, false
		}
	}
	if kind == anchorFn && key == "" {
		return cv{}, 0, false
	}
	text := t.Value(i)
	text = asciiLower(text) + "("
	sep := ""
	if name != "" {
		text += name
		sep = " "
	}
	if key != "" {
		text += sep + key
	}
	if comma < hi {
		fb := newValue(t, comma+1, hi)
		if fb.empty() {
			return cv{}, 0, false
		}
		// The fallback is a <length-percentage>, which may hold anchor
		// functions of its own (Anchor Positioning 1 sections 3.2 and 5.1);
		// the nesting is bounded so input depth stays a small recursion depth.
		out, ok := m.fallback(fb)
		if !ok {
			return cv{}, 0, false
		}
		text += ", " + out
	}
	return cv{kind: dkLen, text: text + ")", isFn: true}, t.Next(i), true
}
