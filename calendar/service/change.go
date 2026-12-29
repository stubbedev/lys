package service

import (
	"context"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/keeper"
	"github.com/stubbedev/lys/lib/mediatype"
)

// step is what a change makes of one item.
type step = keeper.Step[calendarapi.CalendarID]

// told is the entry of a UID of a step whose guests are told, by its index.
type told struct {
	step int
	uid  string
}

// change is what is done to several items at once.
type change struct {
	steps []step
	told  []told
	// letters are those besides what told makes, an answer.
	letters []Letter
}

func contentOf(c *ical.Calendar) *itemsync.Content {
	if c == nil {
		return nil
	}
	return &itemsync.Content{Type: mediatype.Calendar, Data: string(c.Encode())}
}

func (s *Service) read(c *itemsync.Content) (*ical.Calendar, error) {
	if c == nil {
		return nil, nil
	}
	return ical.Read([]byte(c.Data), s.reader().Zone)
}

// draft is a change that is being made of entries, several of which may be in
// one item.
type draft struct {
	change
	files []*ical.Calendar
}

func (d *draft) find(e store.Entry) int {
	return slices.IndexFunc(d.steps, func(s step) bool { return s.In == e.Calendar && s.Item == e.Item })
}

// file is the item of an entry, as it is by now.
func (d *draft) file(e store.Entry) *ical.Calendar {
	if at := d.find(e); at >= 0 {
		return d.files[at]
	}
	return e.File
}

// set has the item of an entry be file, nil for gone, and its guests told if
// tell.
func (d *draft) set(e store.Entry, file *ical.Calendar, tell bool) {
	at := d.find(e)
	if at < 0 {
		at = len(d.steps)
		d.steps = append(d.steps, step{In: e.Calendar, Item: e.Item, Before: &e.Content})
		d.files = append(d.files, nil)
	}
	d.files[at] = file
	if tell {
		d.told = append(d.told, told{at, e.Series.UID})
	}
}

// add makes an item, which is the user's own whatever it is a copy of.
func (d *draft) add(to calendarapi.CalendarID, file *ical.Calendar, tell bool) {
	d.steps, d.files = append(d.steps, step{In: to}), append(d.files, file.Unassigned())
	if tell {
		d.told = append(d.told, told{len(d.steps) - 1, file.Entries()[0].UID})
	}
}

func (d *draft) done() change {
	for i, f := range d.files {
		d.steps[i].After = contentOf(f)
	}
	d.steps = slices.Clone(d.steps)
	return d.change
}

// lettersOf are what tells the guests of a change, but for those that a server
// tells.
func (s *Service) lettersOf(ctx context.Context, c change) ([]Letter, error) {
	out := slices.Clone(c.letters)
	if len(c.told) == 0 {
		return out, nil
	}
	by, err := s.tellers(ctx)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	for _, t := range c.told {
		st := c.steps[t.step]
		if by[st.In] != calendarapi.Asked {
			continue
		}
		from, err := s.read(st.Before)
		if err != nil {
			return nil, err
		}
		to, err := s.read(st.After)
		if err != nil {
			return nil, err
		}
		more, err := letters(s.keeper.Account(st.In), s.reader().Me, ical.Matter{UID: t.uid, Now: now}, from, to)
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

// commit makes a change, tells its guests, and gives it as it was made, the
// items it made named, with what undoes it.
func (s *Service) commit(ctx context.Context, c change) (change, undo, error) {
	mail, err := s.lettersOf(ctx, c)
	if err != nil {
		return change{}, nil, err
	}
	if c.steps, err = s.keeper.Write(ctx, c.steps); err != nil {
		return change{}, nil, err
	}
	sent, err := s.queue(ctx, mail)
	if err != nil {
		return change{}, nil, err
	}
	if err := s.tellLacks(ctx, c.steps); err != nil {
		s.log(err)
	}
	return c, func(ctx context.Context) (undo, error) { return s.revert(ctx, c, sent) }, nil
}

// revert undoes c, whose letters were sent. Guests that were not told yet are
// not, and others are told that it is as it was.
func (s *Service) revert(ctx context.Context, c change, sent []int64) (undo, error) {
	if err := s.unchanged(ctx, c.steps); err != nil {
		return nil, err
	}
	by, err := s.tellers(ctx)
	if err != nil {
		return nil, err
	}
	unsent := !slices.ContainsFunc(c.told, func(t told) bool { return by[c.steps[t.step].In] != calendarapi.Asked })
	if unsent && len(sent) > 0 {
		if unsent, err = s.store.Unsend(ctx, sent); err != nil {
			return nil, err
		}
	}
	back := change{steps: make([]step, len(c.steps))}
	for i, st := range c.steps {
		back.steps[i] = st.Back()
	}
	if !unsent {
		back.told = c.told
		for _, t := range c.told {
			if err := s.renew(&back.steps[t.step], t.uid); err != nil {
				return nil, err
			}
		}
	}
	done, forth, err := s.commit(ctx, back)
	if err != nil {
		return nil, err
	}
	if !unsent {
		return forth, nil
	}
	// What was not told is told once it is done again.
	return func(ctx context.Context) (undo, error) {
		if err := s.unchanged(ctx, done.steps); err != nil {
			return nil, err
		}
		_, back, err := s.commit(ctx, c)
		return back, err
	}, nil
}

// renew has what a step brings back be newer than what guests were told since.
func (s *Service) renew(st *step, uid string) error {
	from, err := s.read(st.Before)
	if err != nil {
		return err
	}
	to, err := s.read(st.After)
	if err != nil || from == nil || to == nil {
		return err
	}
	st.After = contentOf(to.Newer(ical.Matter{UID: uid, Now: s.clock.Now()}, from))
	return nil
}

// unchanged refuses to undo steps whose items hold something else since that
// undoing them would lose.
func (s *Service) unchanged(ctx context.Context, steps []step) error {
	byCalendar := map[calendarapi.CalendarID][]itemsync.ID{}
	for _, st := range steps {
		byCalendar[st.In] = append(byCalendar[st.In], st.Item)
	}
	for id, items := range byCalendar {
		if _, ok := s.keeper.Standing(id); !ok {
			return calendarapi.ErrNoSuchCalendar.Errorf("no such calendar: %q", id)
		}
		entries, err := s.store.InItems(ctx, id, items)
		if err != nil {
			return err
		}
		for _, st := range steps {
			if st.In != id {
				continue
			}
			var held *itemsync.Content
			if at := slices.IndexFunc(entries, func(e store.Entry) bool { return e.Item == st.Item }); at >= 0 {
				held = &entries[at].Content
			}
			if !st.Revertible(s.cfg.Rules, held) {
				return calendarapi.ErrChanged
			}
		}
	}
	return nil
}

// entry is what a key names: an entry of a kind of a calendar that can be
// changed, and the time of it.
func (s *Service) entry(ctx context.Context, k calendarapi.Key, kind store.Kind) (store.Entry, ical.Occurrence, error) {
	found, err := s.store.ByID(ctx, k.Entry)
	if err != nil {
		return store.Entry{}, ical.Occurrence{}, err
	}
	if len(found) == 0 || found[0].Series.Todo != bool(kind) {
		return store.Entry{}, ical.Occurrence{}, calendarapi.ErrNoSuchEntry
	}
	if err := s.writable(ctx, found[0].Calendar); err != nil {
		return store.Entry{}, ical.Occurrence{}, err
	}
	o, err := s.timeOf(found[0], k)
	return found[0], o, err
}

// timeOf is the time of an entry that a key names. That of one that does not
// repeat is its only one, wherever it was moved.
func (s *Service) timeOf(e store.Entry, k calendarapi.Key) (ical.Occurrence, error) {
	at, err := k.Time.Parse(s.reader().Zone)
	if err != nil {
		return ical.Occurrence{}, dbusx.ErrInvalidArgs.Errorf("%v", err)
	}
	o, ok := e.Series.At(at)
	if !ok && !e.Series.Entry.Repeats() {
		o, ok = s.nearest(e)
	}
	if !ok {
		return ical.Occurrence{}, calendarapi.ErrNoSuchEntry
	}
	return o, nil
}

// writable refuses a calendar that cannot be changed.
func (s *Service) writable(ctx context.Context, id calendarapi.CalendarID) error {
	c, _, err := s.known(ctx, id)
	if err != nil {
		return err
	}
	if c.ReadOnly {
		return calendarapi.ErrReadOnly.Errorf("%s cannot be changed", c.Look.Name)
	}
	return nil
}

// target is the calendar that a new entry of a kind goes to: that of an ID, or
// the usual one for "".
func (s *Service) target(ctx context.Context, id calendarapi.CalendarID, kind store.Kind) (store.Calendar, error) {
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return store.Calendar{}, err
	}
	if id == "" {
		usual, err := s.usual(ctx, all)
		if err != nil {
			return store.Calendar{}, err
		}
		if id = usual.Events; kind == store.Todos {
			id = usual.Todos
		}
	}
	at := slices.IndexFunc(all, func(c store.Calendar) bool { return c.ID == id })
	switch {
	case at < 0:
		return store.Calendar{}, calendarapi.ErrNoSuchCalendar.Errorf("no such calendar: %q", id)
	case all[at].ReadOnly:
		return store.Calendar{}, calendarapi.ErrReadOnly.Errorf("%s cannot be changed", all[at].Look.Name)
	case kind == store.Events && !all[at].Holds.Events, kind == store.Todos && !all[at].Holds.Todos:
		return store.Calendar{}, calendarapi.ErrNotHeld.Errorf("%s does not take one of these", all[at].Look.Name)
	}
	return all[at], nil
}

// changed is the entry of a UID in the item that a step of done made, at the
// time that starts at start.
func (s *Service) changed(ctx context.Context, done change, at int, uid string, start ical.Moment, u undo) (calendarapi.Changed, error) {
	st := done.steps[at]
	entries, err := s.store.InItems(ctx, st.In, []itemsync.ID{st.Item})
	if err != nil {
		return calendarapi.Changed{}, err
	}
	out := calendarapi.Changed{Undo: s.undoing.Add(u)}
	if i := slices.IndexFunc(entries, func(e store.Entry) bool { return e.Series.UID == uid }); i >= 0 {
		out.Key = keyAt(entries[i], start, s.reader())
	}
	return out, nil
}

// keyAt names the time of an entry that starts at start, or else its first.
func keyAt(e store.Entry, start ical.Moment, r digest.Reader) calendarapi.Key {
	k := calendarapi.Key{Entry: e.ID}
	if e.Series.Todo {
		o, _ := e.Series.Current()
		k.Time = calendarapi.MomentOf(o.ID)
		return k
	}
	at := start.In(r.Zone)
	times := e.Series.Within(at, at.Add(time.Second), calendarapi.MaxTimes)
	if i := slices.IndexFunc(times, func(o ical.Occurrence) bool { return o.Start.Equal(start) }); i >= 0 {
		k.Time = calendarapi.MomentOf(times[i].ID)
	} else if times = e.Series.Within(time.Time{}, time.Time{}, 1); len(times) > 0 {
		k.Time = calendarapi.MomentOf(times[0].ID)
	}
	return k
}

// edit is which times of an entry a change is of.
func (s *Service) edit(e store.Entry, o ical.Occurrence, scope ical.Scope) ical.Edit {
	return ical.Edit{UID: e.Series.UID, ID: o.ID, Scope: scope, Now: s.clock.Now(), NewUID: s.cfg.NewID()}
}

// alter changes an entry of a calendar to, and has the change be made. It gives the step that
// has the time that was changed.
func (s *Service) alter(in store.Calendar, e store.Entry, o ical.Occurrence, scope ical.Scope, to ical.Entry, tell bool) (change, int, string, error) {
	at := s.edit(e, o, scope)
	edited, err := e.File.Change(at, to)
	if err != nil {
		return change{}, 0, "", err
	}
	var d draft
	d.set(e, s.said(in, e.Series.UID, e.File, edited.Calendar, tell), tell)
	if edited.Later == nil {
		return d.done(), 0, e.Series.UID, nil
	}
	d.add(e.Calendar, s.said(in, at.NewUID, nil, edited.Later, tell), tell)
	return d.done(), 1, at.NewUID, nil
}
