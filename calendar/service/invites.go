package service

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/ical"
)

// Invite is an invitation that waits for an answer.
type Invite struct {
	calendarapi.Occurrence
	From calendarapi.Person
	// Scope is what the answer is of: all of the event, or its one time that
	// was asked about.
	Scope calendarapi.Scope
}

// Invites tells the user of invitations.
type Invites interface {
	// Invited names those that came since the last time.
	Invited(all []Invite)
	// Answered names, by their entries, those of them that wait no more.
	Answered(entries []int64)
}

// waiting are the invitations among entries that wait for an answer and are not
// over, by when they start.
func (s *Service) waiting(entries []store.Entry) []timed {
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
	return times
}

// Unanswered are the invitations that wait for an answer and are not over.
func (s *Service) Unanswered(ctx context.Context) ([]calendarapi.Occurrence, error) {
	entries, err := s.store.Asked(ctx, calendarapi.MaxFound)
	if err != nil {
		return nil, err
	}
	return s.occurrences(ctx, s.waiting(entries))
}

// invite tells of the invitations that are new, and which of those in told wait
// no more. It leaves in told those that do.
func (s *Service) invite(ctx context.Context, told map[int64]bool) error {
	if len(told) > 0 {
		entries, err := s.store.ByID(ctx, slices.Sorted(maps.Keys(told))...)
		if err != nil {
			return err
		}
		done := maps.Clone(told)
		for _, t := range s.waiting(entries) {
			delete(done, t.entry.ID)
		}
		if len(done) > 0 {
			maps.DeleteFunc(told, func(id int64, _ bool) bool { return done[id] })
			s.cfg.Invites.Answered(slices.Sorted(maps.Keys(done)))
		}
	}
	entries, err := s.store.Untold(ctx, calendarapi.MaxFound)
	if err != nil || len(entries) == 0 {
		return err
	}
	ids := make([]int64, len(entries))
	for i, e := range entries {
		ids[i] = e.ID
	}
	if err := s.store.Told(ctx, ids); err != nil {
		return err
	}
	times := s.waiting(entries)
	if len(times) == 0 {
		return nil
	}
	found, err := s.occurrences(ctx, times)
	if err != nil {
		return err
	}
	all := make([]Invite, len(times))
	for i, t := range times {
		scope := calendarapi.All
		if s.reader().Answer(t.entry.Series.Entry) != ical.AnswerNeeded {
			scope = calendarapi.This
		}
		all[i] = Invite{Occurrence: found[i], From: personOf(t.Entry.Organizer), Scope: scope}
		told[t.entry.ID] = true
	}
	s.cfg.Invites.Invited(all)
	return nil
}
