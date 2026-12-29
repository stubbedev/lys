package service

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/ical"
)

// silent reports that a server was told not to write to the people of the
// entries of uid that c has, false for none.
func silent(c *ical.Calendar, uid string) bool {
	return c != nil && slices.ContainsFunc(c.Entries(), func(e ical.Entry) bool { return e.UID == uid && e.Silent() })
}

// told reports whether the server of a calendar tells the guests of the event
// uid of a change, whatever is asked. file is the event as it is, nil for a new
// one.
func (s *Service) told(in store.Calendar, uid string, file *ical.Calendar) bool {
	switch {
	case silent(file, uid):
		return false
	case in.Teller == calendarapi.ServerUnlessKept:
		return len(invitees(s.reader().Me, uid, file).people) > 0
	}
	return in.Teller == calendarapi.Server
}

// untold refuses to change an event that people are invited to, before or
// after, without telling them where they are told all the same.
func (s *Service) untold(in store.Calendar, uid string, file *ical.Calendar, guests []ical.Attendee) error {
	me := s.reader().Me
	invites := len(invitees(me, uid, file).people) > 0 || slices.ContainsFunc(guests, func(a ical.Attendee) bool { return !me(a.Person) })
	if invites && s.told(in, uid, file) {
		return calendarapi.ErrTold
	}
	return nil
}

// said is what an entry becomes on the server of a calendar, which is to tell
// its guests or not to. from is the item as it is, nil for a new one.
func (s *Service) said(in store.Calendar, uid string, from, to *ical.Calendar, tell bool) *ical.Calendar {
	switch {
	case to == nil || in.Teller == calendarapi.Asked || len(invitees(s.reader().Me, uid, to).people) == 0:
		return to
	case tell:
		return to.Announced(uid)
	case from == nil || !s.told(in, uid, from):
		return to.Hushed(uid)
	}
	return to
}

// says reports whether the server of a calendar sends an answer of the user's
// to who organises the event uid. One that is declined by deleting it only a
// server that schedules as RFC 6638 has it tells.
func says(in store.Calendar, uid string, file *ical.Calendar, deleted bool) bool {
	switch {
	case silent(file, uid):
		return false
	case in.Teller == calendarapi.Server:
		return !deleted
	}
	return in.Teller == calendarapi.ServerUnlessKept
}

// declines reports whether deleting a time declines it: the user is asked to
// it, and did not decline.
func (s *Service) declines(o ical.Occurrence) bool {
	answer := s.reader().Answer(o.Entry)
	return answer != "" && answer != ical.Declined && !o.Entry.Cancelled()
}

// tellers are who tells the guests of each calendar.
func (s *Service) tellers(ctx context.Context) (map[calendarapi.CalendarID]calendarapi.Teller, error) {
	in, err := s.calendarsByID(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[calendarapi.CalendarID]calendarapi.Teller, len(in))
	for id, c := range in {
		out[id] = c.Teller
	}
	return out, nil
}
