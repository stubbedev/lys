package widget

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// stateHighlighter styles each line's first rune as a keyword and
// carries the line's number as its state, counting its calls and
// keeping the state each line was handed.
type stateHighlighter struct {
	calls  *int
	handed map[string]int
}

func (h stateHighlighter) Highlight(line []rune, state int) ([]TextSpan, int) {
	*h.calls++
	if h.handed != nil {
		h.handed[string(line)] = state
	}
	if len(line) == 0 {
		return nil, state + 1
	}
	return []TextSpan{{Start: 0, End: 1, Class: "def:keyword"}}, state + 1
}

// numbered is n lines, each its own number.
func numbered(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("line ")
		b.WriteString(strings.Repeat("x", i%7))
		b.WriteString(" ")
		b.WriteString(string(rune('a' + i%26)))
		b.WriteString(itoa(i))
		b.WriteString("\n")
	}
	return b.String()
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var d []byte
	for ; i > 0; i /= 10 {
		d = append([]byte{byte('0' + i%10)}, d...)
	}
	return string(d)
}

// A tab advances to the next stop of four columns, counted from the
// line's start: after two characters it lands on column four, after
// four on eight, alone on four.
func TestATabAdvancesToTheNextStop(t *testing.T) {
	for _, c := range []struct {
		line string
		at   int
	}{{"ab\tc", 4}, {"abcd\te", 8}, {"\tx", 4}, {"a\t\tb", 8}} {
		rs := ExpandTabs([]rune("ignored"), c.line, CodeTabWidth)[len("ignored"):]
		if got := strings.IndexRune(string(rs), rune(c.line[len(c.line)-1])); got != c.at {
			t.Errorf("%q expands to %q, its last character at column %d, want %d", c.line, string(rs), got, c.at)
		}
	}
}

// Code text reads as its lines: a newline ending it ends its last line,
// no text is one empty line, a carriage return ending a line goes, and
// its columns are its widest line's with tabs expanded.
func TestCodeTextReadsAsLines(t *testing.T) {
	for _, c := range []struct {
		text           string
		lines, columns int
	}{{"", 1, 0}, {"a", 1, 1}, {"a\n", 1, 1}, {"a\n\nbcd\r\n", 3, 3}, {"\tx\nab", 2, 5}} {
		ct := NewCodeText(c.text, nil)
		if ct.Lines() != c.lines || ct.Columns() != c.columns {
			t.Errorf("%q reads as %d lines %d columns wide, want %d and %d", c.text, ct.Lines(), ct.Columns(), c.lines, c.columns)
		}
	}
	if got := string(NewCodeText("a\nb\r\n", nil).appendLine(nil, 1)); got != "b" {
		t.Errorf("a line ending CRLF reads as %q", got)
	}
}

// A point maps to its rune in the text as shown, line by line, and a
// selection reads back those runes however far the block pans.
func TestAPointMapsToItsRuneAndSelectionKeepsItAcrossAPan(t *testing.T) {
	text := NewCodeText("alpha\nbeta\ngamma", nil)
	c := NewCodeLines(TextFace{Font: testFace(t), Px: 14}, text)
	lineH := c.lineHeight()
	c.Arrange(render.Rect{W: 400, H: 3 * lineH})
	if got := c.RuneAt(Point{X: 1, Y: lineH / 2}); got != 0 {
		t.Errorf("the first line's start maps to rune %d, want 0", got)
	}
	if got := c.RuneAt(Point{X: 1, Y: lineH + lineH/2}); got != 6 {
		t.Errorf("the second line's start maps to rune %d, want 6", got)
	}
	if got := c.RuneAt(Point{X: 10000, Y: 2*lineH + lineH/2}); got != len([]rune(text.DisplayText())) {
		t.Errorf("past the third line's end maps to rune %d, want %d", got, len([]rune(text.DisplayText())))
	}
	c.SetSelection(6, 10)
	if got, on := c.SelectedText(); !on || got != "beta" {
		t.Fatalf("the selection reads %q, %v, want beta", got, on)
	}
	c.ScrollBy(2, 0)
	if got, on := c.SelectedText(); !on || got != "beta" {
		t.Errorf("after a pan the selection reads %q, %v", got, on)
	}
	c.ClearSelection()
	if _, on := c.SelectedText(); on {
		t.Error("a cleared selection reads text")
	}
}

// codeOn is a block of text at 14 px, laid out from y on a canvas of
// w by h: the lines a paint there reaches.
func codeOn(t *testing.T, text *CodeText, y, w, h int) *CodeLines {
	t.Helper()
	c := NewCodeLines(TextFace{Font: testFace(t), Px: 14}, text)
	height := c.Measure(Column, w).Nat
	c.Arrange(render.Rect{Y: -y, W: w, H: height})
	c.Paint(render.New(make([]byte, render.Stride(w)*h), render.Stride(w), w, h))
	return c
}

// A block shapes only the lines a paint reaches, as many for 2,000 lines
// as for 200; its height is every line's, known without shaping one.
func TestABlockShapesOnlyTheLinesShown(t *testing.T) {
	var calls int
	short := codeOn(t, NewCodeText(numbered(200), stateHighlighter{calls: &calls}), 0, 400, 300)
	long := codeOn(t, NewCodeText(numbered(2000), stateHighlighter{calls: &calls}), 0, 400, 300)
	shown := 300/short.lineHeight() + 2
	if short.Shaped() != long.Shaped() || long.Shaped() == 0 || long.Shaped() > shown {
		t.Errorf("200 lines shaped %d and 2,000 shaped %d, want as many, at most the %d shown", short.Shaped(), long.Shaped(), shown)
	}
	if h, line := long.Measure(Column, 400).Nat, long.lineHeight(); h != 2000*line {
		t.Errorf("2,000 lines measure %d px tall, want %d", h, 2000*line)
	}
	empty := NewCodeLines(TextFace{Font: testFace(t), Px: 14}, NewCodeText("", nil))
	if h := empty.Measure(Column, 400).Nat; h != empty.lineHeight() || h == 0 {
		t.Errorf("an empty block measures %d px, want one line's %d", h, empty.lineHeight())
	}
}

// Painting line 1,500 hands the highlighter the state the 1,499 lines
// before it end in, running it over fewer than codeStateEvery of them:
// the state kept along the text, not a lexing from the top. Painting
// the lines after it runs the highlighter once a line.
func TestHighlightingFarDownResumesFromAKeptState(t *testing.T) {
	var built int
	text := NewCodeText(numbered(2000), stateHighlighter{calls: &built})
	if built != 2000 {
		t.Fatalf("reading 2,000 lines ran the highlighter %d times, want once a line", built)
	}
	var calls int
	handed := map[string]int{}
	text.hl = stateHighlighter{calls: &calls, handed: handed}
	c := NewCodeLines(TextFace{Font: testFace(t), Px: 14}, text)
	line := c.lineHeight()
	c.Arrange(render.Rect{Y: -1500 * line, W: 400, H: 2000 * line})
	c.Paint(render.New(make([]byte, render.Stride(400)*line), render.Stride(400), 400, line))
	if c.Lexed() >= codeStateEvery+2 {
		t.Errorf("painting line 1,500 ran the highlighter %d times, want fewer than %d", c.Lexed(), codeStateEvery+2)
	}
	if got := handed[string(text.appendLine(nil, 1500))]; got != 1500 {
		t.Errorf("line 1,500 was highlighted from state %d, want 1500", got)
	}
	before := c.Lexed()
	c.Arrange(render.Rect{Y: -1501 * line, W: 400, H: 2000 * line})
	c.Paint(render.New(make([]byte, render.Stride(400)*line), render.Stride(400), 400, line))
	if c.Lexed()-before > 2 {
		t.Errorf("painting the next line ran the highlighter %d more times", c.Lexed()-before)
	}
}

// A line wider than the block does not widen it: the block asks for no
// width and pans sideways under a horizontal wheel, within its widest
// line; a vertical wheel over it scrolls what holds it.
func TestAWideLinePansAndTheWheelScrollsTheHolder(t *testing.T) {
	c := NewCodeLines(TextFace{Font: testFace(t), Px: 14}, NewCodeText(strings.Repeat("x", 10_000)+"\n"+numbered(100), nil))
	if w := c.Measure(Row, Unknown).Nat; w != 0 {
		t.Errorf("a 10,000-column line asks for %d px", w)
	}
	column := NewBox(Column, 0, 0)
	column.Append(c, false)
	s := NewScroll(column)
	s.VerticalOnly = true
	s.Arrange(render.Rect{W: 300, H: 200})
	c.ScrollBy(2, 0)
	if c.Pan() != 2*codePanStep {
		t.Errorf("two steps of a horizontal wheel pan %d px, want %d", c.Pan(), 2*codePanStep)
	}
	if _, y := s.Offset(); y != 0 {
		t.Errorf("a horizontal wheel scrolled the holder to %d", y)
	}
	c.ScrollBy(0, 1)
	s.Arrange(render.Rect{W: 300, H: 200})
	if _, y := s.Offset(); y == 0 || c.Pan() != 2*codePanStep {
		t.Errorf("a vertical wheel over the block left the holder at %d and the pan at %d", y, c.Pan())
	}
	c.ScrollBy(1_000_000, 0)
	if c.Pan() != c.panMax() || c.panMax() <= 0 {
		t.Errorf("panning past the widest line stops at %d, want its end %d", c.Pan(), c.panMax())
	}
	narrow := NewCodeLines(TextFace{Font: testFace(t), Px: 14}, NewCodeText("short", nil))
	narrow.Arrange(render.Rect{W: 300, H: 40})
	if narrow.ScrollBy(3, 0); narrow.Pan() != 0 {
		t.Errorf("a block no wider than its lines pans to %d", narrow.Pan())
	}
}

func TestASelectedBlockFillsAndInksAsTheSelectionStyleNames(t *testing.T) {
	const w = 200
	text := NewCodeText("alpha\nbeta\ngamma", nil)
	paint := func() (*CodeLines, []byte) {
		c := NewCodeLines(TextFace{Font: testFace(t), Px: 14}, text)
		c.Arrange(render.Rect{W: w, H: 3 * c.lineHeight()})
		c.SetSelection(6, 10)
		buf := make([]byte, render.Stride(w)*3*c.lineHeight())
		c.Paint(render.New(buf, render.Stride(w), w, 3*c.lineHeight()))
		return c, buf
	}
	at := func(buf []byte, x, y int) render.Color { return render.ColorFromBytes(buf[y*render.Stride(w)+x*4:]) }
	inked := func(c *CodeLines, buf []byte, line int, ink render.Color) int {
		n := 0
		for y := line * c.lineHeight(); y < (line+1)*c.lineHeight(); y++ {
			for x := range w {
				if at(buf, x, y) == ink {
					n++
				}
			}
		}
		return n
	}
	c, buf := paint()
	fill, ink := c.sel.Colors()
	if a := Current().Accent; fill != render.RGBA(a.R(), a.G(), a.B(), selectionAlpha) || ink != 0 {
		t.Fatalf("unstyled, the selection fills %08x and inks %08x, want the accent at %d and none", fill, ink, selectionAlpha)
	}
	if got := at(buf, 1, c.lineHeight()); got != fill {
		t.Errorf("unstyled, the selected line's ground reads %08x, want the fill %08x", got, fill)
	}
	t.Cleanup(func() { LoadStylesheet("") })
	LoadStylesheet(`selection { background-color: #00ff00; color: #ff0000; }`)
	c, buf = paint()
	red := render.RGB(0xff, 0, 0)
	if got := at(buf, 1, c.lineHeight()); got != render.RGB(0, 0xff, 0) {
		t.Errorf("styled, the selected line's ground reads %08x, want the stylesheet's green", got)
	}
	if n := inked(c, buf, 1, red); n == 0 {
		t.Error("styled, no glyph of the selected line takes the stylesheet's red ink")
	}
	if n := inked(c, buf, 0, red); n != 0 {
		t.Errorf("styled, %d pixels of an unselected line take the selection's ink", n)
	}
}
