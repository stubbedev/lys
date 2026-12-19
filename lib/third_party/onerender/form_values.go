package onerender

import (
	"math"
	"regexp"
	"strconv"
)

// parseValidFloat parses a valid floating-point number (HTML Standard
// section 2.3.4.3): an optional minus sign, digits with an optional
// fraction, an optional exponent. Nothing else is allowed around it.
func parseValidFloat(s string) (float64, bool) {
	i, n := 0, len(s)
	if i < n && s[i] == '-' {
		i++
	}
	ds := i
	for i < n && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	intDigits := i - ds
	if i < n && s[i] == '.' {
		i++
		fs := i
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == fs {
			return 0, false
		}
	} else if intDigits == 0 {
		return 0, false
	}
	if i < n && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < n && (s[i] == '-' || s[i] == '+') {
			i++
		}
		es := i
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == es {
			return 0, false
		}
	}
	if i != n {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil && !math.IsInf(v, 0) {
		return 0, false
	}
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

// parseFloatLenient implements the rules for parsing floating-point number
// values (HTML Standard section 2.3.4.3): leading white space is skipped, a
// leading plus sign is not allowed, and the number ends at the first
// character that cannot continue it.
func parseFloatLenient(s string) (float64, bool) {
	i, n := 0, len(s)
	for i < n && isHTMLSpace(s[i]) {
		i++
	}
	start := i
	if i < n && s[i] == '+' {
		// Browsers accept a leading plus here though the Standard's rules do
		// not (observed in browsers).
		i++
		start = i
	}
	if i < n && s[i] == '-' {
		i++
	}
	ds := i
	for i < n && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	intDigits := i - ds
	end := i
	if i < n && s[i] == '.' {
		j := i + 1
		fs := j
		for j < n && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j > fs {
			i, end = j, j
		} else if intDigits == 0 {
			return 0, false
		}
	} else if intDigits == 0 {
		return 0, false
	}
	if i < n && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < n && (s[j] == '-' || s[j] == '+') {
			j++
		}
		es := j
		for j < n && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j > es {
			end = j
		}
	}
	v, err := strconv.ParseFloat(s[start:end], 64)
	if err != nil && !math.IsInf(v, 0) {
		return 0, false
	}
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

// formatFloat writes a number the way the value of a number or range input
// reads back: the shortest decimal that parses to the same value, without an
// exponent for ordinary magnitudes.
func formatFloat(v float64) string {
	if v == 0 {
		return "0"
	}
	if a := math.Abs(v); a >= 1e21 || a < 1e-6 {
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// sanitizeText applies the value sanitization algorithm of a text-like
// input type (HTML Standard section 4.10.5.1).
func sanitizeText(typ, v string) string {
	switch typ {
	case "number":
		if _, ok := parseValidFloat(v); ok {
			return v
		}
		return ""
	case "url", "email":
		v = stripNewlines(v)
		return trimHTMLSpace(v)
	}
	return stripNewlines(v)
}

func stripNewlines(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' || s[i] == '\r' {
			out := make([]byte, 0, len(s))
			for j := 0; j < len(s); j++ {
				if s[j] != '\n' && s[j] != '\r' {
					out = append(out, s[j])
				}
			}
			return string(out)
		}
	}
	return s
}

// normalizeNewlines turns every CRLF and CR into LF (HTML Standard section
// 4.10.5.1.1 for textarea values).
func normalizeNewlines(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' {
			out := make([]byte, 0, len(s))
			for j := 0; j < len(s); j++ {
				if s[j] == '\r' {
					if j+1 < len(s) && s[j+1] == '\n' {
						continue
					}
					out = append(out, '\n')
				} else {
					out = append(out, s[j])
				}
			}
			return string(out)
		}
	}
	return s
}

// numAttr reads a valid floating-point attribute.
func (t *Tree) numAttr(id NodeID, name string) (float64, bool) {
	v, ok := t.Attr(id, name)
	if !ok {
		return 0, false
	}
	return parseValidFloat(v)
}

// rangeBounds returns the minimum, maximum and step of a range input and
// whether the step is "any" (HTML Standard section 4.10.5.1.13).
func rangeBounds(t *Tree, id NodeID) (min, max, step float64, any bool) {
	min, max, step = 0, 100, 1
	if v, ok := t.numAttr(id, "min"); ok {
		min = v
	}
	if v, ok := t.numAttr(id, "max"); ok {
		max = v
	}
	if max < min {
		max = min
	}
	if sv, ok := t.Attr(id, "step"); ok {
		if asciiLower(sv) == "any" {
			any = true
		} else if v, ok := parseValidFloat(sv); ok && v > 0 {
			step = v
		}
	}
	return
}

// sanitizeRange applies the value sanitization of a range input: an invalid
// value becomes the midpoint, then it is clamped and moved to the nearest
// step (ties round up), and never exceeds the largest step value at or
// below the maximum.
func sanitizeRange(t *Tree, id NodeID, raw string, have bool) string {
	min, max, step, any := rangeBounds(t, id)
	v := min + float64((max-min)/2)
	if have {
		if f, ok := parseValidFloat(raw); ok {
			v = f
		}
	}
	if v < min {
		v = min
	}
	if v > max {
		v = max
	}
	if !any && step > 0 {
		k := math.Floor((v-min)/step + 0.5)
		r := min + float64(k*step)
		if r > max {
			r = min + float64(math.Floor((max-min)/step)*step)
		}
		if r < min {
			r = min
		}
		// trim representation noise of the multiplication
		r = math.Round(r*1e9) / 1e9
		v = r
	}
	return formatFloat(v)
}

// progressFraction returns the position of a progress element: value/max, or
// -1 when it has no value (HTML Standard section 4.10.13).
func progressFraction(t *Tree, id NodeID) float64 {
	max := 1.0
	if v, ok := t.Attr(id, "max"); ok {
		if f, ok := parseFloatLenient(v); ok && f > 0 {
			max = f
		}
	}
	v, ok := t.Attr(id, "value")
	if !ok {
		return -1
	}
	f, ok := parseFloatLenient(v)
	if !ok || f < 0 {
		return 0 // a value attribute that is not a number counts as zero
	}
	if f > max {
		f = max
	}
	return f / max
}

// meterValues returns a meter's parsed attributes, adjusted as the HTML
// Standard section 4.10.14 says.
func meterValues(t *Tree, id NodeID) (value, min, max, low, high, optimum float64) {
	get := func(name string) (float64, bool) {
		v, ok := t.Attr(id, name)
		if !ok {
			return 0, false
		}
		return parseFloatLenient(v)
	}
	min, max = 0, 1
	if v, ok := get("min"); ok {
		min = v
	}
	if v, ok := get("max"); ok {
		max = v
	}
	if max < min {
		max = min
	}
	value = 0
	if v, ok := get("value"); ok {
		value = v
	}
	value = math.Min(math.Max(value, min), max)
	low, high, optimum = min, max, (min+max)/2
	if v, ok := get("low"); ok {
		low = math.Min(math.Max(v, min), max)
	}
	if v, ok := get("high"); ok {
		high = math.Min(math.Max(v, low), max)
	}
	if v, ok := get("optimum"); ok {
		optimum = math.Min(math.Max(v, min), max)
	}
	return
}

// meterFraction is the filled share of a meter.
func meterFraction(t *Tree, id NodeID) float64 {
	v, min, max, _, _, _ := meterValues(t, id)
	if max <= min {
		return 0
	}
	return (v - min) / (max - min)
}

// patternMatches reports whether a value matches an input's pattern
// attribute, which must match the whole value (HTML Standard section
// 4.10.5.3.6). A pattern that does not compile matches everything. Compiled
// patterns are cached per page so that pages never share mutable state.
func (f *formsState) patternMatches(pat, v string) bool {
	re, ok := f.patterns[pat]
	if !ok {
		if f.patterns == nil || len(f.patterns) > 256 {
			f.patterns = map[string]*regexp.Regexp{}
		}
		var err error
		re, err = regexp.Compile("^(?:" + pat + ")$")
		if err != nil {
			re = nil
		}
		f.patterns[pat] = re
	}
	return re == nil || re.MatchString(v)
}

// asciiUpper upper-cases the ASCII letters of s and leaves every other
// character alone.
func asciiUpper(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'a' && c <= 'z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'a' && b[j] <= 'z' {
					b[j] -= 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}
