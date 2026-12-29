package service

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/ical"
)

// assigned are those of entries that were assigned to the user.
func assigned(entries []store.Entry) []store.Entry {
	return slices.DeleteFunc(slices.Clone(entries), func(e store.Entry) bool { return e.Series.Entry.Assigned == ical.Assignment{} })
}

// reaching refuses a delete of some of all entries that were assigned, unless r
// is to the originals.
func reaching(r calendarapi.Reach, some, all int) error {
	originals, err := r.Parse()
	if err != nil || originals || some == 0 {
		return err
	}
	return calendarapi.ErrAssigned.Errorf(
		"%d of %d todos were assigned to you in a document or a chat: deleting them deletes the originals there, which no undo brings back, and has to be asked for", some, all)
}

// AssignedTodos are those of keys and of their parts that were assigned to the
// user.
func (s *Service) AssignedTodos(ctx context.Context, keys []calendarapi.Key) ([]calendarapi.Task, error) {
	all, _, err := s.chosen(ctx, keys)
	if err != nil {
		return nil, err
	}
	all, err = s.family(ctx, all)
	return s.tasks(ctx, assigned(all), err)
}

// emptying refuses to remove a list with todos that were assigned to the user,
// unless r is to the originals.
func (s *Service) emptying(ctx context.Context, id calendarapi.CalendarID, r calendarapi.Reach) error {
	some, all := 0, 0
	for after := int64(0); ; {
		entries, err := s.store.InCalendar(ctx, id, after, calendarapi.MaxTodos)
		if err != nil {
			return err
		}
		all += len(entries)
		some += len(assigned(entries))
		if len(entries) < calendarapi.MaxTodos {
			return reaching(r, some, all)
		}
		after = entries[len(entries)-1].ID
	}
}
