package listrows

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ui/widget"
)

type row struct{ id, count int }

func keysOf(rows []row) []int {
	out := make([]int, len(rows))
	for i, r := range rows {
		out[i] = r.id
	}
	return out
}

func TestRowsThatStayKeepTheSelection(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	version := func() []row {
		var out []row
		for id := range 40 {
			if r.IntN(3) > 0 {
				out = append(out, row{id: id + 1, count: r.IntN(3)})
			}
		}
		return out
	}
	rows, list := New(keysOf, func(int, row) widget.Widget { return widget.NewSpacer(1, 1) })
	list.SetSelectionMode(widget.SelectionBrowse)
	rows.Become(version())
	for range 300 {
		list.Select(r.IntN(len(rows.All())))
		was, _ := rows.Selected()
		now := version()
		rows.Become(now)
		if !slices.Equal(rows.All(), now) || (model[row, int]{rows: rows}).Len() != len(now) {
			t.Fatalf("the list holds %v, want %v", rows.All(), now)
		}
		selected, any := rows.Selected()
		if stays := slices.Contains(keysOf(now), was.id); stays != any || stays && selected.id != was.id {
			t.Fatalf("row %d, still there: %v, was selected and now %d is (%v)", was.id, stays, selected.id, any)
		}
	}
	rows.Reset(nil)
	if _, any := rows.Selected(); any || len(rows.All()) != 0 {
		t.Error("rows are left after a reset")
	}
	if _, there := rows.At(-1); there {
		t.Error("there is a row before the first")
	}
}
