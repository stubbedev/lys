// Package vt is a terminal without a window: it reads what a program
// writes to its terminal and keeps the screen that leaves, the lines that
// scrolled off it and what the program asked of the keyboard and the
// pointer. It acts on the part of xterm's control sequences that shells,
// editors and pagers use, with 256 and true colors, wide and combining
// characters, the alternate screen, and links.
//
// A Terminal is an io.Writer for the program's output. What the program
// is to read, answers to its questions included, comes out as bytes: of
// Config.Reply, and of the Key, Paste, Mouse and Focus methods. The
// package runs no program and opens no pseudo-terminal, and a Terminal is
// not safe for use by several goroutines at once.
package vt

import "slices"

// The least and the most a terminal is across and down.
const (
	leastColumns = 2
	mostSize     = 1 << 12
)

// Size is how many cells a terminal is across and down.
type Size struct{ Columns, Rows int }

func (s Size) clamped() Size {
	return Size{min(max(s.Columns, leastColumns), mostSize), min(max(s.Rows, 1), mostSize)}
}

// Config is what a terminal starts with. Any of the functions may be
// nil.
type Config struct {
	Size Size
	// History is how many lines that scrolled off the screen are kept.
	History int
	// Reply takes the answer to a question the program asked its
	// terminal, to write back to the program.
	Reply func([]byte)
	// Bell runs when the program rings the bell.
	Bell func()
	// Title runs with the window title the program sets.
	Title func(string)
	// Directory runs with the file URL of the directory a shell reports
	// it is in.
	Directory func(string)
	// Copy runs with text the program puts on the clipboard. No program
	// is told what the clipboard holds.
	Copy func(string)
	// Command runs with a shell's mark for a prompt or a command
	// beginning or ending: what follows the number in OSC 133.
	Command func(string)
}

// Terminal is the state of a terminal. Its lines are numbered from the
// first the program ever wrote: a line keeps its number as it scrolls
// off the screen, until Epoch changes.
type Terminal struct {
	parser
	config     Config
	size       Size
	background uint32
	foreground uint32
	themed     bool

	// lines is the screen in use, each line as long as the terminal is
	// wide, and other the one not in use, nil until the alternate screen
	// was. otherCursor is where the cursor was left there.
	lines, other []Line
	otherCursor  cursor
	alternate    bool

	history []Line
	// dropped is how many lines went from the history's start, and
	// scrolled how many came to its end since the last Changed.
	dropped, scrolled int
	epoch             int
	allChanged        bool

	cursor cursor
	// saved is the cursor a program had each screen keep.
	saved, otherSaved cursor
	// top and bottom are the rows scrolling moves, bottom one past the
	// last.
	top, bottom int
	tabs        []bool
	modes       modes
	shape       CursorShape
	last        rune
	titles      []string
	title       string

	clusters clusters
	links    links
}

// cursor is where the next character goes, and how.
type cursor struct {
	x, y  int
	style Style
	// full reports that the character in the last column was just
	// written: the next one goes to the next line.
	full   bool
	origin bool
	// sets are the character sets G0 and G1, and shifted reports G1 in
	// use.
	sets    [2]charset
	shifted bool
}

type charset uint8

const (
	ascii charset = iota
	british
	drawing
)

// CursorShape is how the cursor is drawn.
type CursorShape uint8

// The shapes of cursor a program chooses from.
const (
	Block CursorShape = iota
	Underscore
	Bar
)

// Tracking is which of the pointer's events a program asked for.
type Tracking uint8

// The events a program asks for: none, presses alone, presses and
// releases, motion with a button held as well, and all motion.
const (
	TrackNone Tracking = iota
	TrackPresses
	TrackButtons
	TrackDrags
	TrackMotion
)

type modes struct {
	insert, newline           bool
	cursorKeys, keypad        bool
	wrap, reversed            bool
	cursorShown, cursorBlinks bool
	focus, paste, sync        bool
	wheelKeys                 bool
	tracking                  Tracking
	sgrMouse                  bool
}

func startModes() modes {
	return modes{wrap: true, cursorShown: true, cursorBlinks: true, wheelKeys: true}
}

// New is a terminal with an empty screen.
func New(c Config) *Terminal {
	t := &Terminal{config: c, size: c.Size.clamped()}
	t.reset()
	return t
}

// reset is the terminal as it started, its history kept.
func (t *Terminal) reset() {
	t.lines, t.other, t.alternate = nil, nil, false
	t.addRows(t.size.Rows)
	t.cursor, t.saved, t.otherSaved, t.otherCursor = cursor{}, cursor{}, cursor{}, cursor{}
	t.top, t.bottom = 0, t.size.Rows
	t.tabs = nil
	t.setTabs()
	t.modes, t.shape, t.last = startModes(), Block, 0
	t.anew()
}

// setTabs has the columns past the last tab stop known stop at every
// eighth.
func (t *Terminal) setTabs() {
	const every = 8
	for x := len(t.tabs); x < t.size.Columns; x++ {
		t.tabs = append(t.tabs, x%every == 0)
	}
}

// anew marks every line changed and no longer the one its number named.
func (t *Terminal) anew() {
	t.epoch++
	t.allChanged = true
}

// SetColors tells the terminal the default colors it is drawn in, which
// programs ask for to suit a dark or a light one.
func (t *Terminal) SetColors(foreground, background [3]uint8) {
	pack := func(c [3]uint8) uint32 { return uint32(c[0])<<16 | uint32(c[1])<<8 | uint32(c[2]) }
	t.foreground, t.background, t.themed = pack(foreground), pack(background), true
}

// Size is how many cells the terminal is across and down.
func (t *Terminal) Size() Size { return t.size }

// First is the number of the oldest line held: on the alternate screen,
// which has no history, the screen's first.
func (t *Terminal) First() int {
	if t.alternate {
		return t.Top()
	}
	return t.dropped
}

// Top is the number of the screen's first line.
func (t *Terminal) Top() int { return t.dropped + len(t.history) }

// End is one past the number of the screen's last line.
func (t *Terminal) End() int { return t.Top() + len(t.lines) }

// Epoch changes when lines take on other numbers: as the terminal
// changes width, or goes to its other screen.
func (t *Terminal) Epoch() int { return t.epoch }

// Line is line n, the empty Line for one not held. Its cells are the
// terminal's: read, and until the next Write.
func (t *Terminal) Line(n int) Line {
	switch top := t.Top(); {
	case n < t.First() || n >= t.End():
		return Line{}
	case n < top:
		return t.history[n-t.dropped]
	default:
		return t.lines[n-top]
	}
}

// Text is what c shows, a space for a blank.
func (t *Terminal) Text(c Cell) string { return t.clusters.text(c.char) }

// Rune is the one rune c shows, a space for a blank; false for a
// character of more, which Text gives.
func (t *Terminal) Rune(c Cell) (r rune, single bool) {
	switch {
	case c.char == 0:
		return ' ', true
	case c.char < clusterBase:
		return c.char, true
	}
	return 0, false
}

// Changed calls f with the number of each line that changed since the
// last call, in order; all reports that every line may have, and f is
// not called.
func (t *Terminal) Changed(f func(line int)) (all bool) {
	all = t.allChanged
	t.allChanged = false
	from := max(len(t.history)-t.scrolled, 0)
	t.scrolled = 0
	visit := func(lines []Line, first int) {
		for i := range lines {
			if lines[i].changed {
				lines[i].changed = false
				if !all {
					f(first + i)
				}
			}
		}
	}
	visit(t.history[from:], t.dropped+from)
	visit(t.lines, t.Top())
	return all
}

// Cursor is where the cursor stands and how it is drawn.
type Cursor struct {
	Line, Column  int
	Shape         CursorShape
	Shown, Blinks bool
}

// Cursor is the cursor as the program left it.
func (t *Terminal) Cursor() Cursor {
	return Cursor{
		Line: t.Top() + t.cursor.y, Column: t.cursor.x, Shape: t.shape,
		Shown: t.modes.cursorShown, Blinks: t.modes.cursorBlinks,
	}
}

// Alternate reports the alternate screen in use, which a full-screen
// program draws on.
func (t *Terminal) Alternate() bool { return t.alternate }

// Tracking is which of the pointer's events the program asked for.
func (t *Terminal) Tracking() Tracking { return t.modes.tracking }

// Reversed reports the terminal's two default colors exchanged.
func (t *Terminal) Reversed() bool { return t.modes.reversed }

// Drawing reports that the program is in the middle of drawing and asked
// for nothing to be shown until it is done.
func (t *Terminal) Drawing() bool { return t.modes.sync }

// Title is the window title the program set, "" for none.
func (t *Terminal) Title() string { return t.title }

// LinkTarget is where the link l goes, "" for no link.
func (t *Terminal) LinkTarget(l Link) string { return t.links.target(l) }

func (t *Terminal) reply(s string) {
	if t.config.Reply != nil {
		t.config.Reply([]byte(s))
	}
}

// line is the line the cursor is on, marked changed.
func (t *Terminal) line() *Line { return t.row(t.cursor.y) }

func (t *Terminal) row(y int) *Line {
	l := &t.lines[y]
	l.changed = true
	return l
}

// erased is a blank as the program erases to: in its background.
func (t *Terminal) erased() Cell {
	return Cell{Style: Style{Background: t.cursor.style.Background}}
}

func (t *Terminal) addRows(n int) {
	for range n {
		t.lines = append(t.lines, Line{Cells: make([]Cell, t.size.Columns), changed: true})
	}
}

// put writes r at the cursor.
func (t *Terminal) put(r rune) {
	if r >= 0x80 && r < 0xa0 {
		return
	}
	c := &t.cursor
	set := c.sets[0]
	if c.shifted {
		set = c.sets[1]
	}
	r = set.translate(r)
	width := runeWidth(r)
	if width == 0 {
		t.combine(r)
		return
	}
	t.last = r
	if c.full && t.modes.wrap {
		t.wrap()
	}
	if width == 2 && c.x == t.size.Columns-1 {
		if !t.modes.wrap {
			return
		}
		gap := t.cellAt(c.x)
		*gap = t.erased()
		gap.Kind = Gap
		t.wrap()
	}
	if t.modes.insert {
		t.insertCells(width)
	}
	cell := t.cellAt(c.x)
	*cell = Cell{char: r, Style: c.style}
	if width == 2 {
		cell.Kind = Wide
		*t.cellAt(c.x + 1) = Cell{Kind: Tail, Style: c.style}
	}
	c.x += width
	c.full = c.x >= t.size.Columns
	c.x = min(c.x, t.size.Columns-1)
}

// cellAt is the cell at column x of the cursor's line, to write: the
// other half of a wide character it is one of goes.
func (t *Terminal) cellAt(x int) *Cell {
	l := t.line()
	l.halve(x)
	l.halve(x + 1)
	return &l.Cells[x]
}

// halve blanks a wide character that stands on both sides of the edge
// before column x.
func (l *Line) halve(x int) {
	if x <= 0 || x >= len(l.Cells) || l.Cells[x].Kind != Tail {
		return
	}
	for _, half := range [...]*Cell{&l.Cells[x-1], &l.Cells[x]} {
		*half = Cell{Style: Style{Background: half.Style.Background}}
	}
}

// combine adds the mark r to the character before the cursor.
func (t *Terminal) combine(r rune) {
	x := t.cursor.x
	if !t.cursor.full {
		x--
	}
	if x < 0 {
		return
	}
	l := t.line()
	if l.Cells[x].Kind == Tail {
		x--
	}
	l.Cells[x].char = t.clusters.with(l.Cells[x].char, r)
}

// wrap goes on with the text on the next line.
func (t *Terminal) wrap() {
	t.line().Wrapped = true
	t.cursor.x = 0
	t.lineFeed()
}

// lineFeed moves the cursor down a line, scrolling at the bottom.
func (t *Terminal) lineFeed() {
	t.cursor.full = false
	switch {
	case t.cursor.y == t.bottom-1:
		t.scrollUp(1)
	case t.cursor.y < t.size.Rows-1:
		t.cursor.y++
	}
}

// scrollUp moves the scrolling rows n up, blank ones coming in below.
// Those leaving the main screen's first row go to the history.
func (t *Terminal) scrollUp(n int) {
	n = min(n, t.bottom-t.top)
	kept := t.top == 0 && !t.alternate && t.config.History > 0
	if kept {
		for _, l := range t.lines[:n] {
			t.history = append(t.history, l.trimmed())
		}
		t.scrolled += n
		t.trimHistory()
	}
	t.removeLines(t.top, n)
	switch {
	case !kept:
		touch(t.lines[t.top:t.bottom])
	case t.bottom < t.size.Rows:
		touch(t.lines)
	}
}

// removeLines takes n lines out at row top, the scrolling rows below
// moving up and blank ones coming in at their bottom.
func (t *Terminal) removeLines(top, n int) {
	region := t.lines[top:t.bottom]
	n = min(n, len(region))
	if top > 0 {
		t.lines[top-1].Wrapped = false
	}
	rotate(region, n)
	for i := range region[len(region)-n:] {
		t.blank(&region[len(region)-n+i])
	}
}

// scrollDown moves the lines from row top to the bottom of the scrolling
// rows n down, blank ones coming in above.
func (t *Terminal) scrollDown(top, n int) {
	region := t.lines[top:t.bottom]
	n = min(n, len(region))
	if top > 0 {
		t.lines[top-1].Wrapped = false
	}
	rotate(region, len(region)-n)
	region[len(region)-1].Wrapped = false
	for i := range region[:n] {
		t.blank(&region[i])
	}
	touch(region)
}

// rotate moves the lines of region n up, the first n to its end.
func rotate(region []Line, n int) {
	slices.Reverse(region[:n])
	slices.Reverse(region[n:])
	slices.Reverse(region)
}

// touch marks lines changed.
func touch(lines []Line) {
	for i := range lines {
		lines[i].changed = true
	}
}

// blank erases l whole.
func (t *Terminal) blank(l *Line) {
	fill(l.Cells, t.erased())
	l.Wrapped, l.changed = false, true
}

func fill(cells []Cell, c Cell) {
	for i := range cells {
		cells[i] = c
	}
}

// trimHistory drops the oldest lines once the history is a quarter past
// what it keeps, many at a time, so that a program writing without end
// moves the lines held only now and then.
func (t *Terminal) trimHistory() {
	if len(t.history) <= t.config.History+t.config.History/4 {
		return
	}
	t.dropHistory(len(t.history) - t.config.History)
}

func (t *Terminal) dropHistory(n int) {
	t.dropped += n
	kept := copy(t.history, t.history[n:])
	clear(t.history[kept:])
	t.history = t.history[:kept]
	t.scrolled = min(t.scrolled, kept)
}
