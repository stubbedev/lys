package document

import "testing"

// The height table answers a row's top, the row at an offset and the
// total as a walk over the rows would, before and after heights change;
// an offset above the first row is the first row, one past the last the
// last, and an empty table holds nothing.
func TestTheHeightTableAnswersAsAWalkWould(t *testing.T) {
	vals := []int{5, 0, 12, 7, 1, 30, 4, 9, 9, 2, 16}
	var h heights
	h.reset(append([]int(nil), vals...))
	check := func(when string) {
		t.Helper()
		top := 0
		for i, v := range vals {
			if got := h.top(i); got != top {
				t.Errorf("%s: row %d starts at %d, want %d", when, i, got, top)
			}
			for y := top; y < top+v; y++ {
				if got := h.at(y); got != i {
					t.Errorf("%s: offset %d stands in row %d, want %d", when, y, got, i)
				}
			}
			top += v
		}
		if got := h.total(); got != top {
			t.Errorf("%s: the rows total %d, want %d", when, got, top)
		}
		if got := h.at(-10); got != 0 {
			t.Errorf("%s: an offset above the rows stands in row %d, want the first", when, got)
		}
		if got := h.at(top + 50); got != len(vals)-1 {
			t.Errorf("%s: an offset past the rows stands in row %d, want the last", when, got)
		}
	}
	check("as built")
	for i, v := range map[int]int{2: 3, 5: 0, 10: 40, 0: 1} {
		vals[i] = v
		h.set(i, v)
	}
	check("after changes")

	var empty heights
	empty.reset(nil)
	if empty.total() != 0 || empty.at(10) != 0 || empty.len() != 0 {
		t.Errorf("an empty table totals %d and puts offset 10 in row %d", empty.total(), empty.at(10))
	}
}
