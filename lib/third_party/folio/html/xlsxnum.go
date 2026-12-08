package html

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// A number format code (ECMA-376 18.8.31) is parsed into its sections,
// each a run of tokens; formatting a value picks the section its value
// (or its being text) calls for and writes the tokens out.

// numTok is one token of a format section.
type numTok struct {
	kind numKind
	text string
	// n is how many of the letter a date or time token repeats.
	n int
}

type numKind uint8

const (
	tokLiteral numKind = iota
	tokDigit           // a run of 0, # and ? with . and , among them
	tokPercent
	tokExp // E+ or E-, text holding the sign shown for a positive exponent
	tokText
	tokYear
	tokMonth
	tokDay
	tokHour
	tokMinute
	tokSecond
	tokSubsecond
	tokAMPM
	tokElapsedHour
	tokElapsedMinute
	tokElapsedSecond
	tokFraction // a run of digit placeholders, then /, then the denominator's
)

// numCond is a section's condition: [>=100] and the like.
type numCond struct {
	op  string
	val float64
}

func (c numCond) holds(v float64) bool {
	switch c.op {
	case "<":
		return v < c.val
	case "<=":
		return v <= c.val
	case ">":
		return v > c.val
	case ">=":
		return v >= c.val
	case "=":
		return v == c.val
	case "<>":
		return v != c.val
	}
	return true
}

// numSection is one section of a code: its tokens, its colour and its
// condition, and what kind of value it writes.
type numSection struct {
	toks    []numTok
	color   string
	cond    *numCond
	date    bool
	text    bool
	general bool
	// scale divides the value by 1000 for every comma after the last
	// digit placeholder.
	scale int
}

// numFormat is a parsed format code.
type numFormat struct{ sections []numSection }

// xlsxColorNames are the colours a section may name.
var xlsxColorNames = map[string]string{
	"black": "#000000", "blue": "#0000ff", "cyan": "#00ffff", "green": "#00ff00",
	"magenta": "#ff00ff", "red": "#ff0000", "white": "#ffffff", "yellow": "#ffff00",
}

// parseNumFormat parses a format code; palette names [Color N].
func parseNumFormat(code string, palette func(int) string) numFormat {
	var f numFormat
	if strings.TrimSpace(code) == "" {
		return numFormat{sections: []numSection{{general: true}}}
	}
	for _, src := range splitSections(code) {
		f.sections = append(f.sections, parseSection(src, palette))
	}
	if len(f.sections) == 0 {
		f.sections = []numSection{{general: true}}
	}
	return f
}

// splitSections cuts a code at the semicolons outside quotes, brackets
// and escapes.
func splitSections(code string) []string {
	var out []string
	start, quoted, bracket := 0, false, false
	for i := 0; i < len(code); i++ {
		switch ch := code[i]; {
		case quoted:
			quoted = ch != '"'
		case bracket:
			bracket = ch != ']'
		case ch == '"':
			quoted = true
		case ch == '[':
			bracket = true
		case ch == '\\' || ch == '_' || ch == '*':
			i++
		case ch == ';':
			out = append(out, code[start:i])
			start = i + 1
		}
	}
	return append(out, code[start:])
}

func parseSection(src string, palette func(int) string) numSection {
	var s numSection
	if strings.EqualFold(strings.TrimSpace(src), "general") {
		s.general = true
		return s
	}
	lit := func(t string) {
		if n := len(s.toks); n > 0 && s.toks[n-1].kind == tokLiteral {
			s.toks[n-1].text += t
			return
		}
		s.toks = append(s.toks, numTok{kind: tokLiteral, text: t})
	}
	for i := 0; i < len(src); {
		ch := src[i]
		switch {
		case ch == '"':
			j := strings.IndexByte(src[i+1:], '"')
			if j < 0 {
				lit(src[i+1:])
				i = len(src)
				continue
			}
			lit(src[i+1 : i+1+j])
			i += j + 2
		case ch == '\\':
			if i+1 < len(src) {
				_, w := decodeRune(src[i+1:])
				lit(src[i+1 : i+1+w])
				i += 1 + w
				continue
			}
			i++
		case ch == '_':
			if i+1 < len(src) {
				lit(" ")
				_, w := decodeRune(src[i+1:])
				i += 1 + w
				continue
			}
			i++
		case ch == '*':
			_, w := decodeRune(src[min(i+1, len(src)):])
			i += 1 + w
		case ch == '[':
			j := strings.IndexByte(src[i:], ']')
			if j < 0 {
				i = len(src)
				continue
			}
			s.bracket(src[i+1:i+j], palette, lit)
			i += j + 1
		case ch == '@':
			s.text = true
			s.toks = append(s.toks, numTok{kind: tokText})
			i++
		case ch == '0' || ch == '#' || ch == '?' || ch == '.' && i+1 < len(src) && strings.IndexByte("0#?", src[i+1]) >= 0:
			j := i
			for j < len(src) && strings.IndexByte("0#?.,", src[j]) >= 0 {
				j++
			}
			if j < len(src) && (src[j] == '/' || src[j] == ' ' && fractionAhead(src[j:])) {
				k := j
				for k < len(src) && strings.IndexByte("0#?/ 123456789", src[k]) >= 0 {
					k++
				}
				s.toks = append(s.toks, numTok{kind: tokFraction, text: strings.TrimRight(src[i:k], " ")})
				if strings.HasSuffix(src[i:k], " ") {
					lit(" ")
				}
				i = k
				continue
			}
			run := src[i:j]
			trimmed := strings.TrimRight(run, ",")
			s.scale += len(run) - len(trimmed)
			s.toks = append(s.toks, numTok{kind: tokDigit, text: trimmed})
			i = j
		case ch == '%':
			s.toks = append(s.toks, numTok{kind: tokPercent})
			i++
		case (ch == 'E' || ch == 'e') && i+1 < len(src) && (src[i+1] == '+' || src[i+1] == '-'):
			sign := ""
			if src[i+1] == '+' {
				sign = "+"
			}
			j := i + 2
			for j < len(src) && strings.IndexByte("0#?", src[j]) >= 0 {
				j++
			}
			s.toks = append(s.toks, numTok{kind: tokExp, text: sign, n: max(j-i-2, 1)})
			i = j
		case strings.HasPrefix(strings.ToUpper(src[i:]), "AM/PM"):
			s.toks = append(s.toks, numTok{kind: tokAMPM, text: "AM/PM"})
			s.date = true
			i += 5
		case strings.HasPrefix(strings.ToUpper(src[i:]), "A/P"):
			s.toks = append(s.toks, numTok{kind: tokAMPM, text: src[i : i+3]})
			s.date = true
			i += 3
		case strings.IndexByte("yYmMdDhHsS", ch) >= 0:
			j := i
			for j < len(src) && lowerByte(src[j]) == lowerByte(ch) {
				j++
			}
			kind := map[byte]numKind{'y': tokYear, 'm': tokMonth, 'd': tokDay, 'h': tokHour, 's': tokSecond}[lowerByte(ch)]
			s.toks = append(s.toks, numTok{kind: kind, n: j - i})
			s.date = true
			if kind == tokSecond && j < len(src) && src[j] == '.' {
				k := j + 1
				for k < len(src) && src[k] == '0' {
					k++
				}
				if k > j+1 {
					s.toks = append(s.toks, numTok{kind: tokSubsecond, n: k - j - 1})
					j = k
				}
			}
			i = j
		default:
			_, w := decodeRune(src[i:])
			lit(src[i : i+w])
			i += w
		}
	}
	s.minutes()
	return s
}

// fractionAhead reports a space that parts a fraction's whole number
// from its numerator: digits and a slash follow.
func fractionAhead(s string) bool {
	t := strings.TrimLeft(s, " ")
	j := 0
	for j < len(t) && strings.IndexByte("0#?", t[j]) >= 0 {
		j++
	}
	return j > 0 && j < len(t) && t[j] == '/'
}

func decodeRune(s string) (rune, int) { return utf8.DecodeRuneInString(s) }

// bracket reads what a section says between brackets: a colour, a
// condition, an elapsed time or a currency and locale.
func (s *numSection) bracket(in string, palette func(int) string, lit func(string)) {
	low := strings.ToLower(in)
	switch {
	case xlsxColorNames[low] != "":
		s.color = xlsxColorNames[low]
	case strings.HasPrefix(low, "color"):
		if n, err := strconv.Atoi(strings.TrimSpace(low[5:])); err == nil && n >= 1 && n <= 56 {
			s.color = palette(n + 7)
		}
	case strings.HasPrefix(in, "$"):
		sym, _, _ := strings.Cut(in[1:], "-")
		lit(sym)
	case len(low) > 0 && strings.Trim(low, "h") == "":
		s.toks = append(s.toks, numTok{kind: tokElapsedHour, n: len(low)})
		s.date = true
	case len(low) > 0 && strings.Trim(low, "m") == "":
		s.toks = append(s.toks, numTok{kind: tokElapsedMinute, n: len(low)})
		s.date = true
	case len(low) > 0 && strings.Trim(low, "s") == "":
		s.toks = append(s.toks, numTok{kind: tokElapsedSecond, n: len(low)})
		s.date = true
	default:
		for _, op := range []string{"<=", ">=", "<>", "<", ">", "="} {
			if v, ok := strings.CutPrefix(in, op); ok {
				if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					s.cond = &numCond{op: op, val: f}
				}
				return
			}
		}
	}
}

// minutes turns the m that follows an hour or precedes a second from a
// month into a minute.
func (s *numSection) minutes() {
	for i := range s.toks {
		if s.toks[i].kind != tokMonth || s.toks[i].n > 2 {
			continue
		}
		if prev := s.prevTime(i, -1); prev == tokHour || prev == tokElapsedHour {
			s.toks[i].kind = tokMinute
			continue
		}
		if next := s.prevTime(i, 1); next == tokSecond || next == tokElapsedSecond {
			s.toks[i].kind = tokMinute
		}
	}
}

// prevTime is the kind of the nearest date or time token from i in
// direction dir, past literals.
func (s *numSection) prevTime(i, dir int) numKind {
	for j := i + dir; j >= 0 && j < len(s.toks); j += dir {
		if k := s.toks[j].kind; k != tokLiteral {
			return k
		}
	}
	return tokLiteral
}

// formatted is a value written in a format: its text and the colour the
// format gives it ("" for the cell's own).
type formatted struct{ text, color string }

// number writes n in f; epoch is the day serial numbers count from. A
// negative value takes a minus sign unless the section it falls to is
// the one for negatives, which writes its own.
func (f numFormat) number(n float64, epoch time.Time) formatted {
	s, own := f.pick(n)
	v := math.Abs(n)
	out := formatted{color: s.color}
	switch {
	case s.general || s.text && !s.hasDigits():
		out.text = generalNumber(v)
	case s.date:
		out.text = s.date8(v, epoch)
	default:
		out.text = s.numeric(v)
	}
	if n < 0 && !own && strings.ContainsAny(out.text, "123456789") {
		out.text = "-" + out.text
	}
	return out
}

func (s numSection) hasDigits() bool {
	for _, t := range s.toks {
		if t.kind == tokDigit || t.kind == tokFraction {
			return true
		}
	}
	return false
}

// numericSections are the sections numbers are written in: all but a
// fourth, or a last one for text.
func (f numFormat) numericSections() []numSection {
	secs := f.sections
	if n := len(secs); n == 4 || n > 1 && secs[n-1].text && !secs[n-1].hasDigits() {
		return secs[:n-1]
	}
	return secs
}

// pick is the section n is written in, and whether that section writes
// the sign of its own: the section for negatives of a code without
// conditions.
func (f numFormat) pick(n float64) (numSection, bool) {
	secs := f.numericSections()
	first := secs[:min(2, len(secs))]
	conditional := false
	for _, s := range first {
		conditional = conditional || s.cond != nil
	}
	if conditional {
		for _, s := range first {
			if s.cond != nil && s.cond.holds(n) {
				return s, false
			}
		}
		if len(secs) >= 3 {
			return secs[2], false
		}
		for _, s := range first {
			if s.cond == nil {
				return s, false
			}
		}
		return secs[len(secs)-1], false
	}
	switch {
	case len(secs) >= 3 && n == 0:
		return secs[2], false
	case len(secs) >= 2 && n < 0:
		return secs[1], true
	}
	return secs[0], false
}

// hasTextSection reports a format that writes text its own way: one
// with a fourth section, or a section for text.
func (f numFormat) hasTextSection() bool {
	if len(f.sections) == 4 {
		return true
	}
	for _, s := range f.sections {
		if s.text {
			return true
		}
	}
	return false
}

// text writes the text t in f: the section for text, else t itself.
func (f numFormat) text(t string) formatted {
	var s *numSection
	if len(f.sections) == 4 {
		s = &f.sections[3]
	}
	for i := range f.sections {
		if f.sections[i].text && s == nil {
			s = &f.sections[i]
		}
	}
	if s == nil {
		return formatted{text: t}
	}
	var b strings.Builder
	for _, tok := range s.toks {
		switch tok.kind {
		case tokText:
			b.WriteString(t)
		case tokLiteral:
			b.WriteString(tok.text)
		}
	}
	return formatted{text: b.String(), color: s.color}
}

// generalNumber writes n as the General format does: at most eleven
// characters, switching to scientific notation for very large or small
// magnitudes.
func generalNumber(n float64) string {
	if n == 0 {
		return "0"
	}
	a := math.Abs(n)
	if a >= 1e11 || a < 1e-9 {
		s := strconv.FormatFloat(n, 'E', 5, 64)
		mant, exp, _ := strings.Cut(s, "E")
		mant = strings.TrimRight(strings.TrimRight(mant, "0"), ".")
		e, _ := strconv.Atoi(exp)
		sign := "+"
		if e < 0 {
			sign, e = "-", -e
		}
		return mant + "E" + sign + leftPad(strconv.Itoa(e), 2)
	}
	for prec := 10; prec >= 0; prec-- {
		s := strconv.FormatFloat(n, 'f', -1, 64)
		if digits := len(strings.TrimLeft(strings.ReplaceAll(strings.TrimPrefix(s, "-"), ".", ""), "0")); digits > 10 {
			s = strconv.FormatFloat(n, 'g', prec, 64)
			if strings.ContainsAny(s, "eE") {
				s = strconv.FormatFloat(n, 'f', max(prec-int(math.Floor(gomath.Log10(a)))-1, 0), 64)
			}
		}
		if strings.Contains(s, ".") {
			s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
		}
		if len(strings.TrimPrefix(s, "-")) <= 11 {
			return s
		}
	}
	return strconv.FormatFloat(n, 'g', 6, 64)
}

func leftPad(s string, n int) string {
	for len(s) < n {
		s = "0" + s
	}
	return s
}

// numeric writes v in a section of digit placeholders.
func (s numSection) numeric(v float64) string {
	for _, t := range s.toks {
		if t.kind == tokPercent {
			v = float64(v * 100)
		}
	}
	for range s.scale {
		v = float64(v / (1000))
	}
	var digits []string
	exp := -1
	frac := -1
	for i, t := range s.toks {
		switch t.kind {
		case tokDigit:
			digits = append(digits, t.text)
		case tokExp:
			exp = i
		case tokFraction:
			frac = i
		}
	}
	if frac >= 0 {
		return s.fraction(v, frac, digits)
	}
	whole := strings.Join(digits, "")
	intPart, fracPart, hasDot := strings.Cut(whole, ".")
	group := strings.Contains(intPart, ",")
	intPart = strings.ReplaceAll(intPart, ",", "")
	fracPart = strings.ReplaceAll(fracPart, ",", "")
	e := 0
	if exp >= 0 && v != 0 {
		step := max(len(intPart), 1)
		e = int(math.Floor(gomath.Log10(v)))
		if step > 1 {
			e = int(math.Floor(float64(e)/float64(step))) * step
		} else {
			e -= len(intPart) - 1
		}
		v /= gomath.Pow(10, float64(e))
	}
	rounded := strconv.FormatFloat(v, 'f', len(fracPart), 64)
	ip, fp, _ := strings.Cut(rounded, ".")
	if exp >= 0 && len(ip) > max(len(intPart), 1) && v != 0 {
		v = float64(v / (10))
		e++
		rounded = strconv.FormatFloat(v, 'f', len(fracPart), 64)
		ip, fp, _ = strings.Cut(rounded, ".")
	}
	ip = placeInt(ip, intPart, group)
	fp = placeFrac(fp, fracPart)
	num := ip
	if hasDot {
		num += "." + fp
	}
	var b strings.Builder
	placed := false
	for _, t := range s.toks {
		switch t.kind {
		case tokLiteral:
			b.WriteString(t.text)
		case tokDigit:
			if !placed {
				b.WriteString(num)
				placed = true
			}
		case tokPercent:
			b.WriteByte('%')
		case tokExp:
			sign := t.text
			if e < 0 {
				sign = "-"
			}
			b.WriteString("E" + sign + leftPad(strconv.Itoa(abs(e)), t.n))
		case tokText:
		}
	}
	return b.String()
}

// placeInt lays the integer digits ip into the placeholders pattern: a
// leading 0 for each 0 beyond the digits, a space for each ?, and
// thousands separators when group.
func placeInt(ip, pattern string, group bool) string {
	if ip == "0" && !strings.Contains(pattern, "0") {
		ip = ""
	}
	for i := len(pattern) - len(ip) - 1; i >= 0; i-- {
		switch pattern[i] {
		case '0':
			ip = "0" + ip
		case '?':
			ip = " " + ip
		}
	}
	if group {
		ip = groupThousands(ip)
	}
	return ip
}

// placeFrac lays the fraction digits fp into the placeholders pattern:
// trailing zeros dropped where a # stands, spaced where a ? does.
func placeFrac(fp, pattern string) string {
	b := []byte(fp)
	for i := len(pattern) - 1; i >= 0 && i < len(b); i-- {
		if b[i] != '0' {
			break
		}
		switch pattern[i] {
		case '#':
			b = b[:i]
		case '?':
			b[i] = ' '
		}
	}
	return string(b)
}

// fraction writes v as a fraction, the whole number apart when the
// format asks for one.
func (s numSection) fraction(v float64, at int, digits []string) string {
	src := s.toks[at].text
	wholePat, rest, split := strings.Cut(src, " ")
	if !split {
		rest, wholePat = src, ""
	}
	numPat, denPat, _ := strings.Cut(strings.TrimSpace(rest), "/")
	whole := 0.0
	if split || len(digits) > 0 {
		whole = math.Floor(v)
		v -= whole
	}
	var num, den int
	if d, err := strconv.Atoi(denPat); err == nil && d > 0 {
		den = d
		num = int(math.Round(float64(v * float64(d))))
	} else {
		num, den = bestFraction(v, int(gomath.Pow(10, float64(len(denPat))))-1)
	}
	if den > 0 && num == den {
		whole++
		num = 0
	}
	var b strings.Builder
	for _, t := range s.toks[:at] {
		if t.kind == tokLiteral {
			b.WriteString(t.text)
		}
	}
	if len(digits) > 0 {
		b.WriteString(placeInt(strconv.FormatFloat(whole, 'f', 0, 64), strings.Join(digits, ""), false) + " ")
	}
	switch {
	case split && num == 0:
		b.WriteString(placeInt(strconv.FormatFloat(whole, 'f', 0, 64), wholePat, false))
	case split:
		if whole != 0 || strings.Contains(wholePat, "0") {
			b.WriteString(placeInt(strconv.FormatFloat(whole, 'f', 0, 64), wholePat, false) + " ")
		}
		b.WriteString(placeInt(strconv.Itoa(num), numPat, false) + "/" + strconv.Itoa(den))
	default:
		if whole != 0 {
			num += int(float64(whole * float64(den)))
		}
		b.WriteString(placeInt(strconv.Itoa(num), numPat, false) + "/" + strconv.Itoa(den))
	}
	for _, t := range s.toks[at+1:] {
		if t.kind == tokLiteral {
			b.WriteString(t.text)
		}
	}
	return b.String()
}

// bestFraction is the fraction nearest v with a denominator of at most
// limit.
func bestFraction(v float64, limit int) (num, den int) {
	limit = max(limit, 1)
	bestErr := math.Inf(1)
	for d := 1; d <= limit; d++ {
		n := int(math.Round(float64(v * float64(d))))
		if err := math.Abs(v - float64(n)/float64(d)); err < bestErr-1e-12 {
			num, den, bestErr = n, d, err
		}
	}
	return num, den
}

var monthNames = [...]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"}

var dayNames = [...]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

// date8 writes the serial date and time v.
func (s numSection) date8(v float64, epoch time.Time) string {
	sub := 0
	for _, t := range s.toks {
		if t.kind == tokSubsecond {
			sub = t.n
		}
	}
	scale := gomath.Pow(10, float64(sub))
	units := math.Round(float64(v * float64(86400*scale)))
	days := math.Floor(units / float64(86400*scale))
	secs := float64(units - float64(days*float64(86400*scale)))
	at := epoch.AddDate(0, 0, int(days))
	if epoch.Year() == 1899 && days < 61 {
		at = at.AddDate(0, 0, 1)
	}
	whole := int(math.Floor(secs / scale))
	frac := int(secs - float64(float64(whole)*scale))
	hour, minute, second := whole/3600, whole/60%60, whole%60
	ampm := false
	for _, t := range s.toks {
		if t.kind == tokAMPM {
			ampm = true
		}
	}
	var b strings.Builder
	for _, t := range s.toks {
		switch t.kind {
		case tokLiteral:
			b.WriteString(t.text)
		case tokYear:
			if t.n <= 2 {
				b.WriteString(leftPad(strconv.Itoa(at.Year()%100), 2))
			} else {
				b.WriteString(strconv.Itoa(at.Year()))
			}
		case tokMonth:
			m := int(at.Month())
			switch {
			case t.n == 1:
				b.WriteString(strconv.Itoa(m))
			case t.n == 2:
				b.WriteString(leftPad(strconv.Itoa(m), 2))
			case t.n == 3:
				b.WriteString(monthNames[m-1][:3])
			case t.n == 5:
				b.WriteString(monthNames[m-1][:1])
			default:
				b.WriteString(monthNames[m-1])
			}
		case tokDay:
			switch {
			case t.n == 1:
				b.WriteString(strconv.Itoa(at.Day()))
			case t.n == 2:
				b.WriteString(leftPad(strconv.Itoa(at.Day()), 2))
			case t.n == 3:
				b.WriteString(dayNames[at.Weekday()][:3])
			default:
				b.WriteString(dayNames[at.Weekday()])
			}
		case tokHour:
			h := hour
			if ampm {
				h = (h+11)%12 + 1
			}
			b.WriteString(pad2(h, t.n))
		case tokMinute:
			b.WriteString(pad2(minute, t.n))
		case tokSecond:
			b.WriteString(pad2(second, t.n))
		case tokSubsecond:
			b.WriteString("." + leftPad(strconv.Itoa(frac), t.n))
		case tokAMPM:
			am := hour < 12
			switch {
			case t.text == "AM/PM" && am:
				b.WriteString("AM")
			case t.text == "AM/PM":
				b.WriteString("PM")
			case am:
				b.WriteString(t.text[:1])
			default:
				b.WriteString(t.text[2:])
			}
		case tokElapsedHour:
			b.WriteString(leftPad(strconv.Itoa(int(days)*24+hour), t.n))
		case tokElapsedMinute:
			b.WriteString(leftPad(strconv.Itoa((int(days)*24+hour)*60+minute), t.n))
		case tokElapsedSecond:
			b.WriteString(leftPad(strconv.Itoa(((int(days)*24+hour)*60+minute)*60+second), t.n))
		}
	}
	return b.String()
}

func pad2(v, n int) string {
	if n >= 2 {
		return leftPad(strconv.Itoa(v), 2)
	}
	return strconv.Itoa(v)
}
