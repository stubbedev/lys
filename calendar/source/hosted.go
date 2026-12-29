package source

import (
	"context"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

// hosted is the calendars of an account behind an interface of its provider's
// own, which takes no colours.
type hosted[S restsync.Shelf] struct{ home restsync.Home[S] }

// Has reports a place of the account.
func (h hosted[S]) Has(place string) bool { return h.home.Has(place) }

// Restyle has the calendar at a place be called name.
func (h hosted[S]) Restyle(ctx context.Context, place, name, _ string) error {
	return h.home.Rename(ctx, place, name)
}

// Remove deletes the calendar at a place with all it has. One that is gone is no
// error.
func (h hosted[S]) Remove(ctx context.Context, place string) error { return h.home.Remove(ctx, place) }

// Busy is not asked of a provider.
func (h hosted[S]) Busy(context.Context, *ical.Calendar) ([]ical.FreeBusy, error) {
	return nil, ErrNoAnswer
}

// lists is the task lists of an account.
type lists[S restsync.Shelf] struct{ hosted[S] }

// Takes is what a new list of the account may hold.
func (l lists[S]) Takes() calendarapi.Holds { return calendarapi.Holds{Todos: true} }

// Schedules reports that nobody is told: todos have no guests.
func (l lists[S]) Schedules(context.Context) (bool, error) { return false, nil }

func (l lists[S]) collection(id, name string) Collection {
	return Collection{Place: l.home.Place(id), Name: name, Holds: l.Takes()}
}
