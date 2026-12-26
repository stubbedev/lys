package widget

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/anim"
)

// longDocument is n lines of 50 to 90 characters.
func longDocument(n int) string {
	const words = "the quick brown fox jumps over a lazy dog while seven wizards box jolly kegs "
	lines := make([]string, n)
	for i := range lines {
		lines[i] = strings.Repeat(words, 2)[i%17 : i%17+50+i*7%41]
	}
	return strings.Join(lines, "\n")
}

// areaFrames is a wrapping area of a long document in a Scroll, as
// shape configures them, focused and painted once, with the frame
// harness to paint the next.
type areaFrames struct {
	ta     *TextArea
	scroll *Scroll
	cv     *render.Canvas
}

const areaFrameW, areaFrameH = 800, 600

func newAreaFrames(t *testing.T, lines int, shape func(*TextArea, *Scroll)) *areaFrames {
	t.Helper()
	ta := NewTextArea(TextFace{Font: testFace(t), Px: 14}, render.RGB(255, 255, 255))
	ta.SetText(longDocument(lines))
	s := NewScroll(ta)
	shape(ta, s)
	if err := (&Router{Root: s}).SetFocus(ta); err != nil {
		t.Fatal(err)
	}
	f := &areaFrames{ta: ta, scroll: s, cv: render.New(make([]uint8, areaFrameW*areaFrameH*4), render.Stride(areaFrameW), areaFrameW, areaFrameH)}
	f.frame(render.Rect{W: areaFrameW, H: areaFrameH})
	return f
}

// frame paints the next frame, reporting the pixels it touched and the
// damage it collected.
func (f *areaFrames) frame(stale render.Rect) (int, []render.Rect) {
	return paintFrame(f.cv, f.scroll, areaFrameW, areaFrameH, Current().Bg, stale)
}

// naturalWidth scrolls the area at its natural width, the Scroll's
// default; verticalOnly wraps it at the viewport's; noWrap pans its lines.
func naturalWidth(*TextArea, *Scroll)     {}
func verticalOnly(_ *TextArea, s *Scroll) { s.VerticalOnly = true }
func noWrap(ta *TextArea, _ *Scroll)      { ta.SetWrap(false) }

// areaShapes are the shapes the frame gates hold for.
var areaShapes = map[string]func(*TextArea, *Scroll){"natural width": naturalWidth, "vertical only": verticalOnly, "no wrap": noWrap}

// rowBand is the root-space band of the area's rows first through last.
func (f *areaFrames) rowBand(first, last int) render.Rect {
	b, c, lineH := f.ta.Bounds(), f.ta.textRect(), f.ta.lineHeight()
	return render.Rect{X: b.X, Y: c.Y + first*lineH, W: b.W, H: (last - first + 1) * lineH}
}

// A caret blink repaints the caret: it measures nothing and wraps
// nothing, however long the document (#698).
func TestTextAreaCaretBlinkFrameMeasuresNothing(t *testing.T) {
	for name, shape := range areaShapes {
		t.Run(name, func(t *testing.T) { blinkFrame(t, newAreaFrames(t, 2000, shape)) })
	}
}

func blinkFrame(t *testing.T, f *areaFrames) {
	measured, laid := MeasureCount(f.scroll), f.ta.lineLayouts
	f.ta.repaintCaret()
	_, rects := f.frame(render.Rect{})
	if got := MeasureCount(f.scroll) - measured; got != 0 {
		t.Errorf("a blink frame measured %d times, want 0", got)
	}
	if got := f.ta.lineLayouts - laid; got != 0 {
		t.Errorf("a blink frame laid out %d lines, want 0", got)
	}
	caret, _ := f.ta.caretRect()
	if got := render.UnionAll(rects); got != caret {
		t.Errorf("a blink frame damaged %v, want the caret %v", got, caret)
	}
}

// A keystroke lays out the one line it edits, and damages only its rows
// while the rows below stay put (#698).
func TestTextAreaKeystrokeFrameRelaysOneLine(t *testing.T) {
	for name, shape := range areaShapes {
		t.Run(name, func(t *testing.T) { keystrokeFrame(t, newAreaFrames(t, 2000, shape)) })
	}
}

func keystrokeFrame(t *testing.T, f *areaFrames) {
	f.ta.SetCursor(3, 10)
	f.frame(render.Rect{})
	row := f.ta.rowOf(pos{3, 10})
	rows, laid := len(f.ta.rows), f.ta.lineLayouts
	f.ta.InsertRune('x')
	_, rects := f.frame(render.Rect{})
	if got := f.ta.lineLayouts - laid; got != 1 {
		t.Errorf("a keystroke laid out %d lines, want the edited one", got)
	}
	if len(f.ta.rows) != rows {
		t.Fatalf("the keystroke changed the row count %d to %d; the test wants it kept", rows, len(f.ta.rows))
	}
	if got, want := render.UnionAll(rects), f.rowBand(row, row); got.Empty() || got.Union(want) != want {
		t.Errorf("a keystroke damaged %v, want the edited row %v", got, want)
	}
	if line := strings.Split(f.ta.Text(), "\n")[3]; line[10] != 'x' {
		t.Errorf("line 3 = %q, want the x at column 10", line)
	}
}

// An edit that adds a wrapped row grows the measured height by a row and
// moves the rows below it down, damage and all (#698).
func TestTextAreaEditAddingARowMovesTheRowsBelow(t *testing.T) {
	f := newAreaFrames(t, 40, verticalOnly)
	lineH := f.ta.lineHeight()
	height := f.ta.Bounds().H
	nextRow := f.ta.rowOf(pos{6, 0})
	f.ta.SetCursor(5, len(f.ta.lines[5]))
	f.frame(render.Rect{})
	for range 200 {
		f.ta.InsertRune('w')
	}
	_, rects := f.frame(render.Rect{})
	added := f.ta.rowOf(pos{6, 0}) - nextRow
	if added < 1 {
		t.Fatalf("200 runes added no row to line 5")
	}
	if got, want := f.ta.Bounds().H, height+added*lineH; got != want {
		t.Errorf("the area is %d tall, want %d with %d rows more", got, want, added)
	}
	if got, top := render.UnionAll(rects), f.rowBand(f.ta.rowOf(pos{5, 0}), 0).Y; got.Y > top || got.Y+got.H < areaFrameH {
		t.Errorf("the edit damaged %v, want from line 5 (y %d) through the viewport's bottom", got, top)
	}
}

// Without wrap, an edit widening the widest line widens the measured
// width; one inside it leaves the width alone (#698).
func TestTextAreaEditWideningTheWidestLineWidens(t *testing.T) {
	f := newAreaFrames(t, 40, noWrap)
	width := f.ta.Measure(Row, Unknown).Nat
	f.ta.SetCursor(0, 0)
	f.ta.InsertRune('i')
	if got := f.ta.Measure(Row, Unknown).Nat; got != width {
		t.Errorf("an edit of a short line measured %d wide, want %d", got, width)
	}
	f.ta.SetCursor(0, 0)
	f.ta.Insert(strings.Repeat("w", 200))
	if got := f.ta.Measure(Row, Unknown).Nat; got <= width {
		t.Errorf("widening a line past the widest measured %d wide, want more than %d", got, width)
	}
}

// Typing into a long document allocates what the keystroke changed, not
// the document: the history records the inserted rune, never a copy of
// every line (#699). The one is the recorded rune: the grapheme snap
// segments around the caret without a copy of the line (#743).
func TestTextAreaTypingAllocatesPerKeystroke(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	f := newAreaFrames(t, 2000, verticalOnly)
	c := newTestClock()
	t.Cleanup(Host(f.scroll, anim.NewClock(c.Now)))
	f.ta.SetCursor(1000, 20)
	f.ta.InsertRune('a')
	const budget = 1
	if allocs := testbuild.AllocsPerRun(100, func() { f.ta.InsertRune('a') }); allocs > budget {
		t.Errorf("a keystroke into 2,000 lines allocates %v, want at most %d", allocs, budget)
	}
}

// A paint clipped to one row draws that row alone, however long the
// document, and still draws it (#699).
func TestTextAreaPaintDrawsTheClippedRows(t *testing.T) {
	f := newAreaFrames(t, 2000, verticalOnly)
	row := f.rowBand(5, 5)
	before := f.ta.rowPaints
	f.frame(row)
	if got := f.ta.rowPaints - before; got != 1 {
		t.Errorf("a paint clipped to one row drew %d rows, want 1", got)
	}
	before = f.ta.rowPaints
	f.frame(render.Rect{W: areaFrameW, H: areaFrameH})
	if got, want := f.ta.rowPaints-before, areaFrameH/f.ta.lineHeight(); got < want || got > want+2 {
		t.Errorf("a full paint drew %d rows, want the %d or so on show", got, want)
	}
}

// A wrapping rich label paints the lines the clip reaches, with a line
// of slack each side for ink past a line's box (#699).
func TestRichLabelPaintDrawsTheClippedLines(t *testing.T) {
	l := NewRichLabel(TextFace{Font: entryFace(t), Px: 14}, strings.Repeat("the quick <b>brown</b> fox jumps over the lazy dog ", 60), 0)
	l.SetWrap(true)
	size := SizeWithin(l, Size{W: 200, H: 1 << 20})
	arrangeTree(t, l, 200, size.H)
	if len(l.lines) < 40 {
		t.Fatalf("rows = %d, want the text broken over many", len(l.lines))
	}
	top, lineH, _ := l.rowStack()
	cv := render.New(make([]uint8, 200*size.H*4), render.Stride(200), 200, size.H)
	prev := cv.PushClip(render.Rect{Y: top + 20*lineH, W: 200, H: lineH})
	l.Paint(cv)
	cv.PopClip(prev)
	if l.linePaints != 3 {
		t.Errorf("a paint clipped to one line drew %d lines, want it and its neighbors", l.linePaints)
	}
	if cv.Touched() == 0 {
		t.Error("a paint clipped to one line drew nothing")
	}
	l.linePaints = 0
	l.Paint(cv)
	if l.linePaints != len(l.lines) {
		t.Errorf("an unclipped paint drew %d lines, want all %d", l.linePaints, len(l.lines))
	}
}

// Undo and redo replay typed runs and line breaks exactly: the text
// and the caret each edit left (#699).
func TestTextAreaUndoReplaysTypingAndLineBreaks(t *testing.T) {
	f := newAreaFrames(t, 30, verticalOnly)
	c := newTestClock()
	t.Cleanup(Host(f.scroll, anim.NewClock(c.Now)))
	f.ta.SetCursor(2, 5)
	type state struct {
		text      string
		line, col int
	}
	now := func() state {
		l, col := f.ta.CursorPos()
		return state{f.ta.Text(), l, col}
	}
	typing := func(s string) func() {
		return func() {
			for _, r := range s {
				f.ta.InsertRune(r)
			}
		}
	}
	var before, after []state
	for _, step := range []struct {
		do   func()
		edit bool
	}{
		{typing("abc"), true},
		{func() { f.ta.KeyAction(KeyEnter, 0) }, true},
		{typing("def"), true},
		{func() { f.ta.Backspace() }, true},
		{func() { f.ta.Select(10, 70) }, false},
		{typing("z"), true},
	} {
		was := now()
		step.do()
		c.advance(2 * undoIdleGap)
		if step.edit {
			before, after = append(before, was), append(after, now())
		}
	}
	for i, want := range slices.Backward(before) {
		if !f.ta.Undo() {
			t.Fatalf("undo of edit %d reported nothing to do", i)
		}
		if got := now(); got != want {
			t.Fatalf("undo of edit %d left caret %d:%d, want %d:%d (text equal: %v)", i, got.line, got.col, want.line, want.col, got.text == want.text)
		}
	}
	if f.ta.Undo() {
		t.Error("undo past the first edit reported more")
	}
	for i := range after {
		if !f.ta.Redo() {
			t.Fatalf("redo of edit %d reported nothing to do", i)
		}
		if got := now(); got != after[i] {
			t.Fatalf("redo of edit %d left caret %d:%d, want %d:%d (text equal: %v)", i, got.line, got.col, after[i].line, after[i].col, got.text == after[i].text)
		}
	}
}
