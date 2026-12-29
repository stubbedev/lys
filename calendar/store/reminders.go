package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/lib/sqlitedb"
)

const (
	nextAlarmSQL = `SELECT min(at) FROM (
		SELECT at FROM (SELECT alarm AS at FROM series WHERE alarm IS NOT NULL ORDER BY alarm LIMIT 1)
		UNION ALL SELECT at FROM (SELECT again AS at FROM reminders WHERE again IS NOT NULL ORDER BY again LIMIT 1))`
	dueSQL      = `SELECT id, alarm FROM series WHERE alarm IS NOT NULL AND alarm <= ? ORDER BY alarm, id LIMIT ?`
	alarmSetSQL = `UPDATE series SET alarm = ? WHERE id = ?`
	remindSQL   = `INSERT INTO reminders (series, kind, seconds, zone, due) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (series) DO UPDATE SET kind = excluded.kind, seconds = excluded.seconds, zone = excluded.zone, due = excluded.due, again = NULL
		RETURNING id`
	againSQL      = `UPDATE reminders SET again = NULL, due = again WHERE again IS NOT NULL AND again <= ? RETURNING id, series, kind, seconds, zone, due`
	waitingSQL    = `SELECT id, series, kind, seconds, zone, due FROM reminders WHERE again IS NULL ORDER BY due, id LIMIT ?`
	snoozeSQL     = `UPDATE reminders SET again = ? WHERE id IN (SELECT value FROM json_each(?))`
	dismissSQL    = `DELETE FROM reminders WHERE id IN (SELECT value FROM json_each(?))`
	remindersRead = 200
)

// Reminder is one that came due and that nobody put away.
type Reminder struct {
	ID  int64
	Key calendarapi.Key
	Due time.Time
}

func scanReminder(rows *sql.Rows) (Reminder, error) {
	var r Reminder
	var due int64
	err := rows.Scan(&r.ID, &r.Key.Entry, &r.Key.Time.Kind, &r.Key.Time.Seconds, &r.Key.Time.Zone, &due)
	r.Due = time.Unix(due, 0)
	return r, err
}

// NextAlarm is when the next reminder is due, false for never.
func (s *Store) NextAlarm(ctx context.Context) (time.Time, bool, error) {
	var at sql.NullInt64
	if err := s.db.Read.QueryRowContext(ctx, nextAlarmSQL).Scan(&at); err != nil {
		return time.Time{}, false, fmt.Errorf("find the next reminder: %w", err)
	}
	return time.Unix(at.Int64, 0), at.Valid, nil
}

// Remind makes reminders of what is due at now, the last of each series that
// has several, and returns them with those that were snoozed until then. More
// reports that there are others.
func (s *Store) Remind(ctx context.Context, now time.Time) (due []Reminder, more bool, err error) {
	type alarm struct {
		series int64
		at     time.Time
	}
	var alarms []alarm
	if err := sqlitedb.Each(ctx, s.db.Read, func(rows *sql.Rows) error {
		var a alarm
		var at int64
		err := rows.Scan(&a.series, &at)
		a.at = time.Unix(at, 0)
		alarms = append(alarms, a)
		return err
	}, dueSQL, now.Unix(), remindersRead); err != nil {
		return nil, false, fmt.Errorf("find what to remind of: %w", err)
	}
	ids := make([]int64, len(alarms))
	for i, a := range alarms {
		ids[i] = a.series
	}
	entries, err := s.ByID(ctx, ids...)
	if err != nil {
		return nil, false, err
	}
	series := make(map[int64]digest.Series, len(entries))
	for _, e := range entries {
		series[e.ID] = e.Series
	}
	reader := s.Reader()
	err = s.db.InTx(ctx, "remind", func(tx *sql.Tx) error {
		set, err := tx.PrepareContext(ctx, alarmSetSQL)
		if err != nil {
			return err
		}
		defer func() { _ = set.Close() }()
		remind, err := tx.PrepareContext(ctx, remindSQL)
		if err != nil {
			return err
		}
		defer func() { _ = remind.Close() }()
		for _, a := range alarms {
			one, there := series[a.series]
			var next sql.NullInt64
			if there {
				if at := one.Next(now, reader); !at.IsZero() {
					next = sql.NullInt64{Int64: at.Unix(), Valid: true}
				}
			}
			if _, err := set.ExecContext(ctx, next, a.series); err != nil {
				return err
			}
			if !there {
				continue
			}
			last, ok := one.Last(a.at.Add(-time.Nanosecond), now, reader)
			if !ok {
				continue
			}
			r := Reminder{Key: calendarapi.Key{Entry: a.series, Time: calendarapi.MomentOf(last.Occurrence.ID)}, Due: last.At}
			if err := remind.QueryRowContext(ctx, a.series, r.Key.Time.Kind, r.Key.Time.Seconds, r.Key.Time.Zone, r.Due.Unix()).Scan(&r.ID); err != nil {
				return err
			}
			due = append(due, r)
		}
		return sqlitedb.Each(ctx, tx, func(rows *sql.Rows) error {
			r, err := scanReminder(rows)
			due = append(due, r)
			return err
		}, againSQL, now.Unix())
	})
	if err != nil {
		return nil, false, err
	}
	return due, len(alarms) == remindersRead, nil
}

// Waiting are the reminders that came due and nobody put away or snoozed, the
// oldest first.
func (s *Store) Waiting(ctx context.Context) ([]Reminder, error) {
	var out []Reminder
	if err := sqlitedb.Each(ctx, s.db.Read, func(rows *sql.Rows) error {
		r, err := scanReminder(rows)
		out = append(out, r)
		return err
	}, waitingSQL, remindersRead); err != nil {
		return nil, fmt.Errorf("read the reminders: %w", err)
	}
	return out, nil
}

func (s *Store) onReminders(ctx context.Context, what, query string, ids []int64, args ...any) error {
	names, err := sqlitedb.List(ids)
	if err == nil {
		_, err = s.db.Write.ExecContext(ctx, query, append(args, names)...)
	}
	if err != nil {
		return fmt.Errorf("%s reminders: %w", what, err)
	}
	return nil
}

// Snooze has reminders come due again at a time.
func (s *Store) Snooze(ctx context.Context, ids []int64, until time.Time) error {
	return s.onReminders(ctx, "snooze", snoozeSQL, ids, until.Unix())
}

// Dismiss puts reminders away.
func (s *Store) Dismiss(ctx context.Context, ids []int64) error {
	return s.onReminders(ctx, "put away", dismissSQL, ids)
}
