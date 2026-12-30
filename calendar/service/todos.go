package service

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/calendar/internal/reminding"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
)

func task(e store.Entry, o ical.Occurrence, in map[calendarapi.CalendarID]store.Calendar) calendarapi.Task {
	t := calendarapi.Task{
		Key: calendarapi.Key{Entry: e.ID, Time: calendarapi.MomentOf(o.ID)}, List: e.Calendar, UID: e.Series.UID,
		Todo: todoOf(o.Shown()), Parent: e.Series.Entry.Parent, Assigned: e.Series.Entry.Assigned, ReadOnly: in[e.Calendar].ReadOnly,
	}
	if done := o.Entry.DoneAt(); !done.IsZero() {
		t.Done = max(1, done.Unix())
	}
	return t
}

// tasks are todos, each at its time that is to be done.
func (s *Service) tasks(ctx context.Context, entries []store.Entry, err error) ([]calendarapi.Task, error) {
	if err != nil {
		return nil, err
	}
	in, err := s.calendarsByID(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]calendarapi.Task, len(entries))
	for i, e := range entries {
		o, _ := e.Series.Current()
		out[i] = task(e, o, in)
	}
	return s.counted(ctx, out)
}

// counted is tasks with how many parts each has.
func (s *Service) counted(ctx context.Context, tasks []calendarapi.Task) ([]calendarapi.Task, error) {
	if len(tasks) == 0 {
		return tasks, nil
	}
	uids := make([]string, len(tasks))
	for i, t := range tasks {
		uids[i] = t.UID
	}
	counts, err := s.store.PartCounts(ctx, uids)
	if err != nil {
		return nil, err
	}
	for i := range tasks {
		t := &tasks[i]
		n := counts[store.Whole{Calendar: t.List, UID: t.UID}]
		t.Parts, t.PartsDone = n.All, n.Done
	}
	return tasks, nil
}

// OpenTodos are the todos of a list that are to be done.
func (s *Service) OpenTodos(ctx context.Context, list calendarapi.CalendarID) ([]calendarapi.Task, error) {
	entries, err := s.store.ToDo(ctx, list, calendarapi.MaxTodos)
	return s.tasks(ctx, entries, err)
}

// DoneTodos are those that are done, before one that was done at a time.
func (s *Service) DoneTodos(ctx context.Context, list calendarapi.CalendarID, before time.Time, entry int64, limit uint32) ([]calendarapi.Task, error) {
	if before.Unix() == 0 {
		before, entry = time.Unix(math.MaxInt64, 0), math.MaxInt64
	}
	entries, err := s.store.Done(ctx, list, before, entry, checkLimit(limit))
	return s.tasks(ctx, entries, err)
}

// TodosWithin are the todos planned or due in a range.
func (s *Service) TodosWithin(ctx context.Context, from, to time.Time) ([]calendarapi.Task, error) {
	if err := calendarapi.CheckRange(from, to); err != nil {
		return nil, err
	}
	entries, err := s.store.Within(ctx, store.Todos, from, to)
	if err != nil {
		return nil, err
	}
	in, err := s.calendarsByID(ctx)
	if err != nil {
		return nil, err
	}
	out := []calendarapi.Task{}
	for _, e := range entries {
		for _, o := range e.Series.Within(from, to, calendarapi.MaxTimes) {
			out = append(out, task(e, o, in))
		}
	}
	return s.counted(ctx, out)
}

// Todos are the todos of keys.
func (s *Service) Todos(ctx context.Context, keys []calendarapi.Key) ([]calendarapi.Task, error) {
	in, err := s.calendarsByID(ctx)
	if err != nil {
		return nil, err
	}
	out := []calendarapi.Task{}
	err = s.each(ctx, keys, store.Todos, func(_ calendarapi.Key, e store.Entry, o ical.Occurrence) { out = append(out, task(e, o, in)) })
	if err != nil {
		return nil, err
	}
	return s.counted(ctx, out)
}

// PartsOf are the parts of a todo, done or not, those added first first.
func (s *Service) PartsOf(ctx context.Context, k calendarapi.Key) ([]calendarapi.Task, error) {
	whole := []store.Entry{}
	if err := s.each(ctx, []calendarapi.Key{k}, store.Todos, func(_ calendarapi.Key, e store.Entry, _ ical.Occurrence) { whole = append(whole, e) }); err != nil {
		return nil, err
	}
	if len(whole) == 0 {
		return nil, calendarapi.ErrNoSuchEntry
	}
	parts, err := s.store.Parts(ctx, []string{whole[0].Series.UID}, calendarapi.MaxTodos)
	parts = slices.DeleteFunc(parts, func(e store.Entry) bool { return e.Calendar != whole[0].Calendar || !e.Series.Todo })
	return s.tasks(ctx, parts, err)
}

// SearchTodos finds todos by their words, those to be done first.
func (s *Service) SearchTodos(ctx context.Context, words string, limit uint32) ([]calendarapi.Task, error) {
	found, err := s.store.Search(ctx, store.Todos, words, checkLimit(limit))
	if err != nil {
		return nil, err
	}
	return s.toBeDoneFirst(ctx, found)
}

func (s *Service) toBeDoneFirst(ctx context.Context, found []store.Entry) ([]calendarapi.Task, error) {
	out, err := s.tasks(ctx, found, nil)
	slices.SortStableFunc(out, func(a, b calendarapi.Task) int {
		switch {
		case (a.Done == 0) == (b.Done == 0):
			return 0
		case a.Done == 0:
			return -1
		default:
			return 1
		}
	})
	return out, err
}

// AddTodo adds a todo to a place, with the reminders that r says.
func (s *Service) AddTodo(ctx context.Context, at calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error) {
	alarms, err := s.alarmsOf(t, r)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	t.Alarms = alarms
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	defer release()
	in, err := s.target(ctx, at.List, store.Todos)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	now := s.clock.Now()
	made := ical.Entry{Type: ical.Todo, UID: s.cfg.NewID(), Stamp: now, Created: now, Status: ical.StatusNeedsAction, Parent: at.Parent}
	w := writer{e: &made, zone: s.reader().Zone}
	if err := w.todo(calendarapi.Todo{}, t); err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	var d draft
	if made.Order, err = s.room(ctx, &d, in.ID, at, 0); err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	file, err := ical.New(product, s.reader().Zone, made)
	if err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	d.add(in.ID, file, false)
	return s.make(ctx, d.done(), len(d.steps)-1, made.UID, made.Start)
}

// alarmsOf are the reminders that t begins with.
func (s *Service) alarmsOf(t calendarapi.Todo, r calendarapi.Remind) ([]calendarapi.Alarm, error) {
	usually, err := r.Parse()
	if err != nil || !usually {
		return t.Alarms, err
	}
	if len(t.Alarms) > 0 {
		return nil, dbusx.ErrInvalidArgs.Errorf("the todo %q brings reminders and is to have the usual ones", t.Summary)
	}
	settings, err := s.cfg.Settings()
	if err != nil {
		return nil, err
	}
	return reminding.For(settings.TodoReminder, t.Planned()), nil
}

// apart is how far todos are from another when they are ordered anew, so that
// others find room between them.
const apart = 1 << 10

// room is the order of a todo at a place, for which it moves others apart that
// leave none. moved is the todo that moves there, 0 for a new one.
func (s *Service) room(ctx context.Context, d *draft, list calendarapi.CalendarID, at calendarapi.Place, moved int64) (int, error) {
	all, err := s.store.ToDo(ctx, list, calendarapi.MaxTodos)
	if err != nil {
		return 0, err
	}
	if at.Parent != "" && !slices.ContainsFunc(all, func(e store.Entry) bool { return e.Series.UID == at.Parent }) {
		return 0, calendarapi.ErrNoSuchEntry.Errorf("the list has no open todo %q", at.Parent)
	}
	siblings := slices.DeleteFunc(all, func(e store.Entry) bool { return e.Series.Entry.Parent != at.Parent || e.ID == moved })
	next := 0
	if at.After != 0 {
		i := slices.IndexFunc(siblings, func(e store.Entry) bool { return e.ID == at.After })
		if i < 0 {
			return 0, calendarapi.ErrNoSuchEntry.Errorf("the todo to be placed after is not in the list")
		}
		next = i + 1
	}
	order := func(i int) int { return siblings[i].Series.Entry.Order }
	switch {
	case len(siblings) == 0:
		return apart, nil
	case next == len(siblings) && order(next-1) < math.MaxInt32-apart:
		return order(next-1) + apart, nil
	case next == 0 && order(0) > math.MinInt32+apart:
		return order(0) - apart, nil
	case next > 0 && next < len(siblings) && order(next)-order(next-1) > 1:
		return order(next-1) + (order(next)-order(next-1))/2, nil
	}
	for i, e := range siblings {
		place := (i + 1) * apart
		if i >= next {
			place += apart
		}
		if err := s.amend(d, e, func(e *ical.Entry) { e.Order = place }); err != nil {
			return 0, err
		}
	}
	return (next + 1) * apart, nil
}

// amend changes all of a todo.
func (s *Service) amend(d *draft, e store.Entry, how func(*ical.Entry)) error {
	o, _ := e.Series.Current()
	return s.amendAt(d, e, o, ical.All, how)
}

func (s *Service) amendAt(d *draft, e store.Entry, o ical.Occurrence, scope ical.Scope, how func(*ical.Entry)) error {
	to := o.Shown()
	how(&to)
	edited, err := d.file(e).Change(s.edit(e, o, scope), to)
	if err != nil {
		return err
	}
	d.set(e, edited.Calendar, false)
	return nil
}

// ChangeTodo changes a todo.
func (s *Service) ChangeTodo(ctx context.Context, k calendarapi.Key, scope ical.Scope, from, to calendarapi.Todo) (calendarapi.Changed, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	defer release()
	e, o, err := s.entry(ctx, k, store.Todos)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	shown := o.Shown()
	w := writer{e: &shown, zone: s.reader().Zone}
	if err := w.todo(from, to); err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	in, _, err := s.known(ctx, e.Calendar)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	c, at, uid, err := s.alter(in, e, o, scope, shown, false)
	if err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	return s.make(ctx, c, at, uid, shown.Start)
}

// maxDepth is how deep todos are parts of others.
const maxDepth = 32

// family are todos and all their parts, each once, those whose parts they are
// first. Parts are in the list of what they are parts of.
func (s *Service) family(ctx context.Context, of []store.Entry) ([]store.Entry, error) {
	type name struct {
		list calendarapi.CalendarID
		uid  string
	}
	seen := map[name]bool{}
	var out []store.Entry
	for range maxDepth {
		var uids []string
		for _, e := range of {
			if n := (name{e.Calendar, e.Series.UID}); !seen[n] {
				seen[n] = true
				out, uids = append(out, e), append(uids, e.Series.UID)
			}
		}
		if len(uids) == 0 {
			break
		}
		parts, err := s.store.Parts(ctx, uids, calendarapi.MaxTodos)
		if err != nil {
			return nil, err
		}
		of = slices.DeleteFunc(parts, func(e store.Entry) bool { return !seen[name{e.Calendar, e.Series.Entry.Parent}] })
	}
	return out, nil
}

// chosen are the todos of keys that can be changed, and the times they name.
func (s *Service) chosen(ctx context.Context, keys []calendarapi.Key) ([]store.Entry, map[int64]ical.Occurrence, error) {
	var out []store.Entry
	times := map[int64]ical.Occurrence{}
	if err := s.each(ctx, keys, store.Todos, func(_ calendarapi.Key, e store.Entry, o ical.Occurrence) {
		if _, twice := times[e.ID]; !twice {
			out, times[e.ID] = append(out, e), o
		}
	}); err != nil {
		return nil, nil, err
	}
	if len(out) == 0 {
		return nil, nil, calendarapi.ErrNoSuchEntry
	}
	in, err := s.calendarsByID(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range out {
		if c := in[e.Calendar]; c.ReadOnly {
			return nil, nil, calendarapi.ErrReadOnly.Errorf("%s cannot be changed", c.Look.Name)
		}
	}
	return out, times, nil
}

// SetDone checks todos off with their parts, or not any more. The parts of one
// that repeats are to be done again with its next time.
func (s *Service) SetDone(ctx context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	all, times, err := s.chosen(ctx, keys)
	if err != nil {
		return "", err
	}
	now := s.clock.Now()
	mark := func(as bool) func(*ical.Entry) {
		return func(e *ical.Entry) {
			if as {
				e.Finish(now)
			} else {
				e.Status, e.Completed, e.Percent = ical.StatusNeedsAction, time.Time{}, 0
			}
		}
	}
	var d draft
	for _, e := range all {
		if err := s.amendAt(&d, e, times[e.ID], ical.This, mark(done)); err != nil {
			return "", refusal(err)
		}
	}
	for _, e := range all {
		if !done {
			continue
		}
		goesOn := false
		for _, is := range digest.Of(d.file(e)) {
			if is.UID == e.Series.UID {
				goesOn = is.Done().IsZero()
			}
		}
		parts, err := s.family(ctx, []store.Entry{e})
		if err != nil {
			return "", err
		}
		for _, p := range parts[1:] {
			if _, itself := times[p.ID]; itself {
				continue
			}
			o, open := p.Series.Current()
			if open == goesOn {
				continue
			}
			times[p.ID] = o
			if err := s.amendAt(&d, p, o, ical.This, mark(!goesOn)); err != nil {
				return "", refusal(err)
			}
		}
	}
	_, back, err := s.commit(ctx, d.done())
	if err != nil {
		return "", refusal(err)
	}
	return s.undoing.Add(back), nil
}

// PlaceTodo moves a todo, with its parts, to a place. To another list is a
// delete from the one it was in, of reach r.
func (s *Service) PlaceTodo(ctx context.Context, k calendarapi.Key, to calendarapi.Place, r calendarapi.Reach) (calendarapi.Changed, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	defer release()
	e, o, err := s.entry(ctx, k, store.Todos)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	if to.List == "" {
		to.List = e.Calendar
	}
	in, err := s.target(ctx, to.List, store.Todos)
	if err != nil {
		return calendarapi.Changed{}, err
	}
	parts, err := s.family(ctx, []store.Entry{e})
	if err != nil {
		return calendarapi.Changed{}, err
	}
	if slices.ContainsFunc(parts, func(p store.Entry) bool { return p.Series.UID == to.Parent }) {
		return calendarapi.Changed{}, dbusx.ErrInvalidArgs.Errorf("a todo cannot be a part of itself")
	}
	lost := 0
	if in.ID != e.Calendar {
		lost = len(assigned(parts))
	}
	if err := reaching(r, lost, len(parts)); err != nil {
		return calendarapi.Changed{}, err
	}
	var d draft
	order, err := s.room(ctx, &d, in.ID, to, e.ID)
	if err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	if err := s.amend(&d, e, func(e *ical.Entry) { e.Parent, e.Order = to.Parent, order }); err != nil {
		return calendarapi.Changed{}, refusal(err)
	}
	at := d.find(e)
	if in.ID != e.Calendar {
		for i, p := range parts {
			if err := s.move(&d, p, in); err != nil {
				return calendarapi.Changed{}, refusal(err)
			}
			if i == 0 {
				at = len(d.steps) - 1
			}
		}
	}
	return s.make(ctx, d.done(), at, e.Series.UID, o.Start)
}

// DeleteTodos deletes todos with their parts, as far as r goes.
func (s *Service) DeleteTodos(ctx context.Context, keys []calendarapi.Key, r calendarapi.Reach) (calendarapi.Token, error) {
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	all, _, err := s.chosen(ctx, keys)
	if err != nil {
		return "", err
	}
	if all, err = s.family(ctx, all); err != nil {
		return "", err
	}
	if err := reaching(r, len(assigned(all)), len(all)); err != nil {
		return "", err
	}
	var d draft
	for _, e := range all {
		if err := s.drop(&d, e, false); err != nil {
			return "", refusal(err)
		}
	}
	_, back, err := s.commit(ctx, d.done())
	if err != nil {
		return "", refusal(err)
	}
	return s.undoing.Add(back), nil
}
