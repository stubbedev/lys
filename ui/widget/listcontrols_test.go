package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
)

// controlRow is a row with a button, which writes down when the pointer is on it.
type controlRow struct {
	*Box
	button *Button
	heard  []bool
}

func (r *controlRow) RowHovered(on bool) { r.heard = append(r.heard, on) }

func newControlRow(clicked func()) *controlRow {
	r := &controlRow{Box: NewBox(Row, 0, 0), button: NewButton(newStub(20, 20), 0, 0)}
	r.button.OnClick = clicked
	r.Append(newStub(20, 20), true)
	r.Append(r.button, false)
	return r
}

func TestAControlInARowTakesItsClickOnlyWhereRowsHaveControls(t *testing.T) {
	for _, on := range []bool{true, false} {
		clicked := 0
		rows := []*controlRow{newControlRow(func() {}), newControlRow(func() { clicked++ })}
		l := NewList[Widget](staticRows{rows[0], rows[1]}, 0)
		l.SetSelectionMode(SelectionBrowse)
		l.SetRowControls(on)
		host := NewBox(Column, 0, 0)
		host.Append(l, true)
		frame(t, host, 200, 200)
		l.Select(0)
		b := rows[1].button.Bounds()
		at := Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
		r := &Router{Root: host}
		r.Move(at)
		r.Press(evdev.BTNLeft, at, 0, 0)
		r.Release(evdev.BTNLeft, at, 0)
		if (clicked == 1) != on || (l.Selected() == 0) != on {
			t.Errorf("with row controls %t the button was clicked %d times and row %d is selected", on, clicked, l.Selected())
		}
	}
}

func TestARowHearsThePointerOnItAndOnItsControls(t *testing.T) {
	rows := []*controlRow{newControlRow(func() {}), newControlRow(func() {})}
	l := NewList[Widget](staticRows{rows[0], rows[1]}, 0)
	l.SetRowControls(true)
	host := NewBox(Column, 0, 0)
	host.Append(l, true)
	frame(t, host, 200, 200)
	r := &Router{Root: host}
	row, button := rows[0].Bounds(), rows[0].button.Bounds()
	r.Move(Point{X: row.X + 2, Y: row.Y + row.H/2})
	r.Move(Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
	if !slices.Equal(rows[0].heard, []bool{true}) || len(rows[1].heard) != 0 {
		t.Fatalf("from the row to its button it heard %v, the other %v", rows[0].heard, rows[1].heard)
	}
	next := rows[1].Bounds()
	r.Move(Point{X: next.X + 2, Y: next.Y + next.H/2})
	if !slices.Equal(rows[0].heard, []bool{true, false}) || !slices.Equal(rows[1].heard, []bool{true}) {
		t.Errorf("on the next row it heard %v, the other %v", rows[0].heard, rows[1].heard)
	}
}

func TestRevealRowScrollsARowIntoViewAndLeavesOneInView(t *testing.T) {
	rows := make(staticRows, 20)
	for i := range rows {
		rows[i] = newStub(20, 20)
	}
	l := NewList[Widget](rows, 0)
	host := NewBox(Column, 0, 0)
	host.Append(l, true)
	frame(t, host, 100, 100)
	l.RevealRow(1)
	if at := l.AxisRange(Column).Offset; at != 0 {
		t.Errorf("a row in view scrolled the list to %d", at)
	}
	l.RevealRow(19)
	if at := l.AxisRange(Column).Offset; at != 300 {
		t.Errorf("the last of 20 rows scrolled the list to %d, want its end", at)
	}
}
