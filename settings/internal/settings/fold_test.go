package settings

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

func layOutAt(w widget.Widget, width int) {
	for range 2 {
		size := widget.SizeWithinAsChild(w, widget.Size{W: width, H: 4000})
		widget.ArrangeAsChild(w, render.Rect{W: width, H: size.H})
	}
}

// layOutCards lays a card list out, building the cards the layout
// reaches.
func layOutCards(c *cardList) { layOutAt(c.widget(), 900) }

// cardListFor is the card list fieldControl builds for spec, laid out
// so its cards stand as a shown page's do.
func cardListFor(t *testing.T, k *kit, be backend, spec rowSpec) *cardList {
	t.Helper()
	switch c := fieldControl(k, be, spec).(type) {
	case *cardList:
		layOutCards(c)
		return c
	case *shortcutTable:
		layOutCards(c.main)
		return c.main
	default:
		t.Fatalf("%q is not edited as cards", spec.path)
		return nil
	}
}

// cardOf is the card at i of c, laid out again so a card its list gained
// after the last layout stands as a shown page's would, and failed rather
// than panicked at where the list is shorter than the caller expects: a
// panic in a test takes every remaining test of its shard with it.
func cardListCard(t *testing.T, c *cardList, i int) *card {
	t.Helper()
	layOutCards(c)
	if len(c.cards) <= i {
		t.Fatalf("the list holds %d cards, so there is none at %d", len(c.cards), i)
	}
	return c.cards[i]
}

func TestAReflowStandsItsPartsSideBySideWhereTheyFit(t *testing.T) {
	a, b := widget.NewSpacer(100, 20), widget.NewSpacer(150, 30)
	f := newReflow(10).add(a, false, widget.AlignCenter).add(b, true, widget.AlignCenter)
	if got := f.Measure(widget.Row, widget.Unknown); got != (widget.Sizes{Min: 150, Nat: 260}) {
		t.Fatalf("the reflow asks %+v across, want its widest part's minimum and both side by side", got)
	}
	layOutAt(f, 300)
	if ab, bb := a.Bounds(), b.Bounds(); ab != (render.Rect{Y: 5, W: 100, H: 20}) || bb != (render.Rect{X: 110, W: 190, H: 30}) {
		t.Errorf("side by side the parts are at %v and %v", ab, bb)
	}
	layOutAt(f, 260)
	if ab, bb := a.Bounds(), b.Bounds(); ab != (render.Rect{Y: 5, W: 100, H: 20}) || bb != (render.Rect{X: 110, W: 150, H: 30}) {
		t.Errorf("at their minimums side by side the parts are at %v and %v", ab, bb)
	}
}

func TestAReflowStacksItsPartsWhereTheyDoNotFit(t *testing.T) {
	a, b := widget.NewSpacer(100, 20), widget.NewSpacer(150, 30)
	f := newReflow(10).add(a, false, widget.AlignCenter).add(b, true, widget.AlignCenter)
	layOutAt(f, 200)
	if ab, bb := a.Bounds(), b.Bounds(); ab != (render.Rect{W: 100, H: 20}) || bb != (render.Rect{Y: 30, W: 200, H: 30}) {
		t.Errorf("stacked the parts are at %v and %v, want the first at its width and the one taking the spare across the line under it", ab, bb)
	}
	if h := f.Bounds().H; h != 60 {
		t.Errorf("stacked the reflow is %dpx tall, want both parts and the gap", h)
	}
	layOutAt(f, 400)
	if ab, bb := a.Bounds(), b.Bounds(); ab != (render.Rect{Y: 5, W: 100, H: 20}) || bb != (render.Rect{X: 110, W: 290, H: 30}) {
		t.Errorf("widened again the parts are at %v and %v, want them side by side", ab, bb)
	}
}

func TestAnEvenReflowAsksForItsWidestPartEachSideBySide(t *testing.T) {
	f := newReflow(10).add(widget.NewSpacer(100, 20), true, widget.AlignFill).add(widget.NewSpacer(40, 20), true, widget.AlignFill)
	f.setEven()
	if got := f.Measure(widget.Row, widget.Unknown); got != (widget.Sizes{Min: 100, Nat: 210}) {
		t.Errorf("the even reflow asks %+v across, want one part's minimum and two widest parts side by side", got)
	}
}

func foldTableOf(k *kit) (*foldTable, [][]*widget.Spacer, []*widget.Label) {
	var made []*widget.Label
	t := newFoldTable(2, func(c int) aligned {
		l := k.label([]string{"A", "B"}[c])
		made = append(made, l)
		return l
	}, foldGaps{column: 10, row: 10}, headsBeside)
	cells := [][]*widget.Spacer{{widget.NewSpacer(120, 20), widget.NewSpacer(100, 20)}, {widget.NewSpacer(120, 20), nil}}
	for _, row := range cells {
		cs := make([]aligned, 2)
		for c, cell := range row {
			if cell != nil {
				cs[c] = cell
			}
		}
		t.addRow(widget.NewSpacer(60, 20), cs)
	}
	return t, cells, made[2:]
}

func TestAFoldTableStandsWhereItsColumnsFitBesideTheHeadings(t *testing.T) {
	k := testKit(t, "")
	ft, cells, captions := foldTableOf(k)
	layOutAt(ft, 300)
	if ft.folded {
		t.Fatal("the table folded with room for its columns")
	}
	if a, b := cells[0][0].Bounds(), cells[1][0].Bounds(); a.X != b.X || a.Y == b.Y {
		t.Errorf("the first column's cells are at %v and %v, want one under the other", a, b)
	}
	if a, b := cells[0][0].Bounds(), cells[0][1].Bounds(); a.Y != b.Y || b.X != a.X+a.W+10 {
		t.Errorf("a row's cells are at %v and %v, want side by side", a, b)
	}
	if end := cells[0][1].Bounds(); end.X+end.W != 300 {
		t.Errorf("the last column ends at %d, want the table's end", end.X+end.W)
	}
	for _, c := range captions {
		if shown(c) {
			t.Errorf("standing, the caption %q shows", c.Text())
		}
	}
}

func TestAFoldTableFoldsItsRowsWhereItsColumnsDoNotFit(t *testing.T) {
	k := testKit(t, "")
	ft, cells, captions := foldTableOf(k)
	standing := ft.Measure(widget.Row, widget.Unknown)
	layOutAt(ft, 200)
	if !ft.folded {
		t.Fatal("the table stood in less than its columns need")
	}
	if folded := ft.Measure(widget.Row, widget.Unknown); folded.Min >= standing.Nat || folded.Min > 200 {
		t.Errorf("folded the table asks %+v across, standing %+v", folded, standing)
	}
	if ft.header.Visible() {
		t.Error("the folded table shows its column headings over the rows")
	}
	for i, c := range []*widget.Label{captions[0], captions[1], captions[2]} {
		if !shown(c) {
			t.Errorf("folded, caption %d is hidden beside its cell", i)
		}
	}
	if shown(captions[3]) {
		t.Error("folded, the caption of the row's missing cell shows")
	}
	for _, row := range cells {
		for _, c := range row {
			if c == nil {
				continue
			}
			if b := c.Bounds(); b.X+b.W > 200 {
				t.Errorf("folded, a cell at %v reaches past the table's 200px", b)
			}
		}
	}
	if a, b := cells[0][0].Bounds(), cells[0][1].Bounds(); b.Y <= a.Y {
		t.Errorf("folded in 200px the row's cells %v and %v share a line", a, b)
	}
	layOutAt(ft, 300)
	if ft.folded || !ft.header.Visible() || shown(captions[0]) {
		t.Error("widened again the table stays folded")
	}
}

func TestSegmentsTooWideForTheirRoomShowTheirDropdown(t *testing.T) {
	k := testKit(t, "")
	p := newChoicePick(k, []string{"Background", "Bottom", "Top", "Overlay"}, 2)
	wide := p.segments.Measure(widget.Row, widget.Unknown).Min
	if got := p.Measure(widget.Row, widget.Unknown); got.Nat != wide || got.Min >= wide {
		t.Fatalf("the pick asks %+v across, want the segments' width and less where they do not fit", got)
	}
	layOutAt(p, wide)
	if !shown(p.segments) || shown(p.drop) {
		t.Fatal("segments with room for them show the dropdown")
	}
	layOutAt(p, wide-1)
	if shown(p.segments) || !shown(p.drop) {
		t.Fatal("segments without room for them stay")
	}
	if b := p.drop.Bounds(); b.X+b.W > wide-1 {
		t.Errorf("the dropdown in their place reaches %d, past the %dpx given", b.X+b.W, wide-1)
	}
	var heard []int
	p.OnSelect = func(i int) { heard = append(heard, i) }
	p.drop.SetSelected(1)
	if p.Selected() != 1 || p.segments.Active() != 1 || len(heard) != 1 || heard[0] != 1 {
		t.Errorf("a pick in the dropdown selects %d, segments %d, heard %v", p.Selected(), p.segments.Active(), heard)
	}
	layOutAt(p, wide)
	if !shown(p.segments) || p.segments.Active() != 1 {
		t.Error("widened again the segments do not show the pick made in the dropdown")
	}
}

func TestALongPlaceholderChipWrapsInsteadOfWideningItsRow(t *testing.T) {
	k := testKit(t, "")
	b := &formatParts{k: k}
	chip := b.tokenChip("Current keybind mode name (default when none is active)")
	s := chip.Measure(widget.Row, widget.Unknown)
	if s.Min*3 > s.Nat {
		t.Errorf("the chip asks %+v across, want its longest word rather than its whole text", s)
	}
	if chip.Text() != "Current keybind mode name (default when none is active)" {
		t.Errorf("the chip reads %q", chip.Text())
	}
}

// A stacked table (lys-wm's animations) set each row's head 16px over
// its cells, the gap between columns, and 8px under the row above, so a
// name read as the row above's. A stacked head stands over its cells as
// a caption over its tile, nearer them than the row above.
func TestAStackedTablesHeadStandsNearerItsCellsThanTheRowAbove(t *testing.T) {
	heads := []*widget.Spacer{widget.NewSpacer(60, 20), widget.NewSpacer(60, 20)}
	cells := []*widget.Spacer{widget.NewSpacer(120, 20), widget.NewSpacer(120, 20)}
	ft := newFoldTable(1, func(int) aligned { return widget.NewSpacer(40, 10) }, foldGaps{column: 2 * choiceCardGap, row: choiceCardGap}, headsAbove)
	for i := range heads {
		ft.addRow(heads[i], []aligned{cells[i]})
	}
	layOutAt(ft, 300)
	own := heads[1].Bounds().Y - (cells[0].Bounds().Y + cells[0].Bounds().H)
	for i := range heads {
		if gap := cells[i].Bounds().Y - (heads[i].Bounds().Y + heads[i].Bounds().H); gap != choiceCardGap/2 {
			t.Errorf("row %d's head stands %dpx over its cells, want a caption's %dpx", i, gap, choiceCardGap/2)
		}
	}
	if gap := cells[1].Bounds().Y - (heads[1].Bounds().Y + heads[1].Bounds().H); gap >= own {
		t.Errorf("the second head stands %dpx over its cells and %dpx under the row above", gap, own)
	}
}
