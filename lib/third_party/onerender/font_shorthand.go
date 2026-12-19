package onerender

// fontShorthandSize returns the font-size token of a font shorthand value
// (CSS Fonts 4 section 2.2): the first token after the optional style,
// variant, weight, stretch and line-height-free prefix that is a length, a
// percentage or a size keyword. A bare number before it is a weight.
func fontShorthandSize(value string) (string, bool) {
	toks := splitTokens(trimSpace(value))
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if k := indexByte(t, '/'); k > 0 {
			t = t[:k]
		}
		switch low := asciiLower(t); low {
		case "normal", "italic", "small-caps", "bold", "bolder", "lighter",
			"ultra-condensed", "extra-condensed", "condensed", "semi-condensed",
			"semi-expanded", "expanded", "extra-expanded", "ultra-expanded":
			continue
		case "oblique":
			// An angle may follow.
			if i+1 < len(toks) && isAngleToken(toks[i+1]) {
				i++
			}
			continue
		default:
			if isNumberToken(low) {
				continue // a weight
			}
			if _, ok := absoluteSizeIndex(low); ok || low == "larger" || low == "smaller" || low == "math" {
				return low, true
			}
			if len(low) > 0 && (low[0] == '.' || low[0] == '+' || low[0] >= '0' && low[0] <= '9' || low[0] == '-' || hasPrefix(low, "calc(")) {
				return low, true
			}
			return "", false
		}
	}
	return "", false
}

// fontShorthandLineHeight returns the line-height of a font shorthand value:
// what follows the slash after the size (CSS Fonts 4 section 2.2).
func fontShorthandLineHeight(value string) (string, bool) {
	toks := splitTokens(trimSpace(value))
	for i, t := range toks {
		k := indexByte(t, '/')
		if k < 0 {
			continue
		}
		if rest := t[k+1:]; rest != "" {
			return rest, true
		}
		if i+1 < len(toks) {
			return toks[i+1], true
		}
		return "", false
	}
	return "", false
}

func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func isNumberToken(s string) bool {
	digits := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c >= '0' && c <= '9':
			digits = true
		case c == '.' || (c == '+' || c == '-') && i == 0:
		default:
			return false
		}
	}
	return digits
}

func isAngleToken(s string) bool {
	s = asciiLower(s)
	for _, u := range [...]string{"deg", "grad", "rad", "turn"} {
		if len(s) > len(u) && s[len(s)-len(u):] == u && isNumberToken(s[:len(s)-len(u)]) {
			return true
		}
	}
	return false
}

// absoluteSizeIndex returns the index of an absolute-size keyword
// (xx-small ... xxx-large) in keywordSizes.
func absoluteSizeIndex(s string) (int, bool) {
	switch s {
	case "xx-small":
		return 0, true
	case "x-small":
		return 1, true
	case "small":
		return 2, true
	case "medium":
		return 3, true
	case "large":
		return 4, true
	case "x-large":
		return 5, true
	case "xx-large":
		return 6, true
	case "xxx-large":
		return 7, true
	}
	return 0, false
}
