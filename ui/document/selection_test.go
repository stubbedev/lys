package document

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// labelOf is row i's label, which the tests press and read bands from.
func labelOf(t *testing.T, s *shown, i int) *widget.RichLabel {
	t.Helper()
	l := s.p.layouts[i]
	if l == nil || len(l.parts) == 0 {
		t.Fatalf("row %d has no laid-out label", i)
	}
	lab, ok := l.parts[0].w.(*widget.RichLabel)
	if !ok {
		t.Fatalf("row %d's part is %T, not a label", i, l.parts[0].w)
	}
	return lab
}

// textPoint is a point near the start or the end of a label's first
// row.
func textPoint(l *widget.RichLabel, end bool) widget.Point {
	b := l.Bounds()
	if end {
		return widget.Point{X: b.X + b.W - 2, Y: b.Y + b.H/2}
	}
	return widget.Point{X: b.X + 2, Y: b.Y + b.H/2}
}

// A press on one block and a drag into another select the runes between
// them, the labels paint the range, and a copy puts it on the clipboard
// in reading order.
func TestADragAcrossBlocksSelectsAndCopiesTheRunes(t *testing.T) {
	s := show(t, []Block{
		Paragraph{Text: Inline{{Text: "alpha "}, {Text: "beta", Style: Emphasis}}},
		Paragraph{Text: Inline{{Text: "gamma "}, {Text: "delta", Style: Strong}}},
	})
	s.settle()
	first, second := labelOf(t, s, 0), labelOf(t, s, 1)
	first.PressAt(textPoint(first, false))
	first.DragMove(textPoint(second, true))
	if got, on := s.p.SelectedText(); !on || got != "alpha beta\ngamma delta" {
		t.Fatalf("the drag selected %q, %v, want both paragraphs in reading order", got, on)
	}
	if bands := first.SelectionBands(0, len([]rune(first.Text()))); len(bands) == 0 {
		t.Error("the first block paints no selection")
	}
	if bands := second.SelectionBands(0, len([]rune(second.Text()))); len(bands) == 0 {
		t.Error("the second block paints no selection")
	}
	first.DragMove(textPoint(second, false))
	if got, _ := s.p.SelectedText(); strings.Contains(got, "delta") {
		t.Errorf("a drag back selected past its end: %q", got)
	}
}

// A click without a drag moves the caret and copies nothing.
func TestAClickCopiesNothing(t *testing.T) {
	s := show(t, []Block{Paragraph{Text: text("alpha beta")}})
	s.settle()
	l := labelOf(t, s, 0)
	at := textPoint(l, false)
	l.PressAt(at)
	l.ClickAt(at)
	if got, on := s.p.SelectedText(); on || got != "" {
		t.Errorf("a plain click selected %q, %v", got, on)
	}
	if s.p.sel.anchor != s.p.sel.cursor {
		t.Error("a plain click did not leave one caret")
	}
}

// A selection dragged past the document's end stops at its last rune.
func TestASelectionPastTheEndStopsAtTheLastRune(t *testing.T) {
	s := show(t, []Block{
		Paragraph{Text: text("alpha beta")},
		Paragraph{Text: text("gamma delta")},
	})
	s.settle()
	first := labelOf(t, s, 0)
	first.PressAt(textPoint(first, false))
	first.DragMove(widget.Point{X: 100000, Y: 100000})
	if got, on := s.p.SelectedText(); !on || got != "alpha beta\ngamma delta" {
		t.Errorf("a drag past the end selected %q, %v", got, on)
	}
}

// A drag past the end of a document whose last row is far from any
// layout still stops at its last rune, reading the document's text.
func TestASelectionPastALongDocumentsEndStopsAtItsLastRune(t *testing.T) {
	s := show(t, sections(60))
	s.settle()
	first := labelOf(t, s, 0)
	first.PressAt(textPoint(first, false))
	first.DragMove(widget.Point{X: 100000, Y: 1000000})
	got, on := s.p.SelectedText()
	if !on || !strings.HasPrefix(got, "Section 1") || !strings.HasSuffix(got, "the second point") {
		t.Errorf("a drag past a long document's end selected %q, %v", got, on)
	}
}

// A press on a code block selects within a line and across lines, and
// panning the block sideways does not change what the selection covers.
func TestACodeBlockSelectsAndPansKeepTheRunes(t *testing.T) {
	s := show(t, []Block{Code{Text: "first line " + strings.Repeat("x", 200) + "\nsecond line\nthird line"}})
	s.settle()
	l := s.p.layouts[0]
	if l == nil || l.code == nil {
		t.Fatal("the code block did not lay out")
	}
	code := l.code
	b := code.Bounds()
	lineH := b.H / 3
	start := widget.Point{X: b.X + 1, Y: b.Y + lineH/2}
	oneLine := widget.Point{X: b.X + b.W + 10000, Y: b.Y + lineH/2}
	twoLines := widget.Point{X: b.X + b.W + 10000, Y: b.Y + lineH + lineH/2}

	code.PressAt(start)
	code.DragMove(oneLine)
	if got, on := code.SelectedText(); !on || got != "first line "+strings.Repeat("x", 200) {
		t.Fatalf("a drag within a line selected %q, %v", got, on)
	}
	code.DragMove(twoLines)
	if got, on := code.SelectedText(); !on || got != "first line "+strings.Repeat("x", 200)+"\nsecond line" {
		t.Fatalf("a drag across lines selected %q, %v", got, on)
	}
	before, _ := code.SelectedText()
	code.ScrollBy(3, 0)
	if code.Pan() == 0 {
		t.Fatal("the code block did not pan")
	}
	if got, _ := code.SelectedText(); got != before {
		t.Errorf("panning changed the selection to %q, want %q", got, before)
	}
}

// A selection keeps its runes while the view scrolls it out of the
// layout budget: the copy reads the document, not the laid-out rows, so
// the block need not be held.
func TestAScrolledOutSelectionStillCopies(t *testing.T) {
	s := show(t, sections(120))
	s.settle()
	first := labelOf(t, s, 0)
	first.PressAt(textPoint(first, false))
	first.DragMove(textPoint(labelOf(t, s, 1), true))
	want, on := s.p.SelectedText()
	if !on {
		t.Fatal("the drag selected nothing")
	}
	for s.v.PageDown() {
		s.settle()
	}
	if s.p.layouts[0] != nil {
		t.Fatal("the first row still holds a layout, the test needs it released")
	}
	if got, on := s.p.SelectedText(); !on || got != want {
		t.Errorf("a scrolled-out selection copies %q, %v, want %q", got, on, want)
	}
}

// A width change above the view re-estimates the rows' heights and
// drops their layouts; the selection stays on the text it covered.
func TestAHeightCorrectionKeepsTheSelectionOnTheText(t *testing.T) {
	s := show(t, sections(6))
	s.settle()
	row := 4
	l := labelOf(t, s, row)
	l.PressAt(textPoint(l, false))
	l.DragMove(textPoint(l, true))
	want, on := s.p.SelectedText()
	if !on {
		t.Fatal("the drag selected nothing")
	}
	s.v.Widget().Arrange(render.Rect{W: viewW / 2, H: viewH})
	s.settle()
	if got, on := s.p.SelectedText(); !on || got != want {
		t.Errorf("after a width change the selection copies %q, %v, want %q", got, on, want)
	}
}

// recorder is a selectable part that keeps the highlight the page last
// gave it.
type recorder struct {
	selectable
	start, end int
	on         bool
}

func (r *recorder) SetSelection(start, end int) { r.start, r.end, r.on = start, end, true }

func (r *recorder) ClearSelection() { r.on = false }

// highlights repaints the selection on rows' parts, recorded, and is
// each part's highlighted runes in reading order, "" for none.
func highlights(s *shown, rows ...int) []string {
	var recs []*recorder
	var texts []string
	for _, i := range rows {
		text := s.p.doc.rows[i].content.selectionText()
		for k, sp := range s.p.layouts[i].sel {
			r := &recorder{selectable: sp.w}
			s.p.layouts[i].sel[k].w = r
			recs = append(recs, r)
			texts = append(texts, string([]rune(text)[sp.start:sp.end]))
		}
	}
	s.p.selectionChanged()
	out := make([]string, len(recs))
	for k, r := range recs {
		if r.on {
			out[k] = string([]rune(texts[k])[r.start:r.end])
		}
	}
	return out
}

// cellOf is cell k of row i, a table's laid-out label.
func cellOf(t *testing.T, s *shown, i, k int) *widget.RichLabel {
	t.Helper()
	l := s.p.layouts[i]
	if l == nil || len(l.parts) <= k {
		t.Fatalf("row %d has no laid-out cell %d", i, k)
	}
	lab, ok := l.parts[k].w.(*widget.RichLabel)
	if !ok {
		t.Fatalf("row %d's cell %d is %T, not a label", i, k, l.parts[k].w)
	}
	return lab
}

// A drag across a table copies its rows a line each, their cells parted
// by a tab; a drag within one cell copies that cell alone, no tab.
func TestATableCopiesItsCellsTabSeparated(t *testing.T) {
	s := show(t, []Block{Table{
		Align:  []Align{AlignStart, AlignEnd},
		Header: []Inline{text("name"), text("size")},
		Rows:   [][]Inline{{text("alpha"), text("12")}},
	}})
	s.settle()
	name, size := cellOf(t, s, 0, 0), cellOf(t, s, 1, 1)
	name.PressAt(textPoint(name, false))
	name.DragMove(textPoint(size, true))
	if got, on := s.p.SelectedText(); !on || got != "name\tsize\nalpha\t12" {
		t.Errorf("a drag across the table selected %q, %v", got, on)
	}
	if got := highlights(s, 0, 1); !slices.Equal(got, []string{"name", "size", "alpha", "12"}) {
		t.Errorf("a drag across the table highlights %q, want every cell whole", got)
	}

	s.p.sel = selection{anchor: position{row: 1, rune: 1}, cursor: position{row: 1, rune: 4}, on: true}
	if got, on := s.p.SelectedText(); !on || got != "lph" {
		t.Errorf("a selection within a cell selected %q, %v, want that cell's runes alone", got, on)
	}
	if got := highlights(s, 0, 1); !slices.Equal(got, []string{"", "", "lph", ""}) {
		t.Errorf("a selection within a cell highlights %q, want that cell's runes alone", got)
	}
	s.p.sel = selection{anchor: position{row: 1, rune: 6}, cursor: position{row: 1, rune: 8}, on: true}
	if got := highlights(s, 0, 1); !slices.Equal(got, []string{"", "", "", "12"}) {
		t.Errorf("a selection in the second cell highlights %q, want it past the tab", got)
	}
}

// A rule and a picture with its pixels add no text to a copy across
// them; a picture without its pixels copies its description.
func TestOnlyTextAPageShowsCopies(t *testing.T) {
	s := show(t, []Block{
		para("alpha"),
		Rule{},
		Picture{Text: text("a picture"), Image: picture(40, 10), Size: image.Pt(40, 10)},
		Picture{Text: text("a lost picture"), Size: image.Pt(40, 10)},
		para("omega"),
	})
	s.settle()
	first, last := labelOf(t, s, 0), labelOf(t, s, 4)
	first.PressAt(textPoint(first, false))
	first.DragMove(textPoint(last, true))
	if got, on := s.p.SelectedText(); !on || got != "alpha\na lost picture\nomega" {
		t.Errorf("a drag across a rule and pictures selected %q, %v", got, on)
	}
	if got := highlights(s, 0, 1, 2, 3, 4); !slices.Equal(got, []string{"alpha", "a lost picture", "omega"}) {
		t.Errorf("a drag across a rule and pictures highlights %q, want the text rows and the lost description", got)
	}
}
