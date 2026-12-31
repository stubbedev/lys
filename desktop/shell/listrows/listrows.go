// Package listrows has a widget.List show the answers to one query after
// another: the rows that are in both keep their widgets, their place in view and
// their selection, and an answer equal to the last costs nothing.
package listrows

import (
	"reflect"
	"slices"

	"github.com/stubbedev/lys/ui/widget"
)

// Query is what a list is to show: what is in a place, or what a search begun
// there finds by its words, "" for no search.
type Query[P comparable] struct {
	Place P
	Words string
}

// Rows are the rows of a list, those of the last answer until there is another.
// A row keeps its key from one answer to the next.
type Rows[P comparable, R any, K comparable] struct {
	list *widget.List
	keys func([]R) []K
	of   Query[P]
	rows []R
	// listed are the rows the list knows of: rows, or while they become others,
	// as many of the changes as the list was told.
	listed split[R]
	// ahead is how near the end a row is that has more run.
	ahead int
	more  func()
}

// split are rows in two runs, the first of tail after the last of head.
type split[R any] struct{ head, tail []R }

func (s split[R]) len() int { return len(s.head) + len(s.tail) }

func (s split[R]) at(i int) R {
	if i < len(s.head) {
		return s.head[i]
	}
	return s.tail[i-len(s.head)]
}

type model[P comparable, R any, K comparable] struct {
	rows *Rows[P, R, K]
	row  func(r R) widget.Widget
}

func (m model[P, R, K]) Len() int { return m.rows.listed.len() }

func (m model[P, R, K]) Row(i int) widget.Widget {
	m.rows.reached(i)
	return m.row(m.rows.listed.at(i))
}

// New is a list of no rows yet: keys are those of rows, one each, and row shows
// one. What row shows follows from the row alone, as it is asked for again only
// for a row that is not what it was.
func New[P comparable, R any, K comparable](keys func([]R) []K, row func(r R) widget.Widget) (*Rows[P, R, K], *widget.List) {
	r := &Rows[P, R, K]{keys: keys}
	r.list = widget.NewList(model[P, R, K]{rows: r, row: row}, 0)
	return r, r.list
}

// ReadOn has more run whenever the list comes to one of its last ahead rows, and
// after an answer that leaves it there.
func (r *Rows[P, R, K]) ReadOn(ahead int, more func()) {
	r.ahead, r.more = ahead, more
	r.list.WatchRange(r.reads)
}

// reads reads on where a row in view is near the end.
func (r *Rows[P, R, K]) reads() {
	shows := r.list.Children()
	if len(shows) == 0 {
		return
	}
	if last, ok := shows[len(shows)-1].(widget.AccessibleItem); ok {
		at, _ := last.AccessibleItem()
		r.reached(at - 1)
	}
}

func (r *Rows[P, R, K]) reached(i int) {
	if r.more != nil && i >= len(r.rows)-r.ahead {
		r.more()
	}
}

// All are the rows there are.
func (r *Rows[P, R, K]) All() []R { return r.rows }

// At is the row at i, false where there is none.
func (r *Rows[P, R, K]) At(i int) (row R, ok bool) {
	if i < 0 || i >= len(r.rows) {
		return row, false
	}
	return r.rows[i], true
}

// Selected is the row selected, false for none.
func (r *Rows[P, R, K]) Selected() (R, bool) { return r.At(r.list.Selected()) }

// Answer has the list show now, the answer to q, and reports whether that is of
// another place than the last. One of another place starts at its top with
// nothing selected. One of the same keeps what stays as it is, but for a search
// that begins, which is at its top, and one that ends, which leaves the row
// selected in view.
func (r *Rows[P, R, K]) Answer(q Query[P], now []R) (another bool) {
	was := r.of
	r.of = q
	if q.Place != was.Place {
		r.hold(now)
		r.list.Reset()
		return true
	}
	r.become(now)
	switch {
	case was.Words == "" && q.Words != "":
		r.list.SetAxisOffset(widget.Column, 0)
	case was.Words != "" && q.Words == "":
		r.list.Reveal(r.list.Selected())
	}
	r.reads()
	return false
}

func (r *Rows[P, R, K]) hold(now []R) { r.rows, r.listed = now, split[R]{head: now} }

// become has the list hold now: rows that leave and rows that join are told of
// one run at a time. A row that is elsewhere among those that stay leaves and
// joins, and is selected again if it was.
func (r *Rows[P, R, K]) become(now []R) {
	old := r.rows
	var again []int
	if was, are := r.keys(old), r.keys(now); !slices.Equal(was, are) {
		old, again = r.move(was, are, now)
	}
	r.hold(now)
	r.list.RowsChanged(func(i int) bool { return !reflect.DeepEqual(&old[i], &now[i]) })
	switch len(again) {
	case 0:
	case 1:
		r.list.Select(again[0])
	default:
		r.list.SelectRows(again...)
	}
}

// move has the list hold the rows of are, keyed as was before, and returns them
// as the list has them, those that stay as they were, and which to select again,
// none where every row selected stays or is gone.
func (r *Rows[P, R, K]) move(was, are []K, now []R) (old []R, again []int) {
	next := make(map[K]int, len(are))
	for i, k := range are {
		next[k] = i
	}
	to := make([]int, len(was))
	for i, k := range was {
		at, there := next[k]
		if !there {
			at = -1
		}
		to[i] = at
	}
	stay := inOrder(to)
	selected := slices.DeleteFunc(r.list.Selection(), func(i int) bool { return to[i] < 0 })
	if slices.ContainsFunc(selected, func(i int) bool { return !stay[i] }) {
		for _, i := range selected {
			again = append(again, to[i])
		}
	}
	stays := make([]bool, len(now))
	kept := make([]R, 0, len(was))
	for i, at := range to {
		if stay[i] {
			stays[at] = true
			kept = append(kept, r.rows[i])
		}
	}
	after := len(kept)
	for end := len(was); end > 0; {
		start := end - 1
		if stay[start] {
			after--
			end = start
			continue
		}
		for start > 0 && !stay[start-1] {
			start--
		}
		r.listed = split[R]{head: r.rows[:start], tail: kept[after:]}
		r.list.RowsRemoved(start, end-start)
		end = start
	}
	old = make([]R, 0, len(now))
	for start := 0; start < len(now); {
		end := start
		for end < len(now) && !stays[end] {
			end++
		}
		if end > start {
			old = append(old, now[start:end]...)
			r.listed = split[R]{head: old, tail: kept}
			r.list.RowsInserted(start, end-start)
		}
		if end < len(now) {
			old, kept = append(old, kept[0]), kept[1:]
		}
		start = end + 1
	}
	return old, again
}

// inOrder reports which of to are in a longest run that only rises, those below
// 0 in none.
func inOrder(to []int) []bool {
	in := make([]bool, len(to))
	// ends has for each length of a run where the one of the lowest end ends, and
	// before what precedes each in its run.
	ends, before := make([]int, 0, len(to)), make([]int, len(to))
	for i, at := range to {
		if at < 0 {
			continue
		}
		n, _ := slices.BinarySearchFunc(ends, at, func(end, at int) int { return to[end] - at })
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
