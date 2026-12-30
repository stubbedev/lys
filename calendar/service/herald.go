package service

import (
	"context"
	"maps"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
)

// news is what changed and was not told of yet.
type news struct {
	entries   map[calendarapi.CalendarID]bool
	calendars bool
}

func (s *Service) wake() {
	select {
	case s.woken <- struct{}{}:
	default:
	}
}

// tellEntries has the entries of a calendar be told to have changed, once for
// changes that come together.
func (s *Service) tellEntries(id calendarapi.CalendarID) {
	s.mu.Lock()
	s.news.entries[id] = true
	s.mu.Unlock()
	s.wake()
}

func (s *Service) tellCalendars() {
	s.mu.Lock()
	s.news.calendars = true
	s.mu.Unlock()
	s.wake()
}

// herald tells what changed and who invites, and reminds. It sleeps until something changes, a
// reminder is due or the clock is set.
func (s *Service) herald() {
	defer s.clock.Disarm()
	first, invited := true, map[int64]bool{}
	for {
		select {
		case <-s.life.Done():
			return
		case fn := <-s.loop:
			fn()
			continue
		case <-s.woken:
		}
		s.announce()
		if err := s.rezone(); err != nil {
			s.log(err)
		}
		if err := s.remind(s.life, first); err != nil {
			s.log(err)
		}
		if err := s.invite(s.life, invited); err != nil {
			s.log(err)
		}
		first = false
	}
}

func (s *Service) announce() {
	s.mu.Lock()
	told := s.news
	s.news = news{entries: map[calendarapi.CalendarID]bool{}}
	s.mu.Unlock()
	if told.calendars {
		all, err := s.Calendars(s.life)
		if err != nil {
			s.log(err)
		} else {
			s.cfg.Signals.Calendars(all)
		}
	}
	if len(told.entries) > 0 {
		s.cfg.Signals.Entries(slices.Sorted(maps.Keys(told.entries)))
	}
}

// rezone reads the calendars in the zone the machine is in now.
func (s *Service) rezone() error {
	zone, err := s.cfg.Zone()
	if err != nil {
		return err
	}
	if zone.String() == s.reader().Zone.String() {
		return nil
	}
	s.mu.Lock()
	people := s.people
	s.mu.Unlock()
	if err := s.readAs(s.life, zone, people); err != nil {
		return err
	}
	all, err := s.store.Calendars(s.life)
	for _, c := range all {
		s.tellEntries(c.ID)
	}
	return err
}

// lateAfter is how long after it was due a reminder is told of as a late one,
// with the others that are.
const lateAfter = 2 * time.Minute

// remind tells of the reminders that are due, and has itself woken for the
// next. Those that came due while nobody could be told are told of at once, at
// the first look with those that nobody put away before.
func (s *Service) remind(ctx context.Context, first bool) error {
	now := s.clock.Now()
	var onTime, gathered []calendarapi.Reminder
	for more := true; more; {
		due, goesOn, err := s.store.Remind(ctx, now)
		if err != nil {
			return err
		}
		more = goesOn
		if first {
			continue
		}
		told, err := s.reminders(ctx, due)
		if err != nil {
			return err
		}
		for _, r := range told {
			if now.Sub(r.When()) > lateAfter {
				gathered = append(gathered, r)
			} else {
				onTime = append(onTime, r)
			}
		}
	}
	if first {
		waiting, err := s.Due(ctx)
		if err != nil {
			return err
		}
		gathered = waiting
	}
	if len(gathered) > 0 {
		s.cfg.Signals.Reminders(calendarapi.RemindersEvent{Reminders: gathered, Late: true})
	}
	if len(onTime) > 0 {
		s.cfg.Signals.Reminders(calendarapi.RemindersEvent{Reminders: onTime})
	}
	next, ok, err := s.store.NextAlarm(ctx)
	if err != nil {
		return err
	}
	if !ok {
		// An alarm that keeper.Never comes still goes off when the clock is set.
		next = now.Add(keeper.Never)
	}
	s.clock.Arm(next, s.wake)
	return nil
}
