// Package listrows has a widget.List show the answers to one query after
// another: the rows that are in both keep their widgets, their place in view and
// their selection, and an answer equal to the last costs nothing.
package listrows

import "github.com/stubbedev/lys/ui/widget"

// Query is what a list is to show: what is in a place, or what a search begun
// there finds by its words, "" for no search.
type Query[P comparable] struct {
	Place P
	Words string
}

// Rows are the rows of a list, those of the last answer until there is another.
// A row keeps its key from one answer to the next.
type Rows[P comparable, R any, K comparable] struct {
	*widget.KeyedRows[R, K]
	list *widget.List
	of   Query[P]
	// ahead is how near the end a row is that has more run.
	ahead int
	more  func()
}

// New is a list of no rows yet, with keys and row as widget.NewKeyedList has
// them.
func New[P comparable, R any, K comparable](keys func([]R) []K, row func(r R) widget.Widget) (*Rows[P, R, K], *widget.List) {
	rows, list := widget.NewKeyedList(keys, row, 0)
	return &Rows[P, R, K]{KeyedRows: rows, list: list}, list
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
	if r.more == nil || len(shows) == 0 {
		return
	}
	if last, ok := shows[len(shows)-1].(widget.AccessibleItem); ok {
		if at, _ := last.AccessibleItem(); at > len(r.All())-r.ahead {
			r.more()
		}
	}
}

// Answer has the list show now, the answer to q, and reports whether that is of
// another place than the last. One of another place starts at its top with
// nothing selected. One of the same keeps what stays as it is, but for a search
// that begins, which is at its top, and one that ends, which leaves the row
// selected in view.
func (r *Rows[P, R, K]) Answer(q Query[P], now []R) (another bool) {
	was := r.of
	r.of = q
	if q.Place != was.Place {
		r.Reset(now)
		return true
	}
	r.Become(now)
	switch {
	case was.Words == "" && q.Words != "":
		r.list.SetAxisOffset(widget.Column, 0)
	case was.Words != "" && q.Words == "":
		r.list.Reveal(r.list.Selected())
	}
	r.reads()
	return false
}
