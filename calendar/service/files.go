package service

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
)

func (s *Service) file(b []byte) (*ical.Calendar, error) {
	if len(b) > calendarapi.MaxFile {
		return nil, dbusx.ErrInvalidArgs.Errorf("the file is larger than %d MiB", calendarapi.MaxFile>>20)
	}
	c, err := ical.Read(b, s.reader().Zone)
	if err != nil {
		return nil, refusal(err)
	}
	if len(c.Entries()) == 0 {
		return nil, calendarapi.ErrNoCalendar
	}
	return c, nil
}

// batch is how many entries are read at once.
const batch = 500

// Import adds what a file has to a calendar. A file of events and todos of
// which the calendar takes only the ones brings those.
func (s *Service) Import(ctx context.Context, to calendarapi.CalendarID, b []byte) (calendarapi.Imported, error) {
	file, err := s.file(b)
	if err != nil {
		return calendarapi.Imported{}, err
	}
	release, err := s.turns.Begin(ctx)
	if err != nil {
		return calendarapi.Imported{}, err
	}
	defer release()
	kind := store.Kind(!slices.ContainsFunc(file.Entries(), func(e ical.Entry) bool { return e.Type == ical.Event }))
	in, err := s.target(ctx, to, kind)
	if err != nil {
		return calendarapi.Imported{}, err
	}
	parts := slices.DeleteFunc(file.Apart(), func(p *ical.Calendar) bool {
		if p.Entries()[0].Type == ical.Todo {
			return !in.Holds.Todos
		}
		return !in.Holds.Events
	})
	var d draft
	for some := range slices.Chunk(parts, batch) {
		uids := make([]string, len(some))
		for i, p := range some {
			uids[i] = p.Entries()[0].UID
		}
		there, err := s.store.UIDsIn(ctx, uids, in.ID)
		if err != nil {
			return calendarapi.Imported{}, err
		}
		for i, p := range some {
			at := slices.IndexFunc(there, func(e store.Entry) bool { return e.Series.UID == uids[i] })
			if at < 0 {
				d.add(in.ID, s.said(in, uids[i], nil, p, false), false)
				continue
			}
			if err := s.replace(&d, in, there[at], p); err != nil {
				return calendarapi.Imported{}, refusal(err)
			}
		}
	}
	_, back, err := s.commit(ctx, d.done())
	if err != nil {
		return calendarapi.Imported{}, refusal(err)
	}
	return calendarapi.Imported{Entries: int64(len(parts)), Undo: s.undoing.Add(back)}, nil
}

// replace has an entry of a calendar be as whole, a calendar of its UID, has it.
func (s *Service) replace(d *draft, in store.Calendar, e store.Entry, whole *ical.Calendar) error {
	if len(d.file(e).Apart()) == 1 {
		d.set(e, s.said(in, e.Series.UID, e.File, whole, false), false)
		return nil
	}
	if err := s.drop(d, e, false); err != nil {
		return err
	}
	d.add(e.Calendar, s.said(in, e.Series.UID, e.File, whole, false), false)
	return nil
}

// Export is a calendar as a file.
func (s *Service) Export(ctx context.Context, id calendarapi.CalendarID) ([]byte, error) {
	c, _, err := s.known(ctx, id)
	if err != nil {
		return nil, err
	}
	var files []*ical.Calendar
	seen := map[itemsync.ID]bool{}
	for last := int64(0); ; {
		some, err := s.store.InCalendar(ctx, id, last, batch)
		if err != nil {
			return nil, err
		}
		for _, e := range some {
			last = e.ID
			if !seen[e.Item] {
				seen[e.Item] = true
				files = append(files, e.File)
			}
		}
		if len(some) < batch {
			break
		}
	}
	return ical.Together(product, c.Look.Name, s.reader().Zone, files...).Encode(), nil
}

// ExportEntries are entries as a file.
func (s *Service) ExportEntries(ctx context.Context, keys []calendarapi.Key) ([]byte, error) {
	if err := checkKeys(keys); err != nil {
		return nil, err
	}
	ids := make([]int64, len(keys))
	for i, k := range keys {
		ids[i] = k.Entry
	}
	found, err := s.store.ByID(ctx, ids...)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, calendarapi.ErrNoSuchEntry
	}
	files := make([]*ical.Calendar, len(found))
	for i, e := range found {
		files[i] = alone(e.File, e.Series.UID)
	}
	return ical.Together(product, "", s.reader().Zone, files...).Encode(), nil
}
