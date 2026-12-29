package service

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/lib/ical"
)

// lacksMark is what is marked once the user knows what the server of a calendar
// has no place for.
func lacksMark(id calendarapi.CalendarID) string { return "lacks " + string(id) }

// tellLacks tells the user, the first time a todo says something that the
// server of its calendar has no place for, what that server has none for.
func (s *Service) tellLacks(ctx context.Context, steps []step) error {
	put := map[calendarapi.CalendarID][]ical.Entry{}
	for _, st := range steps {
		if st.After == nil {
			continue
		}
		file, err := s.read(st.After)
		if err != nil {
			return err
		}
		if todos := file.Todos(); len(todos) > 0 {
			put[st.In] = append(put[st.In], todos...)
		}
	}
	if len(put) == 0 {
		return nil
	}
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return err
	}
	marks := s.store.Marks()
	for _, c := range all {
		if c.Kind != calendarapi.Online || len(put[c.ID]) == 0 {
			continue
		}
		server, err := s.server(c)
		if err != nil {
			return err
		}
		lacks := server.Lacks()
		if !slices.ContainsFunc(put[c.ID], func(e ical.Entry) bool { return source.Says(e, lacks) }) {
			continue
		}
		told, err := marks.Marked(ctx, lacksMark(c.ID))
		if err != nil {
			return err
		}
		if told {
			continue
		}
		if err := marks.Mark(ctx, lacksMark(c.ID)); err != nil {
			return err
		}
		s.cfg.Lacks(c.Look.Name, lacks)
	}
	return nil
}
