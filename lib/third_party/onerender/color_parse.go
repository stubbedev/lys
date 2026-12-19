package onerender

import css "github.com/stubbedev/lys/lib/third_party/onehtml/css"

// parseCSSColor reads one CSS colour through the cascade's parser. The parser
// has no length context, so a font- or viewport-relative length inside a
// colour function (`lch(1em 0 0)`) is not something it can evaluate; such
// text is reported as invalid here instead of being handed over. Dimensions
// that need no context (angles) and numbers, percentages, identifiers and hex
// digits pass through.
func parseCSSColor(s string) (css.Color, error) {
	if hasContextUnit(s) {
		return css.Color{}, css.ErrInvalid
	}
	return css.ParseColor(s)
}

// hasContextUnit reports whether s holds a number followed by a unit other
// than an angle unit. Digits that continue an identifier (`display-p3`,
// `xyz-d50`) or a hex colour are not numbers.
func hasContextUnit(s string) bool {
	for i := 0; i < len(s); {
		c := s[i]
		if c == '#' {
			i++
			for i < len(s) && (isAlpha(s[i]) || s[i] >= '0' && s[i] <= '9') {
				i++
			}
			continue
		}
		if isAlpha(c) || c == '_' {
			// An identifier, digits inside it included.
			for i < len(s) && (isAlpha(s[i]) || s[i] == '_' || s[i] == '-' || s[i] >= '0' && s[i] <= '9') {
				i++
			}
			continue
		}
		if c < '0' || c > '9' {
			if c == '.' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' {
				// A number that starts with the point.
			} else {
				i++
				continue
			}
		}
		for i < len(s) && (s[i] >= '0' && s[i] <= '9' || s[i] == '.') {
			i++
		}
		if i+1 < len(s) && (s[i] == 'e' || s[i] == 'E') {
			j := i + 1
			if s[j] == '+' || s[j] == '-' {
				j++
			}
			if j < len(s) && s[j] >= '0' && s[j] <= '9' {
				for j < len(s) && s[j] >= '0' && s[j] <= '9' {
					j++
				}
				i = j
			}
		}
		// A unit is an identifier, which may be spelled with escapes or
		// non-ASCII characters; anything but an angle unit needs a context.
		start := i
		for i < len(s) && (isAlpha(s[i]) || s[i] == '\\' || s[i] == '_' || s[i] >= 0x80) {
			i++
		}
		if i > start {
			switch asciiLower(s[start:i]) {
			case "deg", "grad", "rad", "turn":
			default:
				return true
			}
		} else if i+1 < len(s) && s[i] == '-' && (isAlpha(s[i+1]) || s[i+1] == '-' || s[i+1] == '\\' || s[i+1] >= 0x80) {
			return true
		}
	}
	return false
}
