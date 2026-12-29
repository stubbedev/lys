package service

import (
	"context"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/meeting"
	"github.com/stubbedev/lys/calendar/store"
	"github.com/stubbedev/lys/lib/dbusx"
)

// reminders are reminders with what they are of, without those of what is gone.
func (s *Service) reminders(ctx context.Context, due []store.Reminder) ([]calendarapi.Reminder, error) {
	if len(due) == 0 {
		return nil, nil
	}
	ids := make([]int64, len(due))
	for i, r := range due {
		ids[i] = r.Key.Entry
	}
	entries, err := s.byID(ctx, ids)
	if err != nil {
		return nil, err
	}
	zone := s.reader().Zone
	out := make([]calendarapi.Reminder, 0, len(due))
	for _, r := range due {
		e, ok := entries[r.Key.Entry]
		if !ok {
			continue
		}
		at, err := r.Key.Time.Parse(zone)
		if err != nil {
			continue
		}
		o, ok := e.Series.At(at)
		if !ok {
			continue
		}
		out = append(out, calendarapi.Reminder{
			ID: r.ID, Key: r.Key, Todo: e.Series.Todo, Summary: o.Entry.Summary, Location: o.Entry.Location,
			Start: calendarapi.MomentOf(o.Start), End: calendarapi.MomentOf(o.End), Due: r.Due.Unix(),
			Call: meeting.Of(o.Entry.Location, o.Entry.URL, o.Entry.Description),
		})
	}
	return out, nil
}

// byID are entries by their ID.
func (s *Service) byID(ctx context.Context, ids []int64) (map[int64]store.Entry, error) {
	found, err := s.store.ByID(ctx, ids...)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]store.Entry, len(found))
	for _, e := range found {
		out[e.ID] = e
	}
	return out, nil
}

// Due are the reminders that nobody put away.
func (s *Service) Due(ctx context.Context) ([]calendarapi.Reminder, error) {
	waiting, err := s.store.Waiting(ctx)
	if err != nil {
		return nil, err
	}
	return s.reminders(ctx, waiting)
}

func checkIDs(ids []int64) error {
	if len(ids) > calendarapi.MaxKeys {
		return dbusx.ErrInvalidArgs.Errorf("%d reminders at once, more than %d", len(ids), calendarapi.MaxKeys)
	}
	return nil
}

// Snooze has reminders come again at until.
func (s *Service) Snooze(ctx context.Context, ids []int64, until time.Time) error {
	if err := checkIDs(ids); err != nil {
		return err
	}
	if !until.After(s.clock.Now()) {
		return dbusx.ErrInvalidArgs.Errorf("a reminder cannot come again in the past")
	}
	if err := s.store.Snooze(ctx, ids, until); err != nil {
		return err
	}
	s.cfg.Signals.Settled(ids)
	s.wake()
	return nil
}

// Dismiss puts reminders away.
func (s *Service) Dismiss(ctx context.Context, ids []int64) error {
	if err := checkIDs(ids); err != nil {
		return err
	}
	if err := s.store.Dismiss(ctx, ids); err != nil {
		return err
	}
	s.cfg.Signals.Settled(ids)
	return nil
}
