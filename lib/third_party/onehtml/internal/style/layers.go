package style

import "strings"

// bgLayerProps are the background longhands whose lists are as long as the
// background-image list (Backgrounds 3 section 2.1: the number of layers is
// the number of images; the other lists repeat or are cut to match).
var bgLayerProps = map[Prop]bool{}

func init() {
	for _, n := range []string{"background-attachment", "background-blend-mode", "background-clip",
		"background-origin", "background-position-x", "background-position-y", "background-repeat",
		"background-repeat-x", "background-repeat-y", "background-size"} {
		if p, ok := Lookup(n); ok && !p.IsShorthand() {
			bgLayerProps[p] = true
		}
	}
}

// splitTopLevel splits a serialized list at the commas outside parentheses,
// brackets and quotes.
func splitTopLevel(s string) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			if depth > 0 {
				depth--
			}
		case c == ',' && depth == 0:
			out = append(out, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	return append(out, strings.TrimSpace(s[start:]))
}

// fitLayers makes the list in value as long as the image list: a longer list
// is cut and a shorter one repeats from its start, which is how browsers read
// the layered background longhands back.
func fitLayers(value, images string) string {
	if value == "" || images == "" {
		return value
	}
	n := len(splitTopLevel(images))
	if n == 1 && strings.IndexByte(value, ',') < 0 {
		return value
	}
	items := splitTopLevel(value)
	if len(items) == n {
		return value
	}
	out := make([]string, n)
	for i := range out {
		out[i] = items[i%len(items)]
	}
	return strings.Join(out, ", ")
}
