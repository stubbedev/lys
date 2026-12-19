package css

const maxANB = 1<<31 - 1

func clampANB(v float64) int {
	switch {
	case v > maxANB:
		return maxANB
	case v < -maxANB:
		return -maxANB
	}
	return int(v)
}

// digitsValue parses a run of ASCII digits, saturating.
func digitsValue(s string) int {
	v := 0
	for i := 0; i < len(s); i++ {
		v = v*10 + int(s[i]-'0')
		if v > maxANB {
			return maxANB
		}
	}
	return v
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// anbTail classifies the text of an "n" ident or dimension unit (already
// stripped of a leading "-" when A is -1): "n" wants an optional offset, "n-"
// wants a signless integer, "n-<digits>" is complete.
type anbTail uint8

const (
	anbBad anbTail = iota
	anbN
	anbNDash
	anbNDashDigits
)

func classifyN(s string, b *int) anbTail {
	if len(s) == 0 || s[0] != 'n' && s[0] != 'N' {
		return anbBad
	}
	switch {
	case len(s) == 1:
		return anbN
	case s[1] != '-':
		return anbBad
	case len(s) == 2:
		return anbNDash
	case allDigits(s[2:]):
		*b = -digitsValue(s[2:])
		return anbNDashDigits
	}
	return anbBad
}

// ParseANB parses the tokens [lo,hi) as <an+b> (CSS Syntax 6): odd, even, an
// integer, or An+B in any of its spellings. Whitespace around the value is
// allowed. It reports false when the tokens are not an <an+b>.
func (t *Tokens) ParseANB(lo, hi int) (a, b int, ok bool) {
	lo, hi = t.TrimWS(lo, hi)
	if lo >= hi {
		return 0, 0, false
	}
	i := lo
	tok := &t.Toks[i]
	var tail anbTail
	switch tok.Kind {
	case Number:
		if tok.Flags&FlagInteger == 0 || i+1 != hi {
			return 0, 0, false
		}
		return 0, clampANB(t.Number(i)), true
	case Ident:
		v := t.Value(i)
		if i+1 == hi {
			switch ASCIILower(v) {
			case "odd":
				return 2, 1, true
			case "even":
				return 2, 0, true
			}
		}
		if len(v) > 0 && v[0] == '-' {
			a = -1
			tail = classifyN(v[1:], &b)
		} else {
			a = 1
			tail = classifyN(v, &b)
		}
		i++
	case Delim:
		// "+" immediately followed by an n-ident; whitespace in between is not allowed.
		if !t.IsDelim(i, '+') || i+1 >= hi || t.Toks[i+1].Kind != Ident {
			return 0, 0, false
		}
		a = 1
		tail = classifyN(t.Value(i+1), &b)
		i += 2
	case Dimension:
		if tok.Flags&FlagInteger == 0 {
			return 0, 0, false
		}
		a = clampANB(t.Number(i))
		tail = classifyN(t.Unit(i), &b)
		i++
	default:
		return 0, 0, false
	}
	switch tail {
	case anbNDashDigits:
		return a, b, i == hi
	case anbN:
		i = t.SkipWS(i, hi)
		if i == hi {
			return a, 0, true
		}
		if t.Toks[i].Kind == Number && t.IsInteger(i) && i+1 == hi {
			if c := t.Src[t.Toks[i].Start]; c == '+' || c == '-' {
				return a, clampANB(t.Number(i)), true
			}
			return 0, 0, false
		}
		if t.Toks[i].Kind != Delim || !(t.IsDelim(i, '+') || t.IsDelim(i, '-')) {
			return 0, 0, false
		}
		neg := t.IsDelim(i, '-')
		i = t.SkipWS(i+1, hi)
		if i+1 != hi || t.Toks[i].Kind != Number || !t.IsInteger(i) {
			return 0, 0, false
		}
		if c := t.Src[t.Toks[i].Start]; c == '+' || c == '-' {
			return 0, 0, false
		}
		v := clampANB(t.Number(i))
		if neg {
			v = -v
		}
		return a, v, true
	case anbNDash:
		i = t.SkipWS(i, hi)
		if i+1 != hi || t.Toks[i].Kind != Number || !t.IsInteger(i) {
			return 0, 0, false
		}
		if c := t.Src[t.Toks[i].Start]; c == '+' || c == '-' {
			return 0, 0, false
		}
		return a, -clampANB(t.Number(i)), true
	}
	return 0, 0, false
}
