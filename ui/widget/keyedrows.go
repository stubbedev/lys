package widget

import (
	"reflect"
	"slices"
)

// KeyedRows are the rows of a list that a caller gives anew whenever they
// may have changed: Become has the list show them at the least cost. A row
// keeps its key from one time to the next, and with it its widget, its
// selection and its place in view; one that differs is made again, and rows
// equal to the last cost nothing.
//
// A row is a value: it is compared with the one of its key before it, so a
// row that changed behind a pointer the caller kept is not seen to.
type KeyedRows[R any, K comparable] struct {
	list keyedList
	keys func(rows []R) []K
	rows []R
}

// keyedList is a list that rows by key fill.
type keyedList interface {
	Selected() int
	// follow has the list hold the rows there are now, what was row i being
	// row to[i], or gone where that is -1; stale reports the rows, by the
	// index they had, whose widgets no longer show them.
	follow(to []int, stale func(was int) bool)
	// Reset has the list hold the rows there are now, all of them new.
	Reset()
}

// KeyedBy keys each row by itself.
func KeyedBy[R any, K comparable](key func(r R) K) func(rows []R) []K {
	return func(rows []R) []K {
		out := make([]K, len(rows))
		for i, r := range rows {
			out[i] = key(r)
		}
		return out
	}
}

// keyedModel is the ListModel over rows by key.
type keyedModel[R any, K comparable] struct {
	rows *KeyedRows[R, K]
	row  func(r R) Widget
}

func (m keyedModel[R, K]) Len() int { return len(m.rows.rows) }

func (m keyedModel[R, K]) Row(i int) Widget { return m.row(m.rows.rows[i]) }

// NewKeyedList is a list of no rows yet, and the rows that fill it: keys are
// those of rows, one each and no two alike, and row shows one. What row
// shows follows from the row alone, as it is asked for again only for one
// that changed. A zero rowHeight takes the first row's, as NewList does.
func NewKeyedList[R any, K comparable](keys func(rows []R) []K, row func(r R) Widget, rowHeight int) (*KeyedRows[R, K], *List) {
	k := &KeyedRows[R, K]{keys: keys}
	l := NewList(keyedModel[R, K]{rows: k, row: row}, rowHeight)
	k.list = l
	return k, l
}

// NewKeyedGrid is NewKeyedList for a grid of cells at least cellWidth by
// cellHeight pixels, as NewGridView has them.
func NewKeyedGrid[R any, K comparable](keys func(rows []R) []K, cell func(r R) Widget, cellWidth, cellHeight int) (*KeyedRows[R, K], *GridView) {
	k := &KeyedRows[R, K]{keys: keys}
	g := NewGridView(keyedModel[R, K]{rows: k, row: cell}, cellWidth, cellHeight)
	k.list = &g.List
	return k, g
}

// keyedBox fills a ListBox with rows by key.
type keyedBox[R any, K comparable] struct {
	*ListBox
	rows *KeyedRows[R, K]
	row  func(r R) *ListBoxRow
}

func (b keyedBox[R, K]) follow(to []int, stale func(was int) bool) {
	b.ListBox.follow(to, stale, len(b.rows.rows), func(i int) *ListBoxRow { return b.row(b.rows.rows[i]) })
}

func (b keyedBox[R, K]) Reset() {
	b.follow(slices.Repeat([]int{-1}, b.Len()), func(int) bool { return false })
}

// NewKeyedListBox is NewKeyedList for a ListBox, whose rows row makes with
// NewListBoxRow. They are the list's only ones: it is given none besides.
func NewKeyedListBox[R any, K comparable](keys func(rows []R) []K, row func(r R) *ListBoxRow) (*KeyedRows[R, K], *ListBox) {
	k := &KeyedRows[R, K]{keys: keys}
	l := NewListBox()
	k.list = keyedBox[R, K]{ListBox: l, rows: k, row: row}
	return k, l
}

// All are the rows there are.
func (k *KeyedRows[R, K]) All() []R { return k.rows }

// At is the row at i, false where there is none.
func (k *KeyedRows[R, K]) At(i int) (row R, ok bool) {
	if i < 0 || i >= len(k.rows) {
		return row, false
	}
	return k.rows[i], true
}

// Selected is the row selected, false for none.
func (k *KeyedRows[R, K]) Selected() (R, bool) { return k.At(k.list.Selected()) }

// Become has the list hold now, which is its own from here on.
func (k *KeyedRows[R, K]) Become(now []R) {
	was := k.rows
	to := follows(k.keys(was), k.keys(now))
	k.rows = now
	k.list.follow(to, func(i int) bool { return to[i] >= 0 && !reflect.DeepEqual(&was[i], &now[to[i]]) })
}

// Reset has the list hold now, rows of another place than the last: it
// starts at its top with nothing selected.
func (k *KeyedRows[R, K]) Reset(now []R) {
	k.rows = now
	k.list.Reset()
}

// follows is where in are each of was is, -1 for one that is not there.
func follows[K comparable](was, are []K) []int {
	to := make([]int, len(was))
	at := 0
	for at < min(len(was), len(are)) && was[at] == are[at] {
		to[at] = at
		at++
	}
	if at == len(was) {
		return to
	}
	next := make(map[K]int, len(are)-at)
	for i, k := range are[at:] {
		next[k] = at + i
	}
	for i := at; i < len(was); i++ {
		to[i] = -1
		if j, there := next[was[i]]; there {
			to[i] = j
			delete(next, was[i])
		}
	}
	return to
}

// firstMoved is the first index to gives another, len(to) for none.
func firstMoved(to []int) int {
	for i, at := range to {
		if at != i {
			return i
		}
	}
	return len(to)
}

// inOrder reports which of to are in a longest run that only rises, those
// below 0 in none.
func inOrder(to []int) []bool {
	in := make([]bool, len(to))
	// ends has for each length of a run where the one of the lowest end ends, and
	// before what precedes each in its run.
	ends, before := make([]int, 0, len(to)), make([]int, len(to))
	for i, at := range to {
		if at < 0 {
			continue
		}
		n := len(ends)
		if n > 0 && to[ends[n-1]] >= at {
			n, _ = slices.BinarySearchFunc(ends, at, func(end, at int) int { return to[end] - at })
		}
		before[i] = -1
		if n > 0 {
			before[i] = ends[n-1]
		}
		if n == len(ends) {
			ends = append(ends, i)
		} else {
			ends[n] = i
		}
	}
	if len(ends) > 0 {
		for i := ends[len(ends)-1]; i >= 0; i = before[i] {
			in[i] = true
		}
	}
	return in
}

// followed follows every item to the index to gives it, notifying when one
// that was selected is gone.
func (s *selection) followed(to func(int) int) {
	lost := slices.ContainsFunc(s.Selection(), func(i int) bool { return to(i) < 0 })
	s.reindexed(to)
	if lost {
		s.notify()
	}
}
