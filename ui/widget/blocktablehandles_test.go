package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const letters = "| a | b |\n|---|--:|\n| c | d |\n| e | f |\n"

// atCell puts the pointer on the cell of the first table at row and column.
func atCell(e *BlockEditor, r *Router, row, column int) *tableHandles {
	t := e.places[0].row.body.(*tableBody)
	r.Move(middle(t.cells[row*t.columns+column].box.Bounds()))
	return &e.handles.cells
}

func TestTheHandlesOfATableMoveRowsAndColumns(t *testing.T) {
	for _, tc := range []struct {
		name            string
		which           blockHandle
		row, column     int
		toRow, toColumn int
		want            string
	}{
		{"a row down", rowHandle, 1, 0, 2, 0, "a\tb\ne\tf\nc\td"},
		{"the header down", rowHandle, 0, 0, 1, 0, "c\td\na\tb\ne\tf"},
		{"a column", columnHandle, 0, 0, 0, 1, "b\ta\nd\tc\nf\te"},
		{"a row to where it is", rowHandle, 1, 0, 1, 1, "a\tb\nc\td\ne\tf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, r, _ := handled(t, letters)
			h := atCell(e, r, tc.row, tc.column)
			from := middle(h.rect(tc.which))
			r.Move(from)
			r.Press(evdev.BTNLeft, from, 0, NoInputTime)
			to := middle(h.table.cells[tc.toRow*2+tc.toColumn].box.Bounds())
			r.Move(to)
			if !h.dragging {
				t.Fatal("nothing is dragged")
			}
			r.Release(evdev.BTNLeft, to, NoInputTime)
			if got := e.Document().Block(0).Text(); got != tc.want {
				t.Errorf("the table is %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAColumnTakesItsAlignmentAlong(t *testing.T) {
	d, _, _ := richtext.ReadMarkdown(letters).MoveColumn(richtext.Pos{Offset: 2}, 0)
	if got := d.Block(0).Columns; got[0] != richtext.AlignRight || got[1] != richtext.AlignNone {
		t.Errorf("the columns are aligned %v", got)
	}
}

func TestAPressOnATablesHandleOpensItsMenu(t *testing.T) {
	e, r, h := handled(t, letters)
	cells := atCell(e, r, 0, 1)
	at := middle(cells.rect(columnHandle))
	r.Move(at)
	r.Press(evdev.BTNLeft, at, 0, NoInputTime)
	r.Release(evdev.BTNLeft, at, NoInputTime)
	if len(h.menus) != 1 {
		t.Fatalf("%d menus open", len(h.menus))
	}
	for _, it := range h.menus[0] {
		if want := it.Label == BlockWordColumnRight.String(); it.Disabled != want {
			t.Errorf("%q is disabled: %v", it.Label, it.Disabled)
		}
	}
}

func TestATableThatIsOnlyReadHasNoHandles(t *testing.T) {
	e, r, _ := handled(t, letters)
	e.SetReadOnly(true)
	if h := atCell(e, r, 0, 0); h.table != nil {
		t.Error("it has handles")
	}
}
