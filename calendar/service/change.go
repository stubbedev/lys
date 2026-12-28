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
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
)

// step is what a change makes of one item: nil before for one it makes, nil
// after for one it deletes.
type step struct {
	calendar      calendarapi.CalendarID
	item          itemsync.ID
	before, after *itemsync.Content
}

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
	return slices.IndexFunc(d.steps, func(s step) bool { return s.calendar == e.Calendar && s.item == e.Item })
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
		d.steps = append(d.steps, step{calendar: e.Calendar, item: e.Item, before: &e.Content})
		d.files = append(d.files, nil)
	}
	d.files[at] = file
	if tell {
		d.told = append(d.told, told{at, e.Series.UID})
	}
}

// add makes an item.
func (d *draft) add(to calendarapi.CalendarID, file *ical.Calendar, tell bool) {
	d.steps, d.files = append(d.steps, step{calendar: to}), append(d.files, file)
	if tell {
		d.told = append(d.told, told{len(d.steps) - 1, file.Entries()[0].UID})
	}
}

func (d *draft) done() change {
	for i, f := range d.files {
		d.steps[i].after = contentOf(f)
	}
	d.steps = slices.Clone(d.steps)
	return d.change
}

// lettersOf are what tells the guests of a change.
func (s *Service) lettersOf(c change) ([]Letter, error) {
	out := slices.Clone(c.letters)
	now := s.clock.Now()
	for _, t := range c.told {
		st := c.steps[t.step]
		from, err := s.read(st.before)
		if err != nil {
			return nil, err
		}
		to, err := s.read(st.after)
		if err != nil {
			return nil, err
		}
		o, err := s.opened(st.calendar)
		if err != nil {
			return nil, err
		}
		more, err := letters(o.account, s.reader().Me, ical.Matter{UID: t.uid, Now: now}, from, to)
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
	mail, err := s.lettersOf(c)
	if err != nil {
		return change{}, nil, err
	}
	if c.steps, err = s.write(ctx, c.steps); err != nil {
		return change{}, nil, err
	}
	sent, err := s.queue(ctx, mail)
	if err != nil {
		return change{}, nil, err
	}
	return c, func(ctx context.Context) (undo, error) { return s.revert(ctx, c, sent) }, nil
}

// write takes steps, all or, as far as nothing else fails besides, none, and
// gives them with the items they made.
func (s *Service) write(ctx context.Context, steps []step) ([]step, error) {
	steps = slices.Clone(steps)
	made := map[calendarapi.CalendarID][]int{}
	var order []calendarapi.CalendarID
	for i, st := range steps {
		if _, err := s.opened(st.calendar); err != nil {
			return nil, err
		}
		if st.item == "" {
			if made[st.calendar] == nil {
				order = append(order, st.calendar)
			}
			made[st.calendar] = append(made[st.calendar], i)
		}
	}
	var taken []step
	failed := func(err error) ([]step, error) {
		ctx := context.WithoutCancel(ctx)
		for _, st := range slices.Backward(taken) {
			if _, back := s.take(ctx, step{st.calendar, st.item, st.after, st.before}); back != nil {
				err = errors.Join(err, back)
			}
		}
		return nil, err
	}
	for _, id := range order {
		o, err := s.opened(id)
		if err != nil {
			return failed(err)
		}
		contents := make([]itemsync.Content, len(made[id]))
		for i, at := range made[id] {
			contents[i] = *steps[at].after
		}
		items, err := o.engine.CreateAll(ctx, contents...)
		if err != nil {
			return failed(err)
		}
		for i, at := range made[id] {
			steps[at].item = items[i]
			taken = append(taken, steps[at])
		}
	}
	for i, st := range steps {
		if slices.ContainsFunc(taken, func(t step) bool { return t.calendar == st.calendar && t.item == st.item }) {
			continue
		}
		item, err := s.take(ctx, st)
		if err != nil {
			return failed(err)
		}
		steps[i].item = item
		taken = append(taken, steps[i])
	}
	return steps, nil
}

// take takes a step of an item that has a name.
func (s *Service) take(ctx context.Context, st step) (itemsync.ID, error) {
	o, err := s.opened(st.calendar)
	if err != nil {
		return "", err
	}
	switch {
	case st.after == nil && st.before == nil:
		return st.item, nil
	case st.after == nil:
		return st.item, o.engine.Delete(ctx, st.item, *st.before)
	case st.before == nil:
		return o.engine.Edit(ctx, st.item, *st.after, *st.after)
	default:
		return o.engine.Edit(ctx, st.item, *st.before, *st.after)
	}
}

// revert undoes c, whose letters were sent. Guests that were not told yet are
// not, and others are told that it is as it was.
func (s *Service) revert(ctx context.Context, c change, sent []int64) (undo, error) {
	if err := s.unchanged(ctx, c.steps); err != nil {
		return nil, err
	}
	unsent := len(sent) == 0
	if !unsent {
		var err error
		if unsent, err = s.store.Unsend(ctx, sent); err != nil {
			return nil, err
		}
	}
	back := change{steps: make([]step, len(c.steps))}
	for i, st := range c.steps {
		back.steps[i] = step{st.calendar, st.item, st.after, st.before}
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
	from, err := s.read(st.before)
	if err != nil {
		return err
	}
	to, err := s.read(st.after)
	if err != nil || from == nil || to == nil {
		return err
	}
	st.after = contentOf(to.Newer(ical.Matter{UID: uid, Now: s.clock.Now()}, from))
	return nil
}

// unchanged refuses to undo steps whose items hold something else since that
// undoing them would lose.
func (s *Service) unchanged(ctx context.Context, steps []step) error {
	byCalendar := map[calendarapi.CalendarID][]itemsync.ID{}
	for _, st := range steps {
		byCalendar[st.calendar] = append(byCalendar[st.calendar], st.item)
	}
	for id, items := range byCalendar {
		if _, err := s.opened(id); err != nil {
			return err
		}
		entries, err := s.store.InItems(ctx, id, items)
		if err != nil {
			return err
		}
		for _, st := range steps {
			if st.calendar != id {
				continue
			}
			at := slices.IndexFunc(entries, func(e store.Entry) bool { return e.Item == st.item })
			if !s.revertible(st, at, entries) {
				return calendarapi.ErrChanged
			}
		}
	}
	return nil
}

func (s *Service) revertible(st step, at int, entries []store.Entry) bool {
	switch {
	case st.after == nil:
		return at < 0
	case at < 0:
		return false
	case entries[at].Content == *st.after:
		return true
	case st.before == nil:
		return false
	}
	_, ok := s.cfg.Rules.Merge(*st.after, *st.before, entries[at].Content)
	return ok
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
	entries, err := s.store.InItems(ctx, st.calendar, []itemsync.ID{st.item})
	if err != nil {
		return calendarapi.Changed{}, err
	}
	out := calendarapi.Changed{Undo: s.undoing.add(u)}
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

// alter changes an entry to, and has the change be made. It gives the step that
// has the time that was changed.
func (s *Service) alter(e store.Entry, o ical.Occurrence, scope ical.Scope, to ical.Entry, tell bool) (change, int, string, error) {
	at := s.edit(e, o, scope)
	edited, err := e.File.Change(at, to)
	if err != nil {
		return change{}, 0, "", err
	}
	var d draft
	d.set(e, edited.Calendar, tell)
	if edited.Later == nil {
		return d.done(), 0, e.Series.UID, nil
	}
	d.add(e.Calendar, edited.Later, tell)
	return d.done(), 1, at.NewUID, nil
}
