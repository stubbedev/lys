// Package listrows has a widget.List follow rows that change under it: those
// that stay keep their widgets, their place in view and their selection.
package listrows

import (
	"reflect"

	"github.com/stubbedev/lys/ui/widget"
)

// Rows are the rows of a list. A row keeps its key from one version of them to
// the next, and the rows that stay keep their order.
type Rows[R any, K comparable] struct {
	list *widget.List
	keys func([]R) []K
	rows []R
	// listed are the rows the list knows of: rows, or while they become others,
	// as many of the changes as the list was told.
	listed split[R]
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

type model[R any, K comparable] struct {
	rows *Rows[R, K]
	row  func(i int, r R) widget.Widget
}

func (m model[R, K]) Len() int { return m.rows.listed.len() }

func (m model[R, K]) Row(i int) widget.Widget { return m.row(i, m.rows.listed.at(i)) }

// New is a list of no rows yet: keys are those of rows, one each, and row shows
// the one at i.
func New[R any, K comparable](keys func([]R) []K, row func(i int, r R) widget.Widget) (*Rows[R, K], *widget.List) {
	r := &Rows[R, K]{keys: keys}
	r.list = widget.NewList(model[R, K]{rows: r, row: row}, 0)
	return r, r.list
}

// All are the rows there are.
func (r *Rows[R, K]) All() []R { return r.rows }

// At is the row at i, false where there is none.
func (r *Rows[R, K]) At(i int) (row R, ok bool) {
	if i < 0 || i >= len(r.rows) {
		return row, false
	}
	return r.rows[i], true
}

// Selected is the row selected, false for none.
func (r *Rows[R, K]) Selected() (R, bool) { return r.At(r.list.Selected()) }

// Reset has the list start over with now, at its top.
func (r *Rows[R, K]) Reset(now []R) {
	r.hold(now)
	r.list.Reset()
}

func (r *Rows[R, K]) hold(now []R) { r.rows, r.listed = now, split[R]{head: now} }

// Become has the list hold now: rows that leave and rows that join are told of
// one run at a time.
func (r *Rows[R, K]) Become(now []R) {
	was, are := r.keys(r.rows), r.keys(now)
	next := make(map[K]int, len(are))
	for i, k := range are {
		next[k] = i
	}
	stays := make([]bool, len(now))
	kept := make([]R, 0, len(was))
	for i, k := range was {
		if at, held := next[k]; held {
			stays[at] = true
			kept = append(kept, r.rows[i])
		}
	}
	after := len(kept)
	for end := len(was); end > 0; {
		start := end - 1
		if _, held := next[was[start]]; held {
			after--
			end = start
			continue
		}
		for start > 0 {
			if _, held := next[was[start-1]]; held {
				break
			}
			start--
		}
		r.listed = split[R]{head: r.rows[:start], tail: kept[after:]}
		r.list.RowsRemoved(start, end-start)
		end = start
	}
	old := make([]R, 0, max(len(now), len(kept)))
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
	old = append(old, kept...)
	r.hold(now)
	Changed(r.list, old, now)
}

// Changed has the list show those rows again that are not in now what they
// were in old.
func Changed[R any](l *widget.List, old, now []R) {
	l.RowsChanged(func(i int) bool { return i >= len(old) || i >= len(now) || !reflect.DeepEqual(old[i], now[i]) })
}
