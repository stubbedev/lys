package calendar

import (
	"context"
	"iter"
	"slices"
	"time"

	"github.com/stubbedev/lys/ctl/op"
)

// limited is the calendars whose files are within the limits.
type limited struct {
	agenda agenda
	limits op.Limits
}

func (l limited) past(e Event) bool { return !l.limits(op.Path, e.Path) }

func (l limited) Now() time.Time { return l.agenda.Now() }

func (l limited) Calendars(ctx context.Context) ([]Calendar, error) {
	all, err := l.agenda.Calendars(ctx)
	return slices.DeleteFunc(all, func(c Calendar) bool { return !l.limits(op.Path, c.Folder) }), err
}

func (l limited) Between(ctx context.Context, from, until time.Time) ([]Event, error) {
	all, err := l.agenda.Between(ctx, from, until)
	return slices.DeleteFunc(all, l.past), err
}

func (l limited) Follow(ctx context.Context) iter.Seq2[Next, error] {
	return func(yield func(Next, error) bool) {
		for next, err := range l.agenda.Follow(ctx) {
			if next.Event != nil && l.past(*next.Event) {
				continue
			}
			if !yield(next, err) {
				return
			}
		}
	}
}

func (l limited) Open(link string) error { return l.agenda.Open(link) }
