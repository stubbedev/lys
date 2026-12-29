package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
)

// answer answers m, of a calendar of an account, as the user: the letter to
// its organizer, and the calendar with it.
func (s *Service) answer(c *ical.Calendar, m ical.Matter, account string, a ical.Answer, comment string) (Letter, *ical.Calendar, error) {
	switch a {
	case ical.Accepted, ical.Declined, ical.Tentative:
	default:
		return Letter{}, nil, dbusx.ErrInvalidArgs.Errorf("the answer %q: want %s, %s or %s", a, ical.Accepted, ical.Tentative, ical.Declined)
	}
	me := s.reader().Me
	for _, e := range c.Entries() {
		if e.UID != m.UID || e.Organizer == nil || me(*e.Organizer) {
			continue
		}
		at := slices.IndexFunc(e.Attendees, func(p ical.Attendee) bool { return me(p.Person) })
		if at < 0 {
			continue
		}
		answered, err := c.Answer(m, e.Attendees[at].Person, a, comment)
		if err != nil {
			return Letter{}, nil, err
		}
		return Letter{
			Account: account, From: e.Attendees[at].Person, To: []ical.Person{*e.Organizer}, Method: ical.Reply, Answer: a,
			Summary: e.Summary, Comment: comment, Message: answered.Message.Encode(),
		}, answered.Calendar, nil
	}
	return Letter{}, nil, calendarapi.ErrNotInvited
}

// message is what a message says of an entry: the first it has.
func (s *Service) message(b []byte) (*ical.Calendar, ical.Entry, error) {
	m, err := s.file(b)
	if err != nil {
		return nil, ical.Entry{}, err
	}
	return m, m.Entries()[0], nil
}

// kept is the entry that a message is about, in a calendar that can be changed
// if there is one, false for none.
func (s *Service) kept(ctx context.Context, uid string) (store.Entry, bool, error) {
	found, err := s.store.ByUID(ctx, uid, maxOfUID)
	if err != nil {
		return store.Entry{}, false, err
	}
	in, err := s.calendarsByID(ctx)
	if err != nil {
		return store.Entry{}, false, err
	}
	for _, e := range found {
		if !in[e.Calendar].ReadOnly && !e.Series.Todo {
			return e, true, nil
		}
	}
	return store.Entry{}, false, nil
}

// Invitation reads a message.
func (s *Service) Invitation(ctx context.Context, b []byte) (calendarapi.Invitation, error) {
	m, first, err := s.message(b)
	if err != nil {
		return calendarapi.Invitation{}, err
	}
	if first.Type != ical.Event {
		return calendarapi.Invitation{}, calendarapi.ErrNoCalendar.Errorf("the message is of no event")
	}
	out := calendarapi.Invitation{Method: m.Method(), Comment: first.Comment, Around: []calendarapi.Occurrence{}, Clashes: []calendarapi.Key{}}
	shown := s.first(m, first)
	e, there, err := s.kept(ctx, first.UID)
	if err != nil {
		return calendarapi.Invitation{}, err
	}
	out.Event = s.details(shown)
	if there {
		if _, err := ical.Apply(e.File, m, s.clock.Now()); errors.Is(err, ical.ErrOutdated) {
			out.Outdated = true
		}
		known, _ := s.nearest(e)
		if at, ok := e.Series.At(shown.ID); ok {
			known = at
		}
		out.Event.Key = calendarapi.Key{Entry: e.ID, Time: calendarapi.MomentOf(known.ID)}
		out.Event.Calendar, out.Event.Answer = e.Calendar, s.reader().Answer(known.Entry)
	}
	return out, s.around(ctx, &out, shown)
}

// first is the first time a message is about.
func (s *Service) first(m *ical.Calendar, e ical.Entry) ical.Occurrence {
	for _, series := range digest.Of(m) {
		if series.UID != e.UID {
			continue
		}
		if times := series.Within(time.Time{}, time.Time{}, 1); len(times) > 0 {
			return times[0]
		}
	}
	return ical.Occurrence{Entry: &e, ID: e.RecurrenceID, Start: e.Start, End: e.End}
}

// around finds what else is on the days of an invitation, and what of it takes
// the same time.
func (s *Service) around(ctx context.Context, out *calendarapi.Invitation, at ical.Occurrence) error {
	zone := s.reader().Zone
	start, end := at.Start.In(zone), at.End.In(zone)
	if at.Start.IsZero() {
		return nil
	}
	if end.Before(start) {
		end = start
	}
	y, m, d := start.Date()
	from := time.Date(y, m, d, 0, 0, 0, 0, zone)
	y, m, d = end.Date()
	to := time.Date(y, m, d+1, 0, 0, 0, 0, zone)
	if to.Sub(from) > calendarapi.MaxRange {
		to = from.Add(calendarapi.MaxRange)
	}
	times, err := s.within(ctx, from, to)
	if err != nil {
		return err
	}
	others := slices.DeleteFunc(times, func(t timed) bool { return t.entry.Series.UID == out.Event.UID || s.off(t.Entry) })
	if out.Around, err = s.occurrences(ctx, others); err != nil {
		return err
	}
	for i, t := range others {
		if !t.Entry.Free && t.Start.Kind != ical.Day && ical.Overlaps(t.Start.In(zone), t.End.In(zone), start, end) {
			out.Clashes = append(out.Clashes, out.Around[i].Key)
		}
	}
	return nil
}

// Receive takes a message in.
func (s *Service) Receive(ctx context.Context, b []byte) error {
	m, first, err := s.message(b)
	if err != nil {
		return err
	}
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return err
	}
	defer release()
	e, there, err := s.kept(ctx, first.UID)
	if err != nil {
		return err
	}
	if !there {
		switch m.Method() {
		case ical.Request, ical.Publish, ical.Cancel:
			return nil
		}
		return calendarapi.ErrNoSuchEntry
	}
	is, err := ical.Apply(e.File, m, s.clock.Now())
	if err != nil {
		return refusal(err)
	}
	var d draft
	d.set(e, is, m.Method() == ical.Counter)
	_, _, err = s.commit(ctx, d.done())
	return refusal(err)
}

// AnswerMessage answers an invitation, which goes to a calendar.
func (s *Service) AnswerMessage(ctx context.Context, b []byte, to calendarapi.CalendarID, a ical.Answer, comment string) (calendarapi.Changed, error) {
	m, first, err := s.message(b)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	if m.Method() != ical.Request {
		return calendarapi.Changed{}, calendarapi.ErrNotInvited.Errorf("the message invites to nothing")
	}
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	defer release()
	e, there, err := s.kept(ctx, first.UID)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	var in store.Calendar
	if there {
		in, _, err = s.known(ctx, e.Calendar)
	} else {
		in, err = s.target(ctx, to, store.Events)
	}
	if err != nil {
		return calendarapi.Changed{}, err
	}
	file := e.File
	matter := ical.Matter{UID: first.UID, ID: first.RecurrenceID, Now: s.clock.Now()}
	if file, err = ical.Apply(file, m, matter.Now); err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	letter, file, err := s.answer(file, matter, in.Account, a, comment)
	if err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	var d draft
	if there {
		d.set(e, file, false)
	} else {
		if in.Teller == calendarapi.Server {
			// A server that has no messages of others knows what comes with
			// one as the user's own.
			file = file.Hushed(first.UID)
		}
		d.add(in.ID, file, false)
	}
	c := d.done()
	if !says(in, first.UID, file, false) {
		c.letters = []Letter{letter}
	}
	return s.make(ctx, c, 0, first.UID, first.Start)
}

// Answer answers what a calendar has.
func (s *Service) Answer(ctx context.Context, k calendarapi.Key, scope ical.Scope, a ical.Answer, comment string) (calendarapi.Changed, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	defer release()
	e, o, err := s.entry(ctx, k, store.Events)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	m := ical.Matter{UID: e.Series.UID, Now: s.clock.Now()}
	switch scope {
	case ical.This:
		if e.Series.Entry.Repeats() || !o.Entry.RecurrenceID.IsZero() {
			m.ID = o.ID
		}
	case ical.ThisAndLater:
		return calendarapi.Changed{}, dbusx.ErrInvalidArgs.Errorf("an answer is of one time or of all")
	case ical.All:
	}
	in, _, err := s.known(ctx, e.Calendar)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	letter, file, err := s.answer(e.File, m, in.Account, a, comment)
	if err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	var d draft
	d.set(e, file, false)
	c := d.done()
	if !says(in, e.Series.UID, e.File, false) {
		c.letters = []Letter{letter}
	}
	return s.make(ctx, c, 0, e.Series.UID, o.Start)
}

// Unanswered are the invitations that wait for an answer and are not over.
func (s *Service) Unanswered(ctx context.Context) ([]calendarapi.Occurrence, error) {
	entries, err := s.store.Asked(ctx, calendarapi.MaxFound)
	if err != nil {
		return nil, err
	}
	var times []timed
	for _, e := range entries {
		for _, o := range e.Series.Within(s.clock.Now(), time.Time{}, calendarapi.MaxTimes) {
			if s.reader().Answer(o.Entry) == ical.AnswerNeeded && !o.Entry.Cancelled() {
				times = append(times, timed{e, o})
				break
			}
		}
	}
	zone := s.reader().Zone
	slices.SortStableFunc(times, func(a, b timed) int { return a.Start.In(zone).Compare(b.Start.In(zone)) })
	return s.occurrences(ctx, times)
}
