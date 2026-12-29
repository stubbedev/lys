package service

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/hexcolor"
	"github.com/stubbedev/lys/lib/ical"
)

// server is where the calendars of an account are.
func (s *Service) server(id string) (Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[id]
	if !ok || a.Server == nil {
		return nil, dbusx.ErrUnavailable.Errorf("the account %q is not known yet", id)
	}
	return a.Server, nil
}

// SetAccounts has the user's accounts be accounts: their calendars come, and
// those of an account that is gone go.
func (s *Service) SetAccounts(ctx context.Context, accounts []Account) error {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return err
	}
	defer release()
	var people []ical.Person
	next := map[string]Account{}
	for _, a := range accounts {
		people = append(people, a.People...)
		next[a.ID] = a
	}
	s.mu.Lock()
	s.accounts = next
	s.mu.Unlock()
	s.followed.Stop()
	if err := s.readAs(ctx, s.reader().Zone, people); err != nil {
		return err
	}
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return err
	}
	removed, err := s.store.Removed(ctx)
	if err != nil {
		return err
	}
	for _, c := range slices.Concat(all, removed) {
		if a, ok := next[c.Account]; c.Kind == calendarapi.Online && (!ok || a.Server == nil) {
			if err := s.forget(ctx, c); err != nil {
				return err
			}
		}
	}
	for _, a := range next {
		if a.Server != nil {
			s.followed.Follow(s.life, a.ID, func(ctx context.Context) error { return s.list(ctx, a) })
		}
	}
	s.keeper.KickAccounts()
	s.send()
	return nil
}

// forget is done with a calendar that is gone where it is kept.
func (s *Service) forget(ctx context.Context, c store.Calendar) error {
	s.keeper.Shut(c.ID)
	if err := s.store.Forget(ctx, c.ID); err != nil {
		return err
	}
	s.tellCalendars()
	s.tellEntries(c.ID)
	return nil
}

// Credentials has an account be tried again: it signed in or got a password.
func (s *Service) Credentials(id string) {
	s.followed.Look(id)
	s.keeper.KickAccount(id)
}

// list has the calendars of an account be those its server lists.
func (s *Service) list(ctx context.Context, a Account) error {
	listed, err := a.Server.Collections(ctx)
	if err != nil {
		return err
	}
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return err
	}
	defer release()
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return err
	}
	removed, err := s.store.Removed(ctx)
	if err != nil {
		return err
	}
	at := func(in []store.Calendar, place string) int {
		return slices.IndexFunc(in, func(c store.Calendar) bool { return c.Account == a.ID && c.Place == place })
	}
	for _, col := range listed {
		if at(removed, col.Place) >= 0 {
			continue
		}
		if i := at(all, col.Place); i >= 0 {
			if err := s.styled(ctx, all[i], col); err != nil {
				return err
			}
			continue
		}
		c := store.Calendar{
			ID: calendarapi.CalendarID(s.cfg.NewID()), Kind: calendarapi.Online, Account: a.ID, Place: col.Place, Holds: col.Holds, ReadOnly: col.ReadOnly,
			Look: calendarapi.Look{Name: col.Name, Color: color(col.Color, len(all)), Shown: true, Order: nextOrder(all)},
		}
		if err := s.add(ctx, c); err != nil {
			return err
		}
		all = append(all, c)
	}
	for _, c := range all {
		if c.Account != a.ID || c.Kind != calendarapi.Online || slices.ContainsFunc(listed, func(col source.Collection) bool { return col.Place == c.Place }) {
			continue
		}
		if at, ok := s.keeper.Standing(c.ID); ok && at.Waiting > 0 {
			continue
		}
		if err := s.forget(ctx, c); err != nil {
			return err
		}
	}
	return s.purge(ctx, a.ID)
}

func color(c string, n int) string {
	if _, ok := hexcolor.Parse(c); ok {
		return c
	}
	return paletteColor(n)
}

// styled has a calendar be as its server says.
func (s *Service) styled(ctx context.Context, c store.Calendar, col source.Collection) error {
	is := c
	is.Holds, is.ReadOnly = col.Holds, col.ReadOnly
	if col.Name != "" {
		is.Look.Name = col.Name
	}
	if _, ok := hexcolor.Parse(col.Color); ok {
		is.Look.Color = col.Color
	}
	if is == c {
		return nil
	}
	if err := s.store.SetCalendar(ctx, is); err != nil {
		return err
	}
	s.tellCalendars()
	return nil
}

// me is who the user is in an account, or, where that says nobody or is "", in
// the first that does.
func (s *Service) me(account string) (ical.Person, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.accounts[account]; ok && len(a.People) > 0 {
		return a.People[0], nil
	}
	if len(s.people) > 0 {
		return s.people[0], nil
	}
	return ical.Person{}, calendarapi.ErrNoAddress
}
