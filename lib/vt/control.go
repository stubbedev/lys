package vt

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// execute acts on a control character.
func (t *Terminal) execute(c byte) {
	switch c {
	case bel:
		if t.config.Bell != nil {
			t.config.Bell()
		}
	case '\b':
		t.cursor.x = max(t.cursor.x-1, 0)
		t.cursor.full = false
	case '\t':
		t.tab(1)
	case '\n', '\v', '\f':
		if t.modes.newline {
			t.cursor.x = 0
		}
		t.lineFeed()
	case '\r':
		t.cursor.x, t.cursor.full = 0, false
	case 0x0e, 0x0f:
		t.cursor.shifted = c == 0x0e
	}
}

// tab moves the cursor n tab stops on, or back for a negative n.
func (t *Terminal) tab(n int) {
	c := &t.cursor
	c.full = false
	for ; n > 0 && c.x < t.size.Columns-1; n-- {
		for c.x++; c.x < t.size.Columns-1 && !t.tabs[c.x]; {
			c.x++
		}
	}
	for ; n < 0 && c.x > 0; n++ {
		for c.x--; c.x > 0 && !t.tabs[c.x]; {
			c.x--
		}
	}
}

// drawings are what DEC's drawing character set shows for ` to ~.
var drawings = [...]rune{'◆', '▒', '␉', '␌', '␍', '␊', '°', '±', '␤', '␋', '┘', '┐', '┌', '└', '┼', '⎺', '⎻', '─', '⎼', '⎽', '├', '┤', '┴', '┬', '│', '≤', '≥', 'π', '≠', '£', '·'}

func (s charset) translate(r rune) rune {
	switch {
	case s == drawing && r >= '`' && r <= '~':
		return drawings[r-'`']
	case s == british && r == '#':
		return '£'
	}
	return r
}

var charsets = map[byte]charset{'0': drawing, '2': drawing, 'A': british}

// escaped acts on an escape sequence.
func (t *Terminal) escaped(kind string) {
	switch kind {
	case "7":
		t.saved = t.cursor
	case "8":
		t.restoreCursor()
	case "D":
		t.lineFeed()
	case "E":
		t.cursor.x = 0
		t.lineFeed()
	case "H":
		t.tabs[t.cursor.x] = true
	case "M":
		t.cursor.full = false
		switch {
		case t.cursor.y == t.top:
			t.scrollDown(t.top, 1)
		case t.cursor.y > 0:
			t.cursor.y--
		}
	case "c":
		t.reset()
	case "=", ">":
		t.modes.keypad = kind == "="
	case "#8":
		t.align()
	default:
		if len(kind) == 2 && (kind[0] == '(' || kind[0] == ')') {
			t.cursor.sets[kind[0]-'('] = charsets[kind[1]]
		}
	}
}

// align fills the screen with E, as DEC's alignment test does.
func (t *Terminal) align() {
	t.top, t.bottom = 0, t.size.Rows
	t.cursor.x, t.cursor.y, t.cursor.full = 0, 0, false
	for y := range t.lines {
		l := t.row(y)
		l.Wrapped = false
		fill(l.Cells, Cell{char: 'E'})
	}
}

func (t *Terminal) restoreCursor() {
	t.cursor = t.saved
	t.cursor.x = min(t.cursor.x, t.size.Columns-1)
	t.cursor.y = min(t.cursor.y, t.size.Rows-1)
}

// moveTo puts the cursor at column x of row y, which counts from the
// scrolling rows' first in origin mode.
func (t *Terminal) moveTo(x, y int) {
	top, bottom := 0, t.size.Rows
	if t.cursor.origin {
		top, bottom = t.top, t.bottom
	}
	t.cursor.x = min(max(x, 0), t.size.Columns-1)
	t.cursor.y = min(max(y+top, top), bottom-1)
	t.cursor.full = false
}

// climb moves the cursor by rows, stopping at the scrolling rows' edge
// when it starts within them.
func (t *Terminal) climb(by int) {
	y := t.cursor.y
	least, most := 0, t.size.Rows-1
	if y >= t.top {
		least = t.top
	}
	if y < t.bottom {
		most = t.bottom - 1
	}
	t.cursor.y = min(max(y+by, least), most)
	t.cursor.full = false
}

func (t *Terminal) column(x int) {
	t.cursor.x = min(max(x, 0), t.size.Columns-1)
	t.cursor.full = false
}

// controlled acts on a control sequence.
func (t *Terminal) controlled(final byte) {
	s := &t.seq
	n := s.arg(0, 1)
	c := &t.cursor
	switch s.kind(final) {
	case "@":
		t.insertCells(n)
	case "A":
		t.climb(-n)
	case "B", "e":
		t.climb(n)
	case "C", "a":
		t.column(c.x + n)
	case "D":
		t.column(c.x - n)
	case "E":
		t.climb(n)
		t.column(0)
	case "F":
		t.climb(-n)
		t.column(0)
	case "G", "`":
		t.column(n - 1)
	case "H", "f":
		t.moveTo(s.arg(1, 1)-1, n-1)
	case "I":
		t.tab(n)
	case "Z":
		t.tab(-n)
	case "J", "?J":
		t.eraseDisplay(s.arg(0, 0))
	case "K", "?K":
		t.eraseLine(s.arg(0, 0))
	case "L", "M":
		if c.y < t.top || c.y >= t.bottom {
			return
		}
		if final == 'L' {
			t.scrollDown(c.y, n)
		} else {
			t.removeLines(c.y, n)
			touch(t.lines[c.y:t.bottom])
		}
		t.column(0)
	case "P":
		t.deleteCells(n)
	case "S":
		t.scrollUp(n)
	case "T":
		t.scrollDown(t.top, n)
	case "X":
		t.eraseCells(c.x, min(c.x+n, t.size.Columns))
	case "b":
		if t.last != 0 {
			for range min(n, t.size.Columns*t.size.Rows) {
				t.put(t.last)
			}
		}
	case "d":
		t.moveTo(c.x, n-1)
	case "g":
		switch s.arg(0, 0) {
		case 0:
			t.tabs[c.x] = false
		case 3:
			clear(t.tabs)
		}
	case "m":
		t.styled()
	case "r":
		top, bottom := n-1, min(s.arg(1, t.size.Rows), t.size.Rows)
		if top < bottom-1 {
			t.top, t.bottom = top, bottom
			t.moveTo(0, 0)
		}
	case "s":
		t.saved = t.cursor
	case "u":
		t.restoreCursor()
	case "h", "l", "?h", "?l":
		for _, p := range s.params {
			t.setMode(p.value, s.marker == '?', final == 'h')
		}
	case "!p":
		t.softReset()
	case " q":
		t.shaped(s.arg(0, 1))
	case "c", ">c", "n", "?n", "$p", "?$p", ">q", "t":
		t.asked(s.kind(final))
	}
}

func (t *Terminal) insertCells(n int) {
	x := t.cursor.x
	t.cursor.full = false
	l := t.line()
	l.halve(x)
	n = min(n, len(l.Cells)-x)
	l.halve(len(l.Cells) - n)
	copy(l.Cells[x+n:], l.Cells[x:])
	fill(l.Cells[x:x+n], t.erased())
}

func (t *Terminal) deleteCells(n int) {
	x := t.cursor.x
	t.cursor.full = false
	l := t.line()
	n = min(n, len(l.Cells)-x)
	l.halve(x)
	l.halve(x + n)
	copy(l.Cells[x:], l.Cells[x+n:])
	fill(l.Cells[len(l.Cells)-n:], t.erased())
}

// eraseCells blanks columns [from, to) of the cursor's line.
func (t *Terminal) eraseCells(from, to int) {
	t.cursor.full = false
	l := t.line()
	l.halve(from)
	l.halve(to)
	fill(l.Cells[from:to], t.erased())
	if to == len(l.Cells) {
		l.Wrapped = false
	}
}

// The parts of a line or of the screen a program erases.
const (
	eraseAfter = iota
	eraseBefore
	eraseAll
	eraseHistory
)

func (t *Terminal) eraseLine(what int) {
	switch what {
	case eraseAfter:
		t.eraseCells(t.cursor.x, t.size.Columns)
	case eraseBefore:
		t.eraseCells(0, t.cursor.x+1)
	case eraseAll:
		t.eraseCells(0, t.size.Columns)
	}
}

func (t *Terminal) eraseDisplay(what int) {
	from, to := 0, 0
	switch what {
	case eraseAfter:
		t.eraseLine(what)
		from, to = t.cursor.y+1, len(t.lines)
	case eraseBefore:
		t.eraseLine(what)
		to = t.cursor.y
	case eraseAll:
		t.cursor.full = false
		to = len(t.lines)
	case eraseHistory:
		if !t.alternate {
			t.dropHistory(len(t.history))
			t.allChanged = true
		}
	}
	for y := from; y < to; y++ {
		t.blank(&t.lines[y])
	}
}

// styled acts on the attributes of a select graphic rendition sequence.
func (t *Terminal) styled() {
	st := &t.cursor.style
	ps := t.seq.params
	if len(ps) == 0 {
		*st = Style{Link: st.Link}
		return
	}
	for i := 0; i < len(ps); {
		subs := 1
		for i+subs < len(ps) && ps[i+subs].sub {
			subs++
		}
		group := ps[i : i+subs]
		i += subs
		switch v := group[0].value; {
		case v == 0:
			*st = Style{Link: st.Link}
		case v == 4 && subs > 1:
			st.Attrs = st.Attrs&^anyUnderline | underlines[min(group[1].value, len(underlines)-1)]
		case v < len(setAttrs) && setAttrs[v] != 0:
			if setAttrs[v]&anyUnderline != 0 {
				st.Attrs &^= anyUnderline
			}
			st.Attrs |= setAttrs[v]
		case v >= 21 && v < 21+len(clearedAttrs):
			if v == 21 {
				st.Attrs |= DoubleUnderline
				break
			}
			st.Attrs &^= clearedAttrs[v-21]
		case v >= 30 && v < 38:
			st.Foreground = Indexed(uint8(v - 30))
		case v >= 40 && v < 48:
			st.Background = Indexed(uint8(v - 40))
		case v >= 90 && v < 98:
			st.Foreground = Indexed(uint8(v - 90 + 8))
		case v >= 100 && v < 108:
			st.Background = Indexed(uint8(v - 100 + 8))
		case v == 39:
			st.Foreground = Default
		case v == 49:
			st.Background = Default
		case v == 59:
			st.UnderlineColor = Default
		case v == 53:
			st.Attrs |= Overline
		case v == 55:
			st.Attrs &^= Overline
		case v == 38 || v == 48 || v == 58:
			var color Color
			var ok bool
			if subs > 1 {
				color, ok = subColor(group[1:])
			} else {
				var used int
				color, used, ok = listColor(ps[i:])
				i += used
			}
			if !ok {
				break
			}
			switch v {
			case 38:
				st.Foreground = color
			case 48:
				st.Background = color
			default:
				st.UnderlineColor = color
			}
		}
	}
}

// setAttrs are the attributes numbers 0 to 9 set, clearedAttrs those
// from 21 on take off, and underlines the forms of an underline.
var (
	setAttrs     = [...]Attrs{1: Bold, 2: Faint, 3: Italic, 4: Underline, 5: Blink, 6: Blink, 7: Inverse, 8: Invisible, 9: Strikethrough}
	clearedAttrs = [...]Attrs{0, Bold | Faint, Italic, anyUnderline, Blink, 0, Inverse, Invisible, Strikethrough}
	underlines   = [...]Attrs{0, Underline, DoubleUnderline, CurlyUnderline}
)

// The forms a color takes after 38, 48 or 58.
const (
	trueForm    = 2
	indexedForm = 5
)

// subColor reads the color of parameters joined by colons, a color
// space before red, green and blue or not.
func subColor(ps []param) (Color, bool) {
	switch {
	case ps[0].value == indexedForm && len(ps) >= 2:
		return indexedOf(ps[1])
	case ps[0].value == trueForm && len(ps) >= 5:
		return rgbOf(ps[2:5])
	case ps[0].value == trueForm && len(ps) == 4:
		return rgbOf(ps[1:4])
	}
	return Default, false
}

// listColor reads the color of parameters in a row, and how many it
// took.
func listColor(ps []param) (c Color, used int, ok bool) {
	if len(ps) == 0 {
		return Default, 0, false
	}
	switch ps[0].value {
	case indexedForm:
		if len(ps) >= 2 {
			c, ok = indexedOf(ps[1])
		}
		return c, min(2, len(ps)), ok
	case trueForm:
		if len(ps) >= 4 {
			c, ok = rgbOf(ps[1:4])
		}
		return c, min(4, len(ps)), ok
	}
	return Default, 0, false
}

func indexedOf(p param) (Color, bool) {
	if p.value > 0xff {
		return Default, false
	}
	return Indexed(uint8(p.value & 0xff)), true
}

func rgbOf(ps []param) (Color, bool) {
	r, g, b := ps[0].value, ps[1].value, ps[2].value
	if max(r, g, b) > 0xff {
		return Default, false
	}
	return RGB(uint8(r), uint8(g), uint8(b)), true //nolint:gosec // each checked above
}

func (t *Terminal) shaped(n int) {
	if n > 6 {
		return
	}
	t.shape = CursorShape((n - 1) / 2) //nolint:gosec // n is 1 to 6
	t.modes.cursorBlinks = n%2 == 1
}

func (t *Terminal) softReset() {
	paste, tracking, sgr := t.modes.paste, t.modes.tracking, t.modes.sgrMouse
	t.modes = startModes()
	t.modes.paste, t.modes.tracking, t.modes.sgrMouse = paste, tracking, sgr
	t.top, t.bottom = 0, t.size.Rows
	t.cursor.style, t.cursor.origin, t.cursor.sets, t.cursor.shifted = Style{}, false, [2]charset{}, false
	t.saved = cursor{}
	t.shape = Block
}

// The private modes that do more than switch a flag.
const (
	modeOrigin          = 6
	modeAlternate       = 47
	modeTrackPresses    = 9
	modeTrackButtons    = 1000
	modeTrackDrags      = 1002
	modeTrackMotion     = 1003
	modeAlternateClear  = 1047
	modeSaveCursor      = 1048
	modeAlternateCursor = 1049
)

// flag is the mode a number switches, nil for one that is no flag.
func (m *modes) flag(n int, private bool) *bool {
	if !private {
		switch n {
		case 4:
			return &m.insert
		case 20:
			return &m.newline
		}
		return nil
	}
	switch n {
	case 1:
		return &m.cursorKeys
	case 5:
		return &m.reversed
	case 7:
		return &m.wrap
	case 12:
		return &m.cursorBlinks
	case 25:
		return &m.cursorShown
	case 66:
		return &m.keypad
	case 1004:
		return &m.focus
	case 1006:
		return &m.sgrMouse
	case 1007:
		return &m.wheelKeys
	case 2004:
		return &m.paste
	case 2026:
		return &m.sync
	}
	return nil
}

var trackings = map[int]Tracking{
	modeTrackPresses: TrackPresses, modeTrackButtons: TrackButtons,
	modeTrackDrags: TrackDrags, modeTrackMotion: TrackMotion,
}

func (t *Terminal) setMode(n int, private, on bool) {
	if f := t.modes.flag(n, private); f != nil {
		if f == &t.modes.reversed && *f != on {
			t.allChanged = true
		}
		*f = on
		return
	}
	if !private {
		return
	}
	switch n {
	case modeOrigin:
		t.cursor.origin = on
		t.moveTo(0, 0)
	case modeTrackPresses, modeTrackButtons, modeTrackDrags, modeTrackMotion:
		t.modes.tracking = TrackNone
		if on {
			t.modes.tracking = trackings[n]
		}
	case modeAlternate, modeAlternateClear:
		t.showAlternate(on)
	case modeSaveCursor:
		if on {
			t.saved = t.cursor
		} else {
			t.restoreCursor()
		}
	case modeAlternateCursor:
		if on == t.alternate {
			return
		}
		if on {
			t.saved = t.cursor
		}
		t.showAlternate(on)
		if on {
			for i := range t.lines {
				t.blank(&t.lines[i])
			}
		} else {
			t.restoreCursor()
		}
	}
}

// showAlternate goes to the alternate screen, blank when it was not
// used before, or back from it.
func (t *Terminal) showAlternate(on bool) {
	if on == t.alternate {
		return
	}
	at := t.cursor
	t.lines, t.other = t.other, t.lines
	t.saved, t.otherSaved = t.otherSaved, t.saved
	t.otherCursor = at
	t.alternate = on
	if t.lines == nil {
		t.addRows(t.size.Rows)
	}
	t.anew()
}

// asked answers a question the program asked.
func (t *Terminal) asked(kind string) {
	s := &t.seq
	switch kind {
	case "c":
		t.reply("\x1b[?62;22c")
	case ">c":
		t.reply("\x1b[>1;10;0c")
	case ">q":
		t.reply("\x1bP>|lys\x1b\\")
	case "n", "?n":
		switch s.arg(0, 0) {
		case 5:
			t.reply("\x1b[0n")
		case 6:
			y := t.cursor.y
			if t.cursor.origin {
				y -= t.top
			}
			private := ""
			if s.marker != 0 {
				private = "?"
			}
			t.reply(fmt.Sprintf("\x1b[%s%d;%dR", private, y+1, t.cursor.x+1))
		}
	case "$p", "?$p":
		t.askedMode(s.arg(0, 0), s.marker == '?')
	case "t":
		switch s.arg(0, 0) {
		case 18:
			t.reply(fmt.Sprintf("\x1b[8;%d;%dt", t.size.Rows, t.size.Columns))
		case 22:
			const deepest = 16
			if len(t.titles) < deepest {
				t.titles = append(t.titles, t.title)
			}
		case 23:
			if n := len(t.titles); n > 0 {
				t.setTitle(t.titles[n-1])
				t.titles = t.titles[:n-1]
			}
		}
	}
}

// askedMode tells whether mode n is known, and on.
func (t *Terminal) askedMode(n int, private bool) {
	const (
		unknown = iota
		set
		unset
	)
	state := unknown
	is := func(on bool) {
		state = unset
		if on {
			state = set
		}
	}
	if f := t.modes.flag(n, private); f != nil {
		is(*f)
	} else if private {
		switch n {
		case modeOrigin:
			is(t.cursor.origin)
		case modeAlternate, modeAlternateClear, modeAlternateCursor:
			is(t.alternate)
		case modeTrackPresses, modeTrackButtons, modeTrackDrags, modeTrackMotion:
			is(t.modes.tracking == trackings[n])
		}
	}
	marker := ""
	if private {
		marker = "?"
	}
	t.reply(fmt.Sprintf("\x1b[%s%d;%d$y", marker, n, state))
}

func (t *Terminal) setTitle(s string) {
	t.title = s
	if t.config.Title != nil {
		t.config.Title(s)
	}
}

// commanded acts on an operating system command.
func (t *Terminal) commanded(text string) {
	number, rest, _ := strings.Cut(text, ";")
	n, err := strconv.Atoi(number)
	if err != nil {
		return
	}
	call := func(f func(string)) {
		if f != nil {
			f(rest)
		}
	}
	switch n {
	case 0, 2:
		if utf8.ValidString(rest) {
			t.setTitle(rest)
		}
	case 7:
		call(t.config.Directory)
	case 8:
		_, target, ok := strings.Cut(rest, ";")
		if ok {
			t.cursor.style.Link = t.links.named(target)
		}
	case 10:
		t.askedColor(n, rest, t.foreground)
	case 11:
		t.askedColor(n, rest, t.background)
	case 52:
		_, data, _ := strings.Cut(rest, ";")
		if text, err := base64.StdEncoding.DecodeString(data); err == nil && len(text) > 0 && utf8.Valid(text) && t.config.Copy != nil {
			t.config.Copy(string(text))
		}
	case 133:
		call(t.config.Command)
	}
}

// askedColor answers a program asking for one of the default colors.
func (t *Terminal) askedColor(n int, rest string, color uint32) {
	if rest != "?" || !t.themed {
		return
	}
	r, g, b := color>>16&0xff, color>>8&0xff, color&0xff
	t.reply(fmt.Sprintf("\x1b]%d;rgb:%02x%02x/%02x%02x/%02x%02x\x1b\\", n, r, r, g, g, b, b))
}

// requested answers a device control string: a setting or a capability
// asked for is one this terminal does not tell.
func (t *Terminal) requested(text string) {
	switch {
	case strings.HasPrefix(text, "$q"):
		t.reply("\x1bP0$r\x1b\\")
	case strings.HasPrefix(text, "+q"):
		t.reply("\x1bP0+r\x1b\\")
	}
}

// mostLinks bounds the links a terminal remembers, and mostLinkText the
// length of one.
const (
	mostLinks    = 1<<16 - 1
	mostLinkText = 1 << 11
)

// links are the targets of the links written, link l the l-th.
type links struct {
	targets []string
	ids     map[string]Link
}

func (l *links) target(id Link) string {
	if id == 0 {
		return ""
	}
	return l.targets[id-1]
}

// named is the link to target, none for "" and for more than are
// remembered.
func (l *links) named(target string) Link {
	if target == "" || len(target) > mostLinkText || !utf8.ValidString(target) {
		return 0
	}
	if id, ok := l.ids[target]; ok {
		return id
	}
	if len(l.targets) == mostLinks {
		return 0
	}
	if l.ids == nil {
		l.ids = map[string]Link{}
	}
	l.targets = append(l.targets, strings.Clone(target))
	id := Link(len(l.targets)) //nolint:gosec // mostLinks bounds it
	l.ids[target] = id
	return id
}
