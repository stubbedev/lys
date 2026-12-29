package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/hexcolor"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
	"github.com/stubbedev/lys/lib/itemsync/vdir"
)

// Calendars are all calendars.
func (s *Service) Calendars(ctx context.Context) ([]calendarapi.Calendar, error) {
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	usual, err := s.usual(ctx, all)
	if err != nil {
		return nil, err
	}
	out := make([]calendarapi.Calendar, len(all))
	for i, c := range all {
		out[i] = calendarapi.Calendar{
			ID: c.ID, Kind: c.Kind, Look: c.Look, Account: c.Account, Holds: c.Holds, ReadOnly: c.ReadOnly, Teller: c.Teller,
			ForEvents: c.ID == usual.Events, ForTodos: c.ID == usual.Todos,
		}
		if c.Kind == calendarapi.Folder || c.Kind == calendarapi.Subscription {
			out[i].Place = c.Place
		}
		if at, ok := s.keeper.Standing(c.ID); ok {
			out[i].State, out[i].Error, out[i].Waiting = at.State, at.Failure, at.Waiting
		}
	}
	return out, nil
}

// usual are the calendars new entries go to: those chosen, or else the first
// that take them.
func (s *Service) usual(ctx context.Context, all []store.Calendar) (store.Usual, error) {
	chosen, err := s.store.Usual(ctx)
	if err != nil {
		return store.Usual{}, err
	}
	pick := func(id calendarapi.CalendarID, takes func(calendarapi.Holds) bool) calendarapi.CalendarID {
		can := func(c store.Calendar) bool { return !c.ReadOnly && takes(c.Holds) }
		if slices.ContainsFunc(all, func(c store.Calendar) bool { return c.ID == id && can(c) }) {
			return id
		}
		if at := slices.IndexFunc(all, can); at >= 0 {
			return all[at].ID
		}
		return ""
	}
	return store.Usual{
		Events: pick(chosen.Events, func(h calendarapi.Holds) bool { return h.Events }),
		Todos:  pick(chosen.Todos, func(h calendarapi.Holds) bool { return h.Todos }),
	}, nil
}

// known is the calendar of an ID.
func (s *Service) known(ctx context.Context, id calendarapi.CalendarID) (store.Calendar, []store.Calendar, error) {
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return store.Calendar{}, nil, err
	}
	at := slices.IndexFunc(all, func(c store.Calendar) bool { return c.ID == id })
	if at < 0 {
		return store.Calendar{}, nil, calendarapi.ErrNoSuchCalendar.Errorf("no such calendar: %q", id)
	}
	return all[at], all, nil
}

// checkLook refuses a look that cannot be shown.
func checkLook(name, color string) error {
	if name == "" {
		return dbusx.ErrInvalidArgs.Errorf("a calendar needs a name")
	}
	if _, ok := hexcolor.Parse(color); !ok && color != "" {
		return dbusx.ErrInvalidArgs.Errorf("the colour %q: want one such as #3584e4", color)
	}
	return nil
}

// AddCalendar adds a calendar and syncs it.
func (s *Service) AddCalendar(ctx context.Context, n calendarapi.NewCalendar) (calendarapi.AddedCalendar, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return calendarapi.AddedCalendar{}, err
	}
	defer release()
	c, err := s.newCalendar(ctx, n)
	if err != nil {
		return calendarapi.AddedCalendar{}, err
	}
	if err := s.add(ctx, c); err != nil {
		return calendarapi.AddedCalendar{}, err
	}
	return calendarapi.AddedCalendar{ID: c.ID, Undo: s.undoing.Add(func(ctx context.Context) (undo, error) { return s.remove(ctx, c) })}, nil
}

func (s *Service) newCalendar(ctx context.Context, n calendarapi.NewCalendar) (store.Calendar, error) {
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return store.Calendar{}, err
	}
	c := store.Calendar{
		ID: calendarapi.CalendarID(s.cfg.NewID()), Kind: n.Kind, Account: n.Account, Place: n.Place, Holds: n.Holds, Teller: calendarapi.Asked,
		Look: calendarapi.Look{Name: n.Name, Color: n.Color, Shown: true, Order: nextOrder(all)},
	}
	if c.Holds == (calendarapi.Holds{}) {
		c.Holds = calendarapi.Holds{Events: true, Todos: true}
	}
	if c.Look.Color == "" {
		c.Look.Color = paletteColor(len(all))
	}
	if (n.Kind == calendarapi.Folder || n.Kind == calendarapi.Subscription) && slices.ContainsFunc(all, func(k store.Calendar) bool { return k.Kind == n.Kind && k.Place == n.Place }) {
		return store.Calendar{}, dbusx.ErrInvalidArgs.Errorf("the calendar at %s is there already", n.Place)
	}
	switch n.Kind {
	case calendarapi.Local:
		c.Place, c.Account = "", ""
	case calendarapi.Folder:
		f := vdir.New(n.Place, icsFiles())
		if _, err := f.Changes(ctx, ""); err != nil {
			return store.Calendar{}, dbusx.ErrInvalidArgs.Errorf("%v", err)
		}
		name, color, err := f.Said()
		if err != nil {
			return store.Calendar{}, err
		}
		if n.Name == "" {
			c.Look.Name = name
		}
		if _, ok := hexcolor.Parse(color); ok && n.Color == "" {
			c.Look.Color = color
		}
		c.Account = ""
	case calendarapi.Subscription:
		u, err := source.ParseAddress(n.Place)
		if err != nil {
			return store.Calendar{}, dbusx.ErrInvalidArgs.Errorf("%v", err)
		}
		if c.Look.Name == "" {
			c.Look.Name = u.Host
		}
		c.ReadOnly, c.Account = true, ""
	case calendarapi.Online:
	default:
		return store.Calendar{}, dbusx.ErrInvalidArgs.Errorf("a calendar of the kind %q, which there is none of", n.Kind)
	}
	if err := checkLook(c.Look.Name, c.Look.Color); err != nil {
		return store.Calendar{}, err
	}
	if n.Kind == calendarapi.Online {
		a, err := s.account(n.Account)
		if err != nil {
			return store.Calendar{}, err
		}
		wanted := []calendarapi.Holds{n.Holds}
		if n.Holds == (calendarapi.Holds{}) {
			wanted = []calendarapi.Holds{c.Holds, {Events: true}, {Todos: true}}
		}
		server, holds := a.taking(wanted)
		if server == nil {
			return store.Calendar{}, calendarapi.ErrNotHeld.Errorf("the account has no server for a calendar such as %s", c.Look.Name)
		}
		c.Holds = holds
		made, err := server.Make(ctx, c.Look.Name, c.Look.Color, c.Holds)
		if err != nil {
			return store.Calendar{}, err
		}
		c.Place, c.Teller = made.Place, made.Teller
	}
	return c, nil
}

// add keeps and syncs a calendar.
func (s *Service) add(ctx context.Context, c store.Calendar) error {
	if err := s.store.AddCalendar(ctx, c); err != nil {
		return err
	}
	if err := s.open(ctx, c); err != nil {
		return errors.Join(err, s.store.Forget(ctx, c.ID))
	}
	s.tellCalendars()
	return nil
}

// ContactsChanged reads the birthdays of the contacts again. Their calendar is
// there from the first birthday on.
func (s *Service) ContactsChanged(ctx context.Context) error {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return err
	}
	defer release()
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return err
	}
	if at := slices.IndexFunc(all, func(c store.Calendar) bool { return c.Kind == calendarapi.Contacts }); at >= 0 {
		s.keeper.Kick(all[at].ID)
		return nil
	}
	days, err := s.cfg.Contacts.Days(ctx)
	if err != nil || len(days) == 0 {
		return err
	}
	return s.add(ctx, store.Calendar{
		ID: calendarapi.CalendarID(s.cfg.NewID()), Kind: calendarapi.Contacts, Holds: calendarapi.Holds{Events: true}, ReadOnly: true, Teller: calendarapi.Asked,
		Look: calendarapi.Look{Name: s.cfg.ContactsName, Color: paletteColor(len(all)), Shown: true, Order: nextOrder(all)},
	})
}

// remove hides a calendar. It is deleted once that cannot be undone any more.
func (s *Service) remove(ctx context.Context, c store.Calendar) (undo, error) {
	if err := s.store.Remove(ctx, c.ID); err != nil {
		return nil, refusal(err)
	}
	s.keeper.Shut(c.ID)
	s.keepRemoved(c.ID, true)
	s.tellCalendars()
	s.tellEntries(c.ID)
	return func(ctx context.Context) (undo, error) { return s.restore(ctx, c) }, nil
}

func (s *Service) restore(ctx context.Context, c store.Calendar) (undo, error) {
	if err := s.store.Restore(ctx, c.ID); err != nil {
		return nil, refusal(err)
	}
	s.keepRemoved(c.ID, false)
	if err := s.open(ctx, c); err != nil {
		return nil, err
	}
	s.tellCalendars()
	s.tellEntries(c.ID)
	return func(ctx context.Context) (undo, error) { return s.remove(ctx, c) }, nil
}

// removable is how long a calendar on a server is kept there after it was
// removed, for the user to change their mind.
const removable = time.Minute

// RemoveCalendar takes a calendar away. There is always one of lys' own. What an
// account has is deleted there, as far as r goes.
func (s *Service) RemoveCalendar(ctx context.Context, id calendarapi.CalendarID, r calendarapi.Reach) (calendarapi.Token, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	c, all, err := s.known(ctx, id)
	if err != nil {
		return "", err
	}
	if c.Kind == calendarapi.Local && !slices.ContainsFunc(all, func(k store.Calendar) bool { return k.Kind == calendarapi.Local && k.ID != id }) {
		return "", dbusx.ErrRefused.Errorf("%s is the only calendar kept on this computer alone, and one stays", c.Look.Name)
	}
	if c.Kind == calendarapi.Online && c.ReadOnly || c.Kind == calendarapi.Contacts {
		return "", calendarapi.ErrReadOnly
	}
	if c.Kind == calendarapi.Online {
		if err := s.emptying(ctx, id, r); err != nil {
			return "", err
		}
	}
	back, err := s.remove(ctx, c)
	if err != nil {
		return "", err
	}
	token := s.undoing.Add(back)
	if c.Kind == calendarapi.Online {
		s.work.Go(func() {
			select {
			case <-s.life.Done():
			case <-s.cfg.After(removable):
				release, err := s.turns.Begin(s.life)
				if err != nil {
					return
				}
				defer release()
				if _, still := s.undoing.Take(token); !still {
					return
				}
				s.keepRemoved(id, false)
				if err := s.purge(s.life, c.Account); err != nil {
					s.log(err)
				}
			}
		})
	}
	return token, nil
}

// keepRemoved notes whether a removed calendar may come back.
func (s *Service) keepRemoved(id calendarapi.CalendarID, may bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if may {
		s.removing[id] = true
	} else {
		delete(s.removing, id)
	}
}

// purge deletes the calendars that were removed and cannot come back: those of
// an account, whose server has them deleted first, or, for "", all others.
func (s *Service) purge(ctx context.Context, account string) error {
	removed, err := s.store.Removed(ctx)
	if err != nil {
		return err
	}
	for _, c := range removed {
		s.mu.Lock()
		stays := s.removing[c.ID]
		s.mu.Unlock()
		if c.Account != account || stays {
			continue
		}
		if c.Kind == calendarapi.Online {
			server, err := s.server(c)
			if err == nil {
				err = server.Remove(ctx, c.Place)
			}
			if err != nil {
				return err
			}
		}
		if err := s.store.Forget(ctx, c.ID); err != nil {
			return err
		}
	}
	return nil
}

// SetLook changes how a calendar looks.
func (s *Service) SetLook(ctx context.Context, id calendarapi.CalendarID, from, to calendarapi.Look) (calendarapi.Token, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	back, err := s.setLook(ctx, id, from, to)
	if err != nil {
		return "", err
	}
	return s.undoing.Add(back), nil
}

func (s *Service) setLook(ctx context.Context, id calendarapi.CalendarID, from, to calendarapi.Look) (undo, error) {
	c, _, err := s.known(ctx, id)
	if err != nil {
		return nil, err
	}
	was := c.Look
	set(&c.Look.Name, from.Name, to.Name)
	set(&c.Look.Color, from.Color, to.Color)
	set(&c.Look.Shown, from.Shown, to.Shown)
	set(&c.Look.Order, from.Order, to.Order)
	if err := checkLook(c.Look.Name, c.Look.Color); err != nil {
		return nil, err
	}
	if c.Kind == calendarapi.Online && (c.Look.Name != was.Name || c.Look.Color != was.Color) {
		server, err := s.server(c)
		if err != nil {
			return nil, err
		}
		if err := server.Restyle(ctx, c.Place, c.Look.Name, c.Look.Color); err != nil {
			return nil, err
		}
	}
	if err := s.store.SetCalendar(ctx, c); err != nil {
		return nil, refusal(err)
	}
	s.tellCalendars()
	s.tellEntries(id)
	return func(ctx context.Context) (undo, error) { return s.setLook(ctx, id, c.Look, was) }, nil
}

// set has a field be to where that is other than from.
func set[T comparable](field *T, from, to T) {
	if from != to {
		*field = to
	}
}

// SetDefault has new entries go to a calendar.
func (s *Service) SetDefault(ctx context.Context, id calendarapi.CalendarID, of calendarapi.Holds) (calendarapi.Token, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	c, all, err := s.known(ctx, id)
	if err != nil {
		return "", err
	}
	if c.ReadOnly {
		return "", calendarapi.ErrReadOnly
	}
	if of.Events && !c.Holds.Events || of.Todos && !c.Holds.Todos || of == (calendarapi.Holds{}) {
		return "", calendarapi.ErrNotHeld
	}
	was, err := s.usual(ctx, all)
	if err != nil {
		return "", err
	}
	to := was
	if of.Events {
		to.Events = id
	}
	if of.Todos {
		to.Todos = id
	}
	back, err := s.setUsual(ctx, was, to)
	if err != nil {
		return "", err
	}
	return s.undoing.Add(back), nil
}

func (s *Service) setUsual(ctx context.Context, from, to store.Usual) (undo, error) {
	for _, u := range [...]struct {
		from, to calendarapi.CalendarID
		todos    bool
	}{{from.Events, to.Events, false}, {from.Todos, to.Todos, true}} {
		if u.from == u.to || u.to == "" {
			continue
		}
		if err := s.store.SetUsual(ctx, u.to, u.todos); err != nil {
			return nil, refusal(err)
		}
	}
	s.tellCalendars()
	return func(ctx context.Context) (undo, error) { return s.setUsual(ctx, to, from) }, nil
}

// Sync looks at every calendar now and sends what waits.
func (s *Service) Sync(ctx context.Context) error {
	s.followed.LookAll()
	if err := s.keeper.Retry(ctx, s.tellCalendars); err != nil {
		return err
	}
	if err := s.store.RetryLetters(ctx, s.clock.Now()); err != nil {
		return err
	}
	s.send()
	return nil
}

// maxProblems is how many problems are listed.
const maxProblems = 200

// Problems are the changes that did not go as they were made.
func (s *Service) Problems(ctx context.Context) ([]calendarapi.Problem, error) {
	kept, err := s.store.Problems().Last(ctx, maxProblems)
	if err != nil {
		return nil, err
	}
	first, err := s.firstOf(ctx, kept)
	if err != nil {
		return nil, err
	}
	var out []calendarapi.Problem
	for _, p := range kept {
		in := calendarapi.CalendarID(p.Collection)
		if _, shown := s.keeper.Standing(in); !shown {
			continue
		}
		out = append(out, calendarapi.Problem{
			ID: p.ID, Kind: p.Kind, Calendar: in, Entry: first[itemOf{in, p.Item}], Copy: first[itemOf{in, p.Copy}], Summary: p.Title, Text: p.Said, At: p.At.Unix(),
		})
	}
	unsent, err := s.unsent(ctx)
	return append(out, unsent...), err
}

type itemOf struct {
	in   calendarapi.CalendarID
	item itemsync.ID
}

// firstOf are the first entries of the items of problems.
func (s *Service) firstOf(ctx context.Context, problems []sqlstore.Problem) (map[itemOf]int64, error) {
	items := map[calendarapi.CalendarID][]itemsync.ID{}
	for _, p := range problems {
		in := calendarapi.CalendarID(p.Collection)
		items[in] = append(items[in], p.Item, p.Copy)
	}
	first := map[itemOf]int64{}
	for in, names := range items {
		entries, err := s.store.InItems(ctx, in, names)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if of := (itemOf{in, e.Item}); first[of] == 0 {
				first[of] = e.ID
			}
		}
	}
	return first, nil
}

// Settle is done with a problem.
func (s *Service) Settle(ctx context.Context, id int64) error {
	defer s.tellCalendars()
	if id < 0 {
		return s.store.DropLetter(ctx, -id)
	}
	p, err := s.store.Problems().Get(ctx, id)
	if errors.Is(err, sqlstore.ErrSettled) {
		return nil
	}
	if err != nil {
		return err
	}
	if p.Kind == calendarapi.Refused {
		if err := s.keeper.Discard(ctx, calendarapi.CalendarID(p.Collection), p.Item); err != nil {
			return refusal(err)
		}
	}
	return s.store.Problems().Settle(ctx, id)
}
