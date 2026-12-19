package onerender

import (
	"unicode"

	"recursiveai.org/go/onefont"
)

// editState is one entry of a control's undo history.
type editState struct {
	value      string
	selA, selF int
	// afterA and afterF are the selection the edit left, kept on an undo
	// entry so a redo can restore it; hasAfter is false until the edit ran.
	afterA, afterF int
	hasAfter       bool
}

// composition is the open input-method composition of a text control.
type composition struct {
	at    int // UTF-16 offset of the composition in the value
	text  string
	caret int // UTF-16 offset of the caret inside text
}

const (
	maxUndoEntries = 2048
	maxUndoChars   = 1 << 20
)

// selRange returns the selection as start and end offsets.
func (c *ctl) selRange() (int, int) {
	if c.selA <= c.selF {
		return c.selA, c.selF
	}
	return c.selF, c.selA
}

func (c *ctl) setSel(a, f int) {
	n := utf16Len(c.value)
	if a < 0 {
		a = 0
	}
	if f < 0 {
		f = 0
	}
	if a > n {
		a = n
	}
	if f > n {
		f = n
	}
	c.selA, c.selF = a, f
}

// reported is the value a script reads: a number field reports "" while its
// text is not a valid number (HTML Standard section 4.10.5.1.12).
func (c *ctl) reported() string {
	if c.kind == ckText && c.typ == "number" {
		return sanitizeText("number", c.value)
	}
	return c.value
}

// pushUndo records the state before an edit; runs of one kind of edit share
// an entry.
func (c *ctl) pushUndo(kind string) {
	if kind != "" && c.lastEdit == kind {
		return
	}
	c.lastEdit = kind
	total := 0
	for _, e := range c.undo {
		total += len(e.value)
	}
	if len(c.undo) >= maxUndoEntries || total+len(c.value) > maxUndoChars {
		c.undo = c.undo[1:]
	}
	c.undo = append(c.undo, editState{value: c.value, selA: c.selA, selF: c.selF})
	c.redo = c.redo[:0]
}

// noteAfter records the selection an edit left on the newest undo entry.
func (c *ctl) noteAfter() {
	if n := len(c.undo); n > 0 {
		e := &c.undo[n-1]
		e.afterA, e.afterF, e.hasAfter = c.selA, c.selF, true
	}
}

// graphemeBefore and graphemeAfter return the offsets (UTF-16) of the
// grapheme cluster boundaries next to off.
func graphemeBounds(s string) []int {
	var out []int
	for b := range onefont.GraphemeBreaks(s) {
		out = append(out, unitOffset(s, b))
	}
	if len(out) == 0 || out[0] != 0 {
		out = append([]int{0}, out...)
	}
	return out
}

func prevBound(bs []int, off int) int {
	r := 0
	for _, b := range bs {
		if b >= off {
			break
		}
		r = b
	}
	return r
}

func nextBound(bs []int, off, end int) int {
	for _, b := range bs {
		if b > off {
			return b
		}
	}
	return end
}

// wordBounds returns the word boundaries of s in UTF-16 offsets.
func wordBounds(s string) []int {
	out := []int{0}
	for b := range onefont.WordBreaks(s) {
		out = append(out, unitOffset(s, b))
	}
	return out
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || unicode.IsMark(r)
}

// wordStartBefore returns the start of the word before off (Control+Left).
func wordStartBefore(s string, off int) int {
	rs := utf16Runes(s)
	i := runeIndexAt(rs, off)
	for i > 0 && !isWordRune(rs[i-1].r) {
		i--
	}
	for i > 0 && isWordRune(rs[i-1].r) {
		i--
	}
	return rs.offsetOf(i)
}

// wordEndAfter returns the end of the word after off (Control+Right, as on
// Linux: the caret lands at the end of the word).
func wordEndAfter(s string, off int) int {
	rs := utf16Runes(s)
	i := runeIndexAt(rs, off)
	for i < len(rs) && !isWordRune(rs[i].r) {
		i++
	}
	for i < len(rs) && isWordRune(rs[i].r) {
		i++
	}
	return rs.offsetOf(i)
}

type runeAt struct {
	r   rune
	off int // UTF-16 offset of the rune
}

type runeList []runeAt

func utf16Runes(s string) runeList {
	var out runeList
	off := 0
	for _, r := range s {
		out = append(out, runeAt{r, off})
		if r >= 0x10000 {
			off += 2
		} else {
			off++
		}
	}
	return out
}

func (l runeList) offsetOf(i int) int {
	if i < len(l) {
		return l[i].off
	}
	if len(l) == 0 {
		return 0
	}
	last := l[len(l)-1]
	if last.r >= 0x10000 {
		return last.off + 2
	}
	return last.off + 1
}

func runeIndexAt(l runeList, off int) int {
	for i, r := range l {
		if r.off >= off {
			return i
		}
	}
	return len(l)
}

// wordAt returns the word (or the run of spaces, or the single other
// character) containing off (double click).
func wordAt(s string, off int) (int, int) {
	bs := wordBounds(s)
	n := utf16Len(s)
	if n == 0 {
		return 0, 0
	}
	start, end := 0, n
	for i, b := range bs {
		if b <= off {
			start = b
			if i+1 < len(bs) {
				end = bs[i+1]
			} else {
				end = n
			}
		}
	}
	if end <= start || off > end {
		return start, n
	}
	if off == end && end < n {
		// at a boundary the following word is chosen
		for i, b := range bs {
			if b == end && i+1 < len(bs) {
				return b, bs[i+1]
			}
		}
	}
	return start, end
}

// lineBounds returns the logical line of the value containing off, without
// its newline.
func lineBounds(s string, off int) (int, int) {
	rs := utf16Runes(s)
	i := runeIndexAt(rs, off)
	a := i
	for a > 0 && rs[a-1].r != '\n' {
		a--
	}
	b := i
	for b < len(rs) && rs[b].r != '\n' {
		b++
	}
	return rs.offsetOf(a), rs.offsetOf(b)
}

// truncateUnits shortens s to at most n UTF-16 units without splitting a
// surrogate pair.
func truncateUnits(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if utf16Len(s) <= n {
		return s
	}
	return s[:byteOffset(s, n)]
}

// numberChar reports whether a character may be typed into a number field
// (observed in browsers: digits, a point, signs and e).
func numberChar(r rune) bool {
	return r >= '0' && r <= '9' || r == '.' || r == '-' || r == '+' || r == 'e' || r == 'E'
}

// filterInsert shapes text for insertion into a control: newlines are
// dropped from a single-line field, a number field takes only its
// characters.
func (c *ctl) filterInsert(text string) string {
	text = normalizeNewlines(text)
	if c.kind == ckText {
		text = stripNewlines(text)
		if c.typ == "number" {
			out := make([]rune, 0, len(text))
			for _, r := range text {
				if numberChar(r) {
					out = append(out, r)
				}
			}
			text = string(out)
		}
	}
	return text
}

// numberPrefixValid reports whether s could grow into a number: an optional
// sign, digits with at most one point, then at most one exponent with its own
// optional sign. A typed character that would break this is dropped
// (observed in browsers).
func numberPrefixValid(s string) bool {
	i, n := 0, len(s)
	if i < n && (s[i] == '-' || s[i] == '+') {
		i++
	}
	for i < n && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i < n && s[i] == '.' {
		i++
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	if i < n && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < n && (s[i] == '-' || s[i] == '+') {
			i++
		}
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	return i == n
}
