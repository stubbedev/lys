// Package resttodo is the todos of a calendar on servers that keep a task as
// a JSON resource, which know of one time of a task that repeats at most.
package resttodo

import (
	"time"

	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

// Shape is a todo and a resource of type R. It implements restsync.Shape. Of
// a todo that repeats the server has the first time that is not done.
type Shape[R any] struct {
	restsync.Codec[ical.Entry, R]

	reader *time.Location
}

// New is the shape of todos that say fields. Todo is the todo of a resource
// but for those, product who writes it, and reader the zone the user is in.
func New[R any](product string, reader *time.Location, todo func(R) ical.Entry, fields restsync.Fields[ical.Entry, R]) Shape[R] {
	return Shape[R]{
		reader: reader,
		Fields: fields,
		New: func(r R) ical.Entry {
			e := todo(r)
			e.Type = ical.Todo
			return e
		},
		Parse:  func(c itemsync.Content) (ical.Entry, error) { return ical.ItemTodo(c, reader) },
		Format: func(e ical.Entry) (itemsync.Content, error) { return ical.Item(product, reader, e) },
	}
}

// Whole implements restsync.Shape. A time that was done on the server is done
// here, and the server is owed the next.
func (s Shape[R]) Whole(kept, got itemsync.Content) (whole itemsync.Content, owed bool) {
	was, err := ical.ItemTodo(kept, s.reader)
	if err != nil {
		return got, false
	}
	is, err := ical.ItemTodo(got, s.reader)
	if err != nil {
		return got, false
	}
	open := was.DoneAt().IsZero()
	done := !is.DoneAt().IsZero()
	owed = open && done && s.day(is.End).Before(s.day(was.End))
	if owed {
		is.Status, is.Percent, is.Completed, is.Start, is.End = was.Status, was.Percent, was.Completed, was.Start, was.End
	}
	now := was
	changed, err := s.Fields.Adopt(&now, is)
	switch {
	case err != nil:
		return got, false
	case !changed:
		return kept, owed
	}
	whole, err = ical.WithTodo(kept, s.reader, now, is.Stamp)
	if err != nil {
		return got, false
	}
	next, err := ical.ItemTodo(whole, s.reader)
	return whole, owed || err == nil && open && done && next.DoneAt().IsZero()
}

func (s Shape[R]) day(m ical.Moment) time.Time {
	if m.IsZero() {
		return time.Time{}
	}
	return m.On(s.reader).Time
}
