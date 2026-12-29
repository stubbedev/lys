package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
)

// maxPeople is how many people are asked about at once.
const maxPeople = 100

// Busy is when people are busy, "" for the user.
func (s *Service) Busy(ctx context.Context, people []string, from, to time.Time) ([]calendarapi.Busy, error) {
	if len(people) > maxPeople {
		return nil, dbusx.ErrInvalidArgs.Errorf("%d people at once, more than %d", len(people), maxPeople)
	}
	if err := calendarapi.CheckRange(from, to); err != nil {
		return nil, err
	}
	out := make([]calendarapi.Busy, len(people))
	var others []string
	for i, address := range people {
		out[i] = calendarapi.Busy{Address: address, Taken: []calendarapi.Taken{}}
		if address != "" && !s.reader().Me(ical.Person{Address: address}) {
			others = append(others, address)
			continue
		}
		taken, err := s.taken(ctx, from, to)
		if err != nil {
			return nil, err
		}
		out[i].Taken = taken
	}
	if len(others) == 0 {
		return out, nil
	}
	known, err := s.ask(ctx, others, from, to)
	for i := range out {
		if !slices.Contains(others, out[i].Address) {
			continue
		}
		p := ical.Person{Address: out[i].Address}
		at := slices.IndexFunc(known, func(b ical.FreeBusy) bool {
			return slices.ContainsFunc(b.Attendees, func(a ical.Attendee) bool { return a.Is(p) })
		})
		if at < 0 {
			out[i].Error = err.Error()
			continue
		}
		for _, t := range known[at].Taken {
			if t.How != ical.NotBusy {
				out[i].Taken = append(out[i].Taken, calendarapi.Taken{Start: t.Start.Unix(), End: t.End.Unix(), How: t.How})
			}
		}
	}
	return out, nil
}

// taken is when the user is busy, by the calendars that are shown.
func (s *Service) taken(ctx context.Context, from, to time.Time) ([]calendarapi.Taken, error) {
	times, err := s.within(ctx, from, to)
	if err != nil {
		return nil, err
	}
	zone := s.reader().Zone
	out := []calendarapi.Taken{}
	for _, t := range times {
		if t.Entry.Free || s.off(t.Entry) {
			continue
		}
		how := ical.Busy
		if t.Entry.Status == ical.StatusTentative || s.reader().Answer(t.Entry) == ical.Tentative {
			how = ical.BusyTentative
		}
		out = append(out, calendarapi.Taken{Start: t.Start.In(zone).Unix(), End: t.End.In(zone).Unix(), How: how})
	}
	return out, nil
}

// ask asks the servers of the accounts when others are busy, one after the
// other until every one of them is known. The error is why some are not.
func (s *Service) ask(ctx context.Context, people []string, from, to time.Time) ([]ical.FreeBusy, error) {
	type asked struct {
		by     ical.Person
		server Server
	}
	var all []asked
	s.mu.Lock()
	for _, id := range slices.Sorted(maps.Keys(s.accounts)) {
		if a := s.accounts[id]; len(a.People) > 0 {
			for _, server := range a.Servers {
				all = append(all, asked{a.People[0], server})
			}
		}
	}
	s.mu.Unlock()
	var out []ical.FreeBusy
	why := source.ErrNoAnswer
	for _, a := range all {
		question := ical.FreeBusy{UID: s.cfg.NewID(), Organizer: &a.by, Start: from, End: to, Stamp: s.clock.Now()}
		for _, address := range people {
			p := ical.Person{Address: address}
			if !slices.ContainsFunc(out, func(b ical.FreeBusy) bool { return b.Attendees[0].Is(p) }) {
				question.Attendees = append(question.Attendees, ical.Attendee{Person: p})
			}
		}
		if len(question.Attendees) == 0 {
			break
		}
		told, err := a.server.Busy(ctx, ical.NewFreeBusy(product, ical.Request, question))
		if err != nil {
			if !errors.Is(err, source.ErrNoAnswer) {
				why = err
			}
			continue
		}
		out = append(out, slices.DeleteFunc(told, func(b ical.FreeBusy) bool { return len(b.Attendees) == 0 })...)
	}
	return out, why
}
