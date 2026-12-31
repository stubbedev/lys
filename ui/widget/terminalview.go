package widget

import (
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/vt"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
	"github.com/stubbedev/lys/ui/transfer"
)

// TerminalConfig is what a TerminalView starts with. Any of the
// functions may be nil.
type TerminalConfig struct {
	// History is how many lines that scrolled off the screen are kept.
	History int
	// Input takes what the program is to read: keys, pastes, the
	// pointer where the program asked for it, and answers to its
	// questions.
	Input func([]byte)
	// OnResize runs with the terminal's size in cells when the view
	// takes another one, to tell the pseudo-terminal.
	OnResize func(vt.Size)
	// OnTitle runs with the window title the program sets.
	OnTitle func(string)
	// OnDirectory runs with the file URL of the directory a shell
	// reports it is in.
	OnDirectory func(string)
	// OnCommand runs with a shell's mark for a prompt or a command
	// beginning or ending (vt.Config.Command).
	OnCommand func(string)
	// OnLink runs with the address of a link clicked with Ctrl held.
	OnLink func(string)
}

// TerminalView shows a terminal: what a program writes, drawn as a grid
// of cells in the monospace family, with the lines that scrolled off
// above it and a scrollbar beside it. It runs no program: Write, or
// Attach, gives it the program's output, and TerminalConfig.Input takes
// what the user types. The terminal is as many cells large as fit the
// view.
//
// It takes the keys a program reads before the window's own: Tab, Ctrl
// with a letter, the function keys. The keys with Ctrl and Shift stay the
// window's, but for Ctrl+Shift+C and Ctrl+Shift+V, which copy and paste.
// Shift with PageUp, PageDown, Home and End scrolls. The pointer selects,
// by words on a double and lines on a triple press; where the program
// asked for the pointer, Shift held has it select all the same.
//
// It styles as the node terminal, with a selection node under it; the
// first 16 colors are SetPalette's.
type TerminalView struct {
	composite
	grid *terminalGrid
}

// NewTerminalView returns a view of an empty terminal, sized by tf until
// the stylesheet says otherwise.
func NewTerminalView(tf TextFace, c TerminalConfig) *TerminalView {
	v := &TerminalView{grid: newTerminalGrid(tf, c)}
	row := NewBox(Row, 0, 0)
	row.Append(v.grid, true)
	row.Append(NewScrollbar(v.grid, Column), false)
	v.initComposite(v, row)
	v.boxed = true
	return v
}

func (v *TerminalView) elementName() (Widget, string) { return v, "terminal" }

// FocusTarget is the widget that takes the keyboard.
func (v *TerminalView) FocusTarget() Widget { return v.grid }

// Terminal is the state the view draws: read it, and write to the view.
func (v *TerminalView) Terminal() *vt.Terminal { return v.grid.term }

// Write shows what the program wrote. It never fails.
func (v *TerminalView) Write(p []byte) (int, error) { return v.grid.feed(p) }

// SetPalette sets the first 16 colors; without it they follow the
// theme's lightness.
func (v *TerminalView) SetPalette(p vt.Palette) {
	if v.grid.palette != nil && p == *v.grid.palette {
		return
	}
	v.grid.palette = &p
	v.grid.Invalidate()
}

// SelectedText implements SelectedTexter.
func (v *TerminalView) SelectedText() (string, bool) { return v.grid.SelectedText() }

// AxisRange implements Adjustable: the history and the screen.
func (v *TerminalView) AxisRange(axis Axis) ScrollRange { return v.grid.AxisRange(axis) }

// SetAxisOffset implements Adjustable.
func (v *TerminalView) SetAxisOffset(axis Axis, offset int) { v.grid.SetAxisOffset(axis, offset) }

// WatchRange implements Adjustable.
func (v *TerminalView) WatchRange(fn func()) { v.grid.WatchRange(fn) }

// Paint draws the ground, which the padding round the cells shows too.
func (v *TerminalView) Paint(cv *render.Canvas) {
	v.grid.refreshColors()
	v.paintSurface(cv, v.insets().margin.Shrink(v.bounds), v.grid.ground())
	PaintChild(cv, v.root)
}

const (
	// terminalWheelLines is the lines a wheel notch scrolls.
	terminalWheelLines = 3
	// terminalSyncLimit is how long a program may keep what it draws
	// from being shown.
	terminalSyncLimit = 150 * time.Millisecond
)

// terminalGrid is the cells of a TerminalView.
type terminalGrid struct {
	Base
	config  TerminalConfig
	face    TextFace
	term    *vt.Terminal
	palette *vt.Palette
	inks    legibleInks
	// colors are the default foreground and background on show, as the
	// terminal was told them.
	colors [2]render.Color
	// view is where the cells lie, cellW and cellH a cell's size, zero
	// until the first layout.
	view         render.Rect
	cellW, cellH int
	// back is how many pixels the view stands back in the history, zero
	// where it follows the screen; frac is what scrolling fell short of a
	// step it can move by.
	back  int
	frac  float64
	watch []func()

	// drawn is the terminal as the view last took it in.
	drawn struct {
		top, epoch int
		cursor     vt.Cursor
	}
	owed []int
	sync anim.Timer

	selection  gridSelection
	selectNode *TextSelection
	press      gridPress
	edge       anim.Timer

	blink CaretBlink
	pe    []rune
	revs  uint64

	// painted counts the characters drawn: the work a paint does, which
	// tests gate.
	painted int
}

// gridSelection is what is selected: from anchor to head, each in whole
// characters, words or lines.
type gridSelection struct {
	anchor, head vt.Place
	unit         selectUnit
	on           bool
}

type selectUnit uint8

const (
	selectCells selectUnit = iota
	selectWords
	selectLines
)

// gridPress is a press of the pointer: told to the program, or selecting.
type gridPress struct {
	told    bool
	pressed bool
	mods    vt.Mods
	at      Point
	link    string
	moved   bool
}

func newTerminalGrid(tf TextFace, c TerminalConfig) *terminalGrid {
	g := &terminalGrid{config: c, face: TextFace{Font: requireFace("widget.NewTerminalView", tf.Font), Px: tf.Px}, inks: legibleInks{}}
	g.self = g
	g.term = vt.New(vt.Config{
		History: c.History, Reply: g.send, Bell: func() { ErrorBell(g) },
		Title: c.OnTitle, Directory: c.OnDirectory, Command: c.OnCommand, Copy: g.copyText,
	})
	g.selectNode = NewTextSelection(g)
	g.blink.Bind(g, g.repaintCursor)
	g.sync.Bind(g, g.settle)
	g.edge.Bind(g, g.dragOn)
	g.SetOnFocusChanged(g.focusMoved)
	g.SetOnPointer(g.pointer)
	g.SetOnScroll(g.wheel)
	return g
}

func (g *terminalGrid) send(b []byte) {
	if len(b) > 0 && g.config.Input != nil {
		g.config.Input(b)
	}
}

// typed sends what the user typed, going back to the screen from the
// history.
func (g *terminalGrid) typed(b []byte) {
	if len(b) == 0 {
		return
	}
	g.scrollBack(0)
	g.send(b)
}

// Role implements Roleer.
func (g *terminalGrid) Role() Role { return RoleTerminal }

func (g *terminalGrid) a11yContent(st A11yState) A11yState {
	st.Multiline = true
	st.Text = g.term.Screen()
	at := g.term.Cursor()
	for row, line := range strings.Split(st.Text, "\n") {
		n := len([]rune(line))
		if row == at.Line-g.term.Top() {
			st.Caret += min(at.Column, n)
			break
		}
		st.Caret += n + 1
	}
	return st
}

func (g *terminalGrid) appendStyleKids(buf []Widget) []Widget { return append(buf, g.selectNode) }

func (g *terminalGrid) px() float64 { return fontPx(g.style(g), g.face.Px) }

func (g *terminalGrid) faceAt(weight int) render.Font {
	return monoFace(g.face.Font, g.style(g), weight, g.px())
}

// Measure asks for no room of its own: the terminal takes what it is
// given.
func (g *terminalGrid) Measure(Axis, int) Sizes { return Sizes{} }

// Arrange fits the terminal to r.
func (g *terminalGrid) Arrange(r render.Rect) {
	g.ArrangeSelf(r)
	g.SetScrollView(r)
	cell := g.faceAt(0).Shape("0", g.px())
	w, h := max(1, int(math.Round(cell.Advance()))), max(1, cell.LineHeight())
	if g.view == r && w == g.cellW && h == g.cellH {
		return
	}
	g.view, g.cellW, g.cellH = r, w, h
	size := vt.Size{Columns: r.W / w, Rows: r.H / h}
	was := g.term.Size()
	if g.term.Resize(size); g.term.Size() != was {
		if g.config.OnResize != nil {
			g.config.OnResize(g.term.Size())
		}
	}
	g.back = min(g.back, g.furthest())
	g.settle()
	g.Invalidate()
	g.notify()
}

// feed has the terminal act on p and shows what came of it, once the
// program is done drawing.
func (g *terminalGrid) feed(p []byte) (int, error) {
	n, err := g.term.Write(p)
	if g.term.Drawing() {
		if !g.sync.Pending() {
			g.sync.Restart(terminalSyncLimit)
		}
		return n, err
	}
	g.settle()
	return n, err
}

// settle takes in what the terminal changed since it was last drawn: the
// pixels of lines that scrolled move, and only the lines that changed are
// owed a paint.
func (g *terminalGrid) settle() {
	g.sync.Stop()
	g.owed = g.owed[:0]
	all := g.term.Changed(func(line int) { g.owed = append(g.owed, line) })
	was := g.drawn
	g.drawn.top, g.drawn.epoch, g.drawn.cursor = g.term.Top(), g.term.Epoch(), g.term.Cursor()
	if g.drawn.cursor != was.cursor {
		g.revs++
		if g.focused {
			g.RestartBlink()
		}
	}
	if g.cellH == 0 {
		return
	}
	if g.drawn.epoch != was.epoch {
		g.selection, g.back = gridSelection{}, 0
	}
	by := g.drawn.top - was.top
	switch {
	case all || g.drawn.epoch != was.epoch:
		g.Invalidate()
		g.notify()
		return
	case by > 0 && g.back > 0:
		if held := g.back + by*g.cellH; held <= g.furthest() {
			g.back = held
		} else {
			g.back = g.furthest()
			g.Invalidate()
		}
	case by >= g.term.Size().Rows || by*g.cellH%DeviceGrid(g) != 0:
		g.Invalidate()
	case by > 0:
		g.ScrollShift(0, -by*g.cellH, func() {})
	}
	for _, line := range g.owed {
		g.touchLine(line)
		if from, to, ok := g.selected(); ok && line >= max(from.Line, g.drawn.top) && line <= to.Line {
			g.clearSelection()
		}
	}
	if g.drawn.cursor != was.cursor {
		g.touchLine(was.cursor.Line)
		g.repaintCursor()
	}
	if by > 0 {
		g.notify()
	}
}

func (g *terminalGrid) touchLine(line int) {
	if r := g.lineRect(line).Intersect(g.view); !r.Empty() {
		g.InvalidateRect(r)
	}
}

// lineRect is where line n lies.
func (g *terminalGrid) lineRect(n int) render.Rect {
	return render.Rect{X: g.view.X, Y: g.view.Y + (n-g.term.Top())*g.cellH + g.back, W: g.view.W, H: g.cellH}
}

// furthest is how far back in the history the view goes.
func (g *terminalGrid) furthest() int { return (g.term.Top() - g.term.First()) * g.cellH }

// scrollBack stands the view back pixels back in the history, reporting
// whether it moved.
func (g *terminalGrid) scrollBack(back int) bool {
	grid := DeviceGrid(g)
	furthest := g.furthest()
	back = min(max(back, 0), furthest)
	if back != furthest {
		back = back / grid * grid
	}
	by := back - g.back
	if by == 0 {
		return false
	}
	if by%grid != 0 || max(by, -by) >= g.view.H {
		g.back = back
		g.Invalidate()
	} else {
		g.ScrollShift(0, by, func() { g.back = back })
	}
	g.notify()
	return true
}

// AxisRange implements Adjustable.
func (g *terminalGrid) AxisRange(axis Axis) ScrollRange {
	if axis == Row {
		return ScrollRange{Page: g.view.W, Total: g.view.W}
	}
	furthest := g.furthest()
	return ScrollRange{Offset: furthest - g.back, Page: g.view.H, Total: furthest + g.view.H}
}

// SetAxisOffset implements Adjustable.
func (g *terminalGrid) SetAxisOffset(axis Axis, offset int) {
	if axis == Column {
		g.scrollBack(g.furthest() - offset)
	}
}

// WatchRange implements Adjustable.
func (g *terminalGrid) WatchRange(fn func()) { g.watch = append(g.watch, fn) }

func (g *terminalGrid) notify() {
	for _, fn := range g.watch {
		fn()
	}
}

// ScrollBy scrolls by wheel steps.
func (g *terminalGrid) ScrollBy(_, dy int) { g.scrollLines(dy * terminalWheelLines) }

// ScrollPixels scrolls by a touchpad's pixels: the history as they come,
// a full-screen program by whole lines. One that takes the pointer hears
// of the steps they add up to (wheel).
func (g *terminalGrid) ScrollPixels(_, dy float64) {
	if g.term.Tracking() != vt.TrackNone {
		return
	}
	g.frac += dy
	step := DeviceGrid(g)
	if g.term.Alternate() {
		step = max(g.cellH, 1)
	}
	n := int(g.frac) / step
	g.frac -= float64(n * step)
	switch {
	case n == 0:
	case g.term.Alternate():
		g.scrollLines(n)
	default:
		g.scrollBack(g.back - n*step)
	}
}

// scrollLines scrolls lines down: a full-screen program by its keys, the
// history else.
func (g *terminalGrid) scrollLines(lines int) {
	if keys := g.term.Wheel(lines); keys != nil {
		g.send(keys)
		return
	}
	g.scrollBack(g.back - lines*g.cellH)
}

// wheel tells the program of a wheel step where it asked for the pointer;
// Shift keeps the step for the history.
func (g *terminalGrid) wheel(e ScrollEvent) bool {
	if e.DY == 0 || g.term.Tracking() == vt.TrackNone || e.Mods&ModShift != 0 {
		return false
	}
	button := vt.WheelDown
	if e.DY < 0 {
		button = vt.WheelUp
	}
	for range max(e.DY, -e.DY) {
		g.tell(button, vt.Press, vtMods(e.Mods), e.At)
	}
	return true
}

// tell sends the program an event of the pointer at p.
func (g *terminalGrid) tell(b vt.Button, a vt.Action, mods vt.Mods, p Point) {
	c := g.cellAt(p)
	g.send(g.term.Mouse(vt.Pointer{Button: b, Action: a, Mods: mods, Column: c.Column, Row: c.Line - g.term.Top()}))
}

func vtMods(m Mods) vt.Mods {
	var out vt.Mods
	for _, k := range [...]struct {
		held Mods
		as   vt.Mods
	}{{ModShift, vt.Shift}, {ModAlt, vt.Alt}, {ModCtrl, vt.Ctrl}} {
		if m&k.held != 0 {
			out |= k.as
		}
	}
	return out
}

// cellAt is the cell under p, held within the lines on show.
func (g *terminalGrid) cellAt(p Point) vt.Place {
	if g.cellH == 0 {
		return vt.Place{Line: g.term.Top()}
	}
	y := min(max(p.Y, g.view.Y), g.view.Y+g.view.H-1) - g.view.Y - g.back
	line := g.term.Top() + floorDiv(y, g.cellH)
	return vt.Place{
		Line:   min(max(line, g.term.First()), g.term.End()-1),
		Column: min(max((p.X-g.view.X)/g.cellW, 0), g.term.Size().Columns-1),
	}
}

// placeAt is the place between two cells nearest p.
func (g *terminalGrid) placeAt(p Point) vt.Place {
	c := g.cellAt(p)
	if g.cellW > 0 {
		c.Column = min(max((p.X-g.view.X+g.cellW/2)/g.cellW, 0), g.term.Size().Columns)
	}
	return c
}

// pointer takes a press the program asked for, but for the left button's,
// which goes on as a press of the widget; the middle and the right one
// are told whole at once.
func (g *terminalGrid) pointer(e PointerEvent) bool {
	mods := vtMods(e.Mods)
	told := g.term.Tracking() != vt.TrackNone && e.Mods&ModShift == 0
	if e.Button == evdev.BTNLeft {
		g.press = gridPress{told: told, mods: mods}
		if e.Mods&ModCtrl != 0 && g.config.OnLink != nil {
			g.press.link = g.linkAt(e.At)
		}
		if !told {
			g.selection.unit = selectUnit((e.Clicks - 1) % (int(selectLines) + 1)) //nolint:gosec // one of three
		}
		return false
	}
	if !told {
		return false
	}
	button := vt.ButtonRight
	if e.Button == evdev.BTNMiddle {
		button = vt.ButtonMiddle
	}
	g.tell(button, vt.Press, mods, e.At)
	g.tell(button, vt.Release, mods, e.At)
	return true
}

// PressAt implements PressAter.
func (g *terminalGrid) PressAt(p Point) {
	g.press.pressed, g.press.at = true, p
	if g.press.told && g.press.link == "" {
		g.tell(vt.ButtonLeft, vt.Press, g.press.mods, p)
		return
	}
	unit := g.selection.unit
	g.clearSelection()
	at := g.placeAt(p)
	if unit != selectCells {
		at = g.cellAt(p)
	}
	g.selection = gridSelection{anchor: at, head: at, unit: unit, on: unit != selectCells}
	g.touchSelection()
}

// DragMove implements DragMover.
func (g *terminalGrid) DragMove(p Point) {
	if !g.press.pressed || p == g.press.at {
		return
	}
	moved := g.press.moved || g.cellAt(p) != g.cellAt(g.press.at)
	if g.press.told && g.press.link == "" {
		if moved && g.cellAt(p) != g.cellAt(g.press.at) {
			g.tell(vt.ButtonLeft, vt.Motion, g.press.mods, p)
		}
		g.press.at, g.press.moved = p, moved
		return
	}
	g.press.at, g.press.moved = p, moved
	g.extend(p)
	if p.Y < g.view.Y || p.Y >= g.view.Y+g.view.H {
		if !g.edge.Pending() {
			g.edge.Restart(listScrollStep)
		}
		return
	}
	g.edge.Stop()
}

// dragOn scrolls on while a selection is dragged past the view's edge.
func (g *terminalGrid) dragOn() {
	if !g.press.pressed {
		return
	}
	back := g.back - g.cellH
	if g.press.at.Y < g.view.Y {
		back = g.back + g.cellH
	}
	if g.scrollBack(back) {
		g.extend(g.press.at)
		g.edge.Restart(listScrollStep)
	}
}

func (g *terminalGrid) extend(p Point) {
	at := g.placeAt(p)
	if g.selection.unit != selectCells {
		at = g.cellAt(p)
	}
	g.touchSelection()
	g.selection.head, g.selection.on = at, true
	g.touchSelection()
}

// PressEnd implements PressEnder.
func (g *terminalGrid) PressEnd() {
	press := g.press
	g.press = gridPress{}
	g.edge.Stop()
	switch {
	case !press.pressed:
	case press.link != "":
		if !press.moved {
			g.config.OnLink(press.link)
		}
	case press.told:
		g.tell(vt.ButtonLeft, vt.Release, press.mods, press.at)
	}
}

// ClickAt implements Clicker: the press did what a click does.
func (g *terminalGrid) ClickAt(Point) {}

// HoverMove implements HoverMover: motion for a program that asked for
// all of it.
func (g *terminalGrid) HoverMove(p Point) {
	if g.press.pressed {
		return
	}
	if g.cellAt(p) != g.cellAt(g.press.at) {
		g.tell(vt.NoButton, vt.Motion, 0, p)
	}
	g.press.at = p
}

// CursorName is the text caret, and the arrow over a program that takes
// the pointer.
func (g *terminalGrid) CursorName() string {
	if g.term.Tracking() != vt.TrackNone {
		return ""
	}
	return cursorText
}

// HitTest makes the grid the leaf the pointer lands on.
func (g *terminalGrid) HitTest(p Point) Widget { return g.HitLeaf(g, p) }

// linkAt is the address of the link under p: one the program marked, or
// a web address in the text; "" for none.
func (g *terminalGrid) linkAt(p Point) string {
	at := g.cellAt(p)
	line := g.term.Line(at.Line)
	if at.Column >= len(line.Cells) {
		return ""
	}
	if target := g.term.LinkTarget(line.Cells[at.Column].Style.Link); target != "" {
		return webAddress(target)
	}
	from, to := g.around(at, func(s string) bool { return !strings.ContainsAny(s, " \"'`<>|") })
	return webAddress(strings.TrimRight(g.term.Between(from, to), ".,;:!?)]}"))
}

// webAddress is s when it is an address of the web, "" for any other.
func webAddress(s string) string {
	if u, err := url.Parse(s); err != nil || u.Host == "" || u.Scheme+"://" != urischeme.HTTPS && u.Scheme+"://" != urischeme.HTTP {
		return ""
	}
	return s
}

// around is the run of cells about at that show what in holds for,
// across lines that wrapped.
func (g *terminalGrid) around(at vt.Place, in func(string) bool) (from, to vt.Place) {
	holds := func(p vt.Place) bool {
		cells := g.term.Line(p.Line).Cells
		return p.Column < len(cells) && in(g.term.Text(cells[p.Column]))
	}
	from, to = at, vt.Place{Line: at.Line, Column: at.Column + 1}
	if !holds(at) {
		return from, to
	}
	for {
		prev := vt.Place{Line: from.Line, Column: from.Column - 1}
		if prev.Column < 0 {
			prev.Line--
			above := g.term.Line(prev.Line)
			if !above.Wrapped {
				break
			}
			prev.Column = len(above.Cells) - 1
		}
		if !holds(prev) {
			break
		}
		from = prev
	}
	for {
		next := to
		if line := g.term.Line(next.Line); next.Column >= len(line.Cells) && line.Wrapped {
			next = vt.Place{Line: next.Line + 1}
		}
		if !holds(next) {
			break
		}
		to = vt.Place{Line: next.Line, Column: next.Column + 1}
	}
	return from, to
}

// wordRunes are what a double press takes along with letters and digits:
// what paths, options and addresses are made of.
const wordRunes = "-_./~+@%:=&?#"

func (g *terminalGrid) wordAt(at vt.Place) (from, to vt.Place) {
	return g.around(at, func(s string) bool {
		r := []rune(s)[0]
		return text.IsWordRune(r) || strings.ContainsRune(wordRunes, r)
	})
}

// selected is what is selected, in order and in whole units.
func (g *terminalGrid) selected() (from, to vt.Place, ok bool) {
	s := g.selection
	if !s.on {
		return from, to, false
	}
	from, to = s.anchor, s.head
	if to.Before(from) {
		from, to = to, from
	}
	switch s.unit {
	case selectWords:
		from, _ = g.wordAt(from)
		_, to = g.wordAt(to)
	case selectLines:
		for g.term.Line(from.Line - 1).Wrapped {
			from.Line--
		}
		for g.term.Line(to.Line).Wrapped {
			to.Line++
		}
		from.Column, to.Column = 0, g.term.Size().Columns
	case selectCells:
	}
	return from, to, from.Before(to)
}

func (g *terminalGrid) touchSelection() {
	from, to, ok := g.selected()
	if !ok {
		return
	}
	area := g.lineRect(from.Line).Union(g.lineRect(to.Line)).Intersect(g.view)
	if !area.Empty() {
		g.InvalidateRect(area)
	}
}

func (g *terminalGrid) clearSelection() {
	g.touchSelection()
	g.selection = gridSelection{}
}

// SelectedText implements SelectedTexter.
func (g *terminalGrid) SelectedText() (string, bool) {
	from, to, ok := g.selected()
	if !ok {
		return "", false
	}
	s := g.term.Between(from, to)
	return s, s != ""
}

// SelectAll implements SelectAller: the history and the screen.
func (g *terminalGrid) SelectAll() {
	g.selection = gridSelection{
		anchor: vt.Place{Line: g.term.First()},
		head:   vt.Place{Line: g.term.End() - 1, Column: g.term.Size().Columns}, on: true,
	}
	g.Invalidate()
}

func (g *terminalGrid) clipboard() (TextClipboard, bool) {
	return clipboardOf(g, "a TerminalView's clipboard")
}

func (g *terminalGrid) copyText(s string) {
	if clip, ok := g.clipboard(); ok {
		clip.CopyText(s)
	}
}

func (g *terminalGrid) copySelection() {
	if s, ok := g.SelectedText(); ok {
		g.copyText(s)
	}
}

func (g *terminalGrid) pasteClipboard() {
	if clip, ok := g.clipboard(); ok {
		clip.PasteText(g.paste)
	}
}

func (g *terminalGrid) paste(s string) { g.typed(g.term.Paste(s)) }

// PasteMimes implements ContentPaster.
func (g *terminalGrid) PasteMimes() []string { return transfer.TextMimes() }

// PasteContent implements ContentPaster.
func (g *terminalGrid) PasteContent(_ string, data []byte) { g.paste(string(data)) }

// Insert implements TextInserter: one character is typed, as a compose
// sequence or an input method makes it, and more are pasted.
func (g *terminalGrid) Insert(s string) {
	if rs := []rune(s); len(rs) > 0 && text.NextCluster(rs, 0) == len(rs) && rs[0] >= ' ' {
		g.typed([]byte(s))
		return
	}
	g.paste(s)
}

const terminalChord = ModCtrl | ModShift

// OpenContextMenu implements ContextMenuOpener.
func (g *terminalGrid) OpenContextMenu(at Point) {
	clip, ok := g.clipboard()
	_, copyable := g.SelectedText()
	OpenContextMenuAt(g, g.face.Font, at, []MenuItem{
		{Label: Tr("Copy"), Accel: AccelLabel(xkb.Keysym('c'), terminalChord), Disabled: !copyable || !ok, OnClick: g.copySelection},
		{Label: Tr("Paste"), Accel: AccelLabel(xkb.Keysym('v'), terminalChord), Disabled: !ok || !clip.Holds(transfer.TextMimes()), OnClick: g.pasteClipboard},
		MenuSeparator(),
		{Label: Tr("Select All"), OnClick: g.SelectAll},
	})
}

// actionKeys are the terminal's keys for the toolkit's.
var actionKeys = map[KeyAction]vt.Key{
	KeyBackspace: vt.KeyBackspace, KeyDelete: vt.KeyDelete, KeyLeft: vt.KeyLeft, KeyRight: vt.KeyRight,
	KeyUp: vt.KeyUp, KeyDown: vt.KeyDown, KeyHome: vt.KeyHome, KeyEnd: vt.KeyEnd, KeyEnter: vt.KeyEnter,
	KeyPriorPage: vt.KeyPageUp, KeyNextPage: vt.KeyPageDown, KeyDismiss: vt.KeyEscape,
}

// TakeKey implements KeyTaker.
func (g *terminalGrid) TakeKey(sym xkb.Keysym, mods Mods) bool {
	mods = accelHeld(mods)
	if !IsEnabled(g) || mods&ModSuper != 0 {
		return false
	}
	folded := AccelKeysym(sym)
	if mods == terminalChord {
		switch folded {
		case 'c':
			g.copySelection()
			return true
		case 'v':
			g.pasteClipboard()
			return true
		}
		return false
	}
	if a, ok := KeyActionForSym(sym); ok && a != KeySpace {
		if _, known := actionKeys[a]; !known {
			return false
		}
		g.KeyAction(a, mods)
		return true
	}
	switch {
	case folded == xkb.KeyTab:
		g.typed(g.term.Key(vt.KeyTab, vtMods(mods)))
		return true
	case sym == xkb.KeyInsert && mods&ModShift == 0:
		g.typed(g.term.Key(vt.KeyInsert, vtMods(mods)))
		return true
	case sym >= xkb.KeyF1 && sym <= xkb.KeyF12:
		g.typed(g.term.Key(vt.KeyF1+vt.Key(sym-xkb.KeyF1), vtMods(mods)))
		return true
	case mods&(ModCtrl|ModAlt) == 0:
		return false
	}
	r := xkb.KeysymToUTF32(sym)
	if r == 0 {
		return false
	}
	g.typed(g.term.Typed(r, vtMods(mods)))
	return true
}

// KeyAction implements KeyActionHandler.
func (g *terminalGrid) KeyAction(a KeyAction, mods Mods) {
	if mods&ModShift != 0 && !g.term.Alternate() {
		page := max(g.view.H-g.cellH, g.cellH)
		switch a {
		case KeyPriorPage:
			g.scrollBack(g.back + page)
			return
		case KeyNextPage:
			g.scrollBack(g.back - page)
			return
		case KeyHome:
			g.scrollBack(g.furthest())
			return
		case KeyEnd:
			g.scrollBack(0)
			return
		case KeyBackspace, KeyDelete, KeyLeft, KeyRight, KeyUp, KeyDown, KeyEnter, KeyDismiss, KeySpace, KeyContextMenu:
		}
	}
	if k, ok := actionKeys[a]; ok {
		g.typed(g.term.Key(k, vtMods(mods)))
	}
}

// InsertRune implements RuneHandler.
func (g *terminalGrid) InsertRune(r rune) {
	g.clearPreedit()
	g.typed(g.term.Typed(r, 0))
}

// TrapTab implements TabTrapper: Tab is the program's.
func (g *terminalGrid) TrapTab(dir FocusDirection) bool {
	var mods vt.Mods
	if dir == FocusBackward {
		mods = vt.Shift
	}
	g.typed(g.term.Key(vt.KeyTab, mods))
	return true
}

// ConsumeEscape implements EscapeConsumer: Escape is the program's.
func (g *terminalGrid) ConsumeEscape() bool {
	g.typed(g.term.Key(vt.KeyEscape, 0))
	return true
}

func (g *terminalGrid) focusMoved(on bool) {
	if !on {
		g.clearPreedit()
	}
	g.send(g.term.Focus(on))
	g.repaintCursor()
}

// RestartBlink implements CaretBlinker.
func (g *terminalGrid) RestartBlink() {
	if g.term.Cursor().Blinks {
		g.blink.Restart()
		return
	}
	g.blink.Stop()
}

// StopBlink implements CaretBlinker.
func (g *terminalGrid) StopBlink() { g.blink.Stop() }

func (g *terminalGrid) detach() {
	g.StopBlink()
	g.sync.Stop()
	g.edge.Stop()
}

// cursorRect is where the cursor stands: its cell, or two for a wide
// character.
func (g *terminalGrid) cursorRect() render.Rect {
	c := g.term.Cursor()
	r := g.lineRect(c.Line)
	r.X += c.Column * g.cellW
	r.W = g.cellW
	if cells := g.term.Line(c.Line).Cells; c.Column < len(cells) && cells[c.Column].Kind == vt.Wide {
		r.W *= 2
	}
	return r
}

func (g *terminalGrid) repaintCursor() {
	r := g.cursorRect()
	if len(g.pe) > 0 {
		r.X, r.W = g.view.X, g.view.W
	}
	if r = r.Intersect(g.view); !r.Empty() {
		g.InvalidateRect(r)
	}
}

func (g *terminalGrid) clearPreedit() {
	if len(g.pe) == 0 {
		return
	}
	g.repaintCursor()
	g.pe = nil
}

// IMEPreedit implements IMEClient: the composing text shows over the
// cells at the cursor.
func (g *terminalGrid) IMEPreedit(s string, _, _ int) {
	g.clearPreedit()
	g.pe = []rune(s)
	g.repaintCursor()
}

// IMEDelete implements IMEClient: what stands before the cursor is the
// program's, which takes a Backspace.
func (g *terminalGrid) IMEDelete(before, _ int) {
	g.clearPreedit()
	line := g.term.Line(g.term.Cursor().Line).Cells
	for x := g.term.Cursor().Column - 1; x >= 0 && before > 0 && x < len(line); x-- {
		if line[x].Kind == vt.Tail {
			continue
		}
		before -= len(g.term.Text(line[x]))
		g.typed(g.term.Key(vt.KeyBackspace, 0))
	}
}

// IMECommit implements IMEClient.
func (g *terminalGrid) IMECommit(s string) {
	g.clearPreedit()
	if s != "" {
		g.typed([]byte(s))
	}
}

// IMERevision implements IMETracker.
func (g *terminalGrid) IMERevision() IMERevision {
	return IMERevision{text: g.revs}
}

// IMESurrounding implements IMETracker: a terminal's text is not the
// input method's to change.
func (g *terminalGrid) IMESurrounding(int) (s string, cursor, anchor int) { return "", 0, 0 }

// IMECursorRect implements IMETracker.
func (g *terminalGrid) IMECursorRect() render.Rect { return g.cursorRect() }

// IMEContent implements IMETracker.
func (g *terminalGrid) IMEContent() IMEContent { return IMEContentMultiline }

func (g *terminalGrid) ground() render.Color { return g.colors[1] }

// refreshColors reads the default colors from the stylesheet and the
// theme and tells the terminal, whose program may ask for them.
func (g *terminalGrid) refreshColors() {
	v := g.style(g)
	now := [2]render.Color{textInk(0, v), pickc(0, v, style.PropBackgroundColor, Current().Bg)}
	if now == g.colors {
		return
	}
	g.colors = now
	rgb := func(c render.Color) [3]uint8 { return [3]uint8{c.R(), c.G(), c.B()} }
	g.term.SetColors(rgb(now[0]), rgb(now[1]))
}
