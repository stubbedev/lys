package settings

import (
	"testing"

	"github.com/stubbedev/lys/ui/widget"
)

// A list's first row offered to move up and its last to move down,
// arrows that did nothing, while the other reorderable lists dim them.
// Each row's arrows are enabled only toward a row to swap with, and the
// former last row's down arrow comes on once a row is added after it.
func TestAListsArrowsMoveOnlyWhereThereIsARow(t *testing.T) {
	stored := any([]any{"a", "b", "c"})
	s := memoryPlace(&stored, nil)
	c := newListEditor(testKit(t, ""), slotOf[[]string](s), stringListSpec())
	want := [][2]bool{{false, true}, {true, true}, {true, false}}
	for i, l := range c.items {
		if got := [2]bool{widget.IsEnabled(l.up), widget.IsEnabled(l.down)}; got != want[i] {
			t.Errorf("row %d's arrows are enabled %v, want %v", i, got, want[i])
		}
	}
	c.end.add.OnClick()
	if len(c.items) != 4 || !widget.IsEnabled(c.items[2].down) || widget.IsEnabled(c.items[3].down) {
		t.Errorf("after an add the former last row moves down %v, the new last %v", widget.IsEnabled(c.items[2].down), widget.IsEnabled(c.items[3].down))
	}
}
