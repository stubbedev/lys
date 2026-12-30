package service

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/meeting"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
)

// calendarsByID are the calendars there are, by their ID.
func (s *Service) calendarsByID(ctx context.Context) (map[calendarapi.CalendarID]store.Calendar, error) {
	all, err := s.store.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[calendarapi.CalendarID]store.Calendar, len(all))
	for _, c := range all {
		out[c.ID] = c
	}
	return out, nil
}

// occurrence is a time of an entry as a view shows it.
func (s *Service) occurrence(e store.Entry, o ical.Occurrence, in store.Calendar) calendarapi.Occurrence {
	entry := o.Entry
	return calendarapi.Occurrence{
		Key: calendarapi.Key{Entry: e.ID, Time: calendarapi.MomentOf(o.ID)}, Calendar: e.Calendar, UID: e.Series.UID,
		Summary: entry.Summary, Location: entry.Location, Color: cmp.Or(entry.Color, in.Look.Color),
		Start: calendarapi.MomentOf(o.Start), End: calendarapi.MomentOf(o.End), Status: entry.Status,
		Answer: s.reader().Answer(entry), Guests: int64(len(entry.Attendees)), Free: entry.Free, Private: entry.Privacy != "" && entry.Privacy != ical.Public,
		Repeats: e.Series.Entry.Repeats(), Call: meeting.Of(entry.Location, entry.URL, entry.Description),
	}
}

// timed is a time of an entry.
type timed struct {
	entry store.Entry
	ical.Occurrence
}

// within are the times of the events that are shown in a range, by when they
// start.
func (s *Service) within(ctx context.Context, from, to time.Time) ([]timed, error) {
	if err := calendarapi.CheckRange(from, to); err != nil {
		return nil, err
	}
	entries, err := s.store.Within(ctx, store.Events, from, to)
	if err != nil {
		return nil, err
	}
	var out []timed
	for _, e := range entries {
		for _, o := range e.Series.Within(from, to, calendarapi.MaxTimes) {
			out = append(out, timed{e, o})
		}
	}
	zone := s.reader().Zone
	slices.SortStableFunc(out, func(a, b timed) int {
		return cmp.Or(a.Start.In(zone).Compare(b.Start.In(zone)), b.End.In(zone).Compare(a.End.In(zone)), cmp.Compare(a.entry.ID, b.entry.ID))
	})
	return out, nil
}

func (s *Service) occurrences(ctx context.Context, times []timed) ([]calendarapi.Occurrence, error) {
	in, err := s.calendarsByID(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]calendarapi.Occurrence, len(times))
	for i, t := range times {
		out[i] = s.occurrence(t.entry, t.Occurrence, in[t.entry.Calendar])
	}
	return out, nil
}

// Occurrences are the times of events in a range.
func (s *Service) Occurrences(ctx context.Context, from, to time.Time) ([]calendarapi.Occurrence, error) {
	times, err := s.within(ctx, from, to)
	if err != nil {
		return nil, err
	}
	return s.occurrences(ctx, times)
}

// off reports an entry that does not take the reader's time.
func (s *Service) off(e *ical.Entry) bool {
	return e.Cancelled() || s.reader().Answer(e) == ical.Declined
}

// nextRanges are how far ahead the next event is looked for, one after the
// other: it is mostly near.
var nextRanges = [...]time.Duration{7 * 24 * time.Hour, 62 * 24 * time.Hour, calendarapi.MaxRange}

// Next is the first event to start after a time, none for no such.
func (s *Service) Next(ctx context.Context, after time.Time) ([]calendarapi.Occurrence, error) {
	for _, far := range nextRanges {
		times, err := s.within(ctx, after, after.Add(far))
		if err != nil {
			return nil, err
		}
		for _, t := range times {
			if t.Start.Kind != ical.Day && t.Start.In(s.reader().Zone).After(after) && !s.off(t.Entry) {
				return s.occurrences(ctx, []timed{t})
			}
		}
	}
	return []calendarapi.Occurrence{}, nil
}

func checkKeys(keys []calendarapi.Key) error {
	if len(keys) > calendarapi.MaxKeys {
		return dbusx.ErrInvalidArgs.Errorf("%d entries at once, more than %d", len(keys), calendarapi.MaxKeys)
	}
	return nil
}

// each calls do with the entry of each key of a kind that there is, and its
// time.
func (s *Service) each(ctx context.Context, keys []calendarapi.Key, kind store.Kind, do func(calendarapi.Key, store.Entry, ical.Occurrence)) error {
	if err := checkKeys(keys); err != nil {
		return err
	}
	ids := make([]int64, len(keys))
	for i, k := range keys {
		ids[i] = k.Entry
	}
	entries, err := s.byID(ctx, ids)
	if err != nil {
		return err
	}
	for _, k := range keys {
		e, ok := entries[k.Entry]
		if !ok || e.Series.Todo != bool(kind) {
			continue
		}
		if o, err := s.timeOf(e, k); err == nil {
			do(k, e, o)
		}
	}
	return nil
}

// Details are events in full.
func (s *Service) Details(ctx context.Context, keys []calendarapi.Key) ([]calendarapi.Details, error) {
	in, err := s.calendarsByID(ctx)
	if err != nil {
		return nil, err
	}
	out := []calendarapi.Details{}
	err = s.each(ctx, keys, store.Events, func(k calendarapi.Key, e store.Entry, o ical.Occurrence) {
		d := s.details(o)
		at := in[e.Calendar]
		d.Key, d.Calendar, d.Repeats, d.ReadOnly = k, e.Calendar, e.Series.Entry.Repeats(), at.ReadOnly
		if d.Mine {
			d.Told = s.told(at, d.UID, e.File)
		} else {
			d.Told = s.declines(o) && says(at, d.UID, e.File, true)
		}
		out = append(out, d)
	})
	return out, err
}

// details is what an event says, whatever calendar it is in.
func (s *Service) details(o ical.Occurrence) calendarapi.Details {
	e := o.Shown()
	return calendarapi.Details{
		UID: e.UID, Event: eventOf(e), Organizer: personOf(e.Organizer), Mine: e.Organizer == nil || s.reader().Me(*e.Organizer),
		Answer: s.reader().Answer(o.Entry), Repeats: e.Repeats(), Call: meeting.Of(e.Location, e.URL, e.Description),
	}
}

// maxOfUID is how many entries one UID names: each calendar may have one.
const maxOfUID = 100

// ByUID are the entries of a UID.
func (s *Service) ByUID(ctx context.Context, uid string) ([]calendarapi.Key, error) {
	found, err := s.store.ByUID(ctx, uid, maxOfUID)
	if err != nil {
		return nil, err
	}
	out := make([]calendarapi.Key, len(found))
	for i, e := range found {
		out[i] = calendarapi.Key{Entry: e.ID}
		if o, ok := s.nearest(e); ok {
			out[i].Time = calendarapi.MomentOf(o.ID)
		}
	}
	return out, nil
}

// nearest is the time of an entry that is now or next, or else its first; that
// of a todo is the one that is to be done.
func (s *Service) nearest(e store.Entry) (ical.Occurrence, bool) {
	if e.Series.Todo {
		o, _ := e.Series.Current()
		return o, true
	}
	for _, from := range [...]time.Time{s.clock.Now(), {}} {
		if next := e.Series.Within(from, time.Time{}, 1); len(next) > 0 {
			return next[0], true
		}
	}
	return ical.Occurrence{}, false
}

func checkLimit(limit uint32) int { return int(min(max(limit, 1), calendarapi.MaxFound)) }

// Search finds events by their words, those to come first and then the last.
func (s *Service) Search(ctx context.Context, words string, limit uint32) ([]calendarapi.Occurrence, error) {
	found, err := s.store.Search(ctx, store.Events, words, checkLimit(limit))
	if err != nil {
		return nil, err
	}
	return s.byTime(ctx, found)
}

// Find finds events and todos by their words and goes on as store.Find does:
// what each turn found is in the order of Search and SearchTodos.
func (s *Service) Find(ctx context.Context, words string, limit uint32) (calendarapi.Found, error) {
	turns, instead, err := s.store.Find(ctx, words, checkLimit(limit))
	if err != nil {
		return calendarapi.Found{}, err
	}
	out := calendarapi.Found{Instead: instead}
	for _, turn := range turns {
		events, err := s.byTime(ctx, turn.Events)
		if err != nil {
			return calendarapi.Found{}, err
		}
		todos, err := s.toBeDoneFirst(ctx, turn.Todos)
		if err != nil {
			return calendarapi.Found{}, err
		}
		out.Events, out.Todos = append(out.Events, events...), append(out.Todos, todos...)
	}
	return out, nil
}

// byTime are the next times of events, those to come first and then the last.
func (s *Service) byTime(ctx context.Context, found []store.Entry) ([]calendarapi.Occurrence, error) {
	now, zone := s.clock.Now(), s.reader().Zone
	var next, past []timed
	for _, e := range found {
		o, ok := s.nearest(e)
		switch {
		case !ok:
		case o.End.In(zone).Before(now):
			past = append(past, timed{e, o})
		default:
			next = append(next, timed{e, o})
		}
	}
	byStart := func(a, b timed) int { return a.Start.In(zone).Compare(b.Start.In(zone)) }
	slices.SortStableFunc(next, byStart)
	slices.SortStableFunc(past, func(a, b timed) int { return byStart(b, a) })
	return s.occurrences(ctx, append(next, past...))
}

// AddEvent adds an event.
func (s *Service) AddEvent(ctx context.Context, to calendarapi.CalendarID, e calendarapi.Event, tell bool) (calendarapi.Changed, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	defer release()
	in, err := s.target(ctx, to, store.Events)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	now := s.clock.Now()
	made := ical.Entry{Type: ical.Event, UID: s.cfg.NewID(), Stamp: now, Created: now}
	w := writer{e: &made, zone: s.reader().Zone}
	if err := w.event(calendarapi.Event{}, e, func() (ical.Person, error) { return s.me(in.Account) }); err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	if !tell {
		if err := s.untold(in, made.UID, nil, made.Attendees); err != nil {
			return calendarapi.Changed{}, err
		}
	}
	return s.create(ctx, in, made, tell)
}

// create makes an entry of a calendar.
func (s *Service) create(ctx context.Context, in store.Calendar, e ical.Entry, tell bool) (calendarapi.Changed, error) {
	file, err := ical.New(product, s.reader().Zone, e)
	if err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	var d draft
	d.add(in.ID, s.said(in, e.UID, nil, file, tell), tell)
	return s.make(ctx, d.done(), 0, e.UID, e.Start)
}

// make makes a change, and names the entry of a UID in the step that is at.
func (s *Service) make(ctx context.Context, c change, at int, uid string, start ical.Moment) (calendarapi.Changed, error) {
	done, back, err := s.commit(ctx, c)
	if err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	return s.changed(ctx, done, at, uid, start, back)
}

// ChangeEvent changes an event.
func (s *Service) ChangeEvent(ctx context.Context, k calendarapi.Key, scope ical.Scope, from, to calendarapi.Event, tell bool) (calendarapi.Changed, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	defer release()
	e, o, err := s.entry(ctx, k, store.Events)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	shown := o.Shown()
	w := writer{e: &shown, zone: s.reader().Zone}
	if err := w.event(from, to, func() (ical.Person, error) { return s.me(s.keeper.Account(e.Calendar)) }); err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	in, _, err := s.known(ctx, e.Calendar)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	if !tell {
		if err := s.untold(in, e.Series.UID, e.File, shown.Attendees); err != nil {
			return calendarapi.Changed{}, err
		}
	}
	c, at, uid, err := s.alter(in, e, o, scope, shown, tell)
	if err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	return s.make(ctx, c, at, uid, shown.Start)
}

// DeleteEvent deletes times of an event. What others are invited to is called
// off, and what another invites to is declined, where tell.
func (s *Service) DeleteEvent(ctx context.Context, k calendarapi.Key, scope ical.Scope, tell bool) (calendarapi.Token, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	e, o, err := s.entry(ctx, k, store.Events)
	if err != nil {
		return "", err
	}
	in, _, err := s.known(ctx, e.Calendar)
	if err != nil {
		return "", err
	}
	saysNo := s.declines(o)
	if !tell {
		if err := s.untold(in, e.Series.UID, e.File, nil); err != nil {
			return "", err
		}
		if saysNo && says(in, e.Series.UID, e.File, true) {
			return "", calendarapi.ErrTold
		}
	}
	edited, err := e.File.Delete(s.edit(e, o, scope))
	if err != nil {
		return "", refusal(err)
	}
	var d draft
	d.set(e, s.said(in, e.Series.UID, e.File, edited.Calendar, tell), tell)
	c := d.done()
	if tell && saysNo && !says(in, e.Series.UID, e.File, true) {
		m := ical.Matter{UID: e.Series.UID, Now: s.clock.Now()}
		if scope == ical.This {
			m.ID = o.ID
		}
		if scope != ical.ThisAndLater {
			l, _, err := s.answer(e.File, m, s.keeper.Account(e.Calendar), ical.Declined, "")
			if err != nil {
				return "", refusal(err)
			}
			c.letters = []Letter{l}
		}
	}
	_, back, err := s.commit(ctx, c)
	if err != nil {
		return "", refusal(err)
	}
	return s.undoing.Add(back), nil
}

// MoveEntry moves an entry, with the parts of a todo, to another calendar.
func (s *Service) MoveEntry(ctx context.Context, k calendarapi.Key, to calendarapi.CalendarID) (calendarapi.Changed, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	defer release()
	found, err := s.store.ByID(ctx, k.Entry)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	if len(found) == 0 {
		return calendarapi.Changed{}, calendarapi.ErrNoSuchEntry
	}
	e, o, err := s.entry(ctx, k, store.Kind(found[0].Series.Todo))
	if err != nil {
		return calendarapi.Changed{}, err
	}
	in, err := s.target(ctx, to, store.Kind(e.Series.Todo))
	if err != nil {
		return calendarapi.Changed{}, err
	}
	if in.ID == e.Calendar {
		return calendarapi.Changed{}, dbusx.ErrInvalidArgs.Errorf("it is in %s already", in.Look.Name)
	}
	moved := []store.Entry{e}
	if e.Series.Todo {
		if moved, err = s.family(ctx, moved); err != nil {
			return calendarapi.Changed{}, err
		}
	}
	var d draft
	at := 0
	for i, m := range moved {
		if err := s.move(&d, m, in); err != nil {
			return calendarapi.Changed{}, refusal(err)
		}
		if i == 0 {
			at = len(d.steps) - 1
		}
	}
	return s.make(ctx, d.done(), at, e.Series.UID, o.Start)
}

// move moves an entry to a calendar.
func (s *Service) move(d *draft, e store.Entry, to store.Calendar) error {
	whole := alone(d.file(e), e.Series.UID)
	if err := s.drop(d, e, false); err != nil {
		return err
	}
	d.add(to.ID, s.said(to, e.Series.UID, nil, whole, false), false)
	return nil
}

// drop takes an entry out, with all its times.
func (s *Service) drop(d *draft, e store.Entry, tell bool) error {
	file := d.file(e)
	at := e.Series.Entry.RecurrenceID
	if o, ok := s.nearest(e); ok {
		at = o.ID
	}
	left, err := file.Delete(s.edit(e, ical.Occurrence{ID: at}, ical.All))
	if err != nil {
		return err
	}
	d.set(e, left.Calendar, tell)
	return nil
}

// alone is a calendar with nothing but the entries of a UID, which it has.
func alone(c *ical.Calendar, uid string) *ical.Calendar {
	parts := c.Apart()
	return parts[slices.IndexFunc(parts, func(p *ical.Calendar) bool { return p.Entries()[0].UID == uid })]
}
