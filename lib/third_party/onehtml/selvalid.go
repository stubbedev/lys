package onehtml

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Constraint validation as far as markup alone decides it (HTML, "Constraint
// validation"): required, pattern, type mismatch for email and url, min and
// max, and step for number and range. Dirty-value rules (too long, too short)
// and bad input need user interaction and are never true here.

// willValidate reports whether the element is a candidate for constraint
// validation.
func (m *matcher) willValidate(id int32) bool {
	d := m.d
	r := &d.nodes[id]
	if r.ns != HTML {
		return false
	}
	switch m.name(id) {
	case "input":
		switch m.inputType(id) {
		case "hidden", "reset", "button":
			return false
		case "text", "search", "tel", "url", "email", "password", "date", "month", "week", "time", "datetime-local", "number":
			if m.hasAttr(r, "readonly") {
				return false
			}
		}
	case "textarea":
		if m.hasAttr(r, "readonly") {
			return false
		}
	case "button":
		v, _ := m.attrStr(r, "type")
		if v = asciiLowerString(v); v == "reset" || v == "button" {
			return false
		}
	case "select":
	default:
		return false
	}
	if m.disabled(id) {
		return false
	}
	for p := r.parent; p >= 0 && d.nodes[p].kind == ElementNode; p = d.nodes[p].parent {
		if m.isHTML(p, "datalist") {
			return false
		}
	}
	return true
}

// value returns the element's value as the value sanitization algorithm
// leaves it, for a control whose value comes from markup.
func (m *matcher) value(id int32) string {
	r := &m.d.nodes[id]
	switch m.name(id) {
	case "textarea":
		var sb strings.Builder
		for c := r.first; c >= 0; c = m.d.nodes[c].next {
			if m.d.nodes[c].kind == TextNode {
				sb.Write(m.d.strBytes(m.d.nodes[c].data))
			}
		}
		return strings.ReplaceAll(strings.ReplaceAll(sb.String(), "\r\n", "\n"), "\r", "\n")
	case "input":
		v, _ := m.attrStr(r, "value")
		t := m.inputType(id)
		switch t {
		case "text", "search", "tel", "url", "password":
			return strings.NewReplacer("\r", "", "\n", "").Replace(v)
		case "email":
			return strings.Trim(strings.NewReplacer("\r", "", "\n", "").Replace(v), " \t\f")
		case "number":
			if _, ok := parseFloatHTML(v); !ok {
				return ""
			}
		case "range":
			return v
		case "date", "month", "week", "time", "datetime-local":
			if _, ok := parseTemporal(t, v); !ok {
				return ""
			}
		}
		return v
	}
	return ""
}

func (m *matcher) invalid(id int32) bool {
	d := m.d
	r := &d.nodes[id]
	switch m.name(id) {
	case "select":
		return m.selectMissing(id)
	case "textarea":
		v := m.value(id)
		return m.hasAttr(r, "required") && v == ""
	case "button":
		return false
	}
	t := m.inputType(id)
	v := m.value(id)
	if m.hasAttr(r, "required") {
		switch t {
		case "checkbox":
			if !m.checked(id) {
				return true
			}
		case "radio":
			if !m.radioGroupChecked(id) {
				return true
			}
		case "file":
			return true
		case "submit", "image", "range", "color":
		default:
			if v == "" {
				return true
			}
		}
	}
	if v == "" {
		return false
	}
	switch t {
	case "text", "search", "tel", "url", "email", "password":
		if p, ok := m.attrStr(r, "pattern"); ok && m.patternMismatch(p, v) {
			return true
		}
	}
	switch t {
	case "email":
		if !validEmail(v) {
			return true
		}
	case "url":
		if !validAbsoluteURL(v) {
			return true
		}
	}
	under, over := m.rangeProblems(id, t, v)
	if under || over {
		return true
	}
	return m.stepMismatch(id, t, v)
}

func (m *matcher) radioGroupChecked(id int32) bool {
	k := m.radioKeyOf(id)
	if k.name == "" {
		return m.radioFlag(id)
	}
	_, ok := m.radioIndex()[k]
	return ok
}

func (m *matcher) selectMissing(id int32) bool {
	d := m.d
	r := &d.nodes[id]
	if !m.hasAttr(r, "required") {
		return false
	}
	multiple := m.hasAttr(r, "multiple")
	size := 1
	if v, ok := m.attrStr(r, "size"); ok {
		if n, ok := parseNonNegInt(v); ok && n > 0 {
			size = n
		}
	}
	placeholderOK := !multiple && size == 1
	any, first := false, true
	m.eachOption(id, func(o int32) {
		isFirst := first
		first = false
		if !m.optionSelected(o) {
			return
		}
		if placeholderOK && isFirst && m.optionValue(o) == "" && d.nodes[o].parent == id {
			return // the placeholder label option does not count
		}
		any = true
	})
	return !any
}

func (m *matcher) optionValue(o int32) string {
	if v, ok := m.attrStr(&m.d.nodes[o], "value"); ok {
		return v
	}
	return strings.Join(strings.Fields(m.d.h(o).TextContent()), " ")
}

// validity returns whether the element satisfies its constraints, and
// whether :valid and :invalid apply to it at all.
func (m *matcher) validity(id int32) (valid, applies bool) {
	d := m.d
	if d.nodes[id].ns != HTML {
		return false, false
	}
	switch m.name(id) {
	case "form":
		for n := range d.h(m.rootOf(id)).Descendants() {
			if n.rec().kind == ElementNode && m.willValidate(n.id) && m.formOwner(n.id) == id && m.invalid(n.id) {
				return false, true
			}
		}
		return true, true
	case "fieldset":
		for n := range d.h(id).Descendants() {
			if n.rec().kind == ElementNode && m.willValidate(n.id) && m.invalid(n.id) {
				return false, true
			}
		}
		return true, true
	case "input", "select", "textarea", "button":
		if !m.willValidate(id) {
			return false, false
		}
		return !m.invalid(id), true
	}
	return false, false
}

// patternMismatch reports whether value fails the pattern attribute. The
// pattern is anchored as the standard says; a pattern that does not compile
// is ignored, as is one too long to be sensible. Go's regexp is linear time,
// so no pattern can stall the matcher.
func (m *matcher) patternMismatch(p, v string) bool {
	if len(p) > 4096 {
		return false
	}
	f := m.f()
	re, ok := f.patterns[p]
	if !ok {
		re, _ = regexp.Compile("^(?:" + p + ")$")
		if f.patterns == nil {
			f.patterns = map[string]*regexp.Regexp{}
		}
		f.patterns[p] = re
	}
	return re != nil && !re.MatchString(v)
}

func validEmail(v string) bool {
	at := strings.IndexByte(v, '@')
	if at < 1 || at == len(v)-1 || strings.Count(v, "@") != 1 {
		return false
	}
	for i := 0; i < at; i++ {
		c := v[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte(".!#$%&'*+/=?^_`{|}~-", c) >= 0) {
			return false
		}
	}
	for _, label := range strings.Split(v[at+1:], ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

// validAbsoluteURL is a light check of the shape the URL Standard requires
// of an absolute URL: a scheme, a colon, and something after special schemes.
func validAbsoluteURL(v string) bool {
	i := strings.IndexByte(v, ':')
	if i < 1 || strings.ContainsAny(v, " \t\n\r") {
		return false
	}
	for j := 0; j < i; j++ {
		c := v[j]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || j > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.')) {
			return false
		}
	}
	switch asciiLowerString(v[:i]) {
	case "http", "https", "ftp", "ws", "wss":
		rest := strings.TrimLeft(v[i+1:], "/\\")
		return rest != "" && rest[0] != '/' && rest[0] != '?' && rest[0] != '#'
	}
	return true
}

// --- numbers and temporal values ---

// parseFloatHTML is HTML's "rules for parsing floating-point number values"
// restricted to valid floating-point numbers.
func parseFloatHTML(s string) (float64, bool) {
	i := 0
	if i < len(s) && s[i] == '-' {
		i++
	}
	ds := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	intDigits := i - ds
	frac := 0
	if i < len(s) && s[i] == '.' {
		i++
		fs := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		frac = i - fs
		if frac == 0 {
			return 0, false
		}
	}
	if intDigits == 0 && frac == 0 {
		return 0, false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '-' || s[i] == '+') {
			i++
		}
		es := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == es {
			return 0, false
		}
	}
	if i != len(s) {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !math.IsInf(f, 0) {
		return 0, false
	}
	if math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func atoiN(s string, n int) (int, bool) {
	if len(s) < n {
		return 0, false
	}
	v := 0
	for i := 0; i < n; i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		v = v*10 + int(s[i]-'0')
	}
	return v, true
}

func daysInMonth(y, mo int) int {
	switch mo {
	case 2:
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// weeksInYear is 53 when January 1 is a Thursday, or a Wednesday in a leap year.
func weeksInYear(y int) int {
	dow := func(y int) int { // 0 = Monday
		yy := y - 1
		return (yy*365 + yy/4 - yy/100 + yy/400) % 7 // days before year y, shifted so that 0001-01-01 is Monday
	}
	d := dow(y)
	if d == 3 || (d == 2 && daysInMonth(y, 2) == 29) {
		return 53
	}
	return 52
}

func daysFromCivil(y, m, d int) int64 {
	if m <= 2 {
		y--
	}
	era := y / 400
	if y < 0 {
		era = (y - 399) / 400
	}
	yoe := y - era*400
	mp := (m + 9) % 12
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return int64(era)*146097 + int64(doe) - 719468
}

func parseDate(s string) (int64, int, bool) {
	// returns days since the epoch and the length consumed
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i < 4 || i > 9 || len(s) < i+6 || s[i] != '-' || s[i+3] != '-' {
		return 0, 0, false
	}
	y, _ := strconv.Atoi(s[:i])
	mo, ok1 := atoiN(s[i+1:], 2)
	dd, ok2 := atoiN(s[i+4:], 2)
	if y < 1 || !ok1 || !ok2 || mo < 1 || mo > 12 || dd < 1 || dd > daysInMonth(y, mo) {
		return 0, 0, false
	}
	return daysFromCivil(y, mo, dd), i + 6, true
}

// parseTimeOfDay returns milliseconds since midnight and the length consumed.
func parseTimeOfDay(s string) (int64, int, bool) {
	h, ok1 := atoiN(s, 2)
	if !ok1 || len(s) < 5 || s[2] != ':' {
		return 0, 0, false
	}
	mi, ok2 := atoiN(s[3:], 2)
	if !ok2 || h > 23 || mi > 59 {
		return 0, 0, false
	}
	n := 5
	sec, ms := 0, 0
	if len(s) > n && s[n] == ':' {
		var ok bool
		if sec, ok = atoiN(s[n+1:], 2); !ok || sec > 59 {
			return 0, 0, false
		}
		n += 3
		if len(s) > n && s[n] == '.' {
			k := n + 1
			for k < len(s) && s[k] >= '0' && s[k] <= '9' && k-n <= 3 {
				k++
			}
			if k == n+1 {
				return 0, 0, false
			}
			frac := s[n+1 : k]
			for len(frac) < 3 {
				frac += "0"
			}
			ms, _ = strconv.Atoi(frac)
			n = k
		}
	}
	return int64(((h*60+mi)*60+sec)*1000 + ms), n, true
}

// parseTemporal parses a date, month, week, time or local date and time as a
// number that orders values of that type.
func parseTemporal(typ, s string) (float64, bool) {
	switch typ {
	case "date":
		d, n, ok := parseDate(s)
		return float64(d), ok && n == len(s)
	case "month":
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i < 4 || i > 9 || len(s) != i+3 || s[i] != '-' {
			return 0, false
		}
		y, _ := strconv.Atoi(s[:i])
		mo, ok := atoiN(s[i+1:], 2)
		if y < 1 || !ok || mo < 1 || mo > 12 {
			return 0, false
		}
		return float64((y-1970)*12 + mo - 1), true
	case "week":
		i := 0
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i < 4 || i > 9 || len(s) != i+4 || s[i] != '-' || s[i+1] != 'W' {
			return 0, false
		}
		y, _ := strconv.Atoi(s[:i])
		w, ok := atoiN(s[i+2:], 2)
		if y < 1 || !ok || w < 1 || w > weeksInYear(y) {
			return 0, false
		}
		return float64(float64(y)*60) + float64(w), true
	case "time":
		t, n, ok := parseTimeOfDay(s)
		return float64(t), ok && n == len(s)
	case "datetime-local":
		d, n, ok := parseDate(s)
		if !ok || n >= len(s) || (s[n] != 'T' && s[n] != ' ') {
			return 0, false
		}
		t, k, ok := parseTimeOfDay(s[n+1:])
		if !ok || n+1+k != len(s) {
			return 0, false
		}
		return float64(float64(d)*86400000) + float64(t), true
	}
	return 0, false
}

func (m *matcher) parseValue(typ, s string) (float64, bool) {
	if typ == "number" || typ == "range" {
		return parseFloatHTML(s)
	}
	return parseTemporal(typ, s)
}

// rangeProblems reports underflow and overflow of a value against min and max.
func (m *matcher) rangeProblems(id int32, typ, v string) (under, over bool) {
	switch typ {
	case "number", "range", "date", "month", "week", "time", "datetime-local":
	default:
		return false, false
	}
	r := &m.d.nodes[id]
	val, ok := m.parseValue(typ, v)
	if !ok {
		return false, false
	}
	lo, hasLo := math.Inf(-1), false
	hi, hasHi := math.Inf(1), false
	if s, ok := m.attrStr(r, "min"); ok {
		lo, hasLo = m.parseValue(typ, s)
	}
	if s, ok := m.attrStr(r, "max"); ok {
		hi, hasHi = m.parseValue(typ, s)
	}
	if typ == "range" {
		// A range control keeps its value inside [min, max]: it never
		// suffers underflow or overflow.
		return false, false
	}
	if hasLo && hasHi && typ == "time" && hi < lo {
		// A reversed range wraps midnight: values in the gap are out of range.
		if val < lo && val > hi {
			return true, true
		}
		return false, false
	}
	if hasLo && val < lo {
		under = true
	}
	if hasHi && val > hi {
		over = true
	}
	return under, over
}

func (m *matcher) stepMismatch(id int32, typ, v string) bool {
	if typ != "number" && typ != "range" {
		return false
	}
	r := &m.d.nodes[id]
	step := 1.0
	if s, ok := m.attrStr(r, "step"); ok {
		if equalFold(s, "any") {
			return false
		}
		if f, ok := parseFloatHTML(s); ok && f > 0 {
			step = f
		}
	}
	val, ok := parseFloatHTML(v)
	if !ok {
		return false
	}
	base := 0.0
	if s, ok := m.attrStr(r, "min"); ok {
		if f, ok := parseFloatHTML(s); ok {
			base = f
		}
	} else if s, ok := m.attrStr(r, "value"); ok {
		if f, ok := parseFloatHTML(s); ok {
			base = f
		}
	}
	q := (val - base) / step
	return math.Abs(q-math.Round(q)) > 1e-9*math.Max(1, math.Abs(q))
}

// rangeState reports whether a control with a range limitation is within
// it, and whether the pseudo-classes apply: it must be a candidate for
// constraint validation of a type that has a range, with a min or max (a
// range control always has them).
func (m *matcher) rangeState(id int32) (inRange, applies bool) {
	d := m.d
	r := &d.nodes[id]
	if r.ns != HTML || m.name(id) != "input" || !m.willValidate(id) {
		return false, false
	}
	t := m.inputType(id)
	switch t {
	case "number", "date", "month", "week", "time", "datetime-local":
		if !m.hasAttr(r, "min") && !m.hasAttr(r, "max") {
			return false, false
		}
	case "range":
		return true, true
	default:
		return false, false
	}
	under, over := m.rangeProblems(id, t, m.value(id))
	return !under && !over, true
}
