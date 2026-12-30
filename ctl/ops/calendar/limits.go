package calendar

import (
	"context"
	"iter"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/calendars"
)

// limited is the calendars that are within the limits. What changes an event
// or a calendar is only given what was listed here.
type limited struct {
	agenda

	limits op.Limits
}

func (l limited) Calendars(ctx context.Context) ([]calendarapi.Calendar, error) {
	all, err := l.agenda.Calendars(ctx)
	return calendars.Within(all, l.limits), err
}

func (l limited) AddCalendar(ctx context.Context, n calendarapi.NewCalendar) (calendarapi.AddedCalendar, error) {
	if n.Kind == calendarapi.Folder {
		if err := l.limits.Require(op.Path, n.Place); err != nil {
			return calendarapi.AddedCalendar{}, err
		}
	}
	if n.Kind == calendarapi.Online {
		if err := l.limits.Require(op.Account, n.Account); err != nil {
			return calendarapi.AddedCalendar{}, err
		}
	}
	return l.agenda.AddCalendar(ctx, n)
}

func (l limited) within(ctx context.Context, events []Event) ([]Event, error) {
	left, err := l.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	names := calendars.Names(left)
	return slices.DeleteFunc(events, func(e Event) bool { _, ok := names[e.in]; return !ok }), nil
}

func (l limited) Between(ctx context.Context, from, until time.Time) ([]Event, error) {
	all, err := l.agenda.Between(ctx, from, until)
	if err != nil {
		return nil, err
	}
	return l.within(ctx, all)
}

func (l limited) Search(ctx context.Context, words string) ([]Event, error) {
	all, err := l.agenda.Search(ctx, words)
	if err != nil {
		return nil, err
	}
	return l.within(ctx, all)
}

// Problems leaves out one that is of no calendar there is any more where some
// are not listed.
func (l limited) Problems(ctx context.Context) ([]calendarapi.Problem, error) {
	found, err := l.agenda.Problems(ctx)
	if err != nil {
		return nil, err
	}
	all, err := l.agenda.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	left := calendars.Within(all, l.limits)
	names := calendars.Names(left)
	return slices.DeleteFunc(found, func(p calendarapi.Problem) bool {
		_, listed := names[p.Calendar]
		return !listed && (p.Calendar != "" || len(left) < len(all))
	}), nil
}

func (l limited) Follow(ctx context.Context) iter.Seq2[Next, error] {
	return func(yield func(Next, error) bool) {
		for next, err := range l.agenda.Follow(ctx) {
			if err == nil && next.Event != nil {
				var left []Event
				if left, err = l.within(ctx, []Event{*next.Event}); err == nil && len(left) == 0 {
					continue
				}
			}
			if !yield(next, err) {
				return
			}
		}
	}
}
