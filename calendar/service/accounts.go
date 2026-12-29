package service

import (
	"cmp"
	"context"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/hexcolor"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
)

// having is which server of the account has a place, the first that does, -1 for
// none.
func (a Account) having(place string) int {
	return slices.IndexFunc(a.Servers, func(s Server) bool { return s.Has(place) })
}

// taking is the first server of the account that takes a calendar of the first
// of holds that any does, nil for none.
func (a Account) taking(holds []calendarapi.Holds) (Server, calendarapi.Holds) {
	for _, h := range holds {
		for _, server := range a.Servers {
			if takes := server.Takes(); (takes.Events || !h.Events) && (takes.Todos || !h.Todos) {
				return server, h
			}
		}
	}
	return nil, calendarapi.Holds{}
}

// account is the account of an ID, once its servers are known.
func (s *Service) account(id string) (Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[id]
	if !ok || len(a.Servers) == 0 {
		return Account{}, dbusx.ErrUnavailable.Errorf("the account %q is not known yet", id)
	}
	return a, nil
}

// server is where a calendar of an account is.
func (s *Service) server(c store.Calendar) (Server, error) {
	a, err := s.account(c.Account)
	if err != nil {
		return nil, err
	}
	at := a.having(c.Place)
	if at < 0 {
		return nil, dbusx.ErrUnavailable.Errorf("the account %q has no server for %s", c.Account, c.Look.Name)
	}
	return a.Servers[at], nil
}

// lookedFor names the look at one server of an account.
func lookedFor(account string, server int) string { return account + "/" + strconv.Itoa(server) }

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
		if c.Kind == calendarapi.Online && next[c.Account].having(c.Place) < 0 {
			if err := s.forget(ctx, c); err != nil {
				return err
			}
		}
	}
	for _, a := range next {
		for i := range a.Servers {
			s.followed.Follow(s.life, lookedFor(a.ID, i), func(ctx context.Context) error { return s.list(ctx, a, i) }, func() { s.tellAccount(a.ID) })
		}
		s.tellAccount(a.ID)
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

// Use is what an account is used for, as far as the calendars go.
type Use int

const (
	Events Use = iota
	Todos
)

func (u Use) in(h calendarapi.Holds) bool {
	if u == Todos {
		return h.Todos
	}
	return h.Events
}

// tellAccount says how what an account is used for stands.
func (s *Service) tellAccount(id string) {
	s.telling.Lock()
	defer s.telling.Unlock()
	s.mu.Lock()
	a, ok := s.accounts[id]
	s.mu.Unlock()
	if !ok {
		return
	}
	all, err := s.store.Calendars(s.life)
	if err != nil {
		s.log(err)
		return
	}
	for _, use := range [...]Use{Events, Todos} {
		var lists, calendars []keeper.Standing
		for i, server := range a.Servers {
			if !use.in(server.Takes()) {
				continue
			}
			if at, ok := s.followed.Standing(lookedFor(id, i)); ok {
				lists = append(lists, at)
			}
			for _, c := range all {
				if at, ok := s.keeper.Standing(c.ID); ok && c.Account == id && use.in(c.Holds) && a.having(c.Place) == i {
					calendars = append(calendars, at)
				}
			}
		}
		if len(lists) > 0 {
			s.cfg.Stands(id, use, keeper.Together(lists, calendars))
		}
	}
}

// SyncAccount has an account be looked at now, as after it signed in or got a
// password.
func (s *Service) SyncAccount(id string) {
	s.mu.Lock()
	servers := len(s.accounts[id].Servers)
	s.mu.Unlock()
	for i := range servers {
		s.followed.Look(lookedFor(id, i))
	}
	s.keeper.KickAccount(id)
}

// list has the calendars of a server of an account be those it lists.
func (s *Service) list(ctx context.Context, a Account, of int) error {
	listed, err := a.Servers[of].Collections(ctx)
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
			ID: calendarapi.CalendarID(s.cfg.NewID()), Kind: calendarapi.Online, Account: a.ID, Place: col.Place, Holds: col.Holds, ReadOnly: col.ReadOnly, Teller: col.Teller,
			Look: calendarapi.Look{Name: col.Name, Color: color(cmp.Or(col.Color, col.Tint), len(all)), Shown: true, Order: nextOrder(all)},
		}
		if err := s.add(ctx, c); err != nil {
			return err
		}
		all = append(all, c)
	}
	for _, c := range all {
		if c.Account != a.ID || c.Kind != calendarapi.Online || a.having(c.Place) != of || slices.ContainsFunc(listed, func(col source.Collection) bool { return col.Place == c.Place }) {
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
	is.Holds, is.ReadOnly, is.Teller = col.Holds, col.ReadOnly, col.Teller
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
