package onerender

import (
	"math"
	"strconv"
	"strings"
)

// unitScale returns how many px one of unit is, for the units that need the
// element's font or the viewport. ok is false for any other unit.
func unitScale(unit string, fs, rootFs, vw, vh, ex, ch float64) (float64, bool) {
	switch asciiLower(unit) {
	case "px":
		return 1, true
	case "em":
		return fs, true
	case "rem":
		return rootFs, true
	case "ex":
		if ex > 0 {
			return ex, true
		}
		return fs / 2, true
	case "ch":
		if ch > 0 {
			return ch, true
		}
		return fs / 2, true
	case "ic":
		// A font without the water ideograph measures 1em (CSS Values 4
		// section 6.1.1).
		return fs, true
	case "cap", "lh":
		return fs / 2, true
	case "rlh":
		return rootFs * 1.2, true
	case "ric":
		return rootFs, true
	case "rex", "rch", "rcap":
		return rootFs / 2, true
	case "vw", "svw", "lvw", "dvw":
		return vw / 100, true
	case "vh", "svh", "lvh", "dvh":
		return vh / 100, true
	case "vmin", "svmin", "lvmin", "dvmin":
		return math.Min(vw, vh) / 100, true
	case "vmax", "svmax", "lvmax", "dvmax":
		return math.Max(vw, vh) / 100, true
	case "pt":
		return 96.0 / 72, true
	case "pc":
		return 16, true
	case "in":
		return 96, true
	case "cm":
		return 96 / 2.54, true
	case "mm":
		return 96 / 25.4, true
	case "q":
		return 96 / 101.6, true
	}
	return 0, false
}

// unitCtx holds what resolving a length unit needs: the element's font size and
// font-derived units (ex, ch, cap, ic, lh), the root element's (rex, rch,
// rcap, ric, rlh) and the viewport. A zero font-derived unit means "not
// measured": the estimate in unitScale applies.
type unitCtx struct {
	fs, rootFs, vw, vh, ex, ch, lh    float64
	cap, ic, rex, rch, rcap, ric, rlh float64
	// vertical is set when the root element's writing mode is vertical, which
	// swaps the viewport's inline and block axes (vi and vb).
	vertical bool
}

// scale returns how many px one of unit is in this context.
func (c unitCtx) scale(unit string) (float64, bool) {
	var v float64
	switch asciiLower(unit) {
	case "cap":
		v = c.cap
	case "ic":
		v = c.ic
	case "lh":
		v = c.lh
	case "rex":
		v = c.rex
	case "rch":
		v = c.rch
	case "rcap":
		v = c.rcap
	case "ric":
		v = c.ric
	case "rlh":
		v = c.rlh
	}
	if v > 0 {
		return v, true
	}
	u := asciiLower(unit)
	if len(u) == 3 && (u[0] == 's' || u[0] == 'l' || u[0] == 'd') {
		u = u[1:]
	}
	if u == "vi" || u == "vb" {
		// The inline axis of the viewport is the root element's (CSS Values 4
		// section 6.1.2).
		if (u == "vi") != c.vertical {
			return c.vw / 100, true
		}
		return c.vh / 100, true
	}
	return unitScale(unit, c.fs, c.rootFs, c.vw, c.vh, c.ex, c.ch)
}

// fillFontUnits measures the font-derived units of a style's primary font
// (CSS Values 4 section 6.1.1). root selects the root-prefixed set.
func fillFontUnits(c *unitCtx, fonts *fontSet, st *Style, root bool) {
	if fonts == nil || st == nil {
		return
	}
	chain := fonts.resolve(st)
	m := chain.metrics(st.FontSize)
	lh := st.LineHeight
	if st.LineHeightNormal {
		lh = m.ascent + m.descent + m.lineGap
	}
	var ic float64
	if pf := chain.primary; pf != nil {
		if g := pf.Face.GlyphIndex(0x6C34); g != 0 {
			ic = float64(pf.Face.Advance(g)) * pf.scale(chain.sizeFor(pf, st.FontSize))
		}
	}
	if root {
		c.rex, c.rch, c.rcap, c.ric, c.rlh = m.xHeight, m.zeroAdvance, m.capHeight, ic, lh
		return
	}
	c.ex, c.ch, c.cap, c.ic, c.lh = m.xHeight, m.zeroAdvance, m.capHeight, ic, lh
	if st.WritingMode.Vertical() && verticalFeatures(st) && uprightRune('0', st.TextOrientation) {
		// The zero is set upright, so its measure is the room it takes along
		// the vertical line (CSS Values 4 section 6.1.1; Writing Modes 4
		// section 5.1).
		switch pf := chain.primary; {
		case m.zeroMissing:
			// The fallback is a full em for text set upright.
			c.ch = st.FontSize
		case pf != nil && pf.Face != nil:
			if u, ok := pf.vertical().verticalAdvance(uint16(pf.Face.GlyphIndex('0'))); ok {
				c.ch = u * pf.scale(chain.sizeFor(pf, st.FontSize))
			} else {
				c.ch = m.ascent + m.descent
			}
		}
	}
}

// pxify rewrites every dimension whose unit depends on the font or the
// viewport (and the absolute units) to px, and a bare 0 to 0px when zero is
// true. Text it does not understand passes through, and so do addresses and
// strings, whose digits are no numbers.
func pxify(s string, c unitCtx, zero bool) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		ch := s[i]
		if n := verbatimLen(s, i); n > 0 {
			b.WriteString(s[i : i+n])
			i += n
			continue
		}
		isNum := ch >= '0' && ch <= '9' || ch == '.' || (ch == '-' || ch == '+') && i+1 < len(s) && (s[i+1] >= '0' && s[i+1] <= '9' || s[i+1] == '.')
		prevOK := i == 0 || !isAlpha(s[i-1]) && s[i-1] != '-' && s[i-1] != '_' && !(s[i-1] >= '0' && s[i-1] <= '9')
		if !isNum || !prevOK {
			b.WriteByte(ch)
			i++
			continue
		}
		j := i + 1
		for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
			j++
		}
		k := j
		for k < len(s) && isAlpha(s[k]) {
			k++
		}
		v, err := strconv.ParseFloat(s[i:j], 64)
		if err != nil {
			b.WriteString(s[i:j])
			i = j
			continue
		}
		unit := s[j:k]
		if unit == "" {
			if zero && v == 0 && (k >= len(s) || s[k] != '%') {
				b.WriteString("0px")
			} else {
				b.WriteString(s[i:j])
			}
			i = j
			continue
		}
		if sc, ok := c.scale(unit); ok {
			b.WriteString(strconv.FormatFloat(float64(v*sc), 'g', 6, 64))
			b.WriteString("px")
		} else {
			b.WriteString(s[i:k])
		}
		i = k
	}
	return b.String()
}

// verbatimLen is the length of the quoted string or unquoted url() that begins
// at i, 0 where neither does.
func verbatimLen(s string, i int) int {
	closing := s[i]
	from := i + 1
	if closing != '"' && closing != '\'' {
		if len(s)-i < 4 || asciiLower(s[i:i+4]) != "url(" {
			return 0
		}
		closing, from = ')', i+4
		for from < len(s) && s[from] == ' ' {
			from++
		}
		if from < len(s) && (s[from] == '"' || s[from] == '\'') {
			return from - i
		}
	}
	for j := from; j < len(s); j++ {
		switch s[j] {
		case '\\':
			j++
		case closing:
			return j + 1 - i
		}
	}
	return len(s) - i
}

// serializeLength writes a length-percentage the way getComputedStyle does:
// a single px or percentage, or calc() with the percentage first.
func serializeLength(l Length) string {
	switch l.Kind {
	case LengthPx:
		return formatPx(l.Px)
	case LengthPercent:
		return strconv.FormatFloat(l.Pct, 'g', 6, 64) + "%"
	case LengthCalc:
		if l.expr == nil {
			pct := strconv.FormatFloat(l.Pct, 'g', 6, 64) + "%"
			if l.Px < 0 {
				return "calc(" + pct + " - " + formatPx(-l.Px) + ")"
			}
			return "calc(" + pct + " + " + formatPx(l.Px) + ")"
		}
	}
	return ""
}

// lengthText normalizes a length-valued property.
func lengthText(v string, c unitCtx) string {
	t := pxify(v, c, true)
	if l, ok := ParseLength(t); ok && l.IsLengthPercentage() {
		if s := serializeLength(l); s != "" {
			return s
		}
	}
	return t
}

var fontStretchKeywords = map[string]string{
	"ultra-condensed": "50%", "extra-condensed": "62.5%", "condensed": "75%", "semi-condensed": "87.5%",
	"normal": "100%", "semi-expanded": "112.5%", "expanded": "125%", "extra-expanded": "150%", "ultra-expanded": "200%",
}

var lengthProps = map[string]bool{
	"column-width": true, "flex-basis": true, "text-decoration-thickness": true, "text-underline-offset": true,
	"vertical-align": true, "column-gap": true, "row-gap": true, "outline-offset": true, "scroll-margin-top": true,
	"scroll-margin-right": true, "scroll-margin-bottom": true, "scroll-margin-left": true, "scroll-padding-top": true,
	"scroll-padding-right": true, "scroll-padding-bottom": true, "scroll-padding-left": true,
}

// resolveText maps the cascade's serialization of one property to the
// resolved value a browser reports where the two differ: lengths in px,
// lengths of font-relative units folded, keywords that serialize as
// numbers, and the canonical spelling of a few lists.
func resolveText(name, v string, c unitCtx) string {
	switch {
	case lengthProps[name]:
		if v == "auto" || v == "from-font" || v == "baseline" || v == "sub" || v == "super" || v == "top" || v == "bottom" || v == "middle" || v == "text-top" || v == "text-bottom" {
			return v
		}
		return lengthText(v, c)
	case strings.HasPrefix(name, "border-") && strings.HasSuffix(name, "-radius"):
		parts := splitTokens(v)
		for i, p := range parts {
			parts[i] = lengthText(p, c)
			if strings.HasPrefix(p, "calc(") && strings.Contains(p, "%") && !strings.Contains(parts[i], "%") {
				// A mixed length keeps its calc() form even when the
				// percentage is zero (observed in browsers).
				parts[i] = p
			}
			if strings.HasPrefix(parts[i], "-") {
				parts[i] = "0px" // negative radii are invalid; the property is 0
			}
		}
		if len(parts) == 2 && parts[0] == parts[1] {
			parts = parts[:1]
		}
		return strings.Join(parts, " ")
	}
	switch name {
	case "line-height":
		if v == "normal" {
			return v
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return formatPx(float64(f * c.fs))
		}
		return lengthText(v, c)
	case "word-spacing", "letter-spacing":
		if v == "normal" {
			if name == "letter-spacing" {
				return v // browsers keep the keyword for letter-spacing only
			}
			return "0px"
		}
		t := lengthText(v, c)
		if name == "letter-spacing" && t == "0px" {
			return "normal" // browsers compute a zero letter-spacing as the keyword
		}
		return t
	case "tab-size":
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			if f < 0 {
				return "8"
			}
			return v
		}
		return lengthText(v, c)
	case "font-stretch":
		if s, ok := fontStretchKeywords[v]; ok {
			return s
		}
	case "z-index":
		if n, err := strconv.ParseFloat(v, 64); err == nil {
			if n > 2147483647 {
				return "2147483647"
			}
			if n < -2147483648 {
				return "-2147483648"
			}
		}
	case "orphans", "widows":
		if strings.Contains(v, "(") {
			return v // a math function: resolved with the other numbers
		}
		if n, err := strconv.Atoi(v); err != nil || n < 1 {
			return "2"
		}
	case "column-count":
		if strings.Contains(v, "(") {
			return v
		}
		if n, err := strconv.Atoi(v); v != "auto" && (err != nil || n < 1) {
			return "auto"
		}
	case "column-fill":
		if v == "balance-all" {
			return "balance"
		}
	case "text-align-last":
		if v == "match-parent" {
			return "auto"
		}
	case "align-items", "align-self", "align-content", "justify-items", "justify-self", "justify-content":
		if v == "first baseline" {
			return "baseline"
		}
	case "scrollbar-gutter":
		if v == "both-edges stable" {
			return "stable both-edges"
		}
	case "aspect-ratio":
		return aspectRatioText(v)
	case "transition-timing-function", "animation-timing-function":
		return timingText(v)
	case "object-position", "background-position", "perspective-origin":
		if name == "object-position" {
			return positionText(v, c)
		}
	}
	return v
}

func aspectRatioText(v string) string {
	parts := strings.Fields(strings.ReplaceAll(v, "/", " / "))
	auto := false
	var nums []string
	for _, p := range parts {
		switch p {
		case "auto":
			auto = true
		case "/":
		default:
			nums = append(nums, p)
		}
	}
	if len(nums) == 0 {
		return v
	}
	for _, n := range nums {
		if _, err := strconv.ParseFloat(n, 64); err != nil {
			return v
		}
	}
	if len(nums) == 1 {
		nums = append(nums, "1")
	}
	s := nums[0] + " / " + nums[1]
	if auto {
		s = "auto " + s
	}
	return s
}

func timingText(v string) string {
	switch v {
	case "step-start":
		return "steps(1, start)"
	case "step-end":
		return "steps(1)"
	}
	if strings.HasPrefix(v, "steps(") && strings.HasSuffix(v, ", end)") {
		return v[:len(v)-len(", end)")] + ")"
	}
	return v
}

// positionText gives a <position> as two coordinates, keywords as
// percentages and edge offsets as calc().
func positionText(v string, c unitCtx) string {
	f := splitTokens(v)
	pct := map[string]string{"left": "0%", "top": "0%", "center": "50%", "right": "100%", "bottom": "100%"}
	conv := func(s string) string {
		if p, ok := pct[s]; ok {
			return p
		}
		return lengthText(s, c)
	}
	isX := func(s string) bool { return s == "left" || s == "right" }
	isY := func(s string) bool { return s == "top" || s == "bottom" }
	switch len(f) {
	case 1:
		if isY(f[0]) {
			return "50% " + conv(f[0])
		}
		return conv(f[0]) + " 50%"
	case 2:
		if isY(f[0]) || isX(f[1]) {
			f[0], f[1] = f[1], f[0]
		}
		return conv(f[0]) + " " + conv(f[1])
	case 4:
		axis := func(edge, off string) string {
			o := lengthText(off, c)
			if edge == "left" || edge == "top" {
				return o
			}
			if strings.HasSuffix(o, "%") {
				p, _ := strconv.ParseFloat(strings.TrimSuffix(o, "%"), 64)
				return strconv.FormatFloat(100-p, 'g', 6, 64) + "%"
			}
			return "calc(100% - " + o + ")"
		}
		a, b := f[0], f[2]
		ao, bo := f[1], f[3]
		if isY(a) {
			a, b, ao, bo = b, a, bo, ao
		}
		return axis(a, ao) + " " + axis(b, bo)
	}
	return v
}

// splitTokens splits on spaces outside parentheses.
func splitTokens(s string) []string {
	var out []string
	depth, start := 0, -1
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '(':
			depth++
		case c == ')':
			depth--
		}
		if s[i] == ' ' && depth <= 0 {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}
