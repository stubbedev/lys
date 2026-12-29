package service

import (
	"errors"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
)

// refusal is err as the clients of the service know it.
func refusal(err error) error {
	if err == nil {
		return nil
	}
	if _, named := errors.AsType[*dbusx.NamedError](err); named {
		return err
	}
	for _, known := range [...]struct {
		is error
		as *dbusx.NamedError
	}{
		{keeper.ErrNotKept, calendarapi.ErrNoSuchCalendar},
		{store.ErrNoCalendar, calendarapi.ErrNoSuchCalendar},
		{ical.ErrNoCalendar, calendarapi.ErrNoCalendar},
		{ical.ErrScope, calendarapi.ErrScope},
		{ical.ErrNoOccurrence, calendarapi.ErrNoSuchEntry},
		{ical.ErrNotInvited, calendarapi.ErrNotInvited},
		{ical.ErrNoOrganizer, calendarapi.ErrNotInvited},
		{ical.ErrOtherOrganizer, calendarapi.ErrNotInvited},
		{ical.ErrOutdated, calendarapi.ErrOutdated},
		{ical.ErrMethod, calendarapi.ErrNoCalendar},
		{ical.ErrEntry, dbusx.ErrInvalidArgs},
		{ical.ErrRule, dbusx.ErrInvalidArgs},
		{ical.ErrUnknownZone, dbusx.ErrInvalidArgs},
		{itemsync.ErrChanged, calendarapi.ErrChanged},
	} {
		if errors.Is(err, known.is) {
			return known.as.Errorf("%v", err)
		}
	}
	return err
}
