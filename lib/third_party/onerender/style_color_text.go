package onerender

import (
	"strconv"
	"strings"
)

// legacyColorText rewrites a computed colour the way browsers serialize the
// legacy rgb(), hsl() and hwb() forms (CSS Color 4 section 15.2): a missing
// component (none) counts as zero and the colour stays in rgb()/rgba(), and
// an alpha is quantized to 8 bits before it is written.
func (p *Page) legacyColorText(id NodeID, name, v string) string {
	if strings.Contains(v, "none") && p.styles != nil {
		if n := p.DOMNode(id); n.Valid() {
			if ds := declaredWhere(p.styles, n, func(x string) bool { return x == name }); len(ds) > 0 {
				text := trimSpace(ds[len(ds)-1].value)
				low := asciiLower(text)
				for _, fn := range [...]string{"rgb(", "rgba(", "hsl(", "hsla(", "hwb("} {
					if strings.HasPrefix(low, fn) && strings.HasSuffix(low, ")") && !strings.Contains(low, "from") {
						if col, err := parseCSSColor(replaceWord(text, "none", "0")); err == nil {
							v = col.String()
						}
					}
				}
			}
		}
	}
	if strings.HasPrefix(v, "rgba(") && strings.HasSuffix(v, ")") {
		parts := strings.Split(v[5:len(v)-1], ",")
		if len(parts) == 4 {
			if a, err := strconv.ParseFloat(strings.TrimSpace(parts[3]), 64); err == nil && a > 0 && a < 1 {
				return "rgba(" + strings.Join(parts[:3], ",") + ", " + quantizedAlphaText(a) + ")"
			}
		}
	}
	return v
}

// quantizedAlphaText writes an alpha quantized to 8 bits with as few decimals as
// round-trip it: two when they do, otherwise three.
func quantizedAlphaText(a float64) string {
	n := roundHalfUp(a * 255)
	a2 := roundHalfUp(a*100) / 100
	if roundHalfUp(a2*255) == n {
		return fmtCSS(a2)
	}
	return fmtCSS(roundHalfUp(float64(n)/255*1000) / 1000)
}

func roundHalfUp(x float64) float64 {
	f := float64(int64(x))
	if float64(x)-f >= 0.5 {
		return f + 1
	}
	return f
}

// replaceWord replaces whole-word occurrences of old in s.
func replaceWord(s, old, new string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if strings.HasPrefix(asciiLower(s[i:min(len(s), i+len(old))]), old) && (i == 0 || !isAlpha(s[i-1])) && (i+len(old) >= len(s) || !isAlpha(s[i+len(old)])) {
			b.WriteString(new)
			i += len(old)
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
